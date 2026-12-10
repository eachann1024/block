//go:build linux

package systemintegration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func linuxAutoStartDesktopPath() (string, error) {
	cfgDir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if cfgDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		cfgDir = filepath.Join(home, ".config")
	}
	return filepath.Join(cfgDir, "autostart", "block.desktop"), nil
}

func quoteDesktopExec(path string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`$`, `\$`,
		"`", "\\`",
	)
	return `"` + replacer.Replace(path) + `"`
}

// SetAutoStart enables or disables launching Block at login via an XDG autostart desktop entry.
func SetAutoStart(enabled bool) error {
	if testing.Testing() {
		return nil
	}
	desktopPath, err := linuxAutoStartDesktopPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(desktopPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		exe = resolved
	}
	if err := os.MkdirAll(filepath.Dir(desktopPath), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Block
Exec=%s
X-GNOME-Autostart-enabled=true
`, quoteDesktopExec(exe))
	return os.WriteFile(desktopPath, []byte(content), 0o644)
}

// AutoStartEnabled reports whether the XDG autostart desktop entry is currently present.
func AutoStartEnabled() bool {
	if testing.Testing() {
		return false
	}
	desktopPath, err := linuxAutoStartDesktopPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(desktopPath)
	return err == nil
}
