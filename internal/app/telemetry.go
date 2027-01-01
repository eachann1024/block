package app

import (
	"block/internal/model"
	"block/internal/theme"
)

// Only fixed keys and booleans cross the telemetry boundary. Never serialize
// AppState, plugin preferences, file names or user-defined shortcut values.
func (w *Workspace) telemetryFeatures() map[string]bool {
	sup := w.Plugins()
	if sup != nil && !sup.InstalledReady() {
		return nil // A theme or extension that is still loading isn't an opt-out.
	}
	st := w.State()
	skin := theme.ActiveSkin()
	glass := skin == nil || skin.ShellStyle != "solid"
	flags := map[string]bool{
		"glass_shell":      glass,
		"default_glass":    skin == nil,
		"theme_glass":      skin != nil && glass,
		"solid_shell":      !glass,
		"theme":            skin != nil,
		"decoration":       st.BrandDeco.Mode != model.BrandDecoOff,
		"sidebar":          !st.SidebarCollapsed,
		"ai_panel":         st.AIPanelOpen,
		"note_title":       st.ShowNoteTitleOn(),
		"full_width":       st.FullWidth,
		"soft_wrap":        st.SourceSoftWrap,
		"markdown_blocks":  st.RenderMarkdownCodeBlocks,
		"hide_assets":      st.HideAssetsFolder == nil || *st.HideAssetsFolder,
		"hide_non_md":      st.HideNonMarkdownFiles == nil || *st.HideNonMarkdownFiles,
		"hidden_files":     st.ShowHiddenFiles,
		"custom_shortcuts": len(st.CustomShortcuts) > 0,
		"auto_download":    st.UpdateAutoDownload,
		"launch_login":     st.LaunchAtLogin,
		"tray":             st.CloseToTray,
		"video_muted":      st.VideoMuted,
		"video_fill":       st.VideoFill,
	}
	if theme.WindowGlassSupported() {
		flags["window_glass"] = st.WindowGlassOn()
	}
	if sup != nil {
		flags["collaboration"] = sup.CollaborationEnabled()
		_, flags["backdrop"] = sup.ActiveBackdrop()
	}
	return flags
}
