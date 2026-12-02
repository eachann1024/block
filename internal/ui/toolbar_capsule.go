package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	toolbarCapsulePressScale    float32 = 1.03
	toolbarCapsulePressDuration         = 150 * time.Millisecond
	toolbarCapsulePressDelay            = 60 * time.Millisecond
	toolbarCapsuleDragCancelPx  float32 = 3
)

type toolbarCapsuleKey struct{}
type toolbarCapsuleAnimKey struct{}

type toolbarCapsuleState struct {
	pressed  bool
	canceled bool
	downAt   time.Time
	downX    float32
	downY    float32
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
				local.canceled = false
				local.downAt = ev.Time
				if local.downAt.IsZero() && c != nil {
					local.downAt = c.Now()
				}
				local.downX = ev.X
				local.downY = ev.Y
			}
		case ui.InputPointerUp:
			if ev.Button == 0 {
				local.pressed = false
				local.canceled = false
			}
		}
	})

	hovered := el.Hovered()
	if !hovered || (c != nil && !c.WindowActive()) {
		local.pressed = false
		local.canceled = false
	} else if c != nil {
		if win := ensureWindowScrollInput(c); win != nil && !win.primaryDown {
			local.pressed = false
			local.canceled = false
		}
	}

	var target float32
	if local.pressed && !local.canceled && hovered {
		var now time.Time
		if c != nil {
			now = c.Now()
		} else {
			now = time.Now()
		}
		elapsed := now.Sub(local.downAt)
		if elapsed < toolbarCapsulePressDelay {
			if px, py, ok := el.PointerPosition(); ok {
				dx := px - local.downX
				dy := py - local.downY
				if dx*dx+dy*dy > toolbarCapsuleDragCancelPx*toolbarCapsuleDragCancelPx {
					local.pressed = false
					local.canceled = true
				}
			}
			if !local.canceled && c != nil {
				c.After(toolbarCapsulePressDelay - elapsed)
			}
		} else {
			target = 1
		}
	}
	progress := el.Animate(toolbarCapsuleAnimKey{}, target, toolbarCapsulePressDuration)
	if progress > 0.0001 {
		scale := 1 + (toolbarCapsulePressScale-1)*progress
		el.TransformOrigin(0.5, 0.5).Scale(scale, scale)
	}
	return el
}
