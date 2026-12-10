package ui

import (
	"github.com/egoist/mygo/ui"

	"block/internal/files"
)

// The shared controls record what the user does with them as ACT lines in
// the diagnostic log, so a feedback report shows the steps that led to a
// problem. Only stable control ids are written, never labels or content.

const maxActionIDLen = 64

func actionID(id string) string {
	if len(id) > maxActionIDLen {
		return id[:maxActionIDLen] + "…"
	}
	return id
}

// TrackClick logs a click on a control that has a stable id without clobbering
// the element's OnClick callback.
func TrackClick(el ui.Element, id string, disabled bool) {
	if id == "" || disabled || !el.Valid() {
		return
	}
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerRelease && ev.Button == 0 {
			files.LogActionf("click %s", actionID(id))
		}
	})
}

// trackMenu logs a menu item run by pointer or keyboard.
func trackMenu(id string) {
	if id == "" {
		return
	}
	files.LogActionf("menu %s", actionID(id))
}

// trackToggle logs a checkbox or switch the user flipped.
func trackToggle(id string, on bool) {
	if id == "" {
		return
	}
	state := "off"
	if on {
		state = "on"
	}
	files.LogActionf("toggle %s %s", actionID(id), state)
}
