package markdown

import (
	"image"
	"os"
	"path/filepath"
	"sync"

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
	entry = &exportImage{info: info, raw: raw, img: img, cfg: cfg, format: format, cost: len(raw) + 8*b.Dx()*b.Dy()}
	const cacheBytes = 128 << 20
	if entry.cost > cacheBytes {
		return entry, true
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
	if *pixels <= 0 {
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
