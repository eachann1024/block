//go:build !darwin

package modals

import "github.com/egoist/mygo"

// keepWindowOnAppHide is a no-op outside macOS, which has no app-level hide.
func keepWindowOnAppHide(*mygo.Window) {}

// OnAppUnhide is a no-op outside macOS.
func OnAppUnhide(func()) {}
