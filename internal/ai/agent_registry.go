package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"block/internal/theme"
)

const acpIndexURL = "https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json"

type registryAgent struct {
	ID, Name, Description, Website, Repository, Version string
	Distribution                                        struct {
		Npx, Uvx registryCommand
		Binary   map[string]registryCommand
	}
}
type registryCommand struct {
	Cmd, Package, Command string
	Args                  []string
	Env                   map[string]string
}

var agentSlug = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,79}$")
var pinnedNPM = regexp.MustCompile("^(@[a-z0-9._-]+/)?[a-z0-9][a-z0-9._-]*@[0-9]+[.][0-9]+[.][0-9]+([-+][a-zA-Z0-9.-]+)?$")
var simpleCommand = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]*$")

func safeAgentField(s string) bool {
	return len(s) <= 256 && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}

func (a registryAgent) source() string {
	for _, v := range []string{a.Repository, a.Website} {
		u, err := url.Parse(v)
		if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && safeAgentField(v) {
			return v
		}
	}
	return "https://agentclientprotocol.com/get-started/registry"
}

// Registry metadata is untrusted. Only propose literal arguments, never a shell line.
// The user reviews the entire command and grants access before the first launch.
func (a registryAgent) draft() (string, string) {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	b := a.Distribution.Binary[runtime.GOOS+"-"+arch]
	cmd := path.Base(strings.ReplaceAll(b.Cmd, "\\", "/"))
	args := b.Args
	if !simpleCommand.MatchString(cmd) || len(b.Env) > 0 {
		n := a.Distribution.Npx
		if !pinnedNPM.MatchString(n.Package) || len(n.Env) > 0 {
			return "", ""
		}
		cmd = "npx"
		args = append([]string{"--yes", n.Package}, n.Args...)
	}
	for _, v := range args {
		if !safeAgentField(v) || strings.TrimSpace(v) != v || v == "" {
			return "", ""
		}
	}
	return cmd, strings.Join(args, "\n")
}

func fetchAgentIndex(ctx context.Context) ([]registryAgent, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, acpIndexURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("ACP Registry: HTTP %d", res.StatusCode)
	}
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	var index struct{ Agents []registryAgent }
	if len(data) > limit || json.Unmarshal(data, &index) != nil || len(index.Agents) == 0 || len(index.Agents) > 500 {
		return nil, fmt.Errorf("invalid ACP registry")
	}
	// Dedicated adapters and legacy aliases belong in the local section only.
	seen := map[string]bool{"codex-acp": true, "claude-acp": true, "antigravity-acp": true, "grok-build": true, "cursor": true, "pi-acp": true, "opencode": true, "opencode-v2": true, "github-copilot-cli": true, "codebuddy-code": true, "kimi": true, "kimi-code": true, "qwen-code": true}
	list := make([]registryAgent, 0, len(index.Agents))
	for _, a := range index.Agents {
		if seen[a.ID] || !agentSlug.MatchString(a.ID) || !safeAgentField(a.Name) || strings.TrimSpace(a.Name) == "" {
			continue
		}
		seen[a.ID] = true
		a.Description = strings.Join(strings.Fields(a.Description), " ")
		if !safeAgentField(a.Description) {
			a.Description = a.ID
		}
		list = append(list, a)
	}
	slices.SortStableFunc(list, func(a, b registryAgent) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	if len(list) == 0 {
		return nil, fmt.Errorf("no compatible registry entries")
	}
	return list, nil
}

type agentIndex struct {
	entries []registryAgent
	loading bool
	failed  bool
	updated time.Time
}

func (c *Controller) loadAgentIndex(force bool) {
	c.mu.Lock()
	r := &c.agentPicker.index
	if r.loading || (!force && time.Since(r.updated) < time.Hour) {
		c.mu.Unlock()
		return
	}
	if c.mockResponder {
		r.entries = []registryAgent{{ID: "gemini", Name: "Gemini CLI", Description: "Google"}, {ID: "kiro", Name: "Kiro CLI", Description: "Kiro"}, {ID: "minimax-code", Name: "MiniMax Code", Description: "MiniMax"}}
		c.mu.Unlock()
		return
	}
	r.loading = true
	r.failed = false
	c.mu.Unlock()
	go func() {
		list, err := fetchAgentIndex(context.Background())
		c.mu.Lock()
		r.loading = false
		r.failed = err != nil
		if err == nil {
			r.entries = list
			r.updated = time.Now()
		}
		c.mu.Unlock()
		c.requestRedraw()
	}()
}

func agentIndexStatus(r agentIndex) string {
	if r.loading {
		return theme.Tr("正在获取 ACP 目录…", "Loading ACP Registry…")
	}
	if r.failed && len(r.entries) > 0 {
		return theme.Tr("刷新失败，显示上次获取的目录。", "Refresh failed. Showing the last available list.")
	}
	if r.failed {
		return theme.Tr("无法连接 ACP 目录。请重试，或手动添加。", "Could not load the directory. Retry or add manually.")
	}
	return ""
}
