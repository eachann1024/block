package ui

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	toolbarCapsulePressScale    float32 = 1.03
	toolbarCapsulePressDuration         = 150 * time.Millisecond
)

// ToolbarCapsule styles a titlebar glass capsule and gives it a subtle
// macOS-style swell while pressed, without intercepting window drags.
func ToolbarCapsule(el ui.Element) ui.Element {
	c := ui.Current()
	el = GlassToolbarCapsuleSurface(el)
	if !el.Valid() || testing.Testing() || (c != nil && c.Preferences().ReduceMotion) {
		return el
	}
	return el.Style(
		s.Origin(0.5, 0.5),
		s.Pressed(s.Scale(toolbarCapsulePressScale)),
		ui.Animate(&ui.Transition{
			Pose:      true,
			Animation: ui.Animation{Duration: toolbarCapsulePressDuration, Ease: motionEase},
		}),
	)
}
