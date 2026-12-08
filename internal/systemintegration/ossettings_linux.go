//go:build linux

package systemintegration

import (
	"errors"
	"os/exec"
)

// OpenNotificationSettings launches the desktop environment's notification
// settings panel if a supported settings manager is installed.
func OpenNotificationSettings() error {
	return launchFirstLinuxSettings(
		[]string{"gnome-control-center", "notifications"},
		[]string{"systemsettings", "kcm_notifications"},
		[]string{"systemsettings5", "kcm_notifications"},
		[]string{"xfce4-settings-manager"},
	)
}

// OpenDefaultAppsSettings launches the desktop environment's default
// applications settings panel if a supported settings manager is installed.
func OpenDefaultAppsSettings() error {
	return launchFirstLinuxSettings(
		[]string{"gnome-control-center", "default-apps"},
		[]string{"systemsettings", "kcm_componentchooser"},
		[]string{"systemsettings5", "kcm_componentchooser"},
		[]string{"xfce4-mime-settings"},
	)
}

func launchFirstLinuxSettings(candidates ...[]string) error {
	for _, args := range candidates {
		path, err := exec.LookPath(args[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(path, args[1:]...)
		if err := cmd.Start(); err == nil {
			go func(c *exec.Cmd) { _ = c.Wait() }(cmd)
			return nil
		}
	}
	return errors.ErrUnsupported
}
