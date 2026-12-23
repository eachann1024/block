//go:build ignore

// Compiled inside the pinned MyGo text package by mygo-arrival.mjs.
package text

import (
	"slices"

	"github.com/go-text/typesetting/segmenter"
	"golang.org/x/text/width"
)

// System pickers can insert these emoji arrows without VS16. Leave
// ordinary arrows (↑, → etc.) alone. Explicit VS15 always wins.
func blockEmojiArrow(r rune) bool {
	return r == '⬆' || r == '⬇' || r == '⬅' || r == '➡'
}

// Match MyGo's DirectWrite presentation rule within the pictograph
// ranges, without treating wide CJK letters as emoji.
func blockEmojiRune(r rune) bool {
	if r == 0xFE0F || r == 0x20E3 || r >= 0x1F1E6 && r <= 0x1F1FF || blockEmojiArrow(r) {
		return true
	}
	// Enclosed ideographs are wide even when they are plain text.
	if r >= 0x1F200 && r <= 0x1F2FF {
		return r == 0x1F201 || r == 0x1F21A || r == 0x1F22F || r >= 0x1F232 && r <= 0x1F236 ||
			r >= 0x1F238 && r <= 0x1F23A || r == 0x1F250 || r == 0x1F251
	}
	if r >= 0x2300 && r <= 0x2BFF || r >= 0x1F000 && r <= 0x1FAFF {
		return width.LookupRune(r).Kind() == width.EastAsianWide
	}
	return false
}

// Only change the shaping font. Never insert selectors in the document
// or change the rune indices used for wrapping, selection and editing.
func blockEmojiSpans(text []rune, spans []Span, family string) []Span {
	if !slices.ContainsFunc(text, blockEmojiRune) {
		return spans
	}
	var seg segmenter.Segmenter
	seg.Init(text)
	var out []Span
	pos := 0
	// Copy existing styles up to the next emoji. A joined sequence
	// takes its first rune's style even across a rich-text boundary.
	copyTo := func(end int) {
		for len(spans) > 0 && spans[0].End <= end {
			if spans[0].End > pos {
				out = append(out, spans[0])
				pos = spans[0].End
			}
			spans = spans[1:]
		}
		if pos < end {
			var sp Span
			if len(spans) > 0 {
				sp = spans[0]
			}
			sp.End = end
			out = append(out, sp)
			pos = end
		}
	}
	for it := seg.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		if slices.Contains(g.Text, '\uFE0E') || !slices.ContainsFunc(g.Text, blockEmojiRune) {
			continue
		}
		copyTo(g.Offset)
		var sp Span
		if len(spans) > 0 {
			sp = spans[0]
		}
		pos = g.Offset + len(g.Text)
		sp.End, sp.Family = pos, family
		out = append(out, sp)
	}
	if out == nil {
		return spans
	}
	copyTo(len(text))
	return out
}
