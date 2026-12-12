package modals

import (
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

func appearanceModePicker(c *ui.Context, current model.ThemeMode, decor, glass bool, width float32) (model.ThemeMode, bool) {
	pal := theme.Ocean()
	light, dark := theme.OceanForMode(false), theme.OceanForMode(true)
	picked := current
	gap, height := theme.Space16, float32(108)
	if width > 0 && width < 640 {
		gap, height = theme.Space8, 80
	}
	row := ui.Row(c.Key("settings-theme-seg")).FillWidth().Gap(gap)
	bui.Probe(row, "settings-theme-seg")
	row.Children(func() {
		for _, option := range []struct {
			mode     model.ThemeMode
			id, name string
		}{
			{model.ThemeSystem, "settings-theme-system", theme.Tr("跟随系统", "System")},
			{model.ThemeLight, "settings-theme-light", theme.Tr("浅色", "Light")},
			{model.ThemeDark, "settings-theme-dark", theme.Tr("深色", "Dark")},
		} {
			active := option.mode == current
			btn := ui.ButtonBase(c.Key(option.id)).Basis(0).Grow(1).MinWidth(0).Cursor(ui.CursorPointer).Label(option.name)
			bui.Probe(btn, option.id)
			ring, fg := ui.Transparent, pal.TextSecondary
			if active {
				ring, fg = pal.Accent, pal.Text
			} else if btn.Hovered() || btn.Pressed() {
				ring, fg = pal.Accent.Alpha(.45), pal.Text
			}
			btn.Children(func() {
				ui.Column(c).FillWidth().Gap(theme.Space6).Children(func() {
					ui.Box(c).FillWidth().Height(height).Radius(theme.RadiusXL).Border(theme.Space2, ring).Padding(theme.Space4).Children(func() {
						ui.Box(c).Fill().DrawOver(func(p *ui.Painter, r ui.Rect) {
							p.Clip(r, theme.RadiusLG, func() {
								draw := func(colors theme.Palette) {
									drawModePreview(p, r, colors, decor, glass)
								}
								switch option.mode {
								case model.ThemeLight:
									draw(light)
								case model.ThemeDark:
									draw(dark)
								default:
									half := r
									half.W /= 2
									p.Clip(half, 0, func() { draw(light) })
									half.X += half.W
									p.Clip(half, 0, func() { draw(dark) })
								}
							})
						})
					})
					ui.Row(c).FillWidth().Height(theme.Space24).Center().Gap(theme.Space6).Children(func() {
						if active {
							ui.Box(c).Size(theme.IconRow, theme.IconRow).Radius(theme.RadiusPill).Background(pal.Accent).Center().Children(func() {
								icons.Draw(c, icons.Check, theme.IconMicro, pal.MinimalIconColors(pal.AccentText))
							})
						}
						ui.Text(c, option.name).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(fg).SingleLine()
					})
				})
			})
			if btn.Clicked() {
				picked = option.mode
			}
		}
	})
	return picked, picked != current
}

// Draw both halves of System in the same coordinate space so the page lines meet at the seam.
func drawModePreview(p *ui.Painter, r ui.Rect, pal theme.Palette, decor, glass bool) {
	sx, sy := r.W/244, r.H/102
	scale := min(sx, sy)
	x := func(v float32) float32 { return r.X + v*sx }
	y := func(v float32) float32 { return r.Y + v*sy }
	box := func(left, top, w, h, rad float32, color ui.Color) {
		p.Fill(ui.Rect{X: x(left), Y: y(top), W: w * sx, H: h * sy}, color, rad*scale)
	}
	disc := func(cx, cy, radius float32, color ui.Color) {
		a := radius * scale
		p.Fill(ui.Rect{X: x(cx) - a, Y: y(cy) - a, W: 2 * a, H: 2 * a}, color, a)
	}
	coast, sky := theme.OceanLight.Accent, theme.OceanLight.SelectionBG.Mix(theme.OceanLight.Paper, .22)
	sun := theme.OceanDark.Warning.Mix(theme.OceanLight.Paper, .32)
	if pal.Dark {
		coast, sky = theme.OceanDark.Accent, theme.OceanDark.IconLitFill.Mix(theme.OceanDark.Paper, .38)
		sun = sun.Mix(theme.OceanLight.Paper, .54)
	}
	p.Fill(r, sky, 0)
	disc(215, 22, 11, sun)
	if pal.Dark {
		disc(220, 18, 10, sky)
		disc(25, 27, 1, sun)
		disc(157, 13, 1, sun)
		disc(234, 16, 1, sun)
	}
	for i, top := range []float32{46, 57, 71} {
		var hill ui.Path
		hill.MoveTo(x(0), y(top)).QuadTo(x(30), y(top-18), x(72), y(top)).LineTo(x(160), y(top)).QuadTo(x(210), y(top+12), x(244), y(top-11)).LineTo(x(244), y(102)).LineTo(x(0), y(102)).Close()
		p.FillPath(&hill, sky.Mix(coast, []float32{.19, .34, .52}[i]))
	}
	box(212, 61, 16, 1.5, 1, sky)
	box(219, 66, 17, 1.5, 1, sky)
	box(11, 78, 18, 1.5, 1, sky)
	side := pal.Sidebar
	if glass {
		side = side.Alpha(.84)
	}
	box(37, 22, 170, 94, 8, theme.OceanDark.Paper.Alpha(.10))
	box(39, 21, 166, 94, 7, side)
	box(86, 24, 116, 91, 5, pal.Paper)
	for _, cx := range []float32{48, 55, 62} {
		disc(cx, 30, 2, pal.IconDetail)
	}
	box(44, 41, 37, 9, 3, pal.Accent.Alpha(.22))
	box(48, 44, 25, 3, 1.5, pal.Accent)
	for i, w := range []float32{19, 25, 16} {
		box(48, 56+float32(i)*11, w, 3, 1.5, pal.IconDetail.Alpha(.7))
	}
	if decor {
		box(39, 95, 47, 8, 2, coast.Alpha(.28))
		disc(75, 90, 3.5, sun)
	}
	box(99, 40, 42, 6, 2, pal.TextSecondary)
	for i, w := range []float32{85, 73, 82, 46} {
		box(99, 55+float32(i)*9, w, 4, 2, pal.TextSecondary.Alpha(.26))
	}
	box(99, 73, 25, 4, 2, pal.Accent)
}

func (m *Manager) appearanceColors(c *ui.Context, st model.AppState, width float32) {
	pal := theme.Ocean()
	label := theme.Tr("界面配色", "Palette")
	if theme.SkinControlsColors() {
		bui.SettingsRow(c, label, func() {
			ui.Text(c, theme.Tr("由主题插件管理", "Managed by a theme plugin")).FontSize(theme.FontBody).TextColor(pal.TextSecondary).SingleLine()
		})
		return
	}
	palette := func() {
		style := 0
		if st.InterfaceTheme == model.InterfaceOcean {
			style = 1
		}
		gray, blue := theme.OceanLight.IconShade, theme.OceanLight.IconLitShade
		if bui.SettingsSegmented(c, "settings-style", &style, []bui.SegmentOption{
			{ID: "settings-style-classic", Label: theme.Tr("云雾灰", "Mist Gray"), DotColor: &gray},
			{ID: "settings-style-ocean", Label: theme.Tr("海盐蓝", "Sea Salt Blue"), DotColor: &blue},
		}) {
			picked := [...]model.InterfaceTheme{model.InterfaceClassic, model.InterfaceOcean}[style]
			m.mutateState(func(s *model.AppState) { s.InterfaceTheme = picked })
		}
	}
	accent := func() {
		options := []struct {
			color     model.AccentColor
			id, label string
		}{
			{model.AccentBlue, "settings-accent-blue", theme.Tr("海洋蓝", "Ocean")},
			{model.AccentGreen, "settings-accent-green", theme.Tr("青野绿", "Meadow")},
			{model.AccentClay, "settings-accent-clay", theme.Tr("陶土橙", "Clay")},
		}
		for _, opt := range options {
			if opt.color == st.AccentColor {
				ui.Text(c, opt.label).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
			}
		}
		ui.Row(c.Key("settings-accent")).AlignItems(ui.Center).Children(func() {
			for _, opt := range options {
				color := theme.AccentSwatch(opt.color, pal.Dark)
				btn := ui.ButtonBase(c.Key(opt.id)).Size(theme.HeightControl+theme.Space8, theme.HeightControl+theme.Space8).Center().Cursor(ui.CursorPointer).Label(opt.label)
				ring := ui.Transparent
				if st.AccentColor == opt.color {
					ring = color
				} else if btn.Hovered() || btn.Pressed() {
					ring = color.Alpha(.42)
				}
				bui.Probe(btn, opt.id)
				btn.Children(func() {
					ui.Box(c).Size(theme.HeightControl, theme.HeightControl).Radius(theme.RadiusPill).Border(theme.Space2, ring).Center().Children(func() {
						ui.Box(c).Size(theme.Space20, theme.Space20).Radius(theme.RadiusPill).Background(color)
					})
				})
				bui.Tooltip(c, btn, opt.label)
				if btn.Clicked() && st.AccentColor != opt.color {
					m.mutateState(func(s *model.AppState) { s.AccentColor = opt.color })
				}
			}
		})
	}
	appearanceRow(c, width >= 620, []appearanceField{{label, palette}, {theme.Tr("强调色", "Accent color"), accent}})
}

type appearanceField struct {
	label   string
	control func()
}

func appearanceRow(c *ui.Context, inline bool, fields []appearanceField) {
	if !inline {
		for _, f := range fields {
			bui.SettingsRow(c, f.label, f.control)
		}
		return
	}
	pal := theme.Ocean()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space16).Padding(0, theme.Space4).Children(func() {
		for i, f := range fields {
			if i > 0 {
				ui.Box(c).Width(1).Height(theme.Space24).Background(pal.Hairline)
			}
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).MinHeight(theme.HeightControl + theme.Space12).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
				ui.Text(c, f.label).FontSize(theme.FontBody).TextColor(pal.Text).SingleLine().MinWidth(0).Grow(1).Ellipsis("…")
				f.control()
			})
		}
	})
}
