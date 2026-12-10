//go:build windows

package systemintegration

import (
	"os/exec"
	"syscall"
)

// OpenNotificationSettings opens the Windows Notifications settings page
// without flashing a console window.
func OpenNotificationSettings() error {
	return openWindowsSettingsURI("ms-settings:notifications")
}

// OpenDefaultAppsSettings opens the Windows Default Apps settings page
// without flashing a console window.
func OpenDefaultAppsSettings() error {
	return openWindowsSettingsURI("ms-settings:defaultapps")
}

func openWindowsSettingsURI(uri string) error {
	candidates := [][]string{
		{"rundll32.exe", "url.dll,FileProtocolHandler", uri},
		{"explorer.exe", uri},
	}
	var lastErr error
	for _, args := range candidates {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err == nil {
			go func(c *exec.Cmd) { _ = c.Wait() }(cmd)
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}
