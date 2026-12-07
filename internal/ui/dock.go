package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// DockPanel renders a docked side panel whose layout width eases open and
// shut along the OS-native dock curve (DockRevealTo), so the neighbouring
// columns glide with it instead of jumping. While it moves, content keeps its
// full width and slides in with the panel's inner edge; at rest the panel takes
// its content's natural width. Call it every frame, open or not, so a closing
// panel can finish leaving. Returns the clamped 0..1 open progress.
//
// Every expanding side panel (file tree, AI, plugin panels opened through the
// plugin API) goes through DockPanel, so they all share one motion. A slot
// that first mounts already open (a caller that only builds it while open, or
// a layout switch that rebuilds it) still grows in from nothing, except in a
// window's first moments, where panels just show.
// DockPanelGap is DockPanel with a gap on the side facing the main column that
// collapses together with the panel, so a closed panel leaves no stray gap.
func DockPanelGap(c *ui.Context, key string, open bool, width, gap float32, fromRight bool, content func()) float32 {
	return DockPanelGapSnap(c, key, open, width, gap, fromRight, false, content)
}

// DockPanelGapSnap is DockPanelGap with an optional snapMount flag: when true
// and the slot mounts already open (such as returning from fullscreen AI), it
// appears at full width immediately instead of sliding in from zero.
func DockPanelGapSnap(c *ui.Context, key string, open bool, width, gap float32, fromRight, snapMount bool, content func()) float32 {
	return DockPanelSnap(c, key, open, width+gap, fromRight, snapMount, func() {
		row := ui.Row(c.Key(key + "-gap")).Shrink(0).FillHeight()
		if fromRight {
			row.Padding(0, 0, 0, gap)
		} else {
			row.Padding(0, gap, 0, 0)
		}
		row.Children(content)
	})
}

func DockPanel(c *ui.Context, key string, open bool, width float32, fromRight bool, content func()) float32 {
	return DockPanelSnap(c, key, open, width, fromRight, false, content)
}

// DockPanelSnap is DockPanel with an optional snapMount flag to mount open at
// full width immediately without a slide-in animation.
func DockPanelSnap(c *ui.Context, key string, open bool, width float32, fromRight, snapMount bool, content func()) float32 {
	target := float32(0)
	if open {
		target = 1
	}
	slot := ui.Row(c.Key(key)).Shrink(0).FillHeight()
	p, entering := dockReveal(c, slot, open, snapMount)
	if p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	if !entering && (slot.Settled("dockOpen") || almostZero(p-target, 0.0005)) {
		p = target
	}
	if p <= 0 && !entering {
		slot.Width(0)
		return 0
	}
	// The content keeps one element path at rest and in motion, so its state
	// (scroll, focus, hover) survives the panel opening and closing.
	moving := p < 1
	shown := width * p
	if moving {
		slot.Width(shown).Clip()
	}
	slot.Children(func() {
		inner := ui.Row(c.Key(key + "-content")).Shrink(0).FillHeight()
		if moving {
			inner.Width(width)
			if !fromRight {
				inner.Translate(shown-width, 0)
			}
		}
		inner.Children(content)
	})
	return p
}

// dockWarmup is how long after a window first builds a panel mounting open
// just shows, so launch and restored layouts do not slide in.
const dockWarmup = 400 * time.Millisecond

// dockReveal returns the slot's open progress, and whether it mounted open in
// this frame and starts growing in from nothing: its content is built even at
// zero width then, so a shared-element Match inside can start its flight.
func dockReveal(c *ui.Context, slot ui.Element, open, snapMount bool) (float32, bool) {
	if seen := ui.Local(slot, "dockSeen", func() bool { return false }); seen != nil && !*seen {
		*seen = true
		if open && !snapMount && !testing.Testing() && dockWindowWarm(c) {
			a := DockAnimation(true)
			slot.AnimateTo("dockOpen", 0, a) // mounts the channel closed
			return slot.AnimateTo("dockOpen", 1, a), true
		}
	}
	return DockRevealTo(slot, "dockOpen", open), false
}

// dockWindowWarm reports whether the window has been showing for dockWarmup.
func dockWindowWarm(c *ui.Context) bool {
	now := c.Now()
	if now.IsZero() {
		return false
	}
	born := ui.Local(c.Root(), "dockWindowBorn", func() time.Time { return now })
	return born != nil && now.Sub(*born) >= dockWarmup
}
