package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/secondarykey/mockrock/transcribe"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type TranscribeConfig struct {
	// Managed なら Mockrock が用意した whisper.cpp・モデル・ffmpeg を使う（Whisper / Model と
	// 動画の取り込みの ffmpeg の指定は使わない）
	Managed bool   `json:"managed"`
	Whisper string `json:"whisper"`
	Model   string `json:"model"`
	Lang    string `json:"lang"`
}

// tools は実際に使う whisper・モデル・ffmpeg のパス
type tools struct {
	whisper, model, ffmpeg string
}

type TranscribeService struct {
	fileSvc *FileService
	// settings の transcribe に保存する。一度設定すれば次回起動時も使える
	settings *Settings
	config   TranscribeConfig
	stopped  atomic.Bool
	running  atomic.Bool

	// install は Mockrock が用意するツールの置き場所
	install transcribe.Install
	// settingUp はツールの準備中。その間は文字起こし・動画の取り込みを始めない
	settingUp   atomic.Bool
	mu          sync.Mutex
	setupCancel context.CancelFunc

	// detectGPU は NVIDIA の GPU 名を返す（VoiceService と共有。無ければ空）
	detectGPU func() string
	// splitting は動画の取り込み中か（その間はツールを入れ替えない）
	splitting func() bool
}

func NewTranscribeService(fileSvc *FileService, settings *Settings) *TranscribeService {
	s := &TranscribeService{
		fileSvc:  fileSvc,
		settings: settings,
		config: TranscribeConfig{
			Lang: "ja",
		},
	}
	if cache, err := os.UserCacheDir(); err == nil {
		s.install = transcribe.Install{Base: filepath.Join(cache, "mockrock", "tools")}
	}
	// 初めて使うなら Mockrock が用意する。以前から使っていれば（設定がある）自分で用意したものを使い続ける
	s.config.Managed = !settings.Has("transcribe") && transcribe.SetupSupported()
	// 壊れていても既定値で動けるので、ログに残すだけにする
	if err := settings.Load("transcribe", &s.config); err != nil {
		log.Print(err)
	}
	// 以前の既定値（PATH から探す名前）は、空（自動）と同じ扱いにする
	if s.config.Whisper == defaultWhisper {
		s.config.Whisper = ""
	}
	return s
}

// tools は実際に使うツールと、足りないもの（Missing*）を返す。
// 自分で用意したものなら、指定したファイルが実際にあるかまで確かめる
func (s *TranscribeService) tools() (tools, []string) {
	cfg := s.config
	if cfg.Managed {
		if s.settingUp.Load() || !s.install.Ready() {
			return tools{}, []string{MissingSetup}
		}
		return tools{whisper: s.install.Whisper(), model: s.install.Model(), ffmpeg: s.install.FFmpeg()}, nil
	}
	var missing []string
	whisper := resolveExe(cfg.Whisper, defaultWhisper)
	if whisper == "" {
		missing = append(missing, MissingWhisper)
	}
	if !fileExists(cfg.Model) {
		missing = append(missing, MissingModel)
	}
	return tools{whisper: whisper, model: cfg.Model}, missing
}

// readyTools は文字起こしに使うツールを返す。足りなければ理由のエラー
func (s *TranscribeService) readyTools() (tools, error) {
	tl, missing := s.tools()
	if len(missing) == 0 {
		return tl, nil
	}
	switch missing[0] {
	case MissingSetup:
		if s.settingUp.Load() {
			return tl, errorT("go.error.toolsSettingUp")
		}
		return tl, errorT("go.error.toolsNotReady")
	case MissingWhisper:
		return tl, errorT("go.error.whisperNotFound")
	default:
		if s.config.Model == "" {
			return tl, errorT("go.error.modelPathRequired")
		}
		return tl, errorT("go.error.modelNotFound")
	}
}

// ResolvedWhisper は実際に使う whisper-cli のパス（設定画面の表示用。見つからなければ空）
func (s *TranscribeService) ResolvedWhisper() string {
	if s.config.Managed {
		return s.install.Whisper()
	}
	return resolveExe(s.config.Whisper, defaultWhisper)
}

// GetReadiness は文字起こしを始められるか（できなければフロントは「未準備」を出し、押すと設定画面を開く）
func (s *TranscribeService) GetReadiness() Readiness {
	_, missing := s.tools()
	return newReadiness(missing...)
}

// ToolsStatus は Mockrock が用意するツールの状態（設定画面の表示用）
type ToolsStatus struct {
	Supported bool   `json:"supported"`
	Ready     bool   `json:"ready"`
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Version   string `json:"version"`
	Dir       string `json:"dir"`
	FFmpeg    string `json:"ffmpeg"`
}

func (s *TranscribeService) GetToolsStatus() ToolsStatus {
	version := transcribe.WhisperBuild
	if v := s.install.Variant(); v != "" {
		version += " / " + strings.ToUpper(v)
	}
	return ToolsStatus{
		Supported: transcribe.SetupSupported() && s.install.Base != "",
		Ready:     s.install.Ready(),
		Installed: s.install.Installed(),
		Running:   s.settingUp.Load(),
		Version:   version,
		Dir:       s.install.Base,
		FFmpeg:    s.install.FFmpeg(),
	}
}

// SetupTools はツールの準備をバックグラウンドで始める。進み具合は tools-setup-progress、
// 終わりは tools-setup-state（running が false。失敗なら error）で知らせる
func (s *TranscribeService) SetupTools() error {
	if s.install.Base == "" || !transcribe.SetupSupported() {
		return errorT("go.error.setupUnsupported")
	}
	if s.running.Load() || (s.splitting != nil && s.splitting()) {
		return errorT("go.error.toolsBusy")
	}
	if !s.settingUp.CompareAndSwap(false, true) {
		return errorT("go.error.alreadyRunning")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.setupCancel = cancel
	s.mu.Unlock()

	app := application.Get()
	app.Event.Emit("tools-setup-state", map[string]any{"running": true})
	emitReadiness()
	go func() {
		defer cancel()
		cuda := s.detectGPU != nil && s.detectGPU() != ""
		err := s.install.Setup(ctx, cuda, func(p transcribe.SetupProgress) {
			app.Event.Emit("tools-setup-progress", p)
		})
		s.mu.Lock()
		s.setupCancel = nil
		s.mu.Unlock()
		s.settingUp.Store(false)
		state := map[string]any{"running": false}
		// 止めたのはエラーにしない
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Print(err)
			state["error"] = err.Error()
		}
		app.Event.Emit("tools-setup-state", state)
		emitReadiness()
	}()
	return nil
}

// CancelToolsSetup はツールの準備を止める（取得の途中のファイルは次の準備で続きから取る）
func (s *TranscribeService) CancelToolsSetup() {
	s.mu.Lock()
	cancel := s.setupCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *TranscribeService) ServiceShutdown() error {
	s.CancelToolsSetup()
	return nil
}

// SetConfig は設定を反映し、変わっていれば保存する
func (s *TranscribeService) SetConfig(cfg TranscribeConfig) error {
	if cfg == s.config {
		return nil
	}
	s.config = cfg
	emitReadiness()
	return s.settings.Save("transcribe", cfg)
}

func (s *TranscribeService) GetConfig() TranscribeConfig {
	return s.config
}

func (s *TranscribeService) TranscribeOne(index int) (string, error) {
	tl, err := s.readyTools()
	if err != nil {
		return "", err
	}
	dir, names := s.fileSvc.fileNames()
	if names == nil {
		return "", errorT("go.error.noDirectory")
	}
	if index < 0 || index >= len(names) {
		return "", errorT("go.error.indexOutOfRange")
	}

	oggPath := filepath.Join(dir, names[index])

	cfg := &transcribe.Config{
		Whisper: tl.whisper,
		Model:   tl.model,
		Lang:    s.config.Lang,
	}

	text, err := transcribe.TranscribeFile(cfg, oggPath)
	if err != nil {
		return "", err
	}

	s.fileSvc.setText(index, names[index], text)
	return text, nil
}

func (s *TranscribeService) TranscribeFrom(startIndex int) error {
	tl, err := s.readyTools()
	if err != nil {
		return err
	}
	dir, names := s.fileSvc.fileNames()
	if names == nil {
		return errorT("go.error.noDirectory")
	}
	if s.running.Load() {
		return errorT("go.error.alreadyRunning")
	}

	if startIndex < 0 || startIndex >= len(names) {
		startIndex = 0
	}

	s.running.Store(true)
	s.stopped.Store(false)

	total := len(names)

	cfg := &transcribe.Config{
		Whisper: tl.whisper,
		Model:   tl.model,
		Lang:    s.config.Lang,
	}

	go func() {
		defer s.running.Store(false)

		app := application.Get()
		for i := startIndex; i < total; i++ {
			name := names[i]
			if s.stopped.Load() {
				app.Event.Emit("transcribe-progress", map[string]any{
					"index":  i,
					"total":  total,
					"file":   name,
					"status": "stopped",
				})
				break
			}

			app.Event.Emit("transcribe-progress", map[string]any{
				"index":  i,
				"total":  total,
				"file":   name,
				"status": "processing",
			})

			oggPath := filepath.Join(dir, name)
			text, err := transcribe.TranscribeFile(cfg, oggPath)
			if err != nil {
				app.Event.Emit("transcribe-progress", map[string]any{
					"index":  i,
					"total":  total,
					"file":   name,
					"status": "error",
					"error":  err.Error(),
				})
				continue
			}

			s.fileSvc.setText(i, name, text)
			app.Event.Emit("transcribe-progress", map[string]any{
				"index":  i,
				"total":  total,
				"file":   name,
				"status": "done",
				"text":   text,
			})
		}

		s.fileSvc.Save()
		app.Event.Emit("transcribe-complete", nil)
	}()

	return nil
}

func (s *TranscribeService) StopTranscribe() {
	s.stopped.Store(true)
}

func (s *TranscribeService) SelectModelFile(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	dlg := application.Get().Dialog.OpenFile().AttachToWindow(owner)
	dlg.AddFilter(T("go.filter.whisperModel"), "*.bin")
	return dialogPath(dlg.PromptForSingleSelection())
}

func (s *TranscribeService) SelectWhisperBinary(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	dlg := application.Get().Dialog.OpenFile().AttachToWindow(owner)
	dlg.AddFilter(T("go.filter.executable"), "*.exe")
	return dialogPath(dlg.PromptForSingleSelection())
}
