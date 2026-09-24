//go:build !windows

package tts

// VRAM があふれてメインメモリで補われるのは Windows のドライバの動きなので、他では調べない

func listenerPID(port int) (uint32, bool) { return 0, false }

func dedicatedUsage(pid uint32) (uint64, bool) { return 0, false }
