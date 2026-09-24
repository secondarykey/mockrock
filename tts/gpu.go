package tts

// SpillThreshold を超えてサーバが共有メモリ（メインメモリ側）を使っていれば、
// モデルの一部が VRAM に載りきらずメインメモリに置かれている（遅くなっている）とみなす。
//
// Windows の NVIDIA ドライバは、VRAM が足りないとサーバのメモリの一部をメインメモリに置く
// （Sysmem Fallback）。エラーにはならず生成が何倍も遅くなり、他のアプリ（ゲームなど）を
// 終了しても VRAM へは戻らない（PyTorch が確保したメモリを持ち続けるため）。
// 実測では、全部が VRAM に載っていれば約 80MB、あふれていると 1.2〜2.3GB だった。
// VRAM 全体の使用率は満杯の手前で行き来するので目安にならない。
const SpillThreshold = 256 << 20

// GPUSpilled は port で待ち受けているサーバのメモリがメインメモリへあふれていれば true。
// サーバが見つからない・値が読めない環境では false（判断できないものは警告しない）。
// 比べる相手を持たず今の値だけで判定するので、いつサーバを起動したかに関係なく使える。
func GPUSpilled(port int) bool {
	pid, ok := listenerPID(port)
	if !ok {
		return false
	}
	shared, ok := sharedUsage(pid)
	return ok && shared >= SpillThreshold
}
