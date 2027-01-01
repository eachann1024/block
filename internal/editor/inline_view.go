package editor

import (
	"encoding/json"
	"slices"
	"sync/atomic"

	"block/internal/blockview"
	"block/internal/files"
	"block/internal/media"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// The editor never receives a plugin runtime or a path to plugin assets.
type InlineChoice struct {
	Key, Title, PluginID string
	Height               float32
	Mounts, Placements   []string
	Remote               bool
}
type inlineHost interface {
	InlineViewsReady() bool
	InlineChoices(host, language string) []InlineChoice
	NewInlinePreview(link, language, code, key, state string, layout InlineLayout, save func(string)) WebPreview
}

func (s *Session) inlineChoices(t webTarget) []InlineChoice {
	if h, ok := s.host.(inlineHost); ok && s.canEmbedTarget(t) {
		return h.InlineChoices(media.ReaderHost(t.link), t.language)
	}
	return nil
}

func (s *Session) canEmbedTarget(t webTarget) bool {
	if s.blockViews.remote != nil {
		return false
	}
	if t.language == "" {
		return s.canEmbedWeb(t.link)
	}
	_, ok := s.host.(webEmbedHost)
	return ok && !s.minimal && !s.notePreview && !s.embedded && s.previewMedia == nil
}

func (s *Session) previewViewKey(language, code string) string {
	if language == "" || len(code) > blockview.MaxCode || s.blockViews.remote != nil || !s.canEmbedTarget(webTarget{language: language}) {
		return ""
	}
	return s.blockViews.renderers[language].PreviewKey
}

// Keep one host object per fence across presentation changes. The WebView
// itself is only created once its preview enters the active viewport.
func (s *Session) blockPreviewEmbed(b *model.Block, key string, visible bool) *webEmbed {
	t := blockTarget(b)
	if e := s.webEmbedFor(t); e != nil {
		if key != "" && e.inline != nil && e.inline.Key == key {
			e.preview = true
			if !visible {
				s.forgetPlacement(e)
				e.close()
				return nil
			}
			return e
		}
		if !e.preview {
			return nil
		}
		s.forgetPlacement(e)
		e.close()
		// Code blocks have only one target. Preserve its state if disabled.
		delete(s.webEmbeds, b.ID)
	}
	if key == "" || !visible {
		return nil
	}
	for _, opt := range s.inlineChoices(t) {
		if opt.Key != key || opt.Remote {
			continue
		}
		// Index once per document revision, not once per visible preview.
		if s.previewSlots == nil {
			s.previewSlots = make(map[model.BlockID]viewDestination)
			s.webKeys(func(candidate webTarget, k, anchor string) {
				if candidate.language != "" {
					s.previewSlots[candidate.id] = viewDestination{k, anchor}
				}
			})
		}
		slot, ok := s.previewSlots[b.ID]
		if !ok {
			return nil
		}
		e := &webEmbed{webTarget: t, key: slot.key, anchor: slot.anchor, height: clampEmbedHeight(opt.Height), preview: true}
		var saved string
		if s.persistsViewState() {
			v := files.GetNoteViewState(s.notePath).Embeds[slot.key]
			if v.Open && v.WebAnchor == slot.anchor && v.InlineProvider == key {
				saved = v.InlineState
				e.height = clampEmbedHeight(v.Height)
			}
		}
		e.inline = newInlineMount(opt, saved)
		s.addWebEmbed(e)
		s.rememberWebEmbed(e, true)
		return e
	}
	return nil
}

func (s *Session) viewButtons(c *ui.Context, t webTarget, slot string) {
	if s.webEmbedFor(t) != nil {
		return
	}
	for _, opt := range s.inlineChoices(t) {
		if !slices.Contains(opt.Mounts, slot) || (slot == "block_button" && s.blockViews.renderers[t.language].PreviewKey == opt.Key) {
			continue
		}
		label := opt.Title
		if opt.Remote {
			label += " (" + media.ReaderHost(t.link) + ")"
		}
		ui.Row(c.Key(opt.Key)).FillWidth().MinWidth(0).Padding(theme.Space4, 0, 0, 0).Clip().Children(func() {
			btn := bui.ActionButton(c, "open-view", label, nil, bui.ButtonSecondary, false)
			bui.Tooltip(c, btn, theme.Tr("插件", "Plugin")+" "+opt.PluginID)
			if btn.Clicked() {
				s.placeWebView(t, newInlineMount(opt, ""))
				c.Invalidate()
			}
		})
	}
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
	data        atomic.Pointer[string]
	destination atomic.Pointer[viewDestination]
}

type viewDestination struct{ key, anchor string }

func (e *webEmbed) setDestination(key, anchor string) {
	e.key, e.anchor = key, anchor
	if e.inline != nil {
		e.inline.destination.Store(&viewDestination{key, anchor})
	}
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
	path, mount := s.notePath, e.inline
	persist := s.persistsViewState()
	return func(value string) {
		mount.data.Store(&value)
		if !persist {
			return
		}
		files.UpdateNoteViewState(path, func(nv *files.NoteViewState) {
			dest := mount.destination.Load()
			if dest == nil {
				return
			}
			key, anchor := dest.key, dest.anchor
			v, ok := nv.Embeds[key]
			if ok && v.Open && v.WebAnchor == anchor && v.InlineProvider == mount.Key {
				v.InlineState = value
				nv.Embeds[key] = v
			}
		})
	}
}
