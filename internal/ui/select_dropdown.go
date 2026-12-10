package ui

import (
	"math"

	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SelectOption describes one selectable entry in DropdownSelect.
type SelectOption struct {
	ID    string
	Value string
	Label string
	Hint  string
}

// DropdownSelectState holds transient popover state for a single DropdownSelect control.
type DropdownSelectState struct {
	Open        bool
	TriggerRect ui.Rect
	Scroll      *ui.ScrollState
	Cursor      int
	MenuWidth   float32
	Compact     bool
	Borderless  bool
	PreferAbove bool
	AlignLeft   bool
	OnChange    func(string)
}

func (st *DropdownSelectState) scrollState() *ui.ScrollState {
	if st.Scroll == nil {
		st.Scroll = ui.NewScrollState()
	}
	return st.Scroll
}

// DropdownSelect renders an Ocean Paper dropdown trigger button and viewport-aware floating menu.
func DropdownSelect(
	id string,
	value *string,
	options []SelectOption,
	state *DropdownSelectState,
	placeholder string,
) bool {
	c := ui.Current()
	if state == nil || value == nil {
		return false
	}
	pal := theme.Ocean()
	curVal := *value
	activeLabel := placeholder
	for _, opt := range options {
		if opt.Value == curVal {
			activeLabel = opt.Label
			break
		}
	}
	if activeLabel == "" && len(options) > 0 {
		activeLabel = options[0].Label
	}

	open := state.Open
	trigH := theme.HeightControl
	trigRad := theme.RadiusMD
	if inSettingsSection() {
		trigH = theme.HeightCompact
		trigRad = theme.RadiusSM
	}
	btnAttrs := []s.Attr{
		s.MaxWidth(theme.AIPanelDefaultWidth),
		s.Height(trigH),
		s.Padding(0, theme.Space10, 0, theme.Space12),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.Space8),
		s.Radius(trigRad),
		s.Cursor(s.CursorPointer),
	}
	if state.Compact {
		btnAttrs = append(btnAttrs, s.Width(compactSelectWidth(options, placeholder)), s.NoShrink(true))
	} else {
		btnAttrs = append(btnAttrs, s.Width(180), s.MinWidth(0), s.Shrink(1))
	}
	btn := ui.ButtonBase().Style(btnAttrs...).Label(activeLabel)
	if id != "" {
		btn.Key(id)
	}

	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		prefs := c.Preferences()
		bd := s.Transparent
		var bg, hoverBG, pressBG s.Color
		if state.Borderless {
			bg = glassGhostBackground(g, false, false, open)
			hoverBG = glassGhostBackground(g, true, false, open)
			pressBG = glassGhostBackground(g, false, true, open)
		} else {
			bg = glassControlBackground(g, false, false, open)
			hoverBG = glassControlBackground(g, true, false, open)
			pressBG = glassControlBackground(g, false, true, open)
			bd = g.ControlBorder
		}
		btn.Style(
			s.Radius(theme.RadiusPill),
			glassControlColorAttrs(pal, prefs, bg, bd),
			s.Hover(glassControlColorAttrs(pal, prefs, hoverBG, bd)),
			s.Pressed(glassControlColorAttrs(pal, prefs, pressBG, bd)),
		)
		glassControlFocus(btn, pal, bg)
	} else {
		var bg, hoverBG, pressBG s.Color
		if state.Borderless {
			bg = s.Transparent
			if open {
				bg = pal.Hover
			}
			hoverBG = pal.Hover
			pressBG = pal.Selected
		} else {
			_, bg, _ = pal.SecondaryButtonColors(false, open, false)
			_, hoverBG, _ = pal.SecondaryButtonColors(false, true, false)
			_, pressBG, _ = pal.SecondaryButtonColors(false, open, true)
		}
		var attrs []s.Attr
		if bg.A > 0 {
			attrs = append(attrs, s.Background(bg))
		}
		attrs = append(attrs, s.Hover(s.Background(hoverBG)), s.Pressed(s.Background(pressBG)))
		btn.Style(attrs...)
	}
	TactileCard(btn, false, false, open, false)

	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		state.TriggerRect = r
		if id != "" && IsProbeEnabled() {
			RecordBounds(id, r)
		}
	})

	btn.Children(func() {
		ui.Text(activeLabel).
			Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		glyph := icons.ChevronDown
		if open {
			glyph = icons.ChevronUp
		}
		ic := pal.DuoIconColors(pal.TextSecondary)
		if open {
			ic = pal.DuoIconColors(pal.Text)
		}
		icons.DrawAnimated(glyph, theme.IconInline, ic, open)
	})
	btn.OnClick(func() {
		state.Open = !state.Open
		state.Cursor = -1
		Invalidate()
	})

	selectMenuWithCallback(id, options, state, curVal, 0, func(picked int) {
		if nextVal := options[picked].Value; nextVal != *value {
			*value = nextVal
			if state.OnChange != nil {
				state.OnChange(nextVal)
			}
		}
		Invalidate()
	})
	return false
}

// SelectMenu renders the floating option menu below state.TriggerRect while state.Open is set.
func SelectMenu(id string, options []SelectOption, state *DropdownSelectState, curVal string) int {
	return SelectMenuOnPick(id, options, state, curVal, nil)
}

// SelectMenuOnPick renders the floating option menu and calls onPick(idx) when chosen.
func SelectMenuOnPick(id string, options []SelectOption, state *DropdownSelectState, curVal string, onPick func(int)) int {
	contentW := compactSelectWidthScaled(options, "", MenuScale())
	return selectMenuWithCallback(id, options, state, curVal, max(MenuPx(theme.SelectCompactMinWidth), contentW), onPick)
}

func selectMenuWithCallback(id string, options []SelectOption, state *DropdownSelectState, curVal string, minW float32, onPick func(int)) int {
	if !state.Open || state.TriggerRect.W <= 0 || state.TriggerRect.H <= 0 || len(options) == 0 {
		return -1
	}
	winW, _ := MenuViewport()
	popW := max(state.TriggerRect.W, minW, state.MenuWidth)
	popW = min(popW, max(winW-MenuPx(theme.Space16), MenuPx(160)))
	if state.MenuWidth <= 0 {
		popW = min(popW, MenuPx(theme.MenuMaxWidth))
	}

	capH := MenuPx(280)
	alignX := AlignX{Kind: AlignRight}
	if state.AlignLeft {
		alignX = AlignX{Kind: AlignLeft}
	}
	spec := PlaceBelow(state.TriggerRect)
	if state.PreferAbove {
		spec = PlaceAbove(state.TriggerRect)
	}
	gap := MenuPx(theme.MenuGap)
	estH := float32(len(options))*(menuItemHeight()+gap) + MenuPx(theme.MenuPadding)*2
	reserveH := float32(len(options))*MenuPx(30) + MenuPx(theme.Space12)
	if theme.GlassShellEnabled() {
		estH += theme.GlassBorderWidth*2 - gap
		reserveH = estH
	}
	spec = spec.
		WithAlignX(alignX).
		WithGap(MenuPx(theme.Space6)).
		WithMargin(MenuPx(theme.Space8)).
		WithReserveHeight(min(reserveH, capH))

	menuID := ""
	if id != "" {
		menuID = id + "-menu"
	}
	hoverScope := menuID
	if hoverScope == "" {
		hoverScope = "select-menu"
	}

	FloatingMenuPanel(FloatingMenuPanelOptions{
		ID:           menuID,
		Spec:         spec,
		Width:        popW,
		EstHeight:    estH,
		MaxHeightCap: capH,
		Role:         ui.RoleMenu,
		OnClose: func() {
			state.Open = false
			Invalidate()
		},
	}, func(panel ui.Element, layout FloatingMenuLayout) {
		ObserveMenuPointer(panel, &state.Cursor)
		panel.Children(func() {
			Scroll(state.scrollState()).Style(s.Width(s.Fill), s.MaxHeight(layout.InnerMaxHeight)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
					for idx, opt := range options {
						i := idx
						o := opt
						rowID := o.ID
						if rowID == "" && id != "" {
							rowID = id + "-opt-" + o.Value
						}
						MenuRow(MenuItemSpec{
							ID:         rowID,
							Label:      o.Label,
							Hint:       o.Hint,
							Checked:    o.Value == curVal,
							HoverScope: hoverScope,
							OnClick: func() {
								state.Open = false
								if onPick != nil {
									onPick(i)
								}
								Invalidate()
							},
						}, state.Cursor == i)
					}
				})
			})
		})
	})
	return -1
}

func compactSelectWidth(options []SelectOption, placeholder string) float32 {
	return compactSelectWidthScaled(options, placeholder, 1)
}

func compactSelectWidthScaled(options []SelectOption, placeholder string, scale float32) float32 {
	if scale <= 0 {
		scale = 1
	}
	var maxContentW float32
	measure := func(text string) float32 {
		if text == "" {
			return 0
		}
		lay := ui.ShapeText(text, s.FontSize(theme.FontBody*scale), 0)
		if lay == nil {
			return 0
		}
		return lay.Width
	}
	if w := measure(placeholder); w > maxContentW {
		maxContentW = w
	}
	for _, opt := range options {
		rowW := measure(opt.Label)
		if opt.Hint != "" {
			if lay := ui.ShapeText(opt.Hint, s.Of(s.Font("monospace"), s.FontSize(theme.FontMeta*scale)), 0); lay != nil {
				rowW += theme.Space8*scale + lay.Width
			}
		}
		if rowW > maxContentW {
			maxContentW = rowW
		}
	}
	menuChrome := 2 + (theme.MenuPadding*2+theme.Space10*2+theme.Space8+theme.IconMenuCheck+theme.Space24)*scale
	w := float32(math.Ceil(float64(maxContentW + menuChrome)))
	w = max(w, theme.SelectCompactMinWidth*scale)
	return min(w, theme.MenuMaxWidth*scale)
}
