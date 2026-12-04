//go:build windows

package plugins

import (
	"os/exec"
	"syscall"
)

// createNoWindow 防止插件调用的命令行程序弹出 cmd 黑窗。
const createNoWindow = 0x08000000

func configurePluginProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

func stopPluginProcess(cmd *exec.Cmd) error {
	return cmd.Process.Kill()
}
