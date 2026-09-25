package main

import (
	"fmt"
	"path/filepath"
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
	fileSvc *FileService
	// configPath は設定の保存先（transcribe.json）。一度設定すれば次回起動時も使える
	configPath string
	config     TranscribeConfig
	stopped    atomic.Bool
	running    atomic.Bool
}

func NewTranscribeService(fileSvc *FileService) *TranscribeService {
	s := &TranscribeService{
		fileSvc:    fileSvc,
		configPath: settingsPath("transcribe.json"),
		config: TranscribeConfig{
			Whisper: "whisper-cli",
			Lang:    "ja",
		},
	}
	loadSettings(s.configPath, &s.config)
	return s
}

// SetConfig は設定を反映し、変わっていれば保存する
func (s *TranscribeService) SetConfig(cfg TranscribeConfig) error {
	if cfg == s.config {
		return nil
	}
	s.config = cfg
	return saveSettings(s.configPath, cfg)
}

func (s *TranscribeService) GetConfig() TranscribeConfig {
	return s.config
}

func (s *TranscribeService) TranscribeOne(index int) (string, error) {
	if s.config.Model == "" {
		return "", fmt.Errorf("model path is required")
	}
	dir, names := s.fileSvc.fileNames()
	if names == nil {
		return "", fmt.Errorf("no directory opened")
	}
	if index < 0 || index >= len(names) {
		return "", fmt.Errorf("index out of range")
	}

	oggPath := filepath.Join(dir, names[index])

	cfg := &transcribe.Config{
		Whisper: s.config.Whisper,
		Model:   s.config.Model,
		Lang:    s.config.Lang,
	}

	text, err := transcribe.TranscribeFile(cfg, oggPath)
	if err != nil {
		return "", err
	}

	s.fileSvc.setText(index, text)
	return text, nil
}

func (s *TranscribeService) TranscribeFrom(startIndex int) error {
	if s.config.Model == "" {
		return fmt.Errorf("model path is required")
	}
	dir, names := s.fileSvc.fileNames()
	if names == nil {
		return fmt.Errorf("no directory opened")
	}
	if s.running.Load() {
		return fmt.Errorf("already running")
	}

	if startIndex < 0 || startIndex >= len(names) {
		startIndex = 0
	}

	s.running.Store(true)
	s.stopped.Store(false)

	total := len(names)

	cfg := &transcribe.Config{
		Whisper: s.config.Whisper,
		Model:   s.config.Model,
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

			s.fileSvc.setText(i, text)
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
