package app

import (
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"block/internal/updater"
	"github.com/egoist/mygo/ui"
)

const brandWebsiteURL = "https://block.cooool.top"

// Open panels keep their toggles. Other pins yield to the fixed rails and tab titles.
// The measured tail excludes last frame's optional controls, including dividers.
func planTitlebar(c *ui.Context, p TitlebarProps, width float32) {
	m := p.MenuState
	if m == nil || p.InSettings || p.AIImmersive {
		return
	}
	size, gap := titlebarButtonMetrics()
	if theme.GlassShellEnabled() {
		nav := 2
		if !p.SidebarWide {
			nav++
		}
		width -= float32(nav)*(size+gap) - gap + 4*theme.Space4 + 2*theme.GlassShellPad
	}
	m.tabsNeedW = 0
	if len(p.Tabs) > 1 {
		m.tabsNeedW = multiTabStripChrome(len(p.Tabs))
		for _, tab := range measureTabStrip(c, p).tabs {
			m.tabsNeedW += tab.width
		}
	}
	fixed := size // drawer always available
	if resolveTitlebarSurface(p) != SurfaceEmpty {
		fixed += size + gap
	}
	budget := width - max(fixed, m.fixedTailW) - pluginCenterNeed(p)
	initial := budget
	divider := 1 + 2*theme.Space2 + gap
	// Charge mandatory controls at full width, even when tabs must scroll.
	// Clamping a negative budget would inflate next frame's fixed rail.
	m.showFeedback = p.FeedbackOpen && p.OnToggleFeedback != nil
	m.showAI = p.AIEnabled && p.AIOpen && p.OnToggleAI != nil
	m.showCollab = p.CollabAnyActive && p.OnToggleCollab != nil
	hasTools := false
	for _, show := range [...]bool{m.showFeedback, m.showAI, m.showCollab} {
		if show {
			budget -= size + gap
			hasTools = true
		}
	}
	if hasTools {
		budget -= divider
	}

	dividers := divider
	if p.PluginToolbarPosition == model.PluginToolbarAfterAI && resolveTitlebarSurface(p) != SurfaceEmpty {
		dividers += divider
	}
	pinned, _, pinnedSet := partitionPluginButtons(p.PluginButtons, p.PinnedPluginSlots, p.UnpinnedPluginSlots)
	count, required := len(pinned), 0
	reserved := float32(0)
	if p.dockPlugin != nil {
		required = 1
		reserved = size + gap + dividers
		if !pinnedSet[pluginButtonSlotID(*p.dockPlugin)] {
			count++
		}
	}
	for _, id := range p.PinnedTools {
		var show *bool
		switch id {
		case toolCollab:
			if resolveTitlebarSurface(p) != SurfaceNote || p.OnToggleCollab == nil {
				continue
			}
			show = &m.showCollab
		case toolAI:
			if !p.AIEnabled {
				continue
			}
			show = &m.showAI
		case toolFeedback:
			show = &m.showFeedback
		default:
			continue
		}
		cost := size + gap
		if !hasTools {
			cost += divider
		}
		if *show || cost+reserved > budget {
			continue
		}
		budget -= cost
		*show, hasTools = true, true
	}
	m.pluginInlineN = max(required, min(count, int((budget-dividers)/(size+gap))))
	m.nextTailExtraW = initial - budget
	if m.pluginInlineN > 0 {
		cost := float32(m.pluginInlineN)*(size+gap) + dividers
		if p.PluginToolbarPosition != model.PluginToolbarLeftRail {
			m.nextTailExtraW += cost
		}
	}
}

// buildBrandMenuItems lists where the app comes from and how to keep it current.
func buildBrandMenuItems(c *ui.Context, p TitlebarProps) []bui.MenuItemSpec {
	icSite := icons.LinkOpen
	icUpdate := icons.Refresh
	if p.Update.HasActionableUpdate() {
		icUpdate = icons.Download
	}
	icStore := icons.Plug
	icAbout := icons.HelpCircle
	item := func(id, label, hint string, ic *icons.Icon, restoreFocus bool, fn func()) bui.MenuItemSpec {
		return bui.MenuItemSpec{ID: id, Label: label, Hint: hint, Icon: ic, OnClick: func() {
			if restoreFocus {
				p.MenuState.CloseAndRestoreFocus(c)
			} else {
				p.MenuState.Close()
			}
			if fn != nil {
				fn()
			}
		}}
	}
	updateLabel, hint := titlebarUpdateText(p.Update)
	items := []bui.MenuItemSpec{
		item("brand-update", updateLabel, hint, &icUpdate, false, p.OnOpenUpdater),
		item("brand-website", theme.Tr("打开官网", "Open website"), "", &icSite, true, func() { c.OpenURL(brandWebsiteURL) }),
		item("brand-plugin-store", theme.Tr("插件商店", "Plugin store"), "", &icStore, false, p.OnOpenPluginStore),
		{Separator: true},
		item("brand-about", theme.Tr("关于 Block", "About Block"), updater.CurrentVersion(), &icAbout, false, p.OnOpenAbout),
	}
	return items
}

type titlebarMenuSpec struct {
	Key            string
	Anchor         ui.Rect
	InGlassCapsule bool
	AlignRight     bool
	Width          float32
	Items          []bui.MenuItemSpec
	HeaderH        float32
	Header         func()
}

// renderTitlebarAnchoredMenu drops a keyboard-navigable menu card below a titlebar button.
func renderTitlebarAnchoredMenu(c *ui.Context, p TitlebarProps, scrim ui.Element, m titlebarMenuSpec) {
	vpW, _ := c.Size()
	menuW := min(m.Width, max(vpW-16, 1))
	anchor := m.Anchor
	if anchor.W <= 0 {
		ax := float32(12)
		if m.AlignRight {
			ax = max(vpW-40, 8)
		}
		anchor = ui.Rect{X: ax, Y: 6, W: theme.ChromeBoxSize, H: theme.ChromeBoxSize}
	}
	spec := placeBelowTitlebarAnchor(anchor, m.InGlassCapsule)
	if m.AlignRight {
		spec = spec.WithAlignX(bui.AlignX{Kind: bui.AlignRight})
	}
	estH := bui.EstimateMenuHeight(m.Items) + m.HeaderH
	bui.FloatingMenuPanel(c, bui.FloatingMenuPanelOptions{
		ID:           m.Key,
		Spec:         spec,
		Width:        menuW,
		EstHeight:    estH,
		MaxHeightCap: 360,
		AutoFocus:    true,
		Inline:       true,
		OnClose:      func() { p.MenuState.CloseAndRestoreFocus(c) },
	}, func(card ui.Element, layout bui.FloatingMenuLayout) {
		navigateTitlebarMenu(c, card, m.Items, p.MenuState)
		card.Children(func() {
			bui.Scroll(c).FillWidth().MaxHeight(layout.InnerMaxHeight).Children(func() {
				ui.Column(c).FillWidth().Gap(theme.MenuGap).Children(func() {
					if m.Header != nil {
						m.Header()
					}
					for i, it := range m.Items {
						row := bui.MenuRow(c, it, i == p.MenuState.MenuCursor)
						if i == p.MenuState.MenuCursor && p.MenuState.MenuRevealCursor {
							bui.RevealActiveItem(row)
						}
					}
				})
			})
		})
		p.MenuState.closeOnOutsidePress(card)
	})
}
