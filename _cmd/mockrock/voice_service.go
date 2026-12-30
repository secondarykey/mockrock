package main

import (
	"context"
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

// VoiceConfig は音声作成の設定（settings.json の voice に保存する）
type VoiceConfig struct {
	// Host / Port は Irodori-TTS の待ち受け先（起動時の引数と接続先の両方に使う）
	Host   string `json:"host"`
	Port   int    `json:"port"`
	OutDir string `json:"outDir"`
	// Managed なら Mockrock が用意した環境（%LOCALAPPDATA%\mockrock\tts）でサーバを起動する。
	// false なら下の ServerDir / UV / SyncExtra（自分で用意した Irodori-TTS）を使う
	Managed bool `json:"managed"`
	// ServerDir は Irodori-TTS のディレクトリ（サーバをこのアプリから起動する場合）
	ServerDir string `json:"serverDir"`
	// UV は uv の実行ファイル（空なら自動で探す）
	UV string `json:"uv"`
	// SyncExtra は uv sync --extra に渡す値
	SyncExtra string `json:"syncExtra"`
	// AutoRelease は最後の Generate から AutoReleaseMinutes 分たったら、このアプリから起動したサーバを止める
	// （VRAM などを持ち続けないように）
	AutoRelease        bool `json:"autoRelease"`
	AutoReleaseMinutes int  `json:"autoReleaseMinutes"`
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
	// Warnings は生成中に見つかった、生成を遅くしていたもの（通常より遅かった可能性がある）
	Warnings []tts.Warning `json:"warnings"`
	// ElapsedMs は生成にかかった時間（参照音声のアップロードから WAV の取得まで）
	ElapsedMs int64 `json:"elapsedMs"`
}

// VoiceService は Irodori-TTS で人物ごとの音声を作成する
type VoiceService struct {
	fileSvc  *FileService
	store    *tts.PersonStore
	server   *tts.Server
	settings *Settings
	// install は Mockrock が用意する Irodori-TTS 一式の置き場所
	install tts.Install

	// setupCancel は準備中なら準備を止める
	setupCancel context.CancelFunc
	// gpu は見つかった NVIDIA の GPU 名（gpuOnce で一度だけ調べる）
	gpu     string
	gpuOnce sync.Once

	mu     sync.Mutex
	config VoiceConfig
	cancel context.CancelFunc
	// generated はこのセッションで作成した音声（削除を許すのはこれだけ）
	generated map[string]struct{}
	// lastGenerate は最後に Generate した時刻（サーバが止まったら空に戻す）。自動解放はここから数える
	lastGenerate time.Time
	releaseTimer *time.Timer

	running atomic.Bool
}

// NewVoiceService は設定ファイルの voice（サーバ設定）と persons（人物）を使う。
// base は設定の置き場所で、生成した音声の既定の出力先（base\voices）にも使う
func NewVoiceService(fileSvc *FileService, settings *Settings, base string) (*VoiceService, error) {
	// 人物は作り直せないデータなので、読めなければ起動しない（既定値で上書きしないため）
	var persons []tts.Person
	if err := settings.Load("persons", &persons); err != nil {
		return nil, err
	}
	store := tts.NewPersonStore(persons, func(list []tts.Person) error {
		return settings.Save("persons", list)
	})
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	s := &VoiceService{
		fileSvc:   fileSvc,
		store:     store,
		server:    tts.NewServer(),
		settings:  settings,
		install:   tts.Install{Base: filepath.Join(cache, "mockrock", "tts")},
		generated: map[string]struct{}{},
		config: VoiceConfig{
			Host:      tts.DefaultHost,
			Port:      tts.DefaultPort,
			OutDir:    filepath.Join(base, "voices"),
			Managed:   true,
			SyncExtra: "cu128",

			AutoRelease:        true,
			AutoReleaseMinutes: 30,
		},
	}
	if home, err := os.UserHomeDir(); err == nil {
		dir := filepath.Join(home, "Documents", "Irodori-TTS")
		// 自分で用意した Irodori-TTS が既定の場所にあれば、それを使い続ける
		if _, err := os.Stat(filepath.Join(dir, tts.ServerScript)); err == nil {
			s.config.ServerDir = dir
			s.config.Managed = false
		}
	}
	if err := settings.Load("voice", &s.config); err != nil {
		return nil, err
	}

	s.fillRefHashes()

	s.server.OnLog = func(line string) {
		application.Get().Event.Emit("voice-server-log", line)
	}
	s.server.OnState = func(state string, err error) {
		if state == tts.StateStopped {
			// 次に起動したサーバを前回の Generate の時刻で止めないように
			s.mu.Lock()
			s.lastGenerate = time.Time{}
			s.armRelease()
			// 準備が終わったら取り消し用の context も片付ける
			if s.setupCancel != nil {
				s.setupCancel()
				s.setupCancel = nil
			}
			s.mu.Unlock()
		}
		st := ServerStatus{State: state}
		if errors.Is(err, tts.ErrNoGPU) {
			st.Error = T("go.error.noGPU")
		} else if err != nil {
			st.Error = err.Error()
		}
		application.Get().Event.Emit("voice-server-state", st)
	}
	return s, nil
}

// ServiceShutdown はアプリ終了時に起動したサーバを止める
func (s *VoiceService) ServiceShutdown() error {
	s.CancelSetup()
	return s.server.Stop()
}

// SetConfig は設定を反映して保存し、voice-config-changed で知らせる
// （設定画面で変えたホスト・ポートなどを TTS 画面が使うため）
func (s *VoiceService) SetConfig(cfg VoiceConfig) error {
	s.mu.Lock()
	if cfg == s.config {
		s.mu.Unlock()
		return nil
	}
	s.config = cfg
	s.armRelease()
	err := s.settings.Save("voice", cfg)
	s.mu.Unlock()
	application.Get().Event.Emit("voice-config-changed", cfg)
	return err
}

func (s *VoiceService) serverConfig() tts.ServerConfig {
	cfg := s.GetConfig()
	if cfg.Managed {
		return s.install.Config(cfg.Host, cfg.Port)
	}
	return tts.ServerConfig{Dir: cfg.ServerDir, UV: cfg.UV, Extra: cfg.SyncExtra, Host: cfg.Host, Port: cfg.Port}
}

// SetupStatus は Mockrock が用意する環境の状態（設定画面の表示用）
type SetupStatus struct {
	// Supported は準備できる OS か（Windows x64）
	Supported bool `json:"supported"`
	// GPU は見つかった NVIDIA の GPU 名（空なら無い。生成は cuda 固定なので準備できない）
	GPU string `json:"gpu"`
	// Ready は今の版で準備が済んでいるか。Installed は一度でも準備したか（false なら未準備、true なら更新）
	Ready     bool   `json:"ready"`
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	Dir       string `json:"dir"`
}

func (s *VoiceService) detectGPU() string {
	s.gpuOnce.Do(func() {
		if name, ok := tts.DetectGPU(); ok {
			s.gpu = name
		}
	})
	return s.gpu
}

// ResolvedUV は自分で用意したものを使うときの uv のパス（設定画面の表示用。見つからなければ空）
func (s *VoiceService) ResolvedUV() string {
	p, err := tts.ResolveUV(s.GetConfig().UV)
	if err != nil {
		return ""
	}
	return p
}

// GetReadiness はサーバを起動できるか（できなければフロントは「未準備」を出し、Start で設定画面を開く）。
// 自分で用意したものなら、ディレクトリに Irodori-TTS があるか・uv が見つかるかまで確かめる
func (s *VoiceService) GetReadiness() Readiness {
	cfg := s.GetConfig()
	if cfg.Managed {
		if s.server.State() == tts.StateSettingUp || !s.install.Ready() {
			return newReadiness(MissingSetup)
		}
		return newReadiness()
	}
	var missing []string
	if !fileExists(filepath.Join(cfg.ServerDir, tts.ServerScript)) {
		missing = append(missing, MissingServerDir)
	}
	if _, err := tts.ResolveUV(cfg.UV); err != nil {
		missing = append(missing, MissingUV)
	}
	return newReadiness(missing...)
}

// GetSetupStatus は Mockrock が用意する環境の状態を返す
func (s *VoiceService) GetSetupStatus() SetupStatus {
	st := SetupStatus{
		Supported: tts.SetupSupported(),
		Ready:     s.install.Ready(),
		Installed: s.install.Installed(),
		Version:   tts.IrodoriTag,
		Dir:       s.install.Base,
	}
	if st.Supported {
		st.GPU = s.detectGPU()
	}
	return st
}

// Setup は Mockrock が使う Irodori-TTS 一式（uv・ソース・Python 環境・モデル）を準備する。
// すぐに戻り、準備の間はサーバの状態が settingup になる。進み具合は voice-setup-progress、
// 出力はサーバの出力（voice-server-log）に出る。済んだ段階は記録するので、止めても次は続きから行う
func (s *VoiceService) Setup() error {
	if s.detectGPU() == "" {
		return errorT("go.error.noGPU")
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := s.server.Setup(ctx, s.install, func(p tts.SetupProgress) {
		application.Get().Event.Emit("voice-setup-progress", p)
	}); err != nil {
		cancel()
		return err
	}
	s.mu.Lock()
	s.setupCancel = cancel
	s.mu.Unlock()
	return nil
}

// CancelSetup は準備を止める
func (s *VoiceService) CancelSetup() {
	s.mu.Lock()
	cancel := s.setupCancel
	s.setupCancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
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
	if s.server.State() == tts.StateSettingUp {
		s.CancelSetup()
		return nil
	}
	return s.server.Stop()
}

func (s *VoiceService) GetServerStatus() ServerStatus {
	return ServerStatus{State: s.server.State()}
}

// ServerInfo はサーバ画面に出すサーバの情報
type ServerInfo struct {
	URL   string `json:"url"`
	Dir   string `json:"dir"`
	Model string `json:"model"`
	// Process は設定のポートで待ち受けているプロセス（見つからなければ nil）。external のサーバも含む
	Process *tts.ProcessInfo `json:"process"`
}

// GetServerInfo はサーバ画面の表示用に、接続先・モデルと待ち受けているプロセスの状態を返す
func (s *VoiceService) GetServerInfo() ServerInfo {
	cfg := s.GetConfig()
	info := ServerInfo{
		URL:   s.serverConfig().URL(),
		Dir:   s.serverConfig().Dir,
		Model: fmt.Sprintf("%s (%s, %s)", tts.Model, tts.Device, tts.Precision),
	}
	if p, ok := tts.LookupProcess(cfg.Port); ok {
		info.Process = &p
	}
	return info
}

func (s *VoiceService) GetServerLog() []string {
	return s.server.Logs()
}

// SelectServerDirectory は Irodori-TTS のディレクトリをダイアログで選択する
func (s *VoiceService) SelectServerDirectory(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	return dialogPath(application.Get().Dialog.OpenFile().AttachToWindow(owner).CanChooseDirectories(true).
		CanChooseFiles(false).PromptForSingleSelection())
}

// SelectUVBinary は uv の実行ファイルをダイアログで選択する
func (s *VoiceService) SelectUVBinary(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	dlg := application.Get().Dialog.OpenFile().AttachToWindow(owner)
	dlg.AddFilter(T("go.filter.executable"), "*.exe")
	return dialogPath(dlg.PromptForSingleSelection())
}

func (s *VoiceService) GetConfig() VoiceConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config
}

// CheckServer はサーバに接続できるかを返す。
// 届かないのは「起動していない」という状態であってエラーではないので、error にしない
// （error は Wails が呼び出しの失敗として標準出力に書く）。
// 生成など、操作としてアクセスして失敗したときはエラーとして返す
func (s *VoiceService) CheckServer() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return tts.NewClient(s.serverConfig().URL()).Ping(ctx) == nil
}

// ClearCache はサーバに読み込み済みのモデルを破棄させる（Irodori-TTS の _clear_runtime_cache）。次の生成で読み込み直す。
// VRAM が足りずに遅くなった状態から、他のアプリを終了した後に戻すためのもの
func (s *VoiceService) ClearCache() error {
	if s.running.Load() {
		return errorT("go.error.generating")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	port := s.GetConfig().Port
	before := tts.MemorySummary(port)
	err := tts.NewClient(s.serverConfig().URL()).ClearRuntime(ctx)
	// 破棄の前後でサーバのメモリがどう変わったかを残す（戻らなかったときに理由を追えるように）
	s.server.Log(fmt.Sprintf("[mockrock] clear cache: %s -> %s", before, tts.MemorySummary(port)))
	return err
}

func (s *VoiceService) ListPersons() []tts.Person {
	return s.store.List()
}

// SavePerson は ID が空なら新規作成（UUID v7 を採番）、あれば更新する
func (s *VoiceService) SavePerson(p tts.Person) (tts.Person, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return tts.Person{}, errorT("go.error.nameRequired")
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
func (s *VoiceService) SelectRefWavs(ctx context.Context) ([]string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return nil, nil
	}
	defer end()
	dlg := application.Get().Dialog.OpenFile().AttachToWindow(owner)
	dlg.AddFilter(T("go.filter.audio"), "*.wav;*.ogg;*.mp3;*.flac")
	dlg.AddFilter(T("go.filter.all"), "*.*")
	return dialogPaths(dlg.PromptForMultipleSelection())
}

// SelectOutputDirectory は出力先をダイアログで選択する
func (s *VoiceService) SelectOutputDirectory(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	return dialogPath(application.Get().Dialog.OpenFile().AttachToWindow(owner).CanChooseDirectories(true).
		CanChooseFiles(false).PromptForSingleSelection())
}

// Generate は音声作成をバックグラウンドで開始する。
// 完了は voice-complete イベントで通知する。
func (s *VoiceService) Generate(req VoiceRequest) error {

	if strings.TrimSpace(req.Text) == "" {
		return errorT("go.error.textRequired")
	}
	person, ok := s.store.Get(req.PersonID)
	if !ok {
		return errorT("go.error.personRequired")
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
		return errorT("go.error.alreadyRunning")
	}

	cfg := s.GetConfig()
	serverURL := s.serverConfig().URL()
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.lastGenerate = time.Now()
	s.armRelease()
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

		start := time.Now()
		warnings := s.watchLoad(ctx, cfg.Port, start)
		res, err := tts.NewClient(serverURL).Generate(ctx, treq)
		elapsed := time.Since(start)
		stopped := ctx.Err() != nil
		cancel()
		found := <-warnings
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
						Warnings:  found,
						ElapsedMs: elapsed.Milliseconds(),
					},
				})
				return
			}
		}
		if stopped {
			err = errorT("go.error.stopped")
		}
		app.Event.Emit("voice-complete", map[string]any{
			"error": err.Error(),
		})
	}()

	return nil
}

// releaseAt は自動解放する時刻を返す（しないときは false。s.mu を持って呼ぶ）
func (s *VoiceService) releaseAt() (time.Time, bool) {
	if !s.config.AutoRelease || s.config.AutoReleaseMinutes <= 0 || s.lastGenerate.IsZero() {
		return time.Time{}, false
	}
	return s.lastGenerate.Add(time.Duration(s.config.AutoReleaseMinutes) * time.Minute), true
}

// armRelease は自動解放のタイマーを、最後の Generate と今の設定から掛け直す（s.mu を持って呼ぶ）
func (s *VoiceService) armRelease() {
	if s.releaseTimer != nil {
		s.releaseTimer.Stop()
		s.releaseTimer = nil
	}
	if at, ok := s.releaseAt(); ok {
		s.releaseTimer = time.AfterFunc(max(time.Until(at), 0), s.autoRelease)
	}
}

// autoRelease は自動解放の時刻になったらサーバを止める。
// 止めるのはこのアプリから起動して running のサーバだけ（external は止められない）
func (s *VoiceService) autoRelease() {
	s.mu.Lock()
	// 発火と同時に Generate や設定の変更で掛け直されていれば、そちらに任せる
	at, ok := s.releaseAt()
	if !ok || time.Now().Before(at) {
		s.mu.Unlock()
		return
	}
	if s.running.Load() {
		// 生成中は止めない。終わるまで少しずつ待つ
		s.releaseTimer = time.AfterFunc(time.Minute, s.autoRelease)
		s.mu.Unlock()
		return
	}
	minutes := s.config.AutoReleaseMinutes
	s.mu.Unlock()

	if s.server.State() != tts.StateRunning {
		return
	}
	s.server.Log(fmt.Sprintf("[mockrock] auto release: %d min since the last generate", minutes))
	if err := s.server.Stop(); err != nil {
		s.server.Log("[mockrock] auto release: " + err.Error())
	}
}

// loadWatchInterval は生成中にサーバのメモリや他のプロセスの負荷を調べる間隔
const loadWatchInterval = 2 * time.Second

// watchLoad は ctx が終わるまでサーバのメモリと他のプロセスの負荷を定期的に調べ、
// 生成を遅くしているものが見つかるたびに voice-warning で通知する（種類ごとに 1 回）。
// 終わったら見つかった警告を返し、見た値をサーバのログに 1 行残す（遅かった理由を後から追えるように）
func (s *VoiceService) watchLoad(ctx context.Context, port int, start time.Time) <-chan []tts.Warning {
	done := make(chan []tts.Warning, 1)
	go func() {
		w := tts.NewWatch(port)
		defer w.Close()
		var found []tts.Warning
		t := time.NewTicker(loadWatchInterval)
		defer t.Stop()
		for {
			for _, warn := range w.Check() {
				if ctx.Err() != nil {
					break
				}
				found = append(found, warn)
				who := warn.Process
				if warn.Memory > 0 {
					who += fmt.Sprintf(" VRAM %.2f GB", float64(warn.Memory)/(1<<30))
				}
				s.server.Log(fmt.Sprintf("[mockrock] warning %s %s at %.0f s: %s",
					warn.Kind, who, time.Since(start).Seconds(), w.Summary()))
				application.Get().Event.Emit("voice-warning", warn)
			}
			select {
			case <-ctx.Done():
				s.server.Log(fmt.Sprintf("[mockrock] generate %.1f s: %s", time.Since(start).Seconds(), w.Summary()))
				done <- found
				return
			case <-t.C:
			}
		}
	}()
	return done
}

// DeleteVoice は作成した音声をごみ箱へ移す（このセッションで作成したものに限る）
func (s *VoiceService) DeleteVoice(path string) error {
	s.mu.Lock()
	_, ok := s.generated[path]
	s.mu.Unlock()
	if !ok {
		return errorT("go.error.notGenerated", "name", filepath.Base(path))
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
