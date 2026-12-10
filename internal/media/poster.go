package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	xdraw "golang.org/x/image/draw"
)

var ErrNoPoster = errors.New("no video poster available")

type PosterResult struct {
	JPEG   []byte
	Width  int
	Height int
	Source string // "cache", "embedded", "frame"
}

const (
	posterMaxSide         = 1280
	posterJPEGQuality     = 82
	posterCacheMaxFiles   = 256
	posterCacheMaxBytes   = 64 << 20
	posterExtractTimeout  = 12 * time.Second
	posterCleanupInterval = 16
)

type posterCall struct {
	done chan struct{}
	res  PosterResult
	err  error
}

var (
	posterFlightMu sync.Mutex
	posterFlights  = make(map[string]*posterCall)

	posterWriteCount  atomic.Uint64
	posterCleanupBusy atomic.Bool
)

// ExtractVideoPoster resolves a representative upright sRGB JPEG poster frame
// for a local video file. Never downloads network URLs; absPath must be a local file.
func ExtractVideoPoster(ctx context.Context, absPath string) (PosterResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return PosterResult{}, err
	}
	if absPath == "" {
		return PosterResult{}, ErrNoPoster
	}

	cleanPath := filepath.Clean(absPath)
	info, err := os.Stat(cleanPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxImportBytes {
		return PosterResult{}, ErrNoPoster
	}

	if !isLocalVideoHeader(cleanPath) {
		return PosterResult{}, ErrNoPoster
	}

	key := posterCacheKey(cleanPath, info.Size(), info.ModTime().UnixNano())

	posterFlightMu.Lock()
	if call, ok := posterFlights[key]; ok {
		posterFlightMu.Unlock()
		select {
		case <-call.done:
			return call.res, call.err
		case <-ctx.Done():
			return PosterResult{}, ctx.Err()
		}
	}
	call := &posterCall{done: make(chan struct{})}
	posterFlights[key] = call
	posterFlightMu.Unlock()

	workCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), posterExtractTimeout)
	go func() {
		defer cancel()
		res, extractErr := extractVideoPosterUncachedOrCached(workCtx, cleanPath, info.Size(), key)
		call.res = res
		call.err = extractErr
		close(call.done)

		posterFlightMu.Lock()
		delete(posterFlights, key)
		posterFlightMu.Unlock()
	}()

	select {
	case <-call.done:
		return call.res, call.err
	case <-ctx.Done():
		return PosterResult{}, ctx.Err()
	}
}

func isLocalVideoHeader(cleanPath string) bool {
	f, err := os.Open(cleanPath)
	if err != nil {
		return false
	}
	defer f.Close()

	var head [512]byte
	n, err := io.ReadFull(f, head[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false
	}
	return IsVideo(head[:n])
}

func posterCacheKey(cleanPath string, size, modNano int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("v1|%s|%d|%d", cleanPath, size, modNano)))
	return hex.EncodeToString(sum[:])
}

func posterCacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Block", "video-posters", "v1")
}

func extractVideoPosterUncachedOrCached(ctx context.Context, cleanPath string, fileSize int64, key string) (PosterResult, error) {
	cacheDir := posterCacheDir()
	jpgPath := filepath.Join(cacheDir, key+".jpg")
	nonePath := filepath.Join(cacheDir, key+".none")

	if res, ok := readCachedPoster(jpgPath); ok {
		return res, nil
	}
	if _, err := os.Stat(nonePath); err == nil {
		return PosterResult{}, ErrNoPoster
	}

	if err := ctx.Err(); err != nil {
		return PosterResult{}, err
	}

	// 1. Try pure-Go embedded cover extraction (MP4/MOV/M4V, MKV/WebM).
	if img, ok := extractEmbeddedCover(cleanPath, fileSize); ok {
		if res, err := encodePosterJPEG(img); err == nil {
			res.Source = "embedded"
			writePosterCacheFile(cacheDir, jpgPath, res.JPEG)
			return res, nil
		}
	}

	if err := ctx.Err(); err != nil {
		return PosterResult{}, err
	}

	// 2. Platform frame extraction (AVFoundation / Win32 Shell / ffmpeg fallback).
	img, err := extractPlatformVideoPoster(ctx, cleanPath)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return PosterResult{}, err
		}
		writePosterCacheFile(cacheDir, nonePath, nil)
		return PosterResult{}, ErrNoPoster
	}

	res, err := encodePosterJPEG(img)
	if err != nil {
		writePosterCacheFile(cacheDir, nonePath, nil)
		return PosterResult{}, ErrNoPoster
	}
	res.Source = "frame"
	writePosterCacheFile(cacheDir, jpgPath, res.JPEG)
	return res, nil
}

func readCachedPoster(jpgPath string) (PosterResult, bool) {
	raw, err := os.ReadFile(jpgPath)
	if err != nil || len(raw) == 0 || len(raw) > MaxImageBytes {
		return PosterResult{}, false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || format != "jpeg" || !ImageSizeOK(cfg.Width, cfg.Height) {
		return PosterResult{}, false
	}
	return PosterResult{
		JPEG:   raw,
		Width:  cfg.Width,
		Height: cfg.Height,
		Source: "cache",
	}, true
}

func writePosterCacheFile(dir, target string, data []byte) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".poster-*.tmp")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	if len(data) > 0 {
		if _, err := tmp.Write(data); err != nil {
			_ = tmp.Close()
			return
		}
	}
	if err := tmp.Close(); err != nil {
		return
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return
	}
	ok = true

	n := posterWriteCount.Add(1)
	if n == 1 || n%posterCleanupInterval == 0 {
		maybeCleanupPosterCache(dir)
	}
}

func maybeCleanupPosterCache(dir string) {
	if !posterCleanupBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer posterCleanupBusy.Store(false)
		cleanupPosterCache(dir)
	}()
}

func cleanupPosterCache(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	type cachedItem struct {
		path    string
		size    int64
		modTime time.Time
	}
	items := make([]cachedItem, 0, len(entries))
	var totalBytes int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		items = append(items, cachedItem{
			path:    filepath.Join(dir, entry.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		totalBytes += info.Size()
	}

	if len(items) <= posterCacheMaxFiles && totalBytes <= posterCacheMaxBytes {
		return
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].modTime.Before(items[j].modTime)
	})

	remaining := len(items)
	for _, item := range items {
		if remaining <= posterCacheMaxFiles && totalBytes <= posterCacheMaxBytes {
			break
		}
		if os.Remove(item.path) == nil {
			remaining--
			totalBytes -= item.size
		}
	}
}

func encodePosterJPEG(img image.Image) (PosterResult, error) {
	if img == nil {
		return PosterResult{}, ErrNoPoster
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if !ImageSizeOK(w, h) {
		return PosterResult{}, ErrNoPoster
	}

	if w > posterMaxSide || h > posterMaxSide {
		var dstW, dstH int
		if w >= h {
			dstW = posterMaxSide
			dstH = max(1, (h*posterMaxSide+w/2)/w)
		} else {
			dstH = posterMaxSide
			dstW = max(1, (w*posterMaxSide+h/2)/h)
		}
		dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
		xdraw.BiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
		img = dst
		w, h = dstW, dstH
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: posterJPEGQuality}); err != nil {
		return PosterResult{}, err
	}
	return PosterResult{
		JPEG:   buf.Bytes(),
		Width:  w,
		Height: h,
	}, nil
}
