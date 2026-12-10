package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuShellSurface styles el with the same floating menu material as MenuSurface
// without forcing MenuPadding or MenuGap, for custom-layout popovers.
func MenuShellSurface(el ui.Element) ui.Element {
	el.Style(s.Cursor(s.CursorDefault), PopupTransition())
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

	renderCard := func(backdrop ui.Element) {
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
			card.Style(s.Origin(pl.OriginX, pl.OriginY))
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
			onClose := opts.OnClose
			if !opts.DisableEsc {
				card.OverlayShortcut(0, ui.KeyEscape, onClose)
			}
			if backdrop.Valid() {
				backdrop.OnClick(onClose)
			}
		}
	}

	if opts.Inline {
		renderCard(ui.Element{})
		return
	}
	ui.Overlay(func() {
		backdropKey := "floating-menu-backdrop"
		if opts.ID != "" {
			backdropKey = opts.ID + "-backdrop"
		}
		backdrop := ui.Box().Key(backdropKey).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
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
			Scroll().Style(s.Width(s.Fill), s.MaxHeight(layout.InnerMaxHeight)).Children(func() {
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
