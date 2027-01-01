package app

import (
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type sidebarPull struct {
	enabled            bool
	strength, y, trail float32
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
	// The crest tracks the pointer directly. Only the shoulders trail it.
	s.enabled = true
	var target float32
	if near && !blocked && !ef.LeftOpen() {
		target = min(1, max(0, (start-x)/max(1, start-b.W)))
		s.y = b.Y + y
	}
	if s.strength < .004 {
		s.trail = 0
		if target > 0 {
			zone.Jump("sidebar-shoulder", s.y)
		}
	} else {
		shoulder := zone.AnimateTo("sidebar-shoulder", s.y, bui.PointerFollow)
		s.trail = min(20, max(-20, s.y-shoulder))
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
	vibrant := c.Vibrancy()
	inset, top, bottom := theme.SolidShellInset, float32(0), theme.SolidShellInset
	if pad > 0 {
		inset, top, bottom = pad, glassDrawerTop, 0
	}
	ui.Box(c.Key("sidebar-liquid-edge")).Absolute().PassThrough().
		Left(-pad).Top(top).Bottom(bottom).Width(inset + theme.Space24).
		Draw(func(p *ui.Painter, r ui.Rect) {
			s := ef.leftPull
			strength := min(1, s.strength)
			if strength < .004 || r.H < 96 {
				return
			}
			// Both cubics meet with a vertical tangent at the crest and
			// return tangent to the paper, even next to a rounded corner.
			cy := min(r.Y+r.H-48, max(r.Y+48, s.y))
			span := 72 - 20*strength
			upper := min(span+s.trail, cy-r.Y-theme.RadiusSlab)
			lower := min(span-s.trail, r.Y+r.H-theme.RadiusSlab-cy)
			base := r.X + inset
			width := theme.Space20 * strength
			// Equal handles give both halves the same curvature at the crest.
			handle := min(19, .55*min(upper, lower))
			arc := func(w float32) *ui.Path {
				var path ui.Path
				return path.MoveTo(base, cy-upper).
					CubeTo(base, cy-.34*upper, base+w, cy-handle, base+w, cy).
					CubeTo(base+w, cy+handle, base, cy+.34*lower, base, cy+lower)
			}
			// Close behind the paper edge to absorb its existing shadow.
			back := base - 5*strength
			body := arc(width).CubeTo(back, cy+.5*lower, back, cy-.5*upper, base, cy-upper).Close()
			if theme.GlassUsesOpaqueSurface(p.Preferences()) {
				p.FillPath(body, pal.Shell)
			} else {
				g := pal.Glass(vibrant)
				opacity := min(1, strength*1.5)
				// Keep the rectangular material's own rim outside the mask.
				if pad > 0 {
					p.ClipPath(body, func() {
						box := ui.Rect{X: r.X, Y: cy - upper - 4, W: inset + width + 4, H: upper + lower + 8}
						glass.Paint(p, box, 0, glass.Glass{Tint: g.SlabBG.Alpha(.55)})
					})
				} else {
					p.FillPath(body, pal.Shell.Alpha(opacity))
				}
				// The lens thickens towards its lip. Fade both reflections
				// to zero before the curve rejoins the straight paper edge.
				tint := pal.IconFill.Mix(pal.Accent, .09)
				p.FillPathGradient(body, ui.LinearGradient{Angle: 90,
					Start: .14, End: 1, From: pal.Shell.Alpha(opacity), To: tint.Alpha(.65 * opacity)})
				light := g.CapsuleTopHighlight.Alpha(opacity)
				shade := pal.TextSecondary.Alpha(.15 * opacity)
				p.StrokePathGradient(arc(width), 1.4*strength, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.Transparent, At: .12}, {Color: shade, At: .36},
					{Color: shade, At: .63}, {Color: ui.Transparent, At: .88},
				}})
				p.StrokePathGradient(arc(width*.87), 1.65*strength, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.Transparent, At: .18}, {Color: light, At: .35}, {Color: light.Alpha(.1), At: .54},
					{Color: light.Alpha(.72), At: .67}, {Color: ui.Transparent, At: .82},
				}})
			}
			if strength > .4 {
				x := base + .42*width
				var arrow ui.Path
				arrow.MoveTo(x-2, cy-4.5).LineTo(x+2.5, cy).LineTo(x-2, cy+4.5).Cap(ui.RoundCap).Join(ui.RoundJoin)
				p.StrokePath(&arrow, 1.6, pal.TextSecondary.Alpha(min(1, (strength-.4)/.5)))
			}
		})
}
