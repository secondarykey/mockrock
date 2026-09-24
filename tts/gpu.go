package tts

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

// GPUSpilled は port で待ち受けているサーバのメモリが普段より多くメインメモリへあふれていれば true。
// サーバが見つからない・値が読めない環境では false（判断できないものは警告しない）。
// 比べる相手を持たず今の値だけで判定するので、いつサーバを起動したかに関係なく使える。
func GPUSpilled(port int) bool {
	pid, ok := listenerPID(port)
	if !ok {
		return false
	}
	dedicated, shared, ok := processGPUMemory(pid)
	if !ok || dedicated+shared == 0 {
		return false
	}
	return float64(shared)/float64(dedicated+shared) >= SpillRatio
}
