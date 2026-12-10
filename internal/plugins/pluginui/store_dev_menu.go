package pluginui

import (
	"strings"

	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func renderStoreDevEntry(ctrl *Controller, hm storeHeaderMetrics) {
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

	lbl := theme.Tr("导入与开发", "Import & Develop")
	btn := bui.IconButton(icons.Code, bui.IconButtonOptions{
		ID:          "app-store-dev",
		Label:       lbl,
		Tooltip:     lbl,
		Size:        hm.height,
		IconSize:    theme.IconRow,
		Radius:      hm.radius,
		Active:      ctrl.storeDevMenuOpen,
		ActiveStyle: bui.ActiveAccent,
		Loading:     devBusy,
	})
	if b := btn.Bounds(); b.W > 0 {
		ctrl.storeDevMenuAnchor = b
	}
	btn.OnClick(func() {
		// 顶栏里刚重建的按钮在渲染时还量不到位置，点击这一刻再取一次。
		if b := btn.Bounds(); b.W > 0 {
			ctrl.storeDevMenuAnchor = b
		}
		nextOpen := !ctrl.storeDevMenuOpen
		ctrl.storeFilterOpen = false
		ctrl.storeDevMenuOpen = nextOpen
		ctrl.storeMenuFocusPending = nextOpen
		ctrl.storeDevMenuCursor = -1
		if nextOpen && ctrl.sup != nil {
			ctrl.sup.RefreshDevPluginsAsync()
		}
		bui.Invalidate()
	})

	renderStoreDevMenu(ctrl, btn, devPlugins, installingID, hm)
	renderStoreLinkDialog(ctrl, installingID)
	renderStoreLocalImportDialog(ctrl, installingID)
	renderStoreDevErrorDialog(ctrl)
	renderStoreClipboardFallbackDialog(ctrl)
}

func renderStoreDevMenu(ctrl *Controller, opener ui.Element, devPlugins []plugins.DevPlugin, installingID string, hm storeHeaderMetrics) {
	c := ui.Current()
	if !ctrl.storeDevMenuOpen || ctrl.storeDevMenuAnchor.W <= 0 {
		return
	}
	locale := ""
	if ctrl.sup != nil {
		locale = ctrl.sup.Locale()
	}
	busy := ctrl.sup.StoreBusy()

	items := make([]bui.MenuItemSpec, 0, len(devPlugins)+10)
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
				CustomIcon: func(size float32, colors theme.IconColors) {
					DrawDuoSpec(iconSpec, size, colors)
				},
				Danger:   isInvalid,
				Disabled: busy && !isInvalid,
				OnClick: func() {
					ctrl.storeDevMenuOpen = false
					if ctrl.sup == nil {
						return
					}
					if isInvalid {
						ctrl.openDevErrorDialog(dp)
						return
					}
					ctrl.RequestDevInstall(dp.Dir, ctrl.clearPluginState)
				},
			})
		}
		items = append(items, bui.MenuItemSpec{Separator: true})
	}

	folderIc := icons.Folder
	downloadIc := icons.Download
	sparklesIc := icons.Sparkles
	plusIc := icons.Plus
	folderRevealIc := icons.FolderReveal
	docsIc := icons.FileBook

	if ctrl.sup != nil && (ctrl.sup.CanPickFile() || ctrl.sup.CanPickDirectory()) {
		items = append(items, bui.MenuItemSpec{
			ID:       "app-store-dev-browse",
			Label:    theme.Tr("本地文件/目录安装…", "Install Local File/Folder…"),
			Icon:     &folderIc,
			Disabled: busy,
			OnClick: func() {
				ctrl.openLocalImportEntry()
			},
		})
	}

	items = append(items,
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
		bui.MenuItemSpec{Separator: true},
		bui.MenuItemSpec{
			ID:    "app-store-dev-copy-prompt",
			Label: theme.Tr("复制外部 AI 提示词", "Copy External AI Prompt"),
			Icon:  &sparklesIc,
			OnClick: func() {
				ctrl.storeDevMenuOpen = false
				ctrl.copyAIPluginPrompt("")
			},
		},
		bui.MenuItemSpec{
			ID:    "app-store-dev-new",
			Label: theme.Tr("新建空白插件", "New Blank Plugin"),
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
		bui.MenuItemSpec{
			ID:    "app-store-dev-docs",
			Label: theme.Tr("查看插件文档", "Plugin Documentation"),
			Icon:  &docsIc,
			OnClick: func() {
				ctrl.storeDevMenuOpen = false
				c.OpenURL(plugins.PluginDocsURL(locale))
			},
		},
	)

	vpW, vpH := bui.WindowSize(c)
	menuW := min(theme.TableMenuWidth, max(vpW-theme.Space16, 1))
	estH := bui.EstimateMenuHeight(items)
	spec := bui.PlaceBelow(ctrl.storeDevMenuAnchor).
		WithAlignX(bui.AlignX{Kind: bui.AlignRight}).
		WithGap(hm.menuGap(ctrl.storeDevMenuAnchor))
	maxH := bui.MaxHeightForSpec(spec, vpW, vpH, 360)
	popH := min(estH, maxH)
	pl := bui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

	closeDevMenu := func() {
		ctrl.storeDevMenuOpen = false
		bui.Invalidate()
	}
	devGeom := bui.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, MaxHeight: maxH, Placement: pl}
	bui.PersistentOverlay("app-store-dev-menu", devGeom, closeDevMenu, func(slot *bui.OverlaySlot) {
		scrim := ui.Box().Key("app-store-dev-scrim").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
		scrim.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				slot.Close()
			}
		})
		card := ui.Column().Key("app-store-dev-menu").Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			g := slot.Geom()
			return s.Of(s.Left(g.X), s.Top(g.Y), s.Width(g.Width), s.MaxHeight(g.MaxHeight))
		})).Role(ui.RoleMenu)
		bui.MenuSurface(card)
		bui.ApplyPlacementMotion(card, slot.GeomPeek().Placement)
		card.Children(func() {
			slot.RenderBody()
		})
	}, func(slot *bui.OverlaySlot) {
		card := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.MenuGap))
		focusStoreMenu(ctrl, card)
		bui.NavigateMenu(card, items, &ctrl.storeDevMenuCursor)
		card.OverlayShortcut(0, ui.KeyEscape, func() {
			ctrl.storeDevMenuOpen = false
			if opener.Valid() {
				opener.Focus()
			}
			bui.Invalidate()
		})
		card.Children(func() {
			scrollMaxH := max(maxH-theme.MenuPadding*2, theme.MenuItemHeight)
			bui.Scroll(slot.Scroll()).Key("app-store-dev-scroll").Style(s.Direction(s.Vertical), s.Width(s.Fill), s.MinWidth(0), s.MaxHeight(scrollMaxH), s.Gap(theme.MenuGap)).Children(func() {
				for i, it := range items {
					bui.MenuRow(it, i == ctrl.storeDevMenuCursor)
				}
			})
		})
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

func renderStoreLinkDialog(ctrl *Controller, installingID string) {
	if !ctrl.storeLinkDialogOpen {
		return
	}
	pal := theme.Ocean()
	title := theme.Tr("从链接安装", "Install from Link")
	spec := ctrl.manualSpecValue()

	bui.Dialog("app-store-link-dialog", title, &ctrl.storeLinkDialogOpen, bui.ModalLayout{
		Width:    theme.ModalDefaultWidth,
		Centered: true,
		NoScroll: true,
		OnClose: func() {
			ctrl.storeLinkDialogOpen = false
			bui.Invalidate()
		},
	}, func() {
		bui.ModalBody(func() {
			bui.ModalTitle(title)

			specSig := ui.NewSignal(spec)
			var textIn *ui.TextInputElement
			well, in := bui.InputWell("app-store-manual-input-well", theme.Space12, theme.Space12, func() ui.Element {
				textIn = ui.TextInputBase(specSig)
				textIn.Placeholder(theme.Tr("输入 owner/repo、压缩包 URL 或本地目录路径", "Enter owner/repo, archive URL, or local directory path")).Key("app-store-manual-input").
					Label(theme.Tr("插件来源", "Plugin Source")).
					Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.CaretColor(pal.Accent), s.PlaceholderColor(pal.Placeholder))
				if ctrl.storeLinkFocusPending {
					textIn.AutoFocus()
					ctrl.storeLinkFocusPending = false
				}
				return textIn.Element
			})
			inBG, _ := pal.InputSurfaceColors(false, false)
			inHoverBG, _ := pal.InputSurfaceColors(false, true)
			well.Style(s.Height(theme.HeightControl), s.Radius(theme.RadiusMD), s.Width(s.Fill), s.MinWidth(0), s.Background(inBG), s.Hover(s.Background(inHoverBG)))
			bui.InputEditMenu(in)

			manualBusy := installingID == "__manual__"
			disabled := (installingID != "" && !manualBusy) || strings.TrimSpace(spec) == ""
			submitInstall := func() {
				source := strings.TrimSpace(ctrl.manualSpecValue())
				if source == "" || (installingID != "" && !manualBusy) || manualBusy {
					return
				}
				ctrl.storeLinkDialogOpen = false
				ctrl.RequestManualInstall(source, func(pluginID string) {
					ctrl.clearManualSpec()
					ctrl.clearPluginState(pluginID)
				})
				bui.Invalidate()
			}
			textIn.OnChange(func() {
				ctrl.setManualSpec(specSig.Peek())
				bui.Invalidate()
			})
			textIn.OnSubmit(submitInstall)

			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Gap(theme.Space8)).Children(func() {
				cancelBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:    "app-store-link-cancel",
					Label: theme.Tr("取消", "Cancel"),
					Style: bui.ButtonGhost,
				})
				cancelBtn.OnClick(func() {
					ctrl.storeLinkDialogOpen = false
					bui.Invalidate()
				})

				installIc := icons.Download
				installBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:       "app-store-manual-install",
					Label:    theme.Tr("安装", "Install"),
					Leading:  &installIc,
					Style:    bui.ButtonPrimary,
					Disabled: disabled,
					Loading:  manualBusy,
				})
				installBtn.OnClick(submitInstall)
			})
		})
	})
}
