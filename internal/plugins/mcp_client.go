package plugins

import (
	"block/internal/files"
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
	ID          string
	Name        string
	ConfigPath  string
	DetectPaths []string // 若非空，任意路径存在即视为已安装；否则回退检测 filepath.Dir(ConfigPath) 目录
	ServersKey  string   // 顶层服务器映射键，默认 "mcpServers"（VS Code 为 "servers"）
	EntryType   string   // 可选写入的 "type" 字段（如 Claude Code / VS Code 为 "http"）
}

func (sp mcpClientSpec) serversKey() string {
	if sp.ServersKey != "" {
		return sp.ServersKey
	}
	return "mcpServers"
}

func (sp mcpClientSpec) isDetected() bool {
	if len(sp.DetectPaths) > 0 {
		for _, p := range sp.DetectPaths {
			if strings.TrimSpace(p) == "" {
				continue
			}
			if _, err := os.Stat(p); err == nil {
				return true
			}
		}
		return false
	}
	parent := filepath.Dir(sp.ConfigPath)
	st, err := os.Stat(parent)
	return err == nil && st.IsDir()
}

func userAppConfigBaseDir(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support")
	case "windows":
		appData := strings.TrimSpace(os.Getenv("APPDATA"))
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return appData
	default:
		xdgCfg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
		if xdgCfg == "" {
			xdgCfg = filepath.Join(home, ".config")
		}
		return xdgCfg
	}
}

func knownMCPClientSpecs() []mcpClientSpec {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil
	}
	appCfgBase := userAppConfigBaseDir(home)
	return []mcpClientSpec{
		{
			ID:         "workbuddy",
			Name:       "WorkBuddy",
			ConfigPath: filepath.Join(home, ".workbuddy", "mcp.json"),
		},
		{
			ID:         "codebuddy",
			Name:       "CodeBuddy",
			ConfigPath: filepath.Join(home, ".codebuddy", "mcp.json"),
		},
		{
			ID:         "cursor",
			Name:       "Cursor",
			ConfigPath: filepath.Join(home, ".cursor", "mcp.json"),
		},
		{
			ID:          "claude-code",
			Name:        "Claude Code",
			ConfigPath:  filepath.Join(home, ".claude.json"),
			DetectPaths: []string{filepath.Join(home, ".claude.json"), filepath.Join(home, ".claude")},
			EntryType:   "http",
		},
		{
			ID:         "claude-desktop",
			Name:       "Claude Desktop",
			ConfigPath: filepath.Join(appCfgBase, "Claude", "claude_desktop_config.json"),
		},
		{
			ID:         "windsurf",
			Name:       "Windsurf",
			ConfigPath: filepath.Join(home, ".codeium", "windsurf", "mcp_config.json"),
		},
		{
			ID:         "trae",
			Name:       "Trae",
			ConfigPath: filepath.Join(appCfgBase, "Trae", "User", "mcp.json"),
		},
		{
			ID:         "vscode",
			Name:       "VS Code",
			ConfigPath: filepath.Join(appCfgBase, "Code", "User", "mcp.json"),
			ServersKey: "servers",
			EntryType:  "http",
		},
	}
}

// DetectMCPClients inspects well-known local MCP client directories without
// creating missing directories. A client is Detected only if its parent config
// directory (or explicit detection marker) already exists on disk.
func (s *Supervisor) DetectMCPClients() []MCPClientStatus {
	info := s.MCPServerInfo()
	specs := knownMCPClientSpecs()
	out := make([]MCPClientStatus, 0, len(specs))
	for _, sp := range specs {
		detected := sp.isDetected()
		connected := false
		if detected {
			connected = isMCPClientConnectedWithKey(sp.ConfigPath, sp.serversKey(), info)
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
	return isMCPClientConnectedWithKey(cfgPath, "mcpServers", info)
}

func isMCPClientConnectedWithKey(cfgPath, serversKey string, info MCPServerInfo) bool {
	raw, err := os.ReadFile(cfgPath)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return false
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false
	}
	if serversKey == "" {
		serversKey = "mcpServers"
	}
	servers, ok := doc[serversKey].(map[string]any)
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
		for _, sp := range knownMCPClientSpecs() {
			if sp.isDetected() && !isMCPClientConnectedWithKey(sp.ConfigPath, sp.serversKey(), info) {
				_ = upsertBlockMCPConfigWithSpec(sp.ConfigPath, sp.serversKey(), sp.EntryType, info)
			}
		}
	}
	return info
}

// AutoConnectMCPClients writes <BlockConfigDir>/mcp-server.json and safely
// deep-merges `mcpServers.block` (or `servers.block` for VS Code) into every
// detected local MCP client config file without disturbing any existing user
// MCP server entries.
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

	specs := knownMCPClientSpecs()
	var connected []string
	for _, sp := range specs {
		if !sp.isDetected() {
			continue
		}
		if err := upsertBlockMCPConfigWithSpec(sp.ConfigPath, sp.serversKey(), sp.EntryType, info); err != nil {
			errs = append(errs, fmt.Errorf("%s (%s): %w", sp.Name, sp.ConfigPath, err))
			continue
		}
		connected = append(connected, sp.Name)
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
	return upsertBlockMCPConfigWithSpec(cfgPath, "mcpServers", "", info)
}

func upsertBlockMCPConfigWithSpec(cfgPath, serversKey, entryType string, info MCPServerInfo) error {
	if serversKey == "" {
		serversKey = "mcpServers"
	}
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
			_ = files.WriteFileAtomic(cfgPath+".bak", raw, 0o600)
			return fmt.Errorf("invalid existing JSON (backed up to .bak): %w", err)
		}
		if doc == nil {
			doc = make(map[string]any)
		}
	}

	var servers map[string]any
	if existing, ok := doc[serversKey]; ok && existing != nil {
		m, ok := existing.(map[string]any)
		if !ok {
			_ = files.WriteFileAtomic(cfgPath+".bak", raw, 0o600)
			return fmt.Errorf("existing %s field is not a JSON object", serversKey)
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
	if entryType != "" {
		blockEntry["type"] = entryType
	}
	servers["block"] = blockEntry
	doc[serversKey] = servers

	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return files.WriteFileAtomic(cfgPath, encoded, 0o600)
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

// BuildAIPluginPromptWithMCP returns the single-source AI plugin developer
// prompt rendered from ai_prompt_gen.go with real platform paths for
// mcp-server.json and apps-dev. It NEVER embeds info.Token into the prompt.
func BuildAIPluginPromptWithMCP(locale, prefillIdea string, info MCPServerInfo) string {
	infoFile := strings.TrimSpace(info.InfoFilePath)
	if infoFile == "" {
		infoFile = DefaultMCPServerInfoFilePath()
	}
	return RenderAIPluginPromptWithPaths(locale, prefillIdea, info.Running, infoFile, info.DevRoot)
}

// BuildAIPluginPromptWithMCP delegates to the package-level helper so callers
// can invoke it either via `*Supervisor` or `plugins.BuildAIPluginPromptWithMCP`.
func (s *Supervisor) BuildAIPluginPromptWithMCP(locale, prefillIdea string, info MCPServerInfo) string {
	if s != nil {
		if strings.TrimSpace(info.InfoFilePath) == "" {
			info.InfoFilePath = s.MCPServerInfoFilePath()
		}
		if strings.TrimSpace(info.DevRoot) == "" && s.store != nil {
			info.DevRoot = s.DevRoot()
		}
	}
	return BuildAIPluginPromptWithMCP(locale, prefillIdea, info)
}
