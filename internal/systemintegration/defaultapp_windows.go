//go:build windows

package systemintegration

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

const windowsMarkdownUserChoiceKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.md\UserChoice`

// IsDefaultMarkdownApp checks the Windows UserChoice registry key for .md files.
// Returns an error when the default handler cannot be determined.
func IsDefaultMarkdownApp() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, windowsMarkdownUserChoiceKey, registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()

	progID, _, err := k.GetStringValue("ProgId")
	if err != nil {
		return false, err
	}
	lower := strings.ToLower(strings.TrimSpace(progID))
	return lower == "block" || strings.HasPrefix(lower, "block."), nil
}

// SetDefaultMarkdownApp opens Windows Default Apps settings because Windows 10/11
// does not allow applications to silently change default file associations.
func SetDefaultMarkdownApp() error {
	return OpenDefaultAppsSettings()
}
