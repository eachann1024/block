package app

import (
	"fmt"
	"strings"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// Responsive titlebar breakpoints: evaluated against both viewport width and
	// remaining width after subtracting the left cell (sidebar/traffic lights) and
	// right window-control inset (Windows/Linux), so wide docked sidebars never crowd
	// out built-in tools or tabs.
	titlebarNarrowBreakpoint float32 = 720
	titlebarNarrowAvailW     float32 = 520
	titlebarTightAvailW      float32 = 420
)

type pluginButtonDragItem struct {
	SlotID   string
	FromTray bool
}

func titlebarAvailableWidth(vpW, leftW, rightInset float32) float32 {
	if vpW <= 0 {
		return 0
	}
	tailPad := float32(titlebarActionTrailing)
	if !theme.IsMacOS() {
		tailPad = 0
		if rightInset > 0 {
			tailPad = rightInset + 8
		}
	}
	return max(vpW-leftW-tailPad, 1)
}

func isNarrowTitlebar(vpW, availW float32) bool {
	if vpW <= 0 {
		return false
	}
	return vpW < titlebarNarrowBreakpoint || (availW > 0 && availW < titlebarNarrowAvailW)
}

// isTightTitlebar reports when even secondary non-note clusters (like the image/SVG zoom
// pill) must fold into the page menu so tabs and built-in tools keep breathing room.
func isTightTitlebar(availW float32) bool {
	return availW > 0 && availW < titlebarTightAvailW
}

func cleanSlotList(slots []string, skip map[string]bool) []string {
	if len(slots) == 0 {
		return nil
	}
	out := make([]string, 0, len(slots))
	seen := make(map[string]bool, len(slots))
	for _, raw := range slots {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] || (skip != nil && skip[id]) {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// partitionPluginButtons splits visible plugin buttons into pinned and unpinned lists:
// explicit unpinned wins, then explicit pinned, then each button's DefaultPinned.
func partitionPluginButtons(buttons []plugins.ResolvedTitlebarButton, pinned, unpinned []string) (pinnedList, unpinnedList []plugins.ResolvedTitlebarButton, pinnedSet map[string]bool) {
	pinnedSet = make(map[string]bool, len(buttons))
	if len(buttons) == 0 {
		return nil, nil, pinnedSet
	}
	bySlot := make(map[string]plugins.ResolvedTitlebarButton, len(buttons))
	order := make([]string, 0, len(buttons))
	for _, b := range buttons {
		slot := pluginButtonSlotID(b)
		if slot == "" {
			continue
		}
		if _, exists := bySlot[slot]; !exists {
			order = append(order, slot)
		}
		bySlot[slot] = b
	}

	unpinnedOrder := cleanSlotList(unpinned, nil)
	unpinnedSkip := make(map[string]bool, len(unpinnedOrder))
	for _, id := range unpinnedOrder {
		unpinnedSkip[id] = true
	}
	pinnedOrder := cleanSlotList(pinned, unpinnedSkip)

	placed := make(map[string]bool, len(bySlot))
	for _, id := range pinnedOrder {
		if b, ok := bySlot[id]; ok {
			pinnedList = append(pinnedList, b)
			pinnedSet[id] = true
			placed[id] = true
		}
	}
	for _, id := range unpinnedOrder {
		if b, ok := bySlot[id]; ok {
			unpinnedList = append(unpinnedList, b)
			placed[id] = true
		}
	}
	for _, id := range order {
		if placed[id] {
			continue
		}
		b := bySlot[id]
		if b.DefaultPinned {
			pinnedList = append(pinnedList, b)
			pinnedSet[id] = true
		} else {
			unpinnedList = append(unpinnedList, b)
		}
	}
	return pinnedList, unpinnedList, pinnedSet
}

func materializePluginSlotLists(pinned, unpinned []string, buttons []plugins.ResolvedTitlebarButton) (nextPinned, nextUnpinned []string, pinnedSet map[string]bool) {
	pinnedList, unpinnedList, pinnedSet := partitionPluginButtons(buttons, pinned, unpinned)
	nextPinned = make([]string, 0, len(pinnedList))
	nextUnpinned = make([]string, 0, len(unpinnedList))
	live := make(map[string]bool, len(pinnedList)+len(unpinnedList))
	for _, b := range pinnedList {
		id := pluginButtonSlotID(b)
		nextPinned = append(nextPinned, id)
		live[id] = true
	}
	for _, b := range unpinnedList {
		id := pluginButtonSlotID(b)
		nextUnpinned = append(nextUnpinned, id)
		live[id] = true
	}
	// Preserve stale (disabled/uninstalled) plugin preferences without duplicating live ones.
	staleUnpinned := cleanSlotList(unpinned, live)
	staleUnpinnedSet := make(map[string]bool, len(staleUnpinned))
	for _, id := range staleUnpinned {
		staleUnpinnedSet[id] = true
		nextUnpinned = append(nextUnpinned, id)
	}
	skipForPinned := make(map[string]bool, len(live)+len(staleUnpinnedSet))
	for id := range live {
		skipForPinned[id] = true
	}
	for id := range staleUnpinnedSet {
		skipForPinned[id] = true
	}
	for _, id := range cleanSlotList(pinned, skipForPinned) {
		nextPinned = append(nextPinned, id)
		pinnedSet[id] = true
	}
	return nextPinned, nextUnpinned, pinnedSet
}

func removeSlotFromList(list []string, slotID string) []string {
	out := make([]string, 0, len(list))
	for _, id := range list {
		if id != slotID {
			out = append(out, id)
		}
	}
	return out
}

func insertSlotInList(list []string, slotID, targetSlotID string, after bool) []string {
	if targetSlotID != "" {
		for i, id := range list {
			if id == targetSlotID {
				idx := i
				if after {
					idx = i + 1
				}
				out := make([]string, 0, len(list)+1)
				out = append(out, list[:idx]...)
				out = append(out, slotID)
				out = append(out, list[idx:]...)
				return out
			}
		}
	}
	if after {
		return append(list, slotID)
	}
	out := make([]string, 0, len(list)+1)
	out = append(out, slotID)
	out = append(out, list...)
	return out
}

// TogglePinnedPluginSlot moves slotID between pinned and unpinned lists with no cap.
func TogglePinnedPluginSlot(pinned, unpinned []string, buttons []plugins.ResolvedTitlebarButton, slotID string) (nextPinned, nextUnpinned []string) {
	slotID = strings.TrimSpace(slotID)
	if slotID == "" {
		return pinned, unpinned
	}
	curPinned, curUnpinned, pinnedSet := materializePluginSlotLists(pinned, unpinned, buttons)
	if pinnedSet[slotID] {
		nextPinned = removeSlotFromList(curPinned, slotID)
		nextUnpinned = insertSlotInList(removeSlotFromList(curUnpinned, slotID), slotID, "", false)
		return nextPinned, nextUnpinned
	}
	nextUnpinned = removeSlotFromList(curUnpinned, slotID)
	nextPinned = insertSlotInList(removeSlotFromList(curPinned, slotID), slotID, "", true)
	return nextPinned, nextUnpinned
}

// ReorderPluginSlot moves slotID to the target list (pinned or unpinned) relative to targetSlotID.
func ReorderPluginSlot(pinned, unpinned []string, buttons []plugins.ResolvedTitlebarButton, slotID, targetSlotID string, after, targetPinned bool) (nextPinned, nextUnpinned []string) {
	slotID = strings.TrimSpace(slotID)
	targetSlotID = strings.TrimSpace(targetSlotID)
	if slotID == "" {
		return pinned, unpinned
	}
	curPinned, curUnpinned, _ := materializePluginSlotLists(pinned, unpinned, buttons)
	nextPinned = removeSlotFromList(curPinned, slotID)
	nextUnpinned = removeSlotFromList(curUnpinned, slotID)
	if targetPinned {
		nextPinned = insertSlotInList(nextPinned, slotID, targetSlotID, after)
	} else {
		nextUnpinned = insertSlotInList(nextUnpinned, slotID, targetSlotID, after)
	}
	return nextPinned, nextUnpinned
}

// splitPluginTitlebarButtons partitions plugin buttons into pinned vs unpinned,
// budgets only pinned buttons against free titlebar width, and places width-overflowed pinned
// buttons ahead of unpinned buttons in tray.
func splitPluginTitlebarButtons(p TitlebarProps, vpW, availW float32) (inline, tray []plugins.ResolvedTitlebarButton, pinnedSet map[string]bool) {
	pinnedList, unpinnedList, pinnedSet := partitionPluginButtons(p.PluginButtons, p.PinnedPluginSlots, p.UnpinnedPluginSlots)
	limit := pluginInlineLimit(p, vpW, availW, len(pinnedList))
	inline = pinnedList[:limit]
	overflowCount := len(pinnedList) - limit
	if overflowCount > 0 || len(unpinnedList) > 0 {
		tray = make([]plugins.ResolvedTitlebarButton, 0, overflowCount+len(unpinnedList))
		tray = append(tray, pinnedList[limit:]...)
		tray = append(tray, unpinnedList...)
	}
	return inline, tray, pinnedSet
}

// pluginInlineLimit decides how many pinned plugin buttons sit inline: every pinned button
// that fits in the titlebar's real free space stays inline; only the rest fold into tray.
func pluginInlineLimit(p TitlebarProps, vpW, availW float32, n int) int {
	if m := p.MenuState; m != nil && m.pluginLimitReady {
		return min(m.pluginInlineN, n)
	}
	return pluginInlineLimitFor(p, vpW, availW, n)
}

func pluginInlineLimitFor(p TitlebarProps, vpW, availW float32, n int) int {
	m := p.MenuState
	if vpW <= 0 || n == 0 || m == nil || m.pluginCenterW <= 0 {
		return n
	}
	budget := m.pluginCenterW - pluginCenterNeed(p) + m.pluginZoneW
	for limit := n; limit > 0; limit-- {
		if pluginZoneWidth(limit) <= budget {
			return limit
		}
	}
	return 0
}

// pluginSlotW is one titlebar button plus the tail row gap.
const pluginSlotW = float32(theme.ChromeBoxSize) + 4

func pluginZoneWidth(inline int) float32 {
	return float32(inline) * pluginSlotW
}

// pluginCenterNeed is the center cell width the tabs/title keep before plugin buttons
// may claim the rest; multiple tabs keep their full titles, so plugins fold first.
func pluginCenterNeed(p TitlebarProps) float32 {
	if m := p.MenuState; m != nil && len(p.Tabs) > 1 && m.tabsNeedW > 0 {
		return m.tabsNeedW
	}
	switch n := len(p.Tabs); {
	case n == 0:
		return 140
	case n == 1:
		return 260
	default:
		return min(float32(n)*tabMinW+float32(theme.ChromeBoxSize)+12, 420)
	}
}

func pluginButtonSlotID(b plugins.ResolvedTitlebarButton) string {
	if b.SlotID != "" {
		return b.SlotID
	}
	return plugins.PluginTitlebarSlotID(b.PluginID, b.ID)
}

func pluginButtonLabel(b plugins.ResolvedTitlebarButton) string {
	return nonEmptyOr(b.Tooltip, b.ID)
}

// renderPageMoreExtensionsSection renders the sticky bottom "Extensions" tray inside
// the page-more menu, supporting click, keyboard highlight, pin/unpin, and drag-and-drop.
func renderPageMoreExtensionsSection(

	p TitlebarProps,
	tray []plugins.ResolvedTitlebarButton,
	pinnedSet map[string]bool,
	navItems []blockui.MenuItemSpec,
	trayStartIdx int,
	hasAbove bool,
	availW float32,
) {
	c := ui.Current()
	if len(tray) == 0 {
		return
	}
	pal := theme.Ocean()
	vpW, _ := blockui.WindowSize(c)
	narrow := isNarrowTitlebar(vpW, availW)

	if hasAbove {
		blockui.MenuRow(blockui.MenuItemSpec{Separator: true}, false)
	}

	extSection := ui.Column().Key("page-more-extensions").Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(theme.MenuGap))
	trayMaxH := float32(5)*theme.MenuItemHeight + float32(4)*theme.MenuGap

	extSection.Children(func() {
		ui.Row().Key("page-more-extensions-header").Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(theme.Space4, theme.Space10, theme.Space2, theme.Space10), s.Align(s.Center)).
			Children(func() {
				ui.Text(theme.Tr("拓展", "Extensions")).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
					theme.WeightControl)), s.TextColor(pal.MenuMuted), s.SingleLine(true))
			})

		blockui.Scroll(blockui.PersistScroll("titlebar-plugin-tray")).Style(s.Width(s.Fill), s.MaxHeight(trayMaxH)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.MenuGap)).Children(func() {
				for i, raw := range tray {
					b := raw
					slotID := pluginButtonSlotID(b)
					navIdx := trayStartIdx + i
					pinned := pinnedSet[slotID]
					kbActive := p.MenuState != nil && navIdx == p.MenuState.MenuCursor
					rowKey := "titlebar-plugin-menu-row:" + slotID
					row := ui.Row().Key(rowKey).Style(s.Width(s.Fill), s.Height(theme.MenuItemHeight), s.Padding(0, theme.Space6-1, 0, theme.Space10-1), s.Gap(theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusMD))
					blockui.RevealOnHighlight(row, kbActive)
					if kbActive && p.MenuState != nil && p.MenuState.MenuRevealCursor {
						blockui.RevealActiveItem(row)
					}

					if p.OnReorderPluginButton != nil {
						var trayDropOver, trayDropAfter bool
						row.OnDragOver(func(dragged pluginButtonDragItem, over bool) {
							next := over && dragged.SlotID != "" && dragged.SlotID != slotID
							if trayDropOver != next {
								trayDropOver = next
								row.Repaint()
							}
						})
						row.OnDragMove(func(dragged pluginButtonDragItem, at ui.Point) {
							if dragged.SlotID == "" || dragged.SlotID == slotID {
								return
							}
							bRect := row.Bounds()
							after := bRect.H > 0 && at.Y >= bRect.Y+bRect.H*0.5
							if !trayDropOver || trayDropAfter != after {
								trayDropOver = true
								trayDropAfter = after
								row.Repaint()
							}
						})
						row.OnDrop(func(dropped pluginButtonDragItem, at ui.Point) {
							trayDropOver = false
							if dropped.SlotID != "" && dropped.SlotID != slotID {
								bRect := row.Bounds()
								after := bRect.H > 0 && at.Y >= bRect.Y+bRect.H*0.5
								p.OnReorderPluginButton(dropped.SlotID, slotID, after, false)
								blockui.Invalidate()
							} else {
								row.Repaint()
							}
						})
						row.DrawOver(func(pt *ui.Painter, rect ui.Rect) {
							if !trayDropOver {
								return
							}
							y := rect.Y
							if trayDropAfter {
								y = rect.Y + rect.H - 2
							}
							pt.Fill(ui.Rect{X: rect.X + 6, Y: y, W: max(rect.W-12, 16), H: 2}, pal.Accent, 1)
						})
					}

					suppressHover := navIdx < len(navItems) && navItems[navIdx].SuppressHover
					row.OnHover(func(in bool) {
						if p.MenuState == nil {
							return
						}
						if in && !suppressHover {
							p.MenuState.HoverPluginSlotID = slotID
						} else if !in && p.MenuState.HoverPluginSlotID == slotID {
							p.MenuState.HoverPluginSlotID = ""
						}
					})
					rowBG, rowBorder := s.Transparent, s.Transparent
					switch {
					case b.Active && kbActive:
						rowBG, rowBorder = pal.Selected, pal.Accent
					case b.Active:
						rowBG = pal.Selected
					case kbActive:
						rowBG = pal.MenuHover
					}
					blockui.AnimateSurfaceColors(row, rowBG, rowBorder, true)
					if !suppressHover && !b.Active && !kbActive {
						row.Style(s.Hover(s.Background(pal.MenuHover)))
					}

					row.Children(func() {
						label := pluginButtonLabel(b)
						selID := "titlebar-plugin-menu:" + slotID
						sel := ui.ButtonBase().Key(selID).Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(theme.Space8), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer)).Label(label)
						if p.MenuState != nil && (p.OnReorderPluginButton != nil || p.OnSetPluginToolbarPosition != nil) {
							p.MenuState.PluginDragGate.Attach(sel, "tray:"+slotID, pluginButtonDragItem{SlotID: slotID, FromTray: true}, blockui.DefaultDragThreshold)
						}
						sel.Children(func() {
							ic := pal.DuoIconColors(pal.MenuIcon)
							pluginui.DrawDuoSpecAnimated(b.Icon, theme.IconRow, ic, b.Active || kbActive)
							ui.Text(label).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
							badge := strings.TrimSpace(b.Badge)
							if badge != "" {
								if isDotBadge(badge) {
									ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Background(pal.Accent))
								} else {
									ui.Box().Style(s.Height(16), s.MinWidth(16), s.Padding(0, theme.Space4, 0, theme.Space4), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.Background(pal.Accent)).
										Children(func() {
											ui.Text(badge).Style(s.FontSize(theme.FontMicro), s.LineHeight(1), s.FontWeight(s.Weight(
												theme.WeightControl)), s.TextColor(pal.AccentText), s.SingleLine(true))
										})
								}
							}
							if b.Active {
								icons.DrawAnimated(icons.Check, theme.IconMenuCheck, pal.MinimalIconColors(pal.Text), kbActive)
							}
						})
						sel.OnClick(func() {
							if navIdx < len(navItems) && navItems[navIdx].OnClick != nil {
								navItems[navIdx].OnClick()
							}
						})
						if p.OnTogglePinPlugin != nil {
							var pinA11y, pinTip string
							if pinned {
								pinA11y = fmt.Sprintf(theme.Tr("取消固定「%s」", "Unpin %s"), label)
								if narrow {
									pinTip = theme.Tr("取消固定（窗口加宽后常驻顶栏）", "Unpin (shown inline when wider)")
								} else {
									pinTip = theme.Tr("取消固定", "Unpin from Titlebar")
								}
							} else {
								pinA11y = fmt.Sprintf(theme.Tr("固定「%s」到顶栏", "Pin %s to Titlebar"), label)
								pinTip = theme.Tr("固定到顶栏", "Pin to Titlebar")
							}
							pinBtn := blockui.IconButton(icons.Pin, blockui.IconButtonOptions{
								ID:          "titlebar-plugin-pin:" + slotID,
								Label:       pinA11y,
								Tooltip:     pinTip,
								Shortcut:    "P",
								Size:        theme.TreeMoreBtnSize,
								IconSize:    theme.IconInline,
								Radius:      theme.RadiusSM,
								Active:      pinned,
								ActiveStyle: blockui.ActiveAccentFlat,
								AlwaysDuo:   pinned,
							}).KeepFocus()
							pinBtn.OnClick(func() {
								p.OnTogglePinPlugin(slotID)
							})
						}
					})
				}
			})
		})
	})

	if p.OnReorderPluginButton != nil {
		extSection.OnDrop(func(dropped pluginButtonDragItem, _ ui.Point) {
			if dropped.SlotID != "" {
				p.OnReorderPluginButton(dropped.SlotID, "", true, false)
				blockui.Invalidate()
			}
		})
	}
}

func renderPluginContextMenu(p TitlebarProps, availW float32) {
	c := ui.Current()
	vpW, _ := blockui.WindowSize(c)
	slotID := p.MenuState.PluginCtxSlotID
	inline, _, _ := splitPluginTitlebarButtons(p, vpW, availW)
	var target *plugins.ResolvedTitlebarButton
	for i := range inline {
		if pluginButtonSlotID(inline[i]) == slotID {
			target = &inline[i]
			break
		}
	}
	if target == nil {
		p.MenuState.Close()
		return
	}
	var items []blockui.MenuItemSpec
	for _, pm := range target.Menu {
		pmItem := pm
		spec := blockui.MenuItemSpec{
			ID:       "titlebar-plugin-ctx-custom:" + pmItem.PluginID + "/" + pmItem.ID,
			Label:    pmItem.Title,
			Shortcut: pmItem.Shortcut,
			OnClick: func() {
				p.MenuState.Close()
				if p.OnPluginMenuItem != nil {
					p.OnPluginMenuItem(pmItem)
				}
			},
		}
		if len(pmItem.Icon.StrokePaths) > 0 {
			icSpec := pmItem.Icon
			spec.CustomIcon = func(size float32, colors theme.IconColors) {
				pluginui.DrawDuoSpec(icSpec, size, colors)
			}
		}
		items = append(items, spec)
	}
	if p.OnTogglePinPlugin != nil {
		if len(items) > 0 {
			items = append(items, blockui.MenuItemSpec{Separator: true})
		}
		icPin := icons.Pin
		items = append(items, blockui.MenuItemSpec{
			ID:    "titlebar-plugin-ctx-pin",
			Label: theme.Tr("取消固定", "Unpin from Titlebar"),
			Icon:  &icPin,
			OnClick: func() {
				saved := p.OnTogglePinPlugin(slotID)
				if saved {
					p.MenuState.MenuTrigger = &p.MenuState.PageMoreTrigger
				}
				p.MenuState.CloseAndRestoreFocus()
			},
		})
	}
	if len(items) == 0 {
		p.MenuState.Close()
		return
	}
	renderTitlebarAnchoredMenu(p, titlebarMenuSpec{
		Key:        "titlebar-plugin-ctx-menu",
		Anchor:     p.MenuState.PluginCtxAnchor,
		AlignRight: true,
		Width:      204,
		Items:      items,
	})
}
