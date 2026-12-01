package app

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

type pluginDevWatchState struct {
	mu      sync.Mutex
	enabled bool
	stopped bool
	cancel  context.CancelFunc
}

const (
	pluginDevWatchDebounce    = 400 * time.Millisecond
	pluginDevWatchMaxDelay    = 2 * time.Second
	pluginDevWatchBackoffBase = time.Second
	pluginDevWatchBackoffMax  = 30 * time.Second
)

// StartPluginDevWatch starts watching <BlockAppData>/apps-dev for local plugin
// changes. It must be called after mygo.App.IsReady() and is skipped in smoke /
// automation runs by the caller.
func (w *Workspace) StartPluginDevWatch() {
	if !mygo.App.IsReady() {
		return
	}
	sup := w.Plugins()
	if sup == nil {
		return
	}
	devRoot := sup.DevRoot()
	if strings.TrimSpace(devRoot) == "" {
		return
	}

	s := &w.pluginDevWatch
	s.mu.Lock()
	s.enabled = true
	if s.stopped || s.cancel != nil {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.mu.Unlock()

	go w.runPluginDevWatch(ctx, devRoot)
}

// StopPluginDevWatch stops the local plugin development directory watcher.
func (w *Workspace) StopPluginDevWatch() {
	s := &w.pluginDevWatch
	s.mu.Lock()
	s.stopped = true
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ResumePluginDevWatch restarts the watcher after a canceled quit if it was
// previously enabled.
func (w *Workspace) ResumePluginDevWatch() {
	s := &w.pluginDevWatch
	s.mu.Lock()
	wasEnabled := s.enabled
	s.stopped = false
	s.mu.Unlock()
	if wasEnabled {
		w.StartPluginDevWatch()
	}
}

func (w *Workspace) runPluginDevWatch(ctx context.Context, devRoot string) {
	cleanRoot := filepath.Clean(devRoot)
	backoff := pluginDevWatchBackoffBase

	for {
		if ctx.Err() != nil {
			return
		}
		if err := os.MkdirAll(cleanRoot, 0o755); err != nil {
			if !sleepPluginDevWatch(ctx, backoff) {
				return
			}
			backoff = nextPluginDevBackoff(backoff)
			continue
		}

		watcher, err := mygo.WatchFiles(ctx, cleanRoot, mygo.FileWatchOptions{
			Recursive: true,
			HintsOnly: true,
			Debounce:  pluginDevWatchDebounce,
			MaxDelay:  pluginDevWatchMaxDelay,
			// p is relative to the watched folder, which is ".".
			Ignore: func(p string, isDir bool) bool {
				base := path.Base(p)
				return base == "node_modules" || base == "__pycache__" ||
					(base != "." && strings.HasPrefix(base, "."))
			},
		})
		// Scan once the watch is on, so no edit falls between the two. Without a
		// watch this still picks changes up at the backoff interval.
		if sup := w.Plugins(); sup != nil {
			sup.SyncDevPluginsAsync()
		}
		if err != nil {
			if !sleepPluginDevWatch(ctx, backoff) {
				return
			}
			backoff = nextPluginDevBackoff(backoff)
			continue
		}

		started := time.Now()
		for {
			if _, err := watcher.Next(ctx); err != nil {
				break
			}
			if sup := w.Plugins(); sup != nil {
				sup.SyncDevPluginsAsync()
			}
		}
		_ = watcher.Close()

		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > 5*time.Second {
			backoff = pluginDevWatchBackoffBase
		}
		if !sleepPluginDevWatch(ctx, backoff) {
			return
		}
		backoff = nextPluginDevBackoff(backoff)
	}
}

func sleepPluginDevWatch(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func nextPluginDevBackoff(cur time.Duration) time.Duration {
	next := cur * 2
	if next > pluginDevWatchBackoffMax {
		return pluginDevWatchBackoffMax
	}
	return next
}
