package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ContextMenu attaches a window-drawn popover context menu to el in both
// Liquid Glass and classic solid shells, styled to match MenuSurface and MenuRow.
func ContextMenu(el ui.Element, build func(*ui.Menu)) {
	if !el.Valid() {
		return
	}
	scale := MenuScale()
	glassMode := theme.GlassShellEnabled()
	pal := theme.Ocean()
	el.PopoverMenu(func(m *ui.Menu) {
		WithMenuScale(scale, func() {
			panelAttrs := []s.Attr{
				s.MinWidth(MenuPx(180)),
				s.Padding(MenuPx(theme.MenuPadding)),
				s.Gap(MenuPx(theme.MenuGap)),
				s.Cursor(s.CursorDefault),
				PopoverSpringTransitionFlipped(),
			}
			if glassMode {
				g := pal.Glass(false)
				panelAttrs = append(panelAttrs,
					s.Radius(MenuPx(theme.RadiusMenuG)),
					s.Background(g.MenuBG),
					s.BorderWidth(theme.GlassBorderWidth),
					s.BorderColor(g.MenuBorder),
					ThemeBoxShadows(g.MenuShadows),
				)
			} else {
				panelAttrs = append(panelAttrs,
					s.Radius(MenuPx(theme.RadiusXL)),
					s.Background(pal.Menu),
					s.BorderWidth(1),
					s.BorderColor(pal.MenuBorder),
					ThemeBoxShadows(pal.Shadows(theme.ElevationPopover)),
				)
			}
			if ff := UIFontFeaturesAttr(); ff != (s.Attr{}) {
				panelAttrs = append(panelAttrs, ff)
			}
			m.Style(panelAttrs...)

			if glassMode {
				g := pal.Glass(false)
				m.ItemStyle(
					s.FontSize(MenuPx(theme.FontBody)),
					s.Height(MenuPx(theme.GlassMenuItemHeight)),
					s.Padding(0, MenuPx(theme.Space10)),
					s.Gap(MenuPx(theme.Space8)),
					s.Radius(MenuPx(theme.RadiusListG)),
					s.TextColor(pal.Text),
					s.Hover(s.Background(g.MenuHoverBG), s.TextColor(pal.Text)),
					s.Pressed(s.Background(g.CapsuleActiveBG), s.TextColor(pal.Text)),
				)
			} else {
				m.ItemStyle(
					s.FontSize(MenuPx(theme.FontBody)),
					s.Height(MenuPx(theme.MenuItemHeight)),
					s.Padding(0, MenuPx(theme.Space10)),
					s.Gap(MenuPx(theme.Space8)),
					s.Radius(MenuPx(theme.RadiusSM)),
					s.TextColor(pal.Text),
					s.Hover(s.Background(pal.MenuHover), s.TextColor(pal.Text)),
					s.Pressed(s.Background(pal.Selected), s.TextColor(pal.Text)),
					s.Disabled(s.Opacity(theme.DisabledOpacity)),
				)
			}
			if build != nil {
				build(m)
			}
		})
	})
}

// InputEditMenu gives a text input, text area, or selectable text element
// the window-drawn edit context menu (cut/copy/paste/select all).
func InputEditMenu(in ui.Element) {
	ContextMenu(in, func(m *ui.Menu) { m.EditItems() })
}

// MenuInnerMaxHeight returns the inner scroll viewport cap for a MenuSurface.
func MenuInnerMaxHeight(maxH float32) float32 {
	return max(maxH-MenuPx(theme.MenuPadding)*2-2, 1)
}

// MenuFollowScrollOptions returns ScrollIntoViewOptions that smoothly center-align the active item.
func MenuFollowScrollOptions() ui.ScrollIntoViewOptions {
	return ui.ScrollIntoViewOptions{
		Align:     s.Center,
		Animation: &SpringTactile,
	}
}

// RevealActiveItem smoothly glides el toward the center of its enclosing scroll container.
func RevealActiveItem(el ui.Element) {
	if el.Valid() {
		el.ScrollIntoView(MenuFollowScrollOptions())
	}
}

// RevealOnHighlight center-scrolls el into view when highlighted.
func RevealOnHighlight(el ui.Element, highlighted bool) {
	if !el.Valid() || !highlighted {
		return
	}
	el.ScrollIntoView(ui.ScrollIntoViewOptions{
		Align: s.Center,
	})
}

// RevealOnExpand scrolls el into view using nearest alignment when expanded.
func RevealOnExpand(el ui.Element, expanded bool) {
	if !el.Valid() || !expanded {
		return
	}
	el.ScrollIntoView(ui.ScrollIntoViewOptions{
		Animation: JumpScrollAnimation(true),
	})
}

// ObserveMenuPointer clears *cursor to -1 whenever the pointer moves or scrolls
// over panel so hover and mouse-wheel scrolling cleanly take over from keyboard selection.
func ObserveMenuPointer(panel ui.Element, cursor *int) {
	if !panel.Valid() || cursor == nil {
		return
	}
	panel.OnPointerMove(func(_, _ float32) {
		if *cursor >= 0 {
			*cursor = -1
			Invalidate()
		}
	})
	panel.OnScroll(func(_ ui.ScrollEvent) bool {
		if *cursor >= 0 {
			*cursor = -1
			Invalidate()
		}
		return false
	})
}

// NavigateMenu handles keyboard navigation (Up/Down/Left/Right/Enter) for a floating menu.
func NavigateMenu(panel ui.Element, items []MenuItemSpec, cursor *int) {
	if len(items) == 0 {
		*cursor = -1
		return
	}
	ObserveMenuPointer(panel, cursor)
	active := func(i int) bool { return i >= 0 && i < len(items) && !items[i].Separator && !items[i].Disabled }
	if *cursor < 0 || *cursor >= len(items) || !active(*cursor) {
		*cursor = -1
	}
	move := func(step int) {
		n := len(items)
		cur := *cursor
		if cur < 0 {
			if step > 0 {
				cur = -1
			} else {
				cur = n
			}
		}
		*cursor = -1
		for range items {
			cur = (cur + step + n) % n
			if active(cur) {
				*cursor = cur
				break
			}
		}
		Invalidate()
	}
	activate := func() {
		if !active(*cursor) {
			return
		}
		item := items[*cursor]
		if item.OnClick != nil {
			trackMenu(item.ID)
			item.OnClick()
		}
	}
	panel.OverlayShortcut(0, ui.KeyDown, func() { move(1) })
	panel.OverlayShortcut(0, ui.KeyUp, func() { move(-1) })
	panel.OverlayShortcut(0, ui.KeyLeft, func() { move(-1) })
	panel.OverlayShortcut(0, ui.KeyRight, func() {
		if active(*cursor) && items[*cursor].HasSubmenu {
			activate()
			return
		}
		move(1)
	})
	panel.OverlayShortcut(0, ui.KeyEnter, activate)

	suppressHover := *cursor >= 0
	for i := range items {
		items[i].SuppressHover = suppressHover
	}
}

var menuNavKeys = []ui.Key{ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyEnter}

// ReserveMenuNavKeys claims the menu navigation keys for the window.
func ReserveMenuNavKeys() {
	for _, k := range menuNavKeys {
		ui.Shortcut(0, k, func() {})
	}
}
