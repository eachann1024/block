package editor

import (
	"context"
	"image"
	"io"
	"strings"
	"sync"
	"time"

	"block/internal/media"
	"block/internal/model"
)

const (
	maxConcurrentVideoLoad  = 2
	maxConcurrentPosterLoad = 2
	videoOffscreenEvictGens = 180
	videoStreamMemoryWeight = 4 * 1024 * 1024
	videoPosterTimeout      = 15 * time.Second
)

type videoLoadResult struct {
	filePath string
	fileSize int64
	raw      []byte
	err      error
}

type videoPosterLoadResult struct {
	img    image.Image
	width  int
	height int
	err    error
}

// mediaLoaderState holds async video loading and orphan-pruning cache state for a Session.
type mediaLoaderState struct {
	mu                sync.Mutex
	epoch             uint64
	loading           map[string]bool
	ready             map[string]videoLoadResult
	sizes             map[string]int64 // videos read once but turned away for lack of budget
	posterLoading     map[string]bool
	posterReady       map[string]videoPosterLoadResult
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
			loading:       make(map[string]bool),
			ready:         make(map[string]videoLoadResult),
			sizes:         make(map[string]int64),
			posterLoading: make(map[string]bool),
			posterReady:   make(map[string]videoPosterLoadResult),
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
	clear(m.posterLoading)
	clear(m.posterReady)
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
	for k := range m.posterReady {
		if videoPosterKeyMatches(k, src) {
			delete(m.posterReady, k)
		}
	}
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
	head, readErr := io.ReadAll(io.LimitReader(f, 512))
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

func videoPosterKey(src, explicitPoster string) string {
	src = strings.TrimSpace(src)
	explicitPoster = strings.TrimSpace(explicitPoster)
	if explicitPoster == "" {
		return src
	}
	return src + "\x00" + explicitPoster
}

func videoPosterKeyMatches(key, src string) bool {
	if src == "" {
		return false
	}
	return key == src || strings.HasPrefix(key, src+"\x00") || strings.HasSuffix(key, "\x00"+src)
}

func (s *Session) takeReadyVideoPoster(key string) (videoPosterLoadResult, bool) {
	if s.mediaLoader == nil || key == "" {
		return videoPosterLoadResult{}, false
	}
	m := s.mediaLoader
	m.mu.Lock()
	res, ok := m.posterReady[key]
	if ok {
		delete(m.posterReady, key)
	}
	m.mu.Unlock()
	return res, ok
}

func (s *Session) isVideoPosterQueued(key string) bool {
	if s.mediaLoader == nil || key == "" {
		return false
	}
	m := s.mediaLoader
	m.mu.Lock()
	_, ready := m.posterReady[key]
	loading := m.posterLoading[key]
	m.mu.Unlock()
	return loading || ready
}

func (s *Session) enqueueVideoPosterLoad(src, explicitPoster string) bool {
	key := videoPosterKey(src, explicitPoster)
	if key == "" {
		return false
	}
	dir := s.mediaDir()
	projectRoot := s.projectRootDir()
	m := s.ensureMediaLoader()
	m.mu.Lock()
	if m.posterLoading[key] {
		m.mu.Unlock()
		return true
	}
	if _, ready := m.posterReady[key]; ready {
		m.mu.Unlock()
		return true
	}
	if len(m.posterLoading) >= maxConcurrentPosterLoad {
		m.mu.Unlock()
		return false
	}
	m.posterLoading[key] = true
	epoch := m.epoch
	m.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), videoPosterTimeout)
		defer cancel()
		res := loadVideoPosterImage(ctx, dir, projectRoot, src, explicitPoster)
		m.mu.Lock()
		if m.epoch != epoch {
			m.mu.Unlock()
			return
		}
		delete(m.posterLoading, key)
		m.posterReady[key] = res
		m.mu.Unlock()
		s.requestRedraw()
	}()
	return true
}

func loadVideoPosterImage(ctx context.Context, dir, projectRoot, src, explicitPoster string) videoPosterLoadResult {
	if ep := strings.TrimSpace(explicitPoster); ep != "" {
		if f, err := openLocalImageFile(dir, projectRoot, ep, media.MaxImageBytes); err == nil {
			raw, readErr := media.ReadFile(f, media.MaxImageBytes)
			_ = f.Close()
			if readErr == nil && len(raw) > 0 {
				if img, _, _, decErr := media.DecodeRaster(raw); decErr == nil && img != nil {
					b := img.Bounds()
					if b.Dx() > 0 && b.Dy() > 0 {
						return videoPosterLoadResult{img: img, width: b.Dx(), height: b.Dy()}
					}
				}
			}
		}
	}

	// Never download remote HTTP videos to extract a poster frame.
	if media.WebLink(src) != "" {
		return videoPosterLoadResult{err: media.ErrNoPoster}
	}
	vRes := readAndValidateLocalVideo(dir, src)
	if vRes.err != nil || vRes.filePath == "" {
		err := vRes.err
		if err == nil {
			err = media.ErrNoPoster
		}
		return videoPosterLoadResult{err: err}
	}
	pr, err := media.ExtractVideoPoster(ctx, vRes.filePath)
	if err != nil {
		return videoPosterLoadResult{err: err}
	}
	if len(pr.JPEG) == 0 {
		return videoPosterLoadResult{err: media.ErrNoPoster}
	}
	img, _, _, err := media.DecodeRaster(pr.JPEG)
	if err != nil || img == nil {
		if err == nil {
			err = media.ErrNoPoster
		}
		return videoPosterLoadResult{err: err}
	}
	w, h := pr.Width, pr.Height
	if w <= 0 || h <= 0 {
		b := img.Bounds()
		w, h = b.Dx(), b.Dy()
	}
	return videoPosterLoadResult{img: img, width: w, height: h}
}
