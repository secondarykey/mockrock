package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

// バージョンは _cmd/build.go で管理する（このファイルが唯一の正）
//
//go:embed version
var version string

// _cmd/build.go ldflags が -ldflags -X で埋め込む。リリースのビルドでは buildVersion・buildLabel は空
var (
	buildVersion string // 次の版。空なら version の版
	buildLabel   string // 版の後ろに + で付ける印（DEV / Local）
	buildCommit  string // ビルドしたコミット。ログにだけ出す
)

// displayVersion はウィンドウのタイトルとログに出す版（0.4.2+DEV / 0.4.2+Local / 0.4.1）
func displayVersion() string {
	v := strings.TrimSpace(version)
	if buildVersion != "" {
		v = buildVersion
	}
	if buildLabel != "" {
		v += "+" + buildLabel
	}
	return v
}

func main() {

	log.Printf("Mockrock %s (commit: %s)", displayVersion(), buildCommit)

	tokenBytes := make([]byte, 16)
	rand.Read(tokenBytes)
	secret := hex.EncodeToString(tokenBytes)

	var mu sync.RWMutex
	allowed := map[string]struct{}{}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port

	go http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); isAllowedOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if r.URL.Query().Get("token") != secret {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		path := r.URL.Query().Get("path")
		mu.RLock()
		_, ok := allowed[path]
		mu.RUnlock()
		if !ok {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		http.ServeFile(w, r, path)
	}))

	fileSvc := NewFileService(port, secret, &mu, allowed)
	// 設定は %APPDATA%\mockrock\settings.json の 1 ファイルにまとめる
	settingsBase, err := settingsDir()
	if err != nil {
		log.Fatal(err)
	}
	settings, err := OpenSettings(settingsBase)
	if err != nil {
		log.Fatal(err)
	}

	// 表示言語は Go 側の訳（ダイアログのフィルタ名・エラー）にも使うので最初に決める
	uiSvc, err := NewUIService(settings)
	if err != nil {
		log.Fatal(err)
	}

	transcribeSvc := NewTranscribeService(fileSvc, settings)
	fileSvc.transcribing = transcribeSvc.running.Load
	splitSvc := NewSplitService(transcribeSvc, settings)
	voiceSvc, err := NewVoiceService(fileSvc, settings, settingsBase)
	if err != nil {
		log.Fatal(err)
	}
	fileSvc.onRenamed = voiceSvc.applyRenames
	transcribeSvc.detectGPU = voiceSvc.detectGPU
	transcribeSvc.splitting = splitSvc.running.Load

	sub, _ := fs.Sub(assets, "frontend/dist")

	app := application.New(application.Options{
		Name:        "Mockrock",
		Description: "Audio Transcription Tool",
		Services: []application.Service{
			application.NewService(uiSvc),
			application.NewService(fileSvc),
			application.NewService(transcribeSvc),
			application.NewService(splitSvc),
			application.NewService(voiceSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(sub),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Mockrock " + displayVersion(),
		Width:  1200,
		Height: 800,
		URL:    "/",
	})

	// 再アクティブ時の IME 復旧用（frontend/src/imeFocus.ts）。
	// Windows では Common.WindowFocus は発火しないので Windows 固有のイベントを使う
	win.OnWindowEvent(events.Windows.WindowSetFocus, func(*application.WindowEvent) {
		app.Event.Emit("window-focus")
	})

	// 見つからないファイルがあるため保存していない編集があれば、閉じる前に画面で確認する。
	// ダイアログはここでは出さない（フックの中で出すと固まる）。確認後は FileService.Quit で終える。
	// Windows のシャットダウンは WM_CLOSE を送らないのでここを通らず、止めることはない
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if fileSvc.closeAllowed() {
			return
		}
		e.Cancel()
		app.Event.Emit("close-requested")
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func isAllowedOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	switch u.Hostname() {
	case "wails.localhost", "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

func buildFileURL(port int, secret, filePath string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/file?token=%s&path=%s",
		port, secret, url.QueryEscape(filePath))
}
