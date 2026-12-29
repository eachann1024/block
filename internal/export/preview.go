package export

import (
	"context"
	"errors"
	"fmt"

	"block/internal/markdown"
	"block/internal/mindmap"
	"block/internal/model"
	"block/internal/theme"

	"github.com/egoist/mygo/ui"
)

func init() {
	markdown.RegisterMindMapRenderer(mindmap.RenderMarkdownRaster)
	markdown.RegisterMindMapPainter(mindmap.PrepareMarkdownMap)
}

type paperPreview struct {
	key  string
	page *markdown.ExportRaster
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

func (c *Controller) renderPreviews() {
	for {
		c.mu.Lock()
		if !c.open {
			c.previewRunning = false
			c.mu.Unlock()
			return
		}
		key, rev := c.previewKeyLocked(), c.previewRev
		if c.preview != nil && c.preview.key == key {
			c.previewRunning = false
			c.mu.Unlock()
			c.notifyRedraw()
			return
		}
		req := c.requestLocked()
		ctx, cancel := context.WithCancel(context.Background())
		c.previewCancel = cancel
		c.mu.Unlock()

		var page *markdown.ExportRaster
		var err error
		if req.doc == nil {
			err = errors.New(theme.Tr("当前没有可导出的内容", "Nothing to export"))
		} else {
			page, err = markdown.NewExportRaster(ctx, req.doc, req.notePath, req.prefs)
		}
		cancel()
		c.mu.Lock()
		c.previewCancel = nil
		if !c.open || rev != c.previewRev {
			c.mu.Unlock()
			continue
		}
		c.previewRunning = false
		if err != nil {
			c.preview = nil
			c.previewErr = err.Error()
		} else {
			c.preview = &paperPreview{key: key, page: page}
		}
		c.mu.Unlock()
		c.notifyRedraw()
		return
	}
}

func (c *Controller) drawPreview(ctx *ui.Context, v *paperPreview, w, h, viewH float32) {
	ui.Box(ctx).Size(w, h).Draw(func(p *ui.Painter, r ui.Rect) {
		v.page.PaintPreview(p, r, viewH)
	})
}
