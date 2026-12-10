package pluginui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"block/internal/editor"
	"block/internal/icons"
	"block/internal/markdown"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"block/internal/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	storeDetailTabReadme    = "readme"
	storeDetailTabChangelog = "changelog"
)

type changelogResult struct {
	doc    plugins.PluginChangelog
	blocks *model.Doc
	err    error
}

func (ctrl *Controller) loadStoreChangelog(preview *storeReadmePreview, entry plugins.StoreAppEntry, installed plugins.InstalledApp) {
	if preview == nil || ctrl.sup == nil || ctrl.sup.Store() == nil {
		return
	}
	preview.changelogMu.Lock()
	if preview.changelogCancel != nil {
		preview.changelogCancel()
		preview.changelogCancel = nil
	}
	ctx, cancel := context.WithCancel(preview.ctx)
	ch := make(chan changelogResult, 1)
	preview.changelogCancel = cancel
	preview.changelogPending = ch
	preview.changelogLoaded = true
	preview.changelogErr = nil
	preview.changelogDark = theme.IsDark()
	// Seed immediately from inline index changelog so switching tabs feels instant.
	if len(preview.changelogDoc.Releases) == 0 && len(entry.Changelog) > 0 {
		releases := make([]plugins.PluginReleaseEntry, len(entry.Changelog))
		copy(releases, entry.Changelog)
		preview.changelogDoc = plugins.PluginChangelog{
			ID:            entry.ID,
			Repo:          entry.Repo,
			UpdatedAt:     entry.UpdatedAt,
			LatestVersion: releases[0].Version,
			ChangelogURL:  entry.ChangelogURL,
			Releases:      releases,
			Source:        "index",
		}
	}
	preview.changelogMu.Unlock()

	store := ctrl.sup.Store()
	locale := ctrl.sup.Locale()
	dark := theme.IsDark()
	go func() {
		reqCtx, stop := context.WithTimeout(ctx, 10*time.Second)
		defer stop()
		doc, err := store.ReadPluginChangelog(reqCtx, entry, installed, locale)
		reply := changelogResult{doc: doc, err: err}
		if err == nil && len(doc.Releases) == 0 && strings.TrimSpace(doc.Markdown) != "" && ctx.Err() == nil {
			reply.blocks = parseReadmeBlocks(doc.Markdown, dark)
		}
		ch <- reply
		if ctx.Err() == nil {
			ctrl.sup.NotifyRedraw()
		}
	}()
}

func (ctrl *Controller) pollStoreChangelog(preview *storeReadmePreview) {
	if preview == nil {
		return
	}
	preview.changelogMu.Lock()
	ch := preview.changelogPending
	preview.changelogMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case res := <-ch:
		preview.changelogMu.Lock()
		if preview.changelogPending == ch {
			preview.changelogPending = nil
			if res.err == nil {
				preview.changelogDoc = res.doc
				preview.changelogErr = nil
				if preview.changelogEditor != nil {
					preview.changelogEditor.ClosePreview()
					preview.changelogEditor = nil
				}
				if res.blocks != nil {
					preview.changelogEditor = editor.NewReadOnlyPreview(res.blocks, markdown.NewCodec(), nil)
				}
			} else if len(preview.changelogDoc.Releases) == 0 {
				preview.changelogErr = res.err
			}
		}
		preview.changelogMu.Unlock()
	default:
	}
}

func renderStoreDetailTabs(

	ctrl *Controller,
	preview *storeReadmePreview,
	entry plugins.StoreAppEntry,
	installed plugins.InstalledApp,
) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	activeTab := preview.activeTab
	if activeTab == "" {
		activeTab = storeDetailTabReadme
	}

	type tabSpec struct {
		id    string
		label string
	}
	tabs := []tabSpec{
		{id: storeDetailTabReadme, label: theme.Tr("说明", "Overview")},
		{id: storeDetailTabChangelog, label: theme.Tr("更新日志", "Changelog")},
	}

	ui.Column().Key("app-store-detail-tabs-wrap").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space12)).Children(func() {
		ui.Row().Key("app-store-detail-tabs").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space4), s.Align(s.Center)).Children(func() {
			for _, t := range tabs {
				tab := t
				active := activeTab == tab.id
				btnID := "app-store-detail-tab-" + tab.id
				btn := ui.ButtonBase().Key(btnID).
					Style(s.Height(theme.HeightControl), s.Padding(0, theme.Space12, 0, theme.Space12), s.Gap(theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer), s.NoShrink(true)).Label(tab.label)
				if glassShell {
					bui.GlassControlSurface(btn, false, false, active)
				} else if active {
					btn.Style(s.Background(pal.Selected), s.BorderWidth(1), s.BorderColor(pal.SelectedBorder))
				} else {
					btn.Style(
						s.BorderWidth(1), s.BorderColor(s.Transparent),
						s.Hover(s.Background(pal.Hover), s.BorderColor(s.Transparent)),
						s.Pressed(s.Background(pal.Selected), s.BorderColor(s.Transparent)),
					)
				}
				bui.TactileCard(btn, false, false, active, false)
				btn.Children(func() {
					lblColor := pal.TextSecondary
					if active {
						lblColor = pal.Text
					}
					ui.Text(tab.label).
						Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
							theme.WeightControl)), s.TextColor(lblColor), s.SingleLine(true))
				})
				btn.OnClick(func() {
					preview.activeTab = tab.id
					if tab.id == storeDetailTabChangelog {
						preview.changelogMu.Lock()
						loaded := preview.changelogLoaded
						preview.changelogMu.Unlock()
						if !loaded {
							ctrl.loadStoreChangelog(preview, entry, installed)
						}
					}
					bui.Invalidate()
				})
			}
		})
		if !glassShell {
			// TODO(mygo 1.0): .Background(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Hairline))
		}
	})
}

func renderStoreDetailChangelog(

	ctrl *Controller,
	preview *storeReadmePreview,
	entry plugins.StoreAppEntry,
	installed plugins.InstalledApp,
	isInstalled bool,
	locale string,
	width float32,
) {
	pal := theme.Ocean()
	uPal := pal.UpdaterColors()
	showEn := readmeLocaleKey(locale) == "en"

	preview.changelogMu.Lock()
	pending := preview.changelogPending != nil
	doc := preview.changelogDoc
	loadErr := preview.changelogErr
	mdEditor := preview.changelogEditor
	preview.changelogMu.Unlock()

	groupGap := theme.Space12
	if theme.GlassShellEnabled() {
		groupGap = theme.GlassGroupGap
	}
	ui.Column().Key("app-store-detail-changelog").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(groupGap)).Children(func() {
		if len(doc.Releases) > 0 {
			installedVer := ""
			if isInstalled {
				installedVer = strings.TrimPrefix(strings.TrimSpace(installed.Manifest.Version), "v")
			}
			for i, rel := range doc.Releases {
				renderStoreChangelogCard(rel, i == 0, installedVer, showEn, pal, uPal)
			}
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if mdEditor != nil {
			ui.Column().Key("app-store-detail-changelog-md").Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				mdEditor.Render(width, true)
			})
			return
		}
		if pending {
			renderStoreChangelogSkeleton()
			return
		}

		msg := theme.Tr("更新日志加载失败", "Could not load changelog")
		failed := true
		if loadErr == nil || errors.Is(loadErr, plugins.ErrChangelogUnavailable) {
			msg = theme.Tr("这个应用还没有更新日志", "This app has no changelog yet")
			failed = false
		}
		ui.Row().Style(s.Gap(theme.Space12), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(msg).Role(ui.RoleStatus).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary))
			if failed {
				refIc := icons.Refresh
				retry := bui.ActionButton("app-store-changelog-retry", theme.Tr("重试", "Retry"), &refIc, bui.ButtonSecondary, false)
				retry.OnClick(func() {
					ctrl.loadStoreChangelog(preview, entry, installed)
				})
			}
		})
	})
}

func renderStoreChangelogCard(

	rel plugins.PluginReleaseEntry,
	isLatest bool,
	installedVer string,
	showEn bool,
	pal theme.Palette,
	uPal theme.UpdaterPalette,
) {
	c := ui.Current()
	ver := strings.TrimPrefix(strings.TrimSpace(rel.Version), "v")
	isCurrent := installedVer != "" && ver == installedVer
	notes := rel.NotesForLanguage(showEn)

	card := ui.Column().Key("store-changelog-ver-"+ver).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space10))
	if theme.GlassShellEnabled() {
		card.Style(s.Padding(theme.GlassGroupPadY, theme.GlassGroupPadX))
		bui.GroupCardSurface(card)
	} else {
		card.Style(s.Padding(theme.Space12, theme.Space16), s.Radius(theme.RadiusLG), s.Background(pal.Card), s.BorderWidth(1), s.BorderColor(pal.Hairline))
	}
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Space8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Space8), s.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("v"+ver).Style(s.Font("monospace"), s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
					theme.WeightMono)), s.TextColor(pal.Text), s.SingleLine(true))
				if isLatest {
					// TODO(mygo 1.0): .Background(uPal.VersionPillBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Height(theme.HeightMicro), s.Padding(0, theme.Space6, 0, theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusXS), s.Background(uPal.VersionPillBG), s.NoShrink(true)).Children(func() {
						// TODO(mygo 1.0): .TextColor(uPal.VersionPillFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(theme.Tr("最新", "Latest")).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(
							theme.WeightControl)), s.TextColor(uPal.VersionPillFG), s.SingleLine(true))
					})
				}
				if isCurrent {
					// TODO(mygo 1.0): .Background(pal.Shell) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Height(theme.HeightMicro), s.Padding(0, theme.Space6, 0, theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusXS), s.Background(pal.Shell), s.BorderWidth(1), s.BorderColor(pal.Hairline), s.NoShrink(true)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(theme.Tr("当前版本", "Installed")).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.SingleLine(true))
					})
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Space8), s.NoShrink(true)).Children(func() {
				if d := updater.ShortDate(rel.PublishedAt); d != "" {
					// TODO(mygo 1.0): .TextColor(pal.Placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(d).Style(s.Font("monospace"), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.Placeholder), s.SingleLine(true))
				}
				if linkURL := strings.TrimSpace(rel.HTMLURL); linkURL != "" {
					openBtn := bui.IconButton(icons.TbLink, bui.IconButtonOptions{
						ID:       "store-changelog-open-" + ver,
						Size:     theme.HeightMicro,
						IconSize: theme.IconMicro,
						Radius:   theme.RadiusXS,
						Tooltip:  theme.Tr("查看发布页", "Open Release"),
						Variant:  bui.IconPlain,
					})
					openBtn.OnClick(func() {
						c.OpenURL(linkURL)
					})
				}
			})
		})

		if hl := strings.TrimSpace(notes.Highlights); hl != "" {
			// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(hl).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
				theme.WeightControl)), s.TextColor(pal.Text))
		}

		type sectionGroup struct {
			id    string
			title string
			fg    s.Color
			bg    s.Color
			items []string
		}
		groups := []sectionGroup{
			{id: "new", title: theme.Tr("新增功能", "Features"), fg: uPal.CategoryNewFG, bg: uPal.CategoryNewBG, items: notes.New},
			{id: "imp", title: theme.Tr("体验优化", "Improvements"), fg: uPal.CategoryImpFG, bg: uPal.CategoryImpBG, items: notes.Improvements},
			{id: "fix", title: theme.Tr("问题修复", "Fixes"), fg: uPal.CategoryFixFG, bg: uPal.CategoryFixBG, items: notes.Fixes},
			{id: "other", title: theme.Tr("其他改动", "Other"), fg: pal.TextSecondary, bg: pal.Shell, items: notes.Other},
		}
		nonEmptyCount := 0
		onlyOther := false
		for _, g := range groups {
			if len(g.items) > 0 {
				nonEmptyCount++
				onlyOther = g.id == "other"
			}
		}

		if nonEmptyCount == 0 {
			if body := strings.TrimSpace(rel.Body); body != "" {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(body).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary))
			} else if strings.TrimSpace(notes.Highlights) == "" {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(theme.Tr("常规稳定性与维护更新。", "Routine stability and maintenance update.")).
					Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary))
			}
			return
		}

		if nonEmptyCount == 1 && onlyOther {
			renderStoreChangelogBullets(ver+"-other", notes.Other, pal)
			return
		}

		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space10)).Children(func() {
			for _, g := range groups {
				if len(g.items) == 0 {
					continue
				}
				grp := g
				ui.Column().Key("store-cl-sec-"+ver+"-"+grp.id).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6)).Children(func() {
					// TODO(mygo 1.0): .Background(grp.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Height(theme.HeightMicro), s.Padding(0, theme.Space8, 0, theme.Space8), s.Align(s.Center), s.Radius(theme.RadiusSM), s.Background(grp.bg), s.NoShrink(true)).Children(func() {
						// TODO(mygo 1.0): .TextColor(grp.fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(grp.title).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(
							theme.WeightControl)), s.TextColor(grp.fg), s.SingleLine(true))
					})
					renderStoreChangelogBullets(ver+"-"+grp.id, grp.items, pal)
				})
			}
		})
	})
}

func renderStoreChangelogBullets(keyPrefix string, items []string, pal theme.Palette) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6)).Children(func() {
		for i, line := range items {
			text := line
			ui.Row().Key(fmt.Sprintf("store-cl-%s-%d", keyPrefix, i)).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space8), s.Align(s.Start)).Children(func() {
				ui.Box().Style(s.Width(theme.UpdaterBulletBoxWidth), s.Height(theme.LineBody), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .Background(pal.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(theme.UpdaterBulletDotSize), s.Height(theme.UpdaterBulletDotSize), s.Radius(theme.RadiusPill), s.Background(pal.Accent))
				})
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0))
			})
		}
	})
}

func renderStoreChangelogSkeleton() {
	pal := theme.Ocean()
	baseCol := pal.Selected
	bar := func(pct, h float32) {
		b := ui.Box().Style(s.Width(s.Percent(pct)), s.Height(h), s.Radius(theme.RadiusXS))
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			alpha := float32(0.75)
			if !p.Preferences().ReduceMotion {
				phase := float64(p.Now().UnixNano()%int64(storeReadmeSkeletonPeriod)) / float64(storeReadmeSkeletonPeriod)
				alpha = float32(0.55 + 0.45*(0.5+0.5*math.Cos(2*math.Pi*phase)))
				p.AnimationFrameRate(60)
			}
			p.Fill(r, baseCol.Alpha(alpha), theme.RadiusXS)
		})
	}
	ui.Column().Key("app-store-changelog-skeleton").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space12)).Role(ui.RoleStatus).Label(theme.Tr("正在加载更新日志…", "Loading changelog…")).Children(func() {
		for i := range 3 {
			skel := ui.Column().Key(fmt.Sprintf("app-store-changelog-skel-%d", i)).Style(s.Width(s.Fill), s.Gap(theme.Space10))
			if theme.GlassShellEnabled() {
				skel.Style(s.Padding(theme.GlassGroupPadY, theme.GlassGroupPadX))
				bui.GroupCardSurface(skel)
			} else {
				skel.Style(s.Padding(theme.Space12, theme.Space16), s.Radius(theme.RadiusLG), s.Background(pal.Card), s.BorderWidth(1), s.BorderColor(pal.Hairline))
			}
			skel.Children(func() {
				bar(24, theme.StoreSkeletonLineH)
				bar(82, theme.StoreSkeletonLineH)
				bar(64, theme.StoreSkeletonLineH)
			})
		}
	})
}
