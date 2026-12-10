package ui

import (
	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ChipStyle picks the visual emphasis of a Chip button.
type ChipStyle uint8

const (
	ChipDefault ChipStyle = iota
	ChipPrimary
	ChipMuted
)

// ChipOptions configures a reusable compact chip button.
type ChipOptions struct {
	ID      string
	Label   string
	Hint    string
	Tooltip string
	Style   ChipStyle
}

// Chip renders an Ocean Paper compact action chip with optional trailing key hint.
func Chip(opts ChipOptions) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	btn := ui.ButtonBase().Style(s.Height(theme.HeightMicro), s.Align(s.Center), s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer), s.Padding(0, theme.Space8, 0, theme.Space8), s.Gap(theme.Space4)).Label(opts.Label)
	if opts.ID != "" {
		btn.Key(opts.ID)
	}

	glassMode := theme.GlassShellEnabled()
	fg, hint := pal.Text, pal.Accent
	weight := theme.WeightRegular
	if opts.Style == ChipPrimary {
		fg, weight = pal.Accent, theme.WeightControl
	} else if opts.Style == ChipMuted {
		fg = pal.TextSecondary
	}
	if glassMode {
		g := pal.Glass(false)
		prefs := c.Preferences()
		bg := glassGhostBackground(g, false, false, false)
		hoverBG := glassGhostBackground(g, true, false, false)
		pressBG := glassGhostBackground(g, false, true, false)
		if opts.Style == ChipPrimary {
			bg = glassToneBackground(pal.Accent, false, false)
			hoverBG = glassToneBackground(pal.Accent, true, false)
			pressBG = glassToneBackground(pal.Accent, false, true)
		}
		btn.Style(
			s.Radius(theme.RadiusPill),
			glassControlColorAttrs(pal, prefs, bg, s.Transparent),
			s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, s.Transparent)),
			s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, s.Transparent)),
		)
		glassControlFocus(btn, pal, bg)
		fg, hint = pal.GlassTextColor(fg, bg), pal.GlassTextColor(hint, bg)
	} else {
		if opts.Style == ChipPrimary {
			btn.Style(s.Background(pal.Accent.Alpha(0.12)), s.Hover(s.Background(pal.Accent.Alpha(0.18))))
		} else {
			btn.Style(s.Hover(s.Background(pal.Hover)))
		}
	}
	if opts.Tooltip != "" {
		Tooltip(btn, opts.Tooltip)
	}
	btn.Children(func() {
		attrs := []s.Attr{s.FontSize(theme.FontMeta), s.FontWeight(s.Weight(weight)), s.TextColor(fg), s.SingleLine(true)}
		if glassMode {
			attrs = append(attrs, s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall))
		}
		ui.Text(opts.Label).Style(attrs...)
		if opts.Hint != "" {
			ShortcutLabel(opts.Hint, ShortcutLabelStyle{
				Font:       "monospace",
				FontSize:   theme.FontMeta,
				LineHeight: theme.LineMeta,
				FontWeight: theme.WeightMono,
				Color:      hint,
				IsShortcut: true,
			})
		}
	})
	if opts.ID != "" {
		Probe(btn, opts.ID)
	}
	return btn
}

// ChipSurface styles a Row as a compact borderless tag/prompt chip container.
func ChipSurface(el ui.Element, active bool) ui.Element {
	pal := theme.Ocean()
	bg := pal.CodeBG
	if active {
		bg = pal.Hover
	}
	el.Style(s.Height(theme.HeightMicro), s.Padding(0, theme.Space4, 0, theme.Space8), s.Gap(theme.Space2), s.Align(s.Center))
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bg = glassControlBackground(g, false, false, active)
		return glassSurfaceFill(el, nil, bg, bg.Over(pal.Card)).
			Style(s.Radius(theme.RadiusPill), s.BorderWidth(theme.GlassBorderWidth), s.BorderColor(g.ControlBorder))
	}
	return el.Style(s.Radius(theme.RadiusSM), s.Background(bg))
}

// BetaBadge renders an Ocean Paper borderless "Beta" status pill for preview plugins/features.
func BetaBadge(compact bool) {
	warningStatusPill("Beta", compact)
}

// DelistedBadge renders a warning status pill for installed plugins removed from the App Store.
func DelistedBadge(compact bool) {
	warningStatusPill(theme.Tr("已下架", "Delisted"), compact)
}

func warningStatusPill(label string, compact bool) {
	c := ui.Current()
	pal := theme.Ocean()
	h := theme.HeightMicro
	padX := theme.Space8
	if compact {
		h = theme.KeycapHeight
		padX = theme.Space6
	}
	badge := ui.Row().Style(s.Height(h), s.Padding(0, padX, 0, padX), s.Radius(theme.RadiusPill), s.NoShrink(true), s.Align(s.Center))
	fg := pal.Warning
	if theme.GlassShellEnabled() {
		bg := glassToneBackground(pal.Warning, false, false)
		applyGlassControlColors(badge, pal, c.Preferences(), bg, s.Transparent)
		fg = pal.GlassTextColor(fg, bg)
	} else {
		badge.Style(s.Background(pal.WarningSurface))
	}
	badge.Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightRegular)), s.TextColor(fg), s.SingleLine(true))
	})
}

// BetaBadgePlain renders a muted, borderless 12px "Beta" text label for dense lists.
func BetaBadgePlain() {
	pal := theme.Ocean()
	ui.Text("Beta").Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightRegular)), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.NoShrink(true))
}

func monochromeStatusBadge(label string, compact bool) {
	pal := theme.Ocean()
	h := theme.HeightMicro
	if compact {
		h = theme.KeycapHeight
	}
	ui.Row().Style(s.Height(h), s.Gap(theme.Space4), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		icons.Draw(icons.Check, theme.IconMicro, pal.MinimalIconColors(pal.TextSecondary))
		ui.Text(label).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightRegular)), s.TextColor(pal.TextSecondary), s.SingleLine(true))
	})
}

// OfficialBadge renders an Ocean Paper "Official" badge for verified first-party plugins.
func OfficialBadge(compact bool) {
	monochromeStatusBadge(theme.Tr("官方", "Official"), compact)
}

// ReviewedBadge renders an Ocean Paper "Reviewed" badge for plugins from trusted reviewed authors.
func ReviewedBadge(compact bool) {
	monochromeStatusBadge(theme.Tr("已审核", "Reviewed"), compact)
}

// CommunityBadge renders a neutral outlined "Community" pill for third-party plugins.
func CommunityBadge(compact bool) {
	pal := theme.Ocean()
	h := theme.HeightMicro
	padX := theme.Space8
	if compact {
		h = theme.KeycapHeight
		padX = theme.Space6
	}
	badge := ui.Row().Style(s.Height(h), s.Padding(0, padX, 0, padX), s.NoShrink(true), s.Align(s.Center))
	styleMetadataBadge(badge, pal, theme.RadiusPill)
	badge.Children(func() {
		ui.Text(theme.Tr("社区", "Community")).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightRegular)), s.TextColor(pal.TextSecondary), s.SingleLine(true))
	})
	Tooltip(badge, theme.Tr("由第三方开发者独立开发与维护，非 Block 出品", "Built and maintained by an independent developer, not by Block"))
}

// FileExtBadge renders a subtle Ocean Paper extension pill beside non-.md entries.
func FileExtBadge(ext string, active bool) {
	pal := theme.Ocean()
	fg := pal.MenuMuted
	if active || theme.GlassShellEnabled() {
		fg = pal.TextSecondary
	}
	badge := ui.Row().Style(s.Height(theme.KeycapHeight), s.Padding(0, theme.Space4, 0, theme.Space4), s.NoShrink(true), s.Align(s.Center))
	styleMetadataBadge(badge, pal, theme.RadiusXS).Children(func() {
		ui.Text(ext).Style(s.Font("monospace"), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightMono)), s.TextColor(fg), s.SingleLine(true))
	})
}

// MetaBadge renders an Ocean Paper compact metadata pill.
func MetaBadge(label string) {
	if label == "" {
		return
	}
	pal := theme.Ocean()
	badge := ui.Row().Style(s.Height(theme.KeycapHeight), s.MinWidth(0), s.Shrink(1), s.Padding(0, theme.Space6, 0, theme.Space6), s.Align(s.Center))
	styleMetadataBadge(badge, pal, theme.RadiusXS).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(pal.TextSecondary), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).TruncateMiddle()
	})
}

// TagTone selects the semantic colour role of a SemanticTag pill.
type TagTone uint8

const (
	TagNeutral TagTone = iota
	TagAccent
	TagWarning
	TagSuccess
	TagDanger
	TagOutline
)

// TagOptions configures an Ocean Paper semantic metadata tag.
type TagOptions struct {
	Label    string
	Tone     TagTone
	Mono     bool
	Pill     bool
	Compact  bool
	Truncate bool
	Leading  func(fg s.Color)
}

// SemanticTag renders an Ocean Paper / Liquid Glass compact metadata tag.
func SemanticTag(opts TagOptions) ui.Element {
	c := ui.Current()
	if opts.Label == "" && opts.Leading == nil {
		return ui.Element{}
	}
	pal := theme.Ocean()
	h := theme.HeightMicro
	padX := theme.Space8
	if opts.Compact {
		h = theme.KeycapHeight
		padX = theme.Space6
	}
	rad := theme.RadiusBadge
	if opts.Pill {
		rad = theme.RadiusPill
	}
	tagAttrs := []s.Attr{s.Height(h), s.Padding(0, padX, 0, padX), s.Gap(theme.Space4), s.Align(s.Center)}
	if opts.Truncate {
		tagAttrs = append(tagAttrs, s.MinWidth(0), s.Shrink(1))
	} else {
		tagAttrs = append(tagAttrs, s.NoShrink(true))
	}
	tag := ui.Row().Style(tagAttrs...)

	fg := pal.TextSecondary
	weight := theme.WeightControl
	if opts.Mono {
		weight = theme.WeightMono
	}
	glassMode := theme.GlassShellEnabled()
	switch opts.Tone {
	case TagAccent:
		fg = pal.Accent
		if glassMode {
			bg := glassToneBackground(pal.Accent, false, false)
			applyGlassControlColors(tag.Style(s.Radius(theme.RadiusPill)), pal, c.Preferences(), bg, s.Transparent)
			fg = pal.GlassTextColor(fg, bg)
		} else {
			tag.Style(s.Radius(rad), s.Background(pal.Accent.Alpha(0.12)))
		}
	case TagWarning:
		fg = pal.Warning
		if glassMode {
			bg := glassToneBackground(pal.Warning, false, false)
			applyGlassControlColors(tag.Style(s.Radius(theme.RadiusPill)), pal, c.Preferences(), bg, s.Transparent)
			fg = pal.GlassTextColor(fg, bg)
		} else {
			tag.Style(s.Radius(rad), s.Background(pal.WarningSurface))
		}
	case TagSuccess:
		fg = pal.Success
		if glassMode {
			bg := glassToneBackground(pal.Success, false, false)
			applyGlassControlColors(tag.Style(s.Radius(theme.RadiusPill)), pal, c.Preferences(), bg, s.Transparent)
			fg = pal.GlassTextColor(fg, bg)
		} else {
			tag.Style(s.Radius(rad), s.Background(pal.SuccessSurface))
		}
	case TagDanger:
		fg = pal.Danger
		if glassMode {
			bg := glassToneBackground(pal.Danger, false, false)
			applyGlassControlColors(tag.Style(s.Radius(theme.RadiusPill)), pal, c.Preferences(), bg, s.Transparent)
			fg = pal.GlassTextColor(fg, bg)
		} else {
			tag.Style(s.Radius(rad), s.Background(pal.DangerSurface))
		}
	case TagOutline:
		fg = pal.TextSecondary
		if glassMode {
			g := pal.Glass(false)
			applyGlassControlColors(tag.Style(s.Radius(theme.RadiusPill)), pal, c.Preferences(), g.ControlBG, g.ControlBorder)
		} else {
			tag.Style(s.Radius(rad), s.Background(pal.Card), s.BorderWidth(1), s.BorderColor(pal.Hairline))
		}
	default:
		styleMetadataBadge(tag, pal, rad)
	}

	tag.Children(func() {
		if opts.Leading != nil {
			opts.Leading(fg)
		}
		if opts.Label != "" {
			attrs := []s.Attr{s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(weight)), s.TextColor(fg), s.SingleLine(true)}
			if opts.Mono {
				attrs = append(attrs, s.Font("monospace"), UIFontFeaturesAttr("tnum"))
			}
			if opts.Truncate {
				attrs = append(attrs, s.MinWidth(0), s.Shrink(1), s.Ellipsis("…"))
			}
			ui.Text(opts.Label).Style(attrs...)
		}
	})
	return tag
}

// CountTag renders a non-shrinking tabular-nums counter pill.
func CountTag(label string, accent bool) ui.Element {
	tone := TagNeutral
	if accent {
		tone = TagAccent
	}
	return SemanticTag(TagOptions{
		Label:   label,
		Tone:    tone,
		Mono:    true,
		Pill:    true,
		Compact: true,
	})
}

// MetricChip renders a compact outlined stat chip with a bold monospace number and muted unit.
func MetricChip(value, unit string) ui.Element {
	c := ui.Current()
	if value == "" && unit == "" {
		return ui.Element{}
	}
	pal := theme.Ocean()
	chip := ui.Row().Style(s.Height(theme.KeycapHeight), s.Padding(0, theme.Space6, 0, theme.Space6), s.Gap(theme.Space4), s.NoShrink(true), s.Align(s.Center))
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		applyGlassControlColors(chip.Style(s.Radius(theme.RadiusPill)), pal, c.Preferences(), g.ControlBG, g.ControlBorder)
	} else {
		chip.Style(s.Radius(theme.RadiusBadge), s.Background(pal.Card), s.BorderWidth(1), s.BorderColor(pal.Hairline))
	}
	chip.Children(func() {
		if value != "" {
			ui.Text(value).Style(s.Font("monospace"), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightTitle)), s.TextColor(pal.Text), s.SingleLine(true), UIFontFeaturesAttr("tnum"))
		}
		if unit != "" {
			ui.Text(unit).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightRegular)), s.TextColor(pal.TextSecondary), s.SingleLine(true))
		}
	})
	return chip
}

func styleMetadataBadge(badge ui.Element, pal theme.Palette, solidRadius float32) ui.Element {
	c := ui.Current()
	if theme.GlassShellEnabled() {
		return applyGlassControlColors(badge.Style(s.Radius(theme.RadiusPill)), pal, c.Preferences(), pal.Glass(false).ListSelectedBG, s.Transparent)
	}
	return badge.Style(s.Radius(solidRadius), s.Background(pal.MenuHover))
}
