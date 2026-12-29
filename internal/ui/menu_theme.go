package ui

import (
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

const vellumMenuSpacing = 152.0 / 45

// menuUITheme is the ui.Theme the framework draws its own popup menus with,
// set to the look of MenuSurface and MenuRow in both appearances and sized by
// scale, as the menus of the shared components are by MenuPx.
func menuUITheme(c *ui.Context, scale float32) ui.Theme {
	pal := theme.Ocean()
	t := pal.ToUITheme("")
	t.ScrollbarStyle = StandardScrollbarStyle(pal)
	if scale <= 0 {
		scale = 1
	}

	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		t.Background = g.MenuBG
		t.Border = g.MenuBorder
		if c != nil && theme.GlassUsesOpaqueSurface(c.Preferences()) {
			t.Background = pal.Menu
			t.Border = pal.GlassOutlineOn(pal.Menu)
		}
		t.SurfaceHover = g.MenuHoverBG
		t.Accent = g.MenuHoverBG
		t.TextMuted = pal.TextSecondary
		t.Radius = theme.RadiusListG
	} else {
		t.Background = pal.Menu
		t.Border = pal.MenuBorder
		t.SurfaceHover = pal.MenuHover
		t.Accent = pal.MenuHover
		t.TextMuted = pal.MenuMuted
		t.Radius = theme.RadiusLG
	}
	// The highlight is the accent here, so an inactive window keeps it.
	t.InactiveAccent = t.Accent
	t.DisableAutoDimming = true
	t.AccentText = pal.Text
	t.Danger = pal.MenuDangerFG
	t.Inverse = pal.Text
	t.InverseText = pal.Paper

	t.Spacing = theme.Space4 * scale
	if theme.VellumEnabled() {
		// MyGo sizes the panel to 45 spacing units and adds two to the row radius.
		t.Spacing = vellumMenuSpacing * scale
		t.Radius = theme.RadiusSM
	}
	t.FontSize = theme.FontBody * scale
	t.Radius *= scale
	return t
}

// MenuThemed wraps a widget that opens a menu the framework draws, as the code
// editor's and the Markdown view's context menus, so the menu looks as Block's
// own and follows the scale of the region it is built in (WithMenuScale). The
// wrapper paints nothing. What the widget draws from the theme changes with it:
// give the widget its own colors where it takes them.
func MenuThemed(c *ui.Context) ui.Element {
	mt := menuUITheme(c, MenuScale())
	return ui.Themed(c, &mt).Background(ui.Transparent)
}

// NavigationMark paints the current item's inset without shifting its content.
func NavigationMark(el ui.Element, accent ui.Color, scale float32) {
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		w, h := theme.Space2*scale, theme.IconAction*scale
		p.Fill(ui.Rect{X: r.X + theme.Space2*scale, Y: r.Y + (r.H-h)/2, W: w, H: h}, accent, w/2)
	})
}

// TableMenuItem retains the framework's command, keyboard and accessibility
// handling while giving the highlighted label the sidebar's focus mark.
func TableMenuItem(m *ui.Menu, label string) *ui.MenuItem {
	it := m.Item(label)
	if !theme.VellumEnabled() {
		return it
	}
	scale := MenuScale()
	return it.Content(func(item ui.MenuItemContent) {
		c := item.Context
		row := ui.Row(c).AlignItems(ui.Center).Padding(0, 0, 0, theme.Space8*scale)
		if item.Highlighted && !item.Disabled {
			NavigationMark(row, theme.Ocean().Accent, scale)
		}
		row.Children(func() {
			ui.Text(c, label).FontSize(theme.FontBody * scale).FixedLineHeight((theme.MenuItemHeight - 3*vellumMenuSpacing) * scale).TextColor(item.Text).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		})
	})
}
