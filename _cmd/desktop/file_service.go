package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/secondarykey/mockrock/audio"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type FileInfo struct {
	Index    int     `json:"index"`
	FileName string  `json:"fileName"`
	Value    string  `json:"value"`
	Hash     string  `json:"hash"`
	Duration float64 `json:"duration"`
	Favorite bool    `json:"favorite"`
}

type FileService struct {
	listFile *audio.ListFile
	port     int
	secret   string
	mu       *sync.RWMutex
	allowed  map[string]struct{}
}

func NewFileService(port int, secret string, mu *sync.RWMutex, allowed map[string]struct{}) *FileService {
	return &FileService{
		port:    port,
		secret:  secret,
		mu:      mu,
		allowed: allowed,
	}
}

func (s *FileService) OpenDirectory(dir string) ([]FileInfo, error) {
	var lf *audio.ListFile
	var err error

	tsvPath := filepath.Join(dir, "list.tsv")
	if _, statErr := os.Stat(tsvPath); statErr == nil {
		lf, err = audio.Load(tsvPath)
		if err == nil && len(lf.Lines) == 0 {
			lf, err = audio.Create(tsvPath)
		}
	} else {
		lf, err = audio.Create(tsvPath)
	}
	if err != nil {
		return nil, fmt.Errorf("open list: %w", err)
	}
	s.listFile = lf

	s.mu.Lock()
	for _, line := range lf.Lines {
		path := filepath.Join(lf.Dir(), line.FileName)
		s.allowed[path] = struct{}{}
	}
	s.mu.Unlock()

	return s.toFileInfos(), nil
}

func (s *FileService) SelectDirectory() (string, error) {
	dlg := application.Get().Dialog.OpenFile()
	dlg.CanChooseDirectories(true)
	dlg.CanChooseFiles(false)
	return dlg.PromptForSingleSelection()
}

func (s *FileService) GetFiles() []FileInfo {
	if s.listFile == nil {
		return nil
	}
	return s.toFileInfos()
}

func (s *FileService) GetFileURL(index int) (string, error) {
	if s.listFile == nil {
		return "", fmt.Errorf("no directory opened")
	}
	if index < 0 || index >= len(s.listFile.Lines) {
		return "", fmt.Errorf("index out of range")
	}
	line := s.listFile.Lines[index]
	path := filepath.Join(s.listFile.Dir(), line.FileName)
	return buildFileURL(s.port, s.secret, path), nil
}

func (s *FileService) UpdateValue(index int, value string) error {
	if s.listFile == nil {
		return fmt.Errorf("no directory opened")
	}
	if index < 0 || index >= len(s.listFile.Lines) {
		return fmt.Errorf("index out of range")
	}
	s.listFile.Lines[index].Text = value
	return nil
}

func (s *FileService) Save() error {
	if s.listFile == nil {
		return fmt.Errorf("no directory opened")
	}
	return s.listFile.Save()
}

func (s *FileService) ToggleFavorite(index int) (bool, error) {
	if s.listFile == nil {
		return false, fmt.Errorf("no directory opened")
	}
	if index < 0 || index >= len(s.listFile.Lines) {
		return false, fmt.Errorf("index out of range")
	}
	s.listFile.Lines[index].Favorite = !s.listFile.Lines[index].Favorite
	return s.listFile.Lines[index].Favorite, nil
}

func (s *FileService) FillDurations() []FileInfo {
	if s.listFile == nil {
		return nil
	}
	dir := s.listFile.Dir()
	for _, l := range s.listFile.Lines {
		if l.Duration == 0 {
			l.Duration = audio.OggDuration(filepath.Join(dir, l.FileName))
		}
	}
	return s.toFileInfos()
}

func (s *FileService) GetDir() string {
	if s.listFile == nil {
		return ""
	}
	return s.listFile.Dir()
}

func (s *FileService) toFileInfos() []FileInfo {
	lines := s.listFile.Lines
	infos := make([]FileInfo, len(lines))
	for i, l := range lines {
		infos[i] = FileInfo{
			Index:    i,
			FileName: l.FileName,
			Value:    l.Text,
			Hash:     l.Hash,
			Duration: l.Duration,
			Favorite: l.Favorite,
		}
	}
	return infos
}
