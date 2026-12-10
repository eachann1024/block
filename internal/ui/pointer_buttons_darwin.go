//go:build darwin

package ui

import "github.com/ebitengine/purego/objc"

var (
	nsEventClass           objc.Class
	selPressedMouseButtons = objc.RegisterName("pressedMouseButtons")
)

// primaryButtonDown reports whether the left mouse button is physically down.
// Without AppKit it answers true, so holds then end only on release.
func primaryButtonDown() bool {
	if nsEventClass == 0 {
		nsEventClass = objc.GetClass("NSEvent")
		if nsEventClass == 0 {
			return true
		}
	}
	return objc.Send[uint](objc.ID(nsEventClass), selPressedMouseButtons)&1 != 0
}
