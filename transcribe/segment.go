package transcribe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultFFmpeg  = "ffmpeg"
	defaultWhisper = "whisper-cli"
	defaultLang    = "ja"

	//無音判定のデフォルト値
	defaultNoiseDB    = -40.0
	defaultMinSilence = 0.3
)

// Segment はwhisperが検出した台詞1区間を表す
type Segment struct {
	Start float64 //開始位置（秒）
	End   float64 //終了位置（秒）
	Text  string  //その区間の文字起こし結果
}

// Duration は区間の長さ（秒）を返す
func (s Segment) Duration() float64 {
	return s.End - s.Start
}

// SplitConfig は動画・音声から台詞区間を切り出す際の設定
type SplitConfig struct {
	FFmpeg  string //ffmpegの実行パス（空なら"ffmpeg"）
	Whisper string //whisper-cliの実行パス（空なら"whisper-cli"）
	Model   string //ggmlモデルのパス（必須）
	Lang    string //言語コード（空なら"ja"）

	//VADModel を指定するとwhisper側のVAD(silero)を有効にする。
	//無音・BGMのみの区間で発生する hallucination を抑えたい場合に使う
	VADModel string
	//SuppressNonSpeech は非発話トークンを抑制する(-sns)
	SuppressNonSpeech bool
	//KeepContext を有効にすると直前の認識結果を次の窓へ引き継ぐ（whisperの既定動作）。
	//無効時は -mc 0 を渡し、無音・BGM部分で直前の台詞が繰り返されるのを抑える
	KeepContext bool

	MinDuration float64 //これより短い区間は捨てる（秒、0なら捨てない）
	MaxGap      float64 //間隔がこれ以下の隣接区間を結合する（秒、0以下なら結合しない）
	Pad         float64 //切り出し時に前後へ付ける余白（秒）

	//TrimSilence を有効にすると、区間の前後に含まれる無音を削る
	TrimSilence bool
	NoiseDB     float64 //無音とみなす音量（dB、0なら-40）
	MinSilence  float64 //無音として扱う最短の長さ（秒、0なら0.3）

	//Log が非nilならffmpeg/whisperの標準エラー出力をそのまま流す（デバッグ用）
	Log io.Writer

	//Ctx が非nilなら ffmpeg / whisper の実行をこのコンテキストで打ち切れる
	Ctx context.Context

	//Progress が非nilなら処理段階と進捗率を通知する。
	//percentは0-100で、進捗が取れない段階では-1を渡す
	Progress func(stage string, percent int)
}

// 処理段階
const (
	StageExtract    = "extract"    //音声の取り出し
	StageTranscribe = "transcribe" //whisperによる文字起こし
	StageSilence    = "silence"    //無音検出
)

func (c *SplitConfig) ctx() context.Context {
	if c.Ctx == nil {
		return context.Background()
	}
	return c.Ctx
}

func (c *SplitConfig) progress(stage string, percent int) {
	if c.Progress == nil {
		return
	}
	c.Progress(stage, percent)
}

func (c *SplitConfig) ffmpeg() string {
	if c.FFmpeg == "" {
		return defaultFFmpeg
	}
	return c.FFmpeg
}

func (c *SplitConfig) whisper() string {
	if c.Whisper == "" {
		return defaultWhisper
	}
	return c.Whisper
}

func (c *SplitConfig) lang() string {
	if c.Lang == "" {
		return defaultLang
	}
	return c.Lang
}

func (c *SplitConfig) noiseDB() float64 {
	if c.NoiseDB == 0 {
		return defaultNoiseDB
	}
	return c.NoiseDB
}

func (c *SplitConfig) minSilence() float64 {
	if c.MinSilence <= 0 {
		return defaultMinSilence
	}
	return c.MinSilence
}

// DetectSegments はメディアファイル（MP4等）から台詞区間の一覧を取得する。
// ffmpegで16kHzモノラルのWAVへ変換し、whisperのタイムスタンプ付き結果を区間として返す。
func DetectSegments(cfg *SplitConfig, mediaPath string) ([]Segment, error) {

	if cfg.Model == "" {
		return nil, fmt.Errorf("model path is required")
	}

	tmpDir, err := os.MkdirTemp("", "mockrock-split-")
	if err != nil {
		return nil, fmt.Errorf("tmpdir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	wavPath := filepath.Join(tmpDir, "source.wav")
	cfg.progress(StageExtract, -1)
	err = ExtractAudio(cfg, mediaPath, wavPath)
	if err != nil {
		return nil, fmt.Errorf("extract: %w", err)
	}

	cfg.progress(StageTranscribe, 0)
	segs, err := whisperSegments(cfg, wavPath, filepath.Join(tmpDir, "result"))
	if err != nil {
		return nil, fmt.Errorf("whisper: %w", err)
	}

	if cfg.TrimSilence {
		cfg.progress(StageSilence, -1)
		silences, err := DetectSilence(cfg, wavPath, cfg.noiseDB(), cfg.minSilence())
		if err != nil {
			return nil, fmt.Errorf("silencedetect: %w", err)
		}
		segs = TrimToSpeech(segs, silences)
	}

	return MergeSegments(segs, cfg.MaxGap, cfg.MinDuration), nil
}

// ExtractAudio はメディアファイルの音声をwhisper用のWAV（16kHz/モノラル/16bit）へ変換する
func ExtractAudio(cfg *SplitConfig, src, dst string) error {
	args := []string{
		"-y",
		"-i", src,
		"-vn",
		"-ac", "1",
		"-ar", strconv.Itoa(whisperSampleRate),
		"-c:a", "pcm_s16le",
		dst,
	}
	return runFFmpeg(cfg, args)
}

// CutSegment はsrcのseg区間をWAVとしてdstへ書き出す。
// cfg.Pad が指定されている場合は前後に余白を付ける（開始位置は0未満にならない）。
// 音質を落とさないよう、変換済みWAVではなく元ファイルから切り出す。
// 戻り値は実際に書き出した区間。
func CutSegment(cfg *SplitConfig, src, dst string, seg Segment) (Range, error) {

	start := seg.Start - cfg.Pad
	if start < 0 {
		start = 0
	}
	//終端はファイル末尾を超えてもffmpeg側でEOFとして扱われる
	dur := (seg.End + cfg.Pad) - start
	if dur <= 0 {
		return Range{}, fmt.Errorf("invalid segment: %.3f-%.3f", seg.Start, seg.End)
	}

	args := []string{
		"-y",
		//-ss を入力前に置くと高速シークになる（再エンコード時は正確にシークされる）
		"-ss", formatSec(start),
		"-t", formatSec(dur),
		"-i", src,
		"-vn",
		"-c:a", "pcm_s16le",
		dst,
	}
	err := runFFmpeg(cfg, args)
	if err != nil {
		return Range{}, err
	}
	return Range{Start: start, End: start + dur}, nil
}

// MergeSegments は空文字の区間を除き、maxGap以下の間隔で並ぶ区間を結合した上で、
// minDurationに満たない区間を取り除く
func MergeSegments(segs []Segment, maxGap, minDuration float64) []Segment {

	work := make([]Segment, 0, len(segs))
	for _, s := range segs {
		s.Text = strings.TrimSpace(s.Text)
		if s.Text == "" {
			continue
		}
		if s.End <= s.Start {
			continue
		}
		work = append(work, s)
	}

	sort.SliceStable(work, func(i, j int) bool {
		return work[i].Start < work[j].Start
	})

	rtn := make([]Segment, 0, len(work))
	for _, s := range work {
		if maxGap > 0 && len(rtn) > 0 {
			last := &rtn[len(rtn)-1]
			if s.Start-last.End <= maxGap {
				last.End = s.End
				last.Text = strings.TrimSpace(last.Text + " " + s.Text)
				continue
			}
		}
		rtn = append(rtn, s)
	}

	if minDuration > 0 {
		filtered := rtn[:0]
		for _, s := range rtn {
			if s.Duration() < minDuration {
				continue
			}
			filtered = append(filtered, s)
		}
		rtn = filtered
	}

	return rtn
}

// whisperJSON は whisper-cli -oj が出力するJSONのうち、区間検出に使う部分
type whisperJSON struct {
	Transcription []struct {
		Offsets struct {
			From int64 `json:"from"` //ミリ秒
			To   int64 `json:"to"`
		} `json:"offsets"`
		Text string `json:"text"`
	} `json:"transcription"`
}

// whisperSegments はwhisper-cliをJSON出力で実行し、タイムスタンプ付きの結果を返す。
// outBaseは拡張子を除いた出力パスで、whisperが".json"を付与する。
func whisperSegments(cfg *SplitConfig, wavPath, outBase string) ([]Segment, error) {

	args := []string{
		"-m", cfg.Model,
		"-f", wavPath,
		"-l", cfg.lang(),
		"-oj",
		"-of", outBase,
		"-np",
		"-pp", //進捗を標準エラーへ出力させる
	}
	if !cfg.KeepContext {
		//直前の認識結果を引き継がせない（繰り返しの hallucination 抑制）
		args = append(args, "-mc", "0")
	}
	if cfg.SuppressNonSpeech {
		args = append(args, "-sns")
	}
	if cfg.VADModel != "" {
		args = append(args, "--vad", "-vm", cfg.VADModel)
	}

	cmd := exec.CommandContext(cfg.ctx(), cfg.whisper(), args...)
	pipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}

	//進捗行を拾いつつ、エラー時の内容表示用に出力を保持する
	var out bytes.Buffer
	sc := bufio.NewScanner(pipe)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if cfg.Log != nil {
			fmt.Fprintln(cfg.Log, line)
		}
		out.WriteString(line)
		out.WriteByte('\n')

		m := progressLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if v, err := strconv.Atoi(m[1]); err == nil {
			cfg.progress(StageTranscribe, v)
		}
	}

	err = cmd.Wait()
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, tailLines(out.String(), 10))
	}

	buf, err := os.ReadFile(outBase + ".json")
	if err != nil {
		return nil, fmt.Errorf("read json: %w", err)
	}

	var res whisperJSON
	err = json.Unmarshal(buf, &res)
	if err != nil {
		return nil, fmt.Errorf("parse json: %w", err)
	}

	segs := make([]Segment, 0, len(res.Transcription))
	for _, t := range res.Transcription {
		segs = append(segs, Segment{
			Start: float64(t.Offsets.From) / 1000,
			End:   float64(t.Offsets.To) / 1000,
			Text:  strings.TrimSpace(t.Text),
		})
	}
	return segs, nil
}

// tailLines は文字列の末尾n行を返す（エラー表示用）
func tailLines(v string, n int) string {
	lines := strings.Split(strings.TrimSpace(v), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func runFFmpeg(cfg *SplitConfig, args []string) error {

	args = append(args, "-loglevel", "error")

	cmd := exec.CommandContext(cfg.ctx(), cfg.ffmpeg(), args...)
	var stderr bytes.Buffer
	if cfg.Log != nil {
		cmd.Stderr = io.MultiWriter(cfg.Log, &stderr)
	} else {
		cmd.Stderr = &stderr
	}
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func formatSec(v float64) string {
	return strconv.FormatFloat(v, 'f', 3, 64)
}

// Range は時間の区間（秒）を表す
type Range struct {
	Start float64
	End   float64
}

// progressLine は whisper-cli が -pp で出力する進捗行から値を取り出す
var progressLine = regexp.MustCompile(`progress *= *([0-9]+)%`)

// silenceLine はffmpegのsilencedetectが出力する行から値を取り出す
var silenceLine = regexp.MustCompile(`silence_(start|end):\s*(-?[0-9.]+)`)

// DetectSilence はffmpegのsilencedetectで無音区間の一覧を取得する。
// noiseDB は無音とみなす音量(dB)、minDuration は無音として扱う最短の長さ（秒）。
func DetectSilence(cfg *SplitConfig, wavPath string, noiseDB, minDuration float64) ([]Range, error) {

	filter := fmt.Sprintf("silencedetect=noise=%sdB:d=%s",
		strconv.FormatFloat(noiseDB, 'f', -1, 64), formatSec(minDuration))

	//silencedetectの結果はinfoレベルで標準エラーへ出るためrunFFmpeg()は使わない
	cmd := exec.CommandContext(cfg.ctx(), cfg.ffmpeg(), "-i", wavPath, "-af", filter, "-f", "null", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}

	var rtn []Range
	for _, line := range strings.Split(stderr.String(), "\n") {
		m := silenceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		if m[1] == "start" {
			rtn = append(rtn, Range{Start: v, End: math.MaxFloat64})
			continue
		}
		if len(rtn) == 0 {
			continue
		}
		rtn[len(rtn)-1].End = v
	}
	return rtn, nil
}

// TrimToSpeech は各区間の前後に含まれる無音を削る。
// whisperのタイムスタンプは長い無音の後で開始位置が手前に伸びやすいため、
// 実際の発話位置まで内側へ詰める。区間全体が無音だった場合（無音部分に対する
// hallucination）はその区間を捨てる。
func TrimToSpeech(segs []Segment, silences []Range) []Segment {

	rtn := make([]Segment, 0, len(segs))
	for _, s := range segs {
		for _, sil := range silences {
			//開始位置が無音の中にある場合は無音の終わりまで進める
			if sil.Start <= s.Start && s.Start < sil.End {
				s.Start = sil.End
			}
			//終了位置が無音の中にある場合は無音の始まりまで戻す
			if sil.Start < s.End && s.End <= sil.End {
				s.End = sil.Start
			}
		}
		if s.End <= s.Start {
			continue
		}
		rtn = append(rtn, s)
	}
	return rtn
}

// CountRepeatedText は直前の区間とテキストが完全に一致する区間の数を返す
func CountRepeatedText(segs []Segment) int {
	n := 0
	for i := 1; i < len(segs); i++ {
		if segs[i].Text == segs[i-1].Text {
			n++
		}
	}
	return n
}

// DropRepeatedText は直前の区間とテキストが完全に一致する区間を取り除く。
// 無音やBGMだけの区間に対して直前の台詞が繰り返されるhallucinationの後始末に使う。
func DropRepeatedText(segs []Segment) []Segment {
	rtn := make([]Segment, 0, len(segs))
	for _, s := range segs {
		if len(rtn) > 0 && rtn[len(rtn)-1].Text == s.Text {
			continue
		}
		rtn = append(rtn, s)
	}
	return rtn
}
