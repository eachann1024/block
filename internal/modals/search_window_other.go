//go:build !darwin && !windows

package modals

import "github.com/egoist/mygo"

// EnsureWindowSurfaceFocus focuses the floating window on the main thread on
// non-macOS, non-Windows platforms (e.g. Linux).
func EnsureWindowSurfaceFocus(win *mygo.Window) {
	if win == nil || !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		win.Focus()
	})
}

func installSearchWindowKeyMonitor(*mygo.Window, func(), func()) {}
