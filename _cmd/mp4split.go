package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/secondarykey/mockrock/split"
	"github.com/secondarykey/mockrock/transcribe"
	"golang.org/x/xerrors"
)

// mp4split はMP4等の動画から台詞のある区間だけをWAVとして切り出すツール。
//
//	go run _cmd/mp4split.go -m <model.bin> [options] <movie.mp4>
//
// whisperのタイムスタンプ付き結果(-oj)を台詞区間として扱い、
// 各区間をffmpegで切り出した上で list.tsv（デスクトップアプリと同じ形式）を書き出す。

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
	seq := flag.Bool("seq", false, "use a sequential number as the filename prefix instead of the position in the video")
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

	cfg := &split.Config{
		Detect: transcribe.SplitConfig{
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
		},
		Seq:   *seq,
		Dedup: *dedup,
		Force: *force,
	}

	err := run(cfg, flag.Arg(0), *outDir, *dryRun)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nerror: %+v\n", err)
		os.Exit(1)
	}
}

func run(cfg *split.Config, src, outDir string, dryRun bool) error {

	if outDir == "" {
		outDir = split.DefaultOutDir(src)
	}

	fmt.Printf("input : %s\n", src)
	if dryRun {
		fmt.Printf("output: (dry run: nothing is written)\n")
	} else {
		fmt.Printf("output: %s\n", outDir)
	}
	fmt.Printf("detecting segments ... (-v to show whisper output)\n")

	if dryRun {
		segs, repeated, err := split.Detect(cfg, src)
		if err != nil {
			return xerrors.Errorf("split.Detect() error: %w", err)
		}
		fmt.Println()
		reportRepeated(repeated, cfg.Dedup)
		fmt.Printf("found %d segments\n\n", len(segs))

		for _, s := range segs {
			fmt.Printf("  [%s] %7.2f - %7.2f (%5.2fs) %s\n",
				split.TimePrefix(s.Start), s.Start, s.End, s.Duration(), s.Text)
		}
		fmt.Printf("\ndry run: no files written. remove -n to write them to:\n  %s\n", outDir)
		return nil
	}

	cfg.OnWrite = func(index, total int, name string) {
		if index == 0 {
			fmt.Println()
		}
		fmt.Printf("  [%d/%d] %s\n", index+1, total, name)
	}

	res, err := split.Run(cfg, src, outDir)
	if err != nil {
		return xerrors.Errorf("split.Run() error: %w", err)
	}

	if res.Removed > 0 {
		fmt.Printf("removed %d existing file(s) in the output directory\n", res.Removed)
	}
	reportRepeated(res.Repeated, cfg.Dedup)

	fmt.Printf("\nwrote %d wav files and list.tsv to:\n  %s\n", len(res.Clips), res.OutDir)
	return nil
}

// reportRepeated は直前と同一テキストだった区間の件数を知らせる
func reportRepeated(n int, dedup bool) {
	if n == 0 {
		return
	}
	if dedup {
		fmt.Printf("dropped %d segments repeating the previous text\n", n)
		return
	}
	fmt.Printf("warning: %d segments repeat the previous text (-dedup to drop them)\n", n)
}

// logWriter は -v 指定時のみ ffmpeg/whisper の出力を流す
func logWriter(verbose bool) io.Writer {
	if verbose {
		return os.Stderr
	}
	return nil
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
