package ui

import (
	"slices"
	"sync"

	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// CornerDockEditor anchors to the active editor/workspace pane's top-right corner.
	CornerDockEditor = "editor"
	// CornerDockWindow anchors to the full window's top-right corner.
	CornerDockWindow = "window"
)

const (
	// CornerDockOrderFindBar places find bars at the top of the corner dock.
	CornerDockOrderFindBar = 100
	// CornerDockOrderToast places global/plugin toasts below find bars.
	CornerDockOrderToast = 200
)

// CornerDockAnchor defines the top-right anchor and layout constraints for a corner dock.
type CornerDockAnchor struct {
	Top      float32
	Right    float32
	MaxWidth float32 // optional; <= 0 omits MaxWidth on the dock column
	Gap      float32 // optional; <= 0 defaults to theme.Space10
	Snap     bool    // true skips SpringPanelTo for Top/Right
}

// ToastWidthBounds returns the hug-content width range for a top-right toast
// card living in a column colW wide: max = clamp(colW*ratio, floor, ActionWidth),
// shrinking to colW minus narrow insets when the column cannot fit the floor;
// min = PillMinWidth (never above max). colW <= 0 falls back to ActionWidth.
func ToastWidthBounds(colW float32) (minW, maxW float32) {
	maxW = theme.ToastBannerActionWidth
	if colW > 0 {
		maxW = min(max(colW*theme.ToastBannerMaxRatio, theme.ToastBannerMaxFloor), theme.ToastBannerActionWidth)
		maxW = min(maxW, max(colW-2*theme.ToastBannerNarrowInset, 1))
	}
	minW = min(theme.ToastBannerPillMinWidth, maxW)
	return minW, maxW
}

// CornerDockItem is a single overlay item registered into a corner dock for the current frame.
type CornerDockItem struct {
	Key    string
	Order  int
	Render func()
}

type cornerDockRegistryKey struct{}

type cornerDockSlot struct {
	anchor    CornerDockAnchor
	hasAnchor bool
	items     []CornerDockItem
}

type cornerDockRegistry struct {
	hosted bool
	order  []string
	docks  map[string]*cornerDockSlot
}

var (
	cornerDockMu   sync.Mutex
	cornerDockRegs = map[*ui.Context]*cornerDockRegistry{}
)

func cornerDockReg() *cornerDockRegistry {
	c := ui.Current()
	if c == nil {
		return nil
	}
	cornerDockMu.Lock()
	defer cornerDockMu.Unlock()
	reg, ok := cornerDockRegs[c]
	if !ok {
		reg = &cornerDockRegistry{
			docks: make(map[string]*cornerDockSlot),
		}
		cornerDockRegs[c] = reg
	}
	return reg
}

func (r *cornerDockRegistry) ensureSlot(dockID string) *cornerDockSlot {
	if r.docks == nil {
		r.docks = make(map[string]*cornerDockSlot)
	}
	slot, ok := r.docks[dockID]
	if !ok {
		slot = &cornerDockSlot{}
		r.docks[dockID] = slot
		r.order = append(r.order, dockID)
	}
	return slot
}

// BeginCornerDocks resets per-frame corner dock registrations and marks the
// current frame as host-managed so components defer rendering until RenderCornerDocks.
func BeginCornerDocks() {
	reg := cornerDockReg()
	if reg == nil {
		return
	}
	reg.hosted = true
	for _, slot := range reg.docks {
		slot.items = slot.items[:0]
		slot.hasAnchor = false
	}
}

// HasCornerDockHost reports whether BeginCornerDocks was called for the current frame.
func HasCornerDockHost() bool {
	reg := cornerDockReg()
	return reg != nil && reg.hosted
}

// SetCornerDockAnchor sets the top-right anchor for dockID in the current frame.
func SetCornerDockAnchor(dockID string, anchor CornerDockAnchor) {
	reg := cornerDockReg()
	if reg == nil || dockID == "" {
		return
	}
	slot := reg.ensureSlot(dockID)
	slot.anchor = anchor
	slot.hasAnchor = true
}

// CornerDockMaxWidth returns the anchor's configured MaxWidth for dockID in the
// current frame, or 0 if unset.
func CornerDockMaxWidth(dockID string) float32 {
	reg := cornerDockReg()
	if reg == nil || dockID == "" {
		return 0
	}
	slot := reg.docks[dockID]
	if slot == nil || !slot.hasAnchor {
		return 0
	}
	return slot.anchor.MaxWidth
}

// RegisterCornerDockItem queues an overlay item in dockID for the current frame.
// Items with the same non-empty Key replace any earlier registration in the same frame.
func RegisterCornerDockItem(dockID string, item CornerDockItem) {
	reg := cornerDockReg()
	if reg == nil || dockID == "" || item.Render == nil {
		return
	}
	slot := reg.ensureSlot(dockID)
	if item.Key != "" {
		for i := range slot.items {
			if slot.items[i].Key == item.Key {
				slot.items[i] = item
				return
			}
		}
	}
	slot.items = append(slot.items, item)
}

// RenderCornerDocks renders every corner dock that has registered items this frame,
// stacking items vertically from top to bottom by Order, then clears the frame queue.
func RenderCornerDocks() {
	reg := cornerDockReg()
	if reg == nil {
		return
	}
	defer func() {
		reg.hosted = false
		for _, slot := range reg.docks {
			slot.items = slot.items[:0]
			slot.hasAnchor = false
		}
	}()

	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, dockID := range reg.order {
		slot := reg.docks[dockID]
		if slot == nil || len(slot.items) == 0 {
			continue
		}
		slices.SortStableFunc(slot.items, func(a, b CornerDockItem) int {
			return a.Order - b.Order
		})
		anchor := slot.anchor
		gap := anchor.Gap
		if gap <= 0 {
			gap = theme.Space10
		}
		items := append([]CornerDockItem(nil), slot.items...)

		PersistentOverlayContent("corner-dock-"+dockID, func() {
			col := ui.Column().Key("corner-dock-" + dockID).Style(s.Position(s.Absolute))
			top := anchor.Top
			right := anchor.Right
			if !anchor.Snap {
				top = SpringPanelTo(col, "corner-dock-top-"+dockID, top)
				right = SpringPanelTo(col, "corner-dock-right-"+dockID, right)
			}
			colAttrs := []s.Attr{s.Position(s.Absolute), s.Top(top), s.Right(right), s.Gap(gap), s.Align(s.End)}
			if anchor.MaxWidth > 0 {
				colAttrs = append(colAttrs, s.MaxWidth(anchor.MaxWidth))
			}
			col.Style(colAttrs...).PassThrough(true)
			col.Children(func() {
				for _, it := range items {
					it.Render()
				}
			})
		})
	}
}
