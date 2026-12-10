package ui

import (
	"strings"

	"block/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TooltipPlacement controls whether the Ocean Paper tooltip prefers below or above the anchor.
type TooltipPlacement uint8

const (
	TooltipBelow TooltipPlacement = iota
	TooltipAbove
	TooltipLeading
)

// TooltipTone selects the semantic color for a row's leading trigger phrase.
type TooltipTone uint8

const (
	TooltipToneDefault TooltipTone = iota
	TooltipToneAccent
	TooltipToneDanger
)

// TooltipRow describes one row inside an Ocean Paper tooltip card.
type TooltipRow struct {
	LeadingBadge string
	Trigger      string
	TriggerTone  TooltipTone
	Badge        string
	BadgeTone    TooltipTone
	BadgeMono    bool
	Detail       string
	SplitDetail  bool
	Chips        []string
	Shortcut     string
}

// TooltipSpec configures a single-row or multi-row Ocean Paper tooltip (Scheme C).
type TooltipSpec struct {
	Rows        []TooltipRow
	Pill        bool
	Danger      bool
	Placement   TooltipPlacement
	Description string
}

func (s TooltipSpec) accessibilityText() string {
	if s.Description != "" {
		return s.Description
	}
	var parts []string
	for _, r := range s.Rows {
		var segs []string
		if r.LeadingBadge != "" {
			segs = append(segs, r.LeadingBadge)
		}
		if r.Trigger != "" {
			segs = append(segs, r.Trigger)
		}
		if r.Badge != "" {
			segs = append(segs, r.Badge)
		}
		if r.Detail != "" {
			segs = append(segs, r.Detail)
		}
		if len(r.Chips) > 0 {
			segs = append(segs, strings.Join(r.Chips, " "))
		}
		if r.Shortcut != "" {
			segs = append(segs, r.Shortcut)
		}
		if len(segs) > 0 {
			parts = append(parts, strings.Join(segs, " "))
		}
	}
	return strings.Join(parts, ", ")
}

func tooltipPlacement(spec TooltipSpec) ui.Placement {
	offset := MenuPx(theme.TooltipOffset)
	switch spec.Placement {
	case TooltipAbove:
		return ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: offset}
	case TooltipLeading:
		return ui.Placement{Side: ui.SideLeft, Align: style.Center, Offset: MenuPx(theme.Space16)}
	default:
		return ui.Placement{Side: ui.SideBottom, Align: style.Center, Offset: offset}
	}
}

func styleTooltipSurface(tip, _ ui.Element, _ theme.Palette, spec TooltipSpec) {
	tip.Style(TooltipFadeTransition())
	FloatingSurface(tip, FloatingTooltip)
	if spec.Pill {
		tip.Style(style.Radius(theme.RadiusPill))
	}
	ApplyUIFontFeatures(tip)
}

func tooltipPalette() theme.Palette {
	c := ui.Current()
	pal := theme.Ocean()
	if !theme.GlassShellEnabled() {
		return pal
	}
	if !theme.GlassUsesOpaqueSurface(c.Preferences()) {
		// Test the text against the least favorable backdrop under the tint.
		pal.TooltipBG = pal.Glass(false).MenuBG.Over(pal.Text)
	} else {
		pal.TooltipBG.A = 255
	}
	pal.TooltipAccent = pal.GlassTextColor(pal.TooltipAccent, pal.TooltipBG)
	pal.TooltipDanger = pal.GlassTextColor(pal.TooltipDanger, pal.TooltipBG)
	return pal
}

func renderTooltipShortcutPill(pal theme.Palette, shortcut string, _ bool) {
	ShortcutLabel(shortcut, ShortcutLabelStyle{
		Font:       "monospace",
		FontSize:   MenuPx(theme.FontMeta),
		LineHeight: MenuPx(theme.LineMeta),
		FontWeight: theme.WeightMono,
		Color:      pal.TooltipSecondaryFG(),
		IsShortcut: true,
	})
}

func renderTooltipMetaBadge(pal theme.Palette, label string, tone TooltipTone, mono bool) {
	if label == "" {
		return
	}
	bg := pal.TooltipPillBG
	fg := pal.TooltipPillFG
	switch tone {
	case TooltipToneAccent:
		bg = pal.Accent.Alpha(0.14)
		fg = pal.TooltipAccent
	case TooltipToneDanger:
		bg = pal.DangerSurface
		fg = pal.TooltipDanger
	}
	rad := MenuPx(theme.RadiusXS)
	if theme.GlassShellEnabled() {
		rad = theme.RadiusPill
	}
	pill := ui.Row().Style(style.Height(MenuPx(theme.KeycapHeight)), style.Padding(0, MenuPx(theme.Space6), 0, MenuPx(theme.Space6)), style.Radius(rad), style.Background(bg), style.NoShrink(true), style.Align(style.Center))
	pill.Children(func() {
		attrs := []style.Attr{style.FontSize(MenuPx(theme.FontMeta)), style.FixedLineHeight(MenuPx(theme.LineMeta)), style.TextColor(fg), style.SingleLine(true)}
		if mono {
			attrs = append(attrs, style.Font("monospace"), style.FontWeight(style.Weight(theme.WeightMono)), UIFontFeaturesAttr("tnum"))
		} else {
			attrs = append(attrs, style.FontWeight(style.Weight(theme.WeightControl)))
		}
		ui.Text(label).Style(attrs...)
	})
}

func renderTooltipRow(pal theme.Palette, row TooltipRow, pill bool) {
	if row.LeadingBadge != "" {
		renderTooltipMetaBadge(pal, row.LeadingBadge, TooltipToneDefault, false)
	}
	triggerCol := pal.TooltipPrimaryFG()
	switch row.TriggerTone {
	case TooltipToneAccent:
		triggerCol = pal.TooltipAccent
	case TooltipToneDanger:
		triggerCol = pal.TooltipDanger
	}
	if row.Trigger != "" {
		triggerWeight := theme.WeightRegular
		if row.Detail != "" || row.Badge != "" || len(row.Chips) > 0 || row.TriggerTone != TooltipToneDefault {
			triggerWeight = theme.WeightControl
		}
		ShortcutLabel(row.Trigger, ShortcutLabelStyle{
			FontSize:   MenuPx(theme.FontSmall),
			LineHeight: MenuPx(theme.LineSmall),
			FontWeight: triggerWeight,
			Color:      triggerCol,
		}).Style(style.MinWidth(0), style.Shrink(1), style.Ellipsis("…"))
	}
	if row.Badge != "" {
		renderTooltipMetaBadge(pal, row.Badge, row.BadgeTone, row.BadgeMono)
	}
	if row.Detail != "" {
		ShortcutLabel(row.Detail, ShortcutLabelStyle{
			FontSize:   MenuPx(theme.FontSmall),
			LineHeight: MenuPx(theme.LineSmall),
			FontWeight: theme.WeightRegular,
			Color:      pal.TooltipSecondaryFG(),
		}).Style(style.MinWidth(0), style.Shrink(1), style.Ellipsis("…"))
	}
	for _, ch := range row.Chips {
		if ch != "" {
			renderTooltipMetaBadge(pal, ch, TooltipToneDefault, true)
		}
	}
	if row.Shortcut != "" {
		renderTooltipShortcutPill(pal, row.Shortcut, pill)
	}
}

// RichTooltip attaches an Ocean Paper tooltip card to anchor.
func RichTooltip(anchor ui.Element, spec TooltipSpec) ui.Element {
	c := ui.Current()
	if len(spec.Rows) == 0 {
		return anchor
	}
	desc := spec.accessibilityText()
	if desc != "" {
		anchor.Description(desc)
	}
	pal := tooltipPalette()
	ui.TooltipBase(anchor, desc, func(tip ui.Element) {
		styleTooltipSurface(tip, anchor, pal, spec)
		width, _ := WindowSize(c)
		if width > 0 {
			tip.Style(style.MaxWidth(max(width-2*MenuPx(theme.Space12), 1)))
		}
		if len(spec.Rows) == 1 {
			row := spec.Rows[0]
			gap := MenuPx(theme.TooltipGapDefault)
			if !row.SplitDetail && row.Shortcut == "" && row.Detail != "" {
				gap = MenuPx(theme.TooltipGapCompact)
			}
			padX := MenuPx(theme.TooltipPadXDefault)
			if row.Shortcut != "" && !spec.Pill {
				padX = MenuPx(theme.TooltipPadXCompact)
			}
			padY := MenuPx(theme.TooltipPadY)
			tip.Style(style.Padding(padY, padX, padY, padX), style.Align(style.Center), style.Justify(style.Center))
			tip.Children(func() {
				ui.Row().Style(style.MinWidth(0), style.Align(style.Center), style.Gap(gap)).Children(func() {
					renderTooltipRow(pal, row, spec.Pill)
				})
			})
			return
		}
		tip.Children(func() {
			ui.Column().Style(style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
				for i, r := range spec.Rows {
					row := r
					if i > 0 {
						ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(pal.TooltipDivider))
					}
					gap := MenuPx(theme.TooltipGapCompact)
					if row.Shortcut != "" || row.SplitDetail {
						gap = MenuPx(theme.TooltipGapDefault)
					}
					padY, padX := MenuPx(theme.Space6), MenuPx(theme.Space12)
					ui.Row().Style(style.MinWidth(0), style.Padding(padY, padX, padY, padX), style.Align(style.Center), style.Gap(gap)).Children(func() {
						renderTooltipRow(pal, row, false)
					})
				}
			})
		})
	})
	return anchor
}

// Tooltip attaches a single-line Ocean Paper tooltip card to anchor.
func Tooltip(anchor ui.Element, text string) ui.Element {
	if text == "" {
		return anchor
	}
	return RichTooltip(anchor, TooltipSpec{
		Rows:        []TooltipRow{{Trigger: text}},
		Description: text,
	})
}

// WrappedTooltip uses the shared tooltip surface for text that may span several lines.
func WrappedTooltip(anchor ui.Element, text string) {
	c := ui.Current()
	if strings.TrimSpace(text) == "" {
		return
	}
	anchor.Description(text)
	pal := tooltipPalette()
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		styleTooltipSurface(tip, anchor, pal, TooltipSpec{Placement: TooltipAbove})
		width, _ := WindowSize(c)
		margin := MenuPx(theme.Space12)
		maxWidth := MenuPx(460)
		if width > 2*margin {
			maxWidth = min(maxWidth, width-2*margin)
		}
		tip.Style(style.MaxWidth(maxWidth), style.Padding(MenuPx(theme.TooltipPadY), MenuPx(theme.TooltipPadXDefault)))
		tip.Children(func() {
			ui.Text(text).Style(style.MinWidth(0), style.FontSize(MenuPx(theme.FontSmall)), style.FixedLineHeight(MenuPx(theme.LineSmall)), style.TextColor(pal.TooltipPrimaryFG()))
		})
	})
}

// TooltipShortcut attaches an Ocean Paper tooltip with primary action label and a rounded shortcut badge.
func TooltipShortcut(anchor ui.Element, label, shortcut string) ui.Element {
	if label == "" && shortcut == "" {
		return anchor
	}
	return RichTooltip(anchor, TooltipSpec{
		Rows: []TooltipRow{{Trigger: label, Shortcut: shortcut}},
	})
}

// TooltipSplit attaches a single-row Ocean Paper tooltip with a primary label and hairline-separated secondary note.
func TooltipSplit(anchor ui.Element, primary, detail string) ui.Element {
	if primary == "" {
		return anchor
	}
	if detail == "" {
		return Tooltip(anchor, primary)
	}
	return RichTooltip(anchor, TooltipSpec{
		Rows: []TooltipRow{{Trigger: primary, Detail: detail, SplitDetail: true}},
	})
}

// TooltipCardSpec configures a multi-line Ocean Paper informational tooltip card.
type TooltipCardSpec struct {
	Title     string
	TitleTone TooltipTone
	Code      string
	Body      string
	Note      string
	Placement TooltipPlacement
	MaxWidth  float32
}

func renderTooltipCardBody(tip ui.Element, anchor ui.Element, pal theme.Palette, spec TooltipCardSpec) {
	c := ui.Current()
	title := strings.TrimSpace(spec.Title)
	code := strings.TrimSpace(spec.Code)
	body := strings.TrimSpace(spec.Body)
	note := strings.TrimSpace(spec.Note)
	styleTooltipSurface(tip, anchor, pal, TooltipSpec{Placement: spec.Placement})
	width, _ := WindowSize(c)
	margin := MenuPx(theme.Space12)
	maxWidth := MenuPx(340)
	if spec.MaxWidth > 0 {
		maxWidth = MenuPx(spec.MaxWidth)
	}
	if width > 2*margin {
		maxWidth = min(maxWidth, width-2*margin)
	}
	tip.Style(style.MaxWidth(maxWidth), style.Padding(MenuPx(theme.Space8), MenuPx(theme.Space12)))
	titleCol := pal.TooltipPrimaryFG()
	switch spec.TitleTone {
	case TooltipToneAccent:
		titleCol = pal.TooltipAccent
	case TooltipToneDanger:
		titleCol = pal.TooltipDanger
	}
	tip.Children(func() {
		ui.Column().Style(style.MinWidth(0), style.Gap(MenuPx(theme.Space4))).Children(func() {
			if title != "" || code != "" {
				ui.Row().Style(style.MinWidth(0), style.Align(style.Center), style.Gap(MenuPx(theme.Space6)), style.Wrap(true)).Children(func() {
					if title != "" {
						ui.Text(title).Style(style.FontSize(MenuPx(theme.FontSmall)), style.FixedLineHeight(MenuPx(theme.LineSmall)), style.FontWeight(style.Weight(
							theme.WeightControl)), style.TextColor(titleCol), style.SingleLine(true))
					}
					if code != "" {
						ui.Text(code).Style(style.Font("monospace"), style.FontSize(MenuPx(theme.FontMeta)), style.FixedLineHeight(MenuPx(theme.LineMeta)), style.FontWeight(style.Weight(
							theme.WeightMono)), style.TextColor(pal.TooltipSecondaryFG()), style.SingleLine(true))
					}
				})
			}
			if body != "" {
				ui.Text(body).Style(style.MinWidth(0), style.FontSize(MenuPx(theme.FontSmall)), style.FixedLineHeight(MenuPx(theme.LineSmall)), style.TextColor(pal.TooltipPrimaryFG()))
			}
			if note != "" {
				noteMargin := MenuPx(theme.Space2)
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(pal.TooltipDivider), style.Margin(noteMargin, 0, noteMargin, 0))
				ui.Text(note).Style(style.MinWidth(0), style.FontSize(MenuPx(theme.FontSmall)), style.FixedLineHeight(MenuPx(theme.LineMeta)), style.TextColor(pal.TooltipSecondaryFG()))
			}
		})
	})
}

// TooltipCard attaches a multi-line structured Ocean Paper tooltip card to anchor.
func TooltipCard(anchor ui.Element, spec TooltipCardSpec) ui.Element {
	title := strings.TrimSpace(spec.Title)
	body := strings.TrimSpace(spec.Body)
	note := strings.TrimSpace(spec.Note)
	if title == "" && body == "" && note == "" {
		return anchor
	}
	var a11y []string
	if title != "" {
		a11y = append(a11y, title)
	}
	if body != "" {
		a11y = append(a11y, body)
	}
	if note != "" {
		a11y = append(a11y, note)
	}
	desc := strings.Join(a11y, " · ")
	anchor.Description(desc)
	pal := tooltipPalette()
	ui.TooltipBase(anchor, desc, func(tip ui.Element) {
		renderTooltipCardBody(tip, anchor, pal, spec)
	})
	return anchor
}

// AttachedTooltipCard renders an immediately visible Ocean Paper tooltip card
// anchored to target inside an Overlay.
func AttachedTooltipCard(key any, anchor ui.Element, spec TooltipCardSpec, probeID string) {
	title := strings.TrimSpace(spec.Title)
	body := strings.TrimSpace(spec.Body)
	note := strings.TrimSpace(spec.Note)
	if title == "" && body == "" && note == "" {
		return
	}
	pal := tooltipPalette()
	ui.AttachTo(anchor, tooltipPlacement(TooltipSpec{Placement: spec.Placement}), func(tip ui.Element) {
		tip.Key(key).PassThrough(true).IgnoreInput(true)
		renderTooltipCardBody(tip, anchor, pal, spec)
		if probeID != "" {
			Probe(tip, probeID)
		}
	})
}

// TooltipTrigger attaches a semantic trigger+effect tooltip (Ocean blue accent or destructive red).
func TooltipTrigger(anchor ui.Element, trigger, detail string, danger bool) ui.Element {
	tone := TooltipToneAccent
	if danger {
		tone = TooltipToneDanger
	}
	return RichTooltip(anchor, TooltipSpec{
		Danger: danger,
		Rows: []TooltipRow{{
			Trigger:     trigger,
			TriggerTone: tone,
			Detail:      detail,
		}},
	})
}
