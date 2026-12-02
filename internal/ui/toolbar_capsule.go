package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	toolbarCapsulePressScale    float32 = 1.03
	toolbarCapsulePressDuration         = 150 * time.Millisecond
)

type toolbarCapsuleKey struct{}
type toolbarCapsuleAnimKey struct{}

type toolbarCapsuleState struct {
	pressed bool
}

// ToolbarCapsule styles a titlebar glass capsule and gives it a subtle
// macOS-style swell while a control inside it is pressed, without marking
// the capsule itself clickable so its padding and gaps still drag the window.
func ToolbarCapsule(c *ui.Context, el ui.Element) ui.Element {
	el = GlassToolbarCapsuleSurface(el)
	if !el.Valid() || testing.Testing() || (c != nil && c.Preferences().ReduceMotion) {
		return el
	}

	local := ui.Local(el, toolbarCapsuleKey{}, func() toolbarCapsuleState {
		return toolbarCapsuleState{}
	})
	el.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button == 0 {
				local.pressed = true
			}
		case ui.InputPointerUp:
			if ev.Button == 0 {
				local.pressed = false
			}
		}
	})

	hovered := el.Hovered()
	if !hovered || (c != nil && !c.WindowActive()) {
		local.pressed = false
	} else if c != nil {
		if win := ensureWindowScrollInput(c); win != nil && !win.primaryDown {
			local.pressed = false
		}
	}

	var target float32
	if local.pressed && hovered {
		target = 1
	}
	progress := el.Animate(toolbarCapsuleAnimKey{}, target, toolbarCapsulePressDuration)
	if progress > 0.0001 {
		scale := 1 + (toolbarCapsulePressScale-1)*progress
		el.TransformOrigin(0.5, 0.5).Scale(scale, scale)
	}
	return el
}
