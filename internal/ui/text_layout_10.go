package ui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Services bridges window-level clipboard, URL opening, and invalidation
// services for editor and workspace actions in MyGo 1.0.
type Services struct {
	ctx *ui.Context

	// Optional overrides used by headless tests.
	ReadClipboardFn      func() string
	WriteClipboardFn     func(string)
	ReadClipboardDataFn  func(formats ...transfer.Format) transfer.Data
	WriteClipboardDataFn func(data transfer.Data)
	OpenURLFn            func(string)
	InvalidateFn         func()
}

// CurrentServices returns Services bound to the active ui.Context.
func CurrentServices() Services {
	return Services{ctx: ui.Current()}
}

// ServicesFrom returns Services bound to c.
func ServicesFrom(c *ui.Context) Services {
	return Services{ctx: c}
}

func (s Services) resolveCtx() *ui.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return ui.Current()
}

func (s Services) ReadClipboard() string {
	if s.ReadClipboardFn != nil {
		return s.ReadClipboardFn()
	}
	if c := s.resolveCtx(); c != nil {
		return c.Clipboard().Text()
	}
	return ""
}

func (s Services) WriteClipboard(text string) {
	if s.WriteClipboardFn != nil {
		s.WriteClipboardFn(text)
		return
	}
	if c := s.resolveCtx(); c != nil {
		c.WriteClipboard(text)
	}
}

func (s Services) ReadClipboardData(formats ...transfer.Format) transfer.Data {
	if s.ReadClipboardDataFn != nil {
		return s.ReadClipboardDataFn(formats...)
	}
	if c := s.resolveCtx(); c != nil {
		return c.Clipboard().Data(formats...)
	}
	return transfer.Data{}
}

func (s Services) WriteClipboardData(data transfer.Data) {
	if s.WriteClipboardDataFn != nil {
		s.WriteClipboardDataFn(data)
		return
	}
	if c := s.resolveCtx(); c != nil {
		c.Clipboard().SetData(data)
	}
}

func (s Services) OpenURL(url string) {
	if s.OpenURLFn != nil {
		s.OpenURLFn(url)
		return
	}
	if c := s.resolveCtx(); c != nil {
		c.OpenURL(url)
	}
}

func (s Services) Invalidate() {
	if s.InvalidateFn != nil {
		s.InvalidateFn()
		return
	}
	if c := s.resolveCtx(); c != nil {
		InvalidateContext(c)
	} else {
		Invalidate()
	}
}

func (s Services) Post(fn func()) {
	if fn == nil {
		return
	}
	if c := s.resolveCtx(); c != nil {
		c.Post(fn)
		return
	}
	fn()
}

// TextLine is a laid-out line of a TextLayout. Start and End are rune indices.
type TextLine struct {
	Start, End int
	Baseline   float32
	Rect       ui.Rect
}

// TextLayout wraps a shaped rich-text layout from MyGo 1.0's ui.ShapeRichTextWith,
// exposing line geometry, caret/hit-test queries, and selection rects in rune indices.
type TextLayout struct {
	width        float32
	height       float32
	lines        []TextLine
	caretAt      func(ui.TextCaretPosition) ui.Rect
	positionAt   func(ui.Point) ui.TextCaretPosition
	moveCaret    func(ui.TextCaretPosition, int) ui.TextCaretPosition
	prevBoundary func(int) int
	nextBoundary func(int) int
	selection    func(start, end int) []ui.Rect
}

// ShapeRichTextLayout shapes spans using base style attributes and shape options.
func ShapeRichTextLayout(spans []ui.Span, base style.Attr, shape ui.TextShape) *TextLayout {
	raw := ui.ShapeRichTextWith(spans, base, shape)
	if raw == nil {
		return nil
	}
	raw.EnablePaddedCarets()
	lines := make([]TextLine, len(raw.Lines))
	for i, ln := range raw.Lines {
		lines[i] = TextLine{
			Start:    ln.Start,
			End:      ln.End,
			Baseline: ln.Baseline,
			Rect:     ui.Rect{X: ln.X, Y: ln.Y, W: ln.Width, H: ln.Height},
		}
	}
	return &TextLayout{
		width:  raw.Width,
		height: raw.Height,
		lines:  lines,
		caretAt: func(p ui.TextCaretPosition) ui.Rect {
			x, y, h := raw.CaretAt(p)
			return ui.Rect{X: x, Y: y, W: 0, H: h}
		},
		positionAt: func(pt ui.Point) ui.TextCaretPosition {
			return raw.PositionAt(pt.X, pt.Y)
		},
		moveCaret: func(p ui.TextCaretPosition, dir int) ui.TextCaretPosition {
			return raw.MoveCaret(p, dir)
		},
		prevBoundary: func(idx int) int {
			return raw.PreviousBoundary(idx)
		},
		nextBoundary: func(idx int) int {
			return raw.NextBoundary(idx)
		},
		selection: func(start, end int) []ui.Rect {
			sr := raw.Selection(start, end)
			out := make([]ui.Rect, len(sr))
			for i, r := range sr {
				out[i] = ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
			}
			return out
		},
	}
}

func (l *TextLayout) Width() float32 {
	if l == nil {
		return 0
	}
	return l.width
}

func (l *TextLayout) Height() float32 {
	if l == nil {
		return 0
	}
	return l.height
}

func (l *TextLayout) Size() (float32, float32) {
	if l == nil {
		return 0, 0
	}
	return l.width, l.height
}

func (l *TextLayout) Lines() []TextLine {
	if l == nil {
		return nil
	}
	return l.lines
}

func (l *TextLayout) CaretAt(p ui.TextCaretPosition) ui.Rect {
	if l == nil || l.caretAt == nil {
		return ui.Rect{}
	}
	return l.caretAt(p)
}

func (l *TextLayout) PositionAt(pt ui.Point) ui.TextCaretPosition {
	if l == nil || l.positionAt == nil {
		return ui.TextCaretPosition{}
	}
	return l.positionAt(pt)
}

func (l *TextLayout) MoveCaret(p ui.TextCaretPosition, dir int) ui.TextCaretPosition {
	if l == nil || l.moveCaret == nil {
		return p
	}
	return l.moveCaret(p, dir)
}

func (l *TextLayout) PreviousBoundary(idx int) int {
	if l == nil || l.prevBoundary == nil {
		if idx > 0 {
			return idx - 1
		}
		return 0
	}
	return l.prevBoundary(idx)
}

func (l *TextLayout) NextBoundary(idx int) int {
	if l == nil || l.nextBoundary == nil {
		return idx + 1
	}
	return l.nextBoundary(idx)
}

// SelectionRects returns visual rectangles covering rune range [r.Start, r.End).
func (l *TextLayout) SelectionRects(r ui.TextInputRange) []ui.Rect {
	if l == nil || l.selection == nil || r.End <= r.Start {
		return nil
	}
	return l.selection(r.Start, r.End)
}

// FontStyleAttr builds a style.Attr for a font family, size, weight, line-height multiplier, and alignment.
// ShapeTextLayout shapes plain text into a TextLayout wrapper.
func ShapeTextLayout(text string, base style.Attr, width float32) *TextLayout {
	return ShapeRichTextLayout([]ui.Span{{Text: text}}, base, ui.TextShape{Width: width})
}

func FontStyleAttr(family string, size float32, weight int, lineHeight float32) style.Attr {
	attrs := make([]style.Attr, 0, 5)
	if family != "" {
		attrs = append(attrs, style.Font(family))
	}
	if size > 0 {
		attrs = append(attrs, style.FontSize(size))
	}
	if weight > 0 {
		attrs = append(attrs, style.FontWeight(style.Weight(weight)))
	}
	if lineHeight > 0 {
		attrs = append(attrs, style.LineHeight(lineHeight))
	}
	return style.Of(attrs...)
}
