package pluginui

import (
	"fmt"
	"strings"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pluginDevGuideURLZh = plugins.PluginDocsURLZh
	pluginDevGuideURLEn = plugins.PluginDocsURLEn
)

func pluginDevGuideURL() string {
	return theme.Tr(pluginDevGuideURLZh, pluginDevGuideURLEn)
}

// storeCategoryIcon returns the Duo icon representing an App Store category
// in empty states. Unknown categories fall back to the generic package glyph.
func storeCategoryIcon(cat plugins.Category) icons.Icon {
	switch cat {
	case plugins.CategoryEdit:
		return icons.Pencil
	case plugins.CategoryOrganize:
		return icons.Tag
	case plugins.CategoryAI:
		return icons.Sparkles
	case plugins.CategoryAppearance:
		return icons.TbPalette
	case plugins.CategoryTools:
		return icons.Wrench
	case plugins.CategoryLanguage:
		return icons.Code
	default:
		return icons.Package
	}
}

type storeEmptySpec struct {
	glyph            icons.Icon
	title            string
	body             string
	primaryID        string
	primaryLabel     string
	primaryIcon      icons.Icon
	onPrimary        func()
	secondaryID      string
	secondaryLabel   string
	secondaryTooltip string
	secondaryIcon    icons.Icon
	secondaryStyle   bui.ActionButtonStyle
	onSecondary      func()
	showGuide        bool
}

func resolveStoreEmptySpec(

	ctrl *Controller,
	selectedCat plugins.Category,
	locale string,
) storeEmptySpec {
	query := strings.TrimSpace(ctrl.storeQuery)
	if query != "" {
		body := theme.Tr("换个关键词，或用 AI 直接做一个。", "Try another keyword, or build one with AI.")
		if selectedCat != "" || ctrl.storeSource != "" {
			body = theme.Tr("换个关键词，或切换到「全部」分类再试。", "Try another keyword, or switch back to All.")
		}
		secLabel := theme.Tr("用 AI 创建", "Create with AI")
		secIcon := icons.Sparkles
		secStyle := bui.ButtonSecondary
		if ctrl.isPromptCopiedActive(&ctrl.storeEmptyPromptCopiedAt) {
			secLabel = theme.Tr("已复制", "Copied")
			secIcon = icons.Check
			secStyle = bui.ButtonSuccess
		}
		return storeEmptySpec{
			glyph:        icons.FindSearch,
			title:        fmt.Sprintf(theme.Tr("没有找到「%s」相关插件", "No plugins found for %q"), query),
			body:         body,
			primaryID:    "app-store-empty-clear-search",
			primaryLabel: theme.Tr("清除搜索", "Clear search"),
			primaryIcon:  icons.Close,
			onPrimary: func() {
				ctrl.storeQuery = ""
				bui.Invalidate()
			},
			secondaryID:      "app-store-empty-create-ai",
			secondaryLabel:   secLabel,
			secondaryTooltip: ctrl.createPluginTooltip(),
			secondaryIcon:    secIcon,
			secondaryStyle:   secStyle,
			onSecondary: func() {
				ctrl.startCreatePluginFlowFromEmpty(query)
			},
		}
	}

	if ctrl.storeSource != "" {
		return storeEmptySpec{
			glyph:        icons.FindSearch,
			title:        theme.Tr("当前筛选条件下暂无插件", "No plugins match the current filter"),
			body:         theme.Tr("切换来源筛选，或查看全部插件。", "Try switching the source filter or viewing all plugins."),
			primaryID:    "app-store-empty-reset-filter",
			primaryLabel: theme.Tr("重置筛选", "Reset filters"),
			primaryIcon:  icons.Refresh,
			onPrimary: func() {
				ctrl.storeSource = ""
				ctrl.setStoreCategory("")
				bui.Invalidate()
			},
		}
	}

	if selectedCat != "" {
		title, body := plugins.CategoryEmptyCopy(selectedCat, locale)
		return storeEmptySpec{
			glyph:        storeCategoryIcon(selectedCat),
			title:        title,
			body:         body,
			primaryID:    "app-store-empty-idea",
			primaryLabel: theme.Tr("提交插件想法", "Suggest a plugin"),
			primaryIcon:  icons.Plus,
			onPrimary: func() {
				ctrl.suggestPlugin(selectedCat)
			},
			showGuide: true,
		}
	}

	return storeEmptySpec{
		glyph:        icons.Package,
		title:        theme.Tr("暂无可用插件", "No plugins available"),
		body:         theme.Tr("插件上架后会出现在这里。", "Plugins will appear here once published."),
		primaryID:    "app-store-empty-idea",
		primaryLabel: theme.Tr("提交插件想法", "Suggest a plugin"),
		primaryIcon:  icons.Plus,
		onPrimary: func() {
			ctrl.suggestPlugin("")
		},
		showGuide: true,
	}
}

func renderStoreEmptyState(

	ctrl *Controller,
	selectedCat plugins.Category,
	locale string,
) {
	c := ui.Current()
	pal := theme.Ocean()
	spec := resolveStoreEmptySpec(ctrl, selectedCat, locale)

	root := ui.Column().Key("app-store-empty").
		Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.StoreEmptyPadY, theme.Space24), s.Gap(theme.Space16), s.Align(s.Center))
	bui.Probe(root, "app-store-empty")

	root.Children(func() {
		// TODO(mygo 1.0): .Background(pal.Shell) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().
			Style(s.Width(theme.StoreEmptyIconBox), s.Height(theme.StoreEmptyIconBox), s.NoShrink(true), s.Radius(theme.RadiusXL), s.Background(pal.Shell), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() {
				icons.Draw(spec.glyph, theme.StoreEmptyIconGlyph, pal.DuoIconColors(pal.Text))
			})

		ui.Column().
			Style(s.Width(s.Fill), s.MaxWidth(theme.StoreEmptyMaxWidth), s.Gap(theme.Space6), s.Align(s.Center)).
			Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(spec.title).
					Style(s.FontSize(theme.FontHeading), s.FixedLineHeight(theme.LineHeading), s.FontWeight(s.Weight(

						theme.WeightTitle)), s.TextColor(pal.Text), s.TextAlign(s.Center))
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(spec.body).
					Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary), s.TextAlign(s.Center))
			})

		ui.Row().
			Style(s.Gap(theme.Space16), s.Align(s.Center), s.Justify(s.Center), s.Wrap(true)).
			Children(func() {
				primaryIc := spec.primaryIcon
				primary := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:       spec.primaryID,
					Label:    spec.primaryLabel,
					Leading:  &primaryIc,
					Style:    bui.ButtonAccentOutline,
					Height:   theme.HeightControl,
					PaddingX: theme.Space16,
				})
				primary.OnClick(func() {
					if spec.onPrimary != nil {
						spec.onPrimary()
					}
				})

				if spec.secondaryID != "" && spec.secondaryLabel != "" {
					secIc := spec.secondaryIcon
					secStyle := spec.secondaryStyle
					if secStyle == 0 {
						secStyle = bui.ButtonSecondary
					}
					secondary := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
						ID:       spec.secondaryID,
						Label:    spec.secondaryLabel,
						Leading:  &secIc,
						Style:    secStyle,
						Height:   theme.HeightControl,
						PaddingX: theme.Space16,
					})
					if spec.secondaryTooltip != "" {
						bui.Tooltip(secondary, spec.secondaryTooltip)
					}
					secondary.OnClick(func() {
						if spec.onSecondary != nil {
							spec.onSecondary()
						}
					})
				}

				if spec.showGuide {
					guideLabel := theme.Tr("插件开发指南", "Plugin developer guide")
					link := ui.ButtonBase().Key("app-store-empty-guide").
						Style(s.Height(theme.HeightControl), s.Padding(0, theme.Space4, 0, theme.Space4), s.Align(s.Center), s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer)).
						Label(guideLabel)
					link.Children(func() {
						ui.Text(guideLabel).
							Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
								theme.WeightControl)), s.TextColor(pal.Accent), s.Hover(s.TextColor(pal.AccentHover)), s.Pressed(s.TextColor(pal.AccentPressed)), s.SingleLine(true))
					})
					bui.Probe(link, "app-store-empty-guide")
					link.OnClick(func() {
						c.OpenURL(pluginDevGuideURL())
					})
				}
			})
	})
}
