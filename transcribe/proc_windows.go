//go:build windows

package transcribe

import (
	"context"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// command は外部コマンド（whisper-cli / ffmpeg）を作る。
// GUI アプリから起動したときにコンソールウィンドウを出さない。
// 出力はすべてパイプで受け取るので、コンソールアプリ（mp4split）から使っても困らない。
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	return cmd
}
