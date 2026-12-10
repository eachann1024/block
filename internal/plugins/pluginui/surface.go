package pluginui

import (
	"strings"

	"block/internal/icons"
	"block/internal/modals"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func surfaceRenderScope(pluginID string, surface plugins.Surface) string {
	if surface == "" || surface == plugins.SurfaceSettingsPage {
		return pluginID
	}
	clean := strings.NewReplacer(":", "-", "/", "-").Replace(string(surface))
	return pluginID + "-" + clean
}

// RenderSurface draws one plugin surface (settings section, panel or dialog
// body) with the same declarative renderer as plugin settings pages.
func (c *Controller) RenderSurface(pluginID string, surface plugins.Surface) {
	c.renderSurface(pluginID, surface, "")
}

func (c *Controller) renderSurface(pluginID string, surface plugins.Surface, outerSectionTitle string) {
	ctx := ui.Current()
	if c == nil || c.sup == nil {
		return
	}
	inst, ok := c.sup.GetInstalled(pluginID)
	if !ok || !inst.Enabled {
		return
	}

	vs := c.sup.EnsureSurfaceView(pluginID, surface)
	pal := theme.Ocean()
	scope := surfaceRenderScope(pluginID, surface)
	bodyGap := theme.Space12
	cardGap := theme.Space16
	sidebar := strings.HasPrefix(string(surface), plugins.SurfacePrefixSidebarSection)
	panel := strings.HasPrefix(string(surface), plugins.SurfacePrefixPanel)
	glassShell := theme.GlassShellEnabled()
	if surface == plugins.SurfaceSettingsPage {
		if glassShell {
			bodyGap = theme.Space20
			cardGap = theme.Space20
		} else {
			bodyGap = theme.SettingsSectionGap
			cardGap = theme.SettingsSectionGap
		}
	} else if glassShell {
		bodyGap = theme.GlassGroupGap
		cardGap = theme.GlassGroupGap
	} else if sidebar {
		bodyGap = theme.Space6
		cardGap = theme.Space8
	}

	ui.Column().Key("plugin-surface-body-"+scope).Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(bodyGap)).Children(func() {
		if vs.Error != "" {
			errRowAttrs := []style.Attr{
				style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space10, theme.Space12),
				style.Gap(theme.Space12), style.Radius(theme.RadiusMD), style.Background(pal.DangerSurface),
				style.Align(style.Center), style.Justify(style.SpaceBetween), bui.CascadeRowTransition(0),
			}
			errorColor := pal.Danger
			if glassShell {
				bg := pal.Danger.Alpha(0.10)
				border := pal.Danger.Alpha(0.32)
				if theme.GlassUsesOpaqueSurface(ctx.Preferences()) {
					bg = pal.DangerSurface
					border = pal.GlassOutlineOn(bg)
				}
				errRowAttrs = append(errRowAttrs, style.Background(bg), style.BorderWidth(theme.GlassBorderWidth), style.BorderColor(border))
				errorColor = pal.GlassTextColor(errorColor, bg)
			}
			errorRow := ui.Row().Key("plugin-error-" + scope).Style(errRowAttrs...)
			errorRow.Children(func() {
				ui.Text(vs.Error).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(errorColor), style.Grow(1), style.MinWidth(0))
				busy := vs.Loading || vs.BusyAction != ""
				label := theme.Tr("重新加载", "Reload")
				if busy {
					label = theme.Tr("加载中…", "Loading…")
				}
				refIc := icons.Refresh
				reloadBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:       "plugin-reload-" + scope,
					Label:    label,
					Leading:  &refIc,
					Style:    bui.ButtonSecondary,
					Disabled: busy,
					Loading:  busy,
				})
				reloadBtn.OnClick(func() {
					if !busy {
						c.sup.ReloadSurfaceViewAsync(pluginID, surface)
					}
				})
			})
		}

		if vs.Loading && vs.Page == nil {
			msg := theme.Tr("正在加载插件页面…", "Loading plugin page…")
			bui.SettingsRowFrame(ui.Row().Key("plugin-loading-" + scope)).Style(style.Gap(theme.Space8)).Children(func() {
				ui.Spinner().Style(style.FontSize(theme.IconAction), style.TextColor(pal.Accent)).Label(msg)
				ui.Text(msg).
					Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary))
			})
			return
		}

		if vs.Page != nil {
			if surface == plugins.SurfaceSettingsPage && vs.Page.RefreshIntervalMs > 0 {
				c.sup.ScheduleLiveRefresh(pluginID, vs.Page.RefreshIntervalMs)
			}
			page := vs.Page
			if outerSectionTitle != "" && len(page.Cards) == 1 &&
				strings.EqualFold(strings.TrimSpace(page.Cards[0].Title), strings.TrimSpace(outerSectionTitle)) {
				cloned := *page
				cards := append([]plugins.UICard(nil), page.Cards...)
				cards[0].Title = ""
				cloned.Cards = cards
				page = &cloned
			}
			fb := actionFeedbackFromView(vs)
			fb.CompactLayout = sidebar || panel
			fb.SidebarLayout = sidebar
			renderPageCardsWithScope(

				scope,
				cardGap,
				page,
				vs.Values,
				fb,
				c.inputBindingsForSurface(pluginID, surface),
				func(controlID string, nextValue any, immediate bool) {
					c.sup.UpdateSurfaceControlValue(pluginID, surface, controlID, nextValue, immediate)
				},
				func(actionID string, _ map[string]any) {
					c.sup.TriggerSurfaceActionAsync(pluginID, surface, actionID)
				},
			)
		}
	})
}

// RenderSettingsSections appends plugin sections declared for a built-in settings tab.
func (c *Controller) RenderSettingsSections(tab string, onSelectTab func(nextTab string)) {
	if c == nil || c.sup == nil {
		return
	}
	sections := c.sup.SettingsSections(tab)
	if len(sections) == 0 {
		return
	}
	pal := theme.Ocean()
	for _, sec := range sections {
		s := sec
		inst, ok := c.sup.GetInstalled(s.PluginID)
		if !ok || !inst.Enabled {
			continue
		}
		var lead, trail func()
		if strings.TrimSpace(s.Title) != "" {
			if len(s.Icon.StrokePaths) > 0 {
				icSpec := s.Icon
				lead = func() {
					DrawDuoSpec(icSpec, theme.IconRow, pal.DuoIconColors(pal.Text))
				}
			}
			if onSelectTab != nil {
				trail = func() {
					jump := ui.ButtonBase().Key("plugin-sec-jump-"+s.PluginID+"-"+s.ID).
						Style(style.Padding(theme.Space2, theme.Space6), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.Hover))).
						Label(theme.Tr("前往插件设置", "Open plugin settings"))
					jump.Children(func() {
						icons.DrawAnimated(icons.TbChevronRight, theme.IconMicro, pal.HoverIconColors(false), false)
					})
					jump.OnClick(func() {
						onSelectTab(modals.TabPluginPrefix + s.PluginID)
					})
				}
			}
		}
		bui.SettingsGroupWithIcon(lead, s.Title, trail, func() {
			c.renderSurface(s.PluginID, s.Surface, s.Title)
		}).Key("plugin-settings-sec-" + s.PluginID + "-" + s.ID)
	}
}

// RenderSidebarSections draws compact declarative cards contributed by enabled
// ui:sidebar plugins above the sidebar footer.
func (c *Controller) RenderSidebarSections() {
	if c == nil || c.sup == nil {
		return
	}
	sections := c.sup.SidebarSections()
	if len(sections) == 0 {
		return
	}
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	bui.Scroll(nil).Key("plugin-sidebar-sections").Style(style.Width(style.Fill), style.MaxHeight(240), style.Shrink(1)).Children(func() {
		listAttrs := []style.Attr{style.Width(style.Fill), style.Padding(theme.Space6, theme.TreeOuterPadX, theme.Space4, theme.TreeOuterPadX), style.Gap(theme.Space8)}
		if glassShell {
			listAttrs = []style.Attr{style.Width(style.Fill), style.Padding(theme.Space4, theme.GlassShellPad), style.Gap(theme.GlassGroupGap)}
		}
		list := ui.Column().Style(listAttrs...)
		list.Children(func() {
			for _, sec := range sections {
				s := sec
				key := "plugin-sidebar-sec-" + s.PluginID + "-" + s.ID
				bindings := c.inputBindingsForSurface(s.PluginID, s.Surface)
				expanded := true
				if s.Collapsible && bindings != nil && bindings.IsCardExpanded != nil {
					expanded = bindings.IsCardExpanded("__sidebar_sec__:"+s.ID, s.DefaultCollapsed)
				}
				renderCard := func() {
					headerRow := func(hdrActive bool) {
						DrawDuoSpecAnimated(s.Icon, theme.IconRow, pal.DuoIconColors(pal.Text), hdrActive)
						ui.Text(s.Title).
							Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
								theme.WeightTitle)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						if s.Collapsible {
							chev := icons.TbChevronRight
							if expanded {
								chev = icons.ChevronDown
							}
							icons.DrawAnimated(chev, theme.IconMicro, pal.HoverIconColors(hdrActive), hdrActive)
						}
					}
					if s.Collapsible {
						hdrRad := theme.RadiusMD
						if glassShell {
							hdrRad = theme.RadiusListG
						}
						hdr := ui.ButtonBase().Key(key+"-hdr").Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space8), style.Gap(theme.Space8), style.Align(style.Center), style.Radius(hdrRad), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected))).Label(s.Title)
						if !glassShell {
							bui.AnimateSurfaceColors(hdr, style.Transparent, style.Transparent, false)
						}
						hdr.Children(func() { headerRow(false) })
						hdr.OnClick(func() {
							if bindings != nil && bindings.ToggleCardExpanded != nil {
								bindings.ToggleCardExpanded("__sidebar_sec__:"+s.ID, s.DefaultCollapsed)
							}
						})
					} else {
						ui.Row().Key(key+"-hdr").Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space8), style.Gap(theme.Space8), style.Align(style.Center)).
							Children(func() { headerRow(false) })
					}
					if expanded {
						c.renderSurface(s.PluginID, s.Surface, s.Title)
					}
				}
				if glassShell {
					card := bui.SettingsSection(renderCard).Key(key).Style(style.Shrink(0), style.Padding(theme.Space8), style.Gap(theme.Space6))
					bui.Probe(card, key)
				} else {
					card := ui.Column().Key(key).Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(theme.Space8), style.Gap(theme.Space6), style.Radius(theme.RadiusLG), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.Hairline))
					bui.Probe(card, key)
					card.Children(renderCard)
				}
			}
		})
	})
}
