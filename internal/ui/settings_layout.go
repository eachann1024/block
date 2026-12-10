package ui

import (
	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Settings layout primitives: a wide centred content column with flat
// borderless sections, clean section titles, and subtle hairline row dividers.

var (
	settingsSectionRows        []int
	settingsStandaloneHasTitle bool
	settingsStandaloneRows     int
)

// inSettingsSection reports whether rendering is currently inside a SettingsSection.
func inSettingsSection() bool {
	return len(settingsSectionRows) > 0
}

// SettingsSection renders a settings card column; place SettingsRow /
// SettingsRowFrame children inside. For titled groups in Liquid Glass mode,
// prefer SettingsGroup / SettingsGroupWithIcon so the section heading sits
// cleanly above the soft-paper card.
func SettingsSection(children func()) ui.Element {
	nested := len(settingsSectionRows) > 0
	settingsSectionRows = append(settingsSectionRows, 0)
	defer func() {
		settingsSectionRows = settingsSectionRows[:len(settingsSectionRows)-1]
		if !nested {
			settingsStandaloneHasTitle = false
		}
	}()
	col := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0))
	if !nested && theme.GlassShellEnabled() {
		GroupCardSurface(col).Style(s.Padding(theme.Space4, theme.GlassGroupPadX, theme.Space4, theme.GlassGroupPadX))
	}
	return col.Children(children)
}

// SettingsGroup renders a titled settings section: in Liquid Glass mode the
// heading sits directly on the paper canvas above a soft-paper card; in classic
// solid mode it renders as a single flat section column.
func SettingsGroup(title string, trailing func(), children func()) ui.Element {
	return SettingsGroupWithIcon(nil, title, trailing, children)
}

// SettingsGroupWithIcon is SettingsGroup with an optional leading icon slot.
func SettingsGroupWithIcon(leading func(), title string, trailing func(), children func()) ui.Element {
	if !theme.GlassShellEnabled() {
		return SettingsSection(func() {
			if title != "" || leading != nil || trailing != nil {
				SettingsSectionTitleWithIcon(leading, title, trailing)
			}
			children()
		})
	}
	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
		if title != "" || leading != nil || trailing != nil {
			SettingsSectionTitleWithIcon(leading, title, trailing)
		}
		SettingsSection(children)
	})
}

// SettingsSectionTitle renders a section heading with an optional trailing
// action (e.g. SettingsTextAction) on the right.
func SettingsSectionTitle(title string, trailing func()) {
	SettingsSectionTitleWithIcon(nil, title, trailing)
}

// SettingsSectionTitleWithIcon renders a section heading with an optional
// leading icon slot and trailing action.
func SettingsSectionTitleWithIcon(leading func(), title string, trailing func()) {
	pal := theme.Ocean()
	inCard := len(settingsSectionRows) > 0
	if inCard {
		settingsSectionRows[len(settingsSectionRows)-1] = 0
	} else {
		settingsStandaloneHasTitle = true
		settingsStandaloneRows = 0
	}
	hdr := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Space12), s.MinHeight(theme.SettingsSectionTitleH), s.Margin(0, 0, theme.Space6, 0))
	titleSize, titleLine := theme.FontBody, theme.LineBody
	titleWeight := theme.WeightTitle
	titleColor := pal.Text
	if theme.GlassShellEnabled() && !inCard {
		hdr.Style(s.Padding(0, theme.Space4))
		titleSize, titleLine = theme.FontSmall, theme.LineSmall
		titleWeight = theme.WeightControl
		titleColor = pal.TextSecondary
	}
	hdr.Children(func() {
		ui.Row().Style(s.MinWidth(0), s.Shrink(1), s.Align(s.Center), s.Gap(theme.Space8)).Children(func() {
			if leading != nil {
				leading()
			}
			ui.Text(title).Style(s.FontSize(titleSize), s.FixedLineHeight(titleLine), s.FontWeight(s.Weight(titleWeight)), s.TextColor(titleColor), s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.Ellipsis("…"))
		})
		if trailing != nil {
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(theme.Space4)).Children(trailing)
		}
	})
}

// SettingsRowFrame styles a settings row with standard minimum height and, in
// Liquid Glass grouped cards, a whisper-thin top hairline between sibling rows.
func SettingsRowFrame(el ui.Element) ui.Element {
	if n := len(settingsSectionRows); n > 0 {
		isFirst := settingsSectionRows[n-1] == 0
		settingsSectionRows[n-1]++
		attrs := []s.Attr{s.Width(s.Fill), s.MinWidth(0), s.MinHeight(theme.SettingsRowHeight), s.Align(s.Center), s.Gap(theme.Space16)}
		if !isFirst && theme.GlassShellEnabled() {
			attrs = append(attrs, s.BorderWidth(theme.GlassBorderWidth, 0, 0, 0), s.BorderColor(theme.Ocean().Glass(false).SettingsRowDivider))
		}
		return el.Style(attrs...)
	}
	if settingsStandaloneHasTitle {
		settingsStandaloneRows++
	}
	return el.Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(theme.SettingsRowHeight), s.Align(s.Center), s.Gap(theme.Space16))
}

// SettingsRow renders "label …… control" on a hairline-separated card row.
func SettingsRow(label string, control func()) ui.Element {
	pal := theme.Ocean()
	return SettingsRowFrame(ui.Row()).Style(s.Justify(s.SpaceBetween)).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(theme.WeightRegular)), s.TextColor(pal.Text), s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.Ellipsis("…"))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Gap(theme.Space12)).Children(control)
	})
}

// SettingsTextAction renders a borderless accent text button (optional
// leading icon), used for section-level actions such as "+ 添加".
func SettingsTextAction(id, label string, leading *icons.Icon) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	btn := ui.ButtonBase().Key(id).Style(s.Height(theme.HeightChrome), s.Padding(0, theme.Space8, 0, theme.Space8), s.Gap(theme.Space4), s.Align(s.Center), s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer)).Label(label)
	fg := pal.Accent
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bg := glassGhostBackground(g, false, false, false)
		hoverBG := glassGhostBackground(g, true, false, false)
		pressBG := glassGhostBackground(g, false, true, false)
		fg = pal.GlassTextColor(fg, bg)
		btn.Style(
			s.Radius(theme.RadiusPill),
			glassControlColorAttrs(pal, c.Preferences(), bg, s.Transparent),
			s.Hover(glassControlColorAttrs(pal, c.Preferences(), hoverBG, s.Transparent)),
			s.Pressed(glassControlColorAttrs(pal, c.Preferences(), pressBG, s.Transparent)),
		)
		glassControlFocus(btn, pal, bg)
	} else {
		btn.Style(
			s.Hover(s.Background(pal.Hover)),
			s.Pressed(s.Background(pal.Selected)),
		)
	}
	Probe(btn, id)
	btn.Children(func() {
		if leading != nil {
			icons.Draw(*leading, theme.IconMicro, pal.DuoIconColors(fg))
		}
		ui.Text(label).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(fg), s.SingleLine(true))
	})
	return btn
}

// SettingsSegmented renders the settings variant of SegmentedControl.
func SettingsSegmented(id string, active *int, options []SegmentOption, onChange ...func(int)) bool {
	var fn func(int)
	if len(onChange) > 0 {
		fn = onChange[0]
	}
	return SegmentedControlWithOptions(id, active, options, SegmentedControlOptions{Quiet: true, OnChange: fn})
}

// MonoChip renders a compact inline monospace value badge.
func MonoChip(text string) ui.Element {
	pal := theme.Ocean()
	chip := ui.Row().Style(s.Padding(theme.MonoChipPadY, theme.MonoChipPadX), s.Align(s.Center), s.NoShrink(true))
	if theme.GlassShellEnabled() {
		styleMetadataBadge(chip, pal, theme.RadiusXS)
	} else {
		chip.Style(s.Radius(theme.RadiusXS), s.Background(pal.CodeBG))
	}
	return chip.Children(func() {
		ui.Text(text).Style(s.Font("monospace"), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(theme.WeightMono)), s.TextColor(pal.TextSecondary), s.SingleLine(true))
	})
}
