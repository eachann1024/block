//go:build linux

package systemintegration

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// PrintPDF launches a graphical print panel (gtklp) or the desktop PDF viewer
// (xdg-open / gio) so the user can review and confirm printing without silently
// spooling paper via lp.
func PrintPDF(pdfPath string) error {
	trimmed := strings.TrimSpace(pdfPath)
	if trimmed == "" {
		return errors.New("pdf path cannot be empty")
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("pdf path is a directory")
	}

	candidates := [][]string{
		{"gtklp", absPath},
		{"xdg-open", absPath},
		{"gio", "open", absPath},
	}
	for _, args := range candidates {
		bin, lookErr := exec.LookPath(args[0])
		if lookErr != nil {
			continue
		}
		cmd := exec.Command(bin, args[1:]...)
		if startErr := cmd.Start(); startErr == nil {
			go func(c *exec.Cmd) { _ = c.Wait() }(cmd)
			return nil
		}
	}
	return errors.ErrUnsupported
}
