package ui

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"block/internal/icons"
	"block/internal/theme"
)

// Checkbox renders an Ocean Paper check box with its label.
func Checkbox(id, label string, value *bool, disabled bool) bool {
	c := ui.Current()
	pal := theme.Ocean()
	valSig := ui.NewSignal(*value)
	cursor := s.CursorPointer
	if disabled {
		cursor = s.CursorDefault
	}
	row := ui.CheckboxBase(valSig).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.Space8), s.MinWidth(0), s.Cursor(cursor)).Disabled(disabled).DimDisabled(false).Label(label)
	if id != "" {
		row.Key(id)
	}
	glassMode := theme.GlassShellEnabled()
	if glassMode {
		glassControlFocus(row, pal, s.Transparent)
	}
	if disabled {
		row.Style(ui.LiveOpacity(theme.DisabledOpacity))
	}
	row.OnChange(func() {
		v := valSig.Peek()
		if v == *value {
			return
		}
		*value = v
		trackToggle(id, v)
		Invalidate()
	})
	row.Children(func() {
		checked := *value
		bg, bd := pal.Card, pal.BtnBorder
		hoverBG, hoverBD := pal.Card, pal.BtnBorder.Mix(pal.Text, 0.25)
		pressBG, pressBD := pal.Card, pal.BtnBorder.Mix(pal.Text, 0.25)
		if checked {
			bg, bd = pal.Accent, pal.Accent
			hoverBG, hoverBD = pal.AccentHover, pal.AccentHover
			pressBG, pressBD = pal.AccentPressed, pal.AccentPressed
		}
		box := ui.Box().Style(s.Width(theme.CheckboxSize), s.Height(theme.CheckboxSize), s.NoShrink(true), s.Radius(theme.RadiusXS), s.Align(s.Center), s.Justify(s.Center))
		tickColor := pal.AccentText
		if glassMode {
			g := pal.Glass(false)
			if checked {
				bg = bg.Alpha(0.92)
				tickColor = pal.GlassTextColor(tickColor, bg)
			} else {
				bg = glassControlBackground(g, false, false, false)
				bd = g.ControlBorder
			}
			applyGlassControlColors(box, pal, c.Preferences(), bg, bd)
		} else {
			box.Style(
				s.Background(bg), s.BorderWidth(1), s.BorderColor(bd),
				s.Hover(s.Background(hoverBG), s.BorderColor(hoverBD)),
				s.Pressed(s.Background(pressBG), s.BorderColor(pressBD)),
			)
		}
		TactileButton(box, false, false, disabled)
		box.Children(func() {
			if checked {
				icons.Draw(icons.Check, theme.IconMicro, pal.MinimalIconColors(tickColor))
			}
		})
		ui.Text(label).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.SingleLine(true), s.MinWidth(0))
	})
	if id != "" {
		Probe(row, id)
	}
	return false
}

// ProgressBar renders a determinate progress track of the given height.
// percent is 0–100; the fill eases toward it so chunked updates read as one
// continuous movement. Failed draws the fill in the danger color.
func ProgressBar(id string, percent, height float32, failed bool) ui.Element {
	pal := theme.Ocean()
	fill := pal.Accent
	if failed {
		fill = pal.Danger
	}
	return ProgressBarWithColor(id, percent, height, fill)
}

// ProgressBarWithColor renders a determinate progress track with an explicit
// semantic fill color.
func ProgressBarWithColor(id string, percent, height float32, fill s.Color) ui.Element {
	pal := theme.Ocean()
	percent = max(0, min(percent, 100))
	radius := theme.RadiusPill
	if height <= 2 {
		radius = 0
	}
	trackBG, fill := progressTrackColors(pal, fill)
	// TODO(mygo 1.0): .Background(trackBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	track := ui.Box().Key(id).Style(s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Radius(radius), s.Background(trackBG), s.Overflow(s.Clip)).Role(ui.RoleProgress)
	shown := SpringTo(track, "pbPct", percent)
	track.Children(func() {
		// TODO(mygo 1.0): .WidthPercent(max(0, min(shown, 100))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Percent(max(0, min(shown, 100)))), s.Height(height), s.Radius(radius), s.Background(fill))
	})
	return track
}

const indeterminateBarCycle = 1400 * time.Millisecond

// ProgressBarIndeterminate renders a smooth sweeping track for active stages
// whose item count is not yet known (e.g. connecting or scanning remote state).
func ProgressBarIndeterminate(id string, height float32, fill s.Color) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	radius := theme.RadiusPill
	if height <= 2 {
		radius = 0
	}
	trackBG, fill := progressTrackColors(pal, fill)
	reduceMotion := theme.GlassShellEnabled() && c.Preferences().ReduceMotion
	// TODO(mygo 1.0): .Background(trackBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Box().Key(id).Style(s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Radius(radius), s.Background(trackBG), s.Overflow(s.Clip)).Role(ui.RoleProgress).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		segW := r.W * 0.34
		t := float32(0.35)
		if !testing.Testing() && !reduceMotion {
			ms := indeterminateBarCycle.Milliseconds()
			raw := float32(p.Now().UnixMilli()%ms) / float32(ms)
			// Ease in-out sweep across the full width.
			t = 0.5 - 0.5*float32(math.Cos(float64(raw)*math.Pi))
			p.AnimationFrameRate(60)
		}
		x := r.X - segW + (r.W+segW)*t
		x0 := max(x, r.X)
		x1 := min(x+segW, r.X+r.W)
		if x1 <= x0 {
			return
		}
		barR := ui.Rect{X: x0, Y: r.Y, W: x1 - x0, H: r.H}
		rad := min(radius, min(barR.W, r.H)*0.5)
		p.Fill(barR, fill, rad)
	})
}

func progressTrackColors(pal theme.Palette, fill s.Color) (s.Color, s.Color) {
	c := ui.Current()
	if !theme.GlassShellEnabled() {
		return pal.Hairline, fill
	}
	track := pal.Glass(false).SegmentTrackBG
	if theme.GlassUsesOpaqueSurface(c.Preferences()) {
		track = track.Over(pal.Card)
		fill = pal.GlassTextColor(fill, track)
	}
	return track, fill
}
