package editor

import (
	"crypto/sha256"
	"fmt"
	"net/url"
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
}

type webEmbedHost interface {
	NewWebPreview(raw string) WebPreview
	WebNoteActive(*Session) bool
}

type webEmbed struct {
	webTarget
	key, anchor string
	height      float32
	resizing    bool
	preview     bool // Owned by the code preview, never drawn below the block.
	page        WebPreview
	inline      *inlineMount
}

func (e *webEmbed) close() {
	if e.page != nil {
		e.page.Close()
		e.page = nil
	}
}

func (s *Session) WebEmbedFocused(c *ui.Context) bool {
	return s.focusedWebPage(c) != nil
}

// Inline pages route unhandled Esc through their own document. A native
// fallback key must not also dismiss a drawer or a note overlay.
func (s *Session) InlineEscapeOwner(c *ui.Context) bool {
	_, ok := s.focusedWebPage(c).(interactivePage)
	return ok
}

func (s *Session) focusedWebPage(c *ui.Context) WebPreview {
	if s != nil {
		for _, embeds := range s.webEmbeds {
			for _, e := range embeds {
				if e.page != nil && e.page.Focused(c) {
					return e.page
				}
			}
		}
	}
	return nil
}

func (s *Session) canEmbedWeb(raw string) bool {
	_, ok := s.host.(webEmbedHost)
	return ok && s.blockViews.remote == nil && !s.minimal && !s.notePreview && !s.embedded && s.previewMedia == nil && media.ReaderHost(raw) != ""
}

func (s *Session) standaloneWebLink(b *model.Block) (webTarget, bool) {
	if b == nil || b.Kind != model.BlockParagraph || b.QuoteDepth != 0 || len(b.Spans) == 0 || b.Spans[0].Link == "" {
		return webTarget{}, false
	}
	first := b.Spans[0]
	for _, sp := range b.Spans {
		if sp.Link != first.Link || sp.LinkTitle != first.LinkTitle || sp.LinkRef != first.LinkRef || sp.ImageSrc != "" || strings.Contains(sp.Text, "\n") {
			return webTarget{}, false
		}
	}
	return webTarget{id: b.ID, link: first.Link, row: -1, col: -1}, s.canEmbedWeb(first.Link)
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
	files.UpdateNoteViewState(s.notePath, func(nv *files.NoteViewState) {
		if !open {
			delete(nv.Embeds, key)
			return
		}
		if nv.Embeds == nil {
			nv.Embeds = make(map[string]files.EmbedViewState)
		}
		nv.Embeds[key] = e.savedView()
	})
}

func (e *webEmbed) savedView() files.EmbedViewState {
	v := files.EmbedViewState{Open: true, Height: clampEmbedHeight(e.height), WebAnchor: e.anchor}
	if e.inline != nil {
		v.InlineProvider = e.inline.Key
		v.InlineState = e.inline.state()
	}
	return v
}

func (s *Session) addWebEmbed(e *webEmbed) {
	e.setDestination(e.key, e.anchor)
	if s.webEmbeds == nil {
		s.webEmbeds = make(map[model.BlockID][]*webEmbed)
	}
	s.webEmbeds[e.id] = append(s.webEmbeds[e.id], e)
}

func (s *Session) restoreWebEmbeds(saved map[string]files.EmbedViewState) {
	s.pendingInlineRestore = false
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
			if idx >= 0 && e.matches(&s.doc.Blocks[idx]) {
				return false
			}
			s.forgetPlacement(e)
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
	s.rekeyWebEmbeds()
}

// Occurrence numbers can change even when a mounted block is untouched.
// Remove old slots as a group before assigning new ones, including swaps.
// The existing page and its save callback follow the original block ID.
func (s *Session) rekeyWebEmbeds() {
	if len(s.webEmbeds) == 0 || s.doc == nil {
		return
	}
	type move struct {
		e           *webEmbed
		key, anchor string
	}
	var moves []move
	// Skip hashing unrelated code blocks and links on every text edit.
	live := make(map[viewContent]bool)
	for _, group := range s.webEmbeds {
		for _, e := range group {
			live[e.content()] = true
		}
	}
	s.matchingWebKeys(live, func(t webTarget, key, anchor string) {
		if e := s.webEmbedFor(t); e != nil && (e.key != key || e.anchor != anchor) {
			moves = append(moves, move{e, key, anchor})
		}
	})
	if len(moves) == 0 {
		return
	}
	apply := func(nv *files.NoteViewState) {
		if nv != nil {
			if nv.Embeds == nil {
				nv.Embeds = make(map[string]files.EmbedViewState)
			}
			for _, m := range moves {
				delete(nv.Embeds, m.e.key)
			}
		}
		for _, m := range moves {
			e := m.e
			e.setDestination(m.key, m.anchor)
			if nv != nil {
				nv.Embeds[e.key] = e.savedView()
			}
		}
	}
	if s.persistsViewState() {
		files.UpdateNoteViewState(s.notePath, apply)
	} else {
		apply(nil)
	}
}

func (s *Session) toggleWebEmbed(t webTarget) {
	if e := s.webEmbedFor(t); e != nil {
		s.forgetPlacement(e)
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
	s.placeWebEmbed(t)
	if idx := s.blockIndexByID(t.id); idx >= 0 && idx == s.focusedBlock {
		if _, ok := s.standaloneWebLink(&s.doc.Blocks[idx]); ok {
			s.ClearFocus()
		}
	}
	s.requestRedraw()
}

func (s *Session) loadWebPage(e *webEmbed, layout InlineLayout) {
	e.close()
	if e.inline != nil {
		if h, ok := s.host.(inlineHost); ok {
			e.page = h.NewInlinePreview(e.link, e.language, e.code, e.inline.Key, e.inline.state(), layout, s.inlineSaver(e))
		}
		return
	}
	e.page = s.host.(webEmbedHost).NewWebPreview(e.link)
}

func (s *Session) renderWebEmbeds(c *ui.Context, id model.BlockID) {
	if s.notePreview || s.embedded || s.previewMedia != nil {
		return
	}
	for _, e := range s.webEmbeds[id] {
		if e.preview || s.viewLayout.current == e {
			continue
		}
		if s.renderWebEmbed(c, e, "") {
			s.toggleWebEmbed(e.webTarget)
			c.Invalidate()
			return
		}
	}
}

// Display the canonical host and path. Keep private query parameters and
// fragments out of the title while retaining the original URL for actions.
func webTitle(raw string) string {
	host := media.ReaderHost(raw)
	u, err := url.Parse(raw)
	if err != nil || u.EscapedPath() == "/" {
		return host
	}
	return host + u.EscapedPath()
}

func (s *Session) renderWebEmbed(c *ui.Context, e *webEmbed, mode string) bool {
	pal := theme.Ocean()
	collapse := false
	card := ui.Column(c.Key(e)).FillWidth()
	if mode == "full" {
		// The workspace paper already owns the outside stroke, corner mask
		// and shadow. Keep the native page clear of its two lower corners.
		gap := theme.GlassShellPad
		card.Clip().Padding(bui.PaperToolbarInset(c), gap, gap, gap)
	} else {
		radius := theme.RadiusMenuG
		card.Radius(radius).ClipInset(0, 0, 0, 0, radius).Background(pal.Card).Border(1, pal.Hairline)
	}
	if mode != "" {
		card.FillHeight()
	}
	card.Children(func() {
		button := func(key string, icon icons.Icon, label string) bool {
			return bui.IconButton(c, icon, bui.IconButtonOptions{ID: key, Label: label, Tooltip: label, Size: theme.HeightCompact}).KeepFocus().Clicked()
		}
		load := false
		header := ui.Row(c.Key("web-title")).FillWidth().Padding(0, theme.Space8, 0, theme.Space12).AlignItems(ui.Center).Gap(theme.Space8)
		if e.inline != nil && !e.preview {
			// A link can have six actions, including the button to close it.
			header.MinHeight(embedTitleHeight).PaddingY(theme.Space8).Wrap()
		} else {
			header.Height(embedTitleHeight)
		}
		header.Children(func() {
			title := webTitle(e.link)
			if e.inline != nil {
				source := e.language
				if source == "" {
					source = media.ReaderHost(e.link)
				}
				title = source + " — " + e.inline.Title
			}
			address := bui.FadeText(c.Key("address"), title).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text).Grow(1).MinWidth(0).Shrink(1)
			if e.inline != nil && !e.preview {
				address.MinWidth(3 * theme.HeightCompact)
			}
			if e.inline != nil {
				s.viewPlacementButtons(c, e, mode, button)
				if mode != "" && button("restore", icons.ArrowLeft, theme.Tr("放回正文", "Return to note")) {
					s.present(c, nil, "")
				}
			}
			load = button("reload", icons.Refresh, theme.Tr("刷新", "Refresh"))
			if e.link != "" && button("browser", icons.LinkOpen, theme.Tr("用默认浏览器打开", "Open in default browser")) {
				c.OpenURL(e.link)
			}
			if e.preview {
				return
			}
			if e.inline != nil {
				collapse = button("collapse", icons.Close, theme.Tr("收起视图", "Close view"))
			} else {
				embedSwitch(c, true, func() { collapse = true })
			}
		})
		if collapse {
			return
		}
		s.renderWebBody(c, e, mode, load)
	})
	return collapse
}

func (s *Session) viewPlacementButtons(c *ui.Context, e *webEmbed, mode string, button func(string, icons.Icon, string) bool) {
	for _, pos := range e.inline.Placements {
		if pos == mode {
			continue
		}
		ic, label := icons.Columns, theme.Tr("与笔记并排", "Show beside note")
		switch pos {
		case "float":
			ic, label = icons.WindowRestore, theme.Tr("浮动显示", "Float over note")
		case "full":
			ic, label = icons.Maximize, theme.Tr("放大显示", "Expand view")
		}
		if button(pos, ic, label) {
			s.present(c, e, pos)
		}
	}
}

func (s *Session) renderWebBody(c *ui.Context, e *webEmbed, mode string, load bool) {
	if e.page != nil && e.page.Closed() {
		e.page = nil
	}

	pal := theme.Ocean()
	// Reserve layout height without starting every browser in a long note.
	body := ui.Column(c.Key("page")).FillWidth().Clip().AlignItems(ui.Center).Justify(ui.Center)
	if mode != "" {
		body.Grow(1).MinHeight(0)
	} else {
		body.Height(s.scale(e.height))
	}
	r, vp := body.Bounds(), s.scrollRect
	if r.W <= 0 || r.H <= 0 || (mode == "" && vp.H <= 0) {
		c.Invalidate()
		// Keep the same live page attached while its new parent measures.
		if e.page != nil && e.inline != nil {
			body.Children(func() { s.renderMountedPage(c, e, mode, r) })
		}
	} else if mode != "" || load || (r.Y+r.H >= vp.Y && r.Y <= vp.Y+vp.H) {
		if (load || e.page == nil) && s.host.(webEmbedHost).WebNoteActive(s) {
			s.loadWebPage(e, s.inlineLayout(c, mode, r))
		}
		if e.page != nil {
			body.Children(func() { s.renderMountedPage(c, e, mode, r) })
		} else if e.inline != nil {
			body.Children(func() {
				ui.Text(c, theme.Tr("正在载入卡片…", "Loading card…")).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
			})
		}
	}
	if mode == "" {
		s.renderEmbedGrip(c, &e.height, &e.resizing, func() { s.rememberWebEmbed(e, true) })
	}
}
