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
		return
	}
	c.modelMgrOpen = true
	c.modelMgrIsAPI = isAPI
	c.modelMgrProvID = provID
	c.modelMgrBackend = kind
	c.modelMgrSearch = ""
	c.modelMgrFilterOn = false
	c.modelMgrScroll.Y = 0
	c.annotMenuOpen = false
	c.mu.Unlock()

	if isAPI {
		c.refreshProviderModelsAsync(provID, false)
	} else {
		c.refreshModelsAsync(kind)
	}
}

func (c *Controller) renderModelManagerTrigger(cUI *ui.Context, pal theme.Palette, isAPI bool, provID string, kind model.BackendKind, btnID string) {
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

	btnH := theme.IconButtonBox
	btnRad := theme.RadiusSM
	if glassShell {
		btnRad = theme.RadiusPill
	}
	btnLabel := theme.Tr("模型", "Models")
	ariaLbl := btnLabel
	if totalCnt > 0 {
		ariaLbl = fmt.Sprintf("%s %d", btnLabel, enabledCnt)
	}
	btn := ui.ButtonBase(cUI.Key(btnID)).Height(btnH).PaddingX(theme.Space8).Gap(theme.Space4).
		Shrink(0).AlignItems(ui.Center).Radius(btnRad).Cursor(ui.CursorPointer).Label(ariaLbl)
	hovered := btn.Hovered()
	pressed := btn.Pressed()
	if glassShell {
		bui.GlassControlSurface(btn, hovered, pressed, active).Radius(theme.RadiusPill)
	} else {
		bg := pal.Paper
		bdr := pal.BtnBorder
		if active {
			bg = pal.SelectionBG
			bdr = pal.Accent
		} else if pressed {
			bg = pal.Selected
		} else if hovered {
			bg = pal.Hover
		}
		bui.AnimateSurfaceColors(btn, bg, bdr, false)
		btn.BorderWidth(1)
	}
	bui.TactileButton(btn, hovered, pressed, false)
	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		c.mu.Lock()
		if c.modelMgrAnchors == nil {
			c.modelMgrAnchors = make(map[string]ui.Rect)
		}
		c.modelMgrAnchors[anchorKey] = r
		c.mu.Unlock()
		bui.RecordBounds(btnID, r)
	})
	btn.Children(func() {
		lblCol := pal.TextSecondary
		lblWeight := theme.WeightRegular
		if active {
			lblCol = pal.Accent
			lblWeight = theme.WeightControl
		} else if hovered || pressed {
			lblCol = pal.Text
		}
		ui.Text(cUI, btnLabel).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
			FontWeight(lblWeight).TextColor(lblCol).SingleLine()
		if totalCnt > 0 {
			ui.Text(cUI, strconv.Itoa(enabledCnt)).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				FontWeight(theme.WeightControl).TextColor(pal.Accent).SingleLine()
		}
	})
	if btn.Clicked() {
		c.openModelManagerPopover(isAPI, provID, kind)
	}
}

func (c *Controller) renderModelManagerPopover(cUI *ui.Context, pal theme.Palette) {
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
	var apiBrandColor ui.Color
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

	winW, winH := cUI.Size()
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

	bui.FloatingMenuPanel(cUI, bui.FloatingMenuPanelOptions{
		ID:            "ai-model-manager-popover",
		Spec:          spec,
		Width:         popW,
		EstHeight:     popH,
		MaxHeightCap:  targetH,
		NoPadding:     true,
		FixedHeight:   true,
		DisableMotion: bui.IsProbeEnabled(),
		OnClose: func() {
			c.mu.Lock()
			c.modelMgrOpen = false
			c.mu.Unlock()
		},
	}, func(panel ui.Element, _ bui.FloatingMenuLayout) {
		panel.Children(func() {
			// 1. Header: provider icon + name + refresh + close.
			ui.Row(cUI).FillWidth().MinWidth(0).Height(headerH).Padding(0, theme.Space8, 0, theme.Space12).
				Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween).
				BorderWidth(0, 0, sepW, 0).BorderColor(sepCol).Children(func() {
				ui.Row(cUI).Grow(1).MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
					ui.Box(cUI).Size(theme.IconRow, theme.IconRow).Shrink(0).Center().Children(func() {
						if isAPI {
							icons.Draw(cUI, apiIcon, theme.IconRow, pal.MonoIconColors(apiBrandColor))
						} else {
							icons.Brand(cUI, kind, theme.IconRow, pal.Text)
						}
					})
					ui.Text(cUI, title).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
						FontWeight(theme.WeightTitle).TextColor(pal.Text).
						Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				})

				ui.Row(cUI).Shrink(0).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
					refTip := theme.Tr("刷新模型", "Refresh models")
					if isLoading {
						refTip = theme.Tr("正在刷新…", "Refreshing…")
					}
					refBtn := bui.IconButton(cUI, icons.Refresh, bui.IconButtonOptions{
						ID:       "ai-model-mgr-refresh",
						Label:    refTip,
						Tooltip:  refTip,
						Variant:  bui.IconPlain,
						Size:     theme.HeightChrome,
						IconSize: theme.IconInline,
						Loading:  isLoading,
					})
					if refBtn.Clicked() && !isLoading {
						if isAPI {
							c.refreshProviderModelsAsync(provID, true)
						} else {
							c.forceRefreshModelsAsync(kind)
						}
					}

					closeBtn := bui.IconButton(cUI, icons.Close, bui.IconButtonOptions{
						ID:       "ai-model-mgr-close",
						Label:    theme.Tr("关闭", "Close"),
						Tooltip:  theme.Tr("关闭", "Close"),
						Variant:  bui.IconPlain,
						Size:     theme.HeightChrome,
						IconSize: theme.IconInline,
					})
					if closeBtn.Clicked() {
						c.mu.Lock()
						c.modelMgrOpen = false
						c.mu.Unlock()
					}
				})
			})

			// 2. Search bar + All/On compact segmented toggle.
			ui.Row(cUI).FillWidth().MinWidth(0).Height(searchH).Padding(0, theme.Space10, 0, theme.Space12).
				Gap(theme.Space8).AlignItems(ui.Center).
				BorderWidth(0, 0, sepW, 0).BorderColor(sepCol).Children(func() {
				ui.Box(cUI).Size(theme.HeightMicro, theme.HeightMicro).Shrink(0).Center().Children(func() {
					icons.Draw(cUI, icons.FindSearch, theme.IconInline, pal.DuoIconColors(pal.Placeholder))
				})
				in := ui.TextInputBase(cUI.Key("ai-model-mgr-search"), &c.modelMgrSearch).
					Grow(1).MinWidth(0).Height(theme.HeightCompact).Padding(0).
					FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.Text).
					CaretColor(pal.Accent).CaretWidth(2).
					Placeholder(theme.Tr("搜索模型", "Search models")).PlaceholderColor(pal.Placeholder).
					Bind(&c.modelMgrSearchHdl)
				bui.InputEditMenu(in)
				bui.Probe(in, "ai-model-mgr-search")
				if in.Changed() {
					c.modelMgrScroll.Y = 0
				}
				in.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						c.mu.Lock()
						c.modelMgrOpen = false
						c.mu.Unlock()
						return true
					}
					return false
				}))

				filterIdx := 0
				if filterOn {
					filterIdx = 1
				}
				if bui.SegmentedControlWithOptions(cUI, "ai-model-mgr-filter", &filterIdx, []bui.SegmentOption{
					{ID: "ai-model-mgr-filter-all", Label: theme.Tr("全部", "All")},
					{ID: "ai-model-mgr-filter-on", Label: theme.Tr("已开", "On")},
				}, bui.SegmentedControlOptions{
					Quiet:         true,
					TrackHeight:   theme.HeightChrome,
					SegmentHeight: theme.HeightMicro,
				}) {
					c.mu.Lock()
					c.modelMgrFilterOn = filterIdx == 1
					c.modelMgrScroll.Y = 0
					c.mu.Unlock()
				}
			})

			// 3. Scrollable model list (hover-reveal star + clean model name + Pluck switch).
			list := bui.Scroll(cUI.Key("ai-model-mgr-list"), &c.modelMgrScroll).
				Grow(1).MinHeight(0).FillWidth().Padding(theme.Space6, theme.Space6, theme.Space8, theme.Space6).Gap(theme.Space2)
			bui.ScrollEdgeFade(list, &c.modelMgrScroll, listH)
			list.Children(func() {
				emptyH := max(listH-theme.Space6-theme.Space8-2, 48)
				if len(items) == 0 && isLoading {
					renderDeckModelSkeleton(cUI, pal, theme.HeightControl, theme.Space8, theme.Space2, 6)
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
					ui.Column(cUI).FillWidth().Height(emptyH).Center().Padding(theme.Space12).Children(func() {
						ui.Text(cUI, msg).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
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
						ui.Box(cUI).FillWidth().Height(1).Shrink(0).Margin(theme.Space4, theme.Space6).Background(pal.Hairline)
					}

					rowKey := fmt.Sprintf("ai-model-mgr-row-%d-%s", idx, item.CanonicalID)
					row := ui.Row(cUI.Key(rowKey)).FillWidth().MinWidth(0).Height(theme.HeightControl).
						PaddingX(theme.Space6).Gap(theme.Space6).AlignItems(ui.Center).Radius(rowRad)
					rowHov := row.Hovered()
					if rowHov {
						row.Background(ais.HoverBG)
					}
					row.Children(func() {
						starID := fmt.Sprintf("ai-model-mgr-star-%d", idx)
						starTip := theme.Tr("置顶常用", "Pin model")
						if item.Pinned {
							starTip = theme.Tr("取消置顶", "Unpin model")
						}
						starBtn := ui.ButtonBase(cUI.Key(starID)).Size(theme.HeightMicro, theme.HeightMicro).
							Shrink(0).Center().Radius(theme.RadiusPill).Cursor(ui.CursorPointer).Label(starTip)
						starHov := starBtn.Hovered()
						starVis := item.Pinned || rowHov || starHov || starBtn.FocusVisible()
						if !starVis {
							starBtn.Opacity(0)
						}
						if starVis {
							bui.Tooltip(cUI, starBtn, starTip)
						}
						bui.Probe(starBtn, starID)
						starBtn.Children(func() {
							ic := pal.DuoIconColors(pal.TextSecondary)
							if item.Pinned {
								ic = pal.LitDuoIconColors(pal.Accent)
							} else if starHov {
								ic = pal.DuoIconColors(pal.Accent)
							}
							icons.DrawAnimated(cUI, icons.Star, theme.IconInline, ic, item.Pinned || starHov || starBtn.Pressed())
						})
						if starBtn.Clicked() {
							nextPin := !item.Pinned
							if isAPI {
								_ = c.SetProviderModelPinned(provID, item.CanonicalID, nextPin)
							} else {
								_ = c.SetBackendModelPinned(kind, item.CanonicalID, nextPin)
							}
						}

						nameCol := pal.Text
						if !item.Enabled {
							nameCol = pal.TextSecondary
						}
						nameWrap := ui.Row(cUI).Grow(1).MinWidth(0).AlignItems(ui.Center)
						if !item.Enabled {
							nameWrap.Opacity(theme.DisabledOpacity)
						}
						if item.RawValue != "" && item.RawValue != item.Label {
							bui.Tooltip(cUI, nameWrap, item.RawValue)
						} else if needsModelLabelTooltip(item.Label) {
							bui.Tooltip(cUI, nameWrap, item.Label)
						}
						nameWrap.Children(func() {
							if query != "" {
								marks := fuzzy.HighlightRanges(item.Label, query)
								bui.HighlightedTextMiddle(cUI, item.Label, marks, theme.FontBody, theme.WeightRegular, nameCol, pal.SearchHighlight).
									Grow(1).MinWidth(0)
							} else {
								ui.Text(cUI, item.Label).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
									FontWeight(theme.WeightRegular).TextColor(nameCol).
									Grow(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
							}
						})

						on := item.Enabled
						toggleID := fmt.Sprintf("ai-model-mgr-toggle-%d", idx)
						if bui.TogglePill(cUI, toggleID, item.Label, &on, false) {
							if isAPI {
								_ = c.SetProviderModelEnabled(provID, item.CanonicalID, on)
							} else {
								_ = c.SetBackendModelEnabled(kind, item.CanonicalID, on)
							}
						}
					})
				}
			})
		})
	})
}
