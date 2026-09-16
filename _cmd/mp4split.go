package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/secondarykey/mockrock/audio"
	"github.com/secondarykey/mockrock/transcribe"
	"golang.org/x/xerrors"
)

// mp4split はMP4等の動画から台詞のある区間だけをWAVとして切り出すツール。
//
//	go run _cmd/mp4split.go -m <model.bin> [options] <movie.mp4>
//
// whisperのタイムスタンプ付き結果(-oj)を台詞区間として扱い、
// 各区間をffmpegで切り出した上で list.tsv（デスクトップアプリと同じ形式）を書き出す。

// maxNameRunes は出力ファイル名に含める文字起こしテキストの最大文字数
const maxNameRunes = 60

func main() {

	ffmpegPath := flag.String("ffmpeg", "ffmpeg", "path to ffmpeg")
	whisperPath := flag.String("whisper", "whisper-cli", "path to whisper-cli")
	model := flag.String("m", "", "path to the ggml model file (required)")
	lang := flag.String("l", "ja", "spoken language")
	outDir := flag.String("o", "", "output directory (default: <file>_wav next to the input file)")
	minDur := flag.Float64("min", 0.2, "drop segments shorter than this (seconds)")
	maxGap := flag.Float64("gap", 0, "merge adjacent segments closer than this (seconds, 0: never merge)")
	pad := flag.Float64("pad", 0.1, "padding added before and after each segment (seconds)")
	vadModel := flag.String("vad", "", "path to a VAD model (enables whisper VAD)")
	sns := flag.Bool("sns", false, "suppress non-speech tokens")
	keepCtx := flag.Bool("keep-context", false, "keep whisper text context between windows (may repeat the previous line on non-speech)")
	force := flag.Bool("f", false, "replace the existing output in the output directory")
	dedup := flag.Bool("dedup", false, "drop segments whose text is identical to the previous one")
	trim := flag.Bool("trim", true, "trim silence from the head and tail of each segment")
	noise := flag.Float64("noise", -40, "volume treated as silence (dB)")
	silence := flag.Float64("silence", 0.3, "minimum length treated as silence (seconds)")
	dryRun := flag.Bool("n", false, "detect segments only, do not write files")
	verbose := flag.Bool("v", false, "show ffmpeg and whisper output")
	flag.Parse()

	if flag.NArg() != 1 || *model == "" {
		fmt.Fprintf(os.Stderr, "usage: mp4split -m <model.bin> [options] <movie.mp4>\n")
		flag.PrintDefaults()
		os.Exit(2)
	}

	err := run(flag.Arg(0), *outDir, &transcribe.SplitConfig{
		FFmpeg:            *ffmpegPath,
		Whisper:           *whisperPath,
		Model:             *model,
		Lang:              *lang,
		VADModel:          *vadModel,
		SuppressNonSpeech: *sns,
		KeepContext:       *keepCtx,
		MinDuration:       *minDur,
		MaxGap:            *maxGap,
		Pad:               *pad,
		TrimSilence:       *trim,
		NoiseDB:           *noise,
		MinSilence:        *silence,
		Log:               logWriter(*verbose),
		Progress:          progressPrinter(*verbose),
	}, *dryRun, *dedup, *force)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nerror: %+v\n", err)
		os.Exit(1)
	}
}

// logWriter は -v 指定時のみ ffmpeg/whisper の出力を流す
func logWriter(verbose bool) io.Writer {
	if verbose {
		return os.Stderr
	}
	return nil
}

func run(src, outDir string, cfg *transcribe.SplitConfig, dryRun, dedup, force bool) error {

	if _, err := os.Stat(src); err != nil {
		return xerrors.Errorf("input file: %w", err)
	}

	if outDir == "" {
		//出力先未指定の場合は入力ファイルの隣に「<動画名>_wav」を作る
		outDir = strings.TrimSuffix(src, filepath.Ext(src)) + "_wav"
	}
	if abs, err := filepath.Abs(outDir); err == nil {
		outDir = abs
	}

	fmt.Printf("input : %s\n", src)
	if dryRun {
		fmt.Printf("output: (dry run: nothing is written)\n")
	} else {
		fmt.Printf("output: %s\n", outDir)
	}

	//連番は動画ごとに1から振り直すため、既存の出力が残っていると
	//同じ番号のファイルが並び、時系列も混ざってしまう。
	//whisperに時間をかける前に確認する
	if !dryRun {
		olds, err := existingOutputs(outDir)
		if err != nil {
			return xerrors.Errorf("existingOutputs() error: %w", err)
		}
		if len(olds) > 0 && !force {
			return xerrors.Errorf("output directory already has %d file(s) (%s ...). "+
				"numbering restarts at 00001 for each video, so mixing runs breaks the order. "+
				"use -o for another directory, or -f to replace them", len(olds), olds[0])
		}
		for _, name := range olds {
			err := os.Remove(filepath.Join(outDir, name))
			if err != nil {
				return xerrors.Errorf("os.Remove() error: %w", err)
			}
		}
		if len(olds) > 0 {
			fmt.Printf("removed %d existing file(s) in the output directory\n", len(olds))
		}
	}

	fmt.Printf("detecting segments ... (-v to show whisper output)\n")

	segs, err := transcribe.DetectSegments(cfg, src)
	if err != nil {
		return xerrors.Errorf("transcribe.DetectSegments() error: %w", err)
	}
	fmt.Println()

	if len(segs) == 0 {
		return xerrors.Errorf("no dialogue segments found")
	}

	//無音・BGM部分では直前の台詞がそのまま繰り返されることがある
	if dup := transcribe.CountRepeatedText(segs); dup > 0 {
		if dedup {
			segs = transcribe.DropRepeatedText(segs)
			fmt.Printf("dropped %d segments repeating the previous text\n", dup)
		} else {
			fmt.Printf("warning: %d segments repeat the previous text (-dedup to drop them)\n", dup)
		}
	}

	fmt.Printf("found %d segments\n\n", len(segs))

	if dryRun {
		for i, s := range segs {
			fmt.Printf("  [%05d] %7.2f - %7.2f (%5.2fs) %s\n", i+1, s.Start, s.End, s.Duration(), s.Text)
		}
		fmt.Printf("\ndry run: no files written. remove -n to write them to:\n  %s\n", outDir)
		return nil
	}

	err = os.MkdirAll(outDir, 0755)
	if err != nil {
		return xerrors.Errorf("os.MkdirAll() error: %w", err)
	}

	list := audio.NewListFile(filepath.Join(outDir, "list.tsv"))
	list.Lines = make([]*audio.Transcription, 0, len(segs))

	for i, seg := range segs {

		name := fmt.Sprintf("%05d_%s.wav", i+1, trimRunes(audio.SanitizeFileName(seg.Text), maxNameRunes))
		//テキストが記号のみでサニタイズ後に空になった場合は連番だけにする
		if strings.HasSuffix(name, "_.wav") {
			name = fmt.Sprintf("%05d.wav", i+1)
		}
		path := filepath.Join(outDir, name)

		fmt.Printf("  [%d/%d] %s\n", i+1, len(segs), name)

		wrote, err := transcribe.CutSegment(cfg, src, path, seg)
		if err != nil {
			return xerrors.Errorf("transcribe.CutSegment() error: %w", err)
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
	}

	err = list.Save()
	if err != nil {
		return xerrors.Errorf("ListFile.Save() error: %w", err)
	}

	fmt.Printf("\nwrote %d wav files and list.tsv to:\n  %s\n", len(list.Lines), outDir)
	return nil
}

// trimRunes は文字数（ルーン数）で文字列を切り詰める
func trimRunes(v string, max int) string {
	r := []rune(v)
	if len(r) <= max {
		return v
	}
	return string(r[:max])
}

// stageLabels は処理段階の表示名
var stageLabels = map[string]string{
	transcribe.StageExtract:    "extracting audio",
	transcribe.StageTranscribe: "transcribing",
	transcribe.StageSilence:    "detecting silence",
}

// progressPrinter は処理段階と進捗率を表示する関数を返す。
// 通常は同じ行を上書きし、段階が変わったところで改行して履歴を残す。
func progressPrinter(verbose bool) func(string, int) {

	last := ""

	return func(stage string, percent int) {

		label, ok := stageLabels[stage]
		if !ok {
			label = stage
		}

		line := "  " + label + " ..."
		if percent >= 0 {
			line = fmt.Sprintf("  %s ... %3d%%", label, percent)
		}

		//-v 指定時はwhisperのログと混ざるため上書きせず1行ずつ出す
		if verbose {
			fmt.Println(line)
			last = stage
			return
		}

		if last != "" && stage != last {
			fmt.Println()
		}
		last = stage

		fmt.Printf("\r%-40s", line)
	}
}

// existingOutputs は出力先ディレクトリに残っている前回の出力（*.wav と list.tsv）を返す
func existingOutputs(dir string) ([]string, error) {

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
