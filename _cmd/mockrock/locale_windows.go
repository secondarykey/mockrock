package main

import "golang.org/x/sys/windows"

// systemLanguages は Windows の表示言語（優先順、"ja-JP" の形）
func systemLanguages() []string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return langs
}
