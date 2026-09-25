//go:build windows

package tts

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi                = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")

	pdh                             = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQueryW               = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounterW       = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData         = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedCounterArray = pdh.NewProc("PdhGetFormattedCounterArrayW")
	procPdhGetFormattedCounterValue = pdh.NewProc("PdhGetFormattedCounterValue")
	procPdhCloseQuery               = pdh.NewProc("PdhCloseQuery")
)

const (
	tcpTableOwnerPIDListener = 3
	pdhFmtDouble             = 0x200
	pdhFmtLarge              = 0x400
	pdhFmtNoCap100           = 0x8000
	pdhMoreData              = 0x800007D2
)

// listenerPID は IPv4 で port を待ち受けているプロセスを返す。
// uv → python → python と子孫ができるが、待ち受けているのは実際にモデルを持つ python。
// mockrock が起動したサーバでも別途起動したサーバでも同じように見つかる。
func listenerPID(port int) (uint32, bool) {

	var size uint32
	procGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0,
		windows.AF_INET, tcpTableOwnerPIDListener, 0)
	if size == 0 {
		return 0, false
	}
	buf := make([]byte, size)
	r, _, _ := procGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
		windows.AF_INET, tcpTableOwnerPIDListener, 0)
	if r != 0 {
		return 0, false
	}

	// MIB_TCPTABLE_OWNER_PID: 件数の後に MIB_TCPROW_OWNER_PID（uint32 × 6）が並ぶ
	type row struct {
		State, LocalAddr, LocalPort, RemoteAddr, RemotePort, PID uint32
	}
	n := *(*uint32)(unsafe.Pointer(&buf[0]))
	rows := unsafe.Slice((*row)(unsafe.Pointer(&buf[4])), n)
	for _, r := range rows {
		// ポートは下位 16 ビットにネットワークバイトオーダーで入っている
		p := int(r.LocalPort&0xff)<<8 | int(r.LocalPort>>8&0xff)
		if p == port {
			return r.PID, true
		}
	}
	return 0, false
}

// processGPUMemory はプロセスが使っている GPU の専用メモリ（VRAM）と共有メモリ（メインメモリ側）を
// バイトで返す。パフォーマンスカウンタ \GPU Process Memory(pid_<PID>_luid_*)\{Dedicated,Shared} Usage の合計。
// luid は専用メモリを最も使っている GPU（インスタンス名の luid_ の後ろ）。
func processGPUMemory(pid uint32) (dedicated, shared uint64, luid string, ok bool) {

	query, ok := openQuery()
	if !ok {
		return 0, 0, "", false
	}
	defer procPdhCloseQuery.Call(uintptr(query))

	counters, ok := addCounters(query, `\GPU Process Memory(*)\Dedicated Usage`, `\GPU Process Memory(*)\Shared Usage`)
	if !ok {
		return 0, 0, "", false
	}
	// 生の値のカウンタなので 1 回の収集で読める
	if r, _, _ := procPdhCollectQueryData.Call(uintptr(query)); r != 0 {
		return 0, 0, "", false
	}

	prefix := fmt.Sprintf("pid_%d_", pid)
	sum := func(counter windows.Handle) (uint64, string, bool) {
		items, ok := counterArray(counter, pdhFmtLarge)
		if !ok {
			return 0, "", false
		}
		var total, max uint64
		var luid string
		found := false
		for _, it := range items {
			if !strings.HasPrefix(it.name, prefix) {
				continue
			}
			v := uint64(int64(it.bits))
			total += v
			if v >= max {
				max, luid = v, instanceLUID(it.name)
			}
			found = true
		}
		return total, luid, found
	}
	if dedicated, luid, ok = sum(counters[0]); !ok {
		return 0, 0, "", false
	}
	if shared, _, ok = sum(counters[1]); !ok {
		return 0, 0, "", false
	}
	return dedicated, shared, luid, true
}

// gpuDedicated は全プロセスの GPU ごとの専用メモリ（\GPU Process Memory(*)\Dedicated Usage）
func gpuDedicated() []gpuMem {
	query, ok := openQuery()
	if !ok {
		return nil
	}
	defer procPdhCloseQuery.Call(uintptr(query))
	counters, ok := addCounters(query, `\GPU Process Memory(*)\Dedicated Usage`)
	if !ok {
		return nil
	}
	if r, _, _ := procPdhCollectQueryData.Call(uintptr(query)); r != 0 {
		return nil
	}
	items, ok := counterArray(counters[0], pdhFmtLarge)
	if !ok {
		return nil
	}
	var list []gpuMem
	for _, it := range items {
		if pid, ok := instancePID(it.name); ok {
			list = append(list, gpuMem{pid: pid, luid: instanceLUID(it.name), bytes: uint64(int64(it.bits))})
		}
	}
	return list
}

// loadQuery は他のプロセスの負荷を読むために、生成中ずっと開いておくクエリ。
// 使用率のカウンタは 2 回の収集の差から求めるので、同じクエリで収集し続ける
type loadQuery struct {
	query    windows.Handle
	gpu      windows.Handle // \GPU Engine(*)\Utilization Percentage
	cpu      windows.Handle // \Processor(_Total)\% Processor Time
	procTime windows.Handle // \Process(*)\% Processor Time
	procID   windows.Handle // \Process(*)\ID Process
	primed   bool
}

func openLoadQuery() (*loadQuery, bool) {
	query, ok := openQuery()
	if !ok {
		return nil, false
	}
	c, ok := addCounters(query,
		`\GPU Engine(*)\Utilization Percentage`,
		`\Processor(_Total)\% Processor Time`,
		`\Process(*)\% Processor Time`,
		`\Process(*)\ID Process`)
	if !ok {
		procPdhCloseQuery.Call(uintptr(query))
		return nil, false
	}
	return &loadQuery{query: query, gpu: c[0], cpu: c[1], procTime: c[2], procID: c[3]}, true
}

func (q *loadQuery) close() {
	procPdhCloseQuery.Call(uintptr(q.query))
}

// collect は前回の収集からのあいだの負荷を返す。最初の 1 回は前回が無いので false
func (q *loadQuery) collect() (loadSample, bool) {
	if r, _, _ := procPdhCollectQueryData.Call(uintptr(q.query)); r != 0 {
		return loadSample{}, false
	}
	if !q.primed {
		q.primed = true
		return loadSample{}, false
	}

	var s loadSample

	// pid_<PID>_luid_<LUID>_phys_0_eng_<N>_engtype_<TYPE>。CUDA / OptiX の計算も 3D に出る。
	// TYPE の大文字小文字は環境で違う（PDH は 3D、PowerShell の Get-Counter は 3d と見せる）
	if items, ok := counterArray(q.gpu, pdhFmtDouble|pdhFmtNoCap100); ok {
		for _, it := range items {
			_, engtype, _ := strings.Cut(it.name, "_engtype_")
			engtype = strings.ToLower(engtype)
			if engtype != "3d" && engtype != "cuda" && !strings.HasPrefix(engtype, "compute") {
				continue
			}
			pid, ok := instancePID(it.name)
			if !ok || pid == 0 {
				continue
			}
			s.gpu = append(s.gpu, gpuUse{pid: pid, luid: instanceLUID(it.name), percent: math.Float64frombits(it.bits)})
		}
	}

	var v struct {
		CStatus uint32
		_       uint32
		Value   float64
	}
	if r, _, _ := procPdhGetFormattedCounterValue.Call(uintptr(q.cpu), pdhFmtDouble, 0,
		uintptr(unsafe.Pointer(&v))); r == 0 && v.CStatus == 0 {
		s.cpu = v.Value
	}

	// インスタンス名（blender, python#1 など）で ID Process と突き合わせる。
	// % Processor Time は 1 コアあたりの % なので、論理プロセッサ数で割って全体に対する % にする
	ids := map[string]uint32{}
	if items, ok := counterArray(q.procID, pdhFmtLarge); ok {
		for _, it := range items {
			ids[it.name] = uint32(int64(it.bits))
		}
	}
	if items, ok := counterArray(q.procTime, pdhFmtDouble|pdhFmtNoCap100); ok {
		s.procs = map[uint32]procCPU{}
		n := float64(runtime.NumCPU())
		for _, it := range items {
			pid, ok := ids[it.name]
			if !ok || pid == 0 { // Idle と _Total は 0
				continue
			}
			name, _, _ := strings.Cut(it.name, "#")
			s.procs[pid] = procCPU{name: name, percent: math.Float64frombits(it.bits) / n}
		}
	}
	return s, true
}

// processName はプロセスの実行ファイル名（拡張子なし）。分からなければ pid_<PID>。
// dwm など保護されたプロセスは開けないので、プロセス一覧（スナップショット）から探す
func processName(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err == nil {
		defer windows.CloseHandle(h)
		buf := make([]uint16, windows.MAX_PATH)
		size := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) == nil {
			base := filepath.Base(windows.UTF16ToString(buf[:size]))
			return strings.TrimSuffix(base, filepath.Ext(base))
		}
	}
	if name, ok := snapshotName(pid); ok {
		return name
	}
	return fmt.Sprintf("pid_%d", pid)
}

func snapshotName(pid uint32) (string, bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID == pid {
			base := windows.UTF16ToString(e.ExeFile[:])
			return strings.TrimSuffix(base, filepath.Ext(base)), true
		}
	}
	return "", false
}

// instancePID は pid_<PID>_... の PID
func instancePID(name string) (uint32, bool) {
	rest, ok := strings.CutPrefix(name, "pid_")
	if !ok {
		return 0, false
	}
	num, _, _ := strings.Cut(rest, "_")
	pid, err := strconv.ParseUint(num, 10, 32)
	return uint32(pid), err == nil
}

// instanceLUID は ..._luid_<LUID>_phys_... の LUID（GPU の識別子）
func instanceLUID(name string) string {
	_, rest, ok := strings.Cut(name, "_luid_")
	if !ok {
		return ""
	}
	luid, _, _ := strings.Cut(rest, "_phys")
	return luid
}

func openQuery() (windows.Handle, bool) {
	var query windows.Handle
	if r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&query))); r != 0 {
		return 0, false
	}
	return query, true
}

func addCounters(query windows.Handle, names ...string) ([]windows.Handle, bool) {
	counters := make([]windows.Handle, len(names))
	for i, name := range names {
		path, _ := windows.UTF16PtrFromString(name)
		if r, _, _ := procPdhAddEnglishCounterW.Call(uintptr(query), uintptr(unsafe.Pointer(path)), 0,
			uintptr(unsafe.Pointer(&counters[i]))); r != 0 {
			return nil, false
		}
	}
	return counters, true
}

// counterItem はカウンタのインスタンス 1 つ。bits は format に応じて int64 か float64 のビット列
type counterItem struct {
	name string
	bits uint64
}

// counterArray はカウンタの全インスタンスの値を返す（値が読めないインスタンスは除く）
func counterArray(counter windows.Handle, format uint32) ([]counterItem, bool) {

	var size, count uint32
	r, _, _ := procPdhGetFormattedCounterArray.Call(uintptr(counter), uintptr(format),
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if r != pdhMoreData || size == 0 {
		return nil, false
	}
	buf := make([]byte, size)
	r, _, _ = procPdhGetFormattedCounterArray.Call(uintptr(counter), uintptr(format),
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return nil, false
	}

	// PDH_FMT_COUNTERVALUE_ITEM_W: 名前へのポインタ、CStatus（+詰め物）、値（共用体 8 バイト）
	type item struct {
		Name    *uint16
		CStatus uint32
		_       uint32
		Value   uint64
	}
	items := make([]counterItem, 0, count)
	for _, it := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), count) {
		if it.CStatus != 0 {
			continue
		}
		items = append(items, counterItem{name: windows.UTF16PtrToString(it.Name), bits: it.Value})
	}
	return items, true
}
