package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"block/internal/blockview"
	"block/internal/collab"
	"block/internal/editor"
	"block/internal/files"
	"block/internal/theme"
	"block/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// Only the UI thread touches notes, panels and editor sessions. Transport callbacks
// mark the latest document/presence dirty, so an old room cannot overwrite a new one.
type workspaceCollab struct {
	w                 *Workspace
	mgr               *collab.Manager
	notes             map[string]*collabNote
	remote, awareness sync.Map
	panelPath         string
	copiedUntil       time.Time
	problem           string
	invite            *collab.CollabLink
	code              inviteCode
	settings          *collabSettings
	returnTo          string
}

type collabNote struct {
	client                 *collab.RoomClient
	session                *editor.Session
	lastPushedRev          uint64
	lastCursorAt           time.Time
	lastAnchor, lastHead   int
	copyOnConnect, joining bool
	phase                  collab.ConnectionPhase
	guestDecorators        []editor.BlockDecorator
	nextCatalog            time.Time
	catalogJSON            string
}

type collabSettings struct {
	public, checking bool
	server, problem  string
	cancel           context.CancelFunc
}

func (w *Workspace) ensureCollab() *workspaceCollab {
	if w.collab == nil {
		wc := &workspaceCollab{w: w, notes: make(map[string]*collabNote)}
		wc.mgr = collab.NewManager(w.dataDir, updater.CurrentVersion(), collab.RoomClientCallbacks{
			OnRemoteMarkdown: func(_, room, _ string) { wc.remote.Store(room, true); w.RequestRedraw() },
			OnAwareness:      func(_, room string) { wc.awareness.Store(room, true); w.RequestRedraw() },
			OnStateChanged:   func(_, _ string) { w.RequestRedraw() },
		})
		w.collab = wc
	}
	return w.collab
}

func (wc *workspaceCollab) show(path string) {
	wc.panelPath = path
	wc.code = inviteCode{}
	wc.copiedUntil = time.Time{}
	wc.problem = ""
	wc.w.RequestRedraw()
}

func (w *Workspace) toggleCollab(path string) {
	wc := w.ensureCollab()
	if wc.panelPath == path {
		wc.show("")
		return
	}
	wc.show(path)
	if wc.notes[path] == nil {
		wc.start(path)
	}
}

func (wc *workspaceCollab) start(path string) {
	w := wc.w
	w.mu.RLock()
	sess := w.sessions[path]
	unsupported := w.virtualPreview[path] || w.draftTabs[path]
	w.mu.RUnlock()
	if sess == nil || unsupported || isDraftTabPath(path) {
		wc.problem = theme.Tr("请先打开一篇已保存的笔记。", "Open a saved note first.")
		return
	}
	if w.noteSourceActive(path) {
		w.syncNoteSourceBuffer()
	}
	wc.problem = ""
	rc, err := wc.mgr.StartShare(path, files.DisplayName(filepath.Base(path)), sess.Markdown())
	if err != nil {
		wc.problem = err.Error()
		w.RequestRedraw()
		return
	}
	wc.provideBlocks(rc, sess)
	wc.notes[path] = &collabNote{client: rc, session: sess, lastPushedRev: sess.DocRev(), copyOnConnect: true, lastHead: -1, lastAnchor: -1}
	w.RequestRedraw()
}

func (wc *workspaceCollab) copyInvite(path string, rc *collab.RoomClient) {
	wc.copiedUntil = time.Time{}
	wc.problem = ""
	link := wc.mgr.BuildInviteURL(rc, collab.RoleEdit)
	if wc.panelPath == path {
		wc.code.set(link)
	}
	if link == "" {
		wc.problem = theme.Tr("暂时无法生成链接，请检查网络后重试。", "Check your connection and try again.")
	} else if err := mygo.Clipboard.Write(transfer.TextData(link)); err != nil {
		wc.problem = theme.Tr("协同已开启，链接复制失败，请再试一次。", "Sharing is on. Try copying the link again.")
	} else if wc.panelPath == path {
		wc.copiedUntil = time.Now().Add(2600 * time.Millisecond)
	} else {
		wc.w.notify(theme.Tr("邀请链接已复制", "Invitation link copied"), "success")
	}
	if wc.problem != "" && wc.panelPath != path {
		wc.w.setNotice(wc.problem)
	}
	wc.w.RequestRedraw()
}

func (wc *workspaceCollab) stop(path string) {
	n := wc.notes[path]
	if n == nil {
		return
	}
	delete(wc.notes, path)
	if wc.panelPath == path {
		wc.show("")
	}
	n.session.ClearCollabState()
	room := n.client.Snapshot().RoomID
	wc.mgr.StopNoteCollab(path)
	wc.remote.Delete(room)
	wc.awareness.Delete(room)
}

func (wc *workspaceCollab) rebase(from, to string) {
	for path, n := range wc.notes {
		if next, ok := rebasePath(path, from, to); ok && next != path {
			wc.mgr.RebindNotePath(path, next, files.DisplayName(filepath.Base(next)))
			delete(wc.notes, path)
			wc.notes[next] = n
			if wc.panelPath == path {
				wc.panelPath = next
				wc.code = inviteCode{}
			}
		}
	}
}

func (w *Workspace) OpenCollabInviteURL(raw string) {
	link, err := collab.ParseCollabURL(raw)
	if err != nil {
		w.setNotice(theme.Tr("邀请链接不完整或无效，请向发起人索取新链接。", "Invalid invitation. Ask for a new link."))
		return
	}
	w.modals.CloseSettings()
	w.exportCtrl.Close()
	w.historyView.Close()
	w.tabMenu.Close()
	wc := w.ensureCollab()
	wc.show("")
	wc.invite = &link
	w.RequestRedraw()
}

func (wc *workspaceCollab) join(link collab.CollabLink) {
	for path, n := range wc.notes {
		s := n.client.Snapshot()
		if s.RoomID == link.RoomID && s.Secret == link.Secret {
			if err := wc.w.OpenExternalFile(path); err != nil {
				wc.w.setNotice(err.Error())
			}
			return
		}
	}
	// Keep each accepted invitation separate from any previous local copy.
	// Only a single portable file name may come from the invitation.
	dir := filepath.Join(wc.w.dataDir, "collab-notes")
	if err := os.MkdirAll(dir, 0700); err != nil {
		wc.w.setNotice(err.Error())
		return
	}
	folder, err := os.MkdirTemp(dir, "note-")
	if err != nil {
		wc.w.setNotice(err.Error())
		return
	}
	name := strings.TrimSpace(link.NoteTitle)
	if name == "" || len(name) > 200 || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\:*?"<>|`) || strings.IndexFunc(name, func(r rune) bool { return r < 32 }) >= 0 || !filepath.IsLocal(name+".md") {
		name = theme.Tr("协同笔记", "Shared note")
	}
	path := filepath.Join(folder, name+".md")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		_ = os.Remove(folder)
		wc.w.setNotice(err.Error())
		return
	}
	_ = f.Close()
	if err := wc.w.OpenExternalFile(path); err != nil {
		_ = os.Remove(path)
		_ = os.Remove(folder)
		wc.w.setNotice(err.Error())
		return
	}
	sess := wc.w.SessionFor(path)
	if sess == nil {
		wc.w.setNotice(theme.Tr("无法打开协同笔记", "Could not open the shared note"))
		return
	}
	rc, err := wc.mgr.JoinInviteLink(path, link.NoteTitle, link, "", "")
	if err != nil {
		wc.w.setNotice(err.Error())
		return
	}
	sess.SetCollabReadOnly(true)
	sess.SetRemoteBlocks(blockview.Catalog{}, rc.FetchPreview)
	wc.notes[path] = &collabNote{client: rc, session: sess, lastPushedRev: sess.DocRev(), joining: true, lastHead: -1, lastAnchor: -1}
	wc.show(path)
}

func (w *Workspace) HasActiveCollab(path string) bool {
	return w != nil && w.collab != nil && w.collab.mgr.ClientForNote(path) != nil
}

func (w *Workspace) ForkAndMergeCollabDisk(path, disk string) (string, error) {
	if w != nil && w.collab != nil {
		if rc := w.collab.mgr.ClientForNote(path); rc != nil {
			md, _, err := rc.ForkAndMergeDisk(disk)
			return md, err
		}
	}
	return "", fmt.Errorf("当前笔记未开启协同")
}

func (w *Workspace) NotifyCollabDiskSaved(path string) {
	if w != nil && w.collab != nil {
		if rc := w.collab.mgr.ClientForNote(path); rc != nil {
			rc.MarkDiskSaved()
		}
	}
}

func (wc *workspaceCollab) syncNotes(tabs []string, active string) {
	if wc.panelPath != "" && wc.panelPath != active {
		wc.show("")
	}
	for path, n := range wc.notes {
		wc.w.mu.RLock()
		open := wc.w.sessions[path] == n.session && slices.Contains(tabs, path)
		wc.w.mu.RUnlock()
		if !open {
			wc.stop(path)
			continue
		}
		rc := n.client
		s := rc.Snapshot()
		sess := n.session
		changed := n.phase != s.Phase
		n.phase = s.Phase
		if changed && wc.panelPath == path && s.Phase != collab.PhaseConnected {
			wc.code = inviteCode{}
		}
		if s.Mode == collab.ModePlan1Guest && s.Phase == collab.PhaseConnected && (changed || time.Now().After(n.nextCatalog)) {
			wc.fetchCatalog(n, changed)
		}
		if changed && s.Phase == collab.PhaseConnected {
			n.lastAnchor, n.lastHead = -1, -1
		}
		if n.copyOnConnect && s.Phase != collab.PhaseConnecting && (s.Phase != collab.PhaseReconnecting || wc.panelPath != path) {
			n.copyOnConnect = false
			if s.Phase == collab.PhaseConnected && path == active {
				wc.copyInvite(path, rc)
			}
		}
		_, remote := wc.remote.LoadAndDelete(s.RoomID)
		if remote || n.joining && s.Phase == collab.PhaseConnected {
			md := rc.Markdown()
			if sess.Markdown() != md {
				wc.w.mu.RLock()
				disk := wc.w.lastDiskMarkdown[path].editorText
				wc.w.mu.RUnlock()
				sess.ApplyCollabRemoteDoc(wc.w.codec.Parse(md), disk)
			}
			n.lastPushedRev = sess.DocRev()
		}
		if n.joining && s.Phase == collab.PhaseConnected {
			n.joining = false
			if wc.panelPath == path {
				wc.show("")
			}
		}
		sess.SetCollabReadOnly(n.joining || s.Role == collab.RoleView)
		if _, ok := wc.awareness.LoadAndDelete(s.RoomID); ok || changed {
			var peers []editor.CollabPeerOverlay
			for _, p := range s.Peers {
				if p.IsSelf || s.Phase != collab.PhaseConnected {
					continue
				}
				head, anchor := p.GlobalOffset, p.GlobalAnchorOffset
				if head < 0 {
					head = 0
				}
				if anchor < 0 {
					anchor = head
				}
				peers = append(peers, editor.CollabPeerOverlay{ClientID: p.PeerID, Name: p.Name, ColorHex: p.ColorHex, Anchor: anchor, Head: head, ReadOnly: p.Role == collab.RoleView, LastSeen: p.LastSeen})
			}
			sess.SetCollabPeers(peers)
		}
	}
}

func (w *Workspace) syncCollabFrame(sess *editor.Session, path string) {
	if w.collab == nil || sess == nil {
		return
	}
	n := w.collab.notes[path]
	if n == nil || n.joining || sess != n.session {
		return
	}
	if rev := sess.DocRev(); rev != n.lastPushedRev && !sess.IsCollabReadOnly() {
		n.lastPushedRev = rev
		n.client.PushLocalMarkdown(sess.Markdown())
	}
	if n.phase != collab.PhaseConnected || time.Since(n.lastCursorAt) < 80*time.Millisecond {
		return
	}
	if blk, off, aIdx, aOff, head, anchor, ok := sess.CollabSelectionInfo(); ok && (anchor != n.lastAnchor || head != n.lastHead) {
		n.lastAnchor, n.lastHead, n.lastCursorAt = anchor, head, time.Now()
		n.client.SendAwareness(blk, off, aIdx, aOff, head, anchor)
	}
}

func (w *Workspace) collabSettingsChanged(open bool) {
	if open {
		wc := w.ensureCollab()
		cfg := wc.mgr.Config()
		wc.settings = &collabSettings{public: cfg.PublicEnabled, server: cfg.PublicServer}
		return
	}
	if wc := w.collab; wc != nil {
		if wc.settings != nil && wc.settings.cancel != nil {
			wc.settings.cancel()
		}
		wc.settings = nil
		path := wc.returnTo
		wc.returnTo = ""
		if path != "" && path == w.ActiveNotePath() && !w.modals.IsSettingsOpen() {
			wc.show(path)
		}
	}
}

func (wc *workspaceCollab) saveSettings(d *collabSettings) {
	if d.checking {
		return
	}
	if !d.public {
		wc.applyAccess(d)
		return
	}
	base, err := collab.PublicServerURL(d.server)
	if err != nil {
		d.problem = theme.Tr("请填写以 https:// 开头的自部署服务地址。", "Enter an HTTPS address for your server.")
		return
	}
	d.server = base
	d.checking = true
	d.problem = ""
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	d.cancel = cancel
	go func() {
		defer cancel()
		result := collab.TestServerQuick(ctx, base)
		wc.w.RunOnMain(func() {
			if wc.settings != d {
				return
			}
			d.checking = false
			switch {
			case !result.HealthOK || result.ServerMode != "relay" && result.ServerMode != "standalone":
				d.problem = theme.Tr("无法连接自部署服务，请检查地址后重试。", "Could not reach your server. Check the address and try again.")
			case !result.ProtoOK:
				d.problem = theme.Tr("请先更新自部署服务，以便在发起人离线时暂停协同。", "Update the server to pause sharing when the host goes offline.")
			case !result.WebClient:
				d.problem = theme.Tr("无法打开网页版，请检查自部署服务是否已更新，并开放了 /collab/ 路径。", "Update the server and make sure /collab/ is accessible.")
			case !result.OK:
				d.problem = theme.Tr("连接失败，请稍后重试。", "Connection failed. Please try again.")
			default:
				wc.applyAccess(d)
			}
			wc.w.RequestRedraw()
		})
	}()
}

func (wc *workspaceCollab) applyAccess(d *collabSettings) {
	if err := wc.mgr.SaveAccess(d.public, d.server); err != nil {
		d.problem = theme.Tr("未能保存协同设置，请重试。", "Could not save sharing settings. Please retry.")
		return
	}
	path := wc.w.ActiveNotePath()
	hosts := wc.mgr.HostedNotes()
	// Never publish other open notes to a newly selected public service.
	for _, p := range hosts {
		wc.stop(p)
	}
	wc.w.modals.CloseSettings()
	if slices.Contains(hosts, path) {
		wc.show(path)
		wc.start(path)
	}
	wc.w.RequestRedraw()
}

func (w *Workspace) ShutdownCollab() {
	if w != nil && w.collab != nil {
		wc := w.collab
		if wc.settings != nil && wc.settings.cancel != nil {
			wc.settings.cancel()
		}
		for _, n := range wc.notes {
			n.session.ClearCollabState()
		}
		wc.mgr.Shutdown()
		w.collab = nil
	}
}

// SeedCollabPreview uses the real note and controls without writing to the clipboard.
func (w *Workspace) SeedCollabPreview(scene string) {
	wc := w.ensureCollab()
	path := w.ActiveNotePath()
	switch scene {
	case "collab-plan2", "collab-settings":
		w.OpenSettings("collab")
		wc.settings.public = true
	case "collab-join":
		wc.invite = &collab.CollabLink{NoteTitle: files.DisplayName(filepath.Base(path)), ServerURL: "https://collab.example.com"}
	case "collab-plan1", "collab-start":
		wc.show(path)
	default:
		if sess := w.ActiveSession(); sess != nil {
			rc, err := wc.mgr.StartPlan1Host(path, files.DisplayName(filepath.Base(path)), sess.Markdown(), "")
			if err == nil {
				wc.provideBlocks(rc, sess)
				wc.notes[path] = &collabNote{client: rc, session: sess, lastPushedRev: sess.DocRev()}
			}
		}
		wc.show(path)
		wc.copiedUntil = time.Now().Add(time.Minute)
	}
	w.RequestRedraw()
}
