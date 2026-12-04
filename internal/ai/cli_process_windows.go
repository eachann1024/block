//go:build windows

package ai

import (
	"os/exec"
	"syscall"
)

// createNoWindow 让控制台子进程（如 npm 生成的 claude.cmd / codex.cmd）
// 不再弹出 cmd 黑窗。Block 是 GUI 程序，没有可继承的控制台。
const createNoWindow = 0x08000000

func hideCLIConsole(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
