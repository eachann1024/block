package editor

import (
	"io"
	"sync"

	"block/internal/media"
	"block/internal/model"
)

const (
	maxConcurrentVideoLoad  = 2
	videoOffscreenEvictGens = 180
	videoStreamMemoryWeight = 4 * 1024 * 1024
)

type videoLoadResult struct {
	filePath string
	fileSize int64
	raw      []byte
	err      error
}

// mediaLoaderState holds async video loading and orphan-pruning cache state for a Session.
type mediaLoaderState struct {
	mu                sync.Mutex
	epoch             uint64
	loading           map[string]bool
	ready             map[string]videoLoadResult
	sizes             map[string]int64 // videos read once but turned away for lack of budget
	openFrameGen      uint64
	orphanChecked     bool
	orphanDocRev      uint64
	orphanPlayerCount int
	docMediaDoc       *model.Doc
	docMediaRev       uint64
	docMedia          []docMediaEntry
}

func (s *Session) ensureMediaLoader() *mediaLoaderState {
	if s.mediaLoader == nil {
		s.mediaLoader = &mediaLoaderState{
			loading: make(map[string]bool),
			ready:   make(map[string]videoLoadResult),
			sizes:   make(map[string]int64),
		}
	}
	return s.mediaLoader
}

func (s *Session) resetVideoLoader() {
	if s.mediaLoader == nil {
		return
	}
	m := s.mediaLoader
	m.mu.Lock()
	m.epoch++
	clear(m.loading)
	clear(m.ready)
	clear(m.sizes)
	m.openFrameGen = 0
	m.orphanChecked = false
	m.orphanDocRev = 0
	m.orphanPlayerCount = 0
	m.docMediaDoc = nil
	m.docMediaRev = 0
	m.docMedia = nil
	m.mu.Unlock()
}

// dropStaleReadyVideos frees files read for blocks no longer on screen, so
// scrolling past many videos never piles their bytes up.
func (s *Session) dropStaleReadyVideos() {
	if s.mediaLoader == nil || s.imageFrameGen == 0 {
		return
	}
	m := s.mediaLoader
	m.mu.Lock()
	for src := range m.ready {
		if s.videoLastFrame[src]+2 < s.imageFrameGen {
			delete(m.ready, src)
		}
	}
	m.mu.Unlock()
}

func (s *Session) forgetLoadedVideo(src string) {
	if s.mediaLoader == nil {
		return
	}
	m := s.mediaLoader
	m.mu.Lock()
	delete(m.ready, src)
	delete(m.sizes, src)
	m.mu.Unlock()
}

// videoWaitsForRoom reports whether src was read but did not fit the budget.
func (s *Session) videoWaitsForRoom(src string) bool {
	return s.mediaLoader != nil && s.mediaLoader.sizes[src] > 0
}

func (s *Session) isVideoLoading(src string) bool {
	if s.mediaLoader == nil || src == "" {
		return false
	}
	m := s.mediaLoader
	m.mu.Lock()
	_, ready := m.ready[src]
	loading := m.loading[src]
	m.mu.Unlock()
	return loading || ready
}

func (s *Session) takeReadyVideo(src string) (videoLoadResult, bool) {
	if s.mediaLoader == nil || src == "" {
		return videoLoadResult{}, false
	}
	m := s.mediaLoader
	m.mu.Lock()
	res, ok := m.ready[src]
	if ok {
		delete(m.ready, src)
	}
	m.mu.Unlock()
	return res, ok
}

func (s *Session) hasMoreReadyVideos() bool {
	if s.mediaLoader == nil {
		return false
	}
	m := s.mediaLoader
	m.mu.Lock()
	n := len(m.ready)
	m.mu.Unlock()
	return n > 0
}

func (s *Session) enqueueVideoLoad(src string, force bool) {
	if src == "" {
		return
	}
	dir := s.mediaDir()
	m := s.ensureMediaLoader()
	m.mu.Lock()
	if m.loading[src] {
		m.mu.Unlock()
		return
	}
	if _, ready := m.ready[src]; ready {
		m.mu.Unlock()
		return
	}
	if !force && len(m.loading)+len(m.ready) >= maxConcurrentVideoLoad {
		m.mu.Unlock()
		return
	}
	m.loading[src] = true
	epoch := m.epoch
	m.mu.Unlock()

	go func() {
		res := readAndValidateLocalVideo(dir, src)
		m.mu.Lock()
		if m.epoch != epoch {
			m.mu.Unlock()
			return
		}
		delete(m.loading, src)
		m.ready[src] = res
		m.mu.Unlock()
		s.requestRedraw()
	}()
}

func readAndValidateLocalVideo(dir, src string) videoLoadResult {
	f, info, err := media.OpenLocal(dir, src, 1<<62)
	if err != nil {
		return videoLoadResult{err: err}
	}
	head, readErr := io.ReadAll(io.LimitReader(f, 64))
	_ = f.Close()
	if readErr != nil {
		return videoLoadResult{err: readErr}
	}
	if !media.IsVideo(head) {
		return videoLoadResult{err: media.ErrInvalid}
	}
	absPath, ok := media.LocalTarget(dir, src)
	if !ok || absPath == "" {
		return videoLoadResult{err: media.ErrInvalid}
	}
	var fileSize int64
	if info != nil {
		fileSize = info.Size()
	}
	return videoLoadResult{filePath: absPath, fileSize: fileSize}
}
