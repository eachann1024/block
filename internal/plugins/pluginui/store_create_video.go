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
		_ = c.sup.EnsureMCPReady()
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

// DismissCreatePluginGuide closes the create-plugin video modal and hides the
// return guide banner. Call on the UI/main thread.
func (c *Controller) DismissCreatePluginGuide() {
	if c == nil {
		return
	}
	c.closeCreatePluginVideo()
	c.setStoreGuideVisible(false)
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
	hasUnconnectedClient := false
	for _, cl := range ctrl.storeMCPClients {
		if cl.Detected && !cl.Connected {
			hasUnconnectedClient = true
			break
		}
	}
	needsManualRetry := ctrl.sup != nil && (!mcpInfo.Running || hasUnconnectedClient)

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

				// 2. Minimal single-row bottom strip: ready status on left, clean Paste Install on right.
				foot := ui.Row(c.Key("app-store-create-video-foot")).
					FillWidth().MinWidth(0).
					Padding(0, theme.Space6).Gap(theme.Space12).
					AlignItems(ui.Center).Justify(ui.SpaceBetween)
				foot.Children(func() {
					dotColor := pal.Accent
					if mcpInfo.Running || recopied {
						dotColor = pal.Success
					}
					statusText := theme.Tr("提示词已复制 · 粘贴给任意 AI", "Prompt copied · Paste to any AI")
					switch {
					case recopied:
						statusText = theme.Tr("提示词已重新复制", "Prompt copied again")
					case mcpInfo.Running:
						if stageW < 520 {
							statusText = theme.Tr("本机 AI 直连已就绪", "Local AI ready")
						} else {
							statusText = theme.Tr("本机 AI 直连已就绪 · 提示词已复制", "Local AI ready · Prompt copied")
						}
					default:
						if stageW < 520 {
							statusText = theme.Tr("提示词已复制", "Prompt copied")
						}
					}
					statusRow := ui.Row(c.Key("app-store-create-video-status")).
						Grow(1).MinWidth(0).Gap(theme.Space6).AlignItems(ui.Center).
						Cursor(ui.CursorPointer)
					bui.Probe(statusRow, "app-store-create-video-status")
					statusRow.Children(func() {
						ui.Box(c).Size(theme.Space6, theme.Space6).Shrink(0).
							Radius(theme.RadiusPill).Background(dotColor)
						ui.Text(c, statusText).
							FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
							FontWeight(theme.WeightControl).TextColor(pal.Text).
							Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					})
					bui.Tooltip(c, statusRow, theme.Tr("点击重新复制 AI 提示词", "Click to copy AI prompt again"))
					if statusRow.Clicked() {
						if ctrl.copyAIPluginPrompt(c, ctrl.storeCreateVideoIdea) {
							if ctrl.sup != nil {
								ctrl.storeMCPClients = ctrl.sup.DetectMCPClients()
							}
							ctrl.storeCreateVideoRecopiedAt = now
							if !testing.Testing() {
								c.After(storePromptCopiedHold)
							}
						}
					}

					zeroShrink := float32(0)
					busy := ctrl.sup != nil && ctrl.sup.StoreBusy()
					renderPasteBtn := func() {
						pasteIc := icons.Code
						pasteBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
							ID:          "app-store-create-video-paste",
							Label:       theme.Tr("粘贴安装", "Paste Install"),
							Leading:     &pasteIc,
							Style:       bui.ButtonPrimary,
							CompactText: true,
							Height:      theme.HeightCompact,
							PaddingX:    theme.Space12,
							Disabled:    busy,
							Shrink:      &zeroShrink,
						})
						bui.Tooltip(c, pasteBtn, theme.Tr("把网页版 AI 生成的代码粘贴进来即可自动安装", "Paste code from any web AI to install"))
						if pasteBtn.Clicked() && !busy {
							ctrl.closeCreatePluginVideo()
							ctrl.openPasteDialog()
						}
					}

					if needsManualRetry || mcpFeedback {
						ui.Row(c.Key("app-store-create-video-actions")).
							Gap(theme.Space8).AlignItems(ui.Center).Shrink(0).
							Children(func() {
								retryLbl := theme.Tr("重试直连", "Retry Connect")
								retryIc := icons.Plug
								retryStyle := bui.ButtonSecondary
								retryTip := theme.Tr("重新启动本机 AI 直连服务并同步配置", "Retry local AI direct service and config sync")
								if mcpFeedback {
									retryLbl = ctrl.storeMCPConnectNotice
									if retryLbl == "" {
										retryLbl = theme.Tr("已就绪", "Ready")
									}
									retryIc = icons.Check
									retryStyle = bui.ButtonSuccess
									retryTip = theme.Tr("本机 AI 直连已就绪", "Local AI direct connect ready")
								}
								retryBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
									ID:          "app-store-create-video-connect-mcp",
									Label:       retryLbl,
									Leading:     &retryIc,
									Style:       retryStyle,
									CompactText: true,
									Height:      theme.HeightCompact,
									PaddingX:    theme.Space10,
									Shrink:      &zeroShrink,
								})
								bui.Tooltip(c, retryBtn, retryTip)
								if retryBtn.Clicked() && !mcpFeedback && ctrl.sup != nil {
									res := ctrl.sup.AutoConnectMCPClients()
									ctrl.storeMCPClients = ctrl.sup.DetectMCPClients()
									if ctrl.sup.MCPServerInfo().Running && res.Err == nil {
										ctrl.copyAIPluginPrompt(c, ctrl.storeCreateVideoIdea)
										ctrl.storeMCPConnectNotice = theme.Tr("已就绪", "Ready")
										ctrl.storeMCPConnectedAt = now
										if !testing.Testing() {
											c.After(storePromptCopiedHold)
										}
										c.Invalidate()
									} else {
										cfg := strings.TrimSpace(res.MCPConfigJSON)
										if cfg == "" {
											cfg = ctrl.sup.BuildMCPConfigJSON()
										}
										title := theme.Tr("无法写入剪贴板，请手动复制 MCP 配置", "Clipboard unavailable — copy the MCP config manually")
										if ctrl.writeClipboardWithRetry(c, title, cfg) {
											ctrl.storeMCPConnectNotice = theme.Tr("已复制配置", "Config Copied")
											ctrl.storeMCPConnectedAt = now
											if !testing.Testing() {
												c.After(storePromptCopiedHold)
											}
											c.Invalidate()
										}
									}
								}
								renderPasteBtn()
							})
					} else {
						renderPasteBtn()
					}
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
				"提示词发给任意本机 AI 可直接安装，网页版 AI 可粘贴代码安装",
				"Send the prompt to any local AI to install directly, or paste code from web AI",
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
