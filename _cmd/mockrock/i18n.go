package main

import (
	"embed"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"sync"
)

// 言語ファイルはフロントエンド（i18next）と共有する。Go 側で使うのは "go" セクション
//
//go:embed frontend/src/i18n/locales/*.json
var localeFS embed.FS

const localeDir = "frontend/src/i18n/locales"

// fallbackLanguage は言語ファイルにキーが無いとき・言語が決まらないときに使う
const fallbackLanguage = "en"

var (
	i18nMu       sync.RWMutex
	i18nMessages map[string]string
)

// languages は埋め込んだ言語ファイルの言語コード
func languages() []string {
	entries, _ := localeFS.ReadDir(localeDir)
	codes := make([]string, 0, len(entries))
	for _, e := range entries {
		codes = append(codes, strings.TrimSuffix(e.Name(), path.Ext(e.Name())))
	}
	return codes
}

// matchLanguage は "ja-JP" や "ja_JP.UTF-8" を言語ファイルのコードに寄せる（無ければ空）
func matchLanguage(tag string) string {
	tag = strings.ToLower(tag)
	if i := strings.IndexAny(tag, "-_."); i >= 0 {
		tag = tag[:i]
	}
	for _, code := range languages() {
		if code == tag {
			return code
		}
	}
	return ""
}

// setI18nLanguage は code の言語ファイルを読み込む。足りないキーは英語で補う
func setI18nLanguage(code string) error {
	flat := map[string]string{}
	if err := loadLocale(fallbackLanguage, flat); err != nil {
		return err
	}
	if code != fallbackLanguage {
		if err := loadLocale(code, flat); err != nil {
			return err
		}
	}
	i18nMu.Lock()
	i18nMessages = flat
	i18nMu.Unlock()
	return nil
}

func loadLocale(code string, out map[string]string) error {
	b, err := localeFS.ReadFile(localeDir + "/" + code + ".json")
	if err != nil {
		return err
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	flattenJSON("", raw, out)
	return nil
}

// flattenJSON はネストした JSON を "go.error.stopped" の形にする
func flattenJSON(prefix string, m map[string]any, out map[string]string) {
	for k, v := range m {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch val := v.(type) {
		case string:
			out[key] = val
		case map[string]any:
			flattenJSON(key, val, out)
		}
	}
}

// T は key の訳を返す。vars は名前と値の組で、i18next と同じ {{name}} を置き換える。
// キーが無ければキーそのものを返す
func T(key string, vars ...string) string {
	i18nMu.RLock()
	msg, ok := i18nMessages[key]
	i18nMu.RUnlock()
	if !ok {
		return key
	}
	for i := 0; i+1 < len(vars); i += 2 {
		msg = strings.ReplaceAll(msg, "{{"+vars[i]+"}}", vars[i+1])
	}
	return msg
}

// errorT は訳したメッセージのエラーを返す
func errorT(key string, vars ...string) error {
	return errors.New(T(key, vars...))
}
