package ui

import (
	"math"
	"testing"
	"time"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	updateSheenCycleMs   = 560
	updateFastAnimMs     = 120
	updateDoneHoldMs     = 340
	updateOptimisticTauS = 0.68
)

var updateProgressAnim = ui.Animation{
	Duration: updateFastAnimMs * time.Millisecond,
	Ease:     ui.CubicBezier(0.16, 1, 0.3, 1),
}

// UpdateActionOptions configures the refined App Store update button and its
// high-velocity progress-bar animation.
type UpdateActionOptions struct {
	ID                 string
	Label              string
	BusyLabel          string // optional prefix while updating (e.g. "更新中"); empty shows percentage only
	DoneLabel          string // optional completion label (e.g. "已更新"); empty shows checkmark only
	AccessibilityLabel string
	Disabled           bool
	Updating           bool
	Done               bool
	Progress           float32   // real backend progress in [0, 1]
	StartedAt          time.Time // when updating began (drives fast-start optimistic floor)
	Height             float32
	MinWidth           float32
	PaddingX           float32
	Radius             float32
	CompactText        bool

	// Optional surface override (used by themed Hero showcase cards).
	CustomBG        style.Color
	CustomHoverBG   style.Color
	CustomPressedBG style.Color
	CustomFG        style.Color
}

// UpdateDoneHoldDuration is the brief celebratory sweep window shown after a
// plugin finishes updating so fast updates still complete their 100% fill.
const UpdateDoneHoldDuration = updateDoneHoldMs * time.Millisecond

// UpdateActionButton renders a crisp solid-accent update button with a custom
// upward-upgrade disc glyph at rest, morphing in-place into a fast-feeling
// kinetic progress bar while updating and flashing a clean checkmark on finish.
func UpdateActionButton(opts UpdateActionOptions) ui.Element {
	pal := theme.Ocean()
	uc := pal.UpdateActionColors()
	if opts.CustomBG.A > 0 {
		uc.BG = opts.CustomBG
		uc.HoverBG = opts.CustomHoverBG
		uc.PressedBG = opts.CustomPressedBG
		uc.FG = opts.CustomFG
		uc.BadgeDisc = opts.CustomFG.Alpha(0.22)
		uc.RailFill = opts.CustomBG
		uc.TrackBG = opts.CustomBG.Alpha(0.14)
		uc.TrackBorder = opts.CustomBG.Alpha(0.36)
		uc.FillStart = opts.CustomBG.Alpha(0.24)
		uc.FillEnd = opts.CustomBG.Alpha(0.44)
		uc.ProgressText = opts.CustomBG
	}

	activeProgress := opts.Updating || opts.Done
	isDisabled := opts.Disabled || activeProgress
	cursor := style.CursorPointer
	if isDisabled {
		cursor = style.CursorDefault
	}

	h := opts.Height
	if h <= 0 {
		h = theme.HeightControl
	}
	padX := opts.PaddingX
	if padX <= 0 {
		if opts.CompactText || h <= theme.HeightCompact {
			padX = theme.Space8
		} else {
			padX = theme.Space12
		}
	}
	radius := opts.Radius
	if radius <= 0 {
		if opts.CompactText || h <= theme.HeightCompact {
			radius = theme.RadiusSM
		} else if theme.GlassShellEnabled() {
			radius = theme.RadiusPill
		} else {
			radius = theme.RadiusMD
		}
	}
	gap := theme.Space6
	if opts.CompactText || h <= theme.HeightCompact {
		gap = theme.Space4
	}
	fontSize, lineHeight := theme.FontBody, theme.LineBody
	checkSize := theme.IconInline
	if opts.CompactText || h <= theme.HeightCompact {
		fontSize, lineHeight = theme.FontSmall, theme.LineSmall
		checkSize = theme.IconMicro
	}

	a11yLabel := opts.AccessibilityLabel
	if a11yLabel == "" {
		a11yLabel = opts.Label
	}

	btn := ui.ButtonBase().Style(style.Height(h), style.Padding(0, padX, 0, padX), style.Gap(gap), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Radius(radius), style.Cursor(cursor)).Disabled(isDisabled).DimDisabled(false).
		Label(a11yLabel)
	if opts.ID != "" {
		btn.Key(opts.ID)
	}
	if opts.MinWidth > 0 {
		btn.Style(style.MinWidth(opts.MinWidth))
	}

	if activeProgress {
		renderUpdateProgressSurface(btn, pal, uc, opts, radius, fontSize, lineHeight, checkSize)
	} else {
		renderUpdateIdleSurface(btn, pal, uc, opts, radius, fontSize, lineHeight)
	}

	if opts.ID != "" {
		Probe(btn, opts.ID)
	}
	return btn
}

func renderUpdateIdleSurface(
	btn ui.Element,
	pal theme.Palette,
	uc theme.UpdateActionPalette,
	opts UpdateActionOptions,
	radius float32,
	fontSize, lineHeight float32,
) {
	c := ui.Current()
	_ = radius
	bg := uc.BG
	hoverBG := uc.HoverBG
	pressBG := uc.PressedBG
	fg := uc.FG
	if theme.GlassShellEnabled() {
		bg = bg.Alpha(0.96)
		hoverBG = hoverBG.Alpha(0.96)
		pressBG = pressBG.Alpha(0.96)
		prefs := c.Preferences()
		btn.Style(
			glassControlColorAttrs(pal, prefs, bg, style.Transparent),
			style.Hover(glassControlColorAttrs(pal, prefs, hoverBG, style.Transparent)),
			style.Pressed(glassControlColorAttrs(pal, prefs, pressBG, style.Transparent)),
		)
		glassControlFocus(btn, pal, bg)
	} else {
		btn.Style(
			style.Background(bg),
			style.Hover(style.Background(hoverBG)),
			style.Pressed(style.Background(pressBG)),
		)
	}
	TactileButton(btn, false, false, opts.Disabled)
	if opts.Disabled {
		btn.Style(ui.LiveOpacity(theme.DisabledOpacity))
	}

	glyphSize := theme.StoreUpdateGlyphSize
	discCol := fg.Alpha(0.22)
	btn.Children(func() {
		ui.Row().Key("update-idle-content").Style(style.Gap(theme.Space6), style.Align(style.Center), style.Justify(style.Center), PanelContentSwapTransition()).Children(func() {
			drawUpdateGlyph(glyphSize, discCol, fg, 0)
			ui.Text(opts.Label).
				Style(style.FontSize(fontSize), style.FixedLineHeight(lineHeight), style.FontWeight(style.Weight(
					theme.WeightControl)), style.TextColor(fg), style.SingleLine(true))
		})
	})
}

func renderUpdateProgressSurface(
	btn ui.Element,
	pal theme.Palette,
	uc theme.UpdateActionPalette,
	opts UpdateActionOptions,
	radius float32,
	fontSize, lineHeight, checkSize float32,
) {
	c := ui.Current()
	now := c.Now()
	shown := computeFastUpdateTarget(opts.Progress, opts.StartedAt, now, opts.Done)
	shown = min(max(shown, 0.06), 1)
	if opts.Updating && !opts.Done && !testing.Testing() && shown < 0.99 {
		ScheduleInvalidate(updateFastAnimMs * time.Millisecond)
	}
	pct := int(math.Round(float64(shown * 100)))
	if opts.Done {
		pct = 100
	} else if pct >= 100 {
		pct = 99
	} else if pct < 1 {
		pct = 1
	}

	trackBG := uc.TrackBG
	borderCol := uc.TrackBorder
	textCol := uc.ProgressText
	fillStart := uc.FillStart
	fillEnd := uc.FillEnd
	railFill := uc.RailFill
	railTip := uc.RailTip
	sheen := uc.Sheen
	if opts.Done {
		trackBG = uc.DoneTrackBG
		borderCol = uc.DoneBorder
		textCol = uc.DoneBG
		fillStart = uc.DoneBG.Alpha(0.16)
		fillEnd = uc.DoneBG.Alpha(0.28)
		railFill = uc.DoneBG
	}
	if theme.GlassShellEnabled() && !pal.Dark {
		textCol = pal.GlassTextColor(textCol, fillEnd.Over(trackBG))
	}
	btn.Style(style.BorderWidth(1), style.BorderColor(borderCol), style.Overflow(style.Clip))
	if opts.Done {
		btn.Role(ui.RoleStatus)
	} else {
		btn.Role(ui.RoleProgress)
	}

	reduceMotion := c.Preferences().ReduceMotion
	isDone := opts.Done
	railH := theme.StoreUpdateRailHeight
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		rad := min(radius, r.H*0.5)
		p.Clip(r, rad, func() {
			p.Fill(r, trackBG, 0)
			fillW := r.W * shown
			if fillW > 0 {
				fillRect := ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}
				p.FillGradient(fillRect, ui.LinearGradient{
					Angle: 90,
					From:  fillStart,
					To:    fillEnd,
				}, 0)

				if !isDone && !reduceMotion && !testing.Testing() {
					raw := float32(p.Now().UnixMilli()%updateSheenCycleMs) / float32(updateSheenCycleMs)
					u := 1 - float32(math.Pow(float64(1-raw), 2.2))
					bandW := max(r.W*0.46, 26)
					half := bandW * 0.5
					center := r.X - half + (fillW+bandW)*u
					p.Clip(fillRect, 0, func() {
						p.FillGradient(ui.Rect{X: center - half, Y: r.Y, W: half, H: r.H}, ui.LinearGradient{
							Angle: 90,
							From:  sheen.Alpha(0),
							To:    sheen,
						}, 0)
						p.FillGradient(ui.Rect{X: center, Y: r.Y, W: half, H: r.H}, ui.LinearGradient{
							Angle: 90,
							From:  sheen,
							To:    sheen.Alpha(0),
						}, 0)
					})
					p.AnimationFrameRate(60)
				}

				railRect := ui.Rect{X: r.X, Y: r.Y + r.H - railH, W: fillW, H: railH}
				p.Fill(railRect, railFill, 0)
				if !isDone && fillW > 6 {
					tipW := min(fillW, float32(12))
					p.FillGradient(ui.Rect{X: r.X + fillW - tipW, Y: railRect.Y, W: tipW, H: railH}, ui.LinearGradient{
						Angle: 90,
						From:  railTip.Alpha(0),
						To:    railTip,
					}, 0)
				}
			}
		})
	})

	btn.Children(func() {
		ui.Row().Key("update-prog-content").Style(style.Gap(theme.Space4), style.Align(style.Center), style.Justify(style.Center), PanelContentSwapTransition()).Children(func() {
			if opts.Done {
				icons.Draw(icons.Check, checkSize, pal.MinimalIconColors(textCol))
				if opts.DoneLabel != "" {
					// TODO(mygo 1.0): .TextColor(textCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(opts.DoneLabel).
						Style(style.FontSize(fontSize), style.FixedLineHeight(lineHeight), style.FontWeight(style.Weight(
							theme.WeightControl)), style.TextColor(textCol), style.SingleLine(true))
				}
				return
			}
			if opts.BusyLabel != "" {
				// TODO(mygo 1.0): .TextColor(textCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(opts.BusyLabel).
					Style(style.FontSize(fontSize), style.FixedLineHeight(lineHeight), style.FontWeight(style.Weight(
						theme.WeightControl)), style.TextColor(textCol), style.SingleLine(true))
			}
			// TODO(mygo 1.0): .TextColor(textCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d%%", pct).Style(style.Font("monospace"), style.FontSize(fontSize), style.FixedLineHeight(lineHeight), style.FontWeight(style.Weight(

				theme.WeightControl)), style.TextColor(textCol), style.SingleLine(true))
		})
	})
}

func computeFastUpdateTarget(realProgress float32, startedAt, now time.Time, done bool) float32 {
	if done {
		return 1
	}
	if realProgress < 0 {
		realProgress = 0
	} else if realProgress > 0.98 {
		realProgress = 0.98
	}
	if testing.Testing() {
		if realProgress < 0.14 {
			return 0.14
		}
		return realProgress
	}
	elapsed := float64(0)
	if !startedAt.IsZero() {
		elapsed = now.Sub(startedAt).Seconds()
		if elapsed < 0 {
			elapsed = 0
		}
	}
	// Fast-start optimistic curve: launches immediately at 14%, surges smoothly
	// through the connection handshake, and asymptotes at 82% so real download
	// progress always takes the lead once bytes stream in.
	optimistic := float32(0.14 + 0.68*(1-math.Exp(-elapsed/updateOptimisticTauS)))
	if realProgress > optimistic {
		return realProgress
	}
	return optimistic
}

func drawUpdateGlyph(size float32, discCol, arrowCol style.Color, lift float32) {
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		s := min(r.W, r.H)
		cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
		var disc ui.Path
		disc.Circle(cx, cy, s*0.5)
		p.FillPath(&disc, discCol)

		// Crisp optical upward arrow inside the frosted disc.
		k := s / 14.0
		dy := lift * k
		stroke := 1.55 * k
		var stem ui.Path
		stem.MoveTo(cx, cy+3.1*k-dy).LineTo(cx, cy-2.4*k-dy).Cap(ui.RoundCap)
		p.StrokePath(&stem, stroke, arrowCol)

		var head ui.Path
		head.MoveTo(cx-2.75*k, cy-0.15*k-dy).
			LineTo(cx, cy-2.9*k-dy).
			LineTo(cx+2.75*k, cy-0.15*k-dy).
			Cap(ui.RoundCap).Join(ui.RoundJoin)
		p.StrokePath(&head, stroke, arrowCol)
	})
}
