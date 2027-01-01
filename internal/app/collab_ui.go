package app

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"block/internal/collab"
	"block/internal/editor"
	"block/internal/files"
	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	collabPanelWidth    float32 = 296
	collabQRCodeSize    float32 = 152
	collabCompactQRSize float32 = 78
)

// The bitmap and the fragment that generated it live only while this panel is open.
type inviteCode struct {
	link   string
	bitmap *ui.Bitmap
}

func (q *inviteCode) set(link string) {
	if q.link == link {
		return
	}
	*q = inviteCode{link: link}
	if link == "" {
		return
	}
	if code, err := qrcode.New(link, qrcode.Medium); err == nil {
		q.bitmap = ui.NewBitmap(code.Image(-6))
	}
}

func (w *Workspace) HasCollabModalOpen() bool {
	return w.collab != nil && (w.collab.invite != nil || w.collab.panelOpen)
}

type collabTitlebarSummary struct {
	Active     bool
	AnyActive  bool
	Paused     bool
	TotalCount int
	StatusText string
	Peers      []collab.PeerCursor
}

func collabPhaseLabel(s collab.ClientSnapshot) string {
	switch s.Phase {
	case collab.PhaseConnected:
		if s.Role == collab.RoleView {
			return theme.Tr("只读", "View only")
		}
		if len(s.Peers) > 1 {
			return fmt.Sprintf(theme.Tr("%d 人协同", "%d online"), len(s.Peers))
		}
		return theme.Tr("协同中", "Sharing")
	case collab.PhaseConnecting:
		return theme.Tr("连接中…", "Connecting…")
	case collab.PhaseRevoked:
		return theme.Tr("协同结束", "Sharing ended")
	default:
		return theme.Tr("协同暂停", "Sharing paused")
	}
}

func collabRowMeta(s collab.ClientSnapshot) string {
	switch s.Phase {
	case collab.PhaseConnected:
		if s.Role == collab.RoleView {
			return theme.Tr("只读", "Read-only")
		}
		if len(s.Peers) > 1 {
			return fmt.Sprintf(theme.Tr("%d 人", "%d"), len(s.Peers))
		}
		return theme.Tr("在线", "Live")
	case collab.PhaseConnecting:
		return theme.Tr("连接中", "Connecting")
	case collab.PhaseRevoked:
		return theme.Tr("已失效", "Expired")
	default:
		return theme.Tr("暂停", "Paused")
	}
}

func (w *Workspace) collabSummaryForTitlebar(path string) collabTitlebarSummary {
	if w.collab == nil || (len(w.collab.notes) == 0 && len(w.collab.folders) == 0) {
		return collabTitlebarSummary{}
	}
	total := len(w.collab.folders)
	anyHealthy := false
	for _, f := range w.collab.folders {
		if f.phase == collab.PhaseConnected || f.phase == collab.PhaseConnecting {
			anyHealthy = true
		}
	}
	for _, n := range w.collab.notes {
		if n.ownedByFolder == "" {
			total++
		}
		if n.phase == collab.PhaseConnected || n.phase == collab.PhaseConnecting {
			anyHealthy = true
		}
	}
	clean := ""
	if path != "" {
		clean = filepath.Clean(path)
	}
	if clean != "" {
		if n := w.collab.notes[clean]; n != nil && n.ownedByFolder == "" {
			s := n.client.Snapshot()
			peers := s.Peers
			if s.Phase != collab.PhaseConnected {
				peers = nil
			}
			return collabTitlebarSummary{
				Active:     true,
				AnyActive:  true,
				Paused:     s.Phase != collab.PhaseConnected && s.Phase != collab.PhaseConnecting,
				TotalCount: total,
				StatusText: collabPhaseLabel(s),
				Peers:      peers,
			}
		}
		if f := w.collab.owningFolderForNote(clean); f != nil {
			s := f.client.Snapshot()
			peers := w.collab.mergedFolderPeers(f)
			if s.Phase != collab.PhaseConnected {
				peers = nil
			}
			status := theme.Tr("文件夹协同", "Folder sharing")
			if s.Phase == collab.PhaseConnecting {
				status = theme.Tr("连接中…", "Connecting…")
			} else if s.Phase != collab.PhaseConnected {
				status = theme.Tr("协同暂停", "Sharing paused")
			} else if len(peers) > 1 {
				status = fmt.Sprintf(theme.Tr("%d 人协同", "%d online"), len(peers))
			}
			return collabTitlebarSummary{
				Active:     true,
				AnyActive:  true,
				Paused:     s.Phase != collab.PhaseConnected && s.Phase != collab.PhaseConnecting,
				TotalCount: total,
				StatusText: status,
				Peers:      peers,
			}
		}
	}
	status := fmt.Sprintf(theme.Tr("%d 项协同", "Sharing: %d"), total)
	if !anyHealthy {
		status = fmt.Sprintf(theme.Tr("%d 项暂停", "Paused: %d"), total)
	}
	return collabTitlebarSummary{
		AnyActive:  true,
		Paused:     !anyHealthy,
		TotalCount: total,
		StatusText: status,
	}
}

func renderTitlebarCollabButton(c *ui.Context, p TitlebarProps) {
	if p.OnToggleCollab == nil || p.MenuState == nil {
		return
	}
	m := p.MenuState
	pal := theme.Ocean()
	active := p.CollabAnyActive
	label := theme.Tr("协同工作", "Collaboration")
	if active && p.CollabStatusText != "" {
		label += theme.Tr("，", ", ") + p.CollabStatusText
	}
	var tipSpec *bui.TooltipSpec
	if !p.CollabOpen {
		first := bui.TooltipRow{Trigger: theme.Tr("协同工作", "Collaboration")}
		rows := []bui.TooltipRow{first}
		if active {
			rows[0].Badge = p.CollabStatusText
			now := time.Now()
			var editingNames []string
			for _, peer := range p.CollabPeers {
				if !peer.IsSelf && peer.IsActivelyEditing(now) {
					n := strings.TrimSpace(peer.Name)
					if n == "" {
						n = theme.Tr("访客", "Guest")
					}
					editingNames = append(editingNames, n)
				}
			}
			if len(editingNames) > 0 {
				rows = append(rows, bui.TooltipRow{
					Detail: fmt.Sprintf(theme.Tr("%s 正在编辑", "%s editing"), strings.Join(editingNames, "、")),
				})
			}
			if p.CollabActive && p.CollabTotalCount > 1 {
				rows = append(rows, bui.TooltipRow{
					Detail: fmt.Sprintf(theme.Tr("另有 %d 篇协同", "Other shared notes: %d"), p.CollabTotalCount-1),
				})
			} else if !p.CollabActive && p.CollabTotalCount > 0 {
				rows = append(rows, bui.TooltipRow{
					Detail: fmt.Sprintf(theme.Tr("本篇未共享，另有 %d 篇协同", "Not shared. Other shared notes: %d"), p.CollabTotalCount),
				})
			}
		}
		tipSpec = &bui.TooltipSpec{
			Placement: bui.TooltipBelow,
			Rows:      rows,
		}
	}

	activeStyle := bui.ActiveAccentFlat
	if active {
		activeStyle = bui.ActiveAccent
	}
	opts := bui.IconButtonOptions{
		ID:          "titlebar-collab",
		Label:       label,
		TooltipSpec: tipSpec,
		Active:      active || p.CollabOpen,
		ActiveStyle: activeStyle,
		AlwaysDuo:   active,
		ChromeHover: true,
	}
	if active && p.CollabPaused {
		opts.RestColor = pal.Warning
	}
	if theme.GlassShellEnabled() {
		opts.Size = theme.GlassCapsuleBtnSize
		opts.Radius = theme.RadiusPill
	}
	btn := bui.IconButton(c, icons.Collab, opts)
	if b := btn.Bounds(); b.W > 0 {
		m.CollabAnchor = b
	}
	if active {
		showCount := p.CollabTotalCount > 1
		showPausedDot := !showCount && p.CollabPaused
		showPeerDot := !showCount && !showPausedDot && (len(p.CollabPeers) > 1 || !p.CollabActive)
		if showCount {
			btn.Children(func() {
				badge := bui.CountBadgeOptions{Floating: true, Rim: titlebarBadgeRim(c, pal)}
				if p.CollabPaused {
					badge.Color = pal.Warning
				}
				bui.CountBadge(c, strconv.Itoa(p.CollabTotalCount), badge)
			})
		} else if showPausedDot || showPeerDot {
			dotColor := pal.Accent
			if showPausedDot {
				dotColor = pal.Warning
			}
			ring := titlebarBadgeRim(c, pal)
			btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				bui.RecordBounds("titlebar-collab", r)
				paintTitlebarBadgeDot(pt, r, 5.5, 3, dotColor, ring)
			})
		}
	}
	if btn.RightClicked() {
		if p.CollabAnyActive {
			if p.OnCollabPinLocked != nil {
				p.OnCollabPinLocked()
			}
		} else {
			p.toggleToolPin(toolCollab)
		}
	} else if btn.Clicked() {
		p.OnToggleCollab()
	}
}

func (w *Workspace) renderCollabOverlay(c *ui.Context, path string, isNote, canShow bool) {
	m := w.tabMenu
	if w.collab != nil && w.collab.invite != nil {
		wc := w.collab
		link := *wc.invite
		name := link.NoteTitle
		if name == "" {
			name = theme.Tr("协同笔记", "shared note")
		}
		u, _ := url.Parse(link.ServerURL)
		open := true
		role := theme.Tr("可编辑", "Can edit")
		if link.Role == collab.RoleView {
			role = theme.Tr("只读", "View only")
		}
		ok, _ := bui.ConfirmDialog(c, &open, bui.ConfirmDialogOptions{ID: "collab-join", Width: 400, Title: fmt.Sprintf(theme.Tr("加入「%s」？", "Join “%s”?"), name), Description: fmt.Sprintf(theme.Tr("来自 %s（%s）", "From %s (%s)"), u.Host, role), ConfirmLabel: theme.Tr("加入", "Join")})
		if !open {
			wc.invite = nil
		}
		if ok {
			wc.join(link)
		}
		return
	}
	// Closing settings from within its own frame can already have restored the panel.
	if !canShow && !w.modals.IsSettingsOpen() && w.collab != nil && w.collab.panelOpen && w.wasInSettings {
		return
	}
	if !canShow || m.anyOpen() || w.modals.HasActiveModal() || w.hasActivePluginModal() {
		if w.collab != nil && w.collab.panelOpen {
			w.collab.closePanel()
		}
		return
	}
	if w.collab == nil || !w.collab.panelOpen {
		return
	}
	cleanPath := ""
	if isNote && path != "" {
		cleanPath = filepath.Clean(path)
	}
	wc := w.collab
	if !isNote && len(wc.notes) == 0 && len(wc.folders) == 0 {
		wc.closePanel()
		return
	}
	dismiss := func() { wc.closePanel() }
	bui.WithMenuScale(1, func() {
		anchor := m.CollabAnchor
		inCapsule := anchor.W > 0
		if !inCapsule {
			vw, _ := bui.MenuViewport(c)
			anchor = ui.Rect{X: vw - theme.Space24, Y: theme.GlassTitlebarHeight, W: 1, H: 1}
		}
		spec := placeBelowTitlebarAnchor(anchor, inCapsule).WithAlignX(bui.AlignX{Kind: bui.AlignRight})
		activeFolder := wc.resolvePanelFolder(cleanPath)
		estHeight := bui.MenuPx(190)
		if activeFolder != nil {
			snap := activeFolder.client.Snapshot()
			if activeFolder.phase == collab.PhaseConnected {
				wc.codePath = activeFolder.dir
				wc.code.set(wc.mgr.BuildFolderInviteURL(activeFolder.client, snap.DefaultRole))
				if wc.code.bitmap != nil {
					estHeight = bui.MenuPx(290)
					if wc.qrZoomed {
						estHeight += bui.MenuPx(124)
					}
				}
			}
			merged := wc.mergedFolderPeers(activeFolder)
			if len(merged) > 1 {
				estHeight += bui.MenuPx(36 + float32(min(len(merged)-1, 4))*36)
			}
		} else if cleanPath != "" {
			if n := wc.notes[cleanPath]; n != nil && n.phase == collab.PhaseConnected {
				snap := n.client.Snapshot()
				if snap.Mode != collab.ModePlan1Guest {
					wc.codePath = cleanPath
					wc.code.set(wc.mgr.BuildInviteURL(n.client, snap.DefaultRole))
				}
				if wc.codePath == cleanPath && wc.code.bitmap != nil {
					estHeight = bui.MenuPx(290)
					if wc.qrZoomed {
						estHeight += bui.MenuPx(124)
					}
				}
				if snap.EndConsent {
					estHeight += bui.MenuPx(theme.HeightLarge)
				}
				if snap.Mode != collab.ModePlan1Guest && (snap.Snapshots || w.Plugins().HasSnapshotRenderer()) {
					estHeight += bui.MenuPx(theme.HeightLarge)
				}
				if snap.Mode != collab.ModePlan1Guest && len(snap.Peers) > 1 {
					estHeight += bui.MenuPx(36 + float32(min(len(snap.Peers)-1, 4))*36)
				}
			}
		}
		otherCount := 0
		for d := range wc.folders {
			if activeFolder == nil || d != activeFolder.dir {
				otherCount++
			}
		}
		for p, n := range wc.notes {
			if n.ownedByFolder != "" {
				continue
			}
			if activeFolder != nil || p != cleanPath {
				otherCount++
			}
		}
		if cleanPath == "" && activeFolder == nil {
			estHeight = bui.MenuPx(96) + bui.MenuPx(float32(min(otherCount, 5))*30)
		} else if otherCount > 0 {
			estHeight += bui.MenuPx(44) + bui.MenuPx(float32(min(otherCount, 4))*30)
		}
		// Keep the film in view when the QR code or guest list grows. Only
		// the controls below it scroll, including when replay starts at the bottom.
		introHeight := float32(0)
		if wc.hasIntro() {
			introHeight = bui.MenuPx(collabIntroHeight + theme.Space10)
		}
		if activeFolder != nil || wc.notes[cleanPath] != nil {
			estHeight += bui.MenuPx(theme.HeightLarge)
		}
		bui.FloatingMenuPanel(c, bui.FloatingMenuPanelOptions{
			ID: "collab-panel", Spec: spec, Width: bui.MenuPx(collabPanelWidth), EstHeight: estHeight + introHeight,
			Role: ui.RoleDialog, NoPadding: true, OnClose: dismiss,
		}, func(card ui.Element, layout bui.FloatingMenuLayout) {
			card.Label(theme.Tr("协同工作", "Collaboration")).Children(func() {
				if introHeight > 0 {
					wc.renderIntro(c)
				}
				bui.Scroll(c.Key("collab-panel-scroll")).Column().FillWidth().MaxHeight(layout.MaxHeight - introHeight).Children(func() {
					wc.renderPanel(c, cleanPath, dismiss)
				})
			})
		})
	})
}

func (wc *workspaceCollab) resolvePanelFolder(activeNotePath string) *collabFolder {
	if wc.activeFolderPanel != "" {
		if f := wc.folders[wc.activeFolderPanel]; f != nil {
			return f
		}
		wc.activeFolderPanel = ""
	}
	if activeNotePath != "" {
		if n := wc.notes[activeNotePath]; n == nil || n.ownedByFolder != "" {
			if f := wc.owningFolderForNote(activeNotePath); f != nil {
				return f
			}
		}
	}
	return nil
}

func (wc *workspaceCollab) mergedFolderPeers(f *collabFolder) []collab.PeerCursor {
	if f == nil {
		return nil
	}
	rootSnap := f.client.Snapshot()
	byKey := make(map[string]collab.PeerCursor)
	var selfPeer *collab.PeerCursor
	for _, p := range rootSnap.Peers {
		if p.IsSelf {
			cp := p
			selfPeer = &cp
			continue
		}
		k := p.GuestID
		if k == "" {
			k = p.PeerID
		}
		byKey[k] = p
	}
	for childPath := range f.childPaths {
		cn := wc.notes[childPath]
		if cn == nil {
			continue
		}
		cs := cn.client.Snapshot()
		for _, p := range cs.Peers {
			if p.IsSelf {
				continue
			}
			k := p.GuestID
			if k == "" {
				k = p.PeerID
			}
			prev, ok := byKey[k]
			if !ok {
				byKey[k] = p
			} else {
				if p.Name != "" {
					prev.Name = p.Name
				}
				if p.ColorHex != "" {
					prev.ColorHex = p.ColorHex
				}
				if p.DeviceHint != "" {
					prev.DeviceHint = p.DeviceHint
				}
				if p.Role != "" {
					prev.Role = p.Role
				}
				if p.Editing || (!prev.Editing && !p.EditingAt.IsZero()) {
					prev.Editing = p.Editing
					prev.EditingAt = p.EditingAt
				}
				if p.Activity != "" {
					prev.Activity = p.Activity
				}
				if rel, err := filepath.Rel(f.dir, childPath); err == nil && !strings.HasPrefix(rel, "..") {
					prev.ActiveRelPath = filepath.ToSlash(rel)
				}
				byKey[k] = prev
			}
			if !ok {
				if rel, err := filepath.Rel(f.dir, childPath); err == nil && !strings.HasPrefix(rel, "..") {
					p.ActiveRelPath = filepath.ToSlash(rel)
					byKey[k] = p
				}
			}
		}
	}
	out := make([]collab.PeerCursor, 0, len(byKey)+1)
	if selfPeer != nil {
		out = append(out, *selfPeer)
	}
	guestStart := len(out)
	for _, p := range byKey {
		out = append(out, p)
	}
	sort.Slice(out[guestStart:], func(i, j int) bool {
		a, b := out[guestStart+i], out[guestStart+j]
		if a.GuestID != b.GuestID {
			return a.GuestID < b.GuestID
		}
		return a.PeerID < b.PeerID
	})
	return out
}

// A host sets access before sharing. QR availability never gates link copying.
func (wc *workspaceCollab) renderInvite(c *ui.Context, path string, n *collabNote, folder *collabFolder, role collab.RoomRole, public, ready, busy, retry bool) {
	roleID := "collab-default-role"
	if folder != nil {
		roleID = "collab-folder-default-role"
	}
	idx := 0
	if role == collab.RoleView {
		idx = 1
	}
	if bui.SegmentedControlWithOptions(c, roleID, &idx, []bui.SegmentOption{
		{ID: roleID + "-edit", Label: theme.Tr("允许编辑", "Can edit")},
		{ID: roleID + "-view", Label: theme.Tr("只读", "Read-only")},
	}, bui.SegmentedControlOptions{AccessibilityLabel: theme.Tr("默认访客权限", "Default guest access"), FillWidth: true, TrackHeight: theme.HeightControl}) {
		next := collab.RoleEdit
		if idx == 1 {
			next = collab.RoleView
		}
		if folder != nil {
			wc.setFolderDefaultRole(folder, next)
			if ready {
				wc.codePath = path
				wc.code.set(wc.mgr.BuildFolderInviteURL(folder.client, next))
			}
		} else {
			wc.mgr.SetDefaultRole(next)
			if n != nil {
				n.client.SetDefaultRole(next)
				if ready {
					wc.codePath = path
					wc.code.set(wc.mgr.BuildInviteURL(n.client, next))
				}
			}
		}
		if wc.copiedPath == path {
			wc.copiedPath = ""
			wc.copiedUntil = time.Time{}
		}
	}
	start := n == nil && folder == nil
	if !start && !ready && !busy && !retry {
		return
	}
	label, icon, style := theme.Tr("复制链接", "Copy link"), icons.TbLink, bui.ButtonPrimary
	switch {
	case start:
		label = theme.Tr("共享并复制链接", "Share & copy link")
		if public {
			label = theme.Tr("公网共享并复制链接", "Share online & copy link")
		}
	case busy:
		label = theme.Tr("连接中…", "Connecting…")
	case retry:
		label = theme.Tr("重试", "Retry")
		icon = icons.Refresh
	case wc.copiedPath == path && time.Until(wc.copiedUntil) > 0:
		c.After(time.Until(wc.copiedUntil))
		label, icon, style = theme.Tr("链接已复制", "Link copied"), icons.Check, bui.ButtonAccentSoft
	}
	showQR := ready && wc.codePath == path && wc.code.bitmap != nil
	drawQR := func(size float32) {
		tip := theme.Tr("放大笔记二维码", "Enlarge note QR code")
		if folder != nil {
			tip = theme.Tr("放大文件夹二维码", "Enlarge folder QR code")
		}
		if wc.qrZoomed {
			tip = theme.Tr("收起二维码", "Collapse QR code")
		}
		btn := ui.ButtonBase(c.Key("collab-qr-toggle")).Size(size, size).Shrink(0).Radius(theme.RadiusSM).Center().Cursor(ui.CursorPointer).Label(tip)
		btn.Children(func() {
			img := ui.Image(c, wc.code.bitmap).Size(size, size).Radius(theme.RadiusSM).IgnoreInput(true)
			bui.Probe(img, "collab-qr")
		})
		bui.Tooltip(c, btn, tip)
		if btn.Clicked() {
			wc.qrZoomed = !wc.qrZoomed
			c.Invalidate()
		}
	}
	expanded := showQR && wc.qrZoomed
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
		if showQR && !expanded {
			drawQR(collabCompactQRSize)
		}
		btn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "collab-invite", Label: label, Leading: &icon, Style: style, Loading: busy, Height: theme.ModalButtonHeight, Pill: true, Grow: 1, Truncate: true})
		if !btn.Clicked() || busy {
			return
		}
		switch {
		case start:
			wc.start(path)
		case folder != nil:
			if retry {
				folder.copyOnConnect = true
				folder.client.RetryNow()
			} else {
				wc.copyFolderInvite(path, folder.client)
			}
		case retry:
			n.copyOnConnect = true
			n.client.RetryNow()
		default:
			wc.copyInvite(path, n.client)
		}
	})
	if expanded {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() { drawQR(collabQRCodeSize) })
	}
}

func (wc *workspaceCollab) renderFolderPanelCard(c *ui.Context, f *collabFolder, dismiss func()) {
	pal := theme.Ocean()
	snap := f.client.Snapshot()
	public := snap.Mode == collab.ModePlan2Connect
	defaultRole := snap.DefaultRole
	if defaultRole != collab.RoleView {
		defaultRole = collab.RoleEdit
	}
	readOnlyDefault := defaultRole == collab.RoleView
	busy := snap.Phase == collab.PhaseConnecting
	ready := snap.Phase == collab.PhaseConnected
	retry := !busy && !ready && snap.Phase != collab.PhaseHostOffline && snap.Phase != collab.PhaseRevoked && snap.Phase != collab.PhaseIncompatible
	folderName := filepath.Base(f.dir)

	heading := fmt.Sprintf(theme.Tr("共享文件夹「%s」", "Sharing folder “%s”"), folderName)
	desc := fmt.Sprintf(theme.Tr("%d 篇，持链接可编辑已有笔记", "Notes: %d. Link holders can edit existing notes."), f.noteCount)
	if readOnlyDefault {
		desc = fmt.Sprintf(theme.Tr("%d 篇，持链接只读", "Notes: %d. View-only link."), f.noteCount)
	}
	if public {
		if readOnlyDefault {
			desc = fmt.Sprintf(theme.Tr("%d 篇，公网只读", "Notes: %d. Public, read-only."), f.noteCount)
		} else {
			desc = fmt.Sprintf(theme.Tr("%d 篇，公网可编辑已有笔记", "Notes: %d. Anyone online can edit existing notes."), f.noteCount)
		}
	}
	switch {
	case busy:
		heading = theme.Tr("开启文件夹协同…", "Sharing folder…")
	case snap.Phase == collab.PhaseHostOffline:
		heading = theme.Tr("文件夹协同暂停", "Folder sharing paused")
		desc = theme.Tr("局域网重连后恢复", "Resumes on LAN reconnect")
	case snap.Phase == collab.PhaseIncompatible:
		heading = theme.Tr("协同不可用", "Sharing unavailable")
		desc = theme.Tr("请更新 Block 和协同服务。", "Update Block and sharing server.")
	case retry:
		heading = theme.Tr("文件夹协同暂停", "Folder sharing paused")
		desc = theme.Tr("联网后自动重试", "Retrying when online")
	}
	mergedPeers := wc.mergedFolderPeers(f)
	if ready && len(mergedPeers) == 2 {
		heading = fmt.Sprintf(theme.Tr("与%s协同「%s」", "With %s on “%s”"), wc.mgr.DisplayNameForGuest(mergedPeers[1].GuestID, mergedPeers[1].Name), folderName)
	} else if ready && len(mergedPeers) > 2 {
		heading = fmt.Sprintf(theme.Tr("%d 人协同「%s」", "%d collaborating on “%s”"), len(mergedPeers), folderName)
	}
	activeProblem := ""
	if wc.problem != "" && (wc.problemPath == "" || wc.problemPath == f.dir) {
		activeProblem = wc.problem
		desc = activeProblem
	}

	openSettings := func() {
		dismiss()
		wc.returnOpen = true
		wc.returnTo = f.dir
		wc.w.OpenSettings(wc.w.modals.CollabTab)
	}

	ui.Column(c).FillWidth().Padding(theme.Space12, theme.Space12).Gap(theme.Space10).Children(func() {
		ui.Row(c).FillWidth().Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
			ic := pal.DuoIconColors(pal.TextSecondary)
			if ready {
				ic = pal.LitDuoIconColors(pal.Accent)
			}
			icons.DrawAnimated(c, icons.FolderOpen, theme.IconRow, ic, ready)
			bui.FadeText(c, heading).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightTitle).TextColor(pal.Text).Grow(1).MinWidth(0)
			if bui.IconButton(c, icons.Sliders, bui.IconButtonOptions{ID: "collab-settings", Size: theme.IconButtonBox, IconSize: theme.IconInline, Label: theme.Tr("协同设置", "Sharing settings"), Tooltip: theme.Tr("协同设置", "Sharing settings"), ChromeHover: true}).Clicked() {
				openSettings()
			}
			if bui.IconButton(c, icons.Close, bui.IconButtonOptions{ID: "collab-dismiss", Size: theme.IconButtonBox, IconSize: theme.IconInline, Label: theme.Tr("收起协同", "Close sharing panel"), ChromeHover: true}).Margin(0, -theme.Space4, 0, 0).Clicked() {
				dismiss()
			}
		})

		fg := pal.TextSecondary
		if activeProblem != "" {
			fg = pal.Danger
		}
		ui.Text(c, desc).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(fg).FillWidth().Wrap()

		wc.renderInvite(c, f.dir, nil, f, defaultRole, public, ready, busy, retry)
	})

	if ready {
		var onlineGuests []collab.PeerCursor
		for _, p := range mergedPeers {
			if !p.IsSelf {
				onlineGuests = append(onlineGuests, p)
			}
		}
		if len(onlineGuests) > 0 {
			bui.MenuDivider(c, pal.Hairline, 0)
			wc.renderOnlineGuestsSection(c, onlineGuests, f.dir, func(peerID, guestID, reason string) {
				wc.kickFolderPeer(f, peerID, guestID, reason)
			})
		}
	}

	bui.MenuDivider(c.Key("collab-folder-end-div"), pal.Hairline, 0)
	ui.Box(c.Key("collab-folder-end-wrap")).FillWidth().Padding(theme.Space8, theme.Space10).Children(func() {
		stopIcon := icons.Stop
		endLabel := theme.Tr("结束协同", "End sharing")
		if busy {
			endLabel = theme.Tr("取消协同", "Cancel sharing")
		}
		if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
			ID:      "collab-end",
			Label:   endLabel,
			Leading: &stopIcon,
			Style:   bui.ButtonDanger,
			Height:  theme.ModalButtonHeight,
		}).FillWidth().Clicked() {
			wc.stopFolder(f.dir)
			if len(wc.notes) == 0 && len(wc.folders) == 0 {
				dismiss()
			}
			if !busy {
				wc.w.notify(fmt.Sprintf(theme.Tr("「%s」协同结束，链接失效", "“%s” sharing ended. Link expired."), folderName), "success")
			}
		}
	})
}

func (wc *workspaceCollab) renderPanel(c *ui.Context, path string, dismiss func()) {
	pal := theme.Ocean()
	activeFolder := wc.resolvePanelFolder(path)
	var n *collabNote
	var snap collab.ClientSnapshot
	if activeFolder == nil && path != "" {
		n = wc.notes[path]
		if n != nil {
			snap = n.client.Snapshot()
		}
	}
	guest := activeFolder == nil && snap.Mode == collab.ModePlan1Guest
	public := (activeFolder != nil && activeFolder.client.Snapshot().Mode == collab.ModePlan2Connect) ||
		snap.Mode == collab.ModePlan2Connect || (n == nil && activeFolder == nil && wc.mgr.Config().PublicEnabled)
	hint := theme.Tr("本机 Block 须在线", "Keep Block online here")
	if guest {
		hint = theme.Tr("发起人须保持 Block 在线", "Host must keep Block online")
	}

	if activeFolder != nil {
		wc.renderFolderPanelCard(c, activeFolder, dismiss)
	} else if path != "" {
		name := files.DisplayName(filepath.Base(path))
		if guest && snap.NoteTitle != "" {
			name = snap.NoteTitle
		}
		defaultRole := wc.mgr.DefaultRole()
		if n != nil && !guest {
			defaultRole = snap.DefaultRole
			if defaultRole != collab.RoleView {
				defaultRole = collab.RoleEdit
			}
		}
		readOnlyDefault := defaultRole == collab.RoleView

		heading := fmt.Sprintf(theme.Tr("共享「%s」", "Share “%s”"), name)
		desc := theme.Tr("局域网内凭链接可编辑", "LAN only. Edit via link.")
		if readOnlyDefault {
			desc = theme.Tr("局域网内凭链接只读", "LAN only. View-only link.")
		}
		if public {
			desc = theme.Tr("公网凭链接可编辑", "Public link. Anyone can edit.")
			if readOnlyDefault {
				desc = theme.Tr("公网凭链接只读", "Public link. View only.")
			}
		}
		busy := snap.Phase == collab.PhaseConnecting
		ready := snap.Phase == collab.PhaseConnected
		retry := false
		switch {
		case busy:
			heading = theme.Tr("连接中…", "Connecting…")
		case ready:
			heading = fmt.Sprintf(theme.Tr("「%s」协同中", "Sharing “%s”"), name)
			if !guest && wc.codePath == path && wc.code.bitmap != nil {
				desc = theme.Tr("局域网内扫码或凭链接编辑", "LAN only. Edit via link or QR.")
				if readOnlyDefault {
					desc = theme.Tr("局域网内扫码或凭链接只读", "LAN only. View via link or QR.")
				}
				if public {
					desc = theme.Tr("公网凭链接或扫码可编辑", "Public link or QR. Anyone can edit.")
					if readOnlyDefault {
						desc = theme.Tr("公网凭链接或扫码只读", "Public link or QR. View only.")
					}
				}
			}
			if guest {
				desc = theme.Tr("可与发起人共编", "Edit with host")
				if snap.Role == collab.RoleView {
					desc = theme.Tr("实时只读", "Live, read-only")
				}
			}
			if len(snap.Peers) == 2 {
				heading = fmt.Sprintf(theme.Tr("与%s协同", "Sharing with %s"), wc.mgr.DisplayNameForGuest(snap.Peers[1].GuestID, snap.Peers[1].Name))
			} else if len(snap.Peers) > 2 {
				heading = fmt.Sprintf(theme.Tr("%d 人协同", "%d collaborating"), len(snap.Peers))
			}
		case snap.Mode == collab.ModePlan1Host && snap.Phase == collab.PhaseHostOffline:
			heading = theme.Tr("协同暂停", "Sharing paused")
			desc = theme.Tr("局域网重连后恢复", "Resumes on LAN reconnect")
			hint = theme.Tr("本机离线", "Device offline")
		case snap.Phase == collab.PhaseRevoked:
			heading = theme.Tr("邀请失效", "Invite expired")
			desc = theme.Tr("向发起人索取新链接", "Ask host for a new link")
		case snap.Phase == collab.PhaseIncompatible:
			heading = theme.Tr("协同不可用", "Sharing unavailable")
			desc = theme.Tr("请更新 Block 和协同服务。", "Update Block and sharing server.")
		case n != nil:
			heading = theme.Tr("协同暂停", "Sharing paused")
			desc = theme.Tr("联网后自动重试", "Retrying when online")
			if guest {
				desc = theme.Tr("发起人不可达，重试中", "Host unreachable. Retrying…")
			}
			retry = true
		}
		activeProblem := ""
		if wc.problem != "" && (wc.problemPath == "" || wc.problemPath == path) {
			activeProblem = wc.problem
			desc = activeProblem
		}
		openNoteSettings := func() {
			dismiss()
			wc.returnOpen = true
			wc.returnTo = path
			wc.w.OpenSettings(wc.w.modals.CollabTab)
		}
		hostActiveCard := n != nil && !guest
		ui.Column(c).FillWidth().Padding(theme.Space12).Gap(theme.Space10).Children(func() {
			ui.Row(c).FillWidth().Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
				if n != nil {
					ic := pal.DuoIconColors(pal.TextSecondary)
					if ready {
						ic = pal.LitDuoIconColors(pal.Accent)
					}
					icons.DrawAnimated(c, icons.Collab, theme.IconRow, ic, ready)
				}
				bui.FadeText(c, heading).FontSize(theme.FontTitle).FixedLineHeight(theme.LineTitle).FontWeight(theme.WeightTitle).TextColor(pal.Text).Grow(1).MinWidth(0)
				if !guest {
					if bui.IconButton(c, icons.Sliders, bui.IconButtonOptions{ID: "collab-settings", Size: theme.IconButtonBox, IconSize: theme.IconInline, Label: theme.Tr("协同设置", "Sharing settings"), Tooltip: theme.Tr("协同设置", "Sharing settings"), ChromeHover: true}).Clicked() {
						openNoteSettings()
					}
				}
				if !wc.hasIntro() && bui.IconButton(c, icons.Close, bui.IconButtonOptions{ID: "collab-dismiss", Size: theme.IconButtonBox, IconSize: theme.IconInline, Label: theme.Tr("收起协同", "Close sharing panel"), ChromeHover: true}).Margin(0, -theme.Space4, 0, 0).Clicked() {
					dismiss()
				}
			})
			fg := pal.TextSecondary
			if activeProblem != "" {
				fg = pal.Danger
			}
			ui.Text(c, desc).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(fg).FillWidth().Wrap().Margin(-theme.Space6, 0, 0, 0)
			if !guest {
				wc.renderInvite(c, path, n, nil, defaultRole, public, ready, busy, retry)
			} else {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
					if busy || retry {
						label := theme.Tr("重试", "Retry")
						if busy {
							label = theme.Tr("连接中…", "Connecting…")
						}
						if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "collab-invite", Label: label, Style: bui.ButtonPrimary, Loading: busy, Height: theme.ModalButtonHeight, Pill: true, Grow: 1, Truncate: true}).Clicked() && retry {
							n.copyOnConnect = false
							n.client.RetryNow()
						}
					}
					if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "collab-end", Label: theme.Tr("退出协同", "Leave session"), Style: bui.ButtonSecondary, Height: theme.ModalButtonHeight, Pill: true, Grow: 1}).Clicked() {
						wc.stop(path)
						if len(wc.notes) == 0 && len(wc.folders) == 0 {
							dismiss()
						}
					}
				})
			}
			if ready && n != nil {
				if snap.EndConsent {
					label := theme.Tr("结束时匿名通知发起人的插件", "Notify host plugins anonymously at end")
					detail := theme.Tr("仅当所有人同意时，发起人的插件才会收到本次协同已结束的信号。", "Only if everyone agrees, the host’s plugins learn that sharing ended. No names or note content.")
					if collabSwitch(c, "collab-end-consent", label, detail, &snap.ConsentGiven, snap.ConsentPending) && !n.client.SetEndConsent(snap.ConsentGiven) {
						wc.w.notify(theme.Tr("未能更改，请重试", "Couldn’t change this. Try again."), "warning")
					}
				}
				if !guest && (snap.Snapshots || wc.w.Plugins().HasSnapshotRenderer()) {
					label := theme.Tr("向访客分享图表快照", "Share chart snapshots")
					detail := theme.Tr("仅分享本次笔记中由源码生成的静态图。关闭后停止发送，已收到的图片无法收回。", "Share static images from this note’s source during this session. Turning this off stops future sharing. It cannot recall received images.")
					if collabSwitch(c, "collab-snapshots", label, detail, &snap.Snapshots, false) {
						n.client.SetSnapshots(snap.Snapshots)
					}
				}
			}
		})
		if ready && !guest {
			var onlineGuests []collab.PeerCursor
			for _, p := range snap.Peers {
				if !p.IsSelf {
					onlineGuests = append(onlineGuests, p)
				}
			}
			if len(onlineGuests) > 0 {
				bui.MenuDivider(c, pal.Hairline, 0)
				wc.renderOnlineGuestsSection(c, onlineGuests, "", func(peerID, guestID, reason string) {
					n.client.KickPeer(peerID, guestID, reason)
				})
			}
		}
		if hostActiveCard {
			bui.MenuDivider(c.Key("collab-note-end-div"), pal.Hairline, 0)
			ui.Box(c.Key("collab-note-end-wrap")).FillWidth().Padding(theme.Space8, theme.Space10).Children(func() {
				stopIcon := icons.Stop
				endLabel := theme.Tr("结束协同", "End sharing")
				if busy {
					endLabel = theme.Tr("取消协同", "Cancel sharing")
				}
				if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:      "collab-end",
					Label:   endLabel,
					Leading: &stopIcon,
					Style:   bui.ButtonDanger,
					Height:  theme.ModalButtonHeight,
				}).FillWidth().Clicked() {
					wc.stop(path)
					if len(wc.notes) == 0 && len(wc.folders) == 0 {
						dismiss()
					}
					if !busy {
						wc.w.notify(theme.Tr("协同结束，链接失效", "Sharing ended. Link expired."), "success")
					}
				}
			})
		}
	}

	var listFolders []string
	for _, d := range wc.sortedFolderDirs() {
		if activeFolder == nil || d != activeFolder.dir {
			listFolders = append(listFolders, d)
		}
	}
	var listPaths []string
	for _, p := range wc.sortedNotePaths() {
		if cn := wc.notes[p]; cn != nil && cn.ownedByFolder != "" {
			continue
		}
		if activeFolder != nil || p != path {
			listPaths = append(listPaths, p)
		}
	}
	if len(listFolders) > 0 || len(listPaths) > 0 {
		if path != "" || activeFolder != nil {
			bui.MenuDivider(c, pal.Hairline, 0)
		}
		wc.renderActiveNotesList(c, listFolders, listPaths, path == "" && activeFolder == nil, dismiss)
	}

	bui.MenuDivider(c, pal.Hairline, 0)
	ui.Row(c.Key("collab-footer")).FillWidth().Gap(theme.Space6).AlignItems(ui.Center).
		Padding(theme.Space4, theme.Space12).MinHeight(theme.HeightLarge).Children(func() {
		if path == "" && activeFolder == nil {
			if bui.IconButton(c, icons.Sliders, bui.IconButtonOptions{
				ID: "collab-settings", Tooltip: theme.Tr("协同设置", "Sharing settings"), Variant: bui.IconPlain,
			}).Clicked() {
				dismiss()
				wc.returnOpen = true
				wc.returnTo = path
				wc.w.OpenSettings(wc.w.modals.CollabTab)
			}
		}
		if path != "" && activeFolder == nil && n != nil && snap.Phase == collab.PhaseConnected {
			ui.Box(c).Size(theme.Space6, theme.Space6).Shrink(0).Radius(theme.RadiusPill).Background(pal.Success)
		}
		ui.Text(c, hint).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Grow(1).MinWidth(0).Wrap()
		if !wc.hasIntro() {
			if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
				ID: "collab-intro-replay", Label: theme.Tr("回看演示", "Replay demo"),
				Style: bui.ButtonLink, Height: theme.HeightCompact, PaddingX: theme.Space4, CompactText: true,
			}).Clicked() {
				wc.playIntro()
			}
		}
	})
}

func formatGuestLastSeen(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return theme.Tr("刚刚", "Just now")
	case d < time.Hour:
		return fmt.Sprintf(theme.Tr("%d 分钟前", "%dm ago"), int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf(theme.Tr("%d 小时前", "%dh ago"), int(d.Hours()))
	default:
		return t.Local().Format("01-02 15:04")
	}
}

func (wc *workspaceCollab) renderOnlineGuestsSection(c *ui.Context, guests []collab.PeerCursor, folderDir string, onKick func(peerID, guestID, reason string)) {
	pal := theme.Ocean()
	now := time.Now()
	var activeSess *editor.Session
	var activeSummaries map[string]string
	if activePath := wc.w.ActiveNotePath(); activePath != "" {
		if n := wc.notes[filepath.Clean(activePath)]; n != nil && n.session != nil {
			activeSess = n.session
			activeSummaries = activeSess.CollabPeerSummaries(now)
		}
	}
	ui.Column(c).FillWidth().Padding(theme.Space10, theme.Space12).Gap(theme.Space6).Children(func() {
		ui.Text(c, fmt.Sprintf(theme.Tr("在线访客（%d）", "Online guests (%d)"), len(guests))).
			FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
			FontWeight(theme.WeightControl).TextColor(pal.TextSecondary).PaddingX(theme.Space4)
		ui.Column(c).FillWidth().Gap(theme.Space4).Children(func() {
			for i, p := range guests {
				key := fmt.Sprintf("collab-guest-%d", i)
				guestKey := p.GuestID
				if guestKey == "" {
					guestKey = p.PeerID
				}
				displayName := wc.mgr.DisplayNameForGuest(p.GuestID, p.Name)
				dotColor := theme.CollabColor(p.ColorHex, pal)
				editingThis := wc.renamingGuestID != "" && wc.renamingGuestID == guestKey
				isEditing := p.IsActivelyEditing(now)

				ui.Row(c.Key(key)).FillWidth().AlignItems(ui.Center).Gap(theme.Space6).PaddingX(theme.Space4).Children(func() {
					dot := ui.Box(c).Size(theme.Space6, theme.Space6).Radius(theme.RadiusPill).Background(dotColor).Shrink(0)
					if isEditing {
						dot.Border(theme.Space2, dotColor.Alpha(0.35))
					}
					if editingThis {
						autoFocus := wc.renameAutoFocus
						wc.renameAutoFocus = false
						frame, field := bui.TextInput(c, &wc.renameDraft, bui.TextInputOptions{
							ID:          key + "-rename-input",
							Placeholder: theme.Tr("备注", "Alias"),
							AutoFocus:   autoFocus,
							Height:      theme.HeightCompact,
						})
						frame.Grow(1).MinWidth(0)
						commit := field.Submitted()
						if bui.IconButton(c, icons.Check, bui.IconButtonOptions{
							ID:      key + "-rename-save",
							Variant: bui.IconPlain,
							Tooltip: theme.Tr("保存备注", "Save alias"),
						}).Clicked() {
							commit = true
						}
						if bui.IconButton(c, icons.Close, bui.IconButtonOptions{
							ID:      key + "-rename-cancel",
							Variant: bui.IconPlain,
							Tooltip: theme.Tr("取消", "Cancel"),
						}).Clicked() {
							wc.renamingGuestID = ""
							wc.renameDraft = ""
						}
						if commit {
							if p.GuestID != "" {
								wc.mgr.SetGuestAlias(p.GuestID, wc.renameDraft)
							}
							wc.renamingGuestID = ""
							wc.renameDraft = ""
						}
						return
					}

					var subtitle string
					inCurrentNote := activeSummaries[p.PeerID] != ""
					if inCurrentNote {
						subtitle = activeSummaries[p.PeerID]
					} else if p.ActiveRelPath != "" {
						noteName := strings.TrimSuffix(filepath.Base(p.ActiveRelPath), filepath.Ext(p.ActiveRelPath))
						if isEditing {
							subtitle = fmt.Sprintf(theme.Tr("编辑「%s」", "Editing “%s”"), noteName)
						} else {
							subtitle = fmt.Sprintf(theme.Tr("查看「%s」", "Viewing “%s”"), noteName)
						}
					} else if isEditing {
						subtitle = theme.Tr("编辑中", "Editing")
					}
					deviceTags := collab.DeviceTags(p.DeviceHint)
					canJump := inCurrentNote || (folderDir != "" && p.ActiveRelPath != "")
					infoBtn := ui.ButtonBase(c.Key(key+"-jump")).Grow(1).MinWidth(0).Radius(theme.RadiusSM).
						Padding(theme.Space2, theme.Space4).AlignItems(ui.Center).Label(displayName)
					if canJump {
						infoBtn.Cursor(ui.CursorPointer)
						if infoBtn.Hovered() {
							infoBtn.Background(pal.Hover)
						}
						bui.Tooltip(c, infoBtn, theme.Tr("跳到协作者", "Go to collaborator"))
					}
					infoBtn.Children(func() {
						ui.Column(c).FillWidth().MinWidth(0).Gap(0).Children(func() {
							bui.FadeText(c, displayName).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
								FontWeight(theme.WeightControl).TextColor(pal.Text)
							if subtitle != "" || len(deviceTags) > 0 {
								subCol := pal.TextSecondary
								if isEditing {
									subCol = dotColor
								}
								ui.Row(c).FillWidth().MinWidth(0).Gap(theme.Space4).AlignItems(ui.Center).Children(func() {
									if subtitle != "" {
										bui.FadeText(c, subtitle).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
											TextColor(subCol).Shrink(1).MinWidth(0)
									}
									for _, tag := range deviceTags {
										bui.SemanticTag(c, bui.TagOptions{Label: tag, Compact: true, Truncate: true}).Shrink(1).MinWidth(0)
									}
								})
							}
						})
					})
					if canJump && infoBtn.Clicked() {
						if inCurrentNote && activeSess != nil {
							activeSess.JumpToCollabPeer(p.PeerID)
						} else if folderDir != "" && p.ActiveRelPath != "" {
							targetPath := filepath.Join(folderDir, filepath.FromSlash(p.ActiveRelPath))
							_ = wc.w.OpenNote(targetPath, 0)
						}
						wc.closePanel()
					}

					if p.GuestID != "" {
						if bui.IconButton(c, icons.Pencil, bui.IconButtonOptions{
							ID:      key + "-rename",
							Variant: bui.IconPlain,
							Tooltip: theme.Tr("修改备注", "Edit alias"),
						}).Clicked() {
							wc.renamingGuestID = guestKey
							if rec, ok := wc.mgr.GuestByID(p.GuestID); ok && rec.Alias != "" {
								wc.renameDraft = rec.Alias
							} else {
								wc.renameDraft = displayName
							}
							wc.renameAutoFocus = true
						}
					}

					isEdit := p.Role == collab.RoleEdit
					roleLabel := theme.Tr("只读", "Read-only")
					roleStyle := bui.ButtonSecondary
					if isEdit {
						roleLabel = theme.Tr("可编辑", "Edit")
						roleStyle = bui.ButtonAccentSoft
					}
					if p.GuestID != "" {
						if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
							ID:          key + "-role",
							Label:       roleLabel,
							Style:       roleStyle,
							Height:      theme.HeightCompact - 4,
							PaddingX:    theme.Space8,
							Pill:        true,
							CompactText: true,
						}).Clicked() {
							nextPolicy := collab.GuestPolicyEdit
							if isEdit {
								nextPolicy = collab.GuestPolicyView
							}
							wc.mgr.SetGuestPolicy(p.GuestID, nextPolicy)
						}
					} else {
						ui.Text(c, roleLabel).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).SingleLine()
					}

					if bui.IconButton(c, icons.LinkOff, bui.IconButtonOptions{
						ID:      key + "-kick",
						Variant: bui.IconPlain,
						Tooltip: theme.Tr("移出协同", "Remove from session"),
						Danger:  true,
					}).Clicked() {
						if onKick != nil {
							onKick(p.PeerID, p.GuestID, theme.Tr("发起人已将你移出", "Host removed you"))
						}
						wc.w.notify(fmt.Sprintf(theme.Tr("已移出「%s」", "Removed “%s”"), displayName), "success")
					}
				})
			}
		})
	})
}

func (wc *workspaceCollab) renderActiveNotesList(c *ui.Context, folderDirs, paths []string, standalone bool, dismiss func()) {
	pal := theme.Ocean()
	totalOther := len(folderDirs) + len(paths)
	title := fmt.Sprintf(theme.Tr("其他协同（%d）", "Other sessions (%d)"), totalOther)
	if standalone {
		title = fmt.Sprintf(theme.Tr("协同中（%d）", "Sharing (%d)"), totalOther)
	}
	padY := theme.Space10
	if standalone {
		padY = theme.Space12
	}
	totalAll := len(wc.folders)
	for _, n := range wc.notes {
		if n.ownedByFolder == "" {
			totalAll++
		}
	}
	ui.Column(c).FillWidth().Padding(padY, theme.Space8).Gap(theme.Space6).Children(func() {
		ui.Row(c).FillWidth().PaddingX(theme.Space8).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			bui.FadeText(c, title).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				FontWeight(theme.WeightControl).TextColor(pal.TextSecondary).Grow(1).MinWidth(0)
			if totalAll > 1 {
				if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:          "collab-stop-all",
					Label:       theme.Tr("全部结束", "End all"),
					Style:       bui.ButtonLink,
					Height:      theme.HeightCompact,
					PaddingX:    theme.Space4,
					CompactText: true,
				}).Clicked() {
					wc.stopAll()
				}
			}
			if standalone {
				if bui.IconButton(c, icons.Close, bui.IconButtonOptions{ID: "collab-dismiss", Size: theme.IconButtonBox, IconSize: theme.IconInline, Label: theme.Tr("收起协同", "Close sharing panel"), ChromeHover: true}).Margin(0, -theme.Space4, 0, 0).Clicked() {
					dismiss()
				}
			}
		})
		ui.Column(c).FillWidth().Gap(theme.Space2).Children(func() {
			for i, dir := range folderDirs {
				f := wc.folders[dir]
				if f == nil {
					continue
				}
				snap := f.client.Snapshot()
				itemReady := snap.Phase == collab.PhaseConnected
				itemName := filepath.Base(dir)
				meta := fmt.Sprintf(theme.Tr("%d 篇", "Notes: %d"), f.noteCount)
				dotColor := pal.Warning
				if itemReady || snap.Phase == collab.PhaseConnecting {
					dotColor = pal.Accent
				}
				rowKey := fmt.Sprintf("collab-folder-item-%d", i)
				ui.Row(c.Key(rowKey)).FillWidth().AlignItems(ui.Center).Gap(theme.Space4).Children(func() {
					jumpBtn := ui.ButtonBase(c.Key(rowKey + "-open")).Grow(1).MinWidth(0).Height(theme.HeightCompact).
						PaddingX(theme.Space8).Gap(theme.Space8).Radius(theme.RadiusMD).AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Label(itemName + theme.Tr("，文件夹，", ", folder, ") + meta)
					hov, prs := jumpBtn.Hovered(), jumpBtn.Pressed()
					bui.ChoiceRowSurface(jumpBtn, false, hov, prs, false)
					jumpBtn.Children(func() {
						ui.Box(c).Size(theme.Space6, theme.Space6).Radius(theme.RadiusPill).Background(dotColor).Shrink(0)
						bui.FadeText(c, itemName).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
							TextColor(pal.Text).Grow(1).MinWidth(0)
						bui.SemanticTag(c, bui.TagOptions{Label: theme.Tr("文件夹", "Folder"), Compact: true})
						ui.Text(c, meta).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
							TextColor(pal.TextSecondary).SingleLine().Shrink(0)
					})
					if jumpBtn.Clicked() {
						wc.activeFolderPanel = dir
						wc.code = inviteCode{}
						wc.codePath = ""
					}
					if itemReady {
						copyIcon := icons.LinkCopy
						copyTip := theme.Tr("复制文件夹链接", "Copy folder link")
						if wc.copiedPath == dir {
							if left := time.Until(wc.copiedUntil); left > 0 {
								c.After(left)
								copyIcon = icons.Check
								copyTip = theme.Tr("文件夹链接已复制", "Folder link copied")
							}
						}
						if bui.IconButton(c, copyIcon, bui.IconButtonOptions{
							ID:      rowKey + "-copy",
							Variant: bui.IconPlain,
							Tooltip: copyTip,
						}).Clicked() {
							wc.copyFolderInvite(dir, f.client)
						}
					}
					if bui.IconButton(c, icons.LinkOff, bui.IconButtonOptions{
						ID:      rowKey + "-stop",
						Variant: bui.IconPlain,
						Tooltip: theme.Tr("结束文件夹协同", "End folder sharing"),
						Danger:  true,
					}).Clicked() {
						wc.stopFolder(dir)
						wc.w.notify(fmt.Sprintf(theme.Tr("「%s」文件夹协同结束", "Stopped sharing folder “%s”"), itemName), "success")
					}
				})
			}
			for i, itemPath := range paths {
				n := wc.notes[itemPath]
				if n == nil {
					continue
				}
				snap := n.client.Snapshot()
				itemGuest := snap.Mode == collab.ModePlan1Guest
				itemReady := snap.Phase == collab.PhaseConnected
				itemName := files.DisplayName(filepath.Base(itemPath))
				if itemGuest && snap.NoteTitle != "" {
					itemName = snap.NoteTitle
				}
				meta := collabRowMeta(snap)
				dotColor := pal.Warning
				if itemReady || snap.Phase == collab.PhaseConnecting {
					dotColor = pal.Accent
				}
				rowKey := fmt.Sprintf("collab-item-%d", i)
				ui.Row(c.Key(rowKey)).FillWidth().AlignItems(ui.Center).Gap(theme.Space4).Children(func() {
					jumpBtn := ui.ButtonBase(c.Key(rowKey + "-open")).Grow(1).MinWidth(0).Height(theme.HeightCompact).
						PaddingX(theme.Space8).Gap(theme.Space8).Radius(theme.RadiusMD).AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Label(itemName + theme.Tr("，", ", ") + meta)
					hov, prs := jumpBtn.Hovered(), jumpBtn.Pressed()
					bui.ChoiceRowSurface(jumpBtn, false, hov, prs, false)
					jumpBtn.Children(func() {
						ui.Box(c).Size(theme.Space6, theme.Space6).Radius(theme.RadiusPill).Background(dotColor).Shrink(0)
						bui.FadeText(c, itemName).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
							TextColor(pal.Text).Grow(1).MinWidth(0)
						ui.Text(c, meta).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
							TextColor(pal.TextSecondary).SingleLine().Shrink(0)
					})
					if jumpBtn.Clicked() {
						wc.keepPanelOnSwitch = true
						wc.w.openCollabNotePath(itemPath)
					}
					if !itemGuest && itemReady {
						copyIcon := icons.LinkCopy
						copyTip := theme.Tr("复制邀请链接", "Copy invite link")
						if wc.copiedPath == itemPath {
							if left := time.Until(wc.copiedUntil); left > 0 {
								c.After(left)
								copyIcon = icons.Check
								copyTip = theme.Tr("邀请链接已复制", "Invite link copied")
							}
						}
						if bui.IconButton(c, copyIcon, bui.IconButtonOptions{
							ID:      rowKey + "-copy",
							Variant: bui.IconPlain,
							Tooltip: copyTip,
						}).Clicked() {
							wc.copyInvite(itemPath, n.client)
						}
					}
					endTip := theme.Tr("结束协同", "End sharing")
					if itemGuest {
						endTip = theme.Tr("退出协同", "Leave session")
					}
					if bui.IconButton(c, icons.LinkOff, bui.IconButtonOptions{
						ID:      rowKey + "-stop",
						Variant: bui.IconPlain,
						Tooltip: endTip,
						Danger:  true,
					}).Clicked() {
						wc.stop(itemPath)
						if !itemGuest {
							wc.w.notify(fmt.Sprintf(theme.Tr("「%s」协同结束", "Stopped sharing “%s”"), itemName), "success")
						}
					}
				})
			}
		})
	})
}

func (w *Workspace) openCollabNotePath(path string) {
	clean := filepath.Clean(path)
	if clean == "" {
		return
	}
	w.mu.RLock()
	nb := w.state.Folder
	w.mu.RUnlock()
	if nb != "" && isSameOrDescendant(clean, nb) {
		_ = w.openNoteInternal(clean, false, true, 0)
		return
	}
	if err := w.OpenExternalFile(clean); err != nil {
		w.setNotice(err.Error())
	}
}

func (w *Workspace) renderCollabSettings(c *ui.Context) {
	if !w.collaborationEnabled() {
		return
	}
	wc := w.ensureCollab()
	if wc.settings == nil {
		w.collabSettingsChanged(true)
	}
	d := wc.settings
	pal := theme.Ocean()
	cfg := wc.mgr.Config()
	submit := false
	ui.Column(c.Key("collab-settings-body")).FillWidth().Gap(theme.Space12).Children(func() {
		bui.SettingsGroup(c, theme.Tr("邀请范围", "Access"), nil, func() {
			bui.SettingsRowFrame(ui.Row(c)).PaddingY(theme.Space10).Children(func() {
				label := theme.Tr("公网协同", "Online sharing")
				ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space4).Children(func() {
					ui.Text(c, label).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightControl).TextColor(pal.Text)
					if !d.public {
						hint := theme.Tr("仅局域网，跨网须自部署。", "LAN only. Other networks need a self-hosted server.")
						ui.Text(c, hint).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.TextSecondary).FillWidth().Wrap()
					}
				})
				if bui.SwitchWithOptions(c, bui.SwitchOptions{ID: "collab-public", Label: label, Value: &d.public, Disabled: d.checking}) {
					d.problem = ""
				}
			})
			if d.public {
				label := theme.Tr("自部署地址", "Server URL")
				bui.SettingsRowFrame(ui.Column(c)).AlignItems(ui.Start).Gap(theme.Space6).PaddingY(theme.Space10).Children(func() {
					ui.Text(c, label).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text)
					frame, field := bui.TextInput(c, &d.server, bui.TextInputOptions{ID: "collab-server", Label: label, Placeholder: "https://collab.example.com", Disabled: d.checking, Height: theme.HeightControl})
					frame.FillWidth().MinWidth(0)
					if field.Changed() {
						d.problem = ""
					}
					submit = field.Submitted()
				})
			}
		})
		ui.Text(c, theme.Tr("加入与同步需本机 Block 在线且开启协同。", "Joining and sync require Block online with sharing on.")).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.TextSecondary).FillWidth().Wrap()
		if d.problem != "" {
			ui.Text(c.Key("collab-settings-problem"), d.problem).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.Danger).FillWidth().Wrap()
		}
		if _, changed, _ := d.accessChange(cfg); changed {
			hosts := wc.mgr.HostedNotes()
			activeClean := ""
			if cur := w.ActiveNotePath(); cur != "" {
				activeClean = filepath.Clean(cur)
			}
			restart := activeClean != "" && slices.Contains(hosts, activeClean)
			label := theme.Tr("保存并返回", "Save & return")
			if restart {
				label = theme.Tr("保存并复制新链接", "Save & copy new link")
			}
			if d.checking {
				label = theme.Tr("连接中…", "Connecting…")
			}
			ui.Column(c.Key("collab-settings-save-bar")).FillWidth().AlignItems(ui.End).Gap(theme.Space8).Children(func() {
				folders := len(wc.mgr.HostedFolders())
				if len(hosts) > 0 || folders > 0 {
					warning := theme.Tr("原链接失效，已共享的笔记和文件夹将停止协同。", "Existing links expire. Shared notes and folders stop sharing.")
					if restart {
						warning = theme.Tr("原链接失效，仅重新共享当前笔记。其他笔记和文件夹将停止协同。", "Links expire. Only this note is shared again. Other notes and folders stop sharing.")
						if len(hosts) == 1 && folders == 0 {
							warning = theme.Tr("保存后原邀请失效。", "Saving revokes the old invite.")
						}
					}
					ui.Text(c, warning).FillWidth().FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Wrap()
				}
				btn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "collab-save", Label: label, Style: bui.ButtonPrimary, Pill: true, Loading: d.checking, Height: theme.HeightLarge})
				if (btn.Clicked() || submit) && !d.checking {
					wc.saveSettings(d)
				}
			})
		}
		wc.renderRememberedGuestsSettings(c, d)
	})
}

func (wc *workspaceCollab) renderRememberedGuestsSettings(c *ui.Context, d *collabSettings) {
	pal := theme.Ocean()
	allGuests := wc.mgr.ListGuests()
	policies := []collab.GuestPolicy{collab.GuestPolicyFollow, collab.GuestPolicyEdit, collab.GuestPolicyView, collab.GuestPolicyDeny}
	header := fmt.Sprintf(theme.Tr("已记录访客（%d）", "Saved guests (%d)"), len(allGuests))
	bui.SettingsGroup(c.Key("collab-remembered-guests"), header, nil, func() {
		bui.SettingsRowFrame(ui.Row(c)).PaddingY(theme.Space8).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
			frame, _ := bui.TextInput(c, &d.guestSearch, bui.TextInputOptions{
				ID:          "collab-guests-search",
				Placeholder: theme.Tr("备注、昵称或设备", "Alias, name or device"),
				Height:      theme.HeightCompact,
			})
			frame.Grow(1).MinWidth(0)
			bui.SegmentedControlWithOptions(c, "collab-guests-filter", &d.guestFilter, []bui.SegmentOption{
				{Label: theme.Tr("全部", "All")},
				{Label: theme.Tr("已命名", "Named")},
				{Label: theme.Tr("已禁止", "Blocked")},
			}, bui.SegmentedControlOptions{TrackHeight: theme.HeightCompact})
		})

		query := strings.ToLower(strings.TrimSpace(d.guestSearch))
		var filtered []collab.GuestRecord
		for _, g := range allGuests {
			if d.guestFilter == 1 && strings.TrimSpace(g.Alias) == "" {
				continue
			}
			if d.guestFilter == 2 && g.Policy != collab.GuestPolicyDeny {
				continue
			}
			if query != "" {
				hay := strings.ToLower(g.Alias + " " + g.SelfName + " " + g.DeviceHint + " " + g.GuestID)
				if !strings.Contains(hay, query) {
					continue
				}
			}
			filtered = append(filtered, g)
		}

		if len(filtered) == 0 {
			emptyMsg := theme.Tr("打开链接即记录访客，可备注和授权。", "Opening the link records guests. Set aliases and access here.")
			if len(allGuests) > 0 {
				emptyMsg = theme.Tr("无匹配访客", "No matching guests")
			}
			ui.Row(c).FillWidth().Padding(theme.Space16, theme.Space12).Justify(ui.Center).Children(func() {
				ui.Text(c, emptyMsg).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Wrap()
			})
			return
		}

		for _, g := range filtered {
			rowKey := "collab-saved-guest-" + g.GuestID
			dotColor := theme.CollabColor(g.ColorHex, pal)
			displayName := g.DisplayName()
			editingThis := wc.renamingGuestID == g.GuestID
			var metaTags []string
			if g.Alias != "" && g.SelfName != "" && g.SelfName != g.Alias {
				metaTags = append(metaTags, g.SelfName)
			}
			if g.DeviceHint != "" {
				metaTags = append(metaTags, collab.DeviceTags(g.DeviceHint)...)
			}
			if seen := formatGuestLastSeen(g.LastSeenAt); seen != "" {
				metaTags = append(metaTags, seen)
			}

			row := bui.SettingsRowFrame(ui.Row(c.Key(rowKey))).PaddingY(theme.Space8).Gap(theme.Space8).AlignItems(ui.Center)
			policy := func() {
				active := slices.Index(policies, collab.NormalizeGuestPolicy(g.Policy))
				if bui.SegmentedControlWithOptions(c, rowKey+"-policy", &active, []bui.SegmentOption{
					{ID: rowKey + "-follow", Label: theme.Tr("跟随", "Inherit"), Tooltip: theme.Tr("跟随分享", "Inherit access")},
					{ID: rowKey + "-edit", Label: theme.Tr("可编辑", "Edit"), Tooltip: theme.Tr("允许编辑", "Can edit")},
					{ID: rowKey + "-view", Label: theme.Tr("只读", "View"), Tooltip: theme.Tr("总是只读", "Always read-only")},
					{ID: rowKey + "-deny", Label: theme.Tr("禁止", "Block"), Tooltip: theme.Tr("禁止访问", "Block access")},
				}, bui.SegmentedControlOptions{AccessibilityLabel: displayName + theme.Tr("的权限", " access"), TrackHeight: theme.HeightChrome}) {
					wc.mgr.SetGuestPolicy(g.GuestID, policies[active])
				}
			}
			stack := row.Bounds().W > 0 && row.Bounds().W < theme.SettingsContentFloor
			row.Children(func() {
				ui.Box(c).Size(theme.Space8, theme.Space8).Radius(theme.RadiusPill).Background(dotColor).Shrink(0)
				if editingThis {
					autoFocus := wc.renameAutoFocus
					wc.renameAutoFocus = false
					frame, field := bui.TextInput(c, &wc.renameDraft, bui.TextInputOptions{
						ID:          rowKey + "-input",
						Placeholder: theme.Tr("备注", "Alias"),
						AutoFocus:   autoFocus,
						Height:      theme.HeightCompact,
					})
					frame.Grow(1).MinWidth(0)
					commit := field.Submitted()
					if bui.IconButton(c, icons.Check, bui.IconButtonOptions{
						ID:      rowKey + "-save",
						Variant: bui.IconPlain,
						Tooltip: theme.Tr("保存备注", "Save alias"),
					}).Clicked() {
						commit = true
					}
					if bui.IconButton(c, icons.Close, bui.IconButtonOptions{
						ID:      rowKey + "-cancel",
						Variant: bui.IconPlain,
						Tooltip: theme.Tr("取消", "Cancel"),
					}).Clicked() {
						wc.renamingGuestID = ""
						wc.renameDraft = ""
					}
					if commit {
						wc.mgr.SetGuestAlias(g.GuestID, wc.renameDraft)
						wc.renamingGuestID = ""
						wc.renameDraft = ""
					}
				} else {
					ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
						bui.FadeText(c, displayName).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
							FontWeight(theme.WeightControl).TextColor(pal.Text)
						if len(metaTags) > 0 {
							ui.Row(c).FillWidth().MinWidth(0).Gap(theme.Space4).AlignItems(ui.Center).Clip().Children(func() {
								for _, t := range metaTags {
									bui.SemanticTag(c, bui.TagOptions{Label: t, Compact: true, Truncate: true}).Shrink(1).MinWidth(0)
								}
							})
						}
					})
					if bui.IconButton(c, icons.Pencil, bui.IconButtonOptions{
						ID:      rowKey + "-rename",
						Variant: bui.IconPlain,
						Tooltip: theme.Tr("修改备注", "Edit alias"),
					}).Clicked() {
						wc.renamingGuestID = g.GuestID
						if g.Alias != "" {
							wc.renameDraft = g.Alias
						} else {
							wc.renameDraft = displayName
						}
						wc.renameAutoFocus = true
					}
				}

				if !stack {
					policy()
				}
				if bui.IconButton(c, icons.Trash, bui.IconButtonOptions{
					ID:      rowKey + "-delete",
					Variant: bui.IconPlain,
					Tooltip: theme.Tr("移除记录", "Remove record"),
					Danger:  true,
				}).Clicked() {
					if wc.renamingGuestID == g.GuestID {
						wc.renamingGuestID = ""
						wc.renameDraft = ""
					}
					wc.mgr.DeleteGuest(g.GuestID)
				}
			})
			if stack {
				ui.Row(c.Key(rowKey+"-access")).FillWidth().Justify(ui.End).Padding(0, 0, theme.Space8, 0).Children(policy)
			}
		}
	})
}

func collabSwitch(c *ui.Context, id, label, detail string, value *bool, pending bool) bool {
	changed := false
	ui.Row(c.Key(id + "-row")).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
		ui.Text(c, label).Grow(1).MinWidth(0).Wrap().FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(theme.Ocean().Text)
		changed = bui.SwitchWithOptions(c, bui.SwitchOptions{ID: id, Label: label, Tooltip: detail, Value: value, Size: bui.SwitchCompact, Loading: pending})
	})
	return changed
}
