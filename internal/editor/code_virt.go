package editor

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	codeVirtLineThreshold = 60
	codeVirtChunkLines    = 40
	codeInputWindowLines  = 1024
)

type codeInputBuffer struct {
	text         string
	buffer       *ui.TextBuffer
	synced       bool
	scroll       ui.ScrollState
	window       bool
	top, bottom  float32
	lines        ui.TextLines
	id           model.BlockID
	indexed      string
	starts       []int
	caret        int
	pin          bool
	pinY         float32
	revealPasses int
	revealAt     time.Time
}

// Binding a new string drops every native line layout. For a small
// document-side edit, replace just the changed runes and keep both ends
// of the control's selection. The caller must not echo the change back
// into the document's undo stack.
func syncCodeArea(c *ui.Context, draft *string, before string) (ui.Element, bool) {
	want := *draft
	if before == "" || before == want || len(want) < 8192 ||
		!utf8.ValidString(before) || !utf8.ValidString(want) || strings.Contains(want, "\r") {
		return ui.TextAreaBase(c, draft), false
	}
	lo, suffix, part := editWindow(before, want, -1)
	end := utf8.RuneCountInString(before) - suffix
	if len(part) > 2048 || end-lo > 2048 {
		return ui.TextAreaBase(c, draft), false
	}
	*draft = before
	area := ui.TextAreaBase(c, draft)
	area.Changed()
	anchor, caret := area.TextAnchorCaret()
	if *draft != before {
		// A native callback raced the new binding. As with TextAreaBase,
		// the updated document takes precedence over a stale native value.
		lo, end, part = 0, utf8.RuneCountInString(*draft), want
	}
	// The control retains the inserted text for local undo.
	area.ReplaceText(lo, end, strings.Clone(part)).SetTextSelection(anchor, caret)
	return area, true
}

// Native caret queries repeatedly translate UTF-16 offsets within a line.
// ASCII offsets are already direct, and a rope slice per paragraph costs
// more on ordinary multiline code. Keep the choice until the
// card unmounts. Undo also asks for focus and must not reset the editor.
func codeTextArea(c *ui.Context, card ui.Element, draft *string, restoring bool) (ui.Element, *codeInputBuffer) {
	state := ui.Local(card, "code-buffer", func() codeInputBuffer {
		if len(*draft) >= 32*1024 && strings.Count(*draft, "\n") <= 4 {
			for line := range strings.SplitSeq(*draft, "\n") {
				if len(line) >= 32*1024 && utf8.RuneCountInString(line) < len(line) {
					return codeInputBuffer{text: *draft, buffer: ui.NewTextBuffer(*draft)}
				}
			}
		}
		return codeInputBuffer{}
	})
	if state.buffer == nil {
		before := state.text
		if restoring {
			// Restoring focus or a selection also restores native scrolling.
			before = ""
		}
		area, synced := syncCodeArea(c, draft, before)
		state.synced = synced
		state.text = ""
		return area, state
	}
	// Reconcile document edits (undo, Tab, remote updates) before the
	// control consumes native changes. Avoid flattening on unchanged frames.
	if state.text != *draft {
		state.buffer.Set(*draft)
		state.text = *draft
	}
	area := ui.TextAreaBufferBase(c, state.buffer)
	if area.Changed() {
		state.text = state.buffer.String()
		*draft = state.text
	}
	return area, state
}

// Inside a clipped area, relaying out wrapped lines can shift the native
// scroll anchor. Keep full binding for those layouts. Fallback fonts can
// make a single row slightly taller than the nominal line height.
func codeLinesStable(lines *ui.TextLines, h, lineH float32) bool {
	if lines.Height() <= h {
		return true
	}
	var y float32
	for i := 1; i <= lines.Count(); i++ {
		next := lines.Top(i)
		if next-y > lineH*1.5 {
			return false
		}
		y = next
	}
	return true
}

func codeLineRuneStarts(dst []int, text string) []int {
	off := 0
	for line := range strings.SplitSeq(text, "\n") {
		dst = append(dst, off)
		off += utf8.RuneCountInString(line) + 1
	}
	return dst
}

func (st *codeInputBuffer) lineStarts(code string) []int {
	if st.indexed != code {
		st.indexed = code
		st.starts = codeLineRuneStarts(st.starts[:0], code)
	}
	return st.starts
}

// Share the native paragraph heights with search and keyboard navigation.
func (st *codeInputBuffer) lineTop(code string, offset int) float32 {
	starts := st.lineStarts(code)
	row := sort.Search(len(starts), func(i int) bool { return starts[i] > offset }) - 1
	return st.lines.Top(row)
}

// Keep tokenizing the whole source, including multiline strings and comments.
// Only colors are sent to the native input: offscreen runs cannot change layout.
func (s *Session) visibleCodeColors(c *ui.Context, ta ui.Element, state *codeInputBuffer, code string, ranges []ui.TextRange, lineH float32, syncSel bool) []ui.TextRange {
	if len(ranges) < 512 || s.embedded || s.notePreview || ta.Composing() {
		return ranges
	}
	_, h := c.Size()
	if state.window {
		// The colors don't affect wrapping. Include an extra screen for a
		// resize or an estimated height settling during layout.
		starts := state.lineStarts(code)
		if len(starts) != state.lines.Count() || len(starts) == 0 || syncSel {
			return ranges
		}
		lo := starts[state.lines.At(state.top-h)]
		if next := state.lines.At(state.bottom+h) + 1; next < len(starts) {
			ranges = ranges[:sort.Search(len(ranges), func(i int) bool { return ranges[i].Start >= starts[next] })]
		}
		return ranges[sort.Search(len(ranges), func(i int) bool { return ranges[i].End > lo }):]
	}
	if s.bodyScroll.Y > h || s.bodyScroll.Scrolling() || s.jump.pending {
		return ranges
	}
	_, caret := ta.TextAnchorCaret()
	if syncSel {
		caret = s.selHead.Offset
	}
	// A wrapped area may have its own scrollbar. Allow for its entire
	// scroll range unless we're resetting the caret to the first line.
	bottom := s.bodyScroll.Y + 2*h
	if !syncSel || caret != 0 {
		var lines ui.TextLines
		ta.TrackLines(&lines)
		if ta.Bounds().H <= 0 {
			return ranges
		}
		bottom += max(0, lines.Height()-ta.Bounds().H)
	}
	// Two windows of hard lines cover wrapping and a pending scroll.
	end := 0
	for range int(bottom/lineH) + 2 {
		i := strings.IndexByte(code[end:], '\n')
		if i < 0 {
			return ranges
		}
		end += i + 1
	}
	limit := utf8.RuneCountInString(code[:end])
	if caret >= limit {
		return ranges
	}
	return ranges[:sort.Search(len(ranges), func(i int) bool { return ranges[i].Start >= limit })]
}

// A native text area measures every paragraph inside its own bounds, even
// when the document clips almost all of it. On entry at the beginning,
// reserve the full height but grow the measured area a few screens per
// frame. The same native editor owns the entire string and its selection.
func (s *Session) mountCodeInput(c *ui.Context, ta ui.Element, lines *ui.TextLines, code string, lineH, full float32, syncSel bool) float32 {
	if lines.Count() < 512 {
		return full
	}
	type mount struct {
		next   time.Time
		height float32
		done   bool
	}
	m := ui.Local(ta, "code-mount", func() mount {
		return mount{done: !syncSel || s.selHead.Offset != 0 || s.embedded || s.notePreview || ta.Bounds().H > 0}
	})
	if m.done {
		return full
	}
	_, windowH := c.Size()
	anchor, caret := ta.TextAnchorCaret()
	if syncSel {
		anchor, caret = s.selAnchor.Offset, s.selHead.Offset
	}
	// A jump or a selection needs the original scroll extent immediately.
	// Allow typing at the beginning, but never follow a long wrapped line
	// beyond the part of the input that has been laid out.
	line, _, _ := strings.Cut(code, "\n")
	if s.jump.pending || s.bodyScroll.Scrolling() || s.bodyScroll.Y > windowH || ta.Composing() ||
		s.hasNonEmptySelection() || anchor != caret || caret > 64 || caret > 0 && caret > utf8.RuneCountInString(line) {
		m.done = true
		return full
	}
	now := c.Now()
	if !now.Before(m.next) {
		m.height += max(192*lineH, 2*windowH)
		m.next = now.Add(7 * time.Millisecond)
	}
	m.height = max(m.height, 2*windowH)
	if m.height >= full {
		m.done = true
		return full
	}
	c.After(m.next.Sub(now))
	ta.Margin(0, 0, full-m.height, 0).Scrollbars(false)
	ta.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll {
			return false
		}
		m.done = true
		// The temporary height must not trap a wheel event meant for the
		// page. Match the native double-precision sum at fractional zoom.
		fits := lines.Height() <= full && float64(lines.Count())*float64(lineH) <= float64(full)
		return fits && s.ForwardDocumentScroll(ev)
	})
	return m.height
}

// Preserve the clicked line when a chunked preview becomes one native
// buffer. Its initial line height is provisional, and fallback fonts and
// wrapping can change the height estimate as the editor lays out a band.
func (s *Session) previewLineY(id model.BlockID, code string, offset int) (float32, bool) {
	st := s.codeVirtCache[id]
	if st == nil || st.code != code || len(st.chunks) == 0 {
		return 0, false
	}
	ch := &st.chunks[st.chunkIndexForRune(offset)]
	if !ch.painted || ch.lay == nil {
		return 0, false
	}
	start := 0
	if ch.lineStarts == nil {
		ch.lineStarts = codeLineRuneStarts(nil, ch.text)
	}
	for _, off := range ch.lineStarts {
		if ch.startRune+off > offset {
			break
		}
		start = off
	}
	y := ch.lay.Caret(utf8RuneToUTF16(ch.text, start)).Y
	return s.docToWinRect(ui.Rect{Y: ch.docY + y}).Y, true
}

func (s *Session) followCodeCaret(c *ui.Context, ta ui.Element, state *codeInputBuffer, code string, lineH, y float32, syncSel bool) {
	a, caret := ta.TextAnchorCaret()
	if syncSel {
		a, caret = s.selAnchor.Offset, s.selHead.Offset
	}
	if !state.window && syncSel && s.focusPreventScroll && a == caret {
		state.pinY, state.pin = s.previewLineY(state.id, code, caret)
		if state.pin {
			state.revealPasses = maxJumpSettles
			state.revealAt = c.Now()
		}
	} else if state.window && a == caret && state.caret != caret {
		state.pin = false
		state.revealPasses = maxJumpSettles
		state.revealAt = c.Now()
	}
	state.caret = caret
	if a != caret {
		state.caret = -1
	}
	if a != caret || s.pointerHeld || s.jump.pending || s.lastScrollInputAt.After(state.revealAt) {
		state.revealPasses = 0
	}
	if state.revealPasses == 0 || !state.window || ta.Bounds().H <= 0 || s.scrollRect.H <= 0 || !ta.Focused() {
		return
	}
	// Layout can run multiple passes at the same frame time.
	if c.Now().After(state.revealAt) {
		state.revealPasses--
		state.revealAt = c.Now()
	}
	y += state.lineTop(code, caret)
	dst := clampFloat32(y, s.scrollRect.Y, s.scrollRect.Y+max(0, s.scrollRect.H-lineH))
	if state.pin {
		dst = state.pinY
	}
	if math.Abs(float64(y-dst)) > .5 {
		next := clampFloat32(s.bodyScroll.Y+y-dst, 0, s.bodyScroll.MaxY)
		if next != s.bodyScroll.Y {
			s.shiftScrollAnchors(next - s.bodyScroll.Y)
			c.Invalidate()
		}
	} else if !state.pin {
		state.revealPasses = 0
	}
}

// The native input walks every paragraph within its own bounds, including
// those clipped by the page. Give it just the visible band and retain the
// full document geometry with margins. Keep one continuous editable buffer.
func (s *Session) windowCodeInput(c *ui.Context, ta ui.Element, state *codeInputBuffer, lines *ui.TextLines, code string, lineH, full float32, syncSel bool, overlay func(*ui.Painter, ui.Rect)) bool {
	_, h := c.Size()
	r, ok := s.blockTextRect(state.id)
	if !ok || h <= 0 || full <= h*4 {
		return false
	}
	state.lines = *lines
	s.followCodeCaret(c, ta, state, code, lineH, r.Y, syncSel)
	// Keep the native viewport still for short wheel movements. Its
	// internal scroll and top margin cancel in page coordinates.
	top, bottom := state.top, state.bottom
	if !state.window || bottom > full || bottom-top < h*1.5 ||
		top > 0 && r.Y+top > -h/4 || bottom < full && r.Y+bottom < 1.25*h {
		top = clampFloat32(-r.Y-h/2, 0, full-2*h)
		bottom = min(full, top+2*h)
	}
	state.window = true
	state.scroll.Y = top
	state.top, state.bottom = top, bottom
	s.frameCodeInput = state
	ta.Margin(top, 0, full-bottom, 0).Height(bottom - top).Scrollbars(false).TrackScroll(&state.scroll)
	ta.DrawOver(func(p *ui.Painter, r ui.Rect) {
		r.Y -= top
		r.H = full
		overlay(p, r)
		if math.Abs(float64(max(lineH*float32(lines.Count()), lines.Height())-full)) > .5 || math.Abs(float64(state.scroll.Y-top)) > .5 {
			c.Invalidate()
		}
	})
	return true
}

func (state *codeInputBuffer) stopWindow(ta ui.Element) {
	if state.window {
		state.window = false
		state.revealPasses = 0
		state.lines = ui.TextLines{}
		state.indexed, state.starts = "", nil
		state.top, state.bottom = 0, 0
		state.scroll.Y = 0
		ta.TrackScroll(&state.scroll)
	}
}

// Lines measures the whole wrapped string in addition to laying out the
// editable paragraphs. On long blocks use the text area's own measurements
// instead. Very long editable blocks share the page's scroll range so
// tall fallback fonts and wrapped lines can't hide the tail inside the input.
func (s *Session) sizeCodeInput(c *ui.Context, ta ui.Element, state *codeInputBuffer, code string, lineH float32, syncSel bool, overlay func(*ui.Painter, ui.Rect)) {
	count := strings.Count(code, "\n") + 1
	limit := max(500, count+9)
	long := count >= codeInputWindowLines && !s.embedded && !s.notePreview
	// On focus and selection restore the area reports a provisional height.
	// Use the full initial measurement so focus scrolls to the right place.
	if count < codeVirtLineThreshold && (len(code) < 8192 || syncSel || !ta.Focused()) {
		state.stopWindow(ta)
		ta.Lines(1, limit).DrawOver(overlay)
		return
	}
	var lines ui.TextLines
	ta.Lines(0, 0).TrackLines(&lines)
	height := func() float32 {
		if long {
			return max(float32(count)*lineH, lines.Height())
		}
		return clampFloat32(lines.Height(), float32(count)*lineH, float32(limit)*lineH)
	}
	h := height()
	if long && s.windowCodeInput(c, ta, state, &lines, code, lineH, h, syncSel, overlay) {
		state.text = code
		return
	}
	state.stopWindow(ta)
	drawn := s.mountCodeInput(c, ta, &lines, code, lineH, h, syncSel)
	retain := drawn == h && state.buffer == nil && count >= codeVirtLineThreshold && len(code) >= 8192 && !ta.Composing()
	ta.Height(drawn)
	ta.DrawOver(func(p *ui.Painter, r ui.Rect) {
		r.H += h - drawn
		overlay(p, r)
		if height() != h {
			c.Invalidate()
		} else if retain && codeLinesStable(&lines, h, lineH) {
			state.text = code
		}
	})
}

type codeVirtChunk struct {
	startLine    int
	endLine      int // exclusive
	startByte    int
	endByte      int // exclusive (excludes trailing '\n' separator)
	startRune    int
	endRune      int // exclusive of trailing '\n'
	text         string
	withBreak    string // The separator occupies selection space but no extra visible row.
	spans        []ui.Span
	spansReady   bool
	measuredH    float32
	docY         float32
	painted      bool
	lay          *ui.TextLayout
	layW         float32
	layFont      string
	layFontSz    float32
	layEpoch     uint64
	selLo, selHi int
	selRects     []ui.Rect
	find         *codeChunkFind
	lineStarts   []int
}

type codeVirtState struct {
	code    string
	canon   string
	dark    bool
	colors  syntaxColorKey
	langGen uint64
	lines   int
	runes   int
	active  bool
	mounted []int
	chunks  []codeVirtChunk
	heights virtHeightIndex
}

func (s *Session) activeCodeView(b *model.Block) *codeVirtState {
	if st := s.codeVirtCache[b.ID]; st != nil && st.active && st.code == b.Code {
		return st
	}
	return nil
}

func (s *Session) codeChunkRect(ch *codeVirtChunk, block ui.Rect) ui.Rect {
	block.Y = s.docToWinRect(ui.Rect{Y: ch.docY}).Y
	block.H = ch.measuredH
	return block
}

func (s *Session) shouldVirtualizeReadOnlyCode(b *model.Block) bool {
	if (s.embedded && !s.readOnly) || b == nil || len(b.Code) < 256 {
		return false
	}
	if bui.IsProbeEnabled() && !forceVirtInTests {
		return false
	}
	return countNewlinesAtLeast(b.Code, codeVirtLineThreshold)
}

func countNewlinesAtLeast(s string, target int) bool {
	if target <= 0 {
		return true
	}
	count := 0
	for i := 0; i < len(s); {
		nl := strings.IndexByte(s[i:], '\n')
		if nl < 0 {
			return false
		}
		count++
		if count >= target {
			return true
		}
		i += nl + 1
	}
	return false
}

func (s *Session) ensureCodeVirtState(id model.BlockID, code, canon string, dark bool) *codeVirtState {
	if s.codeVirtCache == nil {
		s.codeVirtCache = make(map[model.BlockID]*codeVirtState)
	}
	synPal := syntaxPalette(dark)
	colors := syntaxColorKey{syn: synPal.Syntax(), add: synPal.DiffAddFG, del: synPal.DiffDelFG}
	langGen := languageGeneration()

	if st, ok := s.codeVirtCache[id]; ok && st.code == code && st.canon == canon && st.dark == dark && st.colors == colors && st.langGen == langGen {
		return st
	}

	chunks, lineIdx, runePos := splitCodeChunks(code)
	st := &codeVirtState{
		code:    code,
		canon:   canon,
		dark:    dark,
		colors:  colors,
		langGen: langGen,
		lines:   lineIdx,
		runes:   runePos,
		chunks:  chunks,
	}
	s.codeVirtCache[id] = st
	return st
}

func splitCodeChunks(code string) ([]codeVirtChunk, int, int) {
	var chunks []codeVirtChunk
	lineIdx := 0
	bytePos := 0
	runePos := 0
	n := len(code)
	for bytePos <= n {
		chunkStartLine := lineIdx
		chunkStartByte := bytePos
		chunkStartRune := runePos
		linesInChunk := 0
		chunkEndByte := bytePos
		chunkEndRune := runePos

		for linesInChunk < codeVirtChunkLines {
			nl := strings.IndexByte(code[bytePos:], '\n')
			if nl < 0 {
				seg := code[bytePos:]
				runePos += utf8.RuneCountInString(seg)
				bytePos = n
				chunkEndByte = n
				chunkEndRune = runePos
				lineIdx++
				linesInChunk++
				break
			}
			seg := code[bytePos : bytePos+nl]
			runePos += utf8.RuneCountInString(seg)
			chunkEndByte = bytePos + nl
			chunkEndRune = runePos
			// Consume '\n'
			bytePos += nl + 1
			runePos++
			lineIdx++
			linesInChunk++
			if bytePos >= n {
				break
			}
		}

		chunks = append(chunks, codeVirtChunk{
			startLine: chunkStartLine,
			endLine:   chunkStartLine + linesInChunk,
			startByte: chunkStartByte,
			endByte:   chunkEndByte,
			startRune: chunkStartRune,
			endRune:   chunkEndRune,
			text:      code[chunkStartByte:chunkEndByte],
			withBreak: code[chunkStartByte:bytePos],
		})
		if bytePos >= n {
			break
		}
	}

	return chunks, lineIdx, runePos
}

type codeSelectionPart struct {
	layout *ui.TextLayout
	rows   []ui.TextLine
}

type codeSelectionCache struct {
	chunks []codeVirtChunk
	parts  map[string]codeSelectionPart
	lo, hi int
	rects  []ui.Rect
}

// A scrolled native input estimates the heights of untouched lines. Use
// its actual coordinates for the lines it is showing, for both the
// selection fill and the toolbar, without shaping everything above them.
func (st *codeInputBuffer) selectedRows(chunks []codeVirtChunk, font ui.Font, width float32, lo, hi int) []ui.Rect {
	first, last := st.lines.At(st.top), st.lines.At(st.bottom)
	var rects []ui.Rect
	for i := first / codeVirtChunkLines; i < len(chunks) && chunks[i].startLine <= last; i++ {
		ch := &chunks[i]
		row, start := ch.startLine, ch.startRune
		for line := range strings.SplitAfterSeq(ch.withBreak, "\n") {
			if row > last || start >= hi {
				return rects
			}
			end := start + utf8.RuneCountInString(line)
			if row >= first && end > lo {
				layout := ui.ShapeText(line, font, width)
				sel := ui.TextInputRange{Start: utf8RuneToUTF16(line, max(0, lo-start)), End: utf8RuneToUTF16(line, min(hi, end)-start)}
				y := st.lines.Top(row)
				for _, r := range layout.SelectionRects(sel) {
					r.Y += y
					rects = append(rects, r)
				}
			}
			start = end
			row++
		}
	}
	return rects
}

// The native editor and its toolbar need the same selection geometry.
// Break at hard lines so typing doesn't invalidate unrelated paragraphs.
// Only retain parts still present in the current text.
func (s *Session) codeSelectionRects(id model.BlockID, text, family string, size, width float32, lo, hi int) []ui.Rect {
	e := s.textLayoutCache[id]
	epoch := theme.FontEpoch()
	match := !e.rich && e.fontFamily == family && e.fontSize == size && e.width == width && e.fontEpoch == epoch
	same := match && e.text == text
	input := s.frameCodeInput
	window := input != nil && input.id == id && input.text == text
	if !window && (same && e.layout != nil || len(text) < 8192 || !countNewlinesAtLeast(text, codeVirtLineThreshold)) {
		lay := s.cachedShapeBlock(id, text, nil, 0, family, size, theme.WeightRegular, 1.5, width, false)
		if lay == nil {
			return nil
		}
		return lay.SelectionRects(ui.TextInputRange{Start: utf8RuneToUTF16(text, lo), End: utf8RuneToUTF16(text, hi)})
	}
	cache := e.code
	if !same || cache == nil {
		chunks, _, _ := splitCodeChunks(text)
		next := &codeSelectionCache{chunks: chunks, parts: make(map[string]codeSelectionPart)}
		if match && cache != nil {
			for i := range chunks {
				key := chunks[i].withBreak
				if part, ok := cache.parts[key]; ok {
					next.parts[key] = part
				}
			}
		}
		cache = next
		if s.textLayoutCache == nil {
			s.textLayoutCache = make(map[model.BlockID]cachedBlockLayout)
		}
		s.textLayoutCache[id] = cachedBlockLayout{text: text, fontFamily: family, fontSize: size, width: width, fontEpoch: epoch, code: cache}
	}
	font := ui.Font{Family: family, Size: size, Weight: theme.WeightRegular, LineHeight: 1.5}
	if window {
		return input.selectedRows(cache.chunks, font, width, lo, hi)
	}
	if cache.lo == lo && cache.hi == hi {
		return cache.rects
	}
	var y float32
	var rects []ui.Rect
	for i := range cache.chunks {
		ch := &cache.chunks[i]
		if ch.startRune >= hi {
			break
		}
		part, ok := cache.parts[ch.withBreak]
		if !ok {
			// A retained layout must not pin an earlier version of the block.
			lay := ui.ShapeText(strings.Clone(ch.withBreak), font, width)
			rows := lay.Lines()
			if strings.HasSuffix(ch.withBreak, "\n") && len(rows) > 0 {
				rows = rows[:len(rows)-1]
			}
			part = codeSelectionPart{layout: lay, rows: rows}
			cache.parts[ch.withBreak] = part
		}
		ch.lay = part.layout
		bands := ch.selectionRects(lo, hi)
		// Sum actual row heights in the same order as a single layout.
		// Adding chunk heights instead drifts at fractional zoom levels.
		for _, row := range part.rows {
			for len(bands) > 0 && bands[0].Y == row.Rect.Y {
				r := bands[0]
				r.Y = y
				rects = append(rects, r)
				bands = bands[1:]
			}
			y += row.Rect.H
		}
	}
	cache.lo, cache.hi, cache.rects = lo, hi, rects
	return rects
}

func (st *codeVirtState) chunkSpans(ci int) []ui.Span {
	ch := &st.chunks[ci]
	if ch.spansReady {
		return ch.spans
	}
	ch.spansReady = true
	if ch.text == "" {
		return nil
	}
	toks := tokenizeCode(ch.text, st.canon)
	ch.spans = codeTokenSpans(ch.text, toks, st.colors)
	return ch.spans
}

// A mounted chunk owns the layout shared by pointer hits, selection and find.
// Geometry survives eviction so revisiting a wrapped chunk keeps its position.
func (ch *codeVirtChunk) layout(width float32, font string, size float32) *ui.TextLayout {
	epoch := theme.FontEpoch()
	if ch.lay == nil || ch.layW != width || ch.layFont != font || ch.layFontSz != size || ch.layEpoch != epoch {
		ch.selRects = nil
		ch.find = nil
		ch.lay = ui.ShapeText(ch.withBreak, ui.Font{Family: font, Size: size, Weight: theme.WeightRegular, LineHeight: 1.5}, width)
		ch.layW, ch.layFont, ch.layFontSz, ch.layEpoch = width, font, size, epoch
	}
	return ch.lay
}

// The toolbar and the painter use the same selection in chunk coordinates.
// Cache it alongside the layout. Scrolling changes only the window origin.
func (ch *codeVirtChunk) selectionRects(lo, hi int) []ui.Rect {
	lo = max(lo-ch.startRune, 0)
	hi = min(hi-ch.startRune, ch.endRune-ch.startRune+1)
	if ch.lay == nil || hi <= lo {
		return nil
	}
	if ch.selRects == nil || ch.selLo != lo || ch.selHi != hi {
		ch.selLo, ch.selHi = lo, hi
		ch.selRects = ch.lay.SelectionRects(ui.TextInputRange{Start: utf8RuneToUTF16(ch.withBreak, lo), End: utf8RuneToUTF16(ch.withBreak, hi)})
	}
	return ch.selRects
}

func (ch *codeVirtChunk) release() {
	ch.spans, ch.lay, ch.selRects = nil, nil, nil
	ch.find = nil
	ch.lineStarts = nil
	ch.spansReady, ch.painted = false, false
}

func (st *codeVirtState) trim() {
	for _, i := range st.mounted {
		st.chunks[i].release()
	}
	st.mounted = st.mounted[:0]
	st.active = false
}

// The same index serves scrolling, distant selections and jump-to-match.
// A measured chunk retains its height when its text layout is evicted.
func (st *codeVirtState) chunkHeights(lineH float32) *virtHeightIndex {
	h := &st.heights
	if h.n != len(st.chunks) || h.virtSig != lineH {
		h.reset(len(st.chunks), 0, lineH, 0, 0, codeVirtChunkLines*lineH)
		// The default covers every full chunk. A zoom change invalidates
		// old measured heights, including the chunks outside the viewport.
		if last := h.n - 1; last >= 0 {
			ch := &st.chunks[last]
			h.setHeight(last, float32(ch.endLine-ch.startLine)*lineH, false)
		}
	}
	return h
}

func (st *codeVirtState) chunkIndexForRune(runeOff int) int {
	if len(st.chunks) == 0 {
		return -1
	}
	idx := sort.Search(len(st.chunks), func(i int) bool {
		return st.chunks[i].endRune >= runeOff
	})
	if idx >= len(st.chunks) {
		return len(st.chunks) - 1
	}
	return idx
}

func (s *Session) codeVirtRuneOffsetY(id model.BlockID, code string, runeOff int, padTop float32) float32 {
	if input := s.frameCodeInput; input != nil && input.id == id && input.text == code {
		return padTop + input.lineTop(code, runeOff)
	}
	lineH := s.codeFontSize() * 1.5
	if st, ok := s.codeVirtCache[id]; ok && st.code == code && len(st.chunks) > 0 {
		ci := st.chunkIndexForRune(runeOff)
		y := st.chunkHeights(lineH).offsetY(ci)
		ch := &st.chunks[ci]
		if ch.lineStarts == nil {
			ch.lineStarts = codeLineRuneStarts(make([]int, 0, ch.endLine-ch.startLine), ch.text)
		}
		off := max(runeOff-ch.startRune, 0)
		relLine := sort.Search(len(ch.lineStarts), func(i int) bool { return ch.lineStarts[i] > off }) - 1
		return padTop + y + float32(relLine)*lineH
	}
	// Fast O(N) newline count up to runeOff without shaping the whole block.
	lines := 0
	rem := runeOff
	for i := 0; i < len(code) && rem > 0; {
		if code[i] < utf8.RuneSelf {
			if code[i] == '\n' {
				lines++
			}
			i++
			rem--
			continue
		}
		_, sz := utf8.DecodeRuneInString(code[i:])
		i += sz
		rem--
	}
	return padTop + float32(lines)*lineH
}

func (s *Session) renderVirtualizedReadOnlyCode(
	c *ui.Context,
	idx int,
	b *model.Block,
	canon string,
	dark bool,
	cdFont string,
	codeFG ui.Color,
	codeFontSz float32,
	codeMinLineH float32,
	codeSelMinH float32,
	padTop float32,
	peerBands []bui.RichBand,
) {
	id := b.ID
	pal := theme.Ocean()
	st := s.ensureCodeVirtState(id, b.Code, canon, dark)
	numChunks := len(st.chunks)
	if numChunks == 0 {
		return
	}

	lineH := codeFontSz * 1.5
	var relTop, relBot float32
	if s.embedded {
		_, winH := c.Size()
		if winH <= 0 {
			winH = s.viewportHeight
		}
		if winH <= 0 {
			winH = 900
		}
		overscan := max(winH*0.6, 400)
		var blockLocalY float32
		if s.virtIndexActive() {
			blockLocalY = s.virtIndex.flowTop + s.virtIndex.offsetY(idx) + padTop
		}
		cb := s.scrollRect
		if cb.W > 0 && cb.H > 0 {
			localTop := max(-cb.Y, 0)
			localBot := max(winH-cb.Y, 0)
			relTop = localTop - blockLocalY - overscan
			relBot = localBot - blockLocalY + overscan
		} else {
			relTop = -overscan
			relBot = winH + overscan
		}
	} else {
		viewH := s.scrollRect.H
		if viewH <= 0 {
			viewH = s.viewportHeight
		}
		if viewH <= 0 {
			viewH = 640
		}

		var blockDocY float32
		if dr, ok := s.blockDocRects[id]; ok && dr.H > 0 {
			blockDocY = dr.Y + padTop
		} else if s.virtIndexActive() {
			blockDocY = s.virtIndex.flowTop + s.virtIndex.offsetY(idx) - s.virtDebtAt(idx) + padTop
		}

		overscan := max(viewH*0.6, 400)
		relTop = s.bodyScroll.Y - blockDocY - overscan
		relBot = s.bodyScroll.Y + viewH - blockDocY + overscan
	}

	heights := st.chunkHeights(lineH)
	visStart := heights.findIndexAtY(relTop)
	if visStart > 0 && heights.offsetY(visStart) == relTop {
		visStart--
	}
	visEnd := max(visStart, heights.findIndexAtY(relBot))

	// At most three distant chunks are needed outside the visible range.
	jumpChunk, anchorChunk, headChunk := -1, -1, -1
	if s.jump.block == id && s.jump.startRune >= 0 {
		jumpChunk = st.chunkIndexForRune(s.jump.startRune)
	}
	selLo, selHi, _, selOk := s.blockSelectionSpanRange(idx)
	if selOk && selHi > selLo {
		anchorChunk = st.chunkIndexForRune(selLo)
		headChunk = st.chunkIndexForRune(selHi)
	}
	mount := func(i int) bool {
		return (i >= visStart && i <= visEnd) || i == jumpChunk || i == anchorChunk || i == headChunk
	}
	for _, i := range st.mounted {
		if !mount(i) {
			st.chunks[i].release()
		}
	}
	st.mounted = st.mounted[:0]
	st.active = true
	matches, firstMatchIdx := s.findMatchesForBlock(idx)

	wrap := ui.Column(c.Key("code-virt-col")).FillWidth().Cursor(ui.CursorText)
	s.recordBlockTextLayoutBounds(id, wrap)
	wrap.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		s.recordBlockTextWinRect(id, r)
	})
	wrap.Children(func() {
		ci := 0
		for ci < numChunks {
			if !mount(ci) {
				startGap := ci
				ci = numChunks
				for _, next := range [...]int{visStart, jumpChunk, anchorChunk, headChunk} {
					if next > startGap {
						ci = min(ci, next)
					}
				}
				gapH := heights.rangeHeight(startGap, ci)
				if gapH > 0 {
					ui.Box(c.Key(fmt.Sprintf("code-virt-gap-%d", startGap))).FillWidth().Height(gapH)
				}
				continue
			}

			chunkIdx := ci
			ch := &st.chunks[chunkIdx]
			st.mounted = append(st.mounted, chunkIdx)
			spans := st.chunkSpans(chunkIdx)
			var el ui.Element
			if len(spans) == 0 {
				el = ui.Box(c.Key(fmt.Sprintf("code-virt-ch-%d", chunkIdx))).FillWidth().Height(codeMinLineH)
			} else {
				el = ui.RichText(c.Key(fmt.Sprintf("code-virt-ch-%d", chunkIdx)), spans...).PreserveSpaces().
					Font(cdFont).FontSize(codeFontSz).LineHeight(1.5).MinHeight(codeMinLineH).TextColor(codeFG).FillWidth()
			}

			// Highlight search matches and selections that overlap this chunk.
			first := sort.Search(len(matches), func(i int) bool { return matches[i].EndRune > ch.startRune })
			last := first + sort.Search(len(matches)-first, func(i int) bool { return matches[first+i].StartRune >= ch.endRune })
			chunkMatches := matches[first:last]
			hasChunkSel := selOk && selHi > selLo && selHi > ch.startRune && selLo <= ch.endRune
			if len(chunkMatches) > 0 || hasChunkSel || len(peerBands) > 0 {
				chText := ch.text
				chStartRune := ch.startRune
				selFill := pal.EditorSelectionBG()
				matchFill := pal.FindMatch
				activeFill := pal.FindActive
				activeRing := pal.FindRing
				curFind := s.findCurrent
				el.Draw(func(p *ui.Painter, r ui.Rect) {
					if r.W <= 0 || chText == "" {
						return
					}
					lay := st.chunks[chunkIdx].layout(r.W, cdFont, codeFontSz)
					if lay == nil {
						return
					}
					drawCollabCodeBands(p, r, lay, chText, chStartRune, peerBands)
					for _, band := range ch.matchBands(chunkMatches) {
						sr := band.rect
						isCur := firstMatchIdx+first+band.index == curFind
						fill := matchFill
						if isCur {
							fill = activeFill
						}
						h := max(sr.H-1, codeSelMinH)
						rect := ui.Rect{
							X: r.X + sr.X - 1,
							Y: r.Y + sr.Y + (sr.H-h)*0.5,
							W: sr.W + 2,
							H: h,
						}
						p.Fill(rect, fill, theme.RadiusXS)
						if isCur {
							p.Stroke(rect, activeRing, theme.RadiusXS, 1)
						}
					}
					if hasChunkSel {
						for _, sr := range ch.selectionRects(selLo, selHi) {
							h := max(sr.H-1, codeSelMinH)
							p.Fill(ui.Rect{
								X: r.X + sr.X - 2,
								Y: r.Y + sr.Y + (sr.H-h)*0.5,
								W: sr.W + 4,
								H: h,
							}, selFill, theme.RadiusXS)
						}
					}
				})
			}

			el.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				if r.H > 0 {
					heights.setHeight(chunkIdx, r.H, true)
					ch.measuredH = r.H
					ch.docY = s.winToDocRect(r).Y
					ch.painted = true
				}
			})
			ci++
		}
	})
}

type codeMatchBand struct {
	index int
	rect  ui.Rect
}

type codeChunkFind struct {
	matches []findMatch
	bands   []codeMatchBand
}

// Match geometry is local to the retained layout. The active match, colors
// and window position can change every frame without moving these bands.
func (ch *codeVirtChunk) matchBands(matches []findMatch) []codeMatchBand {
	if len(matches) == 0 {
		return nil
	}
	if ch.find != nil && slices.Equal(ch.find.matches, matches) {
		return ch.find.bands
	}
	f := &codeChunkFind{matches: slices.Clone(matches), bands: make([]codeMatchBand, 0, len(matches))}
	// Find results are sorted and disjoint. Convert all their offsets
	// in one pass, even when a word occurs on every line.
	at, units, rest := 0, 0, ch.text
	toUTF16 := func(offset int) int {
		for at < offset {
			r, size := utf8.DecodeRuneInString(rest)
			rest = rest[size:]
			units += utf16.RuneLen(r)
			at++
		}
		return units
	}
	for i, m := range matches {
		lo := max(m.StartRune-ch.startRune, 0)
		hi := min(m.EndRune, ch.endRune) - ch.startRune
		if hi <= lo {
			continue
		}
		r := ui.TextInputRange{Start: toUTF16(lo), End: toUTF16(hi)}
		for _, rect := range ch.lay.SelectionRects(r) {
			f.bands = append(f.bands, codeMatchBand{i, rect})
		}
	}
	ch.find = f
	return f.bands
}
