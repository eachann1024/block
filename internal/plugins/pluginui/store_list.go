package pluginui

import (
	"math"
	"strconv"
	"strings"

	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// App Store listing. When ordered by downloads, each plugin carries its rank.

const (
	storeRankWidth   float32 = 18
	storeRankTopN            = 3
	storeRowPadY             = theme.Space10
	storeRowPadX             = theme.Space12
	storeListPad             = theme.Space4
	storeSkeletonRow         = 6
)

func storeListFrame(id string) ui.Element {
	if theme.GlassShellEnabled() {
		return ui.Column().Key(id).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.GlassGroupGap))
	}
	return ui.Column().Key(id).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(storeListPad), s.Radius(theme.RadiusXL), s.Background(theme.Ocean().StoreCard().BG))
}

func storeRowDivider(ranked bool) {
	// Borderless layout: row spacing replaces hairline dividers.
	c := ui.Current()
	_ = c
	_ = ranked
}

func renderStoreList(

	ctrl *Controller,
	list []storeCard,
	ranked bool,
	locale, installingID string,
	onSelectTab func(nextTab string),
) {
	query := strings.TrimSpace(ctrl.storeQuery)
	storeListFrame("app-store-list").Children(func() {
		for i, card := range list {
			if i > 0 {
				storeRowDivider(ranked)
			}
			rank := 0
			if ranked {
				rank = i + 1
			}
			renderStoreRow(ctrl, card, rank, query, locale, installingID, onSelectTab)
		}
	})
}

func renderStoreRow(
	ctrl *Controller,
	card storeCard,
	rank int,
	query, locale, installingID string,
	onSelectTab func(nextTab string),
) {
	pal := theme.Ocean()
	sc := pal.StoreCard()
	entry := card.entry
	name := entry.Name.Resolve(locale)
	busy := ctrl.sup.IsInstalling(entry.ID)
	hasSettings := card.isInstalled && card.installed.Manifest.HasSettingsPage() && entry.ID != plugins.DiagnosticsPluginID

	id := "app-store-card-" + entry.ID
	row := ui.ButtonBase().Key(id).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(storeRowPadY, storeRowPadX), s.Gap(theme.Space12), s.Align(s.Center), s.Radius(theme.RadiusLG), s.Cursor(s.CursorPointer)).Label(name)
	glassShell := theme.GlassShellEnabled()
	rowBG, hoverBG, iconRadius := sc.BG, sc.HoverBG, theme.RadiusLG
	if glassShell {
		bui.GroupCardSurface(row)
		g := pal.Glass(false)
		rowBG = g.SettingsCardBG
		hoverBG = g.MenuHoverBG.Over(rowBG)
		iconRadius = theme.RadiusMenuG - theme.Space6
	}
	bui.AnimateSurfaceColors(row, rowBG, s.Transparent, false)
	row.Style(s.Hover(s.Background(hoverBG)), s.Pressed(s.Background(hoverBG)))
	bui.TactileCard(row, false, false, false, false)

	iconBG, iconBorder := sc.IconBG, sc.IconBorder
	iconColors := pal.DuoIconColors(pal.Text)
	if card.source == storeSourceOfficial {
		iconBG, iconBorder = sc.OfficialIconBG, sc.OfficialIconBorder
		iconColors = pal.DuoIconColors(pal.Accent)
	}

	row.Children(func() {
		if rank > 0 {
			rankColor := pal.Placeholder
			if rank <= storeRankTopN {
				rankColor = pal.Text
			}
			ui.Text(strconv.Itoa(rank)).Style(s.Width(storeRankWidth), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
				theme.WeightTitle)), s.TextColor(rankColor), s.SingleLine(true))
		}
		renderStorePluginIcon(
			ctrl, entry,
			theme.StoreIconBoxSize, theme.StoreIconGlyphSize, iconRadius,
			iconBG, iconBorder, iconColors, false,
		)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space2)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6), s.Align(s.Center)).Children(func() {
				var marks [][2]int
				if query != "" {
					marks = fuzzy.HighlightRanges(name, query)
				}
				bui.HighlightedText(name, marks, theme.FontBody, theme.WeightTitle, pal.Text, pal.SearchHighlight).
					Style(s.FixedLineHeight(theme.LineBody), s.MinWidth(0), s.Shrink(1))
				if storeAppIsBeta(entry, card.installed, card.isInstalled) {
					bui.BetaBadge(true)
				}
				if card.installed.NeedsUpdate {
					renderPluginUpdateRequired()
				}
			})
			if summary := strings.TrimSpace(entry.Summary.Resolve(locale)); summary != "" {
				ui.Text(summary).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			}
			renderStoreRowMeta(card, locale, rowBG)
		})
		renderStoreCardAction(ctrl, card, busy, hasSettings, installingID, onSelectTab)
	})
	row.OnClick(func() {
		ctrl.closeStoreMenus()
		ctrl.openStoreReadme(entry, card.installed)
		bui.Invalidate()
	})
}

// renderStoreRowMeta renders source/author, category tag, and download count.
func renderStoreRowMeta(card storeCard, locale string, fadeBG s.Color) {
	pal := theme.Ocean()
	catLabel := plugins.CategoryLabel(card.entry.EffectiveCategory(), locale)
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(theme.KeycapHeight), s.Gap(theme.Space6), s.Align(s.Center)).Children(func() {
		renderStoreSource(card.entry.Author, card.source, fadeBG)
		if catLabel != "" {
			bui.SemanticTag(bui.TagOptions{
				Label:   catLabel,
				Tone:    bui.TagNeutral,
				Compact: true,
			})
		}
		ui.Row().Style(s.Gap(theme.Space4), s.Margin(0, 0, 0, theme.Space4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			icons.Draw(icons.Download, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
			ui.Text(formatDownloadCount(card.downloads)).Style(s.Font("monospace"), s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.FontFeatures(strings.Join(append(theme.UIFontFeatures(), "tnum"), ",")))
		})
	})
}

func renderStoreSkeleton() {
	pal := theme.Ocean()
	skelBG := pal.Selected
	drawBreathing := func(el ui.Element, radius float32) {
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			alpha := float32(1)
			if !p.Preferences().ReduceMotion {
				phase := float64(p.Now().UnixNano()%int64(storeReadmeSkeletonPeriod)) / float64(storeReadmeSkeletonPeriod)
				alpha = float32(0.75 + 0.25*math.Cos(2*math.Pi*phase))
				p.AnimationFrameRate(60)
			}
			p.Fill(r, skelBG.Alpha(alpha), radius)
		})
	}
	bar := func(width, height, radius float32, extra ...s.Attr) ui.Element {
		attrs := []s.Attr{s.Height(height), s.Radius(radius)}
		if width > 0 {
			attrs = append(attrs, s.Width(width))
		}
		attrs = append(attrs, extra...)
		el := ui.Box().Style(attrs...)
		drawBreathing(el, radius)
		return el
	}
	ui.Column().Key("app-store-skeleton").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space24)).Role(ui.RoleStatus).
		Label(theme.Tr("正在加载插件目录", "Loading plugin catalog")).Children(func() {
		hero := ui.Box().Style(s.Width(s.Fill), s.Height(theme.StoreHeroHeight), s.Radius(theme.RadiusXL))
		drawBreathing(hero, theme.RadiusXL)
		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Wrap(true), s.Gap(theme.Space4), s.Align(s.Center)).Children(func() {
				for range 1 + len(plugins.StoreCategories()) {
					bar(theme.StoreIconBoxSize+theme.Space24, theme.HeightControl, theme.RadiusXS)
				}
			})
		})
		storeListFrame("app-store-skeleton-list").Children(func() {
			for i := range storeSkeletonRow {
				if i > 0 {
					storeRowDivider(true)
				}
				row := ui.Row().Key("app-store-skeleton-"+strconv.Itoa(i)).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(storeRowPadY, storeRowPadX), s.Gap(theme.Space12), s.Align(s.Center))
				if theme.GlassShellEnabled() {
					bui.GroupCardSurface(row)
				}
				row.Children(func() {
					bar(storeRankWidth, theme.StoreSkeletonLineH, theme.RadiusXS)
					bar(theme.StoreIconBoxSize, theme.StoreIconBoxSize, theme.RadiusLG)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space8)).Children(func() {
						bar(0, theme.StoreSkeletonLineH, theme.RadiusXS, s.Width(s.Percent(30)))
						bar(0, theme.StoreSkeletonLineH, theme.RadiusXS, s.Width(s.Percent(70)))
						bar(0, theme.StoreSkeletonLineH, theme.RadiusXS, s.Width(s.Percent(40)))
					})
					bar(theme.StoreCardActionWidth, theme.HeightCompact, theme.RadiusMD)
				})
			}
		})
	})
}
