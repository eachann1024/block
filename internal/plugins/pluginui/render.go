package pluginui

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// InputBindings connects declarative controls to persistent string drafts,
// dropdown popover states, directory pickers, and secret visibility toggles.
type InputBindings struct {
	LogMedia            *logMediaStore
	CanCopyClipboard    bool
	SelectState         func(controlID string) *bui.DropdownSelectState
	TreemapState        func(controlID string) *bui.TreemapState
	OnTreemapSelect     func()
	ResolveDraft        func(controlID, fallback string) string
	DraftSignal         func(controlID, draft string) *ui.Signal[string]
	OnDraftChanged      func(controlID, next string)
	SetInputFocus       func(controlID string)
	IsSecretShown       func(controlID string) bool
	ToggleSecret        func(controlID string)
	PickDirectory       func(controlID, title string)
	PickFile            func(controlID, title string, extensions []string)
	PickChecklistFolder func(controlID, title string)
	IsCardExpanded      func(cardID string, defaultCollapsed bool) bool
	ToggleCardExpanded  func(cardID string, defaultCollapsed bool)
}

// ActionFeedback describes the live execution and completion state of plugin actions.
type ActionFeedback struct {
	BusyAction             string
	ActionProgress         plugins.ActionProgress
	ChannelProgress        map[string]plugins.ActionProgress
	LastActionID           string
	LastActionTone         string
	LastActionMessage      string
	LastActionBusyLabel    string
	LastActionSuccessLabel string
	LastActionErrorLabel   string
	LastActionRetryLabel   string
	LastActionIcon         *plugins.UIIcon
	LastActionButtonActive bool
	FailedActionID         string
	AutosaveTone           string
	AutosaveMessage        string
	Error                  string
	CompactLayout          bool
	SidebarLayout          bool
}

func actionFeedbackFromView(vs plugins.PluginViewState) ActionFeedback {
	return ActionFeedback{
		BusyAction:             vs.BusyAction,
		ActionProgress:         vs.ActionProgress,
		ChannelProgress:        vs.ChannelProgress,
		LastActionID:           vs.LastActionID,
		LastActionTone:         vs.LastActionTone,
		LastActionMessage:      vs.LastActionMessage,
		LastActionBusyLabel:    vs.LastActionBusyLabel,
		LastActionSuccessLabel: vs.LastActionSuccessLabel,
		LastActionErrorLabel:   vs.LastActionErrorLabel,
		LastActionRetryLabel:   vs.LastActionRetryLabel,
		LastActionIcon:         vs.LastActionIcon,
		LastActionButtonActive: vs.LastActionButtonActive,
		FailedActionID:         vs.FailedActionID,
		AutosaveTone:           vs.AutosaveTone,
		AutosaveMessage:        vs.AutosaveMessage,
		Error:                  vs.Error,
	}
}

// RenderPage renders a complete validated declarative plugin UIPage (header + cards)
// using Block's native Ocean Paper components.
func RenderPage(

	pluginID string,
	page *plugins.UIPage,
	values map[string]any,
	onChange func(controlID string, nextValue any),
	onAction func(actionID string, currentValues map[string]any),
) {
	if page == nil {
		return
	}
	pal := theme.Ocean()
	if values == nil {
		values = page.ExtractDefaultValues()
	}

	root := ui.Column().Key("plugin-page-"+pluginID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.SettingsSectionGap))

	var wrappedChange func(string, any, bool)
	if onChange != nil {
		wrappedChange = func(id string, v any, _ bool) {
			onChange(id, v)
		}
	}

	root.Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
			ui.Row().Style(mygostyle.Gap(theme.Space10), mygostyle.Align(mygostyle.Center), mygostyle.MinWidth(0), mygostyle.Grow(1)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(page.Title).
					Style(mygostyle.FontSize(theme.FontSettingsTitle), mygostyle.FixedLineHeight(theme.LineSettingsTitle), mygostyle.FontWeight(mygostyle.Weight(

						theme.WeightTitle)), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if page.Status != "" {
					ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Center)).Children(func() {
						renderStatusText(page.Status)
					})
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(page.HeaderActions) > 0 {
				ui.Row().Style(mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
					for _, btn := range page.HeaderActions {
						b := btn
						leading, leadingCustom := resolveButtonIcon(b.Icon)
						el := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
							ID:            "plugin-act-" + pluginID + "-" + b.ID,
							Label:         b.Label,
							Leading:       leading,
							LeadingCustom: leadingCustom,
							Style:         mapButtonStyle(b.Variant),
						})
						el.OnClick(func() {
							if onAction != nil {
								onAction(b.ID, cloneValues(values))
							}
						})
					}
				})
			}
		})

		renderPageCards(pluginID, page, values, ActionFeedback{}, nil, wrappedChange, onAction)
	})
}

func isHeaderActionID(page *plugins.UIPage, actionID string) bool {
	if page == nil || actionID == "" {
		return false
	}
	for _, b := range page.HeaderActions {
		if b.ID == actionID {
			return true
		}
	}
	return false
}

func isCardActionID(page *plugins.UIPage, actionID string) bool {
	if page == nil || actionID == "" {
		return false
	}
	for _, card := range page.Cards {
		for _, item := range card.Items {
			if item.Kind == plugins.KindActions {
				for _, b := range item.Buttons {
					if b.ID == actionID {
						return true
					}
				}
			}
		}
	}
	return false
}

func renderStatusText(text string) {
	renderStatusTextWithTone(text, "")
}

func renderStatusTextWithTone(text, tone string) {
	pal := theme.Ocean()
	textCol := pal.TextSecondary
	dotCol, showDot := logToneDotColor(pal, tone)
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "danger", "error":
		textCol = pal.Danger
	case "warning", "warn":
		textCol = pal.Warning
	}
	wrap := ui.Row().Style(mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center), mygostyle.MinWidth(0), mygostyle.Shrink(1))
	bui.WrappedTooltip(wrap, text)
	wrap.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if showDot {
			// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Width(theme.Space6), mygostyle.Height(theme.Space6), mygostyle.Radius(theme.RadiusPill), mygostyle.Background(dotCol), mygostyle.NoShrink(true))
		}
		// TODO(mygo 1.0): .TextColor(textCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).
			Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(textCol), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
	})
}

func pluginItemKey(pluginID, cardID string, idx int, item plugins.UIItem) string {
	if strings.TrimSpace(item.ID) != "" {
		return fmt.Sprintf("plugin-item-%s-%s-%s", pluginID, cardID, item.ID)
	}
	if item.Kind == plugins.KindActions && len(item.Buttons) > 0 {
		return fmt.Sprintf("plugin-item-%s-%s-act-%s", pluginID, cardID, item.Buttons[0].ID)
	}
	if item.Kind == plugins.KindGroup && len(item.Fields) > 0 {
		return fmt.Sprintf("plugin-group-%s-%s-%s", pluginID, cardID, item.Fields[0].ID)
	}
	return fmt.Sprintf("plugin-item-%s-%s-%s-%d", pluginID, cardID, item.Kind, idx)
}

func renderPageCards(

	pluginID string,
	page *plugins.UIPage,
	values map[string]any,
	fb ActionFeedback,
	bindings *InputBindings,
	onChange func(controlID string, nextValue any, immediate bool),
	onAction func(actionID string, currentValues map[string]any),
) {
	renderPageCardsWithScope(pluginID, theme.SettingsSectionGap, page, values, fb, bindings, onChange, onAction)
}

func renderPageCardsWithScope(

	pluginID string,
	cardGap float32,
	page *plugins.UIPage,
	values map[string]any,
	fb ActionFeedback,
	bindings *InputBindings,
	onChange func(controlID string, nextValue any, immediate bool),
	onAction func(actionID string, currentValues map[string]any),
) {
	if page == nil {
		return
	}
	pal := theme.Ocean()
	if values == nil {
		values = page.ExtractDefaultValues()
	}
	if cardGap <= 0 {
		cardGap = theme.SettingsSectionGap
	}

	cards := ui.Column().Key("plugin-cards-"+pluginID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(cardGap))
	cards.Children(func() {
		for _, card := range page.Cards {
			cd := card
			visibleItems := make([]plugins.UIItem, 0, len(cd.Items))
			for _, it := range cd.Items {
				if plugins.IsItemVisible(it, values) {
					visibleItems = append(visibleItems, it)
				}
			}
			if len(visibleItems) == 0 {
				continue
			}
			expanded := true
			if cd.Collapsible {
				if bindings != nil && bindings.IsCardExpanded != nil {
					expanded = bindings.IsCardExpanded(cd.ID, cd.DefaultCollapsed)
				} else {
					expanded = !cd.DefaultCollapsed
				}
			}
			addFolderList := len(visibleItems) == 1 &&
				visibleItems[0].Kind == plugins.KindChecklist &&
				visibleItems[0].AddFolder &&
				strings.TrimSpace(visibleItems[0].Label) == ""
			mergedChecklist := addFolderList || len(visibleItems) == 1 &&
				visibleItems[0].Kind == plugins.KindChecklist &&
				strings.TrimSpace(visibleItems[0].Label) == "" &&
				len(visibleItems[0].Options) > 1
			hasTitle := strings.TrimSpace(cd.Title) != ""
			hasBadge := strings.TrimSpace(cd.Badge) != ""
			hasMeta := strings.TrimSpace(cd.Meta) != ""
			hasHeader := hasTitle || hasBadge || hasMeta || cd.Collapsible || mergedChecklist
			var trailing func()
			if hasBadge || hasMeta || cd.Collapsible || mergedChecklist {
				trailing = func() {
					if hasBadge {
						badge := ui.Row().Style(mygostyle.Height(theme.HeightMicro), mygostyle.Padding(0, theme.Space8, 0, theme.Space8), mygostyle.Radius(theme.RadiusPill), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true))
						if theme.GlassShellEnabled() {
							bui.ChipSurface(badge, false).Style(mygostyle.Padding(0, theme.Space8))
						} else {
							badge.Style(mygostyle.Background(pal.Selected))
						}
						badge.Children(func() {
							ui.Text(cd.Badge).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.FontWeight(mygostyle.Weight(
								theme.WeightControl)), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
						})
					}
					if hasMeta {
						ui.Text(cd.Meta).
							Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
					}
					if mergedChecklist {
						if addFolderList {
							renderChecklistAddFolderAction(pluginID, visibleItems[0], bindings, fb.BusyAction != "")
						} else {
							renderChecklistSelectAllAction(pluginID, visibleItems[0], values, fb.BusyAction != "", onChange)
						}
					}
					if cd.Collapsible {
						toggleLabel := theme.Tr("展开配置", "Expand")
						toggleIcon := icons.ChevronDown
						if expanded {
							toggleLabel = theme.Tr("收起配置", "Collapse")
							toggleIcon = icons.ChevronUp
						}
						toggleBtn := bui.IconButton(toggleIcon, bui.IconButtonOptions{
							ID:       "plugin-card-toggle-" + pluginID + "-" + cd.ID,
							Label:    toggleLabel,
							Tooltip:  toggleLabel,
							Variant:  bui.IconChrome,
							IconSize: theme.IconInline,
						})
						toggleBtn.OnClick(func() {
							if bindings != nil && bindings.ToggleCardExpanded != nil {
								bindings.ToggleCardExpanded(cd.ID, cd.DefaultCollapsed)
								bui.Invalidate()
							}
						})
					}
				}
			}
			inGlassCard := !fb.SidebarLayout && theme.GlassShellEnabled()
			renderItems := func() {
				if expanded {
					ui.Column().Key("plugin-card-body-"+pluginID+"-"+cd.ID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), bui.CascadeRowTransition(0)).Children(func() {
						for idx, item := range visibleItems {
							it := item
							i := idx
							ui.Column().Key(pluginItemKey(pluginID, cd.ID, i, it)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), bui.CascadeRowTransition(i)).Children(func() {
								if mergedChecklist {
									renderChecklistItem(pluginID, it, values, fb.BusyAction, true, inGlassCard, bindings, onChange)
									return
								}
								renderSectionItem(pluginID, it, i, len(visibleItems), values, fb, bindings, onChange, onAction)
							})
						}
					})
				}
			}
			cardWrap := ui.Column().Key("plugin-card-"+pluginID+"-"+cd.ID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0))
			cardWrap.Children(func() {
				if !fb.SidebarLayout && hasHeader && theme.GlassShellEnabled() {
					bui.SettingsSectionTitle(cd.Title, trailing)
					if expanded {
						bui.SettingsSection(renderItems)
					}
				} else {
					bui.SettingsSection(func() {
						if hasHeader {
							bui.SettingsSectionTitle(cd.Title, trailing)
						}
						renderItems()
					})
				}
			})
		}
		if fb.AutosaveMessage != "" {
			renderActionCallout("plugin-autosave-callout-"+pluginID, fb.AutosaveMessage, fb.AutosaveTone)
		}
	})
}

func isStackedOrGroupItem(item plugins.UIItem) bool {
	switch item.Kind {
	case plugins.KindSegmented:
		return item.Layout == "full" || item.Layout == "stacked"
	case plugins.KindInput:
		return item.Layout == "stacked" || item.Multiline
	case plugins.KindFolder, plugins.KindSecret:
		return item.Layout == "stacked"
	case plugins.KindGroup, plugins.KindProgress:
		return true
	default:
		return false
	}
}

func isDataBlockItem(item plugins.UIItem) bool {
	switch item.Kind {
	case plugins.KindMetrics, plugins.KindTreemap, plugins.KindPreview, plugins.KindLogList, plugins.KindChecklist:
		return true
	default:
		return false
	}
}

func renderSectionItem(

	pluginID string,
	item plugins.UIItem,
	idx int,
	count int,
	values map[string]any,
	fb ActionFeedback,
	bindings *InputBindings,
	onChange func(controlID string, nextValue any, immediate bool),
	onAction func(actionID string, currentValues map[string]any),
) {
	switch {
	case item.Kind == plugins.KindActions:
		if fb.SidebarLayout {
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space6, 0, 0, 0)).Children(func() {
				renderItem(pluginID, item, false, values, fb, bindings, onChange, onAction)
			})
		} else {
			bui.SettingsRowFrame(ui.Column()).Style(mygostyle.Align(mygostyle.Stretch), mygostyle.Justify(mygostyle.Center),
				mygostyle.Padding(theme.Space8, 0)).Children(func() {
				renderItem(pluginID, item, false, values, fb, bindings, onChange, onAction)
			})
		}
	case isStackedOrGroupItem(item):
		block := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12, 0))
		if !fb.SidebarLayout {
			block.Style(mygostyle.Margin(theme.Space4, 0, 0, 0))
		}
		block.Children(func() {
			renderItem(pluginID, item, false, values, fb, bindings, onChange, onAction)
		})
	case isDataBlockItem(item):
		topPad := float32(0)
		bottomPad := float32(0)
		glassCard := !fb.SidebarLayout && theme.GlassShellEnabled()
		if !fb.SidebarLayout {
			if idx > 0 {
				topPad = theme.Space12
			} else if glassCard {
				topPad = theme.Space8
			}
			if idx < count-1 {
				bottomPad = theme.Space12
			} else if glassCard {
				bottomPad = theme.Space8
			}
		}
		block := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(topPad, 0, bottomPad, 0))
		if idx > 0 && !fb.SidebarLayout {
			if glassCard {
				block.Style(mygostyle.BorderWidth(theme.GlassBorderWidth, 0, 0, 0),
					mygostyle.BorderColor(theme.Ocean().Glass(false).SettingsRowDivider))
			} else {
				block.Style(mygostyle.Margin(theme.Space4, 0, 0, 0))
			}
		}
		block.Children(func() {
			renderItem(pluginID, item, false, values, fb, bindings, onChange, onAction)
		})
	default:
		renderItem(pluginID, item, false, values, fb, bindings, onChange, onAction)
	}
}

func renderItem(

	pluginID string,
	item plugins.UIItem,
	inGroup bool,
	values map[string]any,
	fb ActionFeedback,
	bindings *InputBindings,
	onChange func(controlID string, nextValue any, immediate bool),
	onAction func(actionID string, currentValues map[string]any),
) {
	c := ui.Current()
	pal := theme.Ocean()
	busyAction := fb.BusyAction
	switch item.Kind {
	case plugins.KindSelect:
		curStr, _ := values[item.ID].(string)
		if curStr == "" {
			curStr, _ = item.Value.(string)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bindings != nil && bindings.SelectState != nil {
			selOpts := make([]bui.SelectOption, len(item.Options))
			matched := false
			for i, opt := range item.Options {
				selOpts[i] = bui.SelectOption{
					ID:    fmt.Sprintf("plugin-sel-%s-%s-%s", pluginID, item.ID, opt.Value),
					Value: opt.Value,
					Label: opt.Label,
				}
				if opt.Value == curStr {
					matched = true
				}
			}
			if !matched && len(item.Options) > 0 {
				curStr = item.Options[0].Value
			}
			renderSelect := func() {
				selState := bindings.SelectState(item.ID)
				if selState != nil {
					selState.OnChange = func(nextVal string) {
						values[item.ID] = nextVal
						if onChange != nil {
							onChange(item.ID, nextVal, true)
						}
					}
				}
				bui.DropdownSelect("plugin-ctrl-"+pluginID+"-"+item.ID, &curStr, selOpts, selState, item.Placeholder)
			}
			if inGroup {
				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6)).Children(func() {
					if strings.TrimSpace(item.Label) != "" {
						renderFieldLabel(item.Label)
					}
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Center)).Children(renderSelect)
				})
				return
			}
			bui.SettingsRow(item.Label, renderSelect)
			return
		}
		fallthrough

	case plugins.KindSegmented:
		curStr, _ := values[item.ID].(string)
		if curStr == "" {
			curStr, _ = item.Value.(string)
		}
		activeIdx := 0
		segOpts := make([]bui.SegmentOption, len(item.Options))
		for i, opt := range item.Options {
			segOpt := bui.SegmentOption{
				ID:      fmt.Sprintf("plugin-seg-%s-%s-%s", pluginID, item.ID, opt.Value),
				Label:   opt.Label,
				Tooltip: opt.Tooltip,
			}
			tone := opt.Tone
			if opt.Channel != "" && fb.BusyAction != "" && len(fb.ChannelProgress) > 0 {
				if ap, ok := fb.ChannelProgress[opt.Channel]; ok {
					if ap.Running {
						segOpt.Spinning = true
					} else if ap.Tone != "" {
						tone = ap.Tone
					}
					if liveTip := formatChannelProgressText(ap); liveTip != "" {
						segOpt.Tooltip = liveTip
					}
				}
			}
			if !segOpt.Spinning {
				if dotCol, ok := logToneDotColor(pal, tone); ok {
					dc := dotCol
					segOpt.DotColor = &dc
				}
			}
			segOpts[i] = segOpt
			if opt.Value == curStr {
				activeIdx = i
			}
		}
		commitSeg := func(nextIdx int) {
			if nextIdx >= 0 && nextIdx < len(item.Options) {
				nextVal := item.Options[nextIdx].Value
				values[item.ID] = nextVal
				if onChange != nil {
					onChange(item.ID, nextVal, true)
				}
			}
		}
		if item.Layout == "full" {
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6)).Children(func() {
				if strings.TrimSpace(item.Label) != "" {
					renderFieldLabel(item.Label)
				}
				bui.SegmentedControlWithOptions("plugin-ctrl-"+pluginID+"-"+item.ID, &activeIdx, segOpts, bui.SegmentedControlOptions{
					FillWidth:     true,
					Quiet:         true,
					TrackHeight:   theme.HeightLarge,
					TrackPadding:  theme.Space4,
					SegmentHeight: theme.HeightCompact,
					SegmentRadius: theme.RadiusSM,
					OnChange:      commitSeg,
				})
			})
			return
		}
		if item.Layout == "stacked" {
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6)).Children(func() {
				if strings.TrimSpace(item.Label) != "" {
					renderFieldLabel(item.Label)
				}
				bui.SegmentedControlWithOptions("plugin-ctrl-"+pluginID+"-"+item.ID, &activeIdx, segOpts, bui.SegmentedControlOptions{
					FillWidth:     true,
					Quiet:         true,
					TrackHeight:   theme.HeightControl,
					TrackPadding:  theme.Space2,
					SegmentHeight: theme.HeightChrome,
					SegmentRadius: theme.RadiusSM,
					OnChange:      commitSeg,
				})
			})
			return
		}
		if inGroup {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.HeightLarge), mygostyle.Gap(theme.Space16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				ui.Text(item.Label).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.FontWeight(mygostyle.Weight(
					theme.WeightRegular)), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true), mygostyle.NoShrink(true))
				ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center)).Children(func() {
					bui.SettingsSegmented("plugin-ctrl-"+pluginID+"-"+item.ID, &activeIdx, segOpts, commitSeg)
				})
			})
			return
		}
		bui.SettingsRow(item.Label, func() {
			bui.SettingsSegmented("plugin-ctrl-"+pluginID+"-"+item.ID, &activeIdx, segOpts, commitSeg)
		})

	case plugins.KindChecklist:
		renderChecklistItem(pluginID, item, values, busyAction, false, !fb.SidebarLayout && theme.GlassShellEnabled(), bindings, onChange)

	case plugins.KindGroup:
		visibleFields := make([]plugins.UIItem, 0, len(item.Fields))
		for _, field := range item.Fields {
			if plugins.IsItemVisible(field, values) {
				if field.Layout == "" {
					field.Layout = "stacked"
				}
				visibleFields = append(visibleFields, field)
			}
		}
		if len(visibleFields) == 0 {
			return
		}
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.End)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for fi, field := range visibleFields {
				f := field
				fKey := f.ID
				if fKey == "" {
					fKey = fmt.Sprintf("%s-%d", f.Kind, fi)
				}
				ui.Column().Key("plugin-grp-field-"+pluginID+"-"+fKey).Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), bui.CascadeItemTransition(fi, false)).Children(func() {
					renderItem(pluginID, f, true, values, fb, bindings, onChange, onAction)
				})
			}
		})

	case plugins.KindSwitch:
		curBool, ok := values[item.ID].(bool)
		if !ok {
			curBool, _ = item.Value.(bool)
		}
		renderSwitch := func() {
			onLbl := theme.Tr("已关闭", "Off")
			if curBool {
				onLbl = theme.Tr("已开启", "On")
			}
			bui.SwitchWithOptions(bui.SwitchOptions{
				ID:       "plugin-sw-" + pluginID + "-" + item.ID,
				Label:    onLbl,
				Value:    &curBool,
				Disabled: busyAction != "",
				OnChange: func(nextVal bool) {
					values[item.ID] = nextVal
					if onChange != nil {
						onChange(item.ID, nextVal, true)
					}
				},
			})
		}
		if inGroup {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.HeightLarge), mygostyle.Gap(theme.Space16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Center), mygostyle.Gap(theme.Space8)).Children(func() {
					renderRowIcon(item.Icon)
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(item.Label).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.FontWeight(mygostyle.Weight(
						theme.WeightRegular)), mygostyle.TextColor(pal.Text), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				})
				renderSwitch()
			})
			return
		}
		renderIconSettingsRow(item.Icon, item.Label, renderSwitch)

	case plugins.KindFolder:
		path, ok := values[item.ID].(string)
		if !ok {
			path, _ = item.Value.(string)
		}
		disabled := busyAction != "" || bindings == nil || bindings.PickDirectory == nil
		hasFilePicker := len(item.AcceptExtensions) > 0 && bindings != nil && bindings.PickFile != nil
		fileDisabled := busyAction != "" || !hasFilePicker
		label := theme.Tr("选择文件夹…", "Choose Folder…")
		if path != "" && !hasFilePicker {
			label = theme.Tr("更改…", "Change…")
		}
		fileLabel := theme.Tr("选择文件…", "Choose File…")
		for _, ext := range item.AcceptExtensions {
			if strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(ext), "."), "zip") {
				fileLabel = theme.Tr("选 ZIP…", "Choose ZIP…")
				break
			}
		}
		if item.Layout == "stacked" {
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6)).Children(func() {
				if strings.TrimSpace(item.Label) != "" {
					renderFieldLabel(item.Label)
				}
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(func() {
					boxCursor := mygostyle.CursorPointer
					if disabled {
						boxCursor = mygostyle.CursorDefault
					}
					pathBox := ui.ButtonBase().Key("plugin-folder-box-"+pluginID+"-"+item.ID).
						Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(theme.HeightControl), mygostyle.Padding(0, theme.Space10, 0, theme.Space10), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Start), mygostyle.Radius(theme.RadiusMD), mygostyle.Cursor(boxCursor)).Disabled(disabled).DimDisabled(false).Label(item.Label)
					bui.AnimateSurfaceColors(pathBox, pal.Shell, pal.Hairline, true)
					if !disabled {
						pathBox.Style(
							mygostyle.Hover(mygostyle.Background(pal.Hover), mygostyle.BorderColor(pal.BtnBorder)),
							mygostyle.Pressed(mygostyle.Background(pal.Selected), mygostyle.BorderColor(pal.BtnBorder.Mix(pal.Text, 0.24))),
						)
					}
					bui.TactileCard(pathBox, false, false, false, disabled)
					if disabled {
						pathBox.Style(mygostyle.Opacity(theme.DisabledOpacity))
					}
					if path != "" {
						bui.WrappedTooltip(pathBox, path)
					}
					pathBox.Children(func() {
						icCol := pal.DuoIconColors(pal.TextSecondary)
						displayPath := theme.Tr("未选择文件夹", "No folder selected")
						if len(item.AcceptExtensions) > 0 {
							displayPath = theme.Tr("未选择文件夹或归档", "No folder or archive selected")
						}
						textCol := pal.Placeholder
						if path != "" {
							icCol = pal.DuoIconColors(pal.Text)
							displayPath = compactFolderPath(path)
							textCol = pal.Text
						}
						icons.DrawAnimated(icons.Folder, theme.IconAction, icCol, false)
						pathText := ui.Text(displayPath).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(textCol), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
						if path != "" {
							pathText.TruncateMiddle()
						}
					})
					if !disabled {
						pathBox.OnClick(func() {
							bindings.PickDirectory(item.ID, item.Label)
						})
					}
					folderIc := icons.Folder
					pick := bui.ActionButton("plugin-folder-pick-"+pluginID+"-"+item.ID, label, &folderIc, bui.ButtonSecondary, disabled)
					if !disabled {
						pick.OnClick(func() {
							bindings.PickDirectory(item.ID, item.Label)
						})
					}
					if hasFilePicker {
						fileIc := icons.Note
						pickFile := bui.ActionButton("plugin-file-pick-"+pluginID+"-"+item.ID, fileLabel, &fileIc, bui.ButtonSecondary, fileDisabled)
						if !fileDisabled {
							pickFile.OnClick(func() {
								bindings.PickFile(item.ID, item.Label, item.AcceptExtensions)
							})
						}
					}
				})
			})
			return
		}
		bui.SettingsRow(item.Label, func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.End)).Children(func() {
				if path != "" {
					folder := ui.Text(filepath.Base(path)).Key("plugin-folder-name-"+pluginID+"-"+item.ID).
						Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…")).TruncateMiddle()
					bui.WrappedTooltip(folder, path)
				}
				folderIc := icons.Folder
				pick := bui.ActionButton("plugin-folder-pick-"+pluginID+"-"+item.ID, label, &folderIc, bui.ButtonSecondary, disabled)
				if !disabled {
					bui.WrappedTooltip(pick, path)
					pick.OnClick(func() {
						bindings.PickDirectory(item.ID, item.Label)
					})
				}
				if hasFilePicker {
					fileIc := icons.Note
					pickFile := bui.ActionButton("plugin-file-pick-"+pluginID+"-"+item.ID, fileLabel, &fileIc, bui.ButtonSecondary, fileDisabled)
					if !fileDisabled {
						pickFile.OnClick(func() {
							bindings.PickFile(item.ID, item.Label, item.AcceptExtensions)
						})
					}
				}
			})
		})

	case plugins.KindInput, plugins.KindSecret:
		fallback, ok := values[item.ID].(string)
		if !ok {
			fallback, _ = item.Value.(string)
		}
		draft := fallback
		if bindings != nil && bindings.ResolveDraft != nil {
			draft = bindings.ResolveDraft(item.ID, fallback)
		}
		secretShown := true
		if item.Kind == plugins.KindSecret {
			secretShown = false
			if bindings != nil && bindings.IsSecretShown != nil {
				secretShown = bindings.IsSecretShown(item.ID)
			}
		}
		multiline := item.Multiline && item.Kind == plugins.KindInput
		renderInputControl := func() {
			inputID := "plugin-in-" + pluginID + "-" + item.ID
			var draftSig *ui.Signal[string]
			if bindings != nil && bindings.DraftSignal != nil {
				draftSig = bindings.DraftSignal(item.ID, draft)
			} else {
				draftSig = ui.NewSignal(draft)
			}
			var ti *ui.TextInputElement
			var ta *ui.TextAreaElement
			var well, in ui.Element
			if multiline {
				well = ui.Row().Key(inputID + "-well").Style(mygostyle.Padding(theme.InputMultiLinePadY, theme.Space10), mygostyle.Cursor(mygostyle.CursorText))
				well.Children(func() {
					ta = ui.TextAreaBase(draftSig).Lines(3, 8)
					ta.Placeholder(item.Placeholder).
						OnTextKey(bui.TakeHostChord).Key(inputID).
						Label(item.Label).
						Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(0), mygostyle.Background(mygostyle.Transparent), mygostyle.BorderWidth(0), mygostyle.Radius(0), mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.TextColor(pal.Text), mygostyle.CaretColor(pal.Accent), mygostyle.PlaceholderColor(pal.Placeholder)).
						FocusRing(false)
					bui.AutoHideScrollbars(ta.Element)
					in = ta.Element
				})
				well.OnClick(func() {
					if in.Valid() {
						in.Focus()
					}
				})
				well.Style(mygostyle.Radius(theme.RadiusMD), mygostyle.Grow(1), mygostyle.MinWidth(0))
			} else {
				well, in = bui.InputWell(inputID+"-well", theme.Space10, theme.Space10, func() ui.Element {
					ti = ui.TextInputBase(draftSig)
					ti.Placeholder(item.Placeholder).
						OnTextKey(bui.TakeHostChord).Key(inputID).
						Label(item.Label).
						Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.TextColor(pal.Text), mygostyle.CaretColor(pal.Accent), mygostyle.PlaceholderColor(pal.Placeholder))
					if item.Kind == plugins.KindSecret && !secretShown {
						ti.Password(true)
					}
					return ti.Element
				})
				well.Style(mygostyle.Height(theme.HeightControl), mygostyle.Radius(theme.RadiusMD), mygostyle.Grow(1), mygostyle.MinWidth(0))
			}
			inBG, _ := pal.InputSurfaceColors(false, false)
			hoverBG, _ := pal.InputSurfaceColors(false, true)
			well.Style(
				mygostyle.Background(inBG),
				mygostyle.Hover(mygostyle.Background(hoverBG)),
			)
			bui.InputEditMenu(in)
			onFocus := func(focused bool) {
				if bindings != nil && bindings.SetInputFocus != nil {
					if focused {
						bindings.SetInputFocus(item.ID)
					} else {
						bindings.SetInputFocus("")
					}
				}
			}
			onChanged := func() {
				next := draftSig.Peek()
				values[item.ID] = next
				if bindings != nil && bindings.OnDraftChanged != nil {
					bindings.OnDraftChanged(item.ID, next)
				}
				if onChange != nil {
					onChange(item.ID, next, false)
				}
			}
			if ta != nil {
				ta.OnFocus(onFocus)
				ta.OnChange(onChanged)
			}
			if ti != nil {
				ti.OnFocus(func(focused bool) {
					if bindings != nil && bindings.SetInputFocus != nil {
						if focused {
							bindings.SetInputFocus(item.ID)
						} else {
							bindings.SetInputFocus("")
						}
					}
				})
				ti.OnChange(func() {
					next := draftSig.Peek()
					values[item.ID] = next
					if bindings != nil && bindings.OnDraftChanged != nil {
						bindings.OnDraftChanged(item.ID, next)
					}
					if onChange != nil {
						onChange(item.ID, next, false)
					}
				})
			}
			if item.Kind == plugins.KindSecret {
				toggleLbl := theme.Tr("显示", "Show")
				toggleIc := icons.Eye
				if secretShown {
					toggleLbl = theme.Tr("隐藏", "Hide")
					toggleIc = icons.EyeOff
				}
				tBtn := bui.ActionButton("plugin-secret-toggle-"+pluginID+"-"+item.ID, toggleLbl, &toggleIc, bui.ButtonSecondary, false)
				tBtn.OnClick(func() {
					if bindings != nil && bindings.ToggleSecret != nil {
						bindings.ToggleSecret(item.ID)
						bui.Invalidate()
					}
				})
			}
		}
		if item.Layout == "stacked" || multiline {
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6)).Children(func() {
				if strings.TrimSpace(item.Label) != "" {
					renderFieldLabel(item.Label)
				}
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(renderInputControl)
			})
			return
		}
		bui.SettingsRow(item.Label, func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.MaxWidth(theme.AIPanelDefaultWidth), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.End)).Children(renderInputControl)
		})

	case plugins.KindMetrics:
		vpW, _ := bui.WindowSize(c)
		cols := 4
		if len(item.Metrics) < cols {
			cols = len(item.Metrics)
		}
		if vpW > 0 && vpW < 760 && cols > 2 {
			cols = 2
		}
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space12)).Children(func() {
			for i := 0; i < len(item.Metrics); i += cols {
				start := i
				end := min(i+cols, len(item.Metrics))
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Stretch)).Children(func() {
					for j := start; j < end; j++ {
						m := item.Metrics[j]
						bg, border, labelCol, valCol := pal.Shell, pal.Hairline, pal.TextSecondary, pal.Text
						if tone := strings.TrimSpace(m.Tone); tone != "" {
							tc := pal.PerfTileColors(tone)
							bg = tc.BG
							border = tc.Border
							labelCol = tc.SubText
							valCol = tc.TitleText
						}
						// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12, theme.Space16), mygostyle.Gap(theme.Space4), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(border)).Children(func() {
							// TODO(mygo 1.0): .TextColor(labelCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(m.Label).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(labelCol), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
							// TODO(mygo 1.0): .TextColor(valCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(m.Value).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontHeading), mygostyle.FixedLineHeight(theme.LineHeading), mygostyle.FontWeight(mygostyle.Weight(
								theme.WeightControl)), mygostyle.TextColor(valCol), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
						})
					}
				})
			}
		})

	case plugins.KindTreemap:
		if len(item.Tiles) == 0 {
			return
		}
		tmID := item.ID
		if tmID == "" {
			tmID = "treemap"
		}
		var tmState *bui.TreemapState
		if bindings != nil && bindings.TreemapState != nil {
			tmState = bindings.TreemapState(tmID)
		}
		if tmState == nil {
			tmState = &bui.TreemapState{}
		}
		totalBytes := item.TotalBytes
		var sumBytes uint64
		tmItems := make([]bui.TreemapItem, len(item.Tiles))
		for i, t := range item.Tiles {
			colorKey := t.Color
			if colorKey == "" {
				colorKey = t.ID
			}
			// Saturate instead of wrapping so huge tiles cannot sum to ~0.
			if sumBytes > math.MaxUint64-t.Bytes {
				sumBytes = math.MaxUint64
			} else {
				sumBytes += t.Bytes
			}
			entries := make([]bui.TreemapEntry, len(t.Entries))
			for ei, ent := range t.Entries {
				entries[ei] = bui.TreemapEntry{
					Name:  ent.Name,
					Path:  ent.Path,
					Bytes: ent.Bytes,
					Count: ent.Count,
				}
			}
			tmItems[i] = bui.TreemapItem{
				ID:        t.ID,
				ColorKey:  colorKey,
				Label:     t.Label,
				Detail:    t.Detail,
				Bytes:     t.Bytes,
				FileCount: t.FileCount,
				Color:     pal.PerfCategoryColor(colorKey),
				Entries:   entries,
			}
		}
		if totalBytes == 0 {
			totalBytes = sumBytes
		}
		var summary *bui.TreemapSummary
		if item.Summary != nil {
			sMetrics := make([]bui.TreemapSummaryMetric, len(item.Summary.Metrics))
			for i, m := range item.Summary.Metrics {
				sMetrics[i] = bui.TreemapSummaryMetric{Label: m.Label, Value: m.Value}
			}
			summary = &bui.TreemapSummary{
				TotalLabel: item.Summary.TotalLabel,
				TotalValue: item.Summary.TotalValue,
				SubText:    item.Summary.SubText,
				Metrics:    sMetrics,
			}
		}
		keyPrefix := "plugin-treemap-" + pluginID + "-" + tmID
		bui.RenderStorageTreemap(tmState, tmItems, totalBytes, bui.TreemapOptions{
			CanvasKey:       keyPrefix,
			CanvasProbeID:   keyPrefix,
			DetailKey:       keyPrefix + "-detail",
			TileProbePrefix: keyPrefix + "-tile-",
			Summary:         summary,
			OnSelect: func(_ string) {
				if bindings != nil && bindings.OnTreemapSelect != nil {
					bindings.OnTreemapSelect()
				}
			},
		})

	case plugins.KindPreview:
		if item.Preview != nil {
			renderPreviewItem(pluginID, item.Preview)
		}

	case plugins.KindActions:
		renderActionsItem(pluginID, item, values, fb, onAction)

	case plugins.KindKV:
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0)).Children(func() {
			for _, row := range item.Rows {
				rw := row
				renderIconSettingsRow(rw.Icon, rw.Label, func() {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					value := ui.Text(rw.Value).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					bui.WrappedTooltip(value, rw.Tooltip)
				})
			}
		})

	case plugins.KindIconStrip:
		renderIconStrip(item)

	case plugins.KindLogList:
		renderLogListItem(pluginID, item, values, bindings, fb.BusyAction, fb.SidebarLayout, onAction)

	case plugins.KindProgress:
		renderProgressItem(pluginID, item, fb)
	}
}

func channelProgressParts(ap plugins.ActionProgress) (label, metric string) {
	if ap.Total > 0 {
		metric = fmt.Sprintf("%d/%d", ap.Done, ap.Total)
	} else if ap.HasProgress {
		pct := int(math.Round(ap.Progress * 100))
		metric = fmt.Sprintf("%d%%", min(max(pct, 0), 100))
	}
	return strings.TrimSpace(ap.Label), metric
}

func formatChannelProgressText(ap plugins.ActionProgress) string {
	lbl, metric := channelProgressParts(ap)
	switch {
	case lbl != "" && metric != "":
		return lbl + " " + metric
	case lbl != "":
		return lbl
	default:
		return metric
	}
}

func renderProgressItem(pluginID string, item plugins.UIItem, fb ActionFeedback) {
	pal := theme.Ocean()
	live := false
	var ap plugins.ActionProgress
	if item.Channel != "" && fb.BusyAction != "" && len(fb.ChannelProgress) > 0 {
		ap, live = fb.ChannelProgress[item.Channel]
	}

	label := strings.TrimSpace(item.Label)
	statusText := strings.TrimSpace(item.Status)
	metricTag := ""
	isLiveText := false
	tooltip := strings.TrimSpace(item.Tooltip)
	tone := strings.ToLower(strings.TrimSpace(item.Tone))
	pct := float32(0)
	if item.Progress != nil {
		pct = float32(*item.Progress * 100)
	}
	indeterminate := false
	spinning := false

	if live {
		if ap.Tone != "" {
			tone = strings.ToLower(strings.TrimSpace(ap.Tone))
		} else if ap.Running {
			tone = "accent"
		}
		if liveText := formatChannelProgressText(ap); liveText != "" {
			liveLabel, liveMetric := channelProgressParts(ap)
			statusText = liveLabel
			metricTag = liveMetric
			tooltip = liveText
			isLiveText = true
		}
		spinning = ap.Running
		if ap.Total > 0 {
			pct = float32(ap.Done) * 100 / float32(ap.Total)
		} else if ap.HasProgress {
			pct = float32(ap.Progress * 100)
		} else if ap.Running {
			indeterminate = true
		}
	}

	fill := pal.Accent
	statusCol := pal.TextSecondary
	switch tone {
	case "success":
		fill = pal.Success
	case "warning", "warn":
		fill = pal.Warning
		statusCol = pal.Warning
	case "danger", "error":
		fill = pal.Danger
		statusCol = pal.Danger
	case "accent", "info":
		fill = pal.Accent
		if live && spinning {
			statusCol = pal.Accent
		}
	}
	dotCol, showDot := logToneDotColor(pal, tone)

	barKey := fmt.Sprintf("plugin-progress-%s-%s", pluginID, item.ID)
	if strings.TrimSpace(item.ID) == "" {
		barKey = fmt.Sprintf("plugin-progress-%s-%s", pluginID, item.Channel)
	}
	// TODO(mygo 1.0): .Background(pal.Sidebar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	wrap := ui.Column().Key(barKey).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6), mygostyle.Padding(theme.Space10, theme.Space12), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(pal.Sidebar), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline))
	if tooltip != "" {
		bui.WrappedTooltip(wrap, tooltip)
	}
	wrap.Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
			if isLiveText {
				ui.Row().Style(mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center), mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if spinning {
						// TODO(mygo 1.0): .TextColor(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Spinner().Style(mygostyle.FontSize(theme.FontMeta), mygostyle.TextColor(fill), mygostyle.NoShrink(true)).Label(label)
					} else if showDot {
						// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(theme.StoreStatusDotSize), mygostyle.Height(theme.StoreStatusDotSize), mygostyle.Radius(theme.RadiusPill), mygostyle.Background(dotCol), mygostyle.NoShrink(true))
					}
					if label != "" {
						// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(
							theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
					}
					if statusText != "" {
						// TODO(mygo 1.0): .TextColor(statusCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(statusText).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(statusCol), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					}
				})
				if metricTag != "" {
					bui.CountTag(metricTag, tone == "accent")
				}
			} else {
				ui.Row().Style(mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center), mygostyle.MinWidth(0), mygostyle.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if spinning {
						// TODO(mygo 1.0): .TextColor(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Spinner().Style(mygostyle.FontSize(theme.FontMeta), mygostyle.TextColor(fill)).Label(label)
					} else if showDot {
						// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(theme.StoreStatusDotSize), mygostyle.Height(theme.StoreStatusDotSize), mygostyle.Radius(theme.RadiusPill), mygostyle.Background(dotCol), mygostyle.NoShrink(true))
					}
					if label != "" {
						// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(
							theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true))
					}
				})
				if statusText != "" {
					// TODO(mygo 1.0): .TextColor(statusCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(statusText).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(statusCol), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				}
			}
		})
		if indeterminate {
			bui.ProgressBarIndeterminate(barKey+"-indet", theme.Space4, fill)
		} else {
			bui.ProgressBarWithColor(barKey+"-bar", pct, theme.Space4, fill)
		}
	})
}

func renderRowIcon(ic *plugins.UIIcon) {
	if ic == nil {
		return
	}
	pal := theme.Ocean()
	DrawUIIcon(*ic, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
}

// renderIconSettingsRow is bui.SettingsRow with an optional leading icon.
func renderIconSettingsRow(ic *plugins.UIIcon, label string, control func()) {
	if ic == nil {
		bui.SettingsRow(label, control)
		return
	}
	pal := theme.Ocean()
	bui.SettingsRowFrame(ui.Row()).Style(mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
		ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(theme.Space8)).Children(func() {
			renderRowIcon(ic)
			// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.FontWeight(mygostyle.Weight(theme.WeightRegular)), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true), mygostyle.NoShrink(true))
		})
		ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center), mygostyle.Gap(theme.Space12)).Children(control)
	})
}

// renderIconStrip draws a titlebar-like bar of right-aligned icons in their visible order.
func renderIconStrip(item plugins.UIItem) {
	pal := theme.Ocean()
	colors := pal.DuoIconColors(pal.TextSecondary)
	// TODO(mygo 1.0): .Background(pal.Sidebar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.HeightLarge), mygostyle.Padding(theme.Space4, theme.Space8), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(pal.Sidebar), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline), mygostyle.Align(mygostyle.Center), mygostyle.Gap(theme.Space4)).Children(func() {
		if strings.TrimSpace(item.Label) != "" {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(item.Label).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.Ellipsis("…"))
		}
		ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center), mygostyle.Gap(theme.Space4)).Children(func() {
			if len(item.Icons) == 0 {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(item.EmptyText).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
				return
			}
			for _, ic := range item.Icons {
				icon := ic
				if icon.Chip != "" {
					chip := DrawUIChip(icon)
					if icon.Tooltip != "" {
						bui.WrappedTooltip(chip, icon.Tooltip)
					}
					continue
				}
				box := ui.Box().Style(mygostyle.Width(theme.HeightChrome), mygostyle.Height(theme.HeightChrome), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					DrawUIIcon(icon, theme.IconChrome, colors)
				})
				if icon.Tooltip != "" {
					bui.WrappedTooltip(box, icon.Tooltip)
				}
			}
		})
	})
}

func logVisualWidth(s string) int {
	w := 0
	for _, r := range s {
		if r > 0x7f {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func logToneDotColor(pal theme.Palette, tone string) (mygostyle.Color, bool) {
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "":
		return mygostyle.Transparent, false
	case "success":
		return pal.Success, true
	case "danger", "error":
		return pal.Danger, true
	case "warning", "warn":
		return pal.Warning, true
	case "info", "accent":
		return pal.Accent, true
	default:
		return pal.PerfTileColors(tone).Dot, true
	}
}

func logToneBarColor(pal theme.Palette, tone string) mygostyle.Color {
	t := strings.ToLower(strings.TrimSpace(tone))
	if t == "" {
		return pal.Hover
	}
	return pal.PerfTileColors(t).BarBG
}

func renderLogListItem(

	pluginID string,
	item plugins.UIItem,
	values map[string]any,
	bindings *InputBindings,
	busyAction string,
	sidebar bool,
	onAction func(actionID string, currentValues map[string]any),
) {
	renderBody := func() {
		if item.Variant == "timeline" {
			renderLogTimeline(pluginID, item, values, bindings, busyAction, sidebar, onAction)
			return
		}
		renderLogEntries(pluginID, item, values, bindings, busyAction, sidebar, onAction)
	}
	if strings.TrimSpace(item.Label) != "" {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8)).Children(func() {
			renderFieldLabel(item.Label)
			renderBody()
		})
		return
	}
	renderBody()
}

func renderLogTimeline(

	pluginID string,
	item plugins.UIItem,
	values map[string]any,
	bindings *InputBindings,
	busyAction string,
	sidebar bool,
	onAction func(actionID string, currentValues map[string]any),
) {
	pal := theme.Ocean()
	if len(item.Entries) == 0 {
		if strings.TrimSpace(item.EmptyText) != "" {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(item.EmptyText).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
		}
		return
	}

	configColors := pal.PerfTileColors("config")
	spanBG := configColors.BarBG
	spanHoverBG := pal.Hover
	spanBadgeBorder := pal.Hairline
	dottedColor := pal.BtnBorder
	if !pal.Dark {
		spanHoverBG = pal.TooltipPillBG
		spanBadgeBorder = pal.TooltipDivider
	}

	timeColW := float32(48)
	if sidebar {
		timeColW = 42
	}
	railColW := float32(20)
	total := len(item.Entries)

	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0)).Children(func() {
		for idx, entry := range item.Entries {
			e := entry
			isFirst := idx == 0
			isLast := idx == total-1
			isSpan := e.Kind == "span"
			rowKey := fmt.Sprintf("plugin-tl-%s-%s-%d", pluginID, item.ID, idx)

			dotColor, hasDot := logToneDotColor(pal, e.Tone)
			if !hasDot {
				dotColor = pal.Accent
			}
			toneLower := strings.ToLower(strings.TrimSpace(e.Tone))
			isHollow := toneLower == "danger" || toneLower == "error" || toneLower == "warning" || toneLower == "warn"
			timeColor := pal.TextSecondary
			if toneLower == "danger" || toneLower == "error" {
				timeColor = pal.Danger
			}

			ui.Row().Key(rowKey).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Stretch)).Children(func() {
				// 1. Left time column
				timePadTop := float32(10)
				if isSpan {
					timePadTop = 16
				}
				ui.Row().Style(mygostyle.Width(timeColW), mygostyle.NoShrink(true), mygostyle.Justify(mygostyle.End), mygostyle.Padding(timePadTop, 0, 0, 0)).Children(func() {
					if strings.TrimSpace(e.Time) != "" {
						// TODO(mygo 1.0): .TextColor(timeColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(e.Time).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(timeColor), mygostyle.SingleLine(true))
					}
				})

				// 2. Center vertical rail (solid line + dot, or dotted line for quiet spans)
				ui.Box().Style(mygostyle.Width(railColW), mygostyle.NoShrink(true)).Draw(func(p *ui.Painter, bounds ui.Rect) {
					cx := bounds.X + bounds.W/2
					if isSpan {
						yStart := bounds.Y + 2
						yEnd := bounds.Y + bounds.H - 2
						if isFirst {
							yStart = bounds.Y + 10
						}
						if isLast {
							yEnd = bounds.Y + bounds.H - 10
						}
						for y := yStart; y+2 <= yEnd; y += 5 {
							p.Fill(ui.Rect{X: cx - 1, Y: y, W: 2, H: 2}, dottedColor, 1)
						}
						return
					}
					dotCY := bounds.Y + 18
					dotR := float32(4.5)
					if !isFirst {
						topH := (dotCY - dotR - 2) - bounds.Y
						if topH > 0 {
							p.Fill(ui.Rect{X: cx - 1, Y: bounds.Y, W: 2, H: topH}, pal.Hairline, 0)
						}
					}
					if !isLast {
						botY := dotCY + dotR + 2
						botH := (bounds.Y + bounds.H) - botY
						if botH > 0 {
							p.Fill(ui.Rect{X: cx - 1, Y: botY, W: 2, H: botH}, pal.Hairline, 0)
						}
					}
					p.Fill(ui.Rect{X: cx - dotR, Y: dotCY - dotR, W: dotR * 2, H: dotR * 2}, dotColor, dotR)
					if isHollow {
						innerR := dotR - 2
						p.Fill(ui.Rect{X: cx - innerR, Y: dotCY - innerR, W: innerR * 2, H: innerR * 2}, pal.Card, innerR)
					}
				})

				// 3. Right content column
				if isSpan {
					hasDetails := len(e.Details) > 0
					spanStateKey := fmt.Sprintf("__log_span__:%s:%s:%s:%s", item.ID, e.Time, e.Span, e.Badge)
					expanded := false
					if hasDetails && bindings != nil && bindings.IsCardExpanded != nil {
						expanded = bindings.IsCardExpanded(spanStateKey, true)
					}
					ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space6, 0, theme.Space6, 0)).Children(func() {
						// TODO(mygo 1.0): .Background(spanBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						card := ui.Column().Key(rowKey+"-span").Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(spanBG))
						card.Children(func() {
							var hdr ui.Element
							if hasDetails {
								hdr = ui.ButtonBase().Key(rowKey+"-btn").Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space8, theme.Space12), mygostyle.Gap(theme.Space10), mygostyle.Radius(theme.RadiusMD), mygostyle.Align(mygostyle.Center), mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Hover(mygostyle.Background(spanHoverBG))).Label(e.Title)
							} else {
								hdr = ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space8, theme.Space12), mygostyle.Gap(theme.Space10), mygostyle.Align(mygostyle.Center))
							}
							if tip := strings.TrimSpace(e.Tooltip); tip != "" {
								bui.WrappedTooltip(hdr, tip)
							}
							hdr.Children(func() {
								if strings.TrimSpace(e.Badge) != "" {
									ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, theme.Space8, 0, theme.Space8), mygostyle.Radius(theme.RadiusSM), mygostyle.Background(pal.Card), mygostyle.BorderWidth(1), mygostyle.BorderColor(spanBadgeBorder), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
										ui.Text(e.Badge).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.FontWeight(mygostyle.Weight(
											theme.WeightControl)), mygostyle.TextColor(pal.Accent), mygostyle.SingleLine(true))
									})
								}
								ui.Text(e.Title).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
								if strings.TrimSpace(e.Span) != "" {
									ui.Text(e.Span).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
								}
								if hasDetails {
									chev := icons.ChevronDown
									if expanded {
										chev = icons.ChevronUp
									}
									icons.DrawAnimated(chev, theme.IconInline, pal.HoverIconColors(false), false)
								}
							})
							if hasDetails {
								hdr.OnClick(func() {
									if bindings != nil && bindings.ToggleCardExpanded != nil {
										bindings.ToggleCardExpanded(spanStateKey, true)
										bui.Invalidate()
									}
								})
							}
							if expanded && hasDetails {
								// TODO(mygo 1.0): .Background(spanBadgeBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(spanBadgeBorder))
								ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Padding(theme.Space8, theme.Space12), mygostyle.Gap(theme.Space6)).Children(func() {
									for _, det := range e.Details {
										// TODO(mygo 1.0): .Background(pal.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, theme.Space8, 0, theme.Space8), mygostyle.Radius(theme.RadiusSM), mygostyle.Background(pal.Card), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
											// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(det).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
										})
									}
								})
							}
						})
					})
					return
				}

				actID := strings.TrimSpace(e.ActionID)
				clickable := actID != "" && onAction != nil
				var content ui.Element
				padBot := theme.Space10
				if isLast {
					padBot = theme.Space4
				}
				if clickable {
					content = ui.ButtonBase().Key(rowKey+"-act").Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space8, theme.Space6, padBot, theme.Space6), mygostyle.Radius(theme.RadiusSM), mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Hover(mygostyle.Background(pal.Hover))).Disabled(busyAction != "").Label(e.Title)
				} else {
					content = ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space8, 0, padBot, 0))
				}
				if tip := strings.TrimSpace(e.Tooltip); tip != "" {
					bui.WrappedTooltip(content, tip)
				}
				content.Children(func() {
					ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space4)).Children(func() {
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(func() {
							ui.Text(e.Title).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.TextColor(pal.Text), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
							if strings.TrimSpace(e.Status) != "" {
								statusColor := pal.TextSecondary
								if toneLower == "danger" || toneLower == "error" {
									statusColor = pal.Danger
								}
								ui.Text(e.Status).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(statusColor), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
							}
						})
						if strings.TrimSpace(e.SubText) != "" {
							ui.Text(e.SubText).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
						}
						if len(e.Tags) > 0 {
							ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Gap(theme.Space6), mygostyle.Padding(theme.Space2, 0, 0, 0)).Children(func() {
								for _, tag := range e.Tags {
									ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, theme.Space8, 0, theme.Space8), mygostyle.Radius(theme.RadiusSM), mygostyle.Background(pal.Shell), mygostyle.Align(mygostyle.Center), mygostyle.MinWidth(0), mygostyle.Shrink(1)).Children(func() {
										ui.Text(tag).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.Text), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
									})
								}
							})
						}
					})
				})
				if clickable && busyAction == "" {
					content.OnClick(func() {
						onAction(actID, cloneValues(values))
					})
				}
			})
		}
	})
}

var (
	logListStateMu sync.Mutex
	logListStates  = map[string]*logListCopyState{}
)

type logListCopyState struct {
	RowIndex         int
	Key              string
	CopiedUntil      time.Time
	HoveredThumbKey  string
	HoveredThumbRect ui.Rect
	ThumbRects       map[string]ui.Rect
}

func getLogListCopyState(scopeKey string) *logListCopyState {
	logListStateMu.Lock()
	defer logListStateMu.Unlock()
	st, ok := logListStates[scopeKey]
	if !ok {
		st = &logListCopyState{RowIndex: -1, ThumbRects: map[string]ui.Rect{}}
		logListStates[scopeKey] = st
	}
	return st
}

func renderLogThumbZoomOverlay(

	pal theme.Palette,
	rowKey string,
	thumbRect ui.Rect,
	asset logMediaAsset,
	fileName string,
) {
	c := ui.Current()
	if c == nil || thumbRect.W <= 0 || asset.Image == nil {
		return
	}
	vpW, vpH := bui.WindowSize(c)
	maxW := float32(280)
	maxH := float32(220)
	if vpW > theme.Space24*2 {
		maxW = min(maxW, max(vpW-theme.Space24*2, 120))
	}
	if vpH > 120 {
		maxH = min(maxH, max(vpH-100, 100))
	}
	sw, sh := ui.ImageSize(asset.Image)
	drawW, drawH := float32(200), float32(140)
	if sw > 0 && sh > 0 {
		scale := min(maxW/sw, maxH/sh)
		if scale > 1 {
			scale = min(scale, 3)
			if sw*scale < 120 && sh*scale < 120 {
				up := min(120/max(sw, sh), min(maxW/sw, maxH/sh))
				scale = max(scale, up)
			}
		}
		drawW = max(float32(math.Round(float64(sw*scale))), 64)
		drawH = max(float32(math.Round(float64(sh*scale))), 64)
	}
	glassShell := theme.GlassShellEnabled()
	pad, frameRadius := theme.Space6, theme.RadiusMD
	frameBG, frameBorder := pal.Shell, pal.Hairline
	if glassShell {
		pad = theme.GlassShellPad
		frameRadius = theme.RadiusSlab - pad
		g := pal.Glass(false)
		frameBG, frameBorder = g.ControlBG, g.ControlBorder
		if theme.GlassUsesOpaqueSurface(c.Preferences()) {
			frameBG = frameBG.Over(pal.Card)
			frameBorder = pal.GlassOutlineOn(frameBG)
		}
	}
	cardW := drawW + pad*2
	cardH := drawH + pad*2 + 24
	left := thumbRect.X
	if vpW > 0 && left+cardW > vpW-theme.Space8 {
		left = max(theme.Space8, vpW-theme.Space8-cardW)
	}
	top := thumbRect.Y + thumbRect.H + theme.Space6
	if vpH > 0 && top+cardH > vpH-theme.Space8 {
		top = max(theme.Space8, thumbRect.Y-theme.Space6-cardH)
	}
	zoomGeom := bui.OverlayGeom{X: left, Y: top}
	bui.PersistentOverlay(rowKey+"-zoom-pop", zoomGeom, nil, func(slot *bui.OverlaySlot) {
		card := ui.Column().Key(rowKey+"-zoom-pop").
			IgnoreInput(true).
			Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Dynamic(func() mygostyle.Attr {
				g := slot.Geom()
				return mygostyle.Of(mygostyle.Left(g.X), mygostyle.Top(g.Y))
			}), mygostyle.Padding(pad), mygostyle.Gap(theme.Space6))

		if glassShell {
			bui.FloatingSurface(card, bui.FloatingLightboxCard).Style(bui.PopupTransition())
		} else {
			bui.PopoverSurface(card).Style(bui.PopupTransition())
		}
		card.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *bui.OverlaySlot) {
		frame := ui.Box().Style(mygostyle.Width(drawW), mygostyle.Height(drawH), mygostyle.Radius(frameRadius), mygostyle.Overflow(mygostyle.Clip), mygostyle.Background(frameBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(frameBorder), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
		frame.Children(func() {
			img := asset.Image
			ui.Image(func() ui.ImageSource { return img }).Fit(ui.Contain).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
		})
		if strings.TrimSpace(fileName) != "" || (sw > 0 && sh > 0) {
			ui.Row().Style(mygostyle.Width(drawW), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				if strings.TrimSpace(fileName) != "" {
					ui.Text(fileName).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…")).TruncateMiddle()
				}
				if sw > 0 && sh > 0 {
					dims := fmt.Sprintf("%d×%d", int(math.Round(float64(sw))), int(math.Round(float64(sh))))
					ui.Text(dims).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMicro), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
				}
			})
		}
	})
}

func renderLogEntries(

	pluginID string,
	item plugins.UIItem,
	values map[string]any,
	bindings *InputBindings,
	busyAction string,
	sidebar bool,
	onAction func(actionID string, currentValues map[string]any),
) {
	c := ui.Current()
	pal := theme.Ocean()
	if len(item.Entries) == 0 {
		if strings.TrimSpace(item.EmptyText) != "" {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(item.EmptyText).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
		}
		return
	}

	canCopyClipboard := bindings == nil || bindings.CanCopyClipboard
	hasStatus := false
	hasTime := false
	anyCopyable := false
	allArrow := true
	maxStatusW := 0
	maxTimeW := 0
	for _, e := range item.Entries {
		st := strings.TrimSpace(e.Status)
		tm := strings.TrimSpace(e.Time)
		if canCopyClipboard && strings.TrimSpace(e.CopyText) != "" {
			anyCopyable = true
			hasStatus = true
			allArrow = false
		}
		if st != "" {
			hasStatus = true
			if st != "→" {
				allArrow = false
			}
			if w := logVisualWidth(st); w > maxStatusW {
				maxStatusW = w
			}
		} else {
			allArrow = false
		}
		if tm != "" {
			hasTime = true
			if w := logVisualWidth(tm); w > maxTimeW {
				maxTimeW = w
			}
		}
	}

	var statusColW float32
	if hasStatus && !allArrow {
		statusColW = float32(maxStatusW)*7.5 + 8
		if anyCopyable {
			minCopyW := float32(68)
			if sidebar {
				minCopyW = 58
			}
			if statusColW < minCopyW {
				statusColW = minCopyW
			}
		}
		if statusColW < 48 {
			statusColW = 48
		}
		if statusColW > 132 {
			statusColW = 132
		}
	}
	var timeColW float32
	if hasTime && !allArrow {
		timeColW = float32(maxTimeW)*7.5 + 8
		minTime := float32(56)
		if sidebar {
			minTime = 36
		}
		if timeColW < minTime {
			timeColW = minTime
		}
		if timeColW > 148 {
			timeColW = 148
		}
	}

	rowRadius := theme.RadiusSM
	rowPadX := theme.Space10
	rowGap := theme.Space12
	rowBG := pal.Sidebar
	titleSize := theme.FontSmall
	titleLine := theme.LineSmall
	if sidebar {
		rowRadius = theme.RadiusMD
		rowPadX = theme.Space8
		rowGap = theme.Space8
		rowBG = mygostyle.Transparent
		titleSize = theme.FontBody
		titleLine = theme.LineBody
	}

	glassShell := theme.GlassShellEnabled()
	if glassShell {
		rowRadius = theme.RadiusListG
		rowBG = mygostyle.Transparent
	}
	listCol := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space6))
	copyState := getLogListCopyState(pluginID + ":" + item.ID)
	now := c.Now()
	if anyCopyable && copyState != nil && !copyState.CopiedUntil.IsZero() {
		if now.Before(copyState.CopiedUntil) {
			if rem := copyState.CopiedUntil.Sub(now); rem > 0 {
				bui.ScheduleInvalidate(rem + 5*time.Millisecond)
			}
		} else {
			copyState.RowIndex = -1
			copyState.Key = ""
			copyState.CopiedUntil = time.Time{}
		}
	}

	listCol.Children(func() {
		for idx, entry := range item.Entries {
			rowIdx := idx
			e := entry
			rowKey := fmt.Sprintf("plugin-log-%s-%s-%d", pluginID, item.ID, rowIdx)
			copyText := strings.TrimSpace(e.CopyText)
			canCopy := canCopyClipboard && copyText != ""
			actID := strings.TrimSpace(e.ActionID)
			clickable := canCopy || (actID != "" && onAction != nil)
			rowDisabled := !canCopy && busyAction != ""

			spec := classifyLogEntryMedia(e)
			if allArrow {
				spec = logEntryMediaSpec{}
			}

			rowHeight := theme.HeightControl
			thumbSize := theme.IconButtonBox
			thumbIconSize := theme.IconAction
			if spec.HasBox {
				if sidebar {
					rowHeight = theme.HeightControl
					thumbSize = theme.IconButtonBox
					thumbIconSize = theme.IconAction
				} else {
					rowHeight = theme.SettingsRowHeight
					thumbSize = theme.HeightControl
					thumbIconSize = theme.IconRow
				}
			}

			var asset logMediaAsset
			if spec.HasBox && spec.FetchImage {
				asset = resolveLogMediaAsset(bindings, spec.MediaURL, bui.CurrentServices())
			}

			copyKey := copyText + "\x00" + e.Title + "\x00" + e.Time
			isCopied := canCopy && copyState != nil && copyState.RowIndex == rowIdx && copyState.Key == copyKey &&
				!copyState.CopiedUntil.IsZero() && now.Before(copyState.CopiedUntil)

			itemPadX := rowPadX
			if glassShell && !sidebar && e.Ratio <= 0 {
				itemPadX = theme.Space4
			}

			var row ui.Element
			if clickable {
				row = ui.ButtonBase().Key(rowKey).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Height(rowHeight), mygostyle.Padding(0, itemPadX, 0, itemPadX), mygostyle.Gap(rowGap), mygostyle.Radius(rowRadius), mygostyle.Background(rowBG), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Cursor(mygostyle.CursorPointer)).Disabled(rowDisabled).Label(e.Title)
				if e.Ratio <= 0 && !glassShell {
					row.Style(
						mygostyle.Hover(mygostyle.Background(pal.Hover)),
						mygostyle.Pressed(mygostyle.Background(pal.Selected)),
					)
				}
			} else {
				row = ui.Row().Key(rowKey).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Height(rowHeight), mygostyle.Padding(0, itemPadX, 0, itemPadX), mygostyle.Gap(rowGap), mygostyle.Radius(rowRadius), mygostyle.Background(rowBG), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween))
				if e.Ratio <= 0 && !glassShell {
					row.Style(mygostyle.Hover(mygostyle.Background(pal.Hover)))
				}
			}
			if glassShell && e.Ratio <= 0 {
				bui.GlassListRowSurface(row, isCopied, false)
			}

			if e.Ratio > 0 {
				ratio := float32(e.Ratio)
				if ratio < 0.04 {
					ratio = 0.04
				}
				if ratio > 1 {
					ratio = 1
				}
				barColor := logToneBarColor(pal, e.Tone)
				row.Draw(func(p *ui.Painter, bounds ui.Rect) {
					w := bounds.W * ratio
					if w >= 2 {
						p.Fill(ui.Rect{X: bounds.X, Y: bounds.Y, W: w, H: bounds.H}, barColor, rowRadius)
					}
				})
			}

			attachRowClick := func(el ui.Element) {
				if !clickable {
					return
				}
				el.OnClick(func() {
					if canCopy {
						c.WriteClipboard(copyText)
						if copyState != nil {
							copyState.RowIndex = rowIdx
							copyState.Key = copyKey
							copyState.CopiedUntil = c.Now().Add(1500 * time.Millisecond)
							bui.ScheduleInvalidate(1505 * time.Millisecond)
						}
						bui.Invalidate()
					} else if !rowDisabled && onAction != nil {
						onAction(actID, cloneValues(values))
					}
				})
			}

			if allArrow {
				if tip := strings.TrimSpace(e.Tooltip); tip != "" {
					bui.WrappedTooltip(row, tip)
				}
				row.Children(func() {
					ui.Text(e.Title).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					ui.Text("→").Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.Accent), mygostyle.NoShrink(true), mygostyle.SingleLine(true))
					ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center)).Children(func() {
						ui.Text(e.Time).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.Text), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					})
				})
				attachRowClick(row)
				continue
			}

			dotColor, showDot := logToneDotColor(pal, e.Tone)
			if e.Ratio > 0 {
				showDot = false
			}
			toneLower := strings.ToLower(strings.TrimSpace(e.Tone))

			var thumbEl ui.Element
			var infoEl ui.Element

			row.Children(func() {
				if spec.HasBox {
					thumb := ui.Box().Key(rowKey+"-thumb").Style(mygostyle.Width(thumbSize), mygostyle.Height(thumbSize), mygostyle.NoShrink(true), mygostyle.Radius(theme.RadiusSM), mygostyle.Overflow(mygostyle.Clip), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
					thumbEl = thumb
					if glassShell {
						bui.ChipSurface(thumb, false).Style(mygostyle.Width(thumbSize), mygostyle.Height(thumbSize), mygostyle.Padding(0), mygostyle.Radius(theme.RadiusSM))
						if asset.Image != nil {
							thumb.Style(mygostyle.Hover(mygostyle.BorderWidth(theme.GlassBorderWidth), mygostyle.BorderColor(pal.Accent)))
						}
					} else {
						thumb.Style(mygostyle.Background(pal.Card), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline))
						if asset.Image != nil {
							thumb.Style(mygostyle.Hover(mygostyle.BorderColor(pal.Accent)))
						}
					}
					if asset.Image != nil {
						rk := rowKey
						thumb.DrawOver(func(_ *ui.Painter, bounds ui.Rect) {
							copyState.ThumbRects[rk] = bounds
						})
						thumb.OnHover(func(in bool) {
							if in {
								copyState.HoveredThumbKey = rk
								copyState.HoveredThumbRect = copyState.ThumbRects[rk]
							} else if copyState.HoveredThumbKey == rk {
								copyState.HoveredThumbKey = ""
							}
							bui.Invalidate()
						})
					}
					thumb.Children(func() {
						switch {
						case asset.Image != nil:
							img := asset.Image
							ui.Image(func() ui.ImageSource { return img }).Fit(ui.Cover).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
						case asset.Loading:
							icons.Draw(icons.Image, thumbIconSize, pal.DuoIconColors(pal.TextSecondary))
						default:
							icons.DrawAnimated(spec.Icon, thumbIconSize, pal.DuoIconColors(pal.TextSecondary), false)
						}
					})
				}

				info := ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(mygostyle.Fill), mygostyle.Gap(rowGap), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween))
				infoEl = info
				info.Children(func() {
					ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(func() {
						if !spec.HasBox && showDot {
							ui.Box().Style(mygostyle.Width(theme.Space6), mygostyle.Height(theme.Space6), mygostyle.Radius(theme.RadiusPill), mygostyle.Background(dotColor), mygostyle.NoShrink(true))
						}
						ui.Text(e.Title).Style(mygostyle.FontSize(titleSize), mygostyle.FixedLineHeight(titleLine), mygostyle.TextColor(pal.Text), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
						if strings.TrimSpace(e.SubText) != "" {
							ui.Text(e.SubText).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.Shrink(2), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
						}
					})
					if hasStatus || hasTime {
						meta := ui.Row().Style(mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true))
						if glassShell {
							meta.Style(mygostyle.Gap(theme.Space6), mygostyle.Shrink(1), mygostyle.MinWidth(0))
						}
						meta.Children(func() {
							if hasStatus {
								status := ui.Row().Style(mygostyle.Width(statusColW), mygostyle.Gap(theme.Space4), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true))
								if glassShell {
									status.Style(mygostyle.Shrink(1), mygostyle.MinWidth(0))
								}
								status.Children(func() {
									switch {
									case isCopied:
										icons.Draw(icons.Check, theme.IconMicro, pal.MinimalIconColors(pal.Success))
										ui.Text(theme.Tr("已复制", "Copied")).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.FontWeight(mygostyle.Weight(
											theme.WeightControl)), mygostyle.TextColor(pal.Success), mygostyle.SingleLine(true))
									case strings.TrimSpace(e.Status) != "":
										if spec.HasBox && showDot {
											ui.Box().Style(mygostyle.Width(theme.Space6), mygostyle.Height(theme.Space6), mygostyle.Radius(theme.RadiusPill), mygostyle.Background(dotColor), mygostyle.NoShrink(true))
										}
										statusCol := pal.TextSecondary
										if toneLower == "danger" || toneLower == "error" {
											statusCol = pal.Danger
										}
										ui.Text(e.Status).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(statusCol), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
									}
								})
							}
							if hasTime {
								timeLabel := ui.Row().Style(mygostyle.Width(timeColW), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true))
								if glassShell {
									timeLabel.Style(mygostyle.Shrink(1), mygostyle.MinWidth(0))
								}
								timeLabel.Children(func() {
									if strings.TrimSpace(e.Time) != "" {
										if sidebar {
											ui.Text(e.Time).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
										} else {
											ui.Text(e.Time).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
										}
									}
								})
							}
						})
					}
				})
			})

			tip := strings.TrimSpace(e.Tooltip)
			if tip == "" && canCopy {
				tip = copyText
			}
			if asset.Image != nil && thumbEl.Valid() {
				if tip != "" && infoEl.Valid() {
					if canCopy {
						bui.TooltipCard(infoEl, bui.TooltipCardSpec{
							Placement: bui.TooltipAbove,
							Body:      tip,
							Note:      theme.Tr("点击复制链接", "Click to copy link"),
						})
					} else {
						bui.WrappedTooltip(infoEl, tip)
					}
				}
				if copyState.HoveredThumbKey == rowKey {
					renderLogThumbZoomOverlay(pal, rowKey, copyState.HoveredThumbRect, asset, spec.FileName)
				}
			} else if tip != "" {
				if canCopy {
					bui.TooltipCard(row, bui.TooltipCardSpec{
						Placement: bui.TooltipAbove,
						Body:      tip,
						Note:      theme.Tr("点击复制链接", "Click to copy link"),
					})
				} else {
					bui.WrappedTooltip(row, tip)
				}
			}

			attachRowClick(row)
		}
	})
}

func renderPreviewItem(pluginID string, pv *plugins.UIPreview) {
	pal := theme.Ocean()
	pcol := pal.PluginPreview(pv.Palette)

	// TODO(mygo 1.0): .Background(pcol.OuterBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(pcol.OuterBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	frame := ui.Column().Key("plugin-preview-"+pluginID+"-"+pv.Title).
		Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space16), mygostyle.Gap(theme.Space12), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(pcol.OuterBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(pcol.OuterBorder))

	frame.Children(func() {
		// Meta header bar: Title + Badge + resolved Subtitle (e.g. target path in ~/Downloads)
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space4)).Children(func() {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pv.Title).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.FontWeight(mygostyle.Weight(
					theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if strings.TrimSpace(pv.Badge) != "" {
					// TODO(mygo 1.0): .Background(pal.Selected) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Height(theme.HeightMicro), mygostyle.Padding(0, theme.Space8, 0, theme.Space8), mygostyle.Radius(theme.RadiusPill), mygostyle.Background(pal.Selected), mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Transparent), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(pv.Badge).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.FontWeight(mygostyle.Weight(
							theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true))
					})
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if strings.TrimSpace(pv.Subtitle) != "" {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pv.Subtitle).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			}
		})

		switch pv.Variant {
		case "cards":
			renderPreviewCards(pv, pcol)
		case "diff":
			renderPreviewDiff(pv, pcol)
		case "article":
			renderPreviewArticle(pv, pcol)
		default:
			renderPreviewPlan(pv, pcol)
		}
	})
}

func renderPreviewArticle(pv *plugins.UIPreview, pcol theme.PluginPreviewColors) {
	// TODO(mygo 1.0): .Background(pcol.CanvasBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(pcol.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space16), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(pcol.CanvasBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(pcol.CardBorder)).Children(func() {
		// TODO(mygo 1.0): .Background(pcol.CardBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(pcol.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space16, theme.Space20), mygostyle.Gap(theme.Space10), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(pcol.CardBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(pcol.CardBorder)).Children(func() {
			lines := splitPreviewLines(pv.Body, 14)
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, rawLine := range lines {
				line := strings.TrimSpace(rawLine)
				if line == "" {
					continue
				}
				switch {
				case strings.HasPrefix(line, "# "):
					// TODO(mygo 1.0): .TextColor(pcol.TitleFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strings.TrimSpace(strings.TrimPrefix(line, "# "))).
						Style(mygostyle.FontSize(theme.FontHeading), mygostyle.FixedLineHeight(theme.LineHeading), mygostyle.FontWeight(mygostyle.Weight(
							theme.WeightTitle)), mygostyle.TextColor(pcol.TitleFG))
				case strings.HasPrefix(line, "## "):
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(func() {
						// TODO(mygo 1.0): .Background(pcol.AccentFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(theme.EdgeStripIdleWidth), mygostyle.Height(theme.FontTitle), mygostyle.Radius(theme.RadiusXS), mygostyle.Background(pcol.AccentFG), mygostyle.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(pcol.AccentFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(strings.TrimSpace(strings.TrimPrefix(line, "## "))).
							Style(mygostyle.FontSize(theme.FontTitle), mygostyle.FixedLineHeight(theme.LineTitle), mygostyle.FontWeight(mygostyle.Weight(
								theme.WeightTitle)), mygostyle.TextColor(pcol.AccentFG), mygostyle.Grow(1), mygostyle.MinWidth(0))
					})
				case strings.HasPrefix(line, "> "):
					// TODO(mygo 1.0): .Background(pcol.AccentSoft) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space8, theme.Space12), mygostyle.Gap(theme.Space8), mygostyle.Radius(theme.RadiusSM), mygostyle.Background(pcol.AccentSoft), mygostyle.Align(mygostyle.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pcol.BodyFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(strings.TrimSpace(strings.TrimPrefix(line, "> "))).
							Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pcol.BodyFG), mygostyle.Grow(1), mygostyle.MinWidth(0))
					})
				case strings.HasPrefix(line, "[") && strings.Contains(line, "] "):
					// TODO(mygo 1.0): .TextColor(pcol.MutedFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(line).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pcol.MutedFG))
				default:
					// TODO(mygo 1.0): .TextColor(pcol.BodyFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(line).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.TextColor(pcol.BodyFG))
				}
			}
		})
	})
}

func renderPreviewCards(pv *plugins.UIPreview, pcol theme.PluginPreviewColors) {
	c := ui.Current()
	if len(pv.Cards) == 0 {
		renderPreviewArticle(pv, pcol)
		return
	}
	vpW, _ := bui.WindowSize(c)
	cols := 3
	if len(pv.Cards) < cols {
		cols = len(pv.Cards)
	}
	if vpW > 0 && vpW < 820 && cols > 2 {
		cols = 2
	}
	// TODO(mygo 1.0): .Background(pcol.CanvasBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(pcol.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12), mygostyle.Gap(theme.Space12), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(pcol.CanvasBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(pcol.CardBorder)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := 0; i < len(pv.Cards); i += cols {
			start := i
			end := min(i+cols, len(pv.Cards))
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Stretch)).Children(func() {
				for j := start; j < end; j++ {
					card := pv.Cards[j]
					cardBG := pcol.CardBG
					if j == 0 && len(pv.Cards) > 1 {
						cardBG = pcol.AccentSoft
					}
					// TODO(mygo 1.0): .Background(cardBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(pcol.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12, theme.Space16), mygostyle.Gap(theme.Space8), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(cardBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(pcol.CardBorder)).Children(func() {
						if strings.TrimSpace(card.Badge) != "" {
							// TODO(mygo 1.0): .TextColor(pcol.MutedFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(card.Badge).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pcol.MutedFG), mygostyle.SingleLine(true))
						}
						// TODO(mygo 1.0): .TextColor(pcol.AccentFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(card.Title).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.FontWeight(mygostyle.Weight(
							theme.WeightControl)), mygostyle.TextColor(pcol.AccentFG), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
						for _, ln := range splitPreviewLines(card.Body, 5) {
							if strings.TrimSpace(ln) == "" {
								continue
							}
							// TODO(mygo 1.0): .TextColor(pcol.BodyFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(ln).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pcol.BodyFG))
						}
					})
				}
			})
		}
	})
}

func renderPreviewDiff(pv *plugins.UIPreview, pcol theme.PluginPreviewColors) {
	pal := theme.Ocean()
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space10)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(pv.Before) != "" {
			// TODO(mygo 1.0): .Background(pcol.BeforeBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(pcol.BeforeBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space10, theme.Space12), mygostyle.Gap(theme.Space4), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(pcol.BeforeBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(pcol.BeforeBorder)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(theme.Tr("处理前", "Before")).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(
					theme.WeightControl)), mygostyle.TextColor(pal.TextSecondary))
				for _, ln := range splitPreviewLines(pv.Before, 6) {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(ln).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(pv.After) != "" {
			// TODO(mygo 1.0): .Background(pcol.AfterBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space10, theme.Space12), mygostyle.Gap(theme.Space4), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(pcol.AfterBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(theme.Tr("处理后", "After")).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.FontWeight(mygostyle.Weight(
					theme.WeightControl)), mygostyle.TextColor(pal.Accent))
				for _, ln := range splitPreviewLines(pv.After, 6) {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(ln).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.Text))
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(pv.Body) != "" {
			for _, ln := range splitPreviewLines(pv.Body, 6) {
				if strings.TrimSpace(ln) == "" {
					continue
				}
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(ln).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
			}
		}
	})
}

func renderPreviewPlan(pv *plugins.UIPreview, pcol theme.PluginPreviewColors) {
	pal := theme.Ocean()
	bg, fg, muted := planListColors(pal, pv.Palette, pcol)
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12, theme.Space16), mygostyle.Gap(theme.Space6), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline)).Children(func() {
		lines := splitPreviewLines(pv.Body, 10)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(lines) == 0 {
			// TODO(mygo 1.0): .TextColor(muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(pv.Title).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(muted))
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, ln := range lines {
			trimmed := strings.TrimSpace(ln)
			if trimmed == "" {
				continue
			}
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(trimmed).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(fg))
		}
	})
}

// planListColors keeps an operational change list on the app surface. paper and
// warm are fixed light sheets; using them in dark mode paints light text on white.
func planListColors(pal theme.Palette, preset string, pcol theme.PluginPreviewColors) (bg, fg, muted mygostyle.Color) {
	if pal.Dark && (preset == "paper" || preset == "warm") {
		return pal.Card, pal.Text, pal.TextSecondary
	}
	return pcol.CardBG, pcol.BodyFG, pcol.MutedFG
}

func splitPreviewLines(raw string, maxLines int) []string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	rawLines := strings.Split(norm, "\n")
	out := make([]string, 0, min(len(rawLines), maxLines))
	for _, ln := range rawLines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		out = append(out, ln)
		if len(out) >= maxLines {
			break
		}
	}
	return out
}

func mapButtonStyle(v plugins.ButtonVariant) bui.ActionButtonStyle {
	switch v {
	case plugins.VariantPrimary:
		return bui.ButtonPrimary
	case plugins.VariantDanger:
		return bui.ButtonDanger
	case plugins.VariantLink:
		return bui.ButtonLink
	default:
		return bui.ButtonSecondary
	}
}

func resolveActionButtonLabel(btn plugins.UIButton, fb ActionFeedback, isBusy, isSuccess bool) string {
	if isBusy {
		if lbl := strings.TrimSpace(btn.BusyLabel); lbl != "" {
			return lbl
		}
		if fb.LastActionID == btn.ID {
			if lbl := strings.TrimSpace(fb.LastActionBusyLabel); lbl != "" {
				return lbl
			}
		}
		return theme.Tr("处理中…", "Working…")
	}
	if isSuccess {
		if fb.LastActionID == btn.ID {
			if lbl := strings.TrimSpace(fb.LastActionSuccessLabel); lbl != "" {
				return lbl
			}
		}
		if lbl := strings.TrimSpace(btn.SuccessLabel); lbl != "" {
			return lbl
		}
		return theme.Tr("已完成", "Done")
	}
	return btn.Label
}

func resolveBusyActionHint(btn *plugins.UIButton, ap plugins.ActionProgress) string {
	if lbl := strings.TrimSpace(ap.Label); lbl != "" {
		return lbl
	}
	if btn != nil {
		if lbl := strings.TrimSpace(btn.BusyLabel); lbl != "" {
			return lbl
		}
	}
	return theme.Tr("正在处理…", "Processing…")
}

func resolveBuiltInButtonIcon(icon *plugins.UIIcon) *icons.Icon {
	if icon == nil {
		return nil
	}
	if name := strings.TrimSpace(icon.Name); name != "" {
		ic := icons.Icon(name)
		return &ic
	}
	return nil
}

func resolveButtonIcon(icon *plugins.UIIcon) (*icons.Icon, func(size float32, colors theme.IconColors, active bool)) {
	if icon == nil {
		return nil, nil
	}
	if ic := resolveBuiltInButtonIcon(icon); ic != nil {
		return ic, nil
	}
	if icon.Chip != "" || icon.Dot || len(icon.FillPaths) > 0 || len(icon.StrokePaths) > 0 || len(icon.AccentPaths) > 0 {
		ic := *icon
		return nil, func(size float32, colors theme.IconColors, active bool) {
			DrawUIIconAnimated(ic, size, colors, active)
		}
	}
	return nil, nil
}

func renderPluginActionButton(

	idPrefix string,
	pluginID string,
	btn plugins.UIButton,
	fb ActionFeedback,
) ui.Element {
	isBusy := fb.BusyAction == btn.ID
	isSuccess := fb.BusyAction == "" && fb.LastActionButtonActive && fb.LastActionID == btn.ID && fb.LastActionTone == "success"
	disabled := fb.BusyAction != "" && !isBusy

	style := mapButtonStyle(btn.Variant)
	var leading *icons.Icon
	var leadingCustom func(size float32, colors theme.IconColors, active bool)
	if isSuccess {
		if btn.Variant != plugins.VariantLink {
			style = bui.ButtonSuccess
		}
		if fb.LastActionIcon != nil {
			leading, leadingCustom = resolveButtonIcon(fb.LastActionIcon)
		} else {
			chk := icons.Check
			leading = &chk
		}
	} else {
		leading, leadingCustom = resolveButtonIcon(btn.Icon)
	}
	label := resolveActionButtonLabel(btn, fb, isBusy, isSuccess)
	opts := bui.ActionButtonOptions{
		ID:                 idPrefix + pluginID + "-" + btn.ID,
		Label:              label,
		AccessibilityLabel: label,
		Leading:            leading,
		LeadingCustom:      leadingCustom,
		Style:              style,
		Disabled:           disabled,
		Loading:            isBusy,
		Truncate:           fb.CompactLayout,
	}
	if fb.SidebarLayout {
		opts.Height = theme.HeightCompact
		opts.PaddingX = theme.Space10
	}
	return bui.ActionButtonWithOptions(opts)
}

func renderActionsItem(

	pluginID string,
	item plugins.UIItem,
	values map[string]any,
	fb ActionFeedback,
	onAction func(actionID string, currentValues map[string]any),
) {
	pal := theme.Ocean()

	activeBusyID := ""
	var activeBusyBtn *plugins.UIButton
	matchedResult := false
	resTone := strings.ToLower(strings.TrimSpace(fb.LastActionTone))
	resMsg := strings.TrimSpace(fb.LastActionMessage)

	for i := range item.Buttons {
		btn := item.Buttons[i]
		if fb.BusyAction != "" && fb.BusyAction == btn.ID {
			activeBusyID = btn.ID
			cp := btn
			activeBusyBtn = &cp
		}
		if fb.BusyAction == "" {
			if fb.LastActionID != "" && fb.LastActionID == btn.ID {
				matchedResult = true
			} else if fb.FailedActionID != "" && fb.FailedActionID == btn.ID && strings.TrimSpace(fb.Error) != "" {
				matchedResult = true
				resTone = "danger"
				resMsg = strings.TrimSpace(fb.Error)
			}
		}
	}

	showCallout := activeBusyID == "" && matchedResult && resMsg != "" && (resTone == "danger" || resTone == "warning")
	showInlineStatus := activeBusyID != "" || (matchedResult && resMsg != "" && !showCallout)

	renderStatusNode := func(stacked bool) {
		if activeBusyID != "" {
			hint := resolveBusyActionHint(activeBusyBtn, fb.ActionProgress)
			row := ui.Row().Key("plugin-act-busy-hint-"+pluginID+"-"+activeBusyID).
				Style(mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center), bui.CascadeRowTransition(0))
			if stacked {
				row.Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0))
			} else {
				row.Style(mygostyle.Grow(1), mygostyle.MinWidth(theme.SelectCompactMinWidth))
			}
			row.Children(func() {
				ui.Text(hint).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			})
			return
		}
		if showInlineStatus {
			firstID := item.Buttons[0].ID
			dotCol, hasDot := logToneDotColor(pal, resTone)
			statusWrap := ui.Row().Key("plugin-act-status-"+pluginID+"-"+firstID).
				Style(mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center), bui.CascadeRowTransition(0))
			if stacked {
				statusWrap.Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0))
			} else {
				statusWrap.Style(mygostyle.Grow(1), mygostyle.MinWidth(theme.SelectCompactMinWidth))
			}
			bui.WrappedTooltip(statusWrap, resMsg)
			statusWrap.Children(func() {
				if hasDot && !fb.SidebarLayout {
					ui.Box().Style(mygostyle.Width(theme.Space6), mygostyle.Height(theme.Space6), mygostyle.Radius(theme.RadiusPill), mygostyle.Background(dotCol), mygostyle.NoShrink(true))
				}
				msgColor := pal.TextSecondary
				if fb.SidebarLayout && resTone == "success" {
					msgColor = pal.Success
				}
				ui.Text(resMsg).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(msgColor), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			})
		}
	}

	colGap := theme.Space10
	if fb.CompactLayout {
		colGap = theme.Space6
	}
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(colGap)).Children(func() {
		if showCallout {
			renderActionCallout("plugin-act-callout-"+pluginID+"-"+item.Buttons[0].ID, resMsg, resTone)
		}

		if fb.CompactLayout {
			if showInlineStatus {
				renderStatusNode(true)
			}
			btnRow := ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center))
			if fb.SidebarLayout {
				btnRow.Style(mygostyle.Justify(mygostyle.Start))
				if theme.GlassShellEnabled() {
					btnRow.Style(mygostyle.Wrap(true))
				}
			} else {
				btnRow.Style(mygostyle.Wrap(true), mygostyle.Justify(mygostyle.End))
			}
			btnRow.Children(func() {
				for _, btn := range item.Buttons {
					b := btn
					el := renderPluginActionButton("plugin-act-", pluginID, b, fb)
					el.OnClick(func() {
						if fb.BusyAction == "" && onAction != nil {
							onAction(b.ID, cloneValues(values))
						}
					})
				}
			})
			return
		}

		justify := mygostyle.End
		if showInlineStatus {
			justify = mygostyle.SpaceBetween
		}
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(justify)).Children(func() {
			renderStatusNode(false)

			ui.Row().Style(mygostyle.Wrap(true), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.End), mygostyle.NoShrink(true)).Children(func() {
				for _, btn := range item.Buttons {
					b := btn
					el := renderPluginActionButton("plugin-act-", pluginID, b, fb)
					el.OnClick(func() {
						if fb.BusyAction == "" && onAction != nil {
							onAction(b.ID, cloneValues(values))
						}
					})
				}
			})
		})
	})
}

func renderActionCallout(id, message, tone string) {
	c := ui.Current()
	pal := theme.Ocean()
	bg, border, fg := pal.DangerSurface, pal.Danger.Alpha(0.35), pal.Danger
	if tone == "warning" {
		bg, border, fg = pal.WarningSurface, pal.Warning.Alpha(0.40), pal.Warning
	}
	borderWidth := float32(1)
	if theme.GlassShellEnabled() {
		borderWidth = theme.GlassBorderWidth
		if theme.GlassUsesOpaqueSurface(c.Preferences()) {
			borderWidth = theme.GlassAccessibleBorderWidth
			border = pal.GlassOutlineOn(bg)
		} else {
			bg = fg.Alpha(0.10)
		}
		fg = pal.GlassTextColor(fg, bg)
	}
	ui.Row().Key(id).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space8, theme.Space12), mygostyle.Gap(theme.Space8), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(bg), mygostyle.BorderWidth(borderWidth), mygostyle.BorderColor(border), mygostyle.Align(mygostyle.Center), bui.CascadeRowTransition(0)).Children(func() {
		ui.Text(message).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(fg), mygostyle.Grow(1), mygostyle.MinWidth(0))
	})
}

func compactFolderPath(path string) string {
	display := theme.DisplayFolderPath(path)
	if len([]rune(display)) <= 44 {
		return display
	}
	parts := strings.Split(filepath.ToSlash(display), "/")
	if len(parts) <= 3 {
		return display
	}
	tail := strings.Join(parts[len(parts)-3:], "/")
	return "…/" + tail
}

func renderFieldLabel(text string) {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).
		Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(

			theme.WeightRegular)), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
}

func checklistSelectionSet(item plugins.UIItem, values map[string]any) (map[string]bool, int) {
	selected, ok := plugins.StringSliceValue(values[item.ID])
	if !ok {
		selected, _ = plugins.StringSliceValue(item.Value)
	}
	selectedSet := make(map[string]bool, len(selected))
	for _, v := range selected {
		selectedSet[v] = true
	}
	selectedCount := 0
	for _, opt := range item.Options {
		if selectedSet[opt.Value] {
			selectedCount++
		}
	}
	return selectedSet, selectedCount
}

func commitChecklistSelection(
	item plugins.UIItem,
	values map[string]any,
	nextSet map[string]bool,
	onChange func(controlID string, nextValue any, immediate bool),
) {
	next := make([]string, 0, len(item.Options))
	for _, opt := range item.Options {
		if nextSet[opt.Value] {
			next = append(next, opt.Value)
		}
	}
	values[item.ID] = next
	if onChange != nil {
		onChange(item.ID, next, true)
	}
}

func renderChecklistSelectAllAction(

	pluginID string,
	item plugins.UIItem,
	values map[string]any,
	disabled bool,
	onChange func(controlID string, nextValue any, immediate bool),
) {
	_, selectedCount := checklistSelectionSet(item, values)
	allSelected := selectedCount == len(item.Options)
	toggleLabel := theme.Tr("全选", "Select All")
	if allSelected {
		toggleLabel = theme.Tr("全不选", "Clear All")
	}
	actBtn := bui.SettingsTextAction("plugin-chk-all-"+pluginID+"-"+item.ID, toggleLabel, nil)
	if disabled {
		actBtn.Disabled(true).Style(mygostyle.Opacity(theme.DisabledOpacity))
	} else {
		actBtn.OnClick(func() {
			nextSet := make(map[string]bool, len(item.Options))
			if !allSelected {
				for _, opt := range item.Options {
					nextSet[opt.Value] = true
				}
			}
			commitChecklistSelection(item, values, nextSet, onChange)
		})
	}
}

func renderChecklistAddFolderAction(

	pluginID string,
	item plugins.UIItem,
	bindings *InputBindings,
	disabled bool,
) {
	label := theme.Tr("添加文件夹", "Add Folder")
	canPick := bindings != nil && bindings.PickChecklistFolder != nil
	addBtn := bui.IconButton(icons.Plus, bui.IconButtonOptions{
		ID:       "plugin-chk-add-" + pluginID + "-" + item.ID,
		Label:    label,
		Tooltip:  label,
		Variant:  bui.IconChrome,
		IconSize: theme.IconInline,
		Disabled: disabled || !canPick,
	})
	if !disabled && canPick {
		addBtn.OnClick(func() {
			bindings.PickChecklistFolder(item.ID, label)
		})
	}
}

func commitChecklistRemoval(
	item plugins.UIItem,
	values map[string]any,
	removed string,
	onChange func(controlID string, nextValue any, immediate bool),
) {
	current, ok := plugins.StringSliceValue(values[item.ID])
	if !ok {
		current, _ = plugins.StringSliceValue(item.Value)
	}
	next := make([]string, 0, len(current))
	for _, entry := range current {
		if entry != removed {
			next = append(next, entry)
		}
	}
	values[item.ID] = next
	if onChange != nil {
		onChange(item.ID, next, true)
	}
}

func renderChecklistFolderRows(

	pluginID string,
	item plugins.UIItem,
	values map[string]any,
	disabled bool,
	inGlassCard bool,
	onChange func(controlID string, nextValue any, immediate bool),
) {
	pal := theme.Ocean()
	selectedSet, _ := checklistSelectionSet(item, values)
	rows := make([]plugins.UIOption, 0, len(item.Options))
	for _, opt := range item.Options {
		if selectedSet[opt.Value] {
			rows = append(rows, opt)
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(rows) == 0 {
		empty := strings.TrimSpace(item.EmptyText)
		if empty == "" {
			empty = theme.Tr("点击右上角 + 添加文件夹", "Click + to add a folder")
		}
		if inGlassCard {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.SettingsRowHeight), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(empty).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
			})
			return
		}
		// TODO(mygo 1.0): .Background(pal.Shell) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12, theme.Space16), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(pal.Shell), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline)).Children(func() {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(empty).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
		})
		return
	}
	chkCard := ui.Column().Key("plugin-chk-card-"+pluginID+"-"+item.ID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0))
	rowPadX := theme.Space16
	dividerColor := pal.Hairline
	dividerWidth := float32(1)
	if inGlassCard {
		rowPadX = 0
		dividerColor = pal.Glass(false).SettingsRowDivider
		dividerWidth = theme.GlassBorderWidth
	} else {
		chkCard.Style(mygostyle.Overflow(mygostyle.Clip))
		if theme.GlassShellEnabled() {
			bui.GroupCardSurface(chkCard)
		} else {
			chkCard.Style(mygostyle.Radius(theme.RadiusLG), mygostyle.Background(pal.Card), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline))
		}
	}
	chkCard.Children(func() {
		for idx, opt := range rows {
			o := opt
			rowID := fmt.Sprintf("plugin-chk-%s-%s-%s", pluginID, item.ID, o.Value)
			row := ui.Row().Key(rowID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.SettingsListRowHeight), mygostyle.Padding(theme.Space6, rowPadX), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Center))
			if idx > 0 {
				row.Style(mygostyle.BorderWidth(dividerWidth, 0, 0, 0), mygostyle.BorderColor(dividerColor))
			}
			row.Children(func() {
				icons.Draw(icons.Folder, theme.IconAction, pal.DuoIconColors(pal.TextSecondary))
				ui.Text(o.Label).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.FontWeight(mygostyle.Weight(
					theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.SingleLine(true), mygostyle.NoShrink(true))
				if strings.TrimSpace(o.Badge) != "" {
					ui.Row().Style(mygostyle.Height(theme.HeightMicro), mygostyle.Padding(0, theme.Space6, 0, theme.Space6), mygostyle.Radius(theme.RadiusXS), mygostyle.Background(pal.Shell), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
						ui.Text(o.Badge).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
					})
				}
				ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center)).Children(func() {
					if strings.TrimSpace(o.Detail) == "" {
						return
					}
					detail := ui.Text(o.Detail).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					if strings.TrimSpace(o.Tooltip) != "" {
						bui.WrappedTooltip(detail, o.Tooltip)
					}
				})
				removeLabel := theme.Tr("移除", "Remove")
				removeBtn := bui.IconButton(icons.Close, bui.IconButtonOptions{
					ID:       "plugin-chk-rm-" + pluginID + "-" + item.ID + "-" + o.Value,
					Label:    removeLabel,
					Tooltip:  removeLabel,
					Variant:  bui.IconChrome,
					IconSize: theme.IconInline,
					Disabled: disabled,
				})
				if !disabled {
					removeBtn.OnClick(func() {
						commitChecklistRemoval(item, values, o.Value, onChange)
					})
				}
			})
		}
	})
}

func renderChecklistItem(

	pluginID string,
	item plugins.UIItem,
	values map[string]any,
	busyAction string,
	hideHeader bool,
	inGlassCard bool,
	bindings *InputBindings,
	onChange func(controlID string, nextValue any, immediate bool),
) {
	pal := theme.Ocean()
	disabled := busyAction != ""

	selectedSet, _ := checklistSelectionSet(item, values)

	ui.Column().Key("plugin-chk-"+pluginID+"-"+item.ID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8)).Children(func() {
		if item.AddFolder {
			if !hideHeader {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
					if strings.TrimSpace(item.Label) != "" {
						renderFieldLabel(item.Label)
					} else {
						ui.Box().Style(mygostyle.Grow(1))
					}
					renderChecklistAddFolderAction(pluginID, item, bindings, disabled)
				})
			}
			renderChecklistFolderRows(pluginID, item, values, disabled, inGlassCard, onChange)
			return
		}
		if len(item.Options) == 0 {
			empty := strings.TrimSpace(item.EmptyText)
			if empty == "" {
				empty = theme.Tr("暂无可选项", "No options available")
			}
			if inGlassCard {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.SettingsRowHeight), mygostyle.Align(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(empty).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
				})
				return
			}
			// TODO(mygo 1.0): .Background(pal.Shell) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12, theme.Space16), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(pal.Shell), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(empty).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
			})
			return
		}

		hasLabel := strings.TrimSpace(item.Label) != ""
		if !hideHeader && (hasLabel || len(item.Options) > 1) {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				if hasLabel {
					renderFieldLabel(item.Label)
				} else {
					ui.Box().Style(mygostyle.Grow(1))
				}
				if len(item.Options) > 1 {
					renderChecklistSelectAllAction(pluginID, item, values, disabled, onChange)
				}
			})
		}

		// Unified single card with hairline dividers between rows.
		chkWrap := ui.Column().Key("plugin-chk-card-"+pluginID+"-"+item.ID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0))
		rowPadX := theme.Space16
		dividerColor := pal.Hairline
		dividerWidth := float32(1)
		if inGlassCard {
			rowPadX = 0
			dividerColor = pal.Glass(false).SettingsRowDivider
			dividerWidth = theme.GlassBorderWidth
		} else {
			chkWrap.Style(mygostyle.Radius(theme.RadiusLG), mygostyle.Background(pal.Card), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline), mygostyle.Overflow(mygostyle.Clip))
		}
		chkWrap.Children(func() {
			for idx, opt := range item.Options {
				o := opt
				checked := selectedSet[o.Value]
				rowID := fmt.Sprintf("plugin-chk-%s-%s-%s", pluginID, item.ID, o.Value)
				cursor := mygostyle.CursorPointer
				if disabled {
					cursor = mygostyle.CursorDefault
				}
				row := ui.ButtonBase().Key(rowID).Role(ui.RoleCheckBox).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MinHeight(theme.SettingsListRowHeight), mygostyle.Padding(theme.Space6, rowPadX), mygostyle.Gap(theme.Space12), mygostyle.Align(mygostyle.Center), mygostyle.Cursor(cursor)).Disabled(disabled).DimDisabled(false).Label(o.Label)
				if inGlassCard {
					row.Style(mygostyle.Radius(theme.RadiusListG))
				}
				if idx > 0 {
					row.Style(mygostyle.BorderWidth(dividerWidth, 0, 0, 0), mygostyle.BorderColor(dividerColor))
				}
				bui.AnimateSurfaceColors(row, mygostyle.Transparent, mygostyle.Transparent, false)
				if !disabled {
					row.Style(
						mygostyle.Hover(mygostyle.Background(pal.Hover)),
						mygostyle.Pressed(mygostyle.Background(pal.Selected)),
					)
				}
				if disabled {
					row.Style(mygostyle.Opacity(theme.DisabledOpacity))
				}
				if strings.TrimSpace(o.Tooltip) != "" {
					bui.WrappedTooltip(row, o.Tooltip)
				}

				row.Children(func() {
					boxBG := mygostyle.Transparent
					boxBD := pal.BtnBorder
					if checked {
						boxBG = pal.Accent
						boxBD = pal.Accent
					}
					box := ui.Box().Style(mygostyle.Width(theme.IconAction), mygostyle.Height(theme.IconAction), mygostyle.Radius(theme.RadiusXS), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.NoShrink(true))
					bui.AnimateSurfaceColors(box, boxBG, boxBD, true)
					box.Children(func() {
						if checked {
							icons.DrawAnimated(icons.Check, theme.IconMicro, pal.MinimalIconColors(pal.AccentText), false)
						}
					})

					nameCol := pal.Text
					nameWeight := theme.WeightControl
					if !checked {
						nameCol = pal.TextSecondary
						nameWeight = theme.WeightRegular
					}
					ui.Text(o.Label).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FixedLineHeight(theme.LineBody), mygostyle.FontWeight(mygostyle.Weight(
						nameWeight)), mygostyle.TextColor(nameCol), mygostyle.SingleLine(true), mygostyle.NoShrink(true))

					if strings.TrimSpace(o.Badge) != "" {
						ui.Row().Style(mygostyle.Height(theme.HeightMicro), mygostyle.Padding(0, theme.Space6, 0, theme.Space6), mygostyle.Radius(theme.RadiusXS), mygostyle.Background(pal.Shell), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
							ui.Text(o.Badge).Style(mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
						})
					}

					if strings.TrimSpace(o.Detail) != "" {
						ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center)).Children(func() {
							ui.Text(o.Detail).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.FixedLineHeight(theme.LineMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
						})
					} else {
						ui.Box().Style(mygostyle.Grow(1))
					}
				})

				if !disabled {
					row.OnClick(func() {
						nextSet := make(map[string]bool, len(selectedSet)+1)
						for k, v := range selectedSet {
							nextSet[k] = v
						}
						if !checked {
							nextSet[o.Value] = true
						} else {
							delete(nextSet, o.Value)
						}
						commitChecklistSelection(item, values, nextSet, onChange)
					})
				}
			}
		})
	})
}

func cloneValues(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if slice, ok := v.([]string); ok {
			cp := make([]string, len(slice))
			copy(cp, slice)
			out[k] = cp
		} else {
			out[k] = v
		}
	}
	return out
}
