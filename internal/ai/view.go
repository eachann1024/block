package ai

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RenderPanel renders the complete AI assistant side/fullscreen panel.
func (c *Controller) RenderPanel() {
	cUI := ui.Current()
	c.mu.Lock()
	if !c.providerCfg.Enabled {
		c.mu.Unlock()
		return
	}
	c.services = bui.ServicesFrom(cUI)
	shouldProbe := !c.panelProbedOnce && !c.mockResponder
	if shouldProbe {
		c.panelProbedOnce = true
	}
	c.mu.Unlock()
	if shouldProbe {
		c.probeAllBackendsAsync()
		c.refreshVisibleModelsAsync()
	}

	c.refreshPickerIfNeeded()
	c.flushPendingClipboard(bui.ServicesFrom(cUI))

	// Also covers launch, notebook switches and a panel left open across the limit.
	c.mu.Lock()
	c.rotateIdleConversationLocked()
	c.mu.Unlock()

	pal := theme.Ocean()
	c.mu.RLock()
	fullscreen := c.fullscreen
	panelW := c.panelWidth
	if panelW <= 0 {
		panelW = defaultPanelWidth
	}
	if !fullscreen && c.renderWidth > 0 {
		panelW = c.renderWidth
	}
	provCfg := c.providerCfg
	selectedBackend := c.selectedBackendLocked()
	builtinConfigured := c.isBackendConfiguredLocked(model.BackendBuiltin)
	conv := c.findConvLocked(c.currentID)
	hasMessages := conv != nil && len(conv.Messages) > 0
	streaming := c.isConvStreamingLocked(c.currentID)
	c.mu.RUnlock()

	blocked := !provCfg.Enabled || (selectedBackend == model.BackendBuiltin && !builtinConfigured)
	_, winH := bui.WindowSize(cUI)
	centered := fullscreen && !hasMessages && !streaming && !blocked && winH >= 680
	c.mu.Lock()
	c.emptyCentered = centered
	c.mu.Unlock()

	glassShell := theme.GlassShellEnabled()
	panelAttrs := []style.Attr{style.Height(style.Fill), style.TextColor(pal.Text)}
	if !glassShell {
		panelAttrs = append(panelAttrs, style.Background(pal.Paper))
	}
	if fullscreen {
		panelAttrs = append(panelAttrs, style.Width(style.Fill), style.Grow(1))
	} else {
		panelAttrs = append(panelAttrs, style.Width(panelW), style.NoShrink(true))
	}
	panel := ui.Column().Key("ai-chat-panel").Style(panelAttrs...)
	panel.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if r.W > 0 {
			c.mu.Lock()
			c.panelBox = r
			c.mu.Unlock()
		}
	})
	bui.Probe(panel, "ai-chat-panel")
	chrome := c.ensureStreamChrome()

	c.mu.RLock()
	_, pickerOpen := activePickerToken(c.draftText, c.composerComposing, c.pickerDismissed)
	anyOverlayOpen := c.historyOpen || c.deckOpen || c.lightboxOpen
	c.mu.RUnlock()
	if !anyOverlayOpen && pickerOpen {
		panel.OnShortcut(0, ui.KeyEscape, func() {
			c.mu.Lock()
			c.pickerDismissed = true
			c.mu.Unlock()
			c.requestRedraw()
		})
	}

	floatingComposer := glassShell && !theme.GlassUsesOpaqueSurface(cUI.Preferences()) && !centered
	panel.Children(func() {
		c.renderPanelHeader(pal, fullscreen, blocked, panelW)

		if blocked {
			c.renderBlockedCover(pal, fullscreen, provCfg.Enabled)
			return
		}

		c.renderMessageStream(pal, fullscreen, chrome)
		if glassShell && !theme.GlassUsesOpaqueSurface(cUI.Preferences()) && ensureScrollState(&c.messagesScroll).Y() > theme.Space2 {
			bui.GlassTopScrollEdge("ai-header-scroll-edge", pal.Glass(false).SlabBG)
		}
		if floatingComposer {
			dock := ui.Column().Key("ai-composer-dock").Style(style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Right(0), style.ZIndex(5)).PassThrough(true)
			dock.Children(func() {
				ui.Column().Key("ai-picker-slot").Style(style.Width(style.Fill)).PassThrough(true).Children(func() {
					c.renderPicker(pal, fullscreen, false)
				})
				dockBase := ui.Column().Key("ai-composer-dock-base").Style(style.Width(style.Fill)).PassThrough(true)
				dockBase.DrawOver(func(_ *ui.Painter, r ui.Rect) {
					if r.H > 0 {
						c.mu.Lock()
						changed := math.Abs(float64(r.H-c.composerDockH)) > 0.5
						c.composerDockH = r.H
						c.mu.Unlock()
						if changed {
							c.requestRedraw()
						}
					}
				})
				dockBase.Children(func() {
					ui.Column().Key("ai-composer-banners-slot").Style(style.Width(style.Fill)).PassThrough(true).Children(func() {
						c.renderTurnError(pal, fullscreen)
						c.renderDeferredDraftBanner(pal, fullscreen)
					})
					c.renderComposerArea(pal, fullscreen, panelW, centered)
				})
			})
		} else {
			c.mu.Lock()
			c.composerDockH = 0
			c.mu.Unlock()
			ui.Column().Key("ai-composer-pre-slot").Style(style.Width(style.Fill)).PassThrough(true).Children(func() {
				c.renderTurnError(pal, fullscreen)
				c.renderDeferredDraftBanner(pal, fullscreen)
				if !centered {
					c.renderPicker(pal, fullscreen, false)
				}
			})
			c.renderComposerArea(pal, fullscreen, panelW, centered)
		}
		tailAttrs := []style.Attr{style.Width(style.Fill), style.MinHeight(0)}
		if centered {
			tailAttrs = append(tailAttrs, style.Grow(1))
		} else {
			tailAttrs = append(tailAttrs, style.Height(0))
		}
		tail := ui.Column().Key("ai-composer-tail").Style(tailAttrs...)
		tail.Children(func() {
			if centered {
				c.renderPicker(pal, fullscreen, true)
			}
		})
	})

	c.renderAttachmentLightbox()
}

func (c *Controller) renderPanelHeader(pal theme.Palette, fullscreen bool, blocked bool, panelW float32) {
	cUI := ui.Current()
	c.mu.RLock()
	pluginMode := c.isCurrentPluginModeLocked()
	title := theme.Tr("新会话", "New Chat")
	if conv := c.findConvLocked(c.currentID); conv != nil {
		title = displayConversationTitle(*conv)
	} else if pluginMode {
		title = theme.Tr("创建插件", "Create Plugin")
	}
	histOpen := c.historyOpen
	c.mu.RUnlock()

	glassShell := theme.GlassShellEnabled()
	leftPad := theme.AIChatPadX
	rightPad := theme.Space12
	hdrHeight := theme.TitleBarHeight
	if glassShell {
		hdrHeight = theme.GlassTitlebarHeight
		rightPad = theme.GlassShellPad
	}
	if fullscreen {
		tb := bui.TitleBar()
		if theme.IsMacOS() {
			leftPad = max(theme.TrafficLeadingMacOS, tb.Left+theme.Space12)
			if !glassShell {
				rightPad = theme.TitleBarActionTrailing()
			}
		} else if tb.Right > 0 {
			rightPad = tb.Right + theme.Space8
		}
	}

	hdrAttrs := []style.Attr{style.Width(style.Fill), style.Height(hdrHeight), style.NoShrink(true), style.Padding(0, rightPad, 0, leftPad), style.Gap(theme.Space4), style.Align(style.Center)}
	if !glassShell {
		hdrAttrs = append(hdrAttrs, style.Background(pal.Paper))
	} else if !blocked && !theme.GlassUsesOpaqueSurface(cUI.Preferences()) {
		hdrAttrs = append(hdrAttrs, style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.ZIndex(5))
	}
	header := ui.Row().Key("ai-header").Style(hdrAttrs...)
	header.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if r.W > 0 {
			c.mu.Lock()
			changed := math.Abs(float64(r.X-c.headerBox.X)) > 0.5 || math.Abs(float64(r.W-c.headerBox.W)) > 0.5
			c.headerBox = r
			c.mu.Unlock()
			if changed && !fullscreen && bui.WindowControlsDrawn() {
				c.requestRedraw()
			}
		}
	})
	if !fullscreen && bui.WindowControlsDrawn() {
		// Docked against the window's right edge, the header runs under the
		// drawn window controls: keep its buttons clear of them.
		if vpW, _ := bui.WindowSize(cUI); vpW > 0 {
			c.mu.RLock()
			r := c.headerBox
			c.mu.RUnlock()
			if r.W > 0 {
				if edge := vpW - (r.X + r.W); edge <= theme.GlassShellPad+1 {
					header.Style(style.Padding(0, max(rightPad, bui.TitleBar().Right-edge+theme.Space8), 0, leftPad))
				}
			}
		}
	}
	if glassShell && !blocked && !theme.GlassUsesOpaqueSurface(cUI.Preferences()) && !fullscreen {
		header.PassThrough(true)
	}
	if fullscreen {
		header.DragWindow()
	}

	var histAnchor ui.Element
	renderHeaderButtons := func() {
		btnSize := float32(0)
		btnRad := float32(0)
		if glassShell {
			btnSize = theme.GlassCapsuleBtnSize
			btnRad = theme.RadiusPill
		}
		if !blocked {
			bui.IconButton(icons.AiPlus, bui.IconButtonOptions{
				ID:      "ai-new-chat",
				Label:   theme.Tr("新建会话", "New chat"),
				Tooltip: theme.Tr("新建会话", "New chat"),
				Size:    btnSize,
				Radius:  btnRad,
			}).OnClick(func() {
				c.NewConversation()
			})
		}

		if !blocked {
			histBtn := bui.IconButton(icons.History, bui.IconButtonOptions{
				ID:      "ai-history-toggle",
				Label:   theme.Tr("历史会话", "Chat history"),
				Tooltip: theme.Tr("历史会话", "Chat history"),
				Active:  histOpen,
				Size:    btnSize,
				Radius:  btnRad,
			})
			histAnchor = histBtn
			histBtn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				if r.W > 0 {
					c.mu.Lock()
					c.histTriggerBox = r
					c.mu.Unlock()
				}
			})
			histBtn.OnClick(func() {
				b := histBtn.Bounds()
				c.mu.Lock()
				if b.W > 0 {
					c.histTriggerBox = b
				}
				c.historyOpen = !c.historyOpen
				if c.historyOpen {
					c.deckOpen = false
					c.pickerDismissed = true
				}
				c.mu.Unlock()
				c.requestRedraw()
			})
		}

		fsIcon := icons.WindowMax
		fsTip := theme.Tr("全屏", "Full screen")
		if fullscreen {
			fsIcon = icons.WindowRestore
			fsTip = theme.Tr("切回侧栏", "Switch to sidebar")
		}
		bui.IconButton(fsIcon, bui.IconButtonOptions{
			ID:      "ai-fullscreen-toggle",
			Label:   fsTip,
			Tooltip: fsTip,
			Active:  fullscreen,
			Size:    btnSize,
			Radius:  btnRad,
		}).OnClick(func() {
			c.ToggleFullscreen()
		})
	}
	header.Children(func() {
		titleSize, titleLine, titleWeight, titleColor := theme.FontSmall, theme.LineSmall/theme.FontSmall, theme.WeightControl, pal.TextSecondary
		if glassShell {
			titleSize, titleLine, titleWeight, titleColor = theme.FontBody, theme.LineBody/theme.FontBody, theme.WeightTitle, pal.Text
		}
		if fullscreen {
			titleSize, titleLine = theme.FontTitle, theme.LineTitle/theme.FontTitle
		}
		if pluginMode {
			icons.Draw(icons.Sparkles, theme.IconAction, pal.DuoIconColors(pal.Accent)).Style(style.NoShrink(true))
		}
		titleAttrs := []style.Attr{
			style.FontSize(titleSize), style.LineHeight(titleLine), style.FontWeight(style.Weight(titleWeight)),
			style.TextColor(titleColor), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"),
		}
		if !glassShell {
			titleAttrs = append(titleAttrs, style.MaxWidth(theme.TitleBarTitleMaxWidth))
		}
		ui.Text(title).Style(titleAttrs...)
		ui.Spacer()

		if glassShell {
			capRow := bui.GlassCapsuleSurface(
				ui.Row().Key("ai-header-capsule").Style(style.NoShrink(true), style.Padding(0, theme.Space4, 0, theme.Space4), style.Gap(theme.Space2), style.Align(style.Center)),
			)
			capRow.Children(renderHeaderButtons)
		} else {
			renderHeaderButtons()
		}
	})

	if !blocked && histAnchor.Valid() {
		c.renderHistoryPopover(pal, histAnchor, fullscreen, panelW)
	}
}

func (c *Controller) renderHistoryPopover(pal theme.Palette, anchor ui.Element, fullscreen bool, panelW float32) {
	cUI := ui.Current()
	c.mu.RLock()
	open := c.historyOpen
	trigger := c.histTriggerBox
	panelBox := c.panelBox
	convs := make([]model.Conversation, 0, len(c.convs))
	for _, conv := range c.convs {
		if len(conv.Messages) > 0 && c.convMatchesActiveNotebookLocked(conv) {
			convs = append(convs, conv)
		}
	}
	curID := c.currentID
	c.mu.RUnlock()

	if !open {
		return
	}

	winW, winH := bui.WindowSize(cUI)
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}
	if panelBox.W <= 0 {
		px := max(winW-panelW, 0)
		if fullscreen {
			px = 0
			panelW = winW
		}
		panelBox = ui.Rect{X: px, Y: 0, W: panelW, H: winH}
	}
	glassShell := theme.GlassShellEnabled()
	headerH, inset, buttonSize := theme.TitleBarHeight, theme.Space8, theme.ChromeBoxSize
	if glassShell {
		headerH, inset, buttonSize = theme.GlassTitlebarHeight, theme.GlassShellPad, theme.GlassCapsuleBtnSize
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{
			X: max(panelBox.X+panelBox.W-42, inset),
			Y: panelBox.Y + (headerH-buttonSize)/2,
			W: buttonSize,
			H: buttonSize,
		}
	}

	menuRoom := panelW
	if fullscreen {
		menuRoom = winW
	}
	menuW := min(max(menuRoom-32, 220), 320)
	menuW = min(menuW, max(winW-16, 1))
	capH := float32(304)
	if fullscreen {
		capH = 420
	}
	historyMaxH := min(max(winH-140, 160), capH)
	spec := bui.PlaceBelow(trigger).WithAlignX(bui.AlignX{Kind: bui.AlignRight}).WithGap(theme.Space6).WithMargin(inset)
	rowH, menuPad := theme.HeightControl, theme.MenuPadding
	estH := float32(44)
	if len(convs) > 0 {
		estH = float32(len(convs))*rowH + float32(max(len(convs)-1, 0))*theme.Space2 + menuPad*2 + 2
	}

	renderHistoryBody := func(panel ui.Element, innerH float32) {
		panel.Style(style.Padding(menuPad), style.Gap(theme.Space2))
		histCursor := &c.historyCursor
		bui.ObserveMenuPointer(panel, histCursor)
		if len(convs) > 0 {
			if *histCursor >= len(convs) {
				*histCursor = len(convs) - 1
			}
			moveNext := func() {
				*histCursor = (*histCursor + 1 + len(convs)) % len(convs)
				c.requestRedraw()
			}
			movePrev := func() {
				if *histCursor < 0 {
					*histCursor = len(convs) - 1
				} else {
					*histCursor = (*histCursor - 1 + len(convs)) % len(convs)
				}
				c.requestRedraw()
			}
			panel.OverlayShortcut(0, ui.KeyDown, moveNext)
			panel.OverlayShortcut(0, ui.KeyRight, moveNext)
			panel.OverlayShortcut(0, ui.KeyUp, movePrev)
			panel.OverlayShortcut(0, ui.KeyLeft, movePrev)
			panel.OverlayShortcut(0, ui.KeyEnter, func() {
				if *histCursor >= 0 && *histCursor < len(convs) {
					c.SelectConversation(convs[*histCursor].ID)
				}
			})
		}

		panel.Children(func() {
			if len(convs) == 0 {
				ui.Text(theme.Tr("暂无历史会话", "No chat history")).
					Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.Padding(theme.Space12))
				return
			}

			histScroll := ensureScrollState(&c.historyScroll)
			bui.Scroll(histScroll).Key("ai-history-scroll").
				Style(style.Width(style.Fill), style.MaxHeight(max(innerH, 48))).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
					for idx, conv := range convs {
						convID := conv.ID
						active := convID == curID
						highlighted := idx == *histCursor
						rowID := fmt.Sprintf("conv-%d", convID)
						rowRadius := theme.RadiusMD
						if theme.GlassShellEnabled() {
							rowRadius = theme.RadiusListG
						}
						ais := pal.AISurface()
						rowAttrs := []style.Attr{
							style.Width(style.Fill), style.Height(rowH), style.Padding(0, 8, 0, 8),
							style.Gap(8), style.Align(style.Center), style.Radius(rowRadius),
							probeSafeTransition(bui.CascadeItemTransition(idx, false)),
						}
						if !active && !highlighted {
							rowAttrs = append(rowAttrs, style.Hover(style.Background(ais.HoverBG)))
						}
						row := ui.Row().Key(rowID).Style(rowAttrs...)
						bui.RevealOnHighlight(row, highlighted)
						if theme.GlassShellEnabled() && active {
							bui.GlassListSelectedSurface(row)
						} else {
							bg := style.Transparent
							if active {
								bg = ais.SelectedBG
							} else if highlighted {
								bg = ais.HoverBG
							}
							bui.AnimateSurfaceColors(row, bg, style.Transparent, false)
						}
						bui.TactileCard(row, highlighted, false, false, false)
						bui.Probe(row, rowID)
						row.Children(func() {
							convTitle := displayConversationTitle(conv)
							selBtn := ui.ButtonBase().Key("sel-"+rowID).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Gap(theme.Space6), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).Label(convTitle)
							selBtn.Children(func() {
								if conv.Mode == model.ConvModePlugin {
									icons.Draw(icons.Sparkles, theme.IconMicro, pal.DuoIconColors(pal.Accent)).Style(style.NoShrink(true))
								}
								ui.Text(convTitle).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
							})
							selBtn.OnClick(func() {
								c.SelectConversation(convID)
							})

							ui.Text(backendLabel(conv.Backend)).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))

							delID := fmt.Sprintf("conv-del-%d", convID)
							bui.IconButton(icons.Trash, bui.IconButtonOptions{
								ID:       delID,
								Label:    theme.Tr("删除会话 ", "Delete ") + convTitle,
								Size:     22,
								IconSize: 14,
								Danger:   true,
							}).OnClick(func() {
								c.deleteConversation(convID)
							})
						})
					}
				})
			})
		})
	}

	if !fullscreen {
		bui.FloatingMenuPanel(bui.FloatingMenuPanelOptions{
			ID:            "ai-history-list",
			Spec:          spec,
			Width:         menuW,
			EstHeight:     estH,
			MaxHeightCap:  historyMaxH,
			NoPadding:     true,
			DisableMotion: bui.IsProbeEnabled(),
			OnClose: func() {
				c.mu.Lock()
				c.historyOpen = false
				c.mu.Unlock()
				c.requestRedraw()
			},
		}, func(panel ui.Element, layout bui.FloatingMenuLayout) {
			renderHistoryBody(panel, layout.InnerMaxHeight)
		})
		return
	}

	// Full-screen mode docks history as a full-height right drawer instead of a small popover.
	scrimBox := ui.Rect{X: panelBox.X, Y: panelBox.Y + headerH, W: panelBox.W, H: max(panelBox.H-headerH, 0)}
	menuW = min(theme.AIHistoryDrawerWidth, max(panelBox.W-2*inset, 1))
	x := panelBox.X + panelBox.W - menuW - inset
	y := scrimBox.Y
	maxH := max(scrimBox.H-inset, 48)
	rowH = theme.AIHistoryDrawerRowHeight
	if glassShell {
		menuPad = theme.GlassShellPad
	}

	closeHistory := func() {
		c.mu.Lock()
		c.historyOpen = false
		c.mu.Unlock()
		c.requestRedraw()
	}

	ui.Overlay(func() {
		scrim := ui.Box().Key("ai-history-scrim").Style(
			style.Position(style.Absolute), style.Left(scrimBox.X), style.Top(scrimBox.Y),
			style.Width(scrimBox.W), style.Height(scrimBox.H), style.Background(pal.Scrim()),
			style.Enter(style.Opacity(0.01)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: time.Duration(theme.MotionMs) * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}),
		)
		scrim.OnClick(closeHistory)

		panel := ui.Column().Key("ai-history-popover").Style(
			style.Position(style.Absolute), style.Left(x), style.Top(y),
			style.Width(menuW), style.MaxHeight(maxH), style.Height(maxH),
			style.Origin(1, 0.5),
			probeSafeTransition(bui.PopoverSpringTransitionDir(6, 0)),
		)
		panel = bui.FloatingSurface(panel, bui.FloatingDrawer)
		bui.Probe(panel, "ai-history-list")

		innerH := bui.MenuInnerMaxHeight(maxH)
		if glassShell {
			innerH -= 2 * (menuPad - theme.MenuPadding)
		}
		renderHistoryBody(panel, innerH)

		panel.OverlayShortcut(0, ui.KeyEscape, closeHistory)
		var anchorPressed bool
		anchor.OnPressInside(func() { anchorPressed = true })
		panel.OnPressOutside(func() {
			if !anchorPressed {
				closeHistory()
			}
		})
	})
}

func (c *Controller) deleteConversation(id uint64) {
	c.mu.Lock()
	c.finishConvTurnLocked(id)
	delete(c.runs, id)
	if c.currentID == id {
		c.clearStreamRedrawLocked()
		c.clearActivePlanLocked()
		c.currentID = 0
		c.draftPluginMode = false
		c.draftText = ""
		c.draftRefs = nil
		c.draftSkills = nil
		c.draftAttachments = nil
		c.retryDraft = nil
		c.composerEpoch++
	}
	delete(c.tabDrafts, id)
	before := len(c.deferredDrafts)
	c.deferredDrafts = slices.DeleteFunc(c.deferredDrafts, func(d model.SentDraft) bool {
		return d.Conversation == id
	})
	if len(c.deferredDrafts) != before {
		c.persistFailedDraftsLocked()
	}
	filtered := c.convs[:0]
	for _, conv := range c.convs {
		if conv.ID != id {
			filtered = append(filtered, conv)
		}
	}
	c.convs = filtered
	c.persistChatsLocked()
	c.persistActiveDraftLocked()
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) renderBlockedCover(pal theme.Palette, fullscreen bool, enabled bool) {
	title := theme.Tr("先完成 AI Agent 配置", "Configure AI Agent")
	cta := theme.Tr("前往设置", "Open AI Agent Settings")
	mascot := icons.MascotAIGreeting
	if !enabled {
		title = theme.Tr("先启用 AI Agent", "Enable AI Agent")
		mascot = icons.MascotAIDisabled
	}
	width := theme.EmptyActionWidth
	if fullscreen {
		width = theme.EmptyStateWidth
	}
	bui.EmptyStage(style.Transparent, width, func() {
		icons.Mascot(mascot, theme.EmptyMascotCompactSize)
		bui.EmptyHeading(title).Style(style.Margin(theme.Space16, 0, 0, 0))
		ui.Box().Style(style.Margin(theme.Space16, 0, 0, 0)).Children(func() {
			lead := icons.ArrowRight
			bui.ActionButton("ai-cover-settings", cta, &lead, bui.ButtonPrimary, false).OnClick(func() {
				if c.host != nil {
					c.host.OpenSettings("ai")
				}
			})
		})
	})
}

func (c *Controller) renderEmptySuggestions(pal theme.Palette, fullscreen bool, minH float32) {
	c.mu.RLock()
	centered := c.emptyCentered
	c.mu.RUnlock()

	if centered {
		colAttrs := []style.Attr{style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Padding(theme.Space16, theme.Space16, theme.Space24, theme.Space16)}
		if minH > 0 {
			colAttrs = append(colAttrs, style.MinHeight(minH))
		}
		col := ui.Column().Key("ai-empty-state").Style(colAttrs...)
		col.Children(func() {
			ui.Text(theme.Tr("我们来做些什么？", "What shall we work on?")).
				Style(style.FontSize(theme.FontPage), style.FixedLineHeight(theme.LinePage), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.TextAlign(style.Center))
		})
		return
	}

	colAttrs := []style.Attr{style.Width(style.Fill), style.Padding(theme.Space24, theme.Space16), style.Align(style.Center), style.Justify(style.Center)}
	if minH > 0 {
		colAttrs = append(colAttrs, style.MinHeight(minH))
	}
	col := ui.Column().Key("ai-empty-state").Style(colAttrs...)
	titleFont, titleLine := theme.FontTitle, theme.LineTitle
	if fullscreen {
		titleFont, titleLine = theme.FontSettingsTitle, theme.LineSettingsTitle
	}
	col.Children(func() {
		ui.Text(theme.Tr("我们来做些什么？", "What shall we work on?")).
			Style(style.FontSize(titleFont), style.FixedLineHeight(titleLine), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.TextAlign(style.Center))
	})
}

func distinctModelGroups(opts []ModelOption) int {
	seen := make(map[string]struct{}, 4)
	for _, m := range opts {
		if g := strings.TrimSpace(m.Group); g != "" {
			seen[g] = struct{}{}
		}
	}
	return len(seen)
}

// Model group headers: groups after the first get a hairline divider and
// extra air above, and the label is an accent-tinted, bolder caption so
// provider sections read apart at a glance (glass and paper shells alike).
const (
	modelGroupGapAbove = theme.Space8
	modelGroupPadAbove = theme.Space8
)

func modelGroupHeaderHeight(first bool) float32 {
	h := theme.LineMeta + theme.Space4
	if first {
		return h + theme.Space2
	}
	return h + modelGroupGapAbove + 1 + modelGroupPadAbove
}

func renderModelGroupHeader(pal theme.Palette, key, label string, first bool, padX float32) {
	ui.Column().Key(key).Style(style.Width(style.Fill), style.MinWidth(0)).Children(func() {
		if !first {
			line := pal.Hairline
			if theme.GlassShellEnabled() {
				line = pal.Glass(false).SettingsRowDivider
			}
			ui.Box().Style(style.Width(style.Fill), style.Height(modelGroupGapAbove))
			// TODO(mygo 1.0): .Background(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(0, padX), style.Background(line))
		}
		top := theme.Space2
		if !first {
			top = modelGroupPadAbove
		}
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(top, padX, theme.Space4, padX), style.Gap(theme.Space6), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(pal.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(5), style.Height(5), style.Radius(theme.RadiusPill), style.Background(pal.Accent), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(pal.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Accent), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		})
	})
}

func estimateModelListHeight(opts []ModelOption, rowH, gap, padY float32, showGroups bool) float32 {
	h := padY * 2
	if len(opts) == 0 {
		return h
	}
	items := 0
	lastGroup := ""
	for i, m := range opts {
		if showGroups {
			if grp := strings.TrimSpace(m.Group); grp != "" && grp != lastGroup {
				lastGroup = grp
				h += modelGroupHeaderHeight(i == 0)
				items++
			}
		}
		h += rowH
		items++
	}
	if items > 1 {
		h += float32(items-1) * gap
	}
	return h
}

func isModelOptionSelected(activeKind model.BackendKind, curModel, curProvider, normPrimary, optValue string, allOptions ...ModelOption) bool {
	if curModel == optValue {
		return true
	}
	if activeKind != model.BackendBuiltin {
		return false
	}
	curProv, curPure := splitProviderModelRef(strings.TrimSpace(curModel))
	optProv, optPure := splitProviderModelRef(optValue)
	if curPure == "" || curPure != optPure {
		return false
	}
	effCurProv := curProv
	if effCurProv == "" {
		effCurProv = strings.TrimSpace(curProvider)
	}
	if effCurProv == "" {
		effCurProv = normPrimary
	}
	effOptProv := optProv
	if effOptProv == "" {
		effOptProv = normPrimary
	}
	if effCurProv == effOptProv {
		return true
	}
	// Fallback: when stored curModel has no provider:: prefix and effCurProv+curPure
	// does not match any option in allOptions, match by exact pure model name.
	if curProv == "" && len(allOptions) > 0 {
		for _, o := range allOptions {
			if o.Value == curModel {
				return false
			}
			op, om := splitProviderModelRef(o.Value)
			if op == "" {
				op = normPrimary
			}
			if om == curPure && op == effCurProv {
				return false
			}
		}
		return true
	}
	return false
}

func needsModelLabelTooltip(label string) bool {
	return len([]rune(label)) > 28
}

func (c *Controller) renderDeckPopover(pal theme.Palette, anchor ui.Element, fullscreen bool, panelW float32) {
	cUI := ui.Current()
	c.mu.RLock()
	open := c.deckOpen
	trigger := c.deckTriggerBox
	panelBox := c.panelBox
	visible := c.configuredBackendsLocked()
	selected := c.selectedBackendLocked()
	if len(visible) > 0 && !slices.Contains(visible, selected) {
		selected = visible[0]
	}
	search := c.deckSearch
	models := append([]ModelOption(nil), c.backendModels[selected]...)
	mStatus := c.modelStatus[selected]
	curModel := c.effectiveBackendModelLocked(selected)
	curThinking := c.backendThinkingLocked(selected)
	curProvider := strings.TrimSpace(c.providerCfg.Provider)
	normPrimary := normalizeProviderConfig(c.providerCfg).Provider
	c.mu.RUnlock()

	if !open {
		return
	}

	winW, winH := bui.WindowSize(cUI)
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}
	if panelBox.W <= 0 {
		px := max(winW-panelW, 0)
		if fullscreen {
			px = 0
			panelW = winW
		}
		panelBox = ui.Rect{X: px, Y: 0, W: panelW, H: winH}
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{X: max(panelBox.X+16, 16), Y: max(winH-54, 80), W: 140, H: 30}
	}

	glassShell := theme.GlassShellEnabled()
	g := pal.Glass(false)
	sepW := float32(1)
	sepCol := pal.Hairline
	if glassShell {
		sepW = theme.GlassBorderWidth
		sepCol = g.SettingsRowDivider
	}
	isMultiBackend := len(visible) > 1
	wide := fullscreen || panelW >= 500
	var targetW float32
	switch {
	case isMultiBackend && fullscreen:
		targetW = 420
	case isMultiBackend:
		targetW = min(max(panelW-24, 348), 388)
	case fullscreen:
		targetW = 360
	default:
		targetW = min(max(panelW-24, 296), 340)
	}
	popW := min(targetW, max(winW-16, 260))
	showLeftRail := isMultiBackend && popW >= 340

	spec := bui.PlaceAbove(trigger).WithAlignX(bui.AlignX{Kind: bui.AlignPinLeft}).WithGap(6).WithMargin(8)
	maxH := bui.MaxHeightForSpec(spec, winW, winH, max(winH-16, bui.MinScrollHeight))

	headerH := float32(38)
	if showLeftRail {
		headerH = 40
	}
	tabSz, tabIco := theme.HeightChrome, float32(15)
	rowH := theme.HeightControl
	rowPX := theme.Space10
	listGap := theme.Space2
	listPadY := theme.Space6
	maxRows := 7
	if wide {
		tabSz, tabIco = theme.HeightCompact, theme.IconAction
		maxRows = 8
	}
	if fullscreen {
		maxRows = 9
	}
	footerH := theme.HeightCompact + theme.Space6*2 + sepW

	deckCache := &c.deckFilterCache
	filterDeckModels := func(rawQ string) []ModelOption {
		q := strings.TrimSpace(rawQ)
		if q == "" {
			return models
		}
		mh := hashModelOptions64(models)
		if deckCache.valid && deckCache.query == q && deckCache.count == len(models) && deckCache.hash == mh {
			return deckCache.filtered
		}
		type scoredModel struct {
			opt   ModelOption
			score int
		}
		var scored []scoredModel
		for _, m := range models {
			if sc, ok := fuzzy.Score(q, []string{m.Label, m.Value}, []string{m.Group}, true); ok {
				scored = append(scored, scoredModel{opt: m, score: sc})
			}
		}
		sort.SliceStable(scored, func(i, j int) bool {
			return scored[i].score > scored[j].score
		})
		out := make([]ModelOption, len(scored))
		for i, s := range scored {
			out[i] = s.opt
		}
		*deckCache = deckModelFilterCache{
			valid: true, query: q, count: len(models), hash: mh, filtered: out,
		}
		return out
	}
	lowQ := strings.TrimSpace(search)
	filtered := filterDeckModels(lowQ)

	// Keep a consistent default minimum height across backends so switching
	// providers or filtering never shifts the popover under the cursor.
	listMaxH := theme.Space6 + theme.Space8 + float32(maxRows)*rowH + float32(maxRows-1)*listGap
	overhead := headerH + footerH + sepW + 2
	effectiveListH := min(listMaxH, max(maxH-overhead, 64))
	popH := min(effectiveListH+overhead, maxH)

	showTopBackendTabs := isMultiBackend && !showLeftRail
	allContentH := estimateModelListHeight(models, rowH, listGap, listPadY, distinctModelGroups(models) >= 2)
	showSearch := allContentH > effectiveListH || lowQ != "" || isElementFocused(c.deckSearchHandle)

	ais := pal.AISurface()
	deckScroll := ensureScrollState(&c.deckScroll)
	renderBackendTab := func(k model.BackendKind, sz, ico float32) {
		cardID := "ai-backend-" + backendProbeSuffix(k)
		active := k == selected
		btnRad := theme.RadiusMD
		if glassShell {
			btnRad = theme.RadiusListG
		}
		btnAttrs := []style.Attr{
			style.Width(sz), style.Height(sz), style.NoShrink(true),
			style.Align(style.Center), style.Justify(style.Center),
			style.Radius(btnRad), style.Cursor(style.CursorPointer),
		}
		if !active {
			btnAttrs = append(btnAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
		}
		btn := ui.ButtonBase().Key(cardID).Style(btnAttrs...).Label(backendLabel(k))
		bui.Tooltip(btn, backendLabel(k))
		if glassShell && active {
			bui.GlassListSelectedSurface(btn)
		} else {
			bg := style.Transparent
			if active {
				bg = ais.SelectedBG
			}
			bui.AnimateSurfaceColors(btn, bg, style.Transparent, false)
		}
		bui.TactileButton(btn, false, false, false)
		bui.Probe(btn, cardID)
		btn.Children(func() {
			icCol := pal.TextSecondary
			if active {
				icCol = pal.Text
			}
			icons.Brand(k, ico, icCol)
		})
		btn.OnClick(func() {
			c.mu.Lock()
			if c.isConvStreamingLocked(c.currentID) {
				c.setTurnErrorLocked(c.currentID, theme.Tr("请等待当前回复结束后再切换 Agent", "Wait for the current response before changing agent"), false)
				c.mu.Unlock()
				c.requestRedraw()
			} else {
				changed := c.selectedBackendLocked() != k
				c.selectBackendLocked(k)
				if changed {
					c.deckSearch = ""
					deckScroll.ScrollTo(0, 0)
				}
				shouldRefresh := !c.mockResponder
				c.mu.Unlock()
				if shouldRefresh {
					c.refreshModelsAsync(k)
				}
				if changed {
					c.requestRedraw()
				}
			}
		})
	}

	bui.FloatingMenuPanel(bui.FloatingMenuPanelOptions{
		ID:            "ai-deck",
		Spec:          spec,
		Width:         popW,
		EstHeight:     popH,
		MaxHeightCap:  max(winH-16, bui.MinScrollHeight),
		NoPadding:     true,
		FixedHeight:   true,
		DisableMotion: bui.IsProbeEnabled(),
		OnClose: func() {
			c.mu.Lock()
			c.deckOpen = false
			c.mu.Unlock()
			c.requestRedraw()
		},
	}, func(panel ui.Element, _ bui.FloatingMenuLayout) {
		panel.Children(func() {
			ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
				// 1. Left full-height rail (only when multiple configured backends exist).
				if showLeftRail {
					railAttrs := []style.Attr{style.Width(44), style.NoShrink(true), style.Padding(theme.Space4, theme.Space6, theme.Space6, theme.Space6), style.Gap(theme.Space4), style.Align(style.Center), style.BorderColor(sepCol), style.BorderWidth(0, sepW, 0, 0)}
					if !glassShell {
						railAttrs = append(railAttrs, style.Background(ais.RailBG))
					}
					rail := ui.Column().Style(railAttrs...)
					rail.Children(func() {
						for _, kind := range visible {
							renderBackendTab(kind, theme.HeightControl, theme.IconAction)
						}
					})
				}

				centerCol := ui.Column().Style(style.Grow(1), style.MinWidth(0))
				deckCursor := &c.deckCursor
				bui.ObserveMenuPointer(centerCol, deckCursor)
				if *deckCursor >= len(filtered) {
					*deckCursor = len(filtered) - 1
				}
				centerCol.Children(func() {
					// 2. Header: optional search input + narrow multi-backend tabs + refresh/settings.
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(headerH), style.Padding(0, theme.Space6, 0, theme.Space10), style.Gap(theme.Space6), style.Align(style.Center), style.BorderColor(sepCol), style.BorderWidth(0, 0, sepW, 0)).Children(func() {
						if showSearch {
							icons.Draw(icons.FindSearch, theme.IconInline, pal.DuoIconColors(pal.Placeholder))
							c.mu.Lock()
							if c.deckSearchSig == nil || c.deckSearchSig.Peek() != search {
								c.deckSearchSig = ui.NewSignal(search)
							}
							searchSig := c.deckSearchSig
							c.mu.Unlock()
							sInput := ui.TextInputBase(searchSig)
							sInput.Placeholder(theme.Tr("搜索模型…", "Search models…"))
							sInput.Key("ai-deck-search").
								Style(style.Grow(1), style.MinWidth(0), style.Height(24), style.Padding(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.CaretWidth(2), style.PlaceholderColor(pal.Placeholder)).
								Ref(&c.deckSearchHandle).AutoFocus()
							bui.InputEditMenu(sInput.Element)
							bui.Probe(sInput.Element, "ai-deck-search")
							sInput.OnChange(func() {
								q := searchSig.Peek()
								*deckCursor = 0
								deckScroll.ScrollTo(0, 0)
								c.mu.Lock()
								c.deckSearch = q
								c.mu.Unlock()
								c.requestRedraw()
							})
							sInput.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
								switch k.Key {
								case ui.KeyEscape:
									c.mu.Lock()
									c.deckOpen = false
									c.mu.Unlock()
									c.requestRedraw()
									return true
								case ui.KeyDown:
									if len(filtered) > 0 {
										*deckCursor = (*deckCursor + 1 + len(filtered)) % len(filtered)
										c.requestRedraw()
									}
									return true
								case ui.KeyUp:
									if len(filtered) > 0 {
										if *deckCursor <= 0 {
											*deckCursor = len(filtered) - 1
										} else {
											*deckCursor--
										}
										c.requestRedraw()
									}
									return true
								case ui.KeyEnter:
									if *deckCursor >= 0 && *deckCursor < len(filtered) {
										pickVal := filtered[*deckCursor].Value
										c.mu.Lock()
										if c.isConvStreamingLocked(c.currentID) {
											c.setTurnErrorLocked(c.currentID, theme.Tr("请等待当前回复结束后再切换模型", "Wait for the current response before changing model"), false)
										} else {
											_ = c.setBackendModelLocked(selected, pickVal)
											c.deckOpen = false
										}
										c.mu.Unlock()
										c.requestRedraw()
										return true
									}
								}
								return false
							}))
						} else {
							hdrTitle := backendLabel(selected)
							if len(visible) == 0 {
								hdrTitle = theme.Tr("模型", "Models")
							}
							ui.Text(hdrTitle).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						}

						ui.Row().Style(style.NoShrink(true), style.Gap(theme.Space4), style.Align(style.Center)).Children(func() {
							if showTopBackendTabs {
								for _, kind := range visible {
									renderBackendTab(kind, tabSz, tabIco)
								}
								ui.Box().Style(style.Width(sepW), style.Height(14), style.NoShrink(true), style.Margin(0, 3), style.Background(sepCol))
							}

							isLoading := mStatus == "loading"
							refLbl := theme.Tr("刷新模型列表", "Refresh models")
							if isLoading {
								refLbl = theme.Tr("正在刷新模型…", "Refreshing models…")
							}
							refCursor := style.CursorPointer
							if isLoading {
								refCursor = style.CursorDefault
							}
							refRad := theme.RadiusSM
							if glassShell {
								refRad = theme.RadiusListG
							}
							refAttrs := []style.Attr{
								style.Width(tabSz), style.Height(tabSz), style.NoShrink(true),
								style.Align(style.Center), style.Justify(style.Center),
								style.Radius(refRad), style.Cursor(refCursor),
							}
							if !isLoading {
								refAttrs = append(refAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
							}
							refBtn := ui.ButtonBase().Key("ai-deck-refresh").Style(refAttrs...).Disabled(isLoading).DimDisabled(false).Label(refLbl)
							bui.Tooltip(refBtn, refLbl)
							bui.AnimateSurfaceColors(refBtn, style.Transparent, style.Transparent, false)
							bui.TactileButton(refBtn, false, false, false)
							bui.Probe(refBtn, "ai-deck-refresh")
							refBtn.Children(func() {
								if isLoading {
									ui.Spinner().Style(style.FontSize(tabIco), style.TextColor(pal.Accent))
								} else {
									icons.DrawAnimated(icons.Refresh, tabIco, pal.DuoIconColors(pal.Placeholder), false)
								}
							})
							if !isLoading {
								refBtn.OnClick(func() {
									c.forceRefreshModelsAsync(selected)
								})
							}

							setLbl := theme.Tr("AI Agent 设置", "AI Agent settings")
							setRad := theme.RadiusSM
							if glassShell {
								setRad = theme.RadiusListG
							}
							setBtn := ui.ButtonBase().Key("ai-deck-settings").Style(
								style.Width(tabSz), style.Height(tabSz), style.NoShrink(true),
								style.Align(style.Center), style.Justify(style.Center),
								style.Radius(setRad), style.Cursor(style.CursorPointer),
								style.Hover(style.Background(ais.HoverBG)),
								style.Pressed(style.Background(ais.SelectedBG)),
							).Label(setLbl)
							bui.Tooltip(setBtn, setLbl)
							bui.AnimateSurfaceColors(setBtn, style.Transparent, style.Transparent, false)
							bui.TactileButton(setBtn, false, false, false)
							bui.Probe(setBtn, "ai-deck-settings")
							setBtn.Children(func() {
								icons.DrawAnimated(icons.Sliders, tabIco, pal.DuoIconColors(pal.Placeholder), false)
							})
							setBtn.OnClick(func() {
								c.mu.Lock()
								c.deckOpen = false
								c.mu.Unlock()
								c.requestRedraw()
								if c.host != nil {
									c.host.OpenSettings("ai")
								}
							})
						})
					})

					// 3. Model list (aligned flush with group titles, trailing check for active model).
					deckList := bui.Scroll(deckScroll).Key("ai-deck-models").
						Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(theme.Space6, theme.Space6, theme.Space8, theme.Space6), style.Gap(listGap))
					bui.ScrollEdgeFade(deckList, deckScroll, effectiveListH)
					deckList.Children(func() {
						emptyDeckH := max(effectiveListH-theme.Space6-theme.Space8-2, 48)
						if len(visible) == 0 {
							ui.Column().Style(style.Width(style.Fill), style.Height(emptyDeckH), style.Align(style.Center), style.Justify(style.Center), style.Padding(theme.Space12)).Children(func() {
								ui.Text(theme.Tr("暂无已配置供应商", "No configured providers")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
							})
							return
						}
						if len(models) == 0 && mStatus == "loading" {
							renderDeckModelSkeleton(pal, rowH, rowPX, listGap, min(maxRows, 6))
							return
						}
						if len(filtered) == 0 {
							msg := theme.Tr("暂无可选模型", "No models available")
							if lowQ != "" {
								msg = theme.Tr("无匹配模型", "No matching models")
							} else if strings.HasPrefix(mStatus, "error:") {
								msg = theme.Tr("无法获取模型", "Models unavailable")
							}
							ui.Column().Style(style.Width(style.Fill), style.Height(emptyDeckH), style.Align(style.Center), style.Justify(style.Center), style.Padding(theme.Space12)).Children(func() {
								ui.Text(msg).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
							})
							return
						}
						showGroups := distinctModelGroups(filtered) >= 2
						lastGroup := ""
						for idx, m := range filtered {
							if showGroups {
								if grp := strings.TrimSpace(m.Group); grp != "" && grp != lastGroup {
									lastGroup = grp
									renderModelGroupHeader(pal, fmt.Sprintf("ai-model-grp-%d-%s", idx, grp), grp, idx == 0, rowPX)
								}
							}
							active := isModelOptionSelected(selected, curModel, curProvider, normPrimary, m.Value, models...)
							highlighted := idx == *deckCursor
							mID := fmt.Sprintf("ai-model-%d", idx)
							rowRad := theme.RadiusMD
							if glassShell {
								rowRad = theme.RadiusListG
							}
							rowAttrs := []style.Attr{
								style.Width(style.Fill), style.MinWidth(0), style.Height(rowH),
								style.Padding(0, rowPX, 0, rowPX), style.Gap(theme.Space8),
								style.Align(style.Center), style.Radius(rowRad), style.Cursor(style.CursorPointer),
								probeSafeTransition(bui.CascadeItemTransition(idx, false)),
							}
							if !active {
								rowAttrs = append(rowAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
							}
							row := ui.ButtonBase().Key(mID).Style(rowAttrs...).Label(m.Label)
							if needsModelLabelTooltip(m.Label) {
								bui.Tooltip(row, m.Label)
							}
							bui.RevealOnHighlight(row, highlighted)
							if glassShell && active {
								bui.GlassListSelectedSurface(row)
							} else {
								bg := style.Transparent
								if active {
									bg = ais.SelectedBG
								} else if highlighted {
									bg = ais.HoverBG
								}
								bui.AnimateSurfaceColors(row, bg, style.Transparent, false)
							}
							bui.TactileCard(row, highlighted, false, false, false)
							bui.Probe(row, mID)
							row.Children(func() {
								fw := theme.WeightRegular
								if active {
									fw = theme.WeightControl
								}
								var marks [][2]int
								if lowQ != "" {
									marks = fuzzy.HighlightRanges(m.Label, lowQ)
								}
								bui.HighlightedTextMiddle(m.Label, marks, theme.FontBody, fw, pal.Text, pal.SearchHighlight).Style(style.Grow(1), style.MinWidth(0))
								if active {
									ui.Box().Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										icons.DrawAnimated(icons.Check, theme.IconInline, pal.MinimalIconColors(pal.Text), active)
									})
								}
							})
							modelVal := m.Value
							row.OnClick(func() {
								c.mu.Lock()
								if c.isConvStreamingLocked(c.currentID) {
									c.setTurnErrorLocked(c.currentID, theme.Tr("请等待当前回复结束后再切换模型", "Wait for the current response before changing model"), false)
								} else {
									_ = c.setBackendModelLocked(selected, modelVal)
									c.deckOpen = false
								}
								c.mu.Unlock()
								c.requestRedraw()
							})
						}
					})

					// 4. Footer: Plan B thinking level bar (icon + 3 equal buttons).
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space6), style.Gap(theme.Space6), style.Align(style.Center), style.BorderColor(sepCol), style.BorderWidth(sepW, 0, 0, 0)).Children(func() {
						thinkTip := ui.Box().Style(style.Width(theme.HeightCompact), style.Height(theme.HeightCompact), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
						bui.Tooltip(thinkTip, theme.Tr("思考强度", "Thinking Level"))
						thinkTip.Children(func() {
							icons.Draw(icons.ToolThink, theme.IconInline, pal.DuoIconColors(pal.TextSecondary))
						})
						ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space4), style.Align(style.Center)).Children(func() {
							for _, lv := range []struct{ id, label string }{
								{"low", "Low"},
								{"medium", "Medium"},
								{"high", "High"},
							} {
								level := lv.id
								isAct := curThinking == level || (curThinking == "" && level == "high")
								btnID := "ai-thinking-" + level
								btnRad := theme.RadiusMD
								if glassShell {
									btnRad = theme.RadiusListG
								}
								btnAttrs := []style.Attr{
									style.Grow(1), style.MinWidth(0), style.Height(theme.HeightCompact),
									style.Align(style.Center), style.Justify(style.Center),
									style.Radius(btnRad), style.Cursor(style.CursorPointer),
								}
								if !isAct {
									btnAttrs = append(btnAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
								}
								btn := ui.ButtonBase().Key(btnID).Style(btnAttrs...).Label(lv.label)
								if glassShell && isAct {
									bui.GlassListSelectedSurface(btn)
								} else {
									bg := style.Transparent
									if isAct {
										bg = ais.SelectedBG
									}
									bui.AnimateSurfaceColors(btn, bg, style.Transparent, false)
								}
								bui.TactileButton(btn, false, false, false)
								bui.Probe(btn, btnID)
								btn.Children(func() {
									col := pal.TextSecondary
									fw := theme.WeightRegular
									if isAct {
										col, fw = pal.Text, theme.WeightControl
									}
									ui.Text(lv.label).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(fw)), style.TextColor(col), style.SingleLine(true))
								})
								btn.OnClick(func() {
									c.mu.Lock()
									_ = c.setBackendThinkingLocked(selected, level)
									c.mu.Unlock()
									c.requestRedraw()
								})
							}
						})
					})
				})
			})
		})
	})
}

func renderDeckModelSkeleton(pal theme.Palette, rowH, rowPX, listGap float32, rows int) {
	cUI := ui.Current()
	const skeletonPeriod = 1600 * time.Millisecond
	alpha := float32(0.75)
	if !cUI.Preferences().ReduceMotion {
		phase := float64(time.Now().UnixNano()%int64(skeletonPeriod)) / float64(skeletonPeriod)
		alpha = float32(0.45 + 0.45*(0.5+0.5*math.Cos(2*math.Pi*phase)))
		bui.ScheduleInvalidate(16 * time.Millisecond)
	}
	widths := []float32{56, 38, 48, 34, 52, 40, 30}
	count := min(max(rows, 1), len(widths))
	skel := ui.Column().Key("ai-deck-skeleton").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(listGap), style.Opacity(alpha)).Role(ui.RoleStatus).Label(theme.Tr("正在获取模型…", "Loading models…"))
	bui.Probe(skel, "ai-deck-skeleton")
	skel.Children(func() {
		for i := range count {
			ui.Row().Key("ai-deck-skeleton-"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.MinWidth(0), style.Height(rowH), style.Padding(0, rowPX, 0, rowPX), style.Gap(theme.Space8), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .WidthPercent(widths[i]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(pal.Selected) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Percent(widths[i])), style.Height(theme.StoreSkeletonLineH), style.Radius(theme.RadiusXS), style.Background(pal.Selected))
				})
			})
		}
	})
}

func backendLabel(k model.BackendKind) string {
	if k == model.BackendBuiltin {
		return theme.Tr("内置 AI", "Built-in AI")
	}
	return k.DisplayName()
}

func settingsSelectedSurface(pal theme.Palette) style.Color {
	return pal.AISurface().TintedSelectedBG
}

func trailingMetaBadge(tag string) {
	if tag == "" {
		return
	}
	ui.Row().Style(style.Shrink(1), style.MinWidth(0), style.Align(style.Center)).Children(func() {
		bui.MetaBadge(tag)
	})
}

func formatBackendVersionTag(st BackendStatus, hasStatus bool) string {
	if !hasStatus {
		return ""
	}
	switch st.State {
	case BackendStateReady, BackendStateInstalled:
		for _, part := range strings.Fields(st.Version) {
			hasDigit := false
			for _, r := range part {
				if r >= '0' && r <= '9' {
					hasDigit = true
					break
				}
			}
			if hasDigit {
				if strings.HasPrefix(part, "v") {
					return part
				}
				return "v" + part
			}
		}
		return ""
	case BackendStateUnauth:
		return theme.Tr("未登录", "Sign in")
	case BackendStateUnsupported, BackendStateError:
		return theme.Tr("异常", "Error")
	default:
		return ""
	}
}

// RenderSettingsTab renders the Settings > AI Agent tab.
func (c *Controller) RenderSettingsTab() {
	cUI := ui.Current()
	c.mu.Lock()
	c.services = bui.ServicesFrom(cUI)
	shouldProbe := c.providerCfg.Enabled && !c.settingsProbedOnce && !c.mockResponder
	if shouldProbe {
		c.settingsProbedOnce = true
	}
	initAnnotKind := c.annotCfg.Backend
	if initAnnotKind == "" {
		initAnnotKind = model.BackendBuiltin
	}
	c.mu.Unlock()
	if shouldProbe {
		c.probeAllBackendsAsync()
		c.refreshVisibleModelsAsync()
		c.refreshAnnotationModelsAsync(initAnnotKind)
	}

	pal := theme.Ocean()

	c.mu.RLock()
	cfg := cloneProviderConfig(c.providerCfg)
	backends := cloneBackendsConfig(c.backendsCfg)
	recognized := c.recognizedBackendsLocked()
	cliAgents := c.addedCLIAgentsLocked()
	expandedProv := c.settingsExpandedProv
	testing := c.settingsTesting
	testingProv := c.settingsTestingProv
	testOK := c.settingsTestOK
	testErr := c.settingsTestErr
	if c.providerError != nil {
		testErr = providerCredentialsMessage(c.providerError)
	}
	annotCfg := c.annotCfg
	annotOpen := c.annotMenuOpen
	provModalOpen := c.addProvModalOpen
	agentModalOpen := c.addAgentModalOpen
	c.mu.RUnlock()

	provEntries := orderedProviderEntries(cfg)
	if expandedProv != "" {
		found := false
		for _, p := range provEntries {
			if p.ID == expandedProv {
				found = true
				break
			}
		}
		if !found && len(provEntries) > 0 {
			expandedProv = provEntries[0].ID
		}
	}

	glassShell := theme.GlassShellEnabled()
	sectionGap := theme.SettingsSectionGap
	if glassShell {
		sectionGap = theme.Space20
	}
	root := ui.Column().Key("ai-settings-section").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(sectionGap))
	bui.Probe(root, "ai-settings-section")

	var secW float32
	if !glassShell {
		secW = root.Bounds().W
		if secW <= 0 {
			winW, _ := bui.WindowSize(cUI)
			if winW <= 0 {
				winW = 860
			}
			if winW >= 920 {
				secW = winW - 240 - 56
			} else if winW >= 560 {
				secW = winW - 56
			} else {
				secW = max(winW-32, 280)
			}
		}
	}

	root.Children(func() {
		// 0. Master AI Agent toggle row.
		bui.SettingsSection(func() {
			en := cfg.Enabled
			bui.SettingsRow(theme.Tr("启用 AI Agent", "Enable AI Agent"), func() {
				bui.TogglePill("ai-enabled-switch", theme.Tr("启用 AI Agent", "Enable AI Agent"), &en, false, func(next bool) {
					cfgCopy := cloneProviderConfig(cfg)
					cfgCopy.Enabled = next
					_ = c.SaveProviderConfig(cfgCopy)
				})
			})
		})

		if !cfg.Enabled {
			return
		}

		renderProviders := func() {
			bui.SettingsSectionTitle(theme.Tr("API 供应商", "API Providers"), func() {
				plusIcon := icons.Plus
				addBtn := bui.SettingsTextAction("ai-add-provider-btn", theme.Tr("添加", "Add"), &plusIcon)
				addBtn.Label(theme.Tr("添加供应商", "Add Provider"))
				addBtn.OnClick(func() {
					c.openAddProviderModal()
				})
			})

			provAttrs := []style.Attr{style.Width(style.Fill), style.MinWidth(0)}
			if glassShell {
				provAttrs = append(provAttrs, style.Gap(theme.Space10))
			}
			providers := ui.Column().Key("ai-providers-card").Style(provAttrs...)
			providers.Children(func() {
				for _, entry := range provEntries {
					p := entry
					isExpanded := expandedProv == p.ID
					rowID := "ai-provider-row-" + p.ID
					toggleID := "ai-provider-toggle-" + p.ID

					card := ui.Column().Key("prov-item-"+p.ID).Style(style.Width(style.Fill), style.MinWidth(0))
					if glassShell {
						bui.GroupCardSurface(card).Style(style.Padding(theme.Space4, theme.GlassGroupPadX))
					}
					card.Children(func() {
						row := ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.SettingsListRowHeight), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween))

						toggleExpand := func() {
							c.mu.Lock()
							nextExp := p.ID
							if isExpanded {
								nextExp = ""
							}
							c.settingsExpandedProv = nextExp
							c.settingsTestErr = ""
							c.settingsTestOK = false
							c.mu.Unlock()
							if nextExp != "" && p.Enabled {
								_ = c.ActivateProviderEntry(p.ID)
							}
							c.requestRedraw()
						}

						row.Children(func() {
							selBtn := ui.ButtonBase().Key(rowID).Style(style.Grow(1), style.MinWidth(0), style.Height(theme.SettingsListRowHeight), style.Gap(theme.Space10), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(p.Name)
							bui.Probe(selBtn, rowID)
							selBtn.Children(func() {
								ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									icons.DrawAnimated(p.Icon, theme.IconRow, pal.MonoIconColors(p.BrandColor), isExpanded)
								})
								ui.Text(p.Name).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
									theme.WeightRegular)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
								showHost := !p.KeyOnly && p.Host != "" && (glassShell || secW >= 380)
								if showHost {
									hostAttrs := []style.Attr{style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")}
									if glassShell {
										hostAttrs = append(hostAttrs, style.Grow(1), style.MinWidth(0), style.Basis(0))
									}
									ui.Text(p.Host).Style(hostAttrs...).TruncateMiddle()
								}
								if !glassShell || !showHost {
									ui.Box().Style(style.Grow(1), style.MinWidth(theme.Space4))
								}
							})
							selBtn.OnClick(func() {
								toggleExpand()
							})

							ui.Row().Style(style.Gap(theme.Space6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
								chev := icons.ChevronDown
								chevLbl := theme.Tr("展开", "Expand")
								if isExpanded {
									chev = icons.ChevronUp
									chevLbl = theme.Tr("收起", "Collapse")
								}
								chevRad := theme.RadiusSM
								if glassShell {
									chevRad = theme.RadiusPill
								}
								chevAttrs := []style.Attr{
									style.Width(theme.HeightChrome), style.Height(theme.HeightChrome),
									style.Align(style.Center), style.Justify(style.Center),
									style.Radius(chevRad), style.Cursor(style.CursorPointer),
									style.Hover(style.Background(pal.Hover)),
								}
								chevBtn := ui.ButtonBase().Key(rowID+"-chev").Style(chevAttrs...).Label(chevLbl + " " + p.Name)
								if glassShell {
									chevBtn.Expanded(isExpanded)
								}
								chevBtn.Children(func() {
									icons.DrawAnimated(chev, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), false)
								})
								chevBtn.OnClick(func() {
									toggleExpand()
								})

								on := p.Enabled
								bui.TogglePill(toggleID, p.Name, &on, false, func(next bool) {
									if err := c.SetProviderEntryEnabled(p.ID, next); err != nil {
										c.mu.Lock()
										c.settingsExpandedProv = p.ID
										c.settingsTestErr = err.Error()
										c.mu.Unlock()
										c.requestRedraw()
									}
								})
							})
						})

						if isExpanded {
							c.renderProviderDetailRows(pal, p, len(provEntries) > 1, testing && (testingProv == "" || testingProv == p.ID), testOK && (testingProv == "" || testingProv == p.ID), testErr, secW)
						}
					})
				}
			})
		}
		if glassShell {
			ui.Column().Key("ai-provider-section").Style(style.Width(style.Fill), style.MinWidth(0)).Children(renderProviders)
		} else {
			bui.SettingsSection(renderProviders)
		}

		// 2. Local CLI Agents: grouped card + "+ 添加" text action.
		bui.SettingsGroup(theme.Tr("本机 Agent", "Local Agents"), func() {
			plusIcon := icons.Plus
			addAgBtn := bui.SettingsTextAction("ai-add-agent-btn", theme.Tr("添加", "Add"), &plusIcon)
			addAgBtn.Label(theme.Tr("添加 Agent", "Add Agent"))
			addAgBtn.OnClick(func() {
				c.openAddAgentModal()
			})
		}, func() {
			ui.Column().Key("ai-agents-card").Style(style.Width(style.Fill), style.MinWidth(0)).Children(func() {
				if len(cliAgents) == 0 {
					bui.SettingsRowFrame(ui.Row().Key("ai-agents-empty")).Style(style.MinHeight(theme.SettingsListRowHeight), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Text(theme.Tr("尚未添加本机 Agent", "No local agents added")).
							Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						addIc := icons.AiPlus
						bui.ActionButtonWithOptions(bui.ActionButtonOptions{
							ID:       "ai-empty-add-agent",
							Label:    theme.Tr("立即添加", "Add Now"),
							Leading:  &addIc,
							Style:    bui.ButtonSecondary,
							Height:   theme.HeightCompact,
							PaddingX: theme.Space10,
						}).OnClick(func() {
							c.openAddAgentModal()
						})
					})
					return
				}

				for idx, kind := range cliAgents {
					k := kind
					opt := backends.Adapters[string(k)]
					enabled := isBackendEnabled(backends, k)
					suffix := backendProbeSuffix(k)
					cardID := "ai-backend-card-" + suffix
					toggleID := "ai-backend-toggle-" + suffix
					lbl := strings.TrimSpace(opt.Name)
					if lbl == "" {
						lbl = backendLabel(k)
					}

					c.mu.RLock()
					st, hasSt := c.backendStatuses[k]
					c.mu.RUnlock()
					verTag := formatBackendVersionTag(st, hasSt)
					if verTag == "" && hasSt && st.State == BackendStateMissing {
						verTag = theme.Tr("未检测到 CLI", "CLI not found")
					}

					agAttrs := []style.Attr{style.Width(style.Fill), style.MinWidth(0)}
					if idx > 0 && glassShell {
						agAttrs = append(agAttrs, style.BorderWidth(theme.GlassBorderWidth, 0, 0, 0), style.BorderColor(pal.Glass(false).SettingsRowDivider))
					}
					agItem := ui.Column().Key("ag-item-" + suffix).Style(agAttrs...)
					agItem.Children(func() {
						row := ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.SettingsListRowHeight), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween))
						row.Children(func() {
							nameRow := ui.Row().Key(cardID).Style(style.Grow(1), style.Basis(0), style.MinWidth(theme.Space24*5), style.Height(theme.SettingsListRowHeight), style.Gap(theme.Space10), style.Align(style.Center))
							bui.Probe(nameRow, cardID)
							nameRow.Children(func() {
								ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									icons.Brand(k, theme.IconRow, pal.Text)
								})
								ui.Text(lbl).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
									theme.WeightRegular)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
								ui.Box().Style(style.Grow(1), style.MinWidth(theme.Space4))
							})

							ui.Row().Style(style.Gap(theme.Space6), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).Children(func() {
								delAg := bui.IconButton(icons.Trash, bui.IconButtonOptions{
									ID:      "ai-agent-delete-" + suffix,
									Label:   theme.Tr("移除 Agent", "Remove Agent"),
									Tooltip: theme.Tr("移除 Agent", "Remove Agent"),
									Variant: bui.IconPlain,
									Danger:  true,
								}).Style(style.NoShrink(true), style.Opacity(0.55), style.Hover(style.Opacity(1)))
								delAg.OnClick(func() {
									if err := c.RemoveAgentEntry(k); err != nil {
										c.mu.Lock()
										c.settingsTestErr = err.Error()
										c.mu.Unlock()
										c.requestRedraw()
									}
								})

								trailingMetaBadge(verTag)

								on := enabled
								bui.TogglePill(toggleID, lbl, &on, false, func(next bool) {
									c.mu.Lock()
									c.settingsFocused = k
									c.mu.Unlock()
									if err := c.SetBackendEnabled(k, next); err != nil {
										c.mu.Lock()
										c.settingsTestErr = err.Error()
										c.mu.Unlock()
										c.requestRedraw()
									}
								})
							})
						})

						c.renderAgentStatusHint(pal, k, st, hasSt)
					})
				}
			})
		})

		// Programmatic priority probes for backend promotion.
		ui.Row().Style(style.Height(0), style.Overflow(style.Clip)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, kind := range recognized {
				k := kind
				pillID := "ai-priority-pill-" + backendProbeSuffix(k)
				pb := ui.ButtonBase().Key(pillID).Style(style.Width(1), style.Height(1)).Label(pillID)
				bui.Probe(pb, pillID)
				pb.OnClick(func() {
					_ = c.PromoteBackend(k)
				})
			}
		})

		// 3. General Features (`普通功能` -> `标注功能`).
		annotAnchor := c.renderGeneralFeaturesSection(pal, annotCfg, annotOpen)

		if cfg.Enabled && annotOpen {
			c.renderAnnotationModelPopover(pal, recognized, backends, annotAnchor)
		}

		if provModalOpen {
			c.renderAddProviderModal(pal)
		}
		if agentModalOpen {
			c.renderAddAgentModal(pal, backends)
		}
	})
}

func backendProbeSuffix(k model.BackendKind) string {
	switch k {
	case model.BackendBuiltin:
		return "Builtin"
	case model.BackendCodex:
		return "Codex"
	case model.BackendClaude:
		return "Claude"
	case model.BackendDsh:
		return "Dsh"
	case model.BackendPi:
		return "Pi"
	case model.BackendAgy:
		return "Agy"
	case model.BackendCursor:
		return "Cursor"
	case model.BackendCopilot:
		return "Copilot"
	case model.BackendOpenCode:
		return "OpenCode"
	case model.BackendCodeBuddy:
		return "CodeBuddy"
	case model.BackendKimi:
		return "Kimi"
	case model.BackendQwen:
		return "Qwen"
	default:
		return string(k)
	}
}

func renderAISettingsField(pal theme.Palette, label string, stackFields bool, controls func()) {
	labelWidth := theme.SettingsFormLabelWidth
	renderLabel := func(extra ...style.Attr) ui.Element {
		attrs := append([]style.Attr{style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true)}, extra...)
		return ui.Text(label).Style(attrs...)
	}
	if theme.GlassShellEnabled() {
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.HeightControl), style.Gap(theme.Space8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			renderLabel(style.MinWidth(labelWidth), style.NoShrink(true))
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Basis(labelWidth*3), style.Align(style.Center)).Children(controls)
		})
	} else if stackFields {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space6)).Children(func() {
			renderLabel()
			controls()
		})
	} else {
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.HeightControl), style.Gap(theme.Space12), style.Align(style.Center)).Children(func() {
			renderLabel(style.Width(labelWidth), style.NoShrink(true), style.Ellipsis("…"))
			controls()
		})
	}
}

func (c *Controller) renderProviderDetailRows(pal theme.Palette, p ProviderEntry, canDelete, testing, testOK bool, testErr string, secW float32) {
	c.mu.RLock()
	showKey := c.settingsProvShowKey[p.ID] || c.settingsShowKey
	c.mu.RUnlock()

	glassShell := theme.GlassShellEnabled()
	stackFields := secW > 0 && secW < 420
	indentLeft := theme.Space24 + theme.Space6
	if glassShell {
		indentLeft = 0
	} else if stackFields {
		indentLeft = theme.Space16
	}

	detAttrs := []style.Attr{style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space10)}
	if glassShell {
		detAttrs = append(detAttrs,
			style.Padding(theme.Space12, 0, theme.Space10, 0),
			style.BorderWidth(theme.GlassBorderWidth, 0, 0, 0),
			style.BorderColor(pal.Glass(false).SettingsRowDivider),
		)
	} else {
		detAttrs = append(detAttrs, style.Padding(theme.Space2, 0, theme.Space16, indentLeft))
	}
	detail := ui.Column().Key("prov-detail-" + p.ID).Style(detAttrs...)
	detail.Children(func() {
		resetTestState := func() {
			c.mu.Lock()
			c.settingsTestOK = false
			c.settingsTestErr = ""
			c.mu.Unlock()
		}
		if !p.KeyOnly {
			// Protocol
			protoIdx := 0
			if p.Protocol == model.ProtocolAnthropic {
				protoIdx = 1
			}
			renderProtoControls := func() {
				bui.SettingsSegmented("ai-prov-proto-"+p.ID, &protoIdx, []bui.SegmentOption{
					{ID: "ai-prov-openai-" + p.ID, Label: theme.Tr("OpenAI 协议", "OpenAI")},
					{ID: "ai-prov-claude-" + p.ID, Label: theme.Tr("Claude 协议", "Claude")},
				}, func(idx int) {
					nextProto := model.ProtocolOpenAI
					if idx == 1 {
						nextProto = model.ProtocolAnthropic
					}
					_ = c.UpdateProviderEntry(p.ID, func(prof *model.ProviderProfile) {
						prof.Protocol = nextProto
					})
					resetTestState()
				})
			}
			renderAISettingsField(pal, theme.Tr("协议类型", "Protocol"), stackFields, renderProtoControls)

			// Base URL
			renderBaseURLInput := func() {
				u := p.BaseURL
				frame, _ := bui.TextInput(&u, bui.TextInputOptions{
					ID:          "ai-settings-baseurl-" + p.ID,
					Placeholder: "https://api.example.com/v1",
					Height:      theme.HeightControl,
					OnChange: func(v string) {
						_ = c.UpdateProviderEntry(p.ID, func(prof *model.ProviderProfile) {
							prof.BaseURL = v
						})
						resetTestState()
					},
				})
				frame.Style(style.Grow(1), style.MinWidth(0), style.Width(style.Fill), style.Radius(theme.RadiusMD))
				bui.Probe(frame, "ai-settings-baseurl")
			}
			renderAISettingsField(pal, theme.Tr("接口地址", "Base URL"), stackFields, renderBaseURLInput)
		}

		// API Key
		renderAPIKeyControls := func() {
			ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space8), style.Align(style.Center)).Children(func() {
				k := p.APIKey
				frame, _ := bui.TextInput(&k, bui.TextInputOptions{
					ID:          "ai-settings-apikey-" + p.ID,
					Placeholder: "sk-…",
					Password:    !showKey,
					Height:      theme.HeightControl,
					OnChange: func(v string) {
						_ = c.UpdateProviderEntry(p.ID, func(prof *model.ProviderProfile) {
							prof.APIKey = v
						})
						resetTestState()
					},
				})
				frame.Style(style.Grow(1), style.MinWidth(0), style.Radius(theme.RadiusMD))
				bui.Probe(frame, "ai-settings-apikey")
				toggleLbl := theme.Tr("显示", "Show")
				toggleIc := icons.Eye
				if showKey {
					toggleLbl = theme.Tr("隐藏", "Hide")
					toggleIc = icons.EyeOff
				}
				bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:       "ai-toggle-key",
					Label:    toggleLbl,
					Leading:  &toggleIc,
					Style:    bui.ButtonGhost,
					Height:   theme.HeightCompact,
					PaddingX: theme.Space8,
				}).OnClick(func() {
					c.mu.Lock()
					if c.settingsProvShowKey == nil {
						c.settingsProvShowKey = make(map[string]bool)
					}
					c.settingsProvShowKey[p.ID] = !showKey
					c.mu.Unlock()
					c.requestRedraw()
				})
			})
		}
		renderAISettingsField(pal, theme.Tr("API 密钥", "API Key"), stackFields, renderAPIKeyControls)

		// Delete Provider & Test Connection
		actAttrs := []style.Attr{style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space2, 0, 0, 0), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween)}
		if glassShell {
			actAttrs = append(actAttrs, style.Wrap(true))
		}
		actions := ui.Row().Style(actAttrs...)
		actions.Children(func() {
			trashIc := icons.Trash
			delBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:       "ai-provider-delete-" + p.ID,
				Label:    theme.Tr("删除", "Delete"),
				Leading:  &trashIc,
				Style:    bui.ButtonDanger,
				Disabled: !canDelete,
				Height:   theme.HeightCompact,
				PaddingX: theme.Space10,
			})
			if !canDelete {
				bui.Tooltip(delBtn, theme.Tr("至少保留一个 API 供应商", "Keep at least one API provider"))
			} else {
				delBtn.OnClick(func() {
					_ = c.RemoveProviderEntry(p.ID)
				})
			}

			testLabel := theme.Tr("连接测试", "Test Connection")
			testIc := icons.Zap
			testStyle := bui.ButtonSecondary
			testAlwaysDuo := true
			if testing {
				testLabel = theme.Tr("测试中…", "Testing…")
			} else if testOK {
				testLabel = theme.Tr("连接正常", "Connected")
				testIc = icons.Check
				testStyle = bui.ButtonSuccess
				testAlwaysDuo = false
			}
			testBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:        "ai-test",
				Label:     testLabel,
				Leading:   &testIc,
				AlwaysDuo: testAlwaysDuo,
				Style:     testStyle,
				Disabled:  testing,
				Loading:   testing,
				Height:    theme.HeightCompact,
				PaddingX:  theme.Space10,
			})
			if !testing {
				testBtn.OnClick(func() {
					c.runProviderConnectionTestAsync(p.ID)
				})
			}
		})

		if testErr != "" {
			ui.Text(testErr).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Danger))
		}
	})
}

// renderAgentStatusHint only shows up when the CLI needs attention (missing,
// signed out, failed); a healthy agent is a single row with nothing to tune.
func (c *Controller) renderAgentStatusHint(pal theme.Palette, k model.BackendKind, st BackendStatus, hasSt bool) {
	cUI := ui.Current()
	suffix := backendProbeSuffix(k)
	installCmd, loginCmd := AgentDriverGuide(k)

	c.mu.RLock()
	probing := c.settingsAgentProbing[k]
	probeErr := c.settingsAgentProbeErr[k]
	c.mu.RUnlock()

	var text, cmd string
	isErr := false
	if hasSt {
		switch st.State {
		case BackendStateMissing:
			text = theme.Tr("未检测到 CLI，安装后点「重新检测」", "CLI not found; install it, then verify")
			if strings.TrimSpace(st.Message) != "" {
				text = st.Message
			}
			cmd = installCmd
		case BackendStateUnauth:
			text = theme.Tr("CLI 尚未登录，请在终端执行登录", "Not signed in; run sign-in command in terminal")
			if loginCmd == "" && strings.TrimSpace(st.Message) != "" {
				text = st.Message
			}
			cmd = loginCmd
		case BackendStateUnsupported:
			text = strings.TrimSpace(st.Message)
			if text == "" {
				text = theme.Tr("当前 CLI 版本不受支持，请升级后重试", "This CLI version is not supported; please upgrade and try again")
			}
			cmd = installCmd
			isErr = true
		case BackendStateError:
			text = strings.TrimSpace(st.Message)
			if text == "" {
				text = probeErr
			}
			if text == "" {
				text = theme.Tr("CLI 检测失败", "CLI verification failed")
			}
			isErr = true
		}
	}
	if text == "" && probeErr != "" {
		text, isErr = probeErr, true
	}
	if text == "" {
		return
	}
	textCol := pal.TextSecondary
	if isErr {
		textCol = pal.Danger
	}

	ui.Row().Key("ag-hint-"+suffix).Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Padding(0, 0, theme.Space12, theme.Space24+theme.Space6), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		// TODO(mygo 1.0): .TextColor(textCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(textCol), style.Grow(1), style.MinWidth(120), style.SingleLine(true), style.Ellipsis("…"))
		ui.Row().Style(style.Gap(theme.Space6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			if cmd != "" {
				cpIc := icons.Copy
				bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:       "ai-agent-copy-cmd-" + suffix,
					Label:    cmd,
					Leading:  &cpIc,
					Style:    bui.ButtonSecondary,
					Height:   theme.HeightCompact,
					PaddingX: theme.Space10,
				}).OnClick(func() {
					cUI.WriteClipboard(cmd)
				})
			}
			probeLabel := theme.Tr("重新检测", "Verify")
			if probing {
				probeLabel = theme.Tr("检测中…", "Checking…")
			}
			probeIc := icons.Refresh
			reprobeBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:       "ai-agent-reprobe-" + suffix,
				Label:    probeLabel,
				Leading:  &probeIc,
				Style:    bui.ButtonSecondary,
				Disabled: probing,
				Loading:  probing,
				Height:   theme.HeightCompact,
				PaddingX: theme.Space10,
			})
			if !probing {
				reprobeBtn.OnClick(func() {
					c.reprobeSingleBackendAsync(k)
				})
			}
		})
	})
}

func (c *Controller) reprobeSingleBackendAsync(kind model.BackendKind) {
	c.mu.Lock()
	if c.settingsAgentProbing == nil {
		c.settingsAgentProbing = make(map[model.BackendKind]bool)
	}
	if c.settingsAgentProbeOK == nil {
		c.settingsAgentProbeOK = make(map[model.BackendKind]bool)
	}
	if c.settingsAgentProbeErr == nil {
		c.settingsAgentProbeErr = make(map[model.BackendKind]string)
	}
	if c.settingsAgentProbeSeq == nil {
		c.settingsAgentProbeSeq = make(map[model.BackendKind]uint64)
	}
	if c.settingsAgentProbing[kind] {
		c.mu.Unlock()
		return
	}
	c.settingsAgentProbing[kind] = true
	delete(c.settingsAgentProbeOK, kind)
	delete(c.settingsAgentProbeErr, kind)
	c.settingsAgentProbeSeq[kind]++
	seq := c.settingsAgentProbeSeq[kind]
	binPath := c.backendsCfg.Adapters[string(kind)].BinaryPath
	ov, hasOv := c.statusOverrides[kind]
	isMock := c.mockResponder
	c.mu.Unlock()
	c.requestRedraw()

	go func() {
		start := time.Now()
		var st BackendStatus
		if hasOv && strings.TrimSpace(binPath) == "" {
			st = ov
		} else {
			st = ProbeBackendWithPath(kind, binPath)
		}
		if !isMock && !hasOv {
			if rem := 180*time.Millisecond - time.Since(start); rem > 0 {
				time.Sleep(rem)
			}
		}
		refreshModels := false
		c.mu.Lock()
		if c.settingsAgentProbeSeq[kind] != seq {
			c.mu.Unlock()
			return
		}
		c.settingsAgentProbing[kind] = false
		c.backendStatuses[kind] = st
		c.ensureValidSelectionLocked()
		switch st.State {
		case BackendStateReady, BackendStateInstalled:
			c.settingsAgentProbeOK[kind] = true
			delete(c.settingsAgentProbeErr, kind)
			refreshModels = !c.mockResponder
		default:
			c.settingsAgentProbeOK[kind] = false
			msg := strings.TrimSpace(st.Message)
			if msg == "" {
				switch st.State {
				case BackendStateMissing:
					msg = theme.Tr("未检测到可用的 CLI 可执行文件", "CLI executable not found")
				case BackendStateUnauth:
					msg = theme.Tr("CLI 尚未登录，请在终端完成登录", "CLI is not signed in; sign in via terminal")
				case BackendStateUnsupported:
					msg = theme.Tr("当前 CLI 版本不受支持", "This CLI version is not supported")
				default:
					msg = theme.Tr("CLI 检测失败，请检查可执行路径", "CLI verification failed; check the executable path")
				}
			}
			c.settingsAgentProbeErr[kind] = msg
		}
		c.mu.Unlock()
		if refreshModels {
			c.refreshModelsAsync(kind)
		}
		c.requestRedraw()
	}()
}

func (c *Controller) openAddProviderModal() {
	c.mu.Lock()
	c.addProvModalOpen = true
	c.addProvPreset = "openai"
	c.addProvName = theme.Tr("OpenAI 兼容", "OpenAI Compatible")
	c.addProvProto = model.ProtocolOpenAI
	c.addProvBaseURL = "https://api.openai.com/v1"
	c.addProvAPIKey = ""
	c.addProvShowKey = false
	c.addProvTesting = false
	c.addProvTestOK = false
	c.addProvTestErr = ""
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) renderAddProviderModal(pal theme.Palette) {
	c.mu.RLock()
	open := c.addProvModalOpen
	selPreset := c.addProvPreset
	draftName := c.addProvName
	draftURL := c.addProvBaseURL
	draftKey := c.addProvAPIKey
	showKey := c.addProvShowKey
	testing := c.addProvTesting
	testOK := c.addProvTestOK
	testErr := c.addProvTestErr
	c.mu.RUnlock()

	if !open {
		return
	}

	modalOpen := open
	title := theme.Tr("添加供应商", "Add Provider")
	ais := pal.AISurface()
	closeAddProv := func() {
		c.mu.Lock()
		c.addProvModalOpen = false
		c.mu.Unlock()
		c.requestRedraw()
	}

	bui.Dialog("ai-add-provider-modal", title, &modalOpen, bui.ModalLayout{
		Width:     436,
		MaxHeight: 540,
		Centered:  true,
		OnClose:   closeAddProv,
	}, func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(18, 20), style.Gap(14)).Children(func() {
			// Header
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).Children(func() {
				ui.Text(title).Style(style.FontSize(theme.FontTitle), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
				bui.IconButton(icons.Close, bui.IconButtonOptions{
					ID:      "ai-add-provider-close",
					Label:   theme.Tr("关闭", "Close"),
					Variant: bui.IconPlain,
				}).OnClick(closeAddProv)
			})

			// Exact 3 provider capsules: DeepSeek / OpenAI 兼容 / Claude 协议
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Gap(theme.Space4)).Children(func() {
				for _, preset := range providerPresets {
					pr := preset
					isSel := selPreset == pr.ID
					lbl := theme.Tr(pr.Zh, pr.En)
					chipID := "ai-preset-" + pr.ID
					chipAttrs := []style.Attr{
						style.Grow(1), style.MinWidth(108), style.Height(theme.HeightCompact),
						style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space6),
						style.Align(style.Center), style.Justify(style.Center),
						style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer),
					}
					bg := style.Transparent
					if isSel {
						bg = pal.Selected
					} else {
						chipAttrs = append(chipAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
					}
					chip := ui.ButtonBase().Key(chipID).Style(chipAttrs...).Label(lbl)
					bui.AnimateSurfaceColors(chip, bg, style.Transparent, true)
					bui.TactileCard(chip, false, false, isSel, false)
					bui.Probe(chip, chipID)
					chip.Children(func() {
						col := pal.TextSecondary
						if isSel {
							col = pal.Text
						}
						icons.DrawAnimated(pr.Icon, 14, pal.MonoIconColors(pr.BrandColor), false)
						ui.Text(lbl).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(col), style.SingleLine(true))
					})
					chip.OnClick(func() {
						c.mu.Lock()
						c.addProvPreset = pr.ID
						c.addProvName = theme.Tr(pr.Zh, pr.En)
						c.addProvProto = pr.Protocol
						c.addProvBaseURL = pr.BaseURL
						c.addProvTestOK = false
						c.addProvTestErr = ""
						c.mu.Unlock()
						c.requestRedraw()
					})
				}
			})

			// Stacked full-width fields
			selManaged := managedProviderPreset(selPreset) != nil
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(10)).Children(func() {
				if !selManaged {
					ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(5)).Children(func() {
						ui.Text(theme.Tr("名称", "Name")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
						nm := draftName
						nmFrame, _ := bui.TextInput(&nm, bui.TextInputOptions{
							ID:          "ai-add-provider-name",
							Placeholder: theme.Tr("例如 DeepSeek / 自定义中转", "e.g. DeepSeek / Custom Endpoint"),
							Height:      theme.HeightControl,
							OnChange: func(v string) {
								c.mu.Lock()
								c.addProvName = v
								c.mu.Unlock()
								c.requestRedraw()
							},
						})
						nmFrame.Style(style.Width(style.Fill), style.MinWidth(0), style.Radius(theme.RadiusMD))
					})

					ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(5)).Children(func() {
						ui.Text(theme.Tr("接口地址", "Base URL")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
						u := draftURL
						uFrame, _ := bui.TextInput(&u, bui.TextInputOptions{
							ID:          "ai-add-provider-baseurl",
							Placeholder: "https://api.example.com/v1",
							Height:      theme.HeightControl,
							OnChange: func(v string) {
								c.mu.Lock()
								c.addProvBaseURL = v
								c.addProvTestOK = false
								c.addProvTestErr = ""
								c.mu.Unlock()
								c.requestRedraw()
							},
						})
						uFrame.Style(style.Width(style.Fill), style.MinWidth(0), style.Radius(theme.RadiusMD))
					})
				}

				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(5)).Children(func() {
					ui.Text(theme.Tr("API 密钥", "API Key")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
						k := draftKey
						kFrame, _ := bui.TextInput(&k, bui.TextInputOptions{
							ID:          "ai-add-provider-apikey",
							Placeholder: "sk-…",
							Password:    !showKey,
							Height:      theme.HeightControl,
							OnChange: func(v string) {
								c.mu.Lock()
								c.addProvAPIKey = v
								c.addProvTestOK = false
								c.addProvTestErr = ""
								c.mu.Unlock()
								c.requestRedraw()
							},
						})
						kFrame.Style(style.Grow(1), style.MinWidth(0), style.Radius(theme.RadiusMD))
						lbl := theme.Tr("显示", "Show")
						visIc := icons.Eye
						if showKey {
							lbl = theme.Tr("隐藏", "Hide")
							visIc = icons.EyeOff
						}
						bui.ActionButton("ai-add-toggle-key", lbl, &visIc, bui.ButtonSecondary, false).OnClick(func() {
							c.mu.Lock()
							c.addProvShowKey = !showKey
							c.mu.Unlock()
							c.requestRedraw()
						})
					})
				})
			})

			if testErr != "" {
				ui.Box().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space8, theme.Space12), style.Radius(theme.RadiusMD), style.Background(pal.DangerSurface)).Children(func() {
					ui.Text(testErr).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Danger))
				})
			}

			// Footer actions
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Padding(4, 0, 0, 0), style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				tLbl := theme.Tr("连接测试", "Test")
				tIcon := icons.Zap
				tStyle := bui.ButtonSecondary
				tAlwaysDuo := true
				if testing {
					tLbl = theme.Tr("测试中…", "Testing…")
				} else if testOK {
					tLbl = theme.Tr("连接正常", "Connected")
					tIcon = icons.Check
					tStyle = bui.ButtonSuccess
					tAlwaysDuo = false
				}
				tBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:        "ai-add-provider-test",
					Label:     tLbl,
					Leading:   &tIcon,
					AlwaysDuo: tAlwaysDuo,
					Style:     tStyle,
					Disabled:  testing,
					Loading:   testing,
				})
				if !testing {
					tBtn.OnClick(func() {
						c.runAddDraftConnectionTestAsync()
					})
				}

				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					bui.BtnCancel("ai-add-provider-cancel", bui.PresetOptions{}).OnClick(closeAddProv)
					subIc := icons.Check
					bui.ActionButton("ai-add-provider-submit", theme.Tr("添加并启用", "Add & Enable"), &subIc, bui.ButtonPrimary, false).OnClick(func() {
						c.mu.RLock()
						curPreset := c.addProvPreset
						curName := c.addProvName
						curProto := c.addProvProto
						curURL := c.addProvBaseURL
						curKey := c.addProvAPIKey
						c.mu.RUnlock()
						curManaged := managedProviderPreset(curPreset) != nil
						if !curManaged && strings.TrimSpace(curURL) == "" {
							c.mu.Lock()
							c.addProvTestErr = theme.Tr("请填写接口地址", "Please enter a Base URL")
							c.mu.Unlock()
							c.requestRedraw()
						} else if _, err := c.AddProviderEntry(curPreset, curName, curProto, curURL, curKey); err != nil {
							c.mu.Lock()
							c.addProvTestErr = err.Error()
							c.mu.Unlock()
							c.requestRedraw()
						} else {
							closeAddProv()
						}
					})
				})
			})
		})
	})
}

func (c *Controller) openAddAgentModal() {
	c.mu.Lock()
	pick := model.BackendCodex
	for _, k := range c.detectedCLIAgentsLocked() {
		if !c.backendsCfg.Adapters[string(k)].Added {
			pick = k
			break
		}
	}
	opt := c.backendsCfg.Adapters[string(pick)]
	nm := strings.TrimSpace(opt.Name)
	if nm == "" {
		nm = backendLabel(pick)
	}
	st, hasSt := c.backendStatuses[pick]
	if ov, hasOv := c.statusOverrides[pick]; hasOv {
		st, hasSt = ov, true
	}
	c.addAgentModalOpen = true
	c.addAgentStep = 1
	c.addAgentKind = pick
	c.addAgentName = nm
	c.addAgentProbing = false
	c.addAgentStatus = st
	c.addAgentHasStatus = hasSt
	c.addAgentCopiedCmd = ""
	c.addAgentErr = ""
	c.addAgentShowAll = false
	c.addAgentScroll = ui.NewScrollState()
	shouldProbe := !c.mockResponder
	c.mu.Unlock()

	if shouldProbe {
		c.probeAllBackendsAsync()
	}
	c.requestRedraw()
}

func (c *Controller) runAddAgentProbeAsync() {
	c.mu.Lock()
	if c.addAgentProbing {
		c.mu.Unlock()
		return
	}
	kind := c.addAgentKind
	binPath := c.backendsCfg.Adapters[string(kind)].BinaryPath
	ov, hasOv := c.statusOverrides[kind]
	c.addAgentProbing = true
	c.addAgentErr = ""
	c.mu.Unlock()
	c.requestRedraw()

	go func() {
		var st BackendStatus
		if hasOv && strings.TrimSpace(binPath) == "" {
			st = ov
		} else {
			st = ProbeBackendWithPath(kind, binPath)
		}
		c.mu.Lock()
		c.addAgentProbing = false
		if c.addAgentKind == kind {
			c.addAgentStatus = st
			c.addAgentHasStatus = true
			// A mistyped draft path says nothing about the installed CLI.
			if st.State != BackendStateMissing || strings.TrimSpace(binPath) == "" {
				c.backendStatuses[kind] = st
			}
		}
		c.mu.Unlock()
		c.requestRedraw()
	}()
}

func (c *Controller) renderAddAgentModal(pal theme.Palette, backends model.AIBackendsConfig) {
	cUI := ui.Current()
	c.mu.RLock()
	open := c.addAgentModalOpen
	step := c.addAgentStep
	selKind := c.addAgentKind
	draftName := c.addAgentName
	probing := c.addAgentProbing
	curStatus := c.addAgentStatus
	hasCurStatus := c.addAgentHasStatus
	copiedCmd := c.addAgentCopiedCmd
	errMsg := c.addAgentErr
	showAll := c.addAgentShowAll
	isMock := c.mockResponder
	if !hasCurStatus {
		if st, ok := c.backendStatuses[selKind]; ok {
			curStatus, hasCurStatus = st, true
		} else if ov, ok := c.statusOverrides[selKind]; ok {
			curStatus, hasCurStatus = ov, true
		}
	}
	var detectedDrivers, undetectedDrivers []model.BackendKind
	if open && step <= 1 {
		for _, k := range model.AllBackends {
			if k == model.BackendBuiltin {
				continue
			}
			if c.isCLIDetectedLocked(k) {
				detectedDrivers = append(detectedDrivers, k)
			} else {
				undetectedDrivers = append(undetectedDrivers, k)
			}
		}
	}
	statuses := make(map[model.BackendKind]BackendStatus, len(c.backendStatuses)+len(c.statusOverrides))
	for k, v := range c.backendStatuses {
		statuses[k] = v
	}
	for k, v := range c.statusOverrides {
		statuses[k] = v
	}
	_, hasSelOverride := c.statusOverrides[selKind]
	c.mu.RUnlock()

	if !open {
		return
	}
	if step < 1 {
		step = 1
	}

	modalOpen := open
	title := theme.Tr("添加本机 Agent", "Add Local Agent")
	ais := pal.AISurface()
	closeAddAgent := func() {
		c.mu.Lock()
		c.addAgentModalOpen = false
		c.mu.Unlock()
		c.requestRedraw()
	}

	bui.Dialog("ai-add-agent-modal", title, &modalOpen, bui.ModalLayout{
		Width:     440,
		MaxHeight: 580,
		Centered:  true,
		OnClose:   closeAddAgent,
	}, func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(18, 20), style.Gap(14)).Children(func() {
			// Step 1: T3 Code style Agent Catalog picker -> clicking any row advances to Step 2 configuration.
			if step == 1 {
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).Children(func() {
					ui.Text(title).Style(style.FontSize(theme.FontTitle), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
					bui.IconButton(icons.Close, bui.IconButtonOptions{
						ID:      "ai-add-agent-close",
						Label:   theme.Tr("关闭", "Close"),
						Variant: bui.IconPlain,
					}).OnClick(closeAddAgent)
				})

				if len(detectedDrivers) == 0 {
					ui.Column().Key("ai-agent-none").Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space10, theme.Space12), style.Gap(theme.Space4), style.Radius(theme.RadiusMD), style.Background(ais.RailBG)).Children(func() {
						ui.Text(theme.Tr("未检测到本机 CLI Agent", "No local CLI agents detected")).
							Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text))
						ui.Text(theme.Tr("Block 通过命令行版（CLI）接入，不含桌面客户端；选择下方工具可查看安装命令。", "Block connects to CLI tools (not desktop apps). Pick an agent below to view its install command.")).
							Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
					})
				}

				drivers := detectedDrivers
				if len(detectedDrivers) == 0 || showAll {
					drivers = make([]model.BackendKind, 0, len(detectedDrivers)+len(undetectedDrivers))
					drivers = append(drivers, detectedDrivers...)
					drivers = append(drivers, undetectedDrivers...)
				}

				listMaxH := float32(360)
				if len(detectedDrivers) == 0 {
					listMaxH = 300
				}
				agentScroll := ensureScrollState(&c.addAgentScroll)
				bui.Scroll(agentScroll).Key("ai-add-agent-step1-scroll").Style(style.Width(style.Fill), style.MaxHeight(listMaxH)).Children(func() {
					cardAttrs := []style.Attr{style.Width(style.Fill), style.MinWidth(0), style.Overflow(style.Clip)}
					if !theme.GlassShellEnabled() {
						cardAttrs = append(cardAttrs, style.Radius(theme.RadiusLG), style.Background(pal.Card))
					}
					step1Card := ui.Column().Key("ai-add-agent-step1").Style(cardAttrs...)
					if theme.GlassShellEnabled() {
						bui.GroupCardSurface(step1Card)
					}
					step1Card.Children(func() {
						for _, drv := range drivers {
							k := drv
							suffix := backendProbeSuffix(k)
							alreadyAdded := backends.Adapters[string(k)].Added
							lbl := backendLabel(k)
							rowID := "ai-agent-driver-" + suffix

							st, hasSt := statuses[k]
							badge := ""
							if alreadyAdded {
								badge = theme.Tr("已添加", "Added")
							} else if hasSt {
								switch st.State {
								case BackendStateReady, BackendStateInstalled:
									ver := formatBackendVersionTag(st, true)
									if ver != "" {
										badge = ver
									} else {
										badge = theme.Tr("已就绪", "Ready")
									}
								case BackendStateUnauth:
									badge = theme.Tr("未登录", "Sign in")
								case BackendStateError:
									badge = theme.Tr("需检查", "Check")
								case BackendStateMissing:
									badge = theme.Tr("未安装", "Not installed")
								}
							} else if _, ok := resolveAutoCLIBinary(string(k)); ok {
								badge = theme.Tr("已安装", "Installed")
							} else {
								badge = theme.Tr("未安装", "Not installed")
							}

							btn := ui.ButtonBase().Key(rowID).Style(
								style.Width(style.Fill), style.MinWidth(0), style.Height(40),
								style.Padding(0, 14, 0, 14), style.Gap(10),
								style.Align(style.Center), style.Justify(style.SpaceBetween),
								style.Cursor(style.CursorPointer),
								style.Hover(style.Background(pal.Hover)),
								style.Pressed(style.Background(ais.SelectedBG)),
							).Label(lbl)
							bui.AnimateSurfaceColors(btn, style.Transparent, style.Transparent, false)
							bui.Probe(btn, rowID)
							btn.Children(func() {
								ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(theme.Space24*5)).Children(func() {
									ui.Box().Style(style.Width(28), style.Height(28), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Background(ais.CapsuleBG)).Children(func() {
										icons.Brand(k, 16, pal.Text)
									})
									ui.Text(lbl).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
								})

								ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).Children(func() {
									trailingMetaBadge(badge)
									ui.Box().Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										icons.DrawAnimated(icons.ChevronRight, 14, pal.DuoIconColors(pal.TextSecondary), false)
									})
								})
							})
							btn.OnClick(func() {
								opt := backends.Adapters[string(k)]
								nm := strings.TrimSpace(opt.Name)
								if nm == "" {
									nm = backendLabel(k)
								}
								c.mu.Lock()
								c.addAgentKind = k
								c.addAgentStep = 2
								c.addAgentName = nm
								c.addAgentStatus = statuses[k]
								_, c.addAgentHasStatus = statuses[k]
								c.addAgentCopiedCmd = ""
								c.addAgentErr = ""
								shouldProbe := !c.mockResponder
								c.mu.Unlock()
								c.requestRedraw()
								if shouldProbe {
									c.runAddAgentProbeAsync()
								}
							})
						}
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						rescanIc := icons.Refresh
						rescanBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
							ID:       "ai-add-agent-rescan",
							Label:    theme.Tr("重新扫描", "Rescan"),
							Leading:  &rescanIc,
							Style:    bui.ButtonSecondary,
							Height:   theme.HeightCompact,
							PaddingX: theme.Space10,
						})
						if !isMock {
							rescanBtn.OnClick(func() {
								c.probeAllBackendsAsync()
							})
						}
						if len(detectedDrivers) > 0 && len(undetectedDrivers) > 0 {
							toggleLbl := theme.Tr("查看全部支持", "Show All")
							if showAll {
								toggleLbl = theme.Tr("仅看已检测", "Detected Only")
							}
							bui.ActionButtonWithOptions(bui.ActionButtonOptions{
								ID:       "ai-add-agent-toggle-all",
								Label:    toggleLbl,
								Style:    bui.ButtonSecondary,
								Height:   theme.HeightCompact,
								PaddingX: theme.Space10,
							}).OnClick(func() {
								c.mu.Lock()
								c.addAgentShowAll = !c.addAgentShowAll
								c.mu.Unlock()
								c.requestRedraw()
							})
						}
					})
					bui.BtnCancel("ai-add-agent-cancel", bui.PresetOptions{}).OnClick(closeAddAgent)
				})
				return
			}

			// Step 2: environment check + display name
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.MinWidth(0)).Children(func() {
					bui.IconButton(icons.ChevronLeft, bui.IconButtonOptions{
						ID:      "ai-add-agent-back",
						Label:   theme.Tr("返回选择", "Back"),
						Tooltip: theme.Tr("返回上一步", "Back"),
						Variant: bui.IconPlain,
					}).OnClick(func() {
						c.mu.Lock()
						c.addAgentStep = 1
						c.addAgentErr = ""
						c.mu.Unlock()
						c.requestRedraw()
					})
					icons.Brand(selKind, 18, pal.Text)
					ui.Text(backendLabel(selKind)).Style(style.FontSize(theme.FontTitle), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
				bui.IconButton(icons.Close, bui.IconButtonOptions{
					ID:      "ai-add-agent-close",
					Label:   theme.Tr("关闭", "Close"),
					Variant: bui.IconPlain,
				}).OnClick(closeAddAgent)
			})

			autoBin, hasAutoBin := resolveAutoCLIBinary(string(selKind))
			installCmd, loginCmd := AgentDriverGuide(selKind)
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Gap(8), style.Radius(theme.RadiusMD), style.Background(ais.RailBG)).Children(func() {
				statusLine := theme.Tr("正在检测本机 CLI 环境…", "Checking local CLI environment…")
				var actionCmd, tag, binPath string
				if probing {
					statusLine = theme.Tr("正在检测可执行文件与登录状态…", "Verifying binary and login status…")
				} else if hasCurStatus {
					ver := formatBackendVersionTag(curStatus, true)
					switch curStatus.State {
					case BackendStateReady, BackendStateInstalled:
						statusLine = theme.Tr("已检测到可用 CLI", "CLI detected and ready")
						tag = ver
					case BackendStateUnauth:
						statusLine = theme.Tr("已检测到 CLI，请先在终端完成登录", "CLI installed; sign in via terminal")
						if loginCmd == "" && curStatus.Message != "" {
							statusLine = curStatus.Message
						}
						tag = theme.Tr("未登录", "Sign in")
						actionCmd = loginCmd
					case BackendStateUnsupported:
						statusLine = curStatus.Message
						actionCmd = installCmd
					case BackendStateError:
						if strings.TrimSpace(curStatus.Message) != "" {
							statusLine = curStatus.Message
						} else {
							statusLine = theme.Tr("CLI 检测失败，请检查安装状态或可执行路径", "CLI verification failed; check installation or path")
						}
						tag = theme.Tr("检测失败", "Failed")
						actionCmd = installCmd
					default:
						if strings.TrimSpace(curStatus.Message) != "" {
							statusLine = curStatus.Message
						} else {
							statusLine = theme.Tr("未在系统 PATH 中检测到可执行文件", "CLI not found in system PATH")
						}
						if curStatus.State == BackendStateMissing {
							tag = theme.Tr("未安装", "Missing")
						}
						actionCmd = installCmd
					}
				} else if hasAutoBin {
					statusLine = theme.Tr("已定位可执行文件", "Located binary")
					binPath = autoBin
				} else {
					statusLine = theme.Tr("未在系统 PATH 中检测到可执行文件", "CLI not found in system PATH")
					tag = theme.Tr("未安装", "Missing")
					actionCmd = installCmd
				}

				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					ic := icons.HelpCircle
					icCol := pal.TextSecondary
					if hasCurStatus && (curStatus.State == BackendStateReady || curStatus.State == BackendStateInstalled) {
						ic = icons.Check
						icCol = pal.Accent
					}
					if binPath != "" {
						ui.Row().Style(style.Gap(theme.Space8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
							icons.Draw(ic, 15, pal.DuoIconColors(icCol))
							ui.Text(statusLine).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.SingleLine(true))
						})
						pathText := ui.Text(binPath).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
						bui.Tooltip(pathText, binPath)
					} else {
						ui.Row().Style(style.Gap(theme.Space8), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(theme.Space24*5)).Children(func() {
							icons.Draw(ic, 15, pal.DuoIconColors(icCol))
							ui.Text(statusLine).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						})
						trailingMetaBadge(tag)
					}
				})

				if actionCmd != "" {
					cmdAttrs := []style.Attr{style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Padding(6, 10)}
					if theme.GlassShellEnabled() {
						g := pal.Glass(false)
						cmdAttrs = append(cmdAttrs, style.Radius(theme.RadiusListG), style.Background(g.ControlBG), style.BorderWidth(1), style.BorderColor(g.ControlBorder))
					} else {
						cmdAttrs = append(cmdAttrs, style.Radius(theme.RadiusSM), style.Background(pal.Card))
					}
					cmdRow := ui.Row().Style(cmdAttrs...)
					cmdRow.Children(func() {
						ui.Text(actionCmd).Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
						cpLbl := theme.Tr("复制", "Copy")
						cpIc := icons.Copy
						if copiedCmd == actionCmd {
							cpLbl = theme.Tr("已复制", "Copied")
							cpIc = icons.Check
						}
						cmdCopy := actionCmd
						bui.ActionButton("ai-add-agent-copy-cmd", cpLbl, &cpIc, bui.ButtonSecondary, false).OnClick(func() {
							cUI.WriteClipboard(cmdCopy)
							c.mu.Lock()
							c.addAgentCopiedCmd = cmdCopy
							c.mu.Unlock()
							c.requestRedraw()
						})
					})
				}
			})

			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(10)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(5)).Children(func() {
					ui.Text(theme.Tr("显示名称", "Display Name")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
					nm := draftName
					nmFrame, _ := bui.TextInput(&nm, bui.TextInputOptions{
						ID:          "ai-add-agent-name",
						Placeholder: backendLabel(selKind),
						Height:      theme.HeightControl,
						OnChange: func(v string) {
							c.mu.Lock()
							c.addAgentName = v
							c.mu.Unlock()
							c.requestRedraw()
						},
					})
					nmFrame.Style(style.Width(style.Fill), style.MinWidth(0), style.Radius(theme.RadiusMD))
				})
			})

			if errMsg != "" {
				ui.Box().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(8, 12), style.Radius(theme.RadiusMD), style.Background(pal.DangerSurface)).Children(func() {
					ui.Text(errMsg).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Danger))
				})
			}

			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Padding(4, 0, 0, 0), style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				reLbl := theme.Tr("重新检测", "Verify")
				if probing {
					reLbl = theme.Tr("检测中…", "Checking…")
				}
				reIc := icons.Refresh
				reBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:       "ai-add-agent-probe",
					Label:    reLbl,
					Leading:  &reIc,
					Style:    bui.ButtonSecondary,
					Disabled: probing,
					Loading:  probing,
				})
				if !probing {
					reBtn.OnClick(func() {
						c.runAddAgentProbeAsync()
					})
				}

				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					backIc := icons.ArrowLeft
					bui.ActionButton("ai-add-agent-step1-btn", theme.Tr("上一步", "Back"), &backIc, bui.ButtonSecondary, false).OnClick(func() {
						c.mu.Lock()
						c.addAgentStep = 1
						c.addAgentErr = ""
						c.mu.Unlock()
						c.requestRedraw()
					})
					subLbl := theme.Tr("添加并启用", "Add & Enable")
					if backends.Adapters[string(selKind)].Added {
						subLbl = theme.Tr("保存配置", "Save")
					}
					subIc := icons.Check
					bui.ActionButton("ai-add-agent-submit", subLbl, &subIc, bui.ButtonPrimary, false).OnClick(func() {
						c.mu.RLock()
						curName := c.addAgentName
						c.mu.RUnlock()
						hasCustomBin := strings.TrimSpace(backends.Adapters[string(selKind)].BinaryPath) != ""
						if !isMock && !hasSelOverride && !hasAutoBin && !hasCustomBin && (!hasCurStatus || curStatus.State == BackendStateMissing) {
							c.mu.Lock()
							c.addAgentErr = theme.Tr("未检测到 CLI，请先执行上方安装命令，再点「重新检测」", "CLI not found; run the install command above, then click Verify")
							c.mu.Unlock()
							c.requestRedraw()
							return
						}
						if err := c.AddAgentEntry(selKind, curName); err != nil {
							c.mu.Lock()
							c.addAgentErr = err.Error()
							c.mu.Unlock()
							c.requestRedraw()
						} else {
							closeAddAgent()
						}
					})
				})
			})
		})
	})
}

func thinkingDisplayLabel(lv string) string {
	switch lv {
	case "low":
		return "Low"
	case "medium":
		return "Medium"
	default:
		return "High"
	}
}

func (c *Controller) renderGeneralFeaturesSection(pal theme.Palette, annotCfg model.AnnotationConfig, annotOpen bool) ui.Element {
	c.mu.Lock()
	changed, needRefresh := c.ensureValidAnnotationConfigLocked()
	annotCfg = c.annotCfg
	kind := annotCfg.Backend
	if kind == "" {
		kind = model.BackendBuiltin
	}
	lbl := c.modelLabelLocked(kind, strings.TrimSpace(annotCfg.Model))
	tipGroup, tipModel := c.modelLabelPartsLocked(kind, strings.TrimSpace(annotCfg.Model))
	errTargetKind := kind
	if annotOpen && c.annotMenuBackend != "" {
		errTargetKind = c.annotMenuBackend
	}
	annotModelStatus := c.modelStatus[errTargetKind]
	canRefresh := needRefresh != "" && c.providerCfg.Enabled && !c.mockResponder && (changed || c.modelStatus[needRefresh] == "")
	c.mu.Unlock()
	if canRefresh {
		c.refreshAnnotationModelsAsync(needRefresh)
	}
	if lbl == "" {
		lbl = backendLabel(kind)
	}
	thinkLbl := thinkingDisplayLabel(annotCfg.Thinking)
	if tipModel == "" {
		tipModel = lbl
	}
	annotErr := strings.TrimPrefix(annotModelStatus, "error:")
	if annotErr == annotModelStatus {
		annotErr = ""
	}

	var trigAnchor ui.Element
	bui.SettingsGroup(theme.Tr("模型设置", "Models"), nil, func() {
		bui.SettingsRow(theme.Tr("默认模型", "Default Model"), func() {
			glassShell := theme.GlassShellEnabled()
			trigH := theme.HeightControl
			trigRad := theme.RadiusMD
			if glassShell {
				trigH = theme.HeightCompact
				trigRad = theme.RadiusPill
			}
			trigAttrs := []style.Attr{
				style.Height(trigH), style.Padding(0, theme.Space12, 0, theme.Space12), style.Gap(theme.Space8),
				style.MaxWidth(360), style.Shrink(1), style.MinWidth(0),
				style.Align(style.Center), style.Justify(style.SpaceBetween),
				style.Radius(trigRad), style.Cursor(style.CursorPointer),
			}
			ais := pal.AISurface()
			if !glassShell && !annotOpen {
				trigAttrs = append(trigAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
			}
			trig := ui.ButtonBase().Key("annotation-model-trigger").Style(trigAttrs...).Label(lbl)
			bui.RichTooltip(trig, bui.TooltipSpec{
				Placement: bui.TooltipAbove,
				Rows: []bui.TooltipRow{
					{
						LeadingBadge: tipGroup,
						Trigger:      tipModel,
						Badge:        thinkLbl,
						BadgeTone:    bui.TooltipToneAccent,
					},
				},
			})
			trigAnchor = trig
			if glassShell {
				bui.GlassControlSurface(trig, false, false, annotOpen).Style(style.Radius(theme.RadiusPill))
			} else {
				bg := ais.CapsuleBG
				if annotOpen {
					bg = settingsSelectedSurface(pal)
				}
				bui.AnimateSurfaceColors(trig, bg, style.Transparent, false)
			}
			bui.TactileCard(trig, false, false, false, false)
			trig.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				c.mu.Lock()
				c.annotMenuTriggerBox = r
				c.mu.Unlock()
				bui.RecordBounds("annotation-model-trigger", r)
			})
			trig.Children(func() {
				ui.Row().Style(style.Gap(theme.Space8), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).Children(func() {
					icons.Brand(kind, theme.IconAction, pal.Text)
					ui.Text(lbl).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
				})
				ui.Row().Style(style.Gap(theme.Space6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					trailingMetaBadge(thinkLbl)
					chev := icons.ChevronDown
					if annotOpen {
						chev = icons.ChevronUp
					}
					icons.DrawAnimated(chev, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), annotOpen)
				})
			})
			trig.OnClick(func() {
				c.mu.Lock()
				c.annotMenuOpen = !c.annotMenuOpen
				nextOpen := c.annotMenuOpen
				if nextOpen {
					c.annotMenuSearch = ""
					_, _ = c.ensureValidAnnotationConfigLocked()
					if c.annotCfg.Backend != "" {
						c.annotMenuBackend = c.annotCfg.Backend
					} else {
						c.annotMenuBackend = c.latestAvailableBackendLocked()
					}
				}
				targetKind := c.annotMenuBackend
				c.mu.Unlock()
				c.requestRedraw()
				if nextOpen {
					c.refreshAnnotationModelsAsync(targetKind)
				}
			})
		})

		if annotErr != "" {
			ui.Text(annotErr).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
		}

		c.renderDeepAISettingRow()
	})
	return trigAnchor
}

func (c *Controller) renderAnnotationModelPopover(pal theme.Palette, recognized []model.BackendKind, backends model.AIBackendsConfig, anchor ui.Element) {
	cUI := ui.Current()
	c.mu.RLock()
	trigger := c.annotMenuTriggerBox
	activeKind := c.annotMenuBackend
	annotCfg := c.annotCfg
	query := strings.TrimSpace(c.annotMenuSearch)
	configuredOrder := c.configuredBackendsLocked()
	normPrimary := normalizeProviderConfig(c.providerCfg).Provider
	if activeKind == "" || !slices.Contains(configuredOrder, activeKind) {
		if slices.Contains(configuredOrder, annotCfg.Backend) {
			activeKind = annotCfg.Backend
		} else if len(configuredOrder) > 0 {
			activeKind = configuredOrder[0]
		} else {
			activeKind = model.BackendBuiltin
		}
	}
	choices := append([]ModelOption(nil), c.backendModels[activeKind]...)
	status := c.modelStatus[activeKind]
	c.mu.RUnlock()
	_ = recognized
	_ = backends

	winW, winH := bui.WindowSize(cUI)
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{X: max(winW-220, 16), Y: max(winH-120, 80), W: 180, H: 34}
	}

	isMultiBackend := len(configuredOrder) > 1
	popW := min(float32(316), max(winW-16, 260))
	if isMultiBackend {
		popW = min(float32(364), max(winW-16, 260))
	}
	showLeftRail := isMultiBackend && popW >= 340
	targetH := float32(296)
	spec := bui.PlaceAbove(trigger).WithAlignX(bui.AlignX{Kind: bui.AlignRight}).WithGap(6).WithMargin(8)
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

	searchH := float32(38)
	if showLeftRail {
		searchH = 40
	}
	topRailH := float32(0)
	if isMultiBackend && !showLeftRail {
		topRailH = 40
	}
	footerH := theme.HeightCompact + theme.Space6*2 + sepW
	listViewportNoSearch := max(popH-footerH-topRailH, 64)
	allContentH := estimateModelListHeight(choices, theme.HeightControl, theme.Space2, theme.Space6, distinctModelGroups(choices) >= 2)
	showSearch := true // keeps the refresh button reachable even for short lists
	_ = allContentH
	scrollH := listViewportNoSearch
	if showSearch {
		scrollH = max(listViewportNoSearch-searchH, 64)
	}

	annotScroll := ensureScrollState(&c.annotMenuScroll)
	renderBackendBtn := func(bk model.BackendKind) {
		id := "annotation-backend-" + backendProbeSuffix(bk)
		sel := bk == activeKind
		btnRad := theme.RadiusMD
		if glassShell {
			btnRad = theme.RadiusListG
		}
		btnAttrs := []style.Attr{
			style.Width(theme.HeightControl), style.Height(theme.HeightControl), style.NoShrink(true),
			style.Align(style.Center), style.Justify(style.Center), style.Radius(btnRad), style.Cursor(style.CursorPointer),
		}
		if !sel {
			btnAttrs = append(btnAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
		}
		btn := ui.ButtonBase().Key(id).Style(btnAttrs...).Label(backendLabel(bk))
		bui.Tooltip(btn, backendLabel(bk))
		if glassShell && sel {
			bui.GlassListSelectedSurface(btn)
		} else {
			bg := style.Transparent
			if sel {
				bg = ais.SelectedBG
			}
			bui.AnimateSurfaceColors(btn, bg, style.Transparent, false)
		}
		bui.TactileButton(btn, false, false, false)
		bui.Probe(btn, id)
		btn.Children(func() {
			icCol := pal.TextSecondary
			if sel {
				icCol = pal.Text
			}
			icons.Brand(bk, theme.IconAction, icCol)
		})
		btn.OnClick(func() {
			c.mu.Lock()
			c.annotMenuBackend = bk
			c.annotMenuSearch = ""
			annotScroll.ScrollTo(0, 0)
			c.mu.Unlock()
			c.requestRedraw()
			c.refreshAnnotationModelsAsync(bk)
		})
	}

	bui.FloatingMenuPanel(bui.FloatingMenuPanelOptions{
		ID:            "annotation-model-menu",
		Spec:          spec,
		Width:         popW,
		EstHeight:     targetH,
		MaxHeightCap:  targetH,
		NoPadding:     true,
		FixedHeight:   true,
		DisableMotion: bui.IsProbeEnabled(),
		OnClose: func() {
			c.mu.Lock()
			c.annotMenuOpen = false
			c.mu.Unlock()
			c.requestRedraw()
		},
	}, func(panel ui.Element, _ bui.FloatingMenuLayout) {
		panel.Children(func() {
			ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
				// 1. Left full-height rail (only when multiple backends are configured).
				if showLeftRail {
					railAttrs := []style.Attr{style.Width(44), style.NoShrink(true), style.Padding(theme.Space4, theme.Space6, theme.Space6, theme.Space6), style.Gap(theme.Space4), style.Align(style.Center), style.BorderColor(sepCol), style.BorderWidth(0, sepW, 0, 0)}
					if !glassShell {
						railAttrs = append(railAttrs, style.Background(ais.RailBG))
					}
					rail := ui.Column().Style(railAttrs...)
					rail.Children(func() {
						for _, b := range configuredOrder {
							renderBackendBtn(b)
						}
					})
				}

				// 2. Main column: optional narrow top rail + optional search + model list + bottom thinking bar.
				annotCol := ui.Column().Style(style.Grow(1), style.MinWidth(0))
				annotCursor := &c.annotMenuCursor
				bui.ObserveMenuPointer(annotCol, annotCursor)
				annotCache := &c.annotFilterCache
				filterAnnotChoices := func(rawQ string) []indexedAnnotChoice {
					q := strings.TrimSpace(rawQ)
					mh := hashModelOptions64(choices)
					if annotCache.valid && annotCache.query == q && annotCache.count == len(choices) && annotCache.hash == mh {
						return annotCache.filtered
					}
					var out []indexedAnnotChoice
					for idx, m := range choices {
						if q == "" {
							out = append(out, indexedAnnotChoice{idx: idx, opt: m})
						} else if sc, ok := fuzzy.Score(q, []string{m.Label, m.Value}, []string{m.Group}, true); ok {
							out = append(out, indexedAnnotChoice{idx: idx, opt: m, score: sc})
						}
					}
					if q != "" {
						sort.SliceStable(out, func(i, j int) bool {
							return out[i].score > out[j].score
						})
					}
					*annotCache = annotFilterCache{
						valid: true, query: q, count: len(choices), hash: mh, filtered: out,
					}
					return out
				}
				filteredAnnot := filterAnnotChoices(query)
				if *annotCursor >= len(filteredAnnot) {
					*annotCursor = len(filteredAnnot) - 1
				}
				annotCol.Children(func() {
					if isMultiBackend && !showLeftRail {
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(topRailH), style.Padding(0, theme.Space6, 0, theme.Space6), style.Gap(theme.Space4), style.Align(style.Center), style.BorderColor(sepCol), style.BorderWidth(0, 0, sepW, 0)).Children(func() {
							for _, b := range configuredOrder {
								renderBackendBtn(b)
							}
						})
					}

					if showSearch {
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(searchH), style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space8), style.Align(style.Center), style.BorderColor(sepCol), style.BorderWidth(0, 0, sepW, 0)).Children(func() {
							icons.Draw(icons.FindSearch, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
							c.mu.Lock()
							if c.annotSearchSig == nil || c.annotSearchSig.Peek() != c.annotMenuSearch {
								c.annotSearchSig = ui.NewSignal(c.annotMenuSearch)
							}
							annotSig := c.annotSearchSig
							c.mu.Unlock()
							in := ui.TextInputBase(annotSig)
							in.Placeholder(theme.Tr("搜索模型…", "Search models…"))
							in.Key("annotation-model-search").
								Style(style.Grow(1), style.MinWidth(0), style.Height(28), style.Padding(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.CaretWidth(2), style.PlaceholderColor(pal.Placeholder)).
								Ref(&c.annotSearchHandle).AutoFocus()
							bui.InputEditMenu(in.Element)
							bui.Probe(in.Element, "annotation-model-search")
							in.OnChange(func() {
								*annotCursor = 0
								annotScroll.ScrollTo(0, 0)
								c.mu.Lock()
								c.annotMenuSearch = annotSig.Peek()
								c.mu.Unlock()
								c.requestRedraw()
							})
							in.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
								switch k.Key {
								case ui.KeyEscape:
									c.mu.Lock()
									c.annotMenuOpen = false
									c.mu.Unlock()
									c.requestRedraw()
									return true
								case ui.KeyDown:
									if len(filteredAnnot) > 0 {
										*annotCursor = (*annotCursor + 1 + len(filteredAnnot)) % len(filteredAnnot)
										c.requestRedraw()
									}
									return true
								case ui.KeyUp:
									if len(filteredAnnot) > 0 {
										if *annotCursor <= 0 {
											*annotCursor = len(filteredAnnot) - 1
										} else {
											*annotCursor--
										}
										c.requestRedraw()
									}
									return true
								case ui.KeyEnter:
									if *annotCursor >= 0 && *annotCursor < len(filteredAnnot) {
										pickVal := filteredAnnot[*annotCursor].opt.Value
										c.mu.Lock()
										next := c.annotCfg
										next.Backend = activeKind
										if activeKind == model.BackendBuiltin {
											if prov, _ := splitProviderModelRef(pickVal); prov != "" {
												next.Provider = prov
											} else if np := normalizeProviderConfig(c.providerCfg).Provider; np != "" {
												next.Provider = np
											}
										} else {
											next.Provider = ""
										}
										next.Model = pickVal
										_ = c.saveAnnotationConfigLocked(next)
										c.annotMenuOpen = false
										c.mu.Unlock()
										c.requestRedraw()
										return true
									}
								}
								return false
							}))
							isAnnotLoading := status == "loading"
							annotRefTip := theme.Tr("刷新模型列表", "Refresh models")
							if isAnnotLoading {
								annotRefTip = theme.Tr("正在刷新模型…", "Refreshing models…")
							}
							annotRefBtn := bui.IconButton(icons.Refresh, bui.IconButtonOptions{
								ID:       "annotation-model-refresh",
								Label:    annotRefTip,
								Tooltip:  annotRefTip,
								Variant:  bui.IconPlain,
								Size:     26,
								IconSize: theme.IconInline,
								Loading:  isAnnotLoading,
							})
							if !isAnnotLoading {
								annotRefBtn.OnClick(func() {
									c.forceRefreshAnnotationModelsAsync(activeKind)
								})
							}
						})
					}

					models := bui.Scroll(annotScroll).Key("annotation-model-list").
						Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(theme.Space6, theme.Space6, theme.Space8, theme.Space6), style.Gap(theme.Space2))
					bui.ScrollEdgeFade(models, annotScroll, scrollH)
					models.Children(func() {
						emptyAnnotH := max(scrollH-theme.Space6-theme.Space8-2, 48)
						if len(configuredOrder) == 0 {
							ui.Column().Style(style.Width(style.Fill), style.Height(emptyAnnotH), style.Align(style.Center), style.Justify(style.Center), style.Padding(theme.Space12)).Children(func() {
								ui.Text(theme.Tr("暂无已配置供应商", "No configured providers")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
							})
							return
						}
						if len(filteredAnnot) == 0 {
							msg := theme.Tr("暂无可选模型", "No models available")
							if status == "loading" {
								msg = theme.Tr("正在获取模型…", "Loading models…")
							} else if query != "" && len(choices) > 0 {
								msg = theme.Tr("无匹配模型", "No matching models")
							} else if strings.HasPrefix(status, "error:") {
								msg = theme.Tr("无法获取模型", "Models unavailable")
							}
							ui.Column().Style(style.Width(style.Fill), style.Height(emptyAnnotH), style.Align(style.Center), style.Justify(style.Center), style.Padding(theme.Space12)).Children(func() {
								ui.Text(msg).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
							})
							return
						}

						filteredOpts := make([]ModelOption, len(filteredAnnot))
						for i, entry := range filteredAnnot {
							filteredOpts[i] = entry.opt
						}
						showGroupHeaders := distinctModelGroups(filteredOpts) >= 2
						lastGroup := ""
						for pos, entry := range filteredAnnot {
							if showGroupHeaders {
								if group := strings.TrimSpace(entry.opt.Group); group != "" && group != lastGroup {
									lastGroup = group
									renderModelGroupHeader(pal, fmt.Sprintf("annotation-model-grp-%d-%s", pos, group), group, pos == 0, theme.Space10)
								}
							}

							idx, opt := entry.idx, entry.opt
							isAct := annotCfg.Backend == activeKind && isModelOptionSelected(activeKind, annotCfg.Model, annotCfg.Provider, normPrimary, opt.Value, choices...)
							highlighted := pos == *annotCursor
							rowID := fmt.Sprintf("annotation-model-%d", idx)
							rowRad := theme.RadiusMD
							if glassShell {
								rowRad = theme.RadiusListG
							}
							rowAttrs := []style.Attr{
								style.Width(style.Fill), style.MinWidth(0), style.Height(theme.HeightControl),
								style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space8),
								style.Align(style.Center), style.Radius(rowRad), style.Cursor(style.CursorPointer),
								probeSafeTransition(bui.CascadeItemTransition(pos, false)),
							}
							if !isAct {
								rowAttrs = append(rowAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
							}
							row := ui.ButtonBase().Key(rowID).Style(rowAttrs...).Label(opt.Label)
							if needsModelLabelTooltip(opt.Label) {
								bui.Tooltip(row, opt.Label)
							}
							bui.RevealOnHighlight(row, highlighted)
							if glassShell && isAct {
								bui.GlassListSelectedSurface(row)
							} else {
								bg := style.Transparent
								if isAct {
									bg = ais.SelectedBG
								} else if highlighted {
									bg = ais.HoverBG
								}
								bui.AnimateSurfaceColors(row, bg, style.Transparent, false)
							}
							bui.TactileCard(row, highlighted, false, false, false)
							bui.Probe(row, rowID)
							row.Children(func() {
								fw := theme.WeightRegular
								if isAct {
									fw = theme.WeightControl
								}
								var marks [][2]int
								if query != "" {
									marks = fuzzy.HighlightRanges(opt.Label, query)
								}
								bui.HighlightedTextMiddle(opt.Label, marks, theme.FontBody, fw, pal.Text, pal.SearchHighlight).Style(style.Grow(1), style.MinWidth(0))
								if isAct {
									ui.Box().Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										icons.DrawAnimated(icons.Check, theme.IconInline, pal.MinimalIconColors(pal.Text), isAct)
									})
								}
							})
							optVal := opt.Value
							row.OnClick(func() {
								c.mu.Lock()
								next := c.annotCfg
								next.Backend = activeKind
								if activeKind == model.BackendBuiltin {
									if prov, _ := splitProviderModelRef(optVal); prov != "" {
										next.Provider = prov
									} else if np := normalizeProviderConfig(c.providerCfg).Provider; np != "" {
										next.Provider = np
									}
								} else {
									next.Provider = ""
								}
								next.Model = optVal
								_ = c.saveAnnotationConfigLocked(next)
								c.annotMenuOpen = false
								c.mu.Unlock()
								c.requestRedraw()
							})
						}
					})

					// 3. Bottom thinking level bar (full-width hairline top border + icon + 3 equal buttons).
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space6), style.Gap(theme.Space6), style.Align(style.Center), style.BorderColor(sepCol), style.BorderWidth(sepW, 0, 0, 0)).Children(func() {
						thinkTip := ui.Box().Style(style.Width(theme.HeightCompact), style.Height(theme.HeightCompact), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
						bui.Tooltip(thinkTip, theme.Tr("思考强度", "Thinking Level"))
						thinkTip.Children(func() {
							icons.Draw(icons.ToolThink, theme.IconInline, pal.DuoIconColors(pal.TextSecondary))
						})
						ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space4), style.Align(style.Center)).Children(func() {
							for _, lv := range []struct{ id, label string }{
								{"low", "Low"},
								{"medium", "Medium"},
								{"high", "High"},
							} {
								level := lv.id
								isAct := annotCfg.Thinking == level || (annotCfg.Thinking == "" && level == "high")
								btnID := "annotation-thinking-" + level
								btnRad := theme.RadiusMD
								if glassShell {
									btnRad = theme.RadiusListG
								}
								btnAttrs := []style.Attr{
									style.Grow(1), style.MinWidth(0), style.Height(theme.HeightCompact),
									style.Align(style.Center), style.Justify(style.Center),
									style.Radius(btnRad), style.Cursor(style.CursorPointer),
								}
								if !isAct {
									btnAttrs = append(btnAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
								}
								btn := ui.ButtonBase().Key(btnID).Style(btnAttrs...).Label(lv.label)
								if glassShell && isAct {
									bui.GlassListSelectedSurface(btn)
								} else {
									bg := style.Transparent
									if isAct {
										bg = ais.SelectedBG
									}
									bui.AnimateSurfaceColors(btn, bg, style.Transparent, false)
								}
								bui.TactileButton(btn, false, false, false)
								bui.Probe(btn, btnID)
								btn.Children(func() {
									col := pal.TextSecondary
									fw := theme.WeightRegular
									if isAct {
										col, fw = pal.Text, theme.WeightControl
									}
									ui.Text(lv.label).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(fw)), style.TextColor(col), style.SingleLine(true))
								})
								btn.OnClick(func() {
									c.mu.Lock()
									next := c.annotCfg
									next.Thinking = level
									_ = c.saveAnnotationConfigLocked(next)
									c.mu.Unlock()
									c.requestRedraw()
								})
							}
						})
					})
				})
			})
		})
	})
}

func (c *Controller) runProviderConnectionTestAsync(provID string) {
	c.mu.Lock()
	if c.settingsTesting {
		c.mu.Unlock()
		return
	}
	c.settingsTesting = true
	c.settingsTestingProv = provID
	c.settingsTestOK = false
	c.settingsTestErr = ""
	c.mu.Unlock()
	c.requestRedraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cfg := c.ProviderConfig()
		entries := orderedProviderEntries(cfg)
		for _, e := range entries {
			if e.ID == provID {
				cfg.Enabled = true
				cfg.Provider = e.ID
				cfg.Protocol = e.Protocol
				cfg.BaseURL = e.BaseURL
				cfg.APIKey = e.APIKey
				cfg.Model = e.Model
				break
			}
		}
		err := testBuiltinConnection(ctx, cfg)
		c.mu.Lock()
		c.settingsTesting = false
		if err != nil {
			c.settingsTestOK = false
			c.settingsTestErr = err.Error()
		} else {
			c.settingsTestOK = true
			c.settingsTestErr = ""
		}
		c.mu.Unlock()
		if err == nil {
			c.forceRefreshModelsAsync(model.BackendBuiltin)
		}
		c.requestRedraw()
	}()
}

func (c *Controller) runAddDraftConnectionTestAsync() {
	c.mu.Lock()
	if c.addProvTesting {
		c.mu.Unlock()
		return
	}
	c.addProvTesting = true
	c.addProvTestOK = false
	c.addProvTestErr = ""
	draft := model.AIProviderConfig{
		Enabled:  true,
		Provider: c.addProvPreset,
		Protocol: c.addProvProto,
		BaseURL:  c.addProvBaseURL,
		APIKey:   c.addProvAPIKey,
	}
	c.mu.Unlock()
	c.requestRedraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := testBuiltinConnection(ctx, draft)
		c.mu.Lock()
		c.addProvTesting = false
		if err != nil {
			c.addProvTestOK = false
			c.addProvTestErr = err.Error()
		} else {
			c.addProvTestOK = true
			c.addProvTestErr = ""
		}
		c.mu.Unlock()
		c.requestRedraw()
	}()
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func removeString(list []string, target string) []string {
	out := list[:0]
	for _, s := range list {
		if s != target {
			out = append(out, s)
		}
	}
	return out
}

func boolToBorder(v bool) float32 {
	if v {
		return 1
	}
	return 0
}

// probeSafeTransition keeps Scheme B enter/exit physics in normal app runs while
// settling layout transitions immediately when layout probes are active so
// frame-0 TargetBounds/TargetCenter probes match hit-test coordinates.
func probeSafeTransition(tr style.Attr) style.Attr {
	if bui.IsProbeEnabled() {
		return style.Attr{}
	}
	return tr
}

func renderSkinAIIndicator(pal theme.Palette, spec *theme.ThemeSkinAIIndicator, streaming bool, glintProg float32) {
	cUI := ui.Current()
	if spec == nil {
		return
	}
	accent := pal.Accent
	if strings.TrimSpace(spec.Accent) != "" {
		if c, err := theme.ParseHexColor(spec.Accent); err == nil {
			accent = c
		}
	}
	label := strings.TrimSpace(spec.Label.Resolve(string(theme.Language())))
	if label == "" {
		if streaming {
			label = theme.Tr("生成中", "Generating")
		} else {
			label = theme.Tr("已完成", "Ready")
		}
	}
	opacity := float32(1)
	if !streaming && glintProg > 0 {
		opacity = max(1-glintProg, 0)
		if !cUI.Preferences().ReduceMotion {
			bui.ScheduleInvalidate(16 * time.Millisecond)
		} else if glintProg < 1 {
			remMs := max(int64(float32(1300)*(1-glintProg))+20, 20)
			bui.ScheduleInvalidate(time.Duration(remMs) * time.Millisecond)
		}
	}
	ais := pal.AISurface()
	// TODO(mygo 1.0): .Background(ais.WellBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Row().Key("ai-skin-indicator").Style(style.Width(style.Fill), style.Height(36), style.Padding(0, theme.Space12, 0, theme.Space12), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Radius(theme.RadiusMD), style.Background(ais.WellBG))
	card.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 4 || r.H <= 4 || p.Preferences().ReduceMotion {
			return
		}
		if streaming {
			const periodMs int64 = 1800
			phase := float32(p.Now().UnixMilli()%periodMs) / float32(periodMs)
			sweepX := r.X + (r.W * phase)
			barW := min(r.W*0.35, 96)
			x := max(r.X+1, sweepX-barW/2)
			w := max(min(barW, r.X+r.W-1-x), 0)
			if w > 0 {
				p.Fill(ui.Rect{X: x, Y: r.Y + r.H - 2, W: w, H: 1.5}, accent.Alpha(0.65), 1)
			}
			p.AnimationFrameRate(60)
		} else if glintProg > 0 {
			p.Border(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, accent.Alpha(0.75*opacity), 1.5, theme.RadiusMD)
		}
	})
	card.Children(func() {
		ui.Row().Key("ai-skin-indicator-left").Style(style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
			// TODO(mygo 1.0): .Background(accent.Alpha(opacity)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key("ai-skin-indicator-dot").Style(style.Width(7), style.Height(7), style.Radius(theme.RadiusPill), style.Background(accent.Alpha(opacity)))
			// TODO(mygo 1.0): .TextColor(pal.Text.Alpha(opacity)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text.Alpha(opacity)), style.SingleLine(true))
		})
	})
}
