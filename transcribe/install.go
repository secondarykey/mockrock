package transcribe

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/secondarykey/mockrock/fetch"
)

// Mockrock が用意する文字起こしのツール一式（managed）。
// whisper.cpp・whisper のモデル・ffmpeg を Base の下にまとめて置き、ほかの場所を汚さない。
// 版はここで固定する。版を上げたら Ready が false になり、準備をやり直すと置き換わる。

const (
	// WhisperBuild は取得する whisper.cpp のビルド（GitHub のリリースのタグ）
	WhisperBuild = "b5907"
	// WhisperModel は取得するモデル（Hugging Face の ggerganov/whisper.cpp）
	WhisperModel = "ggml-large-v3-turbo.bin"
	// FFmpegVersion は取得する ffmpeg の版（gyan.dev の essentials ビルド）
	FFmpegVersion = "9.1"
)

// whisper.cpp のビルドの種類
const (
	VariantCUDA = "cuda"
	VariantCPU  = "cpu"
)

var (
	whisperFiles = map[string]fetch.File{
		VariantCUDA: {
			URL:    "https://github.com/ggml-org/whisper.cpp/releases/download/" + WhisperBuild + "/whisper-bin-win-cuda-12.4.0-x64.zip",
			SHA256: "34f872ce724ca1ff0a4afca481853e5ee74250f8cb22153e499f953562846039",
		},
		VariantCPU: {
			URL:    "https://github.com/ggml-org/whisper.cpp/releases/download/" + WhisperBuild + "/whisper-bin-x64.zip",
			SHA256: "ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b",
		},
	}
	// リビジョンを固定する（main のファイルが差し替わってもハッシュの不一致にしない）
	modelFile = fetch.File{
		URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/" + WhisperModel,
		SHA256: "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69",
	}
	ffmpegFile = fetch.File{
		URL:    "https://github.com/GyanD/codexffmpeg/releases/download/" + FFmpegVersion + "/ffmpeg-" + FFmpegVersion + "-essentials_build.zip",
		SHA256: "b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd",
	}
)

// 準備の段階（SetupProgress.Step）
const (
	StepWhisper = "whisper"
	StepModel   = "whisperModel"
	StepFFmpeg  = "ffmpeg"
)

// SetupProgress は準備の進み具合。Total が 0 以下なら量は分からない
type SetupProgress struct {
	Step  string `json:"step"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// Install は Mockrock が用意するツールの置き場所
type Install struct {
	Base string
}

// installRecord はどこまで準備したか（Base\setup.json）
type installRecord struct {
	Whisper string `json:"whisper"`
	Variant string `json:"variant"`
	Model   string `json:"model"`
	FFmpeg  string `json:"ffmpeg"`
}

// SetupSupported は準備できる環境か（取得するビルドが Windows x64 用のため）
func SetupSupported() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64"
}

// Whisper / Model / FFmpeg は用意したツールのパス
func (in Install) Whisper() string { return filepath.Join(in.Base, "whisper", "whisper-cli.exe") }
func (in Install) Model() string   { return filepath.Join(in.Base, "models", WhisperModel) }
func (in Install) FFmpeg() string  { return filepath.Join(in.Base, "ffmpeg", "ffmpeg.exe") }

func (in Install) recordPath() string { return filepath.Join(in.Base, "setup.json") }

// Ready は今の版で準備が済んでいるか
func (in Install) Ready() bool {
	rec := in.load()
	return rec.Whisper == WhisperBuild && rec.Model == modelFile.SHA256 && rec.FFmpeg == FFmpegVersion &&
		fetch.IsFile(in.Whisper()) && fetch.IsFile(in.Model()) && fetch.IsFile(in.FFmpeg())
}

// Installed は一度でも準備を終えたか（版が古くなったのか、まだ準備していない・途中なのかを分ける）
func (in Install) Installed() bool {
	rec := in.load()
	return rec.Whisper != "" && rec.Model != "" && rec.FFmpeg != ""
}

// Variant は準備した whisper.cpp のビルドの種類（cuda / cpu。未準備なら空）
func (in Install) Variant() string {
	return in.load().Variant
}

func (in Install) load() installRecord {
	var rec installRecord
	if b, err := os.ReadFile(in.recordPath()); err == nil {
		json.Unmarshal(b, &rec)
	}
	return rec
}

func (in Install) save(rec installRecord) error {
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := in.recordPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, in.recordPath())
}

// Setup はツールを準備する（終わるまで戻らない）。cuda なら NVIDIA の GPU で動く whisper.cpp を取得する。
// 済んだ段階は setup.json に記録し、取得の途中で止まったファイルも続きから取るので、
// 止めたり失敗したりしても次は続きから行う。ctx を取り消すと ctx.Err() を返す
func (in Install) Setup(ctx context.Context, cuda bool, progress func(SetupProgress)) error {
	if !SetupSupported() {
		return fmt.Errorf("setup is supported on Windows x64 only")
	}
	if err := os.MkdirAll(in.Base, 0o755); err != nil {
		return err
	}
	rec := in.load()
	downloads := filepath.Join(in.Base, "downloads")
	report := func(step string) func(done, total int64) {
		progress(SetupProgress{Step: step})
		return func(done, total int64) { progress(SetupProgress{Step: step, Done: done, Total: total}) }
	}

	variant := VariantCPU
	if cuda {
		variant = VariantCUDA
	}
	if rec.Whisper != WhisperBuild || rec.Variant != variant || !fetch.IsFile(in.Whisper()) {
		err := fetch.InstallZip(ctx, downloads, StepWhisper, whisperFiles[variant], fetch.ZipOptions{Strip: true},
			filepath.Join(in.Base, "whisper"), report(StepWhisper))
		if err != nil {
			return err
		}
		rec.Whisper, rec.Variant = WhisperBuild, variant
		if err := in.save(rec); err != nil {
			return err
		}
	}

	if rec.Model != modelFile.SHA256 || !fetch.IsFile(in.Model()) {
		if err := os.MkdirAll(filepath.Dir(in.Model()), 0o755); err != nil {
			return err
		}
		if err := fetch.Download(ctx, modelFile, in.Model(), report(StepModel)); err != nil {
			return err
		}
		rec.Model = modelFile.SHA256
		if err := in.save(rec); err != nil {
			return err
		}
	}

	if rec.FFmpeg != FFmpegVersion || !fetch.IsFile(in.FFmpeg()) {
		// 要るのは ffmpeg.exe だけ（ffplay / ffprobe・資料は展開しない）
		opt := fetch.ZipOptions{Strip: true, Only: []string{"bin/ffmpeg.exe", "LICENSE"}}
		tmp := filepath.Join(in.Base, "ffmpeg.unzip")
		if err := fetch.InstallZip(ctx, downloads, StepFFmpeg, ffmpegFile, opt, tmp, report(StepFFmpeg)); err != nil {
			return err
		}
		// bin\ を外して ffmpeg\ に置く
		dst := filepath.Join(in.Base, "ffmpeg")
		os.RemoveAll(dst)
		if err := os.Rename(filepath.Join(tmp, "bin"), dst); err != nil {
			return err
		}
		os.Rename(filepath.Join(tmp, "LICENSE"), filepath.Join(dst, "LICENSE"))
		os.RemoveAll(tmp)
		rec.FFmpeg = FFmpegVersion
		if err := in.save(rec); err != nil {
			return err
		}
	}

	os.Remove(downloads)
	return ctx.Err()
}
