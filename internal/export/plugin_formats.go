package export

import (
	"block/internal/model"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Plugin formats are explicit save actions. Never invoke one from background
// preview, size estimation or a format preference restored at startup.
type PluginFormat struct {
	ID, Label string
	Save      func(notePath string, snapshot *model.Doc)
}

func (c *Controller) renderPluginFormats(ctx *ui.Context, busy bool) {
	if c.PluginFormats == nil {
		return
	}
	for _, f := range c.PluginFormats() {
		if bui.ActionButton(ctx, "export-plugin-"+f.ID, f.Label, nil, bui.ButtonSecondary, busy).Clicked() {
			c.mu.Lock()
			req, ok := c.requestLocked(), c.open && !c.actionRunning && !c.pngSave.pending
			c.mu.Unlock()
			if ok && req.doc != nil {
				f.Save(req.notePath, req.doc)
			}
		}
	}
}
