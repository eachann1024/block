package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"block/internal/editor"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// Only the preload closure knows the page's gesture key. The public instance
// ID and arbitrary POSTs from the offline document must not move the view.
type inlineIntent struct {
	Key    string `json:"key"`
	Target string `json:"target"`
}

type inlineProblem struct {
	Category   string `json:"category"`
	Suggestion string `json:"suggestion"`
}

func (p *inlinePage) requestLayout(body []byte) bool {
	var intent inlineIntent
	if len(body) > 128 || json.Unmarshal(body, &intent) != nil || p.gestureKey == "" || intent.Key != p.gestureKey ||
		(intent.Target != "exit" && !slices.Contains(p.view.Placements, intent.Target)) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx.Err() != nil || p.pending != "" || p.layout.Placement == intent.Target {
		return false
	}
	p.pending, p.requestedAt = intent.Target, time.Now()
	return true
}

func (p *inlinePage) reportProblem(body []byte) error {
	var problem inlineProblem
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if len(body) > 96 || dec.Decode(&problem) != nil ||
		(problem.Category != "load" && problem.Category != "input" && problem.Category != "render") ||
		(problem.Suggestion != "" && problem.Suggestion != "retry" && problem.Suggestion != "source") ||
		(problem.Suggestion == "source" && p.language == "") {
		return errors.New("invalid preview problem")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx.Err() != nil || p.failed.Load() {
		return errInlineExpired
	}
	p.problem = problem
	p.failed.Store(true)
	p.cancel()
	return nil
}

// The editor drains requests only while rendering this exact page. IPC never
// holds a session pointer or mutates layout from a worker goroutine.
func (p *inlinePage) UpdateInline(c *ui.Context, layout editor.InlineLayout) (request, failure, suggestion string) {
	if p.failed.Load() || p.closed.Load() || p.web.IsDestroyed() || !p.sup.InlineActive(p.view) {
		p.failed.Store(true)
		p.Close()
		p.mu.Lock()
		problem := p.problem
		p.mu.Unlock()
		if problem.Category == "" {
			problem.Category = "unavailable"
		}
		return "", problem.Category, problem.Suggestion
	}

	palette := pluginViewerThemeFromPalette(theme.Ocean())
	palette.HighContrast = c.Preferences().HighContrast
	palette.ReduceTransparency = c.Preferences().ReduceTransparency
	request, themeChanged, layoutChanged := p.syncInlineState(c, palette, layout)
	if themeChanged {
		_ = p.web.SetBackgroundColor(palette.Bg)
		emitStageEvent(p.page, "theme.changed", palette)
	}
	if layoutChanged {
		emitStageEvent(p.page, "layout.changed", layout)
	}
	if request != "" && !p.canMove() {
		request = ""
	}
	return request, "", ""
}

func (p *inlinePage) syncInlineState(c *ui.Context, palette pluginViewerThemePayload, layout editor.InlineLayout) (request string, themeChanged, layoutChanged bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending != "" && p.ctx.Err() == nil && layout.Placement == p.layout.Placement && time.Since(p.requestedAt) < time.Second {
		request = p.pending
	}
	p.pending = ""
	themeChanged = p.palette != palette
	p.palette = palette
	p.layout = layout
	// Compare against the last delivery so the final drag position is sent
	// even if there is no further input after this frame.
	layoutChanged = layout != p.sentLayout
	if layoutChanged {
		if wait := p.nextLayout.Sub(c.Now()); wait > 0 && p.sentLayout.Placement == layout.Placement {
			c.After(wait)
			layoutChanged = false
		} else {
			p.sentLayout = layout
			p.nextLayout = c.Now().Add(50 * time.Millisecond)
		}
	}
	return
}
