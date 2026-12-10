package modals

import (
	"block/assets"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	internalui "block/internal/ui"
	"block/internal/updater"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func renderGlassScrollEdges(key string, scroll *ui.ScrollState, bg mygostyle.Color) {
	c := ui.Current()
	if scroll == nil || !theme.GlassShellEnabled() || theme.GlassUsesOpaqueSurface(c.Preferences()) {
		return
	}
	if scroll.Y() > 0.5 {
		internalui.GlassTopScrollEdge(key+"-top", bg).Style(mygostyle.Height(theme.Space16))
	}
	if scroll.Y() < scroll.MaxY()-0.5 {
		internalui.GlassBottomScrollEdge(key+"-bottom", bg, theme.Space16).Style(mygostyle.ZIndex(4))
	}
}

// HasActiveModal reports whether any modal dialog is currently open.
func (m *Manager) HasActiveModal() bool {
	return m.searchOpen || m.aboutOpen || m.IsPerformanceOpen() ||
		m.historyOpen || m.exportOpen || m.updaterOpen
}

// RenderModals draws whichever modal dialog(s) are currently open.
func (m *Manager) RenderModals() {
	m.pumpFeedback()
	if m.searchOpen {
		m.renderSearchModal()
	}
	if m.aboutOpen {
		m.renderAboutModal()
	}
	m.renderFeedbackOverlays()
	if m.IsPerformanceOpen() {
		m.renderPerformanceModal()
	}
	if m.historyOpen {
		m.renderHistoryModal()
	}
	if m.exportOpen {
		m.renderExportModal()
	}
	if m.updaterOpen || !m.updaterProgressCheck.IsZero() {
		snap := m.UpdaterSnapshot()
		m.checkUpdaterProgress(snap)
		if m.updaterOpen {
			m.renderUpdaterModal(snap)
		}
	}
}

// --- About Modal ---

// OpenAbout opens the About Block dialog.
func (m *Manager) OpenAbout() {
	m.aboutOpen = true
	m.requestRedraw()
}

// CloseAbout closes the About Block dialog.
func (m *Manager) CloseAbout() {
	if !m.aboutOpen {
		return
	}
	m.aboutOpen = false
	m.aboutCopiedAt = time.Time{}
	m.requestRedraw()
}

// IsAboutOpen reports whether the About Block dialog is open.
func (m *Manager) IsAboutOpen() bool {
	return m.aboutOpen
}

var aboutLogo = sync.OnceValue(func() ui.ImageSource {
	data, _ := assets.Read("app-icon/apple-touch-icon.png")
	img, _ := ui.DecodeImage(data)
	return img
})

func (m *Manager) renderAboutModal() {
	c := ui.Current()
	pal := theme.Ocean()
	open := true
	title := theme.Tr("关于 Block", "About Block")
	internalui.Dialog("about-modal", title, &open, internalui.ModalLayout{Width: 344, OnClose: m.CloseAbout}, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(theme.Space24, theme.Space20, theme.Space20, theme.Space20), mygostyle.Gap(theme.Space16), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(theme.Space10), mygostyle.Right(theme.Space10)).Children(func() {
				internalui.IconButton(icons.Close, internalui.IconButtonOptions{ID: "about-close", Label: theme.Tr("关闭", "Close")}).OnClick(func() {
					m.CloseAbout()
				})
			})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space4), mygostyle.Align(mygostyle.Center)).Children(func() {
				logo := aboutLogo()
				emblem := ui.Image(func() ui.ImageSource { return logo }).Key("about-emblem").Style(mygostyle.Width(76), mygostyle.Height(76), mygostyle.Margin(0, 0, theme.Space4, 0))
				internalui.Probe(emblem, "about-emblem")
				ui.Text("Block").Style(mygostyle.FontSize(theme.FontPage), mygostyle.FixedLineHeight(theme.LinePage), mygostyle.FontWeight(mygostyle.Weight(theme.WeightTitle)), mygostyle.TextColor(pal.Text))

				ver := updater.CurrentVersion()
				copied := !m.aboutCopiedAt.IsZero() && time.Since(m.aboutCopiedAt) < 1400*time.Millisecond
				verLabel := fmt.Sprintf("%s v%s", theme.Tr("版本", "Version"), ver)
				verFG := pal.TextSecondary
				verBG := mygostyle.Transparent
				if copied {
					verLabel = fmt.Sprintf("%s v%s", theme.Tr("已复制", "Copied"), ver)
					verFG = pal.Success
					verBG = pal.SuccessSurface
				}

				verBtn := ui.ButtonBase().Key("about-version").Style(mygostyle.Padding(theme.Space4, theme.Space12), mygostyle.MaxWidth(mygostyle.Percent(100)), mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(theme.RadiusPill), mygostyle.Cursor(mygostyle.CursorPointer)).Label(verLabel)
				if theme.GlassShellEnabled() {
					internalui.GlassControlSurface(verBtn, false, false, copied)
				} else {
					internalui.AnimateSurfaceColors(verBtn, verBG, mygostyle.Transparent, false)
					if !copied {
						verBtn.Style(mygostyle.Hover(mygostyle.Background(pal.Hover)), mygostyle.Pressed(mygostyle.Background(pal.Selected)))
					}
				}
				internalui.TactileButton(verBtn, false, false, false)
				internalui.Probe(verBtn, "about-version")
				verBtn.Children(func() {
					ui.Text(verLabel).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.TextColor(verFG), mygostyle.MaxWidth(mygostyle.Percent(
						100)), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				})
				verBtn.OnClick(func() {
					internalui.CurrentServices().WriteClipboard("v" + ver)
					m.aboutCopiedAt = time.Now()
					m.requestRedraw()
					time.AfterFunc(1450*time.Millisecond, m.requestRedraw)
				})
			})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space16, 0, 0, 0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Center), mygostyle.Gap(theme.Space8)).Children(func() {
					ghIcon := icons.Github
					internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "about-repo",
						Label:    "GitHub",
						Leading:  &ghIcon,
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space10,
						Grow:     1,
						Truncate: true,
					}).Style(mygostyle.Basis(0)).OnClick(func() {
						c.OpenURL("https://github.com/eachann1024/block")
					})
					privacyIcon := icons.ShieldCheck
					internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "about-privacy",
						Label:    theme.Tr("隐私政策", "Privacy Policy"),
						Leading:  &privacyIcon,
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space10,
						Grow:     1,
						Truncate: true,
					}).Style(mygostyle.Basis(0)).OnClick(func() {
						c.OpenURL("https://block.cooool.top/privacy/")
					})
				})
				internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
					ID:            "about-open-privacy-settings",
					Label:         theme.Tr("前往设置管理匿名使用统计 →", "Manage Usage Stats in Settings →"),
					Style:         internalui.ButtonGhost,
					Height:        theme.HeightCompact,
					PaddingX:      theme.Space8,
					CompactText:   true,
					RegularWeight: true,
					Truncate:      true,
				}).OnClick(func() {
					m.CloseAbout()
					m.OpenSettings("about")
				})
			})
		})
	})
}

// --- History Modal ---

// OpenHistory opens the version history & Myers Diff comparison modal for `notePath`.
func (m *Manager) OpenHistory(notePath, currentContent string) {
	m.historyOpen = true
	m.historyNotePath = notePath
	m.historyCurrentContent = currentContent
	m.historyMode = "diff"
	m.historyConfirmRestore = false
	m.historyErr = ""
	m.historySnapshots = nil
	m.historySelectedID = ""
	m.historySnapContent = ""
	m.historyDiffLines = nil
	m.historyRowHeights = nil
	m.historyScroll = ui.NewScrollState()

	if m.ListHistoryFn != nil {
		snaps, err := m.ListHistoryFn(notePath)
		if err != nil {
			m.historyErr = err.Error()
		} else {
			m.historySnapshots = snaps
			if len(snaps) > 0 {
				m.selectHistorySnapshot(snaps[0].ID)
			}
		}
	}
	m.requestRedraw()
}

// CloseHistory closes the version history modal.
func (m *Manager) CloseHistory() {
	if !m.historyOpen {
		return
	}
	m.historyOpen = false
	m.historyConfirmRestore = false
	m.requestRedraw()
}

func (m *Manager) selectHistorySnapshot(snapID string) {
	m.historySelectedID = snapID
	m.historyConfirmRestore = false
	m.historyRowHeights = nil
	m.historyScroll = ui.NewScrollState()
	if m.ReadHistoryFn != nil {
		content, err := m.ReadHistoryFn(m.historyNotePath, snapID)
		if err != nil {
			m.historyErr = err.Error()
			m.historySnapContent = ""
			m.historyDiffLines = nil
			return
		}
		m.historyErr = ""
		m.historySnapContent = content
		if m.DiffLinesFn != nil {
			m.historyDiffLines = m.DiffLinesFn(content, m.historyCurrentContent)
		} else {
			m.historyDiffLines = computeMyersDiffLines(content, m.historyCurrentContent)
		}
	}
}

func (m *Manager) restoreSelectedHistory() {
	if m.historySelectedID == "" {
		return
	}
	if m.host != nil {
		if err := m.host.WriteNote(m.historyNotePath, m.historySnapContent); err != nil {
			m.historyErr = err.Error()
			return
		}
	}
	m.CloseHistory()
}

func (m *Manager) renderHistoryModal() {
	c := ui.Current()
	pal := theme.Ocean()
	open := true
	title := theme.Tr("历史版本对比", "Version History")

	glassShell := theme.GlassShellEnabled()
	const headerHeight = 48
	layout := internalui.ModalLayout{Width: 780, MaxHeight: 560, OnClose: m.CloseHistory}
	bodyHeight := historyDiffViewHeight
	if glassShell {
		layout.Centered, layout.NoScroll = true, true
		if _, winH := internalui.WindowSize(c); winH > 0 {
			chromeHeight := float32(headerHeight)
			if m.historyConfirmRestore {
				chromeHeight += theme.HeightLarge + 2*theme.Space10 + theme.Space12
			}
			bodyHeight = min(bodyHeight, max(min(layout.MaxHeight, winH-2*theme.ModalMarginCentered)-chromeHeight, 1))
		}
	}

	internalui.Dialog("history-modal", title, &open, layout, func() {
		// Header.
		header := ui.Row().Key("history-header").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(headerHeight), mygostyle.Padding(0, theme.Space20, 0, theme.Space20), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween))
		if glassShell {
			header.Style(mygostyle.Shrink(0), mygostyle.Padding(0, theme.Space16))
		}
		header.Children(func() {
			noteTitle := filepath.Base(m.historyNotePath)
			showBadge := true
			if noteTitle == "" || noteTitle == "." {
				noteTitle = title
				showBadge = false
			}
			ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Text(noteTitle).Style(mygostyle.FontSize(theme.FontTitle), mygostyle.FontWeight(mygostyle.Weight(theme.WeightTitle)), mygostyle.TextColor(pal.Text), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				if showBadge {
					ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center)).Children(func() {
						internalui.MetaBadge(theme.Tr("历史", "History"))
					})
				}
			})

			ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
				modeIdx := 0
				if m.historyMode == "clean" {
					modeIdx = 1
				}
				internalui.SegmentedControlWithOptions("history-mode-seg", &modeIdx, []internalui.SegmentOption{
					{ID: "history-mode-diff", Label: theme.Tr("差异对比", "Diff")},
					{ID: "history-mode-clean", Label: theme.Tr("快照全文", "Snapshot")},
				}, internalui.SegmentedControlOptions{
					OnChange: func(next int) {
						if next == 0 {
							m.historyMode = "diff"
						} else {
							m.historyMode = "clean"
						}
						m.requestRedraw()
					},
				})

				histIc := icons.History
				restoreBtn := internalui.ActionButton("history-restore", theme.Tr("恢复此版本", "Restore"), &histIc, internalui.ButtonPrimary, m.historySelectedID == "")
				restoreBtn.OnClick(func() {
					m.historyConfirmRestore = true
					m.requestRedraw()
				})
				cls := internalui.IconButton(icons.Close, internalui.IconButtonOptions{
					ID:    "history-close",
					Label: theme.Tr("关闭", "Close"),
				})
				cls.OnClick(func() {
					m.CloseHistory()
				})
			})
		})

		// Confirmation banner if restoring.
		if m.historyConfirmRestore {
			bar := ui.Row().Key("history-confirm-bar").Style(mygostyle.Padding(10, 20, 10, 20), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(theme.Space10), internalui.CascadeItemTransition(0, false))
			if glassShell {
				bar.Style(
					mygostyle.AlignSelf(mygostyle.Stretch), mygostyle.MinWidth(0), mygostyle.Shrink(0),
					mygostyle.Margin(0, theme.Space16, 0, theme.Space16),
					mygostyle.Padding(theme.Space10, theme.Space12), mygostyle.Radius(theme.RadiusMenuG),
					mygostyle.Background(pal.Warning.Alpha(0.12)), mygostyle.BorderWidth(0.5), mygostyle.BorderColor(pal.Warning.Alpha(0.35)),
				)
			} else {
				bar.Style(mygostyle.Width(mygostyle.Fill), mygostyle.Background(pal.WarningSurface), mygostyle.BorderWidth(0, 0, 1, 0), mygostyle.BorderColor(pal.Warning))
			}
			bar.Children(func() {
				prompt := ui.Text(theme.Tr("确认用选中的历史快照覆盖当前笔记内容？", "Replace current note with this historical snapshot?")).
					Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Text))
				buttons := ui.Row().Style(mygostyle.Gap(theme.Space8))
				if glassShell {
					prompt.Style(mygostyle.Grow(1), mygostyle.MinWidth(0))
					buttons.Style(mygostyle.Shrink(0))
				}
				buttons.Children(func() {
					cancelBtn := internalui.BtnCancel("history-cancel-restore", internalui.PresetOptions{})
					cancelBtn.OnClick(func() {
						m.historyConfirmRestore = false
						m.requestRedraw()
					})
					confirmIc := icons.History
					confirmBtn := internalui.ActionButton("history-confirm-restore", theme.Tr("确认恢复", "Confirm"), &confirmIc, internalui.ButtonDanger, false)
					confirmBtn.OnClick(func() {
						m.restoreSelectedHistory()
						m.requestRedraw()
					})
				})
			})
		}

		// Two-column body: snapshot list + diff/preview pane.
		body := ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(bodyHeight))
		if glassShell {
			body.Style(mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12, theme.Space16, theme.Space16, theme.Space16), mygostyle.Gap(theme.GlassGroupGap))
		}
		body.Children(func() {
			// Left snapshot list.
			listCol := internalui.Scroll().Key("history-list").Style(mygostyle.Width(220), mygostyle.Height(mygostyle.Fill), mygostyle.Padding(10), mygostyle.Gap(4))
			if glassShell {
				internalui.GroupCardSurface(listCol).Style(mygostyle.Width(mygostyle.Percent(32)), mygostyle.MaxWidth(220), mygostyle.MinWidth(0), mygostyle.Shrink(0), mygostyle.Padding(theme.Space8), mygostyle.Overflow(mygostyle.Clip))
			} else {
				listCol.Style(mygostyle.BorderWidth(0, 1, 0, 0), mygostyle.Background(pal.Sidebar), mygostyle.BorderColor(pal.SidebarBorder))
			}
			listCol.Children(func() {
				if len(m.historySnapshots) == 0 {
					ui.Text(theme.Tr("暂无历史快照", "No history snapshots")).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.TextSecondary))
					return
				}
				for i, snap := range m.historySnapshots {
					s := snap
					selected := s.ID == m.historySelectedID
					rowID := fmt.Sprintf("history-snap-%d", i)
					ts := time.Unix(s.Timestamp, 0).Format("01-02 15:04:05")
					if s.Timestamp <= 0 {
						ts = s.ID
					}
					row := ui.ButtonBase().Key(rowID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(8, 10, 8, 10), mygostyle.Gap(2), mygostyle.Radius(theme.RadiusMD), mygostyle.Cursor(mygostyle.CursorPointer), internalui.CascadeItemTransition(i, false)).Label(ts)
					type historySnapshotSelectionMatch struct{}
					slide := glassShell && selected && internalui.SlidesSelection()
					if glassShell {
						row.Style(mygostyle.MinWidth(0))
						internalui.GlassListRowSurface(row, !slide && selected, false)
					} else if selected {
						row.Style(mygostyle.Background(pal.Selected), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.SelectedBorder))
					} else {
						row.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Transparent), mygostyle.Hover(mygostyle.Background(pal.Hover)), mygostyle.Pressed(mygostyle.Background(pal.Selected)))
					}
					internalui.TactileCard(row, false, false, selected, false)
					row.Children(func() {
						if slide {
							internalui.SlidingSelectionPill(historySnapshotSelectionMatch{})
						}
						ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(2)).Children(func() {
							stamp := ui.Text(ts).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true))
							sub := internalui.FormatBytesIEC(uint64(max(s.Size, 0)))
							if s.Summary != "" {
								sub = s.Summary
							}
							detail := ui.Text(sub).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
							if glassShell {
								stamp.Style(mygostyle.MinWidth(0), mygostyle.Ellipsis("…"))
								detail.Style(mygostyle.MinWidth(0), mygostyle.Ellipsis("…"))
							}
						})
					})
					internalui.Probe(row, rowID)
					row.OnClick(func() {
						m.selectHistorySnapshot(s.ID)
						m.requestRedraw()
					})
				}
			})

			// Right preview/diff pane.
			if m.historyScroll == nil {
				m.historyScroll = ui.NewScrollState()
			}
			preview := internalui.Scroll(m.historyScroll).Key("history-preview").Style(mygostyle.Grow(1), mygostyle.Height(mygostyle.Fill), mygostyle.Padding(14, 18, 14, 18), mygostyle.Gap(4))
			if glassShell {
				internalui.GroupCardSurface(preview).Style(mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12), mygostyle.Overflow(mygostyle.Clip))
			}
			preview.Children(func() {
				ui.Column().Key("history-stage-"+m.historySelectedID+"-"+m.historyMode).
					Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(4), internalui.SurfaceStageTransition()).Children(func() {
					if m.historyErr != "" {
						ui.Text(m.historyErr).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Danger))
						return
					}
					if m.historySelectedID == "" {
						ui.Text(theme.Tr("请选择左侧历史版本查看对比", "Select a snapshot on the left")).
							Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.TextSecondary))
						return
					}
					if m.historyMode == "clean" {
						ui.Text(m.historySnapContent).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Text))
						return
					}
					m.renderHistoryDiffLines(pal)
				})
			})
		})
	})
}

const (
	historyDiffVirtThreshold         = 150
	historyDiffViewHeight    float32 = 440
	historyDiffOverscanPx    float32 = 300
)

func estimateHistoryDiffRowHeight(text string) float32 {
	runes := utf8.RuneCountInString(text) + 2
	lines := max(1, (runes+55)/56)
	return float32(lines)*theme.LineBody + theme.Space4
}

func (m *Manager) ensureHistoryDiffRowHeights() []float32 {
	n := len(m.historyDiffLines)
	if len(m.historyRowHeights) == n {
		return m.historyRowHeights
	}
	heights := make([]float32, n)
	for i, dl := range m.historyDiffLines {
		heights[i] = estimateHistoryDiffRowHeight(dl.Text)
	}
	m.historyRowHeights = heights
	return heights
}

func (m *Manager) renderHistoryDiffRow(pal theme.Palette, idx int, dl model.DiffLine, trackHeight bool) {
	bg := mygostyle.Transparent
	fg := pal.Text
	prefix := "  "
	switch dl.Kind {
	case model.DiffDelete:
		bg = pal.DiffDelBG
		fg = pal.DiffDelFG
		prefix = "- "
	case model.DiffInsert:
		bg = pal.DiffAddBG
		fg = pal.DiffAddFG
		prefix = "+ "
	}
	row := ui.Row().Key(fmt.Sprintf("history-diff-row-%d", idx)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(2, 6, 2, 6), mygostyle.Radius(theme.RadiusXS), mygostyle.Background(bg), mygostyle.Gap(8))
	row.Children(func() {
		text := ui.Text(prefix+dl.Text).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(fg))
		if theme.GlassShellEnabled() {
			text.Style(mygostyle.Grow(1), mygostyle.MinWidth(0))
		}
	})
	if trackHeight {
		row.DrawOver(func(_ *ui.Painter, r ui.Rect) {
			if r.H > 0 && idx >= 0 && idx < len(m.historyRowHeights) {
				m.historyRowHeights[idx] = r.H
			}
		})
	}
}

func (m *Manager) renderHistoryDiffLines(pal theme.Palette) {
	total := len(m.historyDiffLines)
	if total <= historyDiffVirtThreshold {
		for i, dl := range m.historyDiffLines {
			m.renderHistoryDiffRow(pal, i, dl, false)
		}
		return
	}

	heights := m.ensureHistoryDiffRowHeights()
	gap := theme.Space4
	var curYScroll float32
	if m.historyScroll != nil {
		curYScroll = m.historyScroll.Y()
	}
	scrollY := max(curYScroll, 0)
	winTop := max(scrollY-historyDiffOverscanPx, 0)
	winBot := scrollY + historyDiffViewHeight + historyDiffOverscanPx

	start := 0
	var y float32
	for start < total {
		rowEnd := y + heights[start]
		if rowEnd >= winTop {
			break
		}
		y = rowEnd + gap
		start++
	}
	if start >= total {
		start = total - 1
	}

	end := start
	curY := y
	for end < total {
		curY += heights[end]
		end++
		if curY > winBot {
			break
		}
		curY += gap
	}

	if start > 0 {
		var topH float32
		for i := 0; i < start; i++ {
			topH += heights[i]
		}
		topH += float32(start-1) * gap
		// TODO(mygo 1.0): .Height(topH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("history-diff-spacer-top").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(topH), mygostyle.NoShrink(true))
	}

	for i := start; i < end; i++ {
		m.renderHistoryDiffRow(pal, i, m.historyDiffLines[i], true)
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if end < total {
		var botH float32
		for i := end; i < total; i++ {
			botH += heights[i]
		}
		botH += float32(total-end-1) * gap
		// TODO(mygo 1.0): .Height(botH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("history-diff-spacer-bot").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(botH), mygostyle.NoShrink(true))
	}
}

// computeMyersDiffLines computes line-level Myers shortest edit script diff.
func computeMyersDiffLines(oldText, newText string) []model.DiffLine {
	a := splitLinesPreserve(oldText)
	b := splitLinesPreserve(newText)
	n, m := len(a), len(b)
	maxD := n + m
	if maxD == 0 {
		return nil
	}
	// Guard memory/time for very large files.
	if maxD > 4000 {
		out := make([]model.DiffLine, 0, n+m)
		for i, line := range a {
			out = append(out, model.DiffLine{Kind: model.DiffDelete, OldLine: i + 1, Text: line})
		}
		for j, line := range b {
			out = append(out, model.DiffLine{Kind: model.DiffInsert, NewLine: j + 1, Text: line})
		}
		return out
	}

	offset := maxD
	v := make([]int, 2*maxD+1)
	trace := make([][]int, 0, maxD+1)

	for d := 0; d <= maxD; d++ {
		snap := make([]int, 2*d+1)
		copy(snap, v[offset-d:offset+d+1])
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				return backtrackMyers(a, b, trace)
			}
		}
	}
	return nil
}

func backtrackMyers(a, b []string, trace [][]int) []model.DiffLine {
	x, y := len(a), len(b)
	var rev []model.DiffLine
	for d := len(trace) - 1; d >= 0; d-- {
		if d == 0 {
			for x > 0 && y > 0 {
				rev = append(rev, model.DiffLine{
					Kind:    model.DiffEqual,
					OldLine: x,
					NewLine: y,
					Text:    a[x-1],
				})
				x--
				y--
			}
			break
		}
		v := trace[d]
		snapOffset := d
		k := x - y
		var prevK int
		if k == -d || (k != d && v[snapOffset+k-1] < v[snapOffset+k+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := v[snapOffset+prevK]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			rev = append(rev, model.DiffLine{
				Kind:    model.DiffEqual,
				OldLine: x,
				NewLine: y,
				Text:    a[x-1],
			})
			x--
			y--
		}
		if x == prevX {
			rev = append(rev, model.DiffLine{
				Kind:    model.DiffInsert,
				NewLine: y,
				Text:    b[y-1],
			})
		} else {
			rev = append(rev, model.DiffLine{
				Kind:    model.DiffDelete,
				OldLine: x,
				Text:    a[x-1],
			})
		}
		x, y = prevX, prevY
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func splitLinesPreserve(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// --- Export Modal ---

// OpenExport opens the Export dialog for `notePath`.
func (m *Manager) OpenExport(notePath string) {
	st := m.currentState()
	fmtChoice := model.ExportMarkdown
	themeChoice := "current"
	includeMeta := false
	if st.ExportPreferences != nil {
		if st.ExportPreferences.Format != "" {
			fmtChoice = st.ExportPreferences.Format
		}
		if st.ExportPreferences.Theme != "" {
			themeChoice = st.ExportPreferences.Theme
		}
		includeMeta = st.ExportPreferences.IncludeMeta
	}
	m.exportOpen = true
	m.exportNotePath = notePath
	m.exportFormat = fmtChoice
	m.exportTheme = themeChoice
	m.exportIncludeMeta = includeMeta
	m.exportOutPath = defaultExportPath(notePath, fmtChoice, st.ExportDirectory)
	m.exportBusy = false
	m.exportStatus = ""
	m.exportErr = ""
	m.requestRedraw()
}

// CloseExport closes the Export dialog.
func (m *Manager) CloseExport() {
	if !m.exportOpen {
		return
	}
	m.exportOpen = false
	m.requestRedraw()
}

func defaultExportPath(notePath string, format model.ExportFormat, exportDir string) string {
	base := filepath.Base(notePath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" || stem == "." {
		stem = "note"
	}
	dir := exportDir
	if strings.TrimSpace(dir) == "" && notePath != "" {
		dir = filepath.Dir(notePath)
	}
	if dir == "" || dir == "." {
		return stem + "." + exportExt(format)
	}
	return filepath.Join(dir, stem+"."+exportExt(format))
}

func exportExt(format model.ExportFormat) string {
	switch format {
	case model.ExportPNG:
		return "png"
	case model.ExportHTML:
		return "html"
	case model.ExportPDF:
		return "pdf"
	case model.ExportDOCX:
		return "docx"
	case model.ExportZIP:
		return "zip"
	default:
		return "md"
	}
}

func replaceExportExt(path string, format model.ExportFormat) string {
	if strings.TrimSpace(path) == "" {
		return "note." + exportExt(format)
	}
	oldExt := filepath.Ext(path)
	return strings.TrimSuffix(path, oldExt) + "." + exportExt(format)
}

func (m *Manager) runExport() {
	outPath := strings.TrimSpace(m.exportOutPath)
	if outPath == "" {
		m.exportErr = theme.Tr("请输入导出路径", "Please enter an output path")
		return
	}
	if m.ExportFn == nil {
		m.exportErr = theme.Tr("当前未接入导出处理器", "Export handler is not configured")
		return
	}
	m.exportBusy = true
	m.exportErr = ""
	m.exportStatus = ""
	err := m.ExportFn(m.exportFormat, outPath)
	m.exportBusy = false
	if err != nil {
		m.exportErr = err.Error()
		return
	}
	m.exportStatus = theme.Tr("已导出到 ", "Exported to ") + outPath
	m.mutateState(func(s *model.AppState) {
		s.ExportPreferences = &model.ExportPreferences{
			Format:      m.exportFormat,
			Theme:       m.exportTheme,
			IncludeMeta: m.exportIncludeMeta,
		}
		s.ExportDirectory = filepath.Dir(outPath)
	})
}

func (m *Manager) renderExportModal() {
	pal := theme.Ocean()
	open := true
	title := theme.Tr("导出笔记", "Export Note")
	glassShell := theme.GlassShellEnabled()

	internalui.Dialog("export-modal", title, &open, internalui.ModalLayout{Width: 520, MaxHeight: 480, OnClose: m.CloseExport}, func() {
		body := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(22), mygostyle.Gap(theme.Space16))
		if glassShell {
			body.Style(mygostyle.MinWidth(0), mygostyle.Padding(theme.ModalPad), mygostyle.Gap(theme.GlassGroupGap))
		}
		body.Children(func() {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				ui.Text(title).Style(mygostyle.FontSize(theme.FontTitle), mygostyle.FixedLineHeight(theme.LineTitle), mygostyle.FontWeight(mygostyle.Weight(theme.WeightTitle)), mygostyle.TextColor(pal.Text))
				cls := internalui.IconButton(icons.Close, internalui.IconButtonOptions{
					ID:    "export-close",
					Label: theme.Tr("关闭", "Close"),
				})
				cls.OnClick(func() {
					m.CloseExport()
				})
			})

			// Format selector.
			formats := []struct {
				fmt   model.ExportFormat
				label string
				icon  icons.Icon
			}{
				{model.ExportMarkdown, "Markdown", icons.Note},
				{model.ExportHTML, "HTML", icons.LangHtml},
				{model.ExportPDF, "PDF", icons.FilePdf},
				{model.ExportPNG, "PNG", icons.Image},
				{model.ExportDOCX, "Word (DOCX)", icons.FileWord},
				{model.ExportZIP, "ZIP", icons.FileArchive},
			}
			formatGroup := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(theme.Space8))
			if glassShell {
				internalui.GroupCardSurface(formatGroup).Style(mygostyle.MinWidth(0), mygostyle.Padding(theme.GlassGroupPadY, theme.GlassGroupPadX))
			}
			formatGroup.Children(func() {
				ui.Text(theme.Tr("导出格式", "Format")).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.TextSecondary))
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Gap(8)).Children(func() {
					for _, item := range formats {
						btnStyle := internalui.ButtonSecondary
						selected := m.exportFormat == item.fmt
						if selected {
							btnStyle = internalui.ButtonPrimary
						}
						ic := item.icon
						fmtVal := item.fmt
						btn := internalui.ActionButton("export-fmt-"+string(fmtVal), item.label, &ic, btnStyle, false)
						if selected {
							btn.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Transparent))
						}
						btn.OnClick(func() {
							if m.exportFormat != fmtVal {
								m.exportFormat = fmtVal
								m.exportOutPath = replaceExportExt(m.exportOutPath, fmtVal)
								m.exportErr = ""
								m.exportStatus = ""
								m.requestRedraw()
							}
						})
					}
				})
			})

			// Theme and metadata belong with the output path.
			renderOutputOptions := func() {
				themeIdx := 0
				switch m.exportTheme {
				case "light":
					themeIdx = 1
				case "dark":
					themeIdx = 2
				}
				dialogRow(theme.Tr("导出主题", "Theme"), func() {
					internalui.SegmentedControlWithOptions("export-theme-seg", &themeIdx, []internalui.SegmentOption{
						{Label: theme.Tr("跟随当前", "Current")},
						{Label: theme.Tr("浅色", "Light")},
						{Label: theme.Tr("深色", "Dark")},
					}, internalui.SegmentedControlOptions{
						OnChange: func(next int) {
							m.exportTheme = []string{"current", "light", "dark"}[next]
							m.requestRedraw()
						},
					})
				})
				dialogRow(theme.Tr("包含前置元数据", "Include Frontmatter"), func() {
					internalui.TogglePill("export-include-meta", theme.Tr("包含元数据", "Include Frontmatter"), &m.exportIncludeMeta, false, func(_ bool) {
						m.requestRedraw()
					})
				})

				// Output path.
				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6)).Children(func() {
					ui.Text(theme.Tr("输出路径", "Output Path")).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.TextSecondary))
					frame, _ := internalui.TextInput(&m.exportOutPath, internalui.TextInputOptions{
						ID:          "export-out-path",
						Placeholder: "note.md",
						Label:       theme.Tr("输出路径", "Output Path"),
						Height:      theme.HeightControl,
						OnSubmit: func(_ string) {
							m.runExport()
							m.requestRedraw()
						},
					})
					frame.Style(mygostyle.Width(mygostyle.Fill))
				})
			}
			if glassShell {
				outputGroup := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8))
				internalui.GroupCardSurface(outputGroup).Style(mygostyle.Padding(theme.GlassGroupPadY, theme.GlassGroupPadX)).Children(renderOutputOptions)
			} else {
				renderOutputOptions()
			}

			// Footer status + action.
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(10)).Children(func() {
				if m.exportErr != "" {
					ui.Text(m.exportErr).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Danger), mygostyle.Grow(1), mygostyle.MinWidth(0))
				} else if m.exportStatus != "" {
					ui.Text(m.exportStatus).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Success), mygostyle.Grow(1), mygostyle.MinWidth(0))
				} else {
					ui.Box().Style(mygostyle.Grow(1))
				}
				submit := internalui.ActionButton("export-submit", theme.Tr("导出", "Export"), &[]icons.Icon{icons.Download}[0], internalui.ButtonPrimary, m.exportBusy)
				submit.OnClick(func() {
					m.runExport()
					m.requestRedraw()
				})
			})
		})
	})
}

// dialogRow renders a compact "label …… control" row for dialog forms.
func dialogRow(label string, control func()) {
	pal := theme.Ocean()
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.HeightLarge), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(theme.Space16)).Children(func() {
		// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true), mygostyle.NoShrink(true))
		ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center)).Children(control)
	})
}
