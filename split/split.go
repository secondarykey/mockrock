// Package split は動画から台詞のある区間を切り出し、
// list.tsv 付きのディレクトリとして書き出す処理をまとめたもの。
// CLI（_cmd/mp4split.go）とデスクトップアプリの双方から利用する。
package split

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/secondarykey/mockrock/audio"
	"github.com/secondarykey/mockrock/transcribe"
	"golang.org/x/xerrors"
)

// maxNameRunes は出力ファイル名に含める文字起こしテキストの最大文字数
const maxNameRunes = 60

// Config は切り出しの設定
type Config struct {
	//Detect は区間検出（ffmpeg/whisper）の設定
	Detect transcribe.SplitConfig

	Seq   bool //ファイル名の接頭辞を連番にする（既定は動画内の位置）
	Dedup bool //直前と同一テキストの区間を取り除く
	Force bool //出力先に残っている前回の出力を削除してから書き出す

	//OnWrite は1件書き出すごとに呼ばれる
	OnWrite func(index, total int, fileName string)
}

// Clip は書き出した1ファイル分の情報
type Clip struct {
	FileName string
	Text     string
	Start    float64 //動画内での開始位置（秒）
	Duration float64 //書き出したWAVの長さ（秒）
}

// Result は切り出しの結果
type Result struct {
	OutDir   string
	Clips    []Clip
	Repeated int //直前と同一テキストだった区間数
	Removed  int //Forceで削除した既存ファイル数
}

// DefaultOutDir は出力先未指定時のディレクトリ（入力の隣の「<動画名>_wav」）を返す
func DefaultOutDir(src string) string {
	dir := strings.TrimSuffix(src, filepath.Ext(src)) + "_wav"
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// ExistingOutputs は出力先に残っている前回の出力（*.wav と list.tsv）を返す
func ExistingOutputs(dir string) ([]string, error) {

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	rtn := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.EqualFold(filepath.Ext(name), ".wav") || name == "list.tsv" {
			rtn = append(rtn, name)
		}
	}
	return rtn, nil
}

// Detect は区間の検出だけを行う（切り出しは行わない）
func Detect(cfg *Config, src string) ([]transcribe.Segment, int, error) {

	segs, err := transcribe.DetectSegments(&cfg.Detect, src)
	if err != nil {
		return nil, 0, xerrors.Errorf("transcribe.DetectSegments() error: %w", err)
	}

	//無音・BGM部分では直前の台詞がそのまま繰り返されることがある
	repeated := transcribe.CountRepeatedText(segs)
	if cfg.Dedup {
		segs = transcribe.DropRepeatedText(segs)
	}
	return segs, repeated, nil
}

// Run は動画から台詞区間を切り出し、outDirへWAVとlist.tsvを書き出す。
// outDirが空の場合はDefaultOutDir()を使う。
func Run(cfg *Config, src, outDir string) (*Result, error) {

	if _, err := os.Stat(src); err != nil {
		return nil, xerrors.Errorf("input file: %w", err)
	}

	if outDir == "" {
		outDir = DefaultOutDir(src)
	} else if abs, err := filepath.Abs(outDir); err == nil {
		outDir = abs
	}

	//連番・位置のどちらであっても、前回の出力が残っていると一覧が混ざるため、
	//時間のかかるwhisperを動かす前に確認する
	olds, err := ExistingOutputs(outDir)
	if err != nil {
		return nil, xerrors.Errorf("ExistingOutputs() error: %w", err)
	}
	if len(olds) > 0 && !cfg.Force {
		return nil, xerrors.Errorf("output directory already has %d file(s) (%s ...)", len(olds), olds[0])
	}
	for _, name := range olds {
		err := os.Remove(filepath.Join(outDir, name))
		if err != nil {
			return nil, xerrors.Errorf("os.Remove() error: %w", err)
		}
	}

	segs, repeated, err := Detect(cfg, src)
	if err != nil {
		return nil, err
	}
	if len(segs) == 0 {
		return nil, xerrors.Errorf("no dialogue segments found")
	}

	err = os.MkdirAll(outDir, 0755)
	if err != nil {
		return nil, xerrors.Errorf("os.MkdirAll() error: %w", err)
	}

	list := audio.NewListFile(filepath.Join(outDir, "list.tsv"))
	list.Lines = make([]*audio.Transcription, 0, len(segs))
	clips := make([]Clip, 0, len(segs))

	//Windowsのファイル名は大文字小文字を区別しないため小文字で重複を見る
	used := make(map[string]struct{}, len(segs))

	for i, seg := range segs {

		label := trimRunes(audio.SanitizeFileName(seg.Text), maxNameRunes)

		prefix := TimePrefix(seg.Start)
		if cfg.Seq {
			prefix = fmt.Sprintf("%05d", i+1)
		}

		name := uniqueName(used, prefix, label)
		path := filepath.Join(outDir, name)

		if cfg.OnWrite != nil {
			cfg.OnWrite(i, len(segs), name)
		}

		wrote, err := transcribe.CutSegment(&cfg.Detect, src, path, seg)
		if err != nil {
			return nil, xerrors.Errorf("transcribe.CutSegment() error: %w", err)
		}

		tran := &audio.Transcription{
			Hash:     audio.CreateHash(path),
			FileName: name,
			Duration: wrote.End - wrote.Start,
			Text:     seg.Text,
		}
		if info, err := os.Stat(path); err == nil {
			tran.Size = info.Size()
			tran.ModTime = info.ModTime().UnixNano()
		}
		list.Lines = append(list.Lines, tran)

		clips = append(clips, Clip{
			FileName: name,
			Text:     seg.Text,
			Start:    seg.Start,
			Duration: tran.Duration,
		})
	}

	err = list.Save()
	if err != nil {
		return nil, xerrors.Errorf("ListFile.Save() error: %w", err)
	}

	return &Result{
		OutDir:   outDir,
		Clips:    clips,
		Repeated: repeated,
		Removed:  len(olds),
	}, nil
}

// TimePrefix は動画内の位置（秒）を時分秒ミリ秒の9桁へ整形する。
// 例: 620.2秒 -> "001020200"（00時10分20秒200）
func TimePrefix(sec float64) string {

	if sec < 0 {
		sec = 0
	}

	ms := int64(math.Round(sec * 1000))
	h := ms / (60 * 60 * 1000)
	ms -= h * 60 * 60 * 1000
	m := ms / (60 * 1000)
	ms -= m * 60 * 1000
	s := ms / 1000
	ms -= s * 1000

	return fmt.Sprintf("%02d%02d%02d%03d", h, m, s, ms)
}

// uniqueName は接頭辞とテキストからファイル名を組み立てる。
// 同名が既にある場合は末尾に連番を付けて重複を避ける。
func uniqueName(used map[string]struct{}, prefix, label string) string {

	//サニタイズ後のテキストが空の場合は接頭辞だけにする
	base := prefix
	if label != "" {
		base = prefix + "_" + label
	}

	name := base + ".wav"
	for i := 2; ; i++ {
		if _, ok := used[strings.ToLower(name)]; !ok {
			break
		}
		name = fmt.Sprintf("%s_%d.wav", base, i)
	}

	used[strings.ToLower(name)] = struct{}{}
	return name
}

// trimRunes は文字数（ルーン数）で文字列を切り詰める
func trimRunes(v string, max int) string {
	r := []rune(v)
	if len(r) <= max {
		return v
	}
	return string(r[:max])
}
