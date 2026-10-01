//go:build !windows

package main

import "os"

// systemLanguages は環境変数のロケール（優先順、"ja_JP.UTF-8" の形）
func systemLanguages() []string {
	var langs []string
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" && v != "C" && v != "POSIX" {
			langs = append(langs, v)
		}
	}
	return langs
}
