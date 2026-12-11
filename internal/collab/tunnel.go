package collab

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// TunnelStatus summarizes the detected state and active runtime of Tailscale / Cloudflare Tunnel.
type TunnelStatus struct {
	Kind           TunnelKind `json:"kind"`
	Installed      bool       `json:"installed"`
	BinaryPath     string     `json:"binaryPath,omitempty"`
	Ready          bool       `json:"ready"` // e.g. Tailscale logged in or cloudflared runnable
	Running        bool       `json:"running"`
	PublicURL      string     `json:"publicUrl,omitempty"`
	StatusText     string     `json:"statusText"`
	InstallHint    string     `json:"installHint,omitempty"`
	SessionOnly    bool       `json:"sessionOnly"`
}

var cloudflareURLRegex = regexp.MustCompile(`https://[a-zA-Z0-9-]+\.trycloudflare\.com`)

// TunnelManager manages external exposure processes for Plan 1 sessions.
type TunnelManager struct {
	mu          sync.Mutex
	activeKind  TunnelKind
	publicURL   string
	running     bool
	cmd         *exec.Cmd
	cancel      context.CancelFunc
	localPort   int
	lastError   string
	sessionOnly bool
	onChange    func()
}

func NewTunnelManager(onChange func()) *TunnelManager {
	return &TunnelManager{
		activeKind:  TunnelNone,
		sessionOnly: true,
		onChange:    onChange,
	}
}

func (tm *TunnelManager) SetSessionOnly(v bool) {
	tm.mu.Lock()
	tm.sessionOnly = v
	tm.mu.Unlock()
}

func (tm *TunnelManager) SessionOnly() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.sessionOnly
}

func (tm *TunnelManager) ActiveInfo() (kind TunnelKind, running bool, publicURL, lastErr string) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.activeKind, tm.running, tm.publicURL, tm.lastError
}

func resolveTunnelBinary(kind TunnelKind) string {
	candidates := map[TunnelKind][]string{
		TunnelCloudflare: {
			"cloudflared",
			"/opt/homebrew/bin/cloudflared",
			"/usr/local/bin/cloudflared",
		},
		TunnelTailscale: {
			"tailscale",
			"/opt/homebrew/bin/tailscale",
			"/usr/local/bin/tailscale",
			"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
		},
	}[kind]
	for _, c := range candidates {
		if filepath.IsAbs(c) {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// DetectStatus inspects the real local installation/login state for kind without side effects.
func (tm *TunnelManager) DetectStatus(kind TunnelKind) TunnelStatus {
	tm.mu.Lock()
	activeKind := tm.activeKind
	running := tm.running && activeKind == kind
	pubURL := tm.publicURL
	lastErr := tm.lastError
	sessOnly := tm.sessionOnly
	tm.mu.Unlock()

	st := TunnelStatus{
		Kind:        kind,
		Running:     running,
		SessionOnly: sessOnly,
	}
	if running {
		st.PublicURL = pubURL
	}

	switch kind {
	case TunnelCloudflare:
		bin := resolveTunnelBinary(TunnelCloudflare)
		if bin == "" {
			st.StatusText = "未检测到 cloudflared"
			st.InstallHint = "安装方法（macOS）：brew install cloudflared"
			return st
		}
		st.Installed = true
		st.BinaryPath = bin
		st.Ready = true
		if running && pubURL != "" {
			st.StatusText = "Cloudflare Tunnel 已运行"
		} else if running {
			st.StatusText = "正在分配 trycloudflare 临时公网地址…"
		} else if lastErr != "" && activeKind == TunnelCloudflare {
			st.StatusText = lastErr
		} else {
			st.StatusText = "已就绪，开启后将自动生成临时公网穿透地址（无需账号）"
		}
		return st

	case TunnelTailscale:
		bin := resolveTunnelBinary(TunnelTailscale)
		if bin == "" {
			st.StatusText = "未检测到 Tailscale CLI"
			st.InstallHint = "请安装并登录 Tailscale（tailscale.com/download）"
			return st
		}
		st.Installed = true
		st.BinaryPath = bin
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, bin, "status", "--json").Output()
		if err != nil {
			st.StatusText = "Tailscale 未启动或未登录"
			st.InstallHint = "请先打开 Tailscale 并完成登录授权"
			return st
		}
		var ts struct {
			BackendState string `json:"BackendState"`
			Self         struct {
				DNSName string `json:"DNSName"`
			} `json:"Self"`
		}
		if json.Unmarshal(out, &ts) == nil && ts.BackendState == "Running" {
			st.Ready = true
			dns := strings.TrimSuffix(ts.Self.DNSName, ".")
			if running && pubURL != "" {
				st.StatusText = "Tailscale 隧道已运行：" + pubURL
			} else if dns != "" {
				st.StatusText = "已登录 Tailscale（" + dns + "），支持安全转发"
			} else {
				st.StatusText = "Tailscale 已在线"
			}
		} else {
			st.StatusText = "Tailscale 未登录（状态：" + ts.BackendState + "）"
			st.InstallHint = "请在 Tailscale 客户端中登录账号后再试"
		}
		return st
	default:
		st.StatusText = "仅限本地局域网共享"
		return st
	}
}

// Start launches either Cloudflare Quick Tunnel or Tailscale Serve/Funnel pointing to 127.0.0.1:localPort.
func (tm *TunnelManager) Start(kind TunnelKind, localPort int) error {
	tm.Stop()
	if kind == TunnelNone || localPort <= 0 {
		return nil
	}

	bin := resolveTunnelBinary(kind)
	if bin == "" {
		msg := fmt.Sprintf("未找到 %s 命令，请先完成安装", kind)
		tm.mu.Lock()
		tm.activeKind = kind
		tm.lastError = msg
		tm.mu.Unlock()
		return fmt.Errorf("%s", msg)
	}

	switch kind {
	case TunnelCloudflare:
		ctx, cancel := context.WithCancel(context.Background())
		target := fmt.Sprintf("http://127.0.0.1:%d", localPort)
		cmd := exec.CommandContext(ctx, bin, "tunnel", "--no-autoupdate", "--url", target)
		stderr, err := cmd.StderrPipe()
		if err != nil {
			cancel()
			return err
		}
		if err := cmd.Start(); err != nil {
			cancel()
			tm.mu.Lock()
			tm.activeKind = kind
			tm.lastError = "启动 cloudflared 失败：" + err.Error()
			tm.mu.Unlock()
			return err
		}

		tm.mu.Lock()
		tm.activeKind = TunnelCloudflare
		tm.running = true
		tm.publicURL = ""
		tm.lastError = ""
		tm.cmd = cmd
		tm.cancel = cancel
		tm.localPort = localPort
		onCh := tm.onChange
		tm.mu.Unlock()
		if onCh != nil {
			onCh()
		}

		go func() {
			scanner := bufio.NewScanner(stderr)
			for scanner.Scan() {
				line := scanner.Text()
				if m := cloudflareURLRegex.FindString(line); m != "" {
					tm.mu.Lock()
					if tm.cancel != nil && tm.activeKind == TunnelCloudflare {
						tm.publicURL = m
					}
					cb := tm.onChange
					tm.mu.Unlock()
					if cb != nil {
						cb()
					}
				}
			}
			_ = cmd.Wait()
			tm.mu.Lock()
			wasCurrent := tm.cmd == cmd
			if wasCurrent {
				tm.running = false
				if tm.publicURL == "" && tm.lastError == "" {
					tm.lastError = "cloudflared 隧道进程已退出"
				}
				tm.cmd = nil
				tm.cancel = nil
			}
			cb := tm.onChange
			tm.mu.Unlock()
			if wasCurrent && cb != nil {
				cb()
			}
		}()
		return nil

	case TunnelTailscale:
		st := tm.DetectStatus(TunnelTailscale)
		if !st.Ready {
			tm.mu.Lock()
			tm.activeKind = TunnelTailscale
			tm.lastError = st.StatusText
			tm.mu.Unlock()
			return fmt.Errorf("%s", st.StatusText)
		}
		// Inspect DNS name from tailscale status --json
		ctxInfo, cancelInfo := context.WithTimeout(context.Background(), 2*time.Second)
		out, _ := exec.CommandContext(ctxInfo, bin, "status", "--json").Output()
		cancelInfo()
		var ts struct {
			Self struct {
				DNSName string `json:"DNSName"`
			} `json:"Self"`
		}
		_ = json.Unmarshal(out, &ts)
		dns := strings.TrimSuffix(ts.Self.DNSName, ".")

		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		target := fmt.Sprintf("http://127.0.0.1:%d", localPort)
		// Prefer serve/funnel; tailscale serve exposes on tailnet HTTPS (or funnel for public internet)
		cmd := exec.CommandContext(ctx, bin, "funnel", "--bg", target)
		if outB, err := cmd.CombinedOutput(); err != nil {
			// Fallback to tailnet-only serve if funnel is disabled on tailnet policy
			cmd2 := exec.CommandContext(ctx, bin, "serve", "--bg", target)
			if outB2, err2 := cmd2.CombinedOutput(); err2 != nil {
				msg := strings.TrimSpace(string(outB) + " " + string(outB2))
				if msg == "" {
					msg = err2.Error()
				}
				tm.mu.Lock()
				tm.activeKind = TunnelTailscale
				tm.lastError = "Tailscale 启动失败：" + msg
				tm.mu.Unlock()
				return fmt.Errorf("Tailscale 启动失败：%s", msg)
			}
		}

		pub := ""
		if dns != "" {
			pub = "https://" + dns
		}
		tm.mu.Lock()
		tm.activeKind = TunnelTailscale
		tm.running = true
		tm.publicURL = pub
		tm.lastError = ""
		tm.localPort = localPort
		cb := tm.onChange
		tm.mu.Unlock()
		if cb != nil {
			cb()
		}
		return nil
	}
	return nil
}

// Stop terminates active external tunnel subprocess or tailscale serve rule.
func (tm *TunnelManager) Stop() {
	tm.mu.Lock()
	kind := tm.activeKind
	cancel := tm.cancel
	cmd := tm.cmd
	running := tm.running
	tm.activeKind = TunnelNone
	tm.running = false
	tm.publicURL = ""
	tm.lastError = ""
	tm.cancel = nil
	tm.cmd = nil
	cb := tm.onChange
	tm.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if running && kind == TunnelTailscale {
		if bin := resolveTunnelBinary(TunnelTailscale); bin != "" {
			ctx, cancelOff := context.WithTimeout(context.Background(), 3*time.Second)
			_ = exec.CommandContext(ctx, bin, "serve", "reset").Run()
			_ = exec.CommandContext(ctx, bin, "funnel", "reset").Run()
			cancelOff()
		}
	}
	if cb != nil {
		cb()
	}
}
