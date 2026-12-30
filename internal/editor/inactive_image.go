package editor

import (
	"crypto/sha256"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"
)

// The session owns the entry. The process-wide queue can evict its pixels
// without retaining a session or taking another window's imageMu.
type localBitmap struct {
	digest  [sha256.Size]byte
	bytes   int64
	parked  atomic.Pointer[ui.Bitmap]
	expires time.Time
}

var inactiveImages struct {
	sync.Mutex
	order    []weak.Pointer[localBitmap]
	sweeping bool
}

// Charge DecodeBitmap's retained input and every possible MyGo mip level.
func localBitmapBytes(b *ui.Bitmap, capacity int) int64 {
	n := int64(capacity)
	for w, h := b.Size(); ; w, h = max(1, (w+1)/2), max(1, (h+1)/2) {
		n += int64(w) * int64(h) * 4
		if w == 1 && h == 1 {
			return n
		}
	}
}

// Reserve headroom for foreground work. Use the same accounting as the
// Go soft limit, including non-heap memory and excluding released pages.
func inactiveBitmapBudget() int64 {
	limit := debug.SetMemoryLimit(-1)
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(samples)
	used := int64(samples[0].Value.Uint64() - samples[1].Value.Uint64())
	if used >= limit-limit/4 {
		return 0
	}
	return min(int64(64<<20), limit/5)
}

// One timer for all windows. Expire even if no further tabs are opened.
func expireInactiveImages() {
	q := &inactiveImages
	q.Lock()
	defer q.Unlock()
	now := time.Now()
	pressure := inactiveBitmapBudget() == 0
	q.order = slices.DeleteFunc(q.order, func(ref weak.Pointer[localBitmap]) bool {
		e := ref.Value()
		if e == nil || e.parked.Load() == nil {
			return true
		}
		if !pressure && now.Before(e.expires) {
			return false
		}
		e.parked.Store(nil)
		return true
	})
	q.sweeping = len(q.order) > 0
	if q.sweeping {
		time.AfterFunc(5*time.Second, expireInactiveImages)
	}
}

func (s *Session) parkLocalBitmapsLocked() {
	q := &inactiveImages
	q.Lock()
	defer q.Unlock()
	if len(s.localBitmaps) == 0 && len(q.order) == 0 {
		return
	}
	budget := inactiveBitmapBudget()
	for src, entry := range s.localBitmaps {
		if entry.parked.Load() == nil && s.imageCache[src] == nil {
			delete(s.localBitmaps, src)
		}
	}
	for _, src := range s.imageOrder {
		entry := s.localBitmaps[src]
		b, ok := s.imageCache[src].(*ui.Bitmap)
		if !ok || entry == nil {
			continue
		}
		// A single oversized bitmap should not displace the whole working set.
		if entry.bytes > budget/2 {
			delete(s.localBitmaps, src)
			continue
		}
		entry.parked.Store(b)
		entry.expires = time.Now().Add(30 * time.Second)
		q.order = append(q.order, weak.Make(entry))
	}
	// Keep the newest entries across windows, including when the limit fell.
	count := 0
	for i := len(q.order) - 1; i >= 0; i-- {
		if e := q.order[i].Value(); e != nil && e.parked.Load() != nil {
			if count >= 32 || e.bytes > budget {
				e.parked.Store(nil)
				continue
			}
			count++
			budget -= e.bytes
		}
	}
	q.order = slices.DeleteFunc(q.order, func(ref weak.Pointer[localBitmap]) bool {
		e := ref.Value()
		return e == nil || e.parked.Load() == nil
	})
	if len(q.order) > 0 && !q.sweeping {
		q.sweeping = true
		time.AfterFunc(5*time.Second, expireInactiveImages)
	}
}
