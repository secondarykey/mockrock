package main

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/secondarykey/mockrock/transcribe"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type TranscribeConfig struct {
	Whisper string `json:"whisper"`
	Model   string `json:"model"`
	Lang    string `json:"lang"`
}

type TranscribeService struct {
	fileSvc  *FileService
	config   TranscribeConfig
	stopped  atomic.Bool
	running  atomic.Bool
	mu       sync.Mutex
}

func NewTranscribeService(fileSvc *FileService) *TranscribeService {
	return &TranscribeService{
		fileSvc: fileSvc,
		config: TranscribeConfig{
			Whisper: "whisper-cli",
			Lang:    "ja",
		},
	}
}

func (s *TranscribeService) SetConfig(cfg TranscribeConfig) {
	s.config = cfg
}

func (s *TranscribeService) GetConfig() TranscribeConfig {
	return s.config
}

func (s *TranscribeService) TranscribeOne(index int) (string, error) {
	if s.config.Model == "" {
		return "", fmt.Errorf("model path is required")
	}
	if s.fileSvc.listFile == nil {
		return "", fmt.Errorf("no directory opened")
	}
	lines := s.fileSvc.listFile.Lines
	if index < 0 || index >= len(lines) {
		return "", fmt.Errorf("index out of range")
	}

	dir := s.fileSvc.listFile.Dir()
	oggPath := filepath.Join(dir, lines[index].FileName)

	cfg := &transcribe.Config{
		Whisper: s.config.Whisper,
		Model:   s.config.Model,
		Lang:    s.config.Lang,
	}

	text, err := transcribe.TranscribeFile(cfg, oggPath)
	if err != nil {
		return "", err
	}

	lines[index].Text = text
	return text, nil
}

func (s *TranscribeService) TranscribeFrom(startIndex int) error {
	if s.config.Model == "" {
		return fmt.Errorf("model path is required")
	}
	if s.fileSvc.listFile == nil {
		return fmt.Errorf("no directory opened")
	}
	if s.running.Load() {
		return fmt.Errorf("already running")
	}

	lines := s.fileSvc.listFile.Lines
	if startIndex < 0 || startIndex >= len(lines) {
		startIndex = 0
	}

	s.running.Store(true)
	s.stopped.Store(false)

	dir := s.fileSvc.listFile.Dir()
	total := len(lines)

	cfg := &transcribe.Config{
		Whisper: s.config.Whisper,
		Model:   s.config.Model,
		Lang:    s.config.Lang,
	}

	go func() {
		defer s.running.Store(false)

		app := application.Get()
		for i := startIndex; i < total; i++ {
			line := lines[i]
			if s.stopped.Load() {
				app.Event.Emit("transcribe-progress", map[string]any{
					"index":  i,
					"total":  total,
					"file":   line.FileName,
					"status": "stopped",
				})
				break
			}

			app.Event.Emit("transcribe-progress", map[string]any{
				"index":  i,
				"total":  total,
				"file":   line.FileName,
				"status": "processing",
			})

			oggPath := filepath.Join(dir, line.FileName)
			text, err := transcribe.TranscribeFile(cfg, oggPath)
			if err != nil {
				app.Event.Emit("transcribe-progress", map[string]any{
					"index":  i,
					"total":  total,
					"file":   line.FileName,
					"status": "error",
					"error":  err.Error(),
				})
				continue
			}

			line.Text = text
			app.Event.Emit("transcribe-progress", map[string]any{
				"index":  i,
				"total":  total,
				"file":   line.FileName,
				"status": "done",
				"text":   text,
			})
		}

		s.fileSvc.listFile.Save()
		app.Event.Emit("transcribe-complete", nil)
	}()

	return nil
}

func (s *TranscribeService) StopTranscribe() {
	s.stopped.Store(true)
}

func (s *TranscribeService) SelectModelFile() (string, error) {
	dlg := application.Get().Dialog.OpenFile()
	dlg.AddFilter("Whisper Model", "*.bin")
	return dlg.PromptForSingleSelection()
}

func (s *TranscribeService) SelectWhisperBinary() (string, error) {
	dlg := application.Get().Dialog.OpenFile()
	dlg.AddFilter("Executable", "*.exe")
	return dlg.PromptForSingleSelection()
}
