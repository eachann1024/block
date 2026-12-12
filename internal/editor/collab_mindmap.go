package editor

import (
	"strings"

	"block/internal/codepreview"
	"block/internal/mindmap"
	"block/internal/model"
	"block/internal/theme"
)

func (s *Session) collabMindMapTarget(idx int) string {
	if s == nil || s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) || s.focusedBlock != idx {
		return ""
	}
	b := &s.doc.Blocks[idx]
	if b.Kind != model.BlockCode || codepreview.CanonicalLanguage(b.Language) != "mindmap" {
		return ""
	}
	st := s.mindMapStates[b.ID]
	if st == nil || st.LastSource != b.Code {
		return ""
	}
	return st.CollabTarget()
}

func (s *Session) collabMindMapPeers(idx int) []mindmap.PeerSelection {
	var selections []mindmap.PeerSelection
	for _, peer := range s.collabTargetPeers(idx) {
		if strings.HasPrefix(peer.Target, "mm:") {
			selections = append(selections, mindmap.PeerSelection{Target: peer.Target, Color: theme.CollabColor(peer.ColorHex, theme.Ocean())})
		}
	}
	return selections
}
