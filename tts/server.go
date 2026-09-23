package tts

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ServerScript は起動する Irodori-TTS の Gradio アプリ
const ServerScript = "gradio_app_voicedesign.py"

// サーバプロセスの状態
const (
	StateStopped  = "stopped"
	StateSyncing  = "syncing"
	StateStarting = "starting"
	StateRunning  = "running"
	StateStopping = "stopping"
)

const maxLogLines = 2000

// ServerConfig はサーバ起動の指定
type ServerConfig struct {
	// Dir は Irodori-TTS のリポジトリ（pyproject.toml のあるディレクトリ）
	Dir string
	// UV は uv の実行ファイル。空なら PATH と既定のインストール先から探す
	UV string
	// Extra は uv sync --extra に渡す値（cu128 など）
	Extra string
	// URL はサーバの URL。ホストとポートを起動引数に使う
	URL string
}

// Server は uv 経由で Irodori-TTS の Gradio サーバを起動・停止し、出力を集める
type Server struct {
	// OnLog は出力1行ごとに呼ばれる
	OnLog func(line string)
	// OnState は状態が変わるたびに呼ばれる（err は異常終了時のみ）
	OnState func(state string, err error)

	mu      sync.Mutex
	state   string
	proc    *process
	stopReq bool
	logs    []string
}

func NewServer() *Server {
	return &Server{state: StateStopped}
}

// State は現在の状態を返す
func (s *Server) State() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Logs は保持している出力を返す
func (s *Server) Logs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.logs...)
}

// Start はサーバを起動する。応答が返るようになった時点で running になる
func (s *Server) Start(cfg ServerConfig) error {

	host, port, err := hostPort(cfg.URL)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(cfg.Dir, ServerScript)); err != nil {
		return fmt.Errorf("%s not found in %q", ServerScript, cfg.Dir)
	}

	// 別に起動しているサーバがあればポートが衝突するため起動しない
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if NewClient(cfg.URL).Ping(ctx) == nil {
		return fmt.Errorf("a server is already running at %s", cfg.URL)
	}

	args := []string{"run", "--no-sync", "python", ServerScript,
		"--server-name", host, "--server-port", strconv.Itoa(port)}

	return s.run(cfg, StateStarting, args, func() {
		s.waitReady(cfg.URL)
	})
}

// Sync は uv sync --extra <Extra> で依存を揃える
func (s *Server) Sync(cfg ServerConfig) error {
	if _, err := os.Stat(filepath.Join(cfg.Dir, "pyproject.toml")); err != nil {
		return fmt.Errorf("pyproject.toml not found in %q", cfg.Dir)
	}
	args := []string{"sync"}
	if extra := strings.TrimSpace(cfg.Extra); extra != "" {
		args = append(args, "--extra", extra)
	}
	return s.run(cfg, StateSyncing, args, nil)
}

// Stop はサーバ（子孫プロセスを含む）を終了する
func (s *Server) Stop() error {
	s.mu.Lock()
	p := s.proc
	if p == nil {
		s.mu.Unlock()
		return nil
	}
	s.stopReq = true
	s.mu.Unlock()

	s.setState(StateStopping, nil)
	return p.kill()
}

func (s *Server) run(cfg ServerConfig, state string, args []string, afterStart func()) error {

	uv, err := ResolveUV(cfg.UV)
	if err != nil {
		return err
	}

	s.mu.Lock()
	if s.proc != nil {
		s.mu.Unlock()
		return fmt.Errorf("server is %s", s.state)
	}

	cmd := exec.Command(uv, args...)
	cmd.Dir = cfg.Dir
	cmd.Env = append(os.Environ(),
		"PYTHONUNBUFFERED=1",
		"PYTHONIOENCODING=utf-8",
		"PYTHONUTF8=1",
		"NO_COLOR=1",
	)

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	p, err := startProcess(cmd)
	if err != nil {
		s.mu.Unlock()
		pw.Close()
		return fmt.Errorf("start %s: %w", filepath.Base(uv), err)
	}
	s.proc = p
	s.stopReq = false
	s.mu.Unlock()

	s.log(fmt.Sprintf("> %s %s", filepath.Base(uv), strings.Join(args, " ")))
	s.setState(state, nil)

	logDone := make(chan struct{})
	go func() {
		s.readLog(pr)
		close(logDone)
	}()

	go func() {
		err := cmd.Wait()
		pw.Close()
		<-logDone
		p.close()

		s.mu.Lock()
		s.proc = nil
		stopped := s.stopReq
		s.mu.Unlock()

		if err != nil && !stopped {
			s.log("exited: " + err.Error())
			s.setState(StateStopped, err)
			return
		}
		s.log("exited")
		s.setState(StateStopped, nil)
	}()

	if afterStart != nil {
		go afterStart()
	}
	return nil
}

// waitReady は API が応答するまで待って running にする
func (s *Server) waitReady(u string) {
	c := NewClient(u)
	for {
		time.Sleep(time.Second)
		if s.State() != StateStarting {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := c.Ping(ctx)
		cancel()
		if err == nil {
			s.mu.Lock()
			ok := s.state == StateStarting
			s.mu.Unlock()
			if ok {
				s.setState(StateRunning, nil)
			}
			return
		}
	}
}

func (s *Server) setState(state string, err error) {
	s.mu.Lock()
	s.state = state
	s.mu.Unlock()
	if s.OnState != nil {
		s.OnState(state, err)
	}
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// readLog は出力を行に分けて保持・通知する。
// 進捗表示（tqdm 等）の \r も行の区切りとして扱う
func (s *Server) readLog(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	sc.Split(scanLinesCR)
	for sc.Scan() {
		line := strings.TrimRight(ansiRe.ReplaceAllString(sc.Text(), ""), " \t")
		if line == "" {
			continue
		}
		s.log(line)
	}
	io.Copy(io.Discard, r)
}

func (s *Server) log(line string) {
	s.mu.Lock()
	s.logs = append(s.logs, line)
	if len(s.logs) > maxLogLines {
		s.logs = append([]string(nil), s.logs[len(s.logs)-maxLogLines:]...)
	}
	s.mu.Unlock()
	if s.OnLog != nil {
		s.OnLog(line)
	}
}

func scanLinesCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func hostPort(u string) (string, int, error) {
	if u == "" {
		u = DefaultServer
	}
	pu, err := url.Parse(u)
	if err != nil {
		return "", 0, fmt.Errorf("invalid server url: %w", err)
	}
	host, portStr, err := net.SplitHostPort(pu.Host)
	if err != nil {
		return "", 0, fmt.Errorf("server url needs host:port: %s", u)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return "", 0, fmt.Errorf("invalid port: %s", portStr)
	}
	return host, port, nil
}

// ResolveUV は uv の実行ファイルを探す。
// 指定があればそれを、無ければ PATH と winget / インストーラの既定の場所を探す
func ResolveUV(uv string) (string, error) {
	uv = strings.TrimSpace(uv)
	if uv == "" {
		uv = "uv"
	}
	if p, err := exec.LookPath(uv); err == nil {
		return p, nil
	}
	if uv != "uv" {
		return "", fmt.Errorf("uv not found: %s", uv)
	}

	var cands []string
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		cands = append(cands, filepath.Join(la, "Microsoft", "WinGet", "Links", "uv.exe"))
		if m, _ := filepath.Glob(filepath.Join(la, "Microsoft", "WinGet", "Packages", "astral-sh.uv_*", "uv.exe")); m != nil {
			cands = append(cands, m...)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		cands = append(cands,
			filepath.Join(home, ".local", "bin", "uv.exe"),
			filepath.Join(home, ".cargo", "bin", "uv.exe"),
			filepath.Join(home, ".local", "bin", "uv"),
		)
	}
	for _, c := range cands {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("uv not found")
}
