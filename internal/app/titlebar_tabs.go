package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Tab metrics (thinkly-fast app_tabs_menu.rs / app_tabs.rs).
const (
	tabAnimMs           = 100
	tabBasisW           = 220
	tabMinW             = 120
	tabEdgeFadeW        = 18
	tabListMenuW        = 300
	tabMaxW             = 220
	tabCloseSlot        = 18
	singleTabMaxW       = 240
	tabPillH            = 28
	tabStripGap         = 6
	tabDragSpacerW      = 16
	tabGhostMinW        = 96
	tabGhostMaxW        = 180
	tabGhostDefaultExtW = 124
	tabGhostHysteresis  = 8
)

var tabFileDropOptions = transfer.DropOptions{
	Formats:    []transfer.Format{transfer.FileList},
	Operations: transfer.Copy,
}

// tabBarDragPayload unifies sidebar note drags and tab-reorder drags on a
// single ui.DragOver / ui.Drop registration because mygo stores one accepts
// predicate per element.
type tabBarDragPayload interface {
	tabBarDragInfo() (paths []string, isTab bool)
}

func (d treeDragItem) tabBarDragInfo() ([]string, bool) {
	if len(d.FilePaths) > 0 {
		return d.FilePaths, false
	}
	if d.IsDir || d.Path == "" {
		return nil, false
	}
	return []string{d.Path}, false
}

func (d tabDragItem) tabBarDragInfo() ([]string, bool) {
	if d.Path == "" {
		return nil, true
	}
	return []string{d.Path}, true
}

func measureTabTextW(label string) float32 {
	if label == "" {
		return 0
	}
	lay := ui.ShapeText(label, style.Of(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightRegular))), 0)
	if lay == nil {
		return 0
	}
	return lay.Width
}

func ghostPillWidth(label string, external bool) float32 {
	if external && label == "" {
		return tabGhostDefaultExtW
	}
	w := measureTabTextW(label)
	w += 2*theme.Space10 + theme.IconInline + theme.Space6 + 4
	return min(max(w, tabGhostMinW), tabGhostMaxW)
}

func shouldShowGhostSlot(p TitlebarProps, m *TabMenuState) bool {
	if m == nil || !m.GhostActive {
		return false
	}
	if m.GhostSourcePath != "" {
		if srcIdx := slices.Index(p.Tabs, m.GhostSourcePath); srcIdx >= 0 {
			if m.GhostIndex == srcIdx || m.GhostIndex == srcIdx+1 {
				return false
			}
		}
	}
	return true
}

func recordTabGhostMid(m *TabMenuState, ix, total int, r ui.Rect) {
	if m == nil || m.GhostActive || r.W <= 0 || ix < 0 || ix >= total {
		return
	}
	if len(m.ghostTabMids) != total {
		m.ghostTabMids = make([]float32, total)
	}
	if len(m.ghostTabRects) != total {
		m.ghostTabRects = make([]ui.Rect, total)
	}
	m.ghostTabMids[ix] = r.X + r.W*0.5
	m.ghostTabRects[ix] = r
}

func computeTabInsertIndex(m *TabMenuState, tabCount int, winX float32) int {
	if tabCount <= 0 {
		return 0
	}
	if m == nil || len(m.ghostTabMids) != tabCount {
		return tabCount
	}
	if m.GhostActive && m.GhostIndex >= 0 && m.GhostIndex <= tabCount {
		keep := true
		if m.GhostIndex > 0 && winX < m.ghostTabMids[m.GhostIndex-1]-tabGhostHysteresis {
			keep = false
		}
		if m.GhostIndex < tabCount && winX > m.ghostTabMids[m.GhostIndex]+tabGhostHysteresis {
			keep = false
		}
		if keep {
			return m.GhostIndex
		}
	}
	for i, mid := range m.ghostTabMids {
		if winX < mid {
			return i
		}
	}
	return tabCount
}

func handleTitlebarTabDrop(p TitlebarProps, containerEl ui.Element) bool {
	m := p.MenuState
	if p.InSettings || p.AIImmersive {
		m.ClearGhost()
		return false
	}

	b := containerEl.Bounds()
	resolveInsertIdxAt := func(winX float32, hasPos bool) int {
		if !hasPos {
			if m != nil && m.ghostHasHitX {
				winX = m.ghostLastHitX
			} else {
				winX = b.X + b.W
			}
		} else if m != nil {
			m.ghostLastHitX = winX
			m.ghostHasHitX = true
		}
		return computeTabInsertIndex(m, len(p.Tabs), winX)
	}

	// 1 & 2. Unified in-app drag-in: sidebar note(s) (treeDragItem) + tab reorder (tabDragItem).
	if p.OnDropNoteToTab != nil || (len(p.Tabs) > 1 && p.OnReorderTab != nil) {
		updateInAppGhost := func(dragged tabBarDragPayload, winX float32, hasPos bool) {
			if dragged == nil || m == nil {
				return
			}
			paths, isTab := dragged.tabBarDragInfo()
			if len(paths) == 0 || !((!isTab && p.OnDropNoteToTab != nil) || (isTab && len(p.Tabs) > 1 && p.OnReorderTab != nil)) {
				return
			}
			path := paths[0]
			insertIdx := resolveInsertIdxAt(winX, hasPos)
			label := tabTitle(path)
			if len(paths) > 1 {
				label = fmt.Sprintf("%s +%d", label, len(paths)-1)
			}
			ext := isTab && isExternalFile(path, p.NotebookPath)
			changed := !m.GhostActive || m.GhostIndex != insertIdx || m.GhostSourcePath != path
			m.GhostActive = true
			m.GhostIndex = insertIdx
			m.GhostLabel = label
			m.GhostExternal = ext
			m.GhostSourcePath = path
			m.GhostWidth = ghostPillWidth(label, ext)
			if changed {
				containerEl.Repaint()
			}
		}
		containerEl.OnDragOver(func(dragged tabBarDragPayload, over bool) {
			if !over {
				if m != nil && m.GhostActive {
					m.ClearGhost()
					containerEl.Repaint()
				}
				return
			}
			updateInAppGhost(dragged, 0, false)
		})
		containerEl.OnDragMove(func(dragged tabBarDragPayload, at ui.Point) {
			updateInAppGhost(dragged, at.X, true)
		})
		containerEl.OnDrop(func(dropped tabBarDragPayload, at ui.Point) {
			if dropped == nil {
				m.ClearGhost()
				blockui.Invalidate()
				return
			}
			insertIdx := resolveInsertIdxAt(at.X, true)
			paths, isTab := dropped.tabBarDragInfo()
			m.ClearGhost()
			if len(paths) > 0 {
				if !isTab && p.OnDropNoteToTab != nil {
					for i, fp := range paths {
						p.OnDropNoteToTab(fp, insertIdx+i)
					}
				} else if isTab && len(p.Tabs) > 1 && p.OnReorderTab != nil {
					path := paths[0]
					srcIdx := slices.Index(p.Tabs, path)
					if srcIdx >= 0 && insertIdx != srcIdx && insertIdx != srcIdx+1 {
						if insertIdx <= 0 {
							if p.Tabs[0] != path {
								p.OnReorderTab(path, p.Tabs[0], false)
							}
						} else {
							targetIdx := min(insertIdx-1, len(p.Tabs)-1)
							if p.Tabs[targetIdx] != path {
								p.OnReorderTab(path, p.Tabs[targetIdx], true)
							}
						}
					}
				}
			}
			blockui.Invalidate()
		})
	}

	// 3. External OS file drag-in (e.g. Finder).
	if p.AcceptsFileDrop && p.OnDropFilesToTab != nil {
		containerEl.OnDataDragOver(func(_ transfer.Offer, over bool) {
			if m == nil {
				return
			}
			if !over {
				if m.GhostActive && m.GhostSourcePath == "" {
					m.ClearGhost()
					containerEl.Repaint()
				}
				return
			}
			insertIdx := resolveInsertIdxAt(0, false)
			label := theme.Tr("松手打开标签", "Drop to open")
			changed := !m.GhostActive || m.GhostIndex != insertIdx || m.GhostSourcePath != ""
			m.GhostActive = true
			m.GhostIndex = insertIdx
			m.GhostLabel = label
			m.GhostExternal = true
			m.GhostSourcePath = ""
			m.GhostWidth = ghostPillWidth(label, true)
			if changed {
				containerEl.Repaint()
			}
		})
		containerEl.OnFileDragMove(func(at ui.Point) {
			if m == nil || !m.GhostActive || m.GhostSourcePath != "" {
				return
			}
			insertIdx := resolveInsertIdxAt(at.X, true)
			if m.GhostIndex != insertIdx {
				m.GhostIndex = insertIdx
				containerEl.Repaint()
			}
		})
		containerEl.OnDataDrop(tabFileDropOptions, func(dropped transfer.Drop) {
			insertIdx := resolveInsertIdxAt(0, false)
			m.ClearGhost()
			if paths, err := dropped.Data.Files(); err == nil && len(paths) > 0 {
				p.OnDropFilesToTab(paths, insertIdx)
			}
			blockui.Invalidate()
		})
	}

	pal := theme.Ocean()
	dropRad := theme.RadiusMD
	if theme.GlassShellEnabled() {
		dropRad = theme.RadiusPill
	}
	containerEl.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if m == nil || !m.GhostActive || r.W <= 0 || r.H <= 0 {
			return
		}
		pt.Fill(r, pal.Accent.Alpha(0.06), dropRad)
		pt.Border(r, pal.Accent.Alpha(0.45), 1, dropRad)
		if !shouldShowGhostSlot(p, m) && len(p.Tabs) > 0 {
			return
		}
		var x float32
		rects := m.ghostTabRects
		switch {
		case len(p.Tabs) == 0 || len(rects) == 0:
			x = r.X + theme.Space8
		case m.GhostIndex <= 0:
			x = rects[0].X - tabStripGap*0.5
		case m.GhostIndex >= len(rects):
			last := rects[len(rects)-1]
			x = last.X + last.W + tabStripGap*0.5
		default:
			prev := rects[m.GhostIndex-1]
			next := rects[m.GhostIndex]
			x = (prev.X + prev.W + next.X) * 0.5
		}
		x = min(max(x, r.X+4), r.X+r.W-4)
		barH := min(tabPillH, max(r.H-8, 12))
		barY := r.Y + (r.H-barH)*0.5
		pt.Fill(ui.Rect{X: x - 1.5, Y: barY, W: 3, H: barH}, pal.Accent, 1.5)
	})

	return false
}

func renderTabGhostPill(p TitlebarProps, m *TabMenuState) {
	if m == nil || !m.GhostActive {
		return
	}
	pal := theme.Ocean()
	w := m.GhostWidth
	if w <= 0 {
		w = tabGhostDefaultExtW
	}
	radius := theme.RadiusMD
	if theme.GlassShellEnabled() {
		radius = theme.RadiusPill
	}
	ghost := ui.Row().Key("tab-ghost-slot").Style(
		style.Width(w), style.Height(tabPillH), style.NoShrink(true),
		style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space6),
		style.Radius(radius), style.Align(style.Center), style.Justify(style.Start),
		style.Overflow(style.Clip), style.Background(pal.Accent.Alpha(0.11)),
		style.BorderWidth(1), style.BorderColor(pal.Accent.Alpha(0.65)),
		tabTransition(),
	)
	ghost.Children(func() {
		icon := icons.FileIconOrDefault(filepath.Base(m.GhostSourcePath))
		if m.GhostExternal {
			icon = icons.LinkOpen
		}
		icons.DrawAnimated(icon, theme.IconInline, pal.DuoIconColors(pal.Accent), false)
		tabLabel(m.GhostLabel, pal.Accent)
	})
}

// tabTransition is the short open/close/reflow motion of a multi-tab pill.
func tabTransition() style.Attr {
	return style.Of(
		ui.Animate(&ui.Transition{
			Animation:    blockui.SpringPanel,
			ExitDuration: tabAnimMs * time.Millisecond,
			ExitEase:     ui.CubicBezier(0.22, 1, 0.36, 1),
			Position:     true,
			Opacity:      true,
		}),
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
	)
}

// multiTabStripChrome is the tab cell width that is not pills: padding, gaps,
// the new-tab button and the drag spacer.
func multiTabStripChrome(n int) float32 {
	gaps := float32(n-1) * tabStripGap
	if theme.GlassShellEnabled() {
		return gaps + 2*theme.Space4 + theme.GlassCapsuleBtnSize + theme.Space2
	}
	return gaps + 20 + (theme.ChromeBoxSize + tabStripGap) + (tabDragSpacerW + tabStripGap)
}

func titlebarTabCustomIcon(p TitlebarProps, path string) (plugins.ResolvedFileIcon, bool) {
	if len(p.FileIcons) == 0 || isExternalFile(path, p.NotebookPath) {
		return plugins.ResolvedFileIcon{}, false
	}
	rel := sidebarRelPath(p.NotebookPath, path)
	if rel == "" {
		return plugins.ResolvedFileIcon{}, false
	}
	ic, ok := p.FileIcons[rel]
	return ic, ok
}

// multiTabNaturalWidths is each pill's width with its full title (capped at tabMaxW).
func multiTabNaturalWidths(p TitlebarProps) []float32 {
	glass := theme.GlassShellEnabled()
	tabsKey := strings.Join(p.Tabs, "\x00")
	iconsLen := len(p.FileIcons)
	if m := p.MenuState; m != nil && m.natWidths != nil && len(m.natWidths) == len(p.Tabs) &&
		m.natTabsKey == tabsKey && m.natActiveTab == p.ActiveTab &&
		m.natGlassShell == glass && m.natNotebookPath == p.NotebookPath &&
		m.natFileIconsLen == iconsLen {
		return m.natWidths
	}
	dirSuffixes := tabDirSuffixes(p.Tabs)
	out := make([]float32, len(p.Tabs))
	for i, path := range p.Tabs {
		w := measureTabTextW(tabTitle(path))
		w += theme.Space10 + theme.Space6 + tabCloseSlot + theme.Space6 + 4
		if s := dirSuffixes[path]; s != "" {
			w += theme.Space6 + measureTabTextW(s)
		}
		if isExternalFile(path, p.NotebookPath) {
			// Always the active layout (path button), the wider of the two, so
			// a pill keeps its width when it gains or loses the selection.
			w += theme.HeightMicro + theme.Space4 + theme.Space6 - theme.Space10
		} else if _, ok := titlebarTabCustomIcon(p, path); ok {
			w += theme.IconInline + theme.Space6
		}
		if !glass {
			w = min(w, tabMaxW)
		}
		out[i] = w
	}
	if m := p.MenuState; m != nil {
		m.natTabsKey = tabsKey
		m.natActiveTab = p.ActiveTab
		m.natGlassShell = glass
		m.natNotebookPath = p.NotebookPath
		m.natFileIconsLen = iconsLen
		m.natWidths = out
	}
	return out
}

// multiTabWidths fits pills into the tab cell: all keep their natural width when it
// fits; otherwise only the longest ones shrink to a shared cap (min tabMinW, past
// which the strip scrolls), so short tabs never strand space a long title needs.
func multiTabWidths(natural []float32, centerW, ghostReserveW float32) []float32 {
	out := append([]float32(nil), natural...)
	if centerW <= 0 || len(natural) == 0 {
		return out
	}
	avail := centerW - multiTabStripChrome(len(natural)) - ghostReserveW
	sorted := append([]float32(nil), natural...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	limit := sorted[len(sorted)-1]
	for i, w := range sorted {
		rest := float32(len(sorted) - i)
		if w*rest > avail {
			limit = avail / rest
			break
		}
		avail -= w
	}
	limit = max(limit, tabMinW)
	for i, w := range out {
		out[i] = min(w, limit)
	}
	return out
}

func tabLabel(label string, fg style.Color) {
	ui.Text(label).Style(style.FontSize(theme.FontSmall), style.LineHeight(20.0/theme.FontSmall), style.FontWeight(style.Weight(
		theme.WeightRegular)), style.TextColor(fg), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
}

func tabDirtyDot() ui.Element {
	// TODO(mygo 1.0): .Background(theme.Ocean().Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Box().Style(style.Width(6), style.Height(6), style.NoShrink(true), style.Radius(theme.RadiusPill), style.Background(theme.Ocean().Accent))
}

// renderTabStrip renders the titlebar tab pills (thinkly-fast render_tab_pill).
// renderTabStrip lays out the pills; past their tabMinW minimum the strip scrolls.
func renderTabStrip(p TitlebarProps, centerW, availW float32, viewportResized bool) {
	// Pills are sized from the last frame's cell width: ask for one more
	// frame whenever it changed so they settle on the current one. A cell
	// with no width yet asks once (tabCenterW -1), never every frame.
	c := ui.Current()
	widthShrank := false
	if m := p.MenuState; m != nil {
		widthShrank = centerW > 0 && m.tabCenterW > 0 && centerW < m.tabCenterW-0.5
		switch {
		case centerW > 0 && (m.tabCenterW <= 0 || centerW-m.tabCenterW > 0.5 || m.tabCenterW-centerW > 0.5):
			m.tabCenterW = centerW
			m.scheduleTabCenterSettle(c)
		case centerW <= 0 && m.tabCenterW >= 0:
			m.tabCenterW = -1
			m.scheduleTabCenterSettle(c)
		}
	}
	showGhost := shouldShowGhostSlot(p, p.MenuState)
	ghostReserveW := float32(0)
	if showGhost && p.MenuState != nil {
		gw := p.MenuState.GhostWidth
		if gw <= 0 {
			gw = tabGhostDefaultExtW
		}
		ghostReserveW = gw + tabStripGap
	}
	natural := multiTabNaturalWidths(p)
	tabWs := multiTabWidths(natural, centerW, ghostReserveW)
	if m := p.MenuState; m != nil {
		used := multiTabStripChrome(len(tabWs)) + ghostReserveW
		for _, w := range tabWs {
			used += w
		}
		m.tabsOverflow = len(p.Tabs) > 1 && centerW > 0 && used > centerW+0.5
		m.tabsNeedW = 0
		if len(p.Tabs) > 1 {
			for _, w := range natural {
				m.tabsNeedW += w
			}
			m.tabsNeedW += multiTabStripChrome(len(natural))
		}
	}
	strip := ui.ScrollView().Key("titlebar-tab-strip").Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Height(style.Fill), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Gap(tabStripGap)).Scrollbars(false)
	var middleClosePath string
	shouldReveal := false
	if p.MenuState != nil {
		scroll := p.MenuState.tabScroll()
		strip.TrackScroll(scroll)
		// A plain mouse wheel only reports DY: let it scroll the strip sideways.
		strip.OnScroll(func(ev ui.ScrollEvent) bool {
			blockui.NotifyScrollActivity()
			maxX := scroll.MaxX()
			if ev.DX != 0 || ev.DY == 0 || maxX <= 0.5 {
				return false
			}
			nextX := min(max(scroll.X()+ev.DY, 0), maxX)
			scroll.ScrollTo(nextX, scroll.Y())
			return true
		})
		type tabEdgeState struct {
			left, right bool
			wBucket     int
		}
		ui.Watch(func() tabEdgeState {
			x, maxX := scroll.X(), scroll.MaxX()
			return tabEdgeState{
				left:    x > 0.5,
				right:   maxX > 0.5 && x < maxX-0.5,
				wBucket: int(strip.Bounds().W + 0.5),
			}
		}, func(st, _ tabEdgeState) {
			if !strip.Valid() {
				return
			}
			if mask, ok := theme.ScrollEdgeMaskX(st.left, st.right, float32(st.wBucket), tabEdgeFadeW); ok {
				strip.Mask(ui.Mask{Image: mask})
			} else {
				strip.Mask()
			}
		})
		if p.MenuState.MiddleClosePath != "" {
			middleClosePath = p.MenuState.MiddleClosePath
			p.MenuState.MiddleClosePath = ""
		}
		postResizeReveal := p.MenuState.revealActiveTab && !viewportResized
		if postResizeReveal {
			p.MenuState.revealActiveTab = false
		}
		triggerReveal := widthShrank || postResizeReveal || p.MenuState.LastActiveTab != p.ActiveTab || p.MenuState.LastTabCount != len(p.Tabs)
		// Pill bounds settle after one layout pass: reveal now and schedule at most
		// a single follow-up frame instead of polling at 60Hz for 350ms.
		if triggerReveal {
			p.MenuState.tabRevealTarget = -1
			p.MenuState.tabRevealFollowup = true
			p.MenuState.scheduleTabCenterSettle(c)
			shouldReveal = true
		} else if p.MenuState.tabRevealFollowup {
			p.MenuState.tabRevealFollowup = false
			shouldReveal = true
		}
		p.MenuState.tabStripRect = strip.Bounds()
	}
	strip.Children(func() {
		if len(p.Tabs) == 1 {
			if showGhost && p.MenuState.GhostIndex <= 0 {
				renderTabGhostPill(p, p.MenuState)
			}
			renderSingleTab(p, p.Tabs[0], centerW, availW)
			if showGhost && p.MenuState.GhostIndex >= 1 {
				renderTabGhostPill(p, p.MenuState)
			}
			return
		}
		dirSuffixes := tabDirSuffixes(p.Tabs)
		for ix, tabPath := range p.Tabs {
			if showGhost && p.MenuState.GhostIndex == ix {
				renderTabGhostPill(p, p.MenuState)
			}
			renderMultiTab(p, ix, tabPath, dirSuffixes[tabPath], tabWs[ix], tabWs[ix] < natural[ix]-0.5, shouldReveal, middleClosePath)
		}
		if showGhost && p.MenuState.GhostIndex >= len(p.Tabs) {
			renderTabGhostPill(p, p.MenuState)
		}
	})
	if p.MenuState != nil {
		p.MenuState.LastActiveTab = p.ActiveTab
		p.MenuState.LastTabCount = len(p.Tabs)
	}
}

func tabTitle(path string) string {
	if label := noteDisplayTitle(path, false); label != "" {
		return label
	}
	return theme.Tr("未命名", "Untitled")
}

// renderTitlebarNotebookIcon draws the active notebook's custom icon (or monogram
// badge) in the titlebar breadcrumb / zero-tab header, and makes it clickable when
// the custom icon picker is active.
func renderTitlebarNotebookIcon(p TitlebarProps, nbTitle string, rowEl ui.Element) {
	pal := theme.Ocean()
	drawGlyph := func(lineHot, accentHot bool) {
		if p.NotebookIcon != nil {
			lineCol := pal.TextSecondary
			if lineHot {
				lineCol = pal.Text
			}
			ic := pal.TintedDuoIconColors(theme.NormalizeIconTint(p.NotebookIcon.Tint), lineCol, false)
			pluginui.DrawFileIconAnimated(p.NotebookIcon.Ref, p.NotebookIcon.Spec, theme.IconRow, ic, accentHot)
			return
		}
		blockui.MonogramBadge(nbTitle)
	}
	if !p.NotebookIconPicker || p.OnClickNotebookIcon == nil {
		drawGlyph(true, false)
		return
	}
	iconBtn := ui.ButtonBase().Key("titlebar-nb-icon").
		Style(style.Width(theme.IconButtonBox), style.Height(theme.IconButtonBox), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).FocusRing(false).
		Label(theme.Tr("更换图标", "Change Icon"))
	active := p.NotebookIconPickerActive
	tileBG := style.Transparent
	tileBD := style.Transparent
	hoverBG := pal.SidebarIconTileHover()
	pressBG := pal.SidebarIconTileHover()
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		hoverBG = g.CapsuleHoverBG
		pressBG = g.CapsuleActiveBG
		if active {
			tileBG = g.CapsuleActiveBG
		}
	} else if active {
		tileBG, tileBD = pal.IconTileActive()
	}
	blockui.AnimateSurfaceColors(iconBtn, tileBG, tileBD, false)
	iconBtn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pressBG)))
	blockui.TactileButton(iconBtn, active, false, false)
	if !active {
		blockui.RichTooltip(iconBtn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("更换图标", "Change Icon")}},
		})
	}
	iconBtn.Children(func() {
		drawGlyph(true, active)
	})
	iconRect := iconBtn.Bounds()
	rowRect := rowEl.Bounds()
	if active && p.OnUpdateNotebookIconBounds != nil && iconRect.W > 0 {
		p.OnUpdateNotebookIconBounds(iconRect, rowRect)
	}
	iconBtn.OnClick(func() {
		p.OnClickNotebookIcon(iconRect, rowRect)
	})
}

func renderExtPathButton(p TitlebarProps, path string) {
	pal := theme.Ocean()
	open := p.MenuState != nil && p.MenuState.ExtPathMenuOpen && p.MenuState.ExtPathMenuPath == path
	btn := ui.ButtonBase().Key("tab-ext-path:"+path).
		Style(style.Width(22), style.Height(22), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Cursor(style.CursorPointer)).FocusRing(false).
		Label(theme.Tr("文件位置", "File Location"))
	if p.MenuState != nil {
		btn.Ref(&p.MenuState.ExtPathTrigger)
	}
	bg := style.Transparent
	fg := pal.TextSecondary
	hoverBG := pal.Hover
	pressBG := pal.Selected
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		hoverBG = g.CapsuleHoverBG
		pressBG = g.CapsuleActiveBG
		if open {
			bg = g.CapsuleActiveBG
			fg = pal.Text
		}
	} else if open {
		bg = pal.Selected
		fg = pal.Text
	}
	blockui.AnimateSurfaceColors(btn, bg, style.Transparent, false)
	btn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pressBG)))
	blockui.TactileButton(btn, open, false, false)
	if !open {
		blockui.RichTooltip(btn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("文件位置", "File Location")}},
		})
	}
	btn.Children(func() {
		icons.DrawAnimated(icons.FolderReveal, theme.IconInline, pal.DuoIconColors(fg), open)
	})
	btn.Draw(func(_ *ui.Painter, r ui.Rect) {
		if open && p.MenuState != nil && r.W > 0 {
			p.MenuState.ExtPathMenuAnchor = r
		}
	})
	btn.OnClick(func() {
		if p.MenuState == nil {
			return
		}
		if open {
			p.MenuState.Close()
		} else {
			p.MenuState.Close()
			if b := btn.Bounds(); b.W > 0 {
				p.MenuState.ExtPathMenuAnchor = b
			}
			p.MenuState.ExtPathMenuOpen = true
			p.MenuState.ExtPathMenuPath = path
			p.MenuState.MenuTrigger = &p.MenuState.ExtPathTrigger
		}
		blockui.Invalidate()
	})
}

// renderSingleTab renders the notebook badge + breadcrumb + active page title on the drag area.
// In narrow windows or tight center cells, the notebook prefix collapses so the filename stays readable.
func renderSingleTab(p TitlebarProps, path string, centerW, availW float32) {
	c := ui.Current()
	pal := theme.Ocean()
	vpW, _ := blockui.WindowSize(c)
	dirty := p.IsDirty != nil && p.IsDirty(path)
	external := isExternalFile(path, p.NotebookPath)
	compactCrumb := isNarrowTitlebar(vpW, availW) || (centerW > 0 && centerW < 240)
	nbTitle := ""
	if !external && p.NotebookPath != "" {
		nbTitle = noteDisplayTitle(p.NotebookPath, true)
	}

	title := tabTitle(path)
	if theme.GlassShellEnabled() {
		padX, iconGap := theme.Space10, theme.Space6
		if compactCrumb {
			padX, iconGap = theme.Space6, theme.Space4
		}
		pill := ui.Row().Key("tab:"+path).Style(style.Height(tabPillH), style.MinWidth(0), style.Shrink(1), style.Padding(0, padX, 0, padX), style.Gap(iconGap), style.Radius(theme.RadiusPill), style.Align(style.Center), style.Overflow(style.Clip)).DragWindow().
			Role(ui.RoleTab).AccessSelected(true).Label(title)
		labelColor := pal.Text
		if p.TitleScrolledPast {
			g := pal.Glass(false)
			pill.Style(style.Background(g.CapsuleActiveBG))
			if g.CapsuleActiveHighlight.A > 0 {
				pill.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: g.CapsuleActiveHighlight, Inset: true})) // design:allow
			}
			if g.CapsuleActiveBorder.A > 0 {
				pill.Style(style.BorderWidth(0.5), style.BorderColor(g.CapsuleActiveBorder))
			}
			labelColor = g.CapsuleActiveFG
		}
		if centerW > 0 {
			pill.Style(style.MaxWidth(max(centerW-2*theme.Space4, 1)))
		}
		if !external && nbTitle != "" {
			blockui.RichTooltip(pill, blockui.TooltipSpec{
				Rows: []blockui.TooltipRow{
					{Trigger: nbTitle + " / " + title},
				},
			})
		}
		pill.Children(func() {
			if external {
				renderExtPathButton(p, path)
			} else if customIcon, ok := titlebarTabCustomIcon(p, path); ok {
				pluginui.DrawFileIconAnimated(customIcon.Ref, customIcon.Spec, theme.IconInline,
					pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), labelColor, false), false)
			} else {
				icons.DrawAnimated(icons.FileIconOrDefault(filepath.Base(path)), theme.IconInline, pal.DuoIconColors(pal.TextSecondary), false)
			}
			ui.Text(title).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
				theme.WeightControl)), style.TextColor(labelColor), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if dirty {
				tabDirtyDot()
			}
		})
		recordTabGhostMid(p.MenuState, 0, 1, pill.Bounds())
		if p.OnFocusNoteTitle != nil {
			pill.OnWindowDoubleClick(func() { p.OnFocusNoteTitle() })
		}
		return
	}

	if nbTitle != "" && !compactCrumb {
		crumbGap := float32(7)
		if p.NotebookIconPicker && p.OnClickNotebookIcon != nil {
			crumbGap = 5
		}
		crumb := ui.Row().Key("titlebar-nb-crumb").Style(style.Height(tabPillH), style.Padding(0, 6, 0, 6), style.Gap(crumbGap), style.NoShrink(true), style.Align(style.Center)).DragWindow()
		crumb.Children(func() {
			renderTitlebarNotebookIcon(p, nbTitle, crumb)
			ui.Text(nbTitle).Style(style.FontSize(theme.FontBody), style.LineHeight(20.0/theme.FontBody), style.TextColor(pal.TextSecondary), style.MaxWidth(120), style.SingleLine(true), style.Ellipsis("…"), style.NoShrink(true))
		})
		ui.Text("/").Style(style.FontSize(theme.FontBody), style.TextColor(pal.Placeholder), style.SingleLine(true), style.NoShrink(true))
	}

	pill := ui.Row().Key("tab:"+path).Style(style.Height(tabPillH), style.MinWidth(0), style.MaxWidth(singleTabMaxW), style.Shrink(1), style.Padding(0, 8, 0, 6), style.Gap(theme.Space6), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Overflow(style.Clip)).DragWindow().
		Role(ui.RoleTab).AccessSelected(true).Label(title)
	labelWeight := theme.WeightRegular
	if p.TitleScrolledPast {
		pill.Style(style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.Hairline))
		labelWeight = theme.WeightControl
	}
	if !external && compactCrumb && nbTitle != "" {
		blockui.RichTooltip(pill, blockui.TooltipSpec{
			Rows: []blockui.TooltipRow{
				{Trigger: nbTitle + " / " + title},
			},
		})
	}
	pill.Children(func() {
		if external {
			renderExtPathButton(p, path)
		} else if customIcon, ok := titlebarTabCustomIcon(p, path); ok {
			pluginui.DrawFileIconAnimated(customIcon.Ref, customIcon.Spec, theme.IconInline,
				pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), pal.Text, false), false)
		}
		ui.Text(title).Style(style.FontSize(theme.FontSmall), style.LineHeight(20.0/theme.FontSmall), style.FontWeight(style.Weight(
			labelWeight)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		if dirty {
			tabDirtyDot()
		}
	})
	recordTabGhostMid(p.MenuState, 0, 1, pill.Bounds())
	if p.OnFocusNoteTitle != nil {
		pill.OnWindowDoubleClick(func() { p.OnFocusNoteTitle() })
	}
}

func renderMultiTab(p TitlebarProps, ix int, path, dirSuffix string, tabW float32, truncated, shouldReveal bool, middleClosePath string) {
	pal := theme.Ocean()
	active := path == p.ActiveTab
	dirty := p.IsDirty != nil && p.IsDirty(path)
	external := isExternalFile(path, p.NotebookPath)
	label := tabTitle(path)
	a11yLabel := label
	if dirSuffix != "" {
		a11yLabel = label + ", " + dirSuffix
	}
	pillPadL := float32(0)
	if active && external {
		pillPadL = theme.Space4
	}
	pill := ui.Row().Key("tab:"+path).Style(
		style.Width(tabW), style.NoShrink(true), style.Height(tabPillH),
		style.Padding(0, theme.Space6, 0, pillPadL), style.Gap(theme.Space6),
		style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Start),
		style.Overflow(style.Clip), tabTransition(),
	)
	showPathTip := (external && !active) || (!external && dirSuffix != "")
	if (showPathTip || truncated) && (p.MenuState == nil || !p.MenuState.anyOpen()) {
		tip := label
		if showPathTip {
			tip = theme.DisplayFolderPath(path)
		}
		blockui.RichTooltip(pill, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      []blockui.TooltipRow{{Trigger: tip}},
		})
	}
	hoverSig := ui.NewSignal(false)
	draggingSelfSig := ui.NewSignal(false)
	pill.OnHover(func(in bool) {
		hoverSig.Set(in)
		if p.MenuState != nil {
			if in {
				p.MenuState.hoverTabPath = path
			} else if p.MenuState.hoverTabPath == path {
				p.MenuState.hoverTabPath = ""
			}
		}
	})
	openTabContext := func(px, py float32, hasPos bool) {
		if p.MenuState == nil {
			return
		}
		b := pill.Bounds()
		tx, ty := b.X+8, b.Y+b.H+4
		if hasPos {
			tx, ty = b.X+px, b.Y+py
		}
		p.MenuState.Close()
		p.MenuState.TabMenuOpen = true
		p.MenuState.TabMenuIndex = ix
		p.MenuState.TabMenuPath = path
		p.MenuState.TabMenuX = tx
		p.MenuState.TabMenuY = ty
		p.MenuState.MenuTrigger = &p.MenuState.TabCtxTrigger
		blockui.Invalidate()
	}
	pill.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress {
			return
		}
		switch ev.Button {
		case 2:
			if p.MenuState != nil {
				p.MenuState.Close()
			}
			if p.OnCloseTab != nil {
				p.OnCloseTab(path)
			}
			blockui.Invalidate()
		case 1:
			openTabContext(ev.X, ev.Y, true)
		}
	})

	recordTabGhostMid(p.MenuState, ix, len(p.Tabs), pill.Bounds())
	pill.Style(style.Dynamic(func() style.Attr {
		if draggingSelfSig.Get() {
			return style.Opacity(0.38)
		}
		return style.Opacity(1)
	}))

	tabCtxOpen := p.MenuState != nil && p.MenuState.TabMenuOpen && p.MenuState.TabMenuPath == path
	chrome := pal.ShellChrome()
	fg := pal.TextSecondary
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		pill.Style(style.Radius(theme.RadiusPill), style.BorderWidth(0.5), style.BorderColor(style.Transparent))
		switch {
		case active:
			pill.Style(style.Background(g.CapsuleActiveBG))
			if g.CapsuleActiveHighlight.A > 0 {
				pill.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: g.CapsuleActiveHighlight, Inset: true})) // design:allow
			}
			if g.CapsuleActiveBorder.A > 0 {
				pill.Style(style.BorderWidth(0.5), style.BorderColor(g.CapsuleActiveBorder))
			}
			fg = g.CapsuleActiveFG
		case tabCtxOpen:
			pill.Style(style.Background(g.CapsuleHoverBG))
			fg = pal.Text
		default:
			pill.Style(style.Hover(style.Background(g.CapsuleHoverBG)))
			fg = pal.Text
		}
	} else {
		switch {
		case active:
			blockui.Elevate(pill.Style(style.Background(pal.Paper)), theme.ElevationCard)
			fg = pal.Text
		case tabCtxOpen:
			pill.Style(style.Background(chrome.Hover))
			fg = pal.Text
		default:
			pill.Style(style.Hover(style.Background(chrome.Hover)))
		}
	}

	closeBtn := func() {
		cb := ui.ButtonBase().Key("tab-close:"+path).Style(style.Width(18), style.Height(18), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer)).Label(fmt.Sprintf(theme.Tr("关闭标签页「%s」", "Close Tab %s"), label))
		if theme.GlassShellEnabled() {
			cb.Style(style.Radius(theme.RadiusPill))
		}
		ic := pal.DuoIconColors(pal.TextSecondary)
		cbBG := style.Transparent
		cbHoverBG := chrome.Hover
		if active {
			cbBG = chrome.Hover
			cbHoverBG = pal.Selected
		}
		blockui.AnimateSurfaceColors(cb, cbBG, style.Transparent, false)
		cb.Style(style.Hover(style.Background(cbHoverBG)), style.Pressed(style.Background(cbHoverBG)))
		blockui.TactileButton(cb, false, false, false)
		cb.Children(func() { icons.DrawAnimated(icons.Close, theme.IconMicro, ic, false) })
		cb.OnClick(func() {
			if p.MenuState != nil {
				p.MenuState.Close()
			}
			if p.OnCloseTab != nil {
				p.OnCloseTab(path)
			}
			blockui.Invalidate()
		})
	}

	var sel ui.Element
	pill.Children(func() {
		selPadL := theme.Space10
		if active && external {
			renderExtPathButton(p, path)
			selPadL = 0
		}
		sel = ui.ButtonBase().Key("tab-select:"+path).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Padding(0, 0, 0, selPadL), style.Gap(theme.Space6), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).
			FocusRing(false).Role(ui.RoleTab).AccessSelected(active).Label(a11yLabel)
		if p.OnReorderTab != nil {
			var gate *blockui.DragGate
			if p.MenuState != nil {
				gate = &p.MenuState.TabDragGate
			}
			gate.Attach(sel, path, tabDragItem{Path: path}, blockui.DefaultDragThreshold, func(dragging bool) {
				draggingSelfSig.Set(dragging)
			})
		}
		if tabCtxOpen {
			sel.Ref(&p.MenuState.TabCtxTrigger)
		}
		sel.Children(func() {
			if external && !active {
				icons.DrawAnimated(icons.LinkOpen, theme.IconMicro, pal.DuoIconColors(pal.MenuMuted), false)
			} else if !external {
				if customIcon, ok := titlebarTabCustomIcon(p, path); ok {
					pluginui.DrawFileIconAnimated(customIcon.Ref, customIcon.Spec, theme.IconInline,
						pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), fg, false), active)
				}
			}
			tabLabel(label, fg)
			if dirSuffix != "" {
				ui.Text(dirSuffix).Style(style.FontSize(theme.FontSmall), style.LineHeight(20.0/theme.FontSmall), style.FontWeight(style.Weight(
					theme.WeightRegular)), style.TextColor(pal.MenuMuted), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
			}
		})
		// The close slot is always reserved so a pill never changes width on hover.
		// FocusWithin keeps the close button reachable via keyboard Tab on any tab.
		ui.Show(func() bool { return hoverSig.Get() || pill.FocusWithin() || (active && !dirty) }, closeBtn, func() {
			if dirty {
				ui.Box().Style(style.Width(tabCloseSlot), style.Height(tabCloseSlot), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() { tabDirtyDot() })
			} else {
				ui.Box().Style(style.Width(tabCloseSlot), style.Height(tabCloseSlot), style.NoShrink(true))
			}
		})
	})
	if shouldReveal && active {
		revealActiveTabPill(p.MenuState, pill.Bounds())
	}

	if middleClosePath == path {
		if p.MenuState != nil {
			p.MenuState.Close()
		}
		if p.OnCloseTab != nil {
			p.OnCloseTab(path)
		}
	}
	sel.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress {
			return
		}
		switch ev.Button {
		case 1:
			openTabContext(ev.X, ev.Y, true)
		case 0:
			if active && p.OnFocusNoteTitle != nil && ev.Clicks >= 2 {
				if p.MenuState != nil {
					p.MenuState.Close()
				}
				p.OnFocusNoteTitle()
				blockui.Invalidate()
			}
		}
	})
	sel.OnClick(func() {
		if !active {
			if p.MenuState != nil {
				p.MenuState.Close()
			}
			if p.OnSelectTab != nil {
				p.OnSelectTab(path)
			}
			blockui.Invalidate()
		}
	})
}

// renderTabListButton is the "all tabs" trigger beside the new-tab button; it
// only shows while the pills overflow the strip.
func renderTabListButton(p TitlebarProps) {
	m := p.MenuState
	if m == nil || len(p.Tabs) < 2 || (!m.tabsOverflow && !m.TabListOpen) {
		return
	}
	opts := blockui.IconButtonOptions{
		ID:          "tab-list",
		Size:        theme.ChromeBoxSize,
		IconSize:    16,
		Active:      m.TabListOpen,
		ChromeHover: true,
	}
	if theme.GlassShellEnabled() {
		opts.Size, opts.IconSize, opts.Radius = theme.GlassCapsuleBtnSize, theme.IconAction, theme.RadiusPill
	}
	if !m.TabListOpen {
		opts.Tooltip = fmt.Sprintf(theme.Tr("全部标签页（%d）", "All Tabs (%d)"), len(p.Tabs))
	}
	btn := blockui.IconButton(icons.ChevronDown, opts)
	btn.Ref(&m.TabListTrigger)
	btn.Draw(func(_ *ui.Painter, r ui.Rect) {
		if m.TabListOpen && r.W > 0 {
			m.TabListAnchor = r
		}
	})
	btn.OnClick(func() {
		open := !m.TabListOpen
		m.Close()
		if open {
			m.TabListOpen = true
			if b := btn.Bounds(); b.W > 0 {
				m.TabListAnchor = b
			}
			m.MenuTrigger = &m.TabListTrigger
			m.MenuCursor = slices.Index(p.Tabs, p.ActiveTab)
			m.MenuCursorID = "tab-list:" + p.ActiveTab
			m.tabListReveal = true
		}
		blockui.Invalidate()
	})
}

func buildTabListItems(p TitlebarProps) []blockui.MenuItemSpec {
	dirSuffixes := tabDirSuffixes(p.Tabs)
	extIcon := icons.LinkOpen
	items := make([]blockui.MenuItemSpec, 0, len(p.Tabs))
	for _, path := range p.Tabs {
		path := path
		it := blockui.MenuItemSpec{
			ID:       "tab-list:" + path,
			Label:    tabTitle(path),
			Hint:     dirSuffixes[path],
			HintFlex: true,
			Checked:  path == p.ActiveTab,
			OnClick: func() {
				p.MenuState.Close()
				if path != p.ActiveTab && p.OnSelectTab != nil {
					p.OnSelectTab(path)
				}
			},
		}
		if p.IsDirty != nil && p.IsDirty(path) {
			it.Shortcut = "●"
		}
		if isExternalFile(path, p.NotebookPath) {
			it.Icon = &extIcon
			if it.Hint == "" {
				it.Hint = theme.DisplayFolderPath(filepath.Dir(path))
			}
		} else if ci, ok := titlebarTabCustomIcon(p, path); ok {
			it.CustomIcon = func(size float32, colors theme.IconColors) {
				pluginui.DrawFileIconAnimated(ci.Ref, ci.Spec, size, colors, false)
			}
		} else {
			ic := icons.FileIconOrDefault(filepath.Base(path))
			it.Icon = &ic
		}
		items = append(items, it)
	}
	return items
}

func renderTabListMenu(p TitlebarProps, vpW, vpH float32) {
	m := p.MenuState
	if len(p.Tabs) < 2 {
		m.Close()
		return
	}
	items := buildTabListItems(p)
	menuW := min(float32(tabListMenuW), max(vpW-16, 1))
	anchor := m.TabListAnchor
	if anchor.W <= 0 {
		anchor = ui.Rect{X: vpW * 0.5, Y: theme.TitleBarHeight, W: 22, H: 22}
	}
	spec := placeBelowTitlebarAnchor(anchor, true)
	maxH := blockui.MaxHeightForSpec(spec, vpW, vpH, 420)
	popH := min(estimateMenuHeight(items), maxH)
	pl := blockui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

	reveal := m.MenuRevealCursor || m.tabListReveal
	m.tabListReveal = false
	closeTabList := func() {
		m.Close()
		blockui.Invalidate()
	}
	geom := blockui.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, MaxHeight: maxH, Placement: pl}
	blockui.PersistentOverlay("tab-list-menu", geom, closeTabList, func(slot *blockui.OverlaySlot) {
		backdrop := ui.Box().Key("tab-list-menu-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
		backdrop.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				slot.Close()
			}
		})
		card := ui.Column().Key("tab-list-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
			g := slot.Geom()
			return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width), style.MaxHeight(g.MaxHeight))
		})).Focusable().FocusRing(false).AutoFocus().Role(ui.RoleMenu)
		blockui.MenuSurface(card)
		blockui.ApplyPlacementMotion(card, slot.GeomPeek().Placement)
		card.Children(func() {
			slot.RenderBody()
		})
	}, func(slot *blockui.OverlaySlot) {
		inner := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.MenuGap))
		inner.OverlayShortcut(0, ui.KeyEscape, func() {
			m.CloseAndRestoreFocus()
			blockui.Invalidate()
		})
		navigateTitlebarMenu(inner, items, m)
		inner.Children(func() {
			blockui.Scroll(slot.Scroll()).Style(style.Width(style.Fill), style.MaxHeight(blockui.MenuInnerMaxHeight(maxH))).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(theme.MenuGap)).Children(func() {
					for i, it := range items {
						row := blockui.MenuRow(it, i == m.MenuCursor)
						if reveal && i == m.MenuCursor {
							blockui.RevealActiveItem(row)
						}
					}
				})
			})
		})
	})
}

// revealActiveTabPill scrolls the strip only as far as it takes to show the
// active pill clear of the edge fade; a pill already in view never moves.
func revealActiveTabPill(m *TabMenuState, pill ui.Rect) {
	if m == nil || pill.W <= 0 || m.tabStripRect.W <= 0 {
		return
	}
	scroll := m.tabScroll()
	margin := float32(tabEdgeFadeW + tabStripGap)
	left := pill.X - m.tabStripRect.X
	right := left + pill.W
	curX := scroll.X()
	target := curX
	switch {
	case left < margin:
		target += left - margin
	case right > m.tabStripRect.W-margin:
		target += right - (m.tabStripRect.W - margin)
	default:
		return
	}
	target = min(max(target, 0), scroll.MaxX())
	if target == curX || (m.tabRevealTarget >= 0 && target > m.tabRevealTarget-0.5 && target < m.tabRevealTarget+0.5) {
		return
	}
	m.tabRevealTarget = target
	scroll.ScrollTo(target, scroll.Y(), blockui.SpringTactile)
}
