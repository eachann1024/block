package pluginui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"block/internal/icons"
	"block/internal/modals"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/mod/semver"
)

const storeDetailMenuTargetPrefix = "store:"

// CloseTitlebarOverlays dismisses any open plugin titlebar menu or error detail popover.
func (c *Controller) CloseTitlebarOverlays() bool {
	had := c.titlebarMenuOpen || c.titlebarErrOpen
	c.titlebarMenuOpen = false
	c.titlebarMenuTarget = ""
	c.titlebarMenuCursor = -1
	c.titlebarErrOpen = false
	c.titlebarErrPluginID = ""
	c.titlebarErrNotebook = ""
	return had
}

// RenderTitlebarLeading renders the unified Settings titlebar breadcrumb for
// plugin pages ("设置 / <Plugin> [Beta]") and App Store detail pages
// ("← 应用商店 / <Plugin> [Beta]"). Returns true when handled.
func (c *Controller) RenderTitlebarLeading(tab string, _ func(nextTab string)) bool {
	if c.sup == nil {
		return false
	}
	pal := theme.Ocean()
	if modals.IsStoreTab(tab) {
		entry, installedApp, isInstalled, _, ok := c.resolveStoreDetailState()
		if !ok {
			return false
		}
		locale := c.sup.Locale()
		isBeta := storeAppIsBeta(entry, installedApp, isInstalled)
		row := ui.Row().Key("store-tb-crumb").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space6), style.Padding(0, theme.Space16, 0, theme.Space10)).DragWindow()
		row.Children(func() {
			backBtn := ui.ButtonBase().Key("store-tb-back").Style(style.Height(theme.HeightChrome), style.Padding(0, theme.Space6, 0, theme.Space4), style.Gap(theme.Space2), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.NoShrink(true), style.Hover(style.Background(pal.ShellChrome().Hover)), style.Pressed(style.Background(pal.ShellChrome().Hover))).
				Label(theme.Tr("返回应用商店", "Back to App Store"))
			bui.AnimateSurfaceColors(backBtn, style.Transparent, style.Transparent, false)
			backBtn.Children(func() {
				icons.DrawAnimated(icons.ChevronLeft, theme.IconInline, pal.HoverIconColors(false), false)
				ui.Text(theme.Tr("应用商店", "App Store")).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			})
			bui.Probe(backBtn, "store-tb-back")
			backBtn.OnClick(func() {
				c.CloseTitlebarOverlays()
				c.closeStoreReadme()
				bui.Invalidate()
			})

			// TODO(mygo 1.0): .TextColor(pal.Placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("/").Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Placeholder), style.SingleLine(true), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(entry.Name.Resolve(locale)).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if isBeta {
				bui.BetaBadge(true)
			}
		})
		return true
	}

	pluginID, ok := strings.CutPrefix(tab, modals.TabPluginPrefix)
	if !ok || pluginID == "" {
		return false
	}
	inst, found := c.sup.GetInstalled(pluginID)
	title := pluginID
	isBeta := false
	if found {
		title = inst.Manifest.Name.Resolve(c.sup.Locale())
		isBeta = inst.Manifest.Beta
	}
	row := ui.Row().Key("plugin-tb-crumb-"+pluginID).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space6), style.Padding(0, theme.Space16, 0, theme.Space16)).DragWindow()
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(theme.Tr("设置", "Settings")).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(pal.Placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("/").Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Placeholder), style.SingleLine(true), style.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		if isBeta {
			bui.BetaBadge(true)
		}
	})
	return true
}

// RenderTitlebarTrailing renders the unified right-hand titlebar controls for
// plugin pages and App Store detail pages.
func (c *Controller) RenderTitlebarTrailing(tab string, onSelectTab func(nextTab string)) {
	if c.sup == nil {
		return
	}
	if modals.IsStoreTab(tab) {
		c.renderStoreDetailTitlebarTrailing(onSelectTab)
		return
	}
	pluginID, ok := strings.CutPrefix(tab, modals.TabPluginPrefix)
	if !ok || pluginID == "" {
		return
	}
	inst, found := c.sup.GetInstalled(pluginID)
	if !found {
		return
	}
	c.renderPluginTitlebarTrailing(pluginID, inst, onSelectTab)
}

func (c *Controller) renderStoreDetailTitlebarTrailing(onSelectTab func(nextTab string)) {
	entry, installedApp, isInstalled, installingID, ok := c.resolveStoreDetailState()
	if !ok {
		return
	}
	busy := c.sup.IsInstalling(entry.ID)
	ui.Row().Key("store-detail-tb-actions-"+entry.ID).Style(style.Gap(theme.Space8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if !isInstalled {
			lbl := theme.Tr("安装", "Install")
			if busy {
				lbl = theme.Tr("安装中…", "Installing…")
			}
			dlIc := icons.Download
			btn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:       "app-store-detail-install",
				Label:    lbl,
				Leading:  &dlIc,
				Style:    bui.ButtonPrimary,
				Height:   theme.HeightCompact,
				Disabled: installingID != "" && !busy,
				Loading:  busy,
			})
			btn.OnClick(func() {
				if !busy {
					c.RequestInstallEntry(entry, nil)
					bui.Invalidate()
				}
			})
			return
		}

		if entry.ID == plugins.DiagnosticsPluginID {
			txtAttrs := []style.Attr{style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(theme.Ocean().TextSecondary), style.SingleLine(true)}
			if theme.GlassShellEnabled() {
				txtAttrs = append(txtAttrs, style.Padding(0, theme.Space8))
			}
			ui.Text(theme.Tr("已内置于 Block", "Built into Block")).Style(txtAttrs...)
			return
		}

		if installedApp.NeedsUpdate {
			renderPluginUpdateRequired()
		}
		hasUpdate := storeEntryHasUpdate(entry, installedApp)
		updating, done, prog, startedAt := c.storeUpdateState(entry, installedApp, true)
		pluginBusy := c.sup.IsPluginBusyAnyNotebook(entry.ID)
		if hasUpdate || updating || done {
			disabled := (installingID != "" && !updating) || (pluginBusy && !updating)
			upBtn := bui.UpdateActionButton(bui.UpdateActionOptions{
				ID:          "app-store-detail-update",
				Label:       theme.Tr("更新", "Update"),
				BusyLabel:   theme.Tr("更新中", "Updating"),
				DoneLabel:   theme.Tr("已更新", "Updated"),
				CompactText: true,
				Disabled:    disabled,
				Updating:    updating,
				Done:        done,
				Progress:    prog,
				StartedAt:   startedAt,
				Height:      theme.HeightCompact,
				MinWidth:    theme.StoreCardActionWidth,
				PaddingX:    theme.Space8,
			})
			upBtn.OnClick(func() {
				if !updating && !done && !disabled {
					c.RequestInstallEntry(entry, c.clearPluginState)
					bui.Invalidate()
				}
			})
		}

		if installedApp.Manifest.HasSettingsPage() {
			slidersIc := icons.Sliders
			openBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:      "app-store-detail-open",
				Label:   theme.Tr("打开设置", "Open Settings"),
				Leading: &slidersIc,
				Style:   bui.ButtonPrimary,
				Height:  theme.HeightCompact,
			})
			openBtn.OnClick(func() {
				if onSelectTab != nil {
					c.CloseTitlebarOverlays()
					c.closeStoreReadme()
					onSelectTab(modals.TabPluginPrefix + entry.ID)
				}
			})

			target := storeDetailMenuTargetPrefix + entry.ID
			c.renderMoreMenuTrigger("store-detail-more-"+entry.ID, target, c.sup.StoreBusy(), false)
			return
		}

		uninstBusy := c.sup.IsPluginUninstalling(entry.ID)
		uninstLbl := theme.Tr("卸载", "Uninstall")
		if uninstBusy {
			uninstLbl = theme.Tr("卸载中…", "Uninstalling…")
		}
		trashIc := icons.Trash
		uninstDisabled := c.sup.StoreBusy() || uninstBusy || pluginBusy
		uninstBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
			ID:       "app-store-detail-uninstall",
			Label:    uninstLbl,
			Leading:  &trashIc,
			Style:    bui.ButtonDanger,
			Height:   theme.HeightCompact,
			Disabled: uninstDisabled,
			Loading:  uninstBusy,
		})
		uninstBtn.OnClick(func() {
			if !uninstDisabled {
				c.CloseTitlebarOverlays()
				c.uninstallPlugin(entry.ID, nil)
				bui.Invalidate()
			}
		})
	})
}

// storeEntryHasUpdate reports whether the store offers a newer version than the installed one.
func storeEntryHasUpdate(entry plugins.StoreAppEntry, inst plugins.InstalledApp) bool {
	if inst.Dev {
		return false
	}
	return entry.DownloadURL != "" && strings.TrimSpace(entry.Version) != "" &&
		semver.Compare("v"+strings.TrimPrefix(entry.Version, "v"), "v"+strings.TrimPrefix(inst.Manifest.Version, "v")) > 0
}

func (c *Controller) renderPluginTitlebarTrailing(

	pluginID string,
	inst plugins.InstalledApp,
	onSelectTab func(nextTab string),
) {
	ctx := ui.Current()
	c.activeSettingsTab = modals.TabPluginPrefix + pluginID
	vs, starting, failed, live := c.pluginVisualState(pluginID, inst)
	declarative := inst.Manifest.IsDeclarativeOnly()
	uninstBusy := c.sup.IsPluginUninstalling(pluginID) || vs.BusyAction == "__uninstall__"
	pluginBusyAny := c.sup.IsPluginBusyAnyNotebook(pluginID)
	actionRunning := !uninstBusy && vs.BusyAction != "" && (live || (inst.Enabled && vs.BusyAction == "__retry_note_saved__"))
	canCancel := actionRunning && c.sup.CanCancelAction(pluginID)
	uninstErr := strings.TrimSpace(c.sup.UninstallError(pluginID))

	errDetail := resolvePluginErrorDetail(vs, uninstErr)
	hasError := !uninstBusy && (uninstErr != "" || failed || (live && !actionRunning && errDetail != ""))
	if !hasError && c.titlebarErrOpen && c.titlebarErrPluginID == pluginID {
		c.titlebarErrOpen = false
		c.titlebarErrPluginID = ""
		c.titlebarErrNotebook = ""
	}

	primaryAct, _ := splitHeaderActions(vs.Page)
	fb := actionFeedbackFromView(vs)
	pal := theme.Ocean()
	vpW, _ := bui.WindowSize(ctx)
	narrowTitlebar := vpW > 0 && vpW < 860

	ctrlAttrs := []style.Attr{style.Gap(theme.Space6), style.Align(style.Center), style.NoShrink(true)}
	glassShell := theme.GlassShellEnabled()
	if glassShell && vpW > 0 {
		ctrlAttrs = append(ctrlAttrs, style.MaxWidth(vpW*0.52), style.MinWidth(0))
	}
	controls := ui.Row().Key("plugin-tb-controls-" + pluginID).Style(ctrlAttrs...)
	controls.Children(func() {
		hasLeadingContent := false

		// ② Status slot: strictly 1 item following priority:
		// Error > Starting > Running(empty) > Pending > Language extensions > Compact status > None.
		switch {
		case hasError:
			hasLeadingContent = true
			isWarning := !failed && uninstErr == "" && vs.BackgroundError != nil && vs.BackgroundError.Severity == "warning"
			c.renderTitlebarErrorPill(pluginID, shortPluginErrorLabel(failed, uninstErr != "", vs), errDetail, isWarning)
		case actionRunning:
			// Progress is integrated directly into the running primary action control.
		case starting:
			hasLeadingContent = true
			startAttrs := []style.Attr{style.Gap(theme.Space6), style.Align(style.Center), style.NoShrink(true)}
			if glassShell {
				startAttrs = append(startAttrs, style.Padding(0, 0, 0, theme.Space6))
			}
			startRow := ui.Row().Key("plugin-tb-starting-" + pluginID).Style(startAttrs...)
			startRow.Children(func() {
				ui.Spinner().Style(style.FontSize(theme.IconInline), style.TextColor(pal.Accent)).Label(theme.Tr("启动中", "Starting"))
				ui.Text(theme.Tr("启动中…", "Starting…")).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			})
		case narrowTitlebar:
			// Keep breadcrumb, primary action, switch and overflow menu legible on narrow windows.
		case live && vs.PendingSaves > 0:
			hasLeadingContent = true
			c.renderTitlebarPendingStatus(pluginID, vs.PendingSaves)
		case declarative && inst.Enabled:
			if exts := formatLanguageExtensions(inst); exts != "" {
				hasLeadingContent = true
				extAttrs := []style.Attr{style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(theme.WeightMono)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true)}
				if glassShell {
					extAttrs = append(extAttrs, style.Padding(0, 0, 0, theme.Space6))
				}
				ui.Text(exts).Style(extAttrs...)
			}
		case live:
			statusText, statusTone := resolvePluginTitlebarStatus(vs)
			if display, tip, ok := compactTitlebarStatus(statusText, statusTone); ok {
				hasLeadingContent = true
				renderTitlebarQuietStatus(display, tip, statusTone)
			}
		}

		// ③ Primary action slot: at most 1 button, locked to the lightweight ghost style
		// for all built-in and third-party plugins.
		showRetryPrimary := hasError && !(vs.RetryKind == plugins.RetryKindNoteSaved && vs.SavePausedConfirm && live && primaryAct != nil)
		switch {
		case uninstBusy:
			hasLeadingContent = true
			stAttrs := []style.Attr{style.Height(theme.HeightChrome), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space6), style.Radius(theme.RadiusSM), style.Align(style.Center), style.NoShrink(true)}
			if !glassShell {
				stAttrs = append(stAttrs, style.Background(pal.DangerSurface))
			}
			status := ui.Row().Key("plugin-tb-uninstalling-" + pluginID).Style(stAttrs...)
			if glassShell {
				bui.GlassControlSurface(status, false, false, false).Style(style.Height(theme.GlassCapsuleBtnSize))
			}
			status.Children(func() {
				ui.Spinner().Style(style.FontSize(theme.IconInline), style.TextColor(pal.Danger)).Label(theme.Tr("卸载中", "Uninstalling"))
				ui.Text(theme.Tr("卸载中…", "Uninstalling…")).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
					theme.WeightControl)), style.TextColor(pal.Danger), style.SingleLine(true))
			})
		case actionRunning:
			hasLeadingContent = true
			c.renderRunningActionPill(pluginID, vs, primaryAct, canCancel)
		case showRetryPrimary:
			hasLeadingContent = true
			retryLabel := resolvePluginRetryLabel(failed, uninstErr != "", vs)
			refIc := icons.Refresh
			retryDisabled := vs.Loading || (uninstErr != "" && pluginBusyAny)
			retryBtn := renderTitlebarGhostAction(titlebarGhostActionOpts{
				ID:       "plugin-tb-retry-" + pluginID,
				Label:    retryLabel,
				Leading:  &refIc,
				Disabled: retryDisabled,
			})
			retryBtn.OnClick(func() {
				if retryDisabled {
					return
				}
				c.CloseTitlebarOverlays()
				switch {
				case uninstErr != "" || vs.RetryKind == plugins.RetryKindUninstall:
					c.uninstallPlugin(pluginID, func() {
						if onSelectTab != nil && c.activeSettingsTab == modals.TabPluginPrefix+pluginID {
							onSelectTab(modals.TabAppStore)
						}
					})
				case vs.RetryKind != plugins.RetryKindNone || failed:
					c.sup.RetryPluginAsync(pluginID)
				case vs.LastActionID != "" && (vs.LastActionWasHeader || isHeaderActionID(vs.Page, vs.LastActionID)):
					c.sup.TriggerActionAsync(pluginID, vs.LastActionID)
				case primaryAct != nil:
					c.sup.TriggerActionAsync(pluginID, primaryAct.ID)
				default:
					c.sup.ReloadPluginViewAsync(pluginID)
				}
			})
		case live && primaryAct != nil:
			hasLeadingContent = true
			b := *primaryAct
			isSuccess := fb.BusyAction == "" && fb.LastActionButtonActive && fb.LastActionID == b.ID && fb.LastActionTone == "success"
			tone := ""
			var leading *icons.Icon
			var leadingCustom func(size float32, colors theme.IconColors, active bool)
			if isSuccess {
				tone = "success"
				if fb.LastActionIcon != nil {
					leading, leadingCustom = resolveButtonIcon(fb.LastActionIcon)
				} else {
					chk := icons.Check
					leading = &chk
				}
			} else {
				if b.Variant == plugins.VariantDanger {
					tone = "danger"
				}
				leading, leadingCustom = resolveButtonIcon(b.Icon)
			}
			label := resolveActionButtonLabel(b, fb, false, isSuccess)
			btn := renderTitlebarGhostAction(titlebarGhostActionOpts{
				ID:            "plugin-hdr-act-" + pluginID + "-" + b.ID,
				Label:         label,
				Leading:       leading,
				LeadingCustom: leadingCustom,
				Tone:          tone,
				Disabled:      vs.Loading,
			})
			btn.OnClick(func() {
				if !vs.Loading {
					c.CloseTitlebarOverlays()
					c.sup.TriggerActionAsync(pluginID, b.ID)
				}
			})
		}

		if hasLeadingContent {
			ui.Box().Style(style.Width(1), style.Height(14), style.Background(pal.BtnBorder), style.Margin(0, theme.Space2, 0, theme.Space2), style.NoShrink(true))
		}

		if !inst.NeedsUpdate {
			renderSwitch := func() {
				switchVal := inst.Enabled
				phase := bui.SwitchIdle
				if starting {
					phase = bui.SwitchBusy
				} else if failed {
					phase = bui.SwitchError
				}
				bui.SwitchWithOptions(bui.SwitchOptions{
					ID:          "plugin-hdr-enable-" + pluginID,
					Label:       theme.Tr("启用插件", "Enable Plugin"),
					Value:       &switchVal,
					Size:        bui.SwitchHero,
					Phase:       phase,
					ErrorKey:    vs.Error,
					AsyncEnable: !declarative,
					Disabled:    pluginBusyAny,
					Tooltip:     theme.Tr("启用或停用插件", "Enable or disable plugin"),
					OnChange: func(on bool) {
						c.CloseTitlebarOverlays()
						c.sup.SetPluginEnabled(pluginID, on)
					},
				})
			}
			if glassShell && !hasLeadingContent {
				ui.Row().Key("plugin-hdr-enable-pad-"+pluginID).Style(style.Padding(0, 0, 0, theme.Space6), style.Align(style.Center), style.NoShrink(true)).Children(renderSwitch)
			} else {
				renderSwitch()
			}
		}

		// ⑤ Unified "⋯" More menu trigger (lightweight chrome icon button).
		c.renderMoreMenuTrigger("plugin-tb-more-"+pluginID, pluginID, uninstBusy, true)
	})
}

func (c *Controller) renderTitlebarErrorPill(pluginID, label, detail string, isWarning bool) {
	pal := theme.Ocean()
	open := c.titlebarErrOpen && c.titlebarErrPluginID == pluginID
	btn := ui.ButtonBase().Key("plugin-tb-error-"+pluginID).Style(style.Height(theme.HeightChrome), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.NoShrink(true)).Label(label)
	fg := pal.Danger
	bg := pal.DangerSurface
	if isWarning {
		fg = pal.Warning
		bg = pal.WarningSurface
	}
	bd := style.Transparent
	hasBD := false
	if open {
		bg = fg.Alpha(0.16)
		bd = fg.Alpha(0.45)
		hasBD = true
	}
	if theme.GlassShellEnabled() {
		bui.GlassControlSurface(btn, false, false, open).Style(style.Height(theme.GlassCapsuleBtnSize))
		fg = pal.GlassTextColor(fg, pal.Glass(false).ControlBG)
	} else {
		bui.AnimateSurfaceColors(btn, bg, bd, hasBD)
		if !open {
			btn.Style(style.Hover(style.Background(fg.Alpha(0.14))), style.Pressed(style.Background(fg.Alpha(0.20))))
		}
	}
	bui.TactileButton(btn, false, false, false)
	if !open && detail != "" {
		bui.Tooltip(btn, theme.Tr("点击查看失败原因", "Click to view error details"))
	}
	btn.Children(func() {
		drawDangerAlertIcon(theme.IconInline, fg)
		ui.Text(label).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
			theme.WeightControl)), style.TextColor(fg), style.SingleLine(true))
	})
	bui.Probe(btn, "plugin-tb-error-"+pluginID)
	if open {
		if b := btn.Bounds(); b.W > 0 {
			c.titlebarErrAnchor = b
		}
	}
	btn.OnClick(func() {
		if open {
			c.titlebarErrOpen = false
			c.titlebarErrPluginID = ""
			c.titlebarErrNotebook = ""
		} else {
			c.titlebarMenuOpen = false
			c.titlebarMenuTarget = ""
			c.titlebarErrOpen = true
			c.titlebarErrPluginID = pluginID
			c.titlebarErrNotebook = c.sup.NotebookRoot()
			c.titlebarErrAnchor = btn.Bounds()
			if c.titlebarErrScroll != nil {
				c.titlebarErrScroll.ScrollTo(0, 0)
			}
			c.titlebarErrCopiedAt = time.Time{}
			c.titlebarErrAICopiedAt = time.Time{}
		}
		bui.Invalidate()
	})
}

func drawDangerAlertIcon(size float32, col style.Color) {
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W*0.5
		cy := r.Y + r.H*0.5
		rad := min(r.W, r.H)*0.5 - 1
		if rad <= 0 {
			return
		}
		p.Border(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, col, 1.5, rad)
		stemW := float32(1.5)
		stemH := rad * 0.72
		p.Fill(ui.Rect{X: cx - stemW*0.5, Y: cy - stemH*0.68, W: stemW, H: stemH}, col, stemW*0.5)
		dot := float32(1.8)
		p.Fill(ui.Rect{X: cx - dot*0.5, Y: cy + rad*0.36, W: dot, H: dot}, col, dot*0.5)
	})
}

func (c *Controller) renderTitlebarPendingStatus(pluginID string, count int) {
	pal := theme.Ocean()
	suffix := theme.Tr(" 项待处理", " pending")
	rowAttrs := []style.Attr{style.Gap(theme.Space6), style.Align(style.Center), style.NoShrink(true)}
	if theme.GlassShellEnabled() {
		rowAttrs = append(rowAttrs, style.Padding(0, 0, 0, theme.Space6))
	}
	row := ui.Row().Key("plugin-tb-pending-" + pluginID).Style(rowAttrs...)
	row.Children(func() {
		ui.Box().Style(style.Width(theme.StoreStatusDotSize), style.Height(theme.StoreStatusDotSize), style.Radius(theme.RadiusPill), style.Background(pal.Accent), style.NoShrink(true))
		ui.Row().Style(style.Gap(0), style.Align(style.Center)).Children(func() {
			ui.Text(strconv.Itoa(count)).Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
				theme.WeightMono)), style.TextColor(pal.Accent), style.SingleLine(true))
			ui.Text(suffix).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Accent), style.SingleLine(true))
		})
	})
}

type titlebarGhostActionOpts struct {
	ID            string
	Label         string
	Leading       *icons.Icon
	LeadingCustom func(size float32, colors theme.IconColors, active bool)
	Tone          string // "", "success", "danger"
	Disabled      bool
}

// renderTitlebarGhostAction renders the unified lightweight ghost text button
// for all plugin titlebar primary/retry actions so every plugin shares one calm
// chrome style instead of heavy filled pills.
func renderTitlebarGhostAction(opts titlebarGhostActionOpts) ui.Element {
	pal := theme.Ocean()
	cursor := style.CursorPointer
	if opts.Disabled {
		cursor = style.CursorDefault
	}
	glassShell := theme.GlassShellEnabled()
	btnAttrs := []style.Attr{style.Height(theme.HeightChrome), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(cursor), style.NoShrink(true)}
	if glassShell {
		btnAttrs = append(btnAttrs, style.Height(theme.GlassCapsuleBtnSize), style.Radius(theme.RadiusPill), style.Shrink(1), style.MinWidth(0))
	}
	if opts.Disabled {
		btnAttrs = append(btnAttrs, style.Opacity(theme.DisabledOpacity))
	}
	btn := ui.ButtonBase().Key(opts.ID).Style(btnAttrs...).Disabled(opts.Disabled).Label(opts.Label)
	fg := pal.TextSecondary
	hoverBG := pal.ShellChrome().Hover
	pressBG := pal.Selected
	switch opts.Tone {
	case "success":
		fg = pal.Success
	case "danger":
		fg = pal.Danger
		hoverBG = pal.DangerSurface
		pressBG = pal.Danger.Alpha(0.20)
	}
	if glassShell {
		fg = pal.GlassTextColor(fg, pal.Glass(false).ControlBG)
		if !opts.Disabled {
			btn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pressBG)))
		}
		bui.Tooltip(btn, opts.Label)
	} else {
		bui.AnimateSurfaceColors(btn, style.Transparent, style.Transparent, false)
		if !opts.Disabled {
			btn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pressBG)))
		}
	}
	bui.TactileButton(btn, false, false, opts.Disabled)
	btn.Children(func() {
		if opts.Leading != nil {
			icons.DrawAnimated(*opts.Leading, theme.IconInline, pal.DuoIconColors(fg), false)
		} else if opts.LeadingCustom != nil {
			opts.LeadingCustom(theme.IconInline, pal.DuoIconColors(fg), false)
		}
		lblAttrs := []style.Attr{style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…")}
		if glassShell {
			lblAttrs = append(lblAttrs, style.Shrink(1), style.MinWidth(0))
		} else {
			lblAttrs = append(lblAttrs, style.MaxWidth(150))
		}
		ui.Text(opts.Label).Style(lblAttrs...)
	})
	if opts.ID != "" {
		bui.Probe(btn, opts.ID)
	}
	return btn
}

// compactTitlebarStatus keeps warning/danger notices visible while collapsing
// normal idle status to a compact HH:MM timestamp (with full text on hover).
// Verbose normal status strings stay hidden so the titlebar remains quiet.
func compactTitlebarStatus(text, tone string) (display, tooltip string, ok bool) {
	s := strings.TrimSpace(text)
	if s == "" {
		return "", "", false
	}
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "danger", "error", "warning", "warn":
		return s, s, true
	}
	if hm := extractShortTime(s); hm != "" {
		return hm, s, true
	}
	return "", "", false
}

func extractShortTime(s string) string {
	isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
	for i := 0; i+4 < len(s); i++ {
		if !isDigit(s[i]) || !isDigit(s[i+1]) || s[i+2] != ':' || !isDigit(s[i+3]) || !isDigit(s[i+4]) {
			continue
		}
		if i > 0 && isDigit(s[i-1]) {
			continue
		}
		if i+5 < len(s) && isDigit(s[i+5]) {
			continue
		}
		hh := (s[i]-'0')*10 + (s[i+1] - '0')
		mm := (s[i+3]-'0')*10 + (s[i+4] - '0')
		if hh <= 23 && mm <= 59 {
			return s[i : i+5]
		}
	}
	return ""
}

func renderTitlebarQuietStatus(display, tooltip, tone string) {
	pal := theme.Ocean()
	textCol := pal.TextSecondary
	dotCol, showDot := logToneDotColor(pal, tone)
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "danger", "error":
		textCol = pal.Danger
	case "warning", "warn":
		textCol = pal.Warning
	default:
		showDot = false
	}
	wrap := ui.Row().Style(style.Height(theme.HeightChrome), style.Padding(0, theme.Space6, 0, theme.Space6), style.Gap(theme.Space6), style.Align(style.Center), style.MaxWidth(theme.PluginTitlebarStatusMaxW), style.MinWidth(0), style.Shrink(1))
	if strings.TrimSpace(tooltip) != "" {
		bui.WrappedTooltip(wrap, tooltip)
	}
	wrap.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if showDot {
			// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(theme.StoreStatusDotSize), style.Height(theme.StoreStatusDotSize), style.Radius(theme.RadiusPill), style.Background(dotCol), style.NoShrink(true))
		}
		// TODO(mygo 1.0): .TextColor(textCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(display).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(textCol), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…"))
	})
}

func (c *Controller) renderRunningActionPill(

	pluginID string,
	vs plugins.PluginViewState,
	primaryAct *plugins.UIButton,
	canCancel bool,
) {
	pal := theme.Ocean()
	actionID := vs.BusyAction
	var activeBtn *plugins.UIButton
	if actionID == "" && primaryAct != nil {
		actionID = primaryAct.ID
		activeBtn = primaryAct
	} else if primaryAct != nil && primaryAct.ID == actionID {
		activeBtn = primaryAct
	} else if vs.Page != nil {
		for i := range vs.Page.HeaderActions {
			if vs.Page.HeaderActions[i].ID == actionID {
				cp := vs.Page.HeaderActions[i]
				activeBtn = &cp
				break
			}
		}
	}
	verb, progressText := formatRunningActionLabel(actionID, activeBtn, vs)

	cursor := style.CursorDefault
	if canCancel {
		cursor = style.CursorPointer
	}
	padR := theme.Space8
	if canCancel {
		padR = theme.Space4
	}
	a11y := verb
	if progressText != "" {
		a11y += " " + progressText
	}
	if canCancel {
		a11y += theme.Tr("，点击取消", ", click to cancel")
	}

	pill := ui.ButtonBase().Key("plugin-tb-running-"+pluginID).Style(style.Height(theme.HeightChrome), style.Padding(0, padR, 0, theme.Space8), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(cursor), style.NoShrink(true)).Disabled(!canCancel).DimDisabled(false).Label(a11y)
	glassShell := theme.GlassShellEnabled()
	if glassShell {
		bui.GlassControlSurface(pill, false, false, true).Style(style.Height(theme.GlassCapsuleBtnSize), style.Shrink(1), style.MinWidth(0))
	} else {
		bui.AnimateSurfaceColors(pill, style.Transparent, style.Transparent, false)
		if canCancel {
			pill.Style(style.Hover(style.Background(pal.ShellChrome().Hover)), style.Pressed(style.Background(pal.Selected)))
		}
	}
	if canCancel {
		bui.TactileButton(pill, false, false, false)
		bui.Tooltip(pill, theme.Tr("点击取消当前任务", "Click to cancel task"))
	}
	pill.Children(func() {
		ui.Spinner().Style(style.FontSize(theme.IconInline), style.TextColor(pal.Accent)).Label(verb)
		lblAttrs := []style.Attr{style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true), style.Ellipsis("…")}
		if glassShell {
			lblAttrs = append(lblAttrs, style.Shrink(1), style.MinWidth(0))
		} else {
			lblAttrs = append(lblAttrs, style.MaxWidth(150))
		}
		ui.Text(verb).Style(lblAttrs...)
		if progressText != "" {
			ui.Text(progressText).Style(style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
				theme.WeightMono)), style.TextColor(pal.Accent), style.SingleLine(true), style.NoShrink(true))
		}
		if canCancel {
			chipRad := theme.RadiusSM
			if glassShell {
				chipRad = theme.RadiusPill
			}
			chip := ui.Box().Style(style.Width(theme.PluginCancelChipSize), style.Height(theme.PluginCancelChipSize), style.Radius(chipRad), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Hover(style.Background(pal.Accent)), style.Pressed(style.Background(pal.AccentPressed)))
			bui.AnimateSurfaceColors(chip, style.Transparent, style.Transparent, false)
			chip.Children(func() {
				ui.Box().Style(style.Width(theme.PluginCancelStopSize), style.Height(theme.PluginCancelStopSize), style.Radius(theme.RadiusXS), style.Background(pal.Accent))
			})
		}
	})
	bui.Probe(pill, "plugin-tb-running-"+pluginID)
	pill.OnClick(func() {
		if canCancel {
			c.sup.CancelAction(pluginID)
		}
	})
}

func (c *Controller) renderMoreMenuTrigger(id, target string, disabled, ghost bool) {
	open := c.titlebarMenuOpen && c.titlebarMenuTarget == target
	opts := bui.IconButtonOptions{
		ID:          id,
		Label:       theme.Tr("更多", "More"),
		Tooltip:     theme.Tr("更多操作", "More actions"),
		Variant:     bui.IconBordered,
		CardBorder:  true,
		Size:        theme.HeightCompact,
		IconSize:    theme.IconAction,
		Radius:      theme.RadiusMD,
		Active:      open,
		ActiveStyle: bui.ActiveAccent,
		Disabled:    disabled,
	}
	if ghost {
		opts.Variant = bui.IconChrome
		opts.CardBorder = false
		opts.ChromeHover = true
		opts.Size = theme.HeightChrome
		opts.Radius = theme.RadiusSM
		if theme.GlassShellEnabled() {
			opts.Size = theme.GlassCapsuleBtnSize
			opts.Radius = theme.RadiusPill
		}
	}
	btn := bui.IconButton(icons.More, opts)
	if open {
		if b := btn.Bounds(); b.W > 0 {
			c.titlebarMenuAnchor = b
		}
	}
	btn.OnClick(func() {
		if disabled {
			return
		}
		if open {
			c.titlebarMenuOpen = false
			c.titlebarMenuTarget = ""
			c.titlebarMenuCursor = -1
		} else {
			c.titlebarErrOpen = false
			c.titlebarErrPluginID = ""
			c.titlebarMenuOpen = true
			c.titlebarMenuTarget = target
			c.titlebarMenuAnchor = btn.Bounds()
			c.titlebarMenuCursor = -1
		}
		bui.Invalidate()
	})
}

// RenderTitlebarOverlays draws the floating "⋯" More menu and Error detail
// popover inside the window's top Overlay layer.
func (c *Controller) RenderTitlebarOverlays(tab string, onSelectTab func(nextTab string)) {
	if c.sup == nil {
		return
	}
	if !c.titlebarMenuOpen && !c.titlebarErrOpen {
		return
	}

	scrim := ui.Box().Key("plugin-tb-overlay-scrim").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
	scrim.OverlayShortcut(0, ui.KeyEscape, func() {
		c.CloseTitlebarOverlays()
		bui.Invalidate()
	})
	var surface ui.Element
	var hasSurface bool
	if c.titlebarErrOpen {
		surface, hasSurface = c.renderTitlebarErrorPopover(tab, onSelectTab)
	} else if c.titlebarMenuOpen {
		surface, hasSurface = c.renderTitlebarMoreMenu(tab, onSelectTab)
	}
	if hasSurface {
		surface.OnPressOutside(func() {
			c.CloseTitlebarOverlays()
			bui.Invalidate()
		})
	}
	scrim.OnClick(func() {
		c.CloseTitlebarOverlays()
		bui.Invalidate()
	})
}

func (c *Controller) renderTitlebarErrorPopover(tab string, _ func(nextTab string)) (ui.Element, bool) {
	ctx := ui.Current()
	pluginID, ok := strings.CutPrefix(tab, modals.TabPluginPrefix)
	if !ok || pluginID == "" || pluginID != c.titlebarErrPluginID || c.sup.NotebookRoot() != c.titlebarErrNotebook {
		c.titlebarErrOpen = false
		c.titlebarErrPluginID = ""
		c.titlebarErrNotebook = ""
		return ui.Element{}, false
	}
	inst, found := c.sup.GetInstalled(pluginID)
	if !found {
		c.titlebarErrOpen = false
		c.titlebarErrPluginID = ""
		c.titlebarErrNotebook = ""
		return ui.Element{}, false
	}
	vs, _, failed, _ := c.pluginVisualState(pluginID, inst)
	uninstErr := strings.TrimSpace(c.sup.UninstallError(pluginID))
	detail := resolvePluginErrorDetail(vs, uninstErr)
	if detail == "" && !failed {
		c.titlebarErrOpen = false
		c.titlebarErrPluginID = ""
		c.titlebarErrNotebook = ""
		return ui.Element{}, false
	}
	headline := shortPluginErrorLabel(failed, uninstErr != "", vs)
	if detail == "" {
		detail = theme.Tr("未能启动插件，请查看日志了解详情。", "Failed to start plugin. Open logs for details.")
	}
	headlineCol := theme.Ocean().Danger
	if !failed && uninstErr == "" && vs.BackgroundError != nil && vs.BackgroundError.Severity == "warning" {
		headlineCol = theme.Ocean().Warning
	}

	pal := theme.Ocean()
	vpW, vpH := bui.WindowSize(ctx)
	popW := min(theme.PluginTitlebarPopoverW, max(vpW-theme.Space16, 1))
	anchor := c.titlebarErrAnchor
	if anchor.W <= 0 {
		anchor = ui.Rect{X: max(vpW-theme.PluginTitlebarPopoverW-theme.Space16, theme.Space8), Y: theme.Space8, W: theme.HeightChrome, H: theme.HeightChrome}
	}
	spec := bui.PlaceBelow(anchor).WithAlignX(bui.AlignX{Kind: bui.AlignRight})
	maxH := bui.MaxHeightForSpec(spec, vpW, vpH, 320)
	pl := bui.ResolvePlacement(spec, popW, min(float32(200), maxH), vpW, vpH)

	card := bui.ApplyPlacementMotion(bui.PopoverSurface(ui.Column().Key("plugin-tb-err-popover-"+pluginID).
		Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y), style.Width(popW), style.MaxHeight(maxH), style.Padding(theme.Space16), style.Gap(theme.Space10)).
		Role(ui.RoleDialog)), pl)
	bui.Probe(card, "plugin-tb-err-popover-"+pluginID)
	card.Children(func() {
		ui.Text(headline).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
			theme.WeightTitle)), style.TextColor(headlineCol))

		if c.titlebarErrScroll == nil {
			c.titlebarErrScroll = ui.NewScrollState()
		}
		bui.Scroll(c.titlebarErrScroll).Key("plugin-tb-err-scroll-"+pluginID).
			Style(style.Width(style.Fill), style.MinWidth(0), style.MaxHeight(max(maxH-96, 80))).Children(func() {
			ui.Text(detail).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
		})

		copied := !c.titlebarErrCopiedAt.IsZero() && time.Since(c.titlebarErrCopiedAt) < 1500*time.Millisecond
		copyLabel := theme.Tr("复制详情", "Copy details")
		if copied {
			copyLabel = theme.Tr("已复制", "Copied")
		}
		aiCopied := !c.titlebarErrAICopiedAt.IsZero() && time.Since(c.titlebarErrAICopiedAt) < 1500*time.Millisecond
		aiCopyLabel := theme.Tr("复制报错给 AI", "Copy Error for AI")
		if aiCopied {
			aiCopyLabel = theme.Tr("已复制", "Copied")
		}
		actGap := theme.Space12
		if theme.GlassShellEnabled() {
			actGap = theme.Space6
		}
		actions := ui.Row().Style(style.Width(style.Fill), style.Gap(actGap), style.Align(style.Center), style.Wrap(true))
		actions.Children(func() {
			aiCopyBtn := renderPopoverTextLink("plugin-err-copy-ai-"+pluginID, aiCopyLabel)
			aiCopyBtn.OnClick(func() {
				locale := c.localeString()
				pluginName := inst.Manifest.Name.Resolve(locale)
				if c.copyErrorReportForAI(pluginID, pluginName, headline, detail, c.recentFrontendErrorsForAI(pluginID)) {
					c.titlebarErrAICopiedAt = time.Now()
					bui.Invalidate()
					sup := c.sup
					time.AfterFunc(1550*time.Millisecond, func() {
						if sup != nil {
							sup.NotifyRedraw()
						}
					})
				}
			})
			copyBtn := renderPopoverTextLink("plugin-err-copy-"+pluginID, copyLabel)
			copyBtn.OnClick(func() {
				ctx.WriteClipboard(detail)
				c.titlebarErrCopiedAt = time.Now()
				bui.Invalidate()
				sup := c.sup
				time.AfterFunc(1550*time.Millisecond, func() {
					if sup != nil {
						sup.NotifyRedraw()
					}
				})
			})
			logBtn := renderPopoverTextLink("plugin-err-logs-"+pluginID, theme.Tr("打开日志", "Open logs"))
			logBtn.OnClick(func() {
				c.CloseTitlebarOverlays()
				plugins.OpenLogFile()
				bui.Invalidate()
			})
			if !inst.Manifest.IsDeclarativeOnly() && uninstErr == "" && (vs.Page == nil || vs.RetryKind != plugins.RetryKindNone) {
				reloadBtn := renderPopoverTextLink("plugin-err-reload-"+pluginID, theme.Tr("重新加载", "Reload"))
				reloadBtn.OnClick(func() {
					c.CloseTitlebarOverlays()
					c.sup.RestartPluginAsync(pluginID)
					bui.Invalidate()
				})
			}
		})
	})
	return card, true
}

func renderPopoverTextLink(id, label string) ui.Element {
	if theme.GlassShellEnabled() {
		return bui.SettingsTextAction(id, label, nil).Style(style.Height(theme.HeightMicro))
	}
	pal := theme.Ocean()
	btn := ui.ButtonBase().Key(id).Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space4, 0, theme.Space4), style.Radius(theme.RadiusXS), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected))).Label(label)
	bui.AnimateSurfaceColors(btn, style.Transparent, style.Transparent, false)
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
			theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
	})
	bui.Probe(btn, id)
	return btn
}

func (c *Controller) renderTitlebarMoreMenu(tab string, onSelectTab func(nextTab string)) (ui.Element, bool) {
	ctx := ui.Current()
	var items []bui.MenuItemSpec
	if modals.IsStoreTab(tab) {
		entry, _, isInstalled, installingID, ok := c.resolveStoreDetailState()
		if !ok || !isInstalled || c.titlebarMenuTarget != storeDetailMenuTargetPrefix+entry.ID {
			c.CloseTitlebarOverlays()
			return ui.Element{}, false
		}
		items = c.buildStoreDetailMoreMenuItems(entry, installingID)
	} else {
		pluginID, ok := strings.CutPrefix(tab, modals.TabPluginPrefix)
		if !ok || pluginID == "" || c.titlebarMenuTarget != pluginID {
			c.CloseTitlebarOverlays()
			return ui.Element{}, false
		}
		inst, found := c.sup.GetInstalled(pluginID)
		if !found {
			c.CloseTitlebarOverlays()
			return ui.Element{}, false
		}
		items = c.buildPluginMoreMenuItems(pluginID, inst, onSelectTab)
	}
	if len(items) == 0 {
		c.CloseTitlebarOverlays()
		return ui.Element{}, false
	}

	vpW, vpH := bui.WindowSize(ctx)
	menuW := min(theme.PluginTitlebarMenuW, max(vpW-theme.Space16, 1))
	anchor := c.titlebarMenuAnchor
	if anchor.W <= 0 {
		anchor = ui.Rect{X: max(vpW-theme.HeightCompact-theme.Space12, theme.Space8), Y: theme.Space8, W: theme.HeightCompact, H: theme.HeightCompact}
	}
	spec := bui.PlaceBelow(anchor).WithAlignX(bui.AlignX{Kind: bui.AlignRight})
	maxH := bui.MaxHeightForSpec(spec, vpW, vpH, 360)
	estH := bui.EstimateMenuHeight(items)
	pl := bui.ResolvePlacement(spec, menuW, min(estH, maxH), vpW, vpH)

	panel := bui.ApplyPlacementMotion(bui.MenuSurface(ui.Column().Key("plugin-tb-more-menu").
		Style(style.Position(style.Absolute), style.Left(pl.X), style.Top(pl.Y), style.Width(menuW), style.MaxHeight(maxH)).Role(ui.RoleMenu)), pl)
	bui.NavigateMenu(panel, items, &c.titlebarMenuCursor)
	bui.Probe(panel, "plugin-tb-more-menu")
	panel.Children(func() {
		bui.Scroll(nil).Style(style.Width(style.Fill), style.MaxHeight(bui.MenuInnerMaxHeight(maxH))).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(theme.MenuGap)).Children(func() {
				for i, item := range items {
					bui.MenuRow(item, i == c.titlebarMenuCursor)
				}
			})
		})
	})
	return panel, true
}

func (c *Controller) buildUninstallMenuItem(
	id, pluginID string,
	disabled bool,
	onAfter func(),
) bui.MenuItemSpec {
	uninstBusy := c.sup.IsPluginUninstalling(pluginID)
	uninstLbl := theme.Tr("卸载", "Uninstall")
	if uninstBusy {
		uninstLbl = theme.Tr("卸载中…", "Uninstalling…")
	}
	trashIc := icons.Trash
	return bui.MenuItemSpec{
		ID:       id,
		Label:    uninstLbl,
		Icon:     &trashIc,
		Danger:   true,
		Disabled: disabled || uninstBusy || c.sup.IsPluginBusyAnyNotebook(pluginID),
		OnClick: func() {
			c.CloseTitlebarOverlays()
			c.uninstallPlugin(pluginID, onAfter)
		},
	}
}

// buildMenubarToggleItem is a checked row that shows or hides a plugin's
// menu bar icons; ok is false for plugins without any.
func (c *Controller) buildMenubarToggleItem(id, pluginID string) (bui.MenuItemSpec, bool) {
	if !c.sup.HasMenubarItems(pluginID) {
		return bui.MenuItemSpec{}, false
	}
	shown := !c.sup.MenubarHidden(pluginID)
	return bui.MenuItemSpec{
		ID:      id,
		Label:   theme.Tr("在菜单栏显示图标", "Show in Menu Bar"),
		Checked: shown,
		OnClick: func() {
			c.CloseTitlebarOverlays()
			c.sup.SetMenubarHidden(pluginID, shown)
		},
	}, true
}

func (c *Controller) buildStoreDetailMoreMenuItems(

	entry plugins.StoreAppEntry,
	installingID string,
) []bui.MenuItemSpec {
	ctx := ui.Current()
	items := make([]bui.MenuItemSpec, 0, 3)
	if repo := strings.TrimSpace(entry.Repo); repo != "" && !strings.Contains(repo, "://") {
		linkIc := icons.LinkOpen
		items = append(items, bui.MenuItemSpec{
			ID:    "store-detail-menu-repo",
			Label: theme.Tr("打开项目主页", "Open Repository"),
			Icon:  &linkIc,
			OnClick: func() {
				c.CloseTitlebarOverlays()
				ctx.OpenURL("https://github.com/" + strings.TrimPrefix(repo, "/"))
			},
		})
		items = append(items, bui.MenuItemSpec{Separator: true})
	}
	if mb, ok := c.buildMenubarToggleItem("app-store-detail-menubar", entry.ID); ok {
		items = append(items, mb, bui.MenuItemSpec{Separator: true})
	}
	items = append(items, c.buildUninstallMenuItem("app-store-detail-uninstall", entry.ID, c.sup.StoreBusy(), nil))
	return items
}

func (c *Controller) buildPluginMoreMenuItems(
	pluginID string,
	inst plugins.InstalledApp,
	onSelectTab func(nextTab string),
) []bui.MenuItemSpec {
	vs, _, failed, live := c.pluginVisualState(pluginID, inst)
	declarative := inst.Manifest.IsDeclarativeOnly()
	uninstBusy := c.sup.IsPluginUninstalling(pluginID) || vs.BusyAction == "__uninstall__"
	pluginBusyAny := c.sup.IsPluginBusyAnyNotebook(pluginID)
	actionRunning := !uninstBusy && vs.BusyAction != "" && (live || (inst.Enabled && vs.BusyAction == "__retry_note_saved__"))

	items := make([]bui.MenuItemSpec, 0, 8)

	// 1. Header actions declared by the plugin (secondary actions, plus primary action if displaced by a retry button).
	if live && vs.Page != nil {
		primaryAct, secondaryActs := splitHeaderActions(vs.Page)
		uninstErr := strings.TrimSpace(c.sup.UninstallError(pluginID))
		errDetail := resolvePluginErrorDetail(vs, uninstErr)
		hasError := !uninstBusy && (uninstErr != "" || failed || (live && !actionRunning && errDetail != ""))
		primaryDisplaced := hasError && !(vs.RetryKind == plugins.RetryKindNoteSaved && vs.SavePausedConfirm)
		if primaryDisplaced && primaryAct != nil {
			b := *primaryAct
			ic := resolveBuiltInButtonIcon(b.Icon)
			items = append(items, bui.MenuItemSpec{
				ID:       "plugin-menu-act-" + pluginID + "-" + b.ID,
				Label:    b.Label,
				Icon:     ic,
				Danger:   b.Variant == plugins.VariantDanger,
				Disabled: vs.Loading || actionRunning || uninstBusy,
				OnClick: func() {
					c.CloseTitlebarOverlays()
					c.sup.TriggerActionAsync(pluginID, b.ID)
				},
			})
		}
		for _, act := range secondaryActs {
			b := act
			ic := resolveBuiltInButtonIcon(b.Icon)
			items = append(items, bui.MenuItemSpec{
				ID:       "plugin-menu-act-" + pluginID + "-" + b.ID,
				Label:    b.Label,
				Icon:     ic,
				Danger:   b.Variant == plugins.VariantDanger,
				Disabled: vs.Loading || actionRunning || uninstBusy,
				OnClick: func() {
					c.CloseTitlebarOverlays()
					c.sup.TriggerActionAsync(pluginID, b.ID)
				},
			})
		}
	}

	// 2. Scoped cancel for queued background note.saved tasks (if any).
	if live && vs.PendingSaves > 0 {
		stopIc := icons.Stop
		cancelLabel := theme.Tr("取消待处理任务", "Cancel pending tasks")
		items = append(items, bui.MenuItemSpec{
			ID:    "plugin-menu-cancel-pending-" + pluginID,
			Label: cancelLabel,
			Icon:  &stopIc,
			OnClick: func() {
				c.CloseTitlebarOverlays()
				c.sup.CancelPendingSaves(pluginID)
			},
		})
	}

	// 3. View in App Store detail (with mono version hint).
	verHint := ""
	if v := strings.TrimSpace(inst.Manifest.Version); v != "" {
		verHint = "v" + strings.TrimPrefix(v, "v")
	}
	pkgIc := icons.Package
	items = append(items, bui.MenuItemSpec{
		ID:    "plugin-menu-store-" + pluginID,
		Label: theme.Tr("在应用商店查看", "View in App Store"),
		Hint:  verHint,
		Icon:  &pkgIc,
		OnClick: func() {
			c.CloseTitlebarOverlays()
			c.openInstalledPluginReadme(inst)
			if onSelectTab != nil {
				onSelectTab(modals.TabAppStore)
			}
		},
	})

	// 4. Restart the sandbox of an enabled runtime plugin.
	if inst.Enabled && !declarative {
		refIc := icons.Refresh
		items = append(items, bui.MenuItemSpec{
			ID:       "plugin-menu-reload-" + pluginID,
			Label:    theme.Tr("重新加载", "Reload Plugin"),
			Icon:     &refIc,
			Disabled: vs.Loading || pluginBusyAny,
			OnClick: func() {
				c.CloseTitlebarOverlays()
				c.sup.RestartPluginAsync(pluginID)
			},
		})
	}

	// 5. Show or hide the plugin's menu bar icons.
	if mb, ok := c.buildMenubarToggleItem("plugin-menu-menubar-"+pluginID, pluginID); ok {
		items = append(items, mb)
	}

	// 6. Separator + Uninstall (danger, unified guard with App Store detail).
	if pluginID != plugins.DiagnosticsPluginID {
		items = append(items, bui.MenuItemSpec{Separator: true})
		items = append(items, c.buildUninstallMenuItem("plugin-hdr-uninstall-"+pluginID, pluginID, vs.Loading, func() {
			if onSelectTab != nil && c.activeSettingsTab == modals.TabPluginPrefix+pluginID {
				onSelectTab(modals.TabAppStore)
			}
		}))
	}

	return items
}

func estimatePluginMenuHeight(items []bui.MenuItemSpec) float32 {
	return bui.EstimateMenuHeight(items)
}

func splitHeaderActions(page *plugins.UIPage) (primary *plugins.UIButton, secondary []plugins.UIButton) {
	if page == nil || len(page.HeaderActions) == 0 {
		return nil, nil
	}
	primaryIdx := -1
	for i := range page.HeaderActions {
		if page.HeaderActions[i].Variant == plugins.VariantPrimary {
			primaryIdx = i
			break
		}
	}
	if primaryIdx < 0 {
		for i := range page.HeaderActions {
			if page.HeaderActions[i].Variant == plugins.VariantDanger {
				primaryIdx = i
				break
			}
		}
	}
	for i := range page.HeaderActions {
		b := page.HeaderActions[i]
		if i == primaryIdx {
			cp := b
			primary = &cp
			continue
		}
		secondary = append(secondary, b)
	}
	return primary, secondary
}

func resolvePluginErrorDetail(vs plugins.PluginViewState, uninstErr string) string {
	if uninstErr != "" {
		return uninstErr
	}
	if msg := strings.TrimSpace(vs.Error); msg != "" {
		return msg
	}
	if (vs.LastActionWasHeader || isHeaderActionID(vs.Page, vs.LastActionID)) &&
		strings.EqualFold(strings.TrimSpace(vs.LastActionTone), "danger") {
		if msg := strings.TrimSpace(vs.LastActionMessage); msg != "" {
			return msg
		}
		return theme.Tr("操作执行失败", "Action failed")
	}
	return ""
}

func findPageButton(page *plugins.UIPage, actionID string) *plugins.UIButton {
	if page == nil || actionID == "" {
		return nil
	}
	for i := range page.HeaderActions {
		if page.HeaderActions[i].ID == actionID {
			return &page.HeaderActions[i]
		}
	}
	for ci := range page.Cards {
		for ii := range page.Cards[ci].Items {
			for bi := range page.Cards[ci].Items[ii].Buttons {
				if page.Cards[ci].Items[ii].Buttons[bi].ID == actionID {
					return &page.Cards[ci].Items[ii].Buttons[bi]
				}
			}
		}
	}
	return nil
}

func shortPluginErrorLabel(failed, hasUninstErr bool, vs plugins.PluginViewState) string {
	if hasUninstErr || vs.RetryKind == plugins.RetryKindUninstall {
		return theme.Tr("卸载失败", "Uninstall failed")
	}
	if failed {
		return theme.Tr("启动失败", "Failed to start")
	}
	if vs.BackgroundError != nil && strings.TrimSpace(vs.BackgroundError.Label) != "" {
		return strings.TrimSpace(vs.BackgroundError.Label)
	}
	if lbl := strings.TrimSpace(vs.LastActionErrorLabel); lbl != "" {
		return lbl
	}
	if btn := findPageButton(vs.Page, vs.FailedActionID); btn != nil && strings.TrimSpace(btn.ErrorLabel) != "" {
		return strings.TrimSpace(btn.ErrorLabel)
	}
	if btn := findPageButton(vs.Page, vs.LastActionID); btn != nil && strings.TrimSpace(btn.ErrorLabel) != "" {
		return strings.TrimSpace(btn.ErrorLabel)
	}
	return theme.Tr("操作失败", "Error")
}

func resolvePluginRetryLabel(failed, hasUninstErr bool, vs plugins.PluginViewState) string {
	if hasUninstErr || vs.RetryKind == plugins.RetryKindUninstall {
		return theme.Tr("重试卸载", "Retry Uninstall")
	}
	if failed || vs.RetryKind == plugins.RetryKindReload {
		return theme.Tr("重新加载", "Reload")
	}
	if vs.BackgroundError != nil && strings.TrimSpace(vs.BackgroundError.RetryLabel) != "" {
		return strings.TrimSpace(vs.BackgroundError.RetryLabel)
	}
	if lbl := strings.TrimSpace(vs.LastActionRetryLabel); lbl != "" {
		return lbl
	}
	if btn := findPageButton(vs.Page, vs.FailedActionID); btn != nil && strings.TrimSpace(btn.RetryLabel) != "" {
		return strings.TrimSpace(btn.RetryLabel)
	}
	if btn := findPageButton(vs.Page, vs.LastActionID); btn != nil && strings.TrimSpace(btn.RetryLabel) != "" {
		return strings.TrimSpace(btn.RetryLabel)
	}
	return theme.Tr("重试", "Retry")
}

func hasDangerHeaderAction(page *plugins.UIPage) bool {
	if page == nil {
		return false
	}
	for _, b := range page.HeaderActions {
		if b.Variant == plugins.VariantDanger {
			return true
		}
	}
	return false
}

func resolvePluginTitlebarStatus(vs plugins.PluginViewState) (text, tone string) {
	headerAct := vs.LastActionWasHeader || isHeaderActionID(vs.Page, vs.LastActionID)
	cardAct := vs.LastActionID != "" && !headerAct && isCardActionID(vs.Page, vs.LastActionID)
	if headerAct && strings.TrimSpace(vs.LastActionMessage) != "" {
		text = strings.TrimSpace(vs.LastActionMessage)
		tone = vs.LastActionTone
	} else if !cardAct {
		text = strings.TrimSpace(vs.Notice)
		if text == "" && vs.Page != nil {
			text = strings.TrimSpace(vs.Page.Status)
		}
	} else if vs.Page != nil {
		pageSt := strings.TrimSpace(vs.Page.Status)
		if pageSt != "" && pageSt != strings.TrimSpace(vs.LastActionMessage) {
			text = pageSt
		}
	}
	// The enable switch already communicates enabled/disabled state; never repeat it.
	switch strings.ToLower(text) {
	case "已启用", "enabled", "已停用", "disabled":
		return "", ""
	}
	if tone == "" && text != "" && hasDangerHeaderAction(vs.Page) {
		tone = "warning"
	}
	return text, tone
}

func formatRunningActionLabel(actionID string, btn *plugins.UIButton, vs plugins.PluginViewState) (verb, progress string) {
	ap := vs.ActionProgress
	if ap.Label != "" {
		verb = ap.Label
	} else {
		var b plugins.UIButton
		if btn != nil {
			b = *btn
		} else {
			b = plugins.UIButton{ID: actionID}
		}
		verb = resolveActionButtonLabel(b, actionFeedbackFromView(vs), true, false)
	}
	switch {
	case ap.Total > 0:
		verb = strings.TrimSuffix(strings.TrimSuffix(verb, "…"), "...")
		progress = fmt.Sprintf("%d/%d", ap.Done, ap.Total)
	case ap.HasProgress:
		verb = strings.TrimSuffix(strings.TrimSuffix(verb, "…"), "...")
		pct := int(math.Round(ap.Progress * 100))
		progress = fmt.Sprintf("%d%%", max(min(pct, 100), 0))
	case vs.Page != nil && vs.Page.Progress != nil:
		verb = strings.TrimSuffix(strings.TrimSuffix(verb, "…"), "...")
		pct := int(math.Round(*vs.Page.Progress * 100))
		progress = fmt.Sprintf("%d%%", max(min(pct, 100), 0))
	}
	return verb, progress
}

func formatLanguageExtensions(inst plugins.InstalledApp) string {
	langs := plugins.ActiveLanguagesForPlugin(inst.Manifest.ID)
	if len(langs) == 0 {
		langs = plugins.LoadPluginLanguagesFromDir(inst.InstallDir, &inst.Manifest)
	}
	if len(langs) == 0 {
		return ""
	}
	seen := make(map[string]bool)
	tags := make([]string, 0, 4)
	add := func(s string) {
		t := strings.TrimSpace(s)
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		tags = append(tags, t)
	}
	for _, info := range langs {
		for _, ext := range info.Contrib.Extensions {
			add(ext)
		}
	}
	if len(tags) == 0 {
		for _, info := range langs {
			for _, fn := range info.Contrib.Filenames {
				add(fn)
			}
		}
	}
	if len(tags) == 0 {
		return ""
	}
	if len(tags) > 3 {
		return strings.Join(tags[:3], " ") + " +" + strconv.Itoa(len(tags)-3)
	}
	return strings.Join(tags, " ")
}

func (c *Controller) findCatalogEntry(pluginID string) *plugins.StoreAppEntry {
	if c.sup == nil {
		return nil
	}
	catalog := c.sup.Catalog()
	if catalog == nil {
		return nil
	}
	for i := range catalog.Apps {
		if catalog.Apps[i].ID == pluginID {
			e := catalog.Apps[i]
			return &e
		}
	}
	return nil
}

func (c *Controller) openInstalledPluginReadme(inst plugins.InstalledApp) {
	if entry := c.findCatalogEntry(inst.Manifest.ID); entry != nil {
		c.openStoreReadme(*entry, inst)
		return
	}
	synthetic := plugins.StoreAppEntry{
		ID:                inst.Manifest.ID,
		Category:          inst.Manifest.EffectiveCategory(),
		Name:              inst.Manifest.Name,
		Summary:           inst.Manifest.Summary,
		Version:           inst.Manifest.Version,
		Author:            inst.Manifest.Author,
		Repo:              inst.Manifest.Repo,
		Beta:              inst.Manifest.Beta,
		Permissions:       inst.Manifest.Permissions,
		PermissionReasons: plugins.ClonePermissionReasons(inst.Manifest.PermissionReasons),
		Icon:              inst.Manifest.Icon,
	}
	c.openStoreReadme(synthetic, inst)
}
