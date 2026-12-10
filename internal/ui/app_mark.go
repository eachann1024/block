package ui

import (
	"strings"
	"sync"
	"unicode/utf8"

	"block/assets"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	catMarkOnce sync.Once
	catMarkImg  [2]ui.ImageSource // [light, dark]
)

func loadCatMark(dark bool) ui.ImageSource {
	catMarkOnce.Do(func() {
		for i, name := range []string{"app-icon/cat-mark.png", "app-icon/cat-mark-dark.png"} {
			if data, err := assets.Read(name); err == nil && len(data) > 0 {
				if img, decErr := ui.DecodeImage(data); decErr == nil {
					catMarkImg[i] = img
				}
			}
		}
	})
	if dark {
		return catMarkImg[1]
	}
	return catMarkImg[0]
}

// AppMarkOptions configures the titlebar brand button.
type AppMarkOptions struct {
	Label       string
	Tooltip     string
	TooltipSpec *TooltipSpec
	Active      bool // brand menu is open
	UpdateDot   bool // an application update is waiting
}

// AppMarkImage draws the background-free cat glyph at size×size.
func AppMarkImage(size float32) {
	if img := loadCatMark(theme.Ocean().Dark); img != nil {
		ui.Image(func() ui.ImageSource { return img }).Style(s.Width(size), s.Height(size), s.NoShrink(true))
	}
}

// AppMarkButtonWidth is the reserved width of the "cooool.top" titlebar brand button
// when computing available titlebar width before its first layout pass.
const AppMarkButtonWidth float32 = 72

// AppMarkButton renders the "cooool.top" titlebar brand button; clicking it opens
// the brand menu (version, updates, website, plugin store, about).
func AppMarkButton(o AppMarkOptions) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	const id = "app-brand-mark"
	a11yLabel := strings.TrimSpace(o.Label)
	if a11yLabel == "" {
		a11yLabel = "cooool.top"
	}
	hoveredSig := ui.NewSignal(false)
	pressedSig := ui.NewSignal(false)
	btn := ui.ButtonBase().Key(id).Style(s.Height(theme.ChromeBoxSize), s.Padding(0, theme.Space4, 0, theme.Space4), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer)).Label(a11yLabel)
	btn.OnHover(func(in bool) { hoveredSig.Set(in) })
	btn.OnPress(func(down bool) { pressedSig.Set(down) })
	if !o.Active {
		if o.TooltipSpec != nil {
			RichTooltip(btn, *o.TooltipSpec)
		} else {
			Tooltip(btn, o.Tooltip)
		}
	}
	glassMode := theme.GlassShellEnabled()
	var g theme.GlassColors
	prefs := c.Preferences()
	if glassMode {
		g = pal.Glass(false)
		width := theme.GlassBorderWidth
		if theme.GlassUsesOpaqueSurface(prefs) {
			width = theme.GlassAccessibleBorderWidth
		}
		btn.Style(s.Radius(theme.RadiusPill), s.BorderWidth(width), s.Dynamic(func() s.Attr {
			hovered, pressed := hoveredSig.Get(), pressedSig.Get()
			bg := glassGhostBackground(g, hovered, pressed, o.Active)
			border := s.Transparent
			if o.Active {
				border = g.ListSelectedBorder
			}
			return glassControlColorAttrs(pal, prefs, bg, border)
		}))
		glassControlFocus(btn, pal, glassGhostBackground(g, false, false, o.Active))
	} else {
		// Reserve the border so opening the menu does not shift the wordmark.
		btn.Style(s.BorderWidth(1), s.Dynamic(func() s.Attr {
			hovered, pressed := hoveredSig.Get(), pressedSig.Get()
			bg, border := s.Transparent, s.Transparent
			switch {
			case o.Active:
				bg = pal.Selected
				border = pal.SelectedBorder
			case pressed || hovered:
				bg = pal.ShellChrome().Hover
			}
			return s.Of(s.Background(bg), s.BorderColor(border))
		}), ui.Animate(&ui.Transition{Animation: FadeColor}))
	}
	TactileButton(btn, false, false, false)
	fgFn := func() s.Color {
		hovered, pressed := hoveredSig.Get(), pressedSig.Get()
		fg := pal.Text.Alpha(0.55)
		if glassMode {
			fg = pal.TextSecondary
		}
		if o.Active || hovered || pressed {
			fg = pal.Text
		}
		return fg
	}
	btn.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text("cooool").Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
				theme.WeightTitle)), s.TextColor(fgFn), s.SingleLine(true))
			ui.Text(".top").Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
				theme.WeightRegular)), s.TextColor(fgFn), s.SingleLine(true))
		})
	})
	if o.UpdateDot {
		dot, size := pal.UpdaterColors().BadgeDot, theme.UpdaterBadgeDotSize
		// DrawOver replaces the smoke probe's, so record its bounds here too.
		btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			RecordBounds(id, r)
			rect := ui.Rect{X: r.X + r.W - size - 2, Y: r.Y + 2, W: size, H: size}
			if glassMode {
				bg := glassGhostBackground(g, hoveredSig.Peek(), pressedSig.Peek(), o.Active)
				ground := g.CapsuleBG.Over(g.ShellBG)
				if theme.GlassUsesOpaqueSurface(pt.Preferences()) {
					ground = pal.Menu
				}
				paintBadgeRing(pt, rect, bg.Over(ground))
			}
			pt.Fill(rect, dot, size/2)
		})
	} else {
		Probe(btn, id)
	}
	return btn
}

func paintBadgeRing(p *ui.Painter, badge ui.Rect, background s.Color) {
	ring := theme.GlassBadgeRingWidth
	outer := ui.Rect{X: badge.X - ring, Y: badge.Y - ring, W: badge.W + 2*ring, H: badge.H + 2*ring}
	p.Fill(outer, background, outer.H/2)
}

// MonogramBadge renders an 18x18 rounded semantic badge showing the first rune of title
// (used for notebook identity in the titlebar breadcrumb and sidebar footer switcher).
func MonogramBadge(title string) ui.Element {
	pal := theme.Ocean()
	chrome := pal.ShellChrome()
	glyph := "B"
	trimmed := strings.TrimSpace(title)
	if trimmed != "" {
		r, _ := utf8.DecodeRuneInString(trimmed)
		if r != utf8.RuneError {
			glyph = strings.ToUpper(string(r))
		}
	}
	// TODO(mygo 1.0): .Background(pal.IconFill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	badge := ui.Box().Style(s.Width(18), s.Height(18), s.NoShrink(true), s.Radius(theme.RadiusBadge), s.Align(s.Center), s.Justify(s.Center), s.Background(pal.IconFill))
	badge.Children(func() {
		// TODO(mygo 1.0): .TextColor(chrome.BadgeFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(glyph).Style(s.FontSize(theme.FontMicro), s.FixedLineHeight(18), s.FontWeight(s.Weight(theme.WeightTitle)), s.TextColor(chrome.BadgeFG), s.SingleLine(true))
	})
	return badge
}
