package ai

import "path/filepath"

type composerContext struct {
	external ExternalFile
	path     string
	folder   bool
}

func (c *Controller) composerContextLocked() composerContext {
	if c.isCurrentPluginModeLocked() {
		c.external = externalChoice{}
		return composerContext{}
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
