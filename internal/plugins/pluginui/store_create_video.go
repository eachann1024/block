package pluginui

import (
	"math"
	"strings"
	"testing"
	"time"

	"block/assets"
	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

const (
	createPluginGuideAsset       = "media/create-plugin-guide.mp4"
	createPluginGuideDefaultSecs = 21.0
	createPluginVideoMaxW        = float32(840)
)

type createVideoPlayerState struct {
	player  *ui.VideoPlayer
	failed  bool
	playing bool
	posSec  float64
	durSec  float64
	lastAt  time.Time
}

func (vp *createVideoPlayerState) closePlayer() {
	if vp == nil || vp.player == nil {
		return
	}
	vp.player.Pause()
	vp.player.Close()
	vp.player = nil
}

func (vp *createVideoPlayerState) open() {
	if vp == nil {
		return
	}
	vp.closePlayer()
	vp.failed = false
	vp.playing = true
	vp.posSec = 0
	vp.durSec = createPluginGuideDefaultSecs
	vp.lastAt = time.Time{}

	if testing.Testing() {
		vp.failed = true
		return
	}

	raw, err := assets.Read(createPluginGuideAsset)
	if err != nil || len(raw) == 0 {
		vp.failed = true
		return
	}
	p, err := video.OpenData(raw)
	if err != nil || p == nil {
		vp.failed = true
		return
	}
	p.SetLoop(true)
	// Embedded guide MP4 has no audio track (-an); leaving muted=false avoids
	// MyGo's ReduceMotion muted-video hold while remaining completely silent.
	p.Play()
	vp.player = p
}

func (vp *createVideoPlayerState) usingVideo() bool {
	if vp == nil || vp.player == nil || vp.failed {
		return false
	}
	if vp.player.Err() != nil {
		vp.closePlayer()
		vp.failed = true
		return false
	}
	w, h := vp.player.Size()
	return vp.player.Ready() && w > 0 && h > 0
}

func (vp *createVideoPlayerState) durationSec() float64 {
	if vp == nil {
		return createPluginGuideDefaultSecs
	}
	if vp.usingVideo() {
		if d := vp.player.Duration().Seconds(); d > 0.5 {
			vp.durSec = d
		}
	}
	if vp.durSec <= 0 {
		return createPluginGuideDefaultSecs
	}
	return vp.durSec
}

func (vp *createVideoPlayerState) currentPos(now time.Time) float64 {
	if vp == nil {
		return 0
	}
	dur := vp.durationSec()
	if vp.usingVideo() {
		pos := vp.player.Position().Seconds()
		if pos >= 0 {
			vp.posSec = math.Mod(pos, dur)
		}
		vp.playing = vp.player.Playing()
		return vp.posSec
	}
	if vp.playing && !now.IsZero() {
		if !vp.lastAt.IsZero() {
			dt := now.Sub(vp.lastAt).Seconds()
			if dt > 0 && dt < 0.25 {
				vp.posSec = math.Mod(vp.posSec+dt, dur)
			}
		}
		vp.lastAt = now
	} else if !now.IsZero() {
		vp.lastAt = now
	}
	return vp.posSec
}

func (vp *createVideoPlayerState) isPlaying() bool {
	if vp == nil {
		return false
	}
	if vp.usingVideo() {
		return vp.player.Playing()
	}
	return vp.playing
}

func (vp *createVideoPlayerState) setPlaying(play bool, now time.Time) {
	if vp == nil {
		return
	}
	vp.playing = play
	vp.lastAt = now
	if vp.player != nil && !vp.failed && vp.player.Err() == nil {
		if play {
			vp.player.Play()
		} else {
			vp.player.Pause()
		}
	}
}

func (vp *createVideoPlayerState) seek(sec float64, play bool, now time.Time) {
	if vp == nil {
		return
	}
	dur := vp.durationSec()
	clamped := clampFloat64Range(sec, 0, max(dur-0.02, 0))
	vp.posSec = clamped
	vp.playing = play
	vp.lastAt = now
	if vp.player != nil && !vp.failed && vp.player.Err() == nil {
		vp.player.Seek(time.Duration(clamped * float64(time.Second)))
		if play {
			vp.player.Play()
		} else {
			vp.player.Pause()
		}
	}
}

func clampFloat64Range(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// startCreatePluginFlow copies the offline self-contained AI plugin prompt to
// the clipboard first (with Windows retry), then opens the dimmed looping video
// guide modal showing how to paste the prompt into any AI and paste the code
// back into Block.
func (c *Controller) startCreatePluginFlow(ctx *ui.Context, prefillIdea string) bool {
	ok := c.copyAIPluginPrompt(ctx, prefillIdea)
	if !ok {
		return false
	}
	c.openCreatePluginVideo(ctx, prefillIdea)
	return true
}

func (c *Controller) openCreatePluginVideo(ctx *ui.Context, prefillIdea string) {
	c.storeFilterOpen = false
	c.storeDevMenuOpen = false
	c.storeLinkDialogOpen = false
	c.storePasteDialogOpen = false
	c.storeLocalImportOpen = false
	c.storeDevErrDialogOpen = false
	c.storeCreateVideoIdea = prefillIdea
	c.storeCreateVideoRecopiedAt = time.Time{}
	c.storeMCPConnectedAt = time.Time{}
	c.storeMCPConnectNotice = ""
	if c.sup != nil {
		c.storeMCPClients = c.sup.DetectMCPClients()
	} else {
		c.storeMCPClients = nil
	}
	c.storeCreateVideoOpen = true
	if c.storeCreateVideo == nil {
		c.storeCreateVideo = &createVideoPlayerState{}
	}
	c.storeCreateVideo.open()
	if ctx != nil {
		ctx.Invalidate()
	}
}

func (c *Controller) closeCreatePluginVideo() {
	c.storeCreateVideoOpen = false
	if c.storeCreateVideo != nil {
		c.storeCreateVideo.closePlayer()
		c.storeCreateVideo = nil
	}
}

// renderStoreCreateVideoOverlay draws the full-window dimmed/frosted scrim with
// a video-first centered floating animation guide (zero traditional form chrome).
func renderStoreCreateVideoOverlay(c *ui.Context, ctrl *Controller) {
	if ctrl == nil || !ctrl.storeCreateVideoOpen {
		return
	}
	pal := theme.Ocean()
	now := c.Now()
	if now.IsZero() {
		now = time.Now()
	}

	if ctrl.storeCreateVideo == nil {
		ctrl.storeCreateVideo = &createVideoPlayerState{}
		ctrl.storeCreateVideo.open()
	}
	vp := ctrl.storeCreateVideo
	posSec := vp.currentPos(now)
	durSec := vp.durationSec()
	playing := vp.isPlaying()
	hasPlayer := vp.player != nil && !vp.failed && vp.player.Err() == nil
	videoReady := vp.usingVideo()

	if playing {
		if videoReady {
			c.After(50 * time.Millisecond)
		} else if hasPlayer {
			c.After(30 * time.Millisecond)
		} else if !testing.Testing() && !bui.IsProbeEnabled() {
			c.After(60 * time.Millisecond)
		}
	} else if hasPlayer && !videoReady {
		c.After(40 * time.Millisecond)
	}

	recopied := false
	if !ctrl.storeCreateVideoRecopiedAt.IsZero() && !testing.Testing() {
		if rem := storePromptCopiedHold - now.Sub(ctrl.storeCreateVideoRecopiedAt); rem > 0 {
			recopied = true
			c.After(rem)
		} else {
			ctrl.storeCreateVideoRecopiedAt = time.Time{}
		}
	}

	mcpFeedback := false
	if !ctrl.storeMCPConnectedAt.IsZero() && !testing.Testing() {
		if rem := storePromptCopiedHold - now.Sub(ctrl.storeMCPConnectedAt); rem > 0 {
			mcpFeedback = true
			c.After(rem)
		} else {
			ctrl.storeMCPConnectedAt = time.Time{}
			ctrl.storeMCPConnectNotice = ""
		}
	}

	var mcpInfo plugins.MCPServerInfo
	if ctrl.sup != nil {
		mcpInfo = ctrl.sup.MCPServerInfo()
	}
	detectedClients, connectedClients := 0, 0
	for _, cl := range ctrl.storeMCPClients {
		if cl.Detected {
			detectedClients++
			if cl.Connected {
				connectedClients++
			}
		}
	}
	hasUnconnectedClient := detectedClients > connectedClients
	anyConnected := connectedClients > 0

	winW, winH := c.Size()
	glassShell := theme.GlassShellEnabled()
	margin := theme.Space24
	if winW > 0 && winW < 820 {
		margin = theme.Space16
	}
	framePad := theme.Space10
	if glassShell {
		framePad = theme.Space10
	}
	footerReserve := float32(68)
	stageW := min(createPluginVideoMaxW, max(winW-margin*2-framePad*2, float32(320)))
	maxStageH := max(winH-margin*2-framePad*2-footerReserve, float32(180))
	stageH := min(stageW*9.0/16.0, maxStageH)
	if stageH < stageW*9.0/16.0 {
		stageW = stageH * 16.0 / 9.0
	}
	cardW := stageW + framePad*2

	dismiss := func() {
		ctrl.closeCreatePluginVideo()
		c.Invalidate()
	}

	ui.Overlay(c, func() {
		layer := bui.ModalLayer(c, "app-store-create-video").Padding(margin).Justify(ui.Center)

		if layer.OverlayShortcut(0, ui.KeyEscape) {
			dismiss()
			return
		}
		if layer.OverlayShortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
			vp.setPlaying(!vp.isPlaying(), now)
			c.Invalidate()
		}

		layer.Children(func() {
			card := ui.Column(c.Key("app-store-create-video-card")).
				Width(cardW).Padding(framePad).Gap(theme.Space10).
				Role(ui.RoleDialog).Label(theme.Tr("AI 创建插件动画演示", "Create Plugin with AI Video Guide"))
			bui.FloatingSurface(card, bui.FloatingModal)
			bui.Probe(card, "app-store-create-video-card")

			if card.PressedOutside() {
				dismiss()
				return
			}

			card.Children(func() {
				// 1. Hero 16:9 video canvas (edge-to-edge inside sleek floating bezel, no bulky header).
				stage := ui.Box(c.Key("app-store-create-video-stage")).
					Size(stageW, stageH).
					Background(pal.Paper).
					Cursor(ui.CursorPointer).Clip()
				if glassShell {
					g := pal.Glass(false)
					stage.Radius(theme.RadiusSlab-framePad).Border(0.5, g.SettingsCardBorder)
				} else {
					stage.Radius(theme.RadiusMD).Border(1, pal.Hairline)
				}
				bui.Probe(stage, "app-store-create-video-stage")
				stageChildHandled := false
				stage.Children(func() {
					// Always mount ui.Video when a player exists so MyGo's native
					// AVFoundation / Media Foundation decoder attaches and becomes Ready.
					if hasPlayer {
						ui.Video(c, vp.player).Fill().Fit(ui.Contain).
							Label(theme.Tr("AI 创建插件教学视频", "Create plugin with AI tutorial video"))
					}
					if !videoReady {
						renderCreateVideoWarmup(c, pal, hasPlayer)
					}

					if !playing {
						ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Center().IgnoreInput(true).Children(func() {
							badge := ui.Box(c).Size(theme.HeightLarge+theme.Space8, theme.HeightLarge+theme.Space8)
							bui.FloatingSurface(badge, bui.FloatingPopover).Radius(theme.RadiusPill)
							badge.Draw(func(p *ui.Painter, r ui.Rect) {
								drawCreateVideoPlayGlyph(p, r, pal.Text)
							})
						})
					}

					// Floating top-right close button overlaid cleanly on the video canvas.
					closeWrap := ui.Box(c.Key("app-store-create-video-close-wrap")).
						Absolute().Top(theme.Space10).Right(theme.Space10).
						Radius(theme.RadiusPill).
						Background(pal.Paper.Alpha(0.86)).
						Border(1, pal.Hairline)
					closeWrap.Children(func() {
						closeBtn := bui.IconButton(c, icons.Close, bui.IconButtonOptions{
							ID:       "app-store-create-video-close",
							Label:    theme.Tr("关闭", "Close"),
							Tooltip:  theme.Tr("关闭", "Close"),
							Shortcut: "Esc",
							Size:     theme.HeightChrome,
							IconSize: theme.IconInline,
							Radius:   theme.RadiusPill,
						})
						if closeBtn.Clicked() {
							stageChildHandled = true
							dismiss()
						}
					})

					// Thin scrubbable progress hairline along bottom edge of the video canvas.
					progTrack := ui.Box(c.Key("app-store-create-video-prog")).
						Absolute().Left(0).Right(0).Bottom(0).Height(theme.Space8).
						Cursor(ui.CursorPointer)
					progHovered := progTrack.Hovered()
					progRatio := float32(clampFloat64Range(posSec/durSec, 0, 1))
					trackBG := pal.Hairline.Over(pal.Paper).Alpha(0.75)
					trackFill := pal.Accent
					progTrack.Draw(func(p *ui.Painter, r ui.Rect) {
						barH := float32(2.5)
						if progHovered {
							barH = 4
						}
						by := r.Y + r.H - barH
						p.Fill(ui.Rect{X: r.X, Y: by, W: r.W, H: barH}, trackBG, 0)
						p.Fill(ui.Rect{X: r.X, Y: by, W: r.W * progRatio, H: barH}, trackFill, 0)
					})
					progTrackW := stageW
					progTrack.HandleInput(func(ev ui.InputEvent) bool {
						if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
							stageChildHandled = true
							if progTrackW > 0 && ctrl.storeCreateVideoOpen && ctrl.storeCreateVideo != nil {
								ratio := clampFloat64Range(float64(ev.X)/float64(progTrackW), 0, 1)
								ctrl.storeCreateVideo.seek(ratio*durSec, true, now)
								c.Invalidate()
							}
							return true
						}
						return false
					})
				})
				if !stageChildHandled && stage.Clicked() {
					vp.setPlaying(!vp.isPlaying(), now)
					c.Invalidate()
				}

				// 2. Minimal single-row bottom action strip.
				compactBtns := stageW < 520
				footGap := theme.Space12
				btnGap := theme.Space8
				if compactBtns {
					footGap = theme.Space8
					btnGap = theme.Space6
				}
				foot := ui.Row(c.Key("app-store-create-video-foot")).
					FillWidth().MinWidth(0).
					Padding(0, theme.Space6).Gap(footGap).
					AlignItems(ui.Center).Justify(ui.SpaceBetween)
				foot.Children(func() {
					dotColor := pal.Accent
					if mcpInfo.Running || anyConnected {
						dotColor = pal.Success
					}
					statusText := theme.Tr("提示词已复制 · 粘贴给任意 AI", "Prompt copied · Paste to any AI")
					switch {
					case anyConnected:
						if stageW < 580 {
							statusText = theme.Tr("已连接本机 AI", "Local AI connected")
						} else {
							statusText = theme.Tr("已连接本机 AI · 提示词已复制", "Local AI connected · Prompt copied")
						}
					case mcpInfo.Running:
						if stageW < 580 {
							statusText = theme.Tr("MCP 已就绪", "MCP ready")
						} else {
							statusText = theme.Tr("MCP 已就绪 · 提示词已复制", "MCP ready · Prompt copied")
						}
					default:
						if stageW < 580 {
							statusText = theme.Tr("提示词已复制", "Prompt copied")
						}
					}
					statusRow := ui.Row(c.Key("app-store-create-video-status")).
						Grow(1).MinWidth(0).Gap(theme.Space6).AlignItems(ui.Center)
					bui.Probe(statusRow, "app-store-create-video-status")
					statusRow.Children(func() {
						ui.Box(c).Size(theme.Space6, theme.Space6).Shrink(0).
							Radius(theme.RadiusPill).Background(dotColor)
						ui.Text(c, statusText).
							FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
							FontWeight(theme.WeightControl).TextColor(pal.Text).
							Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					})

					zeroShrink := float32(0)
					ui.Row(c).Gap(btnGap).AlignItems(ui.Center).Shrink(0).Children(func() {
						// Primary: One-click connect local MCP clients or copy MCP JSON config.
						connectLbl := theme.Tr("一键连接 AI", "Connect AI")
						if compactBtns {
							connectLbl = theme.Tr("连接 AI", "Connect")
						}
						connectIc := icons.Plug
						connectStyle := bui.ButtonPrimary
						if mcpFeedback {
							connectLbl = ctrl.storeMCPConnectNotice
							if connectLbl == "" {
								connectLbl = theme.Tr("已连接", "Connected")
							}
							connectIc = icons.Check
							connectStyle = bui.ButtonSuccess
						}
						connectDisabled := ctrl.sup == nil
						connectBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
							ID:          "app-store-create-video-connect-mcp",
							Label:       connectLbl,
							Leading:     &connectIc,
							Style:       connectStyle,
							CompactText: true,
							Height:      theme.HeightCompact,
							PaddingX:    theme.Space12,
							Disabled:    connectDisabled,
							Shrink:      &zeroShrink,
						})
						connectTip := theme.Tr("复制标准 Block MCP 配置 JSON 到剪贴板", "Copy standard Block MCP JSON config to clipboard")
						if hasUnconnectedClient {
							connectTip = theme.Tr("自动写入本机 AI 客户端的 Block MCP 配置", "Auto-configure Block MCP in detected local AI clients")
						}
						bui.Tooltip(c, connectBtn, connectTip)
						if connectBtn.Clicked() && !connectDisabled {
							copiedNotice := theme.Tr("已复制 MCP 配置", "MCP Config Copied")
							if compactBtns {
								copiedNotice = theme.Tr("已复制配置", "Copied")
							}
							copyFallback := func(rawCfg string) {
								cfg := strings.TrimSpace(rawCfg)
								if cfg == "" {
									cfg = ctrl.sup.BuildMCPConfigJSON()
								}
								title := theme.Tr("无法写入剪贴板，请手动复制 MCP 配置", "Clipboard unavailable — copy the MCP config manually")
								if ctrl.writeClipboardWithRetry(c, title, cfg) {
									ctrl.storeMCPConnectNotice = copiedNotice
									ctrl.storeMCPConnectedAt = now
									if !testing.Testing() {
										c.After(storePromptCopiedHold)
									}
									c.Invalidate()
								}
							}
							if hasUnconnectedClient {
								res := ctrl.sup.AutoConnectMCPClients()
								if res.Err == nil && len(res.ConnectedClients) > 0 {
									ctrl.storeMCPClients = ctrl.sup.DetectMCPClients()
									ctrl.storeMCPConnectNotice = theme.Tr("已连接", "Connected")
									ctrl.storeMCPConnectedAt = now
									if !testing.Testing() {
										c.After(storePromptCopiedHold)
									}
									c.Invalidate()
								} else {
									copyFallback(res.MCPConfigJSON)
								}
							} else {
								copyFallback("")
							}
						}

						// Secondary 1: Re-copy AI prompt.
						recopyLbl := theme.Tr("复制提示词", "Copy Prompt")
						if compactBtns {
							recopyLbl = theme.Tr("提示词", "Prompt")
						}
						recopyIc := icons.Copy
						recopyStyle := bui.ButtonSecondary
						if recopied {
							recopyLbl = theme.Tr("已复制", "Copied")
							recopyIc = icons.Check
							recopyStyle = bui.ButtonSuccess
						}
						recopyBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
							ID:          "app-store-create-video-recopy",
							Label:       recopyLbl,
							Leading:     &recopyIc,
							Style:       recopyStyle,
							CompactText: true,
							Height:      theme.HeightCompact,
							PaddingX:    theme.Space10,
							Shrink:      &zeroShrink,
						})
						if recopyBtn.Clicked() {
							if ctrl.copyAIPluginPrompt(c, ctrl.storeCreateVideoIdea) {
								ctrl.storeCreateVideoRecopiedAt = now
								if !testing.Testing() {
									c.After(storePromptCopiedHold)
								}
							}
						}

						// Secondary 2: Fallback paste-code install modal for web-only AI.
						busy := ctrl.sup != nil && ctrl.sup.StoreBusy()
						pasteIc := icons.Code
						pasteBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
							ID:          "app-store-create-video-paste",
							Label:       theme.Tr("粘贴安装", "Paste Install"),
							Leading:     &pasteIc,
							Style:       bui.ButtonSecondary,
							CompactText: true,
							Height:      theme.HeightCompact,
							PaddingX:    theme.Space10,
							Disabled:    busy,
							Shrink:      &zeroShrink,
						})
						if pasteBtn.Clicked() && !busy {
							ctrl.closeCreatePluginVideo()
							ctrl.openPasteDialog()
						}
					})
				})
			})
		})
	})
}

func renderCreateVideoWarmup(c *ui.Context, pal theme.Palette, loading bool) {
	ui.Column(c.Key("app-store-create-video-warmup")).
		Absolute().Top(0).Right(0).Bottom(0).Left(0).
		Center().Gap(theme.Space12).Padding(theme.Space24).IgnoreInput(true).
		Children(func() {
			if loading {
				ui.Spinner(c).FontSize(theme.StoreIconGlyphSize).TextColor(pal.Accent).
					Label(theme.Tr("正在加载动画", "Loading animation"))
			} else {
				icons.Draw(c, icons.Sparkles, theme.StoreEmptyIconGlyph, pal.DuoIconColors(pal.Accent))
			}
			ui.Text(c, theme.Tr(
				"连接本机 MCP 或粘贴提示词给任意 AI，直接生成并安装插件",
				"Connect local MCP or paste the prompt into any AI to build and install a plugin",
			)).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
				TextColor(pal.TextSecondary).SingleLine().Ellipsis("…")
		})
}

func drawCreateVideoPlayGlyph(p *ui.Painter, r ui.Rect, col ui.Color) {
	cx := r.X + r.W*0.5 + 0.8
	cy := r.Y + r.H*0.5
	var path ui.Path
	path.Join(ui.RoundJoin)
	path.MoveTo(cx-4.2, cy-5.4)
	path.LineTo(cx+5.2, cy)
	path.LineTo(cx-4.2, cy+5.4)
	path.Close()
	p.FillPath(&path, col)
}
