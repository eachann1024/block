package ai

import "github.com/egoist/mygo/ui"

// ComposerFocused excludes the panel header, message stream and popup inputs.
func (c *Controller) ComposerFocused(ctx *ui.Context) bool {
	return c.composerHandle.Focused(ctx)
}

// ExitFullscreenOnEscape carries the insertion point across the layout change.
func (c *Controller) ExitFullscreenOnEscape(ctx *ui.Context) {
	c.ToggleFullscreen()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.composerSelValid {
		return
	}
	if !c.composerHasPendingCaret {
		c.composerHasPendingCaret = true
		c.composerPendingCaret = c.composerSelEnd
	}
	c.composerHandle.Focus(ctx)
}

// HandleComposerPickerEscape routes Escape only for a mounted picker. A
// layout change or a closing modal may leave no focused control. In that
// case take an unclaimed Escape, without preemptively moving keyboard focus.
func (c *Controller) HandleComposerPickerEscape(ctx *ui.Context) {
	c.mu.RLock()
	_, open := c.activePickerTokenLocked()
	active := open && !c.historyOpen && !c.deckOpen && !c.lightboxOpen
	c.mu.RUnlock()
	if !active {
		return
	}
	panel := ctx.Resolve(c.panelHandle)
	input := ctx.Resolve(c.composerHandle)
	if !panel.Valid() || !input.Valid() {
		return
	}
	// Tab after a modal can move from no focus to a toolbar button.
	// In that case the panel never receives a FocusLeft event.
	type pickerFocusGap struct{}
	gap := ui.Local(panel, pickerFocusGap{}, func() bool { return false })
	rootFocused := ctx.Root().FocusWithin()
	movedToControl := *gap && rootFocused && !ctx.FocusTakesText()
	*gap = false
	var escape bool
	switch {
	case panel.FocusWithin():
		escape = panel.Shortcut(0, ui.KeyEscape)
	case panel.PressedOutside() || movedToControl || (rootFocused && panel.FocusLeft()):
		c.DismissComposerPicker()
	case !rootFocused && !ctx.FocusTakesText():
		*gap = true
		escape = panel.OverlayShortcut(0, ui.KeyEscape)
	}
	if escape && !ctx.ShortcutRepeated() {
		*gap = false
		c.DismissComposerPicker()
		input.Focus()
	}
}

// DismissComposerPicker leaves the draft, composition and other popups alone.
func (c *Controller) DismissComposerPicker() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, open := c.activePickerTokenLocked(); open {
		c.pickerDismissed = true
	}
}

// HasTextSelection reports the dynamic chip, excluding manual references and map nodes.
func (c *Controller) HasTextSelection() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.draftSelection != nil && !c.draftSelection.IsMindMap
}
