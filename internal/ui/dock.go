package ui

import "github.com/egoist/mygo/ui"

// DockPanel renders a docked side panel whose layout width eases open and
// shut along the OS-native dock curve (DockRevealTo), so the neighbouring
// columns glide with it instead of jumping. While it moves, content keeps its
// full width and slides in with the panel's inner edge; at rest the panel takes
// its content's natural width. Call it every frame, open or not, so a closing
// panel can finish leaving. Returns the clamped 0..1 open progress.
// DockPanelGap is DockPanel with a gap on the side facing the main column that
// collapses together with the panel, so a closed panel leaves no stray gap.
func DockPanelGap(c *ui.Context, key string, open bool, width, gap float32, fromRight bool, content func()) float32 {
	return DockPanel(c, key, open, width+gap, fromRight, func() {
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
	target := float32(0)
	if open {
		target = 1
	}
	slot := ui.Row(c.Key(key)).Shrink(0).FillHeight()
	p := DockRevealTo(slot, "dockOpen", open)
	if p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	if almostZero(p-target, 0.002) {
		p = target
	}
	if p <= 0 {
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
