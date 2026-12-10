package app

import (
	s "github.com/egoist/mygo/style"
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

func (w *Workspace) renderFeedbackDock(open bool, width, vpW, cardHorizMargin, gap float32, handoff blockui.DockHandoff, wrap func(ui.Element) ui.Element) float32 {
	c := ui.Current()
	return blockui.DockPanelGapHandoff("docked-feedback-slot", open, width, gap, true, false, handoff, func() {
		pal := theme.Ocean()
		pw := w.feedbackPanelWidth()
		w.mu.RLock()
		sbW := w.sidebarWidth
		sbCollapsed := w.state.SidebarCollapsed
		w.mu.RUnlock()
		maxW := ChatLimit(vpW-cardHorizMargin, sbW, sbCollapsed, ChatMinW, ChatMaxW)
		host := ui.Row().Key("feedback-panel-host").Style(s.Height(s.Fill), s.NoShrink(true))
		if wrap != nil {
			host = wrap(host)
		}
		host.Children(func() {
			pw = width
			fbWSig := blockui.ResizeWidthSignal("feedback-panel-resize", width)
			blockui.VerticalResizeHandle("feedback-panel-resize", &pw, ChatMinW, maxW, true, func(nextW float32) {
				w.feedbackPanelW = ClampChatWidth(nextW)
				blockui.Invalidate()
			})
			glassShell := theme.GlassShellEnabled()
			glassEdges := glassShell && !theme.GlassUsesOpaqueSurface(c.Preferences())
			col := ui.Column().Key("feedback-side-panel").Style(s.Height(s.Fill), s.Dynamic(func() s.Attr { return s.Width(fbWSig.Get()) }), s.NoShrink(true), s.TextColor(pal.Text))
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
				header := ui.Row().Key("feedback-panel-header").Style(s.Width(s.Fill), s.Height(hdrHeight), s.NoShrink(true), s.Padding(0, rightPad, 0, theme.Space16), s.Gap(theme.Space8), s.Align(s.Center))
				if glassEdges {
					header.Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.ZIndex(5)).PassThrough(true)
				} else if !glassShell {
					header.Style(s.Background(pal.Paper))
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
					ui.Text(title).Style(s.FontSize(titleSize), s.FixedLineHeight(titleLine), s.FontWeight(s.Weight(
						titleWeight)), s.TextColor(titleColor), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
					ui.Spacer()
					btnSize, btnRad := float32(0), float32(0)
					if glassShell {
						btnSize, btnRad = theme.GlassCapsuleBtnSize, theme.RadiusPill
					}
					renderAction := func() {
						if viewingLog {
							backBtn := blockui.IconButton(icons.ArrowLeft, blockui.IconButtonOptions{
								ID:      "feedback-log-back",
								Label:   theme.Tr("返回反馈", "Back to feedback"),
								Tooltip: theme.Tr("返回", "Back"),
								Size:    btnSize,
								Radius:  btnRad,
							})
							backBtn.OnClick(func() {
								w.modals.CloseFeedbackLog()
								blockui.Invalidate()
							})
							return
						}
						closeBtn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{
							ID:      "feedback-panel-close",
							Label:   theme.Tr("关闭反馈", "Close feedback"),
							Tooltip: theme.Tr("关闭", "Close"),
							Size:    btnSize,
							Radius:  btnRad,
						})
						closeBtn.OnClick(func() {
							w.modals.CloseFeedback()
							blockui.Invalidate()
						})
					}
					if glassShell {
						blockui.GlassCapsuleSurface(
							ui.Row().Key("feedback-panel-header-capsule").Style(s.NoShrink(true), s.Padding(0, theme.Space4, 0, theme.Space4), s.Gap(theme.Space2), s.Align(s.Center)),
						).Children(renderAction)
					} else {
						renderAction()
					}
				})
				padTop := float32(0)
				if glassEdges {
					padTop = hdrHeight
				}
				w.modals.RenderFeedbackPanel(padTop)
			})
		})
	})
}
