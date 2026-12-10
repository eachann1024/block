package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuShellSurface styles el with the same floating menu material as MenuSurface
// without forcing MenuPadding or MenuGap, for custom-layout popovers.
func MenuShellSurface(el ui.Element) ui.Element {
	el.Style(s.Cursor(s.CursorDefault))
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
	Scroll         *ui.ScrollState
}

// FloatingMenuPanelOptions configures a viewport-aware floating menu/popover shell.
type FloatingMenuPanelOptions struct {
	ID            string
	Spec          PlacementSpec
	Width         float32
	EstHeight     float32
	MaxHeightCap  float32
	NoPadding     bool
	Role          ui.AccessRole
	Focusable     bool
	AutoFocus     bool
	Inline        bool
	OnClose       func()
	DisableEsc    bool
	DisableMotion bool
	FixedHeight   bool
}

// FloatingMenuPanel renders a unified top-level floating menu/popover container.
func FloatingMenuPanel(opts FloatingMenuPanelOptions, body func(panel ui.Element, layout FloatingMenuLayout)) {
	vpW, vpH := MenuViewport()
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
	layout := FloatingMenuLayout{
		Placement:      pl,
		MaxHeight:      maxH,
		InnerMaxHeight: MenuInnerMaxHeight(maxH),
		ViewportW:      vpW,
		ViewportH:      vpH,
	}

	role := opts.Role
	if role == 0 {
		role = ui.RoleMenu
	}

	if opts.Inline {
		cardAttrs := []s.Attr{s.Position(s.Absolute), s.Left(pl.X), s.Top(pl.Y), s.Width(menuW)}
		if opts.FixedHeight {
			cardAttrs = append(cardAttrs, s.Height(popH))
		} else {
			cardAttrs = append(cardAttrs, s.MaxHeight(maxH))
		}
		card := ui.Column().Style(cardAttrs...)
		if opts.ID != "" {
			card.Key(opts.ID)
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
		if !opts.DisableMotion {
			ApplyPlacementMotion(card, pl)
		}
		if body != nil {
			body(card, layout)
		}
		if opts.OnClose != nil && !opts.DisableEsc {
			card.OverlayShortcut(0, ui.KeyEscape, opts.OnClose)
		}
		return
	}

	overlayID := opts.ID
	if overlayID == "" {
		overlayID = "floating-menu"
	}
	geom := OverlayGeom{
		X:           pl.X,
		Y:           pl.Y,
		Width:       menuW,
		Height:      popH,
		MaxHeight:   maxH,
		FixedHeight: opts.FixedHeight,
		Placement:   pl,
	}
	PersistentOverlay(overlayID, geom, opts.OnClose, func(slot *OverlaySlot) {
		backdropKey := "floating-menu-backdrop"
		if opts.ID != "" {
			backdropKey = opts.ID + "-backdrop"
		}
		backdrop := ui.Box().Key(backdropKey).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
		backdrop.OnClick(slot.Close)

		card := ui.Column().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			g := slot.Geom()
			if g.FixedHeight {
				return s.Of(s.Left(g.X), s.Top(g.Y), s.Width(g.Width), s.Height(g.Height))
			}
			return s.Of(s.Left(g.X), s.Top(g.Y), s.Width(g.Width), s.MaxHeight(g.MaxHeight))
		}))
		if opts.ID != "" {
			card.Key(opts.ID)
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
		if !opts.DisableMotion {
			ApplyPlacementMotion(card, slot.GeomPeek().Placement)
		}
		if !opts.DisableEsc {
			card.OverlayShortcut(0, ui.KeyEscape, slot.Close)
		}
		slot.panel = card
		card.Children(func() {
			slot.RenderBody()
		})
	}, func(slot *OverlaySlot) {
		if body == nil {
			return
		}
		curLayout := layout
		if slot != nil {
			curLayout.Scroll = slot.Scroll()
		}
		innerAttrs := []s.Attr{s.Width(s.Fill), s.MinWidth(0)}
		if opts.FixedHeight {
			innerAttrs = append(innerAttrs, s.Grow(1), s.MinHeight(0))
		}
		if !opts.NoPadding {
			innerAttrs = append(innerAttrs, s.Gap(MenuPx(theme.MenuGap)))
		}
		inner := ui.Column().Style(innerAttrs...)
		body(inner, curLayout)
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

// FloatingMenuList renders a standard scrollable item menu.
func FloatingMenuList(opts FloatingMenuOptions) {
	onClose := opts.OnClose
	if onClose == nil {
		onClose = opts.OnDismiss
	}
	estH := EstimateMenuHeight(opts.Items)
	hoverScope := opts.ID
	if hoverScope == "" {
		hoverScope = "floating-menu"
	}

	FloatingMenuPanel(FloatingMenuPanelOptions{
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
			NavigateMenu(panel, items, opts.Cursor)
			if opts.RevealCursor != nil && *opts.Cursor != prevCursor && *opts.Cursor >= 0 {
				*opts.RevealCursor = true
			}
		}
		panel.Children(func() {
			Scroll(layout.Scroll).Style(s.Width(s.Fill), s.MaxHeight(layout.InnerMaxHeight)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(MenuPx(theme.MenuGap))).Children(func() {
					for i, it := range items {
						highlighted := opts.Cursor != nil && *opts.Cursor == i
						row := MenuRow(it, highlighted)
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
