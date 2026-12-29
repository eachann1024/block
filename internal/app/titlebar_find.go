package app

import (
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	findCapsuleSlide = theme.Space10
	findSwap         = 0.43 // page actions finish fading before the query appears
)

func titlebarFindMaxInput(availW float32) float32 {
	return min(max(availW*0.3, theme.Space24*3), 160)
}

func (p TitlebarProps) findProgress(tail ui.Element) (float32, bool) {
	m := p.MenuState
	t := bui.CapsuleMorphTo(tail, p.findOpen)
	if !p.findOpen && t > 0 && (p.find == nil || m == nil || m.findOwner != p.ActiveTab || m.findSource != p.findSource) {
		// A different document must never inherit the previous input.
		t = tail.Jump("capsule-morph", 0)
	}
	if p.findOpen && m != nil {
		m.findOwner, m.findSource = p.ActiveTab, p.findSource
	}
	return t, (p.findOpen && t < 1) || (!p.findOpen && t > 0)
}

// Find replaces the page actions, but the open dock still owns a toggle.
// Left-rail plugins are already outside the replaced group.
func (p TitlebarProps) dockToggle() func(*ui.Context, TitlebarProps) {
	switch {
	case p.AIOpen && p.AIEnabled && p.OnToggleAI != nil:
		return renderAIButton
	case p.FeedbackOpen && p.OnToggleFeedback != nil:
		return renderFeedbackButton
	case p.dockPlugin != nil && p.PluginToolbarPosition != model.PluginToolbarLeftRail:
		return func(c *ui.Context, p TitlebarProps) { renderPluginTitlebarButton(c, p, *p.dockPlugin) }
	}
	return nil
}

// The glass capsule and the plain titlebar have the same fixed right edge.
// Mount the input even at t=0 so immediate typing never lands in the paper.
func renderTitlebarTailStage(c *ui.Context, p TitlebarProps, tail ui.Element, t, availW, room float32) {
	m := p.MenuState
	live := p.findOpen
	tail.Children(func() {
		stage := ui.Row(c.Key("tail-stage")).Shrink(0).FillHeight().AlignItems(ui.Center)
		drawFind := t > 0 || live
		var find bui.TitlebarFind
		var width, findW, dockW float32
		toggle := p.dockToggle()
		if drawFind {
			if toggle != nil {
				size, gap := titlebarButtonMetrics()
				dockW = size + gap
			}
			find = p.find(c)
			reserve := float32(tabMinW)
			if !theme.GlassShellEnabled() && len(p.Tabs) > 1 {
				// Keep the active pill, new tab and overflow controls reachable.
				size, gap := titlebarButtonMetrics()
				reserve += multiTabStripChrome(1) + size + gap
			}
			findW = dockW + find.Width(c, titlebarFindMaxInput(availW), room-dockW, reserve)
			if t == 0 || (m != nil && m.findTailW <= 0) {
				stage.Jump("find-width", findW)
			}
			width = bui.SpringPanelTo(stage, "find-width", findW)
			if t < 1 && m != nil && m.findTailW > 0 {
				width = m.findTailW + (width-m.findTailW)*t
			}
			if live && m != nil && len(p.Tabs) > 1 && !theme.GlassShellEnabled() {
				m.followFindEdge(room - width)
			}
			stage.Width(width).ClipX()
		}
		// Transfer ownership at the crossfade so a toggle never binds twice.
		findOwnsToggle := toggle != nil && t >= findSwap
		stage.Children(func() {
			if t < 1 && !findOwnsToggle {
				layer := ui.Row(c.Key("tail-actions")).Shrink(0).AlignItems(ui.Center)
				if drawFind {
					// Allow the action row to measure at its natural width even
					// if a file or the available space changed during find.
					layer.Absolute().Top(0).Bottom(0).Right(0).Margin(0, 0, 0, -availW).
						Opacity(1-smoothStep(t/findSwap)).Translate(-findCapsuleSlide*t, 0).IgnoreInput(true)
				} else {
					layer.FillHeight()
				}
				if w := layer.LayoutBounds().W; w > 0 && m != nil && (!live || t == 0) {
					m.findTailW = w
				}
				layer.Children(func() { renderTitlebarTail(c, p, availW) })
			}
			if drawFind {
				if m != nil {
					m.railRemaining = findW - width
					if !live {
						m.railRemaining = m.findTailW - width
					}
				}
				layer := ui.Row(c.Key("tail-find:"+p.ActiveTab)).Shrink(0).AlignItems(ui.Center).
					Absolute().Top(0).Bottom(0).Right(0).Width(width).
					Opacity(smoothStep((t-findSwap)/(1-findSwap))).Translate(findCapsuleSlide*(1-t), 0).IgnoreInput(!live)
				layer.Children(func() {
					if findOwnsToggle {
						ui.Row(c.Key("find-dock-toggle")).Width(dockW).Shrink(0).AlignItems(ui.Center).Children(func() { toggle(c, p) })
					}
					find.Render(c, live, max(0, width-dockW))
				})
			}
		})
	})
}

func smoothStep(x float32) float32 {
	x = min(1, max(0, x))
	return x * x * (3 - 2*x)
}
