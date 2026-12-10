package pluginui

import (
	"fmt"
	"html"
	"strings"
	"sync"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	specSVGMu     sync.RWMutex
	specSVGCache  = make(map[string]*ui.SVG)
	menuIconMu    sync.RWMutex
	menuIconCache = make(map[string]ui.MenuIcon)
)

const (
	maxSpecSVGCacheEntries  = 512
	maxMenuIconCacheEntries = 256
)

// DrawDuoSpec renders an Ocean Paper Scheme A two-tone icon from a declarative DuoIconSpec
// by assembling cached viewBox="0 0 24 24" SVG layers for fill, stroke, and accent paths.
func DrawDuoSpec(spec plugins.DuoIconSpec, size float32, colors theme.IconColors) {
	if size <= 0 {
		return
	}
	root := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
	root.Children(func() {
		if colors.Fill.A > 0 && len(spec.FillPaths) > 0 {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if fill := cachedLayerSVG("fill", spec.FillPaths); fill != nil {
				// TODO(mygo 1.0): .TextColor(colors.Fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(fill).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(colors.Fill))
			}
		}
		if colors.Line.A > 0 && len(spec.StrokePaths) > 0 {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if line := cachedLayerSVG("stroke", spec.StrokePaths); line != nil {
				// TODO(mygo 1.0): .TextColor(colors.Line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(line).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(colors.Line))
			}
		}
		if colors.Accent.A > 0 && len(spec.AccentPaths) > 0 {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if acc := cachedLayerSVG("accent", spec.AccentPaths); acc != nil {
				// TODO(mygo 1.0): .TextColor(colors.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(acc).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(colors.Accent))
			}
		}
		if colors.Accent.A > 0 && len(spec.AccentFillPaths) > 0 {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if af := cachedLayerSVG("fill", spec.AccentFillPaths); af != nil {
				// TODO(mygo 1.0): .TextColor(colors.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(af).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(colors.Accent))
			}
		}
	})
}

// DrawDuoSpecAnimated renders a plugin DuoIconSpec whose geometry stays fixed while
// its fill and accent layers transition smoothly on hover/active.
func DrawDuoSpecAnimated(spec plugins.DuoIconSpec, size float32, colors theme.IconColors, active bool) {
	if size <= 0 {
		return
	}
	root := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
	fillTarget, lineTarget, accTarget := colors.Fill, colors.Line, colors.Accent
	fillAnim, lineAnim, accAnim := icons.IconFadeOut, icons.IconFadeOut, icons.IconFadeOut
	if active && colors.Lit {
		fillTarget = colors.LitFill
		accTarget = colors.LitAccent
		fillAnim = icons.IconLitFill
		accAnim = icons.IconLitAccent
	}
	var fillCol, lineCol, accCol style.Color
	if len(spec.FillPaths) > 0 {
		fillCol = fillTarget
	}
	if len(spec.StrokePaths) > 0 {
		lineCol = lineTarget
	}
	if len(spec.AccentPaths) > 0 || len(spec.AccentFillPaths) > 0 {
		accCol = accTarget
	}
	root.Children(func() {
		if fillCol.A > 0 && len(spec.FillPaths) > 0 {
			if fill := cachedLayerSVG("fill", spec.FillPaths); fill != nil {
				ui.Icon(fill).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(fillCol), ui.Animate(&ui.Transition{Animation: fillAnim}))
			}
		}
		if lineCol.A > 0 && len(spec.StrokePaths) > 0 {
			if line := cachedLayerSVG("stroke", spec.StrokePaths); line != nil {
				ui.Icon(line).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(lineCol), ui.Animate(&ui.Transition{Animation: lineAnim}))
			}
		}
		if accCol.A > 0 && len(spec.AccentPaths) > 0 {
			if acc := cachedLayerSVG("accent", spec.AccentPaths); acc != nil {
				ui.Icon(acc).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(accCol), ui.Animate(&ui.Transition{Animation: accAnim}))
			}
		}
		if accCol.A > 0 && len(spec.AccentFillPaths) > 0 {
			if af := cachedLayerSVG("fill", spec.AccentFillPaths); af != nil {
				ui.Icon(af).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.TextColor(accCol), ui.Animate(&ui.Transition{Animation: accAnim}))
			}
		}
	})
}

// DrawFileIcon renders a resolved custom file icon (either a host built-in ref
// or an inline DuoIconSpec) at the given size and colors.
func DrawFileIcon(ref string, spec plugins.DuoIconSpec, size float32, colors theme.IconColors) {
	if ref != "" {
		icons.Draw(icons.Icon(ref), size, colors)
		return
	}
	DrawDuoSpec(spec, size, colors)
}

// DrawFileIconAnimated renders a resolved custom file icon with staggered color lighting.
func DrawFileIconAnimated(ref string, spec plugins.DuoIconSpec, size float32, colors theme.IconColors, active bool) {
	if ref != "" {
		icons.DrawAnimated(icons.Icon(ref), size, colors, active)
		return
	}
	DrawDuoSpecAnimated(spec, size, colors, active)
}

// DrawUIIcon renders a plugin UI icon: a host built-in glyph by name, or an inline vector.
func DrawUIIcon(ic plugins.UIIcon, size float32, colors theme.IconColors) {
	if ic.Chip != "" || ic.Dot {
		ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if ic.Dot {
				drawChipDot()
			}
		})
		return
	}
	if ic.Name != "" {
		icons.Draw(icons.Icon(ic.Name), size, colors)
		return
	}
	DrawDuoSpec(ic.Spec(), size, colors)
}

// DrawUIIconAnimated renders a plugin UI icon with staggered color lighting on hover/active.
func DrawUIIconAnimated(ic plugins.UIIcon, size float32, colors theme.IconColors, active bool) {
	if ic.Chip != "" || ic.Dot {
		ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if ic.Dot {
				drawChipDot()
			}
		})
		return
	}
	if ic.Name != "" {
		icons.DrawAnimated(icons.Icon(ic.Name), size, colors, active)
		return
	}
	DrawDuoSpecAnimated(ic.Spec(), size, colors, active)
}

func drawChipDot() {
	// TODO(mygo 1.0): .Background(theme.Ocean().AnnotSendDot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(theme.Space8-1), style.Height(theme.Space8-1), style.NoShrink(true), style.Radius(theme.RadiusPill), style.Background(theme.Ocean().AnnotSendDot))
}

// DrawUIChip renders a text chip such as the titlebar "Send all" segment.
func DrawUIChip(ic plugins.UIIcon) ui.Element {
	pal := theme.Ocean()
	chipAttrs := []style.Attr{style.Height(theme.IconButtonBox), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space6), style.NoShrink(true), style.Radius(theme.RadiusSM), style.Align(style.Center)}
	fg := pal.Text
	if ic.Dot {
		chipAttrs = append(chipAttrs, style.Background(pal.Selected))
		fg = pal.AnnotSendFG
	}
	chip := ui.Row().Style(chipAttrs...)
	chip.Children(func() {
		if ic.Dot {
			drawChipDot()
		}
		if ic.Chip != "" {
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ic.Chip).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true))
		}
	})
	return chip
}

// BuildMenuIcon builds and caches a native colored ui.MenuIcon from a plugin DuoIconSpec.
func BuildMenuIcon(spec plugins.DuoIconSpec, colors theme.IconColors) ui.MenuIcon {
	raw := assembleColoredSVG(spec, colors)
	if raw == "" {
		return nil
	}
	menuIconMu.RLock()
	cached, ok := menuIconCache[raw]
	menuIconMu.RUnlock()
	if ok {
		return cached
	}
	parsed, err := ui.ParseSVG([]byte(raw))
	var out ui.MenuIcon
	if err == nil && parsed != nil {
		if ic, icErr := mygo.NewMenuIconSVG(parsed, false); icErr == nil && ic != nil {
			out = ic
		}
	}
	menuIconMu.Lock()
	if len(menuIconCache) >= maxMenuIconCacheEntries {
		clear(menuIconCache)
	}
	menuIconCache[raw] = out
	menuIconMu.Unlock()
	return out
}

func svgRGBA(c style.Color) (hex string, opacity string) {
	s := c.SRGB()
	hex = fmt.Sprintf("#%02x%02x%02x", s.R, s.G, s.B)
	if s.A >= 255 {
		return hex, "1"
	}
	return hex, fmt.Sprintf("%.3f", float64(s.A)/255.0)
}

func assembleColoredSVG(spec plugins.DuoIconSpec, colors theme.IconColors) string {
	var b strings.Builder
	hasPath := false
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`)
	writeGroup := func(fill bool, paths []string, col style.Color) {
		if col.A == 0 || len(paths) == 0 {
			return
		}
		hex, op := svgRGBA(col)
		if fill {
			b.WriteString(`<g fill="`)
			b.WriteString(hex)
			b.WriteString(`" fill-opacity="`)
			b.WriteString(op)
			b.WriteString(`" fill-rule="evenodd" stroke="none">`)
		} else {
			b.WriteString(`<g fill="none" stroke="`)
			b.WriteString(hex)
			b.WriteString(`" stroke-opacity="`)
			b.WriteString(op)
			b.WriteString(`" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">`)
		}
		for _, p := range paths {
			trimmed := strings.TrimSpace(p)
			if trimmed == "" {
				continue
			}
			hasPath = true
			b.WriteString(`<path d="`)
			b.WriteString(html.EscapeString(trimmed))
			b.WriteString(`"/>`)
		}
		b.WriteString(`</g>`)
	}
	writeGroup(true, spec.FillPaths, colors.Fill)
	writeGroup(false, spec.StrokePaths, colors.Line)
	writeGroup(false, spec.AccentPaths, colors.Accent)
	writeGroup(true, spec.AccentFillPaths, colors.Accent)
	if !hasPath {
		return ""
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func cachedLayerSVG(layer string, paths []string) *ui.SVG {
	raw := assembleLayerSVG(layer, paths)
	if raw == "" {
		return nil
	}
	specSVGMu.RLock()
	cached, ok := specSVGCache[raw]
	specSVGMu.RUnlock()
	if ok {
		return cached
	}
	parsed, err := ui.ParseSVG([]byte(raw))
	if err != nil {
		parsed = nil
	}
	specSVGMu.Lock()
	if len(specSVGCache) >= maxSpecSVGCacheEntries {
		clear(specSVGCache)
	}
	specSVGCache[raw] = parsed
	specSVGMu.Unlock()
	return parsed
}

func assembleLayerSVG(layer string, paths []string) string {
	var b strings.Builder
	hasPath := false
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`)
	if layer == "fill" {
		b.WriteString(`<g fill="black" fill-rule="evenodd" stroke="none">`)
	} else {
		b.WriteString(`<g fill="none" stroke="black" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">`)
	}
	for _, p := range paths {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		hasPath = true
		b.WriteString(`<path d="`)
		b.WriteString(html.EscapeString(trimmed))
		b.WriteString(`"/>`)
	}
	if !hasPath {
		return ""
	}
	b.WriteString(`</g></svg>`)
	return b.String()
}
