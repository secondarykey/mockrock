package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/secondarykey/mockrock/split"
	"github.com/secondarykey/mockrock/transcribe"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// SplitConfig は動画切り出しの設定（whisperの設定はTranscribeServiceのものを使う）
type SplitConfig struct {
	FFmpeg      string  `json:"ffmpeg"`
	Pad         float64 `json:"pad"`
	MinDuration float64 `json:"minDuration"`
	Dedup       bool    `json:"dedup"`
	Seq         bool    `json:"seq"`
}

// SplitResult は切り出し完了時にフロントへ返す内容
type SplitResult struct {
	OutDir   string `json:"outDir"`
	Count    int    `json:"count"`
	Repeated int    `json:"repeated"`
}

// SplitService はMP4等の動画から台詞区間をWAVとして切り出す
type SplitService struct {
	transcribeSvc *TranscribeService

	// settings の split に保存する
	settings *Settings

	mu     sync.Mutex
	config SplitConfig
	cancel context.CancelFunc

	running atomic.Bool
}

func NewSplitService(transcribeSvc *TranscribeService, settings *Settings) *SplitService {
	s := &SplitService{
		transcribeSvc: transcribeSvc,
		settings:      settings,
		config: SplitConfig{
			Pad:         0.1,
			MinDuration: 0.2,
		},
	}
	// 壊れていても既定値で動けるので、ログに残すだけにする
	if err := settings.Load("split", &s.config); err != nil {
		log.Print(err)
	}
	// 以前の既定値（PATH から探す名前）は、空（自動）と同じ扱いにする
	if s.config.FFmpeg == defaultFFmpeg {
		s.config.FFmpeg = ""
	}
	return s
}

// SetConfig は設定を反映し、変わっていれば保存する
func (s *SplitService) SetConfig(cfg SplitConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg == s.config {
		return nil
	}
	s.config = cfg
	emitReadiness()
	return s.settings.Save("split", cfg)
}

// ffmpeg は使う ffmpeg のパス（Mockrock が用意したもの、自分で用意したものなら設定の ffmpeg、
// 設定が空なら PATH の ffmpeg）。見つからなければ空
func (s *SplitService) ffmpeg(tl tools) string {
	if tl.ffmpeg != "" {
		return tl.ffmpeg
	}
	return resolveExe(s.GetConfig().FFmpeg, defaultFFmpeg)
}

// ResolvedFFmpeg は実際に使う ffmpeg のパス（設定画面の表示用。見つからなければ空）
func (s *SplitService) ResolvedFFmpeg() string {
	if s.transcribeSvc.GetConfig().Managed {
		return s.transcribeSvc.install.FFmpeg()
	}
	return resolveExe(s.GetConfig().FFmpeg, defaultFFmpeg)
}

// GetReadiness は動画の取り込みを始められるか（文字起こしのツールに加えて ffmpeg が要る）
func (s *SplitService) GetReadiness() Readiness {
	tl, missing := s.transcribeSvc.tools()
	// Mockrock が用意するなら ffmpeg も準備に含まれる
	if !s.transcribeSvc.GetConfig().Managed && s.ffmpeg(tl) == "" {
		missing = append(missing, MissingFFmpeg)
	}
	return newReadiness(missing...)
}

func (s *SplitService) GetConfig() SplitConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config
}

// SelectMovieFile は切り出す動画をダイアログで選択する
func (s *SplitService) SelectMovieFile(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	dlg := application.Get().Dialog.OpenFile().AttachToWindow(owner)
	dlg.AddFilter(T("go.filter.movie"), "*.mp4;*.m4v;*.mkv;*.mov;*.avi;*.wmv;*.ts")
	dlg.AddFilter(T("go.filter.all"), "*.*")
	return dialogPath(dlg.PromptForSingleSelection())
}

// SelectFFmpegBinary はffmpegの実行ファイルをダイアログで選択する
func (s *SplitService) SelectFFmpegBinary(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	dlg := application.Get().Dialog.OpenFile().AttachToWindow(owner)
	dlg.AddFilter(T("go.filter.executable"), "*.exe")
	return dialogPath(dlg.PromptForSingleSelection())
}

// SelectOutputDirectory は出力先をダイアログで選択する
func (s *SplitService) SelectOutputDirectory(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	return dialogPath(application.Get().Dialog.OpenFile().AttachToWindow(owner).CanChooseDirectories(true).
		CanChooseFiles(false).PromptForSingleSelection())
}

// DefaultOutputDir は出力先未指定時のディレクトリを返す
func (s *SplitService) DefaultOutputDir(moviePath string) string {
	if moviePath == "" {
		return ""
	}
	return split.DefaultOutDir(moviePath)
}

// ExistingOutputCount は出力先に残っている前回の出力の件数を返す。
// 0 以外ならフロント側で上書き確認を行う。
func (s *SplitService) ExistingOutputCount(outDir string) (int, error) {
	if outDir == "" {
		return 0, nil
	}
	olds, err := split.ExistingOutputs(outDir)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", T("go.error.existingOutputs"), err)
	}
	return len(olds), nil
}

// SplitMovie は動画の切り出しをバックグラウンドで開始する。
// 進捗は split-progress、完了は split-complete イベントで通知する。
func (s *SplitService) SplitMovie(moviePath, outDir string, force bool) error {

	if moviePath == "" {
		return errorT("go.error.moviePathRequired")
	}
	if s.running.Load() {
		return errorT("go.error.alreadyRunning")
	}

	tl, err := s.transcribeSvc.readyTools()
	if err != nil {
		return err
	}
	tcfg := s.transcribeSvc.GetConfig()

	if outDir == "" {
		outDir = split.DefaultOutDir(moviePath)
	}

	scfg := s.GetConfig()
	ffmpeg := s.ffmpeg(tl)
	if ffmpeg == "" {
		return errorT("go.error.ffmpegNotFound")
	}

	ctx, cancel := context.WithCancel(context.Background())

	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()

	app := application.Get()

	cfg := &split.Config{
		Detect: transcribe.SplitConfig{
			Ctx:         ctx,
			FFmpeg:      ffmpeg,
			Whisper:     tl.whisper,
			Model:       tl.model,
			Lang:        tcfg.Lang,
			Pad:         scfg.Pad,
			MinDuration: scfg.MinDuration,
			TrimSilence: true,
			Progress: func(stage string, percent int) {
				app.Event.Emit("split-progress", map[string]any{
					"stage":   stage,
					"percent": percent,
				})
			},
		},
		Seq:   scfg.Seq,
		Dedup: scfg.Dedup,
		Force: force,
		OnWrite: func(index, total int, name string) {
			app.Event.Emit("split-progress", map[string]any{
				"stage":   "write",
				"percent": (index * 100) / total,
				"index":   index,
				"total":   total,
				"file":    name,
			})
		},
	}

	s.running.Store(true)

	go func() {
		defer func() {
			s.running.Store(false)
			s.mu.Lock()
			s.cancel = nil
			s.mu.Unlock()
			cancel()
		}()

		res, err := split.Run(cfg, moviePath, outDir)
		if err != nil {
			app.Event.Emit("split-complete", map[string]any{
				"error": err.Error(),
			})
			return
		}

		app.Event.Emit("split-complete", map[string]any{
			"result": SplitResult{
				OutDir:   res.OutDir,
				Count:    len(res.Clips),
				Repeated: res.Repeated,
			},
		})
	}()

	return nil
}

// StopSplit は実行中の切り出しを中断する（ffmpeg/whisperのプロセスも終了する）
func (s *SplitService) StopSplit() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// IsRunning は切り出しが実行中かどうかを返す
func (s *SplitService) IsRunning() bool {
	return s.running.Load()
}

// MovieBaseName は表示用に動画のファイル名だけを返す
func (s *SplitService) MovieBaseName(moviePath string) string {
	return filepath.Base(moviePath)
}
