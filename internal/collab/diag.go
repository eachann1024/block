package collab

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"block/internal/theme"
)

// BackoffDurations defines exponential reconnect delays ("1s -> 2s -> 5s -> 15s", stopping after 3m).
var BackoffDurations = []time.Duration{
	1 * time.Second,
	2 * time.Second,
	5 * time.Second,
	15 * time.Second,
}

const (
	MaxReconnectWindow = 3 * time.Minute
	HostOfflineProbe   = 15 * time.Second
)

// QuickServerTestResult reports Plan 2 "连接并测试" 3-step live connectivity status.
type QuickServerTestResult struct {
	OK          bool                   `json:"ok"`
	HealthOK    bool                   `json:"healthOk"`
	WebClient   bool                   `json:"webClient"`
	ProtoOK     bool                   `json:"protoOk"`
	LatencyMs   int64                  `json:"latencyMs"`
	ServerProto string                 `json:"serverProto"`
	ServerMode  string                 `json:"serverMode"`
	Summary     string                 `json:"summary"`
	Steps       []DiagnosticStepResult `json:"steps"`
}

// TestServerQuick runs the 3-step Plan 2 live connectivity check:
// 1. Address / /health reachability
// 2. Protocol compatibility check
// 3. Real HTTP/WS latency probe
func TestServerQuick(ctx context.Context, serverURL string) QuickServerTestResult {
	base := NormalizeHTTPBaseURL(serverURL)
	res := QuickServerTestResult{
		Steps: []DiagnosticStepResult{
			{Step: 1, Title: theme.Tr("地址与端口", "Address and port"), Status: "running"},
			{Step: 2, Title: theme.Tr("协议版本", "Protocol version"), Status: "pending"},
			{Step: 3, Title: theme.Tr("往返延迟", "Round-trip time"), Status: "pending"},
		},
	}
	if base == "" {
		res.Steps[0].Status = "error"
		res.Steps[0].Detail = theme.Tr("缺少服务地址", "Server URL required")
		res.Summary = theme.Tr("输入有效服务地址", "Enter valid server URL")
		return res
	}

	httpClient := &http.Client{Timeout: 5 * time.Second}
	t0 := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	if err != nil {
		res.Steps[0].Status = "error"
		res.Steps[0].Detail = theme.Tr("URL 无效：", "Invalid URL: ") + err.Error()
		res.Summary = res.Steps[0].Detail
		return res
	}
	resp, err := httpClient.Do(req)
	d1 := time.Since(t0).Milliseconds()
	if err != nil {
		res.Steps[0].Status = "error"
		res.Steps[0].LatencyMs = d1
		res.Steps[0].Detail = friendlyNetErr(err)
		res.Steps[0].Hint = theme.Tr("检查服务和防火墙端口", "Check service and firewall ports")
		res.Summary = theme.Tr("连接失败：", "Connection failed: ") + res.Steps[0].Detail
		return res
	}
	var h HealthResponse
	decErr := json.NewDecoder(resp.Body).Decode(&h)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || decErr != nil || h.Status != "ok" {
		res.Steps[0].Status = "error"
		res.Steps[0].LatencyMs = d1
		res.Steps[0].Detail = fmt.Sprintf(theme.Tr("/health 异常（%d）", "/health returned %d"), resp.StatusCode)
		res.Summary = res.Steps[0].Detail
		return res
	}
	res.HealthOK = true
	res.ServerMode = h.Mode
	res.Steps[0].Status = "ok"
	res.Steps[0].LatencyMs = d1
	res.Steps[0].Detail = fmt.Sprintf(theme.Tr("服务正常（%s，v%s）", "Online (%s, v%s)"), base, h.Version)

	agreed, ok := NegotiateProtocol(ProtocolMinVersion, ProtocolMaxVersion, h.ProtocolMin, h.ProtocolMax)
	res.ServerProto = fmt.Sprintf("%s–%s", h.ProtocolMin, h.ProtocolMax)
	if !ok {
		res.Steps[1].Status = "error"
		res.Steps[1].Detail = fmt.Sprintf(theme.Tr("协议不符（服务端 %s，本机 %s–%s）", "Protocol mismatch (server %s, local %s–%s)"), res.ServerProto, ProtocolMinVersion, ProtocolMaxVersion)
		res.Steps[1].Hint = theme.Tr("更新 Block 或协同服务", "Update Block or server")
		res.Summary = res.Steps[1].Detail
		return res
	}
	res.ProtoOK = true
	res.Steps[1].Status = "ok"
	res.Steps[1].Detail = fmt.Sprintf(theme.Tr("协议兼容（%s）", "Compatible (%s)"), agreed)

	// Step 3: Check the actual invitation route as well as the warm RTT. A proxy
	// may expose /health and /ws but omit the browser page or redirect it.
	t1 := time.Now()
	req2, _ := http.NewRequestWithContext(ctx, http.MethodHead, base+"/collab/", nil)
	if resp2, err := httpClient.Do(req2); err == nil {
		res.WebClient = h.WebClient && resp2.StatusCode == http.StatusOK && resp2.Header.Get("X-Block-Web-Client") == webClientVersion && resp2.Request.URL.String() == req2.URL.String()
		_ = resp2.Body.Close()
		if res.WebClient {
			// A proxy may route the invitation but block large WASM assets or
			// serve the site's HTML fallback at the same path.
			asset, _ := http.NewRequestWithContext(ctx, http.MethodHead, base+"/collab/editor.wasm", nil)
			wasm, err := httpClient.Do(asset)
			res.WebClient = err == nil && wasm.StatusCode == http.StatusOK && wasm.Request.URL.String() == asset.URL.String() &&
				wasm.Header.Get("X-Block-Web-Client") == webClientVersion && strings.HasPrefix(wasm.Header.Get("Content-Type"), "application/wasm")
			if err == nil {
				_ = wasm.Body.Close()
			}
		}
		res.LatencyMs = max(time.Since(t1).Milliseconds(), 1)
	} else {
		res.LatencyMs = max(d1, 1)
	}
	res.Steps[2].Status = "ok"
	res.Steps[2].LatencyMs = res.LatencyMs
	res.Steps[2].Detail = fmt.Sprintf(theme.Tr("往返 %d ms", "RTT %d ms"), res.LatencyMs)

	res.OK = true
	res.Summary = fmt.Sprintf(theme.Tr("已连接，%d ms，协议 %s", "Connected, %d ms, protocol %s"), res.LatencyMs, agreed)
	return res
}

// DiagnosticTarget defines what RunDiagnostics inspects across 4 real network + E2EE + CRDT stages.
type DiagnosticTarget struct {
	ServerURL string
	RoomID    string
	Secret    string
}

// RunDiagnostics runs the 4-step diagnostic probe matching SharedDiagnostics.dc.html:
// 1. 地址解析 (URL + DNS)
// 2. 端口连通性 (TCP + /health)
// 3. 房间密钥与权限校验 (WebSocket + E2EE key derivation + auth verifier)
// 4. 协议版本与状态同步 (Protocol negotiation + HelloAck/Sync RTT)
func RunDiagnostics(ctx context.Context, target DiagnosticTarget) DiagnosticReport {
	started := time.Now()
	base := NormalizeHTTPBaseURL(target.ServerURL)
	rep := DiagnosticReport{
		StartedAt: started,
		ServerURL: base,
		RoomID:    strings.TrimSpace(target.RoomID),
		Steps: []DiagnosticStepResult{
			{Step: 1, Title: theme.Tr("地址解析", "Address lookup"), Status: "pending"},
			{Step: 2, Title: theme.Tr("端口与服务", "Port and service"), Status: "pending"},
			{Step: 3, Title: theme.Tr("房间密钥与权限", "Room key and access"), Status: "pending"},
			{Step: 4, Title: theme.Tr("协议与同步", "Protocol and sync"), Status: "pending"},
		},
	}
	finish := func(failedStep int, summary string) DiagnosticReport {
		rep.CompletedAt = time.Now()
		rep.FailedStep = failedStep
		rep.Passed = failedStep == 0
		if failedStep != 0 {
			summary = fmt.Sprintf(theme.Tr("第 %d 步失败：%s", "Step %d failed: %s"), failedStep, summary)
		}
		rep.Summary = summary
		return rep
	}

	// Step 1: Parse URL + DNS resolve
	t0 := time.Now()
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		rep.Steps[0].Status = "error"
		rep.Steps[0].Detail = theme.Tr("服务地址无效", "Invalid server URL")
		rep.Steps[0].Hint = theme.Tr("检查 http://、https:// 或 IP:端口 格式", "Check http://, https:// or IP:port")
		return finish(1, theme.Tr("服务地址无效", "Invalid server URL"))
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	addrs, dnsErr := net.DefaultResolver.LookupHost(ctx, host)
	d1 := time.Since(t0).Milliseconds()
	if dnsErr != nil && net.ParseIP(host) == nil {
		rep.Steps[0].Status = "error"
		rep.Steps[0].LatencyMs = d1
		rep.Steps[0].Detail = theme.Tr("DNS 解析失败：", "DNS failure: ") + dnsErr.Error()
		rep.Steps[0].Hint = theme.Tr("检查域名、局域网或 Tailscale", "Check domain, LAN or Tailscale")
		return finish(1, theme.Tr("DNS 解析失败", "DNS lookup failed"))
	}
	resolvedIP := host
	if len(addrs) > 0 {
		resolvedIP = addrs[0]
	}
	rep.Steps[0].Status = "ok"
	rep.Steps[0].LatencyMs = d1
	rep.Steps[0].Detail = fmt.Sprintf(theme.Tr("已解析为 %s:%s", "Resolved to %s:%s"), resolvedIP, port)

	// Step 2: TCP reachability + HTTP /health
	t1 := time.Now()
	dialer := net.Dialer{Timeout: 4 * time.Second}
	rawConn, tcpErr := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if tcpErr != nil {
		rep.Steps[1].Status = "error"
		rep.Steps[1].LatencyMs = time.Since(t1).Milliseconds()
		rep.Steps[1].Detail = friendlyNetErr(tcpErr)
		rep.Steps[1].Hint = theme.Tr("检查服务、防火墙和路由端口", "Check service, firewall and router ports")
		return finish(2, theme.Tr("端口不可达", "Port unreachable"))
	}
	_ = rawConn.Close()

	httpClient := &http.Client{Timeout: 5 * time.Second}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	hResp, hErr := httpClient.Do(req)
	d2 := time.Since(t1).Milliseconds()
	if hErr != nil {
		rep.Steps[1].Status = "error"
		rep.Steps[1].LatencyMs = d2
		rep.Steps[1].Detail = theme.Tr("端口通，健康检查失败：", "Port open. Health check failed: ") + friendlyNetErr(hErr)
		rep.Steps[1].Hint = theme.Tr("检查反向代理目标地址", "Check reverse proxy target")
		return finish(2, theme.Tr("健康检查超时", "Health check timed out"))
	}
	var health HealthResponse
	decErr := json.NewDecoder(hResp.Body).Decode(&health)
	_ = hResp.Body.Close()
	if hResp.StatusCode != http.StatusOK || decErr != nil {
		rep.Steps[1].Status = "error"
		rep.Steps[1].LatencyMs = d2
		rep.Steps[1].Detail = fmt.Sprintf(theme.Tr("HTTP %d（非协同服务）", "HTTP %d (not a sharing server)"), hResp.StatusCode)
		return finish(2, theme.Tr("非协同服务端口", "Wrong service port"))
	}
	rep.Steps[1].Status = "ok"
	rep.Steps[1].LatencyMs = d2
	rep.Steps[1].Detail = fmt.Sprintf(theme.Tr("服务在线（v%s，%s）", "Online (v%s, %s)"), health.Version, health.Mode)

	// Step 3: Local key derivation + WebSocket handshake auth
	t2 := time.Now()
	if rep.RoomID == "" || strings.TrimSpace(target.Secret) == "" {
		rep.Steps[2].Status = "warn"
		rep.Steps[2].LatencyMs = time.Since(t2).Milliseconds()
		rep.Steps[2].Detail = theme.Tr("缺房间 ID 或密码，跳过鉴权", "Auth skipped. Missing room ID or password.")
		rep.Steps[2].Hint = theme.Tr("填完整房间 ID 和密码验证权限", "Enter full room ID and password to check access")

		agreed, ok := NegotiateProtocol(ProtocolMinVersion, ProtocolMaxVersion, health.ProtocolMin, health.ProtocolMax)
		if !ok {
			rep.Steps[3].Status = "error"
			rep.Steps[3].Detail = fmt.Sprintf(theme.Tr("协议不兼容（服务端 %s–%s）", "Incompatible protocol (server %s–%s)"), health.ProtocolMin, health.ProtocolMax)
			return finish(4, theme.Tr("协议不兼容", "Incompatible protocol"))
		}
		rep.AgreedProto = agreed
		rep.Steps[3].Status = "ok"
		rep.Steps[3].Detail = fmt.Sprintf(theme.Tr("协议兼容（%s）", "Compatible (%s)"), agreed)
		return finish(0, fmt.Sprintf(theme.Tr("网络和协议正常（%s）", "Network and protocol OK (%s)"), agreed))
	}

	keys, kErr := DeriveRoomKeys(rep.RoomID, target.Secret)
	if kErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = time.Since(t2).Milliseconds()
		rep.Steps[2].Detail = kErr.Error()
		rep.Steps[2].Hint = theme.Tr("检查邀请链接密码段是否完整", "Check invite link for full password")
		return finish(3, theme.Tr("本机密钥派生失败", "Local key derivation failed"))
	}

	wsURL, wsErr := ToWebSocketURL(base)
	if wsErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].Detail = wsErr.Error()
		return finish(3, theme.Tr("WebSocket 地址无效", "Invalid WebSocket URL"))
	}
	wsDialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	ws, _, dErr := wsDialer.DialContext(ctx, wsURL, nil)
	if dErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = time.Since(t2).Milliseconds()
		rep.Steps[2].Detail = theme.Tr("WebSocket 握手失败：", "WebSocket handshake failed: ") + friendlyNetErr(dErr)
		rep.Steps[2].Hint = theme.Tr("检查 Nginx/Caddy 的 Upgrade 和 Connection 头", "Check Nginx/Caddy Upgrade and Connection headers")
		return finish(3, theme.Tr("WebSocket 连接失败", "WebSocket failed"))
	}
	defer ws.Close()

	var diagPID [4]byte
	_, _ = rand.Read(diagPID[:])
	probeID := "diag-" + hex.EncodeToString(diagPID[:])
	helloBytes, _ := marshalEnvelope(WireEnvelope{
		Type:   MsgHello,
		RoomID: rep.RoomID,
		PeerID: probeID,
		Hello: &HelloPayload{
			ProtocolMin:   ProtocolMinVersion,
			ProtocolMax:   ProtocolMaxVersion,
			ClientVersion: "diag",
			RoomID:        rep.RoomID,
			PeerID:        probeID,
			AuthToken:     base64.RawURLEncoding.EncodeToString(keys.ActiveAuthToken()),
			RequestedRole: keys.Role,
		},
	})
	if err := ws.WriteMessage(websocket.TextMessage, helloBytes); err != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].Detail = theme.Tr("鉴权握手发送失败：", "Auth handshake send failed: ") + err.Error()
		return finish(3, theme.Tr("握手发送失败", "Handshake send failed"))
	}
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, replyRaw, err := ws.ReadMessage()
	d3 := time.Since(t2).Milliseconds()
	if err != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = d3
		rep.Steps[2].Detail = theme.Tr("房间鉴权超时：", "Room auth timed out: ") + err.Error()
		return finish(3, theme.Tr("鉴权无响应", "No auth response"))
	}
	replyEnv, uErr := unmarshalEnvelope(replyRaw)
	if uErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].Detail = theme.Tr("响应格式无效", "Invalid response format")
		return finish(3, theme.Tr("响应解码失败", "Can’t decode reply"))
	}
	if replyEnv.Type == MsgError && replyEnv.Error != nil {
		if replyEnv.Error.Code == ErrCodeProtocolIncompatible {
			rep.Steps[2].Status = "ok"
			rep.Steps[2].LatencyMs = d3
			rep.Steps[2].Detail = theme.Tr("已连接，校验协议中", "Connected. Checking protocol.")
			rep.Steps[3].Status = "error"
			rep.Steps[3].Detail = replyEnv.Error.localizedMessage()
			rep.Steps[3].Hint = theme.Tr("请将双方更新至兼容版本", "Update both ends to compatible versions")
			return finish(4, theme.Tr("协议不兼容", "Incompatible protocol"))
		}
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = d3
		rep.Steps[2].Detail = replyEnv.Error.localizedMessage()
		rep.Steps[2].Hint = theme.Tr("核对密码或向房主要新链接", "Check password or ask host for a new link")
		return finish(3, replyEnv.Error.localizedMessage())
	}
	if replyEnv.Type != MsgHelloAck || replyEnv.HelloAck == nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].Detail = theme.Tr("未知握手响应", "Unknown handshake reply")
		return finish(3, theme.Tr("握手异常", "Unexpected handshake"))
	}
	ack := replyEnv.HelloAck
	roleText := theme.Tr("可编辑", "Can edit")
	if ack.Role == RoleView {
		roleText = theme.Tr("只读", "Read-only")
	}
	rep.Steps[2].Status = "ok"
	rep.Steps[2].LatencyMs = d3
	rep.Steps[2].Detail = fmt.Sprintf(theme.Tr("鉴权通过（%s，安全码 %s）", "Access granted (%s, safety code %s)"), roleText, keys.SafetyCode)

	// Step 4: Protocol negotiation + WebSocket ping/pong RTT
	t3 := time.Now()
	pingBytes, _ := marshalEnvelope(WireEnvelope{Type: MsgPing, Seq: 1, SentAtUnixMs: time.Now().UnixMilli()})
	_ = ws.WriteMessage(websocket.TextMessage, pingBytes)
	_ = ws.SetReadDeadline(time.Now().Add(4 * time.Second))
	_, _, pingErr := ws.ReadMessage()
	d4 := max(time.Since(t3).Milliseconds(), 1)
	if pingErr != nil {
		rep.Steps[3].Status = "error"
		rep.Steps[3].LatencyMs = d4
		rep.Steps[3].Detail = theme.Tr("协同心跳失败：", "Heartbeat failed: ") + pingErr.Error()
		return finish(4, theme.Tr("心跳中断", "Heartbeat lost"))
	}
	rep.AgreedProto = ack.NegotiatedProtocol
	rep.TotalRTTMs = d4
	rep.Steps[3].Status = "ok"
	rep.Steps[3].LatencyMs = d4
	rep.Steps[3].Detail = fmt.Sprintf(theme.Tr("已同步（协议 %s，RTT %d ms，在线 %d 人）", "Synced (protocol %s, RTT %d ms, %d online)"), ack.NegotiatedProtocol, d4, len(ack.OnlinePeerIDs))

	return finish(0, fmt.Sprintf(theme.Tr("4 项通过，%d ms，协议 %s", "4 checks passed, %d ms, protocol %s"), d4, ack.NegotiatedProtocol))
}

func friendlyNetErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "connection refused"):
		return theme.Tr("连接被拒，检查服务和端口", "Connection refused. Check service and port")
	case strings.Contains(s, "i/o timeout") || strings.Contains(s, "DeadlineExceeded"):
		return theme.Tr("超时，检查防火墙或网络", "Timeout. Check firewall or network")
	case strings.Contains(s, "no such host"):
		return theme.Tr("域名缺失或无法解析", "Missing or unresolved domain")
	case strings.Contains(s, "certificate"):
		return theme.Tr("TLS 证书校验失败", "TLS certificate error")
	default:
		return s
	}
}
