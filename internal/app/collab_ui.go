package app

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"block/internal/collab"
	"block/internal/files"
	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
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
	return w.collab != nil && (w.collab.invite != nil || w.collab.panelPath != "")
}

func (w *Workspace) collabLive(path string) bool {
	return w.collab != nil && w.collab.notes[path] != nil && w.collab.notes[path].phase == collab.PhaseConnected
}

type collabTitlebarSummary struct {
	Active     bool
	StatusText string
	Peers      []collab.PeerCursor
}

func (w *Workspace) collabSummaryForTitlebar(path string) collabTitlebarSummary {
	if w.collab == nil || w.collab.notes[path] == nil {
		return collabTitlebarSummary{}
	}
	s := w.collab.notes[path].client.Snapshot()
	label := theme.Tr("协同中", "Sharing")
	switch s.Phase {
	case collab.PhaseConnected:
		if s.Role == collab.RoleView {
			label = theme.Tr("只读协同", "Viewing")
		} else if len(s.Peers) > 1 {
			label = fmt.Sprintf(theme.Tr("%d 人协同", "%d online"), len(s.Peers))
		}
	case collab.PhaseConnecting:
		label = theme.Tr("连接中…", "Connecting…")
	case collab.PhaseRevoked:
		label = theme.Tr("协同已结束", "Sharing ended")
	default:
		label = theme.Tr("协同暂停", "Paused")
	}
	if s.Phase != collab.PhaseConnected {
		s.Peers = nil
	}
	return collabTitlebarSummary{Active: true, StatusText: label, Peers: s.Peers}
}

func renderTitlebarCollabPill(c *ui.Context, p TitlebarProps) {
	if p.OnToggleCollab == nil || p.MenuState == nil {
		return
	}
	m := p.MenuState
	pal := theme.Ocean()
	label := theme.Tr("开启协同", "Share")
	access := theme.Tr("开启协同并复制链接", "Start sharing and copy link")
	if p.CollabActive {
		label, access = p.CollabStatusText, theme.Tr("查看协同状态", "Manage collaboration")
	}
	btn := ui.ButtonBase(c.Key("titlebar-collab")).Height(theme.HeightChrome).PaddingX(theme.Space8).Gap(theme.Space6).AlignItems(ui.Center).Radius(theme.RadiusPill).Cursor(ui.CursorPointer).Label(access)
	hover, press := btn.Hovered(), btn.Pressed()
	if b := btn.Bounds(); b.W > 0 {
		m.CollabAnchor = b
	}
	if hover && !p.CollabActive && !p.CollabOpen && !m.anyOpen() {
		now := time.Now()
		if m.collabHoverSince.IsZero() {
			m.collabHoverSince = now
		}
		if wait := 320*time.Millisecond - now.Sub(m.collabHoverSince); wait > 0 {
			c.After(wait)
		} else {
			m.collabPreview = true
			m.collabLeaveAfter = now.Add(250 * time.Millisecond)
		}
	} else {
		m.collabHoverSince = time.Time{}
		if p.CollabActive || p.CollabOpen || m.anyOpen() {
			m.collabPreview = false
		}
	}
	bg, fg := ui.Transparent, pal.Text
	switch {
	case len(p.CollabPeers) != 0:
		bg, fg = pal.Accent.Alpha(0.13), pal.AccentHover
		if p.CollabOpen || hover || press {
			bg = pal.Accent.Alpha(0.21)
		}
	case p.CollabOpen || press || m.collabPreview:
		bg = pal.Selected
	case hover || p.CollabActive:
		bg = pal.Hover
	}
	bui.AnimateSurfaceColors(btn, bg, ui.Transparent, false)
	bui.TactileButton(btn, hover, press, false)
	btn.Children(func() {
		if p.CollabActive {
			if len(p.CollabPeers) == 0 {
				ui.Box(c).Size(theme.Space8, theme.Space8).Radius(theme.RadiusPill).Background(pal.TextSecondary).Shrink(0)
			}
			for _, peer := range p.CollabPeers[:min(3, len(p.CollabPeers))] {
				ui.Box(c).Size(theme.Space8, theme.Space8).Radius(theme.RadiusPill).Background(theme.CollabColor(peer.ColorHex, pal)).Shrink(0)
			}
		} else {
			icons.Draw(c, icons.TbLink, theme.IconChrome, pal.MinimalIconColors(pal.TextSecondary))
		}
		ui.Text(c, label).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(fg).SingleLine()
	})
	bui.Probe(btn, "titlebar-collab")
	if btn.RightClicked() {
		m.collabPreview = false
		p.toggleToolPin(toolCollab)
	} else if btn.Clicked() {
		m.collabPreview = false
		p.OnToggleCollab()
	}
}

func (w *Workspace) renderCollabOverlay(c *ui.Context, path string, canShow bool) {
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
		role := theme.Tr("一起编辑", "edit together")
		if link.Role == collab.RoleView {
			role = theme.Tr("只读查看", "view only")
		}
		ok, _ := bui.ConfirmDialog(c, &open, bui.ConfirmDialogOptions{ID: "collab-join", Width: 400, Title: fmt.Sprintf(theme.Tr("加入「%s」？", "Join “%s”?"), name), Description: fmt.Sprintf(theme.Tr("来自 %s 的邀请，加入后可%s。", "Invitation from %s · %s"), u.Host, role), ConfirmLabel: theme.Tr("加入协同", "Join")})
		if !open {
			wc.invite = nil
		}
		if ok {
			wc.join(link)
		}
		return
	}
	// Closing settings from within its own frame can already have restored the panel.
	if !canShow && !w.modals.IsSettingsOpen() && w.collab != nil && w.collab.panelPath == path && path != "" && w.wasInSettings {
		return
	}
	if !canShow || path == "" || m.anyOpen() || w.modals.HasActiveModal() || w.hasActivePluginModal() {
		m.collabPreview = false
		if w.collab != nil && w.collab.panelPath != "" {
			w.collab.show("")
		}
		return
	}
	if !m.collabPreview && (w.collab == nil || w.collab.panelPath != path) {
		return
	}
	wc := w.ensureCollab()
	preview := m.collabPreview && wc.panelPath == ""
	dismiss := func() { m.collabPreview = false; wc.show("") }
	bui.WithMenuScale(1, func() {
		anchor := m.CollabAnchor
		if anchor.W == 0 {
			vw, _ := bui.MenuViewport(c)
			anchor = ui.Rect{X: vw - theme.Space24, Y: theme.GlassTitlebarHeight, W: 1, H: 1}
		}
		spec := bui.PlaceBelow(anchor).WithAlignX(bui.AlignX{Kind: bui.AlignRight}).WithGap(bui.MenuPx(theme.Space8))
		estHeight := bui.MenuPx(186)
		if n := wc.notes[path]; n != nil && n.phase == collab.PhaseConnected {
			if wc.code.link == "" && n.client.Snapshot().Mode != collab.ModePlan1Guest {
				wc.code.set(wc.mgr.BuildInviteURL(n.client, collab.RoleEdit))
			}
			if wc.code.bitmap != nil {
				estHeight = bui.MenuPx(392)
			}
		}
		panel := func() {
			bui.FloatingMenuPanel(c, bui.FloatingMenuPanelOptions{ID: "collab-panel", Spec: spec, Width: bui.MenuPx(352), EstHeight: estHeight, Role: ui.RoleDialog, NoPadding: true, Inline: preview, OnClose: dismiss}, func(card ui.Element, layout bui.FloatingMenuLayout) {
				if preview {
					if card.Hovered() {
						m.collabLeaveAfter = time.Now().Add(250 * time.Millisecond)
					}
					if wait := time.Until(m.collabLeaveAfter); wait <= 0 {
						dismiss()
						return
					} else {
						c.After(wait)
					}
				}
				card.Label(theme.Tr("实时协同", "Collaboration")).Children(func() {
					if layout.MaxHeight < estHeight {
						bui.Scroll(c.Key("collab-panel-scroll")).Column().FillWidth().MaxHeight(layout.MaxHeight).Children(func() { wc.renderPanel(c, path, dismiss) })
					} else {
						wc.renderPanel(c, path, dismiss)
					}
				})
			})
		}
		if preview {
			ui.Overlay(c, panel)
		} else {
			panel()
		}
	})
}

func (wc *workspaceCollab) renderPanel(c *ui.Context, path string, dismiss func()) {
	pal := theme.Ocean()
	n := wc.notes[path]
	var snap collab.ClientSnapshot
	if n != nil {
		snap = n.client.Snapshot()
	}
	guest := snap.Mode == collab.ModePlan1Guest
	public := snap.Mode == collab.ModePlan2Connect || n == nil && wc.mgr.Config().PublicEnabled
	name := files.DisplayName(filepath.Base(path))
	if guest && snap.NoteTitle != "" {
		name = snap.NoteTitle
	}
	heading := fmt.Sprintf(theme.Tr("一起编辑「%s」", "Share “%s”"), name)
	desc := theme.Tr("仅同一局域网内拿到链接的人可编辑。", "Only people on this network with the link can edit.")
	if public {
		desc = theme.Tr("拿到链接的人可通过公网一起编辑。", "Anyone with the link can edit over the internet.")
	}
	hint := theme.Tr("请保持本机 Block 在线", "Keep Block online on this device")
	if guest {
		hint = theme.Tr("发起人需保持 Block 在线", "The host must keep Block online")
	}
	busy := snap.Phase == collab.PhaseConnecting
	ready := snap.Phase == collab.PhaseConnected
	retry := false
	switch {
	case busy:
		heading = theme.Tr("正在连接…", "Connecting…")
	case ready:
		heading = fmt.Sprintf(theme.Tr("「%s」协同中", "Sharing “%s”"), name)
		if !guest && wc.code.bitmap != nil {
			desc = theme.Tr("同一局域网内，扫码或打开链接即可编辑。", "Scan or open the link on this network to edit.")
			if public {
				desc = theme.Tr("任何人扫码或打开链接都可通过公网编辑。", "Anyone can scan or open this link to edit online.")
			}
		}
		if guest {
			desc = theme.Tr("你可以和发起人一起编辑这篇笔记。", "You can edit this note together.")
			if snap.Role == collab.RoleView {
				desc = theme.Tr("你可以实时查看这篇笔记。", "You can view this note in real time.")
			}
		}
		if len(snap.Peers) == 2 {
			heading = fmt.Sprintf(theme.Tr("正在与%s协同", "Editing with %s"), snap.Peers[1].Name)
		} else if len(snap.Peers) > 2 {
			heading = fmt.Sprintf(theme.Tr("%d 人正在协同", "%d people online"), len(snap.Peers))
		}
	case snap.Mode == collab.ModePlan1Host && snap.Phase == collab.PhaseHostOffline:
		heading = theme.Tr("协同已暂停", "Sharing paused")
		desc = theme.Tr("重新连上局域网后会自动继续。", "Sharing will resume when you rejoin the local network.")
		hint = theme.Tr("本机已离线", "This device is offline")
	case snap.Phase == collab.PhaseRevoked:
		heading = theme.Tr("邀请已失效", "Invitation expired")
		desc = theme.Tr("请向发起人索取新的邀请链接。", "Ask the host for a new link.")
	case snap.Phase == collab.PhaseIncompatible:
		heading = theme.Tr("暂时无法协同", "Cannot connect")
		desc = theme.Tr("请将 Block 和协同服务更新到最新版本。", "Update Block and the sharing service.")
	case n != nil:
		heading = theme.Tr("协同已暂停", "Sharing paused")
		desc = theme.Tr("暂时无法连接，网络恢复后会自动重试。", "Reconnecting automatically when the network returns.")
		if guest {
			desc = theme.Tr("暂时连不上发起人的 Block，正在自动重试。", "Waiting for the host to come back online.")
		}
		retry = true
	}
	if wc.problem != "" {
		desc = wc.problem
	}
	ui.Column(c).FillWidth().Padding(theme.Space16).Gap(theme.Space16).Children(func() {
		ui.Row(c).FillWidth().Gap(theme.Space10).AlignItems(ui.Start).Children(func() {
			icons.Draw(c, icons.Note, theme.Space24, pal.DuoIconColors(pal.TextSecondary))
			ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space4).Children(func() {
				ui.Text(c, heading).FontSize(theme.FontHeading).FixedLineHeight(theme.LineHeading).FontWeight(theme.WeightTitle).TextColor(pal.Text).SingleLine().Ellipsis("…").FillWidth()
				fg := pal.TextSecondary
				if wc.problem != "" {
					fg = pal.Danger
				}
				ui.Text(c, desc).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(fg).FillWidth().Wrap()
			})
			if bui.IconButton(c, icons.Close, bui.IconButtonOptions{ID: "collab-dismiss", Size: theme.HeightChrome, Label: theme.Tr("收起协同", "Close"), ChromeHover: true}).Clicked() {
				dismiss()
			}
		})
		if ready && !guest && wc.code.bitmap != nil {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				qr := ui.Image(c, wc.code.bitmap).Size(176, 176).Radius(theme.RadiusMD).Label(theme.Tr("手机扫码，用浏览器打开笔记", "Scan to open in a browser"))
				bui.Probe(qr, "collab-qr")
			})
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			if n == nil || !guest && ready || retry || busy {
				label := theme.Tr("开启协同并复制链接", "Share and Copy Link")
				icon := icons.TbLink
				style := bui.ButtonPrimary
				switch {
				case busy:
					label = theme.Tr("连接中…", "Connecting…")
				case retry:
					label = theme.Tr("立即重试", "Retry")
					icon = icons.Refresh
				case ready:
					label = theme.Tr("复制邀请链接", "Copy Link")
					if left := time.Until(wc.copiedUntil); left > 0 {
						c.After(left)
						label = theme.Tr("邀请链接已复制", "Link Copied")
						icon = icons.Check
						style = bui.ButtonAccentSoft
					}
				}
				button := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "collab-invite", Label: label, Leading: &icon, Style: style, Loading: busy, Height: theme.HeightLarge, Pill: true, Grow: 1, Truncate: true})
				if button.Clicked() && !busy {
					if n == nil {
						wc.show(path)
						wc.start(path)
					} else if retry {
						n.copyOnConnect = !guest
						n.client.RetryNow()
					} else {
						wc.copyInvite(path, n.client)
					}
				}
			}
			if n != nil {
				label := theme.Tr("结束协同", "End Sharing")
				if guest {
					label = theme.Tr("退出协同", "Leave")
				} else if busy {
					label = theme.Tr("取消", "Cancel")
				}
				if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "collab-end", Label: label, Style: bui.ButtonSecondary, Height: theme.HeightLarge, Pill: true}).Clicked() {
					wc.stop(path)
					if !guest && !busy {
						wc.w.notify(theme.Tr("协同已结束，原链接已失效", "Sharing ended. The link has expired."), "success")
					}
				}
			}
		})
	})
	bui.MenuDivider(c, pal.Hairline, 0)
	ui.Row(c).FillWidth().Padding(theme.Space8, theme.Space16).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, hint).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Grow(1).MinWidth(0).Wrap()
		if !guest {
			icon := icons.LinkOpen
			if bui.ActionButton(c, "collab-settings", theme.Tr("协同设置", "Settings"), &icon, bui.ButtonLink, false).Clicked() {
				dismiss()
				wc.returnTo = path
				wc.w.OpenSettings("collab")
			}
		}
	})
}

func (w *Workspace) renderCollabSettings(c *ui.Context) {
	wc := w.ensureCollab()
	if wc.settings == nil {
		w.collabSettingsChanged(true)
	}
	d := wc.settings
	pal := theme.Ocean()
	cfg := wc.mgr.Config()
	submit := false
	ui.Column(c.Key("collab-settings-body")).FillWidth().Gap(theme.Space12).Children(func() {
		bui.SettingsGroup(c, theme.Tr("邀请范围", "Invitation access"), nil, func() {
			bui.SettingsRowFrame(ui.Row(c)).PaddingY(theme.Space10).Children(func() {
				label := theme.Tr("允许公网协同", "Allow internet access")
				ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space4).Children(func() {
					ui.Text(c, label).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightControl).TextColor(pal.Text)
					hint := theme.Tr("默认仅限同一局域网。开启后可通过自部署服务邀请其他网络的人。", "By default, invitations work on your local network. Use your own server to invite others over the internet.")
					if d.public {
						hint = theme.Tr("通过你自己部署的服务，邀请其他网络的人一起编辑。", "Use your own server to collaborate across networks.")
					}
					ui.Text(c, hint).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.TextSecondary).FillWidth().Wrap()
				})
				if bui.SwitchWithOptions(c, bui.SwitchOptions{ID: "collab-public", Label: label, Value: &d.public, Disabled: d.checking}) {
					d.problem = ""
				}
			})
			if d.public {
				label := theme.Tr("自部署服务地址", "Server address")
				bui.SettingsRow(c, label, func() {
					frame, field := bui.TextInput(c, &d.server, bui.TextInputOptions{ID: "collab-server", Label: label, Placeholder: "https://collab.example.com", Disabled: d.checking, Height: theme.HeightControl})
					frame.Grow(1).MinWidth(0).MaxWidth(380)
					if field.Changed() {
						d.problem = ""
					}
					submit = field.Submitted()
				})
			}
		})
		ui.Text(c, theme.Tr("只有这台电脑上的 Block 在线，且你已为笔记开启协同，受邀人才能加入和同步。", "Guests can join and sync only while Block is online here and sharing is enabled for the note.")).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.TextSecondary).FillWidth().Wrap()
		if d.problem != "" {
			ui.Text(c, d.problem).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.Danger).FillWidth().Wrap()
		}
		if d.public == cfg.PublicEnabled && (!d.public || strings.TrimSpace(d.server) == cfg.PublicServer) {
			return
		}
		hosts := wc.mgr.HostedNotes()
		restart := slices.Contains(hosts, w.ActiveNotePath())
		label := theme.Tr("保存并返回", "Save and Return")
		if restart {
			label = theme.Tr("保存并复制新链接", "Save and Copy New Link")
		}
		if d.checking {
			label = theme.Tr("正在连接…", "Connecting…")
		}
		ui.Row(c).FillWidth().Justify(ui.End).AlignItems(ui.Center).Gap(theme.Space12).Children(func() {
			if len(hosts) > 0 {
				warning := theme.Tr("原邀请链接会失效，其他笔记将结束协同。", "Existing links will expire. Sharing will end for other notes.")
				if restart && len(hosts) == 1 {
					warning = theme.Tr("保存后，当前笔记的原邀请链接将失效。", "Saving will invalidate the current invitation link.")
				}
				ui.Text(c, warning).Grow(1).MinWidth(0).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Wrap()
			}
			btn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "collab-save", Label: label, Style: bui.ButtonPrimary, Pill: true, Loading: d.checking, Height: theme.HeightLarge})
			if btn.Clicked() || submit {
				wc.saveSettings(d)
			}
		})
	})
}
