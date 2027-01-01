package ui

import (
	"sync"
	"unicode"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// MyGo centers the line box, whose ascent and descent are independent
// maxima across the primary face and fallback runs. A large descent can
// therefore lift even characters supplied entirely by a fallback face.
type controlMetrics struct {
	latin, mixed float32
	height       float32
}

var controlFonts struct {
	sync.Mutex
	epoch uint64
	lines map[ui.Font]controlMetrics
}

func controlFont(size float32, weight int) controlMetrics {
	family := theme.ResolvedUIFont()
	if size <= 0 || family == theme.DefaultUIFontStack() {
		return controlMetrics{}
	}
	if weight <= 0 {
		weight = theme.WeightRegular
	}
	font := ui.Font{Family: family, Size: size, Weight: weight}
	controlFonts.Lock()
	defer controlFonts.Unlock()
	if epoch := theme.FontEpoch(); epoch != controlFonts.epoch || controlFonts.lines == nil {
		controlFonts.epoch = epoch
		controlFonts.lines = make(map[ui.Font]controlMetrics)
	}
	if m, ok := controlFonts.lines[font]; ok {
		return m
	}

	// Use the platform UI baseline as a ruler only. The actual text keeps
	// the user's complete family stack and OpenType features.
	ref := font
	ref.Family = theme.DefaultUIFontStack()
	center := func(line ui.TextLine) float32 { return (line.Ascent - line.Descent) / 2 }
	target := center(ui.ShapeText("Ag中", ref, 0).Lines()[0])
	latin := ui.ShapeText("Ag", font, 0).Lines()[0]
	mixed := ui.ShapeText("Ag中", font, 0).Lines()[0]
	// Limit the shift for decorative fonts with extreme vertical metrics.
	limit := size / 4
	offset := func(line ui.TextLine) float32 { return min(limit, max(-limit, target-center(line))) }
	// For Latin-only labels the primary face usually supplies the ink as
	// well as the metrics. Split the difference with its own baseline so
	// a deep descender does not push the entire label below the icon.
	m := controlMetrics{latin: offset(latin) / 2, mixed: offset(mixed), height: mixed.Ascent + mixed.Descent}
	if len(controlFonts.lines) >= 128 {
		clear(controlFonts.lines)
	}
	controlFonts.lines[font] = m
	return m
}

// ControlText and FadeControlText keep the existing type scale and line
// boxes. Only centered UI labels opt in, never prose, code or icon glyphs.
func ControlText(c *ui.Context, label string, size, line float32, weight int) ui.Element {
	return styleControlText(ui.Text(c, label), label, size, line, weight)
}

func FadeControlText(c *ui.Context, label string, size, line float32, weight int) ui.Element {
	return styleControlText(FadeText(c, label), label, size, line, weight)
}

func styleControlText(el ui.Element, label string, size, line float32, weight int) ui.Element {
	el.FontSize(size).FixedLineHeight(line)
	if weight > 0 {
		el.FontWeight(weight)
	}
	m := controlFont(size, weight)
	if m.height > 0 {
		return m.center(el, label, size)
	}
	return el
}

func (m controlMetrics) center(el ui.Element, label string, size float32) ui.Element {
	if dy := m.offset(label) + OpticalTextOffsetY(label, size); dy != 0 {
		el.Translate(0, dy)
	}
	return el
}

func (m controlMetrics) offset(label string) float32 {
	if m.latin != m.mixed {
		for _, r := range label {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				return m.mixed
			}
		}
	}
	return m.latin
}

// Keep the native caret, selection and input-method bounds on the same
// center. MyGo top-aligns lines taller than the content box. Give fallback
// runs a quarter em of extra layout room, split equally, without moving
// the field, changing its clip or adding a mask over tall accents.
func centerControlInput(in ui.Element, height float32, value string, opts TextInputOptions, hint ui.Color) {
	m := controlFont(theme.FontBody, theme.WeightRegular)
	if m.height == 0 {
		return
	}
	line := max(theme.LineBody, m.height)
	in.FixedLineHeight(line).PaddingY(min(-theme.FontBody/8, (height-line)/2))

	// Password bullets and multi-color or stacked glyphs stay native.
	if m.mixed == 0 || opts.Password {
		return
	}
	composing := in.Composing()
	color := theme.Ocean().Text
	if value == "" && !composing {
		value, color = opts.Placeholder, hint
	}
	if needsNativeGlyphs(in, value) {
		return
	}
	if composing {
		alignPreedit(in, m.mixed, line)
		return
	}
	if value == "" {
		return
	}

	// A zero-blur shadow paints just the glyphs at the corrected baseline.
	// Keep the foreground RGB for rasterization. The editor still owns the
	// layout, cursor, selection, clipping, scrolling and bidi ordering.
	invisible := color
	invisible.A = 0
	in.TextColor(invisible).PlaceholderColor(invisible).TextShadow(0, m.mixed, 0, color)
}

// Per-field classification only. Never measure ink as the user types.
func needsNativeGlyphs(in ui.Element, text string) bool {
	type glyphCheck struct {
		text   string
		native bool
	}
	check := ui.Local(in, glyphCheck{}, func() glyphCheck { return glyphCheck{} })
	if check.text != text {
		*check = glyphCheck{text: text}
		for _, r := range text {
			if r >= 0x80 && (unicode.IsMark(r) || unicode.In(r, unicode.So, unicode.Cf)) {
				check.native = true
				break
			}
		}
	}
	return check.native
}

// MyGo draws the preedit underline in the same color as the text, so
// a transparent foreground would hide it. Only while composing, shift
// the already shaped text by whole pixels. Keep the native caret and
// underline in place. The underline spans [lineBottom-2, lineBottom-1)
// in MyGo v0.9, with both edges rounded to the nearest device pixel.
var preeditBaseline = shader.MustCompile(`package main
var Shift, Line float
var Caret vec4

func fixedPixel(color vec4, y float) bool {
    top := (rectSize().y+Line)*0.5-2
    return distance(color, Caret)<0.01 || (y>top && y<=top+1)
}

func LayerEffect(pos vec2) vec4 {
    original := layerAt(pos)
    if fixedPixel(original, pos.y) && original.a>0 {
        return original
    }
    dy := floor(Shift*pixelScale()+0.5)/pixelScale()
    source := pos-vec2(0,dy)
    ink := layerAt(source)
    if fixedPixel(ink,source.y) {
        return vec4(0)
    }
    return ink
}`)

func alignPreedit(in ui.Element, dy, line float32) {
	s := preeditBaseline
	values := s.NewValues().
		Float(s.Uniform("Shift"), dy).
		Float(s.Uniform("Line"), line).
		Color(s.Uniform("Caret"), theme.Ocean().Accent)
	in.Effect(s.Effect(shader.Options{Values: values}))
}
