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
			{Step: 1, Title: "域名与端口连通", Status: "running"},
			{Step: 2, Title: "协议版本兼容", Status: "pending"},
			{Step: 3, Title: "往返延迟测量", Status: "pending"},
		},
	}
	if base == "" {
		res.Steps[0].Status = "error"
		res.Steps[0].Detail = "服务器地址不能为空"
		res.Summary = "请输入有效服务器地址"
		return res
	}

	httpClient := &http.Client{Timeout: 5 * time.Second}
	t0 := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	if err != nil {
		res.Steps[0].Status = "error"
		res.Steps[0].Detail = "URL 格式错误：" + err.Error()
		res.Summary = res.Steps[0].Detail
		return res
	}
	resp, err := httpClient.Do(req)
	d1 := time.Since(t0).Milliseconds()
	if err != nil {
		res.Steps[0].Status = "error"
		res.Steps[0].LatencyMs = d1
		res.Steps[0].Detail = friendlyNetErr(err)
		res.Steps[0].Hint = "请确认服务器已启动且防火墙开放了对应端口"
		res.Summary = "无法连接服务器：" + res.Steps[0].Detail
		return res
	}
	var h HealthResponse
	decErr := json.NewDecoder(resp.Body).Decode(&h)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || decErr != nil || h.Status != "ok" {
		res.Steps[0].Status = "error"
		res.Steps[0].LatencyMs = d1
		res.Steps[0].Detail = fmt.Sprintf("/health 返回状态 %d（非正常协同节点）", resp.StatusCode)
		res.Summary = res.Steps[0].Detail
		return res
	}
	res.HealthOK = true
	res.ServerMode = h.Mode
	res.Steps[0].Status = "ok"
	res.Steps[0].LatencyMs = d1
	res.Steps[0].Detail = fmt.Sprintf("服务正常（%s · v%s）", base, h.Version)

	// Step 2: Protocol compatibility
	agreed, ok := NegotiateProtocol(ProtocolMinVersion, ProtocolMaxVersion, h.ProtocolMin, h.ProtocolMax)
	res.ServerProto = fmt.Sprintf("%s–%s", h.ProtocolMin, h.ProtocolMax)
	if !ok {
		res.Steps[1].Status = "error"
		res.Steps[1].Detail = fmt.Sprintf("协议版本不匹配（服务端 %s，本地 %s–%s）", res.ServerProto, ProtocolMinVersion, ProtocolMaxVersion)
		res.Steps[1].Hint = "请升级 Block 客户端或协同服务端"
		res.Summary = res.Steps[1].Detail
		return res
	}
	res.ProtoOK = true
	res.Steps[1].Status = "ok"
	res.Steps[1].Detail = fmt.Sprintf("协议兼容（协商版本 %s）", agreed)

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
	res.Steps[2].Detail = fmt.Sprintf("往返延迟 %d ms", res.LatencyMs)

	res.OK = true
	res.Summary = fmt.Sprintf("连接正常 · 延迟 %d ms · 协议 %s", res.LatencyMs, agreed)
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
			{Step: 1, Title: "地址解析", Status: "pending"},
			{Step: 2, Title: "端口与服务连通性", Status: "pending"},
			{Step: 3, Title: "房间密钥与权限校验", Status: "pending"},
			{Step: 4, Title: "协议版本与状态同步", Status: "pending"},
		},
	}
	finish := func(failedStep int, summary string) DiagnosticReport {
		rep.CompletedAt = time.Now()
		rep.FailedStep = failedStep
		rep.Passed = failedStep == 0
		rep.Summary = summary
		return rep
	}

	// Step 1: Parse URL + DNS resolve
	t0 := time.Now()
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		rep.Steps[0].Status = "error"
		rep.Steps[0].Detail = "服务器地址格式无法解析"
		rep.Steps[0].Hint = "请检查是否包含正确的 http://、https:// 或 IP:端口"
		return finish(1, "第 1 步失败：服务器地址格式无效")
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
		rep.Steps[0].Detail = "DNS 解析失败：" + dnsErr.Error()
		rep.Steps[0].Hint = "请确认域名拼写正确或当前设备已连接到对应局域网 / Tailscale"
		return finish(1, "第 1 步失败：域名无法解析")
	}
	resolvedIP := host
	if len(addrs) > 0 {
		resolvedIP = addrs[0]
	}
	rep.Steps[0].Status = "ok"
	rep.Steps[0].LatencyMs = d1
	rep.Steps[0].Detail = fmt.Sprintf("解析成功：%s:%s", resolvedIP, port)

	// Step 2: TCP reachability + HTTP /health
	t1 := time.Now()
	dialer := net.Dialer{Timeout: 4 * time.Second}
	rawConn, tcpErr := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if tcpErr != nil {
		rep.Steps[1].Status = "error"
		rep.Steps[1].LatencyMs = time.Since(t1).Milliseconds()
		rep.Steps[1].Detail = friendlyNetErr(tcpErr)
		rep.Steps[1].Hint = "请检查目标服务是否已启动，或检查本地防火墙/路由器端口放行情况"
		return finish(2, "第 2 步失败：端口不可达")
	}
	_ = rawConn.Close()

	httpClient := &http.Client{Timeout: 5 * time.Second}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	hResp, hErr := httpClient.Do(req)
	d2 := time.Since(t1).Milliseconds()
	if hErr != nil {
		rep.Steps[1].Status = "error"
		rep.Steps[1].LatencyMs = d2
		rep.Steps[1].Detail = "端口已通但健康检查失败：" + friendlyNetErr(hErr)
		rep.Steps[1].Hint = "请确认反向代理已正确转发至 Block 协同服务"
		return finish(2, "第 2 步失败：服务未响应健康检查")
	}
	var health HealthResponse
	decErr := json.NewDecoder(hResp.Body).Decode(&health)
	_ = hResp.Body.Close()
	if hResp.StatusCode != http.StatusOK || decErr != nil {
		rep.Steps[1].Status = "error"
		rep.Steps[1].LatencyMs = d2
		rep.Steps[1].Detail = fmt.Sprintf("HTTP %d（非 Block 协同节点响应）", hResp.StatusCode)
		return finish(2, "第 2 步失败：目标端口非协同服务")
	}
	rep.Steps[1].Status = "ok"
	rep.Steps[1].LatencyMs = d2
	rep.Steps[1].Detail = fmt.Sprintf("端口连通且服务在线（v%s · %s）", health.Version, health.Mode)

	// Step 3: Local key derivation + WebSocket handshake auth
	t2 := time.Now()
	if rep.RoomID == "" || strings.TrimSpace(target.Secret) == "" {
		rep.Steps[2].Status = "warn"
		rep.Steps[2].LatencyMs = time.Since(t2).Milliseconds()
		rep.Steps[2].Detail = "未提供房间 ID 或密码，跳过房间鉴权实测"
		rep.Steps[2].Hint = "填入完整房间 ID 与访问密码可校验编辑/只读权限与密码有效性"

		agreed, ok := NegotiateProtocol(ProtocolMinVersion, ProtocolMaxVersion, health.ProtocolMin, health.ProtocolMax)
		if !ok {
			rep.Steps[3].Status = "error"
			rep.Steps[3].Detail = fmt.Sprintf("协议版本不兼容（服务端 %s–%s）", health.ProtocolMin, health.ProtocolMax)
			return finish(4, "第 4 步失败：协同协议版本不兼容")
		}
		rep.AgreedProto = agreed
		rep.Steps[3].Status = "ok"
		rep.Steps[3].Detail = fmt.Sprintf("协议版本兼容（%s）", agreed)
		return finish(0, fmt.Sprintf("网络与协议正常（协商版本 %s）", agreed))
	}

	keys, kErr := DeriveRoomKeys(rep.RoomID, target.Secret)
	if kErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = time.Since(t2).Milliseconds()
		rep.Steps[2].Detail = kErr.Error()
		rep.Steps[2].Hint = "请检查邀请链接中的密码片段是否完整"
		return finish(3, "第 3 步失败：本地密钥派生失败")
	}

	wsURL, wsErr := ToWebSocketURL(base)
	if wsErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].Detail = wsErr.Error()
		return finish(3, "第 3 步失败：WebSocket 地址转换失败")
	}
	wsDialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	ws, _, dErr := wsDialer.DialContext(ctx, wsURL, nil)
	if dErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = time.Since(t2).Milliseconds()
		rep.Steps[2].Detail = "WebSocket 握手失败：" + friendlyNetErr(dErr)
		rep.Steps[2].Hint = "若使用 Nginx / Caddy 反向代理，请确认已配置 Upgrade 与 Connection 请求头"
		return finish(3, "第 3 步失败：WebSocket 无法建立")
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
		rep.Steps[2].Detail = "发送鉴权握手失败：" + err.Error()
		return finish(3, "第 3 步失败：发送握手包失败")
	}
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, replyRaw, err := ws.ReadMessage()
	d3 := time.Since(t2).Milliseconds()
	if err != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = d3
		rep.Steps[2].Detail = "等待房间鉴权响应超时：" + err.Error()
		return finish(3, "第 3 步失败：服务端未响应鉴权结果")
	}
	replyEnv, uErr := unmarshalEnvelope(replyRaw)
	if uErr != nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].Detail = "服务端响应格式损坏"
		return finish(3, "第 3 步失败：响应解码错误")
	}
	if replyEnv.Type == MsgError && replyEnv.Error != nil {
		if replyEnv.Error.Code == ErrCodeProtocolIncompatible {
			rep.Steps[2].Status = "ok"
			rep.Steps[2].LatencyMs = d3
			rep.Steps[2].Detail = "传输通路正常，已进入协议校验阶段"
			rep.Steps[3].Status = "error"
			rep.Steps[3].Detail = replyEnv.Error.Message
			rep.Steps[3].Hint = "请将两端 Block 升级至兼容版本"
			return finish(4, "第 4 步失败：协议版本不兼容")
		}
		rep.Steps[2].Status = "error"
		rep.Steps[2].LatencyMs = d3
		rep.Steps[2].Detail = replyEnv.Error.Message
		rep.Steps[2].Hint = "请向房主索取最新邀请链接或重新核对访问密码"
		return finish(3, "第 3 步失败："+replyEnv.Error.Message)
	}
	if replyEnv.Type != MsgHelloAck || replyEnv.HelloAck == nil {
		rep.Steps[2].Status = "error"
		rep.Steps[2].Detail = "未知的握手应答类型"
		return finish(3, "第 3 步失败：握手协议异常")
	}
	ack := replyEnv.HelloAck
	roleText := "可编辑"
	if ack.Role == RoleView {
		roleText = "只读访问"
	}
	rep.Steps[2].Status = "ok"
	rep.Steps[2].LatencyMs = d3
	rep.Steps[2].Detail = fmt.Sprintf("鉴权通过（%s · 安全码 %s）", roleText, keys.SafetyCode)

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
		rep.Steps[3].Detail = "协同状态心跳检测失败：" + pingErr.Error()
		return finish(4, "第 4 步失败：实时心跳测量中断")
	}
	rep.AgreedProto = ack.NegotiatedProtocol
	rep.TotalRTTMs = d4
	rep.Steps[3].Status = "ok"
	rep.Steps[3].LatencyMs = d4
	rep.Steps[3].Detail = fmt.Sprintf("同步就绪（协议 %s · 实时 RTT %d ms · 在线 %d 人）", ack.NegotiatedProtocol, d4, len(ack.OnlinePeerIDs))

	return finish(0, fmt.Sprintf("全部 4 项检测通过 · 延迟 %d ms · 协议 %s", d4, ack.NegotiatedProtocol))
}

func friendlyNetErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "connection refused"):
		return "目标端口拒绝连接（服务未运行或端口错误）"
	case strings.Contains(s, "i/o timeout") || strings.Contains(s, "DeadlineExceeded"):
		return "连接超时（防火墙拦截或网络不可达）"
	case strings.Contains(s, "no such host"):
		return "主机域名不存在或无法解析"
	case strings.Contains(s, "certificate"):
		return "TLS / HTTPS 证书校验失败"
	default:
		return s
	}
}
