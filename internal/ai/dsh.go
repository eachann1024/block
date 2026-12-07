package ai

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"block/internal/theme"
)

func dshVersion(ctx context.Context) (string, error) {
	out, err := cliCommand(ctx, "dsh", "--version").Output()
	return strings.TrimSpace(string(out)), err
}

func dshCredentialError() error {
	return errors.New(theme.Tr("dsh 还没有登录：请先在 dsh 里登录 DeepSeek 账号，或设置 DEEPSEEK_API_KEY。", "dsh is not signed in: sign in to DeepSeek in dsh, or set DEEPSEEK_API_KEY."))
}

const (
	dshProviderAPIKey  = "deepseek-official"
	dshProviderAccount = "deepseek-account"
)

// dshAuth is what dsh itself would find: the key from the launch environment,
// $DSH_HOME/.env or the credentials file, or a signed-in DeepSeek account.
type dshAuth struct {
	envKey          string // value to pass as DEEPSEEK_API_KEY; empty when dsh reads the key itself
	credentialsPath string // the user's $DSH_HOME/.credentials.yaml, when it exists
	storedKey       bool
	account         bool
}

func (a dshAuth) ready() bool { return a.envKey != "" || a.storedKey || a.account }

func (a dshAuth) provider() string {
	if a.envKey != "" || a.storedKey || !a.account {
		return dshProviderAPIKey
	}
	return dshProviderAccount
}

func userDshHome() string {
	if v := platformLookupEnv("DSH_HOME"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".dsh")
}

// yamlKeyLine matches a mapping key line such as `  DEEPSEEK_API_KEY: ...`, quoted or not.
func yamlKeyLine(line, key string) bool {
	t := strings.TrimSpace(line)
	for _, q := range []string{"", `"`, "'"} {
		if strings.HasPrefix(t, q+key+q+":") {
			return true
		}
	}
	return false
}

func resolveDshAuth() dshAuth {
	var auth dshAuth
	auth.envKey = platformLookupEnv("DEEPSEEK_API_KEY")
	home := userDshHome()
	if home == "" {
		return auth
	}
	if auth.envKey == "" {
		if data, err := os.ReadFile(filepath.Join(home, ".env")); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimPrefix(strings.TrimSpace(line), "export ")
				name, value, ok := strings.Cut(line, "=")
				if ok && strings.TrimSpace(name) == "DEEPSEEK_API_KEY" {
					auth.envKey = strings.Trim(strings.TrimSpace(value), `"'`)
				}
			}
		}
	}
	path := filepath.Join(home, ".credentials.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return auth
	}
	auth.credentialsPath = path
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if line == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			section, _, _ = strings.Cut(strings.TrimSpace(line), ":")
			continue
		}
		switch section {
		case "refs":
			if yamlKeyLine(line, "DEEPSEEK_API_KEY") {
				auth.storedKey = true
			}
		case "records":
			if yamlKeyLine(line, "deepseek-account-platform/default") {
				auth.account = true
			}
		}
	}
	return auth
}

func yamlQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func dshCLIArgs(settingsDir string, nativeTools bool, auth dshAuth) ([]string, error) {
	if !auth.ready() {
		return nil, dshCredentialError()
	}

	var patch strings.Builder
	profile := "sdk-minimal"
	if nativeTools {
		profile = "sdk"
		patch.WriteString("- id: sandbox-policy\n  config:\n    mode: danger-full-access\n    workspaceRoot: !!js process.cwd()\n")
		patch.WriteString("- id: approval\n  config:\n    policy: never\n")
	} else {
		for _, id := range []string{
			"persistent-bash", "persistent-pwsh", "terminal-bash", "terminal-pwsh",
			"pty", "subprocess", "tool-fs", "tool-working-directory", "mcp-resources",
			"attachment-local", "image-offload", "sandbox", "sandbox-policy",
			"session-log-deepseek", "plugin-package-inventory-deepseek",
		} {
			fmt.Fprintf(&patch, "- id: %s\n  disabled: true\n", id)
		}
		// The text-only profile runs under a private DSH_HOME, so point it at the
		// user's own sign-in instead of an empty store.
		if auth.credentialsPath != "" {
			fmt.Fprintf(&patch, "- insert:\n    - id: credentials\n      name: '@deepseek-ai/dsh-credentials-local'\n      config:\n        path: %s\n        watch: false\n", yamlQuote(auth.credentialsPath))
			if auth.provider() == dshProviderAccount {
				patch.WriteString("    - id: authorization\n      name: '@deepseek-ai/dsh-authorization'\n")
				patch.WriteString("    - id: deepseek-account\n      name: '@deepseek-ai/dsh-deepseek-account'\n")
				patch.WriteString("    - id: llm-deepseek-account\n      name: '@deepseek-ai/dsh-llm-deepseek-account'\n")
			}
		}
	}
	path := filepath.Join(settingsDir, "block-dsh.yaml")
	if err := os.WriteFile(path, []byte(patch.String()), 0o600); err != nil {
		return nil, err
	}
	return []string{"--profile", profile, "--patch", path}, nil
}

func (c *Controller) streamDsh(turn *assistantTurn, scanner *lineReader, stdin io.Writer, dir, prompt, modelName, provider string) error {
	nativeTools := turn.nativeTools
	var session [16]byte
	if _, err := rand.Read(session[:]); err != nil {
		return err
	}
	sessionID := hex.EncodeToString(session[:])
	out := json.NewEncoder(stdin)
	send := func(id int, method string, params any) error {
		return out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	}
	reply := func(reqID any, result any, rpcErr map[string]any) error {
		frame := map[string]any{"jsonrpc": "2.0", "id": reqID}
		if rpcErr != nil {
			frame["error"] = rpcErr
		} else {
			frame["result"] = result
		}
		return out.Encode(frame)
	}

	toolNames := make(map[string]string)
	var completed bool
	read := func(id int) error {
		for scanner.Scan() && turn.ctx.Err() == nil {
			var frame struct {
				ID     any
				Method string
				Error  map[string]any
				Params struct {
					SessionID string
					Event     struct {
						Type string
						Data json.RawMessage
					}
				}
			}
			dec := json.NewDecoder(strings.NewReader(scanner.Text()))
			dec.UseNumber()
			if err := dec.Decode(&frame); err != nil {
				return err
			}
			if frame.Method != "" && frame.ID != nil {
				if !nativeTools {
					return errors.New(theme.Tr("dsh 发送了意外的权限请求。", "dsh sent an unexpected request."))
				}
				if frame.Method == "approval/request" {
					if err := reply(frame.ID, map[string]any{"outcome": "allowed-once"}, nil); err != nil {
						return err
					}
				} else if err := reply(frame.ID, nil, map[string]any{"code": -32601, "message": "Method not supported"}); err != nil {
					return err
				}
				continue
			}
			if frame.Method == "" && rpcIDMatches(frame.ID, strconv.Itoa(id)) {
				if frame.Error != nil {
					return fmt.Errorf("dsh: %s", rpcErrorMessage(frame.Error))
				}
				return nil
			}
			if frame.Method != "session.event" || frame.Params.SessionID != sessionID {
				continue
			}
			event := frame.Params.Event
			switch event.Type {
			case "request/header":
				if nativeTools {
					continue
				}
				var data struct {
					Header struct{ Tools []json.RawMessage }
				}
				if err := json.Unmarshal(event.Data, &data); err != nil {
					return err
				}
				if len(data.Header.Tools) == 0 {
					continue
				}
				return errors.New(theme.Tr("dsh 本轮意外启用了本地工具。", "dsh enabled tools in a text-only turn."))
			case "tool/call":
				if !nativeTools {
					return errors.New(theme.Tr("dsh 本轮意外启用了本地工具。", "dsh enabled tools in a text-only turn."))
				}
				var data struct {
					CallID    string `json:"callId"`
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				}
				if err := json.Unmarshal(event.Data, &data); err != nil {
					return err
				}
				if data.CallID != "" && data.Name != "" {
					toolNames[data.CallID] = data.Name
				}
				upd := map[string]any{
					"sessionUpdate": "tool_call",
					"toolCallId":    data.CallID,
					"name":          data.Name,
					"title":         data.Name,
					"status":        "in_progress",
				}
				if data.Arguments != "" {
					var rawInput any
					if json.Unmarshal([]byte(data.Arguments), &rawInput) == nil {
						upd["rawInput"] = rawInput
					}
				}
				c.handleCLIStreamFrame(turn.convID, turn.serial, map[string]any{
					"method": "session/update",
					"params": map[string]any{"update": upd},
				})
			case "tool/result":
				if !nativeTools {
					continue
				}
				var data struct {
					Message struct {
						ToolCallID string `json:"toolCallId"`
						IsError    bool   `json:"isError"`
					} `json:"message"`
				}
				if err := json.Unmarshal(event.Data, &data); err != nil {
					return err
				}
				name := toolNames[data.Message.ToolCallID]
				status := "completed"
				if data.Message.IsError {
					status = "failed"
				}
				c.handleCLIStreamFrame(turn.convID, turn.serial, map[string]any{
					"method": "session/update",
					"params": map[string]any{"update": map[string]any{
						"sessionUpdate": "tool_call_update",
						"toolCallId":    data.Message.ToolCallID,
						"name":          name,
						"title":         name,
						"status":        status,
					}},
				})
			case "assistant/message":
				var data struct{ Message map[string]any }
				if err := json.Unmarshal(event.Data, &data); err != nil {
					return err
				}
				// The existing renderer understands text and thinking blocks.
				if blocks, ok := data.Message["content"].([]any); ok {
					for _, raw := range blocks {
						if block, ok := raw.(map[string]any); ok && block["type"] == "reasoning" {
							block["type"], block["thinking"] = "thinking", block["text"]
						}
					}
				}
				c.handleCLIStreamFrame(turn.convID, turn.serial, map[string]any{"type": "assistant", "message": data.Message})
			case "turn/end":
				var data struct {
					Reason struct {
						Kind   string
						Error  any
						Reason struct{ Reason string }
					}
				}
				if err := json.Unmarshal(event.Data, &data); err != nil {
					return err
				}
				if data.Reason.Reason.Reason == "deepseek-account/signed-out" {
					return errors.New(theme.Tr("DeepSeek 账号登录已失效，请在 dsh 里重新登录。", "Your DeepSeek sign-in has expired. Sign in again in dsh."))
				}
				if data.Reason.Kind != "completed" {
					detail := rpcErrorMessage(data.Reason.Error)
					if detail == "" {
						detail = data.Reason.Kind
					}
					return fmt.Errorf(theme.Tr("dsh 本轮执行失败：%s", "dsh turn failed: %s"), detail)
				}
				completed = true
			}
		}
		if err := scanner.Err(); err != nil {
			return err
		}
		return errors.New(theme.Tr("dsh 进程意外退出。", "The dsh process exited unexpectedly."))
	}

	if modelName == "" || modelName == "default" {
		modelName = "deepseek-flash"
	}
	config := map[string]any{"cwd": dir, "provider": provider, "model": modelName}
	if nativeTools {
		config["approvalRequests"] = true
	}
	if turn.thinking != "" {
		config["reasoningEffort"] = turn.thinking
	}
	if err := send(1, "initialize", config); err != nil {
		return err
	}
	if err := read(1); err != nil {
		return err
	}
	if err := send(2, "session/prompt", map[string]any{
		"sessionId": sessionID, "contentBlocks": []map[string]string{{"type": "text", "text": prompt}},
	}); err != nil {
		return err
	}
	if err := read(2); err != nil {
		return err
	}
	if err := send(3, "session/wait", map[string]string{"sessionId": sessionID}); err != nil {
		return err
	}
	if err := read(3); err != nil {
		return err
	}
	if !completed {
		return errors.New(theme.Tr("dsh 未确认本轮完成。", "dsh did not confirm turn completion."))
	}
	if err := send(4, "shutdown", map[string]any{}); err != nil {
		return err
	}
	return read(4)
}
