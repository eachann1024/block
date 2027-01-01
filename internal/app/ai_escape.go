package app

import (
	"block/internal/editor"

	"github.com/egoist/mygo/ui"
)

// Route plain Escape before the editor's window shortcut. The selection snapshot
// can outlive editor focus, so clearing only the live range would leave a stale chip.
func (w *Workspace) handleAIEscape(c *ui.Context, s *editor.Session) {
	aiOpen := w.ai.IsOpen()
	composer := aiOpen && w.ai.ComposerFocused(c)
	_, _, _, _, selected := s.SelectionKey()
	if !composer {
		if !s.HasFocus(c) {
			return
		}
		// A picker row can take focus during a click. Dismiss only once the
		// editor has focus, even before a new text range has been selected.
		if aiOpen {
			w.ai.DismissComposerPicker()
		}
		if !selected {
			return
		}
	}
	if (aiOpen && w.ai.BlocksEscape()) || w.modals.IsRecordingShortcut() ||
		w.modals.HasActiveModal() || w.hasActivePluginModal() || w.HasCollabModalOpen() ||
		w.palette.IsOpen() || w.tabMenu.TabMenuOpen || w.sidebarUI.OwnsEscape(c) || !s.CanDismissTextSelection(c) {
		return
	}
	if !c.Shortcut(0, ui.KeyEscape) || c.ShortcutRepeated() {
		return
	}
	if !composer || w.ai.HasTextSelection() {
		s.CollapseSelectionToEnd()
		w.hasAISelKey = false
		w.ai.ClearEditorSelection()
		if !composer {
			s.EnsureEditorFocus()
		}
	} else if w.ToggleAIPanel() {
		s.FocusEndOrLast()
	}
	c.Invalidate()
}
