package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"block/internal/collab"
	"block/internal/editor"
	"block/internal/files"
	"block/internal/updater"
	"github.com/egoist/mygo"
)

const (
	collabTabPlan1    = 0
	collabTabPlan2    = 1
	collabTabJoin     = 2
	collabTabDiag     = 3
	collabTabSecurity = 4
)

type workspaceCollab struct {
	w      *Workspace
	mgr    *collab.Manager
	states map[string]*noteSyncCursor // notePath -> local sync cursor
	mu     sync.Mutex

	ui collabUIState
}

type noteSyncCursor struct {
	lastPushedRev uint64
	suppressRev   uint64
	lastCursorAt  time.Time
	lastAnchor    int
	lastHead      int
}

type collabUIState struct {
	Open        bool
	ActiveTab   int
	Plan2Sub    int // 0=连接与管理, 1=部署向导
	DeployKind  int // 0=Docker, 1=二进制, 2=Compose
	AdminFilter int // 0=全部, 1=在线, 2=空闲

	DisplayName string
	RoleEdit    bool
	ShowCode    bool

	Plan2ServerURL string
	Plan2RoomID    string
	Plan2Passcode  string
	Plan2AdminTok  string
	Plan2RoleEdit  bool

	JoinLinkInput string
	JoinNickname  string
	JoinPasscode  string

	TunnelKind        int // 0=仅局域网, 1=Cloudflare, 2=Tailscale
	TunnelSessionOnly bool

	LANAutoDiscover bool
	E2EEEnabled     bool
	LocalSnapshot   bool
	AutoBackup      bool

	stateMu        sync.Mutex
	StatusNotice   string
	StatusIsError  bool
	BusyAction     string
	Speedtest      *collab.QuickServerTestResult
	DiagReport     *collab.DiagnosticReport
	AdminOverview  *collab.RelayOverview
	LastBackupPath string
}

func newWorkspaceCollab(w *Workspace) *workspaceCollab {
	wc := &workspaceCollab{
		w:      w,
		states: make(map[string]*noteSyncCursor),
	}
	wc.mgr = collab.NewManager(w.dataDir, updater.CurrentVersion(), collab.RoomClientCallbacks{
		OnRemoteMarkdown: func(notePath, roomID, md string) {
			wc.applyRemoteMarkdownOnMain(notePath, md)
		},
		OnStateChanged: func(notePath, roomID string) {
			wc.refreshSessionStateOnMain(notePath)
		},
		OnAwareness: func(notePath, roomID string) {
			wc.refreshAwarenessOnMain(notePath)
		},
		OnNotification: func(message, tone string) {
			wc.setUIStatus(message, tone == "error" || tone == "warning")
		},
	})
	cfg := wc.mgr.Config()
	wc.ui.DisplayName = firstNonEmpty(cfg.Nickname, "协作者")
	wc.ui.JoinNickname = wc.ui.DisplayName
	wc.ui.RoleEdit = true
	wc.ui.Plan2RoleEdit = true
	wc.ui.TunnelSessionOnly = cfg.SessionOnlyTun
	wc.ui.LANAutoDiscover = cfg.LANAutoDiscover
	wc.ui.E2EEEnabled = cfg.E2EEEnabled
	wc.ui.LocalSnapshot = cfg.LocalSnapshot
	wc.ui.AutoBackup = cfg.AutoBackup
	if len(cfg.SavedServers) > 0 {
		wc.ui.Plan2ServerURL = cfg.SavedServers[0].URL
		wc.ui.Plan2RoomID = cfg.SavedServers[0].LastRoomID
		wc.ui.Plan2Passcode = cfg.SavedServers[0].Passcode
		wc.ui.Plan2AdminTok = cfg.SavedServers[0].AdminToken
	}
	return wc
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (wc *workspaceCollab) Shutdown() {
	if wc != nil && wc.mgr != nil {
		wc.mgr.Shutdown()
	}
}

func (wc *workspaceCollab) setUIStatus(msg string, isErr bool) {
	wc.ui.stateMu.Lock()
	wc.ui.StatusNotice = msg
	wc.ui.StatusIsError = isErr
	wc.ui.stateMu.Unlock()
	wc.w.RequestRedraw()
}

func (wc *workspaceCollab) setUIBusy(label string) {
	wc.ui.stateMu.Lock()
	wc.ui.BusyAction = label
	wc.ui.stateMu.Unlock()
	wc.w.RequestRedraw()
}

func (wc *workspaceCollab) cursorFor(notePath string) *noteSyncCursor {
	clean := filepath.Clean(notePath)
	wc.mu.Lock()
	defer wc.mu.Unlock()
	cur, ok := wc.states[clean]
	if !ok {
		cur = &noteSyncCursor{lastAnchor: -1, lastHead: -1}
		wc.states[clean] = cur
	}
	return cur
}

func (wc *workspaceCollab) runUI(fn func()) {
	if fn == nil || !mygo.App.IsReady() {
		return
	}
	go mygo.RunOnMain(fn)
}

func (wc *workspaceCollab) applyRemoteMarkdownOnMain(notePath, md string) {
	if strings.TrimSpace(notePath) == "" {
		return
	}
	clean := filepath.Clean(notePath)
	wc.runUI(func() {
		rc := wc.mgr.ClientForNote(clean)
		if rc == nil {
			return
		}
		sess := wc.w.SessionFor(clean)
		if sess == nil {
			return
		}
		doc := wc.w.codec.Parse(md)
		diskText := ""
		if rawDisk, err := os.ReadFile(clean); err == nil {
			diskText = string(rawDisk)
		}
		sess.ApplyCollabRemoteDoc(doc, diskText)
		cur := wc.cursorFor(clean)
		rev := sess.DocRev()
		cur.lastPushedRev = rev
		cur.suppressRev = rev
		wc.w.RequestRedraw()
	})
}

func (wc *workspaceCollab) refreshSessionStateOnMain(notePath string) {
	wc.runUI(func() {
		if strings.TrimSpace(notePath) != "" {
			clean := filepath.Clean(notePath)
			if sess := wc.w.SessionFor(clean); sess != nil {
				if rc := wc.mgr.ClientForNote(clean); rc != nil {
					snap := rc.Snapshot()
					sess.SetCollabReadOnly(snap.Role == collab.RoleView)
				} else {
					sess.ClearCollabState()
				}
			}
		}
		wc.w.RequestRedraw()
	})
}

func (wc *workspaceCollab) refreshAwarenessOnMain(notePath string) {
	if strings.TrimSpace(notePath) == "" {
		return
	}
	clean := filepath.Clean(notePath)
	wc.runUI(func() {
		sess := wc.w.SessionFor(clean)
		rc := wc.mgr.ClientForNote(clean)
		if sess == nil || rc == nil {
			return
		}
		snap := rc.Snapshot()
		overlays := make([]editor.CollabPeerOverlay, 0, len(snap.Peers))
		for _, p := range snap.Peers {
			if p.IsSelf {
				continue
			}
			head := p.GlobalOffset
			anchor := p.GlobalAnchorOffset
			if anchor < 0 {
				anchor = head
			}
			overlays = append(overlays, editor.CollabPeerOverlay{
				ClientID: p.PeerID,
				Name:     p.Name,
				ColorHex: p.ColorHex,
				Anchor:   anchor,
				Head:     head,
				ReadOnly: p.Role == collab.RoleView,
				LastSeen: p.LastSeen,
			})
		}
		sess.SetCollabPeers(overlays)
		wc.w.RequestRedraw()
	})
}

func (wc *workspaceCollab) selectedTunnelKind() collab.TunnelKind {
	switch wc.ui.TunnelKind {
	case 1:
		return collab.TunnelCloudflare
	case 2:
		return collab.TunnelTailscale
	default:
		return collab.TunnelNone
	}
}

func (wc *workspaceCollab) syncConfigFlags() {
	wc.mgr.UpdateConfig(func(c *collab.ClientConfig) {
		if nick := strings.TrimSpace(wc.ui.DisplayName); nick != "" {
			c.Nickname = nick
		}
		c.LANAutoDiscover = wc.ui.LANAutoDiscover
		c.E2EEEnabled = wc.ui.E2EEEnabled
		c.LocalSnapshot = wc.ui.LocalSnapshot
		c.SessionOnlyTun = wc.ui.TunnelSessionOnly
		c.AutoBackup = wc.ui.AutoBackup
	})
}

// StartPlan1Share enables Plan 1 built-in host server sharing on notePath.
func (wc *workspaceCollab) StartPlan1Share(notePath string) {
	if wc == nil || strings.TrimSpace(notePath) == "" {
		wc.setUIStatus("请先打开一篇笔记再开启共享", true)
		return
	}
	clean := filepath.Clean(notePath)
	sess := wc.w.SessionFor(clean)
	if sess == nil {
		wc.setUIStatus("当前标签不是可协同的 Markdown 笔记", true)
		return
	}
	wc.syncConfigFlags()
	cur := wc.cursorFor(clean)
	cur.lastPushedRev = sess.DocRev()
	initialMD := sess.Markdown()
	noteTitle := files.DisplayName(filepath.Base(clean))

	wc.setUIBusy("正在开启本机协同共享...")
	go func() {
		defer wc.setUIBusy("")
		if _, err := wc.mgr.StartPlan1Host(clean, noteTitle, initialMD, ""); err != nil {
			wc.setUIStatus("开启共享失败："+err.Error(), true)
			return
		}
		if kind := wc.selectedTunnelKind(); kind != collab.TunnelNone {
			if err := wc.mgr.StartTunnel(kind); err != nil {
				wc.setUIStatus("已开启局域网共享（公网隧道提示："+err.Error()+"）", true)
				return
			}
		}
		wc.setUIStatus("已开启本机共享，可复制邀请链接分享给协作者", false)
	}()
}

// StopShare stops collaboration on the active note.
func (wc *workspaceCollab) StopShare(notePath string) {
	if wc == nil || strings.TrimSpace(notePath) == "" {
		return
	}
	clean := filepath.Clean(notePath)
	wc.mgr.StopNoteCollab(clean)
	if sess := wc.w.SessionFor(clean); sess != nil {
		sess.ClearCollabState()
	}
	wc.setUIStatus("已停止当前笔记的实时协同", false)
}

// ToggleTunnel starts or stops the selected external tunnel for Plan 1.
func (wc *workspaceCollab) ToggleTunnel() {
	wc.syncConfigFlags()
	kind := wc.selectedTunnelKind()
	_, running, _, _ := wc.mgr.TunnelManager().ActiveInfo()
	if running || kind == collab.TunnelNone {
		wc.mgr.StopTunnel()
		wc.setUIStatus("已停止公网隧道，仅保留局域网地址", false)
		return
	}
	wc.setUIBusy("正在启动外部隧道...")
	go func() {
		defer wc.setUIBusy("")
		if err := wc.mgr.StartTunnel(kind); err != nil {
			wc.setUIStatus(err.Error(), true)
			return
		}
		_, _, pubURL, _ := wc.mgr.TunnelManager().ActiveInfo()
		wc.setUIStatus("外部隧道已连接："+pubURL, false)
	}()
}

// RegenerateHostPasscode rotates room passcode & kicks existing invite tokens immediately.
func (wc *workspaceCollab) RegenerateHostPasscode(notePath string) {
	rc := wc.mgr.ClientForNote(notePath)
	if rc == nil {
		wc.setUIStatus("当前笔记尚未开启协同", true)
		return
	}
	nextSecret := collab.GeneratePasscode()
	wc.setUIBusy("正在重置访问密码并吊销旧链接...")
	go func() {
		defer wc.setUIBusy("")
		if _, err := rc.RotatePasscode(nextSecret); err != nil {
			wc.setUIStatus("重置密码失败："+err.Error(), true)
			return
		}
		wc.setUIStatus("访问密码已重置，旧邀请链接已立即失效", false)
	}()
}

// ConnectPlan2 connects or creates a room on a standalone Plan 2 server.
func (wc *workspaceCollab) ConnectPlan2(notePath string, createNew bool) {
	serverURL := strings.TrimSpace(wc.ui.Plan2ServerURL)
	if serverURL == "" {
		wc.setUIStatus("请填写自建服务器地址", true)
		return
	}
	roomID := strings.TrimSpace(wc.ui.Plan2RoomID)
	secret := strings.TrimSpace(wc.ui.Plan2Passcode)
	if !createNew && (roomID == "" || secret == "") {
		wc.setUIStatus("加入已有房间需填写房间 ID 与访问密码", true)
		return
	}
	if roomID == "" {
		roomID = collab.GenerateRoomID()
		wc.ui.Plan2RoomID = roomID
	}
	if secret == "" {
		secret = collab.GeneratePasscode()
		wc.ui.Plan2Passcode = secret
	}
	wc.syncConfigFlags()
	wc.mgr.UpdateConfig(func(c *collab.ClientConfig) {
		norm := collab.NormalizeHTTPBaseURL(serverURL)
		for i := range c.SavedServers {
			if collab.NormalizeHTTPBaseURL(c.SavedServers[i].URL) == norm {
				c.SavedServers[i].AdminToken = strings.TrimSpace(wc.ui.Plan2AdminTok)
				c.SavedServers[i].LastRoomID = roomID
				return
			}
		}
		c.SavedServers = append(c.SavedServers, collab.ServerProfile{
			ID:         fmt.Sprintf("srv-%d", time.Now().UnixMilli()),
			Name:       norm,
			URL:        norm,
			AdminToken: strings.TrimSpace(wc.ui.Plan2AdminTok),
			LastRoomID: roomID,
		})
	})

	targetPath := strings.TrimSpace(notePath)
	initialMD := ""
	if createNew && targetPath != "" {
		if sess := wc.w.SessionFor(targetPath); sess != nil {
			initialMD = sess.Markdown()
			cur := wc.cursorFor(targetPath)
			cur.lastPushedRev = sess.DocRev()
		}
	}
	if targetPath == "" || (!createNew && strings.TrimSpace(initialMD) == "") {
		targetPath = wc.ensureMirrorNotePath(roomID)
	}
	noteTitle := files.DisplayName(filepath.Base(targetPath))
	wc.setUIBusy("正在连接自建协同服务器...")
	go func() {
		defer wc.setUIBusy("")
		rc, err := wc.mgr.ConnectPlan2(targetPath, noteTitle, serverURL, roomID, secret, initialMD, createNew)
		if err != nil {
			wc.setUIStatus("连接失败："+err.Error(), true)
			return
		}
		if !wc.ui.Plan2RoleEdit {
			wc.refreshSessionStateOnMain(targetPath)
		}
		_ = rc
		wc.setUIStatus("已连接自建房间："+roomID, false)
	}()
}

// JoinFromInviteLink parses block://collab?...#key=... and joins cleanly.
func (wc *workspaceCollab) JoinFromInviteLink(rawLink string) {
	link, err := collab.ParseCollabURL(rawLink)
	if err != nil {
		wc.setUIStatus(err.Error(), true)
		return
	}
	nick := firstNonEmpty(wc.ui.JoinNickname, wc.ui.DisplayName, wc.mgr.Config().Nickname)
	override := strings.TrimSpace(wc.ui.JoinPasscode)
	targetPath := wc.ensureMirrorNotePath(link.RoomID)
	noteTitle := firstNonEmpty(link.NoteTitle, files.DisplayName(filepath.Base(targetPath)))

	wc.setUIBusy("正在加入零知识协同房间...")
	go func() {
		defer wc.setUIBusy("")
		rc, jErr := wc.mgr.JoinInviteLink(targetPath, noteTitle, link, override, nick)
		if jErr != nil {
			wc.setUIStatus("加入失败："+jErr.Error(), true)
			return
		}
		wc.refreshSessionStateOnMain(targetPath)
		_ = rc
		wc.setUIStatus("已加入房间："+link.RoomID, false)
	}()
}

func (wc *workspaceCollab) ensureMirrorNotePath(roomID string) string {
	dir := filepath.Join(wc.w.dataDir, "collab-notes")
	_ = os.MkdirAll(dir, 0o755)
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, roomID)
	if safe == "" {
		safe = "room"
	}
	target := filepath.Join(dir, safe+".md")
	if _, err := os.Stat(target); os.IsNotExist(err) {
		_ = os.WriteFile(target, []byte("# 协同笔记 "+safe+"\n\n正在同步文档内容...\n"), 0o644)
	}
	_ = wc.w.OpenDeepLinkedFile(target)
	return target
}

// RunPlan2Speedtest runs the 3-step live server test against Plan2ServerURL.
func (wc *workspaceCollab) RunPlan2Speedtest() {
	urlStr := strings.TrimSpace(wc.ui.Plan2ServerURL)
	if urlStr == "" {
		wc.setUIStatus("请填写自建服务器地址", true)
		return
	}
	wc.setUIBusy("正在测试服务器连通性...")
	go func() {
		defer wc.setUIBusy("")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res := collab.TestServerQuick(ctx, urlStr)
		wc.ui.stateMu.Lock()
		wc.ui.Speedtest = &res
		wc.ui.stateMu.Unlock()
		wc.setUIStatus(res.Summary, !res.OK)
	}()
}

// RefreshAdminOverview queries /api/admin/overview for Plan 2 server monitoring.
func (wc *workspaceCollab) RefreshAdminOverview() {
	baseURL := strings.TrimSpace(wc.ui.Plan2ServerURL)
	token := strings.TrimSpace(wc.ui.Plan2AdminTok)
	if baseURL == "" {
		hs := wc.mgr.HostStatus(wc.selectedTunnelKind())
		if hs.Running {
			baseURL = hs.LocalURL
		}
	}
	if baseURL == "" {
		wc.setUIStatus("请填写服务器地址或先启动本机共享", true)
		return
	}
	wc.setUIBusy("正在读取服务器密文监控...")
	go func() {
		defer wc.setUIBusy("")
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		ov, err := wc.mgr.FetchAdminOverview(ctx, baseURL, token)
		if err != nil {
			wc.setUIStatus(err.Error(), true)
			return
		}
		wc.ui.stateMu.Lock()
		wc.ui.AdminOverview = &ov
		wc.ui.stateMu.Unlock()
		wc.setUIStatus(fmt.Sprintf("已加载中继概览：%d 在线连接 · %d 个加密房间", ov.ActiveConns, ov.RoomCount), false)
	}()
}

// CleanupAdminSnapshots triggers idle ciphertext snapshot cleanup.
func (wc *workspaceCollab) CleanupAdminSnapshots() {
	baseURL := strings.TrimSpace(wc.ui.Plan2ServerURL)
	token := strings.TrimSpace(wc.ui.Plan2AdminTok)
	if baseURL == "" {
		hs := wc.mgr.HostStatus(wc.selectedTunnelKind())
		if hs.Running {
			baseURL = hs.LocalURL
		}
	}
	if baseURL == "" {
		return
	}
	wc.setUIBusy("正在清理过期快照...")
	go func() {
		defer wc.setUIBusy("")
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		removed, freed, err := wc.mgr.TriggerSnapshotCleanup(ctx, baseURL, token)
		if err != nil {
			wc.setUIStatus(err.Error(), true)
			return
		}
		if ov, oErr := wc.mgr.FetchAdminOverview(ctx, baseURL, token); oErr == nil {
			wc.ui.stateMu.Lock()
			wc.ui.AdminOverview = &ov
			wc.ui.stateMu.Unlock()
		}
		wc.setUIStatus(fmt.Sprintf("已清理 %d 个过期房间，释放 %s", removed, formatBytesShort(freed)), false)
	}()
}

// ExportEncryptedBackup saves /api/admin/backup (.tar.gz) to user-selected path.
func (wc *workspaceCollab) ExportEncryptedBackup() {
	baseURL := strings.TrimSpace(wc.ui.Plan2ServerURL)
	token := strings.TrimSpace(wc.ui.Plan2AdminTok)
	if baseURL == "" {
		hs := wc.mgr.HostStatus(wc.selectedTunnelKind())
		if hs.Running {
			baseURL = hs.LocalURL
		}
	}
	if baseURL == "" {
		wc.setUIStatus("请先连接或启动协同服务器", true)
		return
	}
	defaultName := fmt.Sprintf("block-collab-backup-%s.tar.gz", time.Now().Format("20060102-1504"))
	go func() {
		dstPath, err := files.SaveDialog(wc.w.Window(), mygo.SaveDialogOptions{
			Title:       "导出加密密文备份",
			DefaultPath: defaultName,
		})
		if err != nil || strings.TrimSpace(dstPath) == "" {
			return
		}
		wc.setUIBusy("正在导出加密备份包...")
		defer wc.setUIBusy("")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		written, err := wc.mgr.DownloadEncryptedBackup(ctx, baseURL, token, dstPath)
		if err != nil {
			wc.setUIStatus("导出备份失败："+err.Error(), true)
			return
		}
		wc.ui.stateMu.Lock()
		wc.ui.LastBackupPath = dstPath
		wc.ui.stateMu.Unlock()
		wc.setUIStatus(fmt.Sprintf("已导出密文备份 %s (%s)", filepath.Base(dstPath), formatBytesShort(written)), false)
	}()
}

// RunDiagnostics probes DNS -> TCP/Health -> Auth/E2EE -> Protocol/Sync RTT.
func (wc *workspaceCollab) RunDiagnostics(activeTab string) {
	rc := wc.mgr.ClientForNote(activeTab)
	target := collab.DiagnosticTarget{
		ServerURL: strings.TrimSpace(wc.ui.Plan2ServerURL),
		RoomID:    strings.TrimSpace(wc.ui.Plan2RoomID),
		Secret:    strings.TrimSpace(wc.ui.Plan2Passcode),
	}
	if rc != nil {
		snap := rc.Snapshot()
		target.ServerURL = snap.ServerURL
		target.RoomID = snap.RoomID
		target.Secret = snap.Secret
	} else if target.ServerURL == "" {
		hs := wc.mgr.HostStatus(wc.selectedTunnelKind())
		if hs.Running {
			target.ServerURL = hs.LocalURL
		}
	}
	if target.ServerURL == "" {
		wc.setUIStatus("请先启动协同或填写服务器地址后再运行诊断", true)
		return
	}
	wc.setUIBusy("正在执行 4 步网络诊断...")
	go func() {
		defer wc.setUIBusy("")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		rep := collab.RunDiagnostics(ctx, target)
		wc.ui.stateMu.Lock()
		wc.ui.DiagReport = &rep
		wc.ui.stateMu.Unlock()
		wc.setUIStatus(rep.Summary, !rep.Passed)
	}()
}

func formatBytesShort(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// Workspace public integration hooks --------------------------------------------------------

func (w *Workspace) ensureCollab() *workspaceCollab {
	if w.collab == nil {
		w.collab = newWorkspaceCollab(w)
	}
	return w.collab
}

// OpenCollabHub opens the collaboration overlay at the given tab (0..4, or -1 to keep active tab).
func (w *Workspace) OpenCollabHub(tab int) {
	wc := w.ensureCollab()
	if tab >= 0 && tab <= collabTabSecurity {
		wc.ui.ActiveTab = tab
	}
	wc.ui.Open = true
	w.RequestRedraw()
}

// OpenCollabInviteURL handles block://collab?...#key=...&role=... deep links.
func (w *Workspace) OpenCollabInviteURL(rawURL string) {
	wc := w.ensureCollab()
	raw := strings.TrimSpace(rawURL)
	if u, err := url.Parse(raw); err == nil && (u.Scheme == "block" || u.Scheme == "blockmd") && u.Host == "collab" {
		wc.ui.JoinLinkInput = raw
		if link, pErr := collab.ParseCollabURL(raw); pErr == nil {
			wc.ui.JoinPasscode = link.Secret
			wc.ui.ActiveTab = collabTabJoin
			wc.ui.Open = true
			wc.setUIStatus("已解析邀请链接，确认昵称后即可加入协同", false)
		} else {
			wc.ui.ActiveTab = collabTabJoin
			wc.ui.Open = true
			wc.setUIStatus(pErr.Error(), true)
		}
	}
}

// HasActiveCollab reports whether notePath is currently participating in live collaboration.
func (w *Workspace) HasActiveCollab(notePath string) bool {
	if w == nil || w.collab == nil || w.collab.mgr == nil || strings.TrimSpace(notePath) == "" {
		return false
	}
	return w.collab.mgr.ClientForNote(notePath) != nil
}

// ForkAndMergeCollabDisk reconciles external disk edits using the last synced CRDT snapshot S0.
func (w *Workspace) ForkAndMergeCollabDisk(notePath, diskMarkdown string) (string, error) {
	if w == nil || w.collab == nil || w.collab.mgr == nil {
		return "", fmt.Errorf("当前未开启实时协同")
	}
	rc := w.collab.mgr.ClientForNote(notePath)
	if rc == nil {
		return "", fmt.Errorf("当前笔记未绑定协同会话")
	}
	merged, _, err := rc.ForkAndMergeDisk(diskMarkdown)
	return merged, err
}

// NotifyCollabDiskSaved updates S0 disk baseline after Workspace writes the note to disk.
func (w *Workspace) NotifyCollabDiskSaved(notePath string) {
	if w == nil || w.collab == nil || w.collab.mgr == nil || strings.TrimSpace(notePath) == "" {
		return
	}
	if rc := w.collab.mgr.ClientForNote(notePath); rc != nil {
		rc.MarkDiskSaved()
	}
}

// syncCollabFrame pushes local incremental Markdown changes & throttled cursor awareness.
func (w *Workspace) syncCollabFrame(sess *editor.Session, notePath string) {
	if w == nil || w.collab == nil || sess == nil || strings.TrimSpace(notePath) == "" {
		return
	}
	rc := w.collab.mgr.ClientForNote(notePath)
	if rc == nil {
		return
	}
	snap := rc.Snapshot()
	isRO := snap.Role == collab.RoleView
	sess.SetCollabReadOnly(isRO)

	cur := w.collab.cursorFor(notePath)
	rev := sess.DocRev()
	if rev != cur.lastPushedRev {
		cur.lastPushedRev = rev
		if !isRO && rev != cur.suppressRev {
			md := sess.Markdown()
			go func() {
				rc.PushLocalMarkdown(md)
			}()
		}
	}
	if blk, fOff, aIdx, aOff, u16H, u16A, ok := sess.CollabSelectionInfo(); ok {
		now := time.Now()
		if (u16A != cur.lastAnchor || u16H != cur.lastHead) && now.Sub(cur.lastCursorAt) >= 80*time.Millisecond {
			cur.lastAnchor = u16A
			cur.lastHead = u16H
			cur.lastCursorAt = now
			go func() {
				rc.SendAwareness(blk, fOff, aIdx, aOff, u16H, u16A)
			}()
		}
	}
}

type collabTitlebarSummary struct {
	Active      bool
	OnlineCount int
	StatusText  string
	Phase       collab.ConnectionPhase
	ReadOnly    bool
	Peers       []collab.PeerCursor
}

func (w *Workspace) collabSummaryForTitlebar(activeTab string) collabTitlebarSummary {
	if w == nil || w.collab == nil || w.collab.mgr == nil || strings.TrimSpace(activeTab) == "" {
		return collabTitlebarSummary{}
	}
	rc := w.collab.mgr.ClientForNote(activeTab)
	if rc == nil {
		return collabTitlebarSummary{}
	}
	snap := rc.Snapshot()
	label := "协同中"
	switch {
	case snap.HostOffline || snap.Phase == collab.PhaseHostOffline:
		label = "房主离线"
	case snap.Phase == collab.PhaseReconnecting:
		label = "重连中"
	case snap.Phase == collab.PhaseReconnectStop:
		label = "重连已停"
	case snap.Phase == collab.PhaseIncompatible:
		label = "协议不兼容"
	case snap.Phase == collab.PhaseRevoked:
		label = "口令失效"
	case snap.Role == collab.RoleView:
		label = "只读协同"
	case len(snap.Peers) > 1:
		label = fmt.Sprintf("%d 人协同", len(snap.Peers))
	}
	return collabTitlebarSummary{
		Active:      true,
		OnlineCount: len(snap.Peers),
		StatusText:  label,
		Phase:       snap.Phase,
		ReadOnly:    snap.Role == collab.RoleView,
		Peers:       snap.Peers,
	}
}

// ShutdownCollab stops any active embedded Plan 1 relay/tunnel resources.
func (w *Workspace) ShutdownCollab() {
	if w != nil && w.collab != nil {
		w.collab.Shutdown()
	}
}

// SeedCollabPreview populates realistic state for offline screenshot verification scenes.
func (w *Workspace) SeedCollabPreview(scene string) {
	if w == nil {
		return
	}
	wc := w.ensureCollab()
	activeTab := w.ActiveNotePath()
	sess := w.ActiveSession()
	initialMD := ""
	if sess != nil {
		initialMD = sess.Markdown()
	}
	_, _ = wc.mgr.StartPlan1Host(activeTab, files.DisplayName(filepath.Base(activeTab)), initialMD, "BLK-8492")
	time.Sleep(80 * time.Millisecond)

	// Seed two remote peer cursors/selections directly into editor overlay & awareness.
	if sess != nil {
		sess.SetCollabPeers([]editor.CollabPeerOverlay{
			{
				ClientID: "peer-chenmo",
				Name:     "陈墨",
				ColorHex: "#0B749E",
				Anchor:   27,
				Head:     44,
				ReadOnly: false,
				LastSeen: time.Now(),
			},
			{
				ClientID: "peer-linxi",
				Name:     "林夕",
				ColorHex: "#C26D2D",
				Anchor:   64,
				Head:     64,
				ReadOnly: true,
				LastSeen: time.Now(),
			},
		})
	}

	wc.ui.DisplayName = "主创端"
	wc.ui.ShowCode = true
	wc.ui.Plan2ServerURL = "https://relay.example.com"
	wc.ui.Plan2RoomID = "room-ocean-92"
	wc.ui.Plan2Passcode = "BLK-8492"
	wc.ui.Plan2AdminTok = "adm_demo_token_8842"
	wc.ui.JoinNickname = "林夕"
	wc.ui.JoinLinkInput = "block://collab?server=https%3A%2F%2Frelay.example.com&room=room-ocean-92&name=Ocean+Paper#key=BLK-8492&role=edit"
	wc.ui.JoinPasscode = "BLK-8492"

	wc.ui.stateMu.Lock()
	wc.ui.Speedtest = &collab.QuickServerTestResult{
		OK:          true,
		HealthOK:    true,
		ProtoOK:     true,
		LatencyMs:   18,
		ServerProto: "1.2",
		ServerMode:  "standalone",
		Summary:     "连接正常 · 延迟 18 ms · 协议 1.2",
		Steps: []collab.DiagnosticStepResult{
			{Step: 1, Title: "域名与端口连通", Status: "ok", LatencyMs: 9, Detail: "服务正常（https://relay.example.com · v1.0.950）"},
			{Step: 2, Title: "协议版本兼容", Status: "ok", Detail: "协议兼容（协商版本 1.2）"},
			{Step: 3, Title: "往返延迟测量", Status: "ok", LatencyMs: 18, Detail: "往返延迟 18 ms"},
		},
	}
	wc.ui.AdminOverview = &collab.RelayOverview{
		ServerURL:   "https://relay.example.com",
		UptimeSec:   43210,
		ProtocolMin: collab.ProtocolMinVersion,
		ProtocolMax: collab.ProtocolMaxVersion,
		ActiveConns: 5,
		RoomCount:   3,
		TotalBytes:  48120,
		BackupDir:   "/data/backups",
		AutoBackup:  true,
		Rooms: []collab.RoomSummary{
			{RoomID: "room-ocean-92", NoteTitleHint: "Ocean Paper 设计基线", OnlineCount: 3, CipherBytes: 18420, UpdateCount: 42, KeyEpoch: 2, Active: true, UpdatedAt: time.Now().Add(-2 * time.Minute)},
			{RoomID: "room-roadmap-14", NoteTitleHint: "Q4 产品路线图", OnlineCount: 2, CipherBytes: 21400, UpdateCount: 68, KeyEpoch: 1, Active: true, UpdatedAt: time.Now().Add(-15 * time.Minute)},
			{RoomID: "room-archive-07", NoteTitleHint: "会议纪要归档", OnlineCount: 0, CipherBytes: 8300, UpdateCount: 19, KeyEpoch: 1, Active: false, UpdatedAt: time.Now().Add(-6 * time.Hour)},
		},
	}
	wc.ui.DiagReport = &collab.DiagnosticReport{
		StartedAt:   time.Now().Add(-200 * time.Millisecond),
		CompletedAt: time.Now(),
		ServerURL:   "http://127.0.0.1:4290",
		RoomID:      "room-ocean-92",
		AgreedProto: "1.2",
		Passed:      true,
		Summary:     "4 项检查全部通过 · 当前处于端到端加密实时协同（版本 1.2）",
		Steps: []collab.DiagnosticStepResult{
			{Step: 1, Title: "地址解析", Status: "ok", LatencyMs: 2, Detail: "本地直连 IPv4 地址 127.0.0.1:4290"},
			{Step: 2, Title: "端口与服务连通性", Status: "ok", LatencyMs: 5, Detail: "端口连通且服务在线（v1.0.950 · embedded）"},
			{Step: 3, Title: "房间密钥与权限校验", Status: "ok", LatencyMs: 8, Detail: "PBKDF2 派生与编辑权限握手通过（Epoch 1）"},
			{Step: 4, Title: "协议版本与状态同步", Status: "ok", LatencyMs: 4, Detail: "协议协商 1.2 · Yjs 增量与加密校验一致"},
		},
	}
	wc.ui.stateMu.Unlock()

	switch scene {
	case "collab":
		wc.ui.Open = false
	case "collab-plan1":
		wc.ui.ActiveTab = collabTabPlan1
		wc.ui.Open = true
	case "collab-plan2":
		wc.ui.ActiveTab = collabTabPlan2
		wc.ui.Open = true
	case "collab-join":
		wc.ui.ActiveTab = collabTabJoin
		wc.ui.Open = true
	case "collab-diag":
		wc.ui.ActiveTab = collabTabDiag
		wc.ui.Open = true
	case "collab-security":
		wc.ui.ActiveTab = collabTabSecurity
		wc.ui.Open = true
	}
	w.RequestRedraw()
}
