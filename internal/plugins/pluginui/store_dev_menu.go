package pluginui

import (
	"strings"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

func renderStoreDevEntry(c *ui.Context, ctrl *Controller) {
	_, installingID, _, _ := ctrl.sup.StoreStatus()
	devPlugins := ctrl.sup.DevPlugins()
	devBusy := installingID == "__manual__" || installingID == "__dev__"
	if !devBusy && installingID != "" {
		for _, dp := range devPlugins {
			if dp.ID != "" && dp.ID == installingID {
				devBusy = true
				break
			}
		}
	}

	lbl := theme.Tr("开发与安装", "Develop & Install")
	btn := bui.IconButton(c, icons.Code, bui.IconButtonOptions{
		ID:          "app-store-dev",
		Label:       lbl,
		Tooltip:     lbl,
		Size:        theme.HeightControl,
		IconSize:    theme.IconRow,
		Radius:      theme.RadiusMD,
		Active:      ctrl.storeDevMenuOpen,
		ActiveStyle: bui.ActiveAccent,
		Loading:     devBusy,
	})
	if b := btn.Bounds(); b.W > 0 {
		ctrl.storeDevMenuAnchor = b
	}
	if btn.Clicked() {
		nextOpen := !ctrl.storeDevMenuOpen
		ctrl.storeFilterOpen = false
		ctrl.storeDevMenuOpen = nextOpen
		ctrl.storeMenuFocusPending = nextOpen
		ctrl.storeDevMenuCursor = -1
		if nextOpen && ctrl.sup != nil {
			ctrl.sup.RefreshDevPluginsAsync()
		}
	}

	renderStoreDevMenu(c, ctrl, btn, devPlugins, installingID)
	renderStoreLinkDialog(c, ctrl, installingID)
}

func renderStoreDevMenu(c *ui.Context, ctrl *Controller, opener ui.Element, devPlugins []plugins.DevPlugin, installingID string) {
	if !ctrl.storeDevMenuOpen || ctrl.storeDevMenuAnchor.W <= 0 {
		return
	}
	locale := ""
	if ctrl.sup != nil {
		locale = ctrl.sup.Locale()
	}
	busy := installingID != ""

	items := make([]bui.MenuItemSpec, 0, len(devPlugins)+6)
	if len(devPlugins) > 0 {
		for _, dp := range devPlugins {
			dp := dp
			name := strings.TrimSpace(dp.Name.Resolve(locale))
			if name == "" {
				name = dp.Folder
			}
			iconSpec := dp.Icon
			if len(iconSpec.StrokePaths) == 0 {
				iconSpec = plugins.AppStoreIconSpec()
			}
			isInvalid := dp.State == plugins.DevPluginInvalid
			items = append(items, bui.MenuItemSpec{
				ID:    "app-store-dev-item-" + dp.Folder,
				Label: name,
				Hint:  devPluginStateHint(dp.State),
				CustomIcon: func(ic *ui.Context, size float32, colors theme.IconColors) {
					DrawDuoSpec(ic, iconSpec, size, colors)
				},
				Danger:   isInvalid,
				Disabled: busy && !isInvalid,
				OnClick: func() {
					ctrl.storeDevMenuOpen = false
					if ctrl.sup == nil {
						return
					}
					if isInvalid {
						body := strings.TrimSpace(dp.Err)
						if body == "" {
							body = theme.Tr("插件配置无效", "Invalid plugin manifest")
						}
						ctrl.sup.NotifyHost(plugins.ToastRequest{
							Message: name,
							Body:    body,
							Tone:    "error",
						})
						return
					}
					ctrl.RequestDevInstall(dp.Dir, ctrl.clearPluginState)
				},
			})
		}
		items = append(items, bui.MenuItemSpec{Separator: true})
	}

	plusIc := icons.Plus
	folderRevealIc := icons.FolderReveal
	downloadIc := icons.Download
	folderIc := icons.Folder

	items = append(items,
		bui.MenuItemSpec{
			ID:    "app-store-dev-new",
			Label: theme.Tr("新建插件", "New Plugin"),
			Icon:  &plusIc,
			OnClick: func() {
				ctrl.storeDevMenuOpen = false
				if ctrl.sup != nil {
					ctrl.sup.CreateDevPluginAsync()
				}
			},
		},
		bui.MenuItemSpec{
			ID:    "app-store-dev-open",
			Label: theme.Tr("打开开发文件夹", "Open Development Folder"),
			Icon:  &folderRevealIc,
			OnClick: func() {
				ctrl.storeDevMenuOpen = false
				if ctrl.sup != nil {
					ctrl.sup.OpenDevFolder()
				}
			},
		},
		bui.MenuItemSpec{Separator: true},
		bui.MenuItemSpec{
			ID:       "app-store-dev-link",
			Label:    theme.Tr("从链接安装…", "Install from Link…"),
			Icon:     &downloadIc,
			Disabled: busy,
			OnClick: func() {
				ctrl.storeDevMenuOpen = false
				ctrl.storeLinkDialogOpen = true
				ctrl.storeLinkFocusPending = true
			},
		},
	)

	if ctrl.sup != nil && ctrl.sup.CanPickDirectory() {
		items = append(items, bui.MenuItemSpec{
			ID:       "app-store-dev-browse",
			Label:    theme.Tr("从本地目录安装…", "Install from Local Folder…"),
			Icon:     &folderIc,
			Disabled: busy,
			OnClick: func() {
				ctrl.storeDevMenuOpen = false
				ctrl.sup.PickDirectory(theme.Tr("选择本地插件目录", "Choose Local Plugin Directory"), func(chosen string) {
					if strings.TrimSpace(chosen) == "" {
						return
					}
					ctrl.RequestManualInstall(chosen, ctrl.clearPluginState)
				})
			},
		})
	}

	vpW, vpH := c.Size()
	menuW := min(theme.TableMenuWidth, max(vpW-theme.Space16, 1))
	rowCount := 0
	sepCount := 0
	for _, it := range items {
		if it.Separator {
			sepCount++
		} else {
			rowCount++
		}
	}
	estH := theme.MenuPadding*2 + float32(rowCount)*theme.MenuItemHeight + float32(max(rowCount-1, 0))*theme.MenuGap + float32(sepCount)*7
	spec := bui.PlaceBelow(ctrl.storeDevMenuAnchor).
		WithAlignX(bui.AlignX{Kind: bui.AlignRight}).
		WithGap(theme.Space6)
	maxH := bui.MaxHeightForSpec(spec, vpW, vpH, 360)
	popH := min(estH, maxH)
	ox, oy := bui.ResolveOrigin(spec, menuW, popH, vpW, vpH)

	ui.Overlay(c, func() {
		scrim := ui.Box(c.Key("app-store-dev-scrim")).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		c.Key("app-store-dev-menu")
		card := bui.MenuSurface(ui.Column(c).Absolute().Left(ox).Top(oy).Width(menuW).MaxHeight(maxH).Role(ui.RoleMenu))
		focusStoreMenu(ctrl, card)
		bui.NavigateMenu(c, card, items, &ctrl.storeDevMenuCursor)
		bui.Probe(card, "app-store-dev-menu")
		card.Children(func() {
			scrollMaxH := max(maxH-theme.MenuPadding*2, theme.MenuItemHeight)
			bui.Scroll(c.Key("app-store-dev-scroll")).Column().FillWidth().MinWidth(0).MaxHeight(scrollMaxH).Gap(theme.MenuGap).Children(func() {
				for i, it := range items {
					bui.MenuRow(c, it, i == ctrl.storeDevMenuCursor)
				}
			})
		})
		if scrim.OverlayShortcut(0, ui.KeyEscape) {
			ctrl.storeDevMenuOpen = false
			opener.Focus()
		} else if card.PressedOutside() {
			ctrl.storeDevMenuOpen = false
		}
	})
}

func devPluginStateHint(state plugins.DevPluginState) string {
	switch state {
	case plugins.DevPluginNew:
		return theme.Tr("安装", "Install")
	case plugins.DevPluginChanged:
		return theme.Tr("更新", "Update")
	case plugins.DevPluginSynced:
		return theme.Tr("重装", "Reinstall")
	case plugins.DevPluginConflict:
		return theme.Tr("替换", "Replace")
	case plugins.DevPluginInvalid:
		return theme.Tr("有误", "Error")
	default:
		return ""
	}
}

func renderStoreLinkDialog(c *ui.Context, ctrl *Controller, installingID string) {
	if !ctrl.storeLinkDialogOpen {
		return
	}
	pal := theme.Ocean()
	title := theme.Tr("从链接安装", "Install from Link")
	spec := ctrl.manualSpecValue()

	bui.Dialog(c, "app-store-link-dialog", title, &ctrl.storeLinkDialogOpen, bui.ModalLayout{
		Width:    theme.ModalDefaultWidth,
		Centered: true,
		NoScroll: true,
	}, func() {
		bui.ModalBody(c, func() {
			bui.ModalTitle(c, title)

			in := ui.TextInput(c.Key("app-store-manual-input"), &spec).
				Placeholder(theme.Tr("输入 owner/repo、压缩包 URL 或本地目录路径", "Enter owner/repo, archive URL, or local directory path")).
				Label(theme.Tr("插件来源", "Plugin Source")).
				FontSize(theme.FontBody).
				FixedLineHeight(theme.LineBody).
				Height(theme.HeightControl).
				Padding(0, theme.Space12).
				Radius(theme.RadiusMD).
				TextColor(pal.Text).
				PlaceholderColor(pal.Placeholder).
				FillWidth().
				MinWidth(0)
			inBG, _ := pal.InputSurfaceColors(in.Focused(), in.Hovered())
			in.Background(inBG)
			if in.Focused() {
				bui.ApplyInputFocusHalo(in)
			}
			bui.Probe(in, "app-store-manual-input")
			if ctrl.storeLinkFocusPending {
				in.Focus()
				ctrl.storeLinkFocusPending = false
			}
			if in.Changed() {
				ctrl.setManualSpec(spec)
			}
			submitted := in.Submitted()

			manualBusy := installingID == "__manual__"
			disabled := (installingID != "" && !manualBusy) || strings.TrimSpace(spec) == ""

			ui.Row(c).FillWidth().MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
				cancelBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:    "app-store-link-cancel",
					Label: theme.Tr("取消", "Cancel"),
					Style: bui.ButtonGhost,
				})
				if cancelBtn.Clicked() {
					ctrl.storeLinkDialogOpen = false
				}

				installIc := icons.Download
				installBtn := bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{
					ID:       "app-store-manual-install",
					Label:    theme.Tr("安装", "Install"),
					Leading:  &installIc,
					Style:    bui.ButtonPrimary,
					Disabled: disabled,
					Loading:  manualBusy,
				})
				if (installBtn.Clicked() || submitted) && !disabled && !manualBusy {
					source := spec
					ctrl.storeLinkDialogOpen = false
					ctrl.RequestManualInstall(source, func(pluginID string) {
						ctrl.clearManualSpec()
						ctrl.clearPluginState(pluginID)
					})
				}
			})
		})
	})
}
