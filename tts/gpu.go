package tts

import "sync"

// EvictedThreshold だけ専用メモリ（VRAM）が最大値から減ったら「追い出された」とみなす。
//
// Windows の NVIDIA ドライバは、他のアプリ（ゲームなど）が VRAM を使うとサーバの分を
// メインメモリへ移す（Sysmem Fallback）。エラーにはならず生成が何倍も遅くなる。
// VRAM 全体の使用率は満杯の手前で行き来するので目安にならない。
// PyTorch は確保した VRAM を手放さないため、サーバの専用メモリが減るのは追い出されたときだけ。
const EvictedThreshold = 128 << 20

// GPUMonitor はサーバのプロセスの専用メモリを見張り、追い出されたかを判定する
type GPUMonitor struct {
	mu   sync.Mutex
	pid  uint32
	peak uint64
}

// Evicted は port で待ち受けているサーバの専用メモリが最大値から減っていれば true。
// サーバが見つからない・値が読めない環境では false（判断できないものは警告しない）。
// 最大値はこの監視の中で見たものなので、見張り始めた時点で既に追い出されていると気づけない。
func (m *GPUMonitor) Evicted(port int) bool {

	pid, ok := listenerPID(port)
	if !ok {
		return false
	}
	cur, ok := dedicatedUsage(pid)
	if !ok {
		return false
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if pid != m.pid {
		// サーバが起動し直された
		m.pid = pid
		m.peak = 0
	}
	if cur > m.peak {
		m.peak = cur
	}
	return m.peak-cur >= EvictedThreshold
}
