package app

import (
	"block/internal/icons"
	"block/internal/theme"
	blockui "block/internal/ui"
	"block/internal/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// brandWebsiteURL is where the brand menu's "open website" row leads.
	brandWebsiteURL = "https://block.cooool.top"
	// brandMarkGap separates the brand wordmark from the sidebar toggle.
	brandMarkGap = 2
	// brandMenuHeaderH is the brand menu's single-line identity header (mark + name + version).
	brandMenuHeaderH = theme.MenuItemHeight
)

// titlebarBrandFits reports whether the brand wordmark beside a collapsed
// sidebar's toggle still leaves the tab cell the width its titles need; the
// mark is decoration, so it yields before tabs get squeezed. The check uses last
// frame's tab cell width with the mark's own width added back while hidden.
func titlebarBrandFits(p TitlebarProps) bool {
	m := p.MenuState
	if m == nil || m.pluginCenterW <= 0 {
		return true
	}
	brandW := blockui.AppMarkButtonWidth
	if m.BrandMenuAnchor.W > 0 {
		brandW = m.BrandMenuAnchor.W
	}
	centerW := m.pluginCenterW
	if m.brandHidden {
		centerW -= brandW + brandMarkGap
	}
	fits := centerW >= pluginCenterNeed(p)
	if fits == m.brandHidden {
		m.brandHidden = !fits
		blockui.Invalidate()
	}
	return fits
}

// renderBrandMark draws the "cooool.top" brand button; leadingGap separates it
// from a preceding sidebar toggle when one sits to its left. While the glass
// sidebar slides shut, its header mark and the titlebar's collapsed-state mark
// share a frame; only the owner binds the menu trigger and anchor, since one
// handle bound to two controls in a build panics.
func renderBrandMark(p TitlebarProps, leadingGap float32, owner bool) {
	open := p.MenuState != nil && p.MenuState.BrandMenuOpen
	versionLabel := brandVersionLabel(p)
	a11yLabel := versionLabel
	firstRow := blockui.TooltipRow{Trigger: "Block"}
	if p.AppVersion != "" {
		firstRow.Badge = "v" + p.AppVersion
		firstRow.BadgeMono = true
	}
	rows := []blockui.TooltipRow{firstRow}
	switch {
	case p.HasUpdate:
		status := nonEmptyOr(p.UpdateTooltip, theme.Tr("有可用更新", "Update available"))
		a11yLabel = versionLabel + ", " + status
		rows = append(rows, blockui.TooltipRow{
			Trigger:     status,
			TriggerTone: blockui.TooltipToneAccent,
		})
	case p.UpdateChecking:
		checking := theme.Tr("正在检查更新…", "Checking for updates…")
		a11yLabel = versionLabel + ", " + checking
		rows = append(rows, blockui.TooltipRow{
			Detail: checking,
		})
	}
	spec := blockui.TooltipSpec{
		Placement: blockui.TooltipBelow,
		Rows:      rows,
	}
	btn := blockui.AppMarkButton(blockui.AppMarkOptions{
		Label:       a11yLabel,
		TooltipSpec: &spec,
		Active:      open,
		UpdateDot:   p.HasUpdate,
	})
	if leadingGap > 0 {
		btn.Style(s.Margin(0, 0, 0, leadingGap))
	}
	if theme.GlassShellEnabled() && p.HasUpdate {
		pal := theme.Ocean()
		rim := titlebarBadgeRim(pal)
		if p.SidebarWide {
			rim = pal.Sidebar
		}
		btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			paintTitlebarBadgeDot(pt, r, theme.UpdaterBadgeDotSize, theme.Space2, pal.UpdaterColors().BadgeDot, rim)
		})
	}
	if !owner {
		return
	}
	if p.MenuState != nil {
		btn.Ref(&p.MenuState.BrandTrigger)
		ms := p.MenuState
		btn.Draw(func(_ *ui.Painter, r ui.Rect) {
			if r.W > 0 {
				ms.BrandMenuAnchor = r
			}
		})
	}
	btn.OnClick(func() {
		if p.MenuState == nil {
			return
		}
		if b := btn.Bounds(); b.W > 0 {
			p.MenuState.BrandMenuAnchor = b
		}
		p.MenuState.Close()
		p.MenuState.BrandMenuOpen = !open
		if !open {
			p.MenuState.MenuTrigger = &p.MenuState.BrandTrigger
		}
		blockui.Invalidate()
	})
}

// renderHiddenMarkUpdateButton keeps the update hint reachable when the brand
// wordmark is hidden: a download glyph with a dot appears only while an update waits.
func renderHiddenMarkUpdateButton(p TitlebarProps, leadingGap float32) {
	status := nonEmptyOr(p.UpdateTooltip, theme.Tr("有可用更新", "Update available"))
	opts := blockui.IconButtonOptions{
		ID:          "titlebar-update",
		Size:        26,
		IconSize:    16,
		Label:       status,
		Tooltip:     status,
		ChromeHover: true,
	}
	if theme.GlassShellEnabled() {
		opts.Size = theme.GlassCapsuleBtnSize
		opts.Radius = theme.RadiusPill
	}
	btn := blockui.IconButton(icons.Download, opts)
	if leadingGap > 0 {
		btn.Style(s.Margin(0, 0, 0, leadingGap))
	}
	pal := theme.Ocean()
	dot, size := pal.UpdaterColors().BadgeDot, theme.UpdaterBadgeDotSize
	rim := titlebarBadgeRim(pal)
	if theme.GlassShellEnabled() && p.SidebarWide {
		rim = pal.Sidebar
	}
	btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		paintTitlebarBadgeDot(pt, r, size, theme.Space2, dot, rim)
	})
	btn.OnClick(func() {
		if p.Update.Status == updater.StatusReady && p.OnInstallUpdate != nil {
			p.OnInstallUpdate()
		} else if p.OnOpenUpdater != nil {
			p.OnOpenUpdater()
		}
	})
}

func brandVersionLabel(p TitlebarProps) string {
	if p.AppVersion == "" {
		return "Block"
	}
	return "Block v" + p.AppVersion
}

// buildBrandMenuItems lists where the app comes from and how to keep it current.
func buildBrandMenuItems(p TitlebarProps) []blockui.MenuItemSpec {
	c := ui.Current()
	icSite := icons.LinkOpen
	icUpdate := icons.Refresh
	if p.HasUpdate {
		icUpdate = icons.Download
	}
	icStore := icons.Plug
	icAbout := icons.HelpCircle
	item := func(id, label, hint string, ic *icons.Icon, restoreFocus bool, fn func()) blockui.MenuItemSpec {
		return blockui.MenuItemSpec{ID: id, Label: label, Hint: hint, Icon: ic, OnClick: func() {
			if restoreFocus {
				p.MenuState.CloseAndRestoreFocus()
			} else {
				p.MenuState.Close()
			}
			if fn != nil {
				fn()
			}
		}}
	}
	updateLabel := p.UpdateMenuLabel
	if updateLabel == "" {
		switch {
		case p.HasUpdate:
			updateLabel = nonEmptyOr(p.UpdateTooltip, theme.Tr("有可用更新", "Update available"))
		case p.UpdateChecking:
			updateLabel = theme.Tr("正在检查更新…", "Checking for Updates…")
		default:
			updateLabel = theme.Tr("检查更新…", "Check for Updates…")
		}
	}
	items := []blockui.MenuItemSpec{
		item("brand-update", updateLabel, p.UpdateHint, &icUpdate, false, p.OnOpenUpdater),
		item("brand-website", theme.Tr("打开官网", "Open Website"), "", &icSite, true, func() { c.OpenURL(brandWebsiteURL) }),
		item("brand-plugin-store", theme.Tr("插件商店", "Plugin Store"), "", &icStore, false, p.OnOpenPluginStore),
		{Separator: true},
		item("brand-about", theme.Tr("关于 Block", "About Block"), "", &icAbout, false, p.OnOpenAbout),
	}
	return items
}

func renderBrandMenu(p TitlebarProps) {
	pal := theme.Ocean()
	renderTitlebarAnchoredMenu(p, titlebarMenuSpec{
		Key:            "brand-menu",
		Anchor:         p.MenuState.BrandMenuAnchor,
		InGlassCapsule: !p.SidebarWide,
		Width:          SidebarDefaultW,
		Items:          buildBrandMenuItems(p),
		HeaderH:        brandMenuHeaderH + 7 + theme.MenuGap*2,
		Header: func() {
			ui.Row().Key("brand-menu-header").Style(s.Width(s.Fill), s.Height(brandMenuHeaderH), s.NoShrink(true), s.Padding(0, theme.Space10, 0, theme.Space10), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(theme.IconRow), s.Height(theme.IconRow), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					blockui.AppMarkImage(theme.IconAction)
				})
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("Block").Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
					theme.WeightRegular)), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				if p.AppVersion != "" {
					// TODO(mygo 1.0): .TextColor(pal.MenuMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("v"+p.AppVersion).Style(s.Font("monospace"), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.MenuMuted), s.SingleLine(true), s.NoShrink(true))
				}
			})
			blockui.MenuRow(blockui.MenuItemSpec{Separator: true}, false)
		},
	})
}

type titlebarMenuSpec struct {
	Key            string
	Anchor         ui.Rect
	InGlassCapsule bool
	AlignRight     bool
	Width          float32
	Items          []blockui.MenuItemSpec
	HeaderH        float32
	Header         func()
}

// renderTitlebarAnchoredMenu drops a keyboard-navigable menu card below a titlebar button.
func renderTitlebarAnchoredMenu(p TitlebarProps, m titlebarMenuSpec) {
	c := ui.Current()
	vpW, vpH := blockui.WindowSize(c)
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
		spec = spec.WithAlignX(blockui.AlignX{Kind: blockui.AlignRight})
	}
	maxH := blockui.MaxHeightForSpec(spec, vpW, vpH, 360)
	popH := min(blockui.EstimateMenuHeight(m.Items)+m.HeaderH, maxH)
	pl := blockui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

	closeMenu := func() {
		p.MenuState.Close()
		blockui.Invalidate()
	}
	geom := blockui.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, MaxHeight: maxH, Placement: pl}
	blockui.PersistentOverlay(m.Key, geom, closeMenu, func(slot *blockui.OverlaySlot) {
		backdrop := ui.Box().Key(m.Key + "-backdrop").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
		backdrop.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				slot.Close()
			}
		})
		card := ui.Column().Key(m.Key).Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			g := slot.Geom()
			return s.Of(s.Left(g.X), s.Top(g.Y), s.Width(g.Width), s.MaxHeight(g.MaxHeight))
		})).Focusable().FocusRing(false).AutoFocus().Role(ui.RoleMenu)
		blockui.MenuSurface(card)
		blockui.ApplyPlacementMotion(card, slot.GeomPeek().Placement)
		card.Children(func() {
			slot.RenderBody()
		})
	}, func(slot *blockui.OverlaySlot) {
		inner := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.MenuGap))
		inner.OverlayShortcut(0, ui.KeyEscape, func() {
			p.MenuState.CloseAndRestoreFocus()
			blockui.Invalidate()
		})
		navigateTitlebarMenu(inner, m.Items, p.MenuState)
		inner.Children(func() {
			blockui.Scroll(slot.Scroll()).Style(s.Width(s.Fill), s.MaxHeight(blockui.MenuInnerMaxHeight(maxH))).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.MenuGap)).Children(func() {
					if m.Header != nil {
						m.Header()
					}
					for i, it := range m.Items {
						row := blockui.MenuRow(it, i == p.MenuState.MenuCursor)
						if i == p.MenuState.MenuCursor && p.MenuState.MenuRevealCursor {
							blockui.RevealActiveItem(row)
						}
					}
				})
			})
		})
	})
}
