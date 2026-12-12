package editor

import (
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

func (s *Session) collabObjectTarget(idx int) string {
	if !s.collabAtomicBlock(idx) {
		return ""
	}
	if s.hasWholeAtomicSelection() || s.imgResizeBlock == s.doc.Blocks[idx].ID {
		return "block"
	}
	if s.focusedBlock == idx && !s.isMindMapBlock(idx) && s.hasFocusedAtomicBlock() {
		return "block"
	}
	return ""
}

// Draw inside the measured control so selection never moves or resizes content.
func (s *Session) paintCollabObject(p *ui.Painter, r ui.Rect, idx int, radius float32, pal theme.Palette) {
	width := s.scale(theme.ImageSelectBorderWidth)
	for _, peer := range s.collabTargetPeers(idx) {
		if peer.Target != "block" {
			continue
		}
		if r.W <= 2*width || r.H <= 2*width {
			return
		}
		r.X += width
		r.Y += width
		r.W -= 2 * width
		r.H -= 2 * width
		p.Stroke(r, theme.CollabColor(peer.ColorHex, pal), radius, width)
	}
}
