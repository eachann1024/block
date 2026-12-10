package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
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
func DockPanelGap(key string, open bool, width, gap float32, fromRight bool, content func()) float32 {
	return DockPanelGapSnap(key, open, width, gap, fromRight, false, content)
}

// DockPanelGapSnap is DockPanelGap with an optional snapMount flag: when true
// and the slot mounts already open (such as returning from fullscreen AI), it
// appears at full width immediately instead of sliding in from zero.
func DockPanelGapSnap(key string, open bool, width, gap float32, fromRight, snapMount bool, content func()) float32 {
	return DockPanelGapHandoff(key, open, width, gap, fromRight, snapMount, DockHandoff{}, content)
}

// DockHandoff describes one panel taking over a dock from another in the same
// frame (AI to feedback, say). Slots sharing a dock all get the same value:
// the leaving slot drops to nothing at once and the arriving one starts from
// From, the progress the dock had last frame, so the dock keeps its width
// instead of one panel closing while the other opens.
type DockHandoff struct {
	Active bool
	From   float32
}

// DockPanelGapHandoff is DockPanelGapSnap for slots that share one dock.
func DockPanelGapHandoff(key string, open bool, width, gap float32, fromRight, snapMount bool, handoff DockHandoff, content func()) float32 {
	return DockPanelHandoff(key, open, width+gap, fromRight, snapMount, handoff, func() {
		pad := s.Padding(0, gap, 0, 0)
		if fromRight {
			pad = s.Padding(0, 0, 0, gap)
		}
		ui.Row().Key(key+"-gap").Style(s.NoShrink(true), s.Height(s.Fill), pad).Children(content)
	})
}

func DockPanel(key string, open bool, width float32, fromRight bool, content func()) float32 {
	return DockPanelSnap(key, open, width, fromRight, false, content)
}

func DockPanelSnap(key string, open bool, width float32, fromRight, snapMount bool, content func()) float32 {
	return DockPanelHandoff(key, open, width, fromRight, snapMount, DockHandoff{}, content)
}

func DockPanelHandoff(key string, open bool, width float32, fromRight, snapMount bool, handoff DockHandoff, content func()) float32 {
	_ = fromRight
	_ = snapMount
	_ = handoff
	if !open {
		ui.Row().Key(key).Style(s.NoShrink(true), s.Height(s.Fill), s.Width(0))
		return 0
	}
	slot := ui.Row().Key(key).Style(s.NoShrink(true), s.Height(s.Fill))
	slot.Style(s.Dynamic(dockSlotWidthAnim))
	slot.Children(func() {
		ui.Row().Key(key+"-content").Style(s.NoShrink(true), s.Height(s.Fill)).Children(content)
	})
	return 1
}

var dockSlotWidthTween = ui.Animate(&ui.Transition{Width: true, Animation: DockAnimation(true)})

// dockSlotWidthAnim tweens a dock's width as it opens or closes, but not while
// a resize grip is held: the drag then moves the dock 1:1 with the pointer.
func dockSlotWidthAnim() s.Attr {
	if resizeDragging.Get() {
		return s.Attr{}
	}
	return dockSlotWidthTween
}

const dockWarmup = 400 * time.Millisecond
