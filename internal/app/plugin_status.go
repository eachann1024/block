package app

import (
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func renderPluginStatusStrip(sup *plugins.Supervisor, getSelection, getFile func() string) {
	if sup == nil {
		return
	}
	items := sup.StatusItems()
	if len(items) == 0 {
		return
	}
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	strip := ui.Column().Key("plugin-status-strip").Style(s.Width(s.Fill), s.NoShrink(true))
	if glassShell {
		strip.Style(s.Padding(theme.Space4, theme.GlassShellPad, theme.GlassShellPad, theme.GlassShellPad))
	} else {
		strip.Style(s.Background(pal.Paper))
	}
	strip.Children(func() {
		if !glassShell {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Hairline))
		}
		row := ui.Row().Style(s.Width(s.Fill), s.Height(theme.HeightChrome), s.Padding(0, theme.Space16), s.Gap(theme.Space12), s.Align(s.Center), s.Justify(s.End))
		blockui.Probe(row, "plugin-status-strip")
		renderItems := func() {
			for _, it := range items {
				item := it
				key := "plugin-status-" + item.PluginID + "-" + item.ID
				if item.Command != "" {
					btn := ui.ButtonBase().Key(key).Style(s.Height(theme.HeightMicro), s.Padding(0, theme.Space6), s.Gap(theme.Space4), s.Radius(theme.RadiusXS), s.Align(s.Center), s.Cursor(s.CursorPointer))
					if glassShell {
						btn.Style(s.Height(theme.GlassCapsuleBtnSize), s.Radius(theme.RadiusPill), s.NoShrink(true))
						blockui.GlassBareControlSurface(btn, false, false, false, true)
					} else {
						btn.Style(
							s.Hover(s.Background(pal.Hover)),
							s.Pressed(s.Background(pal.Selected)),
						)
					}
					if item.Tooltip != "" {
						blockui.RichTooltip(btn, blockui.TooltipSpec{
							Placement: blockui.TooltipAbove,
							Rows:      []blockui.TooltipRow{{Trigger: item.Tooltip}},
						})
					}
					btn.Children(func() {
						txtCol := pal.TextSecondary
						if item.Icon != nil && len(item.Icon.StrokePaths) > 0 {
							pluginui.DrawDuoSpec(*item.Icon, theme.IconInline, pal.DuoIconColors(txtCol))
						}
						ui.Text(item.Text).
							Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(txtCol), s.SingleLine(true), s.Ellipsis("…"))
					})
					blockui.Probe(btn, key)
					btn.OnClick(func() {
						sel := ""
						if getSelection != nil {
							sel = getSelection()
						}
						sup.RunCommandAsync(item.PluginID, item.Command, plugins.CommandContext{
							Note:      sup.ActiveNoteRel(),
							File:      getFile(),
							Selection: sel,
							Source:    "status",
						})
					})
				} else {
					wrap := ui.Row().Key(key).Style(s.Height(theme.HeightMicro), s.Padding(0, theme.Space4), s.Gap(theme.Space4), s.Align(s.Center))
					if glassShell {
						wrap.Style(s.NoShrink(true))
					}
					if item.Tooltip != "" {
						blockui.RichTooltip(wrap, blockui.TooltipSpec{
							Placement: blockui.TooltipAbove,
							Rows:      []blockui.TooltipRow{{Trigger: item.Tooltip}},
						})
					}
					wrap.Children(func() {
						if item.Icon != nil && len(item.Icon.StrokePaths) > 0 {
							pluginui.DrawDuoSpec(*item.Icon, theme.IconInline, pal.DuoIconColors(pal.TextSecondary))
						}
						ui.Text(item.Text).
							Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.Ellipsis("…"))
					})
					blockui.Probe(wrap, key)
				}
			}
		}
		if glassShell {
			blockui.GlassCapsuleSurface(row).Style(s.Padding(0, theme.Space4)).Children(func() {
				blockui.ScrollHorizontal().Key("plugin-status-scroll").Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
					ui.Row().Style(s.Height(s.Fill), s.MinWidth(s.Percent(100)), s.Gap(theme.Space4), s.Align(s.Center), s.Justify(s.End)).Children(renderItems)
				})
			})
		} else {
			row.Children(renderItems)
		}
	})
}
