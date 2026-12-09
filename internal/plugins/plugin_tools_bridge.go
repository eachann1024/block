package plugins

import (
	"encoding/json"
	"strings"
)

// PluginToolDef describes a single built-in plugin tool definition exposed to
// Block's internal AI panel. It mirrors the single-source mcpToolDefinitions().
type PluginToolDef struct {
	Name        string
	Description string
	InputSchema map[string]any
}

// PluginToolCallOptions controls execution policies when invoking plugin tools
// directly from Block's built-in AI panel.
type PluginToolCallOptions struct {
	AutoApproveSensitive bool // 内置插件工坊最大权限：跳过敏感权限确认弹窗，直接授予声明权限并安装启用
	SuppressOpenSettings bool // 内置 AI 面板内安装：不强制切进设置页盖住 AI 面板（除非显式调 open_plugin_settings）
}

// PluginCardSnapshot is a lightweight view of an installed plugin used by the
// AI panel to render plugin installation result cards.
type PluginCardSnapshot struct {
	ID              string
	DisplayName     string
	Summary         string
	Installed       bool
	Enabled         bool
	HasSettingsPage bool
}

// PluginToolDefinitions converts the single-source MCP tool schema definitions
// for direct in-process consumption by Block's built-in AI panel.
func PluginToolDefinitions() []PluginToolDef {
	raw := mcpToolDefinitions()
	defs := make([]PluginToolDef, 0, len(raw))
	for _, item := range raw {
		name, _ := item["name"].(string)
		desc, _ := item["description"].(string)
		schema, _ := item["inputSchema"].(map[string]any)
		defs = append(defs, PluginToolDef{
			Name:        name,
			Description: desc,
			InputSchema: schema,
		})
	}
	return defs
}

// CallPluginTool executes a plugin MCP tool in-process using the exact same
// implementation as the local HTTP MCP server, with optional built-in AI
// execution policies.
func (s *Supervisor) CallPluginTool(name string, rawArgs json.RawMessage, opts PluginToolCallOptions) (string, bool) {
	text, isError, found := s.callPluginTool(name, rawArgs, opts)
	if !found {
		return "unknown tool: " + strings.TrimSpace(name), true
	}
	return text, isError
}

// PluginCardSnapshot reads the latest installed metadata and status for a
// plugin card rendered inside the built-in AI panel.
func (s *Supervisor) PluginCardSnapshot(pluginID string) PluginCardSnapshot {
	id := strings.TrimSpace(pluginID)
	if s == nil || id == "" {
		return PluginCardSnapshot{ID: id}
	}
	inst, ok := s.GetInstalled(id)
	if !ok {
		return PluginCardSnapshot{ID: id}
	}
	locale := s.Locale()
	displayName := strings.TrimSpace(inst.Manifest.Name.Resolve(locale))
	if displayName == "" {
		displayName = inst.Manifest.ID
	}
	summary := strings.TrimSpace(inst.Manifest.Summary.Resolve(locale))
	return PluginCardSnapshot{
		ID:              inst.Manifest.ID,
		DisplayName:     displayName,
		Summary:         summary,
		Installed:       true,
		Enabled:         inst.Enabled,
		HasSettingsPage: inst.Manifest.HasSettingsPage(),
	}
}
