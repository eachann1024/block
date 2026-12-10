package app

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"block/internal/model"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// titlebarActionTrailing matches thinkly-fast TITLEBAR_ACTION_TRAILING (TRAFFIC_X - 4 on macOS).
const titlebarActionTrailing = 12

func titlebarSurfaceMode(surface TitlebarSurfaceKind, svgShowSource, htmlShowSource, htmlHasSource bool) plugins.TitlebarSurfaceMode {
	switch surface {
	case SurfaceNote:
		return plugins.TitlebarModeNote
	case SurfaceCode:
		return plugins.TitlebarModeCode
	case SurfaceHTML:
		if htmlShowSource && htmlHasSource {
			return plugins.TitlebarModeHTML
		}
		return plugins.TitlebarModeHTMLPreview
	case SurfaceSVG:
		if svgShowSource {
			return plugins.TitlebarModeSVGSource
		}
		return plugins.TitlebarModeSVGPreview
	case SurfaceImagePreview:
		return plugins.TitlebarModeImagePreview
	case SurfaceMediaPreview:
		return plugins.TitlebarModeOther
	default:
		return plugins.TitlebarModeOther
	}
}

func hasTitlebarTail(p TitlebarProps) bool {
	return true
}

// renderTitlebarTail renders the right rail (thinkly-fast render_titlebar_tail):
// notes show feedback, AI, then the page more pill; other surfaces put their
// context tools before feedback and AI.
func renderTitlebarTail(p TitlebarProps, rightInset, availW float32) {
	c := ui.Current()
	glassMode := theme.GlassShellEnabled()
	vpW, _ := blockui.WindowSize(c)
	pad := float32(titlebarActionTrailing)
	if glassMode {
		pad = 0
	} else if !theme.IsMacOS() {
		pad = 0
		if rightInset > 0 {
			pad = rightInset + 8
		}
	}
	surface := p.ActiveSurface
	if len(p.Tabs) == 0 {
		surface = SurfaceEmpty
	} else if surface == SurfaceEmpty {
		surface = SurfaceNote
	}
	_, tray, _ := splitPluginTitlebarButtons(p, vpW, availW)
	showFeedback := true
	showAI := p.AIEnabled
	showMore := surface != SurfaceEmpty || len(tray) > 0
	hasBuiltinTail := showFeedback || showAI || showMore
	pos := p.PluginToolbarPosition
	pluginsRenderedAfterAI := false
	tailGap := float32(4)
	if glassMode {
		tailGap = theme.Space2
	}
	tail := ui.Row().Style(s.Height(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(tailGap), s.Padding(0, pad, 0, 0))
	group := plugins.TitlebarGroupForMode(titlebarSurfaceMode(surface, p.SVGShowSource, p.HTMLShowSource, p.HTMLHasSource))
	renderCapsuleDivider := func() {
		// TODO(mygo 1.0): .Background(theme.Ocean().Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Margin(0, theme.Space2, 0, theme.Space2), s.Background(theme.Ocean().Hairline))
	}
	tail.Children(func() {
		hasContextTools := false
		contextDividerDrawn := false
		if surface != SurfaceNote {
			hasContextTools = renderNonNoteTitlebarChrome(p, surface, availW)
		}
		ensureContextDivider := func() {
			if glassMode && hasContextTools && !contextDividerDrawn {
				renderCapsuleDivider()
				contextDividerDrawn = true
			}
		}
		plugins.ForEachTitlebarTailSlot(group, func(slotID string) {
			switch slotID {
			case plugins.TitlebarSlotWrap:
				if renderSourceWrapButton(p, availW) {
					hasContextTools = true
				}
			case plugins.TitlebarSlotZoom:
				if !isTightTitlebar(availW) && glassMode && hasContextTools {
					renderCapsuleDivider()
				}
				zoomID := "tb-img-zoom"
				if surface == SurfaceSVG {
					zoomID = "tb-svg-zoom"
				}
				if renderZoomCluster(zoomID, p, availW) {
					hasContextTools = true
				}
			case plugins.TitlebarSlotPlugins:
				if pos != model.PluginToolbarLeftRail && pos != model.PluginToolbarAfterAI {
					inline, _, _ := splitPluginTitlebarButtons(p, vpW, availW)
					if len(inline) > 0 {
						ensureContextDivider()
					}
					renderPluginTitlebarButtons(p, false, hasBuiltinTail, availW)
				}
			case plugins.TitlebarSlotFeedback:
				if showFeedback {
					ensureContextDivider()
					renderFeedbackButton(p)
				}
			case plugins.TitlebarSlotAI:
				if showAI {
					ensureContextDivider()
					renderAIButton(p)
				}
				if pos == model.PluginToolbarAfterAI {
					renderPluginTitlebarButtons(p, showFeedback || showAI, showMore, availW)
					pluginsRenderedAfterAI = true
				}
			case plugins.TitlebarSlotMore:
				if pos == model.PluginToolbarAfterAI && !pluginsRenderedAfterAI {
					renderPluginTitlebarButtons(p, showFeedback || showAI, showMore, availW)
					pluginsRenderedAfterAI = true
				}
				if showMore {
					ensureContextDivider()
					renderPageMorePill(p, group, availW)
				}
			}
		})
		renderTitlebarUpdate(p)
	})
}

// renderPluginTitlebarButtons draws the pinned inline plugin buttons that fit the free
// titlebar space, plus optional hairline dividers. When no inline buttons exist it
// returns immediately without drawing an empty divider.
func renderPluginTitlebarButtons(p TitlebarProps, dividerBefore, dividerAfter bool, availW float32) {
	c := ui.Current()
	vpW, _ := blockui.WindowSize(c)
	if m := p.MenuState; m != nil {
		m.pluginLimitReady = false
	}
	inline, _, _ := splitPluginTitlebarButtons(p, vpW, availW)
	if m := p.MenuState; m != nil {
		zone := pluginZoneWidth(len(inline))
		if zone != m.pluginZoneW {
			blockui.ScheduleInvalidate(16 * time.Millisecond)
		}
		m.pluginZoneW = zone
		m.pluginInlineN = len(inline)
		m.pluginLimitReady = true
	}
	if len(inline) == 0 {
		return
	}
	if dividerBefore {
		// TODO(mygo 1.0): .Background(theme.Ocean().BtnBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Margin(0, 2, 0, 2), s.Background(theme.Ocean().BtnBorder))
	}
	for _, b := range inline {
		renderPluginTitlebarButton(p, b)
	}
	if dividerAfter {
		// TODO(mygo 1.0): .Background(theme.Ocean().BtnBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Margin(0, 2, 0, 2), s.Background(theme.Ocean().BtnBorder))
	}
}

func isDotBadge(badge string) bool {
	badge = strings.TrimSpace(badge)
	return badge == "." || badge == "•" || badge == "dot"
}

func renderPluginTitlebarButton(p TitlebarProps, b plugins.ResolvedTitlebarButton) {
	c := ui.Current()
	pal := theme.Ocean()
	slotID := pluginButtonSlotID(b)
	ctxOpen := p.MenuState != nil && p.MenuState.PluginCtxOpen && p.MenuState.PluginCtxSlotID == slotID
	key := "titlebar-plugin:" + slotID
	boxSize := theme.ChromeBoxSize
	boxRad := theme.RadiusMD
	if theme.GlassShellEnabled() {
		boxSize = theme.GlassCapsuleBtnSize
		boxRad = theme.RadiusPill
	}
	btn := ui.ButtonBase().Key(key).Style(s.Width(boxSize), s.Height(boxSize), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(boxRad), s.Cursor(s.CursorPointer))
	if p.MenuState != nil && (p.OnReorderPluginButton != nil || p.OnSetPluginToolbarPosition != nil) {
		p.MenuState.PluginDragGate.Attach(btn, slotID, pluginButtonDragItem{SlotID: slotID, FromTray: false}, blockui.DefaultDragThreshold)
	}
	var pluginDropOver, pluginDropAfter bool
	if p.OnReorderPluginButton != nil {
		btn.OnDragOver(func(dragged pluginButtonDragItem, over bool) {
			next := over && dragged.SlotID != "" && dragged.SlotID != slotID
			if pluginDropOver != next {
				pluginDropOver = next
				btn.Repaint()
			}
		})
		btn.OnDragMove(func(dragged pluginButtonDragItem, at ui.Point) {
			if dragged.SlotID == "" || dragged.SlotID == slotID {
				return
			}
			bRect := btn.Bounds()
			after := bRect.W > 0 && at.X >= bRect.X+bRect.W*0.5
			if !pluginDropOver || pluginDropAfter != after {
				pluginDropOver = true
				pluginDropAfter = after
				btn.Repaint()
			}
		})
		btn.OnDrop(func(dropped pluginButtonDragItem, at ui.Point) {
			pluginDropOver = false
			if dropped.SlotID != "" && dropped.SlotID != slotID {
				bRect := btn.Bounds()
				after := bRect.W > 0 && at.X >= bRect.X+bRect.W*0.5
				p.OnReorderPluginButton(dropped.SlotID, slotID, after, true)
				blockui.Invalidate()
			} else {
				btn.Repaint()
			}
		})
	}
	if ctxOpen {
		btn.Ref(&p.MenuState.PluginCtxTrigger)
	}
	btn.Label(pluginButtonLabel(b))
	if b.Tooltip != "" && !ctxOpen {
		blockui.RichTooltip(btn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      []blockui.TooltipRow{{Trigger: b.Tooltip}},
		})
	}
	active := b.Active || ctxOpen
	bgCol, bdCol, hasBorder := s.Transparent, s.Transparent, active
	var hoverBG, pressBG s.Color
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		hasBorder = false
		hoverBG = g.CapsuleHoverBG
		pressBG = g.CapsuleActiveBG
		if active {
			bgCol = g.CapsuleActiveBG
		}
	} else if active {
		bgCol = pal.Selected
		bdCol = pal.SelectedBorder
		hoverBG = pal.Selected
		pressBG = pal.Selected
	} else {
		hoverBG = pal.ShellChrome().Hover
		pressBG = pal.ShellChrome().Hover
	}
	blockui.AnimateSurfaceColors(btn, bgCol, bdCol, hasBorder)
	btn.Style(s.Hover(s.Background(hoverBG)), s.Pressed(s.Background(pressBG)))
	blockui.TactileButton(btn, false, false, false)

	badge := strings.TrimSpace(b.Badge)
	dotBadge := isDotBadge(badge)
	btn.Children(func() {
		ic := pal.DuoIconColors(pal.TextSecondary)
		if active {
			ic = pal.DuoIconColors(pal.Text)
		}
		pluginui.DrawDuoSpecAnimated(b.Icon, theme.IconChrome, ic, active)
		if badge != "" && !dotBadge {
			chip := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Height(13), s.MinWidth(13), s.Padding(0, theme.Space2, 0, theme.Space2), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.Background(pal.Accent)).IgnoreInput(true)
			if theme.GlassShellEnabled() {
				chip.Style(s.Top(-1), s.Right(-1), s.Height(15), s.MinWidth(15), s.BorderWidth(theme.GlassBadgeRingWidth), s.BorderColor(titlebarBadgeRim(pal)))
			}
			chip.Children(func() {
				ui.Text(badge).Style(s.FontSize(theme.FontMicro), s.LineHeight(1), s.FontWeight(s.Weight(
					theme.WeightControl)), s.TextColor(pal.AccentText), s.SingleLine(true))
			})
		}
	})
	dot, ring := pal.Accent, titlebarBadgeRim(pal)
	btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if dotBadge {
			paintTitlebarBadgeDot(pt, r, 5.5, 3, dot, ring)
		}
		if pluginDropOver {
			x := r.X
			if pluginDropAfter {
				x = r.X + r.W - 2
			}
			pt.Fill(ui.Rect{X: x, Y: r.Y + 4, W: 2, H: max(r.H-8, 10)}, dot, 1)
		}
	})
	if ctxOpen {
		if bounds := btn.Bounds(); bounds.W > 0 {
			p.MenuState.PluginCtxAnchor = bounds
		}
	}
	openCtxMenu := func() {
		if p.MenuState != nil && (p.OnTogglePinPlugin != nil || p.OnSetPluginToolbarPosition != nil || p.OnOpenPluginStore != nil) {
			p.MenuState.Close()
			p.MenuState.PluginCtxOpen = true
			p.MenuState.PluginCtxSlotID = slotID
			p.MenuState.PluginCtxAnchor = btn.Bounds()
			p.MenuState.MenuTrigger = &p.MenuState.PluginCtxTrigger
			blockui.Invalidate()
		}
	}
	btn.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 1 {
			openCtxMenu()
		}
	})
	btn.OnShortcut(0, ui.KeyP, func() {
		if !c.ShortcutRepeated() {
			openCtxMenu()
		}
	})
	btn.OnShortcut(ui.Shift, ui.KeyF10, func() {
		if !c.ShortcutRepeated() {
			openCtxMenu()
		}
	})
	btn.OnClick(func() {
		if p.OnPluginButton != nil {
			p.OnPluginButton(b)
		}
	})
}

func renderFeedbackButton(p TitlebarProps) {
	def, _ := plugins.BuiltinTitlebarSlotDef(plugins.TitlebarSlotFeedback)
	label := def.UIText()
	tip := label
	if p.FeedbackOpen {
		tip = ""
	}
	opts := blockui.IconButtonOptions{
		ID:          "titlebar-feedback",
		Label:       label,
		Tooltip:     tip,
		Active:      p.FeedbackOpen,
		ActiveStyle: blockui.ActiveAccentFlat,
		ChromeHover: true,
	}
	if theme.GlassShellEnabled() {
		opts.Size = theme.GlassCapsuleBtnSize
		opts.Radius = theme.RadiusPill
	}
	btn := blockui.IconButton(def.Icon, opts)
	if p.OnSetPluginToolbarPosition != nil {
		btn.OnDrop(func(dropped pluginButtonDragItem, _ ui.Point) {
			if dropped.SlotID != "" {
				if dropped.FromTray && p.OnReorderPluginButton != nil {
					p.OnReorderPluginButton(dropped.SlotID, "", true, true)
				}
				p.OnSetPluginToolbarPosition(model.PluginToolbarBeforeBuiltin)
				blockui.Invalidate()
			}
		})
	}
	if p.HasFeedbackDraft && !p.FeedbackOpen {
		pal := theme.Ocean()
		dot, ring := pal.Accent, titlebarBadgeRim(pal)
		btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			paintTitlebarBadgeDot(pt, r, 5.5, 3, dot, ring)
		})
	}
	btn.OnClick(func() {
		if p.OnToggleFeedback != nil {
			p.OnToggleFeedback()
		}
	})
}

func renderAIButton(p TitlebarProps) {
	def, _ := plugins.BuiltinTitlebarSlotDef(plugins.TitlebarSlotAI)
	sc := nonEmptyOr(p.ShortcutAI, "cmd-j")
	opts := blockui.IconButtonOptions{
		ID:          "titlebar-ai",
		Tooltip:     def.UIText(),
		Shortcut:    blockui.FormatShortcutDisplay(sc),
		Active:      p.AIOpen,
		ActiveStyle: blockui.ActiveAccent,
		ChromeHover: true,
	}
	if theme.GlassShellEnabled() {
		opts.Size = theme.GlassCapsuleBtnSize
		opts.Radius = theme.RadiusPill
	}
	btn := blockui.IconButton(def.Icon, opts)
	if p.OnSetPluginToolbarPosition != nil {
		btn.OnDrop(func(dropped pluginButtonDragItem, at ui.Point) {
			if dropped.SlotID != "" {
				bRect := btn.Bounds()
				after := bRect.W > 0 && at.X >= bRect.X+bRect.W*0.5
				if dropped.FromTray && p.OnReorderPluginButton != nil {
					p.OnReorderPluginButton(dropped.SlotID, "", true, true)
				}
				if after {
					p.OnSetPluginToolbarPosition(model.PluginToolbarAfterAI)
				} else {
					p.OnSetPluginToolbarPosition(model.PluginToolbarBeforeBuiltin)
				}
				blockui.Invalidate()
			}
		})
	}
	btn.OnClick(func() {
		if p.OnToggleAI != nil {
			p.OnToggleAI()
		}
	})
}

// renderPageMorePill is thinkly-fast titlebar_split_pill: the page more button,
// joined with the annotation send segment when the note has annotations. Its
// sub-items follow plugins.TitlebarPillSlots(group).
func renderPageMorePill(p TitlebarProps, group string, availW float32) {
	c := ui.Current()
	pal := theme.Ocean()
	vpW, _ := blockui.WindowSize(c)
	narrow := isNarrowTitlebar(vpW, availW)
	pillSubs := plugins.TitlebarPillSlots(group)
	sendIdx := slices.Index(pillSubs, plugins.TitlebarSlotSendAll)
	moreIdx := slices.Index(pillSubs, plugins.TitlebarSlotMore)
	hasSendAction := sendIdx >= 0 && p.ActiveSurface == SurfaceNote && p.AnnotHasAny
	split := hasSendAction && !narrow
	sendAfterMore := sendIdx >= 0 && moreIdx >= 0 && sendIdx > moreIdx
	foldedSendAttention := hasSendAction && narrow && (p.AnnotDrafts > 0 || p.AnnotGenerating)
	_, tray, _ := splitPluginTitlebarButtons(p, vpW, availW)
	trayAttention := false
	for _, b := range tray {
		if b.Active || strings.TrimSpace(b.Badge) != "" {
			trayAttention = true
			break
		}
	}
	open := p.MenuState != nil && p.MenuState.PageMenuOpen
	pill := ui.Row().Key("titlebar-action-pill").Style(s.NoShrink(true), s.Align(s.Center), s.Radius(theme.RadiusMD))
	target := float32(0)
	bg, border := s.Transparent, s.Transparent
	if split {
		target, bg, border = 1, pal.Menu, pal.BtnBorder
	}
	pillHeight := theme.HeightChrome
	if theme.GlassShellEnabled() {
		pill.Style(s.Radius(theme.RadiusPill))
		pillHeight = theme.GlassCapsuleBtnSize
		if split {
			g := pal.Glass(false)
			bg, border = g.CapsuleActiveBG, g.CapsuleActiveBorder
		}
	}
	reveal := blockui.RevealTo(pill, "pillReveal", target)
	inset := pillInset * reveal
	pill.Style(s.Height(pillHeight+inset), s.Padding(inset))
	blockui.AnimateSurfaceColors(pill, bg, border, true)
	pill.Children(func() {
		moreDef, _ := plugins.BuiltinTitlebarSlotDef(plugins.TitlebarSlotMore)
		if sendIdx < 0 && reveal > 0.001 {
			renderSendGroup(p, reveal, false)
		}
		for _, sub := range pillSubs {
			switch sub {
			case plugins.TitlebarSlotSendAll:
				if split || reveal > 0.001 {
					renderSendGroup(p, reveal, sendAfterMore)
				}
			case plugins.TitlebarSlotMore:
				moreTitle := moreDef.UIText()
				moreLabel := moreTitle
				badgeText := ""
				if foldedSendAttention {
					if p.AnnotGenerating {
						badgeText = theme.Tr("批注生成中…", "Generating annotations…")
					} else {
						badgeText = theme.Tr("待发送批注 ", "Pending annotations ") + strconv.Itoa(p.AnnotDrafts)
					}
					moreLabel = moreTitle + ", " + badgeText
				}
				moreSize := theme.HeightChrome - inset
				moreRad := theme.RadiusMD - inset
				if theme.GlassShellEnabled() {
					moreSize = theme.GlassCapsuleBtnSize
					moreRad = theme.RadiusPill
				}
				btn := blockui.IconButton(moreDef.Icon, blockui.IconButtonOptions{
					ID:          "titlebar-more",
					Label:       moreLabel,
					Tooltip:     "",
					Active:      open,
					ActiveStyle: blockui.ActiveAccent,
					Size:        moreSize,
					Radius:      moreRad,
					ChromeHover: !split,
				})
				if foldedSendAttention && !open {
					blockui.RichTooltip(btn, blockui.TooltipSpec{
						Placement: blockui.TooltipBelow,
						Rows: []blockui.TooltipRow{{
							Trigger:   moreTitle,
							Badge:     badgeText,
							BadgeTone: blockui.TooltipToneAccent,
						}},
					})
				}
				if p.MenuState != nil {
					btn.Ref(&p.MenuState.PageMoreTrigger)
				}
				var moreDropOver bool
				btn.OnDragOver(func(dragged pluginButtonDragItem, over bool) {
					next := over && dragged.SlotID != "" && !dragged.FromTray
					if moreDropOver != next {
						moreDropOver = next
						btn.Repaint()
					}
					if p.MenuState != nil && !next {
						p.MenuState.PluginMoreHoverSince = time.Time{}
					}
				})
				btn.OnDrop(func(dropped pluginButtonDragItem, _ ui.Point) {
					moreDropOver = false
					if dropped.SlotID != "" && !dropped.FromTray {
						if p.MenuState != nil {
							p.MenuState.PluginMoreHoverSince = time.Time{}
						}
						if p.OnReorderPluginButton != nil {
							p.OnReorderPluginButton(dropped.SlotID, "", true, false)
							blockui.Invalidate()
						}
					} else {
						btn.Repaint()
					}
				})
				dot := pal.Accent
				if foldedSendAttention {
					dot = pal.AnnotSendDot
				}
				ring := titlebarBadgeRim(pal)
				accent := pal.Accent
				btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
					if !open && (foldedSendAttention || trayAttention) {
						paintTitlebarBadgeDot(pt, r, 5.5, 3, dot, ring)
					}
					if moreDropOver {
						pt.Border(r, accent, 1.5, moreRad)
					}
				})
				if p.MenuState != nil {
					ms := p.MenuState
					btn.Draw(func(_ *ui.Painter, r ui.Rect) {
						if r.W > 0 {
							ms.PageMenuAnchor = r
						}
					})
				}
				btn.OnClick(func() {
					if p.MenuState == nil {
						return
					}
					if b := btn.Bounds(); b.W > 0 {
						p.MenuState.PageMenuAnchor = b
					}
					p.MenuState.Close()
					p.MenuState.PageMenuOpen = !open
					if !open {
						p.MenuState.MenuTrigger = &p.MenuState.PageMoreTrigger
					}
					blockui.Invalidate()
				})
			}
		}
	})
}

func titlebarBadgeRim(pal theme.Palette) s.Color {
	c := ui.Current()
	if !theme.GlassShellEnabled() {
		return s.Transparent
	}
	if c.Preferences().ReduceTransparency {
		return pal.Menu
	}
	return pal.Glass(false).CapsuleBG.Over(pal.Paper)
}

func paintTitlebarBadgeDot(p *ui.Painter, box ui.Rect, size, inset float32, dot, ring s.Color) {
	r := ui.Rect{X: box.X + box.W - size - inset, Y: box.Y + inset, W: size, H: size}
	if ring.A > 0 {
		w := theme.GlassBadgeRingWidth
		p.Fill(ui.Rect{X: r.X - w, Y: r.Y - w, W: r.W + 2*w, H: r.H + 2*w}, ring, size/2+w)
	}
	p.Fill(r, dot, size/2)
}

// pillInset is the split pill's padding and its segments' gap.
const pillInset = 2

// renderSendGroup clips the send segment and divider to reveal × their width,
// anchored to the more button's adjacent edge, fading with the reveal.
func renderSendGroup(p TitlebarProps, reveal float32, sendAfterMore bool) {
	pal := theme.Ocean()
	moving := reveal < 0.999
	clip := ui.Box().Key("titlebar-send-group").Style(s.NoShrink(true))
	if moving {
		clip.Style(s.Overflow(s.ClipX), s.Opacity(reveal))
	}
	clip.Children(func() {
		content := ui.Row().Key("titlebar-send-content").Style(s.NoShrink(true), s.Align(s.Center), s.Gap(pillInset))
		if sendAfterMore {
			content.Style(s.Padding(0, 0, 0, pillInset))
		} else {
			content.Style(s.Padding(0, pillInset, 0, 0))
		}
		if moving {
			natural := content.Bounds().W
			if natural <= 0 {
				blockui.Invalidate()
			}
			shown := natural * reveal
			clip.Style(s.Width(shown))
			if !sendAfterMore {
				content.Style(s.X(shown - natural))
			}
		}
		content.Children(func() {
			if sendAfterMore {
				ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Background(pal.BtnBorder))
				renderSendAllSegment(p)
			} else {
				renderSendAllSegment(p)
				ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Background(pal.BtnBorder))
			}
		})
	})
}

// renderSendAllSegment is thinkly-fast send_all_button: `统一发送 n` / `生成中…`.
func renderSendAllSegment(p TitlebarProps) {
	pal := theme.Ocean()
	enabled := p.AnnotDrafts > 0 && !p.AnnotGenerating && p.OnSendAnnotations != nil
	active := enabled || p.AnnotGenerating
	label := theme.Tr("统一发送", "Send all")
	if ctrls := plugins.TitlebarSlotControls(plugins.TitlebarSlotSendAll); len(ctrls) > 0 {
		label = ctrls[0].UIText()
	}
	if p.AnnotGenerating {
		label = theme.Tr("生成中…", "Generating…")
	}
	btn := ui.ButtonBase().Key("annotations-send-all").Style(s.Height(24), s.Padding(0, 9, 0, 9), s.Gap(6), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center)).Label(label).Disabled(!enabled).DimDisabled(false)
	fg := pal.TextSecondary
	bg := s.Transparent
	if active {
		fg = pal.AnnotSendFG
		bg = pal.Selected
	} else {
		btn.Style(s.Opacity(0.55))
	}
	blockui.AnimateSurfaceColors(btn, bg, s.Transparent, false)
	if enabled {
		btn.Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.Hover)))
	}
	blockui.TactileCard(btn, false, false, false, !enabled)
	btn.Children(func() {
		if p.AnnotGenerating {
			ui.Spinner().Style(s.FontSize(theme.IconInline), s.TextColor(pal.Accent))
		} else {
			ui.Box().Style(s.Width(7), s.Height(7), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Background(pal.AnnotSendDot))
		}
		ui.Text(label).Style(s.FontSize(theme.FontBody), s.LineHeight(20.0/theme.FontBody), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(fg), s.SingleLine(true))
		if p.AnnotDrafts > 0 && !p.AnnotGenerating {
			ui.Text(strconv.Itoa(p.AnnotDrafts)).Style(s.FontSize(theme.FontBody), s.LineHeight(20.0/theme.FontBody), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(pal.Accent), s.SingleLine(true))
		}
	})
	if enabled {
		btn.OnClick(func() {
			p.OnSendAnnotations()
		})
	}
}
