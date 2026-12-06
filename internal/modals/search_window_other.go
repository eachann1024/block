//go:build !darwin

package modals

import "github.com/egoist/mygo"

// EnsureWindowSurfaceFocus is a no-op outside macOS.
func EnsureWindowSurfaceFocus(*mygo.Window) {}

func installSearchWindowKeyMonitor(*mygo.Window, func(), func()) {}
