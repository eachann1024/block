//go:build windows

package systemintegration

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// OpenNotificationSettings opens the Windows Notifications settings page
// without flashing a console window.
func OpenNotificationSettings() error {
	return openWindowsSettingsURI("ms-settings:notifications")
}

// OpenDefaultAppsSettings opens the Windows Default Apps settings page
// without flashing a console window. On Windows 11 it registers Block's
// capabilities and deep-links straight to Block's Default Apps page first.
func OpenDefaultAppsSettings() error {
	if isWindows11() {
		_ = ensureWindowsMarkdownRegistration()
		_, err := openDefaultAppsWindows11()
		return err
	}
	return openWindowsSettingsURI("ms-settings:defaultapps")
}

func shellExecuteURI(uri string) error {
	verbPtr, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	uriPtr, err := windows.UTF16PtrFromString(uri)
	if err != nil {
		return err
	}
	ret, _, callErr := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(uriPtr)),
		0,
		0,
		swShowNormal,
	)
	if ret > 32 {
		return nil
	}
	if callErr != nil && callErr != windows.ERROR_SUCCESS {
		return fmt.Errorf("ShellExecuteW(%s): %w", uri, callErr)
	}
	return fmt.Errorf("ShellExecuteW(%s) failed with code %d", uri, ret)
}

func openWindowsSettingsURI(uri string) error {
	if err := shellExecuteURI(uri); err == nil {
		return nil
	}
	candidates := [][]string{
		{"explorer.exe", uri},
		{"rundll32.exe", "url.dll,FileProtocolHandler", uri},
	}
	var lastErr error
	for _, args := range candidates {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err == nil {
			go func(c *exec.Cmd) { _ = c.Wait() }(cmd)
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}
