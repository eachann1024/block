package ui

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BuildHighlightSpans slices text into plain and highlighted spans based on UTF-8 byte ranges.
func BuildHighlightSpans(text string, marks [][2]int, hlBG s.Color) []ui.Span {
	spans := make([]ui.Span, 0, len(marks)*2+1)
	pos := 0
	for _, r := range marks {
		start, end := r[0], r[1]
		if start < pos {
			start = pos
		}
		if end > len(text) {
			end = len(text)
		}
		if start >= end {
			continue
		}
		if (start > 0 && !utf8.RuneStart(text[start])) || (end < len(text) && !utf8.RuneStart(text[end])) {
			continue
		}
		if start > pos {
			spans = append(spans, ui.Span{Text: text[pos:start]})
		}
		spans = append(spans, ui.Span{Text: text[start:end], Style: s.Background(hlBG)})
		pos = end
	}
	if pos < len(text) {
		spans = append(spans, ui.Span{Text: text[pos:]})
	}
	if len(spans) == 0 {
		return []ui.Span{{Text: text}}
	}
	return spans
}

// HighlightedText renders single-line ellipsized text with search highlight ranges.
func HighlightedText(text string, marks [][2]int, size float32, weight int, fg, hlBG s.Color) ui.Element {
	return highlightedText(text, marks, size, weight, fg, hlBG, false)
}

// HighlightedTextMiddle renders single-line middle-truncated ellipsized text with search highlight ranges.
func HighlightedTextMiddle(text string, marks [][2]int, size float32, weight int, fg, hlBG s.Color) ui.Element {
	return highlightedText(text, marks, size, weight, fg, hlBG, true)
}

func highlightedText(text string, marks [][2]int, size float32, weight int, fg, hlBG s.Color, truncateMiddle bool) ui.Element {
	attrs := []s.Attr{s.FontSize(size), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…")}
	if weight > 0 {
		attrs = append(attrs, s.FontWeight(s.Weight(weight)))
	}
	if len(marks) == 0 {
		el := ui.Text(text).Style(attrs...)
		if truncateMiddle {
			el.TruncateMiddle()
		}
		return el
	}
	spans := BuildHighlightSpans(text, marks, hlBG)
	el := ui.Spans(spans).Style(attrs...)
	if truncateMiddle {
		el.TruncateMiddle()
	}
	return el
}
