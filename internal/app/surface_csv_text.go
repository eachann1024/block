package app

import (
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/bidi"
)

type csvDirection uint8

const (
	csvLTR csvDirection = 1 << iota
	csvRTL
)

// Let the regular text element handle explicit direction controls, line
// breaks, hanging spaces and long previews. Never split a bidirectional label.
func csvTextDirection(s string) (csvDirection, bool) {
	if s == "" || len(s) > 512 || strings.HasSuffix(s, " ") {
		return 0, false
	}
	var dir csvDirection
	for _, ch := range s {
		prop, _ := bidi.LookupRune(ch)
		k := prop.Class()
		if k >= bidi.Control || k == bidi.B || k == bidi.S || unicode.Is(unicode.Bidi_Control, ch) || ch == '\u2028' || ch == '\u00ad' {
			return 0, false
		}
		switch k {
		case bidi.L:
			dir |= csvLTR
		case bidi.R, bidi.AL, bidi.AN:
			dir |= csvRTL
		}
	}
	return dir, true
}

type csvTextKey struct {
	text              string
	width             float32
	align             ui.Align
	underline, strike bool
}

type csvTextRun struct {
	text     string
	layout   *ui.TextLayout
	line     ui.TextLine
	wrapped  bool
	advances []float32
}

func (f *csvGridFont) shapedRun(s string) *csvTextRun {
	return f.layoutRun(csvTextKey{text: s})
}

func (f *csvGridFont) layoutRun(key csvTextKey) *csvTextRun {
	if run := f.runs[key]; run != nil {
		return run
	}
	// Bound both the number and the size of retained layouts per font.
	// A short slice must not hold an entire previous buffer generation.
	if f.runs == nil {
		f.runs = make(map[csvTextKey]*csvTextRun)
	}
	if len(f.runs) >= 1024 || f.runBytes+len(key.text) > 24<<10 {
		clear(f.runs)
		f.runBytes = 0
	}
	key.text = strings.Clone(key.text)
	font := f.font
	font.LineHeight = theme.LineBody / font.Size
	var layout *ui.TextLayout
	if key.width > 0 || key.underline || key.strike {
		span := ui.Span{Text: key.text, Underline: key.underline, Strikethrough: key.strike}
		layout = ui.ShapeRichTextWith([]ui.Span{span}, font, ui.TextShape{Width: key.width, Align: key.align})
	} else {
		layout = ui.ShapeText(key.text, font, 0)
	}
	lines := layout.Lines()
	run := &csvTextRun{text: key.text, layout: layout, line: lines[0], wrapped: len(lines) > 1}
	f.runs[key] = run
	f.runBytes += len(key.text)
	return run
}

// Ellipsize in logical order, even when the glyphs appear in reverse order.
// Native clusters use rune offsets, TextLayout boundaries use UTF-16 units.
func (r *csvTextRun) prefix(font ui.Font, room float32) string {
	if room <= 0 {
		return ""
	}
	if r.advances == nil {
		r.advances = make([]float32, utf8.RuneCountInString(r.text))
		for _, gl := range ui.Shape(r.text, font) {
			if gl.Cluster >= 0 && gl.Cluster < len(r.advances) {
				r.advances[gl.Cluster] += gl.Advance
			}
		}
	}
	start, units, end, index := 0, 0, 0, 0
	for i, ch := range r.text {
		if units == end {
			start = i
			end = r.layout.NextBoundary(units)
		}
		room -= r.advances[index]
		if room < 0 {
			return r.text[:start]
		}
		units += utf16.RuneLen(ch)
		index++
	}
	return r.text
}

// Repeated labels often differ only in a number. Keep an entire word with
// its script and font fallback, including digits attached to CJK text.
func (f *csvGridFont) labelRuns(s string, dir csvDirection, runs []*csvTextRun) []*csvTextRun {
	const digits = "0123456789"
	if dir&csvRTL != 0 {
		// The isolated trailing decimal is drawn to the left of an RTL label.
		i := strings.LastIndexByte(s, ' ') + 1
		if dir == csvRTL && i > 0 && strings.Trim(s[i:], digits) == "" && !strings.ContainsAny(s[:i], digits) {
			return append(runs, f.shapedRun(s[:i]), f.shapedRun(s[i:]))
		}
		return append(runs, f.shapedRun(s))
	}
	start := 0
	for i := 0; i < len(s) && len(runs)+2 < cap(runs); {
		word, _, _ := strings.Cut(s[i:], " ")
		end := i + len(word)
		// Never split a space from a combining mark or joiner attached to it.
		first, _ := utf8.DecodeRuneInString(word)
		if strings.ContainsAny(word, digits) && (unicode.IsLetter(first) || unicode.IsDigit(first)) {
			if i > start {
				runs = append(runs, f.shapedRun(s[start:i]))
			}
			runs = append(runs, f.shapedRun(word))
			start = end
		}
		i = end + 1
	}
	if start < len(s) {
		runs = append(runs, f.shapedRun(s[start:]))
	}
	return runs
}

func (f *csvGridFont) drawShaped(p *ui.Painter, r ui.Rect, s string, dir csvDirection, inset float32, ink ui.Color) {
	clip := p.Visible()
	if r.X+r.W <= clip.X || r.X >= clip.X+clip.W || r.Y+r.H <= clip.Y || r.Y >= clip.Y+clip.H {
		return
	}
	var buf [10]*csvTextRun
	runs := f.labelRuns(s, dir, buf[:0])
	room, x := r.W-2*inset, r.X+inset
	var width float32
	for _, run := range runs {
		width += run.line.Rect.W
	}
	if width > room {
		remaining := room - f.glyphs['…'].Advance
		for i, run := range runs {
			if remaining >= run.line.Rect.W {
				remaining -= run.line.Rect.W
				continue
			}
			last := strings.TrimRightFunc(run.prefix(f.font, remaining), unicode.IsSpace)
			if i > 0 && (last == "" || dir == csvRTL) {
				i--
				last = strings.TrimRightFunc(runs[i].text+last, unicode.IsSpace)
			}
			tail := f.shapedRun(last + "…")
			if runs[0].line.RTL {
				x += room - tail.line.Rect.W
			}
			runs = append(runs[:i], tail)
			break
		}
	}
	var asc, desc float32
	for _, run := range runs {
		asc, desc = max(asc, run.line.Ascent), max(desc, run.line.Descent)
	}
	baseline := r.Y + r.H/2 + (asc-desc)/2
	for i := range runs {
		if dir == csvRTL {
			i = len(runs) - 1 - i
		}
		run := runs[i]
		p.TextLayout(run.layout, x, baseline-run.line.Baseline, ink)
		x += run.line.Rect.W
	}
}

// In large numeric sheets most complete values are unique. Retain the 100
// possible digit-pair advances instead. Unexpected glyph clusters, changed
// glyphs and numbers needing truncation use the complete label layout.
func (f *csvGridFont) drawDigits(p *ui.Painter, r ui.Rect, s string, inset float32, ink ui.Color, align ui.Align) bool {
	if len(s) == 0 || len(s) > 15 || s[0] < '0' || s[0] > '9' {
		return false
	}
	var x float32
	run := f.scratch[:0]
	for i := 0; i < len(s); i++ {
		glyph, ok := f.glyph(rune(s[i]))
		if !ok {
			return false
		}
		if i+1 < len(s) {
			if s[i+1] < '0' || s[i+1] > '9' {
				return false
			}
			advance := &f.digits[(s[i]-'0')*10+s[i+1]-'0']
			if *advance == 0 {
				pair := ui.Shape(s[i:i+2], f.font)
				if len(pair) != 2 || pair[0].Cluster != 0 || pair[1].Cluster != 1 {
					return false
				}
				glyph.Advance = pair[0].Advance
				if glyph != pair[0] {
					return false
				}
				*advance = glyph.Advance
			}
			glyph.Advance = *advance
		}
		glyph.X = x
		x += glyph.Advance
		run = append(run, glyph)
	}
	room := r.W - 2*inset
	if x > room {
		return false
	}
	if align != ui.Start {
		offset := room - x
		if align == ui.Center {
			offset /= 2
		}
		for i := range run {
			run[i].X += offset
		}
	}
	f.scratch = run
	p.Glyphs(run, r.X+inset, r.Y+r.H/2+f.baseline, ink)
	return true
}

// Preserve font kerning and CJK spacing before centering or right-aligning
// styled Excel values. A column jump uses the same layout as the settled row.
func (f *csvGridFont) drawWorksheetText(p *ui.Painter, r ui.Rect, s string, inset float32, ink ui.Color, align ui.Align, face worksheetFace) {
	clip := p.Visible()
	if s == "" || r.X+r.W <= clip.X || r.X >= clip.X+clip.W || r.Y+r.H <= clip.Y || r.Y >= clip.Y+clip.H {
		return
	}
	if !face.underline && !face.strike && f.drawDigits(p, r, s, inset, ink, align) {
		return
	}
	room := r.W - 2*inset
	key := csvTextKey{text: s, underline: face.underline, strike: face.strike}
	if align != ui.Start {
		key.width, key.align = room, align
	}
	run := f.layoutRun(key)
	if run.wrapped || align == ui.Start && run.line.Rect.W > room {
		dots, _ := f.glyph('…')
		key.text = strings.TrimRightFunc(run.prefix(f.font, room-dots.Advance), unicode.IsSpace) + "…"
		run = f.layoutRun(key)
	}
	p.TextLayout(run.layout, r.X+inset, r.Y+(r.H-theme.LineBody)/2, ink)
}
