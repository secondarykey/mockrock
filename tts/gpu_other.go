//go:build !windows

package tts

// VRAM があふれてメインメモリで補われるのは Windows のドライバの動きなので、他では調べない

func listenerPID(port int) (uint32, bool) { return 0, false }

func processGPUMemory(pid uint32) (dedicated, shared uint64, ok bool) { return 0, 0, false }
