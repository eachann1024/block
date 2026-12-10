package app

import (
	"errors"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (h *pluginHostUI) OpenPanel(pluginID, panelID string) {
	h.onMain(func() {
		_, _ = h.openPanelLocal(pluginID, panelID)
	})
}

func (h *pluginHostUI) ClosePanel(pluginID, panelID string) {
	h.onMain(func() {
		h.closePanelLocal(pluginID, panelID)
	})
}

func (h *pluginHostUI) TogglePanel(pluginID, panelID string) (bool, error) {
	type res struct {
		open bool
		err  error
	}
	ch := make(chan res, 1)
	if err := h.onMainWait(func() {
		open, terr := h.togglePanelLocal(pluginID, panelID)
		ch <- res{open: open, err: terr}
	}); err != nil {
		return false, err
	}
	r := <-ch
	return r.open, r.err
}

func (h *pluginHostUI) togglePanelLocal(pluginID, panelID string) (bool, error) {
	h.mu.Lock()
	isSame := h.activePanel != nil && h.activePanel.PluginID == pluginID && h.activePanel.PanelID == panelID
	h.mu.Unlock()
	if isSame {
		h.closePanelLocal(pluginID, panelID)
		return false, nil
	}
	return h.openPanelLocal(pluginID, panelID)
}

func (h *pluginHostUI) openPanelLocal(pluginID, panelID string) (bool, error) {
	sup := h.w.Plugins()
	if sup == nil {
		return false, errors.New("plugin host unavailable")
	}
	if _, ok := sup.Panel(pluginID, panelID); !ok {
		return false, errors.New("unknown or disabled panel")
	}
	ref := &pluginPanelRef{PluginID: pluginID, PanelID: panelID}
	h.mu.Lock()
	h.activePanel = ref
	h.lastPanel = ref
	h.mu.Unlock()

	if h.w.ai != nil && h.w.ai.IsOpen() {
		h.w.ai.SetOpen(false)
	}
	h.w.edgeFloat.DismissAll(h.w)
	h.w.RequestRedraw()
	return true, nil
}

func (h *pluginHostUI) closePanelLocal(pluginID, panelID string) {
	h.mu.Lock()
	if h.activePanel == nil {
		h.mu.Unlock()
		return
	}
	if (pluginID == "" || h.activePanel.PluginID == pluginID) &&
		(panelID == "" || h.activePanel.PanelID == panelID) {
		h.activePanel = nil
	}
	h.mu.Unlock()
	h.w.RequestRedraw()
}

func (h *pluginHostUI) isPanelActive(pluginID, panelID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.activePanel != nil && h.activePanel.PluginID == pluginID && h.activePanel.PanelID == panelID
}

func (h *pluginHostUI) hasOpenPanel() bool {
	h.mu.Lock()
	ref := h.activePanel
	h.mu.Unlock()
	if ref == nil {
		return false
	}
	sup := h.w.Plugins()
	if sup == nil {
		return false
	}
	if _, ok := sup.Panel(ref.PluginID, ref.PanelID); !ok {
		h.mu.Lock()
		if h.activePanel == ref {
			h.activePanel = nil
		}
		h.mu.Unlock()
		return false
	}
	return true
}

func (h *pluginHostUI) panelWidth() float32 {
	h.mu.Lock()
	w := h.panelWidthVal
	h.mu.Unlock()
	return ClampChatWidth(w)
}

func (h *pluginHostUI) setPanelWidth(w float32) {
	h.mu.Lock()
	h.panelWidthVal = ClampChatWidth(w)
	h.mu.Unlock()
}

func (h *pluginHostUI) currentOrClosingPanel() *pluginPanelRef {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.activePanel != nil {
		return h.activePanel
	}
	return h.lastPanel
}

type pluginPanelScrollKey struct{}

// renderDockedPanel must run every frame, open or not, so the shared dock
// motion animates a plugin panel opened or closed through the plugin API;
// wrap styles its surface (the glass slab) inside the moving slot.
func (h *pluginHostUI) renderDockedPanel(open bool, width, vpW, cardHorizMargin, gap float32, handoff blockui.DockHandoff, wrap func(ui.Element) ui.Element) float32 {
	c := ui.Current()
	return blockui.DockPanelGapHandoff("docked-plugin-slot", open, width, gap, true, false, handoff, func() {
		ref := h.currentOrClosingPanel()
		if ref == nil {
			return
		}
		sup := h.w.Plugins()
		if sup == nil {
			return
		}
		panel, ok := sup.Panel(ref.PluginID, ref.PanelID)
		if !ok {
			return
		}
		pal := theme.Ocean()
		pw := h.panelWidth()
		h.w.mu.RLock()
		sbW := h.w.sidebarWidth
		sbCollapsed := h.w.state.SidebarCollapsed
		h.w.mu.RUnlock()
		maxW := ChatLimit(vpW-cardHorizMargin, sbW, sbCollapsed, ChatMinW, ChatMaxW)
		host := ui.Row().Key("plugin-panel-host").Style(s.Height(s.Fill), s.NoShrink(true))
		if wrap != nil {
			host = wrap(host)
		}
		host.Children(func() {
			pw = width
			plWSig := blockui.ResizeWidthSignal("plugin-panel-resize", width)
			blockui.VerticalResizeHandle("plugin-panel-resize", &pw, ChatMinW, maxW, true, func(nextW float32) {
				h.setPanelWidth(nextW)
				blockui.Invalidate()
			})

			glassShell := theme.GlassShellEnabled()
			glassEdges := glassShell && !theme.GlassUsesOpaqueSurface(c.Preferences())
			col := ui.Column().Key("plugin-side-panel").Style(s.Height(s.Fill), s.Dynamic(func() s.Attr { return s.Width(plWSig.Get()) }), s.NoShrink(true), s.TextColor(pal.Text))
			if !glassShell {
				col.Style(s.Background(pal.Paper))
			}
			col.Children(func() {
				hdrHeight := theme.TitleBarHeight
				rightPad := theme.Space12
				if glassShell {
					hdrHeight = theme.GlassTopOverlayClear
					rightPad = theme.Space8
				}
				header := ui.Row().Key("plugin-panel-header").Style(s.Width(s.Fill), s.Height(hdrHeight), s.NoShrink(true), s.Padding(0, rightPad, 0, theme.Space16), s.Gap(theme.Space8), s.Align(s.Center))
				if glassEdges {
					header.Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.ZIndex(5)).PassThrough(true)
				} else if !glassShell {
					header.Style(s.Background(pal.Paper))
				}
				header.Children(func() {
					if len(panel.Icon.StrokePaths) > 0 {
						pluginui.DrawDuoSpec(panel.Icon, theme.IconRow, pal.DuoIconColors(pal.Text))
					}
					titleSize, titleLine, titleWeight, titleColor := theme.FontSmall, theme.LineSmall, theme.WeightControl, pal.TextSecondary
					if glassShell {
						titleSize, titleLine, titleWeight, titleColor = theme.FontBody, theme.LineBody, theme.WeightTitle, pal.Text
					}
					title := ui.Text(panel.Title).
						Style(s.FontSize(titleSize), s.FixedLineHeight(titleLine), s.FontWeight(s.Weight(

							titleWeight)), s.TextColor(titleColor), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					if !glassShell {
						title.Style(s.MaxWidth(theme.TitleBarTitleMaxWidth))
					}
					ui.Spacer()
					renderActions := func() {
						btnSize := float32(0)
						btnRad := float32(0)
						if glassShell {
							btnSize = theme.GlassCapsuleBtnSize
							btnRad = theme.RadiusPill
						}
						closeBtn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{
							ID:      "plugin-panel-close",
							Label:   theme.Tr("关闭面板", "Close panel"),
							Tooltip: theme.Tr("关闭", "Close"),
							Size:    btnSize,
							Radius:  btnRad,
						})
						closeBtn.OnClick(func() {
							h.closePanelLocal(panel.PluginID, panel.ID)
						})
					}
					if glassShell {
						capRow := blockui.GlassCapsuleSurface(
							ui.Row().Key("plugin-panel-header-capsule").Style(s.NoShrink(true), s.Padding(0, theme.Space4, 0, theme.Space4), s.Gap(theme.Space2), s.Align(s.Center)),
						)
						capRow.Children(renderActions)
					} else {
						renderActions()
					}
				})

				body := ui.ScrollView().Key("plugin-panel-body-"+panel.PluginID+"-"+panel.ID).
					Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
				if glassEdges {
					h.mu.Lock()
					if h.panelScroll == nil {
						h.panelScroll = ui.NewScrollState()
					}
					scroll := h.panelScroll
					h.mu.Unlock()
					blockui.AutoHideScrollbars(body, scroll)
					slabBG := pal.Glass(false).SlabBG
					ui.Show(func() bool { return scroll.Y() > theme.Space2 }, func() {
						blockui.GlassTopScrollEdge("plugin-panel-top-edge", slabBG)
					})
					type panelEdge struct {
						scrolled bool
						bh       int
					}
					ui.Watch(func() panelEdge {
						return panelEdge{
							scrolled: scroll.Y() > theme.Space2,
							bh:       int(body.Bounds().H + 0.5),
						}
					}, func(st, _ panelEdge) {
						if !body.Valid() {
							return
						}
						if st.scrolled && st.bh > 0 {
							bh := float32(st.bh)
							fadeStart := min((hdrHeight-theme.Space8)/bh, 1)
							fadeEnd := min((hdrHeight+theme.Space12)/bh, 1)
							body.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
								{Color: s.Transparent, At: 0}, {Color: s.Transparent, At: fadeStart},
								{Color: pal.Text, At: fadeEnd}, {Color: pal.Text, At: 1},
							}}})
						} else {
							body.Mask()
						}
					})
				} else {
					h.mu.Lock()
					if h.panelScroll == nil {
						h.panelScroll = ui.NewScrollState()
					}
					scroll := h.panelScroll
					h.mu.Unlock()
					blockui.AutoHideScrollbars(body, scroll).Style(s.Padding(theme.Space12, theme.Space16))
				}
				renderBody := func() {
					if h.w.pluginsUI != nil {
						h.w.pluginsUI.RenderSurface(panel.PluginID, plugins.PanelSurface(panel.ID))
					}
				}
				body.Children(func() {
					if glassShell {
						padTop := theme.Space4
						if glassEdges {
							padTop += hdrHeight
						}
						ui.Column().Key("plugin-panel-content").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(padTop, theme.GlassShellPad, theme.GlassShellPad, theme.GlassShellPad)).
							Children(renderBody)
					} else {
						renderBody()
					}
				})
			})
		})
	})
}
