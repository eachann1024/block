package markdown

import (
	"slices"
	"strings"

	"block/internal/files"
	"block/internal/model"
)

// The exporter already depends on files. Register the editor's parser here
// so relocation can use its block boundaries without a reverse import.
func init() {
	files.RegisterRelocationParser(parseRelocationSource)
}

// A quote or list can merge multiple independent inline parses into one
// rendered block. Record groups before that merge, only for relocation.
type inlineSource struct {
	groups, listFences map[int]int
	quoteBodies        map[int]int
	original           []int
	htmlLists          map[model.BlockID]listSource
}

// Offsets come from the same successful inline parses that produce spans.
// Nested Markdown labels inherit the base offset, but image alt text does not.
type inlineTarget struct {
	start, end  int
	html, angle bool
	wiki        string
	wikiBytes   int
}

// Only a link that contributes to a rendered span is eligible. In
// particular, empty or shadowed anchors can share a URL with live links.
type inlineTargets struct {
	wikiRaw          string
	wikiSyntax       []byte
	wikiEncoded      []wikiEncoding
	wikiFrom, wikiTo int
	pending          map[int]inlineTarget
	live             []inlineTarget
}

func (targets *inlineTargets) emit(opener int) {
	if targets == nil {
		return
	}
	if t, ok := targets.pending[opener]; ok {
		targets.live = append(targets.live, t)
		delete(targets.pending, opener)
	}
}

func (h *refScanHooks) target(opener int, t inlineTarget) {
	if h != nil && h.targets != nil && t.start < t.end {
		t.start += h.base
		t.end += h.base
		if h.targets.pending == nil {
			h.targets.pending = make(map[int]inlineTarget)
		}
		h.targets.pending[h.base+opener] = t
	}
}

type wikiEncoding struct {
	start, end int
	text       string
}

// Keep the editor's source offsets even when a text token decodes to a
// different number of bytes. Only literal brackets can delimit a link.
// A gap between emitted tokens (markup, code, image, etc.) ends the run.
func (targets *inlineTargets) wikiText(tok *inlineTok, text string) {
	src := targets.wikiRaw[tok.srcStart:tok.srcEnd]
	// Unknown tags can be emitted verbatim, including their attributes.
	if len(src) > 1 && src[0] == '<' {
		return
	}
	if targets.wikiTo != tok.srcStart {
		targets.flushWiki()
		targets.wikiFrom = tok.srcStart
	}
	if src != text {
		if len(src) < 2 || (src[0] != '&' && src[0] != '\\') || strings.ContainsAny(text, "\r\n") {
			return
		}
		if targets.wikiSyntax == nil {
			targets.wikiSyntax = []byte(targets.wikiRaw)
		}
		// Shield escaped brackets and numeric entities' '#' from the Wiki
		// grammar. A decoded alias or anchor separator begins at the token.
		for i := tok.srcStart; i < tok.srcEnd; i++ {
			targets.wikiSyntax[i] = 'x'
		}
		if text == "|" || text == "#" {
			targets.wikiSyntax[tok.srcStart] = text[0]
		}
		targets.wikiEncoded = append(targets.wikiEncoded, wikiEncoding{tok.srcStart, tok.srcEnd, text})
	}
	targets.wikiTo = tok.srcEnd
}

func (targets *inlineTargets) flushWiki() {
	from, to := targets.wikiFrom, targets.wikiTo
	if from >= to {
		return
	}
	syntax := targets.wikiRaw[from:to]
	if targets.wikiSyntax != nil {
		syntax = string(targets.wikiSyntax[from:to])
	}
	encoded := targets.wikiEncoded
	files.WalkWikiLinks(syntax, func(start, end int) {
		// Validate the whole link against the copied item fragment, then
		// expose only the path for rewriting. Leave the suffix byte-exact.
		left, right := start+2, end-2
		if i := strings.IndexAny(syntax[left:right], "#|"); i >= 0 {
			right = left + i
		}
		left += from
		right += from
		source := targets.wikiRaw[left:right]
		path := source
		var decoded strings.Builder
		pos := left
		for len(encoded) > 0 && encoded[0].start < right {
			e := encoded[0]
			encoded = encoded[1:]
			if e.start < left {
				continue
			}
			decoded.WriteString(targets.wikiRaw[pos:e.start])
			decoded.WriteString(e.text)
			pos = e.end
		}
		if pos != left {
			decoded.WriteString(targets.wikiRaw[pos:right])
			path = decoded.String()
			// Reuse source spellings only when path components map one-to-one.
			if strings.Count(path, "/") != strings.Count(source, "/") {
				return
			}
		}
		if strings.TrimSpace(path) == "" || strings.ContainsAny(path, "[]\r\n\x00") {
			return
		}
		targets.live = append(targets.live, inlineTarget{start: from + start, end: from + end, wiki: path, wikiBytes: right - left})
	})
	targets.wikiEncoded = targets.wikiEncoded[:0]
}

// The list importer removes structural tags, including checkbox inputs,
// and inserts paragraph breaks. Only map bytes it actually copied.
type listFragment struct{ from, to, offset int }
type listItemSource []listFragment

func (m *listItemSource) copy(at, from, to int) {
	if n := len(*m); n > 0 {
		last := &(*m)[n-1]
		if last.to == at && last.offset+at == from {
			last.to += to - from
			return
		}
	}
	*m = append(*m, listFragment{at, at + to - from, from - at})
}

type listSource struct {
	first, last int
	raw         string
	targets     []inlineTarget
	ambiguous   bool
}

func (list *listSource) parseItem(parts listItemSource, body, raw string, defs map[string]refDef, used map[string]bool) []model.Span {
	var found inlineTargets
	if strings.Contains(raw, "[[") {
		found.wikiRaw = raw
	}
	spans := parseInlineWithDefsAndHooks(raw, defs, &refScanHooks{used: used, targets: &found})
	found.flushWiki()
	// An outer Markdown link is recognized before its label's images.
	slices.SortFunc(found.live, func(a, b inlineTarget) int { return a.start - b.start })
	base := strings.Index(body, raw)
	for _, t := range found.live {
		if t.html {
			value := raw[t.start:t.end]
			trimmed := strings.TrimSpace(value)
			if trimmed == "" {
				continue
			}
			t.start += strings.Index(value, trimmed)
			t.end = t.start + len(trimmed)
		}
		t.start += base
		t.end += base
		for len(parts) > 0 && parts[0].to <= t.start {
			parts = parts[1:]
		}
		if len(parts) == 0 || t.start < parts[0].from || t.end > parts[0].to {
			list.ambiguous = true
			continue
		}
		t.start += parts[0].offset
		t.end += parts[0].offset
		list.targets = append(list.targets, t)
	}
	return spans
}

// Project list-relative targets back through indentation, quote prefixes,
// BOM, CRLF and raw-block guards. Never search by destination value.
func (list listSource) project(raw string, original []int) ([]files.RelocationTarget, bool) {
	out := make([]files.RelocationTarget, 0, len(list.targets))
	line, physical := list.first, list.first
	if original != nil {
		physical = original[line-1]
	}
	pos, offset := 0, 0
	for row := range strings.Lines(raw) {
		if len(list.targets) == 0 || line > list.last || offset > len(list.raw) {
			break
		}
		if original == nil || original[line-1] == physical {
			body, _, _ := strings.Cut(list.raw[offset:], "\n")
			content := trimLineEnding(body)
			actual := trimLineEnding(row)
			matches := strings.HasSuffix(actual, content)
			for len(list.targets) > 0 && list.targets[0].start < offset+len(body)+1 {
				t := list.targets[0]
				list.targets = list.targets[1:]
				if t.start < offset || t.end > offset+len(content) || !matches {
					list.ambiguous = true
					continue
				}
				delta := pos + len(actual) - len(content) - offset
				if t.wiki != "" {
					t.start += 2
					t.end = t.start + t.wikiBytes
				}
				out = append(out, files.RelocationTarget{Start: delta + t.start, End: delta + t.end, HTML: t.html, Angle: t.angle, Wiki: t.wiki})
			}
			offset += len(body) + 1
			line++
		}
		pos += len(row)
		physical++
	}
	return out, !list.ambiguous && len(list.targets) == 0
}

func (s *inlineSource) group(first, count int) {
	if s == nil || count < 2 {
		return
	}
	if s.groups == nil {
		s.groups = make(map[int]int)
	}
	s.groups[first] = first + count - 1
}

// A quote marker on a continuation line is not the end of an HTML tag.
// Keep the body length after the parser strips its prefix. Nested quotes
// replace the outer length, even when a list has also removed indentation.
func (s *inlineSource) recordQuote(first int, inner []string) {
	if s.quoteBodies == nil {
		s.quoteBodies = make(map[int]int)
	}
	for i, body := range inner {
		s.quoteBodies[first+i] = len(body)
	}
}

func (s *inlineSource) quoteStarts(src string) map[int]int {
	if len(s.quoteBodies) == 0 {
		return nil
	}
	starts := make(map[int]int, len(s.quoteBodies))
	line, pos, decoded := 1, 0, 1
	for row := range strings.Lines(src) {
		if s.original == nil || decoded <= len(s.original) && s.original[decoded-1] == line {
			if n, ok := s.quoteBodies[decoded]; ok {
				if prefix := len(trimLineEnding(row)) - n; prefix > 0 {
					starts[pos] = pos + prefix
				}
			}
			decoded++
		}
		pos += len(row)
		line++
	}
	return starts
}

func parseRelocationSource(src string) files.RelocationSource {
	var original []int
	decoded := strings.TrimPrefix(decodeRawBlockGuardWithLines(src, &original), "\uFEFF")
	var source inlineSource
	blocks, _, _, _ := parseBlocksAndRefDefs(decoded, nil, false, &source)
	source.original = original
	var lists map[model.BlockID]files.ListTargets
	if len(source.htmlLists) > 0 {
		lists = make(map[model.BlockID]files.ListTargets, len(source.htmlLists))
	}
	for i := range blocks {
		// Several HTML list items may share a physical line. Scan the
		// original list once, using only the parsed destinations.
		if list, ok := source.htmlLists[blocks[i].ID]; ok {
			blocks[i].SourceLine, blocks[i].SourceEndLine = list.first, list.last
			blocks[i].CleanSource = list.raw
			lists[blocks[i].ID] = func(raw string) ([]files.RelocationTarget, bool) { return list.project(raw, original) }
		}
		if i == 0 {
			continue
		}
		parent, code := &blocks[i-1], &blocks[i]
		if last, ok := source.listFences[parent.SourceLine]; ok && parent.Kind.IsList() && code.Kind == model.BlockCode {
			// Protect the opener and exactly the lines consumed by parseListItem.
			// The editor may assign an empty child a synthetic display line.
			parent.CleanSource = ""
			code.SourceLine, code.SourceEndLine = parent.SourceLine, last
		}
	}
	return files.RelocationSource{Blocks: blocks, OriginalLines: original, InlineBreaks: source.breaks, QuoteStarts: source.quoteStarts(src), HTMLLists: lists}
}

func (s *inlineSource) breaks(b *model.Block, raw string) []int {
	if b.Kind == model.BlockRawHTML {
		return nil
	}
	var cuts []int
	add := func(n int) {
		if n > 0 && n < len(raw) && (len(cuts) == 0 || n > cuts[len(cuts)-1]) {
			cuts = append(cuts, n)
		}
	}
	if b.Table != nil && b.Table.WasHTML {
		// Each cell is a separate inline parse and can span several lines.
		_, ok := parseHTMLTableCells(raw, nil, nil, func(_, _, start, end int) {
			add(start)
			add(end)
		})
		if !ok {
			return nil
		}
		return cuts
	}
	// The editor parses ordinary quote lines separately, but a nested
	// HTML paragraph or the first paragraph of a list item in one call.
	line, end, pos := b.SourceLine, 0, 0
	rowNumber := line
	if s.original != nil {
		rowNumber = s.original[line-1]
	}
	for row := range strings.Lines(raw) {
		if b.Table != nil {
			walkPipeCells(row, func(_, _, right int) { add(pos + right) })
		}
		pos += len(row)
		if s.original == nil || line <= b.SourceEndLine && s.original[line-1] == rowNumber {
			end = max(end, s.groups[line])
			if line >= end {
				add(pos)
			}
			line++
		}
		rowNumber++
	}
	return cuts
}
