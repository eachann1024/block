//go:build !darwin

package ui

// primaryButtonDown cannot ask the OS here, so holds end only on release.
func primaryButtonDown() bool { return true }
