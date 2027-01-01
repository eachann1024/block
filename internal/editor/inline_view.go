package editor

import (
	"encoding/json"
	"sync/atomic"

	"block/internal/files"
	"block/internal/media"
)

// The editor never receives a plugin runtime or a path to plugin assets.
type InlineChoice struct {
	Key, Title, PluginID string
	Height               float32
}
type inlineHost interface {
	InlineViewsReady() bool
	InlineChoices(host string) []InlineChoice
	NewInlinePreview(link, key, state string, save func(string)) WebPreview
}

func (s *Session) inlineChoices(link string) []InlineChoice {
	if h, ok := s.host.(inlineHost); ok && s.canEmbedWeb(link) {
		return h.InlineChoices(media.ReaderHost(link))
	}
	return nil
}

// A restored tab can render before startup has loaded plugin manifests.
// Retry once, using the latest view state so closing a card wins.
func (s *Session) restorePendingInlineViews() {
	if !s.pendingInlineRestore {
		return
	}
	h, ok := s.host.(inlineHost)
	if ok && !h.InlineViewsReady() {
		return
	}
	s.pendingInlineRestore = false
	if ok && s.persistsViewState() {
		s.restoreWebEmbeds(files.GetNoteViewState(s.notePath).Embeds)
	}
}

type inlineMount struct {
	InlineChoice
	data atomic.Pointer[string]
}

func newInlineMount(opt InlineChoice, value string) *inlineMount {
	m := &inlineMount{InlineChoice: opt}
	if len(value) <= 32<<10 && json.Valid([]byte(value)) {
		m.data.Store(&value)
	}
	return m
}
func (m *inlineMount) state() string {
	if v := m.data.Load(); v != nil {
		return *v
	}
	return ""
}

// IPC callbacks must not read the mutable editor session from a worker thread.
func (s *Session) inlineSaver(e *webEmbed) func(string) {
	path, key, anchor, mount := s.notePath, e.key, e.anchor, e.inline
	persist := s.persistsViewState()
	return func(value string) {
		mount.data.Store(&value)
		if !persist {
			return
		}
		files.UpdateNoteViewState(path, func(nv *files.NoteViewState) {
			v, ok := nv.Embeds[key]
			if ok && v.Open && v.WebAnchor == anchor && v.InlineProvider == mount.Key {
				v.InlineState = value
				nv.Embeds[key] = v
			}
		})
	}
}
