package modals

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"block/internal/files"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

type searchSources struct {
	choices []plugins.SearchSource
	enabled map[string]*searchGroup
	query   string
	opts    files.ScanOptions
	dirty   bool
}

type searchGroup struct {
	source          plugins.SearchSource
	cancel          context.CancelFunc
	updates         <-chan sourceUpdate
	result          plugins.SearchResults
	pending, failed bool
}

type sourceUpdate struct {
	result        plugins.SearchResults
	failed, stale bool
}

func (g *searchGroup) stop() {
	if g.cancel != nil {
		g.cancel()
	}
	g.cancel = nil
	g.updates = nil
	g.pending = false
}

func (g *searchGroup) start(q string, opts files.ScanOptions, redraw func()) {
	g.stop()
	g.failed = false
	if q == "" {
		g.result = plugins.SearchResults{}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	updates := make(chan sourceUpdate, 2)
	g.cancel, g.updates, g.pending = cancel, updates, true
	go func(source plugins.SearchSource, prev plugins.SearchResults) {
		defer cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(150 * time.Millisecond):
		}
		res, err := source.Search(ctx, q, opts, prev)
		if ctx.Err() != nil {
			return
		}
		updates <- sourceUpdate{result: res, failed: err != nil}
		redraw()
		if err != nil {
			return
		}
		// The floating window can stay idle across external deletes and revocation.
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !source.Current(res, opts) {
					updates <- sourceUpdate{stale: true}
					redraw()
					return
				}
			}
		}
	}(g.source, g.result)
}

func (p *searchSources) toggle(i int) bool {
	if i < 0 || i >= len(p.choices) {
		return false
	}
	src := p.choices[i]
	if g := p.enabled[src.Key]; g != nil {
		g.stop()
		delete(p.enabled, src.Key)
	} else {
		if !src.Valid() || len(p.enabled) >= 4 {
			return false
		}
		if p.enabled == nil {
			p.enabled = make(map[string]*searchGroup)
		}
		p.enabled[src.Key] = &searchGroup{source: src}
	}
	p.dirty = true
	return true
}

func (st *searchPaletteState) clearSources(hits *[]model.SearchHit, selected *int, closeAll bool) {
	p := &st.sources
	if len(p.enabled) == 0 && !p.dirty && !closeAll {
		return
	}
	for _, g := range p.enabled {
		g.stop()
	}
	p.query = ""
	p.dirty = true
	if closeAll {
		*p = searchSources{}
	}
	st.dropSourceHits(hits, selected)
}

func (st *searchPaletteState) dropSourceHits(hits *[]model.SearchHit, selected *int) {
	n := len(*hits)
	for n > 0 && (*hits)[n-1].Source != "" {
		n--
	}
	if n == len(*hits) {
		return
	}
	*hits = slices.Delete(*hits, n, len(*hits))
	if *selected >= n {
		*selected = 0
		st.selectionLost = true
	}
	st.rowRenderGen++
}

func (st *searchPaletteState) syncSources(host model.WorkspaceHost, query string, opts files.ScanOptions, hits *[]model.SearchHit, selected *int, redraw func()) {
	p := &st.sources
	var supervisor *plugins.Supervisor
	if h, ok := host.(interface{ Plugins() *plugins.Supervisor }); ok {
		supervisor = h.Plugins()
	}
	if supervisor == nil || !containsCleanPath(st.effectiveRoots(), supervisor.NotebookRoot()) {
		st.clearSources(hits, selected, true)
		p.choices = nil
		return
	}
	// Clear keyboard selection across provider changes so Enter cannot enable a different source.
	next := supervisor.SearchSources()
	if st.scopeMenuOpen && !slices.EqualFunc(next, p.choices, func(a, b plugins.SearchSource) bool { return a.Key == b.Key }) {
		st.scopeCursor = -1
	}
	p.choices = next
	for key, g := range p.enabled {
		if !g.source.Valid() {
			g.stop()
			delete(p.enabled, key)
			p.dirty = true
		}
	}
	if len(p.enabled) == 0 && !p.dirty {
		return
	}
	q := strings.TrimSpace(query)
	if q != p.query || q == "" && p.dirty {
		p.opts, p.query = opts, q
		for _, g := range p.enabled {
			g.start(q, opts, redraw)
		}
		p.dirty = true
	}
	for _, g := range p.enabled {
		select {
		case u := <-g.updates:
			g.result, g.failed, g.pending = u.result, u.failed, false
			if u.stale {
				g.start(q, opts, redraw)
			}
			p.dirty = true
		default:
		}
	}
	if !st.isResultFresh(query) {
		// Never keep stale provider rows while the native index catches up.
		st.dropSourceHits(hits, selected)
		return
	}
	if !p.dirty {
		return
	}
	p.dirty = false
	var prev model.SearchHit
	if *selected >= 0 && *selected < len(*hits) {
		prev = (*hits)[*selected]
	}
	st.dropSourceHits(hits, selected)
	if q == "" {
		return
	}
	for _, src := range p.choices {
		g := p.enabled[src.Key]
		if g == nil || g.pending || g.failed {
			continue
		}
		for _, h := range g.result.Hits {
			if h.Page > 0 {
				h.Title = fmt.Sprintf(theme.Tr("%s 第 %d 页", "%s page %d"), h.Title, h.Page)
			}
			if h == prev {
				*selected = len(*hits)
				st.selectionLost = false
			}
			*hits = append(*hits, h)
		}
	}
}

func (p *searchSources) canOpen(hit model.SearchHit) bool {
	if hit.Source == "" {
		return true
	}
	g := p.enabled[hit.Source]
	return g != nil && !g.pending && !g.failed && g.source.CanOpen(g.result, hit, p.opts)
}

func (p *searchSources) renderMenu(c *ui.Context, st *searchPaletteState, handle *ui.Handle, pick func(int)) {
	if len(p.choices) == 0 {
		return
	}
	bui.MenuRow(c, bui.MenuItemSpec{Separator: true}, false)
	ui.Text(c, theme.Tr("本次搜索来源（当前笔记本）", "Sources in this notebook")).FillWidth().Ellipsis("…").FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(theme.Ocean().TextSecondary).Padding(theme.Space4, theme.Space8)
	for i, src := range p.choices {
		idx := len(st.folders) + 1 + i
		checked := p.enabled[src.Key] != nil
		row := bui.MenuRow(c, bui.MenuItemSpec{
			ID: "search-source-" + src.Key, Label: src.Label, Checked: checked, Disabled: !checked && len(p.enabled) >= 4,
			SuppressHover: st.scopeCursor >= 0,
			OnClick: func() {
				if pick != nil {
					pick(idx)
				}
				if handle != nil {
					handle.Focus()
				}
			},
		}, st.scopeCursor == idx).TabStop(false)
		bui.Probe(row, "search-source-"+src.Key)
		bui.Tooltip(c, row, src.Label)
		if st.scopeCursor == idx && st.revealScopeCursor {
			bui.RevealActiveItem(row)
			st.revealScopeCursor = false
		}
	}
}

func renderSourcePreview(c *ui.Context, h model.SearchHit) {
	pal := theme.Ocean()
	ui.Column(c).Fill().Padding(theme.Space20).Gap(theme.Space8).Children(func() {
		bui.FadeText(c, h.Title).FontSize(theme.FontTitle).FixedLineHeight(theme.LineTitle).FontWeight(theme.WeightTitle).TextColor(pal.Text)
		if h.Page == 0 && h.Title != filepath.Base(h.Path) {
			ui.Text(c, filepath.Base(h.Path)).FillWidth().Ellipsis("…").FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
		}
		ui.Text(c, h.Snippet).FillWidth().FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.Text)
	})
}

func sourceHeadingHeight(st *searchPaletteState) float32 {
	if len(st.sources.choices) == 0 {
		return 0
	}
	return theme.HeightControl
}
