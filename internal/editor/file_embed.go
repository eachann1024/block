package editor

import (
	"fmt"
	"net/url"
	"strings"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// FilePreview owns one independently scrollable instance, even for duplicate links.
type FilePreview interface {
	Render(*ui.Context)
	Pages() (current, total int)
	Close()
}

type fileEmbedHost interface {
	pathAsyncHost
	NewFilePreview(model.VerifiedFileTarget) FilePreview
	PickEmbedFile(func(string))
}

const (
	defaultEmbedHeight         = 480
	embedTitleHeight   float32 = 44
)

type fileEmbed struct {
	link                                     string
	key                                      string
	keyRev                                   uint64
	height                                   float32
	open, active, loading, missing, resizing bool
	preview                                  FilePreview
}

func (s *Session) embedLink(b *model.Block) string {
	if b == nil || b.Kind != model.BlockParagraph || b.QuoteDepth != 0 || s.minimal || s.previewMedia != nil || len(b.Spans) != 1 {
		return ""
	}
	sp := b.Spans[0]
	if sp.Link == "" || sp.ImageSrc != "" || strings.Contains(sp.Text, "\n") {
		return ""
	}
	raw := strings.TrimSpace(sp.Link)
	if strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, inlinePathLinkPrefix) {
		return ""
	}
	if u, err := url.Parse(raw); err != nil || (u.Scheme != "" && u.Scheme != "file" && !isWindowsDrivePath(raw)) {
		return ""
	}
	path, err := url.PathUnescape(raw)
	if err != nil || (!files.IsPDFPath(path) && (s.blockViews.remote != nil || !files.IsHTMLPath(path))) {
		return ""
	}
	if _, ok := s.host.(fileEmbedHost); !ok {
		return ""
	}
	return raw
}

func (st *fileEmbed) release() {
	if st.preview != nil {
		st.preview.Close()
		st.preview = nil
	}
	st.active = false
}

func (s *Session) releaseEmbeds() {
	for _, pages := range s.webEmbeds {
		for _, page := range pages {
			page.close()
		}
	}
	s.releaseFileEmbeds()
}

func (s *Session) releaseFileEmbeds() {
	for id, st := range s.fileEmbeds {
		st.release()
		// Detach pending loads from a parked or closed session.
		s.fileEmbeds[id] = &fileEmbed{link: st.link, key: st.key, keyRev: st.keyRev, height: st.height, open: st.open}
	}
}

func (s *Session) pruneEmbeds() {
	if len(s.fileEmbeds) == 0 {
		return
	}
	// Scrolling doesn't change link targets. Recheck saved embeds only after
	// the document changes or a mode switch disables file previews.
	_, supported := s.host.(fileEmbedHost)
	if supported && !s.minimal && s.previewMedia == nil && s.embedPrunedRev == s.docRev && s.embedPrunedCount == len(s.fileEmbeds) {
		return
	}
	for id, st := range s.fileEmbeds {
		i := s.blockIndexByID(id)
		if i < 0 || s.embedLink(&s.doc.Blocks[i]) != st.link {
			st.release()
			delete(s.fileEmbeds, id)
		}
	}
	s.embedPrunedRev, s.embedPrunedCount = s.docRev, len(s.fileEmbeds)
}

func (s *Session) toggleEmbed(id model.BlockID, link string) {
	if s.fileEmbeds == nil {
		s.fileEmbeds = make(map[model.BlockID]*fileEmbed)
	}
	old := s.fileEmbeds[id]
	st := &fileEmbed{link: link, height: defaultEmbedHeight, open: true}
	if old != nil {
		old.release()
		if old.link == link {
			st.height = old.height
			st.key, st.keyRev = old.key, old.keyRev
			st.open = !old.open
		}
	}
	s.fileEmbeds[id] = st
	if st.open && s.focusedBlock == s.blockIndexByID(id) {
		s.ClearFocus()
	}
	s.persistEmbedState(id, st)
	s.requestRedraw()
}

func prepareEmbed(link, dir, root string, anchor pathScopeAnchor) preparedPathAction {
	res := resolveMarkdownLocalTarget(link, dir, root, anchor)
	act := prepareConfinedTargetAction(res, openFileEmbed, true)
	if act.kind != pathActionOpenClassified {
		if res.permErr || act.kind == pathActionPermissionDenied {
			return preparedPathAction{kind: pathActionPermissionDenied}
		}
		return preparedPathAction{kind: pathActionNotFound}
	}
	return act
}

func (s *Session) openEmbedTab(svc ui.Services, link string) {
	s.runPathAction(svc, func(dir, root string, anchor pathScopeAnchor, _ bool) preparedPathAction {
		return prepareEmbed(link, dir, root, anchor)
	})
}

func (s *Session) loadEmbed(id model.BlockID, st *fileEmbed) {
	host := s.host.(fileEmbedHost)
	statefulHost, hasStatefulHost := s.host.(StatefulFileEmbedHost)
	notePath := ""
	embedKey := ""
	if hasStatefulHost && s.persistsViewState() {
		notePath = s.notePath
		embedKey = s.embedStateKeyForBlock(id)
	}
	dir, root := s.mediaDir(), s.projectRootDir()
	anchor := s.pathScopeSnapshot(dir, root)
	st.loading = true
	go func() {
		act := prepareEmbed(st.link, dir, root, anchor)
		host.RunOnMain(func() {
			if s.fileEmbeds[id] != st || !st.open || s.blockIndexByID(id) < 0 {
				return
			}
			st.loading = false
			if act.kind == pathActionOpenClassified {
				if hasStatefulHost && notePath != "" && embedKey != "" {
					st.preview = statefulHost.NewFilePreviewWithState(notePath, embedKey, act.target)
				} else {
					st.preview = host.NewFilePreview(act.target)
				}
			}
			st.missing = st.preview == nil
			s.requestRedraw()
		})
	}()
}

func (s *Session) replaceEmbed(id model.BlockID, st *fileEmbed) {
	s.host.(fileEmbedHost).PickEmbedFile(func(path string) {
		if s.readOnly || s.fileEmbeds[id] != st || (!files.IsHTMLPath(path) && !files.IsPDFPath(path)) {
			return
		}
		i := s.blockIndexByID(id)
		if i < 0 || s.embedLink(&s.doc.Blocks[i]) != st.link {
			return
		}
		blocks := s.copyFileAssets([]string{path}, false, false)
		if len(blocks) != 1 || len(blocks[0].Spans) != 1 {
			if host, ok := s.host.(pathNotifyHost); ok {
				host.NotifyPathError(theme.Tr("所选文件导入失败", "File import failed"))
			}
			return
		}
		if s.sharedBlocks != nil {
			eachAsset(blocks[0], s.sharedBlocks.allow)
		}
		oldKey := s.embedStateKeyForBlock(id)
		sp := s.doc.Blocks[i].Spans[0]
		if files.IsHTMLPath(sp.Text) || files.IsPDFPath(sp.Text) {
			sp.Text = blocks[0].Spans[0].Text
		}
		sp.Link = blocks[0].Spans[0].Link
		s.changeBlock(i, func(b *model.Block) { b.Spans = []model.Span{sp} })
		nextSt := &fileEmbed{link: sp.Link, open: true, height: st.height}
		s.fileEmbeds[id] = nextSt
		s.migrateEmbedStateKey(oldKey, s.embedStateKeyForBlock(id), nextSt)
		s.requestRedraw()
	})
}

func embedSwitch(c *ui.Context, open bool, toggle func()) {
	active := 0
	if open {
		active = 1
	}
	if bui.SegmentedControlWithOptions(c, "embed-mode", &active, []bui.SegmentOption{
		{ID: "link", Label: theme.Tr("链接", "Link")}, {ID: "expand", Label: theme.Tr("展开", "Expand")},
	}, bui.SegmentedControlOptions{TrackHeight: theme.HeightCompact}) {
		toggle()
		c.Invalidate()
	}
}

func (s *Session) renderEmbedLink(c *ui.Context, line ui.Element, idx int, b *model.Block, focused, hovered, readOnly, deleteArmed bool, toggle func()) {
	// Keep the input under the same parent and at the same width when
	// typing after the link turns it into an ordinary paragraph (and back).
	s.renderRichTextBlock(c, line, idx, b, focused, hovered, readOnly, deleteArmed)
	if !hovered && !focused {
		return
	}

	// The trailing gutter is already part of the block's hover area.
	label := theme.Tr("展开", "Expand")
	inset := s.rightContentInset()
	bleed := s.writingBandBleed()
	if s.compactGutter {
		bleed = compactLinkBandBleed
	}
	gap := bleed + theme.Space2
	size, _, lh := s.textMetrics(b.Kind)
	lineH := size * lh
	h := min(lineH, theme.HeightCompact)
	w := 2 * theme.HeightCompact
	var btn ui.Element
	if inset >= w+gap {
		btn = bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
			ID: "expand", Label: label, Style: bui.ButtonSecondary, CompactText: true,
			Width: w, Height: h,
		})
	} else {
		h = min(h, inset-gap)
		w = h
		btn = bui.IconButton(c, icons.ChevronDown, bui.IconButtonOptions{
			ID: "expand", Label: label, Tooltip: label, Size: h, IconSize: theme.IconAction,
		})
	}
	btn.Absolute().Right(-w - gap).Top((lineH - h) / 2).KeepFocus()
	if btn.Clicked() {
		toggle()
		c.Invalidate()
	}
}

func (s *Session) renderFileEmbed(c *ui.Context, line ui.Element, idx int, b *model.Block, link string, focused, hovered, readOnly, deleteArmed bool) {
	id := b.ID
	st := s.fileEmbeds[id]
	if st != nil && st.open && focused && s.focusPending && !readOnly {
		s.toggleEmbed(id, link)
		st = s.fileEmbeds[id]
	}
	if st == nil || !st.open {
		s.renderEmbedLink(c, line, idx, b, focused, hovered, readOnly, deleteArmed, func() { s.toggleEmbed(id, link) })
		return
	}
	if st.preview == nil && !st.loading && !st.missing {
		s.loadEmbed(id, st)
	}
	pal := theme.Ocean()
	radius := theme.RadiusMenuG
	card := ui.Column(c.Key("file-preview")).FillWidth().Radius(radius).ClipInset(0, 0, 0, 0, radius).Background(pal.Card).Opacity(1)
	if !card.Hovered() {
		st.active = false
	}
	border := pal.Hairline
	if st.active {
		border = pal.Accent.Alpha(0.55)
	}
	card.Border(1, border)
	card.Children(func() {
		ui.Row(c.Key("embed-title")).FillWidth().Height(embedTitleHeight).Padding(0, theme.Space8, 0, theme.Space12).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			bui.FadeText(c.Key("name"), b.PlainText()).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text).Grow(1).MinWidth(0).Shrink(1)
			if st.missing {
				ui.Text(c, theme.Tr("文件不可用", "File unavailable")).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
				if !readOnly && bui.ActionButton(c, "relink", theme.Tr("重选文件", "Choose file"), nil, bui.ButtonSecondary, false).Clicked() {
					s.replaceEmbed(id, st)
				}
			} else {
				if st.preview != nil {
					if page, total := st.preview.Pages(); total > 0 {
						ui.Text(c, fmt.Sprintf("%d / %d", page, total)).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
					}
				}
				if bui.IconButton(c, icons.LinkOpen, bui.IconButtonOptions{ID: "open-tab", Tooltip: theme.Tr("在标签页打开", "Open in tab"), Size: theme.HeightCompact}).Clicked() {
					s.openEmbedTab(c.Services(), link)
				}
			}
			embedSwitch(c, true, func() { s.toggleEmbed(id, link) })
		})
		if st.missing || st != s.fileEmbeds[id] {
			return
		}
		ui.Box(c.Key("embed-content")).FillWidth().Height(s.scale(st.height)).Clip().Children(func() {
			if st.preview != nil {
				st.preview.Render(c)
			}
			if !st.active {
				cover := ui.Box(c.Key("activate")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Label(theme.Tr("点击在预览内滚动", "Click to scroll preview")).Cursor(ui.CursorDefault)
				if cover.Clicked() {
					st.active = true
					c.Invalidate()
				}
			}
		})
		s.renderEmbedGrip(c, &st.height, &st.resizing, func() { s.persistEmbedState(id, st) })
	})
}

func (s *Session) renderEmbedGrip(c *ui.Context, height *float32, resizing *bool, persist func()) {
	pal := theme.Ocean()
	grip := ui.Box(c.Key("embed-height")).FillWidth().Height(14).Cursor(ui.CursorResizeNS).Focusable().Label(theme.Tr("拖动调节高度，双击重置", "Drag to resize, double-click to reset"))
	if grip.Focused() {
		if c.Shortcut(0, ui.KeyDown) {
			*height = min(maxEmbedHeight, *height+20)
			persist()
			c.Invalidate()
		}
		if c.Shortcut(0, ui.KeyUp) {
			*height = max(minEmbedHeight, *height-20)
			persist()
			c.Invalidate()
		}
	}
	_, dy, held := grip.Dragged()
	if held {
		*resizing = true
		if dy != 0 {
			*height = max(minEmbedHeight, min(maxEmbedHeight, *height+dy/s.scale(1)))
			c.Invalidate()
		}
	} else if *resizing {
		*resizing = false
		persist()
	}
	if grip.DoubleClicked() {
		*height = defaultEmbedHeight
		*resizing = false
		persist()
		c.Invalidate()
	}
	color := pal.TextSecondary
	if held || grip.Hovered() {
		color = pal.Accent
	}
	grip.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + (r.W-theme.Space24)/2, Y: r.Y + (r.H-theme.Space4)/2, W: theme.Space24, H: theme.Space4}, color, theme.RadiusPill)
	})
}
