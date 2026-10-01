package main

import (
	"slices"
	"sync"
)

// UIConfig は画面の設定（settings.json の ui に保存する）
type UIConfig struct {
	// Language は表示言語。空ならシステムの言語に合わせる
	Language string `json:"language"`
}

// LanguageInfo は表示言語の設定と、実際に使う言語
type LanguageInfo struct {
	// Setting は設定値（空ならシステムに合わせる）
	Setting string `json:"setting"`
	// Effective は使う言語ファイルのコード
	Effective string `json:"effective"`
}

// LanguageService は表示言語を決めて保存する。Go 側の訳（T）も合わせて切り替える
type LanguageService struct {
	settings *Settings

	mu     sync.Mutex
	config UIConfig
}

func NewLanguageService(settings *Settings) (*LanguageService, error) {
	s := &LanguageService{settings: settings}
	if err := settings.Load("ui", &s.config); err != nil {
		return nil, err
	}
	if err := setI18nLanguage(s.effective()); err != nil {
		return nil, err
	}
	return s, nil
}

// effective は設定に無い・知らない言語ならシステムの言語、それも無ければ英語にする（s.mu を持って呼ぶか、初期化中）
func (s *LanguageService) effective() string {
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

func (s *LanguageService) GetLanguage() LanguageInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return LanguageInfo{Setting: s.config.Language, Effective: s.effective()}
}

// SetLanguage は表示言語を保存し、Go 側の訳を切り替える。空ならシステムに合わせる
func (s *LanguageService) SetLanguage(lang string) (LanguageInfo, error) {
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
