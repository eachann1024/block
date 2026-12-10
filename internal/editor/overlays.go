package editor

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"block/internal/codepreview"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	appUi "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (s *Session) overlayViewport() (vp ui.Rect, winW, winH float32) {
	c := ui.Current()
	winW, winH = appUi.WindowSize(c)
	if winW <= 0 {
		winW = max(s.editorRect.X+s.viewportWidth, s.viewportWidth)
	}
	if winH <= 0 {
		winH = s.viewportHeight
	}
	if winW <= 0 {
		winW = 1024
	}
	if winH <= 0 {
		winH = 720
	}
	vp = ui.Rect{X: 0, Y: 0, W: winW, H: winH}
	if s.scrollRect.W > 0 && s.scrollRect.H > 0 {
		vp = s.scrollRect
	} else if s.editorRect.W > 0 && s.editorRect.H > 0 {
		vp = s.editorRect
	}
	return vp, winW, winH
}

// recordOverlayBtn remembers where a menu-trigger button is, for the menu
// it opens to sit against it. Views are built before layout, so the box is
// read as the button paints (over, if given, is the button's own DrawOver,
// which this one takes the place of); when it moved while a menu is open,
// the menus anchored to it are told to place themselves again.
func (s *Session) recordOverlayBtn(key string, el ui.Element, over ...func(*ui.Painter, ui.Rect)) {
	if key == "" || !el.Valid() {
		return
	}
	if s.overlayBtnEls == nil {
		s.overlayBtnEls = make(map[string]ui.Element)
	}
	if s.overlayBtnRects == nil {
		s.overlayBtnRects = make(map[string]ui.Rect)
	}
	s.overlayBtnEls[key] = el
	if r := el.LayoutBounds(); r.W > 0 && r.H > 0 {
		s.overlayBtnRects[key] = r
	}
	c := ui.Current()
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		for _, fn := range over {
			fn(p, r)
		}
		lb := el.LayoutBounds()
		if lb.W <= 0 || lb.H <= 0 {
			return
		}
		if prev, ok := s.overlayBtnRects[key]; ok && prev == lb {
			return
		}
		s.overlayBtnRects[key] = lb
		if s.hasMenuPopupOpen() || s.hasAnyOverlayOpen() {
			s.bumpOverlayAnchor(c)
		}
	})
}

func (s *Session) recordOverlayPanel(key string, el ui.Element) {
	if key == "" || !el.Valid() {
		return
	}
	if r := el.LayoutBounds(); r.W > 0 && r.H > 0 {
		if s.overlayPanelRects == nil {
			s.overlayPanelRects = make(map[string]ui.Rect)
		}
		s.overlayPanelRects[key] = r
	}
}

func (s *Session) measuredOrEstSize(key string, estW, estH float32) (float32, float32) {
	if r, ok := s.overlayPanelRects[key]; ok {
		if r.W > 0 {
			estW = r.W
		}
		if r.H > 0 {
			estH = r.H
		}
	}
	return estW, estH
}

func (s *Session) clearToolbarBtnRects() {
	for k := range s.overlayBtnRects {
		if strings.HasPrefix(k, "tb-") {
			delete(s.overlayBtnRects, k)
			delete(s.overlayBtnEls, k)
		}
	}
}

func (s *Session) overlayBtnBounds(key string) (ui.Rect, bool) {
	if el, ok := s.overlayBtnEls[key]; ok {
		if el.Valid() {
			if r := el.LayoutBounds(); r.W > 0 && r.H > 0 {
				s.overlayBtnRects[key] = r
				return r, true
			}
		} else {
			delete(s.overlayBtnEls, key)
		}
	}
	if r, ok := s.overlayBtnRects[key]; ok && r.W > 0 && r.H > 0 {
		return r, true
	}
	return ui.Rect{}, false
}

func clampOverlayExtent(v, vpExtent, margin float32) float32 {
	if maxExtent := max(vpExtent-2*margin, 1); v > maxExtent {
		return maxExtent
	}
	return v
}

func editorMenuRowHeight() float32 {
	return appUi.MenuRowHeight()
}

func estimateEditorMenuHeight(itemCount, sepCount int) float32 {
	totalRows := itemCount + sepCount
	if totalRows == 0 {
		return appUi.MenuPx(theme.MenuPadding) * 2
	}
	separatorH := 1 + 2*appUi.MenuPx(theme.MenuSeparatorMarginY)
	h := appUi.MenuPx(theme.MenuPadding)*2 + float32(itemCount)*editorMenuRowHeight() + float32(sepCount)*separatorH
	if totalRows > 1 {
		h += float32(totalRows-1) * appUi.MenuPx(theme.MenuGap)
	}
	return h
}

// --- 1. In-Note Find Bar (Cmd+F) ---

func (s *Session) findCountText() string {
	if s.findQuery == "" {
		return ""
	}
	if len(s.findMatches) == 0 {
		return theme.Tr("无结果", "No results")
	}
	return fmt.Sprintf("%d / %d", s.findCurrent+1, len(s.findMatches))
}

func (s *Session) renderFindBar() {
	if !s.findOpen || s.findBarHidden {
		return
	}
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	vp, winW, _ := s.overlayViewport()
	insetRight := float32(20)
	if glassShell || (vp.W > 0 && vp.W < 420) {
		insetRight = theme.Space8
	}
	maxBarW := max(vp.W-insetRight*2, 220)
	inputW := float32(180)
	if vp.W > 0 && vp.W < 420 {
		inputW = clampFloat32(180-(420-vp.W), 72, 180)
	}

	canReplace := !s.readOnly
	padLeft := theme.Space10
	if canReplace {
		padLeft = theme.Space4
	}
	barW := float32(0)
	if glassShell {
		padLeft = theme.Space4
		maxBarW = max(vp.W-2*insetRight, 0)
		prefixW := theme.IconRow + theme.Space4
		if canReplace {
			prefixW += theme.HeightControl + theme.Space4
		}
		countW := ui.ShapeText(s.findCountText(), style.FontSize(theme.FontMeta), 0).Width
		dividerW := 1 + 2*theme.Space2
		tailW := countW + 2*theme.Space6 + dividerW + 3*theme.HeightControl + 5*theme.Space4
		if canReplace && s.findReplaceOpen {
			oneW := ui.ShapeText(theme.Tr("替换", "Replace"), style.FontSize(theme.FontBody), 0).Width
			allW := ui.ShapeText(theme.Tr("全部替换", "Replace all"), style.FontSize(theme.FontBody), 0).Width
			tailW = max(tailW, oneW+allW+4*theme.Space8+3*theme.Space4)
		}
		chromeW := float32(math.Ceil(float64(prefixW+tailW))) + 2*theme.Space4 + theme.FindBarBorderWidth*2
		barW = min(maxBarW, 180+chromeW)
		inputW = max(barW-chromeW, 0)
	}

	hosted := appUi.HasCornerDockHost()
	if !hosted {
		topOffset := theme.FindBarTopOffset
		if !s.embedded && !s.minimal && glassShell {
			topOffset += theme.GlassTopOverlayClear
		}
		barH := theme.FindBarHeight
		if glassShell && s.findReplaceOpen && !s.readOnly {
			barH += theme.HeightControl + theme.Space4
		}
		topY := clampFloat32(vp.Y+topOffset, vp.Y+theme.Space8, max(vp.Y+vp.H-barH-theme.Space6, vp.Y+theme.Space8))
		rightX := max(winW-(vp.X+vp.W), 0) + insetRight
		appUi.SetCornerDockAnchor(appUi.CornerDockEditor, appUi.CornerDockAnchor{
			Top:   topY,
			Right: rightX,
			Snap:  true,
		})
	}

	appUi.RegisterCornerDockItem(appUi.CornerDockEditor, appUi.CornerDockItem{
		Key:   "find-bar",
		Order: appUi.CornerDockOrderFindBar,
		Render: func() {
			barAttrs := []style.Attr{
				style.MaxWidth(maxBarW), style.Padding(theme.Space4, theme.Space4, theme.Space4, padLeft),
				style.Gap(theme.Space4), style.Origin(1, 0), appUi.PopoverSpringTransition(),
			}
			if glassShell {
				barAttrs = append(barAttrs, style.Width(barW))
			}
			bar := ui.Column().Key("find-bar").Style(barAttrs...)
			appUi.FloatingSurface(bar, appUi.FloatingFindBar)
			s.recordOverlayPanel("find-bar", bar)

			bar.Children(func() {
				row := ui.Row().Key("find-row").Style(style.Gap(theme.Space4), style.Align(style.Center))
				if glassShell {
					row.Style(style.Width(style.Fill))
				}
				row.Children(func() {
					if canReplace {
						glyph, label := icons.ChevronRight, theme.Tr("展开替换", "Show replace")
						if s.findReplaceOpen {
							glyph, label = icons.ChevronDown, theme.Tr("收起替换", "Hide replace")
						}
						toggle := appUi.IconButton(glyph, appUi.IconButtonOptions{
							ID:       "find-replace-toggle",
							Label:    label,
							Tooltip:  label,
							Shortcut: formatShortcutDisplay("⌥⌘F", "Ctrl+H"),
							Size:     theme.HeightControl,
							IconSize: theme.IconInline,
						})
						toggle.OnClick(func() {
							s.findReplaceOpen = !s.findReplaceOpen
							if s.findReplaceOpen {
								s.findReplaceFocusPending = true
							} else {
								s.findFocusPending = true
							}
							appUi.Invalidate()
						})
					}
					icons.DrawAnimated(icons.FindSearch, theme.IconRow, pal.DuoIconColors(pal.TextSecondary), s.findQuery != "")

					querySig := ui.NewSignal(s.findQuery)
					in := ui.TextInputBase(querySig).Placeholder(theme.Tr("查找…", "Find…"))
					inAttrs := []style.Attr{
						style.Width(inputW), style.Height(theme.HeightCompact), style.Padding(0),
						style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody),
						style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.PlaceholderColor(pal.Placeholder),
					}
					if glassShell {
						inAttrs = append(inAttrs, style.MinWidth(0), style.Shrink(1))
					}
					in.Key("find-input").Style(inAttrs...).Label("find-input")
					s.findInputHandle = in.Element
					appUi.InputEditMenu(in.Element)
					in.OnChange(func() {
						s.findQuery = querySig.Peek()
						s.SetFindQuery(s.findQuery)
						appUi.Invalidate()
					})
					in.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter {
							if k.Mods == ui.Shift {
								s.FindPrev()
							} else {
								s.FindNext()
							}
							appUi.Invalidate()
							return true
						}
						if k.Key == ui.KeyF3 && (k.Mods == 0 || k.Mods == ui.Shift) {
							if k.Mods == ui.Shift {
								s.FindPrev()
							} else {
								s.FindNext()
							}
							appUi.Invalidate()
							return true
						}
						if theme.IsMacOS() && k.Key == ui.KeyG && (k.Mods == ui.Cmd || k.Mods == ui.Cmd|ui.Shift) {
							if k.Mods&ui.Shift != 0 {
								s.FindPrev()
							} else {
								s.FindNext()
							}
							appUi.Invalidate()
							return true
						}
						if canReplace && ((!theme.IsMacOS() && k.Mods == ui.Cmd && k.Key == ui.KeyH) ||
							(theme.IsMacOS() && k.Mods == ui.Cmd|ui.Alt && k.Key == ui.KeyF)) {
							s.findReplaceOpen = true
							s.findReplaceFocusPending = true
							appUi.Invalidate()
							return true
						}
						if k.Key == ui.KeyEscape {
							s.CloseFind()
							appUi.Invalidate()
							return true
						}
						if k.Key == ui.KeyTab && k.Mods == 0 && canReplace {
							s.findReplaceOpen = true
							s.findReplaceFocusPending = true
							appUi.Invalidate()
							return true
						}
						if k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift) {
							return true
						}
						return false
					}))
					if s.findFocusPending {
						in.Focus()
						s.findFocusPending = false
					}

					ui.Row().Style(style.Padding(0, theme.Space6, 0, theme.Space6), style.Align(style.Center)).Children(func() {
						ui.Text(s.findCountText()).Style(style.FontSize(theme.FontMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true))
					})

					ui.Box().Style(style.Width(1), style.Height(theme.IconChrome), style.Margin(0, theme.Space2), style.Background(pal.SidebarBorder))

					prevBtn := appUi.IconButton(icons.ChevronUp, appUi.IconButtonOptions{
						ID:       "find-prev",
						Label:    theme.Tr("上一处", "Previous match"),
						Tooltip:  theme.Tr("上一处", "Previous match"),
						Shortcut: formatShortcutDisplay("⇧↩", "Shift+Enter"),
						Size:     theme.HeightControl,
						IconSize: theme.IconInline,
						Disabled: len(s.findMatches) == 0,
					})
					if len(s.findMatches) > 0 {
						prevBtn.OnClick(func() {
							s.FindPrev()
							appUi.Invalidate()
						})
					}

					nextBtn := appUi.IconButton(icons.ChevronDown, appUi.IconButtonOptions{
						ID:       "find-next",
						Label:    theme.Tr("下一处", "Next match"),
						Tooltip:  theme.Tr("下一处", "Next match"),
						Shortcut: formatShortcutDisplay("↩", "Enter"),
						Size:     theme.HeightControl,
						IconSize: theme.IconInline,
						Disabled: len(s.findMatches) == 0,
					})
					if len(s.findMatches) > 0 {
						nextBtn.OnClick(func() {
							s.FindNext()
							appUi.Invalidate()
						})
					}

					closeBtn := appUi.IconButton(icons.Close, appUi.IconButtonOptions{
						ID:       "find-close",
						Label:    theme.Tr("关闭查找", "Close find"),
						Tooltip:  theme.Tr("关闭查找", "Close find"),
						Shortcut: "Esc",
						Size:     theme.HeightControl,
						IconSize: theme.IconInline,
					})
					closeBtn.OnClick(func() {
						s.CloseFind()
						appUi.Invalidate()
					})
				})
				if canReplace && s.findReplaceOpen {
					s.renderFindReplaceRow(inputW)
				}
			})
		},
	})
	if !hosted {
		appUi.RenderCornerDocks()
	}
}

func (s *Session) renderFindReplaceRow(inputW float32) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	row := ui.Row().Key("find-replace-row").Style(style.Gap(theme.Space4), style.Align(style.Center))
	if glassShell {
		row.Style(style.Width(style.Fill))
	}
	row.Children(func() {
		lead := ui.Box().Style(style.Width(theme.HeightControl+theme.Space4+theme.IconRow), style.Height(theme.IconRow))
		if glassShell {
			lead.Style(style.Shrink(0))
		}

		repSig := ui.NewSignal(s.findReplace)
		in := ui.TextInputBase(repSig).Placeholder(theme.Tr("替换为…", "Replace…"))
		inAttrs := []style.Attr{
			style.Width(inputW), style.Height(theme.HeightCompact), style.Padding(0),
			style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody),
			style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.PlaceholderColor(pal.Placeholder),
		}
		if glassShell {
			inAttrs = append(inAttrs, style.MinWidth(0), style.Shrink(1))
		}
		in.Key("find-replace-input").Style(inAttrs...).Label("find-replace-input")
		s.findReplaceHandle = in.Element
		appUi.InputEditMenu(in.Element)
		in.OnChange(func() {
			s.findReplace = repSig.Peek()
			appUi.Invalidate()
		})
		in.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEnter && k.Mods == ui.Cmd:
				s.findReplace = k.Text()
				s.ReplaceAllFind()
				appUi.Invalidate()
				return true
			case k.Key == ui.KeyEnter && k.Mods == 0:
				s.findReplace = k.Text()
				s.ReplaceCurrentFind()
				appUi.Invalidate()
				return true
			case k.Key == ui.KeyF3 && (k.Mods == 0 || k.Mods == ui.Shift):
				if k.Mods == ui.Shift {
					s.FindPrev()
				} else {
					s.FindNext()
				}
				appUi.Invalidate()
				return true
			case theme.IsMacOS() && k.Key == ui.KeyG && (k.Mods == ui.Cmd || k.Mods == ui.Cmd|ui.Shift):
				if k.Mods&ui.Shift != 0 {
					s.FindPrev()
				} else {
					s.FindNext()
				}
				appUi.Invalidate()
				return true
			case k.Key == ui.KeyEscape:
				s.CloseFind()
				appUi.Invalidate()
				return true
			case k.Key == ui.KeyTab && k.Mods == ui.Shift:
				s.findFocusPending = true
				appUi.Invalidate()
				return true
			case k.Key == ui.KeyTab && k.Mods == 0:
				return true
			}
			return false
		}))
		if s.findReplaceFocusPending {
			in.Focus()
			s.findReplaceFocusPending = false
		}

		ui.Box().Style(style.Grow(1))
		none := len(s.findMatches) == 0
		one := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
			ID: "find-replace-one", Label: theme.Tr("替换", "Replace"), Style: appUi.ButtonGhost,
			Height: theme.HeightControl, PaddingX: theme.Space8, RegularWeight: true, Disabled: none,
		})
		if !none {
			one.OnClick(func() {
				s.ReplaceCurrentFind()
				appUi.Invalidate()
			})
		}
		all := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
			ID: "find-replace-all", Label: theme.Tr("全部替换", "Replace all"), Style: appUi.ButtonGhost,
			Height: theme.HeightControl, PaddingX: theme.Space8, RegularWeight: true, Disabled: none,
		})
		if !none {
			all.OnClick(func() {
				s.ReplaceAllFind()
				appUi.Invalidate()
			})
		}
	})
}

// --- 2. Single-Row Adaptive Selection Floating Toolbar & Format Popovers ---

type toolbarItemKind uint8

const (
	tbAIRewrite toolbarItemKind = iota
	tbComment
	tbReaction
	tbBold
	tbItalic
	tbUnderline
	tbStrike
	tbCode
	tbPalette
	tbLink
)

type toolbarItemSpec struct {
	Kind       toolbarItemKind
	ID         string
	Group      uint8
	Width      float32
	Icon       icons.Icon
	Label      string
	Shortcut   string
	HasSubmenu bool
}

func (s *Session) enabledToolbarItems(caps toolbarCaps) []toolbarItemSpec {
	var items []toolbarItemSpec
	btnW := appUi.MenuPx(theme.HeightCompact)
	if !s.aiDisabled && !s.readOnly && s.isMarkdownNote() && s.canReplaceSelection() && s.hasNonEmptySelection() {
		items = append(items, toolbarItemSpec{
			Kind: tbAIRewrite, ID: "tb-ai", Group: 0, Width: btnW,
			Icon: icons.Sparkles, Label: theme.Tr("AI 改写", "AI Rewrite"),
		})
	}
	if !s.minimal {
		items = append(items,
			toolbarItemSpec{
				Kind: tbComment, ID: "tb-comment", Group: 1, Width: btnW,
				Icon: icons.TbComment, Label: theme.Tr("添加批注", "Add annotation"),
				Shortcut: formatShortcutDisplay("⌥⌘M", "Ctrl+Alt+M"),
			},
			toolbarItemSpec{
				Kind: tbReaction, ID: "tb-reaction", Group: 1, Width: btnW,
				Icon: icons.TbReaction, Label: theme.Tr("添加表情回应", "Add reaction"),
			},
		)
	}
	if caps.RichText {
		if caps.Bold {
			items = append(items, toolbarItemSpec{
				Kind: tbBold, ID: "tb-bold", Group: 3, Width: btnW,
				Icon: icons.TbBold, Label: theme.Tr("粗体", "Bold"),
				Shortcut: formatShortcutDisplay("⌘B", "Ctrl+B"),
			})
		}
		items = append(items,
			toolbarItemSpec{
				Kind: tbItalic, ID: "tb-italic", Group: 3, Width: btnW,
				Icon: icons.TbItalic, Label: theme.Tr("斜体", "Italic"),
				Shortcut: formatShortcutDisplay("⌘I", "Ctrl+I"),
			},
			toolbarItemSpec{
				Kind: tbUnderline, ID: "tb-underline", Group: 3, Width: btnW,
				Icon: icons.TbUnderline, Label: theme.Tr("下划线", "Underline"),
				Shortcut: formatShortcutDisplay("⌘U", "Ctrl+U"),
			},
			toolbarItemSpec{
				Kind: tbStrike, ID: "tb-strike", Group: 3, Width: btnW,
				Icon: icons.TbStrike, Label: theme.Tr("删除线", "Strikethrough"),
				Shortcut: formatShortcutDisplay("⇧⌘S", "Ctrl+Shift+S"),
			},
			toolbarItemSpec{
				Kind: tbCode, ID: "tb-code", Group: 3, Width: btnW,
				Icon: icons.TbCode, Label: theme.Tr("行内代码", "Inline code"),
				Shortcut: formatShortcutDisplay("⌘E", "Ctrl+E"),
			},
			toolbarItemSpec{
				Kind: tbPalette, ID: "tb-palette", Group: 3, Width: appUi.MenuPx(41),
				Icon: icons.TbPalette, Label: theme.Tr("文本与高亮颜色", "Text and highlight color"), HasSubmenu: true,
			},
		)
	}
	if caps.Link {
		items = append(items, toolbarItemSpec{
			Kind: tbLink, ID: "tb-link", Group: 5, Width: btnW,
			Icon: icons.TbLink, Label: theme.Tr("链接", "Link"),
			Shortcut: formatShortcutDisplay("⇧⌘K", "Ctrl+Shift+K"),
		})
	}
	return items
}

func sequenceToolbarWidth(items []toolbarItemSpec, withMore bool) float32 {
	if len(items) == 0 && !withMore {
		return 0
	}
	w := appUi.MenuPx(14)
	if theme.GlassShellEnabled() {
		w = 2 * appUi.MenuPx(theme.Space4)
	}
	sameGap := appUi.MenuPx(2)
	groupGap := appUi.MenuPx(13)
	hasPrev := false
	var prevGroup uint8
	for _, it := range items {
		if hasPrev {
			if prevGroup == it.Group {
				w += sameGap
			} else {
				w += groupGap
			}
		}
		w += it.Width
		prevGroup = it.Group
		hasPrev = true
	}
	if withMore {
		if hasPrev {
			w += groupGap
		}
		w += appUi.MenuPx(28)
	}
	return w
}

func splitForRoom(enabled []toolbarItemSpec, room float32) (keep int, width float32) {
	full := sequenceToolbarWidth(enabled, false)
	if full <= room {
		return len(enabled), full
	}
	for k := len(enabled) - 1; k >= 0; k-- {
		if w := sequenceToolbarWidth(enabled[:k], true); w <= room {
			return k, w
		}
	}
	return 0, sequenceToolbarWidth(nil, true)
}

func (s *Session) toolbarItemActive(kind toolbarItemKind) bool {
	switch kind {
	case tbBold:
		return s.selectionHasMark(model.MarkBold)
	case tbItalic:
		return s.selectionHasMark(model.MarkItalic)
	case tbUnderline:
		return s.selectionHasMark(model.MarkUnderline)
	case tbStrike:
		return s.selectionHasMark(model.MarkStrike)
	case tbCode:
		return s.selectionHasMark(model.MarkCode)
	case tbPalette:
		fg, bg := s.selectionColors()
		return fg != "default" || bg != "default" || s.toolbarPop == "palette"
	case tbLink:
		return s.selectionLinkURL() != "" || s.toolbarPop == "link"
	case tbComment:
		return s.toolbarPop == "comment"
	case tbReaction:
		return s.toolbarPop == "reactions"
	default:
		return false
	}
}

func (s *Session) runToolbarItem(kind toolbarItemKind, fromMore bool) {
	if fromMore && kind != tbPalette {
		s.toolbarPop = ""
	}
	switch kind {
	case tbAIRewrite:
		s.OpenInlineAIOnSelection()
	case tbComment:
		s.toggleToolbarPop("comment")
	case tbReaction:
		s.toggleToolbarPop("reactions")
	case tbBold:
		s.ToggleMarkOnSelection(model.MarkBold)
	case tbItalic:
		s.ToggleMarkOnSelection(model.MarkItalic)
	case tbUnderline:
		s.ToggleMarkOnSelection(model.MarkUnderline)
	case tbStrike:
		s.ToggleMarkOnSelection(model.MarkStrike)
	case tbCode:
		s.ToggleMarkOnSelection(model.MarkCode)
	case tbPalette:
		s.toggleToolbarPop("palette")
	case tbLink:
		if s.toolbarPop != "link" {
			s.linkDraft = s.selectionLinkURL()
			s.linkFocusPending = true
		}
		s.toggleToolbarPop("link")
	}
}

func runeOffsetToUTF16(text string, runeOff int) int {
	if runeOff <= 0 || text == "" {
		return 0
	}
	units := 0
	i := 0
	for _, r := range text {
		if i >= runeOff {
			break
		}
		units += utf16.RuneLen(r)
		i++
	}
	return units
}

func (s *Session) selectionAnchorRect(vp ui.Rect) (rect ui.Rect, isWholeTable bool, visible bool) {
	return s.selectionSpanRects(vp, false)
}

func (s *Session) selectionComposerAnchorRect(vp ui.Rect) (rect ui.Rect, visible bool) {
	r, _, ok := s.selectionSpanRects(vp, true)
	return r, ok
}

func (s *Session) selectionSpanRects(vp ui.Rect, union bool) (rect ui.Rect, isWholeTable bool, visible bool) {
	if s.doc == nil || !s.hasNonEmptySelection() {
		return ui.Rect{}, false, false
	}
	a, b := s.orderedSelection()
	if a.Block < 0 || a.Block >= len(s.doc.Blocks) {
		return ui.Rect{}, false, false
	}
	hasVP := s.scrollRect.W > 0 && s.scrollRect.H > 0
	inVP := func(r ui.Rect) bool {
		if !hasVP {
			return true
		}
		return r.Y+r.H > vp.Y && r.Y < vp.Y+vp.H
	}

	if a.Block == b.Block && s.doc.Blocks[a.Block].Kind == model.BlockTable {
		blk := &s.doc.Blocks[a.Block]
		rlen := s.blockSelectionLen(a.Block)
		if a.Offset == 0 && b.Offset >= rlen {
			if r, ok := s.blockRect(blk.ID); ok && r.W > 0 {
				tbl := ui.Rect{
					X: r.X + s.leftContentGutter(),
					Y: r.Y,
					W: max(r.W-s.leftContentGutter()-s.rightContentInset(), 40),
					H: r.H,
				}
				return tbl, true, inVP(tbl)
			}
		} else if blk.Table != nil {
			if row, col, _, _, ok := tableCellAtRuneRange(blk.Table, a.Offset, b.Offset); ok {
				if cr, okC := s.tableCellRect(blk.ID, row, col); okC && cr.W > 0 {
					return cr, false, inVP(cr)
				}
			}
		}
	}

	var best ui.Rect
	found := false
	sawMeasured := false
	mergeCand := func(cand ui.Rect) bool {
		if !inVP(cand) {
			return false
		}
		if !found {
			best = cand
			found = true
			return true
		}
		if union {
			x0 := min(best.X, cand.X)
			y0 := min(best.Y, cand.Y)
			x1 := max(best.X+best.W, cand.X+cand.W)
			y1 := max(best.Y+best.H, cand.Y+cand.H)
			best = ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
			return true
		}
		if cand.Y < best.Y {
			best = cand
		}
		return true
	}
	for idx := a.Block; idx <= b.Block && idx < len(s.doc.Blocks); idx++ {
		if a.Block != b.Block && idx == b.Block && b.Offset == 0 && s.blockSelectionLen(idx) > 0 {
			break
		}
		// Shaping offscreen blocks on every frame makes large selections stall.
		if r, ok := s.blockRect(s.doc.Blocks[idx].ID); ok && r.H > 0 && !inVP(r) {
			sawMeasured = true
			continue
		}
		lo, hi, _, selOk := s.blockSelectionSpanRange(idx)
		if !selOk || hi <= lo {
			continue
		}
		blk := &s.doc.Blocks[idx]
		if tr, ok := s.blockTextRect(blk.ID); ok && tr.W > 0 && tr.H > 0 {
			sawMeasured = true
			var layout *appUi.TextLayout
			var plain string
			if blk.Kind == model.BlockCode || blk.Kind == model.BlockRawHTML {
				plain = blk.Code
				layout = s.cachedShapeBlock(blk.ID, plain, nil, 0, resolvedCodeFont(), s.codeFontSize(), theme.WeightRegular, 1.5, tr.W, false)
			} else if blk.Kind != model.BlockTable && blk.Kind != model.BlockImage && blk.Kind != model.BlockDivider {
				plain = blk.PlainText()
				fontSize, weight, lh := s.textMetrics(blk.Kind)
				layout = s.cachedShapeBlock(blk.ID, plain, blk.Spans, idx, resolvedEditorFont(), fontSize, weight, lh, tr.W, true)
			}
			if layout != nil {
				u0 := runeOffsetToUTF16(plain, lo)
				u1 := runeOffsetToUTF16(plain, hi)
				foundInBlock := false
				for _, sr := range layout.SelectionRects(ui.TextInputRange{Start: u0, End: u1}) {
					cand := ui.Rect{
						X: tr.X + sr.X,
						Y: tr.Y + sr.Y,
						W: max(sr.W, 2),
						H: max(sr.H, 16),
					}
					if mergeCand(cand) {
						foundInBlock = true
					}
				}
				if foundInBlock {
					continue
				}
			}
		}
		if r, ok := s.blockRect(blk.ID); ok && r.W > 0 {
			sawMeasured = true
			cand := ui.Rect{
				X: r.X + s.leftContentGutter(),
				Y: r.Y,
				W: max(r.W-s.leftContentGutter()-s.rightContentInset(), 24),
				H: max(r.H, 24),
			}
			mergeCand(cand)
		}
	}
	if found {
		return best, false, true
	}
	if sawMeasured && hasVP {
		return ui.Rect{}, false, false
	}
	return ui.Rect{X: vp.X + 120, Y: vp.Y + 60, W: 80, H: 24}, false, true
}

func (s *Session) toolbarDropSpec(btnID string, align appUi.AlignXKind, gap float32, vp ui.Rect) appUi.PlacementSpec {
	var trigger ui.Rect
	var ok bool
	if s.IsSelectionToolbarOpen() {
		trigger, ok = s.overlayBtnBounds(btnID)
		if !ok {
			trigger, ok = s.overlayBtnBounds("tb-more")
		}
	} else {
		switch btnID {
		case "tb-comment":
			trigger, ok = s.overlayBtnBounds("img-tb-comment")
		case "tb-reaction":
			trigger, ok = s.overlayBtnBounds("img-tb-reaction")
		}
		if !ok {
			trigger, ok = s.overlayBtnBounds(btnID)
		}
	}
	if !ok && s.toolbarRect.W > 0 && s.toolbarRect.H > 0 {
		trigger = s.toolbarRect
		ok = true
	}
	if !ok && s.focusedBlock >= 0 && s.focusedBlock < len(s.doc.Blocks) {
		if r, rOk := s.blockRect(s.doc.Blocks[s.focusedBlock].ID); rOk && r.W > 0 {
			trigger = r
			ok = true
		}
	}
	if !ok {
		trigger = ui.Rect{X: vp.X + 120, Y: vp.Y + 60, W: 28, H: 28}
	}
	return appUi.PlaceBelow(trigger).WithViewport(vp).WithAlignX(appUi.AlignX{Kind: align}).WithGap(gap).WithMargin(appUi.MenuPx(8))
}

func (s *Session) renderSelectionToolbar() {
	if (!s.IsSelectionToolbarOpen() && s.toolbarPop == "") || s.isMouseDragging() {
		s.clearToolbarBtnRects()
		return
	}
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	vp, winW, winH := s.overlayViewport()
	margin := appUi.MenuPx(theme.Space8)
	room := max(vp.W-2*margin, 1)
	barH, padX, buttonRadius := appUi.MenuPx(38), appUi.MenuPx(theme.Space6), appUi.MenuPx(theme.RadiusSM)
	iconButtonRadius := float32(0)
	if glassShell {
		barH, padX, buttonRadius = appUi.MenuPx(theme.GlassCapsuleHeight), appUi.MenuPx(theme.Space4), theme.RadiusPill
		iconButtonRadius = theme.RadiusPill
	}
	btnSize := appUi.MenuPx(theme.HeightCompact)
	iconAction := appUi.MenuPx(theme.IconAction)
	iconMicro := appUi.MenuPx(theme.IconMicro)
	space2 := appUi.MenuPx(theme.Space2)
	space4 := appUi.MenuPx(theme.Space4)
	space6 := appUi.MenuPx(theme.Space6)
	caps := s.toolbarCapabilities()
	enabled := s.enabledToolbarItems(caps)
	keep, barW := splitForRoom(enabled, room)
	inline := enabled[:keep]
	overflow := enabled[keep:]
	if s.toolbarPop == "more" && len(overflow) == 0 {
		s.toolbarPop = ""
	}

	barOpen := s.IsSelectionToolbarOpen()
	var selRect ui.Rect
	var isWholeTable, selVisible bool
	if barOpen {
		selRect, isWholeTable, selVisible = s.selectionAnchorRect(vp)
		if !selVisible {
			barOpen = false
		}
	}
	if !barOpen {
		s.clearToolbarBtnRects()
	}

	if barOpen {
		align := appUi.AlignPinLeft
		if isWholeTable {
			align = appUi.AlignCenter
		}
		spec := appUi.PlaceAbove(selRect).WithViewport(vp).
			WithAlignX(appUi.AlignX{Kind: align}).WithGap(appUi.MenuPx(8)).WithMargin(margin)
		estW := barW
		if !glassShell {
			if r, ok := s.overlayPanelRects["selection-toolbar"]; ok && r.W > 0 && math.Abs(float64(r.W-barW)) < float64(appUi.MenuPx(24)) {
				estW = r.W
			}
		}
		pl := appUi.ResolvePlacement(spec, estW, barH, winW, winH)
		tbGeom := appUi.OverlayGeom{X: pl.X, Y: pl.Y, Width: estW, Height: barH, Placement: pl}
		appUi.PersistentOverlay("selection-toolbar", tbGeom, nil, func(slot *appUi.OverlaySlot) {
			bar := appUi.ApplyPlacementMotion(
				ui.Row().Key("selection-toolbar").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
					g := slot.Geom()
					_ = s.overlayAnchorSignal().Get()
					_ = s.bodyScrollState().Y()
					x, y := g.X, g.Y
					if s.IsSelectionToolbarOpen() {
						curVP, curW, curH := s.overlayViewport()
						if sr, wholeTbl, vis := s.selectionAnchorRect(curVP); vis {
							al := appUi.AlignPinLeft
							if wholeTbl {
								al = appUi.AlignCenter
							}
							curEstW := g.Width
							if curEstW <= 0 {
								curEstW = estW
							}
							sp := appUi.PlaceAbove(sr).WithViewport(curVP).
								WithAlignX(appUi.AlignX{Kind: al}).WithGap(appUi.MenuPx(8)).WithMargin(appUi.MenuPx(8))
							p := appUi.ResolvePlacement(sp, curEstW, g.Height, curW, curH)
							x, y = p.X, p.Y
						}
					}
					return style.Of(style.Left(x), style.Top(y), style.Height(g.Height))
				}), style.Padding(0, padX, 0, padX), style.Gap(space2), style.Align(style.Center)),
				slot.GeomPeek().Placement,
			)
			if glassShell {
				appUi.GlassCapsuleSurface(bar)
			} else {
				bar.Style(style.Padding(space4, padX))
				appUi.FloatingSurface(bar, appUi.FloatingPopover)
			}
			bar.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				s.toolbarRect = r
				if s.overlayPanelRects == nil {
					s.overlayPanelRects = make(map[string]ui.Rect)
				}
				s.overlayPanelRects["selection-toolbar"] = r
			})
			bar.Children(func() {
				slot.RenderBody()
			})
		}, func(_ *appUi.OverlaySlot) {
			s.clearToolbarBtnRects()
			ui.Row().Style(style.Gap(space2), style.Align(style.Center)).Children(func() {
				hasPrev := false
				var prevGroup uint8
				for _, item := range inline {
					it := item
					if hasPrev && prevGroup != it.Group {
						toolbarDivider()
					}
					hasPrev = true
					prevGroup = it.Group

					if it.Kind == tbAIRewrite {
						aiBtn := ui.ButtonBase().Key("tb-ai").Style(
							style.Height(btnSize), style.Width(btnSize), style.Align(style.Center), style.Justify(style.Center),
							style.Radius(buttonRadius), style.Cursor(style.CursorPointer),
							style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)),
						).Label(it.Label)
						appUi.AnimateSurfaceColors(aiBtn, pal.Selected, pal.Accent, true)
						appUi.TactileCard(aiBtn, false, false, true, false)
						appUi.RichTooltip(aiBtn, appUi.TooltipSpec{
							Pill:      true,
							Placement: appUi.TooltipAbove,
							Rows:      []appUi.TooltipRow{{Trigger: it.Label}},
						})
						aiBtn.Children(func() {
							icons.DrawAnimated(icons.Sparkles, iconAction, pal.DuoIconColors(pal.Accent), false)
						})
						s.recordOverlayBtn("tb-ai", aiBtn)
						aiBtn.OnClick(func() {
							s.runToolbarItem(tbAIRewrite, false)
							appUi.Invalidate()
						})
						continue
					}

					active := s.toolbarItemActive(it.Kind)
					if it.HasSubmenu {
						btn := ui.ButtonBase().Key(it.ID).Style(
							style.Height(btnSize), style.MinWidth(appUi.MenuPx(41)), style.Padding(0, space6, 0, space6),
							style.Gap(space2), style.Align(style.Center), style.Justify(style.Center),
							style.Radius(buttonRadius), style.Cursor(style.CursorPointer),
							style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)),
						).Label(it.Label)
						if !active {
							appUi.RichTooltip(btn, appUi.TooltipSpec{
								Pill:      true,
								Placement: appUi.TooltipAbove,
								Rows:      []appUi.TooltipRow{{Trigger: it.Label, Shortcut: it.Shortcut}},
							})
						}
						btnBG := style.Transparent
						if active {
							btnBG = pal.Selected
						}
						appUi.AnimateSurfaceColors(btn, btnBG, style.Transparent, false)
						appUi.TactileCard(btn, false, false, active, false)
						btn.Children(func() {
							ic := pal.DuoIconColors(pal.TextSecondary)
							if active {
								ic = pal.LitDuoIconColors(pal.Text)
							}
							icons.DrawAnimated(it.Icon, iconAction, ic, active)
							icons.DrawAnimated(icons.TbChevron, iconMicro, pal.HoverIconColors(false), active)
						})
						s.recordOverlayBtn(it.ID, btn)
						if it.ID == "tb-comment" {
							btn.OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress {
									s.commentBtnPressed = true
								}
							})
						}
						btn.OnClick(func() {
							s.runToolbarItem(it.Kind, false)
							appUi.Invalidate()
						})
						if it.Kind == tbPalette {
							btn.OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerRelease && ev.Button == 1 {
									s.toolbarPop = ""
									s.ApplyLastFormatColorsOnSelection()
									appUi.Invalidate()
								}
							})
						}
					} else {
						btn := appUi.IconButton(it.Icon, appUi.IconButtonOptions{
							ID:           it.ID,
							Label:        it.Label,
							Tooltip:      it.Label,
							Shortcut:     it.Shortcut,
							TooltipPill:  true,
							TooltipAbove: true,
							Size:         btnSize,
							IconSize:     iconAction,
							Radius:       iconButtonRadius,
							Active:       active,
						})
						s.recordOverlayBtn(it.ID, btn)
						if it.ID == "tb-comment" {
							btn.OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress {
									s.commentBtnPressed = true
								}
							})
						}
						btn.OnClick(func() {
							s.runToolbarItem(it.Kind, false)
							appUi.Invalidate()
						})
					}
				}

				if len(overflow) > 0 {
					if hasPrev {
						toolbarDivider()
					}
					moreActive := s.toolbarPop == "more"
					for _, ov := range overflow {
						if s.toolbarItemActive(ov.Kind) {
							moreActive = true
							break
						}
					}
					moreLbl := theme.Tr("更多格式", "More formatting")
					moreTip := moreLbl
					if s.toolbarPop == "more" {
						moreTip = ""
					}
					moreBtn := appUi.IconButton(icons.More, appUi.IconButtonOptions{
						ID: "tb-more", Label: moreLbl, Tooltip: moreTip,
						TooltipPill: true, TooltipAbove: true,
						Size: btnSize, IconSize: iconAction, Radius: iconButtonRadius, Active: moreActive,
					})
					s.recordOverlayBtn("tb-more", moreBtn)
					moreBtn.OnClick(func() {
						s.toggleToolbarPop("more")
						appUi.Invalidate()
					})
				}
			})
		})
	}

	// Toolbar sub-popovers anchored directly to measured trigger buttons
	if s.toolbarPop != "" {
		appUi.PersistentOverlayContent("toolbar-pop-"+s.toolbarPop, func() {
			switch s.toolbarPop {
			case "more":
				s.renderToolbarMoreMenu(vp, winW, winH, overflow)
			case "palette":
				s.renderPalettePanel(vp, winW, winH)
			case "link":
				s.renderLinkCardPopover(vp, winW, winH)
			case "reactions":
				s.renderReactionPicker(vp, winW, winH)
			case "comment":
				s.renderCommentComposer(vp, winW, winH)
			}
		})
	}
}

func (s *Session) renderToolbarMoreMenu(vp ui.Rect, winW, winH float32, overflow []toolbarItemSpec) {
	if len(overflow) == 0 {
		return
	}
	margin := appUi.MenuPx(theme.Space8)
	menuW := clampOverlayExtent(appUi.MenuPx(228), vp.W, margin)
	spec := s.toolbarDropSpec("tb-more", appUi.AlignRight, appUi.MenuPx(4), vp)
	maxH := appUi.MaxHeightForSpec(spec, winW, winH, clampOverlayExtent(appUi.MenuPx(304), vp.H, margin))
	sepCount := 0
	specs := make([]appUi.MenuItemSpec, 0, len(overflow)+4)
	paletteID := ""
	var prevGroup uint8
	for i, item := range overflow {
		it := item
		if i > 0 && prevGroup != it.Group {
			sepCount++
			specs = append(specs, appUi.MenuItemSpec{Separator: true})
		}
		prevGroup = it.Group
		ic := it.Icon
		if it.Kind == tbPalette {
			paletteID = fmt.Sprintf("toolbar-more-item-%d", i)
		}
		specs = append(specs, appUi.MenuItemSpec{
			ID:         fmt.Sprintf("toolbar-more-item-%d", i),
			Label:      it.Label,
			Shortcut:   it.Shortcut,
			Icon:       &ic,
			Checked:    s.toolbarItemActive(it.Kind),
			HasSubmenu: it.HasSubmenu,
			OnClick: func() {
				s.runToolbarItem(it.Kind, true)
				appUi.Invalidate()
			},
		})
	}
	estH := min(appUi.EstimateMenuHeight(specs), maxH)
	pl := appUi.ResolvePlacement(spec, menuW, estH, winW, winH)

	panel := appUi.ApplyPlacementMotion(appUi.MenuSurface(ui.Column().Key("toolbar-more-menu").Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y), style.Width(menuW), style.MaxHeight(maxH)).Role(ui.RoleMenu)), pl)
	appUi.NavigateMenu(panel, specs, &s.toolbarMoreIndex)
	s.recordOverlayPanel("toolbar-more-menu", panel)

	panel.Children(func() {
		appUi.Scroll(appUi.PersistScroll("toolbar-more-scroll")).Key("toolbar-more-scroll").Style(style.Width(style.Fill), style.MaxHeight(appUi.MenuInnerMaxHeight(maxH))).Children(func() {
			ui.Column().Key("toolbar-more-list").Style(style.Width(style.Fill), style.Gap(appUi.MenuPx(theme.MenuGap))).Children(func() {
				for i, sp := range specs {
					row := appUi.MenuRow(sp, i == s.toolbarMoreIndex)
					if paletteID != "" && sp.ID == paletteID {
						row.OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerRelease && ev.Button == 1 {
								s.toolbarPop = ""
								s.ApplyLastFormatColorsOnSelection()
								appUi.Invalidate()
							}
						})
					}
				}
			})
		})
	})
	panel.OnPressOutside(func() {
		s.toolbarPop = ""
		appUi.Invalidate()
	})
}

func toolbarDivider() {
	pal := theme.Ocean()
	ui.Box().Style(style.Width(1), style.Height(appUi.MenuPx(20)), style.Margin(0, appUi.MenuPx(theme.Space4), 0, appUi.MenuPx(theme.Space4)), style.Background(pal.Hairline))
}

func (s *Session) toggleToolbarPop(name string) {
	if s.toolbarPop == name {
		s.toolbarPop = ""
		return
	}
	s.toolbarPop = name
	s.toolbarMoreIndex = -1
	s.paletteCursor = -1
	if name == "comment" {
		s.flushAnnotationEdit()
		s.commentDraft = ""
		s.commentFocusPending = true
	}
}

func (s *Session) renderPalettePanel(vp ui.Rect, winW, winH float32) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	dark := pal.Dark
	margin := appUi.MenuPx(theme.Space8)
	menuW := clampOverlayExtent(appUi.MenuPx(196), vp.W, margin)
	spec := s.toolbarDropSpec("tb-palette", appUi.AlignLeft, appUi.MenuPx(4), vp)
	curFG, curBG := s.selectionColors()

	swatches := theme.FormatPalette(dark)
	limit := min(len(swatches), 6)
	bgChoices := []string{"default", "yellow"}
	totalChoices := limit + len(bgChoices)

	menuPad := appUi.MenuPx(theme.MenuPadding)
	menuGap := appUi.MenuPx(theme.MenuGap)
	space4 := appUi.MenuPx(theme.Space4)
	space8 := appUi.MenuPx(theme.Space8)
	space10 := appUi.MenuPx(theme.Space10)
	fontSmall := appUi.MenuPx(theme.FontSmall)
	lineSmall := appUi.MenuPx(theme.LineSmall)
	fontBody := appUi.MenuPx(theme.FontBody)
	iconAction := appUi.MenuPx(theme.IconAction)
	iconCheck := appUi.MenuPx(theme.IconMenuCheck)
	swatchRadius := appUi.MenuPx(theme.RadiusXS)

	rawH := menuPad*2 + 2 +
		2*(lineSmall+space4*2) +
		(1 + space4*2) +
		float32(totalChoices)*editorMenuRowHeight() +
		float32(totalChoices+2)*menuGap
	maxH := appUi.MaxHeightForSpec(spec, winW, winH, clampOverlayExtent(max(rawH+appUi.MenuPx(32), appUi.MenuPx(380)), vp.H, margin))
	_, measH := s.measuredOrEstSize("palette-panel", menuW, rawH)
	estH := min(measH, maxH)
	pl := appUi.ResolvePlacement(spec, menuW, estH, winW, winH)

	panel := appUi.ApplyPlacementMotion(appUi.MenuSurface(ui.Column().Key("palette-panel").Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y), style.Width(menuW), style.MaxHeight(maxH)).Role(ui.RoleMenu)), pl)
	cur := &s.paletteCursor
	appUi.ObserveMenuPointer(panel, cur)
	if totalChoices > 0 {
		stepDown := func() {
			*cur = (*cur + 1 + totalChoices) % totalChoices
			appUi.Invalidate()
		}
		stepUp := func() {
			if *cur < 0 {
				*cur = totalChoices - 1
			} else {
				*cur = (*cur - 1 + totalChoices) % totalChoices
			}
			appUi.Invalidate()
		}
		panel.OverlayShortcut(0, ui.KeyDown, stepDown)
		panel.OverlayShortcut(0, ui.KeyRight, stepDown)
		panel.OverlayShortcut(0, ui.KeyUp, stepUp)
		panel.OverlayShortcut(0, ui.KeyLeft, stepUp)
		panel.OverlayShortcut(0, ui.KeyEnter, func() {
			if *cur >= 0 && *cur < totalChoices {
				if *cur < limit {
					name := swatches[*cur].Name
					s.ApplyColorOnSelection(&name, nil)
				} else {
					bg := bgChoices[*cur-limit]
					s.ApplyColorOnSelection(nil, &bg)
				}
				s.toolbarPop = ""
				appUi.Invalidate()
			}
		})
	}
	s.recordOverlayPanel("palette-panel", panel)

	panel.Children(func() {
		appUi.Scroll(appUi.PersistScroll("palette-scroll")).Key("palette-scroll").Style(style.Width(style.Fill), style.MaxHeight(appUi.MenuInnerMaxHeight(maxH))).Children(func() {
			ui.Column().Key("palette-list").Style(style.Width(style.Fill), style.Gap(menuGap)).Children(func() {
				ui.Text(theme.Tr("文字颜色", "Text color")).Style(style.FontSize(fontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.MenuMuted), style.Padding(space4, space10))
				rowH := editorMenuRowHeight()
				rowRadius := appUi.MenuPx(theme.RadiusMD)
				hoverBG := pal.MenuHover
				if glassShell {
					rowRadius = appUi.MenuPx(theme.RadiusListG)
					hoverBG = pal.Glass(false).MenuHoverBG
				}
				for i, sw := range swatches[:limit] {
					name := sw.Name
					lbl := sw.Zh
					if theme.IsEn() {
						lbl = sw.En
					}
					highlighted := *cur == i
					row := ui.ButtonBase().Key("fg-sw-"+name).Style(style.Width(style.Fill), style.Height(rowH), style.Padding(0, space10, 0, space10), style.Gap(space8), style.Align(style.Center), style.Radius(rowRadius), style.Cursor(style.CursorPointer)).Label(lbl)
					appUi.RevealOnHighlight(row, highlighted)
					rowBG := style.Transparent
					if curFG == name {
						rowBG = pal.Selected
					} else if highlighted {
						rowBG = hoverBG
					}
					slide := glassShell && curFG == name && appUi.SlidesSelection()
					if glassShell {
						appUi.GlassListRowSurface(row, !slide && curFG == name, curFG != name && highlighted)
					} else {
						appUi.AnimateSurfaceColors(row, rowBG, style.Transparent, false)
						if curFG != name {
							row.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)))
						}
					}
					row.Children(func() {
						if slide {
							appUi.SlidingSelectionPill(colorFGSelectionMatch{session: s})
						}
						ui.Box().Style(style.Width(iconAction), style.Height(iconAction), style.Radius(swatchRadius), style.Background(sw.FG), style.BorderWidth(1), style.BorderColor(pal.Hairline))
						ui.Text(lbl).Style(style.FontSize(fontBody), style.TextColor(pal.Text), style.Grow(1), style.SingleLine(true))
						if curFG == name {
							icons.DrawAnimated(icons.Check, iconCheck, pal.MinimalIconColors(pal.Text), highlighted)
						}
					})
					row.OnClick(func() {
						s.ApplyColorOnSelection(&name, nil)
						s.toolbarPop = ""
						appUi.Invalidate()
					})
				}

				appUi.MenuDivider(pal.MenuSeparator, space4)
				ui.Text(theme.Tr("高亮背景", "Highlight")).Style(style.FontSize(fontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.MenuMuted), style.Padding(space4, space10))

				for j, bgName := range bgChoices {
					bgName := bgName
					lbl := theme.Tr("无高亮", "None")
					swatchCol := pal.Paper
					if bgName == "yellow" {
						lbl = theme.Tr("黄色", "Yellow")
						if cVal, ok := theme.ResolveNamedBG("yellow", dark); ok {
							swatchCol = cVal
						}
					}
					highlighted := *cur == limit+j
					row := ui.ButtonBase().Key("bg-sw-"+bgName).Style(style.Width(style.Fill), style.Height(rowH), style.Padding(0, space10, 0, space10), style.Gap(space8), style.Align(style.Center), style.Radius(rowRadius), style.Cursor(style.CursorPointer)).Label(lbl)
					appUi.RevealOnHighlight(row, highlighted)
					rowBG := style.Transparent
					if curBG == bgName {
						rowBG = pal.Selected
					} else if highlighted {
						rowBG = hoverBG
					}
					slide := glassShell && curBG == bgName && appUi.SlidesSelection()
					if glassShell {
						appUi.GlassListRowSurface(row, !slide && curBG == bgName, curBG != bgName && highlighted)
					} else {
						appUi.AnimateSurfaceColors(row, rowBG, style.Transparent, false)
						if curBG != bgName {
							row.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)))
						}
					}
					row.Children(func() {
						if slide {
							appUi.SlidingSelectionPill(colorBGSelectionMatch{session: s})
						}
						ui.Box().Style(style.Width(iconAction), style.Height(iconAction), style.Radius(swatchRadius), style.Background(swatchCol), style.BorderWidth(1), style.BorderColor(pal.BtnBorder))
						ui.Text(lbl).Style(style.FontSize(fontBody), style.TextColor(pal.Text), style.Grow(1), style.SingleLine(true))
						if curBG == bgName {
							icons.DrawAnimated(icons.Check, iconCheck, pal.MinimalIconColors(pal.Text), highlighted)
						}
					})
					row.OnClick(func() {
						bg := bgName
						s.ApplyColorOnSelection(nil, &bg)
						s.toolbarPop = ""
						appUi.Invalidate()
					})
				}
			})
		})
	})
	panel.OnPressOutside(func() {
		s.toolbarPop = ""
		appUi.Invalidate()
	})
}

func (s *Session) renderLinkCardPopover(vp ui.Rect, winW, winH float32) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	hasLink := s.selectionLinkURL() != ""
	estW := appUi.MenuPx(320)
	if hasLink {
		estW = appUi.MenuPx(354)
	}
	margin := appUi.MenuPx(theme.Space8)
	cardW := clampOverlayExtent(estW, vp.W, margin)
	_, cardH := s.measuredOrEstSize("format-link-card", cardW, appUi.MenuPx(48))
	spec := s.toolbarDropSpec("tb-link", appUi.AlignLeft, appUi.MenuPx(4), vp)
	pl := appUi.ResolvePlacement(spec, cardW, cardH, winW, winH)

	space6 := appUi.MenuPx(theme.Space6)
	space8 := appUi.MenuPx(theme.Space8)
	space10 := appUi.MenuPx(theme.Space10)
	btnSize := appUi.MenuPx(theme.HeightCompact)

	card := appUi.ApplyPlacementMotion(
		appUi.MenuShellSurface(
			ui.Row().Key("format-link-card").Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y), style.Width(cardW), style.Padding(space8, space10), style.Gap(space6), style.Align(style.Center)),
		),
		pl,
	)
	s.recordOverlayPanel("format-link-card", card)

	card.Children(func() {
		linkPadX := space8
		if glassShell {
			linkPadX = space10
		}
		linkSig := ui.NewSignal(s.linkDraft)
		var inEl *ui.TextInputElement
		well, _ := appUi.InputWell("link-input-well", linkPadX, linkPadX, func() ui.Element {
			el := ui.TextInputBase(linkSig).Placeholder("https://...")
			el.Key("link-input").Style(style.FontSize(appUi.MenuPx(theme.FontBody)), style.FixedLineHeight(appUi.MenuPx(theme.LineBody)), style.TextColor(pal.Text), style.PlaceholderColor(pal.Placeholder)).Label("link-url")
			s.linkInputHandle = el.Element
			inEl = el
			return el.Element
		})
		well.Style(style.Grow(1), style.MinWidth(0), style.Height(btnSize), style.Radius(appUi.MenuPx(theme.RadiusSM)), style.BorderWidth(1), style.BorderColor(pal.BtnBorder))
		appUi.InputEditMenu(inEl.Element)
		if glassShell {
			appUi.GlassControlSurface(well, false, false, false)
			if inEl.Focused() {
				well.Style(style.BorderWidth(0.5), style.BorderColor(pal.Accent))
			}
		}
		inEl.OnChange(func() {
			s.linkDraft = linkSig.Peek()
		})
		inEl.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape {
				s.toolbarPop = ""
				appUi.Invalidate()
				return true
			}
			if k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift) {
				return true
			}
			return false
		}))
		if s.linkFocusPending {
			inEl.Focus()
			s.linkFocusPending = false
		}
		inEl.OnSubmit(func() {
			s.linkDraft = linkSig.Peek()
			s.ApplyLinkOnSelection(s.linkDraft)
			s.toolbarPop = ""
			appUi.Invalidate()
		})

		chkIc := icons.Check
		applyOpts := appUi.ActionButtonOptions{ID: "link-apply", Label: theme.Tr("应用", "Apply"), Leading: &chkIc, Style: appUi.ButtonPrimary}
		if glassShell {
			applyOpts.Height, applyOpts.PaddingX = btnSize, space10
		} else {
			applyOpts.Height, applyOpts.PaddingX, applyOpts.Radius = appUi.MenuPx(theme.HeightControl), appUi.MenuPx(theme.Space12), appUi.MenuPx(theme.RadiusMD)
		}
		applyBtn := appUi.ActionButtonWithOptions(applyOpts)
		applyBtn.OnClick(func() {
			s.linkDraft = linkSig.Peek()
			s.ApplyLinkOnSelection(s.linkDraft)
			s.toolbarPop = ""
			appUi.Invalidate()
		})
		if hasLink {
			rmLbl := theme.Tr("移除链接", "Remove link")
			rmBtn := appUi.IconButton(icons.LinkOff, appUi.IconButtonOptions{
				ID: "link-remove", Label: rmLbl, Tooltip: rmLbl, Size: btnSize, IconSize: appUi.MenuPx(theme.IconAction), Danger: true,
			})
			rmBtn.OnClick(func() {
				s.ApplyLinkOnSelection("")
				s.toolbarPop = ""
				appUi.Invalidate()
			})
		}
	})
	card.OnPressOutside(func() {
		s.toolbarPop = ""
		appUi.Invalidate()
	})
}

var reactionEmojis = []string{"👍", "❤️", "🎉", "🤔", "👀", "🔥", "✅", "💡"}

func reactionPickerMetrics(vpW, padY, padX, gap, margin, btnSize float32, glassShell bool) (w, h float32, rows int) {
	borderW := float32(2)
	if glassShell {
		borderW = 1
	}
	frameW := 2*padX + borderW
	itemW := btnSize + gap
	fullW := frameW + float32(len(reactionEmojis))*itemW - gap
	w = clampOverlayExtent(fullW, vpW, margin)
	cols := max(1, int((w-frameW+gap)/itemW))
	rows = (len(reactionEmojis) + cols - 1) / cols
	h = 2*padY + borderW + float32(rows)*itemW - gap
	return w, h, rows
}

func (s *Session) renderReactionPicker(vp ui.Rect, winW, winH float32) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	padY := appUi.MenuPx(theme.Space6)
	padX := appUi.MenuPx(theme.Space8)
	gap := appUi.MenuPx(theme.Space4)
	margin := appUi.MenuPx(theme.Space8)
	btnSize := appUi.MenuPx(theme.HeightCompact)
	w, h, rows := reactionPickerMetrics(vp.W, padY, padX, gap, margin, btnSize, glassShell)
	spec := s.toolbarDropSpec("tb-reaction", appUi.AlignCenter, appUi.MenuPx(6), vp)
	pl := appUi.ResolvePlacement(spec, w, h, winW, winH)

	bar := appUi.ApplyPlacementMotion(appUi.MenuSurface(ui.Row().Key("annotate-reactions").Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y))), pl).
		Style(style.Padding(padY, padX), style.Gap(gap), style.Align(style.Center))
	if rows > 1 {
		bar.Style(style.Width(w), style.Wrap(true))
	}
	s.recordOverlayPanel("annotate-reactions", bar)

	btnRadius := appUi.MenuPx(theme.RadiusMD)
	hoverBG := pal.Hover
	if glassShell {
		btnRadius = appUi.MenuPx(theme.RadiusListG)
		hoverBG = pal.Glass(false).MenuHoverBG
	}
	emojiSize := appUi.MenuPx(theme.FontTitle)

	bar.Children(func() {
		for idx, emoji := range reactionEmojis {
			emoji := emoji
			id := fmt.Sprintf("pick-emoji-%d", idx)
			btn := ui.ButtonBase().Key(id).Style(
				style.Width(btnSize), style.Height(btnSize), style.NoShrink(true),
				style.Align(style.Center), style.Justify(style.Center), style.Radius(btnRadius), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)),
			).Label(emoji)
			appUi.AnimateSurfaceColors(btn, style.Transparent, style.Transparent, false)
			appUi.TactileButton(btn, false, false, false)
			btn.Children(func() {
				ui.Text(emoji).Style(style.FontSize(emojiSize))
			})
			btn.OnClick(func() {
				s.AddReaction(emoji)
				s.toolbarPop = ""
				appUi.Invalidate()
			})
		}
	})
	bar.OnPressOutside(func() {
		s.toolbarPop = ""
		appUi.Invalidate()
	})
}

const annotationComposerWidth float32 = 320

func isAnnotationSubmitKey(k ui.TextKey) bool {
	return k.Key == ui.KeyEnter && k.Mods == 0
}

func (s *Session) commentComposerSpec(vp ui.Rect, h float32) (appUi.PlacementSpec, bool) {
	gap := appUi.MenuPx(theme.Space6)
	margin := appUi.MenuPx(theme.Space8)
	if s.hasNonEmptySelection() {
		selRect, ok := s.selectionComposerAnchorRect(vp)
		if !ok {
			return appUi.PlacementSpec{}, false
		}
		tb := s.toolbarRect
		// If the selection toolbar flipped below the selection (near the top edge of the viewport),
		// stack the composer below the toolbar so it never covers the toolbar or selected text.
		if tb.H > 0 && tb.Y >= selRect.Y+selRect.H-1 {
			return appUi.PlaceBelow(tb).WithViewport(vp).
				WithAlignX(appUi.AlignX{Kind: appUi.AlignPinLeft}).WithGap(gap).WithMargin(margin), true
		}
		// Normal case: place directly below the selection.
		if selRect.Y+selRect.H+gap+h <= vp.Y+vp.H-margin {
			return appUi.PlaceBelow(selRect).WithViewport(vp).
				WithAlignX(appUi.AlignX{Kind: appUi.AlignPinLeft}).WithGap(gap).WithMargin(margin), true
		}
		// Tight bottom edge: if the toolbar is above the selection, place the composer above the toolbar
		// instead of flipping into the toolbar's slot.
		if tb.H > 0 && tb.Y+tb.H <= selRect.Y+1 {
			return appUi.PlaceAbove(tb).WithViewport(vp).
				WithAlignX(appUi.AlignX{Kind: appUi.AlignPinLeft}).WithGap(gap).WithMargin(margin), true
		}
		return appUi.PlaceBelow(selRect).WithViewport(vp).
			WithAlignX(appUi.AlignX{Kind: appUi.AlignPinLeft}).WithGap(gap).WithMargin(margin), true
	}
	return s.toolbarDropSpec("tb-comment", appUi.AlignLeft, gap, vp), true
}

func (s *Session) renderCommentComposer(vp ui.Rect, winW, winH float32) {
	pal := theme.Ocean()
	margin := appUi.MenuPx(theme.Space8)
	w := clampOverlayExtent(appUi.MenuPx(annotationComposerWidth), vp.W, margin)
	_, h := s.measuredOrEstSize("annotate-composer", w, appUi.MenuPx(34))
	spec, ok := s.commentComposerSpec(vp, h)
	if !ok {
		s.commentFocusPending = true
		return
	}
	pl := appUi.ResolvePlacement(spec, w, h, winW, winH)

	space4 := appUi.MenuPx(theme.Space4)
	space6 := appUi.MenuPx(theme.Space6)
	space10 := appUi.MenuPx(theme.Space10)
	btnSize := appUi.MenuPx(theme.HeightMicro)

	// TODO(mygo 1.0): .Left(pl.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(pl.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := appUi.ApplyPlacementMotion(appUi.MenuShellSurface(ui.Row().Key("annotate-composer").Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y), style.Width(w), style.Padding(space4, space6, space4, space10), style.Gap(space6), style.Align(style.End))), pl)
	s.recordOverlayPanel("annotate-composer", card)

	card.Children(func() {
		submitted := false
		commentSig := ui.NewSignal(s.commentDraft)
		submit := func() {
			if submitted || s.toolbarPop != "comment" {
				return
			}
			s.commentDraft = commentSig.Peek()
			if strings.TrimSpace(s.commentDraft) != "" {
				submitted = true
				s.AddAnnotation(s.commentDraft)
				s.commentDraft = ""
				s.toolbarPop = ""
				s.selAnchor = s.selHead
				s.selSyncPending = true
				appUi.Invalidate()
			}
		}
		in := ui.TextAreaBase(commentSig).Lines(1, 4).Placeholder(theme.Tr("添加批注…", "Add annotation…"))
		in.Key("comment-input").Style(style.Grow(1), style.MinWidth(0), style.Padding(0), style.FontSize(appUi.MenuPx(theme.FontBody)), style.FixedLineHeight(appUi.MenuPx(theme.LineBody)), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.PlaceholderColor(pal.Placeholder)).Label("annotation-note")
		s.commentHandle = in.Element
		appUi.AutoHideScrollbars(in.Element)
		appUi.InputEditMenu(in.Element)
		in.OnChange(func() {
			s.commentDraft = commentSig.Peek()
			appUi.Invalidate()
		})
		composing := in.Composing()
		in.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
			if composing {
				return false
			}
			switch {
			case k.Key == ui.KeyEscape:
				s.commentDraft = ""
				s.toolbarPop = ""
				appUi.Invalidate()
				return true
			case isAnnotationSubmitKey(k):
				if submitted || s.toolbarPop != "comment" {
					return true
				}
				s.commentDraft = k.Text()
				commentSig.Set(s.commentDraft)
				submit()
				return true
			}
			return false
		}))
		if s.commentFocusPending {
			in.Focus()
			s.commentFocusPending = false
		}
		hasText := strings.TrimSpace(s.commentDraft) != ""
		btnAttrs := []style.Attr{
			style.Width(btnSize), style.Height(btnSize), style.NoShrink(true),
			style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill),
		}
		btnBG := style.Transparent
		iconColor := pal.Placeholder
		if hasText {
			btnBG = pal.Accent
			iconColor = pal.AccentText
			btnAttrs = append(btnAttrs, style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.AccentHover)))
		}
		btn := ui.ButtonBase().Key("annotate-submit").Style(btnAttrs...).Disabled(!hasText).Label(theme.Tr("保存", "Save"))
		appUi.AnimateSurfaceColors(btn, btnBG, style.Transparent, false)
		appUi.TactileButton(btn, false, false, !hasText)
		btn.Children(func() {
			icons.DrawAnimated(icons.ArrowUp, appUi.MenuPx(theme.IconInline), pal.MonoIconColors(iconColor), false)
		})
		btn.OnClick(func() {
			submit()
		})
	})
	card.OnPressOutside(func() {
		if !s.commentBtnPressed {
			s.toolbarPop = ""
			appUi.Invalidate()
		}
	})
}

// Callout 5-state semantic style & dropdown menu (aligned with src/ui/callout_controls.rs)

type calloutStyle = theme.CalloutColors

var allCalloutKinds = []model.CalloutKind{
	model.CalloutNote,
	model.CalloutTip,
	model.CalloutImportant,
	model.CalloutWarning,
	model.CalloutCaution,
}

func calloutTone(kind model.CalloutKind, dark bool) theme.CalloutColors {
	if pal := theme.Ocean(); pal.Dark == dark {
		return pal.Callout(kind)
	}
	if dark {
		return theme.OceanDark.Callout(kind)
	}
	return theme.OceanLight.Callout(kind)
}

// calloutIcon follows GitHub alert semantics: info / bulb / speech bubble / triangle / octagon.
func calloutIcon(kind model.CalloutKind) icons.Icon {
	switch kind {
	case model.CalloutTip:
		return icons.CalloutTip
	case model.CalloutImportant:
		return icons.CalloutImportant
	case model.CalloutWarning:
		return icons.CalloutWarning
	case model.CalloutCaution:
		return icons.CalloutCaution
	}
	return icons.CalloutNote
}

func calloutLabel(kind model.CalloutKind) string {
	switch kind {
	case model.CalloutTip:
		return theme.Tr("技巧", "Tip")
	case model.CalloutImportant:
		return theme.Tr("重要", "Important")
	case model.CalloutWarning:
		return theme.Tr("警告", "Warning")
	case model.CalloutCaution:
		return theme.Tr("注意", "Caution")
	default:
		return theme.Tr("提示", "Note")
	}
}

func (s *Session) renderCalloutMenuOverlay() {
	if s.calloutMenuBlock == 0 {
		return
	}
	idx := s.blockIndexByID(s.calloutMenuBlock)
	if idx < 0 || s.doc.Blocks[idx].Kind != model.BlockCallout {
		s.calloutMenuBlock = 0
		return
	}
	pal := theme.Ocean()
	dark := pal.Dark
	b := &s.doc.Blocks[idx]
	curKind := b.Callout
	if curKind == "" {
		curKind = model.CalloutNote
	}

	trigger, ok := s.overlayBtnBounds(fmt.Sprintf("callout-icon-%d", b.ID))
	if !ok {
		trigger = s.blockRectValue(b.ID)
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{X: 120, Y: 100, W: 140, H: 28}
	}
	vp, winW, winH := s.overlayViewport()
	margin := appUi.MenuPx(theme.Space8)
	menuW := clampOverlayExtent(appUi.MenuPx(204), vp.W, margin)
	glassShell := theme.GlassShellEnabled()
	rowH, rowRadius, hoverBG := appUi.MenuPx(theme.HeightControl), appUi.MenuPx(theme.RadiusSM), pal.Hover
	if glassShell {
		rowH, rowRadius, hoverBG = appUi.MenuPx(theme.GlassMenuItemHeight), appUi.MenuPx(theme.RadiusListG), pal.Glass(false).MenuHoverBG
	}
	menuPad := appUi.MenuPx(theme.MenuPadding)
	menuGap := appUi.MenuPx(theme.MenuGap)
	space8 := appUi.MenuPx(theme.Space8)
	padX := appUi.MenuPx(theme.Space10) - 1
	iconRow := appUi.MenuPx(theme.IconRow)
	fontBody := appUi.MenuPx(theme.FontBody)
	fontMeta := appUi.MenuPx(theme.FontMeta)

	spec := appUi.PlaceBelow(trigger).WithViewport(vp).WithGap(appUi.MenuPx(4)).WithMargin(margin)
	maxH := appUi.MaxHeightForSpec(spec, winW, winH, clampOverlayExtent(appUi.MenuPx(304), vp.H, margin))
	rawH := menuPad*2 + float32(len(allCalloutKinds))*rowH + float32(len(allCalloutKinds)-1)*menuGap
	estH := min(rawH, maxH)
	pl := appUi.ResolvePlacement(spec, menuW, estH, winW, winH)

	calloutGeom := appUi.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, Height: estH, MaxHeight: maxH, Placement: pl}
	closeCallout := func() {
		s.calloutMenuBlock = 0
		appUi.Invalidate()
	}
	appUi.PersistentOverlay("callout-kind-menu", calloutGeom, closeCallout, func(slot *appUi.OverlaySlot) {
		shell := appUi.ApplyPlacementMotion(appUi.MenuSurface(ui.Column().Key("callout-kind-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
			g := slot.Geom()
			_ = s.overlayAnchorSignal().Get()
			_ = s.bodyScrollState().Y()
			x, y, mh := g.X, g.Y, g.MaxHeight
			if bid := s.calloutMenuBlock; bid != 0 {
				tr, ok := s.overlayBtnBounds(fmt.Sprintf("callout-icon-%d", bid))
				if !ok {
					tr = s.blockRectValue(bid)
				}
				if tr.W > 0 {
					curVP, curW, curH := s.overlayViewport()
					mgn := appUi.MenuPx(theme.Space8)
					sp := appUi.PlaceBelow(tr).WithViewport(curVP).WithGap(appUi.MenuPx(4)).WithMargin(mgn)
					mh = appUi.MaxHeightForSpec(sp, curW, curH, clampOverlayExtent(appUi.MenuPx(304), curVP.H, mgn))
					eh := min(g.Height, mh)
					if eh <= 0 {
						eh = mh
					}
					p := appUi.ResolvePlacement(sp, g.Width, eh, curW, curH)
					x, y = p.X, p.Y
				}
			}
			return style.Of(style.Left(x), style.Top(y), style.Width(g.Width), style.MaxHeight(mh))
		})).Role(ui.RoleMenu)), slot.GeomPeek().Placement)
		s.recordOverlayPanel("callout-kind-menu", shell)
		shell.OnPressOutside(slot.Close)
		shell.Children(func() {
			slot.RenderBody()
		})
	}, func(slot *appUi.OverlaySlot) {
		shell := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(menuGap))
		appUi.ObserveMenuPointer(shell, &s.calloutMenuIndex)
		total := len(allCalloutKinds)
		stepDown := func() {
			s.calloutMenuIndex = (s.calloutMenuIndex + 1 + total) % total
			appUi.Invalidate()
		}
		stepUp := func() {
			if s.calloutMenuIndex < 0 {
				s.calloutMenuIndex = total - 1
			} else {
				s.calloutMenuIndex = (s.calloutMenuIndex - 1 + total) % total
			}
			appUi.Invalidate()
		}
		shell.OverlayShortcut(0, ui.KeyDown, stepDown)
		shell.OverlayShortcut(0, ui.KeyRight, stepDown)
		shell.OverlayShortcut(0, ui.KeyUp, stepUp)
		shell.OverlayShortcut(0, ui.KeyLeft, stepUp)
		shell.OverlayShortcut(0, ui.KeyEnter, func() {
			if s.calloutMenuIndex >= 0 && s.calloutMenuIndex < total {
				k := allCalloutKinds[s.calloutMenuIndex]
				s.setCalloutKind(b.ID, &k)
				appUi.Invalidate()
			}
		})
		shell.Children(func() {
			appUi.Scroll(slot.Scroll()).Key("callout-kind-scroll").Style(style.Width(style.Fill), style.MaxHeight(appUi.MenuInnerMaxHeight(maxH))).Children(func() {
				ui.Column().Key("callout-kind-list").Style(style.Width(style.Fill), style.Gap(menuGap)).Children(func() {
					for ix, k := range allCalloutKinds {
						kind := k
						st := calloutTone(kind, dark)
						checked := kind == curKind
						highlighted := s.calloutMenuIndex == ix
						row := ui.ButtonBase().Key(fmt.Sprintf("callout-opt-%d", ix)).Style(style.Width(style.Fill), style.Height(rowH), style.Padding(0, padX, 0, padX), style.Gap(space8), style.Align(style.Center), style.Radius(rowRadius), style.Cursor(style.CursorPointer)).
							Label(calloutLabel(kind))
						appUi.RevealOnHighlight(row, highlighted)
						rowBG, rowBD := style.Transparent, style.Transparent
						if checked {
							rowBG, rowBD = pal.Selected, pal.SelectedBorder
						} else if highlighted {
							rowBG = hoverBG
						}
						slide := glassShell && checked && appUi.SlidesSelection()
						if glassShell {
							appUi.GlassListRowSurface(row, !slide && checked, !checked && highlighted)
						} else {
							appUi.AnimateSurfaceColors(row, rowBG, rowBD, true)
							if !checked {
								row.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)))
							}
						}
						row.Children(func() {
							if slide {
								appUi.SlidingSelectionPill(calloutKindSelectionMatch{session: s})
							}
							kindIC := pal.TintedIconColors(st.Accent)
							kindIC.Fill = st.IconFill
							icons.Draw(calloutIcon(kind), iconRow, kindIC)
							ui.Text(calloutLabel(kind)).Style(style.FontSize(fontBody), style.FontWeight(style.Weight(boolToWeight(checked))), style.TextColor(pal.Text), style.Grow(1), style.SingleLine(true))
							ui.Text(string(kind)).Style(style.Font("monospace"), style.FontSize(fontMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true))
						})
						row.OnClick(func() {
							s.setCalloutKind(b.ID, &kind)
							appUi.Invalidate()
						})
					}
				})
			})
		})
	})
}

func boolToWeight(on bool) int {
	if on {
		return theme.WeightTitle
	}
	return theme.WeightRegular
}

// --- 3. Slash & Handle Block Menu Overlay (with internal scroll containment) ---

func (s *Session) renderBlockMenuOverlay() {
	c := ui.Current()
	if s.blockMenu == nil {
		return
	}
	entries := s.slashMenuEntries()
	if len(entries) == 0 {
		return
	}
	menu := s.blockMenu
	vp, winW, winH := s.overlayViewport()
	margin := appUi.MenuPx(theme.Space8)
	menuW := appUi.MenuPx(224)
	if menu.Mode == menuSlash {
		menuW = appUi.MenuPx(248)
	}
	menuW = clampOverlayExtent(menuW, vp.W, margin)

	var trigger ui.Rect
	if menu.BlockIdx >= 0 && menu.BlockIdx < len(s.doc.Blocks) {
		bid := s.doc.Blocks[menu.BlockIdx].ID
		if menu.Mode == menuHandle {
			if gr, ok := s.overlayBtnBounds(fmt.Sprintf("block-grip-%d", bid)); ok {
				trigger = gr
			}
		}
		if trigger.W <= 0 {
			if tr, ok := s.blockTextRect(bid); ok && tr.W > 0 {
				trigger = tr
			} else if r, ok := s.blockRect(bid); ok && r.W > 0 {
				trigger = ui.Rect{
					X: r.X + s.leftContentGutter(),
					Y: r.Y,
					W: max(r.W-s.leftContentGutter()-s.rightContentInset(), 120),
					H: r.H,
				}
			}
		}
	}
	if trigger.W <= 0 {
		trigger = menu.TriggerRect
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{X: vp.X + 80, Y: vp.Y + 80, W: 200, H: 28}
	}

	capH := clampOverlayExtent(appUi.MenuPx(304), vp.H, margin)
	spec := appUi.PlaceBelow(trigger).WithViewport(vp).WithGap(appUi.MenuPx(4)).WithMargin(margin).WithReserveHeight(capH)
	maxH := appUi.MaxHeightForSpec(spec, winW, winH, capH)
	itemCount, sepCount := 0, 0
	for _, item := range entries {
		if item.Separator {
			sepCount++
		} else {
			itemCount++
		}
	}
	estH := min(estimateEditorMenuHeight(itemCount, sepCount), maxH)
	pl := appUi.ResolvePlacement(spec, menuW, estH, winW, winH)

	bmGeom := appUi.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, Height: estH, MaxHeight: maxH, Placement: pl}
	closeBlockMenu := func() {
		s.blockMenu = nil
		appUi.Invalidate()
	}
	bmAutoFocus := menu.Mode == menuHandle && s.focusedBlock >= 0 && s.focusedBlock < len(s.doc.Blocks) &&
		(s.doc.Blocks[s.focusedBlock].Kind == model.BlockCode || s.doc.Blocks[s.focusedBlock].Kind == model.BlockRawHTML)
	appUi.PersistentOverlay("block-menu", bmGeom, closeBlockMenu, func(slot *appUi.OverlaySlot) {
		shell := appUi.ApplyPlacementMotion(appUi.MenuSurface(ui.Column().Key("block-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
			g := slot.Geom()
			_ = s.overlayAnchorSignal().Get()
			_ = s.bodyScrollState().Y()
			x, y, mh := g.X, g.Y, g.MaxHeight
			if bm := s.blockMenu; bm != nil && bm.BlockIdx >= 0 && bm.BlockIdx < len(s.doc.Blocks) {
				bid := s.doc.Blocks[bm.BlockIdx].ID
				var tr ui.Rect
				if bm.Mode == menuHandle {
					if gr, ok := s.overlayBtnBounds(fmt.Sprintf("block-grip-%d", bid)); ok {
						tr = gr
					}
				}
				if tr.W <= 0 {
					if br, ok := s.blockTextRect(bid); ok && br.W > 0 {
						tr = br
					} else if r, ok := s.blockRect(bid); ok && r.W > 0 {
						tr = ui.Rect{
							X: r.X + s.leftContentGutter(),
							Y: r.Y,
							W: max(r.W-s.leftContentGutter()-s.rightContentInset(), 120),
							H: r.H,
						}
					}
				}
				if tr.W > 0 {
					curVP, curW, curH := s.overlayViewport()
					mgn := appUi.MenuPx(theme.Space8)
					cH := clampOverlayExtent(appUi.MenuPx(304), curVP.H, mgn)
					sp := appUi.PlaceBelow(tr).WithViewport(curVP).WithGap(appUi.MenuPx(4)).WithMargin(mgn).WithReserveHeight(cH)
					mh = appUi.MaxHeightForSpec(sp, curW, curH, cH)
					eh := min(g.Height, mh)
					if eh <= 0 {
						eh = mh
					}
					p := appUi.ResolvePlacement(sp, g.Width, eh, curW, curH)
					x, y = p.X, p.Y
				}
			}
			return style.Of(style.Left(x), style.Top(y), style.Width(g.Width), style.MaxHeight(mh))
		})).Role(ui.RoleMenu)), slot.GeomPeek().Placement)
		if bmAutoFocus {
			shell.Focusable().FocusRing(false).AutoFocus()
		}
		s.recordOverlayPanel("block-menu", shell)
		shell.OnPressOutside(slot.Close)
		shell.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *appUi.OverlaySlot) {
		shell := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0))
		svc := appUi.ServicesFrom(c)
		shell.OnPointerMove(func(_, _ float32) {
			if !menu.PointerActive || menu.ActiveIndex >= 0 {
				menu.PointerActive = true
				menu.ActiveIndex = -1
				appUi.Invalidate()
			}
		})
		shell.OnScroll(func(_ ui.ScrollEvent) bool {
			if !menu.PointerActive || menu.ActiveIndex >= 0 {
				menu.PointerActive = true
				menu.ActiveIndex = -1
				appUi.Invalidate()
			}
			return false
		})
		stepDown := func() {
			s.stepSlashMenu(true)
			appUi.Invalidate()
		}
		stepUp := func() {
			s.stepSlashMenu(false)
			appUi.Invalidate()
		}
		shell.OverlayShortcut(0, ui.KeyDown, stepDown)
		shell.OverlayShortcut(0, ui.KeyRight, stepDown)
		shell.OverlayShortcut(0, ui.KeyUp, stepUp)
		shell.OverlayShortcut(0, ui.KeyLeft, stepUp)
		shell.OverlayShortcut(0, ui.KeyEnter, func() {
			if s.activateSlashMenu(svc) {
				appUi.Invalidate()
			}
		})

		shell.Children(func() {
			sc := appUi.Scroll(ensureScrollState(&menu.Scroll)).Key("block-menu-scroll").Style(style.Width(style.Fill), style.MaxHeight(appUi.MenuInnerMaxHeight(maxH)))
			sc.Children(func() {
				list := ui.Column().Key("block-menu-list").Style(style.Width(style.Fill), style.Gap(appUi.MenuPx(theme.MenuGap)))
				list.Children(func() {
					for i, item := range entries {
						i, item := i, item
						if item.Separator {
							appUi.MenuRow(appUi.MenuItemSpec{Separator: true}, false)
							continue
						}
						cmd := item.Kind
						ic := cmdIcon(cmd)
						shortcut, hint := item.Hint, ""
						if menu.Mode == menuSlash {
							shortcut, hint = "", item.Hint
						}
						row := appUi.MenuRow(appUi.MenuItemSpec{
							ID:            fmt.Sprintf("block-menu-item-%d", i),
							Label:         item.Label,
							Shortcut:      shortcut,
							Hint:          hint,
							Icon:          &ic,
							Danger:        item.Danger,
							Disabled:      item.Disabled,
							SuppressHover: !menu.PointerActive,
							OnClick: func() {
								if !item.Disabled {
									s.executeBlockCmd(svc, menu.BlockIdx, menu.Mode, cmd)
									appUi.Invalidate()
								}
							},
						}, !menu.PointerActive && i == menu.ActiveIndex)
						row.OnHover(func(in bool) {
							if in && menu.PointerActive && !item.Disabled {
								menu.ActiveIndex = i
							}
						})
					}
				})
			})
		})
	})
}

func cmdIcon(cmd blockCmdKind) icons.Icon {
	switch cmd {
	case cmdTurnParagraph:
		return icons.Text
	case cmdTurnH1:
		return icons.Heading1
	case cmdTurnH2:
		return icons.Heading2
	case cmdTurnH3:
		return icons.Heading3
	case cmdTurnBullet:
		return icons.ListBullet
	case cmdTurnNumbered:
		return icons.ListNumbered
	case cmdTurnTodo:
		return icons.Todo
	case cmdTurnQuote:
		return icons.Quote
	case cmdCallout:
		return icons.Callout
	case cmdCode:
		return icons.Code
	case cmdCodeMermaid, cmdCodeMindMap:
		return icons.Diagram
	case cmdCodeMath:
		return icons.Math
	case cmdTable:
		return icons.Table
	case cmdDivider:
		return icons.Divider
	case cmdImage:
		return icons.Image
	case cmdAI:
		return icons.Sparkles
	case cmdDuplicate:
		return icons.Duplicate
	case cmdMoveUp:
		return icons.ArrowUp
	case cmdMoveDown:
		return icons.ArrowDown
	case cmdDelete:
		return icons.Trash
	case cmdMediaFullscreen:
		return icons.Maximize
	case cmdAlignLeft:
		return icons.AlignLeft
	case cmdAlignCenter:
		return icons.AlignCenter
	case cmdAlignRight:
		return icons.AlignRight
	case cmdOpenExternal:
		return icons.LinkOpen
	case cmdTableToggleHeader:
		return icons.Table
	case cmdMindMapToggleLayout:
		return icons.Columns
	case cmdMindMapFullscreen:
		return icons.Maximize
	case cmdMindMapExport:
		return icons.Download
	default:
		return icons.Text
	}
}

// --- 4. Code Block Language Picker & Table Menu & Image Sub-Popovers ---

func (s *Session) renderCodeLangMenuOverlay() {
	if s.codeLangMenuBlock == 0 {
		return
	}
	idx := s.blockIndexByID(s.codeLangMenuBlock)
	if idx < 0 {
		s.codeLangMenuBlock = 0
		return
	}
	b := &s.doc.Blocks[idx]
	curCanon := codepreview.CanonicalLanguage(b.Language)

	vp, winW, winH := s.overlayViewport()
	trigger, ok := s.overlayBtnBounds(fmt.Sprintf("code-lang-%d", b.ID))
	if !ok {
		if r, rOk := s.blockRect(b.ID); rOk && r.W > 0 {
			trigger = ui.Rect{X: max(r.X+r.W-88, r.X), Y: r.Y + 6, W: 80, H: 22}
		} else {
			trigger = ui.Rect{X: vp.X + 200, Y: vp.Y + 100, W: 80, H: 22}
		}
	}
	margin := appUi.MenuPx(theme.Space8)
	menuW := clampOverlayExtent(appUi.MenuPx(200), vp.W, margin)
	capH := clampOverlayExtent(appUi.MenuPx(304), vp.H, margin)
	spec := appUi.PlaceBelow(trigger).WithViewport(vp).WithAlignX(appUi.AlignX{Kind: appUi.AlignRight}).WithGap(appUi.MenuPx(6)).WithMargin(margin).WithReserveHeight(capH)
	maxH := appUi.MaxHeightForSpec(spec, winW, winH, capH)
	estH := min(estimateEditorMenuHeight(len(codeLanguages), 0), maxH)
	pl := appUi.ResolvePlacement(spec, menuW, estH, winW, winH)

	specs := make([]appUi.MenuItemSpec, 0, len(codeLanguages))
	for i, lang := range codeLanguages {
		opt := lang
		specs = append(specs, appUi.MenuItemSpec{
			ID:      fmt.Sprintf("code-lang-item-%d", i),
			Label:   opt.Label,
			Checked: curCanon == opt.Tag,
			OnClick: func() {
				s.pushUndo()
				b.Language = opt.Tag
				b.Dirty = true
				b.CleanSource = ""
				s.codeLangMenuBlock = 0
				s.markDirty()
			},
		})
	}

	clGeom := appUi.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, Height: estH, MaxHeight: maxH, Placement: pl}
	closeCodeLang := func() {
		s.codeLangMenuBlock = 0
		appUi.Invalidate()
	}
	appUi.PersistentOverlay("code-lang-menu", clGeom, closeCodeLang, func(slot *appUi.OverlaySlot) {
		shell := appUi.ApplyPlacementMotion(appUi.MenuSurface(ui.Column().Key("code-lang-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
			g := slot.Geom()
			_ = s.overlayAnchorSignal().Get()
			_ = s.bodyScrollState().Y()
			x, y, mh := g.X, g.Y, g.MaxHeight
			if bid := s.codeLangMenuBlock; bid != 0 {
				tr, ok := s.overlayBtnBounds(fmt.Sprintf("code-lang-%d", bid))
				if !ok {
					if r, rOk := s.blockRect(bid); rOk && r.W > 0 {
						tr = ui.Rect{X: max(r.X+r.W-88, r.X), Y: r.Y + 6, W: 80, H: 22}
					}
				}
				if tr.W > 0 {
					curVP, curW, curH := s.overlayViewport()
					mgn := appUi.MenuPx(theme.Space8)
					cH := clampOverlayExtent(appUi.MenuPx(304), curVP.H, mgn)
					sp := appUi.PlaceBelow(tr).WithViewport(curVP).WithAlignX(appUi.AlignX{Kind: appUi.AlignRight}).WithGap(appUi.MenuPx(6)).WithMargin(mgn).WithReserveHeight(cH)
					mh = appUi.MaxHeightForSpec(sp, curW, curH, cH)
					eh := min(g.Height, mh)
					if eh <= 0 {
						eh = mh
					}
					p := appUi.ResolvePlacement(sp, g.Width, eh, curW, curH)
					x, y = p.X, p.Y
				}
			}
			return style.Of(style.Left(x), style.Top(y), style.Width(g.Width), style.MaxHeight(mh))
		})).Role(ui.RoleMenu)), slot.GeomPeek().Placement).
			Focusable().FocusRing(false).AutoFocus()
		s.recordOverlayPanel("code-lang-menu", shell)
		shell.OnPressOutside(slot.Close)
		shell.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *appUi.OverlaySlot) {
		shell := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0))
		cur := &s.codeLangCursor
		appUi.NavigateMenu(shell, specs, cur)
		shell.Children(func() {
			appUi.Scroll(s.codeLangScrollState()).Key("code-lang-scroll").Style(style.Width(style.Fill), style.MaxHeight(appUi.MenuInnerMaxHeight(maxH))).
				Children(func() {
					ui.Column().Key("code-lang-list").Style(style.Width(style.Fill), style.Gap(appUi.MenuPx(theme.MenuGap))).Children(func() {
						for i, sp := range specs {
							appUi.MenuRow(sp, i == *cur)
						}
					})
				})
		})
	})
}

func (s *Session) renderTableMenuOverlay() {
	s.renderTableBorderMenuOverlay()
}

// --- 6. Right-side annotations & block-foot fallback ---

const (
	annotationCardMinWidth     float32 = 180
	annotationCardWideMinWidth float32 = 360
)

type annotationLayoutMode uint8

const (
	annotLayoutBelow annotationLayoutMode = iota
	annotLayoutNarrow
	annotLayoutWide
)

func annotationLayoutForWidth(maxW float32) annotationLayoutMode {
	if maxW <= 0 {
		return annotLayoutBelow
	}
	if maxW < annotationCardWideMinWidth {
		return annotLayoutNarrow
	}
	return annotLayoutWide
}

func annotationContentPadLeft(mode annotationLayoutMode) float32 {
	if mode == annotLayoutNarrow {
		return 0
	}
	return theme.Space20
}

type anchoredAnnotation struct {
	ann     *model.Annotation
	blockID model.BlockID
}

type annotationFrame struct {
	railLeft, railWidth float32
	right               []anchoredAnnotation
	below               map[model.BlockID][]*model.Annotation
	hovered             string
	pickerAnn           *model.Annotation
	pickerAnchor        ui.Element
}

func (s *Session) placeAnnotations(canvasLeft, canvasWidth float32) annotationFrame {
	var frame annotationFrame
	if s.minimal || len(s.annotations) == 0 {
		return frame
	}
	// Match the centered document flow. Leave room for the widest block's
	// bleed, the gap next to it, and the scrollbar at the right edge.
	flowWidth := min(canvasWidth, s.outerFlowWidth())
	bodyRight := canvasLeft + (canvasWidth+flowWidth)*0.5 - s.rightContentInset()
	frame.railLeft = bodyRight + s.bandBleed() + theme.Space8
	frame.railWidth = max(canvasLeft+canvasWidth-theme.ScrollGutter-frame.railLeft, 0)

	countW := ui.ShapeText("1", style.Of(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl))), 0).Width
	for _, ann := range s.annotations {
		if !isAnnotationVisible(ann) {
			continue
		}
		need := annotationCardMinWidth
		if isReactionOnlyAnnotation(ann) {
			need = 0
		}
		for _, emoji := range ann.Reactions {
			iconW := ui.ShapeText(emoji, style.FontSize(theme.FontBody), 0).Width
			need = max(need, iconW+countW+2*theme.Space8+theme.Space4+2) // Include the pill's border.
		}
		right := frame.railWidth >= need
		start := s.blockIndexByID(ann.StartBlockID)
		end := s.blockIndexByID(ann.EndBlockID)
		block := max(start, end)
		if right && start >= 0 {
			block = start
		}
		block = s.visibleAnnotationAnchorIndex(block)
		if block < 0 {
			continue
		}
		blockID := s.doc.Blocks[block].ID
		if right {
			frame.right = append(frame.right, anchoredAnnotation{ann: ann, blockID: blockID})
			continue
		}
		if frame.below == nil {
			frame.below = make(map[model.BlockID][]*model.Annotation)
		}
		frame.below[blockID] = append(frame.below[blockID], ann)
	}
	return frame
}

func isReactionOnlyAnnotation(ann *model.Annotation) bool {
	return ann != nil && ann.Note == "" && ann.RewriteResult == "" && ann.Answer == "" && ann.RewritePrompt == "" && ann.AIError == "" && len(ann.Reactions) > 0
}

func (s *Session) renderReactionPill(id string, ann *model.Annotation, emoji string) {
	active := s.activeAnnotID == ann.ID || s.hoveredAnnotID == ann.ID || s.reactionPickerAnnotID == ann.ID
	rc := theme.Ocean().ReactionPill(active)
	pill := ui.ButtonBase().Key(id).Style(style.Height(theme.IconButtonBox), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space4), style.Radius(theme.RadiusPill), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(emoji)
	pillHovered := s.pointerInElement(pill)
	pillBG := rc.BG
	if pillHovered {
		pillBG = rc.HoverBG
		s.frameAnnotations.hovered = ann.ID
	}
	if theme.GlassShellEnabled() {
		appUi.GlassControlSurface(pill, pillHovered, false, active)
	} else {
		appUi.AnimateSurfaceColors(pill, pillBG, rc.Border, true)
		pill.Style(style.Hover(style.Background(rc.HoverBG)))
	}
	appUi.TactileCard(pill, pillHovered, false, active, false)
	pill.Children(func() {
		ui.Text(emoji).Style(style.FontSize(theme.FontBody))
		ui.Text("1").Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(rc.FG))
	})
	pill.OnClick(func() {
		s.reactionPickerAnnotID = ""
		s.toggleReactionByID(ann.ID, emoji)
		appUi.Invalidate()
	})
	if !s.readOnly {
		pill.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerRelease && ev.Button == 1 {
				if s.reactionPickerAnnotID == ann.ID {
					s.reactionPickerAnnotID = ""
				} else {
					s.reactionPickerAnnotID = ann.ID
				}
				appUi.Invalidate()
			}
		})
	}
	if !s.readOnly && s.reactionPickerAnnotID == ann.ID && !s.frameAnnotations.pickerAnchor.Valid() {
		s.frameAnnotations.pickerAnn = ann
		s.frameAnnotations.pickerAnchor = pill
	}
}

func (s *Session) annotationBlockInEditMode(ann *model.Annotation) bool {
	if ann == nil || s.readOnly || s.doc == nil || s.annotInlineEditBlock == 0 || s.focusedBlock < 0 || s.focusedBlock >= len(s.doc.Blocks) {
		return false
	}
	if s.doc.Blocks[s.focusedBlock].ID != s.annotInlineEditBlock {
		return false
	}
	aIdx := s.blockIndexByID(ann.StartBlockID)
	bIdx := s.blockIndexByID(ann.EndBlockID)
	if aIdx < 0 || bIdx < 0 {
		return false
	}
	if aIdx > bIdx {
		aIdx, bIdx = bIdx, aIdx
	}
	return s.focusedBlock >= aIdx && s.focusedBlock <= bIdx
}

// renderAnnotationItem draws one annotation. An annotation keeps its size at
// every text zoom, so the popups it opens do too.
func (s *Session) renderAnnotationItem(ann *model.Annotation, maxW float32) {
	appUi.WithMenuScale(1, func() { s.renderAnnotationItemBody(ann, maxW) })
}

func (s *Session) renderAnnotationItemBody(ann *model.Annotation, maxW float32) {
	pal := theme.Ocean()
	mode := annotationLayoutForWidth(maxW)
	editing := s.editingAnnotID == ann.ID && !s.readOnly
	busy := !s.aiDisabled && !editing && ann.RewriteBusy
	activeVer, verIdx, verTotal, hasVer := s.activeAnnotationVersion(ann)
	isResult := !s.aiDisabled && !editing && !busy && hasVer

	padTop, padRight, padBottom, padLeft := theme.Space8, theme.Space8, theme.Space8, theme.Space10
	if mode == annotLayoutBelow {
		padTop, padRight, padBottom, padLeft = theme.Space10, theme.Space12, theme.Space12, theme.Space12
	}
	glassShell := theme.GlassShellEnabled()
	if glassShell {
		padTop, padRight, padBottom, padLeft = theme.Space8, theme.Space8, theme.Space8, theme.Space8
		if mode == annotLayoutBelow {
			padTop, padRight, padBottom, padLeft = theme.Space12, theme.Space12, theme.Space12, theme.Space12
		}
	}
	cardAttrs := []style.Attr{
		style.MinWidth(0), style.Padding(padTop, padRight, padBottom, padLeft),
		style.Gap(theme.Space6), style.Overflow(style.Clip), appUi.GutterHandleTransition(),
	}
	if maxW > 0 {
		cardAttrs = append(cardAttrs, style.Width(maxW), style.MaxWidth(style.Percent(100)))
	} else {
		cardAttrs = append(cardAttrs, style.Width(style.Fill))
	}
	card := ui.Column().Key("annotation-card-" + ann.ID).Style(cardAttrs...)
	cardHovered := s.pointerInElement(card)
	if cardHovered {
		s.frameAnnotations.hovered = ann.ID
	}
	hot := cardHovered || s.hoveredAnnotID == ann.ID
	if glassShell {
		appUi.GroupCardSurface(card)
		if hot || editing || busy {
			card.Style(style.BorderWidth(0.5), style.BorderColor(pal.SelectedBorder))
		}
	} else {
		borderCol := pal.Hairline
		if hot || editing || busy {
			borderCol = pal.SelectedBorder
		}
		card.Style(style.Radius(theme.RadiusLG))
		appUi.AnimateSurfaceColors(card, pal.Menu, borderCol, true)
	}
	card.Children(func() {
		switch {
		case editing:
			s.renderAnnotationHeader(ann, false, false)
			s.renderAnnotationEditor(ann)
		case busy:
			s.renderAnnotationBusy(ann, mode)
		case isResult:
			s.renderAnnotationResultBar(ann, activeVer, verIdx, verTotal, mode)
		default:
			if mode == annotLayoutNarrow {
				s.renderAnnotationHeader(ann, false, hot && !s.readOnly)
				s.renderAnnotationNote(ann)
			} else {
				s.renderAnnotationNoteBar(ann)
			}
		}
	})
	if editing {
		card.OnPressOutside(func() {
			s.commitAnnotationEdit(ann.ID)
			appUi.Invalidate()
		})
	}
}

// renderAnnotationHeader draws the quote row: marker, quoted source text, hover actions.
func (s *Session) renderAnnotationHeader(ann *model.Annotation, isResult, showActions bool) {
	pal := theme.Ocean()
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(theme.HeightMicro), style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
		ui.Row().Style(style.Width(theme.IconInline), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if isResult {
				icons.Draw(icons.Sparkles, theme.IconInline, pal.DuoIconColors(pal.Accent))
			} else {
				ui.Box().Style(style.Width(theme.Space6), style.Height(theme.Space6), style.Radius(theme.RadiusPill), style.Background(pal.AnnotSendDot))
			}
		})
		head := ann.QuotedText
		if isResult {
			head = theme.Tr("AI 改写", "AI rewrite")
			if ann.Answer != "" {
				head = theme.Tr("AI 回答", "AI answer")
			}
		}
		ui.Text(head).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
		if !showActions {
			return
		}
		delBtn := appUi.IconButton(icons.Trash, appUi.IconButtonOptions{
			ID: "annotation-delete-" + ann.ID, Label: theme.Tr("删除批注", "Delete annotation"), Size: theme.HeightMicro, IconSize: theme.IconInline, Danger: true,
		})
		delBtn.OnClick(func() {
			s.deleteAnnotationByID(ann.ID)
			appUi.Invalidate()
		})
	})
}

// renderAnnotationNoteBar draws the compact Scheme C full-width note bar (C1).
func (s *Session) renderAnnotationNoteBar(ann *model.Annotation) {
	pal := theme.Ocean()
	noteTxt := ann.Note
	if noteTxt == "" && !s.aiDisabled {
		noteTxt = ann.RewritePrompt
	}
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.HeightCompact), style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
		ui.Box().Style(style.Width(theme.Space6), style.Height(theme.Space6), style.NoShrink(true), style.Radius(theme.RadiusPill), style.Background(pal.AnnotSendDot))
		if s.readOnly {
			ui.Text(noteTxt).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text))
		} else {
			body := ui.ButtonBase().Key("annotation-edit-"+ann.ID).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Cursor(style.CursorText)).Label(theme.Tr("编辑批注", "Edit annotation"))
			body.Children(func() {
				ui.Text(noteTxt).Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text))
			})
			body.OnClick(func() {
				s.beginAnnotationEdit(ann)
				appUi.Invalidate()
			})
		}
		if s.readOnly {
			return
		}
		delBtn := appUi.IconButton(icons.Trash, appUi.IconButtonOptions{
			ID: "annotation-delete-" + ann.ID, Label: theme.Tr("删除批注", "Delete annotation"), Size: theme.HeightCompact, IconSize: theme.IconInline, Danger: true,
		})
		delBtn.OnClick(func() {
			s.deleteAnnotationByID(ann.ID)
			appUi.Invalidate()
		})
		canRewrite := !s.aiDisabled && (ann.RewritePrompt != "" || (strings.TrimSpace(ann.Note) != "" && s.annotationAIResponder != nil))
		if canRewrite {
			sparkles := icons.Sparkles
			apply := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
				ID: "annotation-accept-" + ann.ID, Label: theme.Tr("按批注改写", "Rewrite"), Leading: &sparkles,
				Style: appUi.ButtonSecondary, Height: theme.HeightCompact,
			})
			apply.OnClick(func() {
				if ann.RewritePrompt != "" {
					annID, prompt := ann.ID, ann.RewritePrompt
					s.runOrDeferFlowMutation(func() {
						s.ApplyAnnotationRewrite(annID, prompt)
					})
				} else {
					s.GenerateAnnotationByID(ann.ID)
				}
				appUi.Invalidate()
			})
		}
	})
}

func (s *Session) renderAnnotationNote(ann *model.Annotation) {
	pal := theme.Ocean()
	noteTxt := ann.Note
	if noteTxt == "" && !s.aiDisabled {
		noteTxt = ann.RewritePrompt
	}
	if n := len(ann.Thread); n > 0 && !s.aiDisabled {
		if prev := strings.Join(strings.Fields(ann.Thread[n-1].A), " "); prev != "" {
			ui.Text(prev).Style(style.Width(style.Fill), style.MinWidth(0), style.SingleLine(true), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Placeholder))
		}
	}
	if noteTxt != "" {
		if s.readOnly {
			ui.Text(noteTxt).Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text))
		} else {
			body := ui.ButtonBase().Key("annotation-edit-"+ann.ID).Style(style.Width(style.Fill), style.MinWidth(0), style.Cursor(style.CursorText)).Label(theme.Tr("编辑批注", "Edit annotation"))
			body.Children(func() {
				ui.Text(noteTxt).Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text))
			})
			body.OnClick(func() {
				s.beginAnnotationEdit(ann)
				appUi.Invalidate()
			})
		}
	}
	canRewrite := !s.aiDisabled && !s.readOnly && (ann.RewritePrompt != "" || (strings.TrimSpace(ann.Note) != "" && s.annotationAIResponder != nil))
	if !canRewrite {
		return
	}
	sparkles := icons.Sparkles
	ui.Row().Style(style.Width(style.Fill), style.Padding(theme.Space4, 0, 0, 0), style.Justify(style.End)).Children(func() {
		apply := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
			ID: "annotation-accept-" + ann.ID, Label: theme.Tr("按批注改写", "Rewrite"), Leading: &sparkles,
			Style: appUi.ButtonSecondary, Height: theme.HeightCompact,
		})
		apply.OnClick(func() {
			if ann.RewritePrompt != "" {
				annID, prompt := ann.ID, ann.RewritePrompt
				s.runOrDeferFlowMutation(func() {
					s.ApplyAnnotationRewrite(annID, prompt)
				})
			} else {
				s.GenerateAnnotationByID(ann.ID)
			}
			appUi.Invalidate()
		})
	})
}

// renderAnnotationBusy renders the in-flight generation bar (C3) with stop control and prompt history.
func (s *Session) renderAnnotationBusy(ann *model.Annotation, mode annotationLayoutMode) {
	pal := theme.Ocean()
	isFollowup := len(ann.Thread) > 0
	statusLabel := theme.Tr("思考中…", "Thinking…")
	if isFollowup {
		statusLabel = theme.Tr("正在按追问改写…", "Revising follow-up…")
	}
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.HeightCompact), style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
		ui.Row().Style(style.Width(theme.IconInline), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Spinner().Style(style.FontSize(theme.IconInline), style.TextColor(pal.Accent))
		})
		ui.Text(statusLabel).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
		if !s.readOnly {
			stopIc := icons.Stop
			stopBtn := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
				ID: "ann-stop-" + ann.ID, Label: theme.Tr("停止", "Stop"), Leading: &stopIc,
				Style: appUi.ButtonSecondary, Height: theme.HeightCompact,
			})
			stopBtn.OnClick(func() {
				s.CancelAnnotationGeneration(ann.ID)
				appUi.Invalidate()
			})
		}
	})
	prompts := make([]string, 0, len(ann.Thread)+1)
	for _, t := range ann.Thread {
		prompts = append(prompts, t.Q)
	}
	if strings.TrimSpace(ann.Note) != "" {
		prompts = append(prompts, ann.Note)
	}
	if len(prompts) > 0 {
		s.renderAnnotationPromptHistory(ann.ID, prompts, len(prompts)-1, false, mode)
	}
}

// renderAnnotationResultBar renders Scheme C's control bar for single-turn (C2) and multi-turn (C4) results.
func (s *Session) renderAnnotationResultBar(ann *model.Annotation, activeVer annotationVersion, verIdx, verTotal int, mode annotationLayoutMode) {
	pal := theme.Ocean()
	narrow := mode == annotLayoutNarrow
	isAnswer := activeVer.Kind == model.AnnotationReplyAnswer
	versions := annotationVersions(ann)

	renderActions := func() {
		if s.readOnly {
			return
		}
		if isAnswer {
			checkIc := icons.Check
			padX := theme.Space10
			if narrow {
				padX = theme.Space8
			}
			done := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
				ID: "ann-answer-done-" + ann.ID, Label: theme.Tr("知道了", "Got it"), Leading: &checkIc,
				Style: appUi.ButtonSecondary, SecondaryShellBG: true, Height: theme.HeightCompact, PaddingX: padX,
			})
			done.OnClick(func() {
				s.deleteAnnotationByID(ann.ID)
				appUi.Invalidate()
			})
			return
		}
		dismiss := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
			ID: "ann-dismiss-" + ann.ID, Label: theme.Tr("忽略", "Dismiss"),
			Style: appUi.ButtonGhost, Height: theme.HeightCompact,
		})
		dismiss.OnClick(func() {
			s.dismissAnnotationRewrite(ann.ID)
			appUi.Invalidate()
		})
		acc := appUi.ActionButtonWithOptions(appUi.ActionButtonOptions{
			ID: "ann-accept-" + ann.ID, Label: theme.Tr("替换原文", "Replace"),
			Style: appUi.ButtonPrimary, Height: theme.HeightCompact,
		})
		acc.OnClick(func() {
			annID, text := ann.ID, activeVer.Text
			s.runOrDeferFlowMutation(func() {
				s.ApplyAnnotationRewrite(annID, text)
			})
			appUi.Invalidate()
		})
	}

	inlinePromptInHeader := mode == annotLayoutBelow && isAnswer && verTotal == 1 && strings.TrimSpace(activeVer.Prompt) != ""
	actionsBelow := narrow && (!isAnswer || theme.GlassShellEnabled())

	// Top row: sparkles + version switcher / title / inline prompt + right-aligned actions.
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.HeightCompact), style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
		ui.Row().Style(style.Width(theme.IconInline), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			icons.Draw(icons.Sparkles, theme.IconInline, pal.DuoIconColors(pal.Accent))
		})
		switch {
		case verTotal > 1:
			ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
				prevBtn := appUi.IconButton(icons.ChevronLeft, appUi.IconButtonOptions{
					ID: "ann-ver-prev-" + ann.ID, Label: theme.Tr("上一版", "Previous version"),
					Size: theme.IconButtonBox, IconSize: theme.IconMicro, Disabled: verIdx <= 0,
				})
				if verIdx > 0 {
					prevBtn.OnClick(func() {
						s.setAnnotationVersion(ann.ID, verIdx-1)
						appUi.Invalidate()
					})
				}
				ui.Textf("%d / %d", verIdx+1, verTotal).Style(style.SingleLine(true), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary))
				nextBtn := appUi.IconButton(icons.ChevronRight, appUi.IconButtonOptions{
					ID: "ann-ver-next-" + ann.ID, Label: theme.Tr("下一版", "Next version"),
					Size: theme.IconButtonBox, IconSize: theme.IconMicro, Disabled: verIdx >= verTotal-1,
				})
				if verIdx < verTotal-1 {
					nextBtn.OnClick(func() {
						s.setAnnotationVersion(ann.ID, verIdx+1)
						appUi.Invalidate()
					})
				}
			})
		case !narrow && !isAnswer:
			ui.Text(theme.Tr("批注", "Note")).Style(style.NoShrink(true), style.SingleLine(true), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Placeholder))
			ui.Text(activeVer.Prompt).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
		case inlinePromptInHeader:
			ui.Text(theme.Tr("AI 回答", "AI answer")).Style(style.NoShrink(true), style.SingleLine(true), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
			ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Padding(0, 0, 0, theme.Space8), style.Align(style.Center), style.Gap(theme.Space6)).Children(func() {
				ui.Text(theme.Tr("批注", "Note")).Style(style.NoShrink(true), style.SingleLine(true), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Placeholder))
				ui.Text(activeVer.Prompt).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Text))
			})
		default:
			head := theme.Tr("AI 改写", "AI rewrite")
			if isAnswer {
				head = theme.Tr("AI 回答", "AI answer")
			}
			ui.Text(head).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
		}
		if !actionsBelow && !s.readOnly {
			ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(theme.Space4)).Children(renderActions)
		}
	})

	// Multi-turn prompt history (or single-turn prompt when not already placed in the header).
	if verTotal > 1 || narrow || (isAnswer && !inlinePromptInHeader) {
		prompts := make([]string, len(versions))
		for i, v := range versions {
			prompts[i] = v.Prompt
		}
		if len(prompts) > 0 && (verTotal > 1 || strings.TrimSpace(prompts[0]) != "") {
			s.renderAnnotationPromptHistory(ann.ID, prompts, verIdx, verTotal > 1, mode)
		}
	}

	// Body preview: always shown for AI answers; for rewrites, shown only when the paragraph
	// is focused for editing (so inline diff in the paragraph yields cleanly to the editor input).
	padLeft := annotationContentPadLeft(mode)
	renderBodyWrap := func(fn func()) {
		ui.Box().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space2, 0, theme.Space2, padLeft)).Children(func() {
			col := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space4))
			if mode == annotLayoutBelow {
				col.Style(style.MaxWidth(theme.AnnotBelowContentMaxWidth))
			}
			col.Children(fn)
		})
	}
	if isAnswer {
		renderBodyWrap(func() {
			s.annotationMarkdown(activeVer.Text, mode)
		})
	} else if s.annotationBlockInEditMode(ann) {
		renderBodyWrap(func() {
			fontSize, lineH := theme.FontBody, theme.LineTitle
			switch mode {
			case annotLayoutNarrow:
				fontSize, lineH = theme.FontSmall, theme.LineBody
			case annotLayoutBelow:
				fontSize, lineH = theme.FontEditor, theme.LineEditor
				if q := strings.TrimSpace(ann.QuotedText); q != "" {
					ui.Text(q).Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Placeholder), style.Strikethrough(true))
				}
			}
			ui.Text(activeVer.Text).Style(style.Width(style.Fill), style.MinWidth(0), style.FontSize(fontSize), style.FixedLineHeight(lineH), style.TextColor(pal.SelectionFG))
		})
	}

	// Narrow rail fallback: put rewrite actions on their own right-aligned row above follow-up.
	if actionsBelow && !s.readOnly {
		ui.Row().Style(style.Width(style.Fill), style.Padding(theme.Space2, 0, 0, 0), style.Align(style.Center), style.Justify(style.End), style.Gap(theme.Space4)).Children(renderActions)
	}

	s.renderAnnotationFollowup(ann, verTotal > 1, mode)
}

// renderAnnotationPromptHistory displays initial note + follow-up rounds, folding middle turns when > 2.
func (s *Session) renderAnnotationPromptHistory(id string, prompts []string, activeIdx int, selectable bool, mode annotationLayoutMode) {
	pal := theme.Ocean()
	padLeft := annotationContentPadLeft(mode)
	expanded := s.annotThreadExpanded != nil && s.annotThreadExpanded[id]

	renderTurnRow := func(turnIdx int, text string) {
		label := theme.Tr("追问", "Follow-up")
		if turnIdx == 0 {
			label = theme.Tr("批注", "Note")
		} else if len(prompts) > 2 {
			label = fmt.Sprintf(theme.Tr("追问 %d", "Follow-up %d"), turnIdx)
		}
		isActive := turnIdx == activeIdx
		txtCol := pal.TextSecondary
		if isActive {
			txtCol = pal.Text
		}
		rowFn := func() {
			ui.Text(label).Style(style.NoShrink(true), style.SingleLine(true), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Placeholder))
			ui.Text(text).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(txtCol))
		}
		if selectable {
			btn := ui.ButtonBase().Key(fmt.Sprintf("ann-turn-%s-%d", id, turnIdx)).Style(style.Width(style.Fill), style.MinWidth(0), style.Radius(theme.RadiusSM), style.Padding(theme.Space2, theme.Space4), style.Align(style.Start), style.Gap(theme.Space8), style.Cursor(style.CursorPointer)).Label(label)
			slide := theme.GlassShellEnabled() && isActive && appUi.SlidesSelection()
			if theme.GlassShellEnabled() {
				appUi.GlassListRowSurface(btn, isActive && !slide, false)
			} else {
				btn.Style(style.Hover(style.Background(pal.Hover)))
			}
			btn.Children(func() {
				if slide {
					appUi.SlidingSelectionPill(annotTurnSelectionMatch{session: s, id: id})
				}
				rowFn()
			})
			btn.OnClick(func() {
				s.setAnnotationVersion(id, turnIdx)
				appUi.Invalidate()
			})
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Start), style.Gap(theme.Space8)).Children(rowFn)
	}

	histCol := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(0, 0, 0, padLeft), style.Gap(theme.Space2))
	if mode == annotLayoutBelow {
		histCol.Style(style.MaxWidth(theme.AnnotBelowContentMaxWidth + padLeft))
	}
	histCol.Children(func() {
		n := len(prompts)
		if n <= 2 || expanded {
			for i, p := range prompts {
				renderTurnRow(i, p)
			}
			if n > 2 {
				toggle := ui.ButtonBase().Key("ann-thread-toggle-"+id).Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space4, 0, theme.Space4), style.Radius(theme.RadiusSM), style.Align(style.Center), style.Gap(theme.Space4), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.Hover))).
					Label(theme.Tr("收起历史", "Collapse history"))
				toggle.Children(func() {
					icons.DrawAnimated(icons.ChevronUp, theme.IconMicro, pal.DuoIconColors(pal.Placeholder), false)
					ui.Text(theme.Tr("收起历史", "Collapse history")).Style(style.SingleLine(true), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.Placeholder))
				})
				toggle.OnClick(func() {
					if s.annotThreadExpanded == nil {
						s.annotThreadExpanded = make(map[string]bool)
					}
					s.annotThreadExpanded[id] = false
					s.requestRedraw()
				})
			}
			return
		}

		// Folded view for 3+ rounds: show first note, fold toggle, and active/latest follow-up.
		renderTurnRow(0, prompts[0])
		hidden := n - 2
		showMidActive := activeIdx > 0 && activeIdx < n-1
		if showMidActive {
			hidden = n - 3
		}
		if hidden > 0 {
			lbl := fmt.Sprintf(theme.Tr("展开其余 %d 条追问", "Show %d earlier follow-ups"), hidden)
			toggle := ui.ButtonBase().Key("ann-thread-toggle-"+id).Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space4, 0, theme.Space4), style.Radius(theme.RadiusSM), style.Align(style.Center), style.Gap(theme.Space4), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.Hover))).Label(lbl)
			toggle.Children(func() {
				icons.DrawAnimated(icons.ChevronDown, theme.IconMicro, pal.DuoIconColors(pal.Placeholder), false)
				ui.Text(lbl).Style(style.SingleLine(true), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.Placeholder))
			})
			toggle.OnClick(func() {
				if s.annotThreadExpanded == nil {
					s.annotThreadExpanded = make(map[string]bool)
				}
				s.annotThreadExpanded[id] = true
				s.requestRedraw()
			})
		}
		if showMidActive {
			renderTurnRow(activeIdx, prompts[activeIdx])
		}
		renderTurnRow(n-1, prompts[n-1])
	})
}

// renderAnnotationFollowup is the rounded follow-up input bar under an AI reply: type, Enter or click arrow to send.
func (s *Session) renderAnnotationFollowup(ann *model.Annotation, hasMultipleTurns bool, mode annotationLayoutMode) {
	if s.readOnly || s.aiDisabled || s.annotationAIResponder == nil {
		return
	}
	pal := theme.Ocean()
	if s.followupDrafts == nil {
		s.followupDrafts = make(map[string]*string)
	}
	draft := s.followupDrafts[ann.ID]
	if draft == nil {
		draft = new(string)
		s.followupDrafts[ann.ID] = draft
	}
	ph := theme.Tr("不满意？继续追问…", "Not quite right? Ask a follow-up…")
	if hasMultipleTurns {
		ph = theme.Tr("还想怎么改？继续追问…", "Refine further…")
	}
	hasDraft := strings.TrimSpace(*draft) != ""
	id := ann.ID

	padTop, padLeft := float32(0), float32(0)
	if mode == annotLayoutBelow {
		padTop, padLeft = theme.Space2, theme.Space20
	}
	ui.Box().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(padTop, 0, 0, padLeft)).Children(func() {
		field := ui.Row().Key("ann-followup-wrap-"+id).Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(theme.HeightControl), style.Padding(theme.Space4, theme.Space4, theme.Space4, theme.Space10), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusMD))
		if theme.GlassShellEnabled() {
			appUi.GlassControlSurface(field, false, false, false)
		} else {
			field.Style(style.Background(pal.Shell))
		}
		field.Children(func() {
			draftSig := ui.NewSignal(*draft)
			in := ui.TextAreaBase(draftSig).Lines(1, 4).Placeholder(ph)
			in.Key("ann-followup-"+id).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Padding(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.PlaceholderColor(pal.Placeholder)).Label(theme.Tr("追问", "Follow up"))
			in.OnChange(func() {
				*draft = draftSig.Peek()
				appUi.Invalidate()
			})
			appUi.AutoHideScrollbars(in.Element)
			appUi.InputEditMenu(in.Element)
			in.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
				if in.Composing() {
					return false
				}
				switch {
				case k.Key == ui.KeyEscape:
					*draft = ""
					draftSig.Set("")
					appUi.Invalidate()
					return true
				case k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift):
					return true
				case isAnnotationSubmitKey(k):
					if s.SendAnnotationFollowup(id, k.Text()) {
						delete(s.followupDrafts, id)
					}
					appUi.Invalidate()
					return true
				}
				return false
			}))
			if in.Focused() {
				s.frameTabChildFocused = true
			}

			sendBG := pal.BtnBorder
			sendFG := pal.AccentText
			if hasDraft {
				sendBG = pal.Accent
			}
			sendBtn := ui.ButtonBase().Key("ann-followup-send-"+id).Style(style.Width(theme.IconButtonBox), style.Height(theme.IconButtonBox), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Background(sendBG)).
				Label(theme.Tr("发送追问", "Send follow-up"))
			if hasDraft {
				sendBtn.Style(style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.AccentHover)))
			} else {
				sendBtn.Disabled(true)
			}
			sendBtn.Children(func() {
				icons.Draw(icons.ArrowUp, theme.IconMicro, pal.MonoIconColors(sendFG))
			})
			sendBtn.OnClick(func() {
				if hasDraft && s.SendAnnotationFollowup(id, *draft) {
					delete(s.followupDrafts, id)
					appUi.Invalidate()
				}
			})
		})
	})
}

// forwardRailScroll lets the wheel over a margin card scroll the document beneath it.
func (s *Session) forwardRailScroll(ev ui.ScrollEvent) bool {
	if ev.Mods&ui.Ctrl != 0 {
		return false
	}
	bs := s.bodyScrollState()
	maxY := bs.MaxY()
	if !ev.Precise {
		// A wheel notch glides as it does over the page itself.
		from := bs.Y()
		if bs.Scrolling() {
			from = s.railWheelTo
		}
		if next := min(max(from+ev.DY, 0), maxY); next != from {
			s.railWheelTo = next
			bs.ScrollTo(bs.X(), next, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})
		}
		return true
	}
	curY := bs.Y()
	next := min(max(curY+ev.DY, 0), maxY)
	if next != curY {
		bs.ScrollTo(bs.X(), next)
	}
	return true
}

// renderAnnotationEditor edits the note in place: Enter or clicking outside saves, Shift+Enter breaks the line, Esc cancels.
func (s *Session) renderAnnotationEditor(ann *model.Annotation) {
	pal := theme.Ocean()
	editSig := ui.NewSignal(s.editingAnnotText)
	in := ui.TextAreaBase(editSig).Lines(1, 8).Placeholder(theme.Tr("写下批注…", "Write a note…"))
	in.Key("edit-ann-"+ann.ID).Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.PlaceholderColor(pal.Placeholder)).Label(theme.Tr("批注内容", "Annotation"))
	s.editingHandle = in.Element
	appUi.AutoHideScrollbars(in.Element)
	appUi.InputEditMenu(in.Element)
	in.OnChange(func() {
		s.editingAnnotText = editSig.Peek()
	})
	composing := in.Composing()
	in.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
		if composing {
			return false
		}
		switch {
		case k.Key == ui.KeyEscape:
			s.editingAnnotID = ""
			appUi.Invalidate()
			return true
		case k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift):
			return true
		case isAnnotationSubmitKey(k):
			if s.editingAnnotID != ann.ID {
				return true
			}
			s.editingAnnotText = k.Text()
			s.commitAnnotationEdit(ann.ID)
			appUi.Invalidate()
			return true
		}
		return false
	}))
	if in.Focused() {
		s.frameTabChildFocused = true
	}
	if s.editingFocusPending {
		in.Focus()
		s.editingFocusPending = false
	}
}

// flushAnnotationEdit saves an open annotation draft before the editor drops its transient state.
func (s *Session) flushAnnotationEdit() {
	if s.editingAnnotID != "" {
		s.commitAnnotationEdit(s.editingAnnotID)
	}
}

// beginAnnotationEdit opens the card for editing, first saving any other card left open.
func (s *Session) beginAnnotationEdit(ann *model.Annotation) {
	if s.editingAnnotID == ann.ID {
		return
	}
	if s.toolbarPop == "comment" {
		s.toolbarPop = ""
	}
	s.flushAnnotationEdit()
	s.editingAnnotID = ann.ID
	s.editingAnnotText = ann.Note
	if s.editingAnnotText == "" {
		s.editingAnnotText = ann.RewritePrompt
	}
	s.editingFocusPending = true
}

// commitAnnotationEdit saves the draft into whichever field the card shows
// (the note, or the rewrite prompt of a prompt-only card); clearing it removes the annotation.
func (s *Session) commitAnnotationEdit(id string) {
	s.ensureAnnotationsLoaded()
	text := strings.TrimSpace(s.editingAnnotText)
	for _, ann := range s.annotations {
		if ann.ID != id {
			continue
		}
		promptOnly := ann.Note == "" && ann.RewritePrompt != ""
		if text == "" && len(ann.Reactions) == 0 && (promptOnly || ann.RewritePrompt == "") {
			s.editingAnnotID = ""
			s.deleteAnnotationByID(id)
			return
		}
		if promptOnly {
			s.editingAnnotID = ""
			if text != "" && text != ann.RewritePrompt {
				s.pushUndo()
				ann.RewritePrompt = text
				s.persistAnnotations()
			}
			return
		}
		s.updateAnnotationNote(id, text)
		return
	}
	s.editingAnnotID = ""
}

func (s *Session) estimateAnnotationRowMetrics(ann *model.Annotation, isEditing bool) (height, stepGap float32) {
	if isReactionOnlyAnnotation(ann) {
		return 24, 4
	}
	stepGap = 8
	switch {
	case isEditing:
		height = 64
	case !s.aiDisabled && ann.Answer != "":
		lines := max((len([]rune(ann.Answer))+15)/16, 1)
		height = 96 + float32(lines-1)*theme.LineBody
	case !s.aiDisabled && ann.RewriteResult != "":
		height = 154
	default:
		lines := max((len([]rune(ann.Note))+11)/12, 1)
		height = 64 + float32(lines-1)*theme.LineBody
		if !s.aiDisabled && ann.RewritePrompt != "" {
			height += 36
		}
	}
	if len(ann.Reactions) > 0 {
		height += 28
	}
	return height, stepGap
}

func (s *Session) renderAnnotationRail() {
	frame := &s.frameAnnotations
	if len(frame.right) == 0 {
		s.setAnnotExtraBottom(0)
		return
	}
	railTop := s.editorRect.Y
	railHeight := s.editorRect.H
	if railHeight <= 0 {
		railHeight = s.viewportHeight - railTop
	}

	type railEntry struct {
		ann     *model.Annotation
		targetY float32
		height  float32
		gap     float32
	}
	rows := make([]railEntry, 0, len(frame.right))
	for _, anchored := range frame.right {
		ann := anchored.ann
		idx := s.blockIndexByID(anchored.blockID)
		if idx < 0 {
			continue
		}
		targetY := s.canvasTopPad() - s.bodyScrollState().Y()
		if r, ok := s.blockRect(anchored.blockID); ok {
			targetY = r.Y - railTop
			if prev := s.prevVisibleBlock(idx); prev != nil {
				targetY += s.blockGap(prev, &s.doc.Blocks[idx])
			}
		}
		h, g := s.estimateAnnotationRowMetrics(ann, s.editingAnnotID == ann.ID)
		if mh := s.annotRowHeights[ann.ID]; mh > 0 {
			h = mh
		}
		rows = append(rows, railEntry{ann: ann, targetY: targetY, height: h, gap: g})
	}
	slices.SortStableFunc(rows, func(a, b railEntry) int {
		return cmp.Compare(a.targetY, b.targetY)
	})

	// Cards stacked past the document end need room below it, or the last ones can never scroll into view.
	stackBottom := float32(-math.MaxFloat32)
	for _, row := range rows {
		stackBottom = max(row.targetY, stackBottom+row.gap) + row.height
	}
	extra := float32(0)
	if last := s.visibleAnnotationAnchorIndex(-1); last >= 0 {
		if r, ok := s.blockRect(s.doc.Blocks[last].ID); ok {
			tail := s.scale(editorBottomPad)
			if !s.readOnly {
				tail += s.scale(120)
			}
			extra = max(stackBottom+theme.Space24-(r.Y+r.H-railTop)-tail, 0)
		}
	}
	s.setAnnotExtraBottom(extra)

	annotSig := s.annotRailSignal()
	bodyScroll := s.bodyScrollState()
	appUi.PersistentOverlayContent("annotation-rail", func() {
		ui.Dynamic(func() {
			_ = annotSig.Get()
			_ = bodyScroll.Y()
			cUI := ui.Current()
			curRailTop := s.editorRect.Y
			curRailHeight := s.editorRect.H
			if curRailHeight <= 0 {
				curRailHeight = s.viewportHeight - curRailTop
			}
			curRows := make([]railEntry, 0, len(frame.right))
			for _, anchored := range frame.right {
				ann := anchored.ann
				idx := s.blockIndexByID(anchored.blockID)
				if idx < 0 {
					continue
				}
				targetY := s.canvasTopPad() - bodyScroll.Y()
				if r, ok := s.blockRect(anchored.blockID); ok {
					targetY = r.Y - curRailTop
					if prev := s.prevVisibleBlock(idx); prev != nil {
						targetY += s.blockGap(prev, &s.doc.Blocks[idx])
					}
				}
				h, g := s.estimateAnnotationRowMetrics(ann, s.editingAnnotID == ann.ID)
				if mh := s.annotRowHeights[ann.ID]; mh > 0 {
					h = mh
				}
				curRows = append(curRows, railEntry{ann: ann, targetY: targetY, height: h, gap: g})
			}
			slices.SortStableFunc(curRows, func(a, b railEntry) int {
				return cmp.Compare(a.targetY, b.targetY)
			})
			rail := ui.Box().Key("annotation-rail").Style(style.Position(style.Absolute), style.Left(frame.railLeft), style.Top(curRailTop), style.Width(frame.railWidth), style.Height(curRailHeight), style.Overflow(style.Clip)).PassThrough(true)
			rail.Children(func() {
				bottom := float32(-math.MaxFloat32)
				for _, row := range curRows {
					ann := row.ann
					top := max(row.targetY, bottom+row.gap)
					bottom = top + row.height
					if bottom <= 0 || top >= curRailHeight {
						if ann.ID == s.editingAnnotID {
							s.editingFocusPending = true
						}
						continue
					}

					slot := ui.Column().Key("annotation-wrap-"+ann.ID).Style(style.Position(style.Absolute), style.Top(top), style.Left(0), style.Width(frame.railWidth), style.Align(style.Start), style.Gap(theme.Space4)).
						OnScroll(s.forwardRailScroll)
					annID := ann.ID
					slot.DrawOver(func(_ *ui.Painter, r ui.Rect) {
						if r.H > 0 {
							if s.annotRowHeights == nil {
								s.annotRowHeights = make(map[string]float32)
							}
							if prev, ok := s.annotRowHeights[annID]; !ok || math.Abs(float64(prev-r.H)) > 1 {
								s.annotRowHeights[annID] = r.H
								s.bumpAnnotRail(cUI)
							}
						}
					})
					slot.Children(func() {
						if !isReactionOnlyAnnotation(ann) {
							s.renderAnnotationItem(ann, frame.railWidth)
						}
						if len(ann.Reactions) > 0 {
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(theme.Space6)).Children(func() {
								for rIdx, em := range ann.Reactions {
									s.renderReactionPill(fmt.Sprintf("reaction-pill-%s-%d", ann.ID, rIdx), ann, em)
								}
							})
						}
					})
				}
			})
			if rail.FocusWithin() && !s.frameTabChildFocused {
				rail.OnShortcut(0, ui.KeyTab, func() {})
				rail.OnShortcut(ui.Shift, ui.KeyTab, func() {})
			}
		})
	})
}

func (s *Session) setAnnotExtraBottom(v float32) {
	if math.Abs(float64(v-s.annotExtraBottom)) > 1 {
		s.annotExtraBottom = v
		s.requestRedraw()
	}
}

func (s *Session) visibleAnnotationAnchorIndex(anchor int) int {
	if s.doc == nil || len(s.doc.Blocks) == 0 {
		return -1
	}
	if anchor < 0 {
		for k := len(s.doc.Blocks) - 1; k >= 0; k-- {
			if !s.isBlockHiddenByFold(k) {
				return k
			}
		}
		return 0
	}
	if s.isBlockHiddenByFold(anchor) {
		for k := anchor - 1; k >= 0; k-- {
			if !s.isBlockHiddenByFold(k) {
				return k
			}
		}
	}
	return anchor
}

func (s *Session) renderBlockAnnotationsFoot(b *model.Block) {
	anchored := s.frameAnnotations.below[b.ID]
	if len(anchored) == 0 {
		return
	}
	botPad := theme.Space2
	if b.Kind == model.BlockTable {
		botPad = theme.Space10
	}

	strip := ui.Column().Key(fmt.Sprintf("annotate-foot-%d", b.ID)).Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space6, 0, botPad, 0), style.Gap(theme.Space6), style.Align(style.Start))
	strip.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if slices.ContainsFunc(anchored, func(ann *model.Annotation) bool { return len(ann.Reactions) > 0 }) {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(theme.Space6)).Children(func() {
				for _, ann := range anchored {
					if len(ann.Reactions) > 0 {
						s.renderReactionPill(fmt.Sprintf("annotation-marker-%s", ann.ID), ann, ann.Reactions[0])
					}
				}
			})
		}
		for _, ann := range anchored {
			if !isReactionOnlyAnnotation(ann) {
				s.renderAnnotationItem(ann, 0)
			}
		}
	})
}

func (s *Session) renderAnnotationReactionPicker() {
	if s.reactionPickerAnnotID == "" {
		return
	}
	targetAnn := s.frameAnnotations.pickerAnn
	anchor := s.frameAnnotations.pickerAnchor
	if targetAnn == nil || targetAnn.ID != s.reactionPickerAnnotID || !anchor.Valid() {
		s.reactionPickerAnnotID = ""
		return
	}

	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	vp, winW, winH := s.overlayViewport()
	anchorRect := anchor.Bounds()
	padY := appUi.MenuPx(theme.Space4)
	padX := appUi.MenuPx(theme.Space6)
	gap := appUi.MenuPx(theme.Space4)
	margin := appUi.MenuPx(theme.Space8)
	btnSize := appUi.MenuPx(theme.HeightCompact)
	w, h, rows := reactionPickerMetrics(vp.W, padY, padX, gap, margin, btnSize, glassShell)
	spec := appUi.PlaceBelow(anchorRect).WithViewport(vp).
		WithAlignX(appUi.AlignX{Kind: appUi.AlignPinLeft}).WithGap(gap).WithMargin(margin)
	pl := appUi.ResolvePlacement(spec, w, h, winW, winH)
	btnRadius := appUi.MenuPx(theme.RadiusMD)
	hoverBG := pal.Hover
	if glassShell {
		btnRadius = appUi.MenuPx(theme.RadiusListG)
		hoverBG = pal.Glass(false).MenuHoverBG
	}
	emojiSize := appUi.MenuPx(theme.FontTitle)
	fpID := "foot-reaction-picker-" + targetAnn.ID
	fpGeom := appUi.OverlayGeom{X: pl.X, Y: pl.Y, Width: w, Placement: pl}
	closeFootPicker := func() {
		s.reactionPickerAnnotID = ""
		appUi.Invalidate()
	}
	appUi.PersistentOverlay(fpID, fpGeom, closeFootPicker, func(slot *appUi.OverlaySlot) {
		picker := appUi.ApplyPlacementMotion(
			appUi.MenuSurface(ui.Row().Key(fpID).Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
				g := slot.Geom()
				if rows > 1 {
					return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width))
				}
				return style.Of(style.Left(g.X), style.Top(g.Y))
			}))),
			slot.GeomPeek().Placement,
		).Style(style.Padding(padY, padX), style.Gap(gap), style.Align(style.Center))
		if rows > 1 {
			picker.Style(style.Wrap(true))
		}
		s.recordOverlayPanel("foot-reaction-picker", picker)
		picker.OnPressOutside(slot.Close)
		picker.OverlayShortcut(0, ui.KeyEscape, slot.Close)
		picker.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *appUi.OverlaySlot) {
		rowAttrs := []style.Attr{style.Gap(gap), style.Align(style.Center)}
		if rows > 1 {
			rowAttrs = append(rowAttrs, style.Width(style.Fill), style.Wrap(true))
		}
		ui.Row().Style(rowAttrs...).Children(func() {
			for eIdx, emoji := range reactionEmojis {
				emoji := emoji
				btnID := fmt.Sprintf("foot-pick-emoji-%s-%d", targetAnn.ID, eIdx)
				selected := slices.Contains(targetAnn.Reactions, emoji)
				btn := ui.ButtonBase().Key(btnID).Style(
					style.Width(btnSize), style.Height(btnSize), style.NoShrink(true),
					style.Align(style.Center), style.Justify(style.Center), style.Radius(btnRadius), style.Cursor(style.CursorPointer),
				).Label(emoji)
				btnBG, btnBD := style.Transparent, style.Transparent
				if selected {
					btnBG, btnBD = pal.Selected, pal.SelectedBorder
				}
				if glassShell {
					if selected {
						appUi.GlassListSelectedSurface(btn)
					} else {
						btn.Style(style.Background(btnBG), style.BorderWidth(0.5), style.BorderColor(style.Transparent), style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)))
					}
				} else {
					appUi.AnimateSurfaceColors(btn, btnBG, btnBD, selected)
					if !selected {
						btn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)))
					}
				}
				appUi.TactileButton(btn, false, false, false)
				btn.Children(func() {
					ui.Text(emoji).Style(style.FontSize(emojiSize))
				})
				btn.OnClick(func() {
					s.reactionPickerAnnotID = ""
					s.toggleReactionByID(targetAnn.ID, emoji)
					appUi.Invalidate()
				})
			}
		})
	})
}

type colorFGSelectionMatch struct{ session *Session }
type colorBGSelectionMatch struct{ session *Session }
type calloutKindSelectionMatch struct{ session *Session }
type annotTurnSelectionMatch struct {
	session *Session
	id      string
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
