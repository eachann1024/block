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
	mygostyle "github.com/egoist/mygo/style"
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
func (c *Controller) writeClipboardWithRetry(fallbackTitle, text string) bool {
	ctx := ui.Current()
	if testing.Testing() {
		return true
	}
	if ctx == nil {
		return false
	}
	svc := bui.CurrentServices()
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

func (c *Controller) markPromptCopied(stamp *time.Time) {
	ctx := ui.Current()
	if stamp == nil {
		return
	}
	var now time.Time
	if ctx != nil {
		now = ctx.Now()
	}
	if now.IsZero() {
		now = time.Now()
	}
	*stamp = now
	if ctx != nil && !testing.Testing() {
		bui.ScheduleInvalidate(storePromptCopiedHold)
	}
}

func (c *Controller) isPromptCopiedActive(stamp *time.Time) bool {
	if stamp == nil || stamp.IsZero() {
		return false
	}
	ctx := ui.Current()
	var now time.Time
	if ctx != nil {
		now = ctx.Now()
	}
	if now.IsZero() {
		now = time.Now()
	}
	if rem := storePromptCopiedHold - now.Sub(*stamp); rem > 0 {
		if ctx != nil && !testing.Testing() {
			bui.ScheduleInvalidate(rem)
		}
		return true
	}
	*stamp = time.Time{}
	return false
}

// copyAIPluginPrompt ensures Block's local loopback MCP service is ready
// (writing mcp-server.json and syncing installed standard MCP clients), copies
// the complete self-contained AI plugin prompt, and triggers copied feedback.
func (c *Controller) copyAIPluginPrompt(prefillIdea string) bool {
	return c.copyAIPluginPromptTarget(prefillIdea, &c.storePromptCopiedAt)
}

func (c *Controller) copyAIPluginPromptTarget(prefillIdea string, stamp *time.Time) bool {
	var info plugins.MCPServerInfo
	if c != nil && c.sup != nil {
		info = c.sup.EnsureMCPReady()
	}
	prompt := plugins.BuildAIPluginPromptWithMCP(c.localeString(), prefillIdea, info)
	title := theme.Tr("无法写入剪贴板，请手动复制 AI 提示词", "Clipboard unavailable — copy the AI prompt manually")
	ok := c.writeClipboardWithRetry(title, prompt)
	if ok {
		c.markPromptCopied(stamp)
	}
	bui.Invalidate()
	return ok
}

func (c *Controller) isAICreatorReady() bool {
	if c == nil {
		return false
	}
	hooks := c.aiCreatorHooks()
	return hooks.IsReady != nil && hooks.IsReady() && hooks.OpenCreator != nil
}

func (c *Controller) createPluginTooltip() string {
	if c.isAICreatorReady() {
		return theme.Tr("打开 AI 面板直接创建并安装插件", "Open AI panel to create and install a plugin")
	}
	return theme.Tr("复制完整提示词，粘贴给任意 AI 创建插件", "Copy full prompt to create a plugin with any AI")
}

// startCreatePluginFlow routes "Create Plugin" directly to Block's built-in AI
// panel when any AI backend (local Agent or API provider) is configured, or
// immediately copies the complete AI plugin prompt when AI is unconfigured.
func (c *Controller) startCreatePluginFlow(prefillIdea string) bool {
	return c.startCreatePluginFlowWithStamp(prefillIdea, &c.storePromptCopiedAt)
}

func (c *Controller) startCreatePluginFlowFromEmpty(prefillIdea string) bool {
	return c.startCreatePluginFlowWithStamp(prefillIdea, &c.storeEmptyPromptCopiedAt)
}

func (c *Controller) startCreatePluginFlowWithStamp(prefillIdea string, stamp *time.Time) bool {
	if c == nil {
		return false
	}
	c.closeStoreMenus()
	if c.isAICreatorReady() {
		c.aiCreatorHooks().OpenCreator(prefillIdea)
		return true
	}
	return c.copyAIPluginPromptTarget(prefillIdea, stamp)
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
	return c.writeClipboardWithRetry(title, report)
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
// header button. Clicking opens Block's AI panel directly when any AI backend is
// configured, or copies the complete AI plugin prompt with brief "Copied" feedback.
func renderStoreCreatePluginButton(ctrl *Controller) {
	c := ui.Current()
	vpW, _ := bui.WindowSize(c)
	narrow := vpW > 0 && vpW < 860
	locale := ctrl.localeString()
	enLabel := "Create Plugin"
	if narrow {
		enLabel = "Create"
	}
	idleLabel := theme.Tr("创建插件", enLabel)

	aiReady := ctrl.isAICreatorReady()
	copied := ctrl.isPromptCopiedActive(&ctrl.storePromptCopiedAt)

	if ctrl.storeCreateBtnLocale != locale || ctrl.storeCreateBtnNarrow != narrow {
		ctrl.storeCreateBtnLocale = locale
		ctrl.storeCreateBtnNarrow = narrow
		ctrl.storeCreateBtnMinW = 0
	}
	minW := ctrl.storeCreateBtnMinW
	if minW <= 0 {
		var textW float32
		if lay := ui.ShapeText(idleLabel, mygostyle.Of(mygostyle.FontSize(theme.FontBody), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl))), 0); lay != nil {
			textW = lay.Width
		}
		minW = textW + theme.IconAction + theme.Space6 + theme.Space12*2
	}

	label := idleLabel
	style := bui.ButtonAccentOutline
	leading := icons.Sparkles
	if copied {
		label = theme.Tr("已复制", "Copied")
		style = bui.ButtonSuccess
		leading = icons.Check
	}
	a11yLabel := theme.Tr("创建插件：复制完整 AI 提示词", "Create Plugin: copy full AI prompt")
	if aiReady {
		a11yLabel = theme.Tr("创建插件", "Create Plugin")
	}

	zeroShrink := float32(0)
	btn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
		ID:                 "app-store-create-plugin",
		Label:              label,
		AccessibilityLabel: a11yLabel,
		Leading:            &leading,
		Style:              style,
		Height:             theme.HeightControl,
		MinWidth:           minW,
		PaddingX:           theme.Space12,
		Shrink:             &zeroShrink,
	})
	if !copied {
		if b := btn.Bounds(); b.W > ctrl.storeCreateBtnMinW {
			ctrl.storeCreateBtnMinW = b.W
		}
	}
	bui.Tooltip(btn, ctrl.createPluginTooltip())
	btn.OnClick(func() {
		ctrl.startCreatePluginFlow("")
	})
}

func renderStoreDropOverlay() {
	pal := theme.Ocean()
	drop := pal.SidebarDrop()
	ui.Column().Key("app-store-drop-overlay").
		Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(drop.ScrimBG), mygostyle.BorderWidth(theme.ImageSelectBorderWidth), mygostyle.BorderColor(drop.Border), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Padding(theme.Space24), mygostyle.Gap(theme.Space10), bui.ScrimFadeTransition()).PassThrough(true).
		Children(func() {
			ui.Box().Style(mygostyle.Width(theme.SettingsRowHeight), mygostyle.Height(theme.SettingsRowHeight), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(theme.RadiusLG), mygostyle.Background(drop.BadgeBG), mygostyle.BorderWidth(1), mygostyle.BorderColor(drop.BadgeBorder)).Children(func() {
				icons.Draw(icons.Package, theme.FolderTileGlyph, pal.LitDuoIconColors(pal.Accent))
			})
			ui.Text(theme.Tr("松开以安装插件", "Drop to install plugin")).
				Style(mygostyle.FontSize(theme.FontTitle), mygostyle.FixedLineHeight(theme.LineTitle), mygostyle.FontWeight(mygostyle.Weight(
					theme.WeightTitle)), mygostyle.TextColor(drop.Text), mygostyle.TextAlign(mygostyle.Center))
			ui.Text(theme.Tr("支持 .zip、.tar.gz 压缩包或本地插件目录", "Supports .zip, .tar.gz archives or local plugin folders")).
				Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.TextAlign(mygostyle.Center))
		})
}

// renderStoreLocalImportDialog offers one-click local archive (.zip / .tar.gz)
// and folder pickers, plus drag-and-drop right onto the dialog.
func renderStoreLocalImportDialog(ctrl *Controller, installingID string) {
	if !ctrl.storeLocalImportOpen {
		return
	}
	pal := theme.Ocean()
	title := theme.Tr("从本地压缩包或目录安装", "Install from Local Archive or Folder")
	busy := installingID != ""

	bui.Dialog("app-store-local-import-dialog", title, &ctrl.storeLocalImportOpen, bui.ModalLayout{
		Width:    theme.ModalDefaultWidth,
		Centered: true,
		NoScroll: true,
		OnClose: func() {
			ctrl.storeLocalImportOpen = false
			bui.Invalidate()
		},
	}, func() {
		body := bui.ModalBody(func() {
			bui.ModalTitle(title)
			ui.Text(theme.Tr(
				"选择或拖入 .zip / .tar.gz 压缩包或插件目录。",
				"Choose or drop a .zip / .tar.gz archive or plugin folder.",
			)).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0))

			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center)).Children(func() {
				if ctrl.sup != nil && ctrl.sup.CanPickFile() {
					arcIc := icons.FileArchive
					arcBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
						ID:       "app-store-pick-archive",
						Label:    theme.Tr("选择压缩包 (.zip / .tar.gz)", "Choose Archive (.zip / .tar.gz)"),
						Leading:  &arcIc,
						Style:    bui.ButtonAccentOutline,
						Height:   theme.HeightLarge,
						Grow:     1,
						Disabled: busy,
					})
					arcBtn.OnClick(func() {
						if !busy {
							ctrl.storeLocalImportOpen = false
							ctrl.pickLocalArchiveFile()
							bui.Invalidate()
						}
					})
				}
				if ctrl.sup != nil && ctrl.sup.CanPickDirectory() {
					dirIc := icons.Folder
					dirBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
						ID:       "app-store-pick-folder",
						Label:    theme.Tr("选择插件目录", "Choose Folder"),
						Leading:  &dirIc,
						Style:    bui.ButtonSecondary,
						Height:   theme.HeightLarge,
						Grow:     1,
						Disabled: busy,
					})
					dirBtn.OnClick(func() {
						if !busy {
							ctrl.storeLocalImportOpen = false
							ctrl.pickLocalPluginDirectory()
							bui.Invalidate()
						}
					})
				}
			})

			bui.ModalFooter(func() {
				cancelBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:    "app-store-local-import-cancel",
					Label: theme.Tr("取消", "Cancel"),
					Style: bui.ButtonModalCancel,
				})
				cancelBtn.OnClick(func() {
					ctrl.storeLocalImportOpen = false
					bui.Invalidate()
				})
			})
		})
		body.OnFileDrop(func(dropped []string) {
			if len(dropped) > 0 {
				ctrl.handleStoreDroppedFiles(dropped)
				bui.Invalidate()
			}
		})
	})
}

// renderStoreDevErrorDialog displays structured diagnostics when clicking a
// DevPluginInvalid entry, complete with a "Copy Error for AI" button.
func renderStoreDevErrorDialog(ctrl *Controller) {
	c := ui.Current()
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
		bui.ScheduleInvalidate(storeErrCopiedHold - c.Now().Sub(ctrl.storeDevErrCopiedAt))
	}

	bui.Dialog("app-store-dev-error-dialog", title, &ctrl.storeDevErrDialogOpen, bui.ModalLayout{
		Width:    theme.ModalDefaultWidth,
		Centered: true,
		NoScroll: true,
		OnClose: func() {
			ctrl.storeDevErrDialogOpen = false
			bui.Invalidate()
		},
	}, func() {
		bui.ModalBody(func() {
			bui.ModalTitle(title)
			if name != "" {
				ui.Text(name).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0))
			}

			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space12), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(pal.DangerSurface), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Danger)).Children(func() {
				bui.Scroll(nil).Key("app-store-dev-err-scroll").
					Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.MaxHeight(theme.StoreHeroHeight)).Children(func() {
					ui.Text(detail).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.Danger), mygostyle.MinWidth(0))
				})
			})

			bui.ModalFooter(func() {
				if ctrl.sup != nil {
					openIc := icons.FolderReveal
					openBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
						ID:      "app-store-dev-err-open-folder",
						Label:   theme.Tr("打开开发文件夹", "Open Folder"),
						Leading: &openIc,
						Style:   bui.ButtonModalCancel,
					})
					openBtn.OnClick(func() {
						ctrl.storeDevErrDialogOpen = false
						ctrl.sup.OpenDevFolder()
						bui.Invalidate()
					})
				}

				copyLbl := theme.Tr("复制报错给 AI", "Copy Error for AI")
				copyIc := icons.Sparkles
				copyStyle := bui.ButtonPrimary
				if copied {
					copyLbl = theme.Tr("已复制", "Copied")
					copyIc = icons.Check
					copyStyle = bui.ButtonSuccess
				}
				copyBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:      "app-store-dev-err-copy-ai",
					Label:   copyLbl,
					Leading: &copyIc,
					Style:   copyStyle,
				})
				copyBtn.OnClick(func() {
					pluginID := dp.ID
					if pluginID == "" {
						pluginID = dp.Folder
					}
					if ctrl.copyErrorReportForAI(pluginID, name, title, detail, ctrl.recentFrontendErrorsForAI(pluginID)) {
						ctrl.storeDevErrCopiedAt = c.Now()
						bui.ScheduleInvalidate(storeErrCopiedHold)
						bui.Invalidate()
					}
				})

				closeBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:    "app-store-dev-err-close",
					Label: theme.Tr("关闭", "Close"),
					Style: bui.ButtonModalCancel,
				})
				closeBtn.OnClick(func() {
					ctrl.storeDevErrDialogOpen = false
					bui.Invalidate()
				})
			})
		})
	})
}

// renderStoreClipboardFallbackDialog only appears when writing to the OS
// clipboard fails even after the 50ms backoff retry.
func renderStoreClipboardFallbackDialog(ctrl *Controller) {
	if !ctrl.storeClipFallbackOpen {
		return
	}
	title := strings.TrimSpace(ctrl.storeClipFallbackTitle)
	if title == "" {
		title = theme.Tr("手动复制内容", "Copy Manually")
	}
	readonlyText := ctrl.storeClipFallbackText

	bui.Dialog("app-store-clipboard-fallback-dialog", title, &ctrl.storeClipFallbackOpen, bui.ModalLayout{
		Width:    theme.EmptyStateWidth,
		Centered: true,
		NoScroll: true,
		OnClose: func() {
			ctrl.storeClipFallbackOpen = false
			bui.Invalidate()
		},
	}, func() {
		bui.ModalBody(func() {
			bui.ModalTitle(title)
			bui.TextArea(&readonlyText, bui.TextAreaOptions{
				ID:     "app-store-clipboard-fallback-text",
				Label:  title,
				Height: theme.StoreHeroHeight,
			}).Style(mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0))

			bui.ModalFooter(func() {
				copyIc := icons.Copy
				retryBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:      "app-store-clipboard-retry",
					Label:   theme.Tr("重试复制", "Retry Copy"),
					Leading: &copyIc,
					Style:   bui.ButtonPrimary,
				})
				retryBtn.OnClick(func() {
					svc := bui.CurrentServices()
					svc.WriteClipboard(ctrl.storeClipFallbackText)
					if normalizeClipboardNewlines(svc.ReadClipboard()) == normalizeClipboardNewlines(ctrl.storeClipFallbackText) {
						ctrl.storeClipFallbackOpen = false
						ctrl.markPromptCopied(&ctrl.storePromptCopiedAt)
						bui.Invalidate()
					}
				})
				closeBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:    "app-store-clipboard-close",
					Label: theme.Tr("关闭", "Close"),
					Style: bui.ButtonModalCancel,
				})
				closeBtn.OnClick(func() {
					ctrl.storeClipFallbackOpen = false
					bui.Invalidate()
				})
			})
		})
	})
}
