//go:build windows

package tts

import (
	"fmt"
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
	procPdhCloseQuery               = pdh.NewProc("PdhCloseQuery")
)

const (
	tcpTableOwnerPIDListener = 3
	pdhFmtLarge              = 0x400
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
func processGPUMemory(pid uint32) (dedicated, shared uint64, ok bool) {

	var query windows.Handle
	if r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&query))); r != 0 {
		return 0, 0, false
	}
	defer procPdhCloseQuery.Call(uintptr(query))

	var counters [2]windows.Handle
	for i, name := range []string{`\GPU Process Memory(*)\Dedicated Usage`, `\GPU Process Memory(*)\Shared Usage`} {
		path, _ := windows.UTF16PtrFromString(name)
		if r, _, _ := procPdhAddEnglishCounterW.Call(uintptr(query), uintptr(unsafe.Pointer(path)), 0,
			uintptr(unsafe.Pointer(&counters[i]))); r != 0 {
			return 0, 0, false
		}
	}
	// 生の値のカウンタなので 1 回の収集で読める
	if r, _, _ := procPdhCollectQueryData.Call(uintptr(query)); r != 0 {
		return 0, 0, false
	}

	prefix := fmt.Sprintf("pid_%d_", pid)
	if dedicated, ok = sumCounter(counters[0], prefix); !ok {
		return 0, 0, false
	}
	if shared, ok = sumCounter(counters[1], prefix); !ok {
		return 0, 0, false
	}
	return dedicated, shared, true
}

// sumCounter はカウンタのインスタンスのうち、名前が prefix で始まるものの値を合計する
func sumCounter(counter windows.Handle, prefix string) (uint64, bool) {

	var size, count uint32
	r, _, _ := procPdhGetFormattedCounterArray.Call(uintptr(counter), pdhFmtLarge,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if r != pdhMoreData || size == 0 {
		return 0, false
	}
	buf := make([]byte, size)
	r, _, _ = procPdhGetFormattedCounterArray.Call(uintptr(counter), pdhFmtLarge,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return 0, false
	}

	// PDH_FMT_COUNTERVALUE_ITEM_W: 名前へのポインタ、CStatus（+詰め物）、値（共用体 8 バイト）
	type item struct {
		Name    *uint16
		CStatus uint32
		_       uint32
		Value   int64
	}
	var total uint64
	found := false
	for _, it := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), count) {
		if it.CStatus != 0 || !strings.HasPrefix(windows.UTF16PtrToString(it.Name), prefix) {
			continue
		}
		total += uint64(it.Value)
		found = true
	}
	return total, found
}
