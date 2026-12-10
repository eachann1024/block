package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"block/internal/files"
)

const (
	videoProgressFile       = "video-progress.json"
	videoProgressMaxEntries = 500
	// Shorter clips always start over; so does a video left near either end. The tail that counts
	// as "finished" is a tenth of the video, kept between the two bounds.
	videoProgressMinDuration = 10 * time.Second
	videoProgressHeadSkip    = 2 * time.Second
	videoProgressTailMin     = 2 * time.Second
	videoProgressTailMax     = 10 * time.Second
)

// videoProgressEntry is where one video file was left off.
type videoProgressEntry struct {
	PosMs int64 `json:"pos"`
	Size  int64 `json:"size"`
	At    int64 `json:"at"`
}

var videoProgress struct {
	mu      sync.Mutex
	loaded  bool
	items   map[string]videoProgressEntry
	writeMu sync.Mutex
}

func videoProgressDisabled() bool {
	return testing.Testing()
}

func loadVideoProgressLocked() {
	if videoProgress.loaded {
		return
	}
	videoProgress.loaded = true
	videoProgress.items = make(map[string]videoProgressEntry)
	raw, err := os.ReadFile(filepath.Join(files.AppDataDir(), videoProgressFile))
	if err != nil {
		return
	}
	_ = json.Unmarshal(raw, &videoProgress.items)
	if videoProgress.items == nil {
		videoProgress.items = make(map[string]videoProgressEntry)
	}
}

// lookupVideoProgress returns where path was left off, or 0 to start from the beginning.
func lookupVideoProgress(path string) time.Duration {
	if path == "" || videoProgressDisabled() {
		return 0
	}
	clean := filepath.Clean(path)
	videoProgress.mu.Lock()
	loadVideoProgressLocked()
	e, ok := videoProgress.items[clean]
	videoProgress.mu.Unlock()
	if !ok || e.PosMs <= 0 {
		return 0
	}
	// A different file now lives at this path: its old position means nothing.
	if info, err := os.Stat(clean); err != nil || info.Size() != e.Size {
		return 0
	}
	return time.Duration(e.PosMs) * time.Millisecond
}

// rememberVideoProgress records where path was left off, or forgets it when there is nothing worth
// resuming (short video, barely started, or watched to the end).
func rememberVideoProgress(path string, pos, dur time.Duration, ended bool) {
	if path == "" || dur <= 0 || videoProgressDisabled() {
		return
	}
	clean := filepath.Clean(path)
	keep := !ended && dur >= videoProgressMinDuration &&
		pos >= videoProgressHeadSkip && pos <= dur-min(max(dur/10, videoProgressTailMin), videoProgressTailMax)
	var size int64
	if keep {
		info, err := os.Stat(clean)
		if err != nil {
			return
		}
		size = info.Size()
	}

	videoProgress.mu.Lock()
	loadVideoProgressLocked()
	old, had := videoProgress.items[clean]
	if keep {
		posMs := pos.Milliseconds()
		if had && old.PosMs == posMs && old.Size == size {
			videoProgress.mu.Unlock()
			return
		}
		videoProgress.items[clean] = videoProgressEntry{PosMs: posMs, Size: size, At: time.Now().Unix()}
		for len(videoProgress.items) > videoProgressMaxEntries {
			oldestKey, oldestAt := "", int64(0)
			for k, v := range videoProgress.items {
				if oldestKey == "" || v.At < oldestAt {
					oldestKey, oldestAt = k, v.At
				}
			}
			delete(videoProgress.items, oldestKey)
		}
	} else {
		if !had {
			videoProgress.mu.Unlock()
			return
		}
		delete(videoProgress.items, clean)
	}
	videoProgress.mu.Unlock()

	go func() {
		// One writer at a time, each writing the newest state, so a slow write never lands last.
		videoProgress.writeMu.Lock()
		defer videoProgress.writeMu.Unlock()
		videoProgress.mu.Lock()
		raw, err := json.Marshal(videoProgress.items)
		videoProgress.mu.Unlock()
		if err != nil {
			return
		}
		dir := files.AppDataDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
		target := filepath.Join(dir, videoProgressFile)
		tmp := target + ".tmp"
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			return
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
		}
	}()
}
