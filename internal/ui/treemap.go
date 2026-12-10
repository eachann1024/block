package ui

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"block/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TreemapEntry represents a single file or grouped breakdown item inside a TreemapItem.
type TreemapEntry struct {
	Name  string
	Path  string
	Bytes uint64
	Count int
}

// TreemapItem describes one storage or breakdown category rendered inside RenderStorageTreemap.
type TreemapItem struct {
	ID        string
	ColorKey  string
	Label     string
	Detail    string
	Bytes     uint64
	FileCount int
	Color     style.Color
	Entries   []TreemapEntry
}

// TreemapSummaryMetric is one secondary metric shown in the integrated storage header.
type TreemapSummaryMetric struct {
	Label string
	Value string
}

// TreemapSummary renders an integrated top summary bar (total storage + live metrics)
// inside the same card as the Bento storage map.
type TreemapSummary struct {
	TotalLabel string
	TotalValue string
	SubText    string
	Metrics    []TreemapSummaryMetric
}

// TreemapState tracks the active/hovered storage category for a treemap widget.
type TreemapState struct {
	mu         sync.Mutex
	selectedID string
}

// SelectedID returns the currently selected category ID.
func (s *TreemapState) SelectedID() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selectedID
}

// SetSelectedID updates the selected category ID and reports whether it changed.
func (s *TreemapState) SetSelectedID(id string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	changed := s.selectedID != id
	if changed {
		s.selectedID = id
	}
	s.mu.Unlock()
	return changed
}

// TreemapOptions customizes probe identifiers, optional integrated header, and selection callbacks.
type TreemapOptions struct {
	CanvasKey       string
	CanvasProbeID   string
	DetailKey       string
	TileProbePrefix string
	Height          float32
	Summary         *TreemapSummary
	OnSelect        func(id string)
}

func resolveTileColorKey(it TreemapItem) string {
	if strings.TrimSpace(it.ColorKey) != "" {
		return it.ColorKey
	}
	return it.ID
}

// RenderStorageTreemap draws the D1-PastelMist single-card Bento storage distribution:
// optional integrated summary header + 2D proportional low-saturation pastel Bento blocks
// (each category has its own soft pastel surface, border, and harmonized text, zero left bars,
// zero bottom pill tags) + synchronized同色系 inline granular breakdown list.
func RenderStorageTreemap(

	state *TreemapState,
	items []TreemapItem,
	totalBytes uint64,
	opts TreemapOptions,
) {
	if state == nil || len(items) == 0 {
		return
	}
	pal := theme.Ocean()
	canvasKey := opts.CanvasKey
	if canvasKey == "" {
		canvasKey = "treemap-canvas"
	}
	detailKey := opts.DetailKey
	if detailKey == "" {
		detailKey = canvasKey + "-detail"
	}
	tilePrefix := opts.TileProbePrefix
	if tilePrefix == "" {
		tilePrefix = canvasKey + "-tile-"
	}

	// Sort descending by physical bytes so the heaviest category always occupies the hero block.
	ranked := make([]TreemapItem, len(items))
	copy(ranked, items)
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].Bytes != ranked[j].Bytes {
			return ranked[i].Bytes > ranked[j].Bytes
		}
		return ranked[i].FileCount > ranked[j].FileCount
	})

	selectedID := state.SelectedID()
	var active *TreemapItem
	for i := range ranked {
		if ranked[i].ID == selectedID {
			active = &ranked[i]
			break
		}
	}
	if active == nil {
		active = &ranked[0]
		selectedID = active.ID
	}

	activeTC := pal.PerfTileColors(resolveTileColorKey(*active))

	selectID := func(id string) {
		if state.SetSelectedID(id) && opts.OnSelect != nil {
			opts.OnSelect(id)
		}
	}

	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space16)).Children(func() {
		if opts.Summary != nil {
			renderTreemapSummaryHeader(opts.Summary)
		}

		// 2D borderless Bento pastel storage blocks.
		bentoH := opts.Height
		if bentoH <= 0 {
			bentoH = 264
		}
		// Never let the flexible middle tier shrink below its content (title + bytes + meta).
		if minH := bentoMinHeight(len(ranked)); bentoH < minH {
			bentoH = minH
		}
		// TODO(mygo 1.0): .Height(bentoH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		bento := ui.Row().Key(canvasKey).Style(style.Width(style.Fill), style.MinWidth(0), style.Height(bentoH), style.Gap(theme.Space8), style.Align(style.Stretch))
		if opts.CanvasProbeID != "" {
			Probe(bento, opts.CanvasProbeID)
		}
		bento.Children(func() {
			if len(ranked) == 1 {
				renderBentoTile(ranked[0], totalBytes, selectedID, tilePrefix, bentoTierHero, selectID)
				return
			}

			// Left column (1.25fr): #1 largest category hero tile.
			ui.Column().Style(style.Grow(125), style.Basis(0), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
				renderBentoTile(ranked[0], totalBytes, selectedID, tilePrefix, bentoTierHero, selectID)
			})

			// Right column (1fr): stacked tiers (#2 top 94px, #3-#4 flex middle, #5-#7 bottom 60px).
			rest := ranked[1:]
			ui.Column().Style(style.Grow(100), style.Basis(0), style.MinWidth(0), style.Height(style.Fill), style.Gap(theme.Space8)).Children(func() {
				if len(rest) == 1 {
					renderBentoTile(rest[0], totalBytes, selectedID, tilePrefix, bentoTierSecondary, selectID)
					return
				}

				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(bentoSecondaryH), style.NoShrink(true)).Children(func() {
					renderBentoTile(rest[0], totalBytes, selectedID, tilePrefix, bentoTierSecondary, selectID)
				})

				midEnd := min(len(rest), 3)
				mid := rest[1:midEnd]
				bot := rest[midEnd:]

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(mid) > 0 {
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(1), style.MinHeight(bentoMediumMinH), style.Gap(theme.Space8), style.Align(style.Stretch)).Children(func() {
						for _, it := range mid {
							item := it
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
								renderBentoTile(item, totalBytes, selectedID, tilePrefix, bentoTierMedium, selectID)
							})
						}
					})
				}

				// Compact tiles wrap into rows of at most 3 equal-width tiles so they never get squeezed.
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for start := 0; start < len(bot); start += bentoCompactPerRow {
					row := bot[start:min(start+bentoCompactPerRow, len(bot))]
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Height(bentoCompactH), style.NoShrink(true), style.Gap(theme.Space8), style.Align(style.Stretch)).Children(func() {
						for _, it := range row {
							item := it
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
								renderBentoTile(item, totalBytes, selectedID, tilePrefix, bentoTierCompact, selectID)
							})
						}
						// Pad short rows so tile widths stay identical across rows.
						for i := len(row); i < bentoCompactPerRow; i++ {
							ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
						}
					})
				}
			})
		})

		// Borderless synchronized breakdown section separated by whitespace alone.
		ui.Column().Key(detailKey).Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space8)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space12), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Row().Style(style.Gap(theme.Space8), style.Align(style.Center), style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Box().Style(style.Width(theme.Space8), style.Height(theme.Space8), style.NoShrink(true), style.Radius(theme.RadiusPill), style.Background(activeTC.Dot), ui.Animate(&ui.Transition{Animation: FadeColor}))
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(active.Label).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
						theme.WeightControl)), style.TextColor(pal.Text), style.NoShrink(true), style.SingleLine(true))
					meta := active.Detail
					if meta != "" {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(meta).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					}
				})
				ui.Row().Style(style.Gap(theme.Space10), style.NoShrink(true), style.Align(style.Center)).Children(func() {
					if active.FileCount > 0 {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf(theme.Tr("%d 项", "%d files"), active.FileCount).
							Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.NoShrink(true), style.SingleLine(true))
					}
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatBytesIEC(active.Bytes)).
						Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
							theme.WeightControl)), style.TextColor(pal.Text), style.NoShrink(true), style.SingleLine(true))
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatPercent(active.Bytes, totalBytes)).
						Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.NoShrink(true), style.SingleLine(true))
				})
			})

			// Reserve the tallest category's list height so hovering tiles never resizes the dialog.
			var listH float32
			for _, it := range ranked {
				listH = max(listH, treemapDetailListHeight(it))
			}

			if len(active.Entries) == 0 {
				// TODO(mygo 1.0): .Height(listH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Key(detailKey+"-entries").Style(style.Width(style.Fill), style.MinWidth(0), style.Height(listH), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(theme.Tr("暂无文件占用", "No files in this category")).
						Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
				})
				return
			}

			var maxEntryBytes uint64
			for _, ent := range active.Entries {
				if ent.Bytes > maxEntryBytes {
					maxEntryBytes = ent.Bytes
				}
			}

			var shownBytes uint64
			var shownCount int
			// TODO(mygo 1.0): .Height(listH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key(detailKey+"-entries").Style(style.Width(style.Fill), style.MinWidth(0), style.Height(listH), style.NoShrink(true), style.Gap(theme.Space2)).Children(func() {
				for i, ent := range active.Entries {
					e := ent
					shownBytes += e.Bytes
					cCount := e.Count
					if cCount <= 0 {
						cCount = 1
					}
					shownCount += cCount
					displayName := strings.TrimSpace(e.Name)
					if displayName == "" {
						displayName = e.Path
					}
					tip := strings.TrimSpace(e.Path)
					if tip == "" {
						tip = displayName
					}
					ratio := float32(0)
					if maxEntryBytes > 0 && e.Bytes > 0 {
						ratio = float32(e.Bytes) / float32(maxEntryBytes)
						if ratio < 0.06 {
							ratio = 0.06
						}
						if ratio > 1 {
							ratio = 1
						}
					}

					row := ui.Row().Key(fmt.Sprintf("%s-ent-%d", detailKey, i)).Style(style.Width(style.Fill), style.MinWidth(0), style.Height(theme.HeightCompact), style.Gap(theme.Space12), style.Radius(theme.RadiusSM), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Hover(style.Background(pal.Hover)))
					row.Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						nameEl := ui.Text(displayName).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
						WrappedTooltip(nameEl, tip)
						ui.Row().Style(style.Gap(theme.Space10), style.NoShrink(true), style.Align(style.Center)).Children(func() {
							if e.Count > 1 {
								// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Textf(theme.Tr("%d 项", "%d files"), e.Count).
									Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.NoShrink(true), style.SingleLine(true))
							}
							const barTrackW float32 = 56
							// TODO(mygo 1.0): .Background(pal.Hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(barTrackW), style.Height(theme.Space4), style.Radius(theme.RadiusPill), style.Background(pal.Hover), style.NoShrink(true)).Children(func() {
								if ratio > 0 {
									fillW := max(float32(3), barTrackW*ratio)
									// TODO(mygo 1.0): .Size(fillW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(activeTC.Dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(fillW), style.Height(theme.Space4), style.Radius(theme.RadiusPill), style.Background(activeTC.Dot))
								}
							})
							ui.Row().Style(style.Width(68), style.Justify(style.End), style.NoShrink(true)).Children(func() {
								// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(FormatBytesIEC(e.Bytes)).
									Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.Text), style.NoShrink(true), style.SingleLine(true))
							})
							ui.Row().Style(style.Width(42), style.Justify(style.End), style.NoShrink(true)).Children(func() {
								// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(FormatPercent(e.Bytes, active.Bytes)).
									Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.NoShrink(true), style.SingleLine(true))
							})
						})
					})
				}

				remFiles := active.FileCount - shownCount
				var remBytes uint64
				if active.Bytes > shownBytes {
					remBytes = active.Bytes - shownBytes
				}
				if remFiles > 0 || remBytes > 0 {
					remLabel := theme.Tr("其余文件", "Other files")
					if remFiles > 0 {
						remLabel = fmt.Sprintf(theme.Tr("其余 %d 个文件", "%d other files"), remFiles)
					}
					ui.Row().Key(detailKey+"-ent-rest").Style(style.Width(style.Fill), style.MinWidth(0), style.Height(theme.HeightChrome), style.Gap(theme.Space12), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(remLabel).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
						ui.Row().Style(style.Gap(theme.Space10), style.NoShrink(true), style.Align(style.Center)).Children(func() {
							ui.Row().Style(style.Width(68), style.Justify(style.End), style.NoShrink(true)).Children(func() {
								// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(FormatBytesIEC(remBytes)).
									Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.NoShrink(true), style.SingleLine(true))
							})
							ui.Row().Style(style.Width(42), style.Justify(style.End), style.NoShrink(true)).Children(func() {
								// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(FormatPercent(remBytes, active.Bytes)).
									Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.NoShrink(true), style.SingleLine(true))
							})
						})
					})
				}
			})
		})
	})
}

func renderTreemapSummaryHeader(sum *TreemapSummary) {
	pal := theme.Ocean()
	ui.Row().Key("treemap-summary-header").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space16), style.Align(style.End), style.Justify(style.SpaceBetween), style.Wrap(true)).Children(func() {
		ui.Column().Style(style.Gap(theme.Space2), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if strings.TrimSpace(sum.TotalLabel) != "" {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sum.TotalLabel).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			}
			ui.Row().Style(style.Gap(theme.Space10), style.Align(style.Baseline)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sum.TotalValue).Style(style.Font("monospace"), style.FontSize(theme.FontPage), style.FixedLineHeight(theme.LinePage), style.FontWeight(style.Weight(
					theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if strings.TrimSpace(sum.SubText) != "" {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sum.SubText).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				}
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(sum.Metrics) > 0 {
			ui.Row().Style(style.Gap(theme.Space20), style.Align(style.Center), style.Wrap(true)).Children(func() {
				for _, m := range sum.Metrics {
					ui.Column().Style(style.Gap(theme.Space2), style.Align(style.End)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(m.Label).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
						// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(m.Value).Style(style.Font("monospace"), style.FontSize(theme.FontTitle), style.FixedLineHeight(theme.LineTitle), style.FontWeight(style.Weight(
							theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true))
					})
				}
			})
		}
	})
}

// treemapDetailListHeight is the exact height of one category's breakdown list (rows + "other files" row).
func treemapDetailListHeight(it TreemapItem) float32 {
	if len(it.Entries) == 0 {
		return theme.LineSmall
	}
	n := len(it.Entries)
	h := float32(n)*theme.HeightCompact + float32(n-1)*theme.Space2
	var shownBytes uint64
	shownCount := 0
	for _, e := range it.Entries {
		shownBytes += e.Bytes
		shownCount += max(e.Count, 1)
	}
	if it.FileCount > shownCount || it.Bytes > shownBytes {
		h += theme.Space2 + theme.HeightChrome
	}
	return h
}

type bentoTier int

const (
	bentoSecondaryH    float32 = 94
	bentoCompactH      float32 = 60
	bentoCompactPerRow         = 3
)

// bentoMediumMinH is the smallest height a medium tile needs: padding + title + bytes + meta.
const bentoMediumMinH = 2*theme.Space10 + theme.LineBody + theme.LineBody + theme.Space2 + theme.LineSmall

// bentoMinHeight returns the minimum Bento height so no tier overflows its tile.
func bentoMinHeight(n int) float32 {
	if n <= 2 {
		return 0
	}
	h := bentoSecondaryH + theme.Space8 + bentoMediumMinH
	if n > 4 {
		rows := (n - 4 + bentoCompactPerRow - 1) / bentoCompactPerRow
		h += float32(rows) * (theme.Space8 + bentoCompactH)
	}
	return h
}

const (
	bentoTierHero bentoTier = iota
	bentoTierSecondary
	bentoTierMedium
	bentoTierCompact
)

func renderBentoTile(

	item TreemapItem,
	totalBytes uint64,
	selectedID string,
	tilePrefix string,
	tier bentoTier,
	onSelect func(id string),
) {
	pal := theme.Ocean()
	tc := pal.PerfTileColors(resolveTileColorKey(item))
	isSelected := item.ID == selectedID
	tileID := tilePrefix + item.ID

	padY, padX := theme.Space12, theme.Space16
	switch tier {
	case bentoTierHero:
		padY, padX = theme.Space16, theme.Space16
	case bentoTierSecondary:
		padY, padX = theme.Space12, theme.Space16
	case bentoTierMedium:
		padY, padX = theme.Space10, theme.Space12
	case bentoTierCompact:
		padY, padX = theme.Space8, theme.Space10
	}

	bg := tc.BG
	if isSelected {
		bg = tc.HotBG
	}
	btn := ui.ButtonBase().Key(tileID).Style(
		style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0),
		style.Padding(padY, padX, padY, padX), style.Radius(theme.RadiusMD),
		style.Overflow(style.Clip), style.Cursor(style.CursorPointer),
		style.Background(bg),
		style.Hover(style.Background(tc.HotBG)),
		style.Pressed(style.Background(tc.HotBG)),
		ui.Animate(&ui.Transition{Animation: FadeColor}),
	).Label(item.Label)
	btn.OnHover(func(in bool) {
		if in && onSelect != nil {
			onSelect(item.ID)
		}
	})
	btn.OnClick(func() {
		if onSelect != nil {
			onSelect(item.ID)
		}
	})
	TactileCard(btn, false, false, isSelected, false)
	Probe(btn, tileID)

	renderTileTitle := func(fontSize, lineHeight float32) {
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space6), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			// TODO(mygo 1.0): .TextColor(tc.TitleText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(item.Label).Style(style.FontSize(fontSize), style.FixedLineHeight(lineHeight), style.FontWeight(style.Weight(
				theme.WeightControl)), style.TextColor(tc.TitleText), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if isSelected {
				// TODO(mygo 1.0): .Background(tc.Dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(theme.Space6), style.Height(theme.Space6), style.NoShrink(true), style.Radius(theme.RadiusPill), style.Background(tc.Dot))
			}
		})
	}

	btn.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Justify(style.SpaceBetween)).Children(func() {
			switch tier {
			case bentoTierHero:
				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space6)).Children(func() {
					renderTileTitle(theme.FontTitle, theme.LineTitle)
					// TODO(mygo 1.0): .TextColor(tc.TitleText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatBytesIEC(item.Bytes)).Style(style.Font("monospace"), style.FontSize(theme.FontPage), style.FixedLineHeight(theme.LinePage), style.FontWeight(style.Weight(

						theme.WeightControl)), style.TextColor(tc.TitleText), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .TextColor(tc.SubText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatPercent(item.Bytes, totalBytes)).Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(tc.SubText), style.SingleLine(true))
				})
				if item.FileCount > 0 {
					// TODO(mygo 1.0): .TextColor(tc.SubText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf(theme.Tr("%d 个文件", "%d files"), item.FileCount).
						Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(tc.SubText), style.SingleLine(true))
				}

			case bentoTierSecondary:
				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space4)).Children(func() {
					renderTileTitle(theme.FontTitle, theme.LineTitle)
					// TODO(mygo 1.0): .TextColor(tc.TitleText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatBytesIEC(item.Bytes)).Style(style.Font("monospace"), style.FontSize(theme.FontHeading), style.FixedLineHeight(theme.LineHeading), style.FontWeight(style.Weight(

						theme.WeightControl)), style.TextColor(tc.TitleText), style.SingleLine(true), style.Ellipsis("…"))
				})
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8)).Children(func() {
					// TODO(mygo 1.0): .TextColor(tc.SubText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatPercent(item.Bytes, totalBytes)).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(tc.SubText), style.SingleLine(true))
					if item.FileCount > 0 {
						// TODO(mygo 1.0): .TextColor(tc.SubText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf(theme.Tr("%d 项", "%d items"), item.FileCount).
							Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(tc.SubText), style.SingleLine(true))
					}
				})

			case bentoTierMedium:
				renderTileTitle(theme.FontBody, theme.LineBody)
				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space2)).Children(func() {
					// TODO(mygo 1.0): .TextColor(tc.TitleText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(FormatBytesIEC(item.Bytes)).Style(style.Font("monospace"), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(

						theme.WeightControl)), style.TextColor(tc.TitleText), style.SingleLine(true), style.Ellipsis("…"))
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space6), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						// TODO(mygo 1.0): .TextColor(tc.SubText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(FormatPercent(item.Bytes, totalBytes)).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(tc.SubText), style.NoShrink(true), style.SingleLine(true))
						if item.FileCount > 0 {
							// TODO(mygo 1.0): .TextColor(tc.SubText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf(theme.Tr("%d 项", "%d items"), item.FileCount).
								Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(tc.SubText), style.NoShrink(true), style.SingleLine(true))
						}
					})
				})

			case bentoTierCompact:
				renderTileTitle(theme.FontSmall, theme.LineSmall)
				// TODO(mygo 1.0): .TextColor(tc.SubText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(formatBytesCompact(item.Bytes)).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(tc.SubText), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
	})
}

// FormatBytesIEC formats byte counts using binary IEC units (B, KiB, MiB, GiB, TiB).
func FormatBytesIEC(b uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	val := float64(b)
	idx := 0
	for val >= 1024.0 && idx < len(units)-1 {
		val /= 1024.0
		idx++
	}
	if idx == 0 {
		return fmt.Sprintf("%d B", b)
	}
	return fmt.Sprintf("%.1f %s", val, units[idx])
}

// formatBytesCompact is FormatBytesIEC with at most 3 significant digits ("308 KiB", "17.3 MiB"),
// so narrow tiles never truncate the size.
func formatBytesCompact(b uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	val := float64(b)
	idx := 0
	for val >= 1024.0 && idx < len(units)-1 {
		val /= 1024.0
		idx++
	}
	if idx == 0 || val >= 100 {
		return fmt.Sprintf("%.0f %s", val, units[idx])
	}
	return fmt.Sprintf("%.1f %s", val, units[idx])
}

// FormatPercent formats a part/total ratio as a percentage string.
func FormatPercent(b, total uint64) string {
	if total == 0 {
		return "0.0%"
	}
	pct := float64(b) / float64(total) * 100.0
	if b > 0 && pct < 0.01 {
		return "<0.01%"
	}
	return fmt.Sprintf("%.1f%%", pct)
}
