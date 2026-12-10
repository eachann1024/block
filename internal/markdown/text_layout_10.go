package markdown

import (
	"unicode/utf16"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type shapedLine struct {
	Rect  ui.Rect
	Start int
	End   int
}

type shapedTextLayout struct {
	width   float32
	height  float32
	lines   []shapedLine
	paintFn func(p *ui.Painter, x, y float32, col mygostyle.Color)
}

func (l *shapedTextLayout) Size() (float32, float32) {
	if l == nil {
		return 0, 0
	}
	return l.width, l.height
}

func (l *shapedTextLayout) Lines() []shapedLine {
	if l == nil {
		return nil
	}
	return l.lines
}

func (l *shapedTextLayout) Paint(p *ui.Painter, x, y float32, col mygostyle.Color) {
	if l == nil || l.paintFn == nil {
		return
	}
	l.paintFn(p, x, y, col)
}

func paintTextLayout(p *ui.Painter, lay *shapedTextLayout, x, y float32, col mygostyle.Color) {
	if lay != nil {
		lay.Paint(p, x, y, col)
	}
}

type exportFont struct {
	Family        string
	Size          float32
	Weight        int
	Italic        bool
	LineHeight    float32
	LetterSpacing float32
}

func (f exportFont) attr() mygostyle.Attr {
	var attrs []mygostyle.Attr
	if f.Family != "" {
		attrs = append(attrs, mygostyle.Font(f.Family))
	}
	if f.Size > 0 {
		attrs = append(attrs, mygostyle.FontSize(f.Size))
	}
	if f.Weight > 0 {
		attrs = append(attrs, mygostyle.FontWeight(mygostyle.Weight(f.Weight)))
	}
	if f.Italic {
		attrs = append(attrs, mygostyle.Italic(true))
	}
	if f.LineHeight > 0 {
		attrs = append(attrs, mygostyle.LineHeight(f.LineHeight))
	}
	if f.LetterSpacing != 0 {
		attrs = append(attrs, mygostyle.LetterSpacing(f.LetterSpacing))
	}
	return mygostyle.Of(attrs...)
}

func runeIndexToUTF16(runes []rune, idx int) int {
	if idx <= 0 {
		return 0
	}
	if idx > len(runes) {
		idx = len(runes)
	}
	n := 0
	for _, r := range runes[:idx] {
		n += utf16.RuneLen(r)
	}
	return n
}

func shapeRichTextAttr(spans []ui.Span, attrs mygostyle.Attr, shape ui.TextShape) *shapedTextLayout {
	l := ui.ShapeRichTextWith(spans, attrs, shape)
	if l == nil {
		return &shapedTextLayout{}
	}
	lines := make([]shapedLine, len(l.Lines))
	for i, ln := range l.Lines {
		lines[i] = shapedLine{
			Rect:  ui.Rect{X: ln.X, Y: ln.Y, W: ln.Width, H: ln.Height},
			Start: runeIndexToUTF16(l.Runes, ln.Start),
			End:   runeIndexToUTF16(l.Runes, ln.End),
		}
	}
	spansCopy := append([]ui.Span(nil), spans...)
	return &shapedTextLayout{
		width:  l.Width,
		height: l.Height,
		lines:  lines,
		paintFn: func(p *ui.Painter, x, y float32, col mygostyle.Color) {
			p.TextSpans(l, spansCopy, x, y, col)
		},
	}
}

func shapeRichTextWith(spans []ui.Span, font exportFont, shape ui.TextShape) *shapedTextLayout {
	return shapeRichTextAttr(spans, font.attr(), shape)
}

func withSpanAttr(sp ui.Span, extra ...mygostyle.Attr) ui.Span {
	if len(extra) == 0 {
		return sp
	}
	attrs := make([]mygostyle.Attr, 0, len(extra)+1)
	attrs = append(attrs, sp.Style)
	attrs = append(attrs, extra...)
	sp.Style = mygostyle.Of(attrs...)
	return sp
}
