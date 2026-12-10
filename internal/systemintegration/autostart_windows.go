//go:build windows

package systemintegration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsRunKeyPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	windowsRunValueName = "Block"
)

// SetAutoStart enables or disables launching Block at login via the HKCU Run registry key.
func SetAutoStart(enabled bool) error {
	if testing.Testing() {
		return nil
	}
	if !enabled {
		k, err := registry.OpenKey(registry.CURRENT_USER, windowsRunKeyPath, registry.SET_VALUE)
		if err != nil {
			if err == registry.ErrNotExist {
				return nil
			}
			return err
		}
		defer k.Close()
		if err := k.DeleteValue(windowsRunValueName); err != nil && err != registry.ErrNotExist {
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
	k, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(windowsRunValueName, fmt.Sprintf(`"%s"`, exe))
}

// AutoStartEnabled reports whether the Block Run registry entry is currently configured.
func AutoStartEnabled() bool {
	if testing.Testing() {
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, windowsRunKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(windowsRunValueName)
	return err == nil && strings.TrimSpace(val) != ""
}
