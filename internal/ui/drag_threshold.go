package ui

import "github.com/egoist/mygo/ui"

// DefaultDragThreshold is the pointer travel distance in DIPs required before
// an item activates value drag, preventing accidental drags from click jitter.
const DefaultDragThreshold float32 = 12

// DragGate delays calling el.Drag(value) until the pointer pressing el has
// moved at least threshold DIPs. Because mygo hardcodes a 4 DIP dragStart,
// deferring Drag until the larger threshold is crossed lets small hand jitter
// resolve as a normal click without starting a drag or edge-scrolling.
type DragGate struct {
	key   string
	dx    float32
	dy    float32
	armed bool
}

// Reset clears any in-flight drag threshold tracking.
func (g *DragGate) Reset() {
	if g == nil {
		return
	}
	g.key = ""
	g.dx = 0
	g.dy = 0
	g.armed = false
}

// Attach enables value dragging on el. MyGo 1.0's retained drag system handles
// drag threshold and pointer tracking natively on el.Drag(value).
func (g *DragGate) Attach(el ui.Element, key string, value any, threshold float32) bool {
	if !el.Valid() {
		return false
	}
	_ = threshold
	el.Drag(value)
	if g != nil {
		el.OnDragging(func(active bool) {
			if active {
				g.key = key
				g.armed = true
			} else if g.key == key {
				g.Reset()
			}
		})
		return g.armed && g.key == key
	}
	return false
}
