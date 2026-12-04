//go:build !darwin && !linux && !windows

package plugins

import "os/exec"

func configurePluginProcess(_ *exec.Cmd) {}

func stopPluginProcess(cmd *exec.Cmd) error {
	return cmd.Process.Kill()
}
