//go:build darwin

package systemintegration

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"testing"
)

const darwinLaunchAgentLabel = "com.blockmd.app"

func darwinAutoStartPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", darwinLaunchAgentLabel+".plist"), nil
}

func resolveDarwinAutoStartExec() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		exe = resolved
	}
	return exe, nil
}

// SetAutoStart enables or disables launching Block at login via a per-user LaunchAgent plist.
func SetAutoStart(enabled bool) error {
	if testing.Testing() {
		return nil
	}
	plistPath, err := darwinAutoStartPlistPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	execPath, err := resolveDarwinAutoStartExec()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`, html.EscapeString(darwinLaunchAgentLabel), html.EscapeString(execPath))
	return os.WriteFile(plistPath, []byte(content), 0o644)
}

// AutoStartEnabled reports whether the per-user LaunchAgent plist is currently installed.
func AutoStartEnabled() bool {
	if testing.Testing() {
		return false
	}
	plistPath, err := darwinAutoStartPlistPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(plistPath)
	return err == nil
}
