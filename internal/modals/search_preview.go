package modals

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"block/internal/editor"
	"block/internal/files"
	"block/internal/markdown"
	"block/internal/model"
	"block/internal/theme"
	internalui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	searchListDefaultWidth   float32 = 280
	searchListMinWidth       float32 = 180
	searchListMaxWidth       float32 = 520
	searchPreviewMinWidth    float32 = 240
	searchPreviewMinCardW    float32 = 560 // 比这窄就只留列表，不放预览
	searchPreviewPadX        float32 = theme.Space20
	searchPreviewMaxBytes            = 2 << 20
	searchPreviewRenderBytes         = 512 << 10 // 比这大的笔记不整篇渲染，只列命中的行
	searchPreviewMaxExcerpts         = 6
	searchPreviewLineCap             = 480
)

// searchExcerpt 是预览里的一段：文件里命中的一整行（太长时截取命中附近）。
// line 为 0 表示只有标题命中，这段是笔记开头。
type searchExcerpt struct {
	line  int
	text  string
	marks [][2]int
}

// searchPreview 缓存当前选中结果的预览，换选中项或改关键词才重新读文件。
// 一般是整篇笔记用编辑器同款渲染（doc）；文件太大或读不出来时退回只列命中的行（excerpts）。
type searchPreview struct {
	key      string
	doc      *editor.Session
	excerpts []searchExcerpt
	lines    int // 命中处数（整篇渲染时）或命中行数（只列命中行时）
}

var searchPreviewCodec = markdown.NewCodec()

func (st *searchPaletteState) previewFor(hit model.SearchHit, query string) *searchPreview {
	key := hit.Path + "\x00" + strings.TrimSpace(query) + "\x00" + strconv.Itoa(hit.Line)
	if st.preview.key != key {
		st.closePreview()
		st.preview = buildSearchPreview(hit, query)
		st.preview.key = key
		if st.previewScroll != nil {
			st.previewScroll.ScrollTo(0, 0)
		}
	}
	return &st.preview
}

func (st *searchPaletteState) closePreview() {
	if st.preview.doc != nil {
		st.preview.doc.ClosePreview()
	}
	st.preview = searchPreview{}
}

// noteDocForPreview 把文件内容变成可渲染的文档；不是 Markdown 的文件整篇当代码块显示。
func noteDocForPreview(path, content string) *model.Doc {
	if files.IsMarkdown(path) {
		return searchPreviewCodec.Parse(content)
	}
	fence := "```"
	for strings.Contains(content, fence) {
		fence += "`"
	}
	lang := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	return searchPreviewCodec.Parse(fence + lang + "\n" + strings.TrimRight(content, "\n") + "\n" + fence + "\n")
}

func buildSearchPreview(hit model.SearchHit, query string) searchPreview {
	q := strings.TrimSpace(query)
	var pv searchPreview
	if info, err := os.Stat(hit.Path); err == nil && info.Size() <= searchPreviewRenderBytes {
		if raw, err := os.ReadFile(hit.Path); err == nil && utf8.Valid(raw) {
			pv.doc = editor.NewNotePreview(hit.Path, noteDocForPreview(hit.Path, string(raw)), searchPreviewCodec)
			pv.lines = pv.doc.HighlightSearch(q)
			return pv
		}
	}
	if q != "" {
		if info, err := os.Stat(hit.Path); err == nil && info.Size() <= searchPreviewMaxBytes {
			if raw, err := os.ReadFile(hit.Path); err == nil && utf8.Valid(raw) {
				for i, line := range strings.Split(string(raw), "\n") {
					line = strings.TrimRight(line, "\r")
					marks := files.FindBodyHighlights(line, q)
					if len(marks) == 0 {
						continue
					}
					pv.lines++
					if len(pv.excerpts) < searchPreviewMaxExcerpts {
						text, m := clipPreviewLine(line, marks)
						pv.excerpts = append(pv.excerpts, searchExcerpt{line: i + 1, text: text, marks: m})
					}
				}
			}
		}
	}
	if len(pv.excerpts) == 0 && strings.TrimSpace(hit.Snippet) != "" {
		text, m := clipPreviewLine(hit.Snippet, files.FindBodyHighlights(hit.Snippet, q))
		pv.excerpts = []searchExcerpt{{line: hit.Line, text: text, marks: m}}
		if hit.Line > 0 {
			pv.lines = 1
		}
	}
	pv.doc = editor.NewNotePreview(hit.Path, excerptDocForPreview(hit, pv.excerpts), searchPreviewCodec)
	pv.doc.HighlightSearch(q)
	return pv
}

func excerptDocForPreview(hit model.SearchHit, excerpts []searchExcerpt) *model.Doc {
	label := hit.Title
	if label == "" {
		label = searchFolderName(hit.Path)
	}
	var blocks []model.Block
	if label != "" {
		b := model.Block{ID: model.NewBlockID(), Kind: model.BlockHeading3}
		b.SetText(label)
		blocks = append(blocks, b)
	}
	for _, ex := range excerpts {
		where := theme.Tr("开头", "Beginning")
		if ex.line > 0 {
			where = theme.Tr(fmt.Sprintf("第 %d 行", ex.line), fmt.Sprintf("Line %d", ex.line))
		}
		meta := model.Block{ID: model.NewBlockID(), Kind: model.BlockQuote}
		meta.SetText(where)
		blocks = append(blocks, meta)
		body := model.Block{ID: model.NewBlockID(), Kind: model.BlockParagraph}
		body.SetText(ex.text)
		blocks = append(blocks, body)
	}
	if len(blocks) == 0 {
		return model.NewEmptyDoc()
	}
	return &model.Doc{Blocks: blocks}
}

// clipPreviewLine 去掉行首空白；行太长时只留命中附近一段，前后补「…」。
func clipPreviewLine(line string, marks [][2]int) (string, [][2]int) {
	trimmed := strings.TrimLeft(line, " \t")
	shift := len(line) - len(trimmed)
	start, end := 0, len(trimmed)
	if len(trimmed) > searchPreviewLineCap {
		first := 0
		if len(marks) > 0 {
			first = max(marks[0][0]-shift, 0)
		}
		start = max(first-searchPreviewLineCap/4, 0)
		for start > 0 && !utf8.RuneStart(trimmed[start]) {
			start--
		}
		end = min(start+searchPreviewLineCap, len(trimmed))
		for end < len(trimmed) && !utf8.RuneStart(trimmed[end]) {
			end--
		}
	}
	prefix, suffix := "", ""
	if start > 0 {
		prefix = "…"
	}
	if end < len(trimmed) {
		suffix = "…"
	}
	text := prefix + trimmed[start:end] + suffix
	off := shift + start - len(prefix)
	var out [][2]int
	for _, r := range marks {
		s, e := r[0]-off, r[1]-off
		lo, hi := len(prefix), len(prefix)+end-start
		s, e = max(s, lo), min(e, hi)
		if s < e {
			out = append(out, [2]int{s, e})
		}
	}
	return text, out
}

func searchMatchCountText(n int) string {
	if theme.IsEn() {
		if n == 1 {
			return "1 match"
		}
		return fmt.Sprintf("%d matches", n)
	}
	return fmt.Sprintf("%d 处", n)
}

// renderSearchPreview 是右边的预览：顶上一行位置与命中标签，下面整篇笔记按编辑器的样子渲染、
// 标出每一处命中并滚到第一处；底部提示回车打开到哪一行。
func renderSearchPreview(pal theme.Palette, st *searchPaletteState, hit model.SearchHit, meta searchHitMeta, query string, paneW float32, bg style.Color) {
	pv := st.previewFor(hit, query)
	hasHeader := meta.folder != "" || pv.lines > 0 || meta.titleMatch

	pane := ui.Column().Key("search-preview").Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Background(bg))
	internalui.Probe(pane, "search-preview")
	pane.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hasHeader {
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.NoShrink(true), style.Padding(theme.Space12, searchPreviewPadX, theme.Space4, searchPreviewPadX), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				if meta.folder != "" {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(meta.folder).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.Shrink(1))
				} else {
					ui.Box().Style(style.Grow(1), style.MinWidth(0))
				}
				switch {
				case pv.lines > 0:
					internalui.CountTag(searchMatchCountText(pv.lines), true)
				case meta.titleMatch:
					internalui.SemanticTag(internalui.TagOptions{
						Label:   theme.Tr("标题匹配", "Title match"),
						Tone:    internalui.TagAccent,
						Pill:    true,
						Compact: true,
					})
				}
			})
		}
		if st.previewScroll == nil {
			st.previewScroll = ui.NewScrollState()
		}
		scroll := internalui.Scroll(st.previewScroll).Key("search-preview-scroll").Style(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
			style.Padding(theme.Space8, searchPreviewPadX, theme.Space16, searchPreviewPadX), style.Gap(theme.Space12),
		)
		scroll.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pv.doc != nil {
				ui.Column().Key("search-preview-doc:"+pv.key).Style(style.Width(style.Fill), style.MinWidth(0)).Children(func() {
					pv.doc.Render(max(paneW-2*searchPreviewPadX, 160), true)
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(pv.excerpts) > 0 && pv.lines > len(pv.excerpts) {
				more := pv.lines - len(pv.excerpts)
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(theme.Tr(fmt.Sprintf("还有 %d 处", more), fmt.Sprintf("%d more", more))).
					Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
			}
		})
		open := theme.Tr("打开", "Open")
		if hit.Line > 0 {
			open = theme.Tr(fmt.Sprintf("打开到第 %d 行", hit.Line), fmt.Sprintf("Open at line %d", hit.Line))
		}
		ui.Row().Key("search-preview-open").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(theme.Space8, searchPreviewPadX, theme.Space12, searchPreviewPadX), style.Gap(theme.Space6), style.Align(style.Center), style.Justify(style.End)).Children(func() {
			internalui.Keycap("↵")
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(open).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
		})
	})
}
