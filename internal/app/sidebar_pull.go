package app

import (
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	// The glass ends before the outline rail and narrow-window block handles.
	sidebarPullReach         = theme.SolidShellInset + theme.EdgeFloatSafeClear
	sidebarMaxTrail  float32 = 32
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
	near := ef.leftZoneHovered || (root.Hovered() && x >= 0 && x < start && y >= 0 && y < b.H &&
		(!theme.GlassShellEnabled() || y >= glassDrawerTop))
	if !ef.LeftOpen() {
		root.HandleInput(func(ev ui.InputEvent) bool {
			return ev.Kind == ui.InputPointerMove && ev.Button < 0 && (near || ev.X < start)
		})
	}
	// The crest tracks the pointer directly. Only the shoulders trail it.
	s.enabled = true
	var target float32
	if near && !blocked && !ef.LeftOpen() {
		target = 1
		if x > sidebarPullReach {
			target = max(0, (start-x)/max(1, start-sidebarPullReach))
		}
		s.y = b.Y + y
	}
	if s.strength < .004 {
		s.trail = 0
		if target > 0 {
			zone.Jump("sidebar-shoulder", s.y)
		}
	} else {
		shoulder := zone.AnimateTo("sidebar-shoulder", s.y, bui.PointerFollow)
		s.trail = min(sidebarMaxTrail, max(-sidebarMaxTrail, (s.y-shoulder)*1.4))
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
		Left(-pad).Top(top).Bottom(bottom).Width(sidebarPullReach + theme.Space4).
		Draw(func(p *ui.Painter, r ui.Rect) {
			s := ef.leftPull
			strength := min(1, s.strength)
			if strength < .004 || r.H < 96 {
				return
			}
			// Both cubics meet with a vertical tangent at the crest and
			// return tangent to the paper, even next to a rounded corner.
			cy := min(r.Y+r.H-48, max(r.Y+48, s.y))
			// The trailing side draws volume away from the crest until
			// the pointer settles. No independent ripple or idle animation.
			stretch := s.trail * s.trail / (sidebarMaxTrail * sidebarMaxTrail)
			span := 102 - 20*strength + 16*stretch
			upper := min(span+s.trail, cy-r.Y-theme.RadiusSlab)
			lower := min(span-s.trail, r.Y+r.H-theme.RadiusSlab-cy)
			base := r.X + inset
			width := (sidebarPullReach - inset) * strength * (1 - .2*stretch)
			// Equal handles give both halves the same curvature at the crest.
			handle := min(32, .48*min(upper, lower))
			arc := func(w float32) *ui.Path {
				var path ui.Path
				return path.MoveTo(base, cy-upper).
					CubeTo(base, cy-.48*upper, base+w, cy-handle, base+w, cy).
					CubeTo(base+w, cy+handle, base, cy+.48*lower, base, cy+lower)
			}
			// Close behind the paper edge to absorb its existing shadow.
			back := base - 5*strength
			body := arc(width).CubeTo(back, cy+.5*lower, back, cy-.5*upper, base, cy-upper).Close()
			if theme.GlassUsesOpaqueSurface(p.Preferences()) {
				p.FillPath(body, pal.Shell)
			} else {
				g := pal.Glass(vibrant)
				opacity := min(1, strength*1.5)
				// The user may also have a glass window under the classic layout.
				if pad > 0 || vibrant {
					p.ClipPath(body, func() {
						box := ui.Rect{X: r.X, Y: cy - upper - 4, W: inset + width + 4, H: upper + lower + 8}
						glass.Paint(p, box, 0, glass.Glass{Style: glass.Clear, Tint: g.SlabBG.Alpha(.25)})
					})
				} else {
					p.FillPath(body, pal.Shell.Alpha(opacity))
				}
				// Reflected light travels down the inner face as the trailing
				// shoulder stretches. Keep both ends clear of any painted rim.
				tint := pal.IconLitFill.Mix(pal.IconFill, .25)
				light := g.CapsuleTopHighlight.Alpha(opacity)
				shadow := pal.IconLitShade.Mix(pal.TextSecondary, .3).Alpha(.55 * opacity)
				p.FillPathGradient(body, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: pal.Shell.Alpha(opacity), At: .24},
					{Color: tint.Alpha(.56 * opacity), At: .5},
					{Color: light.Alpha(.7), At: .7},
					{Color: shadow, At: .95},
					{Color: light, At: 1},
				}})
				peak := upper / (upper + lower)
				glint := (upper - .55*s.trail) / (upper + lower)
				p.StrokePathGradient(arc(width), 1.2*strength, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.Transparent, At: peak * .28}, {Color: shadow, At: peak * .8},
					{Color: light, At: peak}, {Color: shadow, At: peak + (1-peak)*.4},
					{Color: ui.Transparent, At: peak + (1-peak)*.84},
				}})
				p.StrokePathGradient(arc(width*.78), 2*strength, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.Transparent, At: glint * .24}, {Color: light, At: glint * .75},
					{Color: light.Alpha(.08), At: glint},
					{Color: light.Alpha(.85), At: glint + (1-glint)*.36}, {Color: ui.Transparent, At: glint + (1-glint)*.76},
				}})
			}
			if strength > .52 {
				x := base + .24*width
				var arrow ui.Path
				arrow.MoveTo(x-1.4, cy-3.5).LineTo(x+1.8, cy).LineTo(x-1.4, cy+3.5).Cap(ui.RoundCap).Join(ui.RoundJoin)
				p.StrokePath(&arrow, 1.3, pal.TextSecondary.Alpha(min(.76, (strength-.52)*1.6)))
			}
		})
}
