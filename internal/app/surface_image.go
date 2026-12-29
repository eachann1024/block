package app

import (
	"context"
	"crypto/sha256"
	"math"
	"path/filepath"
	"sync"
	"time"

	"block/internal/model"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// Reuse only identical, already verified snapshots. Keep a small working set
// across tab closes, independent of the lifetime of any tab or GPU texture.
var recentPictures struct {
	sync.Mutex
	items []pictureEntry
}

type pictureEntry struct {
	key    [32]byte
	src    ui.ImageSource
	pixels int
}

func decodePicture(raw []byte) (ui.ImageSource, error) {
	key := sha256.Sum256(raw)
	cache := &recentPictures
	cache.Lock()
	for i, item := range cache.items {
		if item.key == key {
			copy(cache.items[1:i+1], cache.items[:i])
			cache.items[0] = item
			cache.Unlock()
			return item.src, nil
		}
	}
	cache.Unlock()
	src, err := decodePreviewImage(raw)
	if err != nil {
		return nil, err
	}
	w, h := ui.ImageSize(src)
	const budget = 8 << 20 // about 32 MiB of RGBA
	if _, ok := src.(*ui.Bitmap); ok && w*h > 0 && w*h <= budget {
		cached := pictureEntry{key, src, int(w * h)}
		cache.Lock()
		items := []pictureEntry{cached}
		left := budget - cached.pixels
		for _, item := range cache.items {
			if len(items) == 8 {
				break
			}
			if item.key != key && item.pixels <= left {
				items = append(items, item)
				left -= item.pixels
			}
		}
		cache.items = items
		cache.Unlock()
	}
	return src, nil
}

func (w *Workspace) retryPicture(s *TabSurface) {
	path := s.Path
	binding, bound := w.tabBinding(path)
	folder := w.State().Folder
	s.imgMu.Lock()
	s.ImgErr, s.ImgLoading = "", true
	s.imgMu.Unlock()
	go func() {
		res := w.loadNotePayloadBackground(context.Background(), path, binding, bound, folder)
		w.RunOnMain(func() {
			w.mu.RLock()
			current := w.surfaces[path]
			w.mu.RUnlock()
			if current != s {
				return
			}
			if res.err == nil && res.cf.Kind == model.OpenKindPreview {
				w.installPreparedNoteOnMain(res)
			} else {
				s.imgMu.Lock()
				s.ImgLoading = false
				s.ImgErr = theme.Tr("无法读取图片，请重新打开文件", "Cannot read image. Reopen the file.")
				s.imgMu.Unlock()
			}
			w.RequestRedraw()
		})
	}()
}

const pictureHold = 180 * time.Millisecond

// x/y are the displacement from the centre of the viewport. A press
// previews a different transform without ever changing the saved view.
type pictureView struct {
	x, y            float32
	w, h, iw, ih    float32
	pressAt, saveAt time.Time
	down, pointer   ui.Point
	drag, peek      bool
	clicked         bool
	active          bool
	smooth          bool
	resetID         uint64
	progress        float32
	frame           time.Time
}

func (v *pictureView) cancel() {
	v.pressAt = time.Time{}
	v.drag, v.peek, v.smooth = false, false, false
	v.progress = 0
	v.frame = time.Time{}
}

func (v *pictureView) clamp(x, y, z float32) (float32, float32) {
	mx, my := max(0, (v.iw*z-v.w)/2), max(0, (v.ih*z-v.h)/2)
	return min(mx, max(-mx, x)), min(my, max(-my, y))
}

func (s *TabSurface) pictureScale() float32 {
	if s.ZoomFitMode && s.FitScale > 0 {
		return s.FitScale
	}
	return s.Zoom
}

func (s *TabSurface) pictureZoom(z, x, y float32) {
	v := &s.picture
	prev := s.pictureScale()
	floor := float32(.1)
	if s.FitScale > 0 {
		floor = min(floor, s.FitScale)
	}
	z = min(8, max(floor, z))
	if prev > 0 {
		v.x, v.y = v.clamp(x-(x-v.x)*z/prev, y-(y-v.y)*z/prev, z)
	}
	s.Zoom, s.ZoomFitMode = z, false
}

func (s *TabSurface) togglePictureZoom(p ui.Point) {
	if s.pictureScale() > s.FitScale {
		s.ZoomFit()
		return
	}
	target := float32(1)
	if s.FitScale >= 1 {
		target = 2
	}
	s.picture.smooth = true
	s.pictureZoom(target, p.X, p.Y)
	s.persistViewState()
}

func (s *TabSurface) pictureInput(ev ui.InputEvent) bool {
	v := &s.picture
	p := ui.Point{X: ev.X - v.w/2, Y: ev.Y - v.h/2}
	z := s.pictureScale()
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 || theme.IsMacOS() && ev.Mods&ui.Ctrl != 0 {
			return false
		}
		if math.Abs(float64(p.X-v.x)) > float64(v.iw*z/2) || math.Abs(float64(p.Y-v.y)) > float64(v.ih*z/2) {
			return false
		}
		v.cancel()
		v.down, v.pointer, v.pressAt = p, p, ev.Time
	case ui.InputPointerMove:
		if v.pressAt.IsZero() {
			return false
		}
		if !v.peek && !v.drag {
			if ev.Time.Sub(v.pressAt) >= pictureHold {
				v.peek = true
			} else if math.Hypot(float64(p.X-v.down.X), float64(p.Y-v.down.Y)) >= 4 {
				v.drag = true
			} else {
				return true
			}
		}
		if v.drag {
			v.x, v.y = v.clamp(v.x+p.X-v.pointer.X, v.y+p.Y-v.pointer.Y, z)
		}
		v.pointer = p
	case ui.InputPointerUp:
		if ev.Button != 0 || v.pressAt.IsZero() {
			return false
		}
		// Commit on release, once per double-click, without waiting for a second click.
		click := !ev.Canceled && !v.peek && !v.drag && ev.Time.Sub(v.pressAt) < pictureHold &&
			math.Hypot(float64(p.X-v.down.X), float64(p.Y-v.down.Y)) < 4
		v.clicked = click && !(ev.Clicks > 1 && v.clicked)
		if ev.Canceled {
			v.cancel()
			return true
		}
		v.peek, v.drag = false, false
		v.pressAt = time.Time{}
		v.frame = ev.Time
		if v.clicked {
			s.togglePictureZoom(v.down)
		}
	case ui.InputScroll, ui.InputZoom:
		if !v.pressAt.IsZero() {
			return true
		}
		v.cancel()
		if ev.Kind == ui.InputScroll && (ev.Precise || ev.Momentum || ev.DY == 0) && ev.Mods&(ui.Ctrl|ui.Cmd) == 0 {
			v.x, v.y = v.clamp(v.x-ev.DX, v.y-ev.DY, z)
			return true
		}
		if ev.Momentum {
			return true
		}
		factor := ev.Scale
		if ev.Kind == ui.InputScroll {
			v.smooth = !ev.Precise
			limit := math.Log(1.2)
			factor = float32(math.Exp(min(limit, max(-limit, -float64(ev.DY)*.00225))))
		}
		if factor > 0 && factor != 1 {
			s.pictureZoom(z*factor, p.X, p.Y)
			v.saveAt = ev.Time.Add(180 * time.Millisecond)
		}
	default:
		return false
	}
	return true
}

func (v *pictureView) reset() {
	v.cancel()
	v.x, v.y = 0, 0
	v.smooth = true
	v.resetID++
}

func (s *TabSurface) renderPicture(c *ui.Context, stage ui.Element, src ui.ImageSource) {
	v := &s.picture
	v.iw, v.ih = ui.ImageSize(src)
	bounds := stage.LayoutBounds()
	if bounds.W <= 0 || bounds.H <= 0 {
		// The window includes side panels. Wait for the actual canvas bounds.
		c.Invalidate()
		return
	}
	if v.w != bounds.W || v.h != bounds.H {
		v.smooth = false
	}
	v.w, v.h = bounds.W, bounds.H
	fit := min(float32(1), max(1, v.w-2*theme.Space24)/v.iw, max(1, v.h-2*theme.Space24)/v.ih)
	if s.FitScale != fit {
		s.FitScale = fit
		c.Invalidate()
	}
	z := s.pictureScale()
	v.x, v.y = v.clamp(v.x, v.y, z)
	// A mouse-down can arrive before a background window becomes key.
	// Cancel on loss of focus or capture, not during activation.
	lostFocus := v.active && !c.WindowActive()
	v.active = c.WindowActive()
	if !v.pressAt.IsZero() && (lostFocus || c.Shortcut(0, ui.KeyEscape)) {
		v.cancel()
		c.Invalidate()
	}
	now := c.Now()
	if !v.pressAt.IsZero() && !v.drag && !v.peek {
		if left := v.pressAt.Add(pictureHold).Sub(now); left > 0 {
			c.After(left)
		} else {
			v.peek = true
			v.frame = v.pressAt.Add(pictureHold)
		}
	}
	s.flushPictureZoom(c)
	target := float32(0)
	if v.peek {
		target = 1
	}
	if v.progress != target {
		step := max(0, float32(now.Sub(v.frame))) / float32(110*time.Millisecond)
		if c.Preferences().ReduceMotion || c.Instant() || v.frame.IsZero() {
			step = 1
		}
		v.progress += min(step, max(-step, target-v.progress))
		v.frame = now
		c.AnimationFrame()
	}
	x, y := v.x, v.y
	if t := v.progress; t > 0 {
		next := z + (min(z*2, 8)-z)*t*t*(3-2*t)
		x, y = v.clamp(v.pointer.X-(v.pointer.X-x)*next/z, v.pointer.Y-(v.pointer.Y-y)*next/z, next)
		z = next
	}
	cursor := ui.CursorZoomIn
	if v.drag || v.peek {
		cursor = ui.CursorGrabbing
	} else if s.pictureScale() > s.FitScale {
		cursor = ui.CursorZoomOut
	}
	stage.HandleInput(s.pictureInput).OnUnmount(func() {
		v.cancel()
		s.flushPictureZoom(nil)
	})
	stage.Children(func() {
		img := ui.Image(c, src).Absolute().Left((v.w-v.iw*z)/2+x).Top((v.h-v.ih*z)/2+y).
			Size(v.iw*z, v.ih*z).Cursor(cursor).Label(filepath.Base(s.Path))
		if v.smooth && !c.Preferences().ReduceMotion {
			img.Transition(ui.ElementTransition{Position: true, Size: true, Duration: 100 * time.Millisecond})
		}
	})
}

func (s *TabSurface) flushPictureZoom(c *ui.Context) {
	v := &s.picture
	if !v.saveAt.IsZero() {
		if c != nil && v.saveAt.After(c.Now()) {
			c.After(v.saveAt.Sub(c.Now()))
		} else {
			v.saveAt = time.Time{}
			s.persistViewState()
		}
	}
}
