package ai

import (
	"path/filepath"

	"block/internal/model"
)

// The notebook remains the conversation's local owner even when the composer
// stops following the workspace. Only the per-turn hints are optional.
type composerContext struct {
	off      bool
	external ExternalFile
	path     string
	folder   bool
}

func (c *Controller) contextOffLocked() bool {
	if conv := c.findConvLocked(c.currentID); conv != nil {
		return conv.ContextOff
	}
	return c.draftContextOff
}

func (c *Controller) setContextOff(off bool) {
	c.mu.Lock()
	if conv := c.findConvLocked(c.currentID); conv != nil {
		conv.ContextOff = off
		c.persistChatsLocked()
	} else {
		c.draftContextOff = off
	}
	c.external = externalChoice{}
	if off {
		c.draftSelection = nil
	}
	c.persistActiveDraftLocked()
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) composerContextLocked() composerContext {
	if c.isCurrentPluginModeLocked() {
		c.external = externalChoice{}
		return composerContext{}
	}
	if c.contextOffLocked() {
		return composerContext{off: true}
	}
	f := c.externalFileLocked()
	if f.Path != "" {
		return composerContext{external: f, path: f.Path}
	}
	if c.host == nil {
		return composerContext{}
	}
	if !c.fullscreen && c.draftSelection != nil {
		return composerContext{path: c.draftSelection.NotePath}
	}
	if host, ok := c.host.(interface{ ActiveNotebookItem() (string, bool) }); ok {
		path, folder := host.ActiveNotebookItem()
		return composerContext{path: path, folder: folder}
	}
	return composerContext{path: c.host.ActiveNotePath()}
}

func (scope *notebookScope) applyComposerContext(current composerContext, snapshot *externalSnapshot) {
	if current.off {
		scope.contextOff = true
		scope.page, scope.originPage, scope.pageSwitched = "", "", false
		return
	}
	if current.external.Path != "" {
		scope.externalOmitted = snapshot == nil
		scope.page = ""
		scope.external = snapshot
		return
	}
	if current.path == "" || scope.root == "" {
		return
	}
	if current.folder {
		scope.page = ""
	}
	if scope.page != "" {
		return
	}
	rel, err := filepath.Rel(scope.root, current.path)
	if err == nil && filepath.IsLocal(rel) {
		scope.itemPath, scope.folder = filepath.ToSlash(rel), current.folder
	}
}

func (scope notebookScope) historicalText(m model.ChatMessage) string {
	if scope.contextOff {
		return userMessageModelText(m, false)
	}
	return formatHistoricalUserMessage(m)
}

func (c *Controller) openComposerItem(item composerContext) {
	c.runAIMain(func() {
		c.SetFullscreen(false)
		if item.folder {
			if h, ok := c.host.(interface{ RevealDirectory(string) }); ok {
				h.RevealDirectory(item.path)
			}
			return
		}
		if c.host != nil {
			if err := c.host.OpenNote(item.path, 0); err != nil {
				if h, ok := c.host.(interface{ NotifyPathError(string) }); ok {
					h.NotifyPathError(err.Error())
				}
			}
		}
	})
}
