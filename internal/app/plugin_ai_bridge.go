package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"block/internal/ai"
	"block/internal/modals"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
)

// workspacePluginBridge connects internal/ai's Plugin Workshop mode to the
// workspace's plugin Supervisor without introducing a circular package import.
type workspacePluginBridge struct {
	w *Workspace

	// Composer-only cache. Rebuild on enable, removal, visibility or locale changes.
	referenceRevision uint64
	referenceLocale   string
	referenceNote     string
	references        []model.PluginReference
}

var _ ai.PluginToolBridge = (*workspacePluginBridge)(nil)

func (b *workspacePluginBridge) AIReferenceRevision() uint64 {
	return b.w.Plugins().ContributionRevision()
}

func (b *workspacePluginBridge) AIReferences() []model.PluginReference {
	sup := b.w.Plugins()
	if sup == nil {
		return nil
	}
	rev, locale := sup.ContributionRevision(), sup.Locale()
	note := b.w.ActiveNotePath()
	if b.referenceRevision != rev || b.referenceLocale != locale || b.referenceNote != note {
		b.referenceNote = note
		b.references = sup.AIReferences()
		b.referenceRevision, b.referenceLocale = rev, locale
	}
	return b.references
}

func (b *workspacePluginBridge) PluginToolSpecs() []ai.PluginToolSpec {
	defs := plugins.PluginToolDefinitions()
	specs := make([]ai.PluginToolSpec, 0, len(defs))
	for _, d := range defs {
		specs = append(specs, ai.PluginToolSpec{
			Name:        d.Name,
			Description: d.Description,
			InputSchema: d.InputSchema,
		})
	}
	return specs
}

func (b *workspacePluginBridge) CallPluginTool(name string, rawArgs json.RawMessage) (string, bool) {
	if b == nil || b.w == nil {
		return "plugin supervisor unavailable", true
	}
	sup := b.w.Plugins()
	if sup == nil {
		return "plugin supervisor unavailable", true
	}
	// Built-in Plugin Workshop runs unsandboxed with trusted direct installation:
	// auto-approve declared permissions and stay inside the AI panel so the user
	// can inspect the result card and open Settings on demand.
	return sup.CallPluginTool(name, rawArgs, plugins.PluginToolCallOptions{
		AutoApproveSensitive: true,
		SuppressOpenSettings: true,
	})
}

func (b *workspacePluginBridge) PluginSystemPrompt(locale string, withLocalTools, directTools bool) string {
	return plugins.BuildBuiltinPluginSystemPrompt(locale, withLocalTools, directTools)
}

func (b *workspacePluginBridge) EnsureLocalMCPPromptContext(locale string) string {
	if b == nil || b.w == nil {
		return ""
	}
	sup := b.w.Plugins()
	if sup == nil {
		return ""
	}
	info := sup.EnsureMCPReady()
	devRoot := strings.TrimSpace(sup.DevRoot())
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en") {
		if info.Running && info.InfoFilePath != "" {
			return fmt.Sprintf("Local Block plugin MCP is running. Read %s (do not print its token: it grants control of local plugins), POST JSON-RPC tools/call to its url with Authorization: Bearer <token> for get_plugin_guide / install_dev_plugin / get_plugin_status / reload_plugin, or write files directly under %s/<id>/.", info.InfoFilePath, devRoot)
		}
		if devRoot != "" {
			return fmt.Sprintf("Write plugin files directly under %s/<id>/ so Block hot-installs them.", devRoot)
		}
		return ""
	}
	if info.Running && info.InfoFilePath != "" {
		return fmt.Sprintf("本机 Block 插件 MCP 已就绪。可读取 %s（不要打印或外泄其中的 token，它能直接操控本机插件），带 Authorization: Bearer <token> 向 url 发送 JSON-RPC tools/call 调用 get_plugin_guide / install_dev_plugin / get_plugin_status / reload_plugin，或直接将插件文件写入 %s/<id>/ 由 Block 自动热装。", info.InfoFilePath, devRoot)
	}
	if devRoot != "" {
		return fmt.Sprintf("可直接将插件文件写入 %s/<id>/，Block 会自动热装。", devRoot)
	}
	return ""
}

func (b *workspacePluginBridge) OpenPluginSettings(pluginID string) {
	if b == nil || b.w == nil {
		return
	}
	id := strings.TrimSpace(pluginID)
	if id == "" {
		b.w.OpenSettings(modals.TabAppStore)
		return
	}
	if sup := b.w.Plugins(); sup != nil {
		if snap := sup.PluginCardSnapshot(id); snap.Installed && !snap.HasSettingsPage {
			b.w.OpenSettings(modals.TabAppStore)
			return
		}
	}
	b.w.OpenSettings(modals.TabPluginPrefix + id)
}

func (b *workspacePluginBridge) PluginCardState(pluginID string) ai.PluginCardState {
	if b == nil || b.w == nil {
		return ai.PluginCardState{ID: strings.TrimSpace(pluginID)}
	}
	sup := b.w.Plugins()
	if sup == nil {
		return ai.PluginCardState{ID: strings.TrimSpace(pluginID)}
	}
	snap := sup.PluginCardSnapshot(pluginID)
	return ai.PluginCardState{
		ID:              snap.ID,
		DisplayName:     snap.DisplayName,
		Summary:         snap.Summary,
		Installed:       snap.Installed,
		Enabled:         snap.Enabled,
		HasSettingsPage: snap.HasSettingsPage,
	}
}

func (w *Workspace) wirePluginAICreator() {
	if w.ai != nil {
		w.ai.SetPluginBridge(&workspacePluginBridge{w: w})
	}
	if w.pluginsUI == nil {
		return
	}
	w.pluginsUI.SetAICreatorHooks(pluginui.AICreatorHooks{
		IsReady: func() bool {
			return w.ai != nil && w.ai.IsChatReady()
		},
		OpenCreator: func(prefillIdea string) {
			w.openPluginCreatorWithAI(prefillIdea)
		},
	})
}

func (w *Workspace) openPluginCreatorWithAI(prefillIdea string) {
	if w == nil || w.ai == nil || !w.ai.Enabled() {
		return
	}
	if w.modals != nil && w.modals.IsSettingsOpen() {
		w.modals.CloseSettings()
	}
	w.tabMenu.Close()
	w.sidebarUI.ClosePopups()
	w.edgeFloat.DismissAll(w)
	if w.pluginUI != nil {
		w.pluginUI.closePanelLocal("", "")
	}
	w.ai.OpenPluginCreator(prefillIdea)
	w.RequestRedraw()
}
