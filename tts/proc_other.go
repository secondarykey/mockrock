//go:build !windows

package tts

import (
	"os/exec"
	"syscall"
)

// process は起動したプロセスとその子孫をプロセスグループでまとめて扱う
type process struct {
	cmd *exec.Cmd
}

func startProcess(cmd *exec.Cmd) (*process, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &process{cmd: cmd}, nil
}

// hideConsole は Windows 以外では何もしない
func hideConsole(cmd *exec.Cmd) {}

func (p *process) kill() error {
	return syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
}

func (p *process) close() {}
