package main

import (
	"slices"
	"sync"
)

// UIConfig は画面の設定（settings.json の ui に保存する）
type UIConfig struct {
	// Language は表示言語。空ならシステムの言語に合わせる
	Language string `json:"language"`
	// Theme は配色（light / dark）。空ならシステムの設定に合わせる
	Theme string `json:"theme"`
}

// themes は選べる配色
var themes = []string{"light", "dark"}

// LanguageInfo は表示言語の設定と、実際に使う言語
type LanguageInfo struct {
	// Setting は設定値（空ならシステムに合わせる）
	Setting string `json:"setting"`
	// Effective は使う言語ファイルのコード
	Effective string `json:"effective"`
}

// UIService は画面の設定（表示言語・配色）を保存する。表示言語は Go 側の訳（T）も合わせて切り替える
type UIService struct {
	settings *Settings

	mu     sync.Mutex
	config UIConfig
}

func NewUIService(settings *Settings) (*UIService, error) {
	s := &UIService{settings: settings}
	if err := settings.Load("ui", &s.config); err != nil {
		return nil, err
	}
	if err := setI18nLanguage(s.effective()); err != nil {
		return nil, err
	}
	return s, nil
}

// effective は設定に無い・知らない言語ならシステムの言語、それも無ければ英語にする（s.mu を持って呼ぶか、初期化中）
func (s *UIService) effective() string {
	if code := matchLanguage(s.config.Language); code != "" {
		return code
	}
	for _, tag := range systemLanguages() {
		if code := matchLanguage(tag); code != "" {
			return code
		}
	}
	return fallbackLanguage
}

func (s *UIService) GetLanguage() LanguageInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return LanguageInfo{Setting: s.config.Language, Effective: s.effective()}
}

// SetLanguage は表示言語を保存し、Go 側の訳を切り替える。空ならシステムに合わせる
func (s *UIService) SetLanguage(lang string) (LanguageInfo, error) {
	if lang != "" && !slices.Contains(languages(), lang) {
		return LanguageInfo{}, errorT("go.error.unknownLanguage", "code", lang)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config.Language = lang
	info := LanguageInfo{Setting: lang, Effective: s.effective()}
	if err := setI18nLanguage(info.Effective); err != nil {
		return info, err
	}
	return info, s.settings.Save("ui", s.config)
}

// GetTheme は配色の設定（空ならシステムに合わせる）
func (s *UIService) GetTheme() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config.Theme
}

// SetTheme は配色を保存する。空ならシステムに合わせる
func (s *UIService) SetTheme(theme string) error {
	if theme != "" && !slices.Contains(themes, theme) {
		return errorT("go.error.unknownTheme", "theme", theme)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config.Theme = theme
	return s.settings.Save("ui", s.config)
}
