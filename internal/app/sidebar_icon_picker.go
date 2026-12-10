package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	iconPickerWidth     float32 = 236 // 6 × 34 cells + 5 × 2 gaps + 2 × 10 padding + border
	iconPickerMaxHeight float32 = 288
	iconPickerMinHeight float32 = 180
	iconPickerPadX      float32 = 10
	iconPickerRailBtn   float32 = 26
	iconPickerHeaderH   float32 = 42
	iconPickerFooterH   float32 = 42
	iconPickerCell      float32 = 34
	iconPickerCellGap   float32 = 2
	iconPickerSwatch    float32 = 16
	iconPickerCols              = 6
)

type iconPickerCellSelectionMatch struct {
	recent bool
}

type iconPickerRailSelectionMatch struct{}

func iconPickerPlacementSpec(iconRect, rowRect ui.Rect, anchor string) blockui.PlacementSpec {
	if anchor != "titlebar" {
		sideRef := iconRect
		if anchor == "switcher" && rowRect.W > 0 && rowRect.H > 0 {
			sideRef = rowRect
		}
		if sideRef.W > 0 && sideRef.H > 0 {
			if rowRect.H > 0 && rowRect.Y <= sideRef.Y && rowRect.Y+rowRect.H >= sideRef.Y+sideRef.H {
				sideRef.Y = rowRect.Y
			}
			return blockui.PlaceBelow(sideRef).WithGap(6).WithMargin(8).WithAlignX(blockui.CascadeRight(6))
		}
	}

	rectAnchor := iconRect
	if rectAnchor.W <= 0 && rectAnchor.H <= 0 {
		rectAnchor = rowRect
	}
	if rectAnchor.W <= 0 && rectAnchor.H <= 0 {
		rectAnchor = ui.Rect{X: 24, Y: 80, W: 22, H: 22}
	}
	return blockui.PlaceBelow(rectAnchor).WithGap(6).WithMargin(8)
}

func iconPickerLocale() string {
	return theme.Tr("zh", "en")
}

func sidebarRelPath(notebookRoot, targetPath string) string {
	if notebookRoot == "" || targetPath == "" {
		return ""
	}
	rel, err := filepath.Rel(filepath.Clean(notebookRoot), filepath.Clean(targetPath))
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

func sidebarNotebookIcon(p SidebarProps, nbRoot string) (plugins.ResolvedFileIcon, bool) {
	if nbRoot == "" {
		return plugins.ResolvedFileIcon{}, false
	}
	if ic, ok := p.NotebookIcons[nbRoot]; ok {
		return ic, true
	}
	cleanTarget := filepath.Clean(nbRoot)
	for k, ic := range p.NotebookIcons {
		if filepath.Clean(k) == cleanTarget {
			return ic, true
		}
	}
	if p.ActiveNotebook != "" && filepath.Clean(p.ActiveNotebook) == cleanTarget {
		if ic, ok := p.FileIcons[plugins.NotebookFileIconRelPath]; ok {
			return ic, true
		}
	}
	return plugins.ResolvedFileIcon{}, false
}

func iconPickerTarget(state *SidebarUIState, activeNB string) (nbRoot, rel string) {
	if state == nil || state.IconPickerPath == "" {
		return "", ""
	}
	nbRoot = state.IconPickerNotebook
	if nbRoot == "" {
		nbRoot = activeNB
	}
	if nbRoot == "" {
		return "", ""
	}
	if filepath.Clean(state.IconPickerPath) == filepath.Clean(nbRoot) {
		return nbRoot, plugins.NotebookFileIconRelPath
	}
	return nbRoot, sidebarRelPath(nbRoot, state.IconPickerPath)
}

func renderSidebarIconPicker(p SidebarProps, scrim ui.Element, vpW, vpH float32) {
	card := renderSidebarIconPickerCard(p, scrim, vpW, vpH)
	if !card.Valid() {
		return
	}
	card.OnPressOutside(func() {
		p.State.ClosePopups()
		blockui.Invalidate()
	})
	scrim.OverlayShortcut(0, ui.KeyEscape, func() {
		p.State.ClosePopups()
		blockui.Invalidate()
	})
}

func renderSidebarIconPickerCard(p SidebarProps, scrim ui.Element, vpW, vpH float32) ui.Element {
	pack := p.FileIconPack
	if pack == nil || pack.Pack == nil || len(pack.Pack.Icons) == 0 || p.OnSetFileIcon == nil {
		p.State.CloseIconPicker()
		return ui.Element{}
	}
	nbRoot, rel := iconPickerTarget(p.State, p.ActiveNotebook)
	if nbRoot == "" || rel == "" {
		p.State.CloseIconPicker()
		return ui.Element{}
	}

	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	cellRadius, railRadius := theme.RadiusMD, theme.RadiusSM
	hoverBG := pal.MenuHover
	if glassShell {
		cellRadius, railRadius = theme.RadiusListG, theme.RadiusListG
		hoverBG = pal.Glass(false).MenuHoverBG
	}
	loc := iconPickerLocale()
	var curIcon plugins.ResolvedFileIcon
	var hasCustom bool
	if rel == plugins.NotebookFileIconRelPath {
		curIcon, hasCustom = sidebarNotebookIcon(p, nbRoot)
	} else {
		curIcon, hasCustom = p.FileIcons[rel]
	}
	activeTint := p.State.IconPickerTint
	if hasCustom {
		activeTint = theme.NormalizeIconTint(curIcon.Tint)
		p.State.IconPickerTint = activeTint
	} else {
		activeTint = theme.NormalizeIconTint(string(activeTint))
	}

	popW := min(iconPickerWidth, max(vpW-16, 220))
	popH := min(iconPickerMaxHeight, max(vpH-16, iconPickerMinHeight))
	spec := iconPickerPlacementSpec(p.State.IconPickerIconBounds, p.State.IconPickerRowBounds, p.State.IconPickerAnchor)

	catIcons := make(map[string][]plugins.FileIconDef, len(pack.Pack.Categories))
	for _, ic := range pack.Pack.Icons {
		catIcons[ic.Category] = append(catIcons[ic.Category], ic)
	}

	if p.State.IconPickerActiveCat == "" && len(pack.Pack.Categories) > 0 {
		p.State.IconPickerActiveCat = pack.Pack.Categories[0].ID
	}

	applyIcon := func(iconID string) {
		p.State.IconPickerTint = activeTint
		p.OnSetFileIcon(pack.PluginID, nbRoot, rel, iconID, string(activeTint))
	}

	applyTint := func(tint theme.IconTint) {
		p.State.IconPickerTint = tint
		if hasCustom {
			p.OnSetFileIcon(pack.PluginID, nbRoot, rel, curIcon.IconID, string(tint))
			return
		}
		fallback := "note"
		if p.State.IconPickerIsDir {
			fallback = "folder"
		}
		if _, ok := pack.ByID[fallback]; ok {
			p.OnSetFileIcon(pack.PluginID, nbRoot, rel, fallback, string(tint))
		}
	}

	resetIcon := func() {
		p.State.IconPickerTint = theme.IconTintNone
		p.OnSetFileIcon(pack.PluginID, nbRoot, rel, "", string(theme.IconTintNone))
	}

	showRail := len(pack.Pack.Categories) > 1
	var headerH float32
	if showRail {
		headerH = iconPickerHeaderH
	}

	renderIconCell := func(keyPrefix string, ic plugins.FileIconDef, allowReveal bool) {
		selected := hasCustom && curIcon.IconID == ic.ID
		cell := ui.ButtonBase().Key(keyPrefix+"-"+ic.ID).
			Style(s.Width(iconPickerCell), s.Height(iconPickerCell), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(cellRadius), s.Cursor(s.CursorPointer)).FocusRing(false).
			AccessSelected(selected).Label(ic.Name.Resolve(loc))

		bg, bd := s.Transparent, s.Transparent
		if selected {
			bg, bd = pal.Selected, pal.SelectedBorder
		}
		slidePill := glassShell && selected && blockui.SlidesSelection()
		if slidePill {
			cell.Style(s.Background(s.Transparent), s.BorderWidth(0.5), s.BorderColor(s.Transparent))
		} else if glassShell && selected {
			blockui.GlassListSelectedSurface(cell)
		} else {
			blockui.AnimateSurfaceColors(cell, bg, bd, false)
			if !selected {
				cell.Style(s.Hover(s.Background(hoverBG)), s.Pressed(s.Background(hoverBG)))
			}
		}
		blockui.TactileButton(cell, false, false, false)
		blockui.RichTooltip(cell, blockui.TooltipSpec{
			Placement: blockui.TooltipAbove,
			Rows:      []blockui.TooltipRow{{Trigger: ic.Name.Resolve(loc)}},
		})

		lineCol := pal.MenuIcon
		if selected {
			lineCol = pal.Text
		}
		cellTint := theme.IconTintNone
		if selected {
			cellTint = activeTint
		}
		colors := pal.TintedDuoIconColors(cellTint, lineCol, selected)
		var spec plugins.DuoIconSpec
		if ic.Spec != nil {
			spec = *ic.Spec
		}
		cell.Children(func() {
			if slidePill {
				blockui.SlidingSelectionPill(iconPickerCellSelectionMatch{recent: keyPrefix == "recent"})
			}
			pluginui.DrawFileIconAnimated(ic.Ref, spec, 20, colors, selected)
		})
		blockui.Probe(cell, "icon-picker-cell:"+ic.ID)

		if allowReveal && selected && p.State.IconPickerRevealCurrent {
			cell.ScrollIntoView(ui.ScrollIntoViewOptions{
				Align: s.Center,
			})
			p.State.IconPickerRevealCurrent = false
		}
		cell.OnClick(func() {
			applyIcon(ic.ID)
		})
	}

	renderGrid := func(keyPrefix string, list []plugins.FileIconDef, allowReveal bool) {
		for start := 0; start < len(list); start += iconPickerCols {
			end := min(start+iconPickerCols, len(list))
			row := list[start:end]
			ui.Row().Key(fmt.Sprintf("%s-r%d", keyPrefix, start)).Style(s.Width(s.Fill), s.Gap(iconPickerCellGap)).Children(func() {
				for _, ic := range row {
					renderIconCell(keyPrefix, ic, allowReveal)
				}
			})
		}
	}

	var card ui.Element
	blockui.FloatingMenuPanel(blockui.FloatingMenuPanelOptions{
		ID:           "sidebar-icon-picker",
		Spec:         spec,
		Width:        popW,
		EstHeight:    popH,
		MaxHeightCap: iconPickerMaxHeight,
		NoPadding:    true,
		Role:         ui.RoleDialog,
		Inline:       true,
		FixedHeight:  true,
	}, func(panel ui.Element, layout blockui.FloatingMenuLayout) {
		card = panel
		panel.Label(theme.Tr("选择图标", "Choose Icon"))
		bodyH := max(min(popH, layout.MaxHeight)-headerH-iconPickerFooterH-2, 80)
		panel.Children(func() {
			// 1. Header: category quick-jump rail.
			if showRail {
				// TODO(mygo 1.0): .Height(headerH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .BorderColor(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("icon-picker-header").Style(s.Width(s.Fill), s.Height(headerH), s.NoShrink(true), s.Padding(0, iconPickerPadX, 0, iconPickerPadX), s.Align(s.Center), s.Justify(s.SpaceBetween), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).
					Children(func() {
						for _, cat := range pack.Pack.Categories {
							cat := cat
							active := p.State.IconPickerActiveCat == cat.ID
							cb := ui.ButtonBase().Key("icon-rail-"+cat.ID).
								Style(s.Width(iconPickerRailBtn), s.Height(iconPickerRailBtn), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(railRadius), s.Cursor(s.CursorPointer)).FocusRing(false).
								AccessSelected(active).Label(cat.Name.Resolve(loc))
							bg := s.Transparent
							if active {
								bg = pal.Selected
							}
							slidePill := glassShell && active && blockui.SlidesSelection()
							if slidePill {
								cb.Style(s.Background(s.Transparent))
							} else if glassShell && active {
								blockui.GlassListSelectedSurface(cb)
							} else {
								blockui.AnimateSurfaceColors(cb, bg, s.Transparent, false)
								if !active {
									cb.Style(s.Hover(s.Background(hoverBG)), s.Pressed(s.Background(hoverBG)))
								}
							}
							blockui.RichTooltip(cb, blockui.TooltipSpec{
								Placement: blockui.TooltipAbove,
								Rows:      []blockui.TooltipRow{{Trigger: cat.Name.Resolve(loc)}},
							})
							if def, ok := pack.ByID[cat.Icon]; ok {
								lineCol := pal.MenuMuted
								if active {
									lineCol = pal.Text
								}
								colors := pal.TintedDuoIconColors(theme.IconTintNone, lineCol, false)
								var spec plugins.DuoIconSpec
								if def.Spec != nil {
									spec = *def.Spec
								}
								cb.Children(func() {
									if slidePill {
										blockui.SlidingSelectionPill(iconPickerRailSelectionMatch{})
									}
									pluginui.DrawFileIconAnimated(def.Ref, spec, theme.IconAction, colors, active)
								})
							} else if slidePill {
								cb.Children(func() {
									blockui.SlidingSelectionPill(iconPickerRailSelectionMatch{})
								})
							}
							blockui.Probe(cb, "icon-rail:"+cat.ID)
							cb.OnClick(func() {
								p.State.IconPickerActiveCat = cat.ID
								p.State.IconPickerJumpCat = cat.ID
								blockui.Invalidate()
							})
						}
					})
			}

			// 2. Scrollable icon grid
			if p.State.IconPickerScroll == nil {
				p.State.IconPickerScroll = ui.NewScrollState()
			}
			scrollBox := blockui.Scroll(p.State.IconPickerScroll).Key("icon-picker-scroll").
				Style(s.Width(s.Fill), s.Height(bodyH), s.NoShrink(true))
			scrollRect := scrollBox.Bounds()
			var observedCat string
			scrollBox.Children(func() {
				secLabel := func(text string) {
					ui.Row().Style(s.Width(s.Fill), s.Padding(theme.Space8, theme.Space4, theme.Space4, theme.Space4)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.MenuMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(text).Style(s.FontSize(theme.FontSmall), s.TextColor(pal.MenuMuted), s.SingleLine(true))
					})
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(0, iconPickerPadX, theme.Space8, iconPickerPadX), s.Gap(iconPickerCellGap)).Children(func() {
					if len(pack.Recent) > 0 {
						recDefs := make([]plugins.FileIconDef, 0, len(pack.Recent))
						for _, id := range pack.Recent {
							if def, ok := pack.ByID[id]; ok {
								recDefs = append(recDefs, def)
							}
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(recDefs) > 0 {
							ui.Column().Key("icon-sec-recent").Style(s.Width(s.Fill), s.Gap(iconPickerCellGap)).Children(func() {
								secLabel(theme.Tr("最近使用", "Recent"))
								renderGrid("recent", recDefs, false)
							})
						}
					}

					for _, cat := range pack.Pack.Categories {
						list := catIcons[cat.ID]
						if len(list) == 0 {
							continue
						}
						ui.Column().Key("icon-sec-"+cat.ID).Style(s.Width(s.Fill), s.Gap(iconPickerCellGap)).Children(func() {
							hdr := ui.Row().Key("icon-hdr-"+cat.ID).Style(s.Width(s.Fill), s.Padding(theme.Space8, theme.Space4, theme.Space4, theme.Space4)).Children(func() {
								// TODO(mygo 1.0): .TextColor(pal.MenuMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(cat.Name.Resolve(loc)).Style(s.FontSize(theme.FontMeta), s.TextColor(pal.MenuMuted), s.SingleLine(true))
							})
							if p.State.IconPickerJumpCat == cat.ID {
								hdr.ScrollIntoView(ui.ScrollIntoViewOptions{
									Align:     s.Start,
									Animation: &blockui.SpringTactile,
								})
								p.State.IconPickerJumpCat = ""
							}
							if scrollRect.H > 0 {
								if hb := hdr.Bounds(); hb.H > 0 && hb.Y <= scrollRect.Y+28 {
									observedCat = cat.ID
								}
							}
							renderGrid("cat-"+cat.ID, list, true)
						})
					}
				})
			})
			if p.State.IconPickerJumpCat == "" && observedCat != "" {
				p.State.IconPickerActiveCat = observedCat
			}

			// 3. Footer: 7 solid tint swatches + icon-only Reset (matches the design).
			// TODO(mygo 1.0): .BorderColor(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("icon-picker-footer").Style(s.Width(s.Fill), s.Height(iconPickerFooterH), s.NoShrink(true), s.Padding(0, iconPickerPadX, 0, iconPickerPadX), s.Gap(theme.Space4), s.Align(s.Center), s.BorderColor(pal.Hairline), s.BorderWidth(1, 0, 0, 0)).
				Children(func() {
					for _, t := range theme.IconTints {
						t := t
						selected := activeTint == t
						hue := pal.IconTintSwatch(t)
						sw := ui.ButtonBase().Key("icon-tint-"+string(t)).
							Style(s.Width(iconPickerSwatch+4), s.Height(iconPickerSwatch+4), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.Cursor(s.CursorPointer)).FocusRing(false).
							Label(theme.IconTintLabel(t))
						// Keep the button surface clear; the selected state is drawn by the ring only.
						blockui.AnimateSurfaceColors(sw, s.Transparent, s.Transparent, false)
						dotSize := iconPickerSwatch
						blockui.RichTooltip(sw, blockui.TooltipSpec{
							Placement: blockui.TooltipAbove,
							Rows:      []blockui.TooltipRow{{Trigger: theme.IconTintLabel(t)}},
						})
						sw.Children(func() {
							// Selected: same solid dot with a small check, no ring or halo.
							ui.Box().Style(s.Width(dotSize), s.Height(dotSize), s.Radius(theme.RadiusPill), s.Background(hue), s.Align(s.Center), s.Justify(s.Center)).
								Children(func() {
									if selected {
										icons.Draw(icons.Check, 11, pal.MinimalIconColors(pal.AccentText))
									}
								})
						})
						blockui.Probe(sw, "icon-tint:"+string(t))
						sw.OnClick(func() {
							applyTint(t)
						})
					}
					ui.Box().Style(s.Grow(1))

					resetBtn := ui.ButtonBase().Key("icon-picker-reset").
						Style(s.Width(iconPickerRailBtn), s.Height(iconPickerRailBtn), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(railRadius), s.Cursor(s.CursorPointer)).FocusRing(false).
						Disabled(!hasCustom).
						Label(theme.Tr("恢复默认", "Reset"))
					blockui.AnimateSurfaceColors(resetBtn, s.Transparent, s.Transparent, false)
					if hasCustom {
						resetBtn.Style(s.Hover(s.Background(hoverBG)), s.Pressed(s.Background(hoverBG)))
					}
					fg := pal.TextSecondary
					if !hasCustom {
						fg = pal.Placeholder
					}
					blockui.RichTooltip(resetBtn, blockui.TooltipSpec{
						Placement: blockui.TooltipAbove,
						Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("恢复默认", "Reset")}},
					})
					resetBtn.Children(func() {
						icons.DrawAnimated(icons.Refresh, theme.IconAction, pal.DuoIconColors(fg), false)
					})
					blockui.Probe(resetBtn, "icon-picker-reset")
					if hasCustom {
						resetBtn.OnClick(func() {
							resetIcon()
						})
					}
				})
		})
	})

	return card
}
