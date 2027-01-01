package app

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
	codeed "github.com/egoist/mygo/ui/editor"
)

// Tiny nested values can need much more index space than plain strings.
// Decline the entire preview on overflow, never expose a partial document.
const (
	structureMaxNodes = 250_000
	structureMaxDepth = 512
)

type structureView struct {
	format   string
	buffer   *codeed.Buffer
	version  uint64
	pending  <-chan *structureTree
	tree     *structureTree
	previous *structureTree
}

func newStructureView(path string) *structureView {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".yml":
		return &structureView{format: "YAML"}
	case ".json", ".jsonl", ".ndjson", ".xml", ".yaml", ".toml", ".jsonc", ".json5":
		return &structureView{format: strings.ToUpper(ext[1:])}
	}
	return nil
}

type structureNode struct {
	name       string
	start, end int
	children   []int
	array      bool
}

type structureTree struct {
	text            string
	nodes           []structureNode
	roots           []int
	outline         ui.OutlineState[int]
	selected        int
	revealSelection bool
	badLine         int
	tooLarge        bool
}

func (s *TabSurface) structureSnapshot() *structureTree {
	v := s.structureView
	buf := s.ensureCodeState().Buffer
	snap := buf.Snapshot()
	if buf != v.buffer || snap.Version() != v.version {
		if v.buffer != buf {
			v.previous = nil
		} else if v.tree != nil && len(v.tree.roots) > 0 {
			v.previous = v.tree
		}
		v.buffer, v.version, v.tree, v.pending = buf, snap.Version(), nil, nil
		format := v.format
		parse := func() *structureTree {
			text := snap.Slice(0, snap.Len())
			switch format {
			case "YAML", "TOML", "JSONC", "JSON5":
				return parseConfigTree(text, format)
			case "XML":
				return parseXMLTree(text)
			}
			return parseJSONTree(text, format != "JSON")
		}
		switch {
		case int64(snap.Len()) > files.PreviewLimit:
			v.tree = &structureTree{tooLarge: true}
		case snap.Len() > files.HighlightLimit && s.OnRedraw != nil:
			// An obsolete parse only writes to its own buffered channel.
			done, redraw := make(chan *structureTree, 1), s.OnRedraw
			v.pending = done
			go func() { done <- parse(); redraw() }()
		default:
			v.tree = parse()
		}
	}
	if v.pending != nil {
		select {
		case v.tree = <-v.pending:
			v.pending = nil
		default:
			return nil
		}
	}
	t := v.tree
	if t.outline.Generation == 0 {
		t.selected = -1
		if v.previous != nil && len(t.roots) > 0 {
			t.restoreOutline(v.previous)
			v.previous = nil
		} else if len(t.roots) == 1 || v.format == "XML" {
			for _, id := range t.roots {
				if len(t.nodes[id].children) > 0 {
					t.outline.Open.Add(id)
				}
			}
		}
		t.outline.List.Selected = &t.selected
		t.outline.Generation = 1
	}
	return t
}

// Node IDs are local to a parse. Match each sibling by name and occurrence
// under the same parent, including array indices and repeated XML elements.
func (t *structureTree) restoreOutline(old *structureTree) {
	selected := -1
	if old.selection() != nil {
		selected = old.outline.Item(old.selected)
	}
	row := 0
	var walk func([]int, []int, bool)
	walk = func(before, after []int, visible bool) {
		var byName map[string][]int
		for i, id := range after {
			n := &t.nodes[id]
			prev := -1
			if byName == nil && i < len(before) && old.nodes[before[i]].name == n.name {
				prev = before[i]
			} else if i < len(before) || byName != nil {
				if byName == nil {
					byName = make(map[string][]int)
					for _, k := range before[i:] {
						name := old.nodes[k].name
						byName[name] = append(byName[name], k)
					}
				}
				if matches := byName[n.name]; len(matches) > 0 {
					prev, byName[n.name] = matches[0], matches[1:]
				}
			}
			if visible {
				if prev >= 0 && prev == selected {
					t.selected = row
				}
				row++
			}
			if prev >= 0 && len(n.children) > 0 {
				open := old.outline.Open.Has(prev)
				if open {
					t.outline.Open.Add(id)
				}
				walk(old.nodes[prev].children, n.children, visible && open)
			}
		}
	}
	walk(old.roots, t.roots, true)
	if t.selected >= 0 {
		t.outline.List.ScrollIntoView(t.selected)
	}
}

func (t *structureTree) selection() *structureNode {
	if t.selected < 0 || t.selected >= t.outline.Rows() {
		return nil
	}
	return &t.nodes[t.outline.Item(t.selected)]
}

func (s *TabSurface) revealStructure(c *ui.Context, n *structureNode) {
	// Place the caret at the start, even on very large nested objects.
	s.code.Select(n.end, n.start)
	s.selectFileSource(c, true)
}

func (s *TabSurface) renderStructure(c *ui.Context) {
	s.applyPendingSaveResult()
	pal := theme.Ocean()
	t := s.structureSnapshot()
	format := s.structureView.format
	if t == nil {
		ui.Box(c).Fill().Center().Children(func() { bui.SparkleLoader(c, theme.IconRow, pal.TextSecondary, pal.Accent) })
		return
	}
	if len(t.roots) == 0 {
		msg := theme.Tr("空文件", "Empty file")
		if strings.TrimSpace(strings.TrimPrefix(t.text, "\ufeff")) != "" {
			msg = theme.Tr("无可显示结构", "No structure to show")
		}
		if t.tooLarge {
			msg = theme.Tr("文件过大或嵌套过深，无法预览", "Too large or deeply nested to preview")
		}
		if t.badLine > 0 {
			msg = fmt.Sprintf(theme.Tr("%s 第 %d 行附近格式有误。", "Invalid %s near line %d."), format, t.badLine)
		}
		s.renderFilePreviewError(c, msg)
		return
	}
	stage := ui.Column(c.Key("structure:" + s.Path)).Fill().MinWidth(0).Clip().Background(pal.Paper)
	stage.Children(func() {
		tree := t.renderOutline(c, stage.LayoutBounds().W, format)
		bui.AutoHideScrollbars(c, tree)
		bui.Probe(tree, "structure-tree")
		if s.focusPending && s.shortcutsAllowed {
			s.focusPending = false
			tree.Focus()
		}
		svc := c.Services()
		tree.HandleInput(func(ev ui.InputEvent) bool {
			if filePreviewCopy(ev) {
				if n := t.selection(); n != nil {
					svc.WriteClipboard(t.text[n.start:n.end])
					return true
				}
			}
			return false
		})
		n := t.selection()
		if tree.Submitted() && n != nil {
			id := t.outline.Item(t.selected)
			switch {
			case len(n.children) == 0:
				s.revealStructure(c, n)
			case t.outline.Open.Has(id):
				t.outline.Open.Remove(id)
			default:
				t.outline.Open.Add(id)
			}
			c.Invalidate()
		}
		bui.Divider(c)
		ui.Row(c).FillWidth().Height(theme.HeightControl + theme.Space4).Shrink(0).PaddingX(theme.Space8).Gap(theme.Space4).AlignItems(ui.Center).Children(func() {
			expand := bui.IconButton(c, icons.UnfoldAll, bui.IconButtonOptions{
				ID: "structure-expand", Tooltip: theme.Tr("全部展开", "Expand all"), Disabled: t.outline.Rows() == len(t.nodes),
			}).KeepFocus().Clicked()
			collapse := bui.IconButton(c, icons.FoldAll, bui.IconButtonOptions{
				ID: "structure-collapse", Tooltip: theme.Tr("全部折叠", "Collapse all"), Disabled: t.outline.Open.Len() == 0,
			}).KeepFocus().Clicked()
			if expand || collapse {
				first, last := t.outline.List.Visible()
				t.revealSelection = n != nil && t.selected >= first && t.selected <= last
				if collapse {
					t.outline.Open.Clear()
				} else {
					for i := range t.nodes {
						if len(t.nodes[i].children) > 0 {
							t.outline.Open.Add(i)
						}
					}
				}
				c.Invalidate()
			}
			ui.Box(c).Grow(1)
			if bui.IconButton(c, icons.Copy, bui.IconButtonOptions{ID: "structure-copy", Tooltip: theme.Tr("复制完整片段", "Copy fragment"), Disabled: n == nil}).KeepFocus().Clicked() && n != nil {
				c.WriteClipboardThen(t.text[n.start:n.end], func(err error) {
					if s.OnNotify == nil {
						return
					}
					if err != nil {
						s.OnNotify(theme.Tr("复制片段失败", "Could not copy fragment"), "error")
					} else {
						s.OnNotify(theme.Tr("已复制完整片段", "Fragment copied"), "success")
					}
				})
			}
			if bui.IconButton(c, icons.Source, bui.IconButtonOptions{ID: "structure-reveal", Tooltip: theme.Tr("定位原文", "Locate in source"), Disabled: n == nil}).Clicked() && n != nil {
				s.revealStructure(c, n)
			}
		})
	})
}

func (t *structureTree) renderOutline(c *ui.Context, width float32, format string) ui.Element {
	// Keep the outline's input, virtualization and accessibility. Only our
	// rows paint hover and selection, including the disclosure column.
	th := *c.Theme()
	th.Accent, th.InactiveAccent, th.SurfaceHover = ui.Transparent, ui.Transparent, ui.Transparent
	th.AccentText = th.Text
	previous := -1
	if t.selection() != nil {
		previous = t.outline.Item(t.selected)
	}
	var tree ui.Element
	ui.Themed(c, &th).FillWidth().Grow(1).MinHeight(0).MinWidth(0).Children(func() {
		z, down := theme.Zoom(), bui.PrimaryPointerDown(c)
		t.outline.List.RowHeight = theme.HeightCompact * z
		// Prefix runs immediately before the item callback, also for rows
		// the virtual list adds during layout.
		var prefix ui.OutlineRow
		t.outline.Prefix = func(r ui.OutlineRow) { prefix = r }
		tree = ui.Outline(c.Key("structure-tree"), &t.outline, t.roots, func(id int) []int { return t.nodes[id].children }, func(id int) {
			t.renderRow(c, prefix, id, width, z, format == "XML", down)
			prefix = ui.OutlineRow{}
		}).Fill().MinHeight(0).MinWidth(0).Padding(theme.Space4, theme.Space6).Label(format + theme.Tr(" 结构", " structure"))
	})
	// A large fold can move the chosen item beyond the list's key search
	// window. IDs follow preorder, so the last visible ID at or before the
	// old item is the item itself or its newly collapsed ancestor.
	if previous >= 0 && t.selected < 0 {
		row := sort.Search(t.outline.Rows(), func(i int) bool { return t.outline.Item(i) > previous }) - 1
		t.outline.List.Choose(row)
		c.Invalidate()
	}
	if t.revealSelection {
		t.revealSelection = false
		if t.selected >= 0 {
			t.outline.List.ScrollIntoView(t.selected)
		}
	}
	return tree
}

// Keep full values out of one-line layout. Reveal and copy use the original
// range, including the quotes of strings and the whitespace of a subtree.
func structureExcerpt(s string) string {
	s = strings.ReplaceAll(structurePrefix(s), "\r", " ")
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\t", " ")
}

func structurePrefix(s string) string {
	if len(s) > 512 {
		end := 512
		for end > 0 && !utf8.RuneStart(s[end]) {
			end--
		}
		s = s[:end] + "…"
	}
	return s
}

func structureValueExcerpt(s string) string {
	s = structurePrefix(s)
	// Fold line breaks and their indentation, not spaces inside a string.
	if !strings.ContainsAny(s, "\r\n\t") {
		return s
	}
	var line strings.Builder
	line.Grow(len(s))
	for {
		i := strings.IndexAny(s, "\r\n\t")
		if i < 0 {
			line.WriteString(s)
			return line.String()
		}
		line.WriteString(strings.TrimRight(s[:i], " "))
		s = strings.TrimLeft(s[i:], " \r\n\t")
		if line.Len() > 0 && s != "" {
			line.WriteByte(' ')
		}
	}
}

func (t *structureTree) renderRow(c *ui.Context, r ui.OutlineRow, id int, width, z float32, xml, down bool) {
	n := &t.nodes[id]
	row := ui.Row(c).Grow(1).Basis(0).MinWidth(0).Height(t.outline.List.RowHeight).AlignItems(ui.Center).
		Padding(0, theme.Space8, 0, theme.Space4)
	selected, hovered := t.selection() == n, row.Hovered()
	row.Children(func() {
		// Animate the surface alone so pressing a wide row never shifts its text.
		bg := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(theme.RadiusSM).IgnoreInput(true)
		bui.ChoiceRowSurface(bg, selected, hovered, hovered && down, false)
		indent := min(float32(r.Depth)*theme.Space16*z, max(0, width/3))
		arrow := r.Arrow().Margin(0, 0, 0, indent).Width(theme.HeightMicro * z).FillHeight().Center()
		if r.Branch {
			turn := float32(0)
			if r.Open {
				turn = 90
			}
			angle := arrow.AnimateTo("open", turn, bui.TreeChevronAnim)
			hot, pressed := arrow.Hovered(), arrow.Pressed()
			arrow.Cursor(ui.CursorPointer).Children(func() {
				box := ui.Box(c).Size(theme.HeightMicro*z, theme.HeightMicro*z).Radius(theme.RadiusSM).Center()
				bui.ListRowSurface(box, pressed, hot).Children(func() {
					if angle == 90 {
						icons.Duo(c, icons.ChevronDown, theme.IconInline*z, hot || selected)
					} else {
						icons.Duo(c, icons.ChevronRight, theme.IconInline*z, hot || selected).Rotate(angle)
					}
				})
			})
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).PaddingStart(theme.Space4).Gap(theme.Space8).Clip().Children(func() {
			t.renderValue(c, n, width, z, xml, r.Open)
		})
	})
}

func (t *structureTree) renderValue(c *ui.Context, n *structureNode, width, z float32, xml, open bool) {
	pal := theme.Ocean()
	raw := t.text[n.start:n.end]
	key := structureExcerpt(n.name)
	if strings.TrimSpace(key) == "" {
		key = strconv.Quote(key)
	}
	// Allocate the key and count first. A long excerpt only takes the
	// remaining width, without shrinking even a short key to an ellipsis.
	name := bui.FadeText(c, key).FontWeight(theme.WeightControl).FontSize(theme.FontBody * z).
		FixedLineHeight(theme.LineBody * z).TextColor(pal.Text)
	limit := width / 3
	// Leave room for large array indices and line numbers at high zoom.
	// An ordinary field starting with the same symbols still has a limit.
	if len(key) > 1 && (key[0] == '[' || key[0] == '#') && strings.Trim(key, "#[]0123456789") == "" {
		name.FontFeatures(append(theme.UIFontFeatures(), "tnum")...)
		limit = width / 2
	}
	name.MaxWidth(max(theme.Space24*z, limit))
	bui.RevealFadedText(c, name, name, key)
	if count := len(n.children); count > 0 {
		label := strconv.Itoa(count)
		if !xml {
			if n.array {
				label = "[" + label + "]"
			} else {
				label = "{" + label + "}"
			}
		}
		bui.CountTag(c, label, t.selection() == n)
		if open {
			if !xml {
				return
			}
			// Keep attributes visible when the children replace the XML excerpt.
			raw = t.text[n.start:t.nodes[n.children[0]].start]
		}
	}
	color := pal.TextSecondary
	if !xml && len(n.children) == 0 && len(raw) > 0 {
		switch raw {
		case "true", "false", "null", "NaN", "Infinity":
			color = pal.Link
		default:
			if strings.ContainsRune("0123456789+-.", rune(raw[0])) {
				color = pal.Link
			}
		}
	}
	ui.Text(c, structureValueExcerpt(raw)).FontSize(theme.FontBody * z).FixedLineHeight(theme.LineBody * z).
		SingleLine().Ellipsis("…").Basis(0).Grow(1).MinWidth(0).TextColor(color)
}
