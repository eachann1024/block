package app

import (
	"fmt"
	"slices"
	"time"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	toolCollab   = "collab"
	toolFeedback = plugins.TitlebarSlotFeedback
)

// A narrow window can temporarily yield a pinned button without changing the preference.
func (p TitlebarProps) toolInline(id string, availW float32) bool {
	if !slices.Contains(p.PinnedTools, id) || isTightTitlebar(availW) {
		return false
	}
	if id == toolCollab {
		return resolveTitlebarSurface(p) == SurfaceNote && (len(p.Tabs) == 1 || availW >= titlebarNarrowAvailW)
	}
	return true
}

func (p TitlebarProps) toggleToolPin(id string) {
	if p.OnSetPinnedTools == nil {
		return
	}
	if slices.Contains(p.PinnedTools, id) {
		p.OnSetPinnedTools(removeSlotFromList(p.PinnedTools, id))
	} else {
		p.OnSetPinnedTools(append(slices.Clone(p.PinnedTools), id))
	}
}

func (p TitlebarProps) feedbackHint() string {
	switch {
	case p.FeedbackOpen:
		return ""
	case p.FeedbackUnread:
		return theme.Tr("新回复", "New reply")
	case p.HasFeedbackDraft:
		return theme.Tr("草稿", "Draft")
	default:
		return ""
	}
}

func renderTitlebarTools(c *ui.Context, p TitlebarProps, availW float32, divider func()) {
	m := p.MenuState
	if m == nil {
		return
	}
	showCollab, showFeedback := p.toolInline(toolCollab, availW), p.toolInline(toolFeedback, availW)
	// The leading edge of the entire tool group remains the drop target regardless of pins.
	gap := float32(theme.Space4)
	if theme.GlassShellEnabled() {
		gap = theme.Space2
	}
	group := ui.Row(c.Key("titlebar-tool-group")).AlignItems(ui.Center).Shrink(0).Gap(gap)
	if p.OnSetPluginToolbarPosition != nil {
		if dragged, over := ui.DragOver[pluginButtonDragItem](group); over && dragged.SlotID != "" {
			accent := theme.Ocean().Accent
			group.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				pt.Fill(ui.Rect{X: r.X, Y: r.Y + 4, W: 2, H: max(r.H-8, 10)}, accent, 1)
			})
		}
		if dropped, ok := ui.Drop[pluginButtonDragItem](group); ok && dropped.SlotID != "" {
			if dropped.FromTray && p.OnReorderPluginButton != nil {
				p.OnReorderPluginButton(dropped.SlotID, "", true, true)
			}
			p.OnSetPluginToolbarPosition(model.PluginToolbarBeforeBuiltin)
		}
	}
	group.Children(func() {
		if showCollab {
			renderTitlebarCollabPill(c, p)
		}
		if showFeedback {
			renderFeedbackButton(c, p)
		}
		if showCollab || showFeedback {
			divider()
		}
		renderToolDrawerButton(c, p, showCollab, showFeedback)
	})
}

func renderToolDrawerButton(c *ui.Context, p TitlebarProps, showCollab, showFeedback bool) {
	m := p.MenuState
	sharing := !showCollab && p.CollabActive && resolveTitlebarSurface(p) == SurfaceNote
	feedback := !showFeedback && p.feedbackHint() != ""
	label := theme.Tr("工具抽屉", "Tools")
	if sharing {
		label += " · " + p.CollabStatusText
	}
	if feedback {
		label += theme.Tr(" · 反馈", " · Feedback") + " · " + p.feedbackHint()
	}
	opts := blockui.IconButtonOptions{
		ID: "titlebar-tools", Label: label, ChromeHover: true,
		Active: m.ToolDrawerOpen, ActiveStyle: blockui.ActiveAccentFlat,
	}
	if !m.ToolDrawerOpen {
		opts.Tooltip = label
	}
	if theme.GlassShellEnabled() {
		opts.Size, opts.Radius = theme.GlassCapsuleBtnSize, theme.RadiusPill
	}
	btn := blockui.IconButton(c, icons.ToolDrawer, opts)
	btn.Bind(&m.ToolDrawerTrigger)
	if b := btn.Bounds(); b.W > 0 {
		m.ToolDrawerAnchor = b
	}
	if !showCollab {
		// Anchor the existing collaboration panel to its launcher when the pill is absent.
		m.CollabAnchor = m.ToolDrawerAnchor
		m.collabHoverSince = time.Time{}
		m.collabPreview = false
	}
	if (sharing || feedback) && !m.ToolDrawerOpen {
		pal := theme.Ocean()
		ring := titlebarBadgeRim(c, pal)
		btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			blockui.RecordBounds("titlebar-tools", r)
			paintTitlebarBadgeDot(pt, r, 5.5, 3, pal.Accent, ring)
		})
	}
	if btn.Clicked() {
		wasOpen := m.ToolDrawerOpen
		m.Close()
		if !wasOpen {
			m.ToolDrawerOpen = true
			m.MenuTrigger = &m.ToolDrawerTrigger
		}
	}
}

type drawerTool struct {
	id, name string
	item     blockui.MenuItemSpec
}

func drawerTools(p TitlebarProps) []drawerTool {
	link := icons.TbLink
	feedback, _ := plugins.BuiltinTitlebarSlotDef(toolFeedback)
	collabLabel := theme.Tr("开启协同并复制链接", "Share and Copy Link")
	note := resolveTitlebarSurface(p) == SurfaceNote
	if !note {
		collabLabel = theme.Tr("协同（请先打开笔记）", "Share (open a note first)")
	} else if p.CollabActive {
		collabLabel = p.CollabStatusText
	}
	return []drawerTool{
		{toolCollab, theme.Tr("协同", "Collaboration"), blockui.MenuItemSpec{
			ID: "tools-collab", Label: collabLabel, Icon: &link, Checked: note && p.CollabActive,
			Disabled: !note || p.OnToggleCollab == nil, OnClick: p.OnToggleCollab,
		}},
		{toolFeedback, feedback.UIText(), blockui.MenuItemSpec{
			ID: "tools-feedback", Label: feedback.UIText(), Icon: &feedback.Icon, Checked: p.FeedbackOpen,
			Hint: p.feedbackHint(), Disabled: p.OnToggleFeedback == nil, OnClick: p.OnToggleFeedback,
		}},
	}
}

func renderToolDrawer(c *ui.Context, p TitlebarProps, availW float32) {
	m := p.MenuState
	tools := drawerTools(p)
	items := make([]blockui.MenuItemSpec, 0, len(tools)+2)
	for _, tool := range tools {
		it := tool.item
		action := it.OnClick
		it.OnClick = func() {
			m.Close()
			if action != nil {
				action()
			}
		}
		items = append(items, it)
	}
	if len(p.PinnedTools) > 0 && p.OnSetPinnedTools != nil {
		fold := icons.FoldAll
		items = append(items, blockui.MenuItemSpec{Separator: true}, blockui.MenuItemSpec{
			ID: "tools-unpin-all", Label: theme.Tr("全部收起", "Unpin All"), Icon: &fold,
			OnClick: func() {
				if p.OnSetPinnedTools(nil) {
					m.CloseAndRestoreFocus(c)
				}
			},
		})
	}
	spec := placeBelowTitlebarAnchor(m.ToolDrawerAnchor, true).WithAlignX(blockui.AlignX{Kind: blockui.AlignRight})
	blockui.FloatingMenuPanel(c, blockui.FloatingMenuPanelOptions{
		ID: "tool-drawer", Spec: spec, Inline: true, AutoFocus: true,
		Width: blockui.MenuPx(236), EstHeight: blockui.EstimateMenuHeight(items),
		OnClose: func() { m.CloseAndRestoreFocus(c) },
	}, func(card ui.Element, layout blockui.FloatingMenuLayout) {
		navigateTitlebarMenu(c, card, items, m)
		pinKey := card.OverlayShortcut(0, ui.KeyP) && !c.ShortcutRepeated()
		card.Children(func() {
			blockui.Scroll(c).FillWidth().MaxHeight(layout.InnerMaxHeight).Children(func() {
				ui.Column(c).FillWidth().Gap(blockui.MenuPx(theme.MenuGap)).Children(func() {
					for i, item := range items {
						selected := i == m.MenuCursor
						if i >= len(tools) {
							blockui.MenuRow(c, item, selected)
							continue
						}
						renderDrawerTool(c, p, tools[i], item, availW, selected, pinKey)
					}
				})
			})
		})
		if card.PressedOutside() {
			m.Close()
		}
	})
}

func renderDrawerTool(c *ui.Context, p TitlebarProps, tool drawerTool, item blockui.MenuItemSpec, availW float32, selected, pinKey bool) {
	row := ui.Row(c.Key("tool-row-" + tool.id)).FillWidth().AlignItems(ui.Center).Gap(theme.Space2).PaddingX(theme.Space2)
	row.Children(func() {
		blockui.MenuRow(c, item, selected).Basis(0).Grow(1).MinWidth(0)
		fixed := slices.Contains(p.PinnedTools, tool.id)
		tip := fmt.Sprintf(theme.Tr("固定「%s」到顶栏", "Pin %s to titlebar"), tool.name)
		if fixed {
			tip = fmt.Sprintf(theme.Tr("取消固定「%s」", "Unpin %s"), tool.name)
			if !p.toolInline(tool.id, availW) && !item.Disabled {
				tip += theme.Tr("（窗口加宽后显示）", " (shown when wider)")
			}
		}
		pin := blockui.IconButton(c, icons.Pin, blockui.IconButtonOptions{
			ID: "tools-pin-" + tool.id, Tooltip: tip, Shortcut: "P", Size: theme.HeightChrome, IconSize: theme.IconInline,
			Active: fixed, ActiveStyle: blockui.ActiveAccentFlat, AlwaysDuo: fixed,
		}).KeepFocus()
		if pin.Clicked() || (pinKey && (selected || p.MenuState.MenuCursor < 0 && row.Hovered())) {
			p.toggleToolPin(tool.id)
		}
	})
}
