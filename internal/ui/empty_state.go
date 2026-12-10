package ui

import (
	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// EmptyStage fills its parent and centres the content block both ways: the
// block hugs its content (capped at width) and sits in the middle of the pane,
// its items left-aligned inside it; the free space splits 35:65 above/below,
// lifting the block above true centre.
func EmptyStage(bg s.Color, width float32, content func()) ui.Element {
	return emptyStage(bg, width, false, content)
}

// EmptyPageStage is EmptyStage with a content column that always spans width
// (shrinking on narrow panes), for empty states laid out like a page.
func EmptyPageStage(bg s.Color, width float32, content func()) ui.Element {
	return emptyStage(bg, width, true, content)
}

// emptyStageGutterMax matches the editor's side gutter (54px handle + 14px
// gap), so the ghost page's text lines up with the note it turns into.
const emptyStageGutterMax float32 = 68

// emptyStageGutter sizes the side padding to the pane: roomy panes get the
// editor gutter, narrow ones shrink it proportionally down to Space24.
func emptyStageGutter(paneW float32) float32 {
	hi := emptyStageGutterMax
	if z := theme.Zoom(); z > 0 {
		hi *= z
	}
	if paneW <= 0 {
		return hi
	}
	return min(max(paneW*0.1, theme.Space24), hi)
}

func emptyStage(bg s.Color, width float32, fill bool, content func()) ui.Element {
	stage := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Background(bg))
	glassMode := theme.GlassShellEnabled()
	if !glassMode {
		stage.Style(s.Padding(0, emptyStageGutter(stage.Bounds().W)))
	}
	stage.Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Grow(theme.EmptyLiftTop), s.Shrink(1))
		if glassMode {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
				gutter := func() {
					ui.Box().Style(s.Width(s.Percent(10)), s.MinWidth(theme.Space24), s.MaxWidth(emptyStageGutter(0)), s.NoShrink(true))
				}
				gutter()
				col := ui.Column().Style(s.MaxWidth(width), s.MinWidth(0), s.Shrink(1), s.Align(s.Start))
				if fill {
					col.Style(s.Grow(1), s.MinWidth(0))
				}
				col.Children(content)
				gutter()
			})
		} else {
			col := ui.Column().Style(s.MaxWidth(width), s.MinWidth(0), s.NoShrink(true), s.Align(s.Start))
			if fill {
				col.Style(s.Width(s.Fill))
			}
			col.Children(content)
		}
		ui.Box().Style(s.Width(s.Fill), s.Grow(theme.EmptyLiftBottom), s.Shrink(1))
	})
	return stage
}

// EmptyHeading is the 18px empty-state title placed under the illustration.
func EmptyHeading(text string) ui.Element {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(s.FontSize(theme.FontHeading), s.FixedLineHeight(theme.LineHeading), s.FontWeight(s.Weight(
		theme.WeightTitle)), s.TextColor(pal.Text), s.Margin(theme.Space20, 0, 0, 0))
}

// EmptyLead is the optional secondary line under an empty-state heading.
func EmptyLead(text string) ui.Element {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary), s.Margin(theme.Space6, 0, 0, 0))
}

// EmptyActions lays out the action rows of an empty state; the rows' icons
// line up with the heading above.
func EmptyActions(rows func()) ui.Element {
	return ui.Column().Style(s.MaxWidth(theme.EmptyActionWidth), s.Gap(theme.Space2), s.Margin(theme.Space16, 0, 0, -theme.Space10)).Children(rows)
}

// EmptyActionSeparator is a hairline between groups of empty-state actions.
func EmptyActionSeparator() ui.Element {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .Background(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Margin(theme.Space8, theme.Space10), s.Background(pal.Hairline))
}

// EmptyActionRow renders one 36px action row: lead (an icon or badge), the
// label, and a right-aligned shortcut keycap when shortcut is non-empty.
func EmptyActionRow(id, label string, lead func(), shortcut string) ui.Element {
	return emptyActionRow(id, label, func(_ bool) {
		if lead != nil {
			lead()
		}
	}, shortcut)
}

// EmptyActionGlyphRow renders an EmptyActionRow whose leading Duo icon animates on row hover or press.
func EmptyActionGlyphRow(id, label string, glyph icons.Icon, shortcut string) ui.Element {
	return emptyActionRow(id, label, func(active bool) {
		pal := theme.Ocean()
		icons.DrawAnimated(glyph, theme.IconAction, pal.DuoIconColors(pal.Accent), active)
	}, shortcut)
}

func emptyActionRow(id, label string, lead func(active bool), shortcut string) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(theme.HeightLarge), s.Padding(0, theme.Space10, 0, theme.Space10), s.Gap(theme.Space10), s.Align(s.Center), s.Justify(s.Start), s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer)).Label(label)
	if id != "" {
		row.Key(id)
	}
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		prefs := c.Preferences()
		bg := glassGhostBackground(g, false, false, false)
		hoverBG := glassGhostBackground(g, true, false, false)
		pressBG := glassGhostBackground(g, false, true, false)
		row.Style(
			s.Radius(theme.RadiusListG),
			glassControlColorAttrs(pal, prefs, bg, s.Transparent),
			s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, s.Transparent)),
			s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, s.Transparent)),
		)
		glassControlFocus(row, pal, bg)
	} else {
		row.Style(
			s.Hover(s.Background(pal.Hover)),
			s.Pressed(s.Background(pal.Selected)),
		)
	}
	row.Children(func() {
		if lead != nil {
			lead(false)
		}
		ui.Text(label).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		if shortcut != "" {
			ShortcutKeycap(shortcut)
		}
	})
	if id != "" {
		Probe(row, id)
	}
	return row
}

// EmptyActionIcon draws the accent-coloured leading glyph of an action row.
func EmptyActionIcon(glyph icons.Icon) ui.Element {
	pal := theme.Ocean()
	return icons.Draw(glyph, theme.IconAction, pal.DuoIconColors(pal.Accent))
}

// EmptyHint renders a keycap followed by what it does ("/ 插入块").
func EmptyHint(keycap func(), label string) ui.Element {
	pal := theme.Ocean()
	return ui.Row().Style(s.Gap(theme.Space6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		keycap()
		ui.Text(label).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.SingleLine(true))
	})
}

// GhostRow is a bordered placeholder row for empty lists.
func GhostRow(id, label string, glyph icons.Icon) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(theme.HeightControl), s.Padding(0, theme.Space10, 0, theme.Space10), s.Gap(theme.Space8), s.Align(s.Center), s.Justify(s.Start), s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer)).Label(label)
	if id != "" {
		row.Key(id)
	}
	fg := pal.TextSecondary
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		prefs := c.Preferences()
		bg := glassControlBackground(g, false, false, false)
		hoverBG := glassControlBackground(g, true, false, false)
		pressBG := glassControlBackground(g, false, true, false)
		row.Style(
			s.Radius(theme.RadiusListG),
			glassControlColorAttrs(pal, prefs, bg, g.ControlBorder),
			s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, g.ControlBorder)),
			s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, g.ControlBorder)),
		)
		glassControlFocus(row, pal, bg)
	} else {
		row.Style(
			s.Background(pal.Hover),
			s.Hover(s.Background(pal.Selected)),
			s.Pressed(s.Background(pal.Selected)),
		)
	}
	row.Children(func() {
		icons.DrawAnimated(glyph, theme.IconAction, pal.DuoIconColors(fg), false)
		ui.Text(label).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(fg), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
	})
	if id != "" {
		Probe(row, id)
	}
	return row
}
