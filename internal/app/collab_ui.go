package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"block/internal/collab"
	"block/internal/files"
	"block/internal/icons"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

func iconPtr(ic icons.Icon) *icons.Icon { return &ic }

func (w *Workspace) HasCollabModalOpen() bool {
	return w != nil && w.collab != nil && w.collab.ui.Open
}

func (w *Workspace) CloseCollabModal() {
	if w != nil && w.collab != nil {
		w.collab.ui.Open = false
	}
}

// RenderCollabModal renders the complete Ocean Paper self-hosted collaboration dialog.
func (w *Workspace) RenderCollabModal(c *ui.Context, activeTab string) {
	if w == nil || w.collab == nil || !w.collab.ui.Open {
		return
	}
	wc := w.collab
	pal := theme.Ocean()

	blockui.Dialog(c, "collab-modal", "实时协同", &wc.ui.Open, blockui.ModalLayout{
		Width:     640,
		MaxHeight: 680,
		Centered:  true,
	}, func() {
		rc := wc.mgr.ClientForNote(activeTab)
		var snap *collab.ClientSnapshot
		if rc != nil {
			s := rc.Snapshot()
			snap = &s
		}

		wc.ui.stateMu.Lock()
		busyLabel := wc.ui.BusyAction
		notice := wc.ui.StatusNotice
		noticeErr := wc.ui.StatusIsError
		speedtest := wc.ui.Speedtest
		diagRep := wc.ui.DiagReport
		adminOv := wc.ui.AdminOverview
		backupPath := wc.ui.LastBackupPath
		wc.ui.stateMu.Unlock()

		blockui.ModalBody(c, func() {
			// Header row: title + live phase pill + close button
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
						ui.Text(c, "实时协同").
							FontSize(theme.FontTitle).
							FixedLineHeight(theme.LineTitle).
							FontWeight(theme.WeightTitle).
							TextColor(pal.Text).
							SingleLine()
						renderCollabHeaderStatusBadge(c, pal, snap)
					})
					noteLabel := "当前未打开笔记"
					if strings.TrimSpace(activeTab) != "" {
						noteLabel = files.DisplayName(filepath.Base(activeTab))
					}
					ui.Text(c, "笔记："+noteLabel).
						FontSize(theme.FontSmall).
						FixedLineHeight(theme.LineSmall).
						TextColor(pal.TextSecondary).
						SingleLine().
						Ellipsis("…")
				})
				closeBtn := blockui.IconButton(c, icons.Close, blockui.IconButtonOptions{
					ID:          "collab-modal-close",
					Label:       "关闭协同面板",
					Tooltip:     "关闭 (Esc)",
					Size:        theme.HeightChrome,
					ChromeHover: true,
				})
				if closeBtn.Clicked() {
					wc.ui.Open = false
				}
			})

			// Primary 5-tab switcher
			blockui.SegmentedControlWithOptions(c, "collab-nav-tabs", &wc.ui.ActiveTab, []blockui.SegmentOption{
				{ID: "plan1", Label: "本机共享"},
				{ID: "plan2", Label: "自建中继"},
				{ID: "join", Label: "加入/离线"},
				{ID: "diag", Label: "连接诊断"},
				{ID: "security", Label: "安全与协议"},
			}, blockui.SegmentedControlOptions{
				FillWidth: true,
			})

			// Busy / feedback banner if present
			if busyLabel != "" || notice != "" {
				renderCollabStatusStrip(c, pal, busyLabel, notice, noticeErr)
			}

			// Protocol mismatch warning banner if applicable
			if snap != nil && snap.Phase == collab.PhaseIncompatible {
				renderCollabMismatchBanner(c, pal, snap)
			}

			switch wc.ui.ActiveTab {
			case collabTabPlan1:
				renderCollabPlan1Tab(c, pal, wc, activeTab, rc, snap)
			case collabTabPlan2:
				renderCollabPlan2Tab(c, pal, wc, activeTab, rc, snap, speedtest, adminOv, backupPath)
			case collabTabJoin:
				renderCollabJoinTab(c, pal, wc, activeTab, rc, snap)
			case collabTabDiag:
				renderCollabDiagTab(c, pal, wc, activeTab, snap, diagRep)
			case collabTabSecurity:
				renderCollabSecurityTab(c, pal, wc, rc, snap)
			}
		})
	})
}

func renderCollabHeaderStatusBadge(c *ui.Context, pal theme.Palette, snap *collab.ClientSnapshot) {
	label := "未开启"
	bg := pal.Hover
	fg := pal.TextSecondary
	dot := pal.Placeholder

	if snap != nil {
		switch snap.Phase {
		case collab.PhaseConnected:
			label = fmt.Sprintf("已连接 · %d 人在线", len(snap.Peers))
			bg = pal.SuccessSurface
			fg = pal.Success
			dot = pal.Success
		case collab.PhaseReconnecting:
			label = fmt.Sprintf("重连中 (第 %d 次)", max(snap.ReconnectAttempt, 1))
			bg = pal.WarningSurface
			fg = pal.Warning
			dot = pal.Warning
		case collab.PhaseHostOffline:
			label = "房主离线 · 每 15 秒探测"
			bg = pal.WarningSurface
			fg = pal.Warning
			dot = pal.Warning
		case collab.PhaseReconnectStop:
			label = "已暂停自动重连"
			bg = pal.DangerSurface
			fg = pal.Danger
			dot = pal.Danger
		case collab.PhaseIncompatible:
			label = "协议不兼容"
			bg = pal.DangerSurface
			fg = pal.Danger
			dot = pal.Danger
		case collab.PhaseRevoked:
			label = "访问口令已重置"
			bg = pal.DangerSurface
			fg = pal.Danger
			dot = pal.Danger
		default:
			label = "正在握手…"
			bg = pal.Selected
			fg = pal.Accent
			dot = pal.Accent
		}
		if snap.Role == collab.RoleView && snap.Phase == collab.PhaseConnected {
			label += " · 只读"
		}
	}

	ui.Row(c).Padding(theme.Space2, theme.Space8).Gap(theme.Space6).AlignItems(ui.Center).
		Radius(theme.RadiusPill).Background(bg).Shrink(0).Children(func() {
		ui.Box(c).Size(theme.Space6, theme.Space6).Radius(theme.RadiusPill).Background(dot).Shrink(0)
		ui.Text(c, label).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(fg).SingleLine()
	})
}

func renderCollabStatusStrip(c *ui.Context, pal theme.Palette, busyLabel, notice string, isErr bool) {
	text := busyLabel
	bg := pal.Selected
	fg := pal.Accent
	if text == "" {
		text = notice
		if isErr {
			bg = pal.DangerSurface
			fg = pal.Danger
		} else {
			bg = pal.SuccessSurface
			fg = pal.Success
		}
	}
	ui.Row(c).FillWidth().Padding(theme.Space8, theme.Space12).Gap(theme.Space8).AlignItems(ui.Center).
		Radius(theme.RadiusMD).Background(bg).Children(func() {
		if busyLabel != "" {
			ui.Spinner(c).FontSize(theme.FontSmall).TextColor(fg).Shrink(0)
		}
		ui.Text(c, text).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
			TextColor(fg).Grow(1).MinWidth(0).Wrap()
	})
}

func renderCollabMismatchBanner(c *ui.Context, pal theme.Palette, snap *collab.ClientSnapshot) {
	ui.Column(c).FillWidth().Padding(theme.Space10, theme.Space12).Gap(theme.Space4).
		Radius(theme.RadiusMD).Background(pal.DangerSurface).Border(1, pal.Danger).Children(func() {
		ui.Text(c, "协同协议版本不兼容").
			FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Danger)
		detail := fmt.Sprintf("本地支持协议 %s–%s，服务器版本范围 %s–%s。",
			collab.ProtocolMinVersion, collab.ProtocolMaxVersion, snap.ServerMinProto, snap.ServerMaxProto)
		if snap.LastError != "" {
			detail = snap.LastError
		}
		ui.Text(c, detail+" 请升级客户端或中继服务端，当前已自动保护本地副本。").
			FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.Text).Wrap()
	})
}

// Tab 1: Plan 1 Host + Invite + Tunnel -------------------------------------------------------

func renderCollabPlan1Tab(c *ui.Context, pal theme.Palette, wc *workspaceCollab, activeTab string, rc *collab.RoomClient, snap *collab.ClientSnapshot) {
	hostActive := rc != nil && snap != nil && snap.Mode == collab.ModePlan1Host
	hs := wc.mgr.HostStatus(wc.selectedTunnelKind())

	// Top CTA card
	ui.Column(c).FillWidth().Gap(theme.Space10).Padding(theme.Space12).Radius(theme.RadiusLG).
		Background(pal.Card).Border(1, pal.BtnBorder).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
				ui.Text(c, "方案一：以本机 Block 作为协同服务器").
					FontSize(theme.FontBody).FontWeight(theme.WeightTitle).TextColor(pal.Text).SingleLine()
				desc := "无需部署外部服务，点击即可在本机开启加密房间并生成局域网/公网邀请链接。"
				if hostActive {
					lanStr := hs.LocalURL
					if len(hs.LANURLs) > 0 {
						lanStr = hs.LANURLs[0]
					}
					desc = fmt.Sprintf("本机中继监听 %s · 端口 %d · 零知识加密同步中", lanStr, hs.Port)
				}
				ui.Text(c, desc).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
					TextColor(pal.TextSecondary).Wrap()
			})
			if hostActive {
				stopBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
					ID:    "collab-p1-stop",
					Label: "停止共享",
					Style: blockui.ButtonDanger,
				})
				if stopBtn.Clicked() {
					wc.StopShare(activeTab)
				}
			} else {
				startBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
					ID:       "collab-p1-start",
					Label:    "开启实时协同",
					Leading:  iconPtr(icons.Zap),
					Style:    blockui.ButtonPrimary,
					Disabled: strings.TrimSpace(activeTab) == "",
				})
				if startBtn.Clicked() {
					wc.StartPlan1Share(activeTab)
				}
			}
		})
	})

	// Host preferences & E2EE settings
	blockui.SettingsGroup(c, "共享策略", nil, func() {
		blockui.SettingsRow(c, "我的协同昵称", func() {
			f, in := blockui.TextInput(c, &wc.ui.DisplayName, blockui.TextInputOptions{
				ID:          "collab-p1-nickname",
				Placeholder: "输入显示昵称",
			})
			f.Width(210)
			if in.Changed() && rc != nil {
				rc.SetNickname(wc.ui.DisplayName)
			}
		})
		blockui.SettingsRow(c, "局域网自动发现", func() {
			if blockui.Switch(c, "collab-p1-lan", "局域网自动发现", &wc.ui.LANAutoDiscover) {
				wc.syncConfigFlags()
			}
		})
		blockui.SettingsRow(c, "端到端加密（零知识）", func() {
			wc.ui.E2EEEnabled = true
			blockui.SwitchWithOptions(c, blockui.SwitchOptions{
				ID:       "collab-p1-e2ee",
				Label:    "端到端加密",
				Value:    &wc.ui.E2EEEnabled,
				Size:     blockui.SwitchCompact,
				Disabled: true,
			})
		})
		blockui.SettingsRow(c, "本地密文快照持久化", func() {
			if blockui.Switch(c, "collab-p1-snap", "本地密文快照持久化", &wc.ui.LocalSnapshot) {
				wc.syncConfigFlags()
			}
		})
	})

	// Tunnel exposure card
	blockui.SettingsGroup(c, "公网穿透与访问范围", func() {
		statusPill := hs.Tunnel.StatusText
		if statusPill == "" {
			statusPill = "仅局域网"
		}
		ui.Text(c, statusPill).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
	}, func() {
		ui.Column(c).FillWidth().Padding(theme.Space10, theme.Space12).Gap(theme.Space8).Children(func() {
			if blockui.SegmentedControlWithOptions(c, "collab-p1-tunnel-kind", &wc.ui.TunnelKind, []blockui.SegmentOption{
				{ID: "none", Label: "仅局域网"},
				{ID: "cf", Label: "Cloudflare Tunnel"},
				{ID: "ts", Label: "Tailscale"},
			}, blockui.SegmentedControlOptions{FillWidth: true}) {
				wc.syncConfigFlags()
			}
			blockui.SettingsRow(c, "仅本次共享期间开启公网隧道", func() {
				if blockui.Switch(c, "collab-p1-tun-session", "仅本次共享期间开启隧道", &wc.ui.TunnelSessionOnly) {
					wc.syncConfigFlags()
				}
			})
			if wc.ui.TunnelKind != 0 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
					detail := hs.Tunnel.StatusText
					if hs.Tunnel.PublicURL != "" {
						detail = "公网地址：" + hs.Tunnel.PublicURL
					} else if !hs.Tunnel.Installed && hs.Tunnel.InstallHint != "" {
						detail = hs.Tunnel.InstallHint
					}
					ui.Text(c, detail).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
						TextColor(pal.TextSecondary).Grow(1).MinWidth(0).Wrap()

					tunLabel := "启动穿透"
					if hs.Tunnel.Running {
						tunLabel = "停止穿透"
					}
					tunBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
						ID:       "collab-p1-tunnel-toggle",
						Label:    tunLabel,
						Leading:  iconPtr(icons.ToolWeb),
						Style:    blockui.ButtonSecondary,
						Disabled: !hostActive || (!hs.Tunnel.Installed && !hs.Tunnel.Running),
					})
					if tunBtn.Clicked() {
						wc.ToggleTunnel()
					}
				})
			}
		})
	})

	// Invite Link, Passcode rotation & Active Peers (when Plan 1 host active)
	if hostActive {
		roleIdx := 0
		if !wc.ui.RoleEdit {
			roleIdx = 1
		}
		roleSel := collab.RoleEdit
		if roleIdx == 1 {
			roleSel = collab.RoleView
		}
		inviteURL := wc.mgr.BuildInviteURL(rc, roleSel)

		blockui.SettingsGroup(c, "邀请链接与访问密码", func() {
			if blockui.SegmentedControlWithOptions(c, "collab-p1-role", &roleIdx, []blockui.SegmentOption{
				{ID: "edit", Label: "可编辑"},
				{ID: "view", Label: "仅只读"},
			}, blockui.SegmentedControlOptions{Quiet: true}) {
				wc.ui.RoleEdit = roleIdx == 0
			}
		}, func() {
			ui.Column(c).FillWidth().Padding(theme.Space10, theme.Space12).Gap(theme.Space8).Children(func() {
				// Copyable URL box
				ui.Row(c).FillWidth().Padding(theme.Space8, theme.Space10).Gap(theme.Space8).AlignItems(ui.Center).
					Radius(theme.RadiusMD).Background(pal.Paper).Border(1, pal.BtnBorder).Children(func() {
					ui.Text(c, inviteURL).FontSize(theme.FontSmall).TextColor(pal.Text).
						Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					copyBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
						ID:      "collab-p1-copy-link",
						Label:   "复制链接",
						Leading: iconPtr(icons.Copy),
						Style:   blockui.ButtonPrimary,
					})
					if copyBtn.Clicked() {
						c.Services().WriteClipboard(inviteURL)
						wc.setUIStatus("已复制零知识协同邀请链接（密钥仅在本地 #key 片段中）", false)
					}
				})

				// Passcode display / hide / rotate row
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
					codeDisplay := "••••••••"
					if wc.ui.ShowCode {
						codeDisplay = snap.Secret
					}
					ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
						ui.Text(c, "访问密码：").FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
						blockui.MonoChip(c, codeDisplay)
						ui.Text(c, fmt.Sprintf("代次 v%d", snap.KeyEpoch)).FontSize(theme.FontSmall).
							TextColor(pal.Placeholder).SingleLine()
					})
					eyeIcon := icons.Eye
					if wc.ui.ShowCode {
						eyeIcon = icons.EyeOff
					}
					eyeBtn := blockui.IconButton(c, eyeIcon, blockui.IconButtonOptions{
						ID:          "collab-p1-eye",
						Label:       "显示/隐藏访问密码",
						Size:        theme.HeightCompact,
						ChromeHover: true,
					})
					if eyeBtn.Clicked() {
						wc.ui.ShowCode = !wc.ui.ShowCode
					}
					rotBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
						ID:      "collab-p1-rotate",
						Label:   "重置密码",
						Leading: iconPtr(icons.Refresh),
						Style:   blockui.ButtonSecondary,
					})
					if rotBtn.Clicked() {
						wc.RegenerateHostPasscode(activeTab)
					}
				})
			})
		})

		renderPeerListCard(c, pal, snap)
	}
}

// Tab 2: Plan 2 Standalone Relay (Deploy / Connect / Speedtest / Admin & Backup) -------------

func renderCollabPlan2Tab(
	c *ui.Context,
	pal theme.Palette,
	wc *workspaceCollab,
	activeTab string,
	rc *collab.RoomClient,
	snap *collab.ClientSnapshot,
	speedtest *collab.QuickServerTestResult,
	adminOv *collab.RelayOverview,
	backupPath string,
) {
	blockui.SegmentedControlWithOptions(c, "collab-p2-subtab", &wc.ui.Plan2Sub, []blockui.SegmentOption{
		{ID: "conn", Label: "连接与服务管理"},
		{ID: "deploy", Label: "3 种部署脚本生成"},
	}, blockui.SegmentedControlOptions{FillWidth: true})

	if wc.ui.Plan2Sub == 1 {
		renderCollabPlan2DeploySubtab(c, pal, wc)
		return
	}

	// Saved server chips
	cfg := wc.mgr.Config()
	if len(cfg.SavedServers) > 0 {
		ui.Row(c).FillWidth().Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "常用节点：").FontSize(theme.FontSmall).TextColor(pal.TextSecondary).Shrink(0).SingleLine()
			for _, sp := range cfg.SavedServers {
				profile := sp
				chip := blockui.Chip(c, blockui.ChipOptions{
					ID:    "collab-srv-" + profile.ID,
					Label: profile.Name,
				})
				if chip.Clicked() {
					wc.ui.Plan2ServerURL = profile.URL
					if profile.AdminToken != "" {
						wc.ui.Plan2AdminTok = profile.AdminToken
					}
					if profile.LastRoomID != "" {
						wc.ui.Plan2RoomID = profile.LastRoomID
					}
				}
			}
		})
	}

	// Connection form
	blockui.SettingsGroup(c, "自建服务器连接", nil, func() {
		blockui.SettingsRow(c, "服务器地址", func() {
			f, _ := blockui.TextInput(c, &wc.ui.Plan2ServerURL, blockui.TextInputOptions{
				ID:          "collab-p2-url",
				Placeholder: "https://collab.example.com 或 http://127.0.0.1:17420",
			})
			f.Width(280)
		})
		blockui.SettingsRow(c, "房间 ID", func() {
			f, _ := blockui.TextInput(c, &wc.ui.Plan2RoomID, blockui.TextInputOptions{
				ID:          "collab-p2-room",
				Placeholder: "留空则自动生成房间号",
			})
			f.Width(280)
		})
		blockui.SettingsRow(c, "房间密码 / 令牌", func() {
			f, _ := blockui.TextInput(c, &wc.ui.Plan2Passcode, blockui.TextInputOptions{
				ID:          "collab-p2-pass",
				Placeholder: "留空则生成 8 段零知识密码",
			})
			f.Width(280)
		})
		blockui.SettingsRow(c, "管理密钥 (Admin Token)", func() {
			f, _ := blockui.TextInput(c, &wc.ui.Plan2AdminTok, blockui.TextInputOptions{
				ID:          "collab-p2-admin",
				Placeholder: "仅查看服务器概览与备份时需要",
				Password:    true,
			})
			f.Width(280)
		})
	})

	// Action bar: Speedtest / Create Room / Join Room
	ui.Row(c).FillWidth().Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
		testBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
			ID:      "collab-p2-test",
			Label:   "连接并测速",
			Leading: iconPtr(icons.Zap),
			Style:   blockui.ButtonSecondary,
		})
		if testBtn.Clicked() {
			wc.RunPlan2Speedtest()
		}
		createBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
			ID:       "collab-p2-create",
			Label:    "以当前笔记创建房间",
			Leading:  iconPtr(icons.Plus),
			Style:    blockui.ButtonPrimary,
			Disabled: strings.TrimSpace(activeTab) == "",
		})
		if createBtn.Clicked() {
			wc.ConnectPlan2(activeTab, true)
		}
		joinBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
			ID:      "collab-p2-join",
			Label:   "加入房间",
			Leading: iconPtr(icons.LinkOpen),
			Style:   blockui.ButtonSecondary,
		})
		if joinBtn.Clicked() {
			wc.ConnectPlan2(activeTab, false)
		}
	})

	// 3-Step Live Speedtest Results
	if speedtest != nil {
		ui.Column(c).FillWidth().Padding(theme.Space10, theme.Space12).Gap(theme.Space6).
			Radius(theme.RadiusMD).Background(pal.Card).Border(1, pal.BtnBorder).Children(func() {
			ui.Text(c, "3 步节点测速结果").FontSize(theme.FontSmall).FontWeight(theme.WeightTitle).TextColor(pal.Text)
			for _, st := range speedtest.Steps {
				renderCollabStepRow(c, pal, st)
			}
		})
	}

	// Admin Overview & Encrypted Backup Console
	blockui.SettingsGroup(c, "服务器监控与加密备份（只见密文元数据）", func() {
		refreshBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
			ID:      "collab-p2-admin-refresh",
			Label:   "刷新概览",
			Leading: iconPtr(icons.Refresh),
			Style:   blockui.ButtonGhost,
			Height:  theme.HeightCompact,
		})
		if refreshBtn.Clicked() {
			wc.RefreshAdminOverview()
		}
	}, func() {
		ui.Column(c).FillWidth().Padding(theme.Space10, theme.Space12).Gap(theme.Space8).Children(func() {
			if adminOv != nil {
				// 4 metrics strip
				ui.Row(c).FillWidth().Gap(theme.Space8).Children(func() {
					renderCollabMetricBox(c, pal, "在线连接", fmt.Sprintf("%d", adminOv.ActiveConns))
					renderCollabMetricBox(c, pal, "加密房间", fmt.Sprintf("%d", adminOv.RoomCount))
					renderCollabMetricBox(c, pal, "密文占用", formatBytesShort(adminOv.TotalBytes))
					renderCollabMetricBox(c, pal, "协议版本", fmt.Sprintf("%s–%s", adminOv.ProtocolMin, adminOv.ProtocolMax))
				})
				blockui.SegmentedControlWithOptions(c, "collab-p2-admin-filter", &wc.ui.AdminFilter, []blockui.SegmentOption{
					{ID: "all", Label: "全部"},
					{ID: "online", Label: "在线"},
					{ID: "idle", Label: "空闲"},
				}, blockui.SegmentedControlOptions{Quiet: true})

				shown := 0
				for _, rm := range adminOv.Rooms {
					if wc.ui.AdminFilter == 1 && rm.OnlineCount == 0 {
						continue
					}
					if wc.ui.AdminFilter == 2 && rm.OnlineCount > 0 {
						continue
					}
					shown++
					if shown > 6 {
						break
					}
					ui.Row(c).FillWidth().Padding(theme.Space6, theme.Space8).Gap(theme.Space8).AlignItems(ui.Center).
						Radius(theme.RadiusSM).Background(pal.Paper).Children(func() {
						ui.Text(c, rm.RoomID).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).
							TextColor(pal.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
						ui.Text(c, fmt.Sprintf("%d 在线", rm.OnlineCount)).FontSize(theme.FontSmall).
							TextColor(pal.TextSecondary).SingleLine()
						ui.Text(c, formatBytesShort(rm.CipherBytes)).FontSize(theme.FontSmall).
							TextColor(pal.TextSecondary).SingleLine()
						ui.Text(c, fmt.Sprintf("v%d", rm.KeyEpoch)).FontSize(theme.FontSmall).
							TextColor(pal.Placeholder).SingleLine()
					})
				}
				if shown == 0 {
					ui.Text(c, "当前筛选条件下暂无房间记录").FontSize(theme.FontSmall).TextColor(pal.Placeholder)
				}
			} else {
				ui.Text(c, "点击右上角「刷新概览」从 /api/admin/overview 读取实时加密状态").
					FontSize(theme.FontSmall).TextColor(pal.TextSecondary).Wrap()
			}

			blockui.SettingsRow(c, "自动定期备份本地密文快照", func() {
				if blockui.Switch(c, "collab-p2-autobackup", "自动备份", &wc.ui.AutoBackup) {
					wc.syncConfigFlags()
				}
			})

			ui.Row(c).FillWidth().Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
				cleanBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
					ID:      "collab-p2-cleanup",
					Label:   "清理过期快照",
					Leading: iconPtr(icons.Trash),
					Style:   blockui.ButtonSecondary,
				})
				if cleanBtn.Clicked() {
					wc.CleanupAdminSnapshots()
				}
				backupBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
					ID:      "collab-p2-backup",
					Label:   "导出加密备份 (.tar.gz)",
					Leading: iconPtr(icons.Download),
					Style:   blockui.ButtonPrimary,
				})
				if backupBtn.Clicked() {
					wc.ExportEncryptedBackup()
				}
			})
			if backupPath != "" {
				ui.Text(c, "最近导出："+backupPath).FontSize(theme.FontSmall).TextColor(pal.Success).SingleLine().Ellipsis("…")
			}
		})
	})

	if rc != nil && snap != nil && snap.Mode == collab.ModePlan2Connect {
		renderPeerListCard(c, pal, snap)
	}
}

func renderCollabPlan2DeploySubtab(c *ui.Context, pal theme.Palette, wc *workspaceCollab) {
	snips := collab.BuildDeploySnippets(collab.DefaultRelayPort, "", strings.TrimSpace(wc.ui.Plan2AdminTok))
	blockui.SegmentedControlWithOptions(c, "collab-p2-deploy-kind", &wc.ui.DeployKind, []blockui.SegmentOption{
		{ID: "docker", Label: "Docker"},
		{ID: "bin", Label: "单二进制"},
		{ID: "compose", Label: "Docker Compose"},
	}, blockui.SegmentedControlOptions{FillWidth: true})

	code := snips.DockerCmd
	title := "1. Docker 单容器运行（纯静态 Go，含健康检查）"
	switch wc.ui.DeployKind {
	case 1:
		code = snips.BinaryCmd
		title = "2. 直接用 Block 主程序以 --relay 无头模式运行"
	case 2:
		code = snips.ComposeYML
		title = "3. Docker Compose 持久化部署 (packaging/relay/docker-compose.yml)"
	}

	ui.Column(c).FillWidth().Padding(theme.Space12).Gap(theme.Space8).
		Radius(theme.RadiusLG).Background(pal.Card).Border(1, pal.BtnBorder).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			ui.Text(c, title).FontSize(theme.FontBody).FontWeight(theme.WeightControl).
				TextColor(pal.Text).Grow(1).MinWidth(0).SingleLine()
			cpBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
				ID:      "collab-deploy-copy",
				Label:   "复制命令",
				Leading: iconPtr(icons.Copy),
				Style:   blockui.ButtonPrimary,
				Height:  theme.HeightCompact,
			})
			if cpBtn.Clicked() {
				c.Services().WriteClipboard(code)
				wc.setUIStatus("已复制部署命令到剪贴板", false)
			}
		})
		ui.Column(c).FillWidth().Padding(theme.Space10).Radius(theme.RadiusMD).Background(pal.Paper).
			Border(1, pal.BtnBorder).Children(func() {
			ui.Text(c, code).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				TextColor(pal.Text).Wrap()
		})
		ui.Text(c, "公网 HTTPS 建议前置 Caddy 或 Nginx 反向代理至 17420 端口，并检查 GET /health 返回状态 ok。").
			FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Wrap()
	})
}

// Tab 3: Guest Join & Offline Recovery -------------------------------------------------------

func renderCollabJoinTab(c *ui.Context, pal theme.Palette, wc *workspaceCollab, activeTab string, rc *collab.RoomClient, snap *collab.ClientSnapshot) {
	blockui.SettingsGroup(c, "通过邀请链接加入他人房间", nil, func() {
		blockui.SettingsRow(c, "协同邀请链接", func() {
			f, _ := blockui.TextInput(c, &wc.ui.JoinLinkInput, blockui.TextInputOptions{
				ID:          "collab-join-link",
				Placeholder: "粘贴 block://collab?server=...&room=...#key=...&role=...",
			})
			f.Width(280)
		})
		blockui.SettingsRow(c, "我的显示昵称", func() {
			f, _ := blockui.TextInput(c, &wc.ui.JoinNickname, blockui.TextInputOptions{
				ID:          "collab-join-nick",
				Placeholder: "输入协作时显示的昵称",
			})
			f.Width(210)
		})
		blockui.SettingsRow(c, "覆盖密码（可选）", func() {
			f, _ := blockui.TextInput(c, &wc.ui.JoinPasscode, blockui.TextInputOptions{
				ID:          "collab-join-pass",
				Placeholder: "若链接内已含 #key 可留空",
			})
			f.Width(210)
		})
		ui.Row(c).FillWidth().Padding(theme.Space8, theme.Space12).Justify(ui.End).Gap(theme.Space8).Children(func() {
			joinBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
				ID:       "collab-join-submit",
				Label:    "加入协同笔记",
				Leading:  iconPtr(icons.LinkOpen),
				Style:    blockui.ButtonPrimary,
				Disabled: strings.TrimSpace(wc.ui.JoinLinkInput) == "",
			})
			if joinBtn.Clicked() {
				wc.JoinFromInviteLink(wc.ui.JoinLinkInput)
			}
		})
	})

	if strings.TrimSpace(wc.ui.JoinLinkInput) != "" {
		if link, err := collab.ParseCollabURL(wc.ui.JoinLinkInput); err == nil {
			roleName := "可编辑"
			if link.Role == collab.RoleView {
				roleName = "仅只读"
			}
			ui.Column(c).FillWidth().Padding(theme.Space10, theme.Space12).Gap(theme.Space4).
				Radius(theme.RadiusMD).Background(pal.Card).Border(1, pal.BtnBorder).Children(func() {
				ui.Text(c, fmt.Sprintf("链接解析预览 · 权限：%s · 房间：%s", roleName, link.RoomID)).
					FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(pal.Text)
				ui.Text(c, "中继地址："+link.ServerURL+"（端到端密钥保留在本地片段，不随 URL 发往服务器）").
					FontSize(theme.FontSmall).TextColor(pal.TextSecondary).Wrap()
			})
		}
	}

	// Offline / Host Offline / Reconnect recovery panel
	if snap != nil {
		ui.Column(c).FillWidth().Padding(theme.Space12).Gap(theme.Space8).
			Radius(theme.RadiusLG).Background(pal.Card).Border(1, pal.BtnBorder).Children(func() {
			ui.Text(c, "连接与断线恢复状态").FontSize(theme.FontBody).FontWeight(theme.WeightTitle).TextColor(pal.Text)
			ui.Text(c, fmt.Sprintf("待重传本地加密增量：%d 条 · 指数退避策略：1s → 2s → 5s → 15s（上限 3 分钟）；房主离线后每 15 秒静默探测。", snap.PendingOfflineOps)).
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Wrap()
			if snap.LastError != "" {
				ui.Text(c, "最近提示："+snap.LastError).FontSize(theme.FontSmall).TextColor(pal.Warning).Wrap()
			}
			ui.Row(c).FillWidth().Gap(theme.Space8).Justify(ui.End).Children(func() {
				retryBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
					ID:      "collab-join-retry",
					Label:   "立即重试连接",
					Leading: iconPtr(icons.Refresh),
					Style:   blockui.ButtonPrimary,
				})
				if retryBtn.Clicked() && rc != nil {
					rc.RetryNow()
				}
				discBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
					ID:    "collab-join-leave",
					Label: "退出协同房间",
					Style: blockui.ButtonDanger,
				})
				if discBtn.Clicked() {
					wc.StopShare(activeTab)
				}
			})
		})
	}
}

// Tab 4: Shared 4-Step Diagnostics -----------------------------------------------------------

func renderCollabDiagTab(c *ui.Context, pal theme.Palette, wc *workspaceCollab, activeTab string, snap *collab.ClientSnapshot, rep *collab.DiagnosticReport) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
		ui.Text(c, "4 步全链路诊断（地址解析 → 端口/健康 → 加密鉴权 → 协议与同步）").
			FontSize(theme.FontSmall).TextColor(pal.TextSecondary).Grow(1).MinWidth(0).Wrap()
		runBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
			ID:      "collab-diag-run",
			Label:   "运行 4 步诊断",
			Leading: iconPtr(icons.Plug),
			Style:   blockui.ButtonPrimary,
		})
		if runBtn.Clicked() {
			wc.RunDiagnostics(activeTab)
		}
	})

	if rep == nil {
		ui.Column(c).FillWidth().Padding(theme.Space16).Radius(theme.RadiusLG).Background(pal.Card).
			Border(1, pal.BtnBorder).Children(func() {
			ui.Text(c, "点击「运行 4 步诊断」可实时验证 DNS 解析、中继 /health 端口可达性、零知识口令派生与 CRDT 同步延迟。").
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Wrap()
		})
		return
	}

	ui.Column(c).FillWidth().Padding(theme.Space12).Gap(theme.Space8).
		Radius(theme.RadiusLG).Background(pal.Card).Border(1, pal.BtnBorder).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			ui.Text(c, rep.Summary).FontSize(theme.FontBody).FontWeight(theme.WeightControl).
				TextColor(pal.Text).Grow(1).MinWidth(0).Wrap()
			cpBtn := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
				ID:      "collab-diag-copy",
				Label:   "复制诊断报告",
				Leading: iconPtr(icons.Copy),
				Style:   blockui.ButtonSecondary,
				Height:  theme.HeightCompact,
			})
			if cpBtn.Clicked() {
				c.Services().WriteClipboard(rep.FormatCopyReport())
				wc.setUIStatus("已复制脱敏诊断报告（不含密钥或笔记原文）", false)
			}
		})
		for _, st := range rep.Steps {
			renderCollabStepRow(c, pal, st)
		}
	})
}

// Tab 5: Shared Security & Protocol Verification ---------------------------------------------

func renderCollabSecurityTab(c *ui.Context, pal theme.Palette, wc *workspaceCollab, rc *collab.RoomClient, snap *collab.ClientSnapshot) {
	ui.Column(c).FillWidth().Padding(theme.Space12).Gap(theme.Space8).
		Radius(theme.RadiusLG).Background(pal.Card).Border(1, pal.BtnBorder).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			icons.Draw(c, icons.ShieldCheck, theme.IconChrome, pal.MinimalIconColors(pal.Accent))
			ui.Text(c, "零知识端到端加密（E2EE）架构").
				FontSize(theme.FontBody).FontWeight(theme.WeightTitle).TextColor(pal.Text)
		})
		ui.Row(c).FillWidth().Gap(theme.Space8).Children(func() {
			renderCollabMetricBox(c, pal, "1. 本地派生", "PBKDF2 密钥仅留端侧")
			renderCollabMetricBox(c, pal, "2. 帧内加密", "AES-256-GCM + AAD")
			renderCollabMetricBox(c, pal, "3. 中继盲存", "服务器只见密文与时钟向量")
		})
		ui.Text(c, "邀请链接中的 #key=... 片段由客户端本地解析，绝不出现在 HTTP 请求日志、中继配置或备份目录中。").
			FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).Wrap()
	})

	// Safety code verification
	code := "未加入协同房间（加入后生成）"
	if snap != nil && snap.SafetyCode != "" {
		code = snap.SafetyCode
	}
	blockui.SettingsGroup(c, "端到端安全验证码 (Safety Code)", nil, func() {
		ui.Row(c).FillWidth().Padding(theme.Space10, theme.Space12).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			blockui.MonoChip(c, code)
			ui.Text(c, "与协作者口头核对一致即证明密钥未遭替换").
				FontSize(theme.FontSmall).TextColor(pal.TextSecondary).Grow(1).MinWidth(0).Wrap()
			if snap != nil && snap.SafetyCode != "" {
				cp := blockui.ActionButtonWithOptions(c, blockui.ActionButtonOptions{
					ID:      "collab-sec-copy-code",
					Label:   "复制",
					Leading: iconPtr(icons.Copy),
					Style:   blockui.ButtonGhost,
					Height:  theme.HeightCompact,
				})
				if cp.Clicked() {
					c.Services().WriteClipboard(code)
					wc.setUIStatus("已复制安全验证码", false)
				}
			}
		})
	})

	// Protocol version matrix
	agreed := collab.CurrentProtocolVersion
	if snap != nil && snap.AgreedProto != "" {
		agreed = snap.AgreedProto
	}
	blockui.SettingsGroup(c, "协议兼容边界", nil, func() {
		blockui.SettingsRow(c, "客户端支持范围", func() {
			blockui.MonoChip(c, collab.ProtocolMinVersion+" – "+collab.ProtocolMaxVersion)
		})
		blockui.SettingsRow(c, "当前协商版本", func() {
			blockui.MonoChip(c, agreed)
		})
	})
}

func renderPeerListCard(c *ui.Context, pal theme.Palette, snap *collab.ClientSnapshot) {
	if snap == nil {
		return
	}
	blockui.SettingsGroup(c, fmt.Sprintf("在线协作者（%d）", len(snap.Peers)), nil, func() {
		ui.Column(c).FillWidth().Padding(theme.Space8, theme.Space12).Gap(theme.Space6).Children(func() {
			for _, p := range snap.Peers {
				pCol := theme.CollabColor(p.ColorHex, pal)
				roleText := "可编辑"
				if p.Role == collab.RoleView {
					roleText = "只读"
				}
				if p.IsSelf {
					roleText += " · 我"
				}
				ui.Row(c).FillWidth().Padding(theme.Space6, theme.Space8).Gap(theme.Space8).AlignItems(ui.Center).
					Radius(theme.RadiusSM).Background(pal.Paper).Children(func() {
					ui.Box(c).Size(theme.Space8, theme.Space8).Radius(theme.RadiusPill).Background(pCol).Shrink(0)
					ui.Text(c, firstNonEmpty(p.Name, "协作者")).FontSize(theme.FontBody).
						TextColor(pal.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					ui.Text(c, roleText).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
				})
			}
		})
	})
}

func renderCollabStepRow(c *ui.Context, pal theme.Palette, st collab.DiagnosticStepResult) {
	dot := pal.Placeholder
	badge := "等待"
	switch st.Status {
	case "ok":
		dot = pal.Success
		badge = fmt.Sprintf("%d ms", max(st.LatencyMs, 1))
	case "warn":
		dot = pal.Warning
		badge = "提示"
	case "error":
		dot = pal.Danger
		badge = "失败"
	}
	ui.Column(c).FillWidth().Padding(theme.Space8).Gap(theme.Space2).
		Radius(theme.RadiusSM).Background(pal.Paper).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			ui.Box(c).Size(theme.Space8, theme.Space8).Radius(theme.RadiusPill).Background(dot).Shrink(0)
			ui.Text(c, fmt.Sprintf("%d. %s", st.Step, st.Title)).
				FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text).
				Grow(1).MinWidth(0).SingleLine()
			ui.Text(c, badge).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
		})
		if st.Detail != "" {
			ui.Text(c, st.Detail).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				TextColor(pal.TextSecondary).Wrap()
		}
		if st.Hint != "" {
			ui.Text(c, "建议："+st.Hint).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				TextColor(pal.Accent).Wrap()
		}
	})
}

func renderCollabMetricBox(c *ui.Context, pal theme.Palette, title, value string) {
	ui.Column(c).Grow(1).MinWidth(0).Padding(theme.Space8, theme.Space10).Gap(theme.Space2).
		Radius(theme.RadiusMD).Background(pal.Paper).Border(1, pal.BtnBorder).Children(func() {
		ui.Text(c, title).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
		ui.Text(c, value).FontSize(theme.FontBody).FontWeight(theme.WeightTitle).
			TextColor(pal.Text).SingleLine().Ellipsis("…")
	})
}

// renderTitlebarCollabPill renders the compact titlebar collaboration button with peer dots & count.
func renderTitlebarCollabPill(c *ui.Context, p TitlebarProps) {
	if p.OnToggleCollab == nil {
		return
	}
	pal := theme.Ocean()
	active := p.CollabActive || p.CollabOpen
	btn := ui.ButtonBase(c.Key("titlebar-collab")).
		Height(theme.HeightChrome).
		PaddingX(theme.Space8).
		Gap(theme.Space6).
		AlignItems(ui.Center).
		Radius(theme.RadiusPill).
		Cursor(ui.CursorPointer).
		Label("实时协同")

	hovered := btn.Hovered()
	pressed := btn.Pressed()
	bg, bd, hasBorder := ui.Transparent, ui.Transparent, active
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		hasBorder = false
		switch {
		case p.CollabOpen || pressed:
			bg = g.CapsuleActiveBG
		case p.CollabActive || hovered:
			bg = g.CapsuleHoverBG
		}
	} else if p.CollabOpen || p.CollabActive {
		bg = pal.Selected
		bd = pal.SelectedBorder
	} else if hovered || pressed {
		bg = pal.ShellChrome().Hover
	}
	blockui.AnimateSurfaceColors(btn, bg, bd, hasBorder)
	blockui.TactileButton(btn, hovered, pressed, false)

	label := "协同"
	if p.CollabActive && p.CollabStatusText != "" {
		label = p.CollabStatusText
	}
	btn.Children(func() {
		if p.CollabActive && len(p.CollabPeers) > 0 {
			maxDots := min(len(p.CollabPeers), 3)
			ui.Row(c).Gap(theme.Space2).AlignItems(ui.Center).Shrink(0).Children(func() {
				for i := 0; i < maxDots; i++ {
					dotCol := theme.CollabColor(p.CollabPeers[i].ColorHex, pal)
					ui.Box(c).Size(theme.Space8, theme.Space8).Radius(theme.RadiusPill).Background(dotCol).Shrink(0)
				}
			})
		} else {
			icons.Draw(c, icons.Plug, theme.IconChrome, pal.MinimalIconColors(pal.TextSecondary))
		}
		ui.Text(c, label).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).
			TextColor(pal.Text).SingleLine()
	})
	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		blockui.RecordBounds("titlebar-collab", r)
	})
	if btn.Clicked() {
		p.OnToggleCollab()
	}
	_ = time.Second
}
