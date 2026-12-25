package ui

import (
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// MenuShellSurface styles el with the same floating menu material as MenuSurface
// (Liquid Glass frosted surface in glass mode, solid card in classic mode) without
// forcing MenuPadding or MenuGap, for custom-layout popovers.
func MenuShellSurface(el ui.Element) ui.Element {
	el.Cursor(ui.CursorDefault).
		Transition(PopupTransition())
	ApplyUIFontFeatures(el)
	return FloatingSurface(el, FloatingMenu)
}

// FloatingMenuLayout exposes resolved geometry computed by FloatingMenuPanel.
type FloatingMenuLayout struct {
	Placement      ResolvedPlacement
	MaxHeight      float32
	InnerMaxHeight float32
	ViewportW      float32
	ViewportH      float32
}

// FloatingMenuPanelOptions configures a viewport-aware floating menu/popover shell.
type FloatingMenuPanelOptions struct {
	ID            string
	Spec          PlacementSpec
	Width         float32
	EstHeight     float32
	MaxHeightCap  float32
	NoPadding     bool
	Role          ui.Role
	Focusable     bool
	AutoFocus     bool
	Inline        bool
	OnClose       func()
	DisableEsc    bool
	DisableMotion bool
	FixedHeight   bool
}

// FloatingMenuPanel renders a unified top-level floating menu/popover container
// with automatic viewport-aware placement, directional spring motion, Esc/backdrop
// dismissal, and exact Probe ID passthrough.
func FloatingMenuPanel(c *ui.Context, opts FloatingMenuPanelOptions, body func(panel ui.Element, layout FloatingMenuLayout)) {
	vpW, vpH := MenuViewport(c)
	capH := opts.MaxHeightCap
	pointAnchor := opts.Spec.Trigger.W <= 0 && opts.Spec.Trigger.H <= 0
	if capH <= 0 && !pointAnchor {
		capH = MenuPx(460)
	}
	maxH := MaxHeightForSpec(opts.Spec, vpW, vpH, capH)
	estH := opts.EstHeight
	if estH <= 0 {
		estH = maxH
	}
	popH := min(estH, maxH)
	menuW := opts.Width
	if maxW := max(vpW-MenuPx(theme.Space8)*2, 1); menuW > maxW {
		menuW = maxW
	}
	pl := ResolvePlacement(opts.Spec, menuW, popH, vpW, vpH)
	// An upward menu's content can be shorter or taller than its estimated
	// height (custom rows, empty states, and search results). Keep the edge
	// nearest the trigger fixed, not the estimated top of the card.
	pinBottom := pl.Above && !pointAnchor && opts.Spec.AlignX.Kind != AlignCascadeRight && !opts.FixedHeight
	if pinBottom {
		_, _, minY, _ := safeLimits(opts.Spec, vpW, vpH)
		maxH = min(maxH, max(pl.Y+popH-minY, 1))
	}
	layout := FloatingMenuLayout{
		Placement:      pl,
		MaxHeight:      maxH,
		InnerMaxHeight: MenuInnerMaxHeight(maxH),
		ViewportW:      vpW,
		ViewportH:      vpH,
	}

	renderCard := func(backdrop ui.Element) {
		if opts.ID != "" {
			c.Key(opts.ID)
		}
		card := ui.Column(c).Absolute().Left(pl.X).Width(menuW)
		if pinBottom {
			card.Bottom(vpH - pl.Y - popH)
		} else {
			card.Top(pl.Y)
		}
		if opts.FixedHeight {
			card.Height(popH)
		} else {
			card.MaxHeight(maxH)
		}
		role := opts.Role
		if role == 0 {
			role = ui.RoleMenu
		}
		card.Role(role)
		if opts.Focusable || opts.AutoFocus {
			card.Focusable().FocusRing(false)
		}
		if opts.AutoFocus {
			card.AutoFocus()
		}
		if opts.NoPadding {
			MenuShellSurface(card)
		} else {
			MenuSurface(card)
		}
		if opts.DisableMotion {
			card.TransformOrigin(pl.OriginX, pl.OriginY).Transition(ui.ElementTransition{Duration: -1})
		} else {
			ApplyPlacementMotion(card, pl)
		}
		if opts.ID != "" {
			Probe(card, opts.ID)
		}
		if body != nil {
			body(card, layout)
		}
		if opts.OnClose != nil {
			escPressed := !opts.DisableEsc && card.OverlayShortcut(0, ui.KeyEscape)
			backdropClicked := backdrop.Valid() && backdrop.Clicked()
			if escPressed || backdropClicked {
				opts.OnClose()
			}
		}
	}

	if opts.Inline {
		renderCard(ui.Element{})
		return
	}
	ui.Overlay(c, func() {
		backdropKey := "floating-menu-backdrop"
		if opts.ID != "" {
			backdropKey = opts.ID + "-backdrop"
		}
		backdrop := ui.Box(c.Key(backdropKey)).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		renderCard(backdrop)
	})
}

// FloatingMenuOptions configures a ready-to-use list menu built on FloatingMenuPanel.
type FloatingMenuOptions struct {
	ID           string
	Spec         PlacementSpec
	Width        float32
	MaxHeightCap float32
	Items        []MenuItemSpec
	Cursor       *int
	RevealCursor *bool
	Inline       bool
	OnClose      func()
	OnDismiss    func()
}

// FloatingMenuList renders a standard scrollable item menu with automatic height
// estimation, scoped hover pills, keyboard/pointer mutual exclusion, and Esc/backdrop dismissal.
func FloatingMenuList(c *ui.Context, opts FloatingMenuOptions) {
	onClose := opts.OnClose
	if onClose == nil {
		onClose = opts.OnDismiss
	}
	estH := EstimateMenuHeight(opts.Items)
	hoverScope := opts.ID
	if hoverScope == "" {
		hoverScope = "floating-menu"
	}

	FloatingMenuPanel(c, FloatingMenuPanelOptions{
		ID:           opts.ID,
		Spec:         opts.Spec,
		Width:        opts.Width,
		EstHeight:    estH,
		MaxHeightCap: opts.MaxHeightCap,
		Role:         ui.RoleMenu,
		Focusable:    true,
		AutoFocus:    !opts.Inline,
		Inline:       opts.Inline,
		OnClose:      onClose,
	}, func(panel ui.Element, layout FloatingMenuLayout) {
		items := make([]MenuItemSpec, len(opts.Items))
		copy(items, opts.Items)
		for i := range items {
			if items[i].HoverScope == "" {
				items[i].HoverScope = hoverScope
			}
		}
		if opts.Cursor != nil {
			prevCursor := *opts.Cursor
			NavigateMenu(c, panel, items, opts.Cursor)
			if opts.RevealCursor != nil && *opts.Cursor != prevCursor && *opts.Cursor >= 0 {
				*opts.RevealCursor = true
			}
		}
		panel.Children(func() {
			Scroll(c).FillWidth().MaxHeight(layout.InnerMaxHeight).Children(func() {
				ui.Column(c).FillWidth().Gap(MenuPx(theme.MenuGap)).Children(func() {
					for i, it := range items {
						highlighted := opts.Cursor != nil && *opts.Cursor == i
						row := MenuRow(c, it, highlighted)
						if highlighted && opts.RevealCursor != nil && *opts.RevealCursor {
							RevealActiveItem(row)
							*opts.RevealCursor = false
						}
					}
				})
			})
		})
	})
}
