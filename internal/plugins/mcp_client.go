package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// MCPClientStatus describes a local MCP-capable desktop AI client configuration.
type MCPClientStatus struct {
	ID         string // "workbuddy", "codebuddy", "cursor", "claude-desktop", "windsurf" 等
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
			ID:         "codebuddy",
			Name:       "CodeBuddy",
			ConfigPath: filepath.Join(home, ".codebuddy", "mcp.json"),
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

// EnsureMCPReady ensures the local loopback MCP server is running (writing a
// fresh <AppDataDir>/mcp-server.json) and silently syncs `mcpServers.block`
// into already-installed standard `mcpServers` clients whose parent config
// directory exists on disk. Errors in individual client config files never
// prevent the local server from being ready for universal direct HTTP access.
func (s *Supervisor) EnsureMCPReady() MCPServerInfo {
	if s == nil {
		return MCPServerInfo{}
	}
	if err := s.StartMCPServer(); err != nil {
		return s.MCPServerInfo()
	}
	info := s.MCPServerInfo()
	if !info.Running {
		return info
	}
	if !testing.Testing() {
		for _, cl := range s.DetectMCPClients() {
			if cl.Detected && !cl.Connected {
				_ = upsertBlockMCPConfig(cl.ConfigPath, info)
			}
		}
	}
	return info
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
// local Block loopback server is running, it prepends a universal 3-tier
// routing header so any AI (MCP-configured client, any local AI/agent via
// mcp-server.json + HTTP JSON-RPC, or web-only AI via paste fallback) works
// seamlessly without ever exposing the Bearer token in clipboard text.
func BuildAIPluginPromptWithMCP(locale, prefillIdea string, info MCPServerInfo) string {
	base := BuildAIPluginPrompt(locale, prefillIdea)
	if !info.Running {
		return base
	}
	infoFilePath := strings.TrimSpace(info.InfoFilePath)
	if infoFilePath == "" {
		infoFilePath = DefaultMCPServerInfoFilePath()
	}
	if normalizeLocale(locale) == "en" {
		header := fmt.Sprintf(`## Local Block Direct Protocol (Universal for Any AI)
Pick the first path supported by your environment (top to bottom):
1. Existing "block" MCP tools: call get_plugin_guide(topic) -> install_dev_plugin(id, files) -> get_plugin_status(id); fix any issue and call reload_plugin(id).
2. Any local AI assistant/agent (can read local files or send localhost HTTP requests): no MCP setup needed—read "%s" to get "url" and "token", then send HTTP POST <url> with headers "Content-Type: application/json" and "Authorization: Bearer <token>" and JSON-RPC 2.0 body:
   {"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"install_dev_plugin","arguments":{"id":"...","files":{"manifest.json":"...","main.js":"..."}}}}
   Use the same RPC shape for get_plugin_guide({"topic":"router|file_viewer|panel|command|host_api|manifest"}), list_dev_plugins({}), get_plugin_status({"id":"..."}), and reload_plugin({"id":"..."}). Auto-install, hot-reload, and self-check (ask the user to confirm in Block if sensitive permissions appear); once installed, just tell the user the plugin name and how to open it in Block—no code pasting needed.
3. Web-only AI (cannot access local files): do not error or ask the user to run CLI commands; output the complete code using the Delivery Protocol below for "Paste Install" in Block.

`, infoFilePath)
		return header + base
	}
	header := fmt.Sprintf(`## 本机 Block 直连协议（所有 AI 通用，按能力自动选路）
请按当前环境能力从上到下自动选择第一条可行路径：
1. 已有 block MCP 工具：直接调用 get_plugin_guide(topic) → install_dev_plugin(id, files) → get_plugin_status(id)，有错修复后调用 reload_plugin(id)。
2. 任意本机 AI 助手/Agent（可读写本机文件或发本机请求）：无需预先配置 MCP，直接读取本机文件 "%s" 拿到 JSON 里的 url 与 token，用标准 HTTP POST <url>（请求头 Content-Type: application/json、Authorization: Bearer <token>），请求体发 JSON-RPC 2.0：
   {"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"install_dev_plugin","arguments":{"id":"...","files":{"manifest.json":"...","main.js":"..."}}}}
   同理可直调 get_plugin_guide({"topic":"router|file_viewer|panel|command|host_api|manifest"})、list_dev_plugins({})、get_plugin_status({"id":"..."})、reload_plugin({"id":"..."})。全程自动安装、热重载并自检（涉及敏感权限时提示用户在 Block 弹窗确认）；完成后只需告知用户插件中文名及去 Block 查看使用即可，无需让用户粘贴代码。
3. 纯网页版 AI（无法访问本机文件）：无需报错，严禁让用户跑命令，直接按下方「交付协议」输出完整代码，供用户回 Block 点「粘贴安装」。

`, infoFilePath)
	return header + base
}

// BuildAIPluginPromptWithMCP delegates to the package-level helper so callers
// can invoke it either via `*Supervisor` or `plugins.BuildAIPluginPromptWithMCP`.
func (s *Supervisor) BuildAIPluginPromptWithMCP(locale, prefillIdea string, info MCPServerInfo) string {
	if strings.TrimSpace(info.InfoFilePath) == "" && s != nil {
		info.InfoFilePath = s.MCPServerInfoFilePath()
	}
	return BuildAIPluginPromptWithMCP(locale, prefillIdea, info)
}
