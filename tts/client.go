// Package tts は Irodori-TTS（Gradio）の API サーバを呼び出して音声を作成する。
//
// サーバ側には話者を管理する仕組みがないため、人物（Person）はこちらで保持し、
// 生成のたびにキャプション・シード・参照音声を組み立てて送る。
package tts

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Irodori-TTS（gradio_app_voicedesign.py）の既定の待ち受け先
const (
	DefaultHost   = "127.0.0.1"
	DefaultPort   = 7861
	DefaultServer = "http://127.0.0.1:7861/"
)

// 生成に使うモデルと実行環境（固定）。GPU が足りなくても CPU には落とさない
const (
	Model     = "Aratako/Irodori-TTS-v4.1-Small"
	Device    = "cuda"
	Precision = "fp32"
)

// ServerURL はホストとポートから API の URL を組み立てる
func ServerURL(host string, port int) string {
	host = strings.TrimSpace(host)
	if host == "" {
		host = DefaultHost
	}
	if port <= 0 {
		port = DefaultPort
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
}

// Client は Irodori-TTS の Gradio API クライアント
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultServer
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    http.DefaultClient,
	}
}

// Request は1回の生成の指定
type Request struct {
	Text    string
	Caption string
	// RefWavs は参照音声（ローカルパス）。空なら参照なしモード
	RefWavs []string
	// Seed は空ならランダム
	Seed string
	// Seconds は空なら自動
	Seconds       string
	NumSteps      string
	DurationScale float64
	CFGText       float64
	CFGCaption    float64
	CFGSpeaker    float64
}

// DefaultRequest はサーバ UI の既定値を埋めた Request を返す
func DefaultRequest() Request {
	return Request{
		DurationScale: 1.0,
		CFGText:       3.0,
		CFGCaption:    4.0,
		CFGSpeaker:    5.0,
	}
}

// Result は生成結果
type Result struct {
	// WAV はダウンロードした音声データ
	WAV []byte
	// SeedUsed はサーバが実際に使ったシード（ランダム時の再現用）
	SeedUsed string
	Log      string
}

var seedRe = regexp.MustCompile(`seed_used:\s*(\d+)`)

// Generate はテキストを音声にする
func (c *Client) Generate(ctx context.Context, req Request) (*Result, error) {

	if strings.TrimSpace(req.Text) == "" {
		return nil, fmt.Errorf("text is required")
	}

	refs := []any{}
	for _, p := range req.RefWavs {
		remote, err := c.upload(ctx, p)
		if err != nil {
			return nil, fmt.Errorf("upload %s: %w", filepath.Base(p), err)
		}
		refs = append(refs, map[string]any{
			"path":      remote,
			"orig_name": filepath.Base(p),
			"meta":      map[string]string{"_type": "gradio.FileData"},
		})
	}

	// /_run_generation の引数順（/gradio_api/info で確認できる）
	data := []any{
		Model, Device, Precision, Device, Precision,
		req.Text,
		req.Caption,
		refs,
		req.NumSteps,
		1, // num_candidates
		req.Seed,
		req.Seconds,
		req.DurationScale,
		"linear", -1.0,
		"independent",
		req.CFGText,
		req.CFGCaption,
		req.CFGSpeaker,
		"",       // cfg_scale_raw
		0.5, 1.0, // cfg_min_t, cfg_max_t
		true, // context_kv_cache
		"", "", "", "", "", "", "",
	}

	out, err := c.call(ctx, "_run_generation", data)
	if err != nil {
		return nil, err
	}

	var outputs []json.RawMessage
	if err := json.Unmarshal(out, &outputs); err != nil {
		return nil, fmt.Errorf("decode result: %w", err)
	}
	if len(outputs) < 2 {
		return nil, fmt.Errorf("unexpected result: %s", out)
	}

	var runLog string
	json.Unmarshal(outputs[len(outputs)-2], &runLog)

	var first struct {
		Value *struct {
			URL string `json:"url"`
		} `json:"value"`
	}
	if err := json.Unmarshal(outputs[0], &first); err != nil || first.Value == nil {
		return nil, fmt.Errorf("no audio returned: %s", runLog)
	}

	wav, err := c.download(ctx, first.Value.URL)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}

	res := &Result{WAV: wav, Log: runLog}
	if m := seedRe.FindStringSubmatch(runLog); m != nil {
		res.SeedUsed = m[1]
	}
	return res, nil
}

// Ping はサーバが応答するかを確認する
func (c *Client) Ping(ctx context.Context) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/gradio_api/info", nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %s", resp.Status)
	}
	return nil
}

// ClearRuntime は読み込み済みのモデルを破棄させる（次の生成で読み込み直される）。
// VRAM が足りずにモデルの一部がメインメモリに置かれて遅くなったとき、VRAM が空いてから
// 呼ぶと全部 VRAM に載せ直せる（サーバの再起動は要らない）。
func (c *Client) ClearRuntime(ctx context.Context) error {
	_, err := c.call(ctx, "_clear_runtime_cache", []any{})
	return err
}

// call は Gradio の call API（POST でイベントIDを得て SSE で結果を待つ）を実行する
func (c *Client) call(ctx context.Context, api string, data []any) (json.RawMessage, error) {

	body, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return nil, err
	}

	endpoint := c.BaseURL + "/gradio_api/call/" + api
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("call %s: %s %s", api, resp.Status, b)
	}

	var ev struct {
		EventID string `json:"event_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ev); err != nil {
		return nil, fmt.Errorf("call %s: %w", api, err)
	}

	r, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/"+ev.EventID, nil)
	if err != nil {
		return nil, err
	}
	sse, err := c.HTTP.Do(r)
	if err != nil {
		return nil, err
	}
	defer sse.Body.Close()

	sc := bufio.NewScanner(sse.Body)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	event := ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			switch event {
			case "complete":
				return json.RawMessage(payload), nil
			case "error":
				return nil, fmt.Errorf("server error: %s", payload)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("call %s: stream closed without result", api)
}

// upload はローカルファイルをサーバへ送り、サーバ側のパスを返す
func (c *Client) upload(ctx context.Context, path string) (string, error) {

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("files", filepath.Base(path))
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(fw, f); err != nil {
		return "", err
	}
	mw.Close()

	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/gradio_api/upload", &buf)
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.HTTP.Do(r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("%s %s", resp.Status, b)
	}

	var paths []string
	if err := json.NewDecoder(resp.Body).Decode(&paths); err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("empty upload response")
	}
	return paths[0], nil
}

// download は生成結果の URL から音声を取得する。
// Gradio が返す URL は Windows パスの "\" を含むためエスケープし直す。
func (c *Client) download(ctx context.Context, fileURL string) ([]byte, error) {

	const marker = "/gradio_api/file="
	i := strings.Index(fileURL, marker)
	if i < 0 {
		return nil, fmt.Errorf("unexpected file url: %s", fileURL)
	}
	u := c.BaseURL + marker + url.PathEscape(fileURL[i+len(marker):])

	r, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}
