package files

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"block/internal/model"
)

// RelocationSource describes a private parse and the byte boundaries
// between independent inline parses within a rendered block.
type RelocationSource struct {
	Blocks        []model.Block
	OriginalLines []int
	QuoteStarts   map[int]int // line start to body start, in original bytes
	InlineBreaks  func(*model.Block, string) []int
	HTMLLists     map[model.BlockID]ListTargets
}

var parseRelocation func(string) RelocationSource

// RegisterRelocationParser is called once at package initialization by
// markdown. The optional line map translates decoded lines to source lines.
func RegisterRelocationParser(parse func(string) RelocationSource) {
	if parseRelocation != nil || parse == nil {
		panic("invalid relocation parser registration")
	}
	parseRelocation = parse
}

// ListTargets returns confirmed positions and whether every reference could
// be mapped. A list with no destinations must not fall back to text scanning.
type ListTargets func(string) ([]RelocationTarget, bool)

// RelocationTarget identifies an editor-parsed destination within a list.
type RelocationTarget struct {
	Start, End  int
	HTML, Angle bool
	Wiki        string // decoded path when the source range is a Wiki destination
}

func (t RelocationTarget) span(text string) mdRefSpan {
	kind := mdRefInline
	if t.HTML {
		kind = mdRefHTMLAttr
	} else if t.Angle {
		kind = mdRefInlineAngle
	}
	return mdRefSpan{start: t.Start, end: t.End, raw: text[t.Start:t.End], kind: kind}
}

type proseRange struct {
	targets    []RelocationTarget
	start, end int
	quotes     map[int]int
}

// Keep original bytes, including BOM, indentation, raw guards and CRLF.
// Only the editor decides which lines are code. Never infer exclusivity
// from an unavailable parser or an ambiguous source mapping.
func markdownProseRanges(text string, keep func(string)) ([]proseRange, bool) {
	if parseRelocation == nil {
		return nil, false
	}
	if !strings.ContainsAny(text, "[<") {
		return nil, true
	}
	start := markdownBodyStart(text)
	// Large unindented paragraphs need no block allocations when every
	// line starts with a letter. Always parse for the deletion check.
	if keep == nil && len(text) >= 32<<10 && !strings.Contains(text, "`") && !hasHTMLMediaTag(text) && startsWithLetters(strings.TrimPrefix(text, "\uFEFF")) {
		return []proseRange{{start: start, end: len(text)}}, true
	}
	source := parseRelocation(text)
	blocks, original := source.Blocks, source.OriginalLines
	complete := true
	var ranges []proseRange
	line, pos := 1, 0
	advance := func(target int) bool {
		for line < target && pos < len(text) {
			i := strings.IndexByte(text[pos:], '\n')
			if i < 0 {
				pos = len(text)
			} else {
				pos += i + 1
			}
			line++
		}
		return line == target
	}
	for i := range blocks {
		b := &blocks[i]
		if b.Kind != model.BlockCode {
			if keep != nil {
				keepBlockAssets(b, keep)
			}
			// Backticks and HTML tags can span only the lines parsed
			// together. Keep other prose together for reference definitions.
			if source.HTMLLists[b.ID] == nil && !strings.Contains(b.CleanSource, "`") && !hasHTMLMediaTag(b.CleanSource) {
				continue
			}
		}
		first, last := b.SourceLine, b.SourceEndLine
		if first < 1 || last < first {
			return nil, false
		}
		if original != nil {
			if last > len(original) {
				return nil, false
			}
			first, last = original[first-1], original[last-1]
		}
		if !advance(first) {
			return nil, false
		}
		if start < pos {
			ranges = append(ranges, proseRange{start: start, end: pos, quotes: source.QuoteStarts})
		}
		start = max(start, pos)
		if !advance(last + 1) {
			return nil, false
		}
		if project := source.HTMLLists[b.ID]; project != nil {
			targets, ok := project(text[start:pos])
			complete = complete && ok
			ranges = append(ranges, proseRange{start: start, end: pos, targets: targets})
		} else if b.Kind != model.BlockCode && start < pos {
			base := start
			for _, cut := range source.InlineBreaks(b, text[base:pos]) {
				if base+cut <= start || base+cut >= pos {
					return nil, false
				}
				ranges = append(ranges, proseRange{start: start, end: base + cut, quotes: source.QuoteStarts})
				start = base + cut
			}
			ranges = append(ranges, proseRange{start: start, end: pos, quotes: source.QuoteStarts})
		}
		start = max(start, pos)
	}
	if start < len(text) {
		ranges = append(ranges, proseRange{start: start, end: len(text), quotes: source.QuoteStarts})
	}
	return ranges, complete
}

func startsWithLetters(text string) bool {
	for line := range strings.Lines(text) {
		r, _ := utf8.DecodeRuneInString(line)
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// A rendered reference can be visible even when the source scanner cannot
// safely rewrite its spelling. It still prevents removal of the original.
func keepBlockAssets(b *model.Block, keep func(string)) {
	visit := func(spans []model.Span) {
		for i := range spans {
			keep(spans[i].Link)
			keep(spans[i].ImageSrc)
		}
	}
	keep(b.ImageSrc)
	keep(b.ImagePoster)
	visit(b.Spans)
	if b.Table != nil {
		for _, row := range b.Table.Rows {
			for i := range row {
				visit(row[i].Spans)
			}
		}
	}
}
