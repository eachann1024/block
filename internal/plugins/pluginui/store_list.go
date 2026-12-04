package pluginui

import (
	"math"
	"strconv"
	"strings"
	"time"

	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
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

func storeListFrame(c *ui.Context, id string) ui.Element {
	list := ui.Column(c.Key(id)).FillWidth().MinWidth(0)
	if theme.GlassShellEnabled() {
		return list.Gap(theme.GlassGroupGap)
	}
	return list.Padding(storeListPad).Radius(theme.RadiusXL).Background(theme.Ocean().StoreCard().BG)
}

func storeRowDivider(c *ui.Context, ranked bool) {
	// Borderless layout: row spacing replaces hairline dividers.
	_ = c
	_ = ranked
}

func renderStoreList(
	c *ui.Context,
	ctrl *Controller,
	list []storeCard,
	ranked bool,
	locale, installingID string,
	onSelectTab func(nextTab string),
) {
	query := strings.TrimSpace(ctrl.storeQuery)
	storeListFrame(c, "app-store-list").Children(func() {
		for i, card := range list {
			if i > 0 {
				storeRowDivider(c, ranked)
			}
			rank := 0
			if ranked {
				rank = i + 1
			}
			renderStoreRow(c, ctrl, card, rank, query, locale, installingID, onSelectTab)
		}
	})
}

func renderStoreRow(
	c *ui.Context,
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
	row := ui.ButtonBase(c.Key(id)).FillWidth().MinWidth(0).
		Padding(storeRowPadY, storeRowPadX).Gap(theme.Space12).AlignItems(ui.Center).
		Radius(theme.RadiusLG).Cursor(ui.CursorPointer).Label(name)
	glassShell := theme.GlassShellEnabled()
	hovered, pressed := row.Hovered(), row.Pressed()
	rowBG, hoverBG, iconRadius := sc.BG, sc.HoverBG, theme.RadiusLG
	if glassShell {
		bui.GroupCardSurface(row)
		g := pal.Glass(false)
		rowBG = g.SettingsCardBG
		hoverBG = g.MenuHoverBG.Over(rowBG)
		iconRadius = theme.RadiusMenuG - theme.Space6
	}
	if hovered || pressed {
		rowBG = hoverBG
	}
	bui.AnimateSurfaceColors(row, rowBG, ui.Transparent, false)
	bui.TactileCard(row, hovered, pressed, false, false)

	iconBG, iconBorder := sc.IconBG, sc.IconBorder
	iconColors := pal.DuoIconColors(pal.Text)
	if card.source == storeSourceOfficial {
		iconBG, iconBorder = sc.OfficialIconBG, sc.OfficialIconBorder
		iconColors = pal.DuoIconColors(pal.Accent)
	}

	actionHandled, actionHovered := false, false
	row.Children(func() {
		if rank > 0 {
			rankColor := pal.Placeholder
			if rank <= storeRankTopN {
				rankColor = pal.Text
			}
			ui.Text(c, strconv.Itoa(rank)).Width(storeRankWidth).Shrink(0).TextAlign(ui.End).
				FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
				FontWeight(theme.WeightTitle).TextColor(rankColor).SingleLine()
		}
		renderStorePluginIcon(
			c, ctrl, entry,
			theme.StoreIconBoxSize, theme.StoreIconGlyphSize, iconRadius,
			iconBG, iconBorder, iconColors, hovered || pressed,
		)
		ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
				var marks [][2]int
				if query != "" {
					marks = fuzzy.HighlightRanges(name, query)
				}
				bui.HighlightedText(c, name, marks, theme.FontBody, theme.WeightTitle, pal.Text, pal.SearchHighlight).
					FixedLineHeight(theme.LineBody).MinWidth(0).Shrink(1)
				if storeAppIsBeta(entry, card.installed, card.isInstalled) {
					bui.BetaBadge(c, true)
				}
				if card.installed.NeedsUpdate {
					renderPluginUpdateRequired(c)
				}
			})
			if summary := strings.TrimSpace(entry.Summary.Resolve(locale)); summary != "" {
				ui.Text(c, summary).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
					TextColor(pal.TextSecondary).SingleLine().Ellipsis("…").MinWidth(0)
			}
			renderStoreRowMeta(c, card, locale, rowBG)
		})
		actionHandled, actionHovered = renderStoreCardAction(c, ctrl, card, busy, hasSettings, installingID, onSelectTab)
	})
	bui.Probe(row, id)
	if !actionHandled && !actionHovered && row.Clicked() {
		ctrl.closeStoreMenus()
		ctrl.openStoreReadme(entry, card.installed)
		c.Invalidate()
	}
}

// renderStoreRowMeta: source/author · category · downloads.
func renderStoreRowMeta(c *ui.Context, card storeCard, locale string, fadeBG ui.Color) {
	pal := theme.Ocean()
	dot := func() {
		ui.Text(c, "·").FontSize(theme.FontMeta).FixedLineHeight(theme.LineSmall).
			TextColor(pal.Placeholder).Shrink(0)
	}
	ui.Row(c).FillWidth().MinWidth(0).Height(theme.LineSmall).Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
		renderStoreSource(c, card.entry.Author, card.source, fadeBG)
		dot()
		ui.Text(c, plugins.CategoryLabel(card.entry.EffectiveCategory(), locale)).FontSize(theme.FontMeta).
			FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).SingleLine().Shrink(0)
		dot()
		ui.Row(c).Gap(theme.Space4).AlignItems(ui.Center).Shrink(0).Children(func() {
			icons.Draw(c, icons.Download, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
			ui.Text(c, formatDownloadCount(card.downloads)).Font("monospace").FontSize(theme.FontMeta).
				FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).SingleLine()
		})
	})
}

func renderStoreSkeleton(c *ui.Context) {
	pal := theme.Ocean()
	alpha := float32(1)
	if !c.Preferences().ReduceMotion {
		phase := float64(time.Now().UnixNano()%int64(storeReadmeSkeletonPeriod)) / float64(storeReadmeSkeletonPeriod)
		alpha = float32(0.75 + 0.25*math.Cos(2*math.Pi*phase))
		c.Invalidate()
	}
	skelBG := pal.Selected
	bar := func(width, height float32) ui.Element {
		return ui.Box(c).Size(width, height).Radius(theme.RadiusXS).Background(skelBG).Opacity(alpha)
	}
	ui.Column(c.Key("app-store-skeleton")).FillWidth().MinWidth(0).Gap(theme.Space24).Role(ui.RoleStatus).
		Label(theme.Tr("正在加载插件目录", "Loading plugin catalog")).Children(func() {
		ui.Box(c).FillWidth().Height(theme.StoreHeroHeight).Radius(theme.RadiusXL).
			Background(skelBG).Opacity(alpha)
		ui.Column(c).FillWidth().Gap(theme.Space12).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(theme.Space4).AlignItems(ui.Center).Children(func() {
				for range 1 + len(plugins.StoreCategories()) {
					bar(theme.StoreIconBoxSize+theme.Space24, theme.HeightControl)
				}
			})
		})
		storeListFrame(c, "app-store-skeleton-list").Children(func() {
			for i := range storeSkeletonRow {
				if i > 0 {
					storeRowDivider(c, true)
				}
				row := ui.Row(c.Key("app-store-skeleton-"+strconv.Itoa(i))).FillWidth().MinWidth(0).
					Padding(storeRowPadY, storeRowPadX).Gap(theme.Space12).AlignItems(ui.Center)
				if theme.GlassShellEnabled() {
					bui.GroupCardSurface(row)
				}
				row.Children(func() {
					bar(storeRankWidth, theme.StoreSkeletonLineH)
					bar(theme.StoreIconBoxSize, theme.StoreIconBoxSize).Radius(theme.RadiusLG)
					ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space8).Children(func() {
						bar(0, theme.StoreSkeletonLineH).WidthPercent(30)
						bar(0, theme.StoreSkeletonLineH).WidthPercent(70)
						bar(0, theme.StoreSkeletonLineH).WidthPercent(40)
					})
					bar(theme.StoreCardActionWidth, theme.HeightCompact).Radius(theme.RadiusMD)
				})
			}
		})
	})
}
