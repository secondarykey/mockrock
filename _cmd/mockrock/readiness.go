package main

import (
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/secondarykey/mockrock/fetch"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Readiness はある機能（文字起こし・動画の取り込み・音声作成）を始められるか。
// Missing は足りないもの（設定画面で強調する欄の名前）
type Readiness struct {
	Ready   bool     `json:"ready"`
	Missing []string `json:"missing"`
}

// 足りないものの名前（Readiness.Missing）
const (
	MissingSetup     = "setup" // Mockrock が用意するものの準備が済んでいない
	MissingWhisper   = "whisper"
	MissingModel     = "model"
	MissingFFmpeg    = "ffmpeg"
	MissingServerDir = "serverDir"
	MissingUV        = "uv"
)

func newReadiness(missing ...string) Readiness {
	if missing == nil {
		missing = []string{}
	}
	return Readiness{Ready: len(missing) == 0, Missing: missing}
}

// resolveExe は実行ファイルを探して絶対パスを返す（見つからなければ空）。
// 指定が空なら既定の名前（whisper-cli / ffmpeg）を PATH から探す。指定は パスでも PATH から探す名前でもよい
func resolveExe(p, def string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		p = def
	}
	r, err := exec.LookPath(p)
	if err != nil {
		return ""
	}
	if abs, err := filepath.Abs(r); err == nil {
		return abs
	}
	return r
}

// 自分で用意したツールの指定が空のときに PATH から探す名前
const (
	defaultWhisper = "whisper-cli"
	defaultFFmpeg  = "ffmpeg"
)

// fileExists はファイルがあるか
func fileExists(p string) bool {
	return strings.TrimSpace(p) != "" && fetch.IsFile(p)
}

// emitReadiness は始められるかが変わったかもしれないことをフロントへ知らせる
// （設定の変更・準備の終わり。フロントは readiness-changed で読み直す）
func emitReadiness() {
	if app := application.Get(); app != nil {
		app.Event.Emit("readiness-changed")
	}
}
