package tts

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// GPUMemoryLowRatio を超えて専用メモリを使っていると「不足気味」とみなす。
// Windows の NVIDIA ドライバは VRAM があふれるとメインメモリで補う（Sysmem Fallback）ため、
// エラーにはならず生成が何倍も遅くなる。その手前の目安。
const GPUMemoryLowRatio = 0.95

// GPUMemoryLow は nvidia-smi で GPU の専用メモリがほぼ埋まっているかを調べる。
// nvidia-smi が無い・読めないときは false（判断できないものは警告しない）。
// GPU が複数あれば、どれか1つでも埋まっていれば true。
func GPUMemoryLow(ctx context.Context) bool {

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=memory.used,memory.total", "--format=csv,noheader,nounits")
	hideConsole(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}

	for _, line := range strings.Split(string(out), "\n") {
		used, total, ok := strings.Cut(line, ",")
		if !ok {
			continue
		}
		u, err1 := strconv.ParseFloat(strings.TrimSpace(used), 64)
		t, err2 := strconv.ParseFloat(strings.TrimSpace(total), 64)
		if err1 != nil || err2 != nil || t <= 0 {
			continue
		}
		if u/t >= GPUMemoryLowRatio {
			return true
		}
	}
	return false
}
