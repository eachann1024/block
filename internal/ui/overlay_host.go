package ui

import (
	"fmt"
	"slices"

	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OverlayGeom holds reactive layout geometry for a persistent overlay shell so
// its outer container can reposition or resize without destroying the overlay
// or replaying Enter/Exit transitions.
type OverlayGeom struct {
	X, Y          float32
	Width         float32
	Height        float32
	MaxHeight     float32
	MinWidth      float32
	MaxWidth      float32
	FixedHeight   bool
	Centered      bool
	PadTop        float32
	PadRight      float32
	PadBottom     float32
	PadLeft       float32
	Offset        ui.Point
	Placement     ResolvedPlacement
}

// OverlaySlot represents a persistent overlay mounted outside RenderRoot's
// root ui.Dynamic. Its outer shell is created once when the overlay opens and
// stays alive across full-tree Invalidations; only its inner body refreshes.
type OverlaySlot struct {
	id         string
	key        string
	host       *overlayHost
	rev        *ui.Signal[uint64]
	geom       *ui.Signal[OverlayGeom]
	onClose    func()
	mount      func(slot *OverlaySlot)
	body       func(slot *OverlaySlot)
	scroll     *ui.ScrollState
	menuScale  float32
	modalDepth int
	panel      ui.Element
}

// Geom returns the current overlay geometry reactively (tracks in style.Dynamic).
func (sl *OverlaySlot) Geom() OverlayGeom {
	if sl == nil || sl.geom == nil {
		return OverlayGeom{}
	}
	return sl.geom.Get()
}

// GeomPeek returns the current overlay geometry without tracking.
func (sl *OverlaySlot) GeomPeek() OverlayGeom {
	if sl == nil || sl.geom == nil {
		return OverlayGeom{}
	}
	return sl.geom.Peek()
}

// Close invokes the latest OnClose callback submitted for this overlay.
func (sl *OverlaySlot) Close() {
	if sl != nil && sl.onClose != nil {
		sl.onClose()
	}
}

// Scroll returns a persistent ScrollState owned by this overlay slot.
func (sl *OverlaySlot) Scroll() *ui.ScrollState {
	if sl == nil {
		return ui.NewScrollState()
	}
	if sl.scroll == nil {
		sl.scroll = ui.NewScrollState()
	}
	return sl.scroll
}

// Refresh forces this overlay slot's inner body to re-render locally without
// invalidating the parent window or recreating the overlay shell.
func (sl *OverlaySlot) Refresh() {
	if sl != nil && sl.rev != nil {
		sl.rev.Set(sl.rev.Peek() + 1)
	}
}

// RenderBody mounts the reactive inner body of this overlay slot. Call this
// once inside the persistent shell's container Children callback.
func (sl *OverlaySlot) RenderBody() {
	if sl == nil {
		return
	}
	runBody := func() {
		prevModal := modalDepth
		modalDepth = sl.modalDepth
		defer func() { modalDepth = prevModal }()
		WithMenuScale(sl.menuScale, func() {
			if sl.body != nil {
				sl.body(sl)
			}
		})
	}
	if sl.host == nil {
		runBody()
		return
	}
	ui.Dynamic(func() {
		_ = sl.rev.Get()
		sl.host.beginScope(sl.key)
		ui.Untrack(func() struct{} {
			runBody()
			return struct{}{}
		})
		sl.host.endScope(sl.key)
	})
}

type overlayHost struct {
	c          *ui.Context
	ids        *ui.Signal[[]string]
	slots      map[string]*OverlaySlot
	children   map[string][]string
	pending    map[string][]string
	scopeStack []string
}

func newOverlayHost(c *ui.Context) *overlayHost {
	return &overlayHost{
		c:        c,
		ids:      ui.NewSignalFunc([]string(nil), slices.Equal).OwnedWrite(),
		slots:    map[string]*OverlaySlot{},
		children: map[string][]string{},
		pending:  map[string][]string{},
	}
}

func (h *overlayHost) mount() {
	ui.For(h.ids, func(key string) string { return key }, func(key string) {
		sl := h.slots[key]
		if sl == nil {
			return
		}
		ui.Overlay(func() {
			prevModal := modalDepth
			modalDepth = sl.modalDepth
			defer func() { modalDepth = prevModal }()
			WithMenuScale(sl.menuScale, func() {
				if sl.mount != nil {
					sl.mount(sl)
				}
			})
		})
	})
}

func (h *overlayHost) currentScope() string {
	if len(h.scopeStack) == 0 {
		return ""
	}
	return h.scopeStack[len(h.scopeStack)-1]
}

func (h *overlayHost) beginScope(owner string) {
	h.scopeStack = append(h.scopeStack, owner)
	h.pending[owner] = h.pending[owner][:0]
}

func (h *overlayHost) removeSubtree(key string) {
	if kids := h.children[key]; len(kids) > 0 {
		for _, k := range kids {
			h.removeSubtree(k)
		}
		delete(h.children, key)
	}
	delete(h.pending, key)
	delete(h.slots, key)
}

func (h *overlayHost) flatten() []string {
	var out []string
	var walk func(owner string)
	walk = func(owner string) {
		for _, k := range h.children[owner] {
			if _, ok := h.slots[k]; !ok {
				continue
			}
			out = append(out, k)
			walk(k)
		}
	}
	walk("")
	return out
}

func (h *overlayHost) endScope(owner string) {
	if n := len(h.scopeStack); n > 0 && h.scopeStack[n-1] == owner {
		h.scopeStack = h.scopeStack[:n-1]
	}
	nextKids := slices.Clone(h.pending[owner])
	prevKids := h.children[owner]
	h.children[owner] = nextKids

	for _, oldKey := range prevKids {
		if !slices.Contains(nextKids, oldKey) {
			h.removeSubtree(oldKey)
		}
	}
	h.ids.Set(h.flatten())
}

func overlayHostFor(c *ui.Context) *overlayHost {
	if c == nil {
		return nil
	}
	winRevMu.RLock()
	entry := winRevSigs[c]
	winRevMu.RUnlock()
	if entry == nil {
		return nil
	}
	return entry.overlays
}

func overlaySlotKey(c *ui.Context, id string, scale float32) string {
	prefBits := 0
	if c != nil {
		p := c.Preferences()
		if theme.GlassUsesOpaqueSurface(p) {
			prefBits |= 1
		}
		if p.HighContrast {
			prefBits |= 2
		}
	}
	return fmt.Sprintf("%s#%d#%d#%d", id, theme.Revision(), int(scale*100+0.5), prefBits)
}

// PersistentOverlay submits a persistent overlay identified by id to the
// window-level overlay host.
//
// When id first appears, mount(slot) runs once inside a persistent ui.Overlay
// outside RenderRoot's root ui.Dynamic so the outer shell (backdrop/scrim,
// card surface, ApplyPlacementMotion/ModalSpringTransition) plays Enter once
// and is never destroyed on subsequent full-tree Invalidations.
//
// On every subsequent frame that still submits id, slot's geometry, onClose,
// and body callback are updated in place and only slot.RenderBody() refreshes.
// When a frame stops submitting id, the overlay unmounts cleanly and plays
// Exit once.
func PersistentOverlay(id string, geom OverlayGeom, onClose func(), mount func(slot *OverlaySlot), body func(slot *OverlaySlot)) {
	c := ui.Current()
	scale := MenuScale()
	h := overlayHostFor(c)
	if h == nil || id == "" {
		// Offscreen or non-RenderRoot fallback: mount inline as a standard overlay.
		sl := &OverlaySlot{
			id:         id,
			geom:       ui.NewSignal(geom).OwnedWrite(),
			onClose:    onClose,
			mount:      mount,
			body:       body,
			menuScale:  scale,
			modalDepth: modalDepth,
		}
		ui.Overlay(func() {
			if mount != nil {
				mount(sl)
			}
		})
		return
	}

	key := overlaySlotKey(c, id, scale)
	owner := h.currentScope()
	if !slices.Contains(h.pending[owner], key) {
		h.pending[owner] = append(h.pending[owner], key)
	}

	if sl, exists := h.slots[key]; exists {
		sl.onClose = onClose
		sl.body = body
		sl.menuScale = scale
		sl.modalDepth = modalDepth
		sl.geom.Set(geom)
		sl.rev.Set(sl.rev.Peek() + 1)
		return
	}

	sl := &OverlaySlot{
		id:         id,
		key:        key,
		host:       h,
		rev:        ui.NewSignal[uint64](0).OwnedWrite(),
		geom:       ui.NewSignal(geom).OwnedWrite(),
		onClose:    onClose,
		mount:      mount,
		body:       body,
		menuScale:  scale,
		modalDepth: modalDepth,
	}
	h.slots[key] = sl
}

// PersistentOverlayShell is a convenience helper for overlays whose outer
// structure is built once by mount(slot) and whose dynamic content is rendered
// via slot.RenderBody(), without needing explicit OverlayGeom tracking.
func PersistentOverlayShell(id string, onClose func(), mount func(slot *OverlaySlot), body func(slot *OverlaySlot)) {
	PersistentOverlay(id, OverlayGeom{}, onClose, mount, body)
}

// PersistentOverlayContent mounts an overlay whose entire tree has no outer
// Enter/Exit transition on the overlay root (e.g. pointer scrims, simple HUDs,
// tooltips, or overlays that manage their own inner transitions) inside a
// persistent ui.Overlay layer so the layer itself is never torn down across
// RenderRoot rebuilds.
func PersistentOverlayContent(id string, body func()) {
	PersistentOverlay(id, OverlayGeom{}, nil, func(slot *OverlaySlot) {
		slot.RenderBody()
	}, func(_ *OverlaySlot) {
		if body != nil {
			body()
		}
	})
}

// PersistentMenuSpec configures a persistent positioned menu/popover overlay
// whose backdrop and card shell survive RenderRoot rebuilds with zero flicker.
type PersistentMenuSpec struct {
	ID             string
	Placement      ResolvedPlacement
	Width          float32
	Height         float32 // used when FixedHeight is true
	MaxHeight      float32
	MinWidth       float32
	MaxWidth       float32
	FixedHeight    bool
	Row            bool // true uses ui.Row for the card instead of ui.Column
	NoPadding      bool // true uses MenuShellSurface instead of MenuSurface
	CustomSurface  func(card ui.Element)
	Role           ui.AccessRole
	Label          string
	Focusable      bool
	AutoFocus      bool
	DisableMotion  bool
	DisableEsc     bool
	NoBackdrop     bool
	BackdropPress  bool // true closes on PointerPress instead of OnClick (for context menus / press-outside)
	BackdropKey    string
	BackdropStyle  []s.Attr
	CardExtraStyle []s.Attr
	OnClose        func()
}

// PersistentMenuOverlay renders a positioned floating menu/popover whose
// backdrop, card shell, surface, and placement motion live persistently across
// RenderRoot rebuilds, while body(panel) refreshes inside card.
func PersistentMenuOverlay(spec PersistentMenuSpec, body func(panel ui.Element)) {
	geom := OverlayGeom{
		X:           spec.Placement.X,
		Y:           spec.Placement.Y,
		Width:       spec.Width,
		Height:      spec.Height,
		MaxHeight:   spec.MaxHeight,
		MinWidth:    spec.MinWidth,
		MaxWidth:    spec.MaxWidth,
		FixedHeight: spec.FixedHeight,
		Placement:   spec.Placement,
	}
	PersistentOverlay(spec.ID, geom, spec.OnClose, func(slot *OverlaySlot) {
		if !spec.NoBackdrop {
			backdropKey := spec.BackdropKey
			if backdropKey == "" {
				if spec.ID != "" {
					backdropKey = spec.ID + "-backdrop"
				} else {
					backdropKey = "floating-menu-backdrop"
				}
			}
			bAttrs := []s.Attr{s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)}
			if len(spec.BackdropStyle) > 0 {
				bAttrs = append(bAttrs, spec.BackdropStyle...)
			}
			backdrop := ui.Box().Key(backdropKey).Style(bAttrs...)
			if spec.BackdropPress {
				backdrop.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						slot.Close()
					}
				})
			} else {
				backdrop.OnClick(slot.Close)
			}
		}

		var card ui.Element
		if spec.Row {
			card = ui.Row()
		} else {
			card = ui.Column()
		}
		if spec.ID != "" {
			card.Key(spec.ID)
		}
		card.Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			g := slot.Geom()
			attrs := []s.Attr{s.Left(g.X), s.Top(g.Y)}
			if g.Width > 0 {
				attrs = append(attrs, s.Width(g.Width))
			}
			if g.MinWidth > 0 {
				attrs = append(attrs, s.MinWidth(g.MinWidth))
			}
			if g.MaxWidth > 0 {
				attrs = append(attrs, s.MaxWidth(g.MaxWidth))
			}
			if g.FixedHeight && g.Height > 0 {
				attrs = append(attrs, s.Height(g.Height))
			} else if g.MaxHeight > 0 {
				attrs = append(attrs, s.MaxHeight(g.MaxHeight))
			}
			return s.Of(attrs...)
		}))
		if len(spec.CardExtraStyle) > 0 {
			card.Style(spec.CardExtraStyle...)
		}
		if spec.Role != 0 {
			card.Role(spec.Role)
		}
		if spec.Label != "" {
			card.Label(spec.Label)
		}
		if spec.Focusable || spec.AutoFocus {
			card.Focusable().FocusRing(false)
		}
		if spec.AutoFocus {
			card.AutoFocus()
		}
		if spec.CustomSurface != nil {
			spec.CustomSurface(card)
		} else if spec.NoPadding {
			MenuShellSurface(card)
		} else {
			MenuSurface(card)
		}
		if !spec.DisableMotion {
			ApplyPlacementMotion(card, slot.GeomPeek().Placement)
		}
		if !spec.DisableEsc {
			card.OverlayShortcut(0, ui.KeyEscape, slot.Close)
		}
		slot.panel = card
		card.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *OverlaySlot) {
		if body == nil {
			return
		}
		var inner ui.Element
		if spec.Row {
			inner = ui.Row().Style(s.Align(s.Center))
		} else {
			innerAttrs := []s.Attr{s.Width(s.Fill), s.MinWidth(0)}
			if spec.FixedHeight {
				innerAttrs = append(innerAttrs, s.Grow(1), s.MinHeight(0))
			}
			if !spec.NoPadding {
				innerAttrs = append(innerAttrs, s.Gap(MenuPx(theme.MenuGap)))
			}
			inner = ui.Column().Style(innerAttrs...)
		}
		body(inner)
	})
}
