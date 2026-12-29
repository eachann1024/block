package editor

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/media"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

type WebPreview interface {
	Render(*ui.Context)
	Focused(*ui.Context) bool
	Close()
	Closed() bool
	Address() string
	Capture() ([]byte, error)
}

type webEmbedHost interface {
	NewWebPreview(raw, note, key string, temporary bool) WebPreview
	ClearWebSite(raw string)
	WebNoteActive(*Session) bool
	RunOnMain(func()) bool
	NotifyPathError(string)
}

func WebSiteKey(raw string) string {
	return fmt.Sprintf("block-web-%x", sha256.Sum256([]byte(files.AppDataDir()+"\x00"+media.ReaderHost(raw))))
}

type webEmbed struct {
	webTarget
	key, anchor        string
	menu               bui.DropdownSelectState
	pending, temporary bool
	height             float32
	resizing           bool
	page               WebPreview
}

func (e *webEmbed) close() {
	if e.page != nil {
		e.page.Close()
		e.page = nil
	}
}

func (s *Session) WebEmbedFocused(c *ui.Context) bool {
	if s != nil {
		for _, embeds := range s.webEmbeds {
			for _, e := range embeds {
				if e.page != nil && e.page.Focused(c) {
					return true
				}
			}
		}
	}
	return false
}

func (s *Session) canEmbedWeb(raw string) bool {
	_, ok := s.host.(webEmbedHost)
	return ok && !s.minimal && !s.notePreview && !s.embedded && s.previewMedia == nil && media.ReaderHost(raw) != ""
}

func (s *Session) webEmbedFor(t webTarget) *webEmbed {
	for _, e := range s.webEmbeds[t.id] {
		if e.webTarget == t {
			return e
		}
	}
	return nil
}

// Never persist the URL itself or normalize distinct share links together.
func webKey(link string, occurrence int) string {
	return fmt.Sprintf("web:%x:%d", sha256.Sum256([]byte(link)), occurrence)
}

func (s *Session) rememberWebEmbed(e *webEmbed, open bool) {
	if !s.persistsViewState() {
		return
	}
	key := e.key
	site := WebSiteKey(e.link)
	files.UpdateNoteViewState(s.notePath, func(nv *files.NoteViewState) {
		if !open {
			delete(nv.Embeds, key)
			return
		}
		if nv.Embeds == nil {
			nv.Embeds = make(map[string]files.EmbedViewState)
		}
		state := nv.Embeds[key]
		if state.WebAnchor != e.anchor {
			state = files.EmbedViewState{}
		}
		state.Open, state.Height, state.WebSite, state.WebAnchor = true, clampEmbedHeight(e.height), site, e.anchor
		nv.Embeds[key] = state
	})
}

func (s *Session) addWebEmbed(e *webEmbed) {
	if s.webEmbeds == nil {
		s.webEmbeds = make(map[model.BlockID][]*webEmbed)
	}
	s.webEmbeds[e.id] = append(s.webEmbeds[e.id], e)
}

func (s *Session) restoreWebEmbeds(saved map[string]files.EmbedViewState) {
	for k := range saved {
		if strings.HasPrefix(k, "web:") {
			s.restoreWebLinks(saved)
			return
		}
	}
}

func (s *Session) pruneWebEmbeds() {
	for id, entries := range s.webEmbeds {
		idx := s.blockIndexByID(id)
		entries = slices.DeleteFunc(entries, func(e *webEmbed) bool {
			if idx >= 0 && len(e.spans(&s.doc.Blocks[idx])) > 0 {
				return false
			}
			e.close()
			s.rememberWebEmbed(e, false)
			return true
		})
		if len(entries) == 0 {
			delete(s.webEmbeds, id)
		} else {
			s.webEmbeds[id] = entries
		}
	}
}

func (s *Session) toggleWebEmbed(t webTarget) {
	if e := s.webEmbedFor(t); e != nil {
		e.close()
		s.rememberWebEmbed(e, false)
		entries := slices.DeleteFunc(s.webEmbeds[t.id], func(other *webEmbed) bool { return other == e })
		if len(entries) == 0 {
			delete(s.webEmbeds, t.id)
		} else {
			s.webEmbeds[t.id] = entries
		}
		s.requestRedraw()
		return
	}
	if e := s.placeWebEmbed(t, defaultEmbedHeight); e != nil {
		s.loadWebPage(e, false)
	}
	s.requestRedraw()
}

func (s *Session) loadWebPage(e *webEmbed, temporary bool) {
	e.close()
	e.temporary = temporary
	note := ""
	if s.persistsViewState() {
		note = s.notePath
	}
	e.page = s.host.(webEmbedHost).NewWebPreview(e.link, note, e.key, temporary)
}

func (s *Session) renderWebEmbeds(c *ui.Context, id model.BlockID) {
	if s.notePreview || s.embedded || s.previewMedia != nil {
		return
	}
	for _, e := range s.webEmbeds[id] {
		if s.renderWebEmbed(c, e) {
			s.toggleWebEmbed(e.webTarget)
			c.Invalidate()
			return
		}
	}
}

func (s *Session) renderWebEmbed(c *ui.Context, e *webEmbed) bool {
	if e.page != nil && e.page.Closed() {
		e.page = nil
	}
	pal := theme.Ocean()
	radius := theme.RadiusMenuG
	collapse := false
	ui.Column(c.Key(e)).FillWidth().Margin(theme.Space8, 0, 0, 0).Radius(radius).ClipInset(0, 0, 0, 0, radius).Background(pal.Card).Border(1, pal.Hairline).Children(func() {
		button := func(key string, icon icons.Icon, label string) bool {
			return bui.IconButton(c, icon, bui.IconButtonOptions{ID: key, Label: label, Tooltip: label, Size: theme.HeightCompact}).KeepFocus().Clicked()
		}
		load := false
		ui.Row(c.Key("web-title")).FillWidth().Height(embedTitleHeight).Padding(0, theme.Space8, 0, theme.Space12).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			bui.FadeText(c.Key("host"), media.ReaderHost(e.link)).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text).Grow(1).MinWidth(0).Shrink(1)
			if e.page == nil {
				load = bui.ActionButton(c, "load", theme.Tr("加载网页", "Load web page"), nil, bui.ButtonSecondary, false).Clicked()
			} else {
				load = button("reload", icons.Refresh, theme.Tr("重新加载原链接", "Reload original link"))
			}
			if button("browser", icons.LinkOpen, theme.Tr("在浏览器中打开原链接", "Open original link in browser")) {
				c.OpenURL(e.link)
			}
			s.webMenu(c, e)
			collapse = button("collapse", icons.Close, theme.Tr("收起网页", "Collapse web page"))
		})
		if collapse {
			return
		}
		if load {
			s.loadWebPage(e, e.page != nil && e.temporary)
			c.Invalidate()
		}
		if e.page == nil {
			return
		}
		ui.Column(c.Key("page")).FillWidth().Height(s.scale(e.height)).Clip().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			e.page.Render(c)
		})
		s.renderEmbedGrip(c, &e.height, &e.resizing, func() { s.rememberWebEmbed(e, true) })
	})
	return collapse
}
