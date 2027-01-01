package modals

import (
	"slices"
	"strings"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (m *Manager) resetAppearanceControls() {
	m.fontPickerOpen = ""
	m.themeErrorTarget = ""
	m.appearanceMenu = appearanceMenu{}
	m.settingsScroll.ScrollTo(0, 0, ui.Animation{})
}

func (m *Manager) renderSettingsAppearanceTab(c *ui.Context) {
	st := m.currentState()
	pal := theme.Ocean()

	body := ui.Column(c.Key("settings-appearance-body")).FillWidth().MinWidth(0).Gap(theme.Space20)
	width := body.Bounds().W
	if width <= 0 {
		if winW, _ := c.Size(); winW > 0 {
			width = max(1, winW-theme.SidebarDefaultWidth-2*theme.SettingsPagePad)
		}
	}
	twoCol := width <= 0 || width >= bui.EditorialTwoColMinW

	body.Children(func() {
		languages := []model.LanguageMode{model.LangZh, model.LangEn}
		lang := max(0, slices.Index(languages, theme.Language()))
		bui.SettingsEditorialHeader(
			c,
			theme.Tr("外观与字体", "Appearance & fonts"),
			theme.Tr("语言、主题、强调色与排版", "Language, theme, accent & typography"),
			func() {
				if bui.SegmentedControlWithOptions(c, "settings-lang", &lang, []bui.SegmentOption{
					{
						ID:    "settings-lang-zh",
						Label: "简体中文",
						Leading: func(c *ui.Context, _ ui.Color) {
							ui.Box(c).Size(bui.EditorialFlagW, bui.EditorialFlagH).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
								bui.PaintFlagBadge(p, r, true, pal)
							})
						},
					},
					{
						ID:    "settings-lang-en",
						Label: "English",
						Leading: func(c *ui.Context, _ ui.Color) {
							ui.Box(c).Size(bui.EditorialFlagW, bui.EditorialFlagH).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
								bui.PaintFlagBadge(p, r, false, pal)
							})
						},
					},
				}, bui.SegmentedControlOptions{AccessibilityLabel: theme.Tr("语言", "Language")}) {
					picked := languages[lang]
					theme.SetLanguage(picked)
					m.mutateState(func(s *model.AppState) { s.Language = picked })
				}
			},
		)

		m.appearanceThemes(c, width, st.BrandDeco)
		m.appearanceAccent(c, width, st)

		renderLeftCol := func() {
			curTheme := st.Theme
			if curTheme == "" {
				curTheme = theme.CurrentThemeMode()
			}
			modeIcon := "moon"
			if curTheme == model.ThemeLight || (curTheme == model.ThemeSystem && !pal.Dark) {
				modeIcon = "sun"
			}
			bui.SettingsEditorialRowStacked(
				c,
				func() { bui.EditorialGlyphBox(c, modeIcon, theme.IconAction, pal.TextSecondary) },
				theme.Tr("配色", "Color mode"),
				true,
				func() {
					modes := []model.ThemeMode{model.ThemeSystem, model.ThemeLight, model.ThemeDark}
					active := max(0, slices.Index(modes, curTheme))
					if bui.SegmentedControlWithOptions(c, "settings-mode", &active, []bui.SegmentOption{
						{ID: "settings-theme-system", Label: theme.Tr("系统", "System"), Leading: func(c *ui.Context, fg ui.Color) { bui.EditorialGlyphBox(c, "monitor", theme.IconMicro, fg) }},
						{ID: "settings-theme-light", Label: theme.Tr("浅色", "Light"), Leading: func(c *ui.Context, fg ui.Color) { bui.EditorialGlyphBox(c, "sun", theme.IconMicro, fg) }},
						{ID: "settings-theme-dark", Label: theme.Tr("深色", "Dark"), Leading: func(c *ui.Context, fg ui.Color) { bui.EditorialGlyphBox(c, "moon", theme.IconMicro, fg) }},
					}, bui.SegmentedControlOptions{AccessibilityLabel: theme.Tr("配色", "Color mode"), FillWidth: true}) {
						picked := modes[active]
						sysDark := c.Theme().Dark
						if mygo.App.IsReady() {
							sysDark = mygo.Theme.IsDark()
						}
						theme.SetThemeMode(picked, sysDark)
						if mygo.App.IsReady() {
							switch picked {
							case model.ThemeDark:
								mygo.Theme.SetSource(mygo.ThemeDark)
							case model.ThemeLight:
								mygo.Theme.SetSource(mygo.ThemeLight)
							default:
								mygo.Theme.SetSource(mygo.ThemeSystem)
							}
						}
						if m.PluginHost != nil {
							m.PluginHost.SyncTheme()
						}
						m.mutateState(func(s *model.AppState) { s.Theme = picked })
					}
				},
			)
			m.appearanceEffects(c, width, st)
		}

		renderRightCol := func() {
			m.appearanceTypography(c, width, st)
		}

		if twoCol {
			ui.Row(c.Key("settings-appearance-cols")).FillWidth().MinWidth(0).AlignItems(ui.Start).Gap(theme.Space20).Children(func() {
				ui.Column(c.Key("settings-appearance-left")).Grow(1).Basis(0).MinWidth(0).Children(renderLeftCol)
				ui.Column(c.Key("settings-appearance-right")).Grow(1).Basis(0).MinWidth(0).Children(renderRightCol)
			})
		} else {
			ui.Column(c.Key("settings-appearance-stack")).FillWidth().MinWidth(0).Children(func() {
				renderLeftCol()
				renderRightCol()
			})
		}

		if m.PluginHost != nil {
			m.PluginHost.RenderSettingsSections(c, "appearance", m.selectSettingsTab)
		}
	})
}

func (m *Manager) appearanceTypography(c *ui.Context, _ float32, st model.AppState) {
	pal := theme.Ocean()
	edFont, cdFont, lh := theme.Typography()
	if strings.TrimSpace(st.EditorFont) != "" {
		edFont = st.EditorFont
	}
	if strings.TrimSpace(st.CodeFont) != "" {
		cdFont = st.CodeFont
	}
	if st.LineHeight != "" {
		lh = st.LineHeight
	}
	curEpoch := theme.FontEpoch()
	if m.fontFamilies == nil || m.fontFamiliesEpoch != curEpoch {
		m.fontFamilies = filterEditorFontFamilies(ui.FontFamilies(), edFont, cdFont)
		m.fontFamiliesEpoch = curEpoch
		m.codeFontFallback = resolvedCodeFontName(m.fontFamilies)
	}
	edDisplay := strings.TrimSpace(edFont)
	if edDisplay == "" {
		edDisplay = theme.Tr("默认", "Default")
	}
	cdDisplay := strings.TrimSpace(cdFont)
	if cdDisplay == "" {
		cdDisplay = m.codeFontFallback
	}

	bui.SettingsEditorialRow(
		c,
		func() {
			ui.Text(c, "Aa").Font(theme.EditorialSerifFont()).
				FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
				FontWeight(theme.WeightTitle).TextColor(pal.TextSecondary).SingleLine()
		},
		theme.Tr("字体", "Font"),
		true,
		func() { m.fontPickerTrigger(c, "settings-body-font-trigger", "body", edDisplay) },
	)
	bui.SettingsEditorialRow(
		c,
		func() { icons.Draw(c, icons.Code, theme.IconAction, pal.DuoIconColors(pal.TextSecondary)) },
		theme.Tr("等宽字体", "Monospace font"),
		true,
		func() { m.fontPickerTrigger(c, "settings-code-font-trigger", "code", cdDisplay) },
	)

	modes := []model.LineHeightMode{model.LineHeightTight, model.LineHeightNormal, model.LineHeightLoose}
	lhIdx := slices.Index(modes, lh)
	if lhIdx < 0 {
		lhIdx = 1
	}
	bui.SettingsEditorialRowStacked(
		c,
		func() { bui.EditorialGlyphBox(c, "lh", theme.IconAction, pal.TextSecondary) },
		theme.Tr("行高", "Line height"),
		true,
		func() {
			if bui.SegmentedControlWithOptions(c, "settings-lh-seg", &lhIdx, []bui.SegmentOption{
				{ID: "settings-lh-tight", Label: theme.Tr("紧凑", "Compact"), Leading: func(c *ui.Context, fg ui.Color) {
					ui.Box(c).Size(theme.IconMicro, theme.IconMicro).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { bui.PaintLineHeightBars(p, r, 0, fg) })
				}},
				{ID: "settings-lh-normal", Label: theme.Tr("标准", "Standard"), Leading: func(c *ui.Context, fg ui.Color) {
					ui.Box(c).Size(theme.IconMicro, theme.IconMicro).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { bui.PaintLineHeightBars(p, r, 1, fg) })
				}},
				{ID: "settings-lh-loose", Label: theme.Tr("宽松", "Relaxed"), Leading: func(c *ui.Context, fg ui.Color) {
					ui.Box(c).Size(theme.IconMicro, theme.IconMicro).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { bui.PaintLineHeightBars(p, r, 2, fg) })
				}},
			}, bui.SegmentedControlOptions{AccessibilityLabel: theme.Tr("行高", "Line height"), FillWidth: true}) {
				picked := modes[lhIdx]
				theme.SetTypography(edFont, cdFont, picked)
				m.mutateState(func(s *model.AppState) { s.LineHeight = picked })
			}
		},
	)

	fullWidth := st.FullWidth
	fullWidthLabel := theme.Tr("全宽正文", "Full width")
	showTitle := st.ShowNoteTitleOn()
	showTitleLabel := theme.Tr("显示标题", "Show title")
	ui.Row(c.Key("settings-typo-toggles")).FillWidth().MinWidth(0).MinHeight(theme.SettingsRowHeight).
		Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space12).PaddingY(theme.Space6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			bui.ControlText(c, fullWidthLabel, theme.FontBody, theme.LineBody, theme.WeightRegular).TextColor(pal.Text).SingleLine()
			if bui.Switch(c, "settings-full-width", fullWidthLabel, &fullWidth) {
				on := fullWidth
				theme.SetFullWidth(on)
				m.mutateState(func(s *model.AppState) { s.FullWidth = on })
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			ui.Row(c).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(theme.Space4).Children(func() {
				bui.ControlText(c, showTitleLabel, theme.FontBody, theme.LineBody, theme.WeightRegular).
					TextColor(pal.Text).SingleLine()
				help := ui.Box(c.Key("settings-show-note-title-help")).Center().Shrink(0).
					Size(theme.IconInline+theme.Space4, theme.IconInline+theme.Space4).
					Radius(theme.RadiusPill).Role(ui.RoleImage).Label(theme.Tr("说明", "Help")).
					Cursor(ui.CursorHelp)
				bui.Probe(help, "settings-show-note-title-help")
				fg := pal.TextSecondary
				if help.Hovered() {
					fg = pal.Text
				}
				help.Children(func() {
					icons.Draw(c, icons.HelpCircle, theme.IconInline, pal.DuoIconColors(fg))
				})
				bui.TooltipCard(c, help, bui.TooltipCardSpec{
					Title:     theme.Tr("顶部笔记标题", "Note title at top"),
					Body:      theme.Tr("在 Markdown 笔记顶部显示文件名（不含 .md），直接修改并回车或失焦即可重命名。", "Shows the editable filename (without .md) at the top of Markdown notes. Press Enter or click away to rename."),
					Note:      theme.Tr("不影响正文中的一级标题（#）。关闭后仍可在侧栏重命名。", "Does not affect H1 headings (#) in the body. When hidden, rename notes from the sidebar."),
					Placement: bui.TooltipAbove,
					MaxWidth:  360,
				})
			})
			if bui.Switch(c, "settings-show-note-title", showTitleLabel, &showTitle) {
				on := showTitle
				m.mutateState(func(s *model.AppState) { s.ShowNoteTitle = &on })
			}
		})
	})
}

// Keep the platform rows in the same order, including an explanation on
// platforms whose window backend cannot draw a transparent material.
func (m *Manager) appearanceEffects(c *ui.Context, _ float32, st model.AppState) {
	pal := theme.Ocean()
	density := st.BrandDeco.EffectiveDensity()
	const (
		off = iota
		minimal
		calm
	)
	motion := calm
	if st.BrandDeco.Mode == model.BrandDecoOff {
		motion = off
	} else if density == model.BrandDecoDensityMinimal {
		motion = minimal
	}
	bui.SettingsEditorialRowStacked(
		c,
		func() { bui.EditorialGlyphBox(c, "wind", theme.IconAction, pal.TextSecondary) },
		theme.Tr("侧栏动画", "Sidebar motion"),
		true,
		func() {
			if bui.SegmentedControlWithOptions(c, "settings-brand-deco", &motion, []bui.SegmentOption{
				{ID: "settings-brand-deco-off", Label: theme.Tr("关闭", "Off"), Leading: func(c *ui.Context, fg ui.Color) { bui.EditorialGlyphBox(c, "pause", theme.IconMicro, fg) }},
				{ID: "settings-brand-deco-minimal", Label: theme.Tr("简约", "Minimal"), Leading: func(c *ui.Context, fg ui.Color) { bui.EditorialGlyphBox(c, "dot", theme.IconMicro, fg) }},
				{ID: "settings-brand-deco-calm", Label: theme.Tr("舒缓", "Calm"), Leading: func(c *ui.Context, fg ui.Color) { icons.Draw(c, icons.Sparkles, theme.IconMicro, pal.DuoIconColors(fg)) }},
			}, bui.SegmentedControlOptions{AccessibilityLabel: theme.Tr("侧栏动画", "Sidebar motion"), FillWidth: true}) {
				m.mutateState(func(s *model.AppState) {
					if motion == off {
						s.BrandDeco.Mode = model.BrandDecoOff
						return
					}
					if s.BrandDeco.Mode == model.BrandDecoOff {
						s.BrandDeco.Mode = model.BrandDecoByTime
					}
					s.BrandDeco.Motion = model.BrandDecoMotionRich
					s.BrandDeco.Density = model.BrandDecoDensityCalm
					if motion == minimal {
						s.BrandDeco.Density = model.BrandDecoDensityMinimal
					}
				})
			}
		},
	)

	label := theme.Tr("窗口透明", "Translucency")
	bui.SettingsEditorialRow(
		c,
		func() { bui.EditorialGlyphBox(c, "glass", theme.IconAction, pal.TextSecondary) },
		label,
		false,
		func() {
			if !theme.WindowGlassSupported() {
				ui.Text(c, theme.Tr("暂不支持", "Unavailable")).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
				return
			}
			on := st.WindowGlassOn()
			if theme.WindowGlassNeedsRestart(on) {
				ui.Text(c, theme.Tr("重启生效", "Restart to apply")).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
			}
			if bui.Switch(c, "settings-window-glass", label, &on) {
				m.mutateState(func(s *model.AppState) { s.WindowGlass = &on })
			}
		},
	)
}

var accentTileColors = [...]model.AccentColor{model.AccentBlue, model.AccentGreen, model.AccentClay}

func (m *Manager) appearanceAccent(c *ui.Context, _ float32, st model.AppState) {
	if theme.SkinControlsColors() && !theme.SkinUsesAppAccent() {
		if m.appearanceMenu.id == "settings-accent" {
			m.appearanceMenu.Open = false
		}
		return
	}
	pal := theme.Ocean()
	colors := accentTileColors[:]
	active := max(0, slices.Index(colors, st.AccentColor))
	dark := pal.Dark
	options := []bui.SegmentOption{
		{ID: "settings-accent-blue", Label: theme.Tr("海洋蓝", "Ocean")},
		{ID: "settings-accent-green", Label: theme.Tr("青野绿", "Meadow")},
		{ID: "settings-accent-clay", Label: theme.Tr("陶土橙", "Clay")},
	}
	for i, color := range colors {
		swatch := theme.AccentSwatch(color, dark)
		options[i].DotColor = &swatch
	}
	ui.Column(c.Key("settings-accent-wrap")).FillWidth().MinWidth(0).Gap(theme.Space8).Children(func() {
		bui.SettingsEditorialSectionRule(
			c,
			func() { bui.EditorialGlyphBox(c, "palette", theme.IconMicro, pal.TextSecondary) },
			theme.Tr("强调色", "Accent"),
			nil,
		)
		if accentTiles(c, "settings-accent", theme.Tr("强调色", "Accent"), &active, options) {
			m.mutateState(func(s *model.AppState) { s.AccentColor = colors[active] })
		}
	})
}

const accentTileWidth float32 = 100

func accentTiles(c *ui.Context, id, label string, active *int, options []bui.SegmentOption) bool {
	prev := *active
	pal := theme.Ocean()
	ed := pal.Editorial()
	seg := ui.SegmentedBase(c.Key(id), active, len(options))
	track := seg.Track.FillWidth().Gap(theme.Space8).AlignItems(ui.Center).Label(label)
	bui.Probe(track, id)
	track.Children(func() {
		for i, opt := range options {
			item := seg.Segment(i).Grow(1).Basis(0).MinWidth(0).Height(bui.EditorialPigmentH).Center().
				Radius(theme.RadiusSM).Gap(theme.Space6).Label(opt.Label).Cursor(ui.CursorPointer)
			bui.Probe(item, opt.ID)
			selected, hovered := i == *active, item.Hovered()
			bui.TactileCard(item, hovered, item.Pressed(), selected, false)
			bg, bd, fg, weight := ed.PigmentBG, ed.PigmentBorder, pal.TextSecondary, theme.WeightRegular
			if selected {
				bg, bd, fg, weight = ed.PigmentActiveBG, pal.Accent, pal.Text, theme.WeightTitle
			} else if hovered {
				bg, fg = pal.Hover, pal.Text
			}
			item.Background(bg).Border(1, bd)
			item.Children(func() {
				if opt.DotColor != nil {
					ui.Box(c.Key("pig-dot")).Size(bui.EditorialSwatchSize, bui.EditorialSwatchSize).
						Radius(theme.RadiusPill).Background(*opt.DotColor).Shrink(0)
				}
				bui.FadeControlText(c, opt.Label, theme.FontSmall, theme.LineSmall, weight).TextColor(fg).MinWidth(0).Shrink(1)
			})
		}
	})
	return prev != *active
}

func (m *Manager) appearanceChoices() ([]theme.SkinChoice, [2]string) {
	if m.PluginHost != nil {
		if choices, keys := m.PluginHost.ThemeChoices(); len(choices) > 0 {
			return choices, keys
		}
	}
	return []theme.SkinChoice{{Label: theme.DefaultThemeLabel()}}, [2]string{}
}

// Only the open choice needs a menu. Both layouts read the same selection
// from AppState and use the same option IDs.
type appearanceMenu struct {
	id string
	bui.DropdownSelectState
}

func (m *Manager) appearanceThemes(c *ui.Context, width float32, deco model.BrandDeco) {
	pal := theme.Ocean()
	host := m.PluginHost
	if host == nil {
		return
	}
	choices, keys := m.appearanceChoices()
	split := host.ThemesSplit()
	apply := func(id string, err error) {
		m.themeErrorTarget = ""
		if err != nil {
			m.themeErrorTarget = id
		}
		m.requestRedraw()
	}
	showError := func() {
		ui.Text(c, theme.Tr("主题应用失败，请重试", "Theme failed. Retry.")).FontSize(theme.FontSmall).TextColor(pal.Danger)
	}
	label := theme.Tr("分设深浅主题", "Separate light and dark")
	bui.SettingsEditorialSectionRule(
		c,
		func() { bui.EditorialGlyphBox(c, "layout", theme.IconMicro, pal.TextSecondary) },
		theme.Tr("主题", "Theme"),
		func() {
			ui.Row(c).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
				bui.ControlText(c, label, theme.FontSmall, theme.LineSmall, 0).MinWidth(0).Shrink(1).TextColor(pal.TextSecondary)
				next := split
				if bui.Switch(c, "settings-theme-split", label, &next) {
					if next {
						apply("split", host.SplitThemes())
					} else {
						key := keys[0]
						if pal.Dark {
							key = keys[1]
						}
						apply("split", host.SelectSharedTheme(key))
					}
				}
			})
		},
	)
	if m.themeErrorTarget == "split" {
		showError()
	}
	// Use one column count for every row so a partial last row stays aligned.
	const minCellWidth = 200
	available := width
	if width <= 0 {
		available = theme.SettingsContentMaxWidth
	}
	cols := max(1, min(len(choices), int((available+theme.Space12)/(minCellWidth+theme.Space12))))
	cellWidth := (available+theme.Space12)/float32(cols) - theme.Space12
	for side, key := range keys {
		if side == 1 && !split {
			break
		}
		dark := side == 1 || (!split && pal.Dark)
		prefix := "settings-theme-light-"
		if split && side == 0 {
			bui.SettingsRow(c, theme.Tr("浅色主题", "Light theme"), func() {})
		}
		if side == 1 {
			prefix = "settings-theme-dark-"
			bui.SettingsRow(c, theme.Tr("深色主题", "Dark theme"), func() {})
		}
		grid := ui.Column(c.Key(prefix+"grid")).FillWidth().Gap(theme.Space12).Padding(0, 0, theme.Space8, 0)
		grid.Children(func() {
			for start := 0; start < len(choices); start += cols {
				rowFailed := false
				ui.Row(c).FillWidth().Gap(theme.Space12).Children(func() {
					for col := 0; col < cols; col++ {
						i := start + col
						if i >= len(choices) {
							ui.Box(c).Grow(1).Basis(0).MinWidth(0)
							continue
						}
						choice := choices[i]
						active := key == choice.ID
						label := choice.Label
						if _, short, ok := strings.Cut(label, theme.Tr("：", ": ")); ok {
							label = short
						}
						id := prefix + choice.ID
						if choice.ID == "" {
							id = prefix + "default"
						}
						btn := ui.ButtonBase(c.Key(id)).Grow(1).Basis(0).MinWidth(0).
							Radius(theme.RadiusLG).Cursor(ui.CursorPointer).Label(choice.Label).AccessSelected(active)
						bui.Probe(btn, id)
						hovered := btn.Hovered()
						bui.TactileCard(btn, hovered, btn.Pressed(), active, false)
						uninstallHovered := false
						// Resolve colors at paint time so offscreen tiles skip the work
						// and draw closures do not retain an entire palette per tile.
						btn.Children(func() {
							fgPost, subPost, subtitle, isPostcard := editorialPostcardText(choice, dark)
							if isPostcard {
								ui.Box(c).FillWidth().Height(bui.EditorialPostcardHeight).Draw(func(p *ui.Painter, r ui.Rect) {
									r = appearanceTileFrame(p, r, pal.Accent, active, theme.Space2, theme.RadiusLG)
									paintThemeTile(p, r, choice, dark, deco)
									edge := pal.Editorial().RuleLine
									if hovered && !active {
										edge = pal.TextSecondary
									}
									p.Stroke(r, edge, theme.RadiusLG, 1)
								}).Children(func() {
									ui.Column(c).Fill().Justify(ui.End).Padding(theme.Space10).Gap(theme.Space2).Children(func() {
										bui.FadeText(c, label).Font(theme.EditorialSerifFont()).
											FontSize(theme.FontBody).FixedLineHeight(theme.LineSmall).
											FontWeight(theme.WeightTitle).TextColor(fgPost).MinWidth(0)
										bui.FadeControlText(c, subtitle, theme.FontMeta, theme.LineMeta, theme.WeightRegular).
											TextColor(subPost).MinWidth(0)
									})
								})
							} else {
								ui.Column(c).FillWidth().MinWidth(0).Gap(theme.Space4).Children(func() {
									// The picture is the control: its edge shows hover and selection.
									ui.Box(c).FillWidth().Height(themeTileHeight).Draw(func(p *ui.Painter, r ui.Rect) {
										r = appearanceTileFrame(p, r, pal.Accent, active, theme.Space2, theme.RadiusLG)
										paintThemeTile(p, r, choice, dark, deco)
										edge := pal.Hairline
										if hovered && !active {
											edge = pal.TextSecondary
										}
										p.Stroke(r, edge, theme.RadiusLG, 1)
									})
									ui.Row(c).FillWidth().MinWidth(0).Center().Children(func() {
										fg, weight := pal.TextSecondary, theme.WeightRegular
										if active {
											fg, weight = pal.Accent, theme.WeightTitle
										}
										bui.FadeControlText(c, label, theme.FontSmall, theme.LineSmall, weight).MaxWidth(max(1, cellWidth-theme.Space24)).TextColor(fg)
									})
								})
							}
							if hovered && choice.ID != "" {
								uninstallHovered = host.RenderThemeUninstall(c, id, choice.ID)
							}
						})
						// Only abbreviated plugin presets have more context to show.
						if !uninstallHovered && label != choice.Label {
							bui.Tooltip(c, btn, choice.Label)
						}
						if !uninstallHovered && btn.Clicked() && !active {
							if split {
								apply(id, host.SelectTheme(dark, choice.ID))
							} else {
								apply(id, host.SelectSharedTheme(choice.ID))
							}
						}
						rowFailed = rowFailed || m.themeErrorTarget == id
					}
				})
				if rowFailed {
					showError()
				}
			}
		})
	}
}
