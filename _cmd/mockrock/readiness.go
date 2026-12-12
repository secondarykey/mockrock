package main

import (
	"os/exec"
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

// exeExists は実行ファイルがあるか（パスでも、PATH から探す名前でもよい）
func exeExists(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" {
		return false
	}
	_, err := exec.LookPath(p)
	return err == nil
}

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
