package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// MCPClientStatus describes a local MCP-capable desktop AI client configuration.
type MCPClientStatus struct {
	ID         string // "workbuddy", "cursor", "claude-desktop", "windsurf" 等
	Name       string // 显示名
	ConfigPath string
	Detected   bool
	Connected  bool
}

// MCPConnectResult summarizes the outcome of AutoConnectMCPClients.
type MCPConnectResult struct {
	ConnectedClients []string
	MCPConfigJSON    string
	Err              error
}

type mcpClientSpec struct {
	ID         string
	Name       string
	ConfigPath string
}

func knownMCPClientSpecs() []mcpClientSpec {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil
	}
	var specs []mcpClientSpec
	specs = append(specs,
		mcpClientSpec{
			ID:         "workbuddy",
			Name:       "WorkBuddy",
			ConfigPath: filepath.Join(home, ".workbuddy", "mcp.json"),
		},
		mcpClientSpec{
			ID:         "cursor",
			Name:       "Cursor",
			ConfigPath: filepath.Join(home, ".cursor", "mcp.json"),
		},
	)

	var claudePath string
	switch runtime.GOOS {
	case "darwin":
		claudePath = filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	case "windows":
		appData := strings.TrimSpace(os.Getenv("APPDATA"))
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		claudePath = filepath.Join(appData, "Claude", "claude_desktop_config.json")
	default:
		xdgCfg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
		if xdgCfg == "" {
			xdgCfg = filepath.Join(home, ".config")
		}
		claudePath = filepath.Join(xdgCfg, "Claude", "claude_desktop_config.json")
	}
	specs = append(specs,
		mcpClientSpec{
			ID:         "claude-desktop",
			Name:       "Claude Desktop",
			ConfigPath: claudePath,
		},
		mcpClientSpec{
			ID:         "windsurf",
			Name:       "Windsurf",
			ConfigPath: filepath.Join(home, ".codeium", "windsurf", "mcp_config.json"),
		},
	)
	return specs
}

// DetectMCPClients inspects well-known local MCP client directories without
// creating missing directories. A client is Detected only if its parent config
// directory already exists on disk.
func (s *Supervisor) DetectMCPClients() []MCPClientStatus {
	info := s.MCPServerInfo()
	specs := knownMCPClientSpecs()
	out := make([]MCPClientStatus, 0, len(specs))
	for _, sp := range specs {
		parent := filepath.Dir(sp.ConfigPath)
		st, err := os.Stat(parent)
		detected := err == nil && st.IsDir()
		connected := false
		if detected {
			connected = isMCPClientConnected(sp.ConfigPath, info)
		}
		out = append(out, MCPClientStatus{
			ID:         sp.ID,
			Name:       sp.Name,
			ConfigPath: sp.ConfigPath,
			Detected:   detected,
			Connected:  connected,
		})
	}
	return out
}

func isMCPClientConnected(cfgPath string, info MCPServerInfo) bool {
	raw, err := os.ReadFile(cfgPath)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return false
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false
	}
	servers, ok := doc["mcpServers"].(map[string]any)
	if !ok {
		return false
	}
	entry, ok := servers["block"].(map[string]any)
	if !ok {
		return false
	}
	urlVal, _ := entry["url"].(string)
	if strings.TrimSpace(urlVal) == "" {
		return false
	}
	if info.URL != "" && strings.TrimSpace(urlVal) != info.URL {
		return false
	}
	if info.Token != "" {
		headers, _ := entry["headers"].(map[string]any)
		auth, _ := headers["Authorization"].(string)
		if strings.TrimSpace(auth) != "Bearer "+info.Token {
			return false
		}
	}
	return true
}

// AutoConnectMCPClients writes <BlockConfigDir>/mcp-server.json and safely
// deep-merges `mcpServers.block` into every detected local MCP client config
// file without disturbing any existing user MCP server entries.
func (s *Supervisor) AutoConnectMCPClients() MCPConnectResult {
	if s == nil {
		return MCPConnectResult{Err: errors.New("plugin supervisor is nil")}
	}
	info := s.MCPServerInfo()
	if !info.Running {
		if err := s.StartMCPServer(); err != nil {
			return MCPConnectResult{
				MCPConfigJSON: s.BuildMCPConfigJSON(),
				Err:           err,
			}
		}
		info = s.MCPServerInfo()
	}

	var errs []error
	if err := s.writeMCPServerInfoFile(info); err != nil {
		errs = append(errs, fmt.Errorf("write %s: %w", mcpServerInfoFile, err))
	}

	clients := s.DetectMCPClients()
	var connected []string
	for _, c := range clients {
		if !c.Detected {
			continue
		}
		if err := upsertBlockMCPConfig(c.ConfigPath, info); err != nil {
			errs = append(errs, fmt.Errorf("%s (%s): %w", c.Name, c.ConfigPath, err))
			continue
		}
		connected = append(connected, c.Name)
	}

	return MCPConnectResult{
		ConnectedClients: connected,
		MCPConfigJSON:    s.BuildMCPConfigJSON(),
		Err:              errors.Join(errs...),
	}
}

// upsertBlockMCPConfig safely reads an existing MCP client JSON config (if any),
// deep-merges mcpServers.block while preserving all other top-level keys and
// other MCP servers, and writes atomically via temp file + rename.
func upsertBlockMCPConfig(cfgPath string, info MCPServerInfo) error {
	var doc map[string]any
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		doc = make(map[string]any)
	} else if len(strings.TrimSpace(string(raw))) == 0 {
		doc = make(map[string]any)
	} else {
		if err := json.Unmarshal(raw, &doc); err != nil {
			// Back up malformed config before failing so user data is never lost.
			_ = writeFileAtomic(cfgPath+".bak", raw, 0o600)
			return fmt.Errorf("invalid existing JSON (backed up to .bak): %w", err)
		}
		if doc == nil {
			doc = make(map[string]any)
		}
	}

	var servers map[string]any
	if existing, ok := doc["mcpServers"]; ok && existing != nil {
		m, ok := existing.(map[string]any)
		if !ok {
			_ = writeFileAtomic(cfgPath+".bak", raw, 0o600)
			return errors.New("existing mcpServers field is not a JSON object")
		}
		servers = m
	} else {
		servers = make(map[string]any)
	}

	blockEntry := map[string]any{
		"url": info.URL,
		"headers": map[string]any{
			"Authorization": "Bearer " + info.Token,
		},
	}
	servers["block"] = blockEntry
	doc["mcpServers"] = servers

	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return writeFileAtomic(cfgPath, encoded, 0o600)
}

// BuildMCPConfigJSON returns a ready-to-paste standard MCP server config JSON
// snippet containing Block's local Streamable HTTP URL and Bearer Authorization.
func (s *Supervisor) BuildMCPConfigJSON() string {
	info := s.MCPServerInfo()
	if info.Token == "" && s != nil {
		if tok, err := s.loadOrCreateMCPToken(); err == nil {
			info.Token = tok
		}
	}
	if info.URL == "" {
		info.URL = fmt.Sprintf("http://127.0.0.1:%d/mcp", mcpDefaultPortStart)
	}
	snippet := map[string]any{
		"mcpServers": map[string]any{
			"block": map[string]any{
				"url": info.URL,
				"headers": map[string]any{
					"Authorization": "Bearer " + info.Token,
				},
			},
		},
	}
	b, err := json.MarshalIndent(snippet, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(b)
}

// BuildAIPluginPromptWithMCP returns the AI plugin developer prompt. When the
// local Block MCP server is running, it instructs MCP-capable AI clients to
// prefer calling the `block` MCP tools to inspect docs, hot-install, and verify
// plugins directly, while keeping the paste-install protocol as an automatic
// fallback for web/offline AI chats.
func BuildAIPluginPromptWithMCP(locale, prefillIdea string, info MCPServerInfo) string {
	base := BuildAIPluginPrompt(locale, prefillIdea)
	if !info.Running {
		return base
	}
	if normalizeLocale(locale) == "en" {
		header := `## Local Block MCP Ready (Preferred Workflow)
If you have the local "block" MCP server connected, prefer calling its tools directly—no manual copy/paste needed:
1. Call get_plugin_guide(topic) ("router"|"file_viewer"|"panel"|"command"|"host_api"|"manifest") when you need details.
2. Call install_dev_plugin(id, files) to write files safely into apps-dev/<id>/ and hot-install/reload into Block (sensitive permissions still prompt natively in Block).
3. Call get_plugin_status(id) to verify manifest/runtime/WebView errors; fix and call reload_plugin(id) if needed.
If MCP is unavailable (e.g. web AI chat), fall back seamlessly to the paste-install protocol below.

`
		return header + base
	}
	header := `## 本机 Block MCP 已就绪（优先直连工作流）
如果你已连接本机 "block" MCP 服务，请优先直接调用工具完成开发、直装与自检（无需让用户手动粘贴代码）：
1. 按需调用 get_plugin_guide(topic)（可选 router / file_viewer / panel / command / host_api / manifest）查阅离线开发指南；
2. 写完代码直接调用 install_dev_plugin(id, files) 写入 apps-dev/<id>/ 并热重载（涉及敏感权限时提示用户在 Block 弹窗确认）；
3. 调用 get_plugin_status(id) 检查清单、运行态与 WebView 报错，有错自动修复并调用 reload_plugin(id)。
若当前环境未连接 MCP（如网页版 AI），自动回退下方「粘贴代码安装」协议。

`
	return header + base
}

// BuildAIPluginPromptWithMCP delegates to the package-level helper so callers
// can invoke it either via `*Supervisor` or `plugins.BuildAIPluginPromptWithMCP`.
func (s *Supervisor) BuildAIPluginPromptWithMCP(locale, prefillIdea string, info MCPServerInfo) string {
	return BuildAIPluginPromptWithMCP(locale, prefillIdea, info)
}
