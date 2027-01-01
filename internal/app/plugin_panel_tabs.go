package app

import (
	"block/internal/ai"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Each window retains just the most recent plugin tab, independent of the
// outgoing panel used for the dock animation. Explicit close removes the tab.
func (w *Workspace) renderDockedAI(c *ui.Context) {
	opts := ai.PanelRenderOptions{}
	if h := w.pluginUI; h != nil {
		opts.RenderTabs = func(title string) bool {
			h.mu.Lock()
			ref := h.panelTab
			h.mu.Unlock()
			if ref == nil || !ref.current() || w.Plugins() == nil {
				return false
			}
			panel, ok := w.Plugins().Panel(ref.PluginID, ref.PanelID)
			return ok && h.renderPanelTabs(c, panel, title, true)
		}
	}
	w.ai.RenderPanelWithOptions(c, opts)
}

func (h *pluginHostUI) renderPanelTabs(c *ui.Context, p plugins.ResolvedPanel, title string, aiActive bool) bool {
	if h.w.ai == nil || !h.w.ai.Enabled() {
		return false
	}
	selected := 0
	if !aiActive {
		selected = 1
	}
	changed := false
	ui.Row(c.Key("right-tabs")).Width(theme.AIPanelMinWidth / 2).MinWidth(0).Children(func() {
		changed = bui.SegmentedControlWithOptions(c, "right-panel-tabs", &selected, []bui.SegmentOption{
			{ID: "right-tab-ai", Label: "AI", Tooltip: title},
			{ID: "right-tab-plugin", Label: p.Title, Tooltip: p.Title + "\n" + p.PluginID},
		}, bui.SegmentedControlOptions{FillWidth: true, InCapsule: true, AccessibilityLabel: theme.Tr("右侧面板", "Right panel")})
	})
	ui.Spacer(c)
	if changed {
		if selected == 0 {
			if !h.w.ai.IsOpen() && h.w.ToggleAIPanel() {
				h.w.ai.SetFullscreen(false)
			}
		} else {
			_, _ = h.openPanelLocal(p.PluginID, p.ID)
		}
	}
	return true
}

// Publish at the end of the frame so settings and full-window surfaces also
// hide the panel, even when the dock itself did not render this frame.
func (h *pluginHostUI) publishPanelVisibility(previous *pluginPanelRef) {
	if previous == h.renderedPanel {
		return
	}
	if sup := h.w.Plugins(); sup != nil {
		if p := h.renderedPanel; p != nil && h.isPanelActive(p.PluginID, p.PanelID) {
			sup.SetVisiblePanel(p.PluginID, p.PanelID)
		} else {
			sup.SetVisiblePanel("", "")
		}
	}
}
