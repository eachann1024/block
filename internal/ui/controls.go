package ui

import (
	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// IconButtonVariant picks one of the thinkly-fast icon button families.
type IconButtonVariant uint8

const (
	IconChrome IconButtonVariant = iota
	IconPlain
	IconBordered
)

// IconActiveStyle picks how an Active icon button reads.
type IconActiveStyle uint8

const (
	ActiveOutlined IconActiveStyle = iota
	ActiveAccent
	ActiveAccentFlat
)

type IconButtonOptions struct {
	ID           string
	Label        string
	Tooltip      string
	Shortcut     string
	TooltipPill  bool
	TooltipAbove bool
	TooltipSpec  *TooltipSpec
	Variant      IconButtonVariant
	Size         float32
	IconSize     float32
	Radius       float32
	Active       bool
	ActiveStyle  IconActiveStyle
	AlwaysDuo    bool
	ChromeHover  bool
	CardBorder   bool
	RestColor    s.Color
	Disabled     bool
	Loading      bool
	Danger       bool
	ForceHover   bool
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
func IconButton(glyph icons.Icon, opts IconButtonOptions) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	boxSize, glyphSize, radius := opts.metrics()
	isDisabled := opts.Disabled || opts.Loading
	cursor := s.CursorPointer
	if isDisabled {
		cursor = s.CursorDefault
	}
	if theme.GlassShellEnabled() && opts.Radius <= 0 {
		radius = theme.RadiusPill
	}
	btn := ui.ButtonBase().Style(
		s.Width(boxSize), s.Height(boxSize), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Cursor(cursor),
	).Disabled(isDisabled).DimDisabled(false)
	if opts.ID != "" {
		btn.Key(opts.ID)
	}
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
		RichTooltip(btn, *opts.TooltipSpec)
	} else if opts.Tooltip != "" || opts.Shortcut != "" {
		placement := TooltipBelow
		if opts.TooltipAbove {
			placement = TooltipAbove
		}
		RichTooltip(btn, TooltipSpec{
			Pill:      opts.TooltipPill,
			Placement: placement,
			Rows: []TooltipRow{{
				Trigger:  opts.Tooltip,
				Shortcut: opts.Shortcut,
			}},
		})
	}

	resolveColors := func(hovered, pressed bool) (bgCol, bdCol s.Color) {
		if isDisabled {
			hovered, pressed = false, false
		}
		if opts.ForceHover && !isDisabled {
			hovered = true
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
			return bgCol, bdCol
		}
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
		return bgCol, s.Transparent
	}

	restBG, restBD := resolveColors(false, false)
	hoverBG, hoverBD := resolveColors(true, false)
	pressBG, pressBD := resolveColors(false, true)

	if theme.GlassShellEnabled() {
		prefs := c.Preferences()
		btn.Style(
			glassControlColorAttrs(pal, prefs, restBG, restBD),
			s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, hoverBD)),
			s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, pressBD)),
		)
		glassControlFocus(btn, pal, restBG)
	} else {
		var attrs []s.Attr
		if restBG.A > 0 {
			attrs = append(attrs, s.Background(restBG))
		}
		if !isDisabled {
			if hoverBG.A > 0 {
				attrs = append(attrs, s.Hover(s.Background(hoverBG)))
			}
			if pressBG.A > 0 {
				attrs = append(attrs, s.Pressed(s.Background(pressBG)))
			}
		}
		if len(attrs) > 0 {
			btn.Style(attrs...)
		}
	}
	TactileButton(btn, false, false, isDisabled)
	if opts.Disabled && !opts.Loading {
		btn.Style(ui.LiveOpacity(theme.DisabledOpacity))
	}

	btn.Children(func() {
		if opts.Loading {
			sp := ui.Spinner().Style(s.FontSize(glyphSize), s.TextColor(pal.Accent))
			if a11yLabel != "" {
				sp.Label(a11yLabel)
			}
			return
		}
		var ic theme.IconColors
		lit := opts.Active || opts.ForceHover
		switch {
		case opts.Danger && lit:
			ic = pal.TintedIconColors(pal.Danger)
			lit = false
		case opts.Active:
			ic = pal.LitDuoIconColors(pal.Accent)
		case opts.ForceHover:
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
		icons.DrawAnimated(glyph, glyphSize, ic, lit)
	})
	if opts.ID != "" {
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

// ActionButtonOptions configures optional sizing and layout overrides.
type ActionButtonOptions struct {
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
	SecondaryShellBG   bool
	RegularWeight      bool
	CompactText        bool
}

// ActionButton renders a clean Ocean Paper text (+ optional leading icon) button.
func ActionButton(id, label string, leading *icons.Icon, style ActionButtonStyle, disabled bool) ui.Element {
	return ActionButtonWithOptions(ActionButtonOptions{
		ID:       id,
		Label:    label,
		Leading:  leading,
		Style:    style,
		Disabled: disabled,
	})
}

// ActionButtonWithOptions renders an ActionButton with optional sizing/layout overrides.
func ActionButtonWithOptions(opts ActionButtonOptions) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	isDisabled := opts.Disabled || opts.Loading
	cursor := s.CursorPointer
	if isDisabled {
		cursor = s.CursorDefault
	}
	inSec := inSettingsSection()
	inDlg := inModal()
	inFooter := inModalFooter()
	glassMode := theme.GlassShellEnabled()
	pillStyle := opts.Pill || inFooter ||
		(glassMode && opts.Radius <= 0 && !opts.CompactText && opts.Style != ButtonLink && opts.Style != ButtonGhost) ||
		(inDlg && opts.Radius <= 0 && opts.Grow == 0 && !opts.CompactText &&
			opts.Style != ButtonLink && (opts.Height <= 0 || opts.Height >= theme.HeightCompact))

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
		case pillStyle:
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
	btnAttrs := []s.Attr{
		s.Height(h), s.Gap(gap), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Cursor(cursor),
	}
	if opts.Width > 0 {
		btnAttrs = append(btnAttrs, s.Width(opts.Width))
	} else if padX > 0 {
		btnAttrs = append(btnAttrs, s.Padding(0, padX))
	}
	if opts.MinWidth > 0 {
		btnAttrs = append(btnAttrs, s.MinWidth(opts.MinWidth))
	}
	if opts.Grow > 0 {
		btnAttrs = append(btnAttrs, s.Grow(opts.Grow))
	}
	if opts.Shrink != nil {
		if *opts.Shrink == 0 {
			btnAttrs = append(btnAttrs, s.NoShrink(true))
		} else {
			btnAttrs = append(btnAttrs, s.Shrink(*opts.Shrink))
		}
	}
	if opts.Truncate {
		btnAttrs = append(btnAttrs, s.MaxWidth(s.Percent(100)), s.MinWidth(0))
	}

	btn := ui.ButtonBase().Style(btnAttrs...).Disabled(isDisabled).DimDisabled(false).Label(a11yLabel)
	if opts.ID != "" {
		btn.Key(opts.ID)
	}

	resolveState := func(hovered, pressed bool) (fg, bg, bd s.Color) {
		if isDisabled {
			hovered, pressed = false, false
		}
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
		case ButtonGhost:
			fg = pal.TextSecondary
			if pressed {
				fg = pal.Text
				bg = pal.Selected
			} else if hovered {
				fg = pal.Text
				bg = pal.Hover
			}
		default:
			fg, bg, bd = pal.SecondaryButtonColors(opts.SecondaryShellBG, hovered, pressed)
		}
		if glassMode {
			g := pal.Glass(false)
			switch opts.Style {
			case ButtonPrimary, ButtonModalDanger:
				bg = bg.Alpha(0.96)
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
		}
		return fg, bg, bd
	}

	fg, bg, bd := resolveState(false, false)
	_, hoverBG, hoverBD := resolveState(true, false)
	_, pressBG, pressBD := resolveState(false, true)

	if opts.Style == ButtonLink {
		btn.FocusRing(true).FocusRingColor(pal.Accent)
	}
	if glassMode {
		prefs := c.Preferences()
		btn.Style(
			glassControlColorAttrs(pal, prefs, bg, bd),
			s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, hoverBD)),
			s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, pressBD)),
		)
		glassControlFocus(btn, pal, bg)
	} else {
		var attrs []s.Attr
		if bg.A > 0 {
			attrs = append(attrs, s.Background(bg))
		}
		if !isDisabled {
			if hoverBG.A > 0 {
				attrs = append(attrs, s.Hover(s.Background(hoverBG)))
			}
			if pressBG.A > 0 {
				attrs = append(attrs, s.Pressed(s.Background(pressBG)))
			}
		}
		if len(attrs) > 0 {
			btn.Style(attrs...)
		}
	}
	TactileButton(btn, false, false, isDisabled)
	if opts.Disabled && !opts.Loading {
		btn.Style(ui.LiveOpacity(theme.DisabledOpacity))
	} else if opts.Loading {
		btn.Style(ui.LiveOpacity(0.92))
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
			sp := ui.Spinner().Style(s.FontSize(spinnerSize), s.TextColor(spCol))
			if a11yLabel != "" {
				sp.Label(a11yLabel)
			}
		} else if opts.LeadingDot {
			ui.Box().Style(s.Width(theme.StoreStatusDotSize), s.Height(theme.StoreStatusDotSize), s.Radius(theme.RadiusPill), s.Background(fg), s.NoShrink(true))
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
			if opts.Leading != nil {
				icons.DrawAnimated(*opts.Leading, theme.IconAction, ic, false)
			} else {
				opts.LeadingCustom(theme.IconAction, ic, false)
			}
		}
		txtAttrs := []s.Attr{s.FontSize(fontSize), s.FixedLineHeight(lineHeight), s.FontWeight(s.Weight(weight)), s.TextColor(fg), s.SingleLine(true)}
		if opts.Truncate {
			txtAttrs = append(txtAttrs, s.MinWidth(0), s.Shrink(1), s.Ellipsis("…"))
		}
		ui.Text(opts.Label).Style(txtAttrs...)
	})
	if opts.ID != "" {
	}
	TrackClick(btn, opts.ID, isDisabled)
	return btn
}

func accentOutlineColors(pal theme.Palette, soft, loading, hovered, pressed bool) (fg, bg, bd s.Color) {
	_ = soft
	if loading {
		return pal.TextSecondary, pal.Hover, s.Transparent
	}
	if pressed {
		return pal.Accent, pal.Accent.Alpha(0.22), s.Transparent
	}
	if hovered {
		return pal.Accent, pal.Accent.Alpha(0.16), s.Transparent
	}
	return pal.Accent, pal.Accent.Alpha(0.11), s.Transparent
}

type SegmentOption struct {
	ID       string
	Label    string
	Badge    string
	Disabled bool
	DotColor *s.Color
	Spinning bool
	Tooltip  string
}

type SegmentedControlOptions struct {
	FillWidth     bool
	TrackHeight   float32
	TrackPadding  float32
	SegmentHeight float32
	SegmentRadius float32
	ShellTrack    bool
	CardTrack     bool
	Quiet         bool
	InCapsule     bool
	OnChange      func(int)
}

func SegmentedControl(id string, active *int, options []SegmentOption) bool {
	return SegmentedControlWithOptions(id, active, options, SegmentedControlOptions{})
}

func SegmentedControlWithOptions(id string, active *int, options []SegmentOption, opts SegmentedControlOptions) bool {
	c := ui.Current()
	if len(options) == 0 {
		return false
	}
	pal := theme.Ocean()
	glassMode := theme.GlassShellEnabled()
	inCapsule := glassMode && opts.InCapsule
	trackH := opts.TrackHeight
	if trackH <= 0 {
		if inCapsule {
			trackH = theme.GlassCapsuleBtnSize
		} else {
			trackH = theme.SegmentTrackHeight
		}
	}
	trackPad := opts.TrackPadding
	if trackPad <= 0 && !inCapsule {
		trackPad = theme.Space2
	}
	segH := opts.SegmentHeight
	if segH <= 0 {
		if inCapsule {
			segH = trackH
		} else {
			segH = theme.SegmentItemHeight
		}
	}
	segRad := opts.SegmentRadius
	trackRad := theme.RadiusMD
	trackBG := pal.SegmentedTrackBG()
	var g theme.GlassColors
	var prefs ui.Preferences
	if glassMode {
		g = pal.Glass(false)
		prefs = c.Preferences()
		if inCapsule {
			segH = min(segH, trackH)
			if segRad <= 0 {
				segRad = theme.RadiusPill
			}
			trackRad = theme.RadiusPill
			trackBG = s.Transparent
		} else {
			borderWidth := theme.GlassBorderWidth
			if theme.GlassUsesOpaqueSurface(prefs) {
				borderWidth = theme.GlassAccessibleBorderWidth
			}
			segH = min(segH, max(trackH-2*(trackPad+borderWidth), 0))
			if segRad <= 0 {
				segRad = segH / 2
			}
			trackRad = segRad + trackPad + borderWidth
			trackBG = g.SegmentTrackBG
		}
	} else {
		if segRad <= 0 {
			segRad = theme.RadiusSM
		}
		if opts.CardTrack {
			trackBG = pal.Card
		} else if opts.ShellTrack {
			trackBG = pal.Shell
		}
	}
	labelSize, labelLine := theme.FontSmall, theme.LineSmall
	actSig := ui.NewSignal(*active)
	seg := ui.SegmentedBase(actSig)
	seg.Group.OnChange(func() {
		v := actSig.Peek()
		if v == *active {
			return
		}
		*active = v
		if opts.OnChange != nil {
			opts.OnChange(v)
		}
		Invalidate()
	})
	trackAttrs := []s.Attr{s.Height(trackH), s.Padding(trackPad), s.Gap(theme.Space2), s.Align(s.Center), s.Radius(trackRad)}
	if opts.FillWidth {
		trackAttrs = append(trackAttrs, s.Width(s.Fill))
	}
	track := seg.Group.Style(trackAttrs...)
	if id != "" {
		track.Key(id)
	}
	if glassMode {
		if !inCapsule {
			applyGlassControlColors(track, pal, prefs, trackBG, g.ControlBorder)
		}
	} else {
		track.Style(s.Background(trackBG))
	}
	if id != "" {
	}
	track.Children(func() {
		for i, opt := range options {
			segLabel := opt.Label
			if opt.Badge != "" {
				segLabel = opt.Label + " " + opt.Badge
			}
			itemAttrs := []s.Attr{s.Height(segH), s.Align(s.Center), s.Justify(s.Center), s.Radius(segRad)}
			if opts.FillWidth {
				itemAttrs = append(itemAttrs, s.Grow(1), s.MinWidth(0))
			} else {
				itemAttrs = append(itemAttrs, s.Padding(0, theme.Space10))
			}
			if opt.Disabled {
				itemAttrs = append(itemAttrs, s.Cursor(s.CursorDefault), ui.LiveOpacity(theme.DisabledOpacity))
			} else {
				itemAttrs = append(itemAttrs, s.Cursor(s.CursorPointer))
			}
			item := seg.Segment().Style(itemAttrs...).Disabled(opt.Disabled).Label(segLabel)
			isAct := i == *active
			if glassMode {
				bg := glassGhostBackground(g, false, false, false)
				hoverBG := glassGhostBackground(g, true, false, false)
				pressBG := glassGhostBackground(g, false, true, false)
				border := s.Transparent
				if isAct {
					if inCapsule {
						bg = g.CapsuleActiveBG
						hoverBG = bg
						pressBG = bg
						if theme.GlassUsesOpaqueSurface(prefs) {
							border = g.CapsuleActiveBorder
						}
					} else {
						bg = g.SegmentActiveBG.Alpha(0.86)
						if g.SegmentActiveBG.A < 255 {
							bg = g.SegmentActiveBG
						}
						hoverBG = bg
						pressBG = g.CapsuleActiveBG
						if g.SegmentActiveHighlight.A > 0 {
							item.Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Color: g.SegmentActiveHighlight, Inset: true})) // design:allow
						} else {
							ElevateSubtle(item)
						}
					}
				}
				item.Style(
					glassControlColorAttrs(pal, prefs, bg, border),
					s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, border)),
					s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, border)),
				)
				glassControlFocus(item, pal, bg)
			} else {
				if isAct {
					item.Style(s.Background(pal.SegmentedActiveBG()))
					ElevateSubtle(item)
				} else if !opt.Disabled {
					item.Style(s.Hover(s.Background(pal.Hover)), s.Pressed(s.Background(pal.Selected)))
				}
			}
			TactileCard(item, false, false, isAct, opt.Disabled)
			if opt.ID != "" {
			}
			if opt.Tooltip != "" {
				WrappedTooltip(item, opt.Tooltip)
			}
			item.Children(func() {
				col := pal.TextSecondary
				if isAct {
					col = pal.Text
				}
				if opt.Spinning || opt.DotColor != nil || opt.Badge != "" {
					ui.Row().Style(s.Gap(theme.Space6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
						if opt.Spinning {
							ui.Spinner().Style(s.FontSize(theme.FontMeta), s.TextColor(pal.Accent)).Label(opt.Label)
						} else if opt.DotColor != nil {
							ui.Box().Style(s.Width(theme.StoreStatusDotSize), s.Height(theme.StoreStatusDotSize), s.Radius(theme.RadiusPill), s.Background(*opt.DotColor), s.NoShrink(true))
						}
						ui.Text(opt.Label).Style(s.FontSize(labelSize), s.FixedLineHeight(labelLine), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(col), s.SingleLine(true), s.Ellipsis("…"))
						if opt.Badge != "" {
							CountTag(opt.Badge, isAct)
						}
					})
					return
				}
				ui.Text(opt.Label).Style(s.FontSize(labelSize), s.FixedLineHeight(labelLine), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(col), s.SingleLine(true))
			})
		}
	})
	return false
}

func TogglePill(id, label string, value *bool, disabled bool, onChange ...func(bool)) bool {
	var fn func(bool)
	if len(onChange) > 0 {
		fn = onChange[0]
	}
	return SwitchWithOptions(SwitchOptions{
		ID:       id,
		Label:    label,
		Value:    value,
		Size:     SwitchCompact,
		Disabled: disabled,
		OnChange: fn,
	})
}

type MenuItemSpec struct {
	ID            string
	Label         string
	LabelMarks    [][2]int
	Shortcut      string
	Hint          string
	HintFlex      bool
	Icon          *icons.Icon
	CustomIcon    func(size float32, colors theme.IconColors)
	Checked       bool
	Danger        bool
	Separator     bool
	Disabled      bool
	HasSubmenu    bool
	SuppressHover bool
	HoverScope    string
	Indent        float32
	OnClick       func()
}

func MenuDivider(line s.Color, marginY float32) ui.Element {
	clear := line
	clear.A = 0
	return ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Margin(marginY, MenuPx(theme.MenuSeparatorInset)), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: clear, At: 0}, {Color: line, At: theme.MenuSeparatorFade},
		{Color: line, At: 1 - theme.MenuSeparatorFade}, {Color: clear, At: 1},
	}}))
}

func MenuRow(item MenuItemSpec, highlighted bool) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	if item.Separator {
		return MenuDivider(pal.MenuSeparator, MenuPx(theme.MenuSeparatorMarginY))
	}
	cursor := s.CursorPointer
	if item.Disabled {
		cursor = s.CursorDefault
	}
	glassMode := theme.GlassShellEnabled()
	hoverPill := s.Transparent
	menuItemH := menuItemHeight()
	menuItemRad := MenuPx(theme.RadiusSM)
	if glassMode {
		menuItemRad = MenuPx(theme.RadiusListG)
	}
	row := ui.ButtonBase().Style(
		s.Width(s.Fill), s.Height(menuItemH),
		s.Padding(0, MenuPx(theme.Space10), 0, MenuPx(theme.Space10+item.Indent)),
		s.Gap(MenuPx(theme.Space8)), s.Align(s.Center), s.Justify(s.Start),
		s.Radius(menuItemRad), s.Cursor(cursor),
	).Disabled(item.Disabled).DimDisabled(false).Label(item.Label)
	if item.ID != "" {
		row.Key(item.ID)
	}
	RevealOnHighlight(row, highlighted && !item.Disabled)
	active := highlighted && !item.Disabled
	fg, iconLine := pal.Text, pal.MenuIcon
	bg := s.Transparent
	hoverBG := pal.MenuHover
	pressBG := pal.Selected
	switch {
	case item.Danger && active:
		bg = pal.MenuDangerHoverBG
		fg, iconLine = pal.MenuDangerHoverFG, pal.MenuDangerHoverFG
	case item.Danger:
		fg, iconLine = pal.MenuDangerFG, pal.MenuDangerFG
		hoverBG = pal.MenuDangerHoverBG
		pressBG = pal.MenuDangerHoverBG
	case active:
		bg = pal.MenuHover
	}
	muted := pal.MenuMuted
	if glassMode {
		g := pal.Glass(false)
		prefs := c.Preferences()
		bg = glassGhostBackground(g, active, false, item.Checked)
		hoverBG = glassGhostBackground(g, true, false, item.Checked)
		pressBG = glassGhostBackground(g, false, true, item.Checked)
		if item.Danger {
			if active {
				bg = glassToneBackground(pal.Danger, true, false)
				fg, iconLine = pal.MenuDangerFG, pal.MenuDangerFG
			}
			hoverBG = glassToneBackground(pal.Danger, true, false)
			pressBG = glassToneBackground(pal.Danger, false, true)
		}
		fg = pal.GlassTextColor(fg, bg)
		muted = pal.TextSecondary
		if active && !item.Checked && !item.Danger && !theme.GlassUsesOpaqueSurface(prefs) {
			hoverPill, bg = bg, s.Transparent
		}
		attrs := []s.Attr{glassControlColorAttrs(pal, prefs, bg, s.Transparent)}
		if !item.Disabled && !item.SuppressHover {
			attrs = append(attrs, s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, s.Transparent)))
		}
		if !item.Disabled {
			attrs = append(attrs, s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, s.Transparent)))
		}
		row.Style(attrs...)
		glassControlFocus(row, pal, bg)
	} else {
		var attrs []s.Attr
		if bg.A > 0 {
			attrs = append(attrs, s.Background(bg))
		}
		if !item.Disabled && !item.SuppressHover {
			attrs = append(attrs, s.Hover(s.Background(hoverBG)))
		}
		if !item.Disabled {
			attrs = append(attrs, s.Pressed(s.Background(pressBG)))
		}
		if len(attrs) > 0 {
			row.Style(attrs...)
		}
	}
	if item.Danger && active {
		muted = fg
	}
	if item.Disabled {
		row.Style(ui.LiveOpacity(theme.DisabledOpacity))
	}
	row.Children(func() {
		if hoverPill.A > 0 {
			ui.Box().Key("menu-hover-pill").Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Radius(menuItemRad), s.Background(hoverPill), s.ZIndex(-1),
				MenuHoverPillTransitionFor(item.HoverScope),
			).IgnoreInput(true)
		}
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
				icons.DrawAnimated(*item.Icon, MenuPx(theme.IconRow), ic, lit)
			} else {
				if lit && ic.Lit {
					ic = pal.LitDuoIconColors(iconLine)
				}
				item.CustomIcon(MenuPx(theme.IconRow), ic)
			}
		}
		label := HighlightedText(item.Label, item.LabelMarks, MenuPx(theme.FontBody), 0, fg, pal.SearchHighlight).
			Style(s.FixedLineHeight(MenuPx(theme.LineBody)), s.MinWidth(0))
		if item.Hint == "" || !item.HintFlex {
			label.Style(s.Grow(1), s.MinWidth(0))
		}
		if item.Hint != "" {
			hintAttrs := []s.Attr{s.Font("monospace"), s.FontSize(MenuPx(theme.FontMeta)), s.FixedLineHeight(MenuPx(theme.LineMeta)), s.TextColor(muted), s.SingleLine(true), s.NoShrink(true)}
			if item.HintFlex {
				hintAttrs = append(hintAttrs, s.Grow(1), s.Basis(0), s.MinWidth(MenuPx(theme.Space24*5)), s.TextAlign(s.End), s.Ellipsis("…"))
			}
			hint := ui.Text(item.Hint).Style(hintAttrs...)
			if item.HintFlex {
				hint.TruncateMiddle()
			}
		} else if item.Shortcut != "" {
			ShortcutLabel(item.Shortcut, ShortcutLabelStyle{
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
			icons.DrawAnimated(icons.TbChevronRight, MenuPx(theme.IconInline), chevIC, chevLit)
		}
		if item.Checked {
			checkColor := pal.Accent
			if glassMode {
				checkColor = pal.GlassTextColor(checkColor, bg)
			}
			icons.Draw(icons.Check, MenuPx(theme.IconMenuCheck), pal.MinimalIconColors(checkColor))
		}
	})
	if item.ID != "" {
	}
	if item.OnClick != nil {
		onClick := item.OnClick
		id := item.ID
		row.OnClick(func() {
			trackMenu(id)
			onClick()
		})
	}
	return row
}

func menuItemHeight() float32 {
	if theme.GlassShellEnabled() {
		return MenuPx(theme.GlassMenuItemHeight)
	}
	return MenuPx(theme.MenuItemHeight)
}

func MenuRowHeight() float32 {
	return menuItemHeight()
}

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
	}
	return h
}

type InlineConfirmOptions struct {
	ID           string
	ConfirmLabel string
	CancelLabel  string
	Danger       bool
	OnConfirm    func()
	OnCancel     func()
}

func InlineConfirm(opts InlineConfirmOptions) (confirmed, cancelled bool) {
	c := ui.Current()
	pal := theme.Ocean()
	cancelText := opts.CancelLabel
	if cancelText == "" {
		cancelText = theme.Tr("取消", "Cancel")
	}
	confirmText := opts.ConfirmLabel
	if confirmText == "" {
		confirmText = theme.Tr("确认", "Confirm")
	}
	group := ui.Row().Style(s.NoShrink(true), s.Gap(MenuPx(theme.Space4)), s.Align(s.Center))
	if opts.ID != "" {
		group.Key(opts.ID + "-confirm-group")
	}
	group.Children(func() {
		cancelID := ""
		if opts.ID != "" {
			cancelID = opts.ID + "-cancel"
		}
		cancelBtn := ui.ButtonBase().Style(s.Height(MenuPx(theme.TreeMoreBtnSize)), s.Padding(0, MenuPx(theme.InlineConfirmPadX), 0, MenuPx(theme.InlineConfirmPadX)), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(MenuPx(theme.RadiusSM)), s.Cursor(s.CursorPointer)).Label(cancelText)
		if cancelID != "" {
			cancelBtn.Key(cancelID)
		}
		cancelFG := pal.TextSecondary
		if theme.GlassShellEnabled() {
			g := pal.Glass(false)
			prefs := c.Preferences()
			bg := glassGhostBackground(g, false, false, false)
			hoverBG := glassGhostBackground(g, true, false, false)
			pressBG := glassGhostBackground(g, false, true, false)
			cancelBtn.Style(
				s.Radius(theme.RadiusPill),
				glassControlColorAttrs(pal, prefs, bg, s.Transparent),
				s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, s.Transparent)),
				s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, s.Transparent)),
			)
			glassControlFocus(cancelBtn, pal, bg)
		} else {
			cancelBtn.Style(s.Hover(s.Background(pal.MenuHover)), s.Pressed(s.Background(pal.Selected)))
		}
		cancelBtn.Children(func() {
			ui.Text(cancelText).Style(s.FontSize(MenuPx(theme.FontSmall)), s.FixedLineHeight(MenuPx(theme.LineMeta)), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(cancelFG), s.SingleLine(true))
		})
		if cancelID != "" {
		}
		if opts.OnCancel != nil {
			cancelBtn.OnClick(opts.OnCancel)
		}

		confirmID := ""
		if opts.ID != "" {
			confirmID = opts.ID + "-confirm"
		}
		confirmBtn := ui.ButtonBase().Style(s.Height(MenuPx(theme.TreeMoreBtnSize)), s.Padding(0, MenuPx(theme.InlineConfirmPadX), 0, MenuPx(theme.InlineConfirmPadX)), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(MenuPx(theme.RadiusSM)), s.Cursor(s.CursorPointer)).Label(confirmText)
		if confirmID != "" {
			confirmBtn.Key(confirmID)
		}
		var confirmFG, restBG, hoverBG, pressBG s.Color
		if opts.Danger {
			confirmFG = pal.Danger
			restBG = pal.DangerSurface
			hoverBG = pal.MenuDangerHoverBG
			pressBG = pal.Danger
		} else {
			confirmFG, restBG = pal.InkPrimaryColors(false, false)
			_, hoverBG = pal.InkPrimaryColors(true, false)
			_, pressBG = pal.InkPrimaryColors(false, true)
		}
		if theme.GlassShellEnabled() {
			prefs := c.Preferences()
			if opts.Danger {
				restBG = glassToneBackground(pal.Danger, false, false)
				hoverBG = glassToneBackground(pal.Danger, true, false)
				pressBG = glassToneBackground(pal.Danger, false, true)
				confirmFG = pal.MenuDangerFG
			} else {
				restBG = restBG.Alpha(0.96)
				hoverBG = hoverBG.Alpha(0.96)
				pressBG = pressBG.Alpha(0.96)
			}
			confirmFG = pal.GlassTextColor(confirmFG, restBG)
			confirmBtn.Style(
				s.Radius(theme.RadiusPill),
				glassControlColorAttrs(pal, prefs, restBG, s.Transparent),
				s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, s.Transparent)),
				s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, s.Transparent)),
			)
			glassControlFocus(confirmBtn, pal, restBG)
		} else {
			confirmBtn.Style(s.Background(restBG), s.Hover(s.Background(hoverBG)), s.Pressed(s.Background(pressBG)))
		}
		confirmBtn.Children(func() {
			ui.Text(confirmText).Style(s.FontSize(MenuPx(theme.FontSmall)), s.FixedLineHeight(MenuPx(theme.LineMeta)), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(confirmFG), s.SingleLine(true))
		})
		if confirmID != "" {
		}
		if opts.OnConfirm != nil {
			confirmBtn.OnClick(opts.OnConfirm)
		}
	})
	return false, false
}

func PopupTransition() s.Attr {
	return PopoverSpringTransition()
}

func MenuSurface(el ui.Element) ui.Element {
	el.Style(
		s.Padding(MenuPx(theme.MenuPadding)),
		s.Gap(MenuPx(theme.MenuGap)),
		s.Cursor(s.CursorDefault),
	)
	ApplyUIFontFeatures(el)
	return FloatingSurface(el, FloatingMenu)
}

func VerticalResizeHandle(id string, width *float32, minW, maxW float32, invert bool, onChange ...func(float32)) bool {
	return ResizeHandle(id, width, minW, maxW, invert, 0, onChange...)
}

func ResizeHandle(id string, width *float32, minW, maxW float32, invert bool, reset float32, onChange ...func(float32)) bool {
	return resizeHandle(id, width, minW, maxW, invert, reset, true, onChange...)
}

func SeamlessResizeHandle(id string, width *float32, minW, maxW, reset float32, onChange ...func(float32)) bool {
	return resizeHandle(id, width, minW, maxW, false, reset, false, onChange...)
}

func SeamlessInvertResizeHandle(id string, width *float32, minW, maxW, reset float32, onChange ...func(float32)) bool {
	return resizeHandle(id, width, minW, maxW, true, reset, false, onChange...)
}

func drawGlassResizeGrip(p *ui.Painter, r ui.Rect, show, hold float32, pal theme.Palette) {
	if show <= 0.01 {
		return
	}
	gripW := float32(4)
	idle := pal.Text.Alpha(0.32)
	if theme.GlassUsesOpaqueSurface(p.Preferences()) {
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

type resizeDragState struct {
	hovered bool
	held    bool
	startX  float32
	startW  float32
	wSig    *ui.Signal[float32]
}

var resizeDragStates = map[string]*resizeDragState{}

// resizeDragging is true while any panel resize grip is held: docks drop their
// width tween then, so neighbours track the grip frame by frame instead of
// trailing a 250ms animation behind the panel.
var resizeDragging = ui.NewSignal(false)

func getResizeDragState(id string, initial float32) *resizeDragState {
	if id == "" {
		return &resizeDragState{wSig: ui.NewSignal(initial)}
	}
	st, ok := resizeDragStates[id]
	if !ok {
		st = &resizeDragState{wSig: ui.NewSignal(initial)}
		resizeDragStates[id] = st
	}
	return st
}

// ResizeWidthSignal returns a persistent width signal shared between a resize
// handle and its host panel so PointerMove updates width reactively via
// style.Dynamic without triggering a full-tree Invalidate() during the drag.
func ResizeWidthSignal(id string, initial float32) *ui.Signal[float32] {
	st := getResizeDragState(id, initial)
	if !st.held && st.wSig.Peek() != initial {
		st.wSig.Set(initial)
	}
	return st.wSig
}

func resizeHandle(id string, width *float32, minW, maxW float32, invert bool, reset float32, idleLine bool, onChange ...func(float32)) bool {
	var notify func(float32)
	if len(onChange) > 0 {
		notify = onChange[0]
	}
	initW := float32(0)
	if width != nil {
		initW = *width
	}
	st := getResizeDragState(id, initW)
	if st.held {
		// Rebuilt mid-drag (window resize): the old node and its press are gone,
		// so end the drag instead of leaving the grip stuck held.
		st.held = false
		resizeDragging.Set(false)
		EndInvalidateHold()
	}
	if initW > 0 && st.wSig.Peek() != initW {
		st.wSig.Set(initW)
	}
	pal := theme.Ocean()
	slotAttrs := []s.Attr{s.Width(0), s.Height(s.Fill), s.NoShrink(true)}
	if invert {
		slotAttrs = append(slotAttrs, s.ZIndex(1))
	}
	slot := ui.Box().Style(slotAttrs...)
	if id != "" {
		slot.Key(id + "-slot")
	}
	slot.Children(func() {
		glassGrip := !idleLine && theme.GlassShellEnabled()
		hitW, hitX := theme.ResizeHitWidth, -theme.ResizeHitWidth/2
		if glassGrip {
			hitW = theme.GlassShellPad + 4
			shift := theme.GlassShellPad / 2
			if invert {
				shift = -shift
			}
			hitX = shift - hitW/2
		}
		h := ui.Box().Style(s.Position(s.Absolute), s.Left(hitX), s.Top(0), s.Bottom(0), s.Width(hitW), s.Cursor(s.CursorResizeColumn))
		if id != "" {
			h.Key(id)
		}
		h.OnHover(func(in bool) {
			st.hovered = in
			h.Repaint()
		})
		h.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					curW := st.wSig.Peek()
					if curW <= 0 && width != nil {
						curW = *width
					}
					if reset > 0 && ev.Clicks == 2 && curW != reset {
						next := max(min(reset, maxW), minW)
						if width != nil {
							*width = next
						}
						st.wSig.Set(next)
						if notify != nil {
							notify(next)
						}
						Invalidate()
						return
					}
					if !st.held {
						BeginInvalidateHold()
					}
					resizeDragging.Set(true)
					st.held = true
					st.startX = ev.Window.X
					st.startW = curW
					h.Repaint()
				}
			case ui.PointerMove:
				if st.held {
					dx := ev.Window.X - st.startX
					delta := dx
					if invert {
						delta = -dx
					}
					next := max(min(st.startW+delta, maxW), minW)
					if next != st.wSig.Peek() {
						if width != nil {
							*width = next
						}
						st.wSig.Set(next)
						h.Repaint()
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				if st.held {
					st.held = false
					resizeDragging.Set(false)
					EndInvalidateHold()
					finalW := st.wSig.Peek()
					if width != nil {
						*width = finalW
					}
					if notify != nil {
						notify(finalW)
					}
					h.Repaint()
					Invalidate()
				}
			}
		})
		if glassGrip {
			h.Draw(func(p *ui.Painter, r ui.Rect) {
				var show, hold float32
				if st.hovered || st.held {
					show = 1
				}
				if st.held {
					hold = 1
				}
				drawGlassResizeGrip(p, r, show, hold, pal)
			})
			return
		}
		h.Draw(func(p *ui.Painter, r ui.Rect) {
			var lineW float32
			var color s.Color
			if idleLine {
				lineW, color = 1, pal.SidebarBorder
			}
			switch {
			case st.held:
				lineW, color = theme.ResizeLineWidth, pal.Accent
			case st.hovered:
				lineW, color = theme.ResizeLineWidth, pal.MenuBorder
			}
			if lineW <= 0 {
				return
			}
			if theme.GlassShellEnabled() {
				if st.hovered && !st.held {
					color = pal.BtnBorder
				}
				if theme.GlassUsesOpaqueSurface(p.Preferences()) {
					lineW = max(lineW, theme.GlassAccessibleBorderWidth)
					if !st.held {
						color = pal.GlassOutlineOn(pal.Sidebar)
					}
				}
			}
			edge := r.X + r.W*0.5
			lineX := edge - lineW/2
			if invert {
				lineX = edge
			}
			y, lh := r.Y, r.H
			var rad float32
			if !idleLine {
				y = r.Y + 8
				lh = max(r.H-16, 16)
				rad = lineW * 0.5
			}
			p.Fill(ui.Rect{X: lineX, Y: y, W: lineW, H: lh}, color, rad)
		})
		if id != "" {
		}
	})
	return false
}
