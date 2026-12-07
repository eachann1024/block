package ui

import (
	"math"

	"block/internal/icons"
	"block/internal/theme"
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
	Scroll      ui.ScrollState
	Cursor      int
	// MenuWidth, when set, is the menu's minimum width (default 144 or the trigger width).
	MenuWidth float32
	// Compact fixes the trigger and menu width to fit the widest option (with room for the checkmark)
	// instead of using the 180px form-field minimum.
	Compact bool
	// Borderless renders the trigger with a transparent background and no border at rest,
	// revealing a light hover background on interaction.
	Borderless bool
	// PreferAbove opens the menu above TriggerRect when space permits.
	PreferAbove bool
	// AlignLeft pins the menu's left edge to TriggerRect instead of right-aligning.
	AlignLeft bool
}

// DropdownSelect renders an Ocean Paper dropdown trigger button and viewport-aware floating menu.
func DropdownSelect(
	c *ui.Context,
	id string,
	value *string,
	options []SelectOption,
	state *DropdownSelectState,
	placeholder string,
) bool {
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

	if id != "" {
		c.Key(id)
	}
	trigH := theme.HeightControl
	trigRad := theme.RadiusMD
	if inSettingsSection() {
		trigH = theme.HeightCompact
		trigRad = theme.RadiusSM
	}
	btn := ui.ButtonBase(c).
		MaxWidth(theme.AIPanelDefaultWidth).
		Height(trigH).
		Padding(0, theme.Space10, 0, theme.Space12).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Gap(theme.Space8).
		Radius(trigRad).
		Cursor(ui.CursorPointer).
		Label(activeLabel)
	if state.Compact {
		btn.Width(compactSelectWidth(c, options, placeholder)).Shrink(0)
	} else {
		btn.Width(180).MinWidth(0).Shrink(1)
	}

	hovered := btn.Hovered()
	pressed := btn.Pressed()
	var bg ui.Color
	if state.Borderless {
		bg = ui.Transparent
		if pressed {
			bg = pal.Selected
		} else if hovered || open {
			bg = pal.Hover
		}
	} else {
		_, bg, _ = pal.SecondaryButtonColors(false, hovered || open, pressed)
	}
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bd := ui.Transparent
		if state.Borderless {
			bg = glassGhostBackground(g, hovered, pressed, open)
		} else {
			bg = glassControlBackground(g, hovered, pressed, open)
			bd = g.ControlBorder
		}
		applyGlassControlColors(btn.Radius(theme.RadiusPill), pal, c.Preferences(), bg, bd)
		glassControlFocus(btn, pal, bg)
	} else {
		AnimateSurfaceColors(btn, bg, ui.Transparent, false)
	}
	TactileCard(btn, hovered, pressed, open, false)

	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		state.TriggerRect = r
		if id != "" && IsProbeEnabled() {
			RecordBounds(id, r)
		}
	})

	btn.Children(func() {
		ui.Text(c, activeLabel).
			FontSize(theme.FontBody).
			FixedLineHeight(theme.LineBody).
			TextColor(pal.Text).
			Grow(1).
			MinWidth(0).
			SingleLine().
			Ellipsis("…")
		glyph := icons.ChevronDown
		if open {
			glyph = icons.ChevronUp
		}
		ic := pal.DuoIconColors(pal.TextSecondary)
		if open || hovered || pressed {
			ic = pal.DuoIconColors(pal.Text)
		}
		icons.DrawAnimated(c, glyph, theme.IconInline, ic, open || hovered || pressed)
	})
	if btn.Clicked() {
		state.Open = !state.Open
		state.Cursor = -1
	}

	changed := false
	// The menu matches the trigger width so both edges line up instead of overhanging it.
	if picked := selectMenu(c, id, options, state, curVal, 0); picked >= 0 {
		if nextVal := options[picked].Value; nextVal != *value {
			*value = nextVal
			changed = true
		}
	}
	return changed
}

// SelectMenu renders the floating option menu below state.TriggerRect while state.Open is set,
// so custom triggers can reuse DropdownSelect's popover. It returns the picked index, or -1.
func SelectMenu(c *ui.Context, id string, options []SelectOption, state *DropdownSelectState, curVal string) int {
	contentW := compactSelectWidth(c, options, "")
	return selectMenu(c, id, options, state, curVal, max(theme.SelectCompactMinWidth, contentW))
}

func selectMenu(c *ui.Context, id string, options []SelectOption, state *DropdownSelectState, curVal string, minW float32) int {
	pickedIdx := -1
	if !state.Open || state.TriggerRect.W <= 0 || state.TriggerRect.H <= 0 || len(options) == 0 {
		return pickedIdx
	}
	winW, winH := c.Size()
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}
	popW := max(state.TriggerRect.W, minW, state.MenuWidth)
	popW = min(popW, max(winW-theme.Space16, 160))
	if state.MenuWidth <= 0 {
		popW = min(popW, theme.MenuMaxWidth)
	}

	capH := float32(280)
	alignX := AlignX{Kind: AlignRight}
	if state.AlignLeft {
		alignX = AlignX{Kind: AlignLeft}
	}
	spec := PlaceBelow(state.TriggerRect)
	if state.PreferAbove {
		spec = PlaceAbove(state.TriggerRect)
	}
	estH := float32(len(options))*(menuItemHeight()+theme.MenuGap) + theme.MenuPadding*2
	reserveH := float32(len(options))*30 + theme.Space12
	if theme.GlassShellEnabled() {
		// The gap is only between rows; the floating menu adds a hairline on each edge.
		estH += theme.GlassBorderWidth*2 - theme.MenuGap
		reserveH = estH
	}
	spec = spec.
		WithAlignX(alignX).
		WithGap(theme.Space6).
		WithMargin(theme.Space8).
		WithReserveHeight(min(reserveH, capH))

	menuID := ""
	if id != "" {
		menuID = id + "-menu"
	}
	hoverScope := menuID
	if hoverScope == "" {
		hoverScope = "select-menu"
	}

	FloatingMenuPanel(c, FloatingMenuPanelOptions{
		ID:           menuID,
		Spec:         spec,
		Width:        popW,
		EstHeight:    estH,
		MaxHeightCap: capH,
		Role:         ui.RoleMenu,
		OnClose: func() {
			if pickedIdx < 0 {
				state.Open = false
			}
		},
	}, func(panel ui.Element, layout FloatingMenuLayout) {
		ObserveMenuPointer(c, panel, &state.Cursor)
		panel.Children(func() {
			Scroll(c, &state.Scroll).FillWidth().MaxHeight(layout.InnerMaxHeight).Children(func() {
				ui.Column(c).FillWidth().Gap(theme.MenuGap).Children(func() {
					for idx, opt := range options {
						i := idx
						o := opt
						rowID := o.ID
						if rowID == "" && id != "" {
							rowID = id + "-opt-" + o.Value
						}
						MenuRow(c, MenuItemSpec{
							ID:         rowID,
							Label:      o.Label,
							Hint:       o.Hint,
							Checked:    o.Value == curVal,
							HoverScope: hoverScope,
							OnClick: func() {
								pickedIdx = i
								state.Open = false
							},
						}, state.Cursor == i)
					}
				})
			})
		})
	})
	return pickedIdx
}

func compactSelectWidth(c *ui.Context, options []SelectOption, placeholder string) float32 {
	var maxContentW float32
	measure := func(text string) float32 {
		if text == "" {
			return 0
		}
		w, _ := c.MeasureText(0, ui.Span{Text: text, Size: theme.FontBody})
		return w
	}
	if w := measure(placeholder); w > maxContentW {
		maxContentW = w
	}
	for _, opt := range options {
		rowW := measure(opt.Label)
		if opt.Hint != "" {
			hw, _ := c.MeasureText(0, ui.Span{Text: opt.Hint, Font: "monospace", Size: theme.FontMeta})
			rowW += theme.Space8 + hw
		}
		if rowW > maxContentW {
			maxContentW = rowW
		}
	}
	// MenuSurface border (2) + MenuPadding*2 + MenuRow PaddingX*2 + Gap + IconMenuCheck + breathing room.
	menuChrome := 2 + theme.MenuPadding*2 + theme.Space10*2 + theme.Space8 + theme.IconMenuCheck + theme.Space24
	w := float32(math.Ceil(float64(maxContentW + menuChrome)))
	w = max(w, theme.SelectCompactMinWidth)
	return min(w, theme.MenuMaxWidth)
}
