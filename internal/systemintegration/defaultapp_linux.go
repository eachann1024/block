//go:build linux

package systemintegration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const linuxMarkdownMIME = "text/markdown"

func isBlockLinuxDesktopID(desktopID string) bool {
	lower := strings.ToLower(strings.TrimSpace(desktopID))
	if lower == "block.desktop" || lower == "block-user.desktop" {
		return true
	}
	return strings.HasPrefix(lower, "block-assoc-") && strings.HasSuffix(lower, ".desktop")
}

func resolveBlockLinuxDesktopID() string {
	candidates := []string{"block-user.desktop", "block.desktop"}
	var dirs []string
	if dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); dataHome != "" {
		dirs = append(dirs, filepath.Join(dataHome, "applications"))
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "share", "applications"))
	}
	dirs = append(dirs, "/usr/local/share/applications", "/usr/share/applications")

	for _, name := range candidates {
		for _, dir := range dirs {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return name
			}
		}
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && isBlockLinuxDesktopID(e.Name()) {
				return e.Name()
			}
		}
	}
	return "block.desktop"
}

// IsDefaultMarkdownApp checks whether Block is the default XDG handler for text/markdown.
func IsDefaultMarkdownApp() (bool, error) {
	out, err := exec.Command("xdg-mime", "query", "default", linuxMarkdownMIME).Output()
	if err != nil {
		return false, fmt.Errorf("xdg-mime query default failed: %w", err)
	}
	return isBlockLinuxDesktopID(string(out)), nil
}

// ApplyDefaultMarkdownApp sets Block's desktop entry as the default XDG handler
// for text/markdown, falling back to the desktop environment's Default Apps
// settings panel if xdg-mime fails.
func ApplyDefaultMarkdownApp() (DefaultMarkdownAppOutcome, error) {
	desktopID := resolveBlockLinuxDesktopID()
	out, err := exec.Command("xdg-mime", "default", desktopID, linuxMarkdownMIME).CombinedOutput()
	if err == nil {
		return DefaultMarkdownAppApplied, nil
	}
	if openErr := OpenDefaultAppsSettings(); openErr == nil {
		return DefaultMarkdownAppOpenedSystemSettings, nil
	}
	msg := strings.TrimSpace(string(out))
	if msg != "" {
		return DefaultMarkdownAppApplied, fmt.Errorf("xdg-mime default %s failed: %s", desktopID, msg)
	}
	return DefaultMarkdownAppApplied, fmt.Errorf("xdg-mime default %s failed: %w", desktopID, err)
}

// SetDefaultMarkdownApp sets Block's desktop entry as the default XDG handler for text/markdown.
func SetDefaultMarkdownApp() error {
	_, err := ApplyDefaultMarkdownApp()
	return err
}
