package ai

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func modelMgrAnchorKey(isAPI bool, provID string, kind model.BackendKind) string {
	if isAPI {
		return "api:" + strings.TrimSpace(provID)
	}
	return "agent:" + string(kind)
}

func (c *Controller) openModelManagerPopover(isAPI bool, provID string, kind model.BackendKind) {
	c.mu.Lock()
	sameTarget := c.modelMgrOpen && c.modelMgrIsAPI == isAPI &&
		((isAPI && c.modelMgrProvID == provID) || (!isAPI && c.modelMgrBackend == kind))
	if sameTarget {
		c.modelMgrOpen = false
		c.mu.Unlock()
		c.requestRedraw()
		return
	}
	c.modelMgrOpen = true
	c.modelMgrIsAPI = isAPI
	c.modelMgrProvID = provID
	c.modelMgrBackend = kind
	c.modelMgrSearch = ""
	c.modelMgrFilterOn = false
	c.modelMgrSearchSig = nil
	ensureScrollState(&c.modelMgrScroll).ScrollTo(0, 0)
	c.annotMenuOpen = false
	c.mu.Unlock()
	c.requestRedraw()

	if isAPI {
		c.refreshProviderModelsAsync(provID, false)
	} else {
		c.refreshModelsAsync(kind)
	}
}

func (c *Controller) renderModelManagerTrigger(pal theme.Palette, isAPI bool, provID string, kind model.BackendKind, btnID string) {
	c.mu.RLock()
	active := c.modelMgrOpen && c.modelMgrIsAPI == isAPI &&
		((isAPI && c.modelMgrProvID == provID) || (!isAPI && c.modelMgrBackend == kind))
	var enabledCnt, totalCnt int
	if isAPI {
		enabledCnt, totalCnt = c.providerEnabledModelCountLocked(provID)
	} else {
		enabledCnt, totalCnt = c.backendEnabledModelCountLocked(kind)
	}
	c.mu.RUnlock()

	anchorKey := modelMgrAnchorKey(isAPI, provID, kind)
	glassShell := theme.GlassShellEnabled()

	btnRad := theme.RadiusSM
	if glassShell {
		btnRad = theme.RadiusPill
	}
	btnLabel := theme.Tr("模型", "Models")
	ariaLbl := btnLabel
	if totalCnt > 0 {
		ariaLbl = fmt.Sprintf("%s %d", btnLabel, enabledCnt)
	}
	btnAttrs := []style.Attr{
		style.Height(theme.IconButtonBox), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space4),
		style.NoShrink(true), style.Align(style.Center), style.Radius(btnRad), style.Cursor(style.CursorPointer),
	}
	if !glassShell {
		bdr := pal.BtnBorder
		if active {
			bdr = pal.Accent
		}
		btnAttrs = append(btnAttrs, style.BorderWidth(1), style.BorderColor(bdr))
		if !active {
			btnAttrs = append(btnAttrs, style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
		}
	}
	btn := ui.ButtonBase().Key(btnID).Style(btnAttrs...).Label(ariaLbl).Group()
	if glassShell {
		bui.GlassControlSurface(btn, false, false, active).Style(style.Radius(theme.RadiusPill))
	} else {
		bg := pal.Paper
		bdr := pal.BtnBorder
		if active {
			bg = pal.SelectionBG
			bdr = pal.Accent
		}
		bui.AnimateSurfaceColors(btn, bg, bdr, false)
	}
	bui.TactileButton(btn, false, false, false)
	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		c.mu.Lock()
		if c.modelMgrAnchors == nil {
			c.modelMgrAnchors = make(map[string]ui.Rect)
		}
		c.modelMgrAnchors[anchorKey] = r
		c.mu.Unlock()
	})
	btn.Children(func() {
		lblCol := pal.TextSecondary
		lblWeight := theme.WeightRegular
		lblAttrs := []style.Attr{style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.SingleLine(true)}
		if active {
			lblCol = pal.Accent
			lblWeight = theme.WeightControl
		} else {
			lblAttrs = append(lblAttrs, style.GroupHover(style.TextColor(pal.Text)))
		}
		lblAttrs = append(lblAttrs, style.FontWeight(style.Weight(lblWeight)), style.TextColor(lblCol))
		ui.Text(btnLabel).Style(lblAttrs...)
		if totalCnt > 0 {
			ui.Text(strconv.Itoa(enabledCnt)).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall),
				style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
		}
	})
	btn.OnClick(func() {
		c.openModelManagerPopover(isAPI, provID, kind)
	})
}

func (c *Controller) closeModelManager() {
	c.mu.Lock()
	c.modelMgrOpen = false
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) renderModelManagerPopover(pal theme.Palette) {
	cUI := ui.Current()
	c.mu.RLock()
	if !c.modelMgrOpen {
		c.mu.RUnlock()
		return
	}
	isAPI := c.modelMgrIsAPI
	provID := c.modelMgrProvID
	kind := c.modelMgrBackend
	query := strings.TrimSpace(c.modelMgrSearch)
	filterOn := c.modelMgrFilterOn
	anchorKey := modelMgrAnchorKey(isAPI, provID, kind)
	trigger := c.modelMgrAnchors[anchorKey]

	var title string
	var apiIcon icons.Icon
	var apiBrandColor style.Color
	var items []managedModelItem
	var status string
	if isAPI {
		entries := orderedProviderEntries(c.providerCfg)
		for _, e := range entries {
			if e.ID == provID {
				title = e.Name
				apiIcon = e.Icon
				apiBrandColor = e.BrandColor
				break
			}
		}
		if title == "" {
			title = provID
		}
		items, status = c.managedProviderModelsLocked(provID)
	} else {
		if opt, ok := c.backendsCfg.Adapters[string(kind)]; ok && strings.TrimSpace(opt.Name) != "" {
			title = strings.TrimSpace(opt.Name)
		} else {
			title = backendLabel(kind)
		}
		items, status = c.managedBackendModelsLocked(kind)
	}
	c.mu.RUnlock()

	winW, winH := bui.WindowSize(cUI)
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{X: max(winW-220, 16), Y: 120, W: 72, H: theme.IconButtonBox}
	}

	popW := min(float32(328), max(winW-theme.Space16, 260))
	targetH := float32(336)
	spec := bui.PlaceBelow(trigger).WithAlignX(bui.AlignX{Kind: bui.AlignRight}).WithGap(theme.Space6).WithMargin(theme.Space8)
	maxH := bui.MaxHeightForSpec(spec, winW, winH, targetH)
	popH := min(targetH, maxH)

	ais := pal.AISurface()
	glassShell := theme.GlassShellEnabled()
	g := pal.Glass(false)
	sepW := float32(1)
	sepCol := pal.Hairline
	if glassShell {
		sepW = theme.GlassBorderWidth
		sepCol = g.SettingsRowDivider
	}

	headerH := float32(40)
	searchH := float32(40)
	listH := max(popH-headerH-searchH-sepW*2, 72)

	type scoredManagedItem struct {
		item  managedModelItem
		score int
	}
	var filtered []managedModelItem
	if query == "" {
		filtered = make([]managedModelItem, 0, len(items))
		for _, it := range items {
			if filterOn && !it.Enabled {
				continue
			}
			filtered = append(filtered, it)
		}
	} else {
		var scored []scoredManagedItem
		for _, it := range items {
			if filterOn && !it.Enabled {
				continue
			}
			if sc, ok := fuzzy.Score(query, []string{it.Label, it.RawValue}, nil, true); ok {
				scored = append(scored, scoredManagedItem{item: it, score: sc})
			}
		}
		sort.SliceStable(scored, func(i, j int) bool {
			return scored[i].score > scored[j].score
		})
		filtered = make([]managedModelItem, len(scored))
		for i, s := range scored {
			filtered[i] = s.item
		}
	}

	pinnedCount := 0
	if query == "" {
		for _, it := range filtered {
			if it.Pinned {
				pinnedCount++
			} else {
				break
			}
		}
	}
	hasPinnedDivider := pinnedCount > 0 && pinnedCount < len(filtered)
	isLoading := status == "loading"
	mgrScroll := ensureScrollState(&c.modelMgrScroll)

	bui.FloatingMenuPanel(bui.FloatingMenuPanelOptions{
		ID:           "ai-model-manager-popover",
		Spec:         spec,
		Width:        popW,
		EstHeight:    popH,
		MaxHeightCap: targetH,
		NoPadding:    true,
		FixedHeight:  true,
		OnClose:      c.closeModelManager,
	}, func(panel ui.Element, _ bui.FloatingMenuLayout) {
		panel.Children(func() {
			// 1. Header: provider icon + name + refresh + close.
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(headerH), style.Padding(0, theme.Space8, 0, theme.Space12),
				style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween),
				style.BorderColor(sepCol), style.BorderWidth(0, 0, sepW, 0)).Children(func() {
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space8), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(theme.IconRow), style.Height(theme.IconRow), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						if isAPI {
							icons.Draw(apiIcon, theme.IconRow, pal.MonoIconColors(apiBrandColor))
						} else {
							icons.Brand(kind, theme.IconRow, pal.Text)
						}
					})
					ui.Text(title).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody),
						style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text),
						style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})

				ui.Row().Style(style.NoShrink(true), style.Gap(theme.Space2), style.Align(style.Center)).Children(func() {
					refTip := theme.Tr("刷新模型", "Refresh models")
					if isLoading {
						refTip = theme.Tr("正在刷新…", "Refreshing…")
					}
					refBtn := bui.IconButton(icons.Refresh, bui.IconButtonOptions{
						ID:       "ai-model-mgr-refresh",
						Label:    refTip,
						Tooltip:  refTip,
						Variant:  bui.IconPlain,
						Size:     theme.HeightChrome,
						IconSize: theme.IconInline,
						Loading:  isLoading,
					})
					if !isLoading {
						refBtn.OnClick(func() {
							if isAPI {
								c.refreshProviderModelsAsync(provID, true)
							} else {
								c.forceRefreshModelsAsync(kind)
							}
							c.requestRedraw()
						})
					}

					closeBtn := bui.IconButton(icons.Close, bui.IconButtonOptions{
						ID:       "ai-model-mgr-close",
						Label:    theme.Tr("关闭", "Close"),
						Tooltip:  theme.Tr("关闭", "Close"),
						Variant:  bui.IconPlain,
						Size:     theme.HeightChrome,
						IconSize: theme.IconInline,
					})
					closeBtn.OnClick(c.closeModelManager)
				})
			})

			// 2. Search bar + All/On compact segmented toggle.
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(searchH), style.Padding(0, theme.Space10, 0, theme.Space12),
				style.Gap(theme.Space8), style.Align(style.Center),
				style.BorderColor(sepCol), style.BorderWidth(0, 0, sepW, 0)).Children(func() {
				ui.Box().Style(style.Width(theme.HeightMicro), style.Height(theme.HeightMicro), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					icons.Draw(icons.FindSearch, theme.IconInline, pal.DuoIconColors(pal.Placeholder))
				})
				c.mu.Lock()
				if c.modelMgrSearchSig == nil || c.modelMgrSearchSig.Peek() != c.modelMgrSearch {
					c.modelMgrSearchSig = ui.NewSignal(c.modelMgrSearch)
				}
				searchSig := c.modelMgrSearchSig
				c.mu.Unlock()
				in := ui.TextInputBase(searchSig)
				in.Placeholder(theme.Tr("搜索模型", "Search models"))
				in.Key("ai-model-mgr-search").
					Style(style.Grow(1), style.MinWidth(0), style.Height(theme.HeightCompact), style.Padding(0),
						style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text),
						style.CaretColor(pal.Accent), style.CaretWidth(2), style.PlaceholderColor(pal.Placeholder)).
					Ref(&c.modelMgrSearchHdl)
				bui.InputEditMenu(in.Element)
				in.OnChange(func() {
					mgrScroll.ScrollTo(0, 0)
					c.mu.Lock()
					c.modelMgrSearch = searchSig.Peek()
					c.mu.Unlock()
					c.requestRedraw()
				})
				in.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						c.closeModelManager()
						return true
					}
					return false
				}))

				filterIdx := 0
				if filterOn {
					filterIdx = 1
				}
				bui.SegmentedControlWithOptions("ai-model-mgr-filter", &filterIdx, []bui.SegmentOption{
					{ID: "ai-model-mgr-filter-all", Label: theme.Tr("全部", "All")},
					{ID: "ai-model-mgr-filter-on", Label: theme.Tr("已开", "On")},
				}, bui.SegmentedControlOptions{
					Quiet:         true,
					TrackHeight:   theme.HeightChrome,
					SegmentHeight: theme.HeightMicro,
					OnChange: func(idx int) {
						c.mu.Lock()
						c.modelMgrFilterOn = idx == 1
						c.mu.Unlock()
						mgrScroll.ScrollTo(0, 0)
						c.requestRedraw()
					},
				})
			})

			// 3. Scrollable model list (hover-reveal star + clean model name + Pluck switch).
			list := bui.Scroll(mgrScroll).Key("ai-model-mgr-list").
				Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(theme.Space6, theme.Space6, theme.Space8, theme.Space6), style.Gap(theme.Space2))
			bui.ScrollEdgeFade(list, mgrScroll, listH)
			list.Children(func() {
				emptyH := max(listH-theme.Space6-theme.Space8-2, 48)
				if len(items) == 0 && isLoading {
					renderDeckModelSkeleton(pal, theme.HeightControl, theme.Space8, theme.Space2, 6)
					return
				}
				if len(filtered) == 0 {
					msg := theme.Tr("暂无可用模型", "No models available")
					switch {
					case status == "unconfigured":
						msg = theme.Tr("请先填写连接信息", "Configure connection first")
					case strings.HasPrefix(status, "error:"):
						msg = theme.Tr("无法获取模型", "Models unavailable")
					case query != "" && len(items) > 0:
						msg = theme.Tr("无匹配模型", "No matching models")
					case filterOn && len(items) > 0:
						msg = theme.Tr("暂无已开启模型", "No enabled models")
					}
					ui.Column().Style(style.Width(style.Fill), style.Height(emptyH), style.Align(style.Center), style.Justify(style.Center), style.Padding(theme.Space12)).Children(func() {
						ui.Text(msg).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
					})
					return
				}

				rowRad := theme.RadiusSM
				if glassShell {
					rowRad = theme.RadiusListG
				}
				for idx, it := range filtered {
					item := it
					if hasPinnedDivider && idx == pinnedCount {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Margin(theme.Space4, theme.Space6), style.Background(pal.Hairline))
					}

					rowKey := fmt.Sprintf("ai-model-mgr-row-%d-%s", idx, item.CanonicalID)
					row := ui.Row().Key(rowKey).Style(style.Width(style.Fill), style.MinWidth(0), style.Height(theme.HeightControl),
						style.Padding(0, theme.Space6, 0, theme.Space6), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(rowRad),
						style.Hover(style.Background(ais.HoverBG))).Group()
					row.Children(func() {
						starID := fmt.Sprintf("ai-model-mgr-star-%d", idx)
						starTip := theme.Tr("置顶常用", "Pin model")
						if item.Pinned {
							starTip = theme.Tr("取消置顶", "Unpin model")
						}
						starAttrs := []style.Attr{
							style.Width(theme.HeightMicro), style.Height(theme.HeightMicro), style.NoShrink(true),
							style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Cursor(style.CursorPointer),
						}
						if !item.Pinned {
							starAttrs = append(starAttrs, style.Opacity(0), style.GroupHover(style.Opacity(1)), style.FocusVisible(style.Opacity(1)))
						}
						starBtn := ui.ButtonBase().Key(starID).Style(starAttrs...).Label(starTip)
						bui.Tooltip(starBtn, starTip)
						starBtn.Children(func() {
							ic := pal.DuoIconColors(pal.TextSecondary)
							if item.Pinned {
								ic = pal.LitDuoIconColors(pal.Accent)
							}
							icons.DrawAnimated(icons.Star, theme.IconInline, ic, item.Pinned)
						})
						starBtn.OnClick(func() {
							nextPin := !item.Pinned
							if isAPI {
								_ = c.SetProviderModelPinned(provID, item.CanonicalID, nextPin)
							} else {
								_ = c.SetBackendModelPinned(kind, item.CanonicalID, nextPin)
							}
							c.requestRedraw()
						})

						nameCol := pal.Text
						if !item.Enabled {
							nameCol = pal.TextSecondary
						}
						nameAttrs := []style.Attr{style.Grow(1), style.MinWidth(0), style.Align(style.Center)}
						if !item.Enabled {
							nameAttrs = append(nameAttrs, style.Opacity(theme.DisabledOpacity))
						}
						nameWrap := ui.Row().Style(nameAttrs...)
						if item.RawValue != "" && item.RawValue != item.Label {
							bui.Tooltip(nameWrap, item.RawValue)
						} else if needsModelLabelTooltip(item.Label) {
							bui.Tooltip(nameWrap, item.Label)
						}
						nameWrap.Children(func() {
							if query != "" {
								marks := fuzzy.HighlightRanges(item.Label, query)
								bui.HighlightedTextMiddle(item.Label, marks, theme.FontBody, theme.WeightRegular, nameCol, pal.SearchHighlight).
									Style(style.Grow(1), style.MinWidth(0))
							} else {
								ui.Text(item.Label).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody),
									style.FontWeight(style.Weight(theme.WeightRegular)), style.TextColor(nameCol),
									style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
							}
						})

						on := item.Enabled
						toggleID := fmt.Sprintf("ai-model-mgr-toggle-%d", idx)
						bui.TogglePill(toggleID, item.Label, &on, false, func(next bool) {
							if isAPI {
								_ = c.SetProviderModelEnabled(provID, item.CanonicalID, next)
							} else {
								_ = c.SetBackendModelEnabled(kind, item.CanonicalID, next)
							}
							c.requestRedraw()
						})
					})
				}
			})
		})
	})
}
