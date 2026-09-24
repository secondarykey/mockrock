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

const (
	// loadingDelta を超えて専用メモリが前回から変わっていれば、モデルを読み込み中とみなす
	loadingDelta = 64 << 20
	// minLoaded に満たなければモデルを読み込んでいない（Reload model の直後で読み込み前など）。
	// 実測: 読み込み前 約 300MB、読み込み後 4GB 以上
	minLoaded = 1 << 30
)

// SpillWatch は 1 回の生成のあいだサーバのメモリを見て、普段より多くメインメモリへ
// あふれているかを判定する。生成ごとに新しく作る（前の生成の値は持ち越さない）。
//
// Reload model の直後はモデルが無く、専用メモリが少ないぶん割合が大きく出る（約 30%）。
// 読み込み中も専用メモリだけが増えていくので同様。合計が minLoaded 以上で、専用メモリが
// 前回から変わっていない（読み込みが終わった）ときだけ判定する。
// 読み込みが終わると PyTorch は専用メモリをほとんど増減させない。
type SpillWatch struct {
	Port int
	prev uint64
	has  bool
}

// Check は port で待ち受けているサーバのメモリが普段より多くメインメモリへあふれていれば true。
// サーバが見つからない・値が読めない環境、読み込み中は false（判断できないものは警告しない）。
// 比べる相手はこの生成の中の直前の値だけなので、いつサーバを起動したかに関係なく使える。
func (w *SpillWatch) Check() bool {
	pid, ok := listenerPID(w.Port)
	if !ok {
		return false
	}
	dedicated, shared, ok := processGPUMemory(pid)
	if !ok || dedicated+shared < minLoaded {
		return false
	}
	prev, has := w.prev, w.has
	w.prev, w.has = dedicated, true
	if !has || absDiff(dedicated, prev) > loadingDelta {
		return false
	}
	return float64(shared)/float64(dedicated+shared) >= SpillRatio
}

func absDiff(a, b uint64) uint64 {
	if a > b {
		return a - b
	}
	return b - a
}
