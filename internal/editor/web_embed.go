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
}

type webEmbedHost interface {
	NewWebPreview(string) WebPreview
}

type webTarget struct {
	id   model.BlockID
	link string
}

type webEmbed struct {
	webTarget
	key      string
	height   float32
	resizing bool
	page     WebPreview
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
		if e.link == t.link {
			return e
		}
	}
	return nil
}

func hasLink(b *model.Block, link string) bool {
	match := func(sp model.Span) bool { return sp.Link == link && sp.ImageSrc == "" }
	if slices.ContainsFunc(b.Spans, match) {
		return true
	}
	if b.Table != nil {
		for _, row := range b.Table.Rows {
			for _, cell := range row {
				if slices.ContainsFunc(cell.Spans, match) {
					return true
				}
			}
		}
	}
	return false
}

// Count blocks, not styled runs. Never put the URL (possibly a private
// share link) into the view-state file, or normalize distinct URLs together.
func webKey(link string, occurrence int) string {
	return fmt.Sprintf("web:%x:%d", sha256.Sum256([]byte(link)), occurrence)
}

func (s *Session) rememberWebEmbed(e *webEmbed, open bool) {
	if !s.persistsViewState() {
		return
	}
	key := e.key
	state := files.EmbedViewState{Open: open, Height: clampEmbedHeight(e.height)}
	files.UpdateNoteViewState(s.notePath, func(nv *files.NoteViewState) {
		if !open {
			delete(nv.Embeds, key)
			return
		}
		if nv.Embeds == nil {
			nv.Embeds = make(map[string]files.EmbedViewState)
		}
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

func (s *Session) restoreWebLinks(saved map[string]files.EmbedViewState) {
	seen := make(map[string]model.BlockID)
	counts := make(map[string]int)
	for i := range s.doc.Blocks {
		b := &s.doc.Blocks[i]
		visit := func(spans []model.Span) {
			for _, sp := range spans {
				link := sp.Link
				if link == "" || sp.ImageSrc != "" || seen[link] == b.ID || !s.canEmbedWeb(link) {
					continue
				}
				seen[link] = b.ID
				key := webKey(link, counts[link])
				counts[link]++
				t := webTarget{b.ID, link}
				if v, ok := saved[key]; ok && v.Open && s.webEmbedFor(t) == nil {
					s.addWebEmbed(&webEmbed{webTarget: t, key: key, height: clampEmbedHeight(v.Height)})
				}
			}
		}
		visit(b.Spans)
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				for _, cell := range row {
					visit(cell.Spans)
				}
			}
		}
	}
}

func (s *Session) pruneWebEmbeds() {
	for id, entries := range s.webEmbeds {
		idx := s.blockIndexByID(id)
		entries = slices.DeleteFunc(entries, func(e *webEmbed) bool {
			if idx >= 0 && hasLink(&s.doc.Blocks[idx], e.link) {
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
	idx := s.blockIndexByID(t.id)
	if idx < 0 || !s.canEmbedWeb(t.link) || !hasLink(&s.doc.Blocks[idx], t.link) {
		return
	}
	occ := 0
	for i := 0; i < idx; i++ {
		if hasLink(&s.doc.Blocks[i], t.link) {
			occ++
		}
	}
	e := &webEmbed{webTarget: t, height: defaultEmbedHeight, key: webKey(t.link, occ)}
	s.addWebEmbed(e)
	s.rememberWebEmbed(e, true)
	e.page = s.host.(webEmbedHost).NewWebPreview(t.link)
	s.requestRedraw()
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
			collapse = button("collapse", icons.Close, theme.Tr("收起网页", "Collapse web page"))
		})
		if collapse {
			return
		}
		if load {
			e.close()
			e.page = s.host.(webEmbedHost).NewWebPreview(e.link)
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
