package plugins

import "strings"

// Surface-scoped views let one plugin render several surfaces at once
// (settings page, settings sections, panels, dialogs).

// EnsureSurfaceView returns the non-blocking snapshot for one plugin surface,
// starting the initial render in the background when needed.
func (s *Supervisor) EnsureSurfaceView(pluginID string, surface Surface) PluginViewState {
	return s.ensureSurfaceView(pluginID, surface)
}

// ReloadSurfaceViewAsync re-renders one plugin surface in the background.
func (s *Supervisor) ReloadSurfaceViewAsync(pluginID string, surface Surface) {
	s.reloadSurfaceViewAsync(pluginID, surface)
}

// TriggerSurfaceActionAsync runs plugin.action for a button on one surface.
func (s *Supervisor) TriggerSurfaceActionAsync(pluginID string, surface Surface, actionID string) {
	s.triggerSurfaceActionAsync(pluginID, surface, actionID, nil)
}

// UpdateSurfaceControlValue records a control edit on one surface.
func (s *Supervisor) UpdateSurfaceControlValue(pluginID string, surface Surface, controlID string, val any, immediate bool) {
	s.updateSurfaceControlValue(pluginID, s.NotebookRoot(), surface, controlID, val, immediate)
}

// Unopened views render on first use. Coalesce refreshes for a hidden panel
// before starting a goroutine and check again when the work is scheduled.
func (s *Supervisor) shouldRefreshSurface(pluginID, nbRoot string, surface Surface) bool {
	key := viewKey{pluginID: pluginID, notebookRoot: nbRoot, surface: surface}
	s.mu.Lock()
	defer s.mu.Unlock()
	vs := s.views[key]
	return vs != nil && vs.initialLoadStarted && !s.deferPanelRefreshLocked(key, vs)
}

func (s *Supervisor) deferPanelRefreshLocked(key viewKey, vs *PluginViewState) bool {
	if !strings.HasPrefix(string(key.surface), SurfacePrefixPanel) ||
		s.visiblePanel == (surfaceKey{pluginID: key.pluginID, surface: key.surface}) {
		return false
	}
	if vs != nil {
		vs.panelDirty = true
	}
	return true
}

// SetVisiblePanel restricts plugin-initiated refreshes to the visible dock tab.
func (s *Supervisor) SetVisiblePanel(pluginID, panelID string) {
	s.mu.Lock()
	s.visiblePanel = surfaceKey{pluginID: pluginID, surface: PanelSurface(panelID)}
	s.mu.Unlock()
}
