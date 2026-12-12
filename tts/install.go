package tts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/secondarykey/mockrock/fetch"
)

// Mockrock が用意する Irodori-TTS 一式（managed）。
// uv・Irodori-TTS のソース・Python 環境・モデルを Base の下にまとめて置き、ほかの場所を汚さない。
// 版はここで固定する（Irodori-TTS の main は v5 から互換が無く、gradio_app_voicedesign.py も無い）。
// 版を上げたら Ready が false になり、準備をやり直すと置き換わる。

const (
	// IrodoriTag / IrodoriCommit は取得する Irodori-TTS の版（tag v4）
	IrodoriTag    = "v4"
	IrodoriCommit = "f01c08cd40c0afa62a862439a5de12f6dcf62054"
	// UVVersion / GitVersion は取得する uv / MinGit の版
	UVVersion  = "0.13.14"
	GitVersion = "2.56.1.2"
	// ManagedExtra は uv sync --extra に渡す値（NVIDIA GPU 用の PyTorch）
	ManagedExtra = "cu128"
)

var (
	uvFile = fetch.File{
		URL:    "https://github.com/astral-sh/uv/releases/download/" + UVVersion + "/uv-x86_64-pc-windows-msvc.zip",
		SHA256: "6590eab7ee7abf178b34ac8213e3b9ecff61c79c04a4f84cc381481cd0269113",
	}
	gitFile = fetch.File{
		URL:    "https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.2/MinGit-" + GitVersion + "-64-bit.zip",
		SHA256: "e9a9cad9be796c049d2bf709aadb728d85615011675b8e0c67548bda66f30d28",
	}
	// GitHub が作る zip はハッシュが保証されないので、zip のコメントに入るコミットで確かめる
	irodoriFile = fetch.File{URL: "https://github.com/Aratako/Irodori-TTS/archive/" + IrodoriCommit + ".zip"}
)

// modelScript はサーバが初回の生成で取りに行くモデルを先に取得する（生成で急に待たされないように）。
// 本体・コーデックに加え、透かし（silentcipher）のモデルも Hugging Face から取得される
const modelScript = `from huggingface_hub import snapshot_download, hf_hub_download
snapshot_download("` + Model + `", allow_patterns=["model.safetensors", "tokenizer/*"])
hf_hub_download("Aratako/Semantic-DACVAE-Japanese-32dim", "weights.pth")
snapshot_download("sony/silentcipher")
`

// 準備の段階（SetupProgress.Step）
const (
	StepGPU     = "gpu"
	StepGit     = "git"
	StepUV      = "uv"
	StepIrodori = "irodori"
	StepSync    = "sync"
	StepModel   = "model"
	StepClean   = "clean"
)

// SetupProgress は準備の進み具合。Total が 0 なら量は分からない（uv の実行など）
type SetupProgress struct {
	Step  string `json:"step"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// ErrNoGPU は NVIDIA の GPU が見つからない（生成は cuda 固定なので準備しない）
var ErrNoGPU = errors.New("NVIDIA GPU not found")

// Install は Mockrock が用意する環境の置き場所
type Install struct {
	Base string
}

// installRecord はどこまで準備したか（Base\setup.json）
type installRecord struct {
	UV      string `json:"uv"`
	Git     string `json:"git,omitempty"`
	Irodori string `json:"irodori"`
	Extra   string `json:"extra"`
	Synced  bool   `json:"synced"`
	Model   bool   `json:"model"`
}

// SetupSupported は準備できる環境か（取得する uv・MinGit が Windows x64 用のため）
func SetupSupported() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64"
}

// Dir は Irodori-TTS のソースと .venv の置き場所
func (in Install) Dir() string { return filepath.Join(in.Base, "irodori") }

func (in Install) uvPath() string     { return filepath.Join(in.Base, "uv", "uv.exe") }
func (in Install) gitDir() string     { return filepath.Join(in.Base, "git") }
func (in Install) recordPath() string { return filepath.Join(in.Base, "setup.json") }

// Env は uv・Python・Hugging Face の置き場所を Base の下に向ける環境変数
func (in Install) Env() []string {
	env := []string{
		"UV_PYTHON_INSTALL_DIR=" + filepath.Join(in.Base, "python"),
		"UV_CACHE_DIR=" + filepath.Join(in.Base, "cache"),
		// PC に入っている Python は使わない（版の違いで動かないことがあるため）
		"UV_PYTHON_PREFERENCE=only-managed",
		// 入れた Python を ~/.local/bin やレジストリに登録しない（Base の外を書き換えない）
		"UV_PYTHON_INSTALL_BIN=0",
		"UV_PYTHON_INSTALL_REGISTRY=0",
		"HF_HOME=" + filepath.Join(in.Base, "hf"),
		"HF_HUB_DISABLE_SYMLINKS_WARNING=1",
	}
	// git が無い PC のために取得した MinGit（依存の silentcipher を git から取るのに要る）
	if cmd := filepath.Join(in.gitDir(), "cmd"); fetch.IsFile(filepath.Join(cmd, "git.exe")) {
		env = append(env, "PATH="+cmd+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return env
}

// Config はこの環境でサーバを起動する指定を返す
func (in Install) Config(host string, port int) ServerConfig {
	return ServerConfig{Dir: in.Dir(), UV: in.uvPath(), Extra: ManagedExtra, Host: host, Port: port, Env: in.Env()}
}

// Ready は今の版で準備が済んでいるか
func (in Install) Ready() bool {
	rec := in.load()
	return rec.UV == UVVersion && rec.Irodori == IrodoriCommit && rec.Extra == ManagedExtra &&
		rec.Synced && rec.Model &&
		fetch.IsFile(in.uvPath()) && fetch.IsFile(filepath.Join(in.Dir(), ServerScript))
}

// Installed は一度でも準備を終えたか（版が古くなったのか、まだ準備していない・途中なのかを分ける）
func (in Install) Installed() bool {
	rec := in.load()
	return rec.Irodori != "" && rec.Model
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

// DetectGPU は NVIDIA の GPU 名を返す（nvidia-smi が使えなければ ok=false）
func DetectGPU() (name string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=name", "--format=csv,noheader")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	name = strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	return name, name != ""
}

// Setup は Install を準備する。すぐに戻り、準備の間は StateSettingUp になる。
// 終わると StateStopped に戻る（失敗したときは OnState の err に理由が入る。ctx の取り消しはエラーにしない）。
// 済んだ段階は setup.json に記録するので、止めたり失敗したりしても次は続きから行う
func (s *Server) Setup(ctx context.Context, in Install, progress func(SetupProgress)) error {
	if !SetupSupported() {
		return fmt.Errorf("setup is supported on Windows x64 only")
	}
	s.mu.Lock()
	if s.proc != nil || s.state != StateStopped {
		s.mu.Unlock()
		return fmt.Errorf("server is %s", s.state)
	}
	s.state = StateSettingUp
	s.mu.Unlock()
	if s.OnState != nil {
		s.OnState(StateSettingUp, nil)
	}

	go func() {
		err := s.setup(ctx, in, progress)
		switch {
		case err == nil:
			s.log("[mockrock] setup: done")
			s.setState(StateStopped, nil)
		case ctx.Err() != nil:
			s.log("[mockrock] setup: canceled")
			s.setState(StateStopped, nil)
		default:
			s.log("[mockrock] setup: failed: " + err.Error())
			s.setState(StateStopped, err)
		}
	}()
	return nil
}

func (s *Server) setup(ctx context.Context, in Install, progress func(SetupProgress)) error {

	step := func(name string) {
		s.log("[mockrock] setup: " + name)
		progress(SetupProgress{Step: name})
	}

	if err := os.MkdirAll(in.Base, 0o755); err != nil {
		return err
	}
	rec := in.load()

	step(StepGPU)
	gpu, ok := DetectGPU()
	if !ok {
		return ErrNoGPU
	}
	s.log("[mockrock] gpu: " + gpu)

	// git は PC にあればそれを使う
	if _, err := exec.LookPath("git"); err != nil && (rec.Git != GitVersion || !fetch.IsFile(filepath.Join(in.gitDir(), "cmd", "git.exe"))) {
		step(StepGit)
		if err := fetchZip(ctx, in, StepGit, gitFile, fetch.ZipOptions{}, in.gitDir(), progress); err != nil {
			return err
		}
		rec.Git = GitVersion
		if err := in.save(rec); err != nil {
			return err
		}
	}

	if rec.UV != UVVersion || !fetch.IsFile(in.uvPath()) {
		step(StepUV)
		if err := fetchZip(ctx, in, StepUV, uvFile, fetch.ZipOptions{}, filepath.Join(in.Base, "uv"), progress); err != nil {
			return err
		}
		rec.UV = UVVersion
		if err := in.save(rec); err != nil {
			return err
		}
	}

	if rec.Irodori != IrodoriCommit || !fetch.IsFile(filepath.Join(in.Dir(), ServerScript)) {
		step(StepIrodori)
		// 置き換えると .venv も無くなるので、依存は入れ直す
		rec.Synced = false
		if err := fetchZip(ctx, in, StepIrodori, irodoriFile, fetch.ZipOptions{Commit: IrodoriCommit, Strip: true}, in.Dir(), progress); err != nil {
			return err
		}
		rec.Irodori = IrodoriCommit
		if err := in.save(rec); err != nil {
			return err
		}
	}

	cfg := in.Config(DefaultHost, DefaultPort)
	if !rec.Synced || rec.Extra != ManagedExtra {
		step(StepSync)
		// --frozen: uv.lock をそのまま使う（uv の版の違いで書き換えない）
		if err := s.runWait(ctx, cfg, "sync", "--frozen", "--extra", ManagedExtra); err != nil {
			return err
		}
		rec.Synced, rec.Extra = true, ManagedExtra
		if err := in.save(rec); err != nil {
			return err
		}
	}

	if !rec.Model {
		step(StepModel)
		if err := s.runWait(ctx, cfg, "run", "--no-sync", "python", "-c", modelScript); err != nil {
			return err
		}
		rec.Model = true
		if err := in.save(rec); err != nil {
			return err
		}
	}

	// 入れ終わった依存のキャッシュ（PyTorch などで数 GB）は要らないので片付ける。
	// 前回 sync の後で止めた場合も残っているので、あれば片付ける
	if _, err := os.Stat(filepath.Join(in.Base, "cache")); err == nil {
		step(StepClean)
		if err := s.runWait(ctx, cfg, "cache", "clean"); err != nil {
			return err
		}
	}
	return nil
}

// fetchZip は zip を取得して dst に展開する（進み具合は step として知らせる）
func fetchZip(ctx context.Context, in Install, step string, f fetch.File, opt fetch.ZipOptions, dst string, progress func(SetupProgress)) error {
	return fetch.InstallZip(ctx, filepath.Join(in.Base, "downloads"), step, f, opt, dst, func(done, total int64) {
		progress(SetupProgress{Step: step, Done: done, Total: total})
	})
}
