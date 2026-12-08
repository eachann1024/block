//go:build darwin

package systemintegration

import "os/exec"

// OpenNotificationSettings opens macOS System Settings directly to the
// Notifications pane, falling back to the top-level System Settings app if
// the deep link is unavailable on the host macOS version.
func OpenNotificationSettings() error {
	return openFirstDarwin(
		[]string{"x-apple.systempreferences:com.apple.Notifications-Settings.extension"},
		[]string{"-b", "com.apple.systempreferences"},
		[]string{"/System/Applications/System Settings.app"},
		[]string{"/System/Applications/System Preferences.app"},
	)
}

// OpenDefaultAppsSettings opens macOS System Settings so the user can review
// system defaults. macOS does not expose a dedicated default text editor pane.
func OpenDefaultAppsSettings() error {
	return openFirstDarwin(
		[]string{"-b", "com.apple.systempreferences"},
		[]string{"/System/Applications/System Settings.app"},
		[]string{"/System/Applications/System Preferences.app"},
	)
}

func openFirstDarwin(candidates ...[]string) error {
	var lastErr error
	for _, args := range candidates {
		if err := exec.Command("open", args...).Run(); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}
