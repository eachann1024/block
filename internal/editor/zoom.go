package editor

import (
	"strings"

	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
)

func (s *Session) zoom() float32 {
	if s.minimal {
		return 1.0
	}
	z := theme.Zoom()
	if z <= 0 {
		return 1.0
	}
	return z
}

func (s *Session) scale(px float32) float32 {
	return px * s.zoom()
}

func (s *Session) standardWidth() float32 {
	return max(theme.EditorStandardWidth*s.zoom(), s.fullBodyW)
}

// updateFullBodyWidth fixes this frame's full-width body once the canvas width
// is known. It keeps the outline rail's minimum side margin, so the body never
// runs under the rail or the scrollbar. Previews, embeds and quick notes keep
// their own column.
func (s *Session) updateFullBodyWidth() {
	s.fullBodyW = 0
	// Expand only after both controls fit on the left. Otherwise widening
	// the pane past the compact breakpoint would shrink the text column.
	if !theme.FullWidth() || s.compactGutter || s.embedded || s.notePreview || s.minimal || s.viewportWidth <= 0 {
		return
	}
	side := theme.OutlineRailMinLeftMargin + 1
	s.fullBodyW = max(s.viewportWidth-theme.ScrollGutter-2*side-s.leftContentGutter()-s.rightContentInset(), 0)
}

// SetCompactGutter places a single control on each side of narrow text.
func (s *Session) SetCompactGutter(compact bool) {
	s.compactGutter = compact
}

// Keep the controls usable when text zoom exceeds the available margin.
func (s *Session) gutterScale(px float32) float32 {
	z := s.zoom()
	if s.compactGutter && s.viewportWidth > 0 {
		z = min(z, max(1, s.viewportWidth/320))
	}
	return px * z
}

func (s *Session) handleWidth() float32 {
	if s.compactGutter {
		if s.readOnly {
			return s.gutterScale(12)
		}
		return s.gutterScale(24)
	}
	return editorHandleWidth * s.zoom()
}

func (s *Session) rowGap() float32 {
	if s.compactGutter {
		return theme.Space2
	}
	return editorRowGap * s.zoom()
}

func (s *Session) markerWidth() float32 {
	return editorMarkerWidth * s.zoom()
}

func (s *Session) indentStep() float32 {
	step := editorIndentStep * s.zoom()
	if s.compactGutter && s.viewportWidth > 0 {
		// Leave room for the marker and at least one full glyph at depth 12.
		room := s.column.width - s.leftContentGutter() - s.rightContentInset() - s.markerWidth() - s.scale(20)
		step = min(step, max(room/12, 0))
	}
	return step
}

func (s *Session) codeFontSize() float32 {
	return 14 * s.zoom()
}

func (s *Session) tableMetrics() (fontSize, lineHeight, minRowH, minColW, maxColW, padY, padX float32) {
	z := s.zoom()
	return tableCellFontSize * z, tableCellLineHeight * z, tableMinRowHeight * z,
		tableMinColWidth * z, tableMaxColWidth * z, 6 * z, 10 * z
}

const editorBandBleed float32 = 8

func (s *Session) bandBleed() float32 {
	return editorBandBleed * s.zoom()
}

func (s *Session) outerFlowWidth() float32 {
	return s.standardWidth() + s.leftContentGutter() + s.rightContentInset()
}

func (s *Session) calloutFirstLineCenter(fontSize, lh float32) float32 {
	return s.scale(10) + fontSize*lh/2
}

// blockHandleTopScaled centers the gutter controls on the block's first line.
func (s *Session) blockHandleTopScaled(idx int, b *model.Block) float32 {
	return s.blockFirstLineCenter(idx, b) - s.gutterScale(24)/2
}

// blockFirstLineCenter is the vertical center of the block's first row of
// content, measured from the top of its body: the first text line, the header
// bar of a card, or the first table row. Images and mind maps have no first
// line, so their controls stay near the top edge.
func (s *Session) blockFirstLineCenter(idx int, b *model.Block) float32 {
	const cardBorder float32 = 1
	fontSize, _, lh := s.textMetrics(b.Kind)
	lineH := fontSize * lh
	switch b.Kind {
	case model.BlockImage:
		return s.scale(16)
	case model.BlockDivider:
		return s.scale(18) / 2
	case model.BlockTable:
		// Cells center their text, so a wrapped neighbor pushes the first line down.
		_, cellLineH, minRowH, _, _, _, _ := s.tableMetrics()
		center := minRowH / 2
		if cell, ok := s.tableCellRect(b.ID, 0, 0); ok {
			center = cell.H / 2
			if _, _, _, origin, ok := s.tableCellTextLayout(b, 0, 0); ok {
				center = origin.Y - cell.Y + cellLineH/2
			}
		}
		return bui.TableGridRuleWidth + center
	case model.BlockCode, model.BlockRawHTML:
		if isFrontmatterBlock(idx, b) {
			return s.scale(12) + s.codeFontSize()*1.5/2
		}
		return s.scale(theme.Space6 + theme.HeightMicro/2)
	}
	if target, web := s.standaloneWebLink(b); web && s.webEmbedFor(target) != nil {
		return cardBorder + embedTitleHeight/2
	}
	if st := s.fileEmbeds[b.ID]; st != nil && st.open {
		return cardBorder + embedTitleHeight/2
	}
	if _, _, ok := s.matchBlockDecorator(b); ok {
		return cardBorder + s.scale(6) + lineH/2
	}
	if b.Kind == model.BlockCallout {
		return cardBorder + s.calloutFirstLineCenter(fontSize, lh)
	}
	center := lineH / 2
	if b.Kind.IsHeading() {
		center += s.headingInkOffset(idx, b, fontSize, lineH)
	}
	if b.Kind == model.BlockQuote || b.QuoteDepth > 0 {
		center += s.scale(2)
	}
	return center
}

// The line box is centered on full-height glyphs. In Latin text the gap
// from x-height to cap height and the depth of a descender are each about
// 0.2 em. Each shifts the visible center down by half that distance.
func (s *Session) headingInkOffset(idx int, b *model.Block, size, lineH float32) float32 {
	text := b.PlainText()
	if text == "" || text[0] >= 0x80 || len(text) >= readParagraphThreshold {
		return 0
	}
	// Only wrapped headings need the cached layout to find the first break.
	end := len(text)
	if r, ok := s.blockTextRect(b.ID); ok && r.H > lineH+0.5 {
		if layout, _, _, ok := s.blockTextLayout(idx); ok && len(layout.Lines()) > 0 {
			end = layout.Lines()[0].End
		}
	}
	var letter, tall, descender bool
	for i, ch := range text {
		// Byte and UTF-16 offsets agree until the first non-ASCII rune.
		if i >= end || ch == '\n' {
			break
		}
		switch {
		case ch >= 'a' && ch <= 'z':
			letter = true
			tall = tall || strings.ContainsRune("bdfhijklt", ch)
			descender = descender || strings.ContainsRune("gjpqy", ch)
		case ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9':
			tall = true
		case ch != ' ' && ch != '\t':
			return 0
		}
	}
	var offset float32
	if letter && !tall {
		offset += size * 0.1
	}
	if descender {
		offset += size * 0.1
	}
	return offset
}
