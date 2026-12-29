package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"block/internal/icons"
	"block/internal/theme"
)

// Checkbox renders an Ocean Paper check box with its label: a 16px box that
// fills with a toned accent and draws its tick when checked. It reports whether
// the value changed this frame.
func Checkbox(c *ui.Context, id, label string, value *bool, disabled bool) bool {
	prev := *value
	row := checkboxBase(c, id, label, value, disabled).Gap(theme.Space8)
	row.Children(func() {
		CheckboxMark(c, row, *value, false, disabled)
		ui.Text(c, label).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
			TextColor(theme.Ocean().Text).SingleLine().MinWidth(0)
	})
	if *value != prev {
		trackToggle(id, *value)
	}
	return *value != prev
}

// The row owns the only keyboard and pointer target. Its visible mark never
// handles input independently. Only standalone settings log toggle actions.
func checkboxBase(c *ui.Context, id, label string, value *bool, disabled bool) ui.Element {
	if id != "" {
		c.Key(id)
	}
	row := ui.CheckboxBase(c, value).Row().AlignItems(ui.Center).MinWidth(0).
		Cursor(ui.CursorPointer).Disabled(disabled).DimDisabled(false).Label(label)
	if disabled {
		row.Cursor(ui.CursorDefault).Opacity(theme.DisabledOpacity)
	}
	if id != "" {
		Probe(row, id)
	}
	return row
}

type CheckboxRowOptions struct {
	Disabled, DividerBefore, InGlassCard bool
	Tooltip                              string
}

// CheckboxRow is a settings checklist item. Only the mark stays highlighted
// when checked. The caller supplies the label, detail and any badges.
func CheckboxRow(c *ui.Context, id, label string, value *bool, opts CheckboxRowOptions, content func(checked, hovered bool)) bool {
	pal := theme.Ocean()
	before := *value
	row := checkboxBase(c, id, label, value, opts.Disabled).
		FillWidth().MinHeight(theme.SettingsListRowHeight).Gap(theme.Space12)
	pad, line, divider := theme.Space16, float32(1), pal.Hairline
	if opts.InGlassCard {
		pad, line, divider = 0, theme.GlassBorderWidth, pal.Glass(false).SettingsRowDivider
		row.Radius(theme.RadiusListG)
	}
	row.Padding(theme.Space6, pad)
	if opts.DividerBefore {
		row.BorderWidth(line, 0, 0, 0).BorderColor(divider)
	}
	hovered, pressed := row.Hovered() && !opts.Disabled, row.Pressed() && !opts.Disabled
	bg := ui.Transparent
	if pressed {
		bg = pal.Selected
	} else if hovered {
		bg = pal.Hover
	}
	AnimateSurfaceColors(row, bg, ui.Transparent, false)
	if opts.Tooltip != "" {
		WrappedTooltip(c, row, opts.Tooltip)
	}
	row.Children(func() {
		CheckboxMark(c, row, *value, false, opts.Disabled)
		content(*value, hovered)
	})
	return !opts.Disabled && *value != before
}

type ChoiceRowOptions struct {
	ID, ProbeID, Label        string
	Selected, Radio, Disabled bool
}

// ChoiceRow is a controlled choice with a persistent selected surface.
// Radios also report reselecting the current choice. A checkbox reports only
// a change, so the caller never has to combine a click and a toggle.
func ChoiceRow(c *ui.Context, opts ChoiceRowOptions, content func(selected bool)) (ui.Element, bool) {
	selected := opts.Selected
	var row ui.Element
	if opts.Radio {
		row = ui.ButtonBase(c.Key(opts.ID)).Role(ui.RoleRadio).AccessSelected(selected)
	} else {
		row = ui.CheckboxBase(c.Key(opts.ID), &selected)
	}
	row.FillWidth().MinWidth(0).MinHeight(theme.HeightControl).Padding(theme.Space6, theme.Space8).
		Gap(theme.Space8).AlignItems(ui.Center).Radius(theme.RadiusSM).
		Cursor(ui.CursorPointer).Disabled(opts.Disabled).DimDisabled(false).Label(opts.Label)
	if opts.Disabled {
		row.Cursor(ui.CursorDefault).Opacity(theme.DisabledOpacity)
	}
	hovered, pressed := row.Hovered() && !opts.Disabled, row.Pressed() && !opts.Disabled
	// Keep a full 1px inset in both states, including on glass. Other pickers
	// without a mark retain the standard ChoiceRowSurface treatment.
	if theme.GlassShellEnabled() {
		row.Radius(MenuPx(theme.RadiusListG))
	}
	pal := theme.Ocean()
	bg, edge := pal.ChoiceRowColors(selected, hovered, pressed)
	if selected && c.Preferences().HighContrast {
		edge = pal.GlassOutlineOn(bg)
	}
	AnimateSurfaceColors(row, bg, edge, true)
	TactileCard(row, hovered, pressed, selected, opts.Disabled)
	probeID := opts.ProbeID
	if probeID == "" {
		probeID = opts.ID
	}
	Probe(row, probeID)
	row.Children(func() {
		CheckboxMark(c, row, selected, opts.Radio, opts.Disabled)
		content(selected)
	})
	activated := selected != opts.Selected
	if opts.Radio {
		activated = row.Clicked()
	}
	return row, !opts.Disabled && activated
}

// CheckboxMark is visual only. The parent owns input and keyboard focus.
// Draw focus around the mark so a focused row cannot look like a selection.
func CheckboxMark(c *ui.Context, row ui.Element, checked, radio, disabled bool) ui.Element {
	pal := theme.Ocean()
	hovered, pressed := row.Hovered() && !disabled, row.Pressed() && !disabled
	bg, edge := pal.Card, pal.Card.Mix(pal.Text, .5)
	ink := pal.ChoiceInk()
	radius := theme.RadiusBadge
	if radio {
		radius = theme.RadiusPill
	}
	if checked {
		edge = ink
		if !radio {
			bg, ink = ink, pal.GlassTextColor(pal.Paper, ink)
		}
	}
	if c.Preferences().HighContrast && !checked {
		edge = pal.GlassOutlineOn(bg)
	}
	box := ui.Box(c).Size(theme.CheckboxSize, theme.CheckboxSize).Shrink(0).Radius(radius).Center().
		Background(bg).Border(1, pal.ChoiceEdge(edge, hovered, pressed))
	row.FocusRing(false)
	if !disabled && row.FocusVisible() {
		focus := pal.GlassTextColor(pal.Accent.Mix(pal.Text, .15), pal.Card)
		box.DrawOver(func(p *ui.Painter, r ui.Rect) {
			const gap = theme.Space2
			r.X, r.Y = r.X-gap, r.Y-gap
			r.W, r.H = r.W+2*gap, r.H+2*gap
			p.Stroke(r, focus, radius+gap, 1)
		})
	}
	TactileButton(box, hovered, pressed, disabled)
	box.Children(func() {
		target := float32(0)
		if checked {
			target = 1
		}
		p := SpringTo(box, "cbTick", target)
		if p <= 0.02 {
			return
		}
		var mark ui.Element
		if radio {
			mark = ui.Box(c).Size(theme.RadioDotSize, theme.RadioDotSize).Radius(theme.RadiusPill).Background(ink)
		} else {
			mark = icons.Draw(c, icons.Check, theme.CheckboxTickSize, pal.MinimalIconColors(ink))
		}
		mark.Opacity(min(p, 1)).Scale(0.6+0.4*p, 0.6+0.4*p)
	})
	return box
}

// TodoBoxOptions describes the state of a TodoBox.
type TodoBoxOptions struct {
	Checked bool
	Hovered bool
	Pressed bool
	// ReadOnly keeps an interactive box still under the pointer.
	ReadOnly bool
	// Static draws the box without springs, for previews.
	Static bool
	// Scale follows the editor zoom; 0 means 1.
	Scale float32
	// Overlay adds extra children, such as probe layers.
	Overlay func()
}

// TodoBox styles el as the task-list box shared by note body, mind map outline
// and every Markdown preview: 16px, RadiusSM, quiet ring and an accent tick.
// The caller owns the key, margins and clicks. Settings and dialogs use Checkbox.
func TodoBox(c *ui.Context, el ui.Element, opts TodoBoxOptions) ui.Element {
	pal := theme.Ocean()
	scale := opts.Scale
	if scale <= 0 {
		scale = 1
	}
	size := theme.CheckboxSize * scale
	hovered, pressed := opts.Hovered && !opts.ReadOnly, opts.Pressed && !opts.ReadOnly
	el.Size(size, size).Shrink(0).Center().Radius(theme.RadiusSM * scale)

	bg, bd, ink := pal.Paper, pal.Card.Mix(pal.Text, .5), pal.ChoiceInk()
	if opts.Checked {
		bd = ink
	}
	// Keep plugin-authored task surfaces and rings independent of form controls.
	if theme.SkinControlsColors() {
		bg, bd = pal.TodoBG, pal.TodoRing
		if opts.Checked || hovered {
			bd = pal.TodoRingHover
		}
		ink = pal.GlassTextColor(ink, bg.Over(pal.Paper))
	}
	if c.Preferences().HighContrast && !opts.Checked {
		bd = pal.GlassOutlineOn(bg)
	}
	bd = pal.ChoiceEdge(bd, hovered, pressed)
	tick := float32(0)
	if opts.Checked {
		tick = 1
	}
	if opts.Static {
		el.Background(bg).Border(1, bd)
	} else {
		AnimateSurfaceColors(el, bg, bd, true)
		TactileButton(el, hovered, pressed, opts.ReadOnly)
		tick = el.AnimateTo("todoChk", tick, SpringTactile)
	}
	el.Children(func() {
		if opts.Overlay != nil {
			opts.Overlay()
		}
		if tick <= 0.01 {
			return
		}
		mark := ui.Box(c).Center().Opacity(min(tick, 1))
		if s := 0.55 + 0.45*tick; math.Abs(float64(s-1)) > 0.001 {
			mark.Scale(s, s)
		}
		mark.Children(func() {
			colors := pal.MinimalIconColors(ink)
			if opts.Static {
				icons.Draw(c, icons.Check, theme.CheckboxTickSize*scale, colors)
				return
			}
			icons.DrawAnimated(c, icons.Check, theme.CheckboxTickSize*scale, colors, hovered || pressed || opts.Checked)
		})
	})
	return el
}

// ProgressBar renders a determinate progress track of the given height.
// percent is 0–100; the fill eases toward it so chunked updates read as one
// continuous movement. Failed draws the fill in the danger color.
func ProgressBar(c *ui.Context, id string, percent, height float32, failed bool) ui.Element {
	pal := theme.Ocean()
	fill := pal.Accent
	if failed {
		fill = pal.Danger
	}
	return ProgressBarWithColor(c, id, percent, height, fill)
}

// ProgressBarWithColor renders a determinate progress track with an explicit
// semantic fill color.
func ProgressBarWithColor(c *ui.Context, id string, percent, height float32, fill ui.Color) ui.Element {
	pal := theme.Ocean()
	percent = max(0, min(percent, 100))
	radius := theme.RadiusPill
	if height <= 2 {
		radius = 0
	}
	trackBG, fill := progressTrackColors(c, pal, fill)
	track := ui.Box(c.Key(id)).FillWidth().Height(height).Shrink(0).Radius(radius).
		Background(trackBG).Clip().Role(ui.RoleProgress)
	shown := SpringTo(track, "pbPct", percent)
	track.Children(func() {
		ui.Box(c).WidthPercent(max(0, min(shown, 100))).Height(height).Radius(radius).Background(fill).Opacity(1)
	})
	return track
}

const indeterminateBarCycle = 1400 * time.Millisecond

// ProgressBarIndeterminate renders a smooth sweeping track for active stages
// whose item count is not yet known (e.g. connecting or scanning remote state).
func ProgressBarIndeterminate(c *ui.Context, id string, height float32, fill ui.Color) ui.Element {
	pal := theme.Ocean()
	radius := theme.RadiusPill
	if height <= 2 {
		radius = 0
	}
	trackBG, fill := progressTrackColors(c, pal, fill)
	reduceMotion := theme.GlassShellEnabled() && c.Preferences().ReduceMotion
	return ui.Box(c.Key(id)).FillWidth().Height(height).Shrink(0).Radius(radius).
		Background(trackBG).Clip().Role(ui.RoleProgress).Draw(func(p *ui.Painter, r ui.Rect) {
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

func progressTrackColors(c *ui.Context, pal theme.Palette, fill ui.Color) (ui.Color, ui.Color) {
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
