//go:build darwin

package systemintegration

import "os/exec"

const darwinBlockBundleID = "dev.eachann.block"

// OpenNotificationSettings opens macOS System Settings directly on Block's own
// notification switches, falling back to the Notifications list and then the
// top-level System Settings app on older macOS versions.
func OpenNotificationSettings() error {
	return openFirstDarwin(
		[]string{"x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=" + darwinBlockBundleID},
		[]string{"x-apple.systempreferences:com.apple.preference.notifications?id=" + darwinBlockBundleID},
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
