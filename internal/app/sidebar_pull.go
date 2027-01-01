package app

import (
	"math"

	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

type sidebarPull struct {
	enabled     bool
	strength, y float32
}

func (ef *EdgeFloatController) updateLeftPull(c *ui.Context, root, zone ui.Element, textLeft float32, animated, blocked bool) bool {
	s := &ef.leftPull
	if !animated || !c.WindowActive() {
		zone.Jump("sidebar-pull", 0)
		*s = sidebarPull{}
		return false
	}
	// Only the button tracks the pointer. For the rest of the margin request
	// a frame on approach or departure, without intercepting editing or scroll.
	x, y, _ := zone.PointerPosition()
	b := zone.Bounds()
	start := textLeft - theme.Space20
	near := ef.leftZoneHovered || (root.Hovered() && x >= 0 && x < start && y >= 0 && y < b.H)
	if !ef.LeftOpen() {
		root.HandleInput(func(ev ui.InputEvent) bool {
			return ev.Kind == ui.InputPointerMove && ev.Button < 0 && (near || ev.X < start)
		})
	}
	// Like the outline ticks, sample the current pointer directly and let
	// only the width spring toward its target. Keep the last Y on retreat.
	s.enabled = true
	var target float32
	if near && !blocked && !ef.LeftOpen() {
		target = min(1, max(0, (start-x)/max(1, start-b.W)))
		s.y = b.Y + y
	}
	s.strength = zone.AnimateTo("sidebar-pull", target, bui.PointerFollow)
	return near
}

func sidebarPullTransition() ui.ElementTransition {
	offscreen := &ui.Motion{XPercent: -100, X: -theme.Space20, Opacity: 1}
	return ui.ElementTransition{
		Animation: &bui.PointerFollow,
		Colors:    true,
		Shadows:   true,
		Enter:     offscreen,
		Exit:      offscreen,
	}
}

func (ef *EdgeFloatController) paintLeftPull(c *ui.Context, pad float32) {
	pal := theme.Ocean()
	inset, top, bottom := theme.SolidShellInset, float32(0), theme.SolidShellInset
	if pad > 0 {
		inset, top, bottom = pad, glassDrawerTop, 0
	}
	ui.Box(c.Key("sidebar-liquid-edge")).Absolute().PassThrough().
		Left(-pad).Top(top).Bottom(bottom).Width(inset + theme.Space24).
		Draw(func(p *ui.Painter, r ui.Rect) {
			s := ef.leftPull
			strength := s.strength
			if strength < .004 || r.H < 76 {
				return
			}
			// Keep the peak and chevron clear of the rounded corners.
			cy := min(r.Y+r.H-38, max(r.Y+38, s.y))
			sigma := 32 - 8*strength
			start, end := max(r.Y+12, cy-3.5*sigma), min(r.Y+r.H-12, cy+3.5*sigma)
			base := r.X + inset
			var wave ui.Path
			wave.MoveTo(base, start)
			for py := start + 2; py < end; py += 2 {
				d := (py - cy) / sigma
				t := min(1, (min(py-r.Y, r.Y+r.H-py)-12)/26)
				dx := theme.Space20 * strength * float32(math.Exp(-.5*float64(d*d))) * t * t * (3 - 2*t)
				wave.LineTo(base+dx, py)
			}
			wave.LineTo(base, end)
			alpha := min(1, strength*1.5)
			p.StrokePath(&wave, .9, pal.SelectedBorder.Alpha(alpha))
			wave.Close()
			p.FillPath(&wave, pal.Shell.Alpha(alpha))
			if strength > .4 {
				x := r.X + 3 + 10*strength
				var arrow ui.Path
				arrow.MoveTo(x-2, cy-4.5).LineTo(x+2.5, cy).LineTo(x-2, cy+4.5).Cap(ui.RoundCap).Join(ui.RoundJoin)
				p.StrokePath(&arrow, 1.6, pal.TextSecondary.Alpha(min(1, (strength-.4)/.5)))
			}
		})
}
