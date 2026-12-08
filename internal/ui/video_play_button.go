package ui

import (
	"math"
	"time"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// VideoPlayStyle picks one of the two play/pause/replay button designs.
type VideoPlayStyle int

const (
	// VideoPlaySolid is an accent-filled disc with a soft halo.
	VideoPlaySolid VideoPlayStyle = iota
	// VideoPlayRing is a frosted disc wrapped in a playback progress ring.
	VideoPlayRing
)

// videoPlayStyle is the design every player uses; V switches it while comparing the two.
var videoPlayStyle = VideoPlaySolid

func (s VideoPlayStyle) label() string {
	if s == VideoPlayRing {
		return theme.Tr("播放键 · 圆环", "Play button · Ring")
	}
	return theme.Tr("播放键 · 实心", "Play button · Solid")
}

// toggleVideoPlayStyle flips between the two designs and announces the new one.
func (s *VideoControlState) toggleVideoPlayStyle(now time.Time) {
	if videoPlayStyle == VideoPlaySolid {
		videoPlayStyle = VideoPlayRing
	} else {
		videoPlayStyle = VideoPlaySolid
	}
	s.showOSD(videoPlayStyle.label(), now)
}

const (
	videoPulseDuration    = 520 * time.Millisecond
	videoConfettiDuration = 1400 * time.Millisecond
	videoSpamWindow       = 2 * time.Second
	videoSpamCount        = 6
	videoConfettiPieces   = 18
)

// notePlayToggle records a play/pause for the center pulse and the rapid-toggle easter egg.
func (s *VideoControlState) notePlayToggle(playing bool, now time.Time) {
	s.pulseAt = now
	s.pulsePlaying = playing
	if s.toggleBurstAt.IsZero() || now.Sub(s.toggleBurstAt) > videoSpamWindow {
		s.toggleBurstAt = now
		s.toggleBurst = 0
	}
	s.toggleBurst++
	if s.toggleBurst == videoSpamCount {
		s.showOSD(theme.Tr("手速真快，歇会儿吧", "Easy there, speedy fingers"), now)
	}
}

// videoChromeColors returns the foreground used by player chrome on its surface.
func videoChromeFG(pal theme.Palette, dark bool) ui.Color {
	if dark {
		return pal.LightboxChromeFG()
	}
	return pal.Text
}

// arcPath builds a clockwise arc from 12 o'clock covering frac of a full turn.
func arcPath(cx, cy, r, frac float32) *ui.Path {
	p := &ui.Path{}
	frac = max(0, min(frac, 1))
	steps := max(int(72*frac), 2)
	for i := 0; i <= steps; i++ {
		a := -math.Pi/2 + 2*math.Pi*float64(frac)*float64(i)/float64(steps)
		x := cx + r*float32(math.Cos(a))
		y := cy + r*float32(math.Sin(a))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return p
}

// renderVideoCenterBadge draws the large paused/ended button over the stage in the chosen design.
// progress is 0..1 of the playback position; dark is true over the always-dark theater stage.
func renderVideoCenterBadge(c *ui.Context, key string, glyph *ui.SVG, progress float32, dark bool) {
	pal := theme.Ocean()
	style := videoPlayStyle
	size := theme.VideoPlayBadgeSize
	glyphNudge := float32(0)
	if glyph == svgVidPlay {
		glyphNudge = theme.Space2 // optical centre of a triangle sits right of its box centre
	}
	ui.Box(c.Key(key)).Absolute().Top(0).Right(0).Bottom(0).Left(0).Center().IgnoreInput(true).
		Transition(videoBadgeTransition()).Children(func() {
		halo := ui.Box(c).Size(theme.VideoPlayBadgeHalo, theme.VideoPlayBadgeHalo).Center()
		switch style {
		case VideoPlayRing:
			track := videoChromeFG(pal, dark).Alpha(0.16)
			fill := pal.Accent
			halo.Draw(func(p *ui.Painter, r ui.Rect) {
				cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
				rad := (size + theme.VideoPlayRingGap*2 + theme.VideoPlayRingWidth) * 0.5
				circle := &ui.Path{}
				circle.Circle(cx, cy, rad)
				p.StrokePath(circle, theme.VideoPlayRingWidth, track)
				if progress > 0.002 {
					p.StrokePath(arcPath(cx, cy, rad, progress), theme.VideoPlayRingWidth, fill)
				}
			})
		default:
			glow := pal.Accent.Alpha(0.22)
			halo.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, glow, r.W*0.5)
			})
		}
		halo.Children(func() {
			disc := ui.Box(c).Size(size, size).Center().Radius(theme.RadiusPill)
			fg := pal.AccentText
			switch style {
			case VideoPlayRing:
				if dark {
					FloatingSurface(disc, FloatingMediaChrome).Radius(theme.RadiusPill)
				} else {
					FloatingSurface(disc, FloatingPopover).Radius(theme.RadiusPill)
				}
				fg = videoChromeFG(pal, dark)
			default:
				disc.Background(pal.Accent)
				Elevate(disc, theme.ElevationPopover)
			}
			disc.Children(func() {
				if glyph != nil {
					ui.Icon(c, glyph).Size(theme.VideoPlayBadgeGlyph, theme.VideoPlayBadgeGlyph).
						TextColor(fg).Margin(0, 0, 0, glyphNudge)
				}
			})
		})
	})
}

// renderVideoPlayButton draws the dock's main play/pause/replay control in the chosen design.
func renderVideoPlayButton(c *ui.Context, id string, glyph *ui.SVG, tip string, progress float32, dark bool) ui.Element {
	pal := theme.Ocean()
	size := theme.VideoPlayButtonSize
	btn := ui.ButtonBase(c.Key(id)).Size(size, size).Center().
		Radius(theme.RadiusPill).Cursor(ui.CursorPointer).Label(tip).FocusRing(false)
	hovered, pressed := btn.Hovered(), btn.Pressed()
	fg := pal.AccentText
	switch videoPlayStyle {
	case VideoPlayRing:
		fg = videoChromeFG(pal, dark)
		bg := ui.Transparent
		if pressed {
			bg = fg.Alpha(0.18)
		} else if hovered {
			bg = fg.Alpha(0.10)
		}
		AnimateSurfaceColors(btn, bg, ui.Transparent, false)
		track := fg.Alpha(0.22)
		fill := pal.Accent
		btn.Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
			rad := (r.W - theme.VideoPlayButtonRingWidth) * 0.5
			circle := &ui.Path{}
			circle.Circle(cx, cy, rad)
			p.StrokePath(circle, theme.VideoPlayButtonRingWidth, track)
			if progress > 0.002 {
				p.StrokePath(arcPath(cx, cy, rad, progress), theme.VideoPlayButtonRingWidth, fill)
			}
		})
	default:
		bg := pal.Accent
		if pressed || hovered {
			bg = pal.AccentHover
		}
		AnimateSurfaceColors(btn, bg, ui.Transparent, false)
		Elevate(btn, theme.ElevationCard)
	}
	scale := float32(1)
	if pressed {
		scale = 0.92
	}
	scale = btn.AnimateTo("press", scale, SpringTactile)
	btn.Scale(scale, scale)
	RichTooltip(c, btn, TooltipSpec{
		Placement: TooltipAbove,
		Rows:      []TooltipRow{{Trigger: tip, Shortcut: "Space"}},
	})
	nudge := float32(0)
	if glyph == svgVidPlay {
		nudge = 1
	}
	btn.Children(func() {
		if glyph != nil {
			ui.Icon(c, glyph).Size(theme.IconChrome, theme.IconChrome).TextColor(fg).Margin(0, 0, 0, nudge)
		}
	})
	return btn
}

// renderVideoPulse draws the brief ring-and-glyph flash in the stage centre after play/pause.
func renderVideoPulse(c *ui.Context, key string, st *VideoControlState, now time.Time, dark bool) {
	if st.pulseAt.IsZero() {
		return
	}
	el := now.Sub(st.pulseAt)
	if el < 0 || el >= videoPulseDuration {
		return
	}
	c.After(16 * time.Millisecond)
	t := float32(el) / float32(videoPulseDuration)
	ease := 1 - (1-t)*(1-t)*(1-t)
	pal := theme.Ocean()
	ring := pal.Accent.Alpha(0.55 * (1 - t))
	// Pausing brings up the centre badge, so the pulse then only ripples behind it.
	var glyph *ui.SVG
	if st.pulsePlaying {
		glyph = svgVidPlay
	}
	fg := videoChromeFG(pal, dark).Alpha(0.9 * (1 - t))
	ui.Box(c.Key(key)).Absolute().Top(0).Right(0).Bottom(0).Left(0).Center().IgnoreInput(true).Children(func() {
		box := ui.Box(c).Size(theme.VideoPulseSize, theme.VideoPulseSize).Center()
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
			rad := theme.VideoPlayBadgeSize*0.5 + (r.W*0.5-theme.VideoPlayBadgeSize*0.5)*ease
			circle := &ui.Path{}
			circle.Circle(cx, cy, rad)
			p.StrokePath(circle, theme.VideoPlayRingWidth*(1-t*0.6), ring)
		})
		box.Children(func() {
			if glyph != nil {
				s := theme.VideoPlayBadgeGlyph * (1 + 0.25*ease)
				ui.Icon(c, glyph).Size(s, s).TextColor(fg)
			}
		})
	})
}

// renderVideoConfetti scatters a short burst of accent sparks when a video plays to its natural end.
func renderVideoConfetti(c *ui.Context, key string, st *VideoControlState, now time.Time) {
	if st.confettiAt.IsZero() {
		return
	}
	el := now.Sub(st.confettiAt)
	if el < 0 || el >= videoConfettiDuration {
		return
	}
	c.After(16 * time.Millisecond)
	t := float32(el) / float32(videoConfettiDuration)
	pal := theme.Ocean()
	colors := []ui.Color{pal.Accent, pal.Success, pal.Warning, pal.AccentHover, pal.Danger}
	ui.Box(c.Key(key)).Absolute().Top(0).Right(0).Bottom(0).Left(0).IgnoreInput(true).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
		ease := 1 - (1-t)*(1-t)
		reach := theme.VideoPulseSize * 0.9
		for i := 0; i < videoConfettiPieces; i++ {
			a := 2*math.Pi*float64(i)/videoConfettiPieces + float64(i%3)*0.17
			dist := theme.VideoPlayBadgeHalo*0.5 + reach*ease*(0.7+0.3*float32(i%4)/3)
			fall := theme.Space24 * t * t // a little gravity
			x := cx + dist*float32(math.Cos(a))
			y := cy + dist*float32(math.Sin(a)) + fall
			s := theme.Space6 * (1 - 0.5*t)
			col := colors[i%len(colors)].Alpha(1 - t)
			rad := s * 0.5
			if i%2 == 1 {
				rad = s * 0.2
			}
			p.Fill(ui.Rect{X: x - s*0.5, Y: y - s*0.5, W: s, H: s}, col, rad)
		}
	})
}
