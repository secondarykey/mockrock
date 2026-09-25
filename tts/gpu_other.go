//go:build !windows

package tts

import "fmt"

// VRAM があふれてメインメモリで補われるのは Windows のドライバの動きなので、他では調べない。
// 他のプロセスの負荷もパフォーマンスカウンタで読んでいるので同様

func listenerPID(port int) (uint32, bool) { return 0, false }

func processGPUMemory(pid uint32) (dedicated, shared uint64, luid string, ok bool) {
	return 0, 0, "", false
}

func gpuDedicated() []gpuMem { return nil }

type loadQuery struct{}

func openLoadQuery() (*loadQuery, bool) { return nil, false }

func (q *loadQuery) close() {}

func (q *loadQuery) collect() (loadSample, bool) { return loadSample{}, false }

func processName(pid uint32) string { return fmt.Sprintf("pid_%d", pid) }
