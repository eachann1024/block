package modals

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	internalui "block/internal/ui"
	"block/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const updaterProgressDelay = 3 * time.Second

// OpenUpdater opens the application update dialog and triggers an initial check if idle.
func (m *Manager) OpenUpdater() {
	m.updaterProgressCheck = time.Time{}
	m.updaterOpen = true
	m.updaterPreview = nil
	m.updaterSourceMenu = internalui.DropdownSelectState{
		PreferAbove: true,
		AlignLeft:   true,
	}
	if m.Updater != nil {
		snap := m.Updater.Snapshot()
		if snap.Status == updater.StatusIdle {
			m.Updater.CheckAsync(true)
		}
	}
	m.requestRedraw()
}

// OpenUpdaterPreview opens an offscreen preview of the updater dialog.
func (m *Manager) OpenUpdaterPreview(snap updater.Snapshot) {
	m.SetUpdaterPreview(snap, true)
}

// SetUpdaterPreview supplies an offscreen snapshot for the titlebar and optional dialog.
func (m *Manager) SetUpdaterPreview(snap updater.Snapshot, openDialog bool) {
	m.updaterOpen = openDialog
	m.updaterPreview = &snap
	m.updaterSourceMenu = internalui.DropdownSelectState{
		PreferAbove: true,
		AlignLeft:   true,
	}
	m.requestRedraw()
}

// CloseUpdater closes the application update dialog without interrupting background downloads.
func (m *Manager) CloseUpdater() {
	if !m.updaterOpen {
		return
	}
	m.updaterOpen = false
	m.updaterPreview = nil
	m.updaterSourceMenu.Open = false
	m.requestRedraw()
}

// IsUpdaterOpen reports whether the updater dialog is open.
func (m *Manager) IsUpdaterOpen() bool {
	return m.updaterOpen
}

func (m *Manager) startUpdaterDownload() {
	c := ui.Current()
	if m.Updater != nil && m.Updater.StartDownload() {
		m.updaterProgressCheck = c.Now().Add(updaterProgressDelay)
		internalui.ScheduleInvalidate(updaterProgressDelay)
		m.CloseUpdater()
	}
}

func (m *Manager) checkUpdaterProgress(snap updater.Snapshot) {
	c := ui.Current()
	if m.updaterProgressCheck.IsZero() {
		return
	}
	if snap.Status != updater.StatusDownloading {
		m.updaterProgressCheck = time.Time{}
		return
	}
	if wait := m.updaterProgressCheck.Sub(c.Now()); wait > 0 {
		internalui.ScheduleInvalidate(wait)
		return
	}
	m.updaterProgressCheck = time.Time{}
	if snap.SpeedMBps < 1 && !m.updaterOpen {
		m.OpenUpdater()
	}
}

// UpdaterSnapshot returns the update state used by the dialog and titlebar.
func (m *Manager) UpdaterSnapshot() updater.Snapshot {
	if m.updaterPreview != nil {
		return *m.updaterPreview
	}
	if m.Updater != nil {
		return m.Updater.Snapshot()
	}
	cur := updater.CurrentVersion()
	st := m.currentState()
	return updater.Snapshot{
		Status:           updater.StatusUpToDate,
		CurrentVersion:   cur,
		LatestVersion:    cur,
		SourceMode:       updater.NormalizeSourceMode(st.UpdateSource),
		ReleaseChannel:   updater.NormalizeReleaseChannel(st.UpdateChannel),
		InstalledChannel: updater.BuildReleaseChannel(),
		ViewMode:         updater.ViewMerged,
		Notes: updater.AggregatedNotes{
			FromVersion: cur,
			ToVersion:   cur,
		},
	}
}

func updaterTr(showEn bool, zh, en string) string {
	if showEn {
		return en
	}
	return zh
}

func formatMegabytes(bytes int64) string {
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024.0*1024.0))
}

// UpdaterDownloadRate formats the current download speed and remaining time for both views.
func UpdaterDownloadRate(snap updater.Snapshot, showEn bool) (speed, remaining string) {
	if snap.Preparing {
		return "", ""
	}
	if snap.SpeedMBps <= 0 {
		return "— MB/s", ""
	}
	if snap.SpeedMBps < 0.1 {
		speed = "< 0.1 MB/s"
	} else {
		speed = fmt.Sprintf("%.1f MB/s", snap.SpeedMBps)
	}
	if snap.TotalBytes <= snap.DownloadedBytes {
		return speed, ""
	}
	seconds := float64(snap.TotalBytes-snap.DownloadedBytes) / (snap.SpeedMBps * 1024 * 1024)
	switch {
	case seconds < 60:
		remaining = fmt.Sprintf(updaterTr(showEn, "约 %.0f 秒", "About %.0f s"), math.Ceil(seconds))
	case seconds < 3600:
		remaining = fmt.Sprintf(updaterTr(showEn, "约 %.0f 分钟", "About %.0f min"), math.Ceil(seconds/60))
	default:
		remaining = fmt.Sprintf(updaterTr(showEn, "约 %.0f 小时", "About %.0f hr"), math.Ceil(seconds/3600))
	}
	return speed, remaining
}

func updaterModalTitle(snap updater.Snapshot, showEn bool) string {
	switch snap.Status {
	case updater.StatusReady:
		return updaterTr(showEn, "新版本已就绪", "Update Ready")
	case updater.StatusDownloading:
		if snap.Preparing {
			return updaterTr(showEn, "正在准备更新…", "Preparing update…")
		}
		return updaterTr(showEn, "正在下载更新", "Downloading Update")
	case updater.StatusAvailable, updater.StatusInstalling:
		return updaterTr(showEn, "发现新版本", "Update Available")
	case updater.StatusUpToDate:
		return updaterTr(showEn, "已是最新版本", "Up to Date")
	default:
		return updaterTr(showEn, "检查更新", "App Updates")
	}
}

func updaterVersionLabel(snap updater.Snapshot) string {
	if snap.Status == updater.StatusUpToDate {
		return fmt.Sprintf("v%s", snap.CurrentVersion)
	}
	if snap.Notes.HasNewer && snap.Notes.FromVersion != "" && snap.Notes.ToVersion != "" &&
		updater.CompareVersion(snap.Notes.FromVersion, snap.Notes.ToVersion) < 0 {
		return fmt.Sprintf("v%s → v%s", snap.Notes.FromVersion, snap.Notes.ToVersion)
	}
	if snap.LatestVersion != "" && updater.CompareVersion(snap.CurrentVersion, snap.LatestVersion) < 0 {
		return fmt.Sprintf("v%s → v%s", snap.CurrentVersion, snap.LatestVersion)
	}
	return fmt.Sprintf("v%s", snap.CurrentVersion)
}

func updaterSourceDisplay(snap updater.Snapshot, showEn bool) (label, modeBadge string) {
	switch snap.SourceMode {
	case updater.SourceMirror:
		return updaterTr(showEn, "国内镜像", "CN Mirror"), ""
	case updater.SourceGitHub:
		return "GitHub", ""
	default:
		switch snap.EffectiveChannel() {
		case updater.ChannelMirror:
			return updaterTr(showEn, "国内镜像", "CN Mirror"), updaterTr(showEn, "自动", "Auto")
		case updater.ChannelGitHub:
			return "GitHub", updaterTr(showEn, "自动", "Auto")
		default:
			return updaterTr(showEn, "智能自动", "Smart Auto"), ""
		}
	}
}

func updaterChannelHealth(snap updater.Snapshot, ch string) (ms int64, st updater.ProbeStatus, errKind string) {
	cp := snap.ProbeFor(ch)
	if cp.Status == updater.ProbeIdle && snap.ActiveChannel == ch && snap.FetchLatencyMs > 0 {
		return snap.FetchLatencyMs, updater.ProbeOK, ""
	}
	return cp.LatencyMs, cp.Status, cp.ErrorKind
}

func updaterEffectiveHealth(snap updater.Snapshot) (ms int64, st updater.ProbeStatus, errKind string) {
	if snap.RetestingTarget {
		return 0, updater.ProbeProbing, ""
	}
	switch snap.SourceMode {
	case updater.SourceMirror:
		return updaterChannelHealth(snap, updater.ChannelMirror)
	case updater.SourceGitHub:
		return updaterChannelHealth(snap, updater.ChannelGitHub)
	default:
		if eff := snap.EffectiveChannel(); eff != "" {
			effMs, effSt, effKind := updaterChannelHealth(snap, eff)
			if effSt == updater.ProbeOK && effMs > 0 {
				return effMs, effSt, effKind
			}
		}
		if snap.AllRoutesUnavailable() {
			kind := ""
			if snap.MirrorProbe.ErrorKind == "timeout" && snap.GitHubProbe.ErrorKind == "timeout" {
				kind = "timeout"
			}
			return 0, updater.ProbeFailed, kind
		}
		if snap.ProbingChannels || snap.Status == updater.StatusChecking {
			return 0, updater.ProbeProbing, ""
		}
		if snap.FetchLatencyMs > 0 {
			return snap.FetchLatencyMs, updater.ProbeOK, ""
		}
		if snap.Status == updater.StatusError {
			return 0, updater.ProbeFailed, ""
		}
		return 0, updater.ProbeIdle, ""
	}
}

func updaterSignalStyle(
	ms int64,
	st updater.ProbeStatus,
	pal theme.Palette,
	uPal theme.UpdaterPalette,
) (bars int, dot, fg, bg style.Color) {
	switch st {
	case updater.ProbeProbing:
		return 0, pal.Accent, uPal.BadgeAccentFG, uPal.BadgeAccentBG
	case updater.ProbeFailed:
		return 0, pal.Danger, uPal.BadgeDangerFG, uPal.BadgeDangerBG
	case updater.ProbeOK:
		switch {
		case ms <= 300:
			return 3, pal.Success, uPal.BadgeGoodFG, uPal.BadgeGoodBG
		case ms <= 1000:
			return 2, pal.Warning, uPal.BadgeWarnFG, uPal.BadgeWarnBG
		default:
			return 1, pal.Danger, uPal.BadgeDangerFG, uPal.BadgeDangerBG
		}
	default:
		return 0, pal.Placeholder, pal.TextSecondary, style.Transparent
	}
}

func (m *Manager) renderUpdaterModal(snap updater.Snapshot) {
	c := ui.Current()
	pal := theme.Ocean()
	uPal := pal.UpdaterColors()
	open := true
	showEn := theme.IsEn()

	if snap.Status == updater.StatusDownloading || snap.Status == updater.StatusInstalling {
		m.updaterSourceMenu.Open = false
	}

	title := updaterModalTitle(snap, showEn)
	glassShell := theme.GlassShellEnabled()
	layout := internalui.ModalLayout{
		Width:     theme.UpdaterModalWidth,
		MaxHeight: theme.UpdaterModalMaxHeight,
		Centered:  true,
		NoScroll:  glassShell,
		OnClose: func() {
			if !m.updaterSourceMenu.Open {
				m.CloseUpdater()
			}
		},
	}
	notesMaxHeight := theme.UpdaterNotesMaxHeight
	if glassShell {
		if _, winH := internalui.WindowSize(c); winH > 0 {
			const chromeHeight = theme.Space20*3 + theme.Space16 + theme.UpdaterHeaderIconBox + theme.HeightLarge
			notesMaxHeight = max(1, min(notesMaxHeight, min(layout.MaxHeight, winH-2*theme.ModalMarginCentered)-chromeHeight))
		}
	}

	internalui.Dialog("updater-modal", title, &open, layout, func() {
		ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip), style.Padding(theme.Space20, 0, theme.Space16, 0), style.Gap(theme.Space20)).Children(func() {
			// 1. Light Header: App Icon + Title/Version + optional View Toggle + Close.
			ui.Row().Key("updater-header").Style(style.Width(style.Fill), style.Padding(0, theme.Space20, 0, theme.Space20), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space12)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space12), style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Box().Key("updater-app-icon").
						Style(style.Width(theme.UpdaterHeaderIconBox), style.Height(theme.UpdaterHeaderIconBox), style.Radius(theme.RadiusLG), style.Background(uPal.Mark.Tile), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
						internalui.CatMark(theme.UpdaterHeaderMarkSize, uPal.Mark)
					})

					ui.Column().Style(style.Gap(theme.Space2), style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(title).Style(style.FontSize(theme.FontTitle), style.FixedLineHeight(theme.LineTitle), style.FontWeight(style.Weight(
							theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true), style.Ellipsis("…"))
						ui.Text(updaterVersionLabel(snap)).Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
					})
				})

				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space2), style.NoShrink(true)).Children(func() {
					if snap.Status != updater.StatusDownloading && snap.Notes.VersionCount > 1 {
						isByVer := snap.ViewMode == updater.ViewByVersion
						toggleIc := icons.History
						toggleTip := updaterTr(showEn, "按版本查看", "By Version")
						if isByVer {
							toggleIc = icons.ListBullet
							toggleTip = updaterTr(showEn, "按分类查看", "By Category")
						}
						toggleBtn := internalui.IconButton(toggleIc, internalui.IconButtonOptions{
							ID:      "updater-view-toggle",
							Label:   toggleTip,
							Tooltip: toggleTip,
						})
						toggleBtn.OnClick(func() {
							next := updater.ViewByVersion
							if isByVer {
								next = updater.ViewMerged
							}
							if m.updaterPreview != nil {
								m.updaterPreview.ViewMode = next
							} else if m.Updater != nil {
								m.Updater.SetViewMode(next)
							}
							m.requestRedraw()
						})
					}

					cls := internalui.IconButton(icons.Close, internalui.IconButtonOptions{
						ID:      "updater-close",
						Label:   updaterTr(showEn, "关闭", "Close"),
						Tooltip: updaterTr(showEn, "关闭", "Close"),
					})
					cls.OnClick(func() {
						m.CloseUpdater()
					})
				})
			})

			// The notes scroll independently of the header and update actions.
			renderNotes := func() {
				if m.updaterScroll == nil {
					m.updaterScroll = ui.NewScrollState()
				}
				notesGap := theme.Space16
				if glassShell {
					notesGap = theme.GlassGroupGap
				}
				notesScroll := internalui.Scroll(m.updaterScroll).Key("updater-notes-scroll").Style(
					style.Direction(style.Vertical), style.Width(style.Fill), style.MaxHeight(notesMaxHeight),
					style.Padding(0, theme.Space20), style.Gap(notesGap),
				)
				internalui.Probe(notesScroll, "updater-notes-scroll")
				notesScroll.Children(func() {
					if snap.Status == updater.StatusError {
						if snap.AllRoutesUnavailable() {
							errMsg := updaterTr(showEn, "更新源均不可用", "All update sources offline")
							ui.Text(errMsg).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(uPal.BadgeDangerFG), style.Width(style.Fill))
						} else {
							errMsg := strings.TrimSpace(snap.ErrorMessage)
							if errMsg == "" {
								errMsg = updaterTr(showEn, "更新请求失败，请检查网络或切换更新源", "Update failed; check network or switch update source")
							}
							errEl := ui.Text(errMsg).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Danger), style.Width(style.Fill))
							if glassShell {
								errEl.Style(style.MinWidth(0))
							} else {
								errEl.Style(style.SingleLine(true), style.Ellipsis("…"))
								internalui.WrappedTooltip(errEl, errMsg)
							}
						}
					}

					if snap.WaitingForStable && !snap.HasActionableUpdate() &&
						snap.Status != updater.StatusChecking && snap.Status != updater.StatusError {
						hintRow := ui.Row().Key("updater-waiting-stable-hint").
							Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space10, theme.Space12), style.Gap(theme.Space12), style.Align(style.Center), style.Justify(style.SpaceBetween))
						if glassShell {
							internalui.GroupCardSurface(hintRow)
						} else {
							hintRow.Style(style.Radius(theme.RadiusLG), style.Background(pal.Shell))
						}
						internalui.Probe(hintRow, "updater-waiting-stable-hint")
						hintRow.Children(func() {
							msg := fmt.Sprintf(
								updaterTr(showEn, "已切回稳定版，等稳定版追上 v%s 后再更新", "Switched to Stable; updates resume once Stable reaches v%s"),
								snap.CurrentVersion,
							)
							ui.Text(msg).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0))
							stayBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
								ID:          "updater-stay-nightly",
								Label:       updaterTr(showEn, "留在每日版", "Stay on Daily"),
								Style:       internalui.ButtonSecondary,
								Height:      theme.HeightCompact,
								PaddingX:    theme.Space10,
								CompactText: true,
							})
							stayBtn.OnClick(func() {
								if m.updaterPreview != nil {
									m.updaterPreview.ReleaseChannel = updater.ReleaseNightly
									m.updaterPreview.WaitingForStable = false
								} else if m.Updater != nil {
									m.Updater.SetReleaseChannel(updater.ReleaseNightly)
								}
								m.requestRedraw()
							})
						})
					}

					if snap.ViewMode == updater.ViewByVersion && len(snap.Notes.Versions) > 0 {
						renderVersionHangingList(snap.Notes.Versions, showEn, pal)
						return
					}

					tagged := snap.Notes.TaggedForLanguage(showEn)
					if tagged.IsEmpty() {
						if snap.Status == updater.StatusError {
							return
						}
						emptyMsg := updaterTr(showEn, "暂无可展示的更新日志", "No release notes available yet")
						if snap.Status == updater.StatusChecking {
							emptyMsg = updaterTr(showEn, "正在获取更新日志…", "Loading release notes…")
						}
						ui.Row().Style(style.Width(style.Fill), style.Padding(theme.Space16, 0, theme.Space16, 0), style.Justify(style.Center)).Children(func() {
							ui.Text(emptyMsg).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary))
						})
						return
					}
					renderTaggedHangingList(tagged, snap.Notes.VersionCount > 1, showEn, pal)
				})
			}
			if snap.Status == updater.StatusDownloading {
				renderUpdaterDownloadProgress(snap, showEn, pal)
			} else if glassShell {
				ui.Column().Key("updater-notes-wrap").Style(style.Width(style.Fill), style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
					renderNotes()
					renderGlassScrollEdges("updater-notes-edge", m.updaterScroll, pal.Glass(false).ModalBG)
				})
			} else {
				renderNotes()
			}

			// 3. Divider-free Footer: Source Picker (hidden during download/install) + State Actions.
			ui.Column().Key("updater-footer").Style(style.Width(style.Fill), style.Padding(0, theme.Space20, 0, theme.Space20)).Children(func() {
				m.renderUpdaterFooter(snap, showEn, pal, uPal)
			})
		})
	})
}

func renderTaggedHangingList(

	notes updater.TaggedLocalizedNotes,
	showVersionTag bool,
	showEn bool,
	pal theme.Palette,
) {
	if hl := strings.TrimSpace(notes.Highlights); hl != "" {
		// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(hl).Key("merged-hl").Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.Width(style.Fill))
	}

	type taggedGroup struct {
		id    string
		label string
		dot   style.Color
		items []updater.TaggedBullet
	}
	groups := []taggedGroup{
		{id: "new", label: updaterTr(showEn, "新增", "New"), dot: pal.Accent, items: notes.New},
		{id: "imp", label: updaterTr(showEn, "优化", "Improved"), dot: pal.Success, items: notes.Improvements},
		{id: "fix", label: updaterTr(showEn, "修复", "Fixed"), dot: pal.Warning, items: notes.Fixes},
		{id: "other", label: updaterTr(showEn, "其他", "Other"), dot: pal.TextSecondary, items: notes.Other},
	}

	colW := theme.UpdaterCatColWidthZH
	if showEn {
		colW = theme.UpdaterCatColWidthEN
	}

	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, g := range groups {
		if len(g.items) == 0 {
			continue
		}
		grp := g
		group := ui.Row().Key("merged-grp-"+grp.id).Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space12), style.Align(style.Start))
		if theme.GlassShellEnabled() {
			internalui.GroupCardSurface(group).Style(style.Padding(theme.GlassGroupPadY, theme.Space12))
		}
		group.Children(func() {
			ui.Row().Style(style.Width(colW), style.Height(theme.LineBody), style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true)).Children(func() {
				ui.Box().Style(style.Width(theme.UpdaterBadgeDotSize), style.Height(theme.UpdaterBadgeDotSize), style.Radius(theme.RadiusPill), style.Background(grp.dot), style.NoShrink(true))
				ui.Text(grp.label).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			})

			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space8)).Children(func() {
				for _, bullet := range grp.items {
					b := bullet
					verTag := ""
					if showVersionTag && b.Version != "" {
						verTag = b.Version
						if !strings.HasPrefix(verTag, "v") {
							verTag = "v" + verTag
						}
					}
					renderUpdaterBulletText(b.Text, verTag, pal)
				}
			})
		})
	}
}

func renderVersionHangingList(

	versions []updater.ReleaseEntry,
	showEn bool,
	pal theme.Palette,
) {
	for _, verEntry := range versions {
		entry := verEntry
		sec := updater.VersionForLanguage(entry, showEn)
		var flat []string
		if hl := strings.TrimSpace(sec.Highlights); hl != "" {
			flat = append(flat, hl)
		}
		flat = append(flat, sec.New...)
		flat = append(flat, sec.Improvements...)
		flat = append(flat, sec.Fixes...)
		flat = append(flat, sec.Other...)

		group := ui.Row().Key("updater-ver-"+entry.Version).Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space12), style.Align(style.Start))
		if theme.GlassShellEnabled() {
			internalui.GroupCardSurface(group).Style(style.Padding(theme.GlassGroupPadY, theme.Space12))
		}
		group.Children(func() {
			ui.Row().Style(style.Width(theme.UpdaterVerColWidth), style.Height(theme.LineBody), style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true)).Children(func() {
				ui.Box().Style(style.Width(theme.UpdaterBadgeDotSize), style.Height(theme.UpdaterBadgeDotSize), style.Radius(theme.RadiusPill), style.Background(pal.Accent), style.NoShrink(true))
				ui.Text("v"+entry.Version).Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
					theme.WeightMono)), style.TextColor(pal.TextSecondary), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
			})

			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space8)).Children(func() {
				if len(flat) == 0 {
					ui.Text(updaterTr(showEn, "常规稳定性与性能维护。", "Routine stability and maintenance improvements.")).
						Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
					return
				}
				for _, line := range flat {
					renderUpdaterBulletText(line, "", pal)
				}
			})
		})
	}
}

func renderUpdaterBulletText(text, verTag string, pal theme.Palette) {
	var spans []ui.Span
	if prefix, rest, ok := splitUpdaterNotePrefix(text); ok {
		spans = append(spans,
			ui.Span{Text: prefix, Style: style.Of(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))},
			ui.Span{Text: rest, Style: style.Of(style.FontSize(theme.FontBody), style.TextColor(pal.Text))},
		)
	} else {
		spans = append(spans, ui.Span{Text: text, Style: style.Of(style.FontSize(theme.FontBody), style.TextColor(pal.Text))})
	}
	if verTag != "" {
		spans = append(spans, ui.Span{
			Text: "  " + verTag,
			Style: style.Of(style.Font("monospace"),
				style.FontSize(theme.FontMeta),
				style.TextColor(pal.Placeholder)),
		})
	}
	ui.Spans(spans).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.Width(style.Fill), style.MinWidth(0))
}

func splitUpdaterNotePrefix(text string) (prefix, rest string, ok bool) {
	if text == "" || strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
		return "", text, false
	}
	idx := -1
	sepLen := 0
	for i, r := range text {
		if r == '：' || r == ':' {
			if r == ':' && strings.HasPrefix(text[i:], "://") {
				return "", text, false
			}
			idx = i
			sepLen = utf8.RuneLen(r)
			break
		}
		if r == '\n' || r == '/' {
			return "", text, false
		}
	}
	if idx <= 0 {
		return "", text, false
	}
	head := strings.TrimSpace(text[:idx])
	runeLen := utf8.RuneCountInString(head)
	if runeLen < 1 || runeLen > 12 {
		return "", text, false
	}
	after := strings.TrimLeft(text[idx+sepLen:], " ")
	if after == "" {
		return "", text, false
	}
	sep := text[idx : idx+sepLen]
	if sep == ":" {
		sep = ": "
	}
	return head + sep, after, true
}

func (m *Manager) renderUpdaterFooter(

	snap updater.Snapshot,
	showEn bool,
	pal theme.Palette,
	uPal theme.UpdaterPalette,
) {
	c := ui.Current()
	switch snap.Status {
	case updater.StatusDownloading:
		ui.Row().Key("updater-footer-downloading").Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
			cancel := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
				ID:       "updater-abort-download",
				Label:    updaterTr(showEn, "取消下载", "Cancel Download"),
				Style:    internalui.ButtonGhost,
				Height:   theme.HeightLarge,
				PaddingX: theme.Space12,
			})
			cancel.OnClick(func() {
				if m.updaterPreview == nil && m.Updater != nil {
					m.Updater.CancelDownload()
					m.requestRedraw()
				}
			})
		})

	case updater.StatusInstalling:
		label := updaterTr(showEn, "正在保存笔记并重启…", "Saving notes and restarting…")
		track := ui.Box().Key("updater-progress-track").Style(style.Width(style.Fill), style.Height(theme.HeightLarge), style.Radius(theme.RadiusMD), style.Background(uPal.ProgressFill), style.Align(style.Center), style.Justify(style.Center)).Role(ui.RoleProgress).Label(label)
		track.Children(func() {
			ui.Text(label).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
				theme.WeightControl)), style.TextColor(pal.AccentText), style.SingleLine(true), style.Ellipsis("…"))
		})
		internalui.Probe(track, "updater-progress-track")

	case updater.StatusReady:
		ui.Row().Key("updater-footer-ready").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8)).Children(func() {
			m.renderUpdaterSourcePicker(snap, showEn, pal, uPal)
			ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true)).Children(func() {
				if snap.AllRoutesUnavailable() {
					fbBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-feedback",
						Label:    updaterTr(showEn, "反馈", "Feedback"),
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space10,
					})
					fbBtn.OnClick(func() {
						m.openUpdaterDiagnosticsFeedback(snap, showEn)
					})
				} else {
					laterBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-cancel",
						Label:    updaterTr(showEn, "稍后", "Later"),
						Style:    internalui.ButtonGhost,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space10,
					})
					laterBtn.OnClick(func() {
						m.CloseUpdater()
					})
				}
				submitBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
					ID:       "updater-submit",
					Label:    updaterTr(showEn, "重启并更新", "Restart & Update"),
					Style:    internalui.ButtonPrimary,
					Height:   theme.HeightLarge,
					PaddingX: theme.Space12,
				})
				submitBtn.OnClick(func() {
					if m.Updater != nil {
						m.Updater.InstallNow()
					}
				})
			})
		})

	case updater.StatusAvailable:
		ui.Row().Key("updater-footer-available").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8)).Children(func() {
			m.renderUpdaterSourcePicker(snap, showEn, pal, uPal)
			ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true)).Children(func() {
				if snap.AllRoutesUnavailable() {
					fbBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-feedback",
						Label:    updaterTr(showEn, "反馈", "Feedback"),
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space10,
					})
					fbBtn.OnClick(func() {
						m.openUpdaterDiagnosticsFeedback(snap, showEn)
					})
				} else {
					laterBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-cancel",
						Label:    updaterTr(showEn, "稍后", "Later"),
						Style:    internalui.ButtonGhost,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space10,
					})
					laterBtn.OnClick(func() {
						m.CloseUpdater()
					})
				}
				renderUpdaterAvailablePrimaryButton(m, snap, showEn)
			})
		})

	case updater.StatusError:
		ui.Row().Key("updater-footer-error").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8)).Children(func() {
			m.renderUpdaterSourcePicker(snap, showEn, pal, uPal)
			ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true)).Children(func() {
				if snap.AllRoutesUnavailable() {
					fbBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-feedback",
						Label:    updaterTr(showEn, "反馈问题", "Feedback"),
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space12,
					})
					fbBtn.OnClick(func() {
						m.openUpdaterDiagnosticsFeedback(snap, showEn)
					})
					retryBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-submit",
						Label:    updaterTr(showEn, "重试", "Retry"),
						Style:    internalui.ButtonPrimary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space12,
					})
					retryBtn.OnClick(func() {
						if m.Updater != nil {
							m.Updater.CheckAsync(true)
						}
					})
					return
				}
				if snap.LogPath != "" && (mygo.App.IsReady() || m.updaterPreview != nil) {
					logBtn := internalui.IconButton(icons.FileLog, internalui.IconButtonOptions{
						ID:           "updater-open-log",
						Label:        updaterTr(showEn, "查看日志", "View Log"),
						Tooltip:      updaterTr(showEn, "查看日志", "View Log"),
						TooltipAbove: true,
						Size:         theme.HeightLarge,
						IconSize:     theme.IconAction,
					})
					logBtn.OnClick(func() {
						if mygo.App.IsReady() {
							mygo.Shell.ShowItemInFolder(snap.LogPath)
						}
					})
				}
				if snap.ReleaseURL != "" {
					webBtn := internalui.IconButton(icons.LinkOpen, internalui.IconButtonOptions{
						ID:           "updater-open-web",
						Label:        updaterTr(showEn, "下载页", "Releases"),
						Tooltip:      updaterTr(showEn, "下载页", "Releases"),
						TooltipAbove: true,
						Size:         theme.HeightLarge,
						IconSize:     theme.IconAction,
					})
					webBtn.OnClick(func() {
						c.OpenURL(snap.ReleaseURL)
					})
				}
				retryBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
					ID:       "updater-submit",
					Label:    updaterTr(showEn, "重试", "Retry"),
					Style:    internalui.ButtonPrimary,
					Height:   theme.HeightLarge,
					PaddingX: theme.Space12,
				})
				retryBtn.OnClick(func() {
					if m.Updater != nil {
						m.Updater.CheckAsync(true)
					}
				})
			})
		})

	default:
		ui.Row().Key("updater-footer-idle").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8)).Children(func() {
			m.renderUpdaterSourcePicker(snap, showEn, pal, uPal)
			if snap.AllRoutesUnavailable() {
				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true)).Children(func() {
					fbBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-feedback",
						Label:    updaterTr(showEn, "反馈问题", "Feedback"),
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space12,
					})
					fbBtn.OnClick(func() {
						m.openUpdaterDiagnosticsFeedback(snap, showEn)
					})
					retryBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "updater-submit",
						Label:    updaterTr(showEn, "重试", "Retry"),
						Style:    internalui.ButtonPrimary,
						Height:   theme.HeightLarge,
						PaddingX: theme.Space12,
					})
					retryBtn.OnClick(func() {
						if m.Updater != nil {
							m.Updater.CheckAsync(true)
						}
					})
				})
				return
			}
			checking := snap.Status == updater.StatusChecking
			label := updaterTr(showEn, "检查更新", "Check Now")
			if checking {
				label = updaterTr(showEn, "正在检查…", "Checking…")
			}
			refIc := icons.Refresh
			var leading *icons.Icon
			if checking {
				leading = &refIc
			}
			btn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
				ID:       "updater-submit",
				Label:    label,
				Leading:  leading,
				Style:    internalui.ButtonPrimary,
				Height:   theme.HeightLarge,
				PaddingX: theme.Space12,
				Disabled: checking,
				Loading:  checking,
			})
			btn.OnClick(func() {
				if m.Updater != nil {
					m.Updater.CheckAsync(true)
				}
			})
		})
	}
}

func renderUpdaterAvailablePrimaryButton(m *Manager, snap updater.Snapshot, showEn bool) {
	c := ui.Current()
	if snap.PackageManaged {
		btn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
			ID:       "updater-submit",
			Label:    updaterTr(showEn, "前往下载页", "Open Releases"),
			Style:    internalui.ButtonPrimary,
			Height:   theme.HeightLarge,
			PaddingX: theme.Space12,
		})
		btn.OnClick(func() {
			if snap.ReleaseURL != "" {
				c.OpenURL(snap.ReleaseURL)
			}
		})
		return
	}
	if snap.DownloadPath != "" && !snap.InPlace {
		btn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
			ID:       "updater-submit",
			Label:    updaterTr(showEn, "查看安装包", "Show Installer"),
			Style:    internalui.ButtonPrimary,
			Height:   theme.HeightLarge,
			PaddingX: theme.Space12,
		})
		btn.OnClick(func() {
			if mygo.App.IsReady() {
				mygo.Shell.ShowItemInFolder(snap.DownloadPath)
			}
		})
		return
	}
	btn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
		ID:       "updater-submit",
		Label:    updaterTr(showEn, "下载更新", "Download Update"),
		Style:    internalui.ButtonPrimary,
		Height:   theme.HeightLarge,
		PaddingX: theme.Space12,
	})
	btn.OnClick(func() {
		if m.updaterPreview == nil {
			m.startUpdaterDownload()
		}
	})
}

func renderUpdaterDownloadProgress(snap updater.Snapshot, showEn bool, pal theme.Palette) {
	percent := fmt.Sprintf("%d%%", snap.Percent)
	sizes := formatMegabytes(snap.DownloadedBytes)
	if snap.TotalBytes > 0 {
		sizes += " / " + formatMegabytes(snap.TotalBytes)
	}
	speed, remaining := UpdaterDownloadRate(snap, showEn)
	ui.Column().Key("updater-download-details").Style(style.Width(style.Fill), style.Padding(0, theme.Space20, 0, theme.Space20), style.Gap(theme.Space8)).Children(func() {
		bar := internalui.ProgressBar("updater-progress-track", float32(snap.Percent), theme.Space6, false).Label(percent)
		internalui.Probe(bar, "updater-progress-track")
		ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space12), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space8), style.Align(style.Center), style.Wrap(true)).Children(func() {
				feats := strings.Join(append(theme.UIFontFeatures(), "tnum"), ",")
				ui.Text(sizes).Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.FontFeatures(feats))

				if speed != "" {
					internalui.SemanticTag(internalui.TagOptions{
						Label:   speed,
						Tone:    internalui.TagOutline,
						Mono:    true,
						Compact: true,
					})
				}
				if remaining != "" {
					ui.Text(remaining).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				}
			})
			ui.Text(percent).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
				theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true), style.NoShrink(true))
		})
	})
}

func (m *Manager) openUpdaterDiagnosticsFeedback(snap updater.Snapshot, showEn bool) {
	diag := updater.BuildDiagnosticsReport(snap, m.dataDir, showEn)
	m.CloseUpdater()
	m.OpenFeedbackForUpdater(diag)
}

func renderSignalBars(litBars int, litColor, offColor style.Color) {
	ui.Box().Style(style.Width(theme.UpdaterSignalBoxW), style.Height(theme.UpdaterSignalBoxH), style.NoShrink(true)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			heights := [3]float32{theme.UpdaterSignalBarH1, theme.UpdaterSignalBarH2, theme.UpdaterSignalBarH3}
			for i := 0; i < 3; i++ {
				col := offColor
				if i < litBars {
					col = litColor
				}
				bh := heights[i]
				bx := r.X + float32(i)*(theme.UpdaterSignalBarW+theme.UpdaterSignalBarGap)
				by := r.Y + r.H - bh
				p.Fill(ui.Rect{X: bx, Y: by, W: theme.UpdaterSignalBarW, H: bh}, col, 1)
			}
		})
}

func (m *Manager) renderUpdaterSourcePicker(

	snap updater.Snapshot,
	showEn bool,
	pal theme.Palette,
	uPal theme.UpdaterPalette,
) {
	srcLabel, modeBadge := updaterSourceDisplay(snap, showEn)
	effMs, effSt, effKind := updaterEffectiveHealth(snap)
	_, dotCol, badgeFG, badgeBG := updaterSignalStyle(effMs, effSt, pal, uPal)

	var badgeText string
	switch {
	case snap.RetestingTarget:
		badgeText = updaterTr(showEn, "复测…", "Retest…")
	case effSt == updater.ProbeProbing:
		badgeText = updaterTr(showEn, "测速…", "Probe…")
	case effSt == updater.ProbeFailed:
		if effKind == "timeout" {
			badgeText = updaterTr(showEn, "超时", "Timeout")
		} else {
			badgeText = updaterTr(showEn, "不可用", "Offline")
		}
	case effMs > 0:
		badgeText = fmt.Sprintf("%d ms", effMs)
	}

	open := m.updaterSourceMenu.Open
	btnLabel := srcLabel
	if modeBadge != "" {
		btnLabel += " " + modeBadge
	}
	btn := ui.ButtonBase().Key("updater-source-btn").
		Style(style.Height(theme.HeightLarge), style.Padding(0, theme.Space8, 0, theme.Space10), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer), style.MinWidth(0), style.Shrink(1)).Label(btnLabel)
	fg := pal.Text
	bg := style.Transparent
	if open {
		bg = pal.Hover
	}
	if theme.GlassShellEnabled() {
		internalui.GlassControlSurface(btn, false, false, open)
	} else {
		internalui.AnimateSurfaceColors(btn, bg, style.Transparent, false)
		btn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
	}
	internalui.TactileButton(btn, false, false, false)
	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		m.updaterSourceMenu.TriggerRect = r
		if internalui.IsProbeEnabled() {
			internalui.RecordBounds("updater-source-btn", r)
		}
	})
	btn.Children(func() {
		ui.Box().Style(style.Width(theme.UpdaterBadgeDotSize), style.Height(theme.UpdaterBadgeDotSize), style.Radius(theme.RadiusPill), style.Background(dotCol), style.NoShrink(true))
		ui.Text(srcLabel).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
			theme.WeightControl)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
		if modeBadge != "" {
			internalui.SemanticTag(internalui.TagOptions{
				Label:   modeBadge,
				Tone:    internalui.TagAccent,
				Pill:    true,
				Compact: true,
			})
		}
		if badgeText != "" {
			ui.Box().Style(style.Padding(theme.Space2, theme.Space6), style.Radius(theme.RadiusBadge), style.Background(badgeBG), style.NoShrink(true)).Children(func() {
				ui.Text(badgeText).Style(style.Font("monospace"), style.FontSize(theme.FontMicro), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
					theme.WeightMono)), style.TextColor(badgeFG), style.SingleLine(true))
			})
		}
		chev := icons.ChevronUp
		if open {
			chev = icons.ChevronDown
		}
		icons.Draw(chev, theme.IconMicro, pal.MinimalIconColors(pal.Accent))
	})
	btn.OnClick(func() {
		nextOpen := !m.updaterSourceMenu.Open
		m.updaterSourceMenu.Open = nextOpen
		m.updaterSourceMenu.Cursor = -1
		if nextOpen && m.updaterPreview == nil && m.Updater != nil {
			m.Updater.ProbeAllAsync()
		}
		m.requestRedraw()
	})

	m.renderUpdaterSourcePopover(snap, showEn, pal, uPal)
}

func (m *Manager) renderUpdaterSourcePopover(

	snap updater.Snapshot,
	showEn bool,
	pal theme.Palette,
	uPal theme.UpdaterPalette,
) {
	c := ui.Current()
	st := &m.updaterSourceMenu
	if !st.Open || st.TriggerRect.W <= 0 || st.TriggerRect.H <= 0 {
		return
	}
	winW, winH := internalui.WindowSize(c)
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}
	popW := min(theme.UpdaterSourceMenuWidth, max(winW-theme.Space16, 160))
	allUnavailable := snap.AllRoutesUnavailable()

	// Exact deterministic height keeps bottom edge cleanly anchored above TriggerRect.
	estH := 2 + theme.Space6*2 + theme.UpdaterSourcePopoverHeader + theme.UpdaterSourceAutoCardH +
		1 + theme.UpdaterSourceChannelRowH*2 + theme.Space4*4
	if allUnavailable {
		estH += theme.UpdaterSourceErrorCardH + theme.Space4
	}

	spec := internalui.PlaceAbove(st.TriggerRect).
		WithAlignX(internalui.AlignX{Kind: internalui.AlignLeft}).
		WithGap(theme.Space6).
		WithMargin(theme.Space8).
		WithReserveHeight(estH)
	maxH := internalui.MaxHeightForSpec(spec, winW, winH, estH+theme.Space16)
	pl := internalui.ResolvePlacement(spec, popW, min(estH, maxH), winW, winH)

	mirrorMs, mirrorSt, mirrorKind := updaterChannelHealth(snap, updater.ChannelMirror)
	githubMs, githubSt, githubKind := updaterChannelHealth(snap, updater.ChannelGitHub)
	anyProbing := snap.ProbingChannels || mirrorSt == updater.ProbeProbing || githubSt == updater.ProbeProbing

	bestCh := ""
	switch {
	case mirrorSt == updater.ProbeOK && githubSt == updater.ProbeOK:
		if githubMs < mirrorMs {
			bestCh = updater.ChannelGitHub
		} else {
			bestCh = updater.ChannelMirror
		}
	case mirrorSt == updater.ProbeOK:
		bestCh = updater.ChannelMirror
	case githubSt == updater.ProbeOK:
		bestCh = updater.ChannelGitHub
	}

	applySourceMode := func(mode updater.SourceMode) {
		st.Open = false
		if m.updaterPreview != nil {
			m.updaterPreview.SourceMode = mode
		} else if m.Updater != nil {
			m.Updater.SelectSourceAndRetest(mode)
		} else {
			m.mutateState(func(s *model.AppState) {
				s.UpdateSource = string(mode)
			})
		}
		m.requestRedraw()
	}

	ui.Overlay(func() {
		backdrop := ui.Box().Key("updater-source-menu-select-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
		backdrop.OnClick(func() {
			st.Open = false
			m.requestRedraw()
		})
		backdrop.OverlayShortcut(0, ui.KeyEscape, func() {
			st.Open = false
			m.requestRedraw()
		})

		panel := internalui.MenuSurface(
			ui.Column().Key("updater-source-menu-menu").
				Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y), style.Width(popW), style.MaxHeight(maxH), style.Padding(theme.Space6), style.Gap(theme.Space4)),
		)
		internalui.ApplyPlacementMotion(panel, pl)
		internalui.Probe(panel, "updater-source-menu-menu")

		panel.Children(func() {
			// 1. Popover Header: "下载线路" + "重测" button (stays open).
			ui.Row().Key("updater-source-popover-header").Style(style.Width(style.Fill), style.Height(theme.UpdaterSourcePopoverHeader), style.Padding(0, theme.Space6, 0, theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text(updaterTr(showEn, "下载线路", "Route")).
					Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
						theme.WeightTitle)), style.TextColor(pal.TextSecondary), style.SingleLine(true))

				reprobeBtn := ui.ButtonBase().Key("updater-source-reprobe").
					Style(style.Height(theme.UpdaterSourcePopoverHeader), style.Padding(0, theme.Space6, 0, theme.Space6), style.Gap(theme.Space4), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).Label(updaterTr(showEn, "重新测速", "Retest"))
				rFG := pal.TextSecondary
				if theme.GlassShellEnabled() {
					internalui.GlassControlSurface(reprobeBtn, false, false, anyProbing)
				} else {
					internalui.AnimateSurfaceColors(reprobeBtn, style.Transparent, style.Transparent, false)
					reprobeBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
				}
				reprobeBtn.Children(func() {
					if anyProbing {
						ui.Spinner().Style(style.FontSize(theme.IconMicro), style.TextColor(pal.Accent))
					} else {
						icons.DrawAnimated(icons.Refresh, theme.IconMicro, pal.MinimalIconColors(rFG), false)
					}
					ui.Text(updaterTr(showEn, "重测", "Retest")).
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(rFG), style.SingleLine(true))
				})
				internalui.Probe(reprobeBtn, "updater-source-reprobe")
				reprobeBtn.OnClick(func() {
					if m.updaterPreview == nil && m.Updater != nil {
						m.Updater.ProbeAllAsync()
					}
					m.requestRedraw()
				})
			})

			// 2. Smart Auto 2-line Card.
			isAuto := snap.SourceMode == updater.SourceAuto
			autoSub := updaterTr(showEn, "自动择优", "Fastest route")
			autoSubCol := pal.TextSecondary
			switch {
			case anyProbing:
				autoSub = updaterTr(showEn, "择优中…", "Probing…")
			case allUnavailable:
				if mirrorKind == "timeout" && githubKind == "timeout" {
					autoSub = updaterTr(showEn, "全部超时", "All timed out")
				} else {
					autoSub = updaterTr(showEn, "全部不可用", "All offline")
				}
				autoSubCol = uPal.BadgeDangerFG
			case bestCh == updater.ChannelMirror:
				autoSub = updaterTr(showEn, "优选 国内镜像", "Using CN Mirror")
			case bestCh == updater.ChannelGitHub:
				autoSub = updaterTr(showEn, "优选 GitHub", "Using GitHub")
			}

			autoBtn := ui.ButtonBase().Key("updater-src-auto").
				Style(style.Width(style.Fill), style.Height(theme.UpdaterSourceAutoCardH), style.Padding(theme.Space8, theme.Space10), style.Gap(theme.Space8), style.Align(style.Start), style.Radius(theme.RadiusLG), style.Cursor(style.CursorPointer)).
				Label(updaterTr(showEn, "智能自动", "Smart Auto"))
			aBG := style.Transparent
			aBD := style.Transparent
			hasABD := false
			if isAuto {
				aBG = pal.Selected
				if !allUnavailable {
					aBD = pal.Accent
					hasABD = true
				}
			}
			if theme.GlassShellEnabled() {
				internalui.GlassListRowSurface(autoBtn, isAuto, false)
			} else {
				internalui.AnimateSurfaceColors(autoBtn, aBG, aBD, hasABD)
				if !isAuto {
					autoBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
				}
			}
			internalui.Probe(autoBtn, "updater-src-auto")
			autoBtn.Children(func() {
				zapColors := pal.LitDuoIconColors(pal.Accent)
				if allUnavailable {
					zapColors = pal.TintedIconColors(uPal.BadgeDangerFG)
				}
				ui.Box().Style(style.Width(theme.IconAction), style.Height(theme.LineBody), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					icons.Draw(icons.Zap, theme.IconInline, zapColors)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space2)).Children(func() {
					ui.Text(updaterTr(showEn, "智能自动", "Smart Auto")).
						Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
							theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true), style.Ellipsis("…"))
					ui.Text(autoSub).
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(autoSubCol), style.SingleLine(true), style.Ellipsis("…"))
				})
				ui.Box().Style(style.Width(theme.IconAction), style.Height(theme.LineBody), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					if isAuto {
						icons.Draw(icons.Check, theme.IconInline, pal.MinimalIconColors(pal.Accent))
					}
				})
			})
			autoBtn.OnClick(func() {
				applySourceMode(updater.SourceAuto)
			})

			// 3. Divider.
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(pal.Hairline))

			// 4. Physical route rows: CN Mirror & GitHub.
			routes := []struct {
				id      string
				mode    updater.SourceMode
				channel string
				label   string
				ms      int64
				st      updater.ProbeStatus
				errKind string
			}{
				{
					id:      "updater-src-mirror",
					mode:    updater.SourceMirror,
					channel: updater.ChannelMirror,
					label:   updaterTr(showEn, "国内镜像", "CN Mirror"),
					ms:      mirrorMs,
					st:      mirrorSt,
					errKind: mirrorKind,
				},
				{
					id:      "updater-src-github",
					mode:    updater.SourceGitHub,
					channel: updater.ChannelGitHub,
					label:   "GitHub",
					ms:      githubMs,
					st:      githubSt,
					errKind: githubKind,
				},
			}

			for _, r := range routes {
				route := r
				checked := snap.SourceMode == route.mode
				bars, barCol, rowFG, _ := updaterSignalStyle(route.ms, route.st, pal, uPal)
				if route.st == updater.ProbeProbing || route.st == updater.ProbeIdle {
					rowFG = pal.Placeholder
				}
				var msText string
				switch route.st {
				case updater.ProbeProbing:
					msText = updaterTr(showEn, "测速中…", "Probing…")
				case updater.ProbeOK:
					if route.ms > 0 {
						msText = fmt.Sprintf("%d ms", route.ms)
					} else {
						msText = "--"
					}
				case updater.ProbeFailed:
					if route.errKind == "timeout" {
						msText = updaterTr(showEn, "超时", "Timeout")
					} else {
						msText = updaterTr(showEn, "不可用", "Offline")
					}
				default:
					msText = "--"
				}

				rowBtn := ui.ButtonBase().Key(route.id).
					Style(style.Width(style.Fill), style.Height(theme.UpdaterSourceChannelRowH), style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space8), style.Align(style.Center), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer)).Label(route.label)
				if theme.GlassShellEnabled() {
					internalui.GlassListRowSurface(rowBtn, checked, false)
				} else {
					internalui.AnimateSurfaceColors(rowBtn, style.Transparent, style.Transparent, false)
					rowBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
				}
				internalui.Probe(rowBtn, route.id)
				rowBtn.Children(func() {
					renderSignalBars(bars, barCol, uPal.SignalBarOff)
					ui.Text(route.label).
						Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
							theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
					if !anyProbing && bestCh == route.channel && route.st == updater.ProbeOK {
						ui.Box().Style(style.Padding(0, theme.Space6), style.Radius(theme.RadiusXS), style.Background(uPal.BadgeGoodBG), style.NoShrink(true)).Children(func() {
							ui.Text(updaterTr(showEn, "最快", "Fastest")).
								Style(style.FontSize(theme.FontMicro), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
									theme.WeightTitle)), style.TextColor(uPal.BadgeGoodFG), style.SingleLine(true))
						})
					}
					ui.Box().Style(style.Grow(1), style.MinWidth(0))
					ui.Text(msText).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(rowFG), style.SingleLine(true), style.NoShrink(true))
					ui.Box().Style(style.Width(theme.IconAction), style.Height(theme.IconAction), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
						if checked {
							icons.Draw(icons.Check, theme.IconInline, pal.MinimalIconColors(pal.Accent))
						}
					})
				})
				rowBtn.OnClick(func() {
					applySourceMode(route.mode)
				})
			}

			// 5. All 3 routes unavailable inline banner inside popover.
			if allUnavailable {
				ui.Row().Key("updater-popover-error-card").
					Style(style.Width(style.Fill), style.Height(theme.UpdaterSourceErrorCardH), style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Radius(theme.RadiusLG), style.Background(uPal.BadgeDangerBG), style.BorderWidth(1), style.BorderColor(uPal.BadgeDangerBorder)).Children(func() {
					ui.Text(updaterTr(showEn, "线路均不可用", "All routes offline")).
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
							theme.WeightTitle)), style.TextColor(uPal.BadgeDangerFG), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))

					fbBtn := ui.ButtonBase().Key("updater-popover-feedback").
						Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space10, 0, theme.Space10), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(uPal.BadgeDangerBorder), style.NoShrink(true)).Label(updaterTr(showEn, "反馈", "Feedback"))
					if theme.GlassShellEnabled() {
						internalui.GlassControlSurface(fbBtn, false, false, false)
					} else {
						fbBtn.Style(style.Background(pal.Paper), style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
					}
					fbBtn.Children(func() {
						ui.Text(updaterTr(showEn, "反馈", "Feedback")).
							Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
								theme.WeightTitle)), style.TextColor(uPal.BadgeDangerFG), style.SingleLine(true))
					})
					internalui.Probe(fbBtn, "updater-popover-feedback")
					fbBtn.OnClick(func() {
						st.Open = false
						m.openUpdaterDiagnosticsFeedback(snap, showEn)
					})
				})
			}
		})
	})
}
