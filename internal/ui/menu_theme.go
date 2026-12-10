package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// menuUITheme is the ui.Theme the framework draws its own popup menus with,
// set to the look of MenuSurface and MenuRow in both appearances and sized by
// scale, as the menus of the shared components are by MenuPx.
func menuUITheme(scale float32) ui.Theme {
	c := ui.Current()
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
	t.FontSize = theme.FontBody * scale
	t.Radius *= scale
	return t
}

// MenuThemed wraps a widget that opens a menu the framework draws, as the code
// editor's and the Markdown view's context menus, so the menu looks as Block's
// own and follows the scale of the region it is built in (WithMenuScale). The
// wrapper paints nothing. What the widget draws from the theme changes with it:
// give the widget its own colors where it takes them.
func MenuThemed() ui.Element {
	mt := menuUITheme(MenuScale())
	// TODO(mygo 1.0): ui.Themed takes a signal in 1.0, not a pointer: keep mt in a *ui.Signal and pass it
	return ui.Themed(&mt).Style(s.Background(s.Transparent))
}
