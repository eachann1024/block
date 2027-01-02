package ai

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"block/assets"
	"block/internal/files"
	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"

	"github.com/egoist/mygo/ui"
)

var (
	aiSleepingDark = sync.OnceValue(func() ui.ImageSource {
		data, _ := assets.Read("mascot/ai-sleeping-dark.webp")
		img, _ := ui.DecodeImage(data)
		return img
	})
	aiSleepingLight = sync.OnceValue(func() ui.ImageSource {
		data, _ := assets.Read("mascot/ai-sleeping-light.webp")
		img, _ := ui.DecodeImage(data)
		return img
	})
)

// PanelRenderOptions customizes how RenderPanelWithOptions draws the AI panel
// when hosted inside a floating glass overlay (e.g. over fullscreen MindMap).
type PanelRenderOptions struct {
	RenderTabs    func(title string) bool
	FloatingGlass bool   // render translucent glass chrome even when the outer shell is solid
	OnClose       func() // overlays supply their own close action and omit fullscreen
	CloseShortcut string // optional tooltip shortcut for the close button
}

func (c *Controller) panelGlassStyle() bool {
	return theme.GlassShellEnabled() || c.glassOverlayMode
}

// RenderPanel renders the complete AI assistant side/fullscreen panel.
func (c *Controller) RenderPanel(cUI *ui.Context) {
	c.RenderPanelWithOptions(cUI, PanelRenderOptions{})
}

// RenderPanelWithOptions renders the AI assistant panel with optional floating-glass
// overlay styling and close callback.
func (c *Controller) RenderPanelWithOptions(cUI *ui.Context, opts PanelRenderOptions) {
	prevGlassOverlay := c.glassOverlayMode
	c.glassOverlayMode = opts.FloatingGlass
	defer func() { c.glassOverlayMode = prevGlassOverlay }()
	c.mu.Lock()
	if !c.providerCfg.Enabled {
		c.mu.Unlock()
		return
	}
	c.services = cUI.Services()
	shouldProbe := !c.panelProbedOnce && !c.mockResponder
	c.mu.Unlock()
	if shouldProbe {
		c.PrewarmModelsAsync()
	}

	c.refreshPickerIfNeeded()
	c.flushPendingClipboard(cUI.Services())

	// Also covers launch, notebook switches and a panel left open across the limit.
	c.mu.Lock()
	c.rotateIdleConversationLocked()
	c.mu.Unlock()

	pal := theme.Ocean()
	c.mu.RLock()
	fullscreen := c.open && c.fullscreen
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
	_, winH := cUI.Size()
	centered := fullscreen && !hasMessages && !streaming && !blocked && winH >= 680
	c.mu.Lock()
	c.emptyCentered = centered
	c.mu.Unlock()

	glassShell := c.panelGlassStyle()
	panel := ui.Column(cUI.Key("ai-chat-panel")).Bind(&c.panelHandle).FillHeight().TextColor(pal.Text)
	if !glassShell {
		panel.Background(pal.Paper)
	}
	if fullscreen {
		panel.FillWidth().Grow(1)
	} else {
		panel.Width(panelW).Shrink(0)
	}
	if b := panel.Bounds(); b.W > 0 {
		c.mu.Lock()
		c.panelBox = b
		c.mu.Unlock()
	}
	bui.Probe(panel, "ai-chat-panel")
	chrome := ensureStreamChrome(panel)

	floatingComposer := glassShell && !theme.GlassUsesOpaqueSurface(cUI.Preferences()) && !centered
	panel.Children(func() {
		c.renderPanelHeader(cUI, pal, fullscreen, blocked, panelW, opts)

		if blocked {
			c.DismissComposerPicker()
			c.renderBlockedCover(cUI, pal, fullscreen, provCfg.Enabled)
			return
		}

		c.renderMessageStream(cUI, pal, fullscreen, chrome)
		if glassShell && !opts.FloatingGlass && !theme.GlassUsesOpaqueSurface(cUI.Preferences()) && c.messagesScroll.Y > theme.Space2 {
			bui.GlassTopScrollEdge(cUI, "ai-header-scroll-edge", pal.Glass(false).SlabBG)
		}
		if floatingComposer {
			dock := ui.Column(cUI.Key("ai-composer-dock")).Absolute().Bottom(0).Left(0).Right(0).ZIndex(5).PassThrough()
			dock.Children(func() {
				c.renderPicker(cUI, pal, fullscreen, false)
				dockBase := ui.Column(cUI.Key("ai-composer-dock-base")).FillWidth().PassThrough()
				if h := dockBase.LayoutBounds().H; h > 0 {
					c.mu.Lock()
					changed := math.Abs(float64(h-c.composerDockH)) > 0.5
					c.composerDockH = h
					c.mu.Unlock()
					if changed {
						c.requestRedraw()
					}
				}
				dockBase.Children(func() {
					c.renderTurnError(cUI, pal, fullscreen)
					c.renderDeferredDraftBanner(cUI, pal, fullscreen)
					c.renderComposerArea(cUI, pal, fullscreen, panelW, centered)
				})
			})
		} else {
			c.mu.Lock()
			c.composerDockH = 0
			c.mu.Unlock()
			c.renderTurnError(cUI, pal, fullscreen)
			c.renderDeferredDraftBanner(cUI, pal, fullscreen)
			if !centered {
				c.renderPicker(cUI, pal, fullscreen, false)
			}
			c.renderComposerArea(cUI, pal, fullscreen, panelW, centered)
		}
		tail := ui.Column(cUI.Key("ai-composer-tail")).FillWidth().MinHeight(0)
		if centered {
			tail.Grow(1)
		} else {
			tail.Height(0)
		}
		tail.Children(func() {
			if centered {
				c.renderPicker(cUI, pal, fullscreen, true)
			}
		})
	})

	c.renderAttachmentLightbox(cUI)
}

func (c *Controller) renderPanelHeader(cUI *ui.Context, pal theme.Palette, fullscreen bool, blocked bool, panelW float32, opts PanelRenderOptions) {
	c.mu.RLock()
	pluginMode := c.isCurrentPluginModeLocked()
	title := theme.Tr("新对话", "New chat")
	if conv := c.findConvLocked(c.currentID); conv != nil {
		title = displayConversationTitle(*conv)
	} else if pluginMode {
		title = theme.Tr("创建插件", "Create plugin")
	}
	histOpen := c.historyOpen
	c.mu.RUnlock()

	glassShell := c.panelGlassStyle()
	header := bui.DockHeaderGlass(cUI, "ai-header", !blocked && !theme.GlassUsesOpaqueSurface(cUI.Preferences()), fullscreen, glassShell)

	var histAnchor ui.Element
	renderHeaderButtons := func() {
		btnSize := float32(0)
		btnRad := float32(0)
		if glassShell {
			btnSize = theme.GlassCapsuleBtnSize
			btnRad = theme.RadiusPill
		}
		if !blocked {
			newBtn := bui.IconButton(cUI, icons.AiPlus, bui.IconButtonOptions{
				ID:      "ai-new-chat",
				Label:   theme.Tr("新对话", "New chat"),
				Tooltip: theme.Tr("新对话", "New chat"),
				Size:    btnSize,
				Radius:  btnRad,
			})
			if newBtn.Clicked() {
				c.NewConversation()
			}
		}

		if !blocked {
			histBtn := bui.IconButton(cUI, icons.History, bui.IconButtonOptions{
				ID:      "ai-history-toggle",
				Label:   theme.Tr("对话历史", "Chat history"),
				Tooltip: theme.Tr("对话历史", "Chat history"),
				Active:  histOpen,
				Size:    btnSize,
				Radius:  btnRad,
			})
			histAnchor = histBtn
			if b := histBtn.Bounds(); b.W > 0 {
				c.mu.Lock()
				c.histTriggerBox = b
				c.mu.Unlock()
			}
			if histBtn.Clicked() {
				c.mu.Lock()
				c.historyOpen = !c.historyOpen
				if c.historyOpen {
					c.deckOpen = false
					c.pickerDismissed = true
				}
				c.mu.Unlock()
			}
		}

		closeID, closeTip := "ai-panel-close", theme.Tr("收起 AI", "Close AI panel")
		if opts.OnClose != nil {
			closeID, closeTip = "ai-overlay-close", theme.Tr("关闭面板", "Close panel")
		} else {
			fsIcon := icons.WindowMax
			fsTip := theme.Tr("全屏", "Fullscreen")
			if fullscreen {
				fsIcon = icons.WindowRestore
				fsTip = theme.Tr("返回侧栏", "Back to sidebar")
			}
			fsBtn := bui.IconButton(cUI, fsIcon, bui.IconButtonOptions{
				ID:      "ai-fullscreen-toggle",
				Label:   fsTip,
				Tooltip: fsTip,
				Active:  fullscreen,
				Size:    btnSize,
				Radius:  btnRad,
			})
			if fsBtn.Clicked() {
				c.ToggleFullscreen()
			}
		}

		// The titlebar toggle can move into the tools drawer or yield to Find.
		closeBtn := bui.IconButton(cUI, icons.Close, bui.IconButtonOptions{
			ID:       closeID,
			Label:    closeTip,
			Tooltip:  closeTip,
			Shortcut: bui.FormatShortcutDisplay(opts.CloseShortcut),
			Size:     btnSize,
			Radius:   btnRad,
		})
		if closeBtn.Clicked() {
			if opts.OnClose != nil {
				opts.OnClose()
			} else {
				c.SetOpen(false)
			}
		}
	}
	header.Children(func() {
		if fullscreen || opts.RenderTabs == nil || !opts.RenderTabs(title) {
			if pluginMode {
				icons.Draw(cUI.Key("ai-header-plugin-icon"), icons.Sparkles, theme.IconAction, pal.DuoIconColors(pal.Accent)).Shrink(0)
			}
			bui.DockTitle(cUI.Key("ai-header-title"), title, fullscreen)
			ui.Spacer(cUI.Key("ai-header-spacer"))
		}

		if glassShell {
			capRow := bui.GlassCapsuleSurface(
				ui.Row(cUI.Key("ai-header-capsule")).Shrink(0).PaddingX(theme.Space4).Gap(theme.Space2).AlignItems(ui.Center),
			)
			capRow.Children(renderHeaderButtons)
		} else {
			renderHeaderButtons()
		}
	})

	if !blocked && histAnchor.Valid() {
		c.renderHistoryPopover(cUI, pal, histAnchor, fullscreen, panelW)
	}
}

func (c *Controller) renderHistoryPopover(cUI *ui.Context, pal theme.Palette, anchor ui.Element, fullscreen bool, panelW float32) {
	c.mu.RLock()
	if !c.historyOpen {
		c.mu.RUnlock()
		return
	}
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

	winW, winH := cUI.Size()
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
	glassShell := c.panelGlassStyle()
	headerH, inset, buttonSize := theme.DockHeaderHeight, theme.Space8, theme.ChromeBoxSize
	if fullscreen {
		headerH = theme.TitleBarHeight
	}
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
	spec := bui.PlaceBelow(trigger).InGlassCapsule().WithAlignX(bui.AlignX{Kind: bui.AlignRight})
	if !fullscreen {
		// Docked panel: keep the card inside the panel instead of spilling onto the paper.
		spec = spec.WithViewport(panelBox)
		menuW = min(menuW, max(panelBox.W-2*spec.Margin, 1))
	}
	rowH, menuPad := theme.HeightControl, theme.MenuPadding
	estH := float32(44)
	if len(convs) > 0 {
		estH = float32(len(convs))*rowH + float32(max(len(convs)-1, 0))*theme.Space2 + menuPad*2 + 2
	}

	closeHistory := func() {
		c.mu.Lock()
		c.historyOpen = false
		c.mu.Unlock()
	}
	renderHistoryBody := func(panel ui.Element, innerH float32) {
		if panel.OverlayShortcut(0, ui.KeyEscape) && !cUI.ShortcutRepeated() {
			closeHistory()
			c.composerHandle.Focus(cUI)
		}
		panel.Padding(menuPad).Gap(theme.Space2)
		type histMenuCursorKey struct{}
		histCursor := ui.Local(panel, histMenuCursorKey{}, func() int { return -1 })
		bui.ObserveMenuPointer(cUI, panel, histCursor)
		if len(convs) > 0 {
			if *histCursor >= len(convs) {
				*histCursor = len(convs) - 1
			}
			down := panel.OverlayShortcut(0, ui.KeyDown)
			right := panel.OverlayShortcut(0, ui.KeyRight)
			up := panel.OverlayShortcut(0, ui.KeyUp)
			left := panel.OverlayShortcut(0, ui.KeyLeft)
			enter := panel.OverlayShortcut(0, ui.KeyEnter)
			switch {
			case down || right:
				*histCursor = (*histCursor + 1 + len(convs)) % len(convs)
			case up || left:
				if *histCursor < 0 {
					*histCursor = len(convs) - 1
				} else {
					*histCursor = (*histCursor - 1 + len(convs)) % len(convs)
				}
			case enter && *histCursor >= 0 && *histCursor < len(convs):
				c.SelectConversation(convs[*histCursor].ID)
				return
			}
		}

		panel.Children(func() {
			if len(convs) == 0 {
				bui.EmptyList(cUI, theme.Tr("暂无对话", "No chats"), 0)
				return
			}

			bui.Scroll(cUI.Key("ai-history-scroll"), &c.historyScroll).
				FillWidth().MaxHeight(max(innerH, 48)).Children(func() {
				ui.Column(cUI).FillWidth().Gap(theme.Space2).Children(func() {
					const rowGap float32 = 2
					pitch := rowH + rowGap
					total := len(convs)
					startIdx, endIdx := 0, total
					if total > 40 && !bui.IsProbeEnabled() {
						scrollY := max(c.historyScroll.Y, 0)
						viewH := max(innerH, 48)
						overscan := max(viewH*0.5, pitch*4)
						startIdx = max(int((scrollY-overscan)/pitch), 0)
						endIdx = min(int((scrollY+viewH+overscan)/pitch)+1, total)
						if *histCursor >= 0 && *histCursor < total {
							if *histCursor < startIdx {
								startIdx = *histCursor
							}
							if *histCursor >= endIdx {
								endIdx = *histCursor + 1
							}
						}
					}
					if startIdx > 0 {
						ui.Box(cUI.Key("ai-history-top-spacer")).FillWidth().Height(max(float32(startIdx)*pitch-rowGap, 0)).Shrink(0)
					}
					for idx := startIdx; idx < endIdx; idx++ {
						conv := convs[idx]
						convID := conv.ID
						active := convID == curID
						highlighted := idx == *histCursor
						rowID := fmt.Sprintf("conv-%d", convID)
						row := ui.Row(cUI.Key(rowID)).FillWidth().Height(rowH).PaddingX(theme.Space8).Gap(theme.Space8).
							AlignItems(ui.Center).Radius(theme.RadiusSM).
							Transition(probeSafeTransition(bui.CascadeItemTransition(idx, false)))
						bui.RevealOnHighlight(row, highlighted)
						hovered := highlighted || (*histCursor < 0 && row.Hovered())
						bui.ListRowSurface(row, active, hovered)
						bui.TactileCard(row, hovered, false, false, false)
						bui.Probe(row, rowID)
						row.Children(func() {
							convTitle := displayConversationTitle(conv)
							selBtn := ui.ButtonBase(cUI.Key("sel-" + rowID)).Grow(1).MinWidth(0).FillHeight().Gap(theme.Space6).
								AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).Label(convTitle)
							selBtn.Children(func() {
								if conv.Mode == model.ConvModePlugin {
									icons.Draw(cUI, icons.Sparkles, theme.IconMicro, pal.DuoIconColors(pal.Accent)).Shrink(0)
								}
								bui.FadeText(cUI, convTitle).FontSize(theme.FontBody).TextColor(pal.Text).MinWidth(0)
							})
							if selBtn.Clicked() {
								c.SelectConversation(convID)
							}

							ui.Text(cUI, c.agentLabel(conv.Backend)).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine().Shrink(0)

							delID := fmt.Sprintf("conv-del-%d", convID)
							delBtn := bui.IconButton(cUI, icons.Trash, bui.IconButtonOptions{
								ID:       delID,
								Label:    theme.Tr("删除会话 ", "Delete ") + convTitle,
								Size:     22,
								IconSize: 14,
								Danger:   true,
							})
							if delBtn.Clicked() {
								c.deleteConversation(convID)
							}
						})
					}
					if endIdx < total {
						ui.Box(cUI.Key("ai-history-bot-spacer")).FillWidth().Height(max(float32(total-endIdx)*pitch-rowGap, 0)).Shrink(0)
					}
				})
			})
		})
	}

	if !fullscreen {
		bui.FloatingMenuPanel(cUI, bui.FloatingMenuPanelOptions{
			ID:            "ai-history-list",
			Spec:          spec,
			Width:         menuW,
			EstHeight:     estH,
			MaxHeightCap:  historyMaxH,
			NoPadding:     true,
			DisableMotion: bui.IsProbeEnabled(),
			DisableEsc:    true,
			OnClose:       closeHistory,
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

	ui.Overlay(cUI, func() {
		scrim := ui.Box(cUI.Key("ai-history-scrim")).Absolute().
			Left(scrimBox.X).Top(scrimBox.Y).Width(scrimBox.W).Height(scrimBox.H).
			Background(pal.Scrim()).
			Transition(ui.ElementTransition{
				Duration: time.Duration(theme.MotionMs) * time.Millisecond,
				Ease:     ui.EaseOut,
				Enter:    &ui.Motion{Opacity: 0.01},
				Exit:     &ui.Motion{},
			})

		panel := ui.Column(cUI.Key("ai-history-popover")).Absolute().Left(x).Top(y).
			Width(menuW).MaxHeight(maxH).Height(maxH).
			TransformOrigin(1, 0.5).Transition(probeSafeTransition(bui.PopoverSpringTransitionDir(6, 0)))
		panel = bui.FloatingSurface(panel, bui.FloatingDrawer)
		bui.Probe(panel, "ai-history-list")

		innerH := bui.MenuInnerMaxHeight(maxH)
		if glassShell {
			innerH -= 2 * (menuPad - theme.MenuPadding)
		}
		renderHistoryBody(panel, innerH)

		if scrim.Clicked() || (!anchor.PressedInside() && panel.PressedOutside()) {
			closeHistory()
		}
	})
}

func (c *Controller) deleteConversation(id uint64) {
	c.mu.Lock()
	c.finishConvTurnLocked(id)
	delete(c.runs, id)
	if c.currentID == id {
		c.clearStreamRedrawLocked()
		c.currentID = 0
		c.draftPluginMode = false
		c.draftText = ""
		c.draftRefs = nil
		c.draftSkills = nil
		c.draftAttachments = nil
		c.resetInlineAttachmentStateLocked()
		c.retryDraft = nil
		c.composerEpoch++
	}
	delete(c.tabDrafts, id)
	delete(c.reopenedAt, id)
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
	clear(c.convs[len(filtered):])
	c.convs = filtered
	c.persistChatsLocked()
	c.persistActiveDraftLocked()
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) renderBlockedCover(cUI *ui.Context, pal theme.Palette, fullscreen bool, enabled bool) {
	title := theme.Tr("配置 AI Agent", "Set up AI Agent")
	cta := theme.Tr("打开设置", "Open settings")
	mascot := icons.MascotAIGreeting
	if icons.HasIllustration(icons.MascotAIDisabled, pal) {
		mascot = icons.MascotAIDisabled
	}
	if !enabled {
		title = theme.Tr("启用 AI", "Enable AI")
		mascot = icons.MascotAIDisabled
	}
	width := theme.EmptyActionWidth
	if fullscreen {
		width = theme.EmptyStateWidth
	}
	cUI.Key("ai-empty-cover")
	bui.EmptyStage(cUI, ui.Transparent, width, func() {
		icons.Mascot(cUI, mascot, theme.EmptyMascotCompactSize)
		bui.EmptyHeading(cUI, title).Margin(theme.Space16, 0, 0, 0)
		ui.Box(cUI).Margin(theme.Space16, 0, 0, 0).Children(func() {
			lead := icons.ArrowRight
			btn := bui.ActionButton(cUI, "ai-cover-settings", cta, &lead, bui.ButtonPrimary, false)
			if btn.Clicked() && c.host != nil {
				c.host.OpenSettings("ai")
			}
		})
	})
}

func (c *Controller) renderEmptySuggestions(cUI *ui.Context, pal theme.Palette, fullscreen bool, minH float32) {
	c.mu.RLock()
	centered := c.emptyCentered
	c.mu.RUnlock()

	greeting := func() {
		if icons.HasIllustration(icons.MascotAIGreeting, pal) && minH >= theme.EmptyMascotSize*3 {
			size := theme.EmptyMascotCompactSize
			if fullscreen {
				size = theme.EmptyMascotSize
			}
			icons.Mascot(cUI, icons.MascotAIGreeting, size).Margin(0, 0, theme.Space16, 0)
		}
	}
	if centered {
		col := ui.Column(cUI.Key("ai-empty-state")).FillWidth().Justify(ui.End).AlignItems(ui.Center).
			Padding(theme.Space16, theme.Space16, 0, theme.Space16)
		if minH > 0 {
			col.MinHeight(minH)
		}
		col.Children(func() {
			greeting()
			ui.Text(cUI, theme.Tr("想做什么？", "How can I help?")).
				FontSize(theme.FontPage).FixedLineHeight(theme.LinePage).FontWeight(theme.WeightTitle).TextColor(pal.Text).TextAlign(ui.Center)
		})
		return
	}

	col := ui.Column(cUI.Key("ai-empty-state")).FillWidth().Padding(theme.Space24, theme.Space16).Center()
	if minH > 0 {
		col.MinHeight(minH)
	}
	titleFont, titleLine := theme.FontTitle, theme.LineTitle
	if fullscreen {
		titleFont, titleLine = theme.FontSettingsTitle, theme.LineSettingsTitle
	}
	col.Children(func() {
		greeting()
		ui.Text(cUI, theme.Tr("想做什么？", "How can I help?")).
			FontSize(titleFont).FixedLineHeight(titleLine).FontWeight(theme.WeightControl).TextColor(pal.TextSecondary).TextAlign(ui.Center)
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
	return modelGroupHeaderHeightWithTrailing(first, 0)
}

func modelGroupHeaderHeightWithTrailing(first bool, trailingH float32) float32 {
	h := max(theme.LineSmall, trailingH) + theme.Space4
	if first {
		return h + theme.Space2
	}
	return h + modelGroupGapAbove + 1 + modelGroupPadAbove
}

func renderModelGroupHeader(cUI *ui.Context, pal theme.Palette, key, label string, first bool, padX float32) {
	renderModelGroupHeaderWithTrailing(cUI, pal, key, label, first, padX, nil)
}

func renderModelGroupHeaderWithTrailing(cUI *ui.Context, pal theme.Palette, key, label string, first bool, padX float32, trailing func()) {
	ui.Column(cUI.Key(key)).FillWidth().MinWidth(0).Children(func() {
		if !first {
			ui.Box(cUI).FillWidth().Height(modelGroupGapAbove)
			bui.MenuDivider(cUI, pal.MenuSeparator, 0)
		}
		top := theme.Space2
		if !first {
			top = modelGroupPadAbove
		}
		ui.Row(cUI).FillWidth().MinWidth(0).Padding(top, padX, theme.Space4, padX).Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
			ui.Box(cUI).Width(5).Height(5).Radius(theme.RadiusPill).Background(pal.Accent).Shrink(0)
			ui.Row(cUI).Grow(1).MinWidth(0).Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
				bui.FadeText(cUI, label).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).FontWeight(theme.WeightTitle).
					TextColor(pal.Accent).Shrink(1).MinWidth(0)
			})
			if trailing != nil {
				trailing()
			}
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

// Both model pickers have fixed rows but variable provider headings. Keep the
// keyboard target mounted across jumps so RevealOnHighlight can still find it;
// a spacer replaces each skipped run, including any headings and list gaps.
func renderModelRows(cUI *ui.Context, scrollY, viewport float32, cursor, count int, groupAt func(int) string, draw func(int, string, ui.ElementTransition)) {
	firstGroup, grouped := "", false
	for i := range count {
		g := strings.TrimSpace(groupAt(i))
		if g == "" {
			continue
		}
		if firstGroup != "" && g != firstGroup {
			grouped = true
			break
		}
		firstGroup = g
	}
	const gap = theme.Space2
	const pitch = theme.HeightControl + gap
	const overscan = 4 * pitch
	virtual := count > 24
	y, skipped := float32(theme.Space6), float32(0)
	flush := func(i int) {
		if skipped > 0 {
			ui.Box(cUI.Key(fmt.Sprintf("model-spacer-%d", i))).FillWidth().Height(skipped - gap).Shrink(0)
			skipped = 0
		}
	}
	lastGroup := ""
	for i := range count {
		header := ""
		h := float32(pitch)
		if grouped {
			if g := strings.TrimSpace(groupAt(i)); g != "" && g != lastGroup {
				lastGroup, header = g, g
				h += modelGroupHeaderHeight(i == 0) + gap
			}
		}
		top := y
		y += h
		if virtual && i != cursor && (y < scrollY-overscan || top > scrollY+viewport+overscan) {
			skipped += h
			continue
		}
		flush(i)
		// Rows arriving during a wheel or keyboard scroll must not fade in late.
		tr := ui.ElementTransition{Duration: -1, ExitDuration: -1}
		if !virtual || (scrollY <= 0 && top < viewport) {
			tr = probeSafeTransition(bui.CascadeItemTransition(i, false))
		}
		draw(i, header, tr)
	}
	flush(count)
}

func isModelOptionSelected(activeKind model.BackendKind, curModel, curProvider, normPrimary, optValue string, allOptions ...ModelOption) bool {
	if curModel == optValue {
		return true
	}
	if activeKind == model.BackendAgy {
		if base, _, ok := matchAgyModelSelection(curModel, allOptions); ok && base == optValue {
			return true
		}
		return false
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

// Both pickers keep their own filtering, group offsets and persistence.
// A keyboard cursor highlights a candidate without changing the saved model.
func renderModelChoice(c *ui.Context, pal theme.Palette, id, label, query string, active, fillSelected bool, index, cursor int, tr ui.ElementTransition) bool {
	row := ui.ButtonBase(c.Key(id)).FillWidth().MinWidth(0).Height(theme.HeightControl).
		PaddingX(theme.Space10).Gap(theme.Space8).AlignItems(ui.Center).Radius(theme.RadiusMD).
		Cursor(ui.CursorPointer).Label(label).Role(ui.RoleRadio).Checked(active).Transition(tr)
	if needsModelLabelTooltip(label) {
		bui.Tooltip(c, row, label)
	}
	highlighted := index == cursor
	bui.RevealOnHighlight(row, highlighted)
	hovered := highlighted || (cursor < 0 && row.Hovered())
	pressed := row.Pressed()
	ais := pal.AISurface()
	bg := ui.Transparent
	if (active && fillSelected) || pressed {
		bg = ais.SelectedBG
	} else if hovered {
		bg = ais.HoverBG
	}
	glass := theme.GlassShellEnabled()
	if glass && active && fillSelected {
		bui.GlassListSelectedSurface(row)
	} else {
		bui.AnimateSurfaceColors(row, bg, ui.Transparent, false)
		if glass {
			row.Radius(theme.RadiusListG)
		}
	}
	bui.TactileCard(row, hovered, pressed, false, false)
	bui.Probe(row, id)
	row.Children(func() {
		weight := theme.WeightRegular
		if active {
			weight = theme.WeightControl
		}
		var marks [][2]int
		if query != "" {
			marks = fuzzy.HighlightRanges(label, query)
		}
		bui.HighlightedTextMiddle(c, label, marks, theme.FontBody, weight, pal.Text, pal.SearchHighlight).Grow(1).MinWidth(0)
		if active {
			bui.AnimatedMenuCheck(c, bg, true)
		}
	})
	return row.Clicked()
}

func (c *Controller) renderDeckPopover(cUI *ui.Context, pal theme.Palette, anchor ui.Element, fullscreen, centered bool) {
	c.mu.RLock()
	if !c.deckOpen {
		c.mu.RUnlock()
		return
	}
	searching := c.deckSearching
	panelBox := c.panelBox
	visible := c.configuredBackendsLocked()
	selected := c.selectedBackendLocked()
	if len(visible) > 0 && !slices.Contains(visible, selected) {
		selected = visible[0]
	}
	search := c.deckSearch
	models := c.visibleModelsLocked(selected)
	rawModelCount := len(c.backendModels[selected])
	mStatus := c.modelStatus[selected]
	curModel := c.effectiveBackendModelLocked(selected)
	curThinking := c.backendThinkingLocked(selected)
	thinkLevels, effThinking := c.modelThinkingStateLocked(selected, curModel, curThinking)
	curProvider := strings.TrimSpace(c.providerCfg.Provider)
	normPrimary := normalizeProviderConfig(c.providerCfg).Provider
	c.mu.RUnlock()

	// Pin to the composer edge so changing the model label never moves the menu.
	trigger := anchor.Bounds()
	if trigger.W <= 0 || trigger.H <= 0 {
		cUI.AnimationFrame()
		return
	}
	winW, winH := bui.MenuViewport(cUI)
	spec := bui.PlaceBelow(trigger).WithAlignX(bui.AlignX{Kind: bui.AlignRight})
	spec.PreferAbove = !centered
	spec.Gap = bui.MenuPx(theme.Space10)
	popW := min(trigger.W, 364)
	if !fullscreen && panelBox.W > 0 && panelBox.H > 0 {
		spec = spec.WithViewport(panelBox)
		popW = min(popW, max(panelBox.W-2*spec.Margin, 1))
	}
	maxH := bui.MaxHeightForSpec(spec, winW, winH, max(winH-16, bui.MinScrollHeight))
	glassShell := theme.GlassShellEnabled()
	showLeftRail := len(visible) > 1 && (popW >= 328 || len(visible) > 3)
	showTopBackendTabs := len(visible) > 1 && !showLeftRail
	tabSz, tabIco := theme.HeightChrome, float32(15)
	if fullscreen {
		tabSz, tabIco = theme.HeightCompact, theme.IconAction
	}
	rowH, rowPX := theme.HeightControl, theme.Space10
	listGap, listPadY := theme.Space2, theme.Space6
	maxRows := 3
	if fullscreen && !centered {
		maxRows = 4
	}
	headerH := theme.HeightControl + theme.Space12
	footerH := float32(0)
	if len(thinkLevels) > 0 {
		footerH = theme.HeightCompact + theme.Space6 + theme.Space10
	}

	type deckModelFilterCacheKey struct{}
	type deckModelFilterCache struct {
		valid    bool
		query    string
		count    int
		hash     uint64
		filtered []ModelOption
	}
	deckCache := ui.Local(anchor, deckModelFilterCacheKey{}, func() deckModelFilterCache { return deckModelFilterCache{} })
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
	pick := func(value string) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.isConvStreamingLocked(c.currentID) {
			c.setTurnErrorLocked(c.currentID, theme.Tr("回复后可换模型", "Wait for the reply to switch models"), false)
			return
		}
		if err := c.setBackendModelLocked(selected, value); err != nil {
			files.LogWarnf("ai: save model selection failed: %v", err)
		}
		c.deckOpen = false
	}

	// Measure the unfiltered list so typing a search leaves the panel stationary.
	listMaxH := 2*listPadY + float32(maxRows)*rowH + float32(maxRows-1)*listGap
	contentH := estimateModelListHeight(models, rowH, listGap, listPadY, distinctModelGroups(models) >= 2)
	listH := min(contentH, listMaxH)
	if rawModelCount == 0 && mStatus == "loading" {
		listH = listMaxH
	} else if len(models) == 0 {
		listH = 2*listPadY + 48
	}
	railH := float32(0)
	if showLeftRail {
		// Keep a long provider list scrollable even when there is only one model.
		rows := min(len(visible), 5)
		railH = theme.Space8*2 + float32(rows)*rowH + float32(rows-1)*theme.Space6
	}
	overhead := headerH + footerH + 2
	showSearch := searching || contentH > min(listMaxH, maxH-overhead) || lowQ != "" || c.deckSearchHandle.Focused(cUI)
	if showSearch {
		overhead += theme.HeightControl
	}
	popH := min(max(listH+overhead, railH), maxH)
	effectiveListH := max(popH-overhead, 1)

	ais := pal.AISurface()
	renderBackendTab := func(k model.BackendKind, sz, ico float32) {
		cardID := "ai-backend-" + backendProbeSuffix(k)
		active := k == selected
		btnRad := theme.RadiusMD
		if glassShell {
			btnRad = theme.RadiusListG
		}
		btn := ui.ButtonBase(cUI.Key(cardID)).Size(sz, sz).Shrink(0).Center().
			Radius(btnRad).Cursor(ui.CursorPointer).
			Label(c.agentLabel(k))
		bui.Tooltip(cUI, btn, c.agentLabel(k))
		hovered := btn.Hovered()
		pressed := btn.Pressed()
		bg := ui.Transparent
		if active || pressed {
			bg = ais.SelectedBG
		} else if hovered {
			bg = ais.HoverBG
		}
		if glassShell && active {
			bui.GlassBareControlSurface(btn, hovered, pressed, true, true)
		} else if glassShell && (hovered || pressed) {
			bui.GlassControlSurface(btn, hovered, pressed, false).Radius(theme.RadiusListG)
		} else {
			bui.AnimateSurfaceColors(btn, bg, ui.Transparent, false)
		}
		bui.TactileButton(btn, hovered, pressed, false)
		bui.Probe(btn, cardID)
		btn.Children(func() {
			icCol := pal.TextSecondary
			if active {
				icCol = pal.Accent
			} else if hovered || pressed {
				icCol = pal.Text
			}
			icons.Brand(cUI, k, ico, icCol)
		})
		if btn.Clicked() {
			c.mu.Lock()
			if c.isConvStreamingLocked(c.currentID) {
				c.setTurnErrorLocked(c.currentID, theme.Tr("回复后可换 Agent", "Wait for the reply to switch agents"), false)
				c.mu.Unlock()
			} else {
				changed := c.selectedBackendLocked() != k
				c.selectBackendLocked(k)
				if changed {
					c.deckSearch = ""
					c.deckSearching = false
					c.deckScroll.Y = 0
				}
				shouldRefresh := !c.mockResponder
				c.mu.Unlock()
				if shouldRefresh {
					c.refreshModelsAsync(k)
				}
				if changed {
					c.mu.RLock()
					selected = c.selectedBackendLocked()
					models = c.visibleModelsLocked(selected)
					rawModelCount = len(c.backendModels[selected])
					mStatus = c.modelStatus[selected]
					curModel = c.effectiveBackendModelLocked(selected)
					curThinking = c.backendThinkingLocked(selected)
					thinkLevels, effThinking = c.modelThinkingStateLocked(selected, curModel, curThinking)
					c.mu.RUnlock()
					lowQ = ""
					filtered = models
					c.requestRedraw()
				}
			}
		}
	}

	closeDeck := func() {
		c.mu.Lock()
		c.deckOpen = false
		c.mu.Unlock()
	}
	bui.FloatingMenuPanel(cUI, bui.FloatingMenuPanelOptions{
		ID:            "ai-deck",
		Spec:          spec,
		Width:         popW,
		EstHeight:     popH,
		MaxHeightCap:  max(winH-16, bui.MinScrollHeight),
		NoPadding:     true,
		FixedHeight:   true,
		DisableMotion: bui.IsProbeEnabled(),
		DisableEsc:    true,
		OnClose:       closeDeck,
	}, func(panel ui.Element, _ bui.FloatingMenuLayout) {
		composing := false
		panel.Children(func() {
			ui.Row(cUI).Grow(1).MinHeight(0).FillWidth().MinWidth(0).AlignItems(ui.Stretch).Children(func() {
				// 1. Left full-height rail (only when multiple configured backends exist).
				if showLeftRail {
					type railScrollKey struct{}
					scroll := ui.Local(anchor, railScrollKey{}, func() ui.ScrollState { return ui.ScrollState{} })
					rail := bui.Scroll(cUI.Key("ai-deck-rail"), scroll).Width(48).Shrink(0).FillHeight().
						Padding(theme.Space8).Gap(theme.Space6).AlignItems(ui.Center)
					rail.Children(func() {
						for _, kind := range visible {
							renderBackendTab(kind, theme.HeightControl, theme.IconAction)
						}
					})
				}

				centerCol := ui.Column(cUI.Key("ai-deck-center")).Grow(1).MinWidth(0)
				type deckModelCursorKey struct{}
				deckCursor := ui.Local(centerCol, deckModelCursorKey{}, func() int { return -1 })
				bui.ObserveMenuPointer(cUI, centerCol, deckCursor)
				if *deckCursor >= len(filtered) {
					*deckCursor = len(filtered) - 1
				}
				centerCol.Children(func() {
					// Keep the provider and actions visible while filtering.
					ui.Row(cUI).FillWidth().MinWidth(0).Height(headerH).Shrink(0).
						Padding(theme.Space6, theme.Space10, 0, theme.Space16).Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
						hdrTitle := c.agentLabel(selected)
						if len(visible) == 0 {
							hdrTitle = theme.Tr("模型", "Models")
						}
						bui.FadeText(cUI.Key("ai-deck-hdr-title"), hdrTitle).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(pal.TextSecondary).Grow(1).MinWidth(0)

						ui.Row(cUI.Key("ai-deck-hdr-actions")).Shrink(0).Gap(theme.Space4).AlignItems(ui.Center).Children(func() {
							if showTopBackendTabs {
								for _, kind := range visible {
									renderBackendTab(kind, tabSz, tabIco)
								}
							}
							if !showSearch {
								find := bui.IconButton(cUI, icons.FindSearch, bui.IconButtonOptions{
									ID: "ai-deck-find", Tooltip: theme.Tr("搜索模型", "Search models"),
									Size: tabSz, IconSize: tabIco, Radius: theme.RadiusSM,
								})
								if find.Clicked() {
									c.mu.Lock()
									c.deckSearching = true
									c.mu.Unlock()
									c.requestRedraw()
								}
							}

							isLoading := mStatus == "loading"
							refLbl := theme.Tr("刷新模型", "Refresh models")
							if isLoading {
								refLbl = theme.Tr("刷新中…", "Refreshing…")
							}
							refBtn := bui.IconButton(cUI, icons.Refresh, bui.IconButtonOptions{
								ID:       "ai-deck-refresh",
								Tooltip:  refLbl,
								Size:     tabSz,
								IconSize: tabIco,
								Radius:   theme.RadiusSM,
								Loading:  isLoading,
							})
							if refBtn.Clicked() && !isLoading {
								c.forceRefreshModelsAsync(selected)
							}

							setLbl := theme.Tr("AI 设置", "AI settings")
							setBtn := bui.IconButton(cUI, icons.Sliders, bui.IconButtonOptions{
								ID:       "ai-deck-settings",
								Tooltip:  setLbl,
								Size:     tabSz,
								IconSize: tabIco,
								Radius:   theme.RadiusSM,
							})
							if setBtn.Clicked() {
								c.mu.Lock()
								c.deckOpen = false
								c.mu.Unlock()
								if c.host != nil {
									c.host.OpenSettings("ai")
								}
							}
						})
					})

					if showSearch {
						ui.Row(cUI.Key("ai-deck-filter")).Height(theme.HeightControl).Shrink(0).
							MarginX(theme.Space8).PaddingX(theme.Space8).Gap(theme.Space6).AlignItems(ui.Center).
							Radius(theme.RadiusMD).Background(ais.WellBG).Children(func() {
							icons.Draw(cUI.Key("ai-deck-search-icon"), icons.FindSearch, theme.IconInline, pal.DuoIconColors(pal.Placeholder))
							q := search
							sInput := bui.InlineInput(cUI, &q, bui.TextInputOptions{
								ID: "ai-deck-search", Height: theme.Space24, AutoFocus: true,
								Placeholder: theme.Tr("搜索模型", "Search models"),
							}).CaretWidth(2).Bind(&c.deckSearchHandle)
							composing = sInput.Composing()
							if sInput.Changed() {
								*deckCursor = 0
								c.deckScroll.Y = 0
								lowQ = strings.TrimSpace(q)
								filtered = filterDeckModels(lowQ)
								c.mu.Lock()
								c.deckSearch = q
								c.mu.Unlock()
							}
							sInput.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
								switch k.Key {
								case ui.KeyDown:
									if len(filtered) > 0 {
										*deckCursor = (*deckCursor + 1 + len(filtered)) % len(filtered)
									}
									return true
								case ui.KeyUp:
									if len(filtered) > 0 {
										if *deckCursor <= 0 {
											*deckCursor = len(filtered) - 1
										} else {
											*deckCursor--
										}
									}
									return true
								case ui.KeyEnter:
									if *deckCursor >= 0 && *deckCursor < len(filtered) {
										pick(filtered[*deckCursor].Value)
										return true
									}
								}
								return false
							}))
						})
					}

					// 3. Model list (aligned flush with group titles, trailing check for active model).
					deckList := bui.Scroll(cUI.Key("ai-deck-models"), &c.deckScroll).
						Grow(1).MinHeight(0).FillWidth().Padding(listPadY, theme.Space10, listPadY, theme.Space6).Gap(listGap)
					bui.ScrollEdgeFade(deckList, &c.deckScroll, effectiveListH)
					deckList.Children(func() {
						emptyDeckH := max(effectiveListH-2*listPadY, 1)
						if len(visible) == 0 {
							bui.EmptyList(cUI, theme.Tr("未配置供应商", "No providers"), emptyDeckH)
							return
						}
						if rawModelCount == 0 && mStatus == "loading" {
							renderDeckModelSkeleton(cUI, pal, rowH, rowPX, listGap, min(maxRows, 6))
							return
						}
						if len(filtered) == 0 {
							msg := theme.Tr("暂无模型", "No models")
							if lowQ != "" {
								msg = theme.Tr("无匹配项", "No matches")
							} else if strings.HasPrefix(mStatus, "error:") {
								msg = theme.Tr("获取模型失败", "Can’t load models")
							}
							bui.EmptyList(cUI, msg, emptyDeckH)
							return
						}
						groupAt := func(i int) string { return filtered[i].Group }
						renderModelRows(cUI, c.deckScroll.Y, effectiveListH, *deckCursor, len(filtered), groupAt, func(idx int, grp string, tr ui.ElementTransition) {
							if grp != "" {
								renderModelGroupHeader(cUI, pal, fmt.Sprintf("ai-model-grp-%d-%s", idx, grp), grp, idx == 0, rowPX)
							}
							m := filtered[idx]
							active := isModelOptionSelected(selected, curModel, curProvider, normPrimary, m.Value, models...)
							if renderModelChoice(cUI, pal, fmt.Sprintf("ai-model-%d", idx), m.Label, lowQ, active, false, idx, *deckCursor, tr) {
								pick(m.Value)
							}
						})
					})

					// 4. Footer: dynamic thinking level bar (hidden when the active model is not configurable).
					if len(thinkLevels) > 0 {
						ui.Row(cUI).FillWidth().MinWidth(0).Shrink(0).
							Padding(theme.Space6, theme.Space16, theme.Space10, theme.Space6).Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
							thinkTip := ui.Box(cUI).Size(theme.HeightCompact, theme.HeightCompact).Shrink(0).Center()
							bui.Tooltip(cUI, thinkTip, theme.Tr("思考强度", "Reasoning effort"))
							thinkTip.Children(func() {
								icons.Draw(cUI, icons.ToolThink, theme.IconInline, pal.DuoIconColors(pal.TextSecondary))
							})
							if level, ok := renderThinkingLevelBar(cUI, "ai-thinking-", thinkLevels, effThinking, true); ok {
								c.mu.Lock()
								if err := c.setBackendThinkingLocked(selected, level); err != nil {
									files.LogWarnf("ai: save thinking level failed: %v", err)
								}
								c.mu.Unlock()
							}
						})
					}
				})
			})
		})
		if panel.OverlayShortcut(0, ui.KeyEscape) && !cUI.ShortcutRepeated() && !composing {
			closeDeck()
			c.composerHandle.Focus(cUI)
		}
	})
}

// renderThinkingLevelBar draws a model's thinking levels as one segmented
// control and reports the level the user picked this frame.
func renderThinkingLevelBar(cUI *ui.Context, idPrefix string, levels []ThinkingOption, current string, bare bool) (string, bool) {
	active := slices.IndexFunc(levels, func(lv ThinkingOption) bool { return lv.Value == current })
	opts := make([]bui.SegmentOption, len(levels))
	for i, lv := range levels {
		opts[i] = bui.SegmentOption{ID: idPrefix + lv.Value, Label: lv.Label}
	}
	wrap := ui.Row(cUI).Grow(1).MinWidth(0)
	picked := ""
	wrap.Children(func() {
		if bui.SegmentedControlWithOptions(cUI, idPrefix+"bar", &active, opts, bui.SegmentedControlOptions{FillWidth: true, Bare: bare}) &&
			active >= 0 && active < len(levels) {
			picked = levels[active].Value
		}
	})
	return picked, picked != ""
}

func renderDeckModelSkeleton(cUI *ui.Context, pal theme.Palette, rowH, rowPX, listGap float32, rows int) {
	alpha := bui.SkeletonPulse(cUI)
	widths := []float32{56, 38, 48, 34, 52, 40, 30}
	count := min(max(rows, 1), len(widths))
	skel := ui.Column(cUI.Key("ai-deck-skeleton")).FillWidth().MinWidth(0).Gap(listGap).
		Opacity(alpha).Role(ui.RoleStatus).Label(theme.Tr("加载模型…", "Loading models…"))
	bui.Probe(skel, "ai-deck-skeleton")
	skel.Children(func() {
		for i := range count {
			ui.Row(cUI.Key("ai-deck-skeleton-" + strconv.Itoa(i))).FillWidth().MinWidth(0).
				Height(rowH).PaddingX(rowPX).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
				ui.Column(cUI).Grow(1).MinWidth(0).Children(func() {
					bui.SkeletonBar(cUI).WidthPercent(widths[i]).Height(theme.StoreSkeletonLineH)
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

func settingsSelectedSurface(pal theme.Palette) ui.Color {
	return pal.AISurface().TintedSelectedBG
}

func modelPickerChevron(cUI *ui.Context, trigger ui.Element, size float32, colors theme.IconColors, open, active bool) {
	var angle float32
	if open {
		angle = 180
	}
	turn := trigger.AnimateTo("icon-turn", angle, bui.TreeChevronAnim)
	icons.DrawAnimated(cUI, icons.ChevronDown, size, colors, active || open).Rotate(turn)
}

func trailingMetaBadge(cUI *ui.Context, tag string) {
	if tag == "" {
		return
	}
	ui.Row(cUI).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
		bui.MetaBadge(cUI, tag)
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
		return theme.Tr("未登录", "Signed out")
	case BackendStateUnsupported, BackendStateError:
		return theme.Tr("异常", "Error")
	default:
		return ""
	}
}

// RenderSettingsTab renders the Settings > AI Agent tab.
func (c *Controller) RenderSettingsTab(cUI *ui.Context) {
	c.mu.Lock()
	c.services = cUI.Services()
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
	annotOpen := c.annotMenuOpen
	modelMgrOpen := c.modelMgrOpen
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
	root := ui.Column(cUI.Key("ai-settings-section")).FillWidth().MinWidth(0).Gap(sectionGap)
	bui.Probe(root, "ai-settings-section")

	var secW float32
	if !glassShell {
		secW = root.Bounds().W
		if secW <= 0 {
			winW, _ := cUI.Size()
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
		if !cfg.Enabled {
			c.renderAIDisabledState(cUI, pal, &cfg)
			return
		}
		local := c.renderSettingsSource(cUI, pal, &cfg)
		if !local {
			renderProviders := func() {
				bui.SettingsSectionTitleWithIcon(cUI, func() {
					icons.Draw(cUI, icons.Sparkles, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
				}, theme.Tr("API 供应商", "API providers"), func() {
					plusIcon := icons.Plus
					addBtn := bui.SettingsTextAction(cUI, "ai-add-provider-btn", theme.Tr("添加", "Add"), &plusIcon)
					addBtn.Label(theme.Tr("添加供应商", "Add provider"))
					if addBtn.Clicked() {
						c.openAddProviderModal()
					}
				})

				providers := ui.Column(cUI.Key("ai-providers-card")).FillWidth().MinWidth(0).Gap(theme.Space10)
				providers.Children(func() {
					for _, entry := range provEntries {
						p := entry
						isExpanded := expandedProv == p.ID
						rowID := "ai-provider-row-" + p.ID
						toggleID := "ai-provider-toggle-" + p.ID

						card := ui.Column(cUI.Key("prov-item-" + p.ID)).FillWidth().MinWidth(0)
						if glassShell {
							bui.GroupCardSurface(card).Padding(theme.Space4, theme.GlassGroupPadX)
						} else {
							bui.SettingsCardSurface(card).Padding(theme.Space4, theme.GlassGroupPadX)
						}
						card.Children(func() {
							row := ui.Row(cUI).FillWidth().MinWidth(0).MinHeight(theme.SettingsListRowHeight).
								Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween)
							rowHov := row.Hovered()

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
							}

							row.Children(func() {
								selBtn := ui.ButtonBase(cUI.Key(rowID)).Grow(1).MinWidth(0).Height(theme.SettingsListRowHeight).
									Gap(theme.Space10).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(p.Name)
								bui.Probe(selBtn, rowID)
								selBtn.Children(func() {
									ui.Box(cUI).Size(20, 20).Shrink(0).Center().Children(func() {
										icons.DrawAnimated(cUI, p.Icon, theme.IconRow, pal.MonoIconColors(p.BrandColor), isExpanded || rowHov)
									})
									bui.FadeText(cUI, p.Name).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
										FontWeight(theme.WeightRegular).TextColor(pal.Text).
										Shrink(1).MinWidth(0)
									showHost := !p.KeyOnly && p.Host != "" && (glassShell || secW >= 380)
									if showHost {
										host := ui.Text(cUI, p.Host).Font("monospace").FontSize(theme.FontMeta).FixedLineHeight(theme.LineMeta).
											TextColor(pal.TextSecondary).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
										if glassShell {
											host.Grow(1).Basis(0).MinWidth(0)
										}
									}
									if !glassShell || !showHost {
										ui.Box(cUI).Grow(1).MinWidth(theme.Space4)
									}
								})
								if selBtn.Clicked() {
									toggleExpand()
								}

								ui.Row(cUI).Gap(theme.Space6).AlignItems(ui.Center).Shrink(0).Children(func() {
									c.renderModelManagerTrigger(cUI, pal, true, p.ID, "", "ai-provider-models-"+p.ID)

									chevTurn := float32(0)
									chevLbl := theme.Tr("展开", "Expand")
									if isExpanded {
										chevTurn = 180
										chevLbl = theme.Tr("收起", "Collapse")
									}
									chevBtn := bui.IconButton(cUI, icons.ChevronDown, bui.IconButtonOptions{
										ID:              rowID + "-chev",
										Label:           chevLbl + " " + p.Name,
										Size:            theme.HeightChrome,
										IconSize:        theme.IconInline,
										Radius:          theme.RadiusSM,
										IconTurn:        chevTurn,
										AnimateIconTurn: true,
									})
									chevBtn.Expanded(isExpanded)
									if chevBtn.Clicked() {
										toggleExpand()
									}

									on := p.Enabled
									if bui.TogglePill(cUI, toggleID, p.Name, &on, false) {
										if err := c.SetProviderEntryEnabled(p.ID, on); err != nil {
											c.mu.Lock()
											c.settingsExpandedProv = p.ID
											c.settingsTestErr = err.Error()
											c.mu.Unlock()
										}
									}
								})
							})

							if isExpanded {
								c.renderProviderDetailRows(cUI, pal, p, len(provEntries) > 1, testing && (testingProv == "" || testingProv == p.ID), testOK && (testingProv == "" || testingProv == p.ID), testErr, secW)
							}
						})
					}
				})
			}
			ui.Column(cUI.Key("ai-provider-section")).FillWidth().MinWidth(0).Children(renderProviders)

			c.renderGeneralFeaturesSection(cUI, pal, annotOpen)
			c.renderBuiltinOptions(cUI, pal)
			if annotOpen {
				c.renderAnnotationModelPopover(cUI, pal)
			}
		} else {
			// Local CLI Agents
			bui.SettingsGroupWithIcon(cUI, func() {
				icons.Draw(cUI, icons.ToolTerminal, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
			}, theme.Tr("本机 Agent", "Local agents"), func() {
				plusIcon := icons.Plus
				addAgBtn := bui.SettingsTextAction(cUI, "ai-add-agent-btn", theme.Tr("添加", "Add"), &plusIcon)
				addAgBtn.Label(theme.Tr("添加 Agent", "Add agent"))
				if addAgBtn.Clicked() {
					c.openAddAgentModal()
				}
			}, func() {
				ui.Column(cUI.Key("ai-agents-card")).FillWidth().MinWidth(0).Children(func() {
					if len(cliAgents) == 0 {
						bui.SettingsRowFrame(ui.Row(cUI.Key("ai-agents-empty"))).MinHeight(theme.SettingsListRowHeight).
							Justify(ui.SpaceBetween).Children(func() {
							ui.Text(cUI, theme.Tr("暂无本机 Agent", "No local agents")).
								FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.TextSecondary).
								Grow(1).MinWidth(0).SingleLine().Ellipsis("…")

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
							lbl = c.agentLabel(k)
						}

						c.mu.RLock()
						st, hasSt := c.backendStatuses[k]
						c.mu.RUnlock()
						verTag := formatBackendVersionTag(st, hasSt)

						agItem := ui.Column(cUI.Key("ag-item-" + suffix)).FillWidth().MinWidth(0)
						if idx > 0 && glassShell {
							agItem.BorderWidth(theme.GlassBorderWidth, 0, 0, 0).BorderColor(pal.Glass(false).SettingsRowDivider)
						}
						agItem.Children(func() {
							row := ui.Row(cUI).FillWidth().MinWidth(0).MinHeight(theme.SettingsListRowHeight).
								Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween)
							rowHov := row.Hovered()

							row.Children(func() {
								nameRow := ui.Row(cUI.Key(cardID)).Grow(1).Basis(0).MinWidth(theme.Space24 * 5).Height(theme.SettingsListRowHeight).
									Gap(theme.Space10).AlignItems(ui.Center)
								bui.Probe(nameRow, cardID)
								nameRow.Children(func() {
									ui.Box(cUI).Size(20, 20).Shrink(0).Center().Children(func() {
										icons.Brand(cUI, k, theme.IconRow, pal.AgentMark(string(k)))
									})
									bui.FadeText(cUI, lbl).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
										FontWeight(theme.WeightRegular).TextColor(pal.Text).
										Shrink(1).MinWidth(0)
									ui.Box(cUI).Grow(1).MinWidth(theme.Space4)
								})

								ui.Row(cUI).Gap(theme.Space6).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
									edit := bui.IconButton(cUI, icons.Sliders, bui.IconButtonOptions{ID: "agent-edit-" + suffix, Label: theme.Tr("配置 Agent", "Configure agent"), Tooltip: theme.Tr("配置 Agent", "Configure agent"), Variant: bui.IconPlain})
									if edit.Clicked() {
										c.openAddAgentModal()
										c.editAgent(k, registryAgent{})
									}
									delAg := bui.IconButton(cUI, icons.Trash, bui.IconButtonOptions{
										ID:      "ai-agent-delete-" + suffix,
										Label:   theme.Tr("移除 Agent", "Remove agent"),
										Tooltip: theme.Tr("移除 Agent", "Remove agent"),
										Variant: bui.IconPlain,
										Danger:  true,
									}).Shrink(0)
									if !rowHov && !delAg.Hovered() {
										delAg.Opacity(0)
									}
									if delAg.Clicked() {
										if err := c.RemoveAgentEntry(k); err != nil {
											c.mu.Lock()
											c.settingsTestErr = err.Error()
											c.mu.Unlock()
										}
									}

									trailingMetaBadge(cUI, verTag)

									c.renderModelManagerTrigger(cUI, pal, false, "", k, "ai-agent-models-"+suffix)

									on := enabled
									if bui.TogglePill(cUI, toggleID, lbl, &on, false) {
										c.mu.Lock()
										c.settingsFocused = k
										c.mu.Unlock()
										if err := c.SetBackendEnabled(k, on); err != nil {
											c.mu.Lock()
											c.settingsTestErr = err.Error()
											c.mu.Unlock()
										}
									}
								})
							})

							c.renderAgentStatusHint(cUI, pal, k, st, hasSt)
						})
					}
				})
			})

			settingsHint(cUI, pal, theme.Tr("聊天栏按 Agent 记忆模型，独立运行用默认值。各自设置提示词和 MCP，内置设置仅限 API。", "Chat saves models per agent. Standalone agents use defaults. Set prompts and MCP per agent. Built-in settings are API-only."))
		}
		// Programmatic priority probes for backend promotion.
		ui.Row(cUI).Height(0).Clip().AccessHidden(true).Children(func() {
			for _, kind := range recognized {
				k := kind
				pillID := "ai-priority-pill-" + backendProbeSuffix(k)
				pb := ui.ButtonBase(cUI.Key(pillID)).Size(1, 1)
				bui.Probe(pb, pillID)
				if pb.Clicked() {
					_ = c.PromoteBackend(k)
				}
			}
		})

		if cfg.Enabled && modelMgrOpen {
			c.renderModelManagerPopover(cUI, pal)
		}

		if provModalOpen {
			c.renderAddProviderModal(cUI, pal)
		}
		if agentModalOpen {
			c.renderAddAgentModal(cUI, pal, backends)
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

func renderAISettingsField(cUI *ui.Context, pal theme.Palette, label string, stackFields bool, controls func()) {
	labelWidth := theme.SettingsFormLabelWidth
	renderLabel := func() ui.Element {
		return ui.Text(cUI, label).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
			TextColor(pal.TextSecondary).SingleLine()
	}
	if theme.GlassShellEnabled() {
		ui.Row(cUI).FillWidth().MinWidth(0).MinHeight(theme.HeightControl).Gap(theme.Space8).
			Wrap().AlignItems(ui.Center).Children(func() {
			renderLabel().MinWidth(labelWidth).Shrink(0)
			ui.Row(cUI).Grow(1).MinWidth(0).Basis(labelWidth * 3).AlignItems(ui.Center).Children(controls)
		})
	} else if stackFields {
		ui.Column(cUI).FillWidth().MinWidth(0).Gap(theme.Space6).Children(func() {
			renderLabel()
			controls()
		})
	} else {
		ui.Row(cUI).FillWidth().MinWidth(0).MinHeight(theme.HeightControl).Gap(theme.Space12).AlignItems(ui.Center).Children(func() {
			renderLabel().Width(labelWidth).Shrink(0).Ellipsis("…")
			controls()
		})
	}
}

func (c *Controller) renderProviderDetailRows(cUI *ui.Context, pal theme.Palette, p ProviderEntry, canDelete, testing, testOK bool, testErr string, secW float32) {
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

	detail := ui.Column(cUI.Key("prov-detail-" + p.ID)).FillWidth().MinWidth(0).Gap(theme.Space10)
	if glassShell {
		detail.Padding(theme.Space12, 0, theme.Space10, 0).
			BorderWidth(theme.GlassBorderWidth, 0, 0, 0).BorderColor(pal.Glass(false).SettingsRowDivider)
	} else {
		detail.Padding(theme.Space2, 0, theme.Space16, indentLeft)
	}
	detail.Children(func() {
		resetTestState := func() {
			c.mu.Lock()
			c.settingsTestOK = false
			c.settingsTestErr = ""
			c.mu.Unlock()
		}
		if !p.KeyOnly {
			protoIdx := 0
			if p.Protocol == model.ProtocolAnthropic {
				protoIdx = 1
			}
			renderProtoControls := func() {
				if bui.SegmentedControl(cUI, "ai-prov-proto-"+p.ID, &protoIdx, []bui.SegmentOption{
					{ID: "ai-prov-openai-" + p.ID, Label: theme.Tr("OpenAI", "OpenAI")},
					{ID: "ai-prov-claude-" + p.ID, Label: theme.Tr("Claude", "Claude")},
				}) {
					nextProto := model.ProtocolOpenAI
					if protoIdx == 1 {
						nextProto = model.ProtocolAnthropic
					}
					_ = c.UpdateProviderEntry(p.ID, func(prof *model.ProviderProfile) {
						prof.Protocol = nextProto
					})
					resetTestState()
				}
			}
			renderAISettingsField(cUI, pal, theme.Tr("协议", "Protocol"), stackFields, renderProtoControls)

			renderBaseURLInput := func() {
				u := p.BaseURL
				frame, in := bui.TextInput(cUI, &u, bui.TextInputOptions{
					ID:          "ai-settings-baseurl-" + p.ID,
					Placeholder: "https://api.example.com/v1",
					Height:      theme.HeightControl,
				})
				frame.Grow(1).MinWidth(0).FillWidth().Radius(theme.RadiusMD)
				bui.Probe(frame, "ai-settings-baseurl")
				if in.Changed() {
					_ = c.UpdateProviderEntry(p.ID, func(prof *model.ProviderProfile) {
						prof.BaseURL = u
					})
					resetTestState()
				}
			}
			renderAISettingsField(cUI, pal, theme.Tr("接口地址", "Base URL"), stackFields, renderBaseURLInput)
		}

		renderAPIKeyControls := func() {
			ui.Row(cUI).Grow(1).FillWidth().MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
				k := p.APIKey
				frame, in := bui.TextInput(cUI, &k, bui.TextInputOptions{
					ID:          "ai-settings-apikey-" + p.ID,
					Placeholder: "sk-…",
					Password:    !showKey,
					Height:      theme.HeightControl,
				})
				frame.Grow(1).MinWidth(0).Radius(theme.RadiusMD)
				bui.Probe(frame, "ai-settings-apikey")
				if in.Changed() {
					_ = c.UpdateProviderEntry(p.ID, func(prof *model.ProviderProfile) {
						prof.APIKey = k
					})
					resetTestState()
				}
				toggleLbl := theme.Tr("显示", "Show")
				toggleIc := icons.Eye
				if showKey {
					toggleLbl = theme.Tr("隐藏", "Hide")
					toggleIc = icons.EyeOff
				}
				tBtn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{
					ID:       "ai-toggle-key",
					Label:    toggleLbl,
					Leading:  &toggleIc,
					Style:    bui.ButtonGhost,
					Height:   theme.HeightCompact,
					PaddingX: theme.Space8,
				})
				if tBtn.Clicked() {
					c.mu.Lock()
					if c.settingsProvShowKey == nil {
						c.settingsProvShowKey = make(map[string]bool)
					}
					c.settingsProvShowKey[p.ID] = !showKey
					c.mu.Unlock()
				}
			})
		}
		renderAISettingsField(cUI, pal, theme.Tr("API 密钥", "API key"), stackFields, renderAPIKeyControls)

		actions := ui.Row(cUI).FillWidth().MinWidth(0).Padding(theme.Space2, 0, 0, 0).Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween)
		if glassShell {
			actions.Wrap()
		}
		actions.Children(func() {
			trashIc := icons.Trash
			delBtn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{
				ID:       "ai-provider-delete-" + p.ID,
				Label:    theme.Tr("删除", "Delete"),
				Leading:  &trashIc,
				Style:    bui.ButtonDanger,
				Disabled: !canDelete,
				Height:   theme.HeightCompact,
				PaddingX: theme.Space10,
			})
			if !canDelete {
				bui.Tooltip(cUI, delBtn, theme.Tr("至少保留一家 API 供应商", "Keep at least one provider"))
			} else if delBtn.Clicked() {
				_ = c.RemoveProviderEntry(p.ID)
			}

			testLabel := theme.Tr("测试连接", "Test connection")
			testIc := icons.Zap
			testStyle := bui.ButtonSecondary
			testAlwaysDuo := true
			if testing {
				testLabel = theme.Tr("测试中…", "Testing…")
			} else if testOK {
				testLabel = theme.Tr("已连接", "Connected")
				testIc = icons.Check
				testStyle = bui.ButtonSuccess
				testAlwaysDuo = false
			}
			testBtn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{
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
			if testBtn.Clicked() && !testing {
				c.runProviderConnectionTestAsync(p.ID)
			}
		})

		if testErr != "" {
			ui.Text(cUI, testErr).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.Danger)
		}
	})
}

// renderAgentStatusHint only shows up when the CLI needs attention (missing,
// signed out, failed); a healthy agent is a single row with nothing to tune.
func (c *Controller) renderAgentStatusHint(cUI *ui.Context, pal theme.Palette, k model.BackendKind, st BackendStatus, hasSt bool) {
	suffix := backendProbeSuffix(k)
	installCmd, loginCmd := AgentDriverGuide(k)

	c.mu.RLock()
	probing := c.settingsAgentProbing[k]
	c.mu.RUnlock()

	var text, cmd string
	isErr := false
	if hasSt {
		switch st.State {
		case BackendStateMissing:
			text = theme.Tr("缺少 CLI，请安装后重检", "CLI missing. Install and recheck.")
			if strings.TrimSpace(st.Message) != "" {
				text = st.Message
			}
			cmd = installCmd
		case BackendStateUnauth:
			text = theme.Tr("请在终端登录 CLI", "Sign in via terminal")
			if loginCmd == "" && strings.TrimSpace(st.Message) != "" {
				text = st.Message
			}
			cmd = loginCmd
		case BackendStateUnsupported:
			text = strings.TrimSpace(st.Message)
			if text == "" {
				text = theme.Tr("CLI 版本不兼容，请升级重试", "Unsupported CLI. Update and retry")
			}
			cmd = installCmd
			isErr = true
		case BackendStateError:
			text = strings.TrimSpace(st.Message)
			if text == "" {
				text = theme.Tr("CLI 检测失败，请检查路径", "CLI check failed. Verify path")
			}
			isErr = true
		}
	}
	if text == "" {
		return
	}
	textCol := pal.TextSecondary
	if isErr {
		textCol = pal.Danger
	}

	ui.Row(cUI.Key("ag-hint-"+suffix)).FillWidth().MinWidth(0).Wrap().
		Padding(0, 0, theme.Space12, theme.Space24+theme.Space6).Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(cUI, text).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(textCol).Grow(1).MinWidth(120)
		ui.Row(cUI).Gap(theme.Space6).AlignItems(ui.Center).MinWidth(0).Wrap().Children(func() {
			if cmd != "" {
				cpIc := icons.Copy
				cpBtn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{
					ID:       "ai-agent-copy-cmd-" + suffix,
					Label:    cmd,
					Leading:  &cpIc,
					Style:    bui.ButtonSecondary,
					Height:   theme.HeightCompact,
					PaddingX: theme.Space10,
				})
				if cpBtn.Clicked() {
					cUI.WriteClipboard(cmd)
				}
			}
			probeLabel := theme.Tr("重新检测", "Recheck")
			if probing {
				probeLabel = theme.Tr("检测中…", "Checking…")
			}
			probeIc := icons.Refresh
			reprobeBtn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{
				ID:       "ai-agent-reprobe-" + suffix,
				Label:    probeLabel,
				Leading:  &probeIc,
				Style:    bui.ButtonSecondary,
				Disabled: probing,
				Loading:  probing,
				Height:   theme.HeightCompact,
				PaddingX: theme.Space10,
			})
			if reprobeBtn.Clicked() && !probing {
				c.reprobeSingleBackendAsync(k)
			}
		})
	})
}

func (c *Controller) reprobeSingleBackendAsync(kind model.BackendKind) {
	c.mu.Lock()
	if c.settingsAgentProbing == nil {
		c.settingsAgentProbing = make(map[model.BackendKind]bool)
	}
	if c.settingsAgentProbeSeq == nil {
		c.settingsAgentProbeSeq = make(map[model.BackendKind]uint64)
	}
	if c.settingsAgentProbing[kind] {
		c.mu.Unlock()
		return
	}
	c.settingsAgentProbing[kind] = true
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
		c.mu.Lock()
		if c.settingsAgentProbeSeq[kind] != seq {
			c.mu.Unlock()
			return
		}
		c.settingsAgentProbing[kind] = false
		c.backendStatuses[kind] = st
		c.ensureValidSelectionLocked()
		refreshModels := !c.mockResponder && (st.State == BackendStateReady || st.State == BackendStateInstalled)
		c.mu.Unlock()
		if refreshModels {
			c.refreshModelsAsync(kind)
		}
		c.requestRedraw()
	}()
}

// Drafts belong to one open dialog. A preset never borrows another preset's key.
type providerDraft struct {
	name, url, key string
	details        bool
}

func (c *Controller) selectProviderDraftLocked(id string) {
	if c.addProvPreset == id {
		return
	}
	p := findProviderPreset(id)
	if p == nil {
		return
	}
	c.resetDraftTestLocked()
	c.addProvShowKey = false
	c.addProvPreset = id
	if _, ok := c.addProvDrafts[id]; !ok {
		c.addProvDrafts[id] = providerDraft{name: theme.Tr(p.Zh, p.En), url: p.BaseURL}
	}
}

func (c *Controller) closeProviderDraftLocked() {
	c.resetDraftTestLocked()
	c.addProvModalOpen = false
	c.addProvShowKey = false
	c.addProvPreset = ""
	c.addProvDrafts = nil
}

func (c *Controller) openAddProviderModal() {
	c.mu.Lock()
	c.modelMgrOpen = false
	c.closeProviderDraftLocked()
	c.addProvModalOpen = true
	c.addProvDrafts = make(map[string]providerDraft)
	c.selectProviderDraftLocked("openai")
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) updateProviderDraft(id string, draft providerDraft) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.addProvModalOpen || c.addProvPreset != id {
		return
	}
	prev := c.addProvDrafts[id]
	if prev.key != draft.key || prev.url != draft.url {
		c.resetDraftTestLocked()
	}
	c.addProvDrafts[id] = draft
}

const (
	providerURLField = "ai-add-provider-baseurl"
	providerKeyField = "ai-add-provider-apikey"
)

// Test and submit validate the same snapshot before normalizing it. A blank
// custom URL must never silently fall back to the preset's public endpoint.
func (c *Controller) checkedProviderDraftLocked() (providerDraft, bool) {
	if !c.addProvModalOpen || c.addProvTest != nil {
		return providerDraft{}, false
	}
	id := c.addProvPreset
	d := c.addProvDrafts[id]
	endpoint, err := providerEndpoint(d.url)
	if err != nil {
		d.details = true
		c.addProvDrafts[id] = d
		c.addProvErrorField = providerURLField
		c.addProvFocusField = providerURLField
		c.addProvTestErr = err.Error()
		return providerDraft{}, false
	}
	if providerKeyRequired(id, endpoint.Hostname()) && strings.TrimSpace(d.key) == "" {
		c.addProvErrorField = providerKeyField
		c.addProvFocusField = providerKeyField
		c.addProvTestErr = theme.Tr("请输入 API 密钥", "Enter an API key")
		return providerDraft{}, false
	}
	c.addProvErrorField = ""
	c.addProvFocusField = ""
	c.addProvTestErr = ""
	return d, true
}

func (c *Controller) submitProviderDraft() bool {
	c.mu.Lock()
	id := c.addProvPreset
	draft, ok := c.checkedProviderDraftLocked()
	c.mu.Unlock()
	if !ok {
		c.requestRedraw()
		return false
	}
	// The modal submit handler runs synchronously on the UI thread.
	if _, err := c.AddProviderEntry(id, draft.name, findProviderPreset(id).Protocol, draft.url, draft.key); err != nil {
		c.mu.Lock()
		c.resetDraftTestLocked()
		c.addProvTestErr = err.Error()
		c.mu.Unlock()
		c.requestRedraw()
		return false
	}
	return true
}

func (c *Controller) renderAddProviderModal(cUI *ui.Context, pal theme.Palette) {
	c.mu.Lock()
	open := c.addProvModalOpen
	id := c.addProvPreset
	draft := c.addProvDrafts[id]
	showKey := c.addProvShowKey
	testing := c.addProvTest != nil
	testOK := c.addProvTestOK
	testErr, errorField := c.addProvTestErr, c.addProvErrorField
	focusField := c.addProvFocusField
	c.addProvFocusField = ""
	c.mu.Unlock()
	if !open {
		return
	}

	title := theme.Tr("添加供应商", "Add provider")
	bui.Dialog(cUI, "ai-add-provider-modal", title, &open, bui.ModalLayout{
		Width: 436, MaxHeight: 540, Centered: true, NoScroll: true,
	}, func() {
		ui.Column(cUI).FillWidth().MinWidth(0).MinHeight(0).Padding(theme.Space16).Gap(theme.Space12).Children(func() {
			ui.Row(cUI).FillWidth().MinWidth(0).Shrink(0).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
				ui.Text(cUI, title).FontSize(theme.FontTitle).FontWeight(theme.WeightTitle).TextColor(pal.Text).Grow(1).MinWidth(0)
				closeBtn := bui.IconButton(cUI, icons.Close, bui.IconButtonOptions{
					ID: "ai-add-provider-close", Label: theme.Tr("取消", "Cancel"), Variant: bui.IconPlain,
				})
				if closeBtn.Clicked() {
					open = false
				}
			})

			_, vh := cUI.Size()
			fields := bui.Scroll(cUI.Key("ai-add-provider-scroll")).FillWidth().MinWidth(0).MinHeight(0).Gap(theme.Space12)
			if vh < 520 {
				fields.Margin(0, -theme.Space12, 0, 0).Padding(0, theme.Space12, 0, 0)
			}
			bui.Probe(fields, "ai-add-provider-scroll")
			fields.Children(func() {
				var active int
				choices := make([]bui.SegmentOption, len(providerPresets))
				for i, p := range providerPresets {
					if p.ID == id {
						active = i
					}
					label := theme.Tr(p.Zh, p.En)
					switch p.ID {
					case "openai":
						label = "OpenAI"
					case "anthropic":
						label = "Claude"
					}
					choices[i] = bui.SegmentOption{ID: "ai-preset-" + p.ID, Label: label, Tooltip: theme.Tr(p.Zh, p.En)}
				}
				if bui.SegmentedControlWithOptions(cUI, "ai-presets", &active, choices, bui.SegmentedControlOptions{
					AccessibilityLabel: theme.Tr("供应商模板", "Provider preset"), FillWidth: true,
				}) {
					c.mu.Lock()
					c.selectProviderDraftLocked(providerPresets[active].ID)
					c.mu.Unlock()
					c.requestRedraw()
					return
				}

				renderError := func(field string) {
					if testErr != "" && errorField == field {
						msg := ui.Text(cUI, testErr).FillWidth().MinWidth(0).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.Danger).Role(ui.RoleStatus)
						bui.Probe(msg, "ai-add-provider-test-err")
						if focusField == field || field == "" {
							bui.RevealOnHighlight(msg, true)
						}
					}
				}
				preset := findProviderPreset(id)
				endpoint, endpointErr := providerEndpoint(draft.url)
				if !preset.KeyOnly {
					chevron := icons.ChevronRight
					if draft.details {
						chevron = icons.ChevronDown
					}
					if bui.SettingsTextAction(cUI, "ai-add-provider-details", theme.Tr("接口地址与名称", "Base URL and name"), &chevron).Expanded(draft.details).Clicked() {
						draft.details = !draft.details
						if !draft.details && errorField == providerURLField {
							draft.details = true
							focusField = providerURLField
						}
						c.updateProviderDraft(id, draft)
					}
				}
				ui.Column(cUI.Key("provider-fields-" + id)).FillWidth().MinWidth(0).Gap(theme.Space6).Children(func() {
					if draft.details {
						for _, field := range []struct {
							id, label, placeholder string
							value                  *string
						}{
							{providerURLField, theme.Tr("接口地址", "Base URL"), "https://api.example.com/v1", &draft.url},
							{"ai-add-provider-name", theme.Tr("名称", "Name"), theme.Tr(preset.Zh, preset.En), &draft.name},
						} {
							ui.Text(cUI, field.label).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
							frame, in := bui.TextInput(cUI, field.value, bui.TextInputOptions{ID: field.id, Label: field.label, Placeholder: field.placeholder, Height: theme.HeightControl})
							frame.FillWidth().MinWidth(0)
							if focusField == field.id {
								in.Focus()
							}
							if in.Changed() {
								c.updateProviderDraft(id, draft)
							}
							renderError(field.id)
						}
					} else if endpointErr == nil {
						target := bui.FadeText(cUI, endpoint.Host).FillWidth().MinWidth(0).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
						bui.Tooltip(cUI, target, draft.url)
					}
					keyLabel := theme.Tr("API 密钥", "API key")
					if endpointErr == nil && !providerKeyRequired(id, endpoint.Hostname()) {
						keyLabel = theme.Tr("API 密钥（可选）", "API key (optional)")
					}
					ui.Text(cUI, keyLabel).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
					ui.Row(cUI).FillWidth().MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
						frame, in := bui.TextInput(cUI, &draft.key, bui.TextInputOptions{ID: providerKeyField, Label: keyLabel, Placeholder: "sk-…", Password: !showKey, Height: theme.HeightControl})
						frame.Grow(1).Basis(0).MinWidth(0)
						if focusField == providerKeyField {
							in.Focus()
						}
						if in.Changed() {
							c.updateProviderDraft(id, draft)
						}
						lbl, eye := theme.Tr("显示密钥", "Show API key"), icons.Eye
						if showKey {
							lbl, eye = theme.Tr("隐藏密钥", "Hide API key"), icons.EyeOff
						}
						if bui.IconButton(cUI, eye, bui.IconButtonOptions{ID: "ai-add-toggle-key", Label: lbl, Tooltip: lbl, Variant: bui.IconPlain}).Clicked() {
							c.mu.Lock()
							c.addProvShowKey = !showKey
							c.mu.Unlock()
						}
					})
					renderError(providerKeyField)
					renderError("")
				})

			})
			vw, _ := cUI.Size()
			stacked := vw < 320
			footer := ui.Row(cUI.Key("ai-add-provider-footer")).FillWidth().Shrink(0).MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween)
			if stacked {
				footer.Column()
			}
			footer.Children(func() {
				action := func(id, label string, style bui.ActionButtonStyle, disabled bool) ui.Element {
					btn := bui.ActionButton(cUI, id, label, nil, style, disabled)
					if stacked {
						btn.FillWidth()
					} else {
						btn.Basis(0).Grow(1).MinWidth(0)
					}
					return btn
				}
				label := theme.Tr("测试连接", "Test connection")
				style := bui.ButtonSecondary
				if testing {
					label = theme.Tr("停止测试", "Stop test")
				} else if testOK {
					label, style = theme.Tr("已连接", "Connected"), bui.ButtonSuccess
				}
				if action("ai-add-provider-test", label, style, false).Clicked() {
					if testing {
						c.mu.Lock()
						c.resetDraftTestLocked()
						c.mu.Unlock()
						c.requestRedraw()
					} else {
						c.runAddDraftConnectionTestAsync()
					}
				}
				if action("ai-add-provider-submit", theme.Tr("添加并启用", "Add & enable"), bui.ButtonPrimary, testing).Clicked() && !testing && c.submitProviderDraft() {
					open = false
				}
			})
		})
	})
	if !open {
		c.mu.Lock()
		c.closeProviderDraftLocked()
		c.mu.Unlock()
	}
}

func (c *Controller) openAddAgentModal() {
	c.mu.Lock()
	c.modelMgrOpen = false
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
	c.addAgentProbe = nil
	c.addAgentStatus = st
	c.addAgentHasStatus = hasSt
	c.addAgentCopiedCmd = ""
	c.addAgentErr = ""
	c.agentPicker = agentPickerState{index: c.agentPicker.index}
	shouldProbe := !c.mockResponder
	c.mu.Unlock()

	if shouldProbe {
		c.probeAllBackendsAsync()
	}
	c.requestRedraw()
}

// Each edit gets a distinct probe, even when reopening the same agent.
type agentProbe struct {
	kind model.BackendKind
	path string
}

func (c *Controller) runAddAgentProbeAsync() {
	c.mu.Lock()
	if !c.addAgentModalOpen || c.addAgentStep != 2 || c.addAgentProbe != nil {
		c.mu.Unlock()
		return
	}
	kind := c.addAgentKind
	probe := &agentProbe{kind: kind, path: c.backendsCfg.Adapters[string(kind)].BinaryPath}
	ov, hasOv := c.statusOverrides[kind]
	c.addAgentProbe = probe
	c.addAgentErr = ""
	c.mu.Unlock()
	c.requestRedraw()

	go func() {
		st := ov
		if !hasOv || strings.TrimSpace(probe.path) != "" {
			st = ProbeBackendWithPath(probe.kind, probe.path)
		}
		c.mu.Lock()
		if c.addAgentProbe != probe {
			c.mu.Unlock()
			return
		}
		c.addAgentProbe = nil
		if c.backendsCfg.Adapters[string(probe.kind)].BinaryPath == probe.path {
			c.addAgentStatus = st
			c.addAgentHasStatus = true
			if st.State != BackendStateMissing || strings.TrimSpace(probe.path) == "" {
				c.backendStatuses[probe.kind] = st
			}
		}
		c.mu.Unlock()
		c.requestRedraw()
	}()
}

func (c *Controller) renderAddAgentModal(cUI *ui.Context, pal theme.Palette, backends model.AIBackendsConfig) {
	c.mu.RLock()
	open := c.addAgentModalOpen
	step := c.addAgentStep
	selKind := c.addAgentKind
	draftName := c.addAgentName
	probing := c.addAgentProbe != nil
	curStatus := c.addAgentStatus
	hasCurStatus := c.addAgentHasStatus
	copiedCmd := c.addAgentCopiedCmd
	errMsg := c.addAgentErr
	isMock := c.mockResponder
	if !hasCurStatus {
		if st, ok := c.backendStatuses[selKind]; ok {
			curStatus, hasCurStatus = st, true
		} else if ov, ok := c.statusOverrides[selKind]; ok {
			curStatus, hasCurStatus = ov, true
		}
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
	p := &c.agentPicker
	manual := selKind == "" || isCustomACP(selKind)
	title := theme.Tr("添加 Agent", "Add agent")
	width := float32(612)
	if step == 2 {
		width = 486
	}
	modalID := "ai-add-agent-modal"
	if step == 2 {
		modalID += "-details"
	}
	bui.Dialog(cUI, modalID, title, &modalOpen, bui.ModalLayout{Width: width, MaxHeight: 720, Centered: true}, func() {
		ui.Column(cUI).FillWidth().MinWidth(0).Padding(theme.Space16, theme.Space20).Gap(theme.Space12).Children(func() {
			if step == 1 {
				c.renderAgentCatalog(cUI, pal, backends, &modalOpen)
				return
			}
			// Step 2: environment check + display name
			ui.Row(cUI).FillWidth().MinWidth(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space8).Children(func() {
				ui.Row(cUI).Gap(theme.Space8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					backBtn := bui.IconButton(cUI, icons.ChevronLeft, bui.IconButtonOptions{
						ID:      "ai-add-agent-back",
						Label:   theme.Tr("返回", "Back"),
						Tooltip: theme.Tr("返回", "Back"),
						Variant: bui.IconPlain,
					})
					if backBtn.Clicked() {
						c.mu.Lock()
						c.addAgentStep = 1
						c.addAgentProbe = nil
						c.addAgentErr = ""
						c.mu.Unlock()
					}
					label := backendLabel(selKind)
					if manual {
						label = theme.Tr("配置 ACP Agent", "Set up ACP agent")
						icons.Duo(cUI, icons.ToolTerminal, 18, false)
					} else {
						icons.Brand(cUI, selKind, 18, pal.AgentMark(string(selKind)))
					}
					bui.FadeText(cUI, label).FontSize(theme.FontTitle).FontWeight(theme.WeightTitle).TextColor(pal.Text).Grow(1).MinWidth(0)
				})
				closeBtn := bui.IconButton(cUI, icons.Close, bui.IconButtonOptions{
					ID:      "ai-add-agent-close",
					Label:   theme.Tr("关闭", "Close"),
					Variant: bui.IconPlain,
				})
				if closeBtn.Clicked() {
					modalOpen = false
				}
			})

			var autoBin string
			var hasAutoBin bool
			if !manual {
				autoBin, hasAutoBin = resolveAutoCLIBinary(string(selKind))
			}
			if manual {
				c.renderManualCommand(cUI, pal)
			} else {
				installCmd, loginCmd := AgentDriverGuide(selKind)
				ui.Column(cUI).FillWidth().MinWidth(0).Padding(theme.Space10, theme.Space12).Gap(theme.Space8).Radius(theme.RadiusMD).
					Background(pal.AISurface().RailBG).Children(func() {
					var statusLine, actionCmd, tag, binPath string
					if probing {
						statusLine = theme.Tr("检测程序与登录状态…", "Checking executable and login…")
					} else if hasCurStatus {
						ver := formatBackendVersionTag(curStatus, true)
						switch curStatus.State {
						case BackendStateReady, BackendStateInstalled:
							statusLine = theme.Tr("已找到 CLI", "CLI found")
							tag = ver
						case BackendStateUnauth:
							statusLine = theme.Tr("已找到 CLI，请在终端登录", "CLI found. Sign in via terminal.")
							if loginCmd == "" && curStatus.Message != "" {
								statusLine = curStatus.Message
							}
							actionCmd = loginCmd
						case BackendStateUnsupported:
							statusLine = curStatus.Message
							if statusLine == "" {
								statusLine = theme.Tr("CLI 版本不兼容，请升级重试", "Unsupported CLI. Update and retry")
							}
							actionCmd = installCmd
						case BackendStateError:
							if strings.TrimSpace(curStatus.Message) != "" {
								statusLine = curStatus.Message
							} else {
								statusLine = theme.Tr("未找到 CLI，请检查安装或路径", "CLI missing. Check installation or path.")
							}
							actionCmd = installCmd
						default:
							if strings.TrimSpace(curStatus.Message) != "" {
								statusLine = curStatus.Message
							} else {
								statusLine = theme.Tr("PATH 中未找到 CLI", "CLI not in PATH")
							}
							actionCmd = installCmd
						}
					} else if hasAutoBin {
						statusLine = theme.Tr("已找到程序", "Executable found")
						binPath = autoBin
					} else {
						statusLine = theme.Tr("PATH 中未找到 CLI", "CLI not in PATH")
						actionCmd = installCmd
					}

					ui.Row(cUI).FillWidth().MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
						ic := icons.HelpCircle
						icCol := pal.TextSecondary
						if hasCurStatus && (curStatus.State == BackendStateReady || curStatus.State == BackendStateInstalled) {
							ic = icons.Check
							icCol = pal.Accent
						}
						if binPath != "" {
							ui.Row(cUI).Gap(theme.Space8).AlignItems(ui.Center).Shrink(0).Children(func() {
								icons.Draw(cUI, ic, 15, pal.DuoIconColors(icCol))
								ui.Text(cUI, statusLine).FontSize(theme.FontBody).TextColor(pal.Text).SingleLine()
							})
							pathText := ui.Text(cUI, binPath).Font("monospace").FontSize(theme.FontMeta).FixedLineHeight(theme.LineMeta).
								TextColor(pal.TextSecondary).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
							bui.Tooltip(cUI, pathText, binPath)
						} else {
							ui.Row(cUI).Gap(theme.Space8).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(theme.Space24 * 5).Children(func() {
								icons.Draw(cUI, ic, 15, pal.DuoIconColors(icCol))
								ui.Text(cUI, statusLine).FontSize(theme.FontBody).TextColor(pal.Text).Shrink(1).MinWidth(0)
							})
							trailingMetaBadge(cUI, tag)
						}
					})

					if actionCmd != "" {
						cmdRow := ui.Row(cUI).FillWidth().MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween).
							Padding(6, 10)
						if theme.GlassShellEnabled() {
							g := pal.Glass(false)
							cmdRow.Radius(theme.RadiusListG).Background(g.ControlBG).Border(1, g.ControlBorder)
						} else {
							cmdRow.Radius(theme.RadiusSM).Background(pal.Card)
						}
						cmdRow.Children(func() {
							cmdText := ui.Text(cUI, actionCmd).Font("monospace").FontSize(theme.FontSmall).TextColor(pal.TextSecondary).
								Grow(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
							bui.Tooltip(cUI, cmdText, actionCmd)
							cpLbl := theme.Tr("复制", "Copy")
							cpIc := icons.Copy
							if copiedCmd == actionCmd {
								cpLbl = theme.Tr("已复制", "Copied")
								cpIc = icons.Check
							}
							cpBtn := bui.ActionButton(cUI, "ai-add-agent-copy-cmd", cpLbl, &cpIc, bui.ButtonSecondary, false)
							if cpBtn.Clicked() {
								cUI.WriteClipboard(actionCmd)
								c.mu.Lock()
								c.addAgentCopiedCmd = actionCmd
								c.mu.Unlock()
							}
						})
					}
				})

			}
			ui.Column(cUI).FillWidth().MinWidth(0).Gap(theme.Space10).Children(func() {
				ui.Column(cUI.Key("ai-add-agent-name-col")).FillWidth().MinWidth(0).Gap(theme.Space6).Children(func() {
					ui.Text(cUI, theme.Tr("显示名称", "Display name")).FontSize(theme.FontBody).TextColor(pal.TextSecondary).SingleLine()
					nm := draftName
					nmFrame, nmIn := bui.TextInput(cUI, &nm, bui.TextInputOptions{
						ID:          "ai-add-agent-name",
						Placeholder: theme.Tr("Agent 名称", "Agent name"),
						Height:      theme.HeightControl,
					})
					nmFrame.FillWidth().MinWidth(0).Radius(theme.RadiusMD)
					if nmIn.Changed() {
						c.mu.Lock()
						c.addAgentName = nm
						c.mu.Unlock()
					}
				})

			})

			c.renderAgentAccess(cUI, pal, selKind)
			if errMsg != "" {
				ui.Box(cUI.Key("ai-add-agent-err")).FillWidth().MinWidth(0).Padding(theme.Space8, theme.Space12).Radius(theme.RadiusMD).
					Background(pal.DangerSurface).Children(func() {
					ui.Text(cUI, errMsg).FontSize(theme.FontBody).TextColor(pal.Danger)
				})
			}

			ui.Row(cUI.Key("ai-add-agent-footer")).FillWidth().MinWidth(0).Wrap().Padding(theme.Space4, 0, 0, 0).Gap(theme.Space8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				if !manual {
					reLbl := theme.Tr("重新检测", "Recheck")
					if probing {
						reLbl = theme.Tr("检测中…", "Checking…")
					}
					reIc := icons.Refresh
					reBtn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{
						ID:       "ai-add-agent-probe",
						Label:    reLbl,
						Leading:  &reIc,
						Style:    bui.ButtonSecondary,
						Disabled: probing,
						Loading:  probing,
					})
					if reBtn.Clicked() && !probing {
						c.runAddAgentProbeAsync()
					}

				} else {
					ui.Box(cUI).Grow(1)
				}
				ui.Row(cUI).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
					subLbl := theme.Tr("添加并启用", "Add & enable")
					if backends.Adapters[string(selKind)].Added {
						subLbl = theme.Tr("保存", "Save")
					}
					subIc := icons.Check
					disabled := probing || (p.access == "full" && !p.consent) || (manual && (strings.TrimSpace(p.command) == "" || strings.TrimSpace(draftName) == ""))
					submitBtn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{ID: "ai-add-agent-submit", Label: subLbl, Leading: &subIc, Style: bui.ButtonPrimary, Disabled: disabled})
					if submitBtn.Clicked() && !disabled {
						hasCustomBin := strings.TrimSpace(backends.Adapters[string(selKind)].BinaryPath) != ""
						if !manual && !isMock && !hasSelOverride && !hasAutoBin && !hasCustomBin && (!hasCurStatus || curStatus.State == BackendStateMissing) {
							c.mu.Lock()
							c.addAgentErr = theme.Tr("未找到 CLI，请运行上方安装命令后重检。", "CLI missing. Run install command above and recheck.")
							c.mu.Unlock()
							return
						}
						var args []string
						if manual && p.args != "" {
							args = strings.Split(strings.ReplaceAll(p.args, "\r\n", "\n"), "\n")
						}
						if err := c.AddConfiguredAgent(selKind, draftName, p.command, args, p.access); err != nil {
							c.mu.Lock()
							c.addAgentErr = err.Error()
							c.mu.Unlock()
						} else {
							modalOpen = false
						}
					}
				})
			})
		})
	})

	if !modalOpen {
		c.mu.Lock()
		c.addAgentModalOpen = false
		c.addAgentProbe = nil
		c.mu.Unlock()
	}
}

func (c *Controller) renderGeneralFeaturesSection(cUI *ui.Context, pal theme.Palette, annotOpen bool) {
	c.mu.Lock()
	changed, needRefresh := c.ensureValidAnnotationConfigLocked()
	annotCfg := c.annotCfg
	kind := annotCfg.Backend
	if kind == "" {
		kind = model.BackendBuiltin
	}
	lbl := c.modelLabelLocked(kind, strings.TrimSpace(annotCfg.Model))
	tipGroup, tipModel := c.modelLabelPartsLocked(kind, strings.TrimSpace(annotCfg.Model))
	_, effAnnotThinking := c.modelThinkingStateLocked(kind, strings.TrimSpace(annotCfg.Model), annotCfg.Thinking)
	annotModelStatus := c.modelStatus[kind]
	if status := c.providerModelStat[annotCfg.Provider]; status != "" {
		annotModelStatus = status
	}
	canRefresh := needRefresh != "" && c.providerCfg.Enabled && !c.mockResponder && (changed || annotModelStatus == "")
	c.mu.Unlock()
	if canRefresh {
		c.refreshProviderModelsAsync(annotCfg.Provider, false)
	}
	if lbl == "" {
		lbl = c.agentLabel(kind)
	}
	thinkLbl := thinkingDisplayLabel(effAnnotThinking)
	if tipModel == "" {
		tipModel = lbl
	}
	annotErr := strings.TrimPrefix(annotModelStatus, "error:")
	if annotErr == annotModelStatus {
		annotErr = ""
	}

	if annotCfg.Model == "" {
		lbl = theme.Tr("选择模型", "Select model")
	}
	bui.SettingsGroupWithIcon(cUI, func() {
		icons.Draw(cUI, icons.Sliders, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
	}, theme.Tr("默认模型", "Default model"), nil, func() {
		bui.SettingsRow(cUI, theme.Tr("批注与插件", "Annotations & plugins"), func() {
			if annotCfg.Provider == "" && annotCfg.Model == "" {
				ui.Text(cUI, theme.Tr("先启用 API 供应商", "Enable an API provider")).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
				return
			}
			glassShell := theme.GlassShellEnabled()
			trigH := theme.HeightControl
			trigRad := theme.RadiusMD
			if glassShell {
				trigH = theme.HeightCompact
				trigRad = theme.RadiusPill
			}
			trig := ui.ButtonBase(cUI.Key("annotation-model-trigger")).Height(trigH).PaddingX(theme.Space12).Gap(theme.Space8).
				MaxWidth(360).Shrink(1).MinWidth(0).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).Radius(trigRad).Cursor(ui.CursorPointer).
				Label(lbl)
			bui.RichTooltip(cUI, trig, bui.TooltipSpec{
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
			ais := pal.AISurface()
			hovered := trig.Hovered()
			pressed := trig.Pressed()
			if glassShell {
				bui.GlassControlSurface(trig, hovered, pressed, annotOpen).Radius(theme.RadiusPill)
			} else {
				bg := ais.CapsuleBG
				if annotOpen {
					bg = settingsSelectedSurface(pal)
				} else if pressed {
					bg = ais.SelectedBG
				} else if hovered {
					bg = ais.HoverBG
				}
				bui.AnimateSurfaceColors(trig, bg, ui.Transparent, false)
			}
			bui.TactileCard(trig, hovered, pressed, false, false)
			trig.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				c.mu.Lock()
				c.annotMenuTriggerBox = r
				c.mu.Unlock()
				bui.RecordBounds("annotation-model-trigger", r)
			})
			trig.Children(func() {
				ui.Row(cUI).Gap(theme.Space8).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
					icons.Brand(cUI, kind, theme.IconAction, pal.Text)
					ui.Text(cUI, lbl).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightControl).TextColor(pal.Text).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
				})
				ui.Row(cUI).Gap(theme.Space6).AlignItems(ui.Center).Shrink(0).Children(func() {
					trailingMetaBadge(cUI, thinkLbl)
					modelPickerChevron(cUI, trig, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), annotOpen, hovered || pressed)
				})
			})
			if trig.Clicked() {
				c.mu.Lock()
				c.annotMenuOpen = !c.annotMenuOpen
				nextOpen := c.annotMenuOpen
				if nextOpen {
					c.modelMgrOpen = false
					c.annotMenuSearch = ""
					_, _ = c.ensureValidAnnotationConfigLocked()
				}
				c.mu.Unlock()
				if nextOpen {
					c.refreshAnnotationModelsAsync(model.BackendBuiltin)
				}
			}
		})

		if annotErr != "" {
			ui.Text(cUI, annotErr).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
		}

		settingsHint(cUI, pal, theme.Tr("聊天栏另选对话模型。", "Choose chat models separately in chat."))
		c.renderDeepAISettingRow(cUI)
	})
}

func (c *Controller) renderAnnotationModelPopover(cUI *ui.Context, pal theme.Palette) {
	c.mu.RLock()
	trigger := c.annotMenuTriggerBox
	activeKind := model.BackendBuiltin
	annotCfg := c.annotCfg
	query := strings.TrimSpace(c.annotMenuSearch)
	normPrimary := normalizeProviderConfig(c.providerCfg).Provider
	choices := c.visibleModelsLocked(activeKind)
	status := c.modelStatus[activeKind]
	annotThinkLevels, effAnnotThinking := c.modelThinkingStateLocked(activeKind, strings.TrimSpace(annotCfg.Model), annotCfg.Thinking)
	c.mu.RUnlock()

	winW, winH := cUI.Size()
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{X: max(winW-220, 16), Y: max(winH-120, 80), W: 180, H: 34}
	}

	popW := min(float32(316), max(winW-16, 260))
	targetH := float32(296)
	spec := bui.PlaceAbove(trigger).WithAlignX(bui.AlignX{Kind: bui.AlignRight})
	maxH := bui.MaxHeightForSpec(spec, winW, winH, targetH)
	popH := min(targetH, maxH)

	glassShell := theme.GlassShellEnabled()
	g := pal.Glass(false)
	sepW := float32(1)
	sepCol := pal.Hairline
	if glassShell {
		sepW = theme.GlassBorderWidth
		sepCol = g.SettingsRowDivider
	}

	searchH := float32(38)
	footerH := theme.HeightCompact + theme.Space6*2 + sepW
	if len(annotThinkLevels) == 0 {
		footerH = 0
	}
	listViewportNoSearch := max(popH-footerH, 64)
	// Keep the refresh button reachable even for short lists.
	scrollH := max(listViewportNoSearch-searchH, 64)

	pick := func(value string) {
		c.mu.Lock()
		defer c.mu.Unlock()
		next := c.annotCfg
		next.Backend, next.Model = model.BackendBuiltin, value
		next.Provider, _ = splitProviderModelRef(value)
		if next.Provider == "" {
			next.Provider = normPrimary
		}
		if err := c.saveAnnotationConfigLocked(next); err != nil {
			files.LogWarnf("ai: save annotation model failed: %v", err)
		}
		c.annotMenuOpen = false
	}

	bui.FloatingMenuPanel(cUI, bui.FloatingMenuPanelOptions{
		ID:            "annotation-model-menu",
		Spec:          spec,
		Width:         popW,
		EstHeight:     targetH,
		MaxHeightCap:  targetH,
		NoPadding:     true,
		FixedHeight:   true,
		DisableMotion: bui.IsProbeEnabled(),
		DisableEsc:    c.annotComposing,
		OnClose: func() {
			c.mu.Lock()
			c.annotMenuOpen = false
			c.annotComposing = false
			c.mu.Unlock()
		},
	}, func(panel ui.Element, _ bui.FloatingMenuLayout) {
		panel.Children(func() {
			ui.Row(cUI).Grow(1).MinHeight(0).FillWidth().MinWidth(0).AlignItems(ui.Stretch).Children(func() {
				annotCol := ui.Column(cUI.Key("annot-model-col")).Grow(1).MinWidth(0)
				type annotModelCursorKey struct{}
				annotCursor := ui.Local(annotCol, annotModelCursorKey{}, func() int { return -1 })
				bui.ObserveMenuPointer(cUI, annotCol, annotCursor)
				type indexedAnnotChoice struct {
					idx   int
					opt   ModelOption
					score int
				}
				type annotFilterCacheKey struct{}
				type annotFilterCache struct {
					valid    bool
					query    string
					count    int
					hash     uint64
					filtered []indexedAnnotChoice
				}
				annotCache := ui.Local(annotCol, annotFilterCacheKey{}, func() annotFilterCache { return annotFilterCache{} })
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
					ui.Row(cUI).FillWidth().MinWidth(0).Height(searchH).PaddingX(theme.Space10).Gap(theme.Space8).
						AlignItems(ui.Center).BorderWidth(0, 0, sepW, 0).BorderColor(sepCol).Children(func() {
						icons.Draw(cUI, icons.FindSearch, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
						in := bui.InlineInput(cUI, &c.annotMenuSearch, bui.TextInputOptions{
							ID: "annotation-model-search", Height: theme.HeightCompact, AutoFocus: true,
							Placeholder: theme.Tr("搜索模型", "Search models"),
						}).CaretWidth(2).Bind(&c.annotSearchHandle)
						composing := in.Composing()
						c.annotComposing = composing
						if in.Changed() {
							*annotCursor = 0
							c.annotMenuScroll.Y = 0
							query = strings.TrimSpace(c.annotMenuSearch)
							filteredAnnot = filterAnnotChoices(query)
						}
						in.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
							if composing {
								return false
							}
							switch k.Key {
							case ui.KeyEscape:
								c.mu.Lock()
								c.annotMenuOpen = false
								c.annotComposing = false
								c.mu.Unlock()
								return true
							case ui.KeyDown:
								if len(filteredAnnot) > 0 {
									*annotCursor = (*annotCursor + 1 + len(filteredAnnot)) % len(filteredAnnot)
								}
								return true
							case ui.KeyUp:
								if len(filteredAnnot) > 0 {
									if *annotCursor <= 0 {
										*annotCursor = len(filteredAnnot) - 1
									} else {
										*annotCursor--
									}
								}
								return true
							case ui.KeyEnter:
								if *annotCursor >= 0 && *annotCursor < len(filteredAnnot) {
									pick(filteredAnnot[*annotCursor].opt.Value)
									return true
								}
							}
							return false
						}))
						isAnnotLoading := status == "loading"
						annotRefTip := theme.Tr("刷新模型", "Refresh models")
						if isAnnotLoading {
							annotRefTip = theme.Tr("刷新中…", "Refreshing…")
						}
						annotRefBtn := bui.IconButton(cUI, icons.Refresh, bui.IconButtonOptions{
							ID:       "annotation-model-refresh",
							Label:    annotRefTip,
							Tooltip:  annotRefTip,
							Variant:  bui.IconPlain,
							Size:     26,
							IconSize: theme.IconInline,
							Loading:  isAnnotLoading,
						})
						if annotRefBtn.Clicked() && !isAnnotLoading {
							c.forceRefreshAnnotationModelsAsync(activeKind)
						}
					})

					models := bui.Scroll(cUI.Key("annotation-model-list"), &c.annotMenuScroll).
						Grow(1).MinHeight(0).FillWidth().Padding(theme.Space6, theme.Space6, theme.Space8, theme.Space6).Gap(theme.Space2)
					bui.ScrollEdgeFade(models, &c.annotMenuScroll, scrollH)
					models.Children(func() {
						emptyAnnotH := max(scrollH-theme.Space6-theme.Space8-2, 48)
						if len(filteredAnnot) == 0 {
							msg := theme.Tr("暂无模型", "No models")
							if status == "loading" {
								msg = theme.Tr("加载模型…", "Loading models…")
							} else if query != "" && len(choices) > 0 {
								msg = theme.Tr("无匹配项", "No matches")
							} else if strings.HasPrefix(status, "error:") {
								msg = theme.Tr("获取模型失败", "Can’t load models")
							}
							bui.EmptyList(cUI, msg, emptyAnnotH)
							return
						}

						groupAt := func(i int) string { return filteredAnnot[i].opt.Group }
						renderModelRows(cUI, c.annotMenuScroll.Y, scrollH, *annotCursor, len(filteredAnnot), groupAt, func(pos int, group string, tr ui.ElementTransition) {
							if group != "" {
								renderModelGroupHeader(cUI, pal, fmt.Sprintf("annotation-model-grp-%d-%s", pos, group), group, pos == 0, theme.Space10)
							}
							entry := filteredAnnot[pos]
							idx, opt := entry.idx, entry.opt
							isAct := annotCfg.Backend == activeKind && isModelOptionSelected(activeKind, annotCfg.Model, annotCfg.Provider, normPrimary, opt.Value, choices...)
							if renderModelChoice(cUI, pal, fmt.Sprintf("annotation-model-%d", idx), opt.Label, query, isAct, true, pos, *annotCursor, tr) {
								pick(opt.Value)
							}
						})
					})

					// 3. Bottom thinking level bar (dynamic per-model levels; hidden when not configurable).
					if len(annotThinkLevels) > 0 {
						ui.Row(cUI).FillWidth().MinWidth(0).Padding(theme.Space6).Gap(theme.Space6).AlignItems(ui.Center).
							BorderWidth(sepW, 0, 0, 0).BorderColor(sepCol).Children(func() {
							thinkTip := ui.Box(cUI).Size(theme.HeightCompact, theme.HeightCompact).Shrink(0).Center()
							bui.Tooltip(cUI, thinkTip, theme.Tr("思考强度", "Reasoning effort"))
							thinkTip.Children(func() {
								icons.Draw(cUI, icons.ToolThink, theme.IconInline, pal.DuoIconColors(pal.TextSecondary))
							})
							if level, ok := renderThinkingLevelBar(cUI, "annotation-thinking-", annotThinkLevels, effAnnotThinking, false); ok {
								c.mu.Lock()
								next := c.annotCfg
								next.Thinking = level
								if err := c.saveAnnotationConfigLocked(next); err != nil {
									files.LogWarnf("ai: save annotation thinking level failed: %v", err)
								}
								c.mu.Unlock()
							}
						})
					}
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
	target, ok := findProviderEntry(c.providerCfg, provID)
	if !ok {
		c.mu.Unlock()
		return
	}
	c.modelGenSeq++
	gen := c.modelGenSeq
	c.settingsTestGen = gen
	c.settingsTesting = true
	c.settingsTestingProv = target.ID
	c.settingsTestOK = false
	c.settingsTestErr = ""
	c.mu.Unlock()
	c.requestRedraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		body, err := openBuiltinConnectionTest(ctx, target.modelListConfig())
		refresh := false
		c.mu.Lock()
		// Reconciliation clears the tested ID when the endpoint changes.
		// A newer individual or batch refresh also takes precedence.
		if c.settingsTestingProv == target.ID && c.settingsTestGen == gen {
			c.settingsTesting = false
			c.settingsTestOK = err == nil
			c.settingsTestErr = ""
			if err != nil {
				c.settingsTestErr = err.Error()
			} else if c.providerCfg.Enabled && !c.mockResponder && c.providerModelStat[target.ID] != "loading" &&
				c.providerModelGen[target.ID] < gen && c.modelGeneration[model.BackendBuiltin] < gen {
				c.markProviderModelLoadingLocked(target.ID, gen)
				refresh = true
			}
		}
		c.mu.Unlock()
		c.requestRedraw()
		if err != nil {
			return
		}
		if !refresh {
			_ = body.Close()
			return
		}
		if target.Protocol == model.ProtocolAnthropic {
			// The one-item probe is not the paginated catalog.
			_ = body.Close()
			c.loadProviderModels(target, gen)
			return
		}
		page, listErr := readBuiltinModelPage(body)
		c.finishProviderModelRefresh(target.ID, gen, builtinModelIDs(page.Data), listErr)
	}()
}

// A reopened draft can have identical values. Only its own test may publish.
type draftConnectionTest struct {
	cancel context.CancelFunc
}

func (c *Controller) resetDraftTestLocked() {
	if c.addProvTest != nil {
		c.addProvTest.cancel()
		c.addProvTest = nil
	}
	c.addProvTestOK = false
	c.addProvTestErr = ""
	c.addProvErrorField = ""
	c.addProvFocusField = ""
}

func (c *Controller) runAddDraftConnectionTestAsync() {
	c.mu.Lock()
	d, ok := c.checkedProviderDraftLocked()
	if !ok {
		c.mu.Unlock()
		c.requestRedraw()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	test := &draftConnectionTest{cancel: cancel}
	c.addProvTest = test
	c.addProvTestOK = false
	c.addProvTestErr = ""
	draft := model.AIProviderConfig{
		Enabled:  true,
		Provider: c.addProvPreset,
		Protocol: findProviderPreset(c.addProvPreset).Protocol,
		BaseURL:  d.url,
		APIKey:   d.key,
	}
	c.mu.Unlock()
	c.requestRedraw()

	go func() {
		defer cancel()
		err := testBuiltinConnection(ctx, draft)
		c.mu.Lock()
		if c.addProvTest != test {
			c.mu.Unlock()
			return
		}
		c.addProvTest = nil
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

// probeSafeTransition keeps Scheme B enter/exit physics in normal app runs while
// settling layout transitions immediately when layout probes are active so
// frame-0 TargetBounds/TargetCenter probes match hit-test coordinates.
func probeSafeTransition(tr ui.ElementTransition) ui.ElementTransition {
	if bui.IsProbeEnabled() {
		tr.Animation = nil
		tr.Duration = -1
		tr.ExitDuration = -1
	}
	return tr
}

func renderSkinAIIndicator(cUI *ui.Context, pal theme.Palette, spec *theme.ThemeSkinAIIndicator, streaming bool, glintProg float32) {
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
			label = theme.Tr("完成", "Ready")
		}
	}
	opacity := float32(1)
	if !streaming && glintProg > 0 {
		opacity = max(1-glintProg, 0)
		if !cUI.Preferences().ReduceMotion {
			cUI.After(16 * time.Millisecond)
		} else if glintProg < 1 {
			remMs := max(int64(float32(1300)*(1-glintProg))+20, 20)
			cUI.After(time.Duration(remMs) * time.Millisecond)
		}
	}
	ais := pal.AISurface()
	card := ui.Row(cUI.Key("ai-skin-indicator")).FillWidth().Height(36).PaddingX(theme.Space12).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Radius(theme.RadiusMD).
		Background(ais.WellBG)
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
			p.Stroke(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, accent.Alpha(0.75*opacity), theme.RadiusMD, 1.5)
		}
	})
	card.Children(func() {
		ui.Row(cUI.Key("ai-skin-indicator-left")).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			ui.Box(cUI.Key("ai-skin-indicator-dot")).Size(7, 7).Radius(theme.RadiusPill).
				Background(accent.Alpha(opacity))
			ui.Text(cUI, label).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).
				TextColor(pal.Text.Alpha(opacity)).SingleLine()
		})
	})
}

func (c *Controller) renderAIDisabledState(cUI *ui.Context, pal theme.Palette, cfg *model.AIProviderConfig) {
	_, winH := cUI.Size()
	if winH <= 0 {
		winH = 760
	}
	stageH := max(float32(360), winH-theme.TitleBarHeight-theme.Space24*3)
	col := ui.Column(cUI.Key("ai-disabled-stage")).FillWidth().MinWidth(0).MinHeight(stageH).AlignItems(ui.Center)
	bui.Probe(col, "ai-disabled-stage")
	col.Children(func() {
		ui.Box(cUI).FillWidth().Grow(theme.EmptyLiftTop).Shrink(1)
		ui.Column(cUI).MaxWidth(theme.EmptyStateWidth).MinWidth(0).AlignItems(ui.Center).PaddingX(theme.Space16).Children(func() {
			img := aiSleepingLight()
			if pal.Dark {
				img = aiSleepingDark()
			}
			if img != nil {
				ui.Image(cUI.Key("ai-disabled-mascot"), img).Size(244, 184).Fit(ui.Contain).Shrink(0).IgnoreInput(true)
			} else {
				icons.Mascot(cUI, icons.MascotAIDisabled, theme.EmptyMascotSize)
			}
			ui.Text(cUI, theme.Tr("AI 正在休眠", "AI is resting")).
				FontSize(theme.FontHeading).FixedLineHeight(theme.LineHeading).
				FontWeight(theme.WeightTitle).TextColor(pal.Text).
				Margin(theme.Space12, 0, 0, 0)
			ui.Text(cUI, theme.Tr("随时唤醒，支持按需选择供应商或本机工具。", "Wake it up anytime with your own provider or local CLI.")).
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				TextColor(pal.TextSecondary).TextAlign(ui.Center).
				Margin(theme.Space6, 0, 0, 0)

			ui.Box(cUI).Margin(theme.Space20, 0, 0, 0).Children(func() {
				btn := bui.ActionButtonWithOptions(cUI, bui.ActionButtonOptions{
					ID:       "ai-enable-cta",
					Label:    theme.Tr("启用 AI", "Enable AI"),
					Style:    bui.ButtonPrimary,
					Pill:     true,
					Height:   theme.HeightLarge,
					PaddingX: theme.Space20,
					LeadingCustom: func(size float32, colors theme.IconColors, _ bool) {
						ui.Box(cUI).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
							paintPowerGlyph(p, r, colors.Line)
						})
					},
				})
				if btn.Clicked() {
					cfg.Enabled = true
					_ = c.SaveProviderConfig(*cfg)
				}
			})

			ui.Row(cUI).FillWidth().MaxWidth(440).Wrap().Justify(ui.Center).AlignItems(ui.Center).
				Gap(theme.Space20).Margin(theme.Space24, 0, 0, 0).Padding(theme.Space16, 0, 0, 0).
				BorderWidth(1, 0, 0, 0).BorderColor(pal.SettingsNeutral().RowDivider).
				Children(func() {
					caps := []struct {
						icon  icons.Icon
						label string
					}{
						{icons.Sparkles, theme.Tr("润色与总结", "Polish & summarize")},
						{icons.FindSearch, theme.Tr("检索笔记", "Search notes")},
						{icons.ToolTerminal, theme.Tr("本机 Agent", "Local agents")},
					}
					for _, capItem := range caps {
						ui.Row(cUI).AlignItems(ui.Center).Gap(theme.Space6).Shrink(0).Children(func() {
							icons.Draw(cUI, capItem.icon, theme.IconAction, pal.DuoIconColors(pal.Accent))
							ui.Text(cUI, capItem.label).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
								TextColor(pal.TextSecondary).SingleLine()
						})
					}
				})
		})
		ui.Box(cUI).FillWidth().Grow(theme.EmptyLiftBottom).Shrink(1)
	})
}

func paintPowerGlyph(p *ui.Painter, r ui.Rect, fg ui.Color) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	s := min(r.W, r.H)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rad := s * 0.34
	sw := max(float32(1.4), s*0.105)
	var arc ui.Path
	// Open power arc leaving a clean notch at the top for the vertical stem.
	const steps = 28
	start := -math.Pi/2 + 0.58
	end := 3*math.Pi/2 - 0.58
	for i := 0; i <= steps; i++ {
		t := start + (end-start)*float64(i)/steps
		x := cx + rad*float32(math.Cos(t))
		y := cy + s*0.04 + rad*float32(math.Sin(t))
		if i == 0 {
			arc.MoveTo(x, y)
		} else {
			arc.LineTo(x, y)
		}
	}
	p.StrokePath(&arc, sw, fg)
	p.Line(cx, cy-rad*1.05, cx, cy-rad*0.1, sw, fg)
}
