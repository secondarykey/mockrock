package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// SettingsFile は設定ファイルの名前。設定はすべてこの 1 ファイルにまとめる
const SettingsFile = "settings.json"

// legacySettings は以前セクションごとに分かれていたファイル（セクション名 → ファイル名）。
// settings.json が無いときだけ読み込んで移し、元のファイルは .bak に改名して残す
var legacySettings = map[string]string{
	"persons":    "persons.json",
	"voice":      "voice.json",
	"transcribe": "transcribe.json",
	"split":      "split.json",
}

// Settings は %APPDATA%\mockrock\settings.json。セクション（transcribe / split / voice / persons）ごとに
// 各サービスが読み書きする。知らないセクションもそのまま残す
type Settings struct {
	path string

	mu       sync.Mutex
	sections map[string]json.RawMessage
}

// settingsDir は設定の置き場所（%APPDATA%\mockrock）
func settingsDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "mockrock"), nil
}

// OpenSettings は設定ファイルを読み込む。人物のデータを含むので、壊れていたら
// 既定値で上書きしないようエラーにする
func OpenSettings(dir string) (*Settings, error) {
	s := &Settings{
		path:     filepath.Join(dir, SettingsFile),
		sections: map[string]json.RawMessage{},
	}
	b, err := os.ReadFile(s.path)
	if err == nil {
		if err := json.Unmarshal(b, &s.sections); err != nil {
			return nil, fmt.Errorf("parse %s: %w", s.path, err)
		}
		return s, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, s.migrate(dir)
}

// migrate は分かれていた以前の設定ファイルを取り込み、元のファイルを .bak に改名する
func (s *Settings) migrate(dir string) error {
	var moved []string
	for name, file := range legacySettings {
		path := filepath.Join(dir, file)
		b, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if !json.Valid(b) {
			return fmt.Errorf("parse %s: invalid JSON", path)
		}
		s.sections[name] = json.RawMessage(b)
		moved = append(moved, path)
	}
	if len(moved) == 0 {
		return nil
	}
	if err := s.write(); err != nil {
		return err
	}
	for _, path := range moved {
		if err := os.Rename(path, path+".bak"); err != nil {
			log.Printf("rename %s: %v", path, err)
		}
	}
	return nil
}

// Load はセクションを v に読み込む。無ければ v（既定値）のまま
func (s *Settings) Load(name string, v any) error {
	s.mu.Lock()
	raw, ok := s.sections[name]
	s.mu.Unlock()
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("parse %s (%s): %w", s.path, name, err)
	}
	return nil
}

// Has はセクションがあるか（以前から使っているかを既定値の決め方に使う）
func (s *Settings) Has(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.sections[name]
	return ok
}

// Save はセクションを書き換えてファイルへ保存する
func (s *Settings) Save(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sections[name] = json.RawMessage(b)
	return s.write()
}

// write は一時ファイル経由で書き換える（途中で落ちても元のファイルを壊さない）
func (s *Settings) write() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.sections, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
