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
// the universal AI plugin prompt, and reveals the single-line return bar.
func (c *Controller) copyAIPluginPrompt(ctx *ui.Context, prefillIdea string) bool {
	var info plugins.MCPServerInfo
	if c != nil && c.sup != nil {
		info = c.sup.EnsureMCPReady()
	}
	prompt := plugins.BuildAIPluginPromptWithMCP(c.localeString(), prefillIdea, info)
	title := theme.Tr("无法写入剪贴板，请手动复制 AI 提示词", "Clipboard unavailable — copy the AI prompt manually")
	ok := c.writeClipboardWithRetry(ctx, title, prompt)
	c.setStoreGuideVisible(true)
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

func (c *Controller) openPasteDialog() {
	c.storeFilterOpen = false
	c.storeDevMenuOpen = false
	c.storeLinkDialogOpen = false
	c.storeLocalImportOpen = false
	c.closeCreatePluginVideo()
	c.storePasteError = ""
	c.storePasteDialogOpen = true
	c.storePasteFocusPending = true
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
// header button. Clicking immediately copies the 2.6–3.0 KB self-contained AI
// prompt without opening a modal, switches to a fixed-width success state for 2s,
// and reveals the single-line return bar below the header.
func renderStoreCreatePluginButton(c *ui.Context, ctrl *Controller) {
	vpW, _ := c.Size()
	narrow := vpW > 0 && vpW < 860
	locale := ctrl.localeString()

	enLabel := "Create Plugin"
	if narrow {
		enLabel = "Create"
	}
	idleLabel := theme.Tr("创建插件", enLabel)

	copied := false
	if !ctrl.storePromptCopiedAt.IsZero() && !testing.Testing() {
		if rem := storePromptCopiedHold - c.Now().Sub(ctrl.storePromptCopiedAt); rem > 0 {
			copied = true
			c.After(rem)
		} else {
			ctrl.storePromptCopiedAt = time.Time{}
		}
	}

	if ctrl.storeCreateBtnLocale != locale || ctrl.storeCreateBtnNarrow != narrow {
		ctrl.storeCreateBtnLocale = locale
		ctrl.storeCreateBtnNarrow = narrow
		ctrl.storeCreateBtnMinW = 0
	}
	minW := ctrl.storeCreateBtnMinW
	if minW <= 0 {
		// Measure idle label plus leading icon, gap, and horizontal padding so the
		// first click to "Copied" already holds its exact width with zero jitter.
		textW, _ := c.MeasureText(0, ui.Span{Text: idleLabel, Size: theme.FontBody, Weight: theme.WeightControl})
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

	zeroShrink := float32(0)
	btn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
		ID:                 "app-store-create-plugin",
		Label:              label,
		AccessibilityLabel: theme.Tr("创建插件：复制 AI 提示词", "Create Plugin: copy AI prompt"),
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
	bui.RichTooltip(c, btn, bui.TooltipSpec{
		Rows: []bui.TooltipRow{{
			Trigger: theme.Tr("复制 AI 提示词并打开引导，本机 AI 可自动直连，网页版 AI 可粘贴安装", "Copy AI prompt and open guide — local AI connects directly, web AI can paste to install"),
		}},
	})
	if btn.Clicked() {
		ctrl.storeFilterOpen = false
		ctrl.storeDevMenuOpen = false
		ctrl.startCreatePluginFlow(c, "")
	}
}

// renderStoreGuideBanner draws the dismissible single-line return bar directly
// under the App Store header only after the user copies the AI prompt.
func renderStoreGuideBanner(c *ui.Context, ctrl *Controller) {
	if !ctrl.isStoreGuideVisible() {
		return
	}
	pal := theme.Ocean()
	busy := ctrl.sup != nil && ctrl.sup.StoreBusy()

	bar := ui.Row(c.Key("app-store-guide-bar")).FillWidth().MinWidth(0).
		Padding(theme.Space8, theme.Space12).Gap(theme.Space8).
		AlignItems(ui.Center).
		Transition(bui.CascadeRowTransition(0))
	if theme.GlassShellEnabled() {
		bui.GroupCardSurface(bar)
	} else {
		bar.Radius(theme.RadiusMD).Background(pal.Card).Border(1, pal.Hairline)
	}
	bui.Probe(bar, "app-store-guide-bar")

	bar.Children(func() {
		icons.Draw(c, icons.Sparkles, theme.IconAction, pal.DuoIconColors(pal.Accent))
		guide := theme.Tr("提示词已复制 · 发给任意 AI，网页版生成的代码点右侧粘贴安装", "Prompt copied — send to any AI, or paste web AI code to install")
		if ctrl.sup != nil && ctrl.sup.MCPServerInfo().Running {
			guide = theme.Tr("提示词已复制 · 本机 AI 会自动装好，网页版代码点右侧粘贴安装", "Prompt copied — local AI installs it for you; paste web AI code here")
		}
		ui.Text(c, guide).
			FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
			TextColor(pal.TextSecondary).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")

		zeroShrink := float32(0)
		pasteIc := icons.Code
		pasteBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
			ID:          "app-store-paste-install",
			Label:       theme.Tr("粘贴安装", "Paste Install"),
			Leading:     &pasteIc,
			Style:       bui.ButtonAccentOutline,
			CompactText: true,
			Height:      theme.HeightCompact,
			PaddingX:    theme.Space10,
			Disabled:    busy,
			Shrink:      &zeroShrink,
		})
		if pasteBtn.Clicked() && !busy {
			ctrl.openPasteDialog()
		}

		if ctrl.sup != nil && (ctrl.sup.CanPickFile() || ctrl.sup.CanPickDirectory()) {
			folderIc := icons.Folder
			importBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
				ID:          "app-store-import-local",
				Label:       theme.Tr("本地导入", "Import Local"),
				Leading:     &folderIc,
				Style:       bui.ButtonSecondary,
				CompactText: true,
				Height:      theme.HeightCompact,
				PaddingX:    theme.Space10,
				Disabled:    busy,
				Shrink:      &zeroShrink,
			})
			if importBtn.Clicked() && !busy {
				ctrl.openLocalImportEntry()
			}
		}

		dismissBtn := bui.IconButton(c, icons.Close, bui.IconButtonOptions{
			ID:      "app-store-dismiss-guide",
			Label:   theme.Tr("关闭引导条", "Dismiss guide"),
			Tooltip: theme.Tr("关闭", "Dismiss"),
			Variant: bui.IconPlain,
		})
		if dismissBtn.Clicked() {
			ctrl.setStoreGuideVisible(false)
			c.Invalidate()
		}
	})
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

// renderStorePasteDialog draws the minimal modal for pasting full AI replies,
// single-file JS, multi-file blocks, or local archive/folder paths.
func renderStorePasteDialog(c *ui.Context, ctrl *Controller, installingID string) {
	if !ctrl.storePasteDialogOpen {
		return
	}
	pal := theme.Ocean()
	title := theme.Tr("粘贴 AI 代码安装", "Paste AI Code to Install")

	bui.Dialog(c, "app-store-paste-dialog", title, &ctrl.storePasteDialogOpen, bui.ModalLayout{
		Width:    theme.EmptyStateWidth,
		Centered: true,
		NoScroll: true,
	}, func() {
		bui.ModalBody(c, func() {
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space8).Children(func() {
				bui.ModalTitle(c, title)
				copyIc := icons.Copy
				readBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:          "app-store-paste-read-clipboard",
					Label:       theme.Tr("从剪贴板读取", "Read Clipboard"),
					Leading:     &copyIc,
					Style:       bui.ButtonSecondary,
					CompactText: true,
					Height:      theme.HeightCompact,
					PaddingX:    theme.Space10,
				})
				if readBtn.Clicked() {
					if clip := c.Services().ReadClipboard(); strings.TrimSpace(clip) != "" {
						ctrl.storePasteText = clip
						ctrl.storePasteError = ""
						c.Invalidate()
					}
				}
			})

			ui.Text(c, theme.Tr(
				"粘贴 AI 回复的代码块，或本地 .zip / 插件目录路径。",
				"Paste AI code blocks or a local .zip / plugin folder path.",
			)).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary).MinWidth(0)

			area := bui.TextArea(c, &ctrl.storePasteText, bui.TextAreaOptions{
				ID:          "app-store-paste-input",
				Label:       theme.Tr("插件代码或路径", "Plugin code or path"),
				Placeholder: theme.Tr("在此粘贴 AI 输出的全部内容…", "Paste the full AI response here…"),
				Height:      theme.StoreHeroHeight,
			}).FillWidth().MinWidth(0)
			if ctrl.storePasteFocusPending {
				area.Focus()
				ctrl.storePasteFocusPending = false
			}
			if area.Changed() && ctrl.storePasteError != "" {
				ctrl.storePasteError = ""
			}

			if errMsg := strings.TrimSpace(ctrl.storePasteError); errMsg != "" {
				fmtCopied := !ctrl.storePasteFmtCopiedAt.IsZero() && !testing.Testing() &&
					c.Now().Sub(ctrl.storePasteFmtCopiedAt) < storeErrCopiedHold
				if fmtCopied {
					c.After(storeErrCopiedHold - c.Now().Sub(ctrl.storePasteFmtCopiedAt))
				}
				errCopied := !ctrl.storePasteErrCopiedAt.IsZero() && !testing.Testing() &&
					c.Now().Sub(ctrl.storePasteErrCopiedAt) < storeErrCopiedHold
				if errCopied {
					c.After(storeErrCopiedHold - c.Now().Sub(ctrl.storePasteErrCopiedAt))
				}
				ui.Column(c.Key("app-store-paste-error")).FillWidth().MinWidth(0).
					Padding(theme.Space10, theme.Space12).Gap(theme.Space8).
					Radius(theme.RadiusMD).Background(pal.DangerSurface).Border(1, pal.Danger).Children(func() {
					ui.Text(c, errMsg).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
						TextColor(pal.Danger).MinWidth(0)
					ui.Row(c).FillWidth().MinWidth(0).Gap(theme.Space8).AlignItems(ui.Center).Wrap().Children(func() {
						fmtLbl := theme.Tr("复制格式提示给 AI", "Copy Format Hint for AI")
						fmtIc := icons.Copy
						if fmtCopied {
							fmtLbl = theme.Tr("已复制格式提示", "Format Hint Copied")
							fmtIc = icons.Check
						}
						fmtBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
							ID:          "app-store-paste-copy-format",
							Label:       fmtLbl,
							Leading:     &fmtIc,
							Style:       bui.ButtonSecondary,
							CompactText: true,
							Height:      theme.HeightCompact,
							PaddingX:    theme.Space10,
						})
						if fmtBtn.Clicked() {
							hint := plugins.BuildAIFormatFixPrompt(ctrl.localeString())
							if ctrl.writeClipboardWithRetry(c, theme.Tr("复制格式提示", "Copy format hint"), hint) {
								ctrl.storePasteFmtCopiedAt = c.Now()
								c.After(storeErrCopiedHold)
							}
						}

						errLbl := theme.Tr("复制报错给 AI", "Copy Error for AI")
						errIc := icons.Sparkles
						if errCopied {
							errLbl = theme.Tr("已复制报错", "Error Copied")
							errIc = icons.Check
						}
						errBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
							ID:          "app-store-paste-copy-error",
							Label:       errLbl,
							Leading:     &errIc,
							Style:       bui.ButtonSecondary,
							CompactText: true,
							Height:      theme.HeightCompact,
							PaddingX:    theme.Space10,
						})
						if errBtn.Clicked() {
							if ctrl.copyErrorReportForAI(c, "", "", title, errMsg, "") {
								ctrl.storePasteErrCopiedAt = c.Now()
								c.After(storeErrCopiedHold)
							}
						}
					})
				})
			}

			busy := installingID == "__dev__" || installingID == "__manual__"
			disabled := (installingID != "" && !busy) || strings.TrimSpace(ctrl.storePasteText) == ""

			bui.ModalFooter(c, func() {
				cancelBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:    "app-store-paste-cancel",
					Label: theme.Tr("取消", "Cancel"),
					Style: bui.ButtonModalCancel,
				})
				if cancelBtn.Clicked() {
					ctrl.storePasteDialogOpen = false
					ctrl.storePasteError = ""
				}

				installIc := icons.Download
				installBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:       "app-store-paste-submit",
					Label:    theme.Tr("安装", "Install"),
					Leading:  &installIc,
					Style:    bui.ButtonPrimary,
					Disabled: disabled,
					Loading:  busy,
				})
				if installBtn.Clicked() && !disabled && !busy {
					raw := ctrl.storePasteText
					if ctrl.RequestPasteInstall(raw, func(pluginID string) {
						ctrl.clearPluginState(pluginID)
						if ctrl.sup != nil {
							ctrl.sup.OpenPluginSettings(pluginID)
						}
					}, func(errMsg string) {
						ctrl.storePasteError = errMsg
						c.Invalidate()
					}) {
						ctrl.storePasteDialogOpen = false
						ctrl.storePasteText = ""
						ctrl.storePasteError = ""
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
