package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/secondarykey/mockrock/tts"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// VoiceConfig は音声作成の設定（voice.json に保存する）
type VoiceConfig struct {
	// Host / Port は Irodori-TTS の待ち受け先（起動時の引数と接続先の両方に使う）
	Host   string `json:"host"`
	Port   int    `json:"port"`
	OutDir string `json:"outDir"`
	// ServerDir は Irodori-TTS のディレクトリ（サーバをこのアプリから起動する場合）
	ServerDir string `json:"serverDir"`
	// UV は uv の実行ファイル（空なら自動で探す）
	UV string `json:"uv"`
	// SyncExtra は uv sync --extra に渡す値
	SyncExtra string `json:"syncExtra"`
}

// ServerStatus はこのアプリから起動したサーバの状態
type ServerStatus struct {
	State string `json:"state"`
	Error string `json:"error"`
}

// VoiceRequest はフロントから渡す1回の生成指定
type VoiceRequest struct {
	PersonID string `json:"personId"`
	Text     string `json:"text"`
	// Caption は今回の台詞の演技指示。人物のキャプションの後ろに付ける
	Caption string `json:"caption"`
	Seconds string `json:"seconds"`
}

// VoiceResult は生成完了時にフロントへ返す内容
type VoiceResult struct {
	Path     string `json:"path"`
	URL      string `json:"url"`
	SeedUsed string `json:"seedUsed"`
	Caption  string `json:"caption"`
	// GPULow は生成中に GPU メモリがほぼ埋まっていた（通常より遅かった可能性がある）
	GPULow bool `json:"gpuLow"`
	// ElapsedMs は生成にかかった時間（参照音声のアップロードから WAV の取得まで）
	ElapsedMs int64 `json:"elapsedMs"`
}

// VoiceService は Irodori-TTS で人物ごとの音声を作成する
type VoiceService struct {
	fileSvc    *FileService
	store      *tts.PersonStore
	server     *tts.Server
	configPath string

	mu     sync.Mutex
	config VoiceConfig
	cancel context.CancelFunc
	// generated はこのセッションで作成した音声（削除を許すのはこれだけ）
	generated map[string]struct{}

	running atomic.Bool

	// gpu はサーバの VRAM が追い出されていないかを見張る（最大値を覚えるため常に見る）
	gpu  tts.GPUMonitor
	done chan struct{}
}

func NewVoiceService(fileSvc *FileService) (*VoiceService, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	base = filepath.Join(base, "mockrock")

	store, err := tts.OpenPersonStore(filepath.Join(base, "persons.json"))
	if err != nil {
		return nil, err
	}
	s := &VoiceService{
		fileSvc:    fileSvc,
		store:      store,
		server:     tts.NewServer(),
		configPath: filepath.Join(base, "voice.json"),
		generated:  map[string]struct{}{},
		done:       make(chan struct{}),
		config: VoiceConfig{
			Host:      tts.DefaultHost,
			Port:      tts.DefaultPort,
			OutDir:    filepath.Join(base, "voices"),
			SyncExtra: "cu128",
		},
	}
	if home, err := os.UserHomeDir(); err == nil {
		dir := filepath.Join(home, "Documents", "Irodori-TTS")
		if _, err := os.Stat(filepath.Join(dir, tts.ServerScript)); err == nil {
			s.config.ServerDir = dir
		}
	}
	if b, err := os.ReadFile(s.configPath); err == nil {
		if err := json.Unmarshal(b, &s.config); err != nil {
			return nil, fmt.Errorf("parse %s: %w", s.configPath, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	s.fillRefHashes()

	s.server.OnLog = func(line string) {
		application.Get().Event.Emit("voice-server-log", line)
	}
	s.server.OnState = func(state string, err error) {
		st := ServerStatus{State: state}
		if err != nil {
			st.Error = err.Error()
		}
		application.Get().Event.Emit("voice-server-state", st)
	}
	go s.sampleGPU()
	return s, nil
}

// ServiceShutdown はアプリ終了時に起動したサーバを止める
func (s *VoiceService) ServiceShutdown() error {
	close(s.done)
	return s.server.Stop()
}

func (s *VoiceService) SetConfig(cfg VoiceConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg == s.config {
		return nil
	}
	s.config = cfg
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.configPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(s.configPath, b, 0o644)
}

func (s *VoiceService) serverConfig() tts.ServerConfig {
	cfg := s.GetConfig()
	return tts.ServerConfig{Dir: cfg.ServerDir, UV: cfg.UV, Extra: cfg.SyncExtra, Host: cfg.Host, Port: cfg.Port}
}

// StartServer は Irodori-TTS のサーバを起動する。
// 状態は voice-server-state、出力は voice-server-log イベントで通知する
func (s *VoiceService) StartServer() error {
	return s.server.Start(s.serverConfig())
}

// SyncServer は uv sync で依存を揃える
func (s *VoiceService) SyncServer() error {
	return s.server.Sync(s.serverConfig())
}

func (s *VoiceService) StopServer() error {
	return s.server.Stop()
}

func (s *VoiceService) GetServerStatus() ServerStatus {
	return ServerStatus{State: s.server.State()}
}

func (s *VoiceService) GetServerLog() []string {
	return s.server.Logs()
}

// SelectServerDirectory は Irodori-TTS のディレクトリをダイアログで選択する
func (s *VoiceService) SelectServerDirectory() (string, error) {
	return application.Get().Dialog.OpenFile().CanChooseDirectories(true).
		CanChooseFiles(false).PromptForSingleSelection()
}

// SelectUVBinary は uv の実行ファイルをダイアログで選択する
func (s *VoiceService) SelectUVBinary() (string, error) {
	dlg := application.Get().Dialog.OpenFile()
	dlg.AddFilter("Executable", "*.exe")
	return dlg.PromptForSingleSelection()
}

func (s *VoiceService) GetConfig() VoiceConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config
}

// CheckServer はサーバに接続できるかを確認する
func (s *VoiceService) CheckServer() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return tts.NewClient(s.serverConfig().URL()).Ping(ctx)
}

// ReloadModel はサーバに読み込み済みのモデルを破棄させる。次の生成で読み込み直す。
// VRAM が足りずに遅くなった状態から、他のアプリを終了した後に戻すためのもの
func (s *VoiceService) ReloadModel() error {
	if s.running.Load() {
		return fmt.Errorf("generating")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return tts.NewClient(s.serverConfig().URL()).ClearRuntime(ctx)
}

func (s *VoiceService) ListPersons() []tts.Person {
	return s.store.List()
}

// SavePerson は ID が空なら新規作成（UUID v7 を採番）、あれば更新する
func (s *VoiceService) SavePerson(p tts.Person) (tts.Person, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return tts.Person{}, fmt.Errorf("name is required")
	}
	p.Seed = strings.TrimSpace(p.Seed)
	for i := range p.RefWavs {
		fillRefWav(&p.RefWavs[i])
	}
	return s.store.Save(p)
}

func (s *VoiceService) emitPersonsChanged() {
	if app := application.Get(); app != nil {
		app.Event.Emit("persons-changed")
	}
}

// fillRefHashes は旧形式（パスのみ）の参照音声にハッシュとサイズを補う。
// 以後はエクスプローラ等でリネーム・移動されても引き当て直せる
func (s *VoiceService) fillRefHashes() {
	for _, p := range s.store.List() {
		changed := false
		for i := range p.RefWavs {
			if p.RefWavs[i].Hash == "" && fillRefWav(&p.RefWavs[i]) {
				changed = true
			}
		}
		if changed {
			s.store.Save(p)
		}
	}
}

func (s *VoiceService) DeletePerson(id string) error {
	return s.store.Delete(id)
}

// SelectRefWavs は参照音声をダイアログで選択する
func (s *VoiceService) SelectRefWavs() ([]string, error) {
	dlg := application.Get().Dialog.OpenFile()
	dlg.AddFilter("Audio", "*.wav;*.ogg;*.mp3;*.flac")
	dlg.AddFilter("All Files", "*.*")
	return dlg.PromptForMultipleSelection()
}

// SelectOutputDirectory は出力先をダイアログで選択する
func (s *VoiceService) SelectOutputDirectory() (string, error) {
	return application.Get().Dialog.OpenFile().CanChooseDirectories(true).
		CanChooseFiles(false).PromptForSingleSelection()
}

// Generate は音声作成をバックグラウンドで開始する。
// 完了は voice-complete イベントで通知する。
func (s *VoiceService) Generate(req VoiceRequest) error {

	if strings.TrimSpace(req.Text) == "" {
		return fmt.Errorf("text is required")
	}
	person, ok := s.store.Get(req.PersonID)
	if !ok {
		return fmt.Errorf("person is required")
	}

	// 参照音声がリネーム・移動されていればハッシュで引き当て直し、人物にも反映する
	changed, err := s.resolveRefWavs(&person)
	if changed {
		if _, serr := s.store.Save(person); serr == nil {
			s.emitPersonsChanged()
		}
	}
	if err != nil {
		return err
	}

	if !s.running.CompareAndSwap(false, true) {
		return fmt.Errorf("already running")
	}

	cfg := s.GetConfig()
	serverURL := s.serverConfig().URL()
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()

	treq := tts.DefaultRequest()
	treq.Text = req.Text
	treq.Caption = joinCaption(person.Caption, req.Caption)
	treq.Seed = person.Seed
	treq.RefWavs = person.RefPaths()
	treq.Seconds = strings.TrimSpace(req.Seconds)

	app := application.Get()

	go func() {
		defer func() {
			s.running.Store(false)
			s.mu.Lock()
			s.cancel = nil
			s.mu.Unlock()
			cancel()
		}()

		gpuLow := s.watchGPU(ctx)
		start := time.Now()
		res, err := tts.NewClient(serverURL).Generate(ctx, treq)
		elapsed := time.Since(start)
		if err == nil {
			var path string
			path, err = writeVoice(cfg.OutDir, person.Name, req.Text, res.WAV)
			if err == nil {
				s.mu.Lock()
				s.generated[path] = struct{}{}
				s.mu.Unlock()
				app.Event.Emit("voice-complete", map[string]any{
					"result": VoiceResult{
						Path:      path,
						URL:       s.fileSvc.mediaURL(path),
						SeedUsed:  res.SeedUsed,
						Caption:   treq.Caption,
						GPULow:    gpuLow.Load(),
						ElapsedMs: elapsed.Milliseconds(),
					},
				})
				return
			}
		}
		if ctx.Err() != nil {
			err = fmt.Errorf("stopped")
		}
		app.Event.Emit("voice-complete", map[string]any{
			"error": err.Error(),
		})
	}()

	return nil
}

const (
	// gpuWatchInterval は生成中にサーバの VRAM を調べる間隔
	gpuWatchInterval = 2 * time.Second
	// gpuSampleInterval は生成していないときに調べる間隔（最大値を覚えておくため）
	gpuSampleInterval = 5 * time.Second
)

// sampleGPU は生成していないときもサーバの VRAM を読み、最大値を覚えておく。
// 生成中にしか見ないと、最初の生成より先にゲームなどを始めたとき追い出しに気づけない。
func (s *VoiceService) sampleGPU() {
	t := time.NewTicker(gpuSampleInterval)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
		}
		if !s.running.Load() {
			s.gpu.Evicted(s.GetConfig().Port)
		}
	}
}

// watchGPU は ctx が終わるまでサーバの VRAM を定期的に調べ、メインメモリへ追い出されていたら
// voice-gpu-low を1回だけ通知する。戻り値は結果に載せるためのフラグ。
func (s *VoiceService) watchGPU(ctx context.Context) *atomic.Bool {
	low := &atomic.Bool{}
	port := s.GetConfig().Port
	go func() {
		t := time.NewTicker(gpuWatchInterval)
		defer t.Stop()
		for {
			if s.gpu.Evicted(port) && ctx.Err() == nil {
				low.Store(true)
				application.Get().Event.Emit("voice-gpu-low", nil)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return low
}

// DeleteVoice は作成した音声をごみ箱へ移す（このセッションで作成したものに限る）
func (s *VoiceService) DeleteVoice(path string) error {
	s.mu.Lock()
	_, ok := s.generated[path]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("not a generated voice: %s", filepath.Base(path))
	}
	if err := moveToTrash(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
			return err
		}
	}
	s.mu.Lock()
	delete(s.generated, path)
	s.mu.Unlock()
	return nil
}

// StopGenerate は生成待ちを打ち切る（サーバ側の処理は止まらない）
func (s *VoiceService) StopGenerate() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *VoiceService) IsRunning() bool {
	return s.running.Load()
}

func joinCaption(base, extra string) string {
	base = strings.TrimSpace(base)
	extra = strings.TrimSpace(extra)
	switch {
	case base == "":
		return extra
	case extra == "":
		return base
	}
	return base + "\n" + extra
}

// writeVoice は "日時_人物_台詞.wav" で保存する（日時順＝作成順になる）
func writeVoice(dir, name, text string, wav []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	now := time.Now()
	file := fmt.Sprintf("%s%03d_%s_%s.wav",
		now.Format("20060102_150405"), now.Nanosecond()/1e6, safeName(name, 16), safeName(text, 24))
	path := filepath.Join(dir, file)
	if err := os.WriteFile(path, wav, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// safeName はファイル名に使えない文字を除き、max 文字に切り詰める
func safeName(s string, max int) string {
	r := []rune{}
	for _, c := range strings.TrimSpace(s) {
		if strings.ContainsRune(`\/:*?"<>|`, c) || c < 0x20 || c == ' ' || c == '　' {
			continue
		}
		r = append(r, c)
		if len(r) >= max {
			break
		}
	}
	if len(r) == 0 {
		return "voice"
	}
	return string(r)
}
