//go:build !windows

package transcribe

import (
	"context"
	"os/exec"
)

// command は外部コマンド（whisper-cli / ffmpeg）を作る
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}
