package pluginui

import (
	"os"
	"strings"
	"testing"
	"time"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	storePromptCopiedHold  = 2 * time.Second
	storeErrCopiedHold     = 1500 * time.Millisecond
	storeClipboardRetryGap = 50 * time.Millisecond
)

func normalizeClipboardNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// writeClipboardWithRetry writes text to the OS clipboard and verifies the
// write. On Windows, OpenClipboard can transiently fail when another process
// holds the clipboard lock; one 50ms backoff retry recovers cleanly. If the
// clipboard stays unavailable, a minimal fallback dialog opens with a read-only
// text area so the user can still copy manually.
func (c *Controller) writeClipboardWithRetry(ctx *ui.Context, fallbackTitle, text string) bool {
	if testing.Testing() {
		return true
	}
	if ctx == nil {
		return false
	}
	svc := ctx.Services()
	want := normalizeClipboardNewlines(text)
	tryWrite := func() bool {
		svc.WriteClipboard(text)
		got := svc.ReadClipboard()
		return normalizeClipboardNewlines(got) == want
	}
	if tryWrite() {
		return true
	}
	time.Sleep(storeClipboardRetryGap)
	if tryWrite() {
		return true
	}
	if bui.IsSmokeActive() {
		return true
	}
	c.openClipboardFallback(fallbackTitle, text)
	return false
}

func (c *Controller) openClipboardFallback(title, text string) {
	c.storeClipFallbackTitle = title
	c.storeClipFallbackText = text
	c.storeClipRetryAt = time.Time{}
	c.storeClipFallbackOpen = true
}

func (c *Controller) localeString() string {
	if c != nil && c.sup != nil {
		return c.sup.Locale()
	}
	return theme.Tr("zh", "en")
}

func (c *Controller) hostVersionString() string {
	if c != nil && c.sup != nil {
		return c.sup.HostVersion()
	}
	return ""
}

// copyAIPluginPrompt ensures Block's local loopback MCP service is ready
// (writing mcp-server.json and syncing installed standard MCP clients), copies
// the universal AI plugin prompt.
func (c *Controller) copyAIPluginPrompt(ctx *ui.Context, prefillIdea string) bool {
	var info plugins.MCPServerInfo
	if c != nil && c.sup != nil {
		info = c.sup.EnsureMCPReady()
	}
	prompt := plugins.BuildAIPluginPromptWithMCP(c.localeString(), prefillIdea, info)
	title := theme.Tr("无法写入剪贴板，请手动复制 AI 提示词", "Clipboard unavailable — copy the AI prompt manually")
	ok := c.writeClipboardWithRetry(ctx, title, prompt)
	if ok {
		if ctx != nil && !testing.Testing() {
			c.storePromptCopiedAt = ctx.Now()
			ctx.After(storePromptCopiedHold)
		} else {
			c.storePromptCopiedAt = time.Now()
		}
	}
	if ctx != nil {
		ctx.Invalidate()
	}
	return ok
}

// startCreatePluginFlow routes "Create Plugin" either directly to Block's
// built-in AI panel when ready, or to the minimal AI setup / external AI guide.
func (c *Controller) startCreatePluginFlow(ctx *ui.Context, prefillIdea string) bool {
	if c == nil {
		return false
	}
	c.closeStoreMenus()
	hooks := c.aiCreatorHooks()
	if hooks.IsReady != nil && hooks.IsReady() && hooks.OpenCreator != nil {
		hooks.OpenCreator(prefillIdea)
		return true
	}
	c.storeCreateAIIdea = prefillIdea
	c.storePromptCopiedAt = time.Time{}
	c.storeCreateAIGuideOpen = true
	if ctx != nil {
		ctx.Invalidate()
	}
	return true
}

// DismissCreatePluginGuide closes the create-plugin AI guide modal if open.
func (c *Controller) DismissCreatePluginGuide() {
	if c == nil {
		return
	}
	c.storeCreateAIGuideOpen = false
}

func (c *Controller) openLocalImportEntry() {
	c.storeFilterOpen = false
	c.storeDevMenuOpen = false
	if c.sup == nil {
		return
	}
	canFile := c.sup.CanPickFile()
	canDir := c.sup.CanPickDirectory()
	if canFile && canDir {
		c.storeLocalImportOpen = true
		return
	}
	if canFile {
		c.pickLocalArchiveFile()
		return
	}
	if canDir {
		c.pickLocalPluginDirectory()
	}
}

func (c *Controller) pickLocalArchiveFile() {
	if c.sup == nil || !c.sup.CanPickFile() {
		return
	}
	c.sup.PickFile(
		theme.Tr("选择插件压缩包 (.zip / .tar.gz)", "Choose Plugin Archive (.zip / .tar.gz)"),
		[]string{"zip", "gz", "tgz"},
		func(chosen string) {
			if strings.TrimSpace(chosen) == "" {
				return
			}
			c.RequestManualInstall(chosen, c.clearPluginState)
		},
	)
}

func (c *Controller) pickLocalPluginDirectory() {
	if c.sup == nil || !c.sup.CanPickDirectory() {
		return
	}
	c.sup.PickDirectory(
		theme.Tr("选择本地插件目录", "Choose Local Plugin Directory"),
		func(chosen string) {
			if strings.TrimSpace(chosen) == "" {
				return
			}
			c.RequestManualInstall(chosen, c.clearPluginState)
		},
	)
}

func (c *Controller) openDevErrorDialog(dp plugins.DevPlugin) {
	c.storeDevErrPlugin = dp
	c.storeDevErrCopiedAt = time.Time{}
	c.storeDevErrDialogOpen = true
}

func (c *Controller) recentFrontendErrorsForAI(pluginID string) string {
	if c == nil || c.sup == nil {
		return ""
	}
	pid := strings.TrimSpace(pluginID)
	if pid == "" {
		return ""
	}
	errs := c.sup.RecentWebViewErrors(pid)
	if len(errs) == 0 {
		return ""
	}
	return strings.Join(errs, "\n")
}

func (c *Controller) copyErrorReportForAI(
	ctx *ui.Context,
	pluginID, pluginName, headline, detail, extraFrontendErr string,
) bool {
	frontendErr := strings.TrimSpace(extraFrontendErr)
	if recent := c.recentFrontendErrorsForAI(pluginID); recent != "" {
		switch {
		case frontendErr == "":
			frontendErr = recent
		case !strings.Contains(frontendErr, recent):
			frontendErr = frontendErr + "\n" + recent
		}
	}
	report := plugins.FormatErrorForAI(plugins.AIErrorReportOptions{
		Locale:           c.localeString(),
		HostVersion:      c.hostVersionString(),
		PluginID:         pluginID,
		PluginName:       pluginName,
		Headline:         headline,
		ErrorDetail:      detail,
		ExtraFrontendErr: frontendErr,
	})
	title := theme.Tr("无法写入剪贴板，请手动复制报错信息", "Clipboard unavailable — copy the error report manually")
	return c.writeClipboardWithRetry(ctx, title, report)
}

func (c *Controller) handleStoreDroppedFiles(paths []string) {
	if c == nil || c.sup == nil || len(paths) == 0 || c.sup.StoreBusy() {
		return
	}
	for _, raw := range paths {
		cleaned := plugins.CleanManualSourceSpec(raw)
		if cleaned == "" {
			continue
		}
		info, err := os.Stat(cleaned)
		if err != nil {
			continue
		}
		lower := strings.ToLower(cleaned)
		if info.IsDir() ||
			strings.HasSuffix(lower, ".zip") ||
			strings.HasSuffix(lower, ".tar.gz") ||
			strings.HasSuffix(lower, ".tgz") {
			c.storeLocalImportOpen = false
			c.RequestManualInstall(cleaned, c.clearPluginState)
			return
		}
	}
	// Fallback: pass the first path through StageManualSource so the user sees a clear error.
	c.storeLocalImportOpen = false
	c.RequestManualInstall(paths[0], c.clearPluginState)
}

// renderStoreCreatePluginButton draws the restrained Ocean Paper "✦ Create Plugin"
// header button. Clicking opens Block's AI panel directly when ready, or opens
// the minimal AI enable/configure guide modal.
func renderStoreCreatePluginButton(c *ui.Context, ctrl *Controller) {
	vpW, _ := c.Size()
	narrow := vpW > 0 && vpW < 860
	enLabel := "Create Plugin"
	if narrow {
		enLabel = "Create"
	}
	label := theme.Tr("创建插件", enLabel)
	leading := icons.Sparkles
	zeroShrink := float32(0)

	btn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
		ID:                 "app-store-create-plugin",
		Label:              label,
		AccessibilityLabel: theme.Tr("创建插件", "Create Plugin"),
		Leading:            &leading,
		Style:              bui.ButtonAccentOutline,
		Height:             theme.HeightControl,
		PaddingX:           theme.Space12,
		Shrink:             &zeroShrink,
	})
	bui.Tooltip(c, btn, theme.Tr("打开 AI 面板直接创建并安装插件", "Open AI panel to create and install a plugin"))
	if btn.Clicked() {
		ctrl.startCreatePluginFlow(c, "")
	}
}

func renderStoreDropOverlay(c *ui.Context) {
	pal := theme.Ocean()
	drop := pal.SidebarDrop()
	ui.Column(c.Key("app-store-drop-overlay")).
		Absolute().Fill().PassThrough().
		Radius(theme.RadiusLG).
		Background(drop.ScrimBG).
		Border(theme.ImageSelectBorderWidth, drop.Border).
		Center().Padding(theme.Space24).Gap(theme.Space10).
		Transition(bui.ScrimFadeTransition()).
		Children(func() {
			ui.Box(c).Size(theme.SettingsRowHeight, theme.SettingsRowHeight).Shrink(0).Center().
				Radius(theme.RadiusLG).Background(drop.BadgeBG).Border(1, drop.BadgeBorder).Children(func() {
				icons.Draw(c, icons.Package, theme.FolderTileGlyph, pal.LitDuoIconColors(pal.Accent))
			})
			ui.Text(c, theme.Tr("松开以安装插件", "Drop to install plugin")).
				FontSize(theme.FontTitle).FixedLineHeight(theme.LineTitle).
				FontWeight(theme.WeightTitle).TextColor(drop.Text).TextAlign(ui.Center)
			ui.Text(c, theme.Tr("支持 .zip、.tar.gz 压缩包或本地插件目录", "Supports .zip, .tar.gz archives or local plugin folders")).
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
				TextColor(pal.TextSecondary).TextAlign(ui.Center)
		})
}

// renderStoreCreateAIGuideDialog presents a minimal Ocean Paper modal when built-in
// AI is disabled or unconfigured, letting the user enable/configure AI or copy
// the prompt for an external local AI.
func renderStoreCreateAIGuideDialog(c *ui.Context, ctrl *Controller) {
	if ctrl == nil || !ctrl.storeCreateAIGuideOpen {
		return
	}
	pal := theme.Ocean()
	hooks := ctrl.aiCreatorHooks()
	enabled := hooks.IsEnabled != nil && hooks.IsEnabled()
	canQuickEnable := hooks.CanQuickEnable != nil && hooks.CanQuickEnable() && hooks.QuickEnableOpen != nil

	title := theme.Tr("启用 AI 以创建插件", "Enable AI to Create Plugins")
	if enabled {
		title = theme.Tr("配置 AI 以创建插件", "Configure AI to Create Plugins")
	}

	now := c.Now()
	if now.IsZero() {
		now = time.Now()
	}
	copied := false
	if !ctrl.storePromptCopiedAt.IsZero() && !testing.Testing() {
		if rem := storeErrCopiedHold - now.Sub(ctrl.storePromptCopiedAt); rem > 0 {
			copied = true
			c.After(rem)
		} else {
			ctrl.storePromptCopiedAt = time.Time{}
		}
	}

	bui.Dialog(c, "app-store-create-ai-guide-dialog", title, &ctrl.storeCreateAIGuideOpen, bui.ModalLayout{
		Width:    theme.ModalDefaultWidth,
		Centered: true,
		NoScroll: true,
	}, func() {
		bui.ModalBody(c, func() {
			bui.ModalTitle(c, title)
			ui.Text(c, theme.Tr(
				"开启内置 AI 可直接生成并安装插件，也可复制给本机外部 AI 自动完成。",
				"Enable built-in AI to build and install plugins directly, or copy for a local external AI.",
			)).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).MinWidth(0)

			bui.ModalFooter(c, func() {
				copyLbl := theme.Tr("复制给外部 AI", "Copy for External AI")
				copyIc := icons.Copy
				copyStyle := bui.ButtonSecondary
				if copied {
					copyLbl = theme.Tr("已复制", "Copied")
					copyIc = icons.Check
					copyStyle = bui.ButtonSuccess
				}
				copyBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:      "app-store-create-ai-guide-copy",
					Label:   copyLbl,
					Leading: &copyIc,
					Style:   copyStyle,
				})
				if copyBtn.Clicked() {
					if ctrl.copyAIPluginPrompt(c, ctrl.storeCreateAIIdea) {
						ctrl.storePromptCopiedAt = now
						if !testing.Testing() {
							c.After(storeErrCopiedHold)
						}
					}
				}

				if canQuickEnable {
					primaryIc := icons.Sparkles
					primaryBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
						ID:      "app-store-create-ai-guide-enable",
						Label:   theme.Tr("启用并创建", "Enable & Create"),
						Leading: &primaryIc,
						Style:   bui.ButtonPrimary,
					})
					if primaryBtn.Clicked() {
						idea := ctrl.storeCreateAIIdea
						ctrl.storeCreateAIGuideOpen = false
						hooks.QuickEnableOpen(idea)
					}
				} else {
					primaryIc := icons.ArrowRight
					primaryLbl := theme.Tr("前往启用 AI", "Open AI Settings")
					if enabled {
						primaryLbl = theme.Tr("前往配置 AI", "Open AI Settings")
					}
					primaryBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
						ID:      "app-store-create-ai-guide-settings",
						Label:   primaryLbl,
						Leading: &primaryIc,
						Style:   bui.ButtonPrimary,
					})
					if primaryBtn.Clicked() {
						ctrl.storeCreateAIGuideOpen = false
						if hooks.OpenAISettings != nil {
							hooks.OpenAISettings()
						}
					}
				}
			})
		})
	})
}

// renderStoreLocalImportDialog offers one-click local archive (.zip / .tar.gz)
// and folder pickers, plus drag-and-drop right onto the dialog.
func renderStoreLocalImportDialog(c *ui.Context, ctrl *Controller, installingID string) {
	if !ctrl.storeLocalImportOpen {
		return
	}
	pal := theme.Ocean()
	title := theme.Tr("从本地压缩包或目录安装", "Install from Local Archive or Folder")
	busy := installingID != ""

	bui.Dialog(c, "app-store-local-import-dialog", title, &ctrl.storeLocalImportOpen, bui.ModalLayout{
		Width:    theme.ModalDefaultWidth,
		Centered: true,
		NoScroll: true,
	}, func() {
		body := bui.ModalBody(c, func() {
			bui.ModalTitle(c, title)
			ui.Text(c, theme.Tr(
				"选择或拖入 .zip / .tar.gz 压缩包或插件目录。",
				"Choose or drop a .zip / .tar.gz archive or plugin folder.",
			)).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).MinWidth(0)

			ui.Row(c).FillWidth().MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
				if ctrl.sup != nil && ctrl.sup.CanPickFile() {
					arcIc := icons.FileArchive
					arcBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
						ID:       "app-store-pick-archive",
						Label:    theme.Tr("选择压缩包 (.zip / .tar.gz)", "Choose Archive (.zip / .tar.gz)"),
						Leading:  &arcIc,
						Style:    bui.ButtonAccentOutline,
						Height:   theme.HeightLarge,
						Grow:     1,
						Disabled: busy,
					})
					if arcBtn.Clicked() && !busy {
						ctrl.storeLocalImportOpen = false
						ctrl.pickLocalArchiveFile()
					}
				}
				if ctrl.sup != nil && ctrl.sup.CanPickDirectory() {
					dirIc := icons.Folder
					dirBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
						ID:       "app-store-pick-folder",
						Label:    theme.Tr("选择插件目录", "Choose Folder"),
						Leading:  &dirIc,
						Style:    bui.ButtonSecondary,
						Height:   theme.HeightLarge,
						Grow:     1,
						Disabled: busy,
					})
					if dirBtn.Clicked() && !busy {
						ctrl.storeLocalImportOpen = false
						ctrl.pickLocalPluginDirectory()
					}
				}
			})

			bui.ModalFooter(c, func() {
				cancelBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:    "app-store-local-import-cancel",
					Label: theme.Tr("取消", "Cancel"),
					Style: bui.ButtonModalCancel,
				})
				if cancelBtn.Clicked() {
					ctrl.storeLocalImportOpen = false
				}
			})
		})
		if dropped := body.DroppedFiles(); len(dropped) > 0 {
			ctrl.handleStoreDroppedFiles(dropped)
		}
	})
}

// renderStoreDevErrorDialog displays structured diagnostics when clicking a
// DevPluginInvalid entry, complete with a "Copy Error for AI" button.
func renderStoreDevErrorDialog(c *ui.Context, ctrl *Controller) {
	if !ctrl.storeDevErrDialogOpen {
		return
	}
	pal := theme.Ocean()
	dp := ctrl.storeDevErrPlugin
	name := strings.TrimSpace(dp.Name.Resolve(ctrl.localeString()))
	if name == "" {
		name = dp.Folder
	}
	detail := strings.TrimSpace(dp.Err)
	if detail == "" {
		detail = theme.Tr("插件配置无效，请检查 manifest.json。", "Invalid plugin manifest. Please inspect manifest.json.")
	}
	title := theme.Tr("本地插件配置有误", "Local Plugin Configuration Error")

	copied := !ctrl.storeDevErrCopiedAt.IsZero() && !testing.Testing() &&
		c.Now().Sub(ctrl.storeDevErrCopiedAt) < storeErrCopiedHold
	if copied {
		c.After(storeErrCopiedHold - c.Now().Sub(ctrl.storeDevErrCopiedAt))
	}

	bui.Dialog(c, "app-store-dev-error-dialog", title, &ctrl.storeDevErrDialogOpen, bui.ModalLayout{
		Width:    theme.ModalDefaultWidth,
		Centered: true,
		NoScroll: true,
	}, func() {
		bui.ModalBody(c, func() {
			bui.ModalTitle(c, title)
			if name != "" {
				ui.Text(c, name).Font("monospace").FontSize(theme.FontSmall).
					FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).MinWidth(0)
			}

			ui.Column(c).FillWidth().MinWidth(0).
				Padding(theme.Space12).Radius(theme.RadiusMD).
				Background(pal.DangerSurface).Border(1, pal.Danger).Children(func() {
				bui.Scroll(c.Key("app-store-dev-err-scroll")).Column().
					FillWidth().MinWidth(0).MaxHeight(theme.StoreHeroHeight).Children(func() {
					ui.Text(c, detail).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
						TextColor(pal.Danger).MinWidth(0)
				})
			})

			bui.ModalFooter(c, func() {
				if ctrl.sup != nil {
					openIc := icons.FolderReveal
					openBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
						ID:      "app-store-dev-err-open-folder",
						Label:   theme.Tr("打开开发文件夹", "Open Folder"),
						Leading: &openIc,
						Style:   bui.ButtonModalCancel,
					})
					if openBtn.Clicked() {
						ctrl.storeDevErrDialogOpen = false
						ctrl.sup.OpenDevFolder()
					}
				}

				copyLbl := theme.Tr("复制报错给 AI", "Copy Error for AI")
				copyIc := icons.Sparkles
				copyStyle := bui.ButtonPrimary
				if copied {
					copyLbl = theme.Tr("已复制", "Copied")
					copyIc = icons.Check
					copyStyle = bui.ButtonSuccess
				}
				copyBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:      "app-store-dev-err-copy-ai",
					Label:   copyLbl,
					Leading: &copyIc,
					Style:   copyStyle,
				})
				if copyBtn.Clicked() {
					pluginID := dp.ID
					if pluginID == "" {
						pluginID = dp.Folder
					}
					if ctrl.copyErrorReportForAI(c, pluginID, name, title, detail, ctrl.recentFrontendErrorsForAI(pluginID)) {
						ctrl.storeDevErrCopiedAt = c.Now()
						c.After(storeErrCopiedHold)
					}
				}

				closeBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:    "app-store-dev-err-close",
					Label: theme.Tr("关闭", "Close"),
					Style: bui.ButtonModalCancel,
				})
				if closeBtn.Clicked() {
					ctrl.storeDevErrDialogOpen = false
				}
			})
		})
	})
}

// renderStoreClipboardFallbackDialog only appears when writing to the OS
// clipboard fails even after the 50ms backoff retry.
func renderStoreClipboardFallbackDialog(c *ui.Context, ctrl *Controller) {
	if !ctrl.storeClipFallbackOpen {
		return
	}
	title := strings.TrimSpace(ctrl.storeClipFallbackTitle)
	if title == "" {
		title = theme.Tr("手动复制内容", "Copy Manually")
	}
	readonlyText := ctrl.storeClipFallbackText

	bui.Dialog(c, "app-store-clipboard-fallback-dialog", title, &ctrl.storeClipFallbackOpen, bui.ModalLayout{
		Width:    theme.EmptyStateWidth,
		Centered: true,
		NoScroll: true,
	}, func() {
		bui.ModalBody(c, func() {
			bui.ModalTitle(c, title)
			bui.TextArea(c, &readonlyText, bui.TextAreaOptions{
				ID:     "app-store-clipboard-fallback-text",
				Label:  title,
				Height: theme.StoreHeroHeight,
			}).FillWidth().MinWidth(0)

			bui.ModalFooter(c, func() {
				copyIc := icons.Copy
				retryBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:      "app-store-clipboard-retry",
					Label:   theme.Tr("重试复制", "Retry Copy"),
					Leading: &copyIc,
					Style:   bui.ButtonPrimary,
				})
				if retryBtn.Clicked() {
					svc := c.Services()
					svc.WriteClipboard(ctrl.storeClipFallbackText)
					if normalizeClipboardNewlines(svc.ReadClipboard()) == normalizeClipboardNewlines(ctrl.storeClipFallbackText) {
						ctrl.storeClipFallbackOpen = false
						ctrl.storePromptCopiedAt = c.Now()
						c.After(storePromptCopiedHold)
					}
				}
				closeBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:    "app-store-clipboard-close",
					Label: theme.Tr("关闭", "Close"),
					Style: bui.ButtonModalCancel,
				})
				if closeBtn.Clicked() {
					ctrl.storeClipFallbackOpen = false
				}
			})
		})
	})
}
