package ui

import "sync"

// Every popup is sized by two factors: the window zoom, which the framework
// applies to the whole tree, and the scale of the region it opens from. A region
// whose content has a zoom of its own, as the editor's text, renders inside
// WithMenuScale; shared menu components and hand-laid-out popups size themselves
// through MenuPx, so a popup follows its region without knowing which one it is.
//
// Lengths passed between functions are laid-out lengths, already scaled. MenuPx
// is applied once, where a design constant or a theme token is read.

var (
	menuScaleMu sync.RWMutex
	menuScale   float32 = 1
)

// WithMenuScale makes popups built while fn runs follow scale, restoring the
// previous scale on return. A region embedded in a scaled one whose own content
// does not follow that scale resets it with WithMenuScale(1, ...).
func WithMenuScale(scale float32, fn func()) {
	if fn == nil {
		return
	}
	if scale <= 0 {
		scale = 1
	}
	menuScaleMu.Lock()
	prev := menuScale
	menuScale = scale
	menuScaleMu.Unlock()
	defer func() {
		menuScaleMu.Lock()
		menuScale = prev
		menuScaleMu.Unlock()
	}()
	fn()
}

// MenuScale returns the scale of the region being built, 1 outside any.
func MenuScale() float32 {
	menuScaleMu.RLock()
	defer menuScaleMu.RUnlock()
	return menuScale
}

// MenuPx converts a design length of a popup to its laid-out length.
func MenuPx(v float32) float32 {
	return v * MenuScale()
}
