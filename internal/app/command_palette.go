package app

import (
	"fmt"
	"sort"
	"strings"

	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	commandPaletteWidth     float32 = 560
	commandPaletteMaxHeight float32 = 520
	commandPaletteHeaderH   float32 = 52
	commandPaletteFooterH   float32 = 36
	commandPaletteEmptyH    float32 = 160
	commandPaletteMinBodyH  float32 = 120
)

type commandPaletteSelectionMatch struct{}

// PaletteItem represents a single executable entry inside CommandPalette.
type PaletteItem struct {
	ID       string
	Title    string
	Subtitle string
	Shortcut string
	Icon     *plugins.DuoIconSpec
}

// CommandPalette manages state and rendering for the centered command palette modal.
type CommandPalette struct {
	open           bool
	query          string
	lastQuery      string
	selected       int
	revealSelected bool
	focusPending   bool
	inputHandle    *ui.TextInputElement
	scroll         *ui.ScrollState

	cacheValid    bool
	cacheQuery    string
	cacheCount    int
	cacheHash     uint64
	cacheFiltered []PaletteItem
}

func hashPaletteItems64(items []PaletteItem) uint64 {
	const (
		offset uint64 = 14695981039346656037
		prime  uint64 = 1099511628211
	)
	h := offset
	feed := func(s string) {
		for i := range len(s) {
			h ^= uint64(s[i])
			h *= prime
		}
		h ^= 0xff
		h *= prime
	}
	for i := range items {
		feed(items[i].ID)
		feed(items[i].Title)
		feed(items[i].Subtitle)
		feed(items[i].Shortcut)
	}
	return h
}

func (p *CommandPalette) scrollState() *ui.ScrollState {
	if p.scroll == nil {
		p.scroll = ui.NewScrollState()
	}
	return p.scroll
}

// Open opens the command palette and resets filter and selection state.
func (p *CommandPalette) Open() {
	p.open = true
	p.query = ""
	p.lastQuery = ""
	p.selected = 0
	p.scroll = ui.NewScrollState()
	p.revealSelected = false
	p.focusPending = true
	p.cacheValid = false
}

// Close closes the command palette and clears the active filter.
func (p *CommandPalette) Close() {
	p.open = false
	p.query = ""
	p.lastQuery = ""
	p.selected = 0
	p.scroll = ui.NewScrollState()
	p.revealSelected = false
	p.focusPending = false
	p.cacheValid = false
	p.cacheFiltered = nil
}

func (p *CommandPalette) filteredItems(items []PaletteItem) []PaletteItem {
	ih := hashPaletteItems64(items)
	if p.cacheValid && p.cacheQuery == p.query && p.cacheCount == len(items) && p.cacheHash == ih {
		return p.cacheFiltered
	}
	filtered := filterPaletteItems(items, p.query)
	p.cacheValid = true
	p.cacheQuery = p.query
	p.cacheCount = len(items)
	p.cacheHash = ih
	p.cacheFiltered = filtered
	return filtered
}

// IsOpen reports whether the command palette is currently visible.
func (p *CommandPalette) IsOpen() bool {
	return p.open
}

// Render draws the command palette modal when open and invokes onRun when an item is chosen.
func (p *CommandPalette) Render(items []PaletteItem, onRun func(PaletteItem)) {
	c := ui.Current()
	if !p.open {
		return
	}

	pal := theme.Ocean()
	filtered := p.filteredItems(items)
	if len(filtered) == 0 {
		p.selected = 0
	} else if p.selected < 0 {
		p.selected = 0
	} else if p.selected >= len(filtered) {
		p.selected = len(filtered) - 1
	}

	_, vpH := blockui.WindowSize(c)
	maxCardH := commandPaletteMaxHeight
	if vpH > 0 {
		availH := max(vpH-2*theme.ModalMarginCentered, 1)
		maxCardH = min(commandPaletteMaxHeight, availH)
	}
	maxBodyH := max(maxCardH-commandPaletteHeaderH-commandPaletteFooterH-2, 0)

	runSelected := func() {
		if p.query != p.lastQuery {
			p.lastQuery = p.query
			p.selected = 0
			p.scrollState().ScrollTo(0, 0)
			filtered = p.filteredItems(items)
		}
		if len(filtered) == 0 || p.selected < 0 || p.selected >= len(filtered) {
			return
		}
		chosen := filtered[p.selected]
		p.Close()
		if onRun != nil {
			onRun(chosen)
		}
		blockui.Invalidate()
	}

	stepSelection := func(delta int) {
		if len(filtered) == 0 {
			return
		}
		p.selected = (p.selected + delta + len(filtered)) % len(filtered)
		p.revealSelected = true
		blockui.Invalidate()
	}

	blockui.Dialog("command-palette", theme.Tr("命令面板", "Command Palette"), &p.open, blockui.ModalLayout{
		Width:     commandPaletteWidth,
		MaxHeight: maxCardH,
		Centered:  true,
		OnClose: func() {
			p.Close()
			blockui.Invalidate()
		},
	}, func() {
		blockui.OnShortcut(blockui.DefaultCommandPaletteShortcut, func() {
			if !c.ShortcutRepeated() {
				p.Close()
				blockui.Invalidate()
			}
		})
		if !theme.IsMacOS() {
			ui.Shortcut(0, ui.KeyF1, func() {
				if !c.ShortcutRepeated() {
					p.Close()
					blockui.Invalidate()
				}
			})
			ui.Shortcut(ui.Ctrl, ui.KeyF4, func() {
				if !c.ShortcutRepeated() {
					p.Close()
					blockui.Invalidate()
				}
			})
		}

		querySig := ui.NewSignal(p.query)
		var in *ui.TextInputElement
		ui.Row().Key("command-palette-header").Style(style.Width(style.Fill), style.Height(commandPaletteHeaderH), style.NoShrink(true), style.Padding(0, theme.Space16, 0, theme.Space16), style.Gap(theme.Space10), style.Align(style.Center)).
			Children(func() {
				icons.Draw(icons.FindSearch, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
				in = ui.TextInputBase(querySig)
				p.inputHandle = in
				in.Placeholder(theme.Tr("输入命令名称…", "Type a command…")).Key("command-palette-input").
					Style(style.Grow(1), style.MinWidth(0), style.Height(30), style.Padding(0), style.PlaceholderColor(pal.Placeholder), style.FontSize(theme.FontEditor), style.FixedLineHeight(theme.LineTitle), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.CaretWidth(2)).Label(theme.Tr("命令面板", "Command Palette")).
					AutoFocus()
				if p.focusPending {
					in.Focus()
					p.focusPending = false
				}
				blockui.InputEditMenu(in.Element)
				blockui.Probe(in.Element, "command-palette-input")
			})

		if in != nil && in.Valid() {
			in.OnTextKey(func(k ui.TextKey) bool {
				if in.Composing() {
					return false
				}
				switch k.Key {
				case ui.KeyDown:
					stepSelection(1)
					return true
				case ui.KeyUp:
					stepSelection(-1)
					return true
				case ui.KeyEnter:
					runSelected()
					return true
				case ui.KeyEscape:
					p.Close()
					blockui.Invalidate()
					return true
				case ui.KeyW:
					if k.Mods == ui.Cmd {
						p.Close()
						blockui.Invalidate()
						return true
					}
				}
				return false
			})
			in.OnChange(func() {
				p.query = querySig.Peek()
				if p.query != p.lastQuery {
					p.lastQuery = p.query
					p.selected = 0
					p.scrollState().ScrollTo(0, 0)
					p.revealSelected = true
				}
				blockui.Invalidate()
			})
			in.OnSubmit(func() {
				if !in.Composing() {
					runSelected()
				}
			})
		}

		if len(filtered) == 0 {
			emptyMsg := theme.Tr("没有匹配的命令", "No matching commands")
			if len(items) == 0 {
				emptyMsg = theme.Tr("暂无可用命令", "No commands available")
			}
			empty := ui.Box().Key("command-palette-empty").Style(style.Width(style.Fill), style.Height(commandPaletteEmptyH), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, theme.Space24, 0, theme.Space24))
			blockui.Probe(empty, "command-palette-empty")
			empty.Children(func() {
				ui.Text(emptyMsg).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			})
		} else {
			glassShell := theme.GlassShellEnabled()
			listGap := theme.Space2
			if glassShell {
				listGap = theme.Space4
			}
			scroll := blockui.Scroll(p.scrollState()).Key("command-palette-list").
				Style(style.Width(style.Fill), style.MaxHeight(maxBodyH),
					style.Padding(theme.Space8, theme.ScrollGutter, theme.Space8, theme.Space8), style.Gap(listGap))
			scroll.Children(func() {
				for idx, it := range filtered {
					item := it
					selected := idx == p.selected
					rowID := fmt.Sprintf("command-palette-item-%d", idx)
					rowRad := theme.RadiusMD
					if glassShell {
						rowRad = theme.RadiusListG
					}
					row := ui.ButtonBase().Key(rowID).Style(style.Width(style.Fill), style.Padding(theme.Space8, theme.Space12, theme.Space8, theme.Space12), style.Radius(rowRad), style.Cursor(style.CursorPointer)).TabStop(false).Label(item.Title)
					slidePill := glassShell && selected && blockui.SlidesSelection()
					// A sliding capsule, drawn as the row's first child, is the selection surface.
					blockui.ListRowSurface(row, !slidePill && selected, false)
					blockui.TactileCard(row, false, false, selected, false)
					if selected && p.revealSelected {
						blockui.RevealActiveItem(row)
						p.revealSelected = false
					}
					row.Children(func() {
						if slidePill {
							blockui.SlidingSelectionPill(commandPaletteSelectionMatch{})
						}
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space10)).Children(func() {
							if item.Icon != nil && len(item.Icon.StrokePaths) > 0 {
								ic := pal.DuoIconColors(pal.TextSecondary)
								if selected {
									ic = pal.DuoIconColors(pal.Text)
								}
								pluginui.DrawDuoSpecAnimated(*item.Icon, theme.IconRow, ic, selected)
							}
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space2)).Children(func() {
								var titleMarks, subMarks [][2]int
								if strings.TrimSpace(p.query) != "" {
									titleMarks = fuzzy.HighlightRanges(item.Title, p.query)
									if item.Subtitle != "" && len(titleMarks) == 0 {
										subMarks = fuzzy.HighlightRanges(item.Subtitle, p.query)
									}
								}
								blockui.HighlightedText(item.Title, titleMarks, theme.FontBody, theme.WeightControl, pal.Text, pal.SearchHighlight).
									Style(style.LineHeight(theme.LineBody / theme.FontBody))
								if item.Subtitle != "" {
									blockui.HighlightedText(item.Subtitle, subMarks, theme.FontSmall, 0, pal.TextSecondary, pal.SearchHighlight).
										Style(style.LineHeight(theme.LineSmall / theme.FontSmall))
								}
							})
							if item.Shortcut != "" {
								blockui.ShortcutKeycap(item.Shortcut)
							}
						})
					})
					blockui.Probe(row, rowID)
					row.OnClick(func() {
						p.Close()
						if onRun != nil {
							onRun(item)
						}
						blockui.Invalidate()
					})
				}
			})
		}

		renderPaletteFooter(pal)
	})
}

func renderPaletteFooter(pal theme.Palette) {
	glassShell := theme.GlassShellEnabled()
	if glassShell {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(pal.Glass(false).ModalBorder))
	}
	footer := ui.Row().Key("command-palette-footer").Style(style.Width(style.Fill), style.Height(commandPaletteFooterH), style.NoShrink(true), style.Padding(0, theme.Space16, 0, theme.Space16), style.Gap(theme.Space12), style.Align(style.Center))
	if !glassShell {
		footer.Style(style.Radius(0, 0, theme.RadiusXLInner, theme.RadiusXLInner),
			style.Background(pal.Sidebar))
	}
	footer.Children(func() {
		renderPaletteHint(pal, []string{"↑", "↓"}, theme.Tr("选择", "Select"))
		enterKey := "↵"
		if !theme.IsMacOS() {
			enterKey = "Enter"
		}
		renderPaletteHint(pal, []string{enterKey}, theme.Tr("运行", "Run"))
		renderPaletteHint(pal, []string{"esc"}, theme.Tr("关闭", "Close"))
	})
}

func renderPaletteHint(pal theme.Palette, keys []string, label string) {
	ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space6)).Children(func() {
		for _, k := range keys {
			blockui.Keycap(k)
		}
		// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(theme.FontMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true))
	})
}

type scoredPaletteItem struct {
	item  PaletteItem
	score int
	index int
}

func filterPaletteItems(items []PaletteItem, rawQuery string) []PaletteItem {
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		return items
	}
	scored := make([]scoredPaletteItem, 0, len(items))
	for i, it := range items {
		if sc, ok := fuzzy.ScoreFields(q, it.Title, it.Subtitle); ok {
			scored = append(scored, scoredPaletteItem{item: it, score: sc, index: i})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].index < scored[j].index
	})
	out := make([]PaletteItem, len(scored))
	for i, s := range scored {
		out[i] = s.item
	}
	return out
}
