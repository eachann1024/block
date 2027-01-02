package ui

import (
	"math"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// IconButtonVariant picks one of the thinkly-fast icon button families (ui/icon_button.rs).
type IconButtonVariant uint8

const (
	// IconChrome is a standalone titlebar/panel/footer button: 26 box, 18 glyph.
	IconChrome IconButtonVariant = iota
	// IconPlain is an inline/compact button: 24 box, 14 glyph, radius 6.
	IconPlain
	// IconBordered is a sidebar-header style button: 32 box, transparent at rest, hover fill, 18 glyph.
	IconBordered
)

// IconActiveStyle picks how an Active icon button reads (thinkly-fast titlebar toggles).
type IconActiveStyle uint8

const (
	// ActiveOutlined: selected fill + accent ring, glyph in text color.
	ActiveOutlined IconActiveStyle = iota
	// ActiveAccent: selected fill + accent ring, glyph in accent (AI panel, page more menu).
	ActiveAccent
	// ActiveAccentFlat: selected fill only, glyph in accent (feedback dialog).
	ActiveAccentFlat
)

type IconButtonOptions struct {
	CustomIcon func(*ui.Context, float32, theme.IconColors)

	ID           string
	Label        string
	Tooltip      string
	Shortcut     string
	TooltipPill  bool
	TooltipAbove bool
	TooltipSpec  *TooltipSpec
	Variant      IconButtonVariant
	Size         float32 // Outer square size override (default from Variant)
	IconSize     float32 // Inner glyph size override (default from Variant)
	Radius       float32 // Corner radius override (default from Variant)
	Active       bool
	// ActiveStyle refines how Active is drawn.
	ActiveStyle IconActiveStyle
	// AlwaysDuo renders Scheme A two-tone semantic fills & accents at rest too.
	AlwaysDuo   bool
	ChromeHover bool
	CardBorder  bool
	RestColor   ui.Color // optional resting icon color override (defaults to TextSecondary)
	Disabled    bool
	Loading     bool
	Danger      bool
	// ForceHover draws the hover state (and plays the glyph's hover animation)
	// without the pointer, e.g. for an intro when a control first appears.
	ForceHover bool
	// IconTurn rotates the glyph clockwise, in degrees. AnimateIconTurn eases
	// between angles so a disclosure chevron does not swap icons.
	IconTurn        float32
	AnimateIconTurn bool
}

func (o IconButtonOptions) metrics() (box, glyph, radius float32) {
	switch o.Variant {
	case IconPlain:
		box, glyph, radius = theme.IconButtonBox, theme.IconButtonGlyph, theme.RadiusSM
	case IconBordered:
		box, glyph, radius = theme.HeightControl, theme.IconRow, theme.RadiusMD
	default:
		box, glyph, radius = theme.ChromeBoxSize, theme.IconChrome, theme.RadiusMD
	}
	if o.Size > 0 {
		box = o.Size
	}
	if o.IconSize > 0 {
		glyph = o.IconSize
	}
	if o.Radius > 0 {
		radius = o.Radius
	}
	return
}

// IconButton renders an Ocean Paper icon button with Scheme A Duo hover/active states.
func IconButton(c *ui.Context, glyph icons.Icon, opts IconButtonOptions) ui.Element {
	pal := theme.Ocean()
	boxSize, glyphSize, radius := opts.metrics()
	if opts.ID != "" {
		c.Key(opts.ID)
	}
	isDisabled := opts.Disabled || opts.Loading
	cursor := ui.CursorPointer
	if isDisabled {
		cursor = ui.CursorDefault
	}
	btn := ui.ButtonBase(c).Size(boxSize, boxSize).Shrink(0).Center().
		Radius(radius).Cursor(cursor).Disabled(isDisabled).DimDisabled(false)
	a11yLabel := opts.Label
	if a11yLabel == "" {
		a11yLabel = opts.Tooltip
	}
	if a11yLabel == "" {
		a11yLabel = opts.ID
	}
	if a11yLabel != "" {
		btn.Label(a11yLabel)
	}
	if opts.TooltipSpec != nil {
		RichTooltip(c, btn, *opts.TooltipSpec)
	} else if opts.Tooltip != "" || opts.Shortcut != "" {
		placement := TooltipBelow
		if opts.TooltipAbove {
			placement = TooltipAbove
		}
		RichTooltip(c, btn, TooltipSpec{
			Pill:      opts.TooltipPill,
			Placement: placement,
			Rows: []TooltipRow{{
				Trigger:  opts.Tooltip,
				Shortcut: opts.Shortcut,
			}},
		})
	}
	hovered := (btn.Hovered() || opts.ForceHover) && !isDisabled
	pressed := btn.Pressed() && !isDisabled
	iconTurn := opts.IconTurn
	if opts.AnimateIconTurn {
		iconTurn = btn.AnimateTo("icon-turn", opts.IconTurn, TreeChevronAnim)
	}

	bgCol := ui.Transparent
	bdCol := ui.Transparent
	hasBorder := false
	switch {
	case opts.Danger && pressed:
		bgCol = pal.Danger.Alpha(0.22)
	case opts.Danger && hovered:
		bgCol = pal.DangerSurface
	case opts.Active:
		bgCol = pal.Selected
	case pressed:
		if opts.ChromeHover {
			bgCol = pal.ShellChrome().Hover
		} else {
			bgCol = pal.Selected
		}
	case hovered:
		if opts.ChromeHover {
			bgCol = pal.ShellChrome().Hover
		} else {
			bgCol = pal.Hover
		}
	}
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bgCol = glassGhostBackground(g, hovered, pressed, opts.Active)
		if opts.Danger && (hovered || pressed || opts.Active) {
			bgCol = glassToneBackground(pal.Danger, hovered, pressed)
		}
		if opts.CardBorder {
			bgCol = glassControlBackground(g, hovered, pressed, opts.Active)
			bdCol = g.ControlBorder
		}
		if opts.Active && opts.ActiveStyle != ActiveAccentFlat {
			bdCol = g.ListSelectedBorder
		}
		applyGlassControlColors(btn, pal, c.Preferences(), bgCol, bdCol)
		glassControlFocus(btn, pal, bgCol)
	} else {
		AnimateSurfaceColors(btn, bgCol, bdCol, hasBorder)
	}
	TactileButton(btn, hovered, pressed, isDisabled)
	if opts.Disabled && !opts.Loading {
		btn.Opacity(theme.DisabledOpacity)
	}

	btn.Children(func() {
		if opts.Loading {
			sp := ui.Spinner(c).FontSize(glyphSize).TextColor(pal.Accent)
			if a11yLabel != "" {
				sp.Label(a11yLabel)
			}
			return
		}
		var ic theme.IconColors
		lit := hovered || pressed || opts.Active
		switch {
		case opts.Danger && (hovered || pressed || opts.Active):
			ic = pal.TintedIconColors(pal.Danger)
			lit = false
		case opts.Active:
			ic = pal.LitDuoIconColors(pal.Accent)
		case hovered || pressed:
			ic = pal.DuoIconColors(pal.Text)
		case opts.AlwaysDuo:
			ic = pal.DuoIconColors(pal.TextSecondary)
		case opts.Variant == IconBordered:
			ic = pal.DuoIconColors(pal.Text)
		case opts.RestColor.A > 0:
			ic = pal.DuoIconColors(opts.RestColor)
		default:
			ic = pal.DuoIconColors(pal.TextSecondary)
		}
		if opts.CustomIcon != nil {
			opts.CustomIcon(c, glyphSize, ic)
			return
		}
		glyphEl := icons.DrawAnimated(c, glyph, glyphSize, ic, lit)
		if iconTurn != 0 {
			glyphEl.Rotate(iconTurn)
		}
	})
	if opts.ID != "" {
		Probe(btn, opts.ID)
	}
	TrackClick(btn, opts.ID, isDisabled)
	return btn
}

type ActionButtonStyle uint8

const (
	ButtonSecondary ActionButtonStyle = iota
	ButtonPrimary
	ButtonAccentOutline
	ButtonAccentSoft
	ButtonGhost
	ButtonDanger
	ButtonSuccess
	ButtonLink
	ButtonModalCancel
	ButtonModalDanger
)

// ActionButtonOptions configures optional sizing and layout overrides for ActionButtonWithOptions.
type ActionButtonOptions struct {
	TabularLabelWidth  float32 // fixed, right-aligned numeric label beside a stationary leading icon
	ID                 string
	Label              string
	AccessibilityLabel string
	Leading            *icons.Icon
	LeadingCustom      func(size float32, colors theme.IconColors, active bool)
	LeadingDot         bool
	AlwaysDuo          bool
	Style              ActionButtonStyle
	Disabled           bool
	Loading            bool
	Height             float32
	Width              float32
	MinWidth           float32
	PaddingX           float32
	Radius             float32
	Pill               bool
	Grow               float32
	Shrink             *float32
	Truncate           bool
	InCapsule          bool // Glass toolbar owns the surface. Keep only interaction feedback.
	SecondaryShellBG   bool
	RegularWeight      bool
	CompactText        bool
	// ChromeHover tints a ButtonGhost with the titlebar's own hover colour, for
	// buttons that sit on the window chrome instead of a panel.
	ChromeHover bool
}

// ActionButton renders a clean Ocean Paper text (+ optional leading icon) button.
func ActionButton(c *ui.Context, id, label string, leading *icons.Icon, style ActionButtonStyle, disabled bool) ui.Element {
	return ActionButtonWithOptions(c, ActionButtonOptions{
		ID:       id,
		Label:    label,
		Leading:  leading,
		Style:    style,
		Disabled: disabled,
	})
}

// ActionButtonWithOptions renders an ActionButton with optional sizing/layout overrides.
func ActionButtonWithOptions(c *ui.Context, opts ActionButtonOptions) ui.Element {
	pal := theme.Ocean()
	if opts.ID != "" {
		c.Key(opts.ID)
	}
	isDisabled := opts.Disabled || opts.Loading
	cursor := ui.CursorPointer
	if isDisabled {
		cursor = ui.CursorDefault
	}
	inSec := inSettingsSection()
	inDlg := inModal()
	inFooter := inModalFooter()
	glassMode := theme.GlassShellEnabled()
	pillShape := opts.Pill || inFooter ||
		(inDlg && opts.Radius <= 0 && opts.Grow == 0 && !opts.CompactText &&
			opts.Style != ButtonLink && (opts.Height <= 0 || opts.Height >= theme.HeightCompact))
	pillStyle := pillShape ||
		(glassMode && opts.Radius <= 0 && !opts.CompactText && opts.Style != ButtonLink && opts.Style != ButtonGhost)

	h := opts.Height
	if h <= 0 {
		switch {
		case pillStyle:
			h = theme.ModalButtonHeight
		case inSec:
			h = theme.HeightChrome
		default:
			h = theme.HeightControl
		}
	}
	if opts.Style == ButtonLink {
		h = max(h, theme.HeightCompact)
	}
	padX := opts.PaddingX
	if padX <= 0 && opts.Width <= 0 {
		switch {
		case pillStyle:
			padX = theme.ModalButtonPadX
		case inSec:
			padX = theme.Space10
		default:
			padX = theme.Space12
		}
	}
	radius := opts.Radius
	if radius <= 0 {
		switch {
		case pillShape:
			radius = theme.RadiusPill
		case inSec || h <= theme.HeightCompact:
			radius = theme.RadiusSM
		default:
			radius = theme.RadiusMD
		}
	}
	a11yLabel := opts.AccessibilityLabel
	if a11yLabel == "" {
		a11yLabel = opts.Label
	}
	gap := theme.Space6
	if opts.CompactText || inSec {
		gap = theme.Space4
	}
	btn := ui.ButtonBase(c).Gap(gap).AlignItems(ui.Center).Justify(ui.Center).
		Radius(radius).Cursor(cursor).Disabled(isDisabled).DimDisabled(false).Label(a11yLabel)
	wrapFooter := inFooter && opts.Width <= 0 && opts.Height <= 0 && !opts.Truncate
	if wrapFooter {
		btn.MinHeight(h).MaxWidthPercent(100)
		if w, _ := c.Size(); w < 280 {
			padX = min(padX, theme.Space6)
		}
	} else {
		btn.Height(h)
	}
	if opts.Width > 0 {
		btn.Width(opts.Width)
	} else if padX > 0 {
		btn.PaddingX(padX)
	}
	if opts.MinWidth > 0 {
		btn.MinWidth(opts.MinWidth)
	}
	if opts.Grow > 0 {
		btn.Grow(opts.Grow)
	}
	if opts.Shrink != nil {
		btn.Shrink(*opts.Shrink)
	}
	if opts.Truncate {
		btn.MaxWidthPercent(100).MinWidth(0)
	}
	hovered := btn.Hovered() && !isDisabled
	pressed := btn.Pressed() && !isDisabled

	var fg, bg, bd ui.Color
	hasBorder := false
	switch opts.Style {
	case ButtonPrimary:
		fg, bg = pal.InkPrimaryColors(hovered, pressed)
	case ButtonAccentOutline, ButtonAccentSoft:
		fg, bg, bd = accentOutlineColors(pal, opts.Style == ButtonAccentSoft, opts.Loading, hovered, pressed)
	case ButtonDanger:
		if inFooter {
			fg, bg = pal.ModalDangerColors(hovered, pressed)
		} else {
			fg, bg, bd = pal.DangerButtonColors(hovered, pressed)
		}
	case ButtonModalCancel:
		fg, bg = pal.ModalCancelColors(hovered, pressed)
	case ButtonModalDanger:
		fg, bg = pal.ModalDangerColors(hovered, pressed)
	case ButtonSuccess:
		fg = pal.Success
		bg = pal.SuccessSurface
		if pressed {
			bg = pal.SuccessSurface.Mix(pal.Success, 0.14)
		} else if hovered {
			bg = pal.SuccessSurface.Mix(pal.Success, 0.08)
		}
	case ButtonLink:
		fg = pal.Accent
		if pressed {
			fg = pal.AccentPressed
		} else if hovered {
			fg = pal.AccentHover
		}
		btn.FocusRing(true).FocusRingColor(pal.Accent)
	case ButtonGhost:
		fg = pal.TextSecondary
		if pressed {
			fg = pal.Text
			bg = pal.Selected
		} else if hovered {
			fg = pal.Text
			bg = pal.Hover
		}
		if opts.ChromeHover && (hovered || pressed) {
			bg = pal.ShellChrome().Hover
		}
	default:
		fg, bg, bd = pal.SecondaryButtonColors(opts.SecondaryShellBG, hovered, pressed)
	}
	if glassMode && opts.InCapsule {
		switch opts.Style {
		case ButtonPrimary, ButtonAccentOutline:
			fg = pal.Text
		case ButtonDanger:
			fg = pal.Danger
		}
		bg = glassGhostBackground(pal.Glass(false), hovered, pressed, false)
		fg = pal.GlassTextColor(fg, bg)
		AnimateSurfaceColors(btn, bg, ui.Transparent, false)
		glassControlFocus(btn, pal, bg)
	} else if glassMode {
		g := pal.Glass(false)
		switch opts.Style {
		case ButtonPrimary, ButtonModalDanger:
			bg = bg.Alpha(0.96)
		case ButtonAccentOutline:
			// Retain the outline's quieter, visibly distinct emphasis.
			// The soft accent family instead carries its intent in the fill.
			if !opts.Loading {
				bd = pal.Accent.Alpha(0.55)
				switch {
				case pressed:
					bg = pal.Accent.Alpha(0.18)
				case hovered:
					bg = pal.Accent.Alpha(0.10)
				default:
					bg = ui.Transparent
				}
			}
		case ButtonDanger:
			if inFooter {
				bg = bg.Alpha(0.96)
			} else {
				bg = glassToneBackground(pal.Danger, hovered, pressed)
			}
		case ButtonSuccess:
			bg = glassToneBackground(pal.Success, hovered, pressed)
		case ButtonGhost:
			bg = glassGhostBackground(g, hovered, pressed, false)
		case ButtonSecondary, ButtonModalCancel:
			bg = glassControlBackground(g, hovered, pressed, false)
			bd = g.ControlBorder
		}
		fg = pal.GlassTextColor(fg, bg)
		applyGlassControlColors(btn, pal, c.Preferences(), bg, bd)
		glassControlFocus(btn, pal, bg)
	} else {
		AnimateSurfaceColors(btn, bg, bd, hasBorder)
	}
	TactileButton(btn, hovered, pressed, isDisabled)
	if opts.Disabled && !opts.Loading {
		btn.Opacity(theme.DisabledOpacity)
	} else if opts.Loading {
		btn.Opacity(0.92)
	}

	weight := theme.WeightControl
	if opts.RegularWeight {
		weight = theme.WeightRegular
	}
	fontSize, lineHeight := theme.FontBody, theme.LineBody
	spinnerSize := theme.IconInline
	if opts.CompactText || inSec || h <= theme.HeightChrome {
		fontSize, lineHeight = theme.FontSmall, theme.LineSmall
		spinnerSize = theme.IconMicro
	}
	btn.Children(func() {
		if opts.Loading {
			spCol := fg
			if opts.Style == ButtonSecondary || opts.Style == ButtonGhost || opts.Style == ButtonAccentOutline || opts.Style == ButtonAccentSoft || opts.Style == ButtonModalCancel {
				spCol = pal.Accent
			}
			sp := ui.Spinner(c.Key("btn-spinner")).FontSize(spinnerSize).TextColor(spCol)
			if a11yLabel != "" {
				sp.Label(a11yLabel)
			}
		} else if opts.LeadingDot {
			ui.Box(c.Key("btn-dot")).Size(theme.StoreStatusDotSize, theme.StoreStatusDotSize).
				Radius(theme.RadiusPill).Background(fg).Shrink(0)
		} else if opts.Leading != nil || opts.LeadingCustom != nil {
			var ic theme.IconColors
			switch opts.Style {
			case ButtonPrimary, ButtonModalDanger:
				ic = pal.MonoIconColors(fg)
			case ButtonDanger:
				if inFooter {
					ic = pal.MonoIconColors(fg)
				} else {
					ic = pal.TintedIconColors(pal.Danger)
				}
			case ButtonSuccess:
				ic = pal.TintedIconColors(pal.Success)
			default:
				ic = pal.DuoIconColors(fg)
			}
			if glassMode && opts.InCapsule && (opts.Style == ButtonPrimary || opts.Style == ButtonAccentOutline) {
				ic = pal.TintedIconColors(pal.Accent)
			}
			if opts.Leading != nil {
				icons.DrawAnimated(c.Key("btn-leading"), *opts.Leading, theme.IconAction, ic, hovered || pressed)
			} else {
				opts.LeadingCustom(theme.IconAction, ic, hovered || pressed)
			}
		}
		txt := ui.Text(c.Key("btn-label"), opts.Label).FontSize(fontSize).FixedLineHeight(lineHeight).FontWeight(weight).TextColor(fg)
		if wrapFooter {
			txt.MinWidth(0).Shrink(1).TextAlign(ui.Center)
		} else {
			txt.SingleLine()
			centerIconText(txt, opts.Label, fontSize, weight, "")
		}
		if opts.TabularLabelWidth > 0 {
			ApplyUIFontFeatures(txt.Width(opts.TabularLabelWidth).TextAlign(ui.End).Shrink(0), "tnum")
		}
		if opts.Truncate {
			txt.MinWidth(0).Shrink(1).Ellipsis("…")
		}
	})
	if opts.ID != "" {
		Probe(btn, opts.ID)
	}
	TrackClick(btn, opts.ID, isDisabled)
	return btn
}

func accentOutlineColors(pal theme.Palette, soft, loading, hovered, pressed bool) (fg, bg, bd ui.Color) {
	if loading {
		return pal.TextSecondary, pal.Hover, ui.Transparent
	}
	if pressed {
		return pal.Accent, pal.Accent.Alpha(0.22), ui.Transparent
	}
	if hovered {
		return pal.Accent, pal.Accent.Alpha(0.16), ui.Transparent
	}
	return pal.Accent, pal.Accent.Alpha(0.11), ui.Transparent
}

type SegmentOption struct {
	ID       string
	Label    string
	Badge    string
	Disabled bool
	DotColor *ui.Color
	Leading  func(c *ui.Context, fg ui.Color)
	Spinning bool
	Tooltip  string
}

// SegmentedControlOptions configures optional layout overrides for SegmentedControlWithOptions.
type SegmentedControlOptions struct {
	AccessibilityLabel string
	FillWidth          bool
	TrackHeight        float32
	// InCapsule uses a transparent toolbar track with a pill in glass
	// and the same active style as adjacent icon buttons in solid.
	InCapsule bool
	// Bare shows just the selected pill on a menu surface.
	Bare bool
}

// SegmentedControl renders an Ocean Paper segmented radio track.
func SegmentedControl(c *ui.Context, id string, active *int, options []SegmentOption) bool {
	return SegmentedControlWithOptions(c, id, active, options, SegmentedControlOptions{})
}

// SegmentedControlWithOptions renders a SegmentedControl with optional layout overrides.
func SegmentedControlWithOptions(c *ui.Context, id string, active *int, options []SegmentOption, opts SegmentedControlOptions) bool {
	if len(options) == 0 {
		return false
	}
	pal := theme.Ocean()
	prev := *active
	if id != "" {
		c.Key(id)
	}
	glassMode := theme.GlassShellEnabled()
	solidToolbar := opts.InCapsule && !glassMode
	trackH := opts.TrackHeight
	if trackH <= 0 {
		if solidToolbar {
			trackH = theme.HeightChrome
		} else if opts.InCapsule {
			trackH = theme.GlassCapsuleBtnSize
		} else {
			trackH = theme.SegmentedControlHeight
		}
	}
	trackPad := theme.Space2
	trackBG := pal.SegmentedTrackBG()
	if opts.InCapsule || opts.Bare {
		trackPad = 0
		trackBG = ui.Transparent
	}
	segH := trackH - 2*trackPad
	labelSize, labelLine := theme.FontBody, theme.LineBody
	compact := opts.InCapsule || opts.Bare || trackH < theme.SegmentedControlHeight
	// Match the Vellum title bar typography without changing the picker hit areas.
	if compact || theme.VellumEnabled() {
		labelSize, labelLine = theme.FontSmall, theme.LineSmall
	}
	radius := theme.RadiusPill
	if solidToolbar {
		radius = theme.RadiusMD
	}
	seg := ui.SegmentedBase(c, active, len(options))
	track := seg.Track.Height(trackH).Padding(trackPad).AlignItems(ui.Center).Radius(radius).Background(trackBG)
	if opts.AccessibilityLabel != "" {
		track.Label(opts.AccessibilityLabel)
	}
	if !opts.InCapsule && theme.GlassUsesOpaqueSurface(c.Preferences()) {
		track.Border(theme.GlassAccessibleBorderWidth, pal.GlassOutlineOn(trackBG))
		segH -= 2 * theme.GlassAccessibleBorderWidth
	}
	if opts.FillWidth {
		track.FillWidth()
	}
	if id != "" {
		Probe(track, id)
	}
	track.Children(func() {
		for i, opt := range options {
			segLabel := opt.Label
			if opt.Badge != "" {
				segLabel = opt.Label + " " + opt.Badge
			}
			item := seg.Segment(i).Height(segH).Center().Radius(radius).
				Disabled(opt.Disabled).Label(segLabel)
			if opts.FillWidth {
				item.Grow(1).Basis(0).MinWidth(0)
			} else if compact {
				item.PaddingX(theme.Space10)
			} else {
				item.MinWidth(2 * theme.HeightCompact).PaddingX(theme.Space12)
			}
			disabled := item.IsDisabled() || opt.Disabled
			if disabled {
				item.Cursor(ui.CursorDefault).Opacity(theme.DisabledOpacity)
			} else {
				item.Cursor(ui.CursorPointer)
			}
			isAct := i == *active
			col, weight := segmentSurface(item, isAct, solidToolbar, opts.Bare)
			if opt.ID != "" {
				Probe(item, opt.ID)
			}
			if opt.Tooltip != "" {
				WrappedTooltip(c, item, opt.Tooltip)
			}
			item.Children(func() {
				ui.Row(c.Key("seg-content")).Gap(theme.Space6).AlignItems(ui.Center).MinWidth(0).Children(func() {
					if opt.Spinning {
						ui.Spinner(c.Key("seg-spinner")).FontSize(theme.FontMeta).TextColor(pal.Accent).Label(opt.Label)
					} else if opt.Leading != nil {
						opt.Leading(c, col)
					} else if opt.DotColor != nil {
						ui.Box(c.Key("seg-dot")).Size(theme.StoreStatusDotSize, theme.StoreStatusDotSize).
							Radius(theme.RadiusPill).Background(*opt.DotColor).Shrink(0)
					}
					ControlText(c.Key("seg-label"), opt.Label, labelSize, labelLine, weight).TextColor(col).SingleLine().Ellipsis("…")
					if opt.Badge != "" {
						CountTag(c.Key("seg-badge"), opt.Badge, isAct)
					}
				})
			})
		}
	})
	return *active != prev
}

// SegmentSurface styles a segment on either a fixed or wrapping radio
// track and returns the foreground and weight for its content.
func SegmentSurface(item ui.Element, isAct bool) (ui.Color, int) {
	return segmentSurface(item, isAct, false, false)
}

func segmentSurface(item ui.Element, isAct, solidToolbar, bare bool) (ui.Color, int) {
	pal := theme.Ocean()
	disabled := item.IsDisabled()
	hovered := item.Hovered() && !disabled
	pressed := item.Pressed() && !disabled
	bg := ui.Transparent
	weight := theme.WeightControl
	switch {
	case isAct:
		bg = pal.SegmentedActiveBG()
		if solidToolbar || bare {
			bg = pal.Selected
		}
		weight = theme.WeightTitle
	case pressed:
		bg = pal.Selected
	case hovered:
		bg = pal.Hover
	}
	AnimateSurfaceColors(item, bg, ui.Transparent, false)
	glassControlFocus(item, pal, bg)
	TactileCard(item, hovered, pressed, isAct, disabled)
	if isAct && solidToolbar {
		return pal.Accent, weight
	}
	if isAct || hovered || pressed {
		return pal.Text, weight
	}
	return pal.TextSecondary, weight
}

// TogglePill renders the global Block Pluck Switch at compact size.
// Kept as a compatibility wrapper so all existing callers automatically use
// the unified SwitchWithOptions implementation.
func TogglePill(c *ui.Context, id, label string, value *bool, disabled bool) bool {
	return SwitchWithOptions(c, SwitchOptions{
		ID:       id,
		Label:    label,
		Value:    value,
		Size:     SwitchCompact,
		Disabled: disabled,
	})
}

// MenuRowSwitchSpec configures an inline trailing toggle switch inside a MenuRow.
type MenuRowSwitchSpec struct {
	ID       string
	ProbeID  string
	Label    string
	Checked  bool
	Tooltip  string
	Disabled bool
	OnToggle func(bool)
}

// MenuItemSpec describes a row in an Ocean Paper floating menu.
type MenuItemSpec struct {
	ID            string
	Label         string
	LabelMarks    [][2]int // search-match ranges of Label to highlight
	Shortcut      string
	Hint          string
	HintFlex      bool // Hint takes the room Label leaves and truncates in its middle
	Icon          *icons.Icon
	CustomIcon    func(c *ui.Context, size float32, colors theme.IconColors)
	Checked       bool
	Switch        *MenuRowSwitchSpec
	Danger        bool
	Separator     bool
	Disabled      bool
	HasSubmenu    bool
	SuppressHover bool
	HoverScope    string
	Indent        float32 // extra leading inset before the icon, for tree-shaped lists
	OnClick       func()
}

// MenuDivider is the Liquid Glass hairline between menu groups: inset to the
// row content and melting into the glass at both ends instead of cutting the
// surface edge to edge.
func MenuDivider(c *ui.Context, line ui.Color, marginY float32) ui.Element {
	clear := line
	clear.A = 0
	return ui.Box(c).FillWidth().Height(1).Shrink(0).
		Margin(marginY, MenuPx(theme.MenuSeparatorInset)).
		LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: clear, At: 0}, {Color: line, At: theme.MenuSeparatorFade},
			{Color: line, At: 1 - theme.MenuSeparatorFade}, {Color: clear, At: 1},
		}})
}

func menuCheckColors(surface ui.Color) theme.IconColors {
	pal := theme.Ocean()
	fg := pal.Accent
	if theme.GlassShellEnabled() {
		fg = pal.GlassTextColor(fg, surface)
	}
	return pal.MinimalIconColors(fg)
}

// MenuCheck draws the trailing mark only. The enclosing option owns input.
func MenuCheck(c *ui.Context, surface ui.Color) {
	icons.Draw(c, icons.Check, MenuPx(theme.IconMenuCheck), menuCheckColors(surface))
}

// AnimatedMenuCheck follows the highlight of an animated menu row.
func AnimatedMenuCheck(c *ui.Context, surface ui.Color, active bool) {
	icons.DrawAnimated(c, icons.Check, MenuPx(theme.IconMenuCheck), menuCheckColors(surface), active)
}

// MenuRow renders one dropdown/context-menu row (thinkly-fast ui/dropdown.rs):
// 28px tall, radius 8, 18px leading icon, neutral hover, solid red danger hover,
// tinted checked row with a 16px text-coloured check.
func MenuRow(c *ui.Context, item MenuItemSpec, highlighted bool) ui.Element {
	pal := theme.Ocean()
	if item.Separator {
		return MenuDivider(c, pal.MenuSeparator, MenuPx(theme.MenuSeparatorMarginY))
	}
	if item.ID != "" {
		c.Key(item.ID)
	}
	cursor := ui.CursorPointer
	if item.Disabled {
		cursor = ui.CursorDefault
	}
	glassMode := theme.GlassShellEnabled()
	hoverPill := ui.Transparent
	menuItemH := menuItemHeight()
	menuItemRad := MenuPx(theme.RadiusSM)
	if glassMode {
		menuItemRad = MenuPx(theme.RadiusListG)
	}
	if item.Switch != nil {
		return renderMenuRowWithSwitch(c, pal, item, highlighted, cursor, glassMode, menuItemH, menuItemRad)
	}
	row := ui.ButtonBase(c).FillWidth().Height(menuItemH).
		Padding(0, MenuPx(theme.Space10), 0, MenuPx(theme.Space10+item.Indent)).Gap(MenuPx(theme.Space8)).
		AlignItems(ui.Center).Justify(ui.Start).
		Radius(menuItemRad).Cursor(cursor).Disabled(item.Disabled).DimDisabled(false).Label(item.Label)
	RevealOnHighlight(row, highlighted && !item.Disabled)
	rawHover := row.Hovered() && !item.SuppressHover
	hovered := (rawHover || highlighted) && !item.Disabled
	pressed := row.Pressed() && !item.Disabled
	active := hovered || pressed
	fg, iconLine := pal.Text, pal.MenuIcon
	bg := ui.Transparent
	switch {
	case item.Danger && active:
		bg = pal.MenuDangerHoverBG
		fg, iconLine = pal.MenuDangerHoverFG, pal.MenuDangerHoverFG
	case item.Danger:
		fg, iconLine = pal.MenuDangerFG, pal.MenuDangerFG
	case pressed:
		bg = pal.Selected
	case hovered:
		bg = pal.MenuHover
	}
	muted := pal.MenuMuted
	if glassMode {
		g := pal.Glass(false)
		bg = glassGhostBackground(g, hovered, pressed, item.Checked)
		if item.Danger && active {
			bg = glassToneBackground(pal.Danger, hovered, pressed)
			fg, iconLine = pal.MenuDangerFG, pal.MenuDangerFG
		}
		fg = pal.GlassTextColor(fg, bg)
		muted = pal.TextSecondary
		// A plain hover paints a pill that slides between rows instead of the row's own fill.
		if hovered && !pressed && !item.Checked && !item.Danger && !theme.GlassUsesOpaqueSurface(c.Preferences()) {
			hoverPill, bg = bg, ui.Transparent
		}
		applyGlassControlColors(row, pal, c.Preferences(), bg, ui.Transparent)
		glassControlFocus(row, pal, bg)
	} else {
		AnimateSurfaceColors(row, bg, ui.Transparent, false)
		if active && !item.Danger && theme.VellumEnabled() {
			NavigationMark(row, pal.Accent, MenuScale())
		}
	}
	if item.Danger && active {
		muted = fg
	}
	if item.Disabled {
		row.Opacity(theme.DisabledOpacity)
	}
	dangerMark := ui.Transparent
	if item.Danger && active && !glassMode {
		dangerMark = fg
	}
	row.Children(func() {
		if item.Icon != nil || item.CustomIcon != nil {
			var ic theme.IconColors
			lit := active || item.Checked
			switch {
			case item.Danger:
				ic = pal.TintedIconColors(iconLine)
				lit = false
			default:
				ic = pal.DuoIconColors(iconLine)
			}
			if item.Icon != nil {
				icons.DrawAnimated(c.Key("menu-icon"), *item.Icon, MenuPx(theme.IconRow), ic, lit)
			} else {
				if lit && ic.Lit {
					ic = pal.LitDuoIconColors(iconLine)
				}
				item.CustomIcon(c, MenuPx(theme.IconRow), ic)
			}
		}
		label := HighlightedFadeText(c.Key("menu-label"), item.Label, item.LabelMarks, MenuPx(theme.FontBody), 0, fg, pal.SearchHighlight).
			FixedLineHeight(MenuPx(theme.LineBody)).MinWidth(0)
		ApplyOpticalTextCenter(label, item.Label, MenuPx(theme.FontBody))
		if item.Hint == "" || !item.HintFlex {
			label.Grow(1).MinWidth(0)
		}
		if item.Hint != "" {
			hint := ui.Text(c.Key("menu-hint"), item.Hint).Font("monospace").FontSize(MenuPx(theme.FontMeta)).FixedLineHeight(MenuPx(theme.LineMeta)).
				TextColor(muted).SingleLine().Shrink(0)
			if item.HintFlex {
				hintW, _ := c.MeasureText(0, ui.Span{Text: item.Hint, Font: "monospace", Size: MenuPx(theme.FontMeta)})
				hintMin := min(float32(math.Ceil(float64(hintW)))+1, MenuPx(theme.Space24*3))
				hint.Grow(1).Basis(0).MinWidth(hintMin).TextAlign(ui.End).Ellipsis("…").TruncateMiddle()
			}
		} else if item.Shortcut != "" {
			ShortcutLabel(c.Key("menu-shortcut"), item.Shortcut, ShortcutLabelStyle{
				FontSize:   MenuPx(theme.FontMeta),
				LineHeight: MenuPx(theme.LineMeta),
				Color:      muted,
				IsShortcut: true,
			})
		}
		if item.HasSubmenu {
			chevIC := pal.DuoIconColors(pal.MenuMuted)
			chevLit := active
			if item.Danger && active {
				chevIC = pal.TintedIconColors(fg)
				chevLit = false
			} else if glassMode {
				chevIC = pal.DuoIconColors(muted)
			}
			icons.DrawAnimated(c.Key("menu-submenu"), icons.TbChevronRight, MenuPx(theme.IconInline), chevIC, chevLit)
		}
		if item.Checked {
			MenuCheck(c.Key("menu-check"), bg)
		}
		RevealFadedText(c, row, label, item.Label)
		reindeerMark(c, label, item.Label, active, pressed, dangerMark)
		// Keep the conditional hover pill last so mounting/unmounting it never shifts
		// sibling child indices and triggers content-arrival fades on the row.
		if hoverPill.A > 0 {
			ui.Box(c.Key("menu-hover-pill")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Radius(menuItemRad).Background(hoverPill).IgnoreInput(true).ZIndex(-1).Transition(MenuHoverPillTransitionFor(item.HoverScope))
		}
	})
	if item.ID != "" {
		Probe(row, item.ID)
	}
	if row.Clicked() && item.OnClick != nil {
		trackMenu(item.ID)
		item.OnClick()
	}
	return row
}

// renderMenuRowWithSwitch renders a menu row with an inline trailing switch as a sibling
// of the left action button so clicking the switch never bubbles into the row's OnClick.
func renderMenuRowWithSwitch(
	c *ui.Context,
	pal theme.Palette,
	item MenuItemSpec,
	highlighted bool,
	cursor ui.Cursor,
	glassMode bool,
	menuItemH, menuItemRad float32,
) ui.Element {
	hoverPill := ui.Transparent
	row := ui.Row(c).FillWidth().Height(menuItemH).
		Padding(0, MenuPx(theme.Space10), 0, 0).Gap(MenuPx(theme.Space8)).
		AlignItems(ui.Center).Justify(ui.Start).Radius(menuItemRad)
	RevealOnHighlight(row, highlighted && !item.Disabled)
	rawHover := row.Hovered() && !item.SuppressHover
	hovered := (rawHover || highlighted) && !item.Disabled
	active := hovered

	fg, iconLine := pal.Text, pal.MenuIcon
	bg := ui.Transparent
	switch {
	case item.Danger && active:
		bg = pal.MenuDangerHoverBG
		fg, iconLine = pal.MenuDangerHoverFG, pal.MenuDangerHoverFG
	case item.Danger:
		fg, iconLine = pal.MenuDangerFG, pal.MenuDangerFG
	case hovered:
		bg = pal.MenuHover
	}
	muted := pal.MenuMuted
	if glassMode {
		g := pal.Glass(false)
		bg = glassGhostBackground(g, hovered, false, item.Checked)
		if item.Danger && active {
			bg = glassToneBackground(pal.Danger, hovered, false)
			fg, iconLine = pal.MenuDangerFG, pal.MenuDangerFG
		}
		fg = pal.GlassTextColor(fg, bg)
		muted = pal.TextSecondary
		if hovered && !item.Checked && !item.Danger && !theme.GlassUsesOpaqueSurface(c.Preferences()) {
			hoverPill, bg = bg, ui.Transparent
		}
		applyGlassControlColors(row, pal, c.Preferences(), bg, ui.Transparent)
	} else {
		AnimateSurfaceColors(row, bg, ui.Transparent, false)
		if active && !item.Danger && theme.VellumEnabled() {
			NavigationMark(row, pal.Accent, MenuScale())
		}
	}
	if item.Danger && active {
		muted = fg
	}
	if item.Disabled {
		row.Opacity(theme.DisabledOpacity)
	}

	var actionClicked bool
	var label ui.Element
	dangerMark := ui.Transparent
	if item.Danger && active && !glassMode {
		dangerMark = fg
	}
	row.Children(func() {
		action := ui.ButtonBase(c.Key("menu-action")).Grow(1).MinWidth(0).FillHeight().
			Padding(0, 0, 0, MenuPx(theme.Space10+item.Indent)).Gap(MenuPx(theme.Space8)).
			AlignItems(ui.Center).Justify(ui.Start).
			Radius(menuItemRad).Cursor(cursor).Disabled(item.Disabled).DimDisabled(false).
			Label(item.Label).FocusRing(false)
		action.Children(func() {
			if item.Icon != nil || item.CustomIcon != nil {
				var ic theme.IconColors
				lit := active || item.Checked
				switch {
				case item.Danger:
					ic = pal.TintedIconColors(iconLine)
					lit = false
				default:
					ic = pal.DuoIconColors(iconLine)
				}
				if item.Icon != nil {
					icons.DrawAnimated(c.Key("menu-icon"), *item.Icon, MenuPx(theme.IconRow), ic, lit)
				} else {
					if lit && ic.Lit {
						ic = pal.LitDuoIconColors(iconLine)
					}
					item.CustomIcon(c, MenuPx(theme.IconRow), ic)
				}
			}
			label = HighlightedFadeText(c.Key("menu-label"), item.Label, item.LabelMarks, MenuPx(theme.FontBody), 0, fg, pal.SearchHighlight).
				FixedLineHeight(MenuPx(theme.LineBody)).MinWidth(0)
			ApplyOpticalTextCenter(label, item.Label, MenuPx(theme.FontBody))
			if item.Hint == "" || !item.HintFlex {
				label.Grow(1).MinWidth(0)
			}
			if item.Hint != "" {
				hint := ui.Text(c.Key("menu-hint"), item.Hint).Font("monospace").FontSize(MenuPx(theme.FontMeta)).FixedLineHeight(MenuPx(theme.LineMeta)).
					TextColor(muted).SingleLine().Shrink(0)
				if item.HintFlex {
					hintW, _ := c.MeasureText(0, ui.Span{Text: item.Hint, Font: "monospace", Size: MenuPx(theme.FontMeta)})
					hintMin := min(float32(math.Ceil(float64(hintW)))+1, MenuPx(theme.Space24*3))
					hint.Grow(1).Basis(0).MinWidth(hintMin).TextAlign(ui.End).Ellipsis("…").TruncateMiddle()
				}
			} else if item.Shortcut != "" {
				ShortcutLabel(c.Key("menu-shortcut"), item.Shortcut, ShortcutLabelStyle{
					FontSize:   MenuPx(theme.FontMeta),
					LineHeight: MenuPx(theme.LineMeta),
					Color:      muted,
					IsShortcut: true,
				})
			}
			if item.HasSubmenu {
				chevIC := pal.DuoIconColors(pal.MenuMuted)
				chevLit := active
				if item.Danger && active {
					chevIC = pal.TintedIconColors(fg)
					chevLit = false
				} else if glassMode {
					chevIC = pal.DuoIconColors(muted)
				}
				icons.DrawAnimated(c.Key("menu-submenu"), icons.TbChevronRight, MenuPx(theme.IconInline), chevIC, chevLit)
			}
		})
		RevealFadedText(c, action, label, item.Label)
		actionClicked = action.Clicked()

		swSpec := item.Switch
		swVal := swSpec.Checked
		swID := swSpec.ID
		if swID == "" && item.ID != "" {
			swID = item.ID + "-switch"
		}
		swLabel := swSpec.Label
		if swLabel == "" {
			swLabel = swSpec.Tooltip
		}
		if swLabel == "" {
			swLabel = item.Label
		}
		if SwitchWithOptions(c, SwitchOptions{
			ID:              swID,
			ProbeID:         swSpec.ProbeID,
			Label:           swLabel,
			Value:           &swVal,
			Size:            SwitchCompact,
			Disabled:        item.Disabled || swSpec.Disabled,
			Tooltip:         swSpec.Tooltip,
			FollowMenuScale: true,
		}) && swSpec.OnToggle != nil {
			swSpec.OnToggle(swVal)
		}

		reindeerMark(c, label, item.Label, active, false, dangerMark)
		// Keep the conditional hover pill last so mounting/unmounting it never shifts
		// sibling child indices and triggers content-arrival fades on the row.
		if hoverPill.A > 0 {
			ui.Box(c.Key("menu-hover-pill")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Radius(menuItemRad).Background(hoverPill).IgnoreInput(true).ZIndex(-1).Transition(MenuHoverPillTransitionFor(item.HoverScope))
		}
	})
	if item.ID != "" {
		Probe(row, item.ID)
	}
	if actionClicked && item.OnClick != nil {
		trackMenu(item.ID)
		item.OnClick()
	}
	return row
}

func menuItemHeight() float32 {
	if theme.GlassShellEnabled() {
		return MenuPx(theme.GlassMenuItemHeight)
	}
	return MenuPx(theme.MenuItemHeight)
}

// MenuRowHeight returns the active menu row height for the current shell mode.
func MenuRowHeight() float32 {
	return menuItemHeight()
}

// EstimateMenuHeight computes the total outer height of a menu containing items,
// accounting for padding, inter-item gaps, separators, and glass borders.
func EstimateMenuHeight(items []MenuItemSpec) float32 {
	h := MenuPx(theme.MenuPadding) * 2
	rowH := menuItemHeight()
	gap := MenuPx(theme.MenuGap)
	sepH := 1 + 2*MenuPx(theme.MenuSeparatorMarginY)
	for i, it := range items {
		if i > 0 {
			h += gap
		}
		if it.Separator {
			h += sepH
		} else {
			h += rowH
		}
	}
	if theme.GlassShellEnabled() {
		h += theme.GlassBorderWidth * 2
	} else {
		h += 2
	}
	return h
}

// InlineConfirmOptions configures an in-place two-step confirmation bar inside a row.
type InlineConfirmOptions struct {
	ID           string
	ConfirmLabel string
	CancelLabel  string
	Danger       bool
}

// InlineConfirm renders compact [Cancel] [Confirm] actions in-place at the trailing
// end of a list/menu row (confirm sits at the trailing edge under the pointer).
func InlineConfirm(c *ui.Context, opts InlineConfirmOptions) (confirmed, cancelled bool) {
	pal := theme.Ocean()
	cancelText := opts.CancelLabel
	if cancelText == "" {
		cancelText = theme.Tr("取消", "Cancel")
	}
	confirmText := opts.ConfirmLabel
	if confirmText == "" {
		confirmText = theme.Tr("确认", "Confirm")
	}
	if opts.ID != "" {
		c.Key(opts.ID + "-confirm-group")
	}
	ui.Row(c).Shrink(0).Gap(MenuPx(theme.Space4)).AlignItems(ui.Center).Children(func() {
		cancelID := ""
		if opts.ID != "" {
			cancelID = opts.ID + "-cancel"
			c.Key(cancelID)
		}
		cancelBtn := ui.ButtonBase(c).Height(MenuPx(theme.TreeMoreBtnSize)).PaddingX(MenuPx(theme.InlineConfirmPadX)).Shrink(0).Center().
			Radius(MenuPx(theme.RadiusSM)).Cursor(ui.CursorPointer).Label(cancelText)
		cancelHover := cancelBtn.Hovered()
		cancelPress := cancelBtn.Pressed()
		cancelFG := pal.TextSecondary
		switch {
		case cancelPress:
			cancelBtn.Background(pal.Selected)
			cancelFG = pal.Text
		case cancelHover:
			cancelBtn.Background(pal.MenuHover)
			cancelFG = pal.Text
		}
		if theme.GlassShellEnabled() {
			bg := glassGhostBackground(pal.Glass(false), cancelHover, cancelPress, false)
			applyGlassControlColors(cancelBtn.Radius(theme.RadiusPill), pal, c.Preferences(), bg, ui.Transparent)
			glassControlFocus(cancelBtn, pal, bg)
		}
		cancelBtn.Children(func() {
			ControlText(c, cancelText, MenuPx(theme.FontSmall), MenuPx(theme.LineSmall), theme.WeightControl).TextColor(cancelFG).SingleLine()
		})
		if cancelID != "" {
			Probe(cancelBtn, cancelID)
		}
		cancelled = cancelBtn.Clicked()

		confirmID := ""
		if opts.ID != "" {
			confirmID = opts.ID + "-confirm"
			c.Key(confirmID)
		}
		confirmBtn := ui.ButtonBase(c).Height(MenuPx(theme.TreeMoreBtnSize)).PaddingX(MenuPx(theme.InlineConfirmPadX)).Shrink(0).Center().
			Radius(MenuPx(theme.RadiusSM)).Cursor(ui.CursorPointer).Label(confirmText)
		confirmHover := confirmBtn.Hovered()
		confirmPress := confirmBtn.Pressed()
		var confirmFG ui.Color
		if opts.Danger {
			switch {
			case confirmPress:
				confirmBtn.Background(pal.Danger)
				confirmFG = pal.MenuDangerHoverFG
			case confirmHover:
				confirmBtn.Background(pal.MenuDangerHoverBG)
				confirmFG = pal.MenuDangerHoverFG
			default:
				confirmBtn.Background(pal.DangerSurface)
				confirmFG = pal.Danger
			}
		} else {
			var bg ui.Color
			confirmFG, bg = pal.InkPrimaryColors(confirmHover, confirmPress)
			confirmBtn.Background(bg)
		}
		if theme.GlassShellEnabled() {
			var bg ui.Color
			if opts.Danger {
				bg = glassToneBackground(pal.Danger, confirmHover, confirmPress)
				confirmFG = pal.MenuDangerFG
			} else {
				confirmFG, bg = pal.InkPrimaryColors(confirmHover, confirmPress)
				bg = bg.Alpha(0.96)
			}
			confirmFG = pal.GlassTextColor(confirmFG, bg)
			applyGlassControlColors(confirmBtn.Radius(theme.RadiusPill), pal, c.Preferences(), bg, ui.Transparent)
			glassControlFocus(confirmBtn, pal, bg)
		}
		confirmBtn.Children(func() {
			ControlText(c, confirmText, MenuPx(theme.FontSmall), MenuPx(theme.LineSmall), theme.WeightControl).TextColor(confirmFG).SingleLine()
		})
		if confirmID != "" {
			Probe(confirmBtn, confirmID)
		}
		confirmed = confirmBtn.Clicked()
	})
	return confirmed, cancelled
}

// PopupTransition returns the short enter/exit transition for menus and popovers.
func PopupTransition() ui.ElementTransition {
	return PopoverSpringTransition()
}

// MenuSurface styles el as a dropdown/context-menu surface: frosted glass menu
// in Liquid Glass mode, solid card in classic solid mode.
func MenuSurface(el ui.Element) ui.Element {
	el.Padding(MenuPx(theme.MenuPadding)).Gap(MenuPx(theme.MenuGap)).
		Cursor(ui.CursorDefault).
		Transition(PopupTransition())
	ApplyUIFontFeatures(el)
	return FloatingSurface(el, FloatingMenu)
}

// VerticalResizeHandle renders a vertical splitter adjusting width within [minW, maxW].
func VerticalResizeHandle(c *ui.Context, id string, width *float32, minW, maxW float32, invert bool) bool {
	return ResizeHandle(c, id, width, minW, maxW, invert, 0)
}

// ResizeHandle is VerticalResizeHandle with a double-click reset width (0 = no reset).
// The divider stays neutral while the centred grip shows hover and drag state.
func ResizeHandle(c *ui.Context, id string, width *float32, minW, maxW float32, invert bool, reset float32) bool {
	return resizeHandle(c, id, width, minW, maxW, invert, reset, true)
}

// SeamlessResizeHandle is ResizeHandle without an idle 1px divider line, used beside
// floating cards that already carry their own 1px rounded contour.
func SeamlessResizeHandle(c *ui.Context, id string, width *float32, minW, maxW, reset float32) bool {
	return resizeHandle(c, id, width, minW, maxW, false, reset, false)
}

// SeamlessInvertResizeHandle is SeamlessResizeHandle for a right-docked floating
// slab (such as the Liquid Glass AI panel), dragging inward without an idle divider.
func SeamlessInvertResizeHandle(c *ui.Context, id string, width *float32, minW, maxW, reset float32) bool {
	return resizeHandle(c, id, width, minW, maxW, true, reset, false)
}

// ResizeGrip draws the optional divider and animated grip on the same axis.
func ResizeGrip(h ui.Element, held, divider bool, pal theme.Palette) {
	var showT, holdT float32
	if h.Hovered() || held {
		showT = 1
	}
	if held {
		holdT = 1
	}
	show := RevealTo(h, "grip-show", showT)
	hold := RevealTo(h, "grip-hold", holdT)
	h.Draw(func(p *ui.Painter, r ui.Rect) {
		if divider {
			p.Fill(ui.Rect{X: r.X + (r.W-1)/2, Y: r.Y, W: 1, H: r.H}, pal.SidebarBorder, 0)
		}
		drawResizeGrip(p, r, show, hold, pal)
	})
}

func drawResizeGrip(p *ui.Painter, r ui.Rect, show, hold float32, pal theme.Palette) {
	if show <= 0.01 {
		return
	}
	gripW := float32(4)
	idle := pal.Text.Alpha(0.32)
	if theme.GlassShellEnabled() && theme.GlassUsesOpaqueSurface(p.Preferences()) {
		gripW = max(gripW, theme.GlassAccessibleBorderWidth*2)
		idle = pal.GlassOutlineOn(pal.Sidebar)
	}
	gripH := gripW + (36-gripW)*show + 20*hold
	fill := idle.Mix(pal.Accent, hold).Alpha(min(show, 1))
	gripH = min(gripH, max(r.H-16, 16))
	cx := r.X + r.W*0.5
	grip := ui.Rect{X: cx - gripW/2, Y: r.Y + (r.H-gripH)/2, W: gripW, H: gripH}
	p.Fill(grip, fill, gripW/2)
}

func resizeHandle(c *ui.Context, id string, width *float32, minW, maxW float32, invert bool, reset float32, idleLine bool) bool {
	pal := theme.Ocean()
	if id != "" {
		c.Key(id + "-slot")
	}
	slot := ui.Box(c).Width(0).FillHeight().Shrink(0).ZIndex(1)
	changed := false
	slot.Children(func() {
		if id != "" {
			c.Key(id)
		}
		// Glass docks face the gap from opposite sides. Solid splitters
		// stay on the border itself.
		hitW, center := theme.ResizeHitWidth, float32(0)
		if !idleLine && theme.GlassShellEnabled() {
			hitW = theme.GlassShellPad + 4
			center = theme.GlassShellPad / 2
			if invert {
				center = -center
			}
		}
		h := ui.Box(c).Absolute().Left(center - hitW/2).Top(0).Bottom(0).Width(hitW).Cursor(ui.CursorResizeColumn)
		dx, _, held := h.Dragged()
		if held && dx != 0 {
			delta := dx
			if invert {
				delta = -dx
			}
			next := max(min(*width+delta, maxW), minW)
			if next != *width {
				*width = next
				changed = true
			}
		}
		if reset > 0 && h.DoubleClicked() && *width != reset {
			*width = max(min(reset, maxW), minW)
			changed = true
		}
		ResizeGrip(h, held, idleLine, pal)
		if id != "" {
			Probe(h, id)
		}
	})
	return changed
}
