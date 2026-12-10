package app

import (
	"fmt"

	"block/internal/icons"
	"block/internal/theme"
	blockui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	codeed "github.com/egoist/mygo/ui/editor"
)

const sourceFindInputW float32 = 180

func shortcutLabel(mac, other string) string {
	if theme.IsMacOS() {
		return mac
	}
	return other
}

// renderSourceFindBar replaces the code editor's stock find bar with a slim
// one matching the note find bar: one row, replace folded behind a chevron,
// only the case and regex options kept.
func renderSourceFindBar(bar ui.Element, f *codeed.FindBar) {
	pal := theme.Ocean()
	canReplace := f.CanReplace()
	padLeft := theme.Space10
	if canReplace {
		padLeft = theme.Space4
	}
	bar.Style(
		s.Top(theme.Space8),
		s.Margin(0, theme.Space20, 0, theme.Space8),
		s.Padding(theme.Space4, theme.Space4, theme.Space4, padLeft),
	)
	glassShell := theme.GlassShellEnabled()
	itemRadius := float32(0)
	if glassShell {
		bar.Style(s.Top(theme.GlassShellPad), s.Margin(0, theme.GlassShellPad, 0, theme.GlassShellPad))
		itemRadius = theme.RadiusListG
	}
	blockui.FloatingSurface(bar, blockui.FloatingFindBar)
	bar.Style(s.Origin(1, 0), blockui.PopoverSpringTransitionDir(0, -4))
	blockui.Probe(bar, "source-find-bar")
	if h := bar.Bounds().H; h > 0 {
		blockui.RegisterCornerDockItem(blockui.CornerDockEditor, blockui.CornerDockItem{
			Key:   "source-findbar-spacer",
			Order: blockui.CornerDockOrderFindBar,
			Render: func() {
				ui.Box().Key("source-findbar-spacer").Style(s.Width(1), s.Height(h)).PassThrough(true)
			},
		})
	}

	bar.Children(func() {
		ui.Column().Style(s.Gap(theme.Space4)).Children(func() {
			ui.Row().Key("source-find-row").Style(s.Gap(theme.Space4), s.Align(s.Center)).Children(func() {
				if canReplace {
					replacing := f.Replacing().Get()
					glyph, label := icons.ChevronRight, theme.Tr("展开替换", "Show replace")
					if replacing {
						glyph, label = icons.ChevronDown, theme.Tr("收起替换", "Hide replace")
					}
					blockui.IconButton(glyph, blockui.IconButtonOptions{
						ID: "source-find-replace-toggle", Label: label, Tooltip: label,
						Shortcut: shortcutLabel("⌥⌘F", "Ctrl+H"),
						Size:     theme.HeightControl, IconSize: theme.IconInline, Radius: itemRadius,
					}).OnClick(func() {
						f.Replacing().Set(!f.Replacing().Peek())
						blockui.Invalidate()
					})
				}
				queryVal := f.Query().Get()
				icons.DrawAnimated(icons.FindSearch, theme.IconRow, pal.DuoIconColors(pal.TextSecondary), queryVal != "")

				in := ui.TextInputBase(f.Query())
				in.Placeholder(theme.Tr("查找…", "Find…")).Key("source-find-input").Style(s.Width(sourceFindInputW), s.Height(theme.HeightCompact), s.Padding(0), s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.CaretColor(pal.Accent), s.PlaceholderColor(pal.Placeholder)).Label("source-find-input").FocusRing(false)
				if glassShell {
					in.Style(s.Shrink(1), s.MinWidth(2*theme.Space24))
				}
				f.QueryInput(in).OnTextKey(blockui.TakeHostChord)
				blockui.InputEditMenu(in.Element)
				blockui.Probe(in.Element, "source-find-input")

				sourceFindOption(f.CaseSensitive(), "Aa", theme.Tr("区分大小写", "Match case"))
				sourceFindOption(f.Regexp(), ".*", theme.Tr("正则表达式", "Regular expression"))

				count, cur := f.Matches()
				countText, countColor := "", pal.TextSecondary
				switch {
				case f.Err() != nil:
					countText, countColor = theme.Tr("无效", "Invalid"), pal.Danger
				case queryVal == "":
				case count == 0:
					countText = theme.Tr("无结果", "No results")
				default:
					countText = fmt.Sprintf("%d / %d", cur+1, count)
				}
				ui.Row().Style(s.Padding(0, theme.Space6, 0, theme.Space6), s.Align(s.Center)).Children(func() {
					blockui.ApplyUIFontFeatures(ui.Text(countText).Style(s.FontSize(theme.FontMeta), s.TextColor(countColor), s.SingleLine(true)), "tnum")
				})

				ui.Box().Style(s.Width(1), s.Height(theme.IconChrome), s.Margin(0, theme.Space2), s.Background(pal.SidebarBorder))

				blockui.IconButton(icons.ChevronUp, blockui.IconButtonOptions{
					ID: "source-find-prev", Label: theme.Tr("上一处", "Previous match"), Tooltip: theme.Tr("上一处", "Previous match"),
					Shortcut: shortcutLabel("⇧↩", "Shift+Enter"),
					Size:     theme.HeightControl, IconSize: theme.IconInline, Radius: itemRadius, Disabled: count == 0,
				}).OnClick(func() {
					f.Previous()
				})
				blockui.IconButton(icons.ChevronDown, blockui.IconButtonOptions{
					ID: "source-find-next", Label: theme.Tr("下一处", "Next match"), Tooltip: theme.Tr("下一处", "Next match"),
					Shortcut: shortcutLabel("↩", "Enter"),
					Size:     theme.HeightControl, IconSize: theme.IconInline, Radius: itemRadius, Disabled: count == 0,
				}).OnClick(func() {
					f.Next()
				})
				blockui.IconButton(icons.Close, blockui.IconButtonOptions{
					ID: "source-find-close", Label: theme.Tr("关闭查找", "Close find"), Tooltip: theme.Tr("关闭查找", "Close find"),
					Shortcut: "Esc",
					Size:     theme.HeightControl, IconSize: theme.IconInline, Radius: itemRadius,
				}).OnClick(func() {
					f.Close()
				})
			})
			if canReplace && f.Replacing().Get() {
				renderSourceReplaceRow(f)
			}
		})
	})
}

func renderSourceReplaceRow(f *codeed.FindBar) {
	pal := theme.Ocean()
	ui.Row().Key("source-find-replace-row").Style(s.Gap(theme.Space4), s.Align(s.Center), blockui.CascadeItemTransition(0, true)).Children(func() {
		ui.Box().Style(s.Width(theme.HeightControl+theme.Space4+theme.IconRow), s.Height(theme.IconRow))

		in := ui.TextInputBase(f.Replacement())
		in.Placeholder(theme.Tr("替换为…", "Replace…")).Key("source-find-replace-input").Style(s.Width(sourceFindInputW), s.Height(theme.HeightCompact), s.Padding(0), s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.CaretColor(pal.Accent), s.PlaceholderColor(pal.Placeholder)).Label("source-find-replace-input").FocusRing(false)
		if theme.GlassShellEnabled() {
			in.Style(s.Shrink(1), s.MinWidth(2*theme.Space24))
		}
		f.ReplacementInput(in).OnTextKey(blockui.TakeHostChord)
		blockui.InputEditMenu(in.Element)
		blockui.Probe(in.Element, "source-find-replace-input")

		ui.Box().Style(s.Grow(1))
		count, _ := f.Matches()
		none := count == 0
		blockui.ActionButtonWithOptions(blockui.ActionButtonOptions{
			ID: "source-find-replace-one", Label: theme.Tr("替换", "Replace"), Style: blockui.ButtonGhost,
			Height: theme.HeightControl, PaddingX: theme.Space8, RegularWeight: true, Disabled: none,
		}).OnClick(func() {
			f.Replace()
		})
		blockui.ActionButtonWithOptions(blockui.ActionButtonOptions{
			ID: "source-find-replace-all", Label: theme.Tr("全部替换", "Replace all"), Style: blockui.ButtonGhost,
			Height: theme.HeightControl, PaddingX: theme.Space8, RegularWeight: true, Disabled: none,
		}).OnClick(func() {
			f.ReplaceAll()
		})
	})
}

// sourceFindOption is a small text toggle for a search option; it keeps the
// keyboard in the query field.
func sourceFindOption(on *ui.Signal[bool], label, tip string) {
	pal := theme.Ocean()
	active := on.Get()
	b := ui.ToggleBase(on).Style(s.Width(theme.HeightMicro), s.Height(theme.HeightMicro), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer)).Label(tip).KeepFocus()
	color := pal.TextSecondary
	if theme.GlassShellEnabled() {
		blockui.Tooltip(b, tip)
	} else {
		b.Tooltip(tip)
	}
	blockui.ListRowSurface(b, active, false)
	if active {
		color = pal.Accent
	}
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontMeta), s.TextColor(color), s.SingleLine(true))
	})
}
