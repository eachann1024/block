package app

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Tab metrics (thinkly-fast app_tabs_menu.rs / app_tabs.rs).
const (
	tabAnimMs      = 100
	tabBasisW      = 220
	tabMinW        = 76
	tabMaxW        = 220
	tabCloseSlot   = 18
	singleTabMaxW  = 240
	tabPillH       = 28
	tabStripGap    = 6
	tabDragSpacerW = 16
)

// tabTransition is the short open/close/reflow motion of a multi-tab pill.
func tabTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Animation:    &blockui.SpringPanel,
		ExitDuration: tabAnimMs * time.Millisecond,
		ExitEase:     ui.CubicBezier(0.22, 1, 0.36, 1),
		Position:     true,
		Enter:        &ui.Motion{Collapse: true, Opacity: 0},
		Exit:         &ui.Motion{Collapse: true, Opacity: 0},
	}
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
func multiTabNaturalWidths(c *ui.Context, p TitlebarProps) []float32 {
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
		w, _ := c.MeasureText(0, ui.Span{Text: tabTitle(path), Size: theme.FontSmall, Weight: theme.WeightRegular})
		w += theme.Space10 + theme.Space6 + tabCloseSlot + theme.Space6 + 4
		if s := dirSuffixes[path]; s != "" {
			sw, _ := c.MeasureText(0, ui.Span{Text: s, Size: theme.FontSmall, Weight: theme.WeightRegular})
			w += theme.Space6 + sw
		}
		if isExternalFile(path, p.NotebookPath) {
			if glass && path == p.ActiveTab {
				w += theme.HeightMicro + theme.Space4 + theme.Space6 - theme.Space10
			} else {
				w += theme.IconMicro + theme.Space6
			}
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
func multiTabWidths(natural []float32, centerW float32) []float32 {
	out := append([]float32(nil), natural...)
	if centerW <= 0 || len(natural) == 0 {
		return out
	}
	avail := centerW - multiTabStripChrome(len(natural))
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

func tabLabel(c *ui.Context, label string, fg ui.Color) {
	ui.Text(c, label).FontSize(theme.FontSmall).LineHeight(20.0 / theme.FontSmall).
		FontWeight(theme.WeightRegular).TextColor(fg).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
}

func tabDirtyDot(c *ui.Context) ui.Element {
	return ui.Box(c).Size(6, 6).Shrink(0).Radius(theme.RadiusPill).Background(theme.Ocean().Accent)
}

// renderTabStrip renders the titlebar tab pills (thinkly-fast render_tab_pill).
// renderTabStrip lays out the pills; past their 76px minimum the strip scrolls.
func renderTabStrip(c *ui.Context, p TitlebarProps, centerW, availW float32, viewportResized bool) {
	// Pills are sized from the last frame's cell width: ask for one more
	// frame whenever it changed so they settle on the current one. A cell
	// with no width yet asks once (tabCenterW -1), never every frame.
	widthShrank := false
	if m := p.MenuState; m != nil {
		widthShrank = centerW > 0 && m.tabCenterW > 0 && centerW < m.tabCenterW
		switch {
		case centerW > 0 && centerW != m.tabCenterW:
			m.tabCenterW = centerW
			c.After(16 * time.Millisecond)
		case centerW <= 0 && m.tabCenterW >= 0:
			m.tabCenterW = -1
			c.After(16 * time.Millisecond)
		}
	}
	natural := multiTabNaturalWidths(c, p)
	tabWs := multiTabWidths(natural, centerW)
	if m := p.MenuState; m != nil {
		m.tabsNeedW = 0
		if len(p.Tabs) > 1 {
			for _, w := range natural {
				m.tabsNeedW += w
			}
			m.tabsNeedW += multiTabStripChrome(len(natural))
		}
	}
	c.Key("titlebar-tab-strip")
	strip := ui.ScrollHorizontal(c).FillHeight().Shrink(1).MinWidth(0).AlignItems(ui.Center).Gap(tabStripGap).Scrollbars(false)
	var middleClosePath string
	shouldReveal := false
	if p.MenuState != nil {
		strip.TrackScroll(&p.MenuState.TabScroll)
		if p.MenuState.MiddleClosePath != "" {
			middleClosePath = p.MenuState.MiddleClosePath
			p.MenuState.MiddleClosePath = ""
		}
		postResizeReveal := p.MenuState.revealActiveTab && !viewportResized
		if postResizeReveal {
			p.MenuState.revealActiveTab = false
		}
		shouldReveal = widthShrank || postResizeReveal || p.MenuState.LastActiveTab != p.ActiveTab || p.MenuState.LastTabCount != len(p.Tabs)
	}
	blockui.Probe(strip, "titlebar-tab-strip")
	strip.Children(func() {
		if len(p.Tabs) == 1 {
			renderSingleTab(c, p, p.Tabs[0], centerW, availW)
			return
		}
		dirSuffixes := tabDirSuffixes(p.Tabs)
		for ix, tabPath := range p.Tabs {
			renderMultiTab(c, p, ix, tabPath, dirSuffixes[tabPath], tabWs[ix], shouldReveal, middleClosePath)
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
func renderTitlebarNotebookIcon(c *ui.Context, p TitlebarProps, nbTitle string, rowEl ui.Element) {
	pal := theme.Ocean()
	drawGlyph := func(lineHot, accentHot bool) {
		if p.NotebookIcon != nil {
			lineCol := pal.TextSecondary
			if lineHot {
				lineCol = pal.Text
			}
			ic := pal.TintedDuoIconColors(theme.NormalizeIconTint(p.NotebookIcon.Tint), lineCol, false)
			pluginui.DrawFileIconAnimated(c, p.NotebookIcon.Ref, p.NotebookIcon.Spec, theme.IconRow, ic, accentHot)
			return
		}
		blockui.MonogramBadge(c, nbTitle)
	}
	if !p.NotebookIconPicker || p.OnClickNotebookIcon == nil {
		drawGlyph(true, false)
		return
	}
	iconBtn := ui.ButtonBase(c.Key("titlebar-nb-icon")).
		Size(theme.IconButtonBox, theme.IconButtonBox).Shrink(0).Center().
		Radius(theme.RadiusSM).Cursor(ui.CursorPointer).FocusRing(false).
		Label(theme.Tr("更换图标", "Change Icon"))
	iHov := iconBtn.Hovered()
	iPrs := iconBtn.Pressed()
	active := p.NotebookIconPickerActive
	tileBG := ui.Transparent
	tileBD := ui.Transparent
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		switch {
		case active || iPrs:
			tileBG = g.CapsuleActiveBG
		case iHov:
			tileBG = g.CapsuleHoverBG
		}
	} else {
		switch {
		case active:
			tileBG, tileBD = pal.IconTileActive()
		case iHov || iPrs:
			tileBG = pal.SidebarIconTileHover()
		}
	}
	blockui.AnimateSurfaceColors(iconBtn, tileBG, tileBD, false)
	blockui.TactileButton(iconBtn, iHov || active, iPrs, false)
	if !active {
		blockui.RichTooltip(c, iconBtn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("更换图标", "Change Icon")}},
		})
	}
	iconBtn.Children(func() {
		drawGlyph(true, iHov || iPrs || active)
	})
	blockui.Probe(iconBtn, "titlebar-nb-icon")
	iconRect := iconBtn.Bounds()
	rowRect := rowEl.Bounds()
	if active && p.OnUpdateNotebookIconBounds != nil && iconRect.W > 0 {
		p.OnUpdateNotebookIconBounds(iconRect, rowRect)
	}
	if iconBtn.Clicked() {
		p.OnClickNotebookIcon(iconRect, rowRect)
	}
}

func renderExtPathButton(c *ui.Context, p TitlebarProps, path string) {
	pal := theme.Ocean()
	open := p.MenuState != nil && p.MenuState.ExtPathMenuOpen && p.MenuState.ExtPathMenuPath == path
	btn := ui.ButtonBase(c.Key("tab-ext-path:"+path)).
		Size(22, 22).Shrink(0).Center().Radius(theme.RadiusPill).
		Cursor(ui.CursorPointer).FocusRing(false).
		Label(theme.Tr("文件位置", "File Location"))
	if p.MenuState != nil {
		btn.Bind(&p.MenuState.ExtPathTrigger)
	}
	hovered := btn.Hovered()
	pressed := btn.Pressed()
	bg := ui.Transparent
	fg := pal.TextSecondary
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		switch {
		case pressed || open:
			bg = g.CapsuleActiveBG
			fg = pal.Text
		case hovered:
			bg = g.CapsuleHoverBG
			fg = pal.Text
		}
	} else {
		switch {
		case pressed || open:
			bg = pal.Selected
			fg = pal.Text
		case hovered:
			bg = pal.Hover
			fg = pal.Text
		}
	}
	blockui.AnimateSurfaceColors(btn, bg, ui.Transparent, false)
	blockui.TactileButton(btn, hovered || open, pressed, false)
	if !open {
		blockui.RichTooltip(c, btn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("文件位置", "File Location")}},
		})
	}
	btn.Children(func() {
		icons.DrawAnimated(c, icons.FolderReveal, theme.IconInline, pal.DuoIconColors(fg), hovered || pressed || open)
	})
	blockui.Probe(btn, "tab-ext-path")
	b := btn.Bounds()
	if open && p.MenuState != nil && b.W > 0 {
		p.MenuState.ExtPathMenuAnchor = b
	}
	if btn.Clicked() && p.MenuState != nil {
		if open {
			p.MenuState.Close()
		} else {
			p.MenuState.Close()
			p.MenuState.ExtPathMenuOpen = true
			p.MenuState.ExtPathMenuPath = path
			p.MenuState.ExtPathMenuAnchor = b
			p.MenuState.MenuTrigger = &p.MenuState.ExtPathTrigger
		}
	}
}

// renderSingleTab renders the notebook badge + breadcrumb + active page title on the drag area.
// In narrow windows or tight center cells, the notebook prefix collapses so the filename stays readable.
func renderSingleTab(c *ui.Context, p TitlebarProps, path string, centerW, availW float32) {
	pal := theme.Ocean()
	vpW, _ := c.Size()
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
		c.Key("tab:" + path)
		pill := ui.Row(c).Height(tabPillH).MinWidth(0).Shrink(1).
			PaddingX(padX).Gap(iconGap).Radius(theme.RadiusPill).
			AlignItems(ui.Center).Clip().DragWindow().
			Role(ui.RoleTab).AccessSelected(true).Label(title)
		if centerW > 0 {
			pill.MaxWidth(max(centerW-2*theme.Space4, 1))
		}
		if !external && nbTitle != "" {
			blockui.RichTooltip(c, pill, blockui.TooltipSpec{
				Rows: []blockui.TooltipRow{
					{Trigger: nbTitle + " / " + title},
				},
			})
		}
		pill.Children(func() {
			if external {
				renderExtPathButton(c, p, path)
			} else if customIcon, ok := titlebarTabCustomIcon(p, path); ok {
				pluginui.DrawFileIconAnimated(c, customIcon.Ref, customIcon.Spec, theme.IconInline,
					pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), pal.Text, false), pill.Hovered() || pill.Pressed())
			} else {
				icons.DrawAnimated(c, icons.FileIconOrDefault(filepath.Base(path)), theme.IconInline, pal.DuoIconColors(pal.TextSecondary), false)
			}
			ui.Text(c, title).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				FontWeight(theme.WeightControl).TextColor(pal.Text).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
			if dirty {
				tabDirtyDot(c)
			}
		})
		if blockui.IsProbeEnabled() {
			pill.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				blockui.RecordBounds("tab-0", r)
				blockui.RecordBounds("tab:"+path, r)
			})
		}
		return
	}

	if nbTitle != "" && !compactCrumb {
		crumbGap := float32(7)
		if p.NotebookIconPicker && p.OnClickNotebookIcon != nil {
			crumbGap = 5
		}
		c.Key("titlebar-nb-crumb")
		crumb := ui.Row(c).Height(tabPillH).PaddingX(6).Gap(crumbGap).Shrink(0).
			AlignItems(ui.Center).DragWindow()
		crumb.Children(func() {
			renderTitlebarNotebookIcon(c, p, nbTitle, crumb)
			ui.Text(c, nbTitle).FontSize(theme.FontBody).LineHeight(20.0 / theme.FontBody).
				TextColor(pal.TextSecondary).MaxWidth(120).SingleLine().Ellipsis("…").Shrink(0)
		})
		blockui.Probe(crumb, "titlebar-nb-crumb")
		ui.Text(c, "/").FontSize(theme.FontBody).TextColor(pal.Placeholder).SingleLine().Shrink(0)
	}

	c.Key("tab:" + path)
	pill := ui.Row(c).Height(tabPillH).MinWidth(0).MaxWidth(singleTabMaxW).Shrink(1).
		Padding(0, 8, 0, 6).Gap(theme.Space6).Radius(theme.RadiusMD).AlignItems(ui.Center).Clip().DragWindow().
		Role(ui.RoleTab).AccessSelected(true).Label(title)
	if !external && compactCrumb && nbTitle != "" {
		blockui.RichTooltip(c, pill, blockui.TooltipSpec{
			Rows: []blockui.TooltipRow{
				{Trigger: nbTitle + " / " + title},
			},
		})
	}
	pill.Children(func() {
		if external {
			renderExtPathButton(c, p, path)
		} else if customIcon, ok := titlebarTabCustomIcon(p, path); ok {
			pluginui.DrawFileIconAnimated(c, customIcon.Ref, customIcon.Spec, theme.IconInline,
				pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), pal.Text, false), pill.Hovered() || pill.Pressed())
		}
		ui.Text(c, title).FontSize(theme.FontSmall).LineHeight(20.0 / theme.FontSmall).
			FontWeight(theme.WeightRegular).TextColor(pal.Text).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		if dirty {
			tabDirtyDot(c)
		}
	})
	if blockui.IsProbeEnabled() {
		pill.DrawOver(func(_ *ui.Painter, r ui.Rect) {
			blockui.RecordBounds("tab-0", r)
			blockui.RecordBounds("tab:"+path, r)
		})
	}
}

func renderMultiTab(c *ui.Context, p TitlebarProps, ix int, path, dirSuffix string, tabW float32, shouldReveal bool, middleClosePath string) {
	pal := theme.Ocean()
	active := path == p.ActiveTab
	dirty := p.IsDirty != nil && p.IsDirty(path)
	external := isExternalFile(path, p.NotebookPath)
	label := tabTitle(path)
	a11yLabel := label
	if dirSuffix != "" {
		a11yLabel = label + " · " + dirSuffix
	}
	pillPadL := float32(0)
	if active && external {
		pillPadL = theme.Space4
	}
	c.Key("tab:" + path)
	pill := ui.Row(c).MaxWidth(tabW).Shrink(0).Height(tabPillH).Padding(0, theme.Space6, 0, pillPadL).Gap(theme.Space6).
		Radius(theme.RadiusMD).AlignItems(ui.Center).Justify(ui.Start).Clip().Transition(tabTransition())
	showPathTip := (external && !active) || (!external && dirSuffix != "")
	if showPathTip && (p.MenuState == nil || (!p.MenuState.TabMenuOpen && !p.MenuState.ExtPathMenuOpen)) {
		blockui.RichTooltip(c, pill, blockui.TooltipSpec{
			Rows: []blockui.TooltipRow{{Trigger: theme.DisplayFolderPath(path)}},
		})
	}
	pill.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 2 && p.MenuState != nil {
			p.MenuState.MiddleClosePath = path
		}
	})

	isDropTarget := false
	dropAfter := false
	if p.OnReorderTab != nil {
		if dragged, over := ui.DragOver[tabDragItem](pill); over && dragged.Path != "" && dragged.Path != path {
			b := pill.Bounds()
			px, _, hasPos := pill.PointerPosition()
			if hasPos && b.W > 0 {
				dropAfter = px >= b.W*0.5
			} else if p.MenuState != nil && p.MenuState.DragTargetPath == path {
				dropAfter = p.MenuState.DragAfter
			}
			isDropTarget = true
			if p.MenuState != nil {
				p.MenuState.DragTargetPath = path
				p.MenuState.DragAfter = dropAfter
			}
		}
		if dropped, ok := ui.Drop[tabDragItem](pill); ok {
			after := dropAfter
			if !isDropTarget && p.MenuState != nil && p.MenuState.DragTargetPath == path {
				after = p.MenuState.DragAfter
			} else {
				b := pill.Bounds()
				if px, _, hasPos := pill.PointerPosition(); hasPos && b.W > 0 {
					after = px >= b.W*0.5
				}
			}
			if p.MenuState != nil {
				p.MenuState.DragTargetPath = ""
				p.MenuState.DragAfter = false
			}
			if dropped.Path != "" && dropped.Path != path {
				p.OnReorderTab(dropped.Path, path, after)
			}
		}
	}

	hovered := pill.Hovered()
	tabCtxOpen := p.MenuState != nil && p.MenuState.TabMenuOpen && p.MenuState.TabMenuPath == path
	chrome := pal.ShellChrome()
	fg := pal.TextSecondary
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		pill.Radius(theme.RadiusPill).Border(0.5, ui.Transparent)
		switch {
		case active:
			pill.Background(g.CapsuleActiveBG)
			if g.CapsuleActiveHighlight.A > 0 {
				pill.InsetShadow(0, 1, 0, 0, g.CapsuleActiveHighlight)
			}
			if g.CapsuleActiveBorder.A > 0 {
				pill.Border(0.5, g.CapsuleActiveBorder)
			}
			fg = g.CapsuleActiveFG
		case hovered || tabCtxOpen || isDropTarget:
			pill.Background(g.CapsuleHoverBG)
			fg = pal.Text
		default:
			fg = pal.Text
		}
	} else {
		switch {
		case active:
			blockui.Elevate(pill.Background(pal.Paper), theme.ElevationCard)
			fg = pal.Text
		case hovered || tabCtxOpen || isDropTarget:
			pill.Background(chrome.Hover)
			fg = pal.Text
		}
	}

	closeHover, closeClicked := false, false
	closeBtn := func() {
		c.Key("tab-close:" + path)
		cb := ui.ButtonBase(c).Size(18, 18).Shrink(0).Center().Radius(theme.RadiusXS).
			Cursor(ui.CursorPointer).Label(fmt.Sprintf(theme.Tr("关闭标签页「%s」", "Close Tab %s"), label))
		if theme.GlassShellEnabled() {
			cb.Radius(theme.RadiusPill)
		}
		closeHover = cb.Hovered()
		closePress := cb.Pressed()
		ic := pal.DuoIconColors(pal.TextSecondary)
		cbBG := ui.Transparent
		if active {
			cbBG = chrome.Hover
		}
		if closeHover || closePress {
			cbBG = chrome.Hover
			if active {
				cbBG = pal.Selected
			}
			ic = pal.DuoIconColors(pal.Text)
		}
		blockui.AnimateSurfaceColors(cb, cbBG, ui.Transparent, false)
		blockui.TactileButton(cb, closeHover, closePress, false)
		cb.Children(func() { icons.DrawAnimated(c, icons.Close, theme.IconMicro, ic, closeHover || closePress) })
		if blockui.IsProbeEnabled() {
			id := fmt.Sprintf("tab-close-%d", ix)
			blockui.Probe(cb, id)
		}
		closeClicked = cb.Clicked()
	}

	var sel ui.Element
	pill.Children(func() {
		selPadL := theme.Space10
		if active && external {
			renderExtPathButton(c, p, path)
			selPadL = 0
		}
		sel = ui.ButtonBase(c.Key("tab-select:"+path)).Grow(1).MinWidth(0).FillHeight().Padding(0, 0, 0, selPadL).Gap(theme.Space6).
			AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).
			FocusRing(false).Role(ui.RoleTab).AccessSelected(active).Label(a11yLabel)
		if p.OnReorderTab != nil {
			var gate *blockui.DragGate
			if p.MenuState != nil {
				gate = &p.MenuState.TabDragGate
			}
			gate.Attach(sel, path, tabDragItem{Path: path}, blockui.DefaultDragThreshold)
		}
		if tabCtxOpen {
			sel.Bind(&p.MenuState.TabCtxTrigger)
		}
		sel.Children(func() {
			if external && !active {
				icons.DrawAnimated(c, icons.LinkOpen, theme.IconMicro, pal.DuoIconColors(pal.MenuMuted), hovered || sel.Pressed())
			} else if !external {
				if customIcon, ok := titlebarTabCustomIcon(p, path); ok {
					pluginui.DrawFileIconAnimated(c, customIcon.Ref, customIcon.Spec, theme.IconInline,
						pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), fg, false), active || hovered || sel.Pressed())
				}
			}
			tabLabel(c, label, fg)
			if dirSuffix != "" {
				ui.Text(c, dirSuffix).FontSize(theme.FontSmall).LineHeight(20.0 / theme.FontSmall).
					FontWeight(theme.WeightRegular).TextColor(pal.MenuMuted).
					Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
			}
		})
		// The close slot is always reserved so a pill never changes width on hover.
		// FocusWithin keeps the close button reachable via keyboard Tab on any tab.
		switch {
		case hovered || pill.FocusWithin() || (active && !dirty):
			closeBtn()
		case dirty:
			ui.Box(c).Size(tabCloseSlot, tabCloseSlot).Shrink(0).Center().Children(func() { tabDirtyDot(c) })
		default:
			ui.Box(c).Size(tabCloseSlot, tabCloseSlot).Shrink(0)
		}
	})
	if shouldReveal && active {
		blockui.RevealActiveItem(pill)
	}
	if isDropTarget || blockui.IsProbeEnabled() {
		pill.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if blockui.IsProbeEnabled() {
				blockui.RecordBounds(fmt.Sprintf("tab-%d", ix), r)
				blockui.RecordBounds("tab:"+path, r)
			}
			if isDropTarget {
				x := r.X
				if dropAfter {
					x = r.X + r.W - 2
				}
				pt.Fill(ui.Rect{X: x, Y: r.Y + 2, W: 2, H: max(r.H-4, 8)}, pal.Accent, 1)
			}
		})
	}

	btn, pressing := sel.PressedButton()
	midTriggered := middleClosePath == path || (p.MenuState == nil && pressing && btn == 2)
	rightClicked := sel.RightClicked() || pill.RightClicked()
	switch {
	case closeClicked || midTriggered:
		if p.MenuState != nil {
			p.MenuState.Close()
		}
		if p.OnCloseTab != nil {
			p.OnCloseTab(path)
		}
	case rightClicked && p.MenuState != nil:
		b := pill.Bounds()
		tx, ty := b.X+8, b.Y+b.H+4
		if px, py, ok := pill.PointerPosition(); ok {
			tx, ty = b.X+px, b.Y+py
		}
		p.MenuState.Close()
		p.MenuState.TabMenuOpen = true
		p.MenuState.TabMenuIndex = ix
		p.MenuState.TabMenuPath = path
		p.MenuState.TabMenuX = tx
		p.MenuState.TabMenuY = ty
		p.MenuState.MenuTrigger = &p.MenuState.TabCtxTrigger
	case ((pressing && btn == 0) || sel.Clicked()) && !closeHover && !active && !sel.Dragging():
		if p.MenuState != nil {
			p.MenuState.Close()
		}
		// thinkly-fast activates on mouse down; Clicked covers a press and
		// release landing in one frame.
		if p.OnSelectTab != nil {
			p.OnSelectTab(path)
		}
	}
}
