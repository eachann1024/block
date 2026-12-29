package modals

import (
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
	"strings"
)

func (m *Manager) resetAppearanceControls() {
	m.fontPickerOpen = ""
	picker := bui.DropdownSelectState{FitTrigger: true, Borderless: true}
	m.languagePicker, m.motionPicker, m.accentPicker = picker, picker, picker

	m.settingsScroll.ScrollTo(0, 0, ui.Animation{})
}

var settingsNavOpenForBreadcrumb bool

// WithSettingsNavOpen records whether the settings navigation sidebar is
// currently visible while rendering the titlebar leading breadcrumb, so the
// "Settings" crumb only expands a collapsed/hidden sidebar.
func WithSettingsNavOpen(open bool, fn func() bool) bool {
	prev := settingsNavOpenForBreadcrumb
	settingsNavOpenForBreadcrumb = open
	defer func() { settingsNavOpenForBreadcrumb = prev }()
	return fn()
}

func (m *Manager) appearanceBreadcrumb(c *ui.Context, toggleNav func()) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	canExpandNav := !settingsNavOpenForBreadcrumb && toggleNav != nil
	padL, padR := theme.Space6, theme.Space6
	if glassShell {
		padL, padR = theme.Space16, theme.Space16
		if canExpandNav {
			// centerCap already provides Space4 (4px) horizontal inset, matching
			// the concentric (36-28)/2 = 4px margin around a 28px pill button.
			padL = 0
		}
	}
	titleWeight := theme.WeightRegular
	if glassShell {
		titleWeight = theme.WeightControl
	}
	ui.Row(c.Key("appearance-path")).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(theme.Space4).Padding(0, padR, 0, padL).DragWindow().Children(func() {
		crumb := func(id, label string, padX float32, click func()) {
			btnH := theme.HeightCompact
			if glassShell {
				btnH = theme.GlassCapsuleBtnSize
			}
			zero := float32(0)
			btn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
				ID:            id,
				Label:         label,
				Style:         bui.ButtonGhost,
				Height:        btnH,
				PaddingX:      padX,
				Radius:        theme.RadiusPill,
				Shrink:        &zero,
				RegularWeight: true,
				ChromeHover:   true,
			})
			if btn.Clicked() {
				click()
			}
			ui.Text(c.Key(id+"-sep"), "/").FontSize(theme.FontBody).TextColor(pal.Placeholder).SingleLine().Shrink(0)
		}
		if canExpandNav {
			navPadX := theme.Space8
			if glassShell {
				navPadX = theme.Space10
			}
			crumb("settings-appearance-nav", theme.Tr("设置", "Settings"), navPadX, toggleNav)
		} else {
			ui.Text(c.Key("settings-appearance-nav-txt"), theme.Tr("设置", "Settings")).FontSize(theme.FontBody).TextColor(pal.TextSecondary).SingleLine().Shrink(0)
			ui.Text(c.Key("settings-appearance-nav-sep"), "/").FontSize(theme.FontBody).TextColor(pal.Placeholder).SingleLine().Shrink(0)
		}
		bui.FadeText(c.Key("appearance-crumb-title"), settingsTabTitle("appearance")).MinWidth(0).Shrink(1).FontSize(theme.FontBody).FontWeight(titleWeight).TextColor(pal.Text)
	})
}

func (m *Manager) appearanceAccent(c *ui.Context, st model.AppState) {
	pal := theme.Ocean()
	if !theme.SkinControlsColors() || theme.SkinUsesAppAccent() {
		bui.SettingsRow(c, theme.Tr("强调色", "Accent color"), func() {
			value := string(st.AccentColor)
			if bui.DropdownSelect(c, "settings-accent", &value, []bui.SelectOption{
				{ID: "settings-accent-blue", Value: string(model.AccentBlue), Label: theme.Tr("海洋蓝", "Ocean"), Swatch: theme.AccentSwatch(model.AccentBlue, pal.Dark)},
				{ID: "settings-accent-green", Value: string(model.AccentGreen), Label: theme.Tr("青野绿", "Meadow"), Swatch: theme.AccentSwatch(model.AccentGreen, pal.Dark)},
				{ID: "settings-accent-clay", Value: string(model.AccentClay), Label: theme.Tr("陶土橙", "Clay"), Swatch: theme.AccentSwatch(model.AccentClay, pal.Dark)},
			}, &m.accentPicker, "") {
				m.mutateState(func(s *model.AppState) { s.AccentColor = model.AccentColor(value) })
			}
		})
	}
}

func appearanceTypeSample(c *ui.Context, st model.AppState, lh model.LineHeightMode, pal theme.Palette) {
	sampleBG := pal.Paper
	if theme.VellumEnabled() && pal.Paper == theme.Ocean().Paper {
		sampleBG = pal.VellumGroupBG()
	}
	ui.Column(c.Key("type-sample")).FillWidth().MinWidth(0).Background(sampleBG).Radius(theme.RadiusMenuG).Padding(theme.Space8, 0, theme.Space12, 0).Gap(theme.Space6).Children(func() {
		if st.ShowNoteTitleOn() {
			ui.Text(c.Key("type-sample-title"), theme.Tr("山间手记", "Mountain notes")).Font(theme.ResolvedEditorFont()).FontSize(theme.FontSettingsTitle).FontWeight(theme.WeightTitle).TextColor(pal.Text)
		}
		ui.Text(c.Key("type-sample-body"), theme.Tr("晨雾还没散，第一缕阳光已落在山脚下的屋顶上。", "The first light touches the rooftops in the misty valley.")).Font(theme.ResolvedEditorFont()).FontSize(theme.FontEditor).FixedLineHeight(theme.FontEditor * lh.Factor()).TextColor(pal.Text)
		ui.Text(c.Key("type-sample-code"), theme.Tr("06:12  日出    18:36  日落", "06:12  Sunrise    18:36  Sunset")).Font(theme.ResolvedCodeFont()).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
	})
}

func (m *Manager) appearanceChoices() ([]theme.SkinChoice, [2]string) {
	if m.PluginHost != nil {
		if choices, keys := m.PluginHost.ThemeChoices(); len(choices) > 0 {
			return choices, keys
		}
	}
	return []theme.SkinChoice{{Label: theme.DefaultThemeLabel()}}, [2]string{}
}

func appearanceModePicker(c *ui.Context, current model.ThemeMode) (model.ThemeMode, bool) {
	modes := [...]model.ThemeMode{model.ThemeSystem, model.ThemeLight, model.ThemeDark}
	active := 0
	for i, v := range modes {
		if current == v {
			active = i
		}
	}
	changed := false
	bui.SettingsRow(c, theme.Tr("配色模式", "Color mode"), func() {
		changed = bui.SegmentedControl(c, "settings-mode", &active, []bui.SegmentOption{
			{ID: "settings-theme-system", Label: theme.Tr("系统", "System")},
			{ID: "settings-theme-light", Label: theme.Tr("浅色", "Light")},
			{ID: "settings-theme-dark", Label: theme.Tr("深色", "Dark")},
		})
	})
	return modes[active], changed
}

func (m *Manager) appearanceThemes(c *ui.Context, width float32, choices []theme.SkinChoice, keys [2]string) theme.Palette {
	pal := theme.Ocean()
	preview := pal
	host := m.PluginHost
	split := host != nil && host.ThemesSplit()
	title := theme.Tr("主题", "Theme")
	if split {
		title = theme.Tr("浅色主题", "Light theme")
	}
	bui.SettingsRow(c, title, func() {
		if host == nil {
			return
		}
		label := theme.Tr("独立设置", "Separate themes")
		bui.FadeText(c, label).MinWidth(0).Shrink(1).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
		next := split
		if bui.Switch(c, "settings-theme-split", label, &next) {
			if next {
				m.themePickError = host.SplitThemes() != nil
			} else {
				key := keys[0]
				if pal.Dark {
					key = keys[1]
				}
				m.themePickError = host.SelectSharedTheme(key) != nil
			}
			m.requestRedraw()
		}
	})
	// Use one column count for every row so a partial last row stays aligned.
	vellum := theme.VellumEnabled()
	available := width
	if vellum {
		available -= 2 * theme.Space12
	}
	if theme.GlassShellEnabled() {
		available -= 2 * theme.GlassGroupPadX
	}
	if width <= 0 {
		available = 6*(86+theme.Space8) - theme.Space8
	}
	cols := max(1, min(len(choices), int((available+theme.Space8)/(86+theme.Space8))))
	cellWidth := (available+theme.Space8)/float32(cols) - theme.Space8
	previewWidth := min(float32(112), max(1, cellWidth-14))
	previewHeight := min(float32(64), previewWidth*44/72)
	gap := theme.Space8
	if vellum {
		gap = theme.Space12
		cols = max(1, min(len(choices), int((available+gap)/(96+gap))))
		cellWidth = max(1, min(96, (available+gap)/float32(cols)-gap))
		previewWidth, previewHeight = cellWidth, cellWidth*54/96
	}
	for side, key := range keys {
		if side == 1 && !split {
			break
		}
		dark := side == 1 || (!split && pal.Dark)
		prefix := "settings-theme-light-"
		if side == 1 {
			prefix = "settings-theme-dark-"
			bui.SettingsRow(c, theme.Tr("深色主题", "Dark theme"), func() {})
		}
		ui.Column(c.Key(prefix+"grid")).FillWidth().Gap(theme.Space8).Padding(0, 0, theme.Space8, 0).Children(func() {
			for start := 0; start < len(choices); start += cols {
				ui.Row(c).FillWidth().Gap(gap).Children(func() {
					for col := 0; col < cols; col++ {
						i := start + col
						if i >= len(choices) {
							if vellum {
								break
							}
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
						btn := ui.ButtonBase(c.Key(id)).Grow(1).Basis(0).MinWidth(0).Height(previewHeight + 34).Radius(theme.RadiusMenuG).Cursor(ui.CursorPointer).Label(choice.Label)
						bui.Probe(btn, id)
						if vellum {
							btn.Grow(0).Basis(cellWidth).Height(previewHeight + theme.Space24).Radius(theme.RadiusSM)
						} else {
							bui.ChoiceRowSurface(btn, active, btn.Hovered(), btn.Pressed(), false)
						}
						sample := theme.PreviewSkin(dark, choice.Skin)
						if btn.Hovered() {
							preview = sample
						}
						btn.Children(func() {
							ui.Column(c).Fill().Center().Gap(theme.Space4).Children(func() {
								hover := btn.Hovered() || btn.Pressed()
								ui.Box(c).Size(previewWidth, previewHeight).Draw(func(p *ui.Painter, r ui.Rect) {
									paintThemeWindow(p, r, sample, choice.Skin == nil || choice.Skin.ShellStyle != "solid")
									if vellum && (active || hover) {
										outline := pal.TextSecondary
										if active {
											outline = pal.Accent
										}
										p.Stroke(r, outline, theme.RadiusMD, 1)
									}
								})
								fg := pal.Text
								if active {
									fg = pal.Accent
									ui.Box(c).Absolute().Top(theme.Space4).Right(theme.Space4).Size(16, 16).Radius(theme.RadiusPill).Background(pal.Accent).Center().Children(func() { icons.DrawStroke(c, icons.Check, 12, pal.AccentText) })
								}
								bui.FadeText(c, label).MaxWidth(max(1, cellWidth-theme.Space8)).FontSize(theme.FontSmall).TextColor(fg)
							})
						})
						bui.Tooltip(c, btn, choice.Label)
						if btn.Clicked() && !active && host != nil {
							if split {
								m.themePickError = host.SelectTheme(dark, choice.ID) != nil
							} else {
								m.themePickError = host.SelectSharedTheme(choice.ID) != nil
							}
							m.requestRedraw()
						}
					}
				})
			}
		})
	}
	if m.themePickError {
		ui.Text(c, theme.Tr("无法应用主题，请重试。", "Could not apply theme. Please try again.")).FontSize(theme.FontSmall).TextColor(pal.Danger)
	}
	return preview
}
