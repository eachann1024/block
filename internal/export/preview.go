package export

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"

	"block/internal/markdown"
	"block/internal/mindmap"
	"block/internal/model"
	"block/internal/theme"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

func init() {
	markdown.RegisterMindMapRenderer(mindmap.RenderMarkdownRaster)
	markdown.RegisterMindMapPainter(mindmap.PrepareMarkdownMap)
}

// Keep visible strips and their neighbours, plus the first two for PNG.
// A full 4x bitmap can exceed the GPU texture limit and available memory.
type paperPreview struct {
	key             string
	page            *markdown.ExportRaster
	bands           map[int]*ui.Bitmap
	first, last     int
	overview        map[int]*ui.Bitmap
	divisor, cursor int
	settle          time.Time
	timer           *time.Timer
}

func (c *Controller) previewKeyLocked() string {
	p := c.renderPrefsLocked()
	aiOn := formatSupportsAIDeco(c.format) && c.aiDeco && c.aiDecoData != nil
	return fmt.Sprintf("%s|%s|%v|%v|%q|%v|%v|%v|%d|%d|%d", c.style, p.MonoLayout, *p.ShowTitle, *p.Watermark, p.WatermarkText,
		c.useSelection, c.format == model.ExportPNG, aiOn, c.aiDecoRev, c.previewFontEpoch, c.previewDocRev)
}

func (c *Controller) currentPNGPageLocked() *markdown.ExportRaster {
	if c.format == model.ExportPNG && c.preview != nil && c.preview.key == c.previewKeyLocked() {
		return c.preview.page
	}
	return nil
}

func (c *Controller) queuePreviewLocked() {
	c.previewRev++
	c.previewErr = ""
	if c.previewCancel != nil {
		c.previewCancel()
	}
	c.startPreviewLocked()
}

func (c *Controller) startPreviewLocked() {
	if !c.previewRunning && c.open {
		c.previewRunning = true
		go c.renderPreviews()
	}
}

// Bound the entire scrollback to 24 MiB of thumbnail pixels. Even the last
// partial strip needs a row. Skip speculative work on exceptionally tall pages.
func (v *paperPreview) initOverview() {
	p := v.page
	if v.overview != nil || p.Height <= 4*p.BandHeight {
		return
	}
	n := (p.Height-1)/p.BandHeight + 1
	if n > 8192 {
		return
	}
	d := 2
	for int64((p.Width+d-1)/d)*int64((p.BandHeight+d-1)/d)*int64(n)*4 > 24<<20 {
		d++
	}
	v.divisor = d
	v.overview = make(map[int]*ui.Bitmap)
}

// Fill cold jumps first. While moving, spend spare cycles on scrollback
// instead of sharpening strips that are about to leave the viewport.
func (v *paperPreview) nextBand() (int, bool) {
	step := v.page.BandHeight
	if v.overview != nil {
		for y := v.first; y <= v.last; y += step {
			if v.bands[y] == nil && v.overview[y] == nil {
				return y, true
			}
		}
	}
	if !time.Now().Before(v.settle) {
		for y := v.first; y <= v.last; y += step {
			if v.bands[y] == nil {
				return y, false
			}
		}
		for _, y := range []int{v.last + step, v.first - step} {
			if y >= 0 && y < v.page.Height && v.bands[y] == nil {
				return y, false
			}
		}
	}
	if v.overview != nil {
		for v.cursor < v.page.Height && v.overview[v.cursor] != nil {
			v.cursor += step
		}
		if v.cursor < v.page.Height {
			return v.cursor, true
		}
	}
	return -1, false
}

func (c *Controller) renderPreviews() {
	for {
		c.mu.Lock()
		if !c.open {
			c.previewRunning = false
			c.mu.Unlock()
			return
		}
		key, rev := c.previewKeyLocked(), c.previewRev
		v := c.preview
		var req exportRequest
		top := 0
		low := false
		if v == nil || v.key != key {
			// Preserve the visible position when restyling a long note.
			if v != nil {
				top = v.first
			}
			v = nil
			req = c.requestLocked()
		} else {
			if c.format == model.ExportPNG {
				v.initOverview()
			}
			top, low = v.nextBand()
			if top < 0 {
				c.previewRunning = false
				c.mu.Unlock()
				c.notifyRedraw()
				return
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		c.previewCancel = cancel
		c.mu.Unlock()

		var err error
		if v == nil {
			var page *markdown.ExportRaster
			if req.doc == nil {
				err = errors.New(theme.Tr("当前没有可导出的内容", "Nothing to export"))
			} else {
				page, err = markdown.NewExportRaster(ctx, req.doc, req.notePath, req.prefs)
			}
			if err == nil {
				top = min(top, page.Height-1) / page.BandHeight * page.BandHeight
				v = &paperPreview{key: key, page: page, first: top, last: top, bands: make(map[int]*ui.Bitmap)}
				if req.format == model.ExportPNG {
					v.initOverview()
				}
			}
		}
		var bitmap *ui.Bitmap
		if err == nil {
			// Keep the shared layout and the PNG encoder at full density.
			raster := *v.page
			if low {
				raster.Scale = 1
			} else if v.overview != nil {
				raster.Scale = 2
			}
			band, e := raster.Band(ctx, top)
			err = e
			if err == nil {
				if low {
					d := v.divisor
					thumb := image.NewRGBA(image.Rect(0, 0, (band.Rect.Dx()+d-1)/d, (band.Rect.Dy()+d-1)/d))
					draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), band, band.Bounds(), draw.Src, nil)
					band = thumb
				}
				bitmap = ui.NewBitmap(band)
				if bitmap == nil {
					err = errors.New("empty preview bitmap")
				}
			}
		}
		cancel()
		c.mu.Lock()
		c.previewCancel = nil
		if !c.open || rev != c.previewRev {
			c.mu.Unlock()
			continue
		}
		if err != nil {
			c.preview, c.previewErr, c.previewRunning = nil, err.Error(), false
			c.mu.Unlock()
			c.notifyRedraw()
			return
		}
		if low {
			v.overview[top] = bitmap
		} else {
			v.bands[top] = bitmap
		}
		redraw := !low || top >= v.first && top <= v.last
		c.preview = v
		c.mu.Unlock()
		if redraw {
			c.notifyRedraw()
		}
	}
}

func (c *Controller) drawPreview(ctx *ui.Context, v *paperPreview, w, h, scrollY, viewH float32) {
	step := v.page.BandHeight
	scale := w / float32(v.page.Width)
	if scale <= 0 {
		return
	}
	bandTop := func(offset float32) int { return min(max(int(offset/scale), 0), v.page.Height-1) / step * step }
	first, last := bandTop(scrollY), bandTop(scrollY+viewH)
	c.mu.Lock()
	if v.overview != nil && (first != v.first || last != v.last) && (first != 0 || v.first != 0) {
		const delay = 90 * time.Millisecond
		v.settle = time.Now().Add(delay)
		if v.timer != nil {
			v.timer.Reset(delay)
		} else {
			v.timer = time.AfterFunc(delay, func() {
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.preview == v && !time.Now().Before(v.settle) {
					c.startPreviewLocked()
				}
			})
		}
	}
	v.first, v.last = first, last
	// Include the prefetched neighbours in the draw list as scroll animation
	// can advance between building the view and painting it.
	startBand, endBand := first-step, last+step
	visible := make([]*ui.Bitmap, (endBand-startBand)/step+1)
	for y, bm := range v.bands {
		if y >= startBand && y <= endBand {
			visible[(y-startBand)/step] = bm
		} else if c.format != model.ExportPNG || y > step {
			// A reopened PNG starts at the top. Keep its first two strips
			// available for keepRecentPNGLocked even after reading to the end.
			delete(v.bands, y)
		}
	}
	for i, bm := range visible {
		if bm == nil {
			visible[i] = v.overview[startBand+i*step]
		}
	}
	if top, _ := v.nextBand(); c.preview == v && top >= 0 {
		c.startPreviewLocked()
	}
	c.mu.Unlock()
	ui.Box(ctx).Size(w, h).Draw(func(p *ui.Painter, r ui.Rect) {
		for i, bm := range visible {
			if bm == nil {
				continue
			}
			top := startBand + i*step
			bw, bh := bm.Size()
			start := float32(top) * scale
			end := float32(min(top+step, v.page.Height)) * scale
			p.ImageRegion(bm, ui.Rect{W: float32(bw), H: float32(bh)}, ui.Rect{X: r.X, Y: r.Y + start, W: w, H: end - start}, ui.ImageOptions{})
		}
	})
}
