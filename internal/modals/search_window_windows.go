//go:build windows

package modals

import (
	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	searchWinUser32             = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow     = searchWinUser32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcess  = searchWinUser32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput       = searchWinUser32.NewProc("AttachThreadInput")
	procBringWindowToTop        = searchWinUser32.NewProc("BringWindowToTop")
	procSetForegroundWindow     = searchWinUser32.NewProc("SetForegroundWindow")
	procSetFocus                = searchWinUser32.NewProc("SetFocus")
)

// EnsureWindowSurfaceFocus focuses the floating window on Windows and uses
// AttachThreadInput to bypass foreground-focus restrictions when summoned
// from a global hotkey while another application is active.
func EnsureWindowSurfaceFocus(win *mygo.Window) {
	if win == nil || !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		win.Focus()
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		fgHwnd, _, _ := procGetForegroundWindow.Call()
		curTID := uintptr(windows.GetCurrentThreadId())
		var fgTID uintptr
		if fgHwnd != 0 && fgHwnd != hwnd {
			fgTID, _, _ = procGetWindowThreadProcess.Call(fgHwnd, 0)
		}
		if fgTID != 0 && fgTID != curTID {
			if ret, _, _ := procAttachThreadInput.Call(fgTID, curTID, 1); ret != 0 {
				defer procAttachThreadInput.Call(fgTID, curTID, 0)
			}
		}
		_, _, _ = procBringWindowToTop.Call(hwnd)
		_, _, _ = procSetForegroundWindow.Call(hwnd)
		_, _, _ = procSetFocus.Call(hwnd)
	})
}

func installSearchWindowKeyMonitor(*mygo.Window, func(), func()) {}
