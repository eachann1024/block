package ui

import (
	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// Settings layout primitives: a wide centred content column composed of
// crisp paper cards (1px hairline border, RadiusMD corners, Space16 padding
// and Space16 gap). Each card places its section heading at the top and
// separates rows with full-inner-width hairlines.

var (
	settingsSectionRows        []int
	settingsStandaloneHasTitle bool
	settingsStandaloneRows     int
)

// inSettingsSection reports whether rendering is currently inside a SettingsSection.
func inSettingsSection() bool {
	return len(settingsSectionRows) > 0
}

// SettingsSection renders a settings card column (Paper/Card surface, 1px
// Hairline border, RadiusMD corners, Space16 horizontal padding); place
// SettingsSectionTitle first, then SettingsRow / SettingsRowFrame children.
// Nested calls (e.g. plugin surfaces inside a host section) share the outer
// card without drawing a second border.
func SettingsSection(c *ui.Context, children func()) ui.Element {
	nested := len(settingsSectionRows) > 0
	settingsSectionRows = append(settingsSectionRows, 0)
	defer func() {
		settingsSectionRows = settingsSectionRows[:len(settingsSectionRows)-1]
		if !nested {
			settingsStandaloneHasTitle = false
		}
	}()
	col := ui.Column(c).FillWidth().MinWidth(0)
	if !nested {
		pal := theme.Ocean()
		col.Padding(theme.SettingsCardPadY, theme.SettingsCardPadX).
			Radius(theme.RadiusMD).Background(pal.SettingsCardBG()).Border(1, pal.Hairline)
	}
	return col.Children(children)
}

// SettingsSectionTitle renders a card/section heading (FontBody, title weight,
// primary text) with an optional trailing action (e.g. SettingsTextAction) on the right.
func SettingsSectionTitle(c *ui.Context, title string, trailing func()) {
	SettingsSectionTitleWithIcon(c, nil, title, trailing)
}

// SettingsSectionTitleWithIcon renders a card/section heading with an optional
// leading icon slot and trailing action.
func SettingsSectionTitleWithIcon(c *ui.Context, leading func(), title string, trailing func()) {
	pal := theme.Ocean()
	inCard := len(settingsSectionRows) > 0
	if inCard {
		settingsSectionRows[len(settingsSectionRows)-1] = 0
	} else {
		settingsStandaloneHasTitle = true
		settingsStandaloneRows = 0
	}
	hdr := ui.Row(c).FillWidth().MinWidth(0).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space12)
	if inCard {
		hdr.Padding(theme.SettingsCardTitlePadTop, 0, theme.SettingsCardTitlePadBottom, 0)
	} else {
		hdr.MinHeight(theme.SettingsSectionTitleH).Margin(0, 0, theme.Space8, 0)
	}
	hdr.Children(func() {
		ui.Row(c).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			if leading != nil {
				leading()
			}
			ui.Text(c, title).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightTitle).
				TextColor(pal.Text).SingleLine().MinWidth(0).Shrink(1).Ellipsis("…")
		})
		if trailing != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(theme.Space4).Children(trailing)
		}
	})
}

// SettingsRowFrame styles a settings row with standard minimum height and a
// full-inner-width top hairline separating sibling rows (never above the first
// row). Standalone rows outside a SettingsSection receive matching card chrome.
func SettingsRowFrame(el ui.Element) ui.Element {
	pal := theme.Ocean()
	if n := len(settingsSectionRows); n > 0 {
		isFirst := settingsSectionRows[n-1] == 0
		settingsSectionRows[n-1]++
		el.FillWidth().MinWidth(0).MinHeight(theme.SettingsRowHeight).
			AlignItems(ui.Center).Gap(theme.Space16)
		if !isFirst {
			el.BorderWidth(1, 0, 0, 0).BorderColor(pal.Hairline)
		}
		return el
	}
	if settingsStandaloneHasTitle {
		settingsStandaloneRows++
	}
	el.FillWidth().MinWidth(0).MinHeight(theme.SettingsRowHeight).
		Padding(theme.SettingsCardPadY, theme.SettingsCardPadX).
		AlignItems(ui.Center).Gap(theme.Space16).
		Radius(theme.RadiusMD).Background(pal.SettingsCardBG()).Border(1, pal.Hairline)
	return el
}

// SettingsRow renders "label …… control" on a hairline-separated card row.
func SettingsRow(c *ui.Context, label string, control func()) ui.Element {
	pal := theme.Ocean()
	return SettingsRowFrame(ui.Row(c)).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, label).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightRegular).
			TextColor(pal.Text).SingleLine().Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(theme.Space12).Children(control)
	})
}

// SettingsTextAction renders a borderless accent text button (optional
// leading icon), used for section-level actions such as "+ 添加".
func SettingsTextAction(c *ui.Context, id, label string, leading *icons.Icon) ui.Element {
	pal := theme.Ocean()
	btn := ui.ButtonBase(c.Key(id)).Height(theme.HeightChrome).PaddingX(theme.Space8).Gap(theme.Space4).
		AlignItems(ui.Center).Radius(theme.RadiusSM).Cursor(ui.CursorPointer).Label(label)
	hov := btn.Hovered()
	prs := btn.Pressed()
	bg := ui.Transparent
	if prs {
		bg = pal.Selected
	} else if hov {
		bg = pal.Hover
	}
	AnimateSurfaceColors(btn, bg, ui.Transparent, false)
	Probe(btn, id)
	btn.Children(func() {
		if leading != nil {
			icons.Draw(c, *leading, theme.IconMicro, pal.DuoIconColors(pal.Accent))
		}
		ui.Text(c, label).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).FontWeight(theme.WeightControl).
			TextColor(pal.Accent).SingleLine()
	})
	return btn
}

// SettingsSegmented renders the settings variant of SegmentedControl.
func SettingsSegmented(c *ui.Context, id string, active *int, options []SegmentOption) bool {
	return SegmentedControlWithOptions(c, id, active, options, SegmentedControlOptions{Quiet: true})
}

// MonoChip renders a compact inline monospace value badge (hostnames, versions,
// addresses): monospace FontMeta on CodeBG with RadiusXS and 2×6 padding.
func MonoChip(c *ui.Context, text string) ui.Element {
	pal := theme.Ocean()
	return ui.Row(c).Padding(theme.MonoChipPadY, theme.MonoChipPadX).
		AlignItems(ui.Center).Radius(theme.RadiusXS).Background(pal.CodeBG).Shrink(0).
		Children(func() {
			ui.Text(c, text).Font("monospace").FontSize(theme.FontMeta).FixedLineHeight(theme.LineMeta).
				FontWeight(theme.WeightMono).TextColor(pal.TextSecondary).SingleLine()
		})
}
