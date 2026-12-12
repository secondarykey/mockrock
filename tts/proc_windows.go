//go:build windows

package tts

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// process は起動したプロセスとその子孫をまとめて扱う。
// uv は python を子プロセスとして起動する（さらに venv のランチャーが孫を作る）ため、
// ジョブオブジェクトに入れてまとめて終了させる。
// KILL_ON_JOB_CLOSE により mockrock が落ちてもサーバは残らない。
type process struct {
	cmd  *exec.Cmd
	job  windows.Handle
	once sync.Once
}

func startProcess(cmd *exec.Cmd) (*process, error) {

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}

	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}

	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	if err != nil {
		cmd.Process.Kill()
		windows.CloseHandle(job)
		return nil, err
	}
	return &process{cmd: cmd, job: job}, nil
}

// hideConsole は GUI アプリから起動するのでコンソールウィンドウを出さない
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
}

func (p *process) kill() error {
	return windows.TerminateJobObject(p.job, 1)
}

func (p *process) close() {
	p.once.Do(func() {
		windows.CloseHandle(p.job)
	})
}

// hideWindow は単発で実行するコマンド（nvidia-smi など）のウィンドウを出さない
func hideWindow(cmd *exec.Cmd) {
	hideConsole(cmd)
}
