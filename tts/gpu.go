package tts

import (
	"fmt"
	"strings"
)

// SpillRatio 以上の割合でサーバのメモリが共有メモリ（メインメモリ側）に置かれていれば、
// 普段より多く VRAM からあふれている（遅くなっている）とみなす。
//
// Windows の NVIDIA ドライバは、VRAM が足りないとサーバのメモリの一部をメインメモリに置く
// （Sysmem Fallback）。エラーにはならず生成が何倍も遅くなり、他のアプリ（ゲームなど）を
// 終了しても VRAM へは戻らない（PyTorch が確保したメモリを持ち続けるため）。
//
// 他のアプリ（Blender など）も VRAM を使うため、普段の使い方でも共有メモリは 0 にならない。
// 実測（RTX 8GB、fp32、参照音声あり）: 普段 16〜19%（1.0〜1.2GB / 合計 6.5GB、約 20 秒）、
// ゲーム中 24〜35%（1.6〜2.3GB、36〜90 秒）。合計は参照音声などで変わるので割合で見る。
// VRAM 全体の使用率は満杯の手前で行き来するので目安にならない。
const SpillRatio = 0.22

// 他のプロセスとの取り合い。GPU は時分割で共有されるので、他のプロセス（Blender の Cycles の
// GPU レンダリング、ゲームなど）が GPU を使い続けているあいだは生成が何十倍も遅くなる
// （実測: 普段 約 10 秒 → Blender のレンダリング中 800 秒）。CPU も使い切られていれば遅くなる。
const (
	// GPUBusyPercent 以上サーバ以外の 1 プロセスが GPU（3D エンジン）を使っていれば取り合っている。
	// CUDA / OptiX の計算も 3D エンジンの使用率に出る（Blender の Cycles で確認）
	GPUBusyPercent = 50
	// CPUBusyPercent 以上 CPU 全体が使われていれば使い切られている
	CPUBusyPercent = 90
	// busySamples 回続けて超えたときだけ警告する（ビューポートの再描画など一瞬の負荷は除く）
	busySamples = 2
	// gpuLogPercent 未満の他のプロセスの GPU 使用はログに出さない（画面の描画など）
	gpuLogPercent = 10
)

// あふれたときに VRAM を持っている他のアプリも伝える（何を閉じれば・止めればよいか分かるように）。
// VRAM は先に確保した側が持ち続ける。Blender の 3D ビューポートがレンダリング表示（Rendered）だと
// Cycles がシーンを VRAM に載せたままにし（実測 1.4GB）、Clear cache してもモデルの読み直しで
// またあふれる。ビューポートを Solid にしてから Clear cache すると戻り、その後 Rendered に戻しても
// サーバのモデルは VRAM に残る（あとから確保した Blender の側があふれる）。
const (
	// vramReportMin に満たないアプリは原因として挙げない
	vramReportMin = 256 << 20
)

// vramIgnore は VRAM を持っていても原因として挙げないプロセス。
// dwm（画面の合成）はカウンタが実際より大きく出る（実測 8GB の GPU で 13GB）うえ、終了できない
var vramIgnore = map[string]bool{"dwm": true, "csrss": true}

const (
	// loadingDelta を超えて専用メモリが前回から変わっていれば、モデルを読み込み中とみなす
	loadingDelta = 64 << 20
	// minLoaded に満たなければモデルを読み込んでいない（Clear cache の直後で読み込み前など）。
	// 実測: 読み込み前 約 300MB、読み込み後 4GB 以上
	minLoaded = 1 << 30
)

// 警告の種類
const (
	WarnSpill = "spill" // サーバのメモリがメインメモリへあふれている
	WarnGPU   = "gpu"   // 他のプロセスが GPU を使っている
	WarnCPU   = "cpu"   // CPU が使い切られている
)

// Warning は生成を遅くしているもの。Process は原因とみられるプロセス名（分かれば）。
// Memory は spill のとき、そのプロセス（同名のものの合計）が持っている VRAM
type Warning struct {
	Kind    string `json:"kind"`
	Process string `json:"process,omitempty"`
	Memory  uint64 `json:"memory,omitempty"`
}

// Watch は 1 回の生成のあいだ、生成を遅くしているものがないかを調べる。
// 生成ごとに新しく作る（前の生成の値は持ち越さない）。使い終わったら Close する。
//
// Clear cache の直後はモデルが無く、専用メモリが少ないぶん割合が大きく出る（約 30%）。
// 読み込み中も専用メモリだけが増えていくので同様。合計が minLoaded 以上で、専用メモリが
// 前回から変わっていない（読み込みが終わった）ときだけあふれを判定する。
// 読み込みが終わると PyTorch は専用メモリをほとんど増減させない。
type Watch struct {
	port int
	load *loadQuery

	prev uint64
	has  bool
	// luid はサーバが使っている GPU（他のプロセスの負荷は同じ GPU のものだけ見る）
	luid string

	gpuRun, cpuRun int
	warned         map[string]bool

	// ログ用（最後に読めた値と、生成中の最大値）
	dedicated, shared uint64
	maxSpill          float64
	maxGPU, maxCPU    float64
	maxGPUProc        string
	maxCPUProc        string
	maxCPUProcPercent float64
}

// NewWatch は port で待ち受けているサーバを見張る。
// 他のプロセスの負荷は前回からの差で求めるので、最初の Check では分からない
func NewWatch(port int) *Watch {
	w := &Watch{port: port, warned: map[string]bool{}}
	w.load, _ = openLoadQuery()
	return w
}

func (w *Watch) Close() {
	if w.load != nil {
		w.load.close()
		w.load = nil
	}
}

// Check は今回新たに見つかった警告を返す（同じ種類は 1 回の生成で 1 回だけ）。
// 値が読めない環境や読み込み中は警告しない（判断できないものは警告しない）。
// 比べる相手はこの生成の中の直前の値だけなので、いつサーバを起動したかに関係なく使える。
func (w *Watch) Check() []Warning {
	pid, hasPID := listenerPID(w.port)

	var found []Warning
	add := func(warn Warning) {
		if !w.warned[warn.Kind] {
			w.warned[warn.Kind] = true
			found = append(found, warn)
		}
	}

	if hasPID && !w.warned[WarnSpill] && w.checkSpill(pid) {
		name, mem := topVRAM(pid, w.luid)
		add(Warning{Kind: WarnSpill, Process: name, Memory: mem})
	}

	if w.load != nil {
		if s, ok := w.load.collect(); ok {
			gpuProc, gpu := s.topGPU(pid, w.luid)
			if gpu > w.maxGPU {
				w.maxGPU, w.maxGPUProc = gpu, gpuProc
			}
			w.gpuRun = countRun(w.gpuRun, gpu >= GPUBusyPercent)
			if w.gpuRun >= busySamples {
				add(Warning{Kind: WarnGPU, Process: gpuProc})
			}

			cpuProc, cpuProcPercent := s.topCPU(pid)
			if s.cpu > w.maxCPU {
				w.maxCPU, w.maxCPUProc, w.maxCPUProcPercent = s.cpu, cpuProc, cpuProcPercent
			}
			w.cpuRun = countRun(w.cpuRun, s.cpu >= CPUBusyPercent)
			if w.cpuRun >= busySamples {
				add(Warning{Kind: WarnCPU, Process: cpuProc})
			}
		}
	}
	return found
}

func (w *Watch) checkSpill(pid uint32) bool {
	dedicated, shared, luid, ok := processGPUMemory(pid)
	if !ok {
		return false
	}
	w.dedicated, w.shared, w.luid = dedicated, shared, luid
	if dedicated+shared < minLoaded {
		return false
	}
	prev, has := w.prev, w.has
	w.prev, w.has = dedicated, true
	if !has || absDiff(dedicated, prev) > loadingDelta {
		return false
	}
	ratio := float64(shared) / float64(dedicated+shared)
	if ratio > w.maxSpill {
		w.maxSpill = ratio
	}
	return ratio >= SpillRatio
}

// Summary は生成中に見た値をログ用の 1 行にする
func (w *Watch) Summary() string {
	var parts []string
	if w.dedicated+w.shared > 0 {
		parts = append(parts, fmt.Sprintf("server %s, max %.0f%%", memoryText(w.dedicated, w.shared), 100*w.maxSpill))
	}
	if w.maxGPU >= gpuLogPercent {
		parts = append(parts, fmt.Sprintf("GPU by others max %.0f%% (%s)", w.maxGPU, w.maxGPUProc))
	}
	if w.maxCPU > 0 {
		s := fmt.Sprintf("CPU max %.0f%%", w.maxCPU)
		if w.maxCPUProc != "" {
			s += fmt.Sprintf(" (%s %.0f%%)", w.maxCPUProc, w.maxCPUProcPercent)
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

// ProcessInfo は port で待ち受けているサーバのプロセスと GPU メモリ（表示用）
type ProcessInfo struct {
	PID       uint32 `json:"pid"`
	Name      string `json:"name"`
	Dedicated uint64 `json:"dedicated"`
	Shared    uint64 `json:"shared"`
	// HasMemory は GPU メモリが読めたか（GPU を使う前や Windows 以外では false）
	HasMemory bool `json:"hasMemory"`
}

// LookupProcess は port で待ち受けているプロセスを調べる。見つからなければ false
func LookupProcess(port int) (ProcessInfo, bool) {
	pid, ok := listenerPID(port)
	if !ok {
		return ProcessInfo{}, false
	}
	info := ProcessInfo{PID: pid, Name: processName(pid)}
	info.Dedicated, info.Shared, _, info.HasMemory = processGPUMemory(pid)
	return info, true
}

// MemorySummary は port で待ち受けているサーバの GPU メモリをログ用の文字列にする
func MemorySummary(port int) string {
	pid, ok := listenerPID(port)
	if !ok {
		return "server not found"
	}
	dedicated, shared, _, ok := processGPUMemory(pid)
	if !ok {
		return "unknown"
	}
	return memoryText(dedicated, shared)
}

func memoryText(dedicated, shared uint64) string {
	ratio := 0.0
	if dedicated+shared > 0 {
		ratio = 100 * float64(shared) / float64(dedicated+shared)
	}
	return fmt.Sprintf("VRAM %s + shared %s (%.0f%%)", gib(dedicated), gib(shared), ratio)
}

// topVRAM はサーバ（exclude）以外で、サーバと同じ GPU の VRAM を最も持っているアプリの名前と量。
// 同じ名前のプロセス（Blender を 2 つ開いているなど）は合計する。vramReportMin に満たなければ空
func topVRAM(exclude uint32, luid string) (string, uint64) {
	byName := map[string]uint64{}
	for _, m := range gpuDedicated() {
		if m.pid == exclude || m.pid == 0 || (luid != "" && m.luid != luid) {
			continue
		}
		name := processName(m.pid)
		if vramIgnore[strings.ToLower(name)] {
			continue
		}
		byName[name] += m.bytes
	}
	var top string
	var max uint64
	for name, b := range byName {
		if b > max {
			top, max = name, b
		}
	}
	if max < vramReportMin {
		return "", 0
	}
	return top, max
}

// gpuMem はプロセス・GPU ごとの専用メモリ（VRAM）
type gpuMem struct {
	pid   uint32
	luid  string
	bytes uint64
}

func countRun(run int, over bool) int {
	if over {
		return run + 1
	}
	return 0
}

func gib(b uint64) string {
	return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
}

func absDiff(a, b uint64) uint64 {
	if a > b {
		return a - b
	}
	return b - a
}

// loadSample は前回の収集からのあいだの負荷
type loadSample struct {
	// gpu はプロセス・GPU ごとの GPU（3D エンジン）の使用率（%）
	gpu []gpuUse
	// cpu は CPU 全体の使用率（%）
	cpu float64
	// procs はプロセスごとの CPU 使用率（CPU 全体に対する %）
	procs map[uint32]procCPU
}

type gpuUse struct {
	pid     uint32
	luid    string
	percent float64
}

type procCPU struct {
	name    string
	percent float64
}

// topGPU はサーバ（exclude）以外で GPU を最も使っているプロセスの名前と使用率。
// luid が分かっていればサーバと同じ GPU だけを見る（内蔵 GPU の動画再生などは取り合わない）
func (s loadSample) topGPU(exclude uint32, luid string) (string, float64) {
	var top uint32
	var max float64
	for _, u := range s.gpu {
		if u.pid != exclude && (luid == "" || u.luid == luid) && u.percent > max {
			top, max = u.pid, u.percent
		}
	}
	if max == 0 {
		return "", 0
	}
	return processName(top), max
}

// topCPU はサーバ（exclude）以外で CPU を最も使っているプロセスの名前と使用率
func (s loadSample) topCPU(exclude uint32) (string, float64) {
	var top procCPU
	for pid, p := range s.procs {
		if pid != exclude && p.percent > top.percent {
			top = p
		}
	}
	return top.name, top.percent
}
