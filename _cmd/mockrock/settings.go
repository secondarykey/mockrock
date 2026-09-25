package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
)

// settingsPath は設定ファイルの置き場所（%APPDATA%\mockrock\<name>）。取れなければ空
func settingsPath(name string) string {
	base, err := os.UserConfigDir()
	if err != nil {
		log.Printf("config dir: %v", err)
		return ""
	}
	return filepath.Join(base, "mockrock", name)
}

// loadSettings は保存済みの設定を v に読み込む。ファイルが無ければ v（既定値）のまま。
// 壊れていても既定値で動けるよう、エラーはログに残すだけにする
func loadSettings(path string, v any) {
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("read %s: %v", path, err)
		}
		return
	}
	if err := json.Unmarshal(b, v); err != nil {
		log.Printf("parse %s: %v", path, err)
	}
}

// saveSettings は設定を JSON で保存する
func saveSettings(path string, v any) error {
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
