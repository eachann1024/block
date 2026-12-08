//go:build windows

package systemintegration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32Print  = windows.NewLazySystemDLL("shell32.dll")
	shellExecuteW = shell32Print.NewProc("ShellExecuteW")
)

const (
	swHide       = 0
	swShowNormal = 1
)

// PrintPDF invokes the Windows default PDF print handler via ShellExecuteW
// without showing a console window, falling back to the "open" verb if no
// print handler is registered.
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

	if err := shellExecutePDF("print", absPath, swHide); err == nil {
		return nil
	}
	return shellExecutePDF("open", absPath, swShowNormal)
}

func shellExecutePDF(verb, absPath string, showCmd uintptr) error {
	verbPtr, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(absPath)
	if err != nil {
		return err
	}
	dirPtr, err := windows.UTF16PtrFromString(filepath.Dir(absPath))
	if err != nil {
		return err
	}
	ret, _, callErr := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		0,
		uintptr(unsafe.Pointer(dirPtr)),
		showCmd,
	)
	if ret > 32 {
		return nil
	}
	if callErr != nil && callErr != windows.ERROR_SUCCESS {
		return fmt.Errorf("ShellExecuteW(%s): %w", verb, callErr)
	}
	return fmt.Errorf("ShellExecuteW(%s) failed with code %d", verb, ret)
}
