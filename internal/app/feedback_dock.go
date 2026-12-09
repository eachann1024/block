package app

import (
	"github.com/egoist/mygo/ui"

	"block/internal/icons"
	"block/internal/theme"
	blockui "block/internal/ui"
)

// The feedback chat shares the right-hand dock with the AI panel and plugin
// panels: one of them shows at a time, and the newest one opened wins.

// syncFeedbackDock settles who owns the right dock this frame: feedback that
// just opened closes the AI and plugin panels; an AI or plugin panel opened
// while feedback shows closes feedback.
func (w *Workspace) syncFeedbackDock() {
	open := w.modals.IsFeedbackOpen()
	aiOpen := w.ai != nil && w.ai.IsOpen()
	pluginOpen := w.pluginUI != nil && w.pluginUI.hasOpenPanel()
	switch {
	case open && !w.feedbackDockOpen:
		if aiOpen {
			w.ai.SetOpen(false)
		}
		if pluginOpen {
			w.pluginUI.closePanelLocal("", "")
		}
		w.edgeFloat.DismissAll(w)
	case open && (aiOpen || pluginOpen):
		w.modals.CloseFeedback()
		open = false
	}
	w.feedbackDockOpen = open
}

func (w *Workspace) feedbackPanelWidth() float32 {
	if w.feedbackPanelW <= 0 {
		return ClampChatWidth(ChatDefaultW)
	}
	return ClampChatWidth(w.feedbackPanelW)
}

func (w *Workspace) renderFeedbackDock(c *ui.Context, open bool, width, vpW, cardHorizMargin, gap float32, handoff blockui.DockHandoff, wrap func(ui.Element) ui.Element) float32 {
	return blockui.DockPanelGapHandoff(c, "docked-feedback-slot", open, width, gap, true, false, handoff, func() {
		pal := theme.Ocean()
		pw := w.feedbackPanelWidth()
		w.mu.RLock()
		sbW := w.sidebarWidth
		sbCollapsed := w.state.SidebarCollapsed
		w.mu.RUnlock()
		maxW := ChatLimit(vpW-cardHorizMargin, sbW, sbCollapsed, ChatMinW, ChatMaxW)
		host := ui.Row(c.Key("feedback-panel-host")).FillHeight().Shrink(0)
		if wrap != nil {
			host = wrap(host)
		}
		host.Children(func() {
			if blockui.VerticalResizeHandle(c, "feedback-panel-resize", &pw, ChatMinW, maxW, true) {
				w.feedbackPanelW = ClampChatWidth(pw)
				c.Invalidate()
			}
			glassShell := theme.GlassShellEnabled()
			glassEdges := glassShell && !theme.GlassUsesOpaqueSurface(c.Preferences())
			col := ui.Column(c.Key("feedback-side-panel")).FillHeight().Width(width).Shrink(0).TextColor(pal.Text)
			if !glassShell {
				col.Background(pal.Paper)
			}
			blockui.Probe(col, "feedback-side-panel")
			col.Children(func() {
				hdrHeight := theme.TitleBarHeight
				rightPad := theme.Space12
				if glassShell {
					hdrHeight = theme.GlassTopOverlayClear
					rightPad = theme.Space8
				}
				header := ui.Row(c.Key("feedback-panel-header")).FillWidth().Height(hdrHeight).Shrink(0).
					Padding(0, rightPad, 0, theme.Space16).Gap(theme.Space8).AlignItems(ui.Center)
				if glassEdges {
					header.Absolute().Top(0).Left(0).Right(0).ZIndex(5).PassThrough()
				} else if !glassShell {
					header.Background(pal.Paper)
				}
				header.Children(func() {
					viewingLog := w.modals.IsFeedbackViewingLog()
					title := theme.Tr("反馈", "Feedback")
					if viewingLog {
						if w.modals.IsFeedbackLogIncluded() {
							title = theme.Tr("将要发送的日志", "Log to be sent")
						} else {
							title = theme.Tr("诊断日志", "Diagnostic log")
						}
					}
					titleSize, titleLine, titleWeight, titleColor := theme.FontSmall, theme.LineSmall, theme.WeightControl, pal.TextSecondary
					if glassShell {
						titleSize, titleLine, titleWeight, titleColor = theme.FontBody, theme.LineBody, theme.WeightTitle, pal.Text
					}
					ui.Text(c, title).FontSize(titleSize).FixedLineHeight(titleLine).
						FontWeight(titleWeight).TextColor(titleColor).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
					ui.Spacer(c)
					btnSize, btnRad := float32(0), float32(0)
					if glassShell {
						btnSize, btnRad = theme.GlassCapsuleBtnSize, theme.RadiusPill
					}
					renderAction := func() {
						if viewingLog {
							backBtn := blockui.IconButton(c, icons.ArrowLeft, blockui.IconButtonOptions{
								ID:      "feedback-log-back",
								Label:   theme.Tr("返回反馈", "Back to feedback"),
								Tooltip: theme.Tr("返回", "Back"),
								Size:    btnSize,
								Radius:  btnRad,
							})
							if backBtn.Clicked() {
								w.modals.CloseFeedbackLog()
							}
							return
						}
						closeBtn := blockui.IconButton(c, icons.Close, blockui.IconButtonOptions{
							ID:      "feedback-panel-close",
							Label:   theme.Tr("关闭反馈", "Close feedback"),
							Tooltip: theme.Tr("关闭", "Close"),
							Size:    btnSize,
							Radius:  btnRad,
						})
						if closeBtn.Clicked() {
							w.modals.CloseFeedback()
						}
					}
					if glassShell {
						blockui.GlassCapsuleSurface(
							ui.Row(c.Key("feedback-panel-header-capsule")).Shrink(0).PaddingX(theme.Space4).Gap(theme.Space2).AlignItems(ui.Center),
						).Children(renderAction)
					} else {
						renderAction()
					}
				})
				padTop := float32(0)
				if glassEdges {
					padTop = hdrHeight
				}
				w.modals.RenderFeedbackPanel(c, padTop)
			})
		})
	})
}
