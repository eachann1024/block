package pluginui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"block/internal/icons"
	"block/internal/modals"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	storedata "block/store"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	storeSourceOfficial   = "official"
	storeSourceReviewed   = "reviewed"
	storeSourceUnreviewed = "unreviewed"
	storeSortName         = "name"
)

// renderStoreHeaderExtras draws an Update All button (when updates exist) and
// one search field with an inline filter button; source and sort live together
// in the button's menu so the header stays light.
// storeHeaderMetrics sizes the store listing controls: full height in the
// standalone Settings body header, compact when they sit in the window titlebar.
type storeHeaderMetrics struct {
	height     float32
	radius     float32
	inTitlebar bool
}

func newStoreHeaderMetrics(inTitlebar bool) storeHeaderMetrics {
	m := storeHeaderMetrics{height: theme.HeightControl, radius: theme.RadiusMD, inTitlebar: inTitlebar}
	if inTitlebar {
		m.height = theme.HeightCompact
		if theme.GlassShellEnabled() {
			m.radius = theme.RadiusPill
		}
	}
	return m
}

// buttonRadius keeps the button presets' own corner unless the glass capsule asks for pills.
func (m storeHeaderMetrics) buttonRadius() float32 {
	if m.inTitlebar && theme.GlassShellEnabled() {
		return theme.RadiusPill
	}
	return 0
}

func renderStoreHeaderExtras(ctrl *Controller, inTitlebar bool) {
	pal := theme.Ocean()
	hm := newStoreHeaderMetrics(inTitlebar)
	refreshing, _, _, _ := ctrl.sup.StoreStatus()
	updatable := updatableStoreEntries(ctrl)
	batchUpdating, batchDone, batchProg, batchCompleted, batchTotal, batchStarted := ctrl.storeBatchUpdateState(len(updatable))
	if !refreshing && (batchUpdating || batchDone || len(updatable) > 0) {
		label := theme.Tr(fmt.Sprintf("一键更新 (%d)", len(updatable)), fmt.Sprintf("Update All (%d)", len(updatable)))
		busyLabel := theme.Tr("更新中", "Updating")
		if batchUpdating && batchTotal > 1 {
			step := min(batchCompleted+1, batchTotal)
			busyLabel = fmt.Sprintf("%d/%d", step, batchTotal)
		}
		allBusy := len(updatable) > 0
		for _, entry := range updatable {
			if !ctrl.sup.IsPluginBusyAnyNotebook(entry.ID) {
				allBusy = false
				break
			}
		}
		disabled := (ctrl.sup.StoreBusy() && !batchUpdating) || (!batchUpdating && !batchDone && allBusy)
		upAllBtn := bui.UpdateActionButton(bui.UpdateActionOptions{
			ID:        "app-store-update-all",
			Label:     label,
			BusyLabel: busyLabel,
			DoneLabel: theme.Tr("已更新", "Updated"),
			Disabled:  disabled,
			Updating:  batchUpdating,
			Done:      batchDone,
			Progress:  batchProg,
			StartedAt: batchStarted,
			Height:    hm.height,
			Radius:    hm.buttonRadius(),
			PaddingX:  theme.Space12,
		})
		upAllBtn.OnClick(func() {
			if !batchUpdating && !batchDone && !disabled && len(updatable) > 0 {
				ctrl.closeStoreMenus()
				ctrl.RequestUpdateAll(updatable, ctrl.clearPluginState)
				bui.Invalidate()
			}
		})
	}
	query := ctrl.storeQuery
	bg, _ := pal.InputSurfaceColors(ctrl.storeSearchFocused, false)
	glassShell := theme.GlassShellEnabled()
	field := ui.Row().Key("app-store-search-field")
	fieldAttrs := []s.Attr{s.Height(hm.height), s.Padding(0, theme.Space2, 0, theme.Space12), s.Align(s.Center), s.Gap(theme.Space4)}
	if inTitlebar {
		// 顶栏右侧整体不收缩，按窗口宽度给搜索框定宽。
		fieldW := float32(220)
		if vpW, _ := bui.WindowSize(ui.Current()); vpW > 0 && vpW < 980 {
			fieldW = 160
		}
		fieldAttrs = append(fieldAttrs, s.Width(fieldW), s.NoShrink(true))
	} else {
		fieldAttrs = append(fieldAttrs, s.Basis(240), s.Grow(1), s.Shrink(1), s.MinWidth(120), s.MaxWidth(theme.StoreSearchFieldWidth))
	}
	// 玻璃顶栏里外面的胶囊本身就是搜索框：里面不再套第二个圆角底，只留放大镜和一条分隔线。
	flatInCapsule := glassShell && inTitlebar
	if flatInCapsule {
		fieldAttrs = append(fieldAttrs, s.Padding(0, 0, 0, theme.Space2), s.Gap(theme.Space6))
	} else if !glassShell {
		fieldAttrs = append(fieldAttrs, s.Radius(hm.radius), s.Background(bg))
	}
	field.Style(fieldAttrs...)
	if glassShell && !inTitlebar {
		bui.GlassControlSurface(field, false, false, ctrl.storeSearchFocused)
	}
	var filterBtn ui.Element
	field.Children(func() {
		if flatInCapsule {
			searchTint := pal.TextSecondary
			if ctrl.storeSearchFocused {
				searchTint = pal.Accent
			}
			icons.Draw(icons.FindSearch, theme.IconRow, pal.DuoIconColors(searchTint))
		}
		querySig := ctrl.storeQuerySignal(query)
		input := ui.TextInput(querySig)
		input.Placeholder(theme.Tr("搜索插件或作者", "Search plugins or authors")).Key("app-store-search").
			Style(s.Grow(1), s.MinWidth(0), s.Height(hm.height), s.Padding(0), s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.PlaceholderColor(pal.Placeholder), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent)).
			Label(theme.Tr("搜索插件或作者", "Search plugins or authors"))

		bui.InputEditMenu(input.Element)
		input.OnFocus(func(focused bool) {
			// 重画后新建的输入框会接回焦点、再报一次“已聚焦”：状态没变就不再重画，否则会无限重画卡死。
			if ctrl.storeSearchFocused == focused {
				return
			}
			ctrl.storeSearchFocused = focused
			bui.Invalidate()
		})
		input.OnChange(func() {
			ctrl.storeQuery = querySig.Peek()
			bui.Invalidate()
		})

		filtered := ctrl.storeSource != "" || ctrl.storeSort != ""
		filterRadius := theme.RadiusSM
		if glassShell {
			filterRadius = theme.RadiusPill
		}
		filterSize := theme.StoreFilterButtonSize
		if inTitlebar {
			filterSize = hm.height - theme.Space4
		}
		filterBtn = bui.IconButton(icons.SortFilter, bui.IconButtonOptions{
			ID:          "app-store-filter",
			Size:        filterSize,
			IconSize:    theme.IconRow,
			Radius:      filterRadius,
			Tooltip:     theme.Tr("来源与排序", "Source & Sort"),
			Active:      ctrl.storeFilterOpen,
			ActiveStyle: bui.ActiveAccent,
			AlwaysDuo:   filtered,
		})
		if b := filterBtn.Bounds(); b.W > 0 {
			ctrl.storeFilterAnchor = b
		}
		filterBtn.OnClick(func() {
			// 顶栏里刚重建的按钮在渲染时还量不到位置，点击这一刻再取一次。
			if b := filterBtn.Bounds(); b.W > 0 {
				ctrl.storeFilterAnchor = b
			}
			ctrl.storeDevMenuOpen = false
			ctrl.storeFilterOpen = !ctrl.storeFilterOpen
			ctrl.storeMenuFocusPending = ctrl.storeFilterOpen
			ctrl.storeFilterCursor = -1
			bui.Invalidate()
		})
	})
	if flatInCapsule {
		ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Margin(0, theme.Space2, 0, theme.Space2), s.Background(pal.Hairline))
	}
	renderStoreFilterMenu(ctrl, filterBtn, hm)
	renderStoreCreatePluginButton(ctrl, hm)
	renderStoreDevEntry(ctrl, hm)
	if ctrl.storeFilterOpen || ctrl.storeDevMenuOpen {
		bui.ReserveMenuNavKeys()
	}
}

// focusStoreMenu moves the focus into a store menu as it opens. Left on the
// button that opened it, Enter would press that button again instead of
// running the highlighted row.
func focusStoreMenu(ctrl *Controller, card ui.Element) {
	card.Focusable().TabStop(false).FocusRing(false)
	if ctrl.storeMenuFocusPending {
		ctrl.storeMenuFocusPending = false
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		card.Focus()
	}
}

// menuGap is the distance from a header button to its menu. Inside the glass
// capsule the button sits inset from the rim, so the menu clears the rim too.
func (m storeHeaderMetrics) menuGap(anchor ui.Rect) float32 {
	if m.inTitlebar && theme.GlassShellEnabled() {
		return max((theme.GlassCapsuleHeight-anchor.H)*0.5, 0) + theme.Space6
	}
	return theme.Space6
}

func renderStoreFilterMenu(ctrl *Controller, opener ui.Element, hm storeHeaderMetrics) {
	c := ui.Current()
	if !ctrl.storeFilterOpen || ctrl.storeFilterAnchor.W <= 0 {
		return
	}
	pick := func(target *string, value string) func() {
		return func() {
			*target = value
			ctrl.storeFilterOpen = false
			bui.Invalidate()
		}
	}
	source, sortBy := ctrl.storeSource, ctrl.storeSort
	items := []bui.MenuItemSpec{
		{ID: "app-store-source-all", Label: theme.Tr("全部来源", "All sources"), Checked: source == "", OnClick: pick(&ctrl.storeSource, "")},
		{ID: "app-store-source-official", Label: theme.Tr("官方", "Official"), Checked: source == storeSourceOfficial, OnClick: pick(&ctrl.storeSource, storeSourceOfficial)},
		{ID: "app-store-source-reviewed", Label: theme.Tr("已审核", "Reviewed"), Checked: source == storeSourceReviewed, OnClick: pick(&ctrl.storeSource, storeSourceReviewed)},
		{ID: "app-store-source-unreviewed", Label: theme.Tr("社区", "Community"), Checked: source == storeSourceUnreviewed, OnClick: pick(&ctrl.storeSource, storeSourceUnreviewed)},
		{Separator: true},
		{ID: "app-store-sort-downloads", Label: theme.Tr("最多下载", "Most downloaded"), Checked: sortBy == "", OnClick: pick(&ctrl.storeSort, "")},
		{ID: "app-store-sort-name", Label: theme.Tr("按名称", "By name"), Checked: sortBy == storeSortName, OnClick: pick(&ctrl.storeSort, storeSortName)},
	}
	vpW, vpH := bui.WindowSize(c)
	menuW := min(theme.StoreFilterMenuWidth, max(vpW-theme.Space16, 1))
	estH := bui.EstimateMenuHeight(items)
	spec := bui.PlaceBelow(ctrl.storeFilterAnchor).
		WithAlignX(bui.AlignX{Kind: bui.AlignRight}).
		WithGap(hm.menuGap(ctrl.storeFilterAnchor))
	maxH := bui.MaxHeightForSpec(spec, vpW, vpH, 320)
	popH := min(estH, maxH)
	pl := bui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

	bui.PersistentMenuOverlay(bui.PersistentMenuSpec{
		ID:            "app-store-filter-menu",
		Placement:     pl,
		Width:         menuW,
		MaxHeight:     maxH,
		Role:          ui.RoleMenu,
		BackdropKey:   "app-store-filter-scrim",
		BackdropPress: true,
		DisableEsc:    true,
		OnClose: func() {
			ctrl.storeFilterOpen = false
			bui.Invalidate()
		},
	}, func(card ui.Element) {
		focusStoreMenu(ctrl, card)
		bui.NavigateMenu(card, items, &ctrl.storeFilterCursor)
		card.OverlayShortcut(0, ui.KeyEscape, func() {
			ctrl.storeFilterOpen = false
			if opener.Valid() {
				opener.Focus()
			}
			bui.Invalidate()
		})
		card.Children(func() {
			for i, it := range items {
				bui.MenuRow(it, i == ctrl.storeFilterCursor)
			}
		})
	})
}

type storeCard struct {
	entry       plugins.StoreAppEntry
	installed   plugins.InstalledApp
	downloads   int
	isInstalled bool
	source      string
}

func renderStoreBody(ctrl *Controller, onSelectTab func(nextTab string)) {
	c := ui.Current()
	pal := theme.Ocean()
	locale := ctrl.sup.Locale()
	refreshing, installingID, storeErr, _ := ctrl.sup.StoreStatus()
	selectedCat := ctrl.storeCategoryValue()

	body := ui.Column().Key("app-store-body").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space24))
	body.OnFileDragOver(func(over bool) {
		if ctrl.storeFileDragOver != over {
			ctrl.storeFileDragOver = over
			bui.Invalidate()
		}
	})
	fileDragOver := ctrl.storeFileDragOver

	body.Children(func() {
		if storeErr != "" {
			errCopied := !ctrl.storeErrorCopiedAt.IsZero() &&
				c.Now().Sub(ctrl.storeErrorCopiedAt) < storeErrCopiedHold
			if errCopied {
				bui.ScheduleInvalidate(storeErrCopiedHold - c.Now().Sub(ctrl.storeErrorCopiedAt))
			}
			ui.Row().Key("app-store-error").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.Space10, theme.Space12), s.Gap(theme.Space8), s.Radius(theme.RadiusMD), s.Background(pal.DangerSurface), s.BorderWidth(1), s.BorderColor(pal.Danger), s.Align(s.Center), s.Justify(s.SpaceBetween), bui.CascadeRowTransition(0)).Children(func() {
				ui.Text(storeErr).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Danger), s.Grow(1), s.MinWidth(0))

				zeroShrink := float32(0)
				copyLbl := theme.Tr("复制报错给 AI", "Copy Error for AI")
				copyIc := icons.Sparkles
				copyStyle := bui.ButtonSecondary
				if errCopied {
					copyLbl = theme.Tr("已复制", "Copied")
					copyIc = icons.Check
					copyStyle = bui.ButtonSuccess
				}
				copyBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:          "app-store-error-copy-ai",
					Label:       copyLbl,
					Leading:     &copyIc,
					Style:       copyStyle,
					CompactText: true,
					Height:      theme.HeightCompact,
					PaddingX:    theme.Space10,
					Shrink:      &zeroShrink,
				})
				copyBtn.OnClick(func() {
					if ctrl.copyErrorReportForAI("", "", theme.Tr("应用商店安装/加载错误", "App Store Install Error"), storeErr, ctrl.recentFrontendErrorsForAI(installingID)) {
						ctrl.storeErrorCopiedAt = c.Now()
						bui.ScheduleInvalidate(storeErrCopiedHold)
						bui.Invalidate()
					}
				})

				dismissBtn := bui.IconButton(icons.Close, bui.IconButtonOptions{
					ID:      "app-store-error-dismiss",
					Label:   theme.Tr("关闭提示", "Dismiss"),
					Variant: bui.IconPlain,
					Danger:  true,
				})
				dismissBtn.OnClick(func() {
					ctrl.sup.ClearStoreMessage()
					bui.Invalidate()
				})
			})
		}

		if refreshing {
			renderStoreSkeleton()
			if fileDragOver {
				renderStoreDropOverlay()
			}
			return
		}

		view := ctrl.storeView(locale)
		if strings.TrimSpace(ctrl.storeQuery) == "" && ctrl.storeSource == "" && selectedCat == "" {
			renderStoreHero(ctrl, locale, installingID, onSelectTab)
		}
		renderStoreCategoryTabs(ctrl, selectedCat, locale, view)

		list := view.cards
		if selectedCat != "" {
			list = make([]storeCard, 0, view.catCounts[selectedCat])
			for _, card := range view.cards {
				if card.entry.EffectiveCategory() == selectedCat {
					list = append(list, card)
				}
			}
		}

		if len(list) == 0 {
			renderStoreEmptyState(ctrl, selectedCat, locale)
			if fileDragOver {
				renderStoreDropOverlay()
			}
			return
		}

		// Rank numbers only make sense while the list is ordered by downloads.
		ranked := ctrl.storeSort != storeSortName && strings.TrimSpace(ctrl.storeQuery) == ""
		renderStoreList(ctrl, list, ranked, locale, installingID, onSelectTab)

		if fileDragOver {
			renderStoreDropOverlay()
		}
	})
	body.OnFileDrop(func(dropped []string) {
		ctrl.storeFileDragOver = false
		if len(dropped) > 0 {
			ctrl.handleStoreDroppedFiles(dropped)
		}
		bui.Invalidate()
	})
}

func renderStoreCategoryTabs(

	ctrl *Controller,
	selected plugins.Category,
	locale string,
	view *storeViewSnapshot,
) {
	pal := theme.Ocean()

	type catTabSpec struct {
		cat   plugins.Category
		key   string
		label string
	}
	countOf := func(cat plugins.Category) int {
		if cat == "" {
			return len(view.cards)
		}
		return view.catCounts[cat]
	}
	tabs := make([]catTabSpec, 0, 1+len(plugins.StoreCategories()))
	tabs = append(tabs, catTabSpec{
		cat:   "",
		key:   "all",
		label: theme.Tr("全部", "All"),
	})
	for _, cat := range plugins.StoreCategories() {
		tabs = append(tabs, catTabSpec{
			cat:   cat,
			key:   string(cat),
			label: plugins.CategoryLabel(cat, locale),
		})
	}

	glassShell := theme.GlassShellEnabled()
	ui.Column().Key("app-store-cat-bar").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space12)).Children(func() {
		ui.Row().Key("app-store-cat-tabs").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space4), s.Wrap(true), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, t := range tabs {
				tab := t
				active := selected == tab.cat
				btnID := "app-store-cat-" + tab.key
				btn := ui.ButtonBase().Key(btnID).
					Style(s.Height(theme.HeightControl), s.Padding(0, theme.Space12, 0, theme.Space12), s.Gap(theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer), s.NoShrink(true)).Label(tab.label)
				if glassShell {
					bui.GlassControlSurface(btn, false, false, active)
				} else if active {
					btn.Style(s.Background(pal.Selected))
				} else {
					btn.Style(s.Hover(s.Background(pal.Hover)), s.Pressed(s.Background(pal.Selected)))
				}
				bui.TactileCard(btn, false, false, active, false)
				btn.Children(func() {
					lblColor := pal.TextSecondary
					if active {
						lblColor = pal.Text
					}
					ui.Text(tab.label).
						Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
							theme.WeightControl)), s.TextColor(lblColor), s.SingleLine(true))
					if n := countOf(tab.cat); n > 0 {
						ui.Text(strconv.Itoa(n)).Style(s.Font("monospace"), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Placeholder), s.SingleLine(true))
					}
				})
				btn.OnClick(func() {
					ctrl.setStoreCategory(tab.cat)
					bui.Invalidate()
				})
			}
		})
	})
}

func storeCardActionButton(

	id, label string,
	style bui.ActionButtonStyle,
	leadingDot, disabled, busy bool,
) ui.Element {
	return bui.ActionButtonWithOptions(bui.ActionButtonOptions{
		ID:          id,
		Label:       label,
		Style:       style,
		LeadingDot:  leadingDot,
		CompactText: true,
		Disabled:    disabled,
		Loading:     busy,
		Height:      theme.HeightCompact,
		MinWidth:    theme.StoreCardActionWidth,
		PaddingX:    theme.Space6,
	})
}

func (ctrl *Controller) storeUpdateState(

	entry plugins.StoreAppEntry,
	installed plugins.InstalledApp,
	isInstalled bool,
) (updating, done bool, progress float32, startedAt time.Time) {
	c := ui.Current()
	if ctrl.storeWasUpdating == nil {
		ctrl.storeWasUpdating = make(map[string]bool)
	}
	if ctrl.storeUpdateDoneAt == nil {
		ctrl.storeUpdateDoneAt = make(map[string]time.Time)
	}
	prog, start, active := ctrl.sup.InstallProgress(entry.ID)
	hasUpdate := isInstalled && entry.ID != plugins.DiagnosticsPluginID && storeEntryHasUpdate(entry, installed)
	if active && (hasUpdate || ctrl.storeWasUpdating[entry.ID]) {
		ctrl.storeWasUpdating[entry.ID] = true
		delete(ctrl.storeUpdateDoneAt, entry.ID)
		return true, false, prog, start
	}
	if ctrl.storeWasUpdating[entry.ID] {
		delete(ctrl.storeWasUpdating, entry.ID)
		if isInstalled && !hasUpdate {
			ctrl.storeUpdateDoneAt[entry.ID] = c.Now()
		}
	}
	if doneAt, ok := ctrl.storeUpdateDoneAt[entry.ID]; ok {
		if rem := bui.UpdateDoneHoldDuration - c.Now().Sub(doneAt); rem > 0 {
			bui.ScheduleInvalidate(rem)
			return false, true, 1, doneAt
		}
		delete(ctrl.storeUpdateDoneAt, entry.ID)
	}
	return false, false, 0, time.Time{}
}

func (ctrl *Controller) storeBatchUpdateState(
	updatableCount int,
) (updating, done bool, progress float32, completed, total int, startedAt time.Time) {
	c := ui.Current()
	prog, doneCnt, totalCnt, start, active := ctrl.sup.BatchUpdateProgress()
	if active {
		ctrl.storeBatchWasUpdating = true
		ctrl.storeBatchDoneAt = time.Time{}
		return true, false, prog, doneCnt, totalCnt, start
	}
	if ctrl.storeBatchWasUpdating {
		ctrl.storeBatchWasUpdating = false
		if updatableCount == 0 {
			ctrl.storeBatchDoneAt = c.Now()
		}
	}
	if !ctrl.storeBatchDoneAt.IsZero() {
		if rem := bui.UpdateDoneHoldDuration - c.Now().Sub(ctrl.storeBatchDoneAt); rem > 0 {
			bui.ScheduleInvalidate(rem)
			return false, true, 1, 0, 0, ctrl.storeBatchDoneAt
		}
		ctrl.storeBatchDoneAt = time.Time{}
	}
	return false, false, 0, 0, 0, time.Time{}
}

func renderStoreCardAction(
	ctrl *Controller,
	card storeCard,
	busy, hasSettings bool,
	installingID string,
	onSelectTab func(nextTab string),
) (actionHandled, actionHovered bool) {
	pal := theme.Ocean()
	entry := card.entry
	hasUpdate := card.isInstalled && entry.ID != plugins.DiagnosticsPluginID && storeEntryHasUpdate(entry, card.installed)
	updating, done, prog, startedAt := ctrl.storeUpdateState(entry, card.installed, card.isInstalled)
	if hasUpdate || updating || done {
		pluginBusy := ctrl.sup.IsPluginBusyAnyNotebook(entry.ID)
		disabled := (installingID != "" && !updating) || (pluginBusy && !updating)
		upBtn := bui.UpdateActionButton(bui.UpdateActionOptions{
			ID:          "app-store-update-" + entry.ID,
			Label:       theme.Tr("更新", "Update"),
			DoneLabel:   theme.Tr("已更新", "Done"),
			CompactText: true,
			Disabled:    disabled,
			Updating:    updating,
			Done:        done,
			Progress:    prog,
			StartedAt:   startedAt,
			Height:      theme.HeightCompact,
			MinWidth:    theme.StoreCardActionWidth,
			PaddingX:    theme.Space8,
		})
		upBtn.OnClick(func() {
			if !updating && !done && !disabled {
				ctrl.closeStoreMenus()
				ctrl.RequestInstallEntry(entry, ctrl.clearPluginState)
				bui.Invalidate()
			}
		})
		return false, false
	}
	if card.isInstalled && hasSettings {
		openBtn := storeCardActionButton("app-store-open-"+entry.ID, theme.Tr("打开", "Open"), bui.ButtonSecondary, false, busy, busy)
		openBtn.OnClick(func() {
			if !busy {
				ctrl.closeStoreMenus()
				if onSelectTab != nil {
					onSelectTab(modals.TabPluginPrefix + entry.ID)
				} else {
					ctrl.openStoreReadme(entry, card.installed)
					bui.Invalidate()
				}
			}
		})
		return false, false
	}
	if card.isInstalled {
		ui.Row().Key("app-store-installed-"+entry.ID).
			Style(s.MinWidth(theme.StoreCardActionWidth), s.Height(theme.HeightCompact), s.Padding(0, theme.Space6, 0, theme.Space6), s.Gap(theme.Space4), s.Radius(theme.RadiusMD), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			icons.Draw(icons.Check, theme.IconMicro, pal.MinimalIconColors(pal.TextSecondary))
			ui.Text(theme.Tr("已安装", "Installed")).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
				theme.WeightControl)), s.TextColor(pal.TextSecondary), s.SingleLine(true))
		})
		return false, false
	}

	label := theme.Tr("安装", "Install")
	if busy {
		label = theme.Tr("安装中", "Installing")
	}
	disabled := installingID != "" && !busy
	btn := storeCardActionButton("app-store-install-"+entry.ID, label, bui.ButtonAccentOutline, false, disabled, busy)
	btn.OnClick(func() {
		if !busy && !disabled {
			ctrl.closeStoreMenus()
			ctrl.RequestInstallEntry(entry, ctrl.clearPluginState)
			bui.Invalidate()
		}
	})
	return false, false
}

func renderStoreSource(author, source string, fadeBG s.Color) {
	pal := theme.Ocean()
	if source == storeSourceOfficial {
		bui.SemanticTag(bui.TagOptions{
			Label:   theme.Tr("Block 官方", "Block Official"),
			Tone:    bui.TagAccent,
			Pill:    true,
			Compact: true,
			Leading: func(fg s.Color) {
				DrawDuoSpec(plugins.AppStoreIconSpec(), theme.IconMicro, pal.DuoIconColors(fg))
			},
		})
		return
	}
	hasAuthor := strings.TrimSpace(author) != ""
	hasCommunity := source == storeSourceUnreviewed
	if !hasAuthor && !hasCommunity {
		return
	}
	ui.Row().Style(s.MinWidth(0), s.Shrink(1), s.Height(theme.KeycapHeight), s.Gap(theme.Space6), s.Align(s.Center)).Children(func() {
		if hasAuthor {
			renderStoreAuthor(author, fadeBG)
		}
		if hasCommunity {
			renderStoreUnreviewed()
		}
	})
}

func renderStoreUnreviewed() {
	bui.CommunityBadge(true)
}

func renderStoreAuthor(author string, bg s.Color) {
	pal := theme.Ocean()
	if theme.GlassShellEnabled() {
		// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		label := ui.Text(author).Style(s.MinWidth(0), s.Shrink(1), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.Ellipsis("…"))
		bui.Tooltip(label, author)
		return
	}
	var fullWidth float32
	if lay := ui.ShapeText(author, s.FontSize(theme.FontMeta), 0); lay != nil {
		fullWidth = lay.Width
	}
	// TODO(mygo 1.0): .MaxWidth(fullWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	wrapper := ui.Box().Style(s.MinWidth(0), s.MaxWidth(fullWidth), s.Shrink(1), s.Overflow(s.Clip))
	wrapper.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
		if bounds.W >= fullWidth {
			return
		}
		width := min(theme.StoreAuthorFadeWidth, bounds.W)
		fade := ui.Rect{X: bounds.X + bounds.W - width, Y: bounds.Y, W: width, H: bounds.H}
		p.FillGradient(fade, ui.LinearGradient{From: bg.Alpha(0), To: bg, Angle: 90}, 0)
	}).Children(func() {
		// TODO(mygo 1.0): .Width(fullWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(author).Style(s.Width(fullWidth), s.NoShrink(true), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.SingleLine(true))
	})
	bui.Tooltip(wrapper, author)
}

func storeAppIsBeta(entry plugins.StoreAppEntry, installed plugins.InstalledApp, isInstalled bool) bool {
	if isInstalled {
		return installed.Manifest.Beta
	}
	return entry.Beta
}

func storeAppSource(ctrl *Controller, entry plugins.StoreAppEntry, installed plugins.InstalledApp, isInstalled bool) string {
	if storeAppIsOfficial(ctrl, entry, installed, isInstalled) {
		return storeSourceOfficial
	}
	if storeAppIsReviewed(ctrl, entry, installed, isInstalled) {
		return storeSourceReviewed
	}
	return storeSourceUnreviewed
}

func storeAppIsOfficial(ctrl *Controller, entry plugins.StoreAppEntry, installed plugins.InstalledApp, isInstalled bool) bool {
	if !isInstalled {
		return entry.Verified && plugins.IsOfficialRepo(entry.Repo)
	}
	if ctrl == nil || ctrl.sup == nil || ctrl.sup.Store() == nil {
		return false
	}
	return ctrl.sup.Store().MatchesOfficialSource(installed, entry)
}

func storeAppIsReviewed(ctrl *Controller, entry plugins.StoreAppEntry, installed plugins.InstalledApp, isInstalled bool) bool {
	if !plugins.IsReviewedAuthorRepo(entry.Repo) {
		return false
	}
	if !isInstalled {
		return true
	}
	if ctrl == nil || ctrl.sup == nil || ctrl.sup.Store() == nil {
		return false
	}
	return ctrl.sup.Store().MatchesReviewedSource(installed, entry)
}

func buildStoreEntries(catalog *plugins.StoreIndex, installed []plugins.InstalledApp) []plugins.StoreAppEntry {
	var all []plugins.StoreAppEntry
	seen := make(map[string]bool)
	if catalog != nil {
		for _, app := range catalog.Apps {
			if app.ID == "" || seen[app.ID] || storedata.Blocklisted(app.ID, app.Repo) {
				continue
			}
			seen[app.ID] = true
			all = append(all, app)
		}
	}
	for _, inst := range installed {
		id := inst.Manifest.ID
		if id == "" || seen[id] || storedata.Blocklisted(id, inst.Manifest.Repo) {
			continue
		}
		seen[id] = true
		all = append(all, plugins.StoreAppEntry{
			App:               inst.Manifest.App,
			ID:                id,
			Category:          inst.Manifest.EffectiveCategory(),
			Name:              inst.Manifest.Name,
			Version:           inst.Manifest.Version,
			Beta:              inst.Manifest.Beta,
			Author:            inst.Manifest.Author,
			Repo:              inst.Manifest.Repo,
			Summary:           inst.Manifest.Summary,
			Permissions:       inst.Manifest.Permissions,
			PermissionReasons: plugins.ClonePermissionReasons(inst.Manifest.PermissionReasons),
			Surfaces:          inst.Manifest.Surfaces,
			FileExtensions:    inst.Manifest.DisplayFileExtensions(),
			Icon:              inst.Manifest.Icon,
		})
	}
	return all
}
