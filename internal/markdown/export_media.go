package markdown

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"block/internal/media"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
)

const (
	maxExportImageRefs   = 128
	maxExportImageBytes  = 64 << 20
	maxExportImagePixels = 96_000_000
	// 导出画布宽约 2000px，原图再大也看不出差别，超出就先缩小，省内存也省预算。
	maxExportImageSide = 2400
)

type exportImage struct {
	info   os.FileInfo
	raw    []byte
	img    image.Image
	cfg    image.Config
	format string
	cost   int

	bitmapOnce sync.Once
	bitmap     *ui.Bitmap
}

var exportImages struct {
	sync.Mutex
	entries map[string]*exportImage
	cost    int
}

func loadExportImage(notePath, src string, remainingBytes int) (*exportImage, bool) {
	if notePath == "" || remainingBytes <= 0 {
		return nil, false
	}
	dir, err := filepath.Abs(filepath.Dir(notePath))
	if err != nil {
		return nil, false
	}
	rel, err := media.RelativePath(dir, src)
	if err != nil {
		return nil, false
	}
	limit := int64(min(remainingBytes, media.MaxImageBytes))
	f, info, err := media.OpenLocal(dir, src, limit)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	key := filepath.Join(dir, rel)
	exportImages.Lock()
	entry := exportImages.entries[key]
	exportImages.Unlock()
	if entry != nil && entry.info.Size() == info.Size() && entry.info.ModTime().Equal(info.ModTime()) && os.SameFile(entry.info, info) {
		return entry, true
	}

	raw, err := media.ReadFile(f, limit)
	if err != nil {
		return nil, false
	}
	img, cfg, format, err := media.DecodeRaster(raw)
	if err != nil {
		return nil, false
	}
	img = shrinkExportImage(img)
	b := img.Bounds()
	entry = &exportImage{info: info, raw: raw, img: img, cfg: cfg, format: format, cost: len(raw) + 4*b.Dx()*b.Dy()}
	putExportImageCache(key, entry)
	return entry, true
}

func putExportImageCache(key string, entry *exportImage) {
	const cacheBytes = 512 << 20
	if entry == nil || entry.cost > cacheBytes {
		return
	}
	exportImages.Lock()
	if exportImages.entries == nil {
		exportImages.entries = make(map[string]*exportImage)
	}
	if old := exportImages.entries[key]; old != nil {
		exportImages.cost -= old.cost
	}
	if len(exportImages.entries) >= 64 || exportImages.cost+entry.cost > cacheBytes {
		clear(exportImages.entries)
		exportImages.cost = 0
	}
	exportImages.entries[key] = entry
	exportImages.cost += entry.cost
	exportImages.Unlock()
}

func loadExportVideoPoster(notePath, videoSrc, explicitPoster string, remainingBytes int) (*exportImage, bool) {
	if notePath == "" || remainingBytes <= 0 {
		return nil, false
	}
	if strings.TrimSpace(explicitPoster) != "" {
		if entry, ok := loadExportImage(notePath, explicitPoster, remainingBytes); ok {
			return entry, true
		}
	}
	dir, err := filepath.Abs(filepath.Dir(notePath))
	if err != nil {
		return nil, false
	}
	rel, err := media.RelativePath(dir, videoSrc)
	if err != nil {
		return nil, false
	}
	f, info, err := media.OpenLocal(dir, videoSrc, media.MaxVideoBytes)
	if err != nil {
		return nil, false
	}
	f.Close()

	absPath := filepath.Join(dir, rel)
	key := "video-poster:" + absPath
	exportImages.Lock()
	entry := exportImages.entries[key]
	exportImages.Unlock()
	if entry != nil && entry.info.Size() == info.Size() && entry.info.ModTime().Equal(info.ModTime()) && os.SameFile(entry.info, info) {
		if len(entry.raw) > remainingBytes {
			return nil, false
		}
		return entry, true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := media.ExtractVideoPoster(ctx, absPath)
	if err != nil || len(res.JPEG) == 0 || len(res.JPEG) > remainingBytes {
		return nil, false
	}
	img, cfg, format, err := media.DecodeRaster(res.JPEG)
	if err != nil {
		return nil, false
	}
	img = shrinkExportImage(img)
	b := img.Bounds()
	entry = &exportImage{info: info, raw: res.JPEG, img: img, cfg: cfg, format: format, cost: len(res.JPEG) + 4*b.Dx()*b.Dy()}
	putExportImageCache(key, entry)
	return entry, true
}

func (e *exportImage) loadBitmap() *ui.Bitmap {
	e.bitmapOnce.Do(func() {
		if e.img != nil {
			e.bitmap = ui.NewBitmap(e.img)
		}
	})
	return e.bitmap
}

func shrinkExportImage(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	side := max(w, h)
	if side <= maxExportImageSide {
		return img
	}
	nw := max(1, w*maxExportImageSide/side)
	nh := max(1, h*maxExportImageSide/side)
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

func takeExportBitmap(notePath, src string, pixels *int) *ui.Bitmap {
	if pixels == nil || *pixels <= 0 {
		return nil
	}
	entry, ok := loadExportImage(notePath, src, media.MaxImageBytes)
	if !ok {
		return nil
	}
	count := entry.img.Bounds().Dx() * entry.img.Bounds().Dy()
	if count > *pixels {
		return nil
	}
	*pixels -= count
	return entry.loadBitmap()
}

func takeExportVideoPosterBitmap(notePath, videoSrc, explicitPoster string, pixels *int) *ui.Bitmap {
	if pixels == nil || *pixels <= 0 {
		return nil
	}
	entry, ok := loadExportVideoPoster(notePath, videoSrc, explicitPoster, media.MaxImageBytes)
	if !ok {
		return nil
	}
	count := entry.img.Bounds().Dx() * entry.img.Bounds().Dy()
	if count > *pixels {
		return nil
	}
	*pixels -= count
	return entry.loadBitmap()
}
