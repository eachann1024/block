package theme

import (
	"sync"
	"sync/atomic"
)

var (
	themeRev       atomic.Uint64
	revListenersMu sync.RWMutex
	revNextID      uint64
	revListeners   = map[uint64]func(){}
)

// Revision returns a monotonically increasing counter bumped whenever global
// theme state (dark mode, skin, language, typography, zoom, or folder rules) changes.
func Revision() uint64 {
	return themeRev.Load()
}

// BumpRevision increments the global theme revision and notifies all subscribers.
// Subscribers that update MyGo 1.0 signals must dispatch onto the window thread
// via c.Post when called off the UI thread.
func BumpRevision() {
	themeRev.Add(1)
	revListenersMu.RLock()
	if len(revListeners) == 0 {
		revListenersMu.RUnlock()
		return
	}
	fns := make([]func(), 0, len(revListeners))
	for _, fn := range revListeners {
		fns = append(fns, fn)
	}
	revListenersMu.RUnlock()
	for _, fn := range fns {
		fn()
	}
}

// SubscribeRevision registers fn to be invoked whenever global theme state
// changes, returning an unsubscribe function suitable for ui.OnCleanup.
func SubscribeRevision(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	revListenersMu.Lock()
	revNextID++
	id := revNextID
	revListeners[id] = fn
	revListenersMu.Unlock()
	return func() {
		revListenersMu.Lock()
		delete(revListeners, id)
		revListenersMu.Unlock()
	}
}
