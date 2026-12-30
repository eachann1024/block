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
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	maxConcurrentVideoLoad  = 2
	maxConcurrentPosterLoad = 2
	maxScrollPosterLoad     = 4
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
	deferred bool // A scrolling preview skipped full-size decoding and video extraction.
	img      image.Image
	width    int
	height   int
	err      error
}

// mediaLoaderState holds async video loading and orphan-pruning cache state for a Session.
type mediaLoaderState struct {
	mu                sync.Mutex
	epoch             uint64
	loading           map[string]bool
	ready             map[string]videoLoadResult
	sizes             map[string]int64 // videos read once but turned away for lack of budget
	posterLoading     map[string]bool  // false marks an invalidated job until it releases its slot
	posterReady       map[string]videoPosterLoadResult
	posterFrame       map[string]uint64 // UI thread, includes pending requests
	posterOverBudget  bool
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
			posterFrame:   make(map[string]uint64),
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
	clear(m.posterFrame)
	m.posterOverBudget = false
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
	for key := range m.posterReady {
		if m.posterFrame[key]+2 < s.imageFrameGen {
			delete(m.posterReady, key)
			delete(s.videoPosterLoading, key)
			delete(m.posterFrame, key)
		}
	}
	m.mu.Unlock()
	if m.posterOverBudget {
		s.trimVideoPosters()
	}
}

// Apply the image cache budgets to posters too. Retain the aspect ratio
// independently so revisiting an evicted poster doesn't resize its row.
func (s *Session) trimVideoPosters() {
	m := s.mediaLoader
	m.posterOverBudget = false
	var pixels int64
	for _, img := range s.videoPosterCache {
		w, h := ui.ImageSize(img)
		pixels += int64(w) * int64(h)
	}
	for len(s.videoPosterCache) > maxSessionCachedImages || pixels > maxSessionImagePixels {
		var oldest string
		for key := range s.videoPosterCache {
			last := m.posterFrame[key]
			if last+1 >= s.imageFrameGen {
				continue
			}
			if oldest == "" || last < m.posterFrame[oldest] {
				oldest = key
			}
		}
		if oldest == "" {
			// Recheck next frame once the visible working set has changed.
			m.posterOverBudget = true
			break
		}
		w, h := ui.ImageSize(s.videoPosterCache[oldest])
		pixels -= int64(w) * int64(h)
		delete(s.videoPosterCache, oldest)
		delete(m.posterFrame, oldest)
	}
}

func (s *Session) forgetLoadedVideo(src string) {
	if s.mediaLoader == nil {
		return
	}
	m := s.mediaLoader
	m.mu.Lock()
	delete(m.ready, src)
	delete(m.sizes, src)
	for k := range m.posterLoading {
		if videoPosterKeyMatches(k, src) {
			m.posterLoading[k] = false
		}
	}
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

func (s *Session) takeReadyVideoPoster(key string, allowLoad bool) (videoPosterLoadResult, bool) {
	if s.mediaLoader == nil || key == "" {
		return videoPosterLoadResult{}, false
	}
	m := s.mediaLoader
	m.mu.Lock()
	res, ok := m.posterReady[key]
	if ok && res.deferred {
		// Avoid retrying a missing or oversized image on each scroll frame.
		if allowLoad {
			delete(m.posterReady, key)
			delete(s.videoPosterLoading, key)
			delete(m.posterFrame, key)
		}
		ok = false
	}
	if ok {
		delete(m.posterReady, key)
	}
	m.mu.Unlock()
	return res, ok
}

// Visible blocks always request their assets first. At high speed an entire
// group of short rows can cross the overscan in one frame.
func (s *Session) prefetchScrollMedia(first, last, oldFirst, oldLast int, scrolling bool) {
	if s.doc == nil || s.embedded || s.notePreview || s.previewMedia != nil || s.blockViews.remote != nil || len(s.folded) != 0 {
		return
	}
	direction := 0
	if scrolling && first <= oldLast && last >= oldFirst {
		if last > oldLast {
			direction = 1
		} else if first < oldFirst {
			direction = -1
		}
	}
	posters := 0
	if s.mediaLoader != nil {
		if !scrolling {
			posters = 1
		} else if direction != 0 {
			posters = maxScrollPosterLoad
		}
	}
	images := 0
	if (first != oldFirst || last != oldLast) && s.host != nil && !bui.IsProbeEnabled() {
		// Bound speculative work to a quarter of the cache. On a jump
		// either edge may be next, so split the same budget between them.
		images = maxSessionCachedImages / 4
		if direction == 0 {
			images /= 2
		}
	}
	var paths []string
	visit := func(i, distance int) {
		if i < 0 || i >= len(s.doc.Blocks) {
			return
		}
		b := &s.doc.Blocks[i]
		if b.Kind == model.BlockImage && IsSupportedVideoPath(b.ImageSrc) {
			if distance <= posters && b.ImagePoster != "" {
				s.resolveVideoPoster(b.ImageSrc, b.ImagePoster, false)
			}
			return
		}
		if distance > images {
			return
		}
		var src string
		if b.Kind == model.BlockImage {
			src = b.ImageSrc
		} else {
			// One badge per block. Never scan a long rich-text paragraph.
			for j := range min(4, len(b.Spans)) {
				if src = strings.TrimSpace(b.Spans[j].ImageSrc); src != "" {
					break
				}
			}
		}
		if src != "" && !isDataImageURI(src) && !isRemoteImageSource(src) && !IsSupportedVideoPath(src) {
			paths = append(paths, src)
		}
	}
	for offset := 1; offset <= max(posters, images); offset++ {
		if direction >= 0 {
			visit(last+offset, offset)
		}
		if direction <= 0 {
			visit(first-offset, offset)
		}
	}
	if images > 0 {
		s.prefetchLocalImages(paths)
	}
}

// A single worker per session. New edges replace queued paths, and leaving
// the document detaches the worker. A miss never poisons a visible request.
type imagePrefetch struct {
	paths []string // protected by Session.imageMu
}

func (s *Session) prefetchLocalImages(paths []string) {
	s.imageMu.Lock()
	if p := s.imagePrefetch; p != nil {
		p.paths = paths
		s.imageMu.Unlock()
		return
	}
	if len(paths) == 0 || s.imageInFlight >= maxConcurrentImageLoad {
		s.imageMu.Unlock()
		return
	}
	p := &imagePrefetch{paths: paths}
	s.imagePrefetch = p
	s.imageInFlight++
	s.imageMu.Unlock()
	dir, root := s.mediaDir(), s.projectRootDir()
	go func() {
		s.imageMu.Lock()
		for s.imagePrefetch == p && len(p.paths) > 0 {
			src := p.paths[0]
			p.paths = p.paths[1:]
			if s.imageCache[src] != nil {
				// Reversing direction can bring the oldest entry back
				// into view. Keep the rest of the batch from evicting it.
				s.touchImageOrderLocked(src)
				continue
			}
			if s.imageLoading[src] != nil || s.imageFailed[src] {
				continue
			}
			s.imageMu.Unlock()
			img, err := loadLocalImageInScope(dir, root, src, true, nil, nil)
			s.imageMu.Lock()
			if s.imagePrefetch == p && err == nil && img != nil && s.imageCache[src] == nil && s.imageLoading[src] == nil && !s.imageFailed[src] {
				s.storeCachedImageLocked(src, img)
			}
		}
		if s.imagePrefetch == p {
			s.imagePrefetch = nil
		}
		saturated := s.imageInFlight == maxConcurrentImageLoad
		s.imageInFlight--
		s.imageMu.Unlock()
		if saturated {
			s.requestRedraw()
		}
	}()
}

func (s *Session) enqueueVideoPosterLoad(src, explicitPoster string, allowLoad bool) bool {
	key := videoPosterKey(src, explicitPoster)
	if key == "" {
		return false
	}
	dir := s.mediaDir()
	projectRoot := s.projectRootDir()
	m := s.ensureMediaLoader()
	m.mu.Lock()
	if valid, pending := m.posterLoading[key]; pending {
		m.mu.Unlock()
		return valid
	}
	if _, ready := m.posterReady[key]; ready {
		m.mu.Unlock()
		return true
	}
	limit := maxConcurrentPosterLoad
	if !allowLoad && strings.TrimSpace(explicitPoster) != "" {
		limit = maxScrollPosterLoad
	}
	if len(m.posterLoading) >= limit {
		m.mu.Unlock()
		return false
	}
	m.posterLoading[key] = true
	epoch := m.epoch
	m.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), videoPosterTimeout)
		defer cancel()
		res := loadVideoPosterImage(ctx, dir, projectRoot, src, explicitPoster, allowLoad)
		m.mu.Lock()
		if m.epoch != epoch {
			m.mu.Unlock()
			return
		}
		if m.posterLoading[key] {
			m.posterReady[key] = res
		}
		delete(m.posterLoading, key)
		m.mu.Unlock()
		s.requestRedraw()
	}()
	return true
}

func loadVideoPosterImage(ctx context.Context, dir, projectRoot, src, explicitPoster string, allowLoad bool) videoPosterLoadResult {
	// During a drag only decode a small, explicit, local thumbnail. Larger
	// images and extracting a frame from the video wait for scrolling to stop.
	limit := int64(media.MaxImageBytes)
	if !allowLoad {
		limit = min(limit, 2<<20)
	}
	if ep := strings.TrimSpace(explicitPoster); ep != "" {
		if f, err := openLocalImageFile(dir, projectRoot, ep, limit); err == nil {
			raw, readErr := media.ReadFile(f, limit)
			_ = f.Close()
			if readErr == nil && len(raw) > 0 {
				if !allowLoad {
					cfg, format, err := media.ImageConfig(raw)
					if err != nil || format == "gif" || cfg.Width*cfg.Height > 4_000_000 {
						return videoPosterLoadResult{deferred: true}
					}
				}
				if img, _, _, decErr := media.DecodeRaster(raw); decErr == nil && img != nil {
					b := img.Bounds()
					if b.Dx() > 0 && b.Dy() > 0 {
						return videoPosterLoadResult{img: img, width: b.Dx(), height: b.Dy()}
					}
				}
			}
		}
	}

	if !allowLoad {
		return videoPosterLoadResult{deferred: true}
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
