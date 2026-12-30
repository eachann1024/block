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
	m.modePicker, m.lineHeightPicker = picker, picker
	m.themesExpanded, m.themeErrorTarget = false, ""

	m.settingsScroll.ScrollTo(0, 0, ui.Animation{})
}

func (m *Manager) appearanceAccent(c *ui.Context, st model.AppState) {
	pal := theme.Ocean()
	if !theme.SkinControlsColors() || theme.SkinUsesAppAccent() {
		bui.SettingsRow(c, theme.Tr("强调色", "Accent"), func() {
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
	ui.Column(c.Key("type-sample")).FillWidth().MinWidth(0).Padding(theme.Space12, 0, theme.Space12, 0).Gap(theme.Space6).Children(func() {
		if st.ShowNoteTitleOn() {
			ui.Text(c.Key("type-sample-title"), theme.Tr("山间手记", "Mountain notes")).Font(theme.ResolvedEditorFont()).FontSize(theme.FontSettingsTitle).FontWeight(theme.WeightTitle).TextColor(pal.Text)
		}
		ui.Text(c.Key("type-sample-body"), theme.Tr("晨雾未散，阳光洒在山脚的屋顶上。", "The first light touches the rooftops in the misty valley.")).Font(theme.ResolvedEditorFont()).FontSize(theme.FontEditor).FixedLineHeight(theme.FontEditor * lh.Factor()).TextColor(pal.Text)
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

// The same options and selection feed both layouts. A menu avoids clipping
// the translated segmented controls when the settings pane is narrow.
func appearanceChoice(c *ui.Context, width float32, label, id string, picker *bui.DropdownSelectState, active *int, options []bui.SegmentOption) bool {
	changed := false
	bui.SettingsRow(c, label, func() {
		if width >= 360 || width <= 0 {
			picker.Open = false
			changed = bui.SegmentedControlWithOptions(c, id, active, options, bui.SegmentedControlOptions{AccessibilityLabel: label})
			return
		}
		values := make([]bui.SelectOption, len(options))
		for i, o := range options {
			values[i] = bui.SelectOption{ID: o.ID, Value: o.ID, Label: o.Label}
		}
		value := options[*active].ID
		if bui.DropdownSelect(c, id, &value, values, picker, label) {
			for i, o := range options {
				if o.ID == value {
					*active = i
					changed = true
					break
				}
			}
		}
	})
	return changed
}

func (m *Manager) appearanceModePicker(c *ui.Context, width float32, current model.ThemeMode) (model.ThemeMode, bool) {
	modes := [...]model.ThemeMode{model.ThemeSystem, model.ThemeLight, model.ThemeDark}
	active := 0
	for i, v := range modes {
		if current == v {
			active = i
		}
	}
	changed := appearanceChoice(c, width, theme.Tr("配色", "Color mode"), "settings-mode", &m.modePicker, &active, []bui.SegmentOption{
		{ID: "settings-theme-system", Label: theme.Tr("系统", "System")},
		{ID: "settings-theme-light", Label: theme.Tr("浅色", "Light")},
		{ID: "settings-theme-dark", Label: theme.Tr("深色", "Dark")},
	})
	return modes[active], changed
}

func (m *Manager) appearanceThemes(c *ui.Context, width float32, choices []theme.SkinChoice, keys [2]string) theme.Palette {
	pal := theme.Ocean()
	preview := pal
	host := m.PluginHost
	if host == nil {
		return pal
	}
	split := host.ThemesSplit()
	key := keys[0]
	if split && pal.Dark {
		key = keys[1]
	}
	current := theme.DefaultThemeLabel()
	for _, choice := range choices {
		if choice.ID == key {
			current = choice.Label
			break
		}
	}
	title := theme.Tr("主题", "Theme")
	bui.SettingsRow(c, title, func() {
		trigger := bui.DropdownTrigger(c, bui.DropdownTriggerOptions{
			ID: "settings-themes-expand", Label: current, Open: m.themesExpanded, Borderless: true,
		}).MinWidth(0).MaxWidthPercent(100).Shrink(1)
		trigger.Label(title + " " + current)
		bui.Tooltip(c, trigger, current)
		if trigger.Clicked() {
			m.themesExpanded = !m.themesExpanded
			m.themeErrorTarget = ""
			m.requestRedraw()
		}
	})
	if !m.themesExpanded {
		return pal
	}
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
	bui.SettingsRow(c, label, func() {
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
	if m.themeErrorTarget == "split" {
		showError()
	}
	// Use one column count for every row so a partial last row stays aligned.
	available := width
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
		ui.Column(c.Key(prefix+"grid")).FillWidth().Gap(theme.Space8).Padding(0, 0, theme.Space8, 0).Children(func() {
			for start := 0; start < len(choices); start += cols {
				rowFailed := false
				ui.Row(c).FillWidth().Gap(theme.Space8).Children(func() {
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
						btn := ui.ButtonBase(c.Key(id)).Grow(1).Basis(0).MinWidth(0).Height(previewHeight + 34).Radius(theme.RadiusMenuG).Cursor(ui.CursorPointer).Label(choice.Label)
						bui.Probe(btn, id)
						bui.ChoiceRowSurface(btn, active, btn.Hovered(), btn.Pressed(), false)
						sample := theme.PreviewSkin(dark, choice.Skin)
						if btn.Hovered() {
							preview = sample
						}
						btn.Children(func() {
							ui.Column(c).Fill().Center().Gap(theme.Space4).Children(func() {
								ui.Box(c).Size(previewWidth, previewHeight).Draw(func(p *ui.Painter, r ui.Rect) {
									paintThemeWindow(p, r, sample, choice.Skin == nil || choice.Skin.ShellStyle != "solid")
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
						if btn.Clicked() && !active {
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
	return preview
}
