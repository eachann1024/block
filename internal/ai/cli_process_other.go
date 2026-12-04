//go:build !windows

package ai

import "os/exec"

func hideCLIConsole(_ *exec.Cmd) {}
