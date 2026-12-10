package pluginui

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"block/internal/icons"
	"block/internal/modals"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	storedata "block/store"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const storeHeroAutoAdvance = 5 * time.Second

type storeHeroSpec struct {
	PluginID string
	Tone     theme.StoreHeroTone
}

// storeHeroTones cycles through featured slides in store/featured.json order.
var storeHeroTones = []theme.StoreHeroTone{theme.StoreHeroToneOcean, theme.StoreHeroToneAmber, theme.StoreHeroToneViolet}

type storeHeroSlide struct {
	spec storeHeroSpec
	card storeCard
}

var storeHeroCatalog = loadStoreHeroCatalog()

func loadStoreHeroCatalog() []storeHeroSpec {
	var ids []string
	if err := json.Unmarshal(storedata.FeaturedJSON, &ids); err != nil {
		return nil
	}
	specs := make([]storeHeroSpec, 0, len(ids))
	for i, id := range ids {
		specs = append(specs, storeHeroSpec{PluginID: id, Tone: storeHeroTones[i%len(storeHeroTones)]})
	}
	return specs
}

type storeArtKey struct {
	url     string
	version string
}

var storeArtSlots = make(chan struct{}, 4)

// storeArtSVG returns store/<filename> from the installed package when present,
// otherwise fetches it from the plugin repository in the background.
func (ctrl *Controller) storeArtSVG(entry plugins.StoreAppEntry, filename string) *ui.SVG {
	if svg := ctrl.installedArtSVG(entry.ID, filename); svg != nil {
		return svg
	}
	ref := entry.ArtworkBaseURL()
	if ref == nil {
		return nil
	}
	ref.Path += filename
	key := storeArtKey{url: ref.String(), version: entry.Version}
	ctrl.storeArtMu.Lock()
	defer ctrl.storeArtMu.Unlock()
	if svg, found := ctrl.storeArt[key]; found {
		return svg
	}
	if len(ctrl.storeArt) >= 256 {
		return nil
	}
	if ctrl.storeArt == nil {
		ctrl.storeArt = make(map[storeArtKey]*ui.SVG)
	}
	ctrl.storeArt[key] = nil
	services := bui.CurrentServices()
	go func() {
		storeArtSlots <- struct{}{}
		defer func() { <-storeArtSlots }()
		data, err := fetchStoreArt(ref, 512<<10)
		if err != nil {
			return
		}
		svg, err := ui.ParseSVG(data)
		if err != nil {
			return
		}
		ctrl.storeArtMu.Lock()
		ctrl.storeArt[key] = svg
		ctrl.storeArtMu.Unlock()
		services.Invalidate()
	}()
	return nil
}

// fetchStoreArt races jsDelivr against raw.githubusercontent.com so domestic
// unproxied users and overseas users both get the fastest reachable SVG.
func fetchStoreArt(ref *url.URL, limit int64) ([]byte, error) {
	return fetchRepositoryMedia(context.Background(), ref, limit)
}

func (ctrl *Controller) installedArtSVG(id, filename string) *ui.SVG {
	if ctrl.sup == nil || id == "" {
		return nil
	}
	inst, ok := ctrl.sup.GetInstalled(id)
	if !ok || inst.InstallDir == "" {
		return nil
	}
	full := filepath.Join(inst.InstallDir, "store", filename)
	key := storeArtKey{url: full, version: inst.Manifest.Version}
	ctrl.storeArtMu.Lock()
	defer ctrl.storeArtMu.Unlock()
	if svg, found := ctrl.storeArt[key]; found {
		return svg
	}
	if ctrl.storeArt == nil {
		ctrl.storeArt = make(map[storeArtKey]*ui.SVG)
	}
	var svg *ui.SVG
	if st, err := os.Stat(full); err == nil && st.Mode().IsRegular() && st.Size() <= 512<<10 {
		if data, err := os.ReadFile(full); err == nil {
			svg, _ = ui.ParseSVG(data)
		}
	}
	ctrl.storeArt[key] = svg
	return svg
}

// pluginIconArt returns the store icon for an installed plugin (local package first, then repository).
func (ctrl *Controller) pluginIconArt(m plugins.Manifest) *ui.SVG {
	return ctrl.storeArtSVG(plugins.StoreAppEntry{ID: m.ID, Repo: m.Repo, Version: m.Version}, "icon.svg")
}

func renderStorePluginIcon(

	ctrl *Controller,
	entry plugins.StoreAppEntry,
	boxSize, glyphSize, radius float32,
	fallbackBG, fallbackBorder s.Color,
	fallbackColors theme.IconColors,
	active bool,
) {
	if svg := ctrl.storeArtSVG(entry, "icon.svg"); svg != nil {
		ui.Image(svg.WithDark(theme.IsDark())).Style(s.Width(boxSize), s.Height(boxSize), s.NoShrink(true))
		return
	}
	boxAttrs := []s.Attr{s.Width(boxSize), s.Height(boxSize), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Background(fallbackBG)}
	if fallbackBorder.A > 0 {
		boxAttrs = append(boxAttrs, s.BorderWidth(1), s.BorderColor(fallbackBorder))
	}
	box := ui.Box().Style(boxAttrs...)
	box.Children(func() {
		DrawDuoSpecAnimated(entry.Icon, glyphSize, fallbackColors, active)
	})
}

func resolveStoreHeroSlides(ctrl *Controller) []storeHeroSlide {
	if ctrl == nil {
		return nil
	}
	base := ctrl.storeBase()
	if len(base.items) == 0 {
		return nil
	}
	byID := make(map[string]storeBaseItem, len(base.items))
	for _, it := range base.items {
		if it.entry.DownloadURL != "" {
			byID[it.entry.ID] = it
		}
	}
	slides := make([]storeHeroSlide, 0, len(storeHeroCatalog))
	for _, spec := range storeHeroCatalog {
		it, ok := byID[spec.PluginID]
		if !ok {
			continue
		}
		slides = append(slides, storeHeroSlide{
			spec: spec,
			card: storeCard{
				entry:       it.entry,
				installed:   it.installed,
				downloads:   it.downloads,
				isInstalled: it.isInstalled,
				source:      it.source,
			},
		})
	}
	return slides
}

func renderStoreHero(

	ctrl *Controller,
	locale, installingID string,
	onSelectTab func(nextTab string),
) {
	c := ui.Current()
	slides := resolveStoreHeroSlides(ctrl)
	if len(slides) == 0 {
		return
	}
	idx := ctrl.storeHeroIndex
	if idx < 0 || idx >= len(slides) {
		idx = 0
		ctrl.storeHeroIndex = 0
	}
	now := c.Now()
	if ctrl.storeHeroLastSwitch.IsZero() {
		ctrl.storeHeroLastSwitch = now
	}

	slide := slides[idx]
	dir := ctrl.storeHeroDir
	if dir == 0 {
		dir = 1
	}
	entry := slide.card.entry
	pal := theme.Ocean()
	hc := pal.StoreHero(slide.spec.Tone)
	name := entry.Name.Resolve(locale)
	summary := strings.TrimSpace(entry.Summary.Resolve(locale))
	busy := ctrl.sup.IsInstalling(entry.ID)
	hasSettings := slide.card.isInstalled &&
		slide.card.installed.Manifest.HasSettingsPage() &&
		entry.ID != plugins.DiagnosticsPluginID

	wrap := ui.Column().Key("app-store-hero").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space10))

	cardHovered := false
	pagerHovered := false
	autoActive := len(slides) > 1 && !ctrl.storeHeroPaused && installingID == "" && !c.Preferences().ReduceMotion
	// The countdown fill is read as the pager paints, so the 5-second fill
	// repaints the capsule alone instead of building the window every frame.
	countdownAt := func(now time.Time) (float32, bool) {
		elapsed := ctrl.storeHeroElapsed
		if ctrl.storeHeroLive {
			elapsed += max(now.Sub(ctrl.storeHeroLastSwitch), 0)
		}
		return min(max(float32(elapsed)/float32(storeHeroAutoAdvance), 0), 1), ctrl.storeHeroLive
	}

	wrap.Children(func() {
		card := ui.ButtonBase().Key("app-store-hero-card").
			Style(s.Width(s.Fill), s.MinWidth(0), s.Height(theme.StoreHeroHeight), s.Radius(theme.RadiusXL), s.Overflow(s.Clip), s.Cursor(s.CursorPointer)).Label(name)
		card.OnHover(func(in bool) {
			if ctrl.storeHeroHovered != in {
				ctrl.storeHeroHovered = in
				bui.Invalidate()
			}
		})
		hovered := ctrl.storeHeroHovered
		cardHovered = hovered

		bgStart := hc.BGStart
		bgMid := hc.BGMid
		bgEnd := hc.BGEnd
		glowPrimary := hc.GlowPrimary
		glowSecondary := hc.GlowSecondary
		progressAccent := hc.AccentBG
		borderCol := hc.Border
		if hovered {
			borderCol = hc.HoverBorder
		}

		card.Draw(func(p *ui.Painter, bounds ui.Rect) {
			p.FillGradient(bounds, ui.LinearGradient{
				Angle: 128,
				Oklab: true,
				Stops: []ui.GradientStop{
					{Color: bgStart, At: 0},
					{Color: bgMid, At: 0.52},
					{Color: bgEnd, At: 1},
				},
			}, theme.RadiusXL)
			p.FillRadialGradient(bounds, ui.RadialGradient{
				Center: ui.Point{X: 0.78, Y: 0.28},
				Radius: max(bounds.W*0.46, bounds.H*1.15),
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: glowPrimary, At: 0},
					{Color: glowPrimary.Alpha(0), At: 1},
				},
			}, theme.RadiusXL)
			p.FillRadialGradient(bounds, ui.RadialGradient{
				Center: ui.Point{X: 0.16, Y: 0.90},
				Radius: max(bounds.W*0.34, bounds.H*0.95),
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: glowSecondary, At: 0},
					{Color: glowSecondary.Alpha(0), At: 1},
				},
			}, theme.RadiusXL)
			p.Border(bounds, borderCol, 1, theme.RadiusXL)
		})

		glassShell := theme.GlassShellEnabled()
		var cardW float32
		showArt := true
		if !glassShell {
			cardW = card.Bounds().W
			showArt = cardW <= 0 || cardW >= theme.StoreHeroMinArtWidth
		}
		var heroArt *ui.SVG
		if showArt {
			heroArt = ctrl.storeArtSVG(entry, "hero.svg")
		}

		card.Children(func() {
			inner := ui.Row().Key("app-store-hero-slide-"+entry.ID).
				Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Padding(theme.StoreHeroPadY, theme.StoreHeroPadX), s.Gap(theme.Space20), s.Align(s.Center), s.Justify(s.SpaceBetween), bui.CarouselSlideTransition(dir))

			inner.Children(func() {
				// Left editorial copy and action column.
				copyAttrs := []s.Attr{s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Justify(s.SpaceBetween), s.Gap(theme.Space12)}
				if showArt {
					copyAttrs = append(copyAttrs, s.MaxWidth(theme.StoreHeroCopyMaxW))
					if glassShell {
						copyAttrs = append(copyAttrs, s.Basis(theme.StoreHeroCopyMaxW))
					}
				}
				copyCol := ui.Column().Style(copyAttrs...)
				copyCol.Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space12)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space12), s.Align(s.Center)).Children(func() {
							sc := pal.StoreCard()
							renderStorePluginIcon(
								ctrl, entry,
								theme.StoreHeroIconSize, theme.StoreIconGlyphSize, theme.RadiusLG,
								sc.IconBG, sc.IconBorder, pal.DuoIconColors(pal.Text), false,
							)
							ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
								ui.Text(name).
									Style(s.FontSize(theme.FontPage), s.FixedLineHeight(theme.LinePage), s.FontWeight(s.Weight(
										theme.WeightTitle)), s.TextColor(pal.Text), s.MinWidth(0), s.Shrink(1), s.SingleLine(true), s.Ellipsis("…"))
								if storeAppIsBeta(entry, slide.card.installed, slide.card.isInstalled) {
									bui.BetaBadge(true)
								}
								if slide.card.installed.NeedsUpdate {
									renderPluginUpdateRequired()
								}
							})
						})
						if summary != "" {
							ui.Text(summary).
								Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary), s.Width(s.Fill), s.MinWidth(0))
						}
					})

					actAttrs := []s.Attr{s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space8), s.Align(s.Center)}
					if glassShell {
						actAttrs = append(actAttrs, s.Wrap(true))
					}
					actions := ui.Row().Style(actAttrs...)
					actions.Children(func() {
						renderStoreHeroPrimaryAction(ctrl, slide.card, hc, busy, hasSettings, installingID, onSelectTab)
						renderStoreHeroDetailButton(ctrl, slide.card, hc)
					})
				})

				if showArt {
					artW := theme.StoreHeroArtMaxW
					if cardW > 0 {
						avail := cardW - theme.StoreHeroPadX*2 - theme.Space20 - theme.StoreHeroCopyMaxW
						if avail < artW {
							artW = max(avail, min(cardW*0.44, theme.StoreHeroArtMaxW))
						}
					}
					artH := artW * (220.0 / 460.0)
					if artH > theme.StoreHeroArtH {
						artH = theme.StoreHeroArtH
						artW = artH * (460.0 / 220.0)
					}
					artAttrs := []s.Attr{s.Align(s.Center), s.Justify(s.Center), bui.CarouselArtParallaxTransition(dir)}
					if glassShell {
						artAttrs = append(artAttrs, s.Basis(0), s.Grow(1), s.MinWidth(0), s.MaxWidth(artW), s.Height(artH), s.MaxHeight(s.Percent(100)), s.Overflow(s.Clip))
					} else {
						artAttrs = append(artAttrs, s.Width(artW), s.Height(artH), s.Shrink(0))
					}
					if hovered && !c.Preferences().ReduceMotion {
						artAttrs = append(artAttrs, s.Y(-2.5), s.Scale(1.02))
					}
					artBox := ui.Box().Key("app-store-hero-art-"+entry.ID).Style(artAttrs...).PassThrough(true)
					artBox.Children(func() {
						if heroArt != nil {
							image := ui.Image(heroArt.WithDark(theme.IsDark()))
							if glassShell {
								image.Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0))
							} else {
								image.Style(s.Width(artW), s.Height(artH))
							}
							return
						}
						DrawDuoSpecAnimated(entry.Icon, min(artW, artH, theme.StoreHeroFallbackGlyph), pal.DuoIconColors(hc.AccentBG), false)
					})
				}
			})
		})

		card.OnClick(func() {
			ctrl.closeStoreMenus()
			ctrl.openStoreReadme(entry, slide.card.installed)
			bui.Invalidate()
		})

		if len(slides) > 1 {
			navRow := ui.Row().Key("app-store-hero-nav").
				Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space8), s.Align(s.Center), s.Justify(s.Center))
			navRow.Children(func() {
				prevBtn := bui.IconButton(icons.ChevronLeft, bui.IconButtonOptions{
					ID:       "app-store-hero-prev",
					Label:    theme.Tr("上一个推荐", "Previous featured"),
					Tooltip:  theme.Tr("上一个推荐", "Previous featured"),
					Variant:  bui.IconPlain,
					Size:     theme.IconButtonBox,
					IconSize: theme.IconInline,
				})
				prevBtn.OnClick(func() {
					ctrl.selectStoreHero((idx-1+len(slides))%len(slides), -1, true, now)
					bui.Invalidate()
				})

				bui.DotPager(bui.DotPagerOptions{
					PagerID:          "app-store-hero-pager",
					IDPrefix:         "app-store-hero-dot",
					Count:            len(slides),
					Active:           idx,
					CountdownMode:    true,
					CountdownRunning: autoActive,
					CountdownAt:      countdownAt,
					AccentColor:      progressAccent,
					SlotTooltip: func(slot int) *bui.TooltipSpec {
						if slot < 0 || slot >= len(slides) {
							return nil
						}
						return &bui.TooltipSpec{
							Rows: []bui.TooltipRow{{Trigger: slides[slot].card.entry.Name.Resolve(locale)}},
						}
					},
					OnSelect: func(slot int) {
						if slot == idx {
							return
						}
						stepDir := 1
						if slot < idx {
							stepDir = -1
						}
						ctrl.selectStoreHero(slot, stepDir, true, now)
						bui.Invalidate()
					},
				})

				nextBtn := bui.IconButton(icons.ChevronRight, bui.IconButtonOptions{
					ID:       "app-store-hero-next",
					Label:    theme.Tr("下一个推荐", "Next featured"),
					Tooltip:  theme.Tr("下一个推荐", "Next featured"),
					Variant:  bui.IconPlain,
					Size:     theme.IconButtonBox,
					IconSize: theme.IconInline,
				})
				nextBtn.OnClick(func() {
					ctrl.selectStoreHero((idx+1)%len(slides), 1, true, now)
					bui.Invalidate()
				})
			})
		}
	})

	// Gentle auto-advance only while untouched, unhovered, and motion is allowed.
	ctrl.storeHeroLive = false
	if ctrl.storeHeroTimerCancel != nil {
		ctrl.storeHeroTimerCancel()
		ctrl.storeHeroTimerCancel = nil
	}
	if autoActive {
		if cardHovered || pagerHovered {
			ctrl.storeHeroLastSwitch = now
		} else {
			if delta := now.Sub(ctrl.storeHeroLastSwitch); delta > 0 {
				ctrl.storeHeroElapsed += delta
			}
			ctrl.storeHeroLastSwitch = now
			if ctrl.storeHeroElapsed >= storeHeroAutoAdvance {
				ctrl.selectStoreHero((idx+1)%len(slides), 1, false, now)
				ctrl.storeHeroTimerCancel = c.After(16*time.Millisecond, func() {
					ctrl.storeHeroTimerCancel = nil
					bui.InvalidateContext(c)
				})
			} else {
				ctrl.storeHeroLive = true
				wait := storeHeroAutoAdvance - ctrl.storeHeroElapsed
				ctrl.storeHeroTimerCancel = c.After(wait, func() {
					ctrl.storeHeroTimerCancel = nil
					bui.InvalidateContext(c)
				})
			}
		}
	}
	ui.OnCleanup(func() {
		if ctrl.storeHeroTimerCancel != nil {
			ctrl.storeHeroTimerCancel()
			ctrl.storeHeroTimerCancel = nil
		}
	})
}

func renderStoreHeroPrimaryAction(
	ctrl *Controller,
	card storeCard,
	hc theme.StoreHeroColors,
	busy, hasSettings bool,
	installingID string,
	onSelectTab func(nextTab string),
) (handled, hovered bool) {
	pal := theme.Ocean()
	entry := card.entry
	hasUpdate := card.isInstalled && entry.ID != plugins.DiagnosticsPluginID && storeEntryHasUpdate(entry, card.installed)
	updating, done, prog, startedAt := ctrl.storeUpdateState(entry, card.installed, card.isInstalled)

	if hasUpdate || updating || done {
		pluginBusy := ctrl.sup.IsPluginBusyAnyNotebook(entry.ID)
		disabled := (installingID != "" && !updating) || (pluginBusy && !updating)
		btn := bui.UpdateActionButton(bui.UpdateActionOptions{
			ID:              "app-store-hero-primary-" + entry.ID,
			Label:           theme.Tr("更新", "Update"),
			BusyLabel:       theme.Tr("更新中", "Updating"),
			DoneLabel:       theme.Tr("已更新", "Updated"),
			Disabled:        disabled,
			Updating:        updating,
			Done:            done,
			Progress:        prog,
			StartedAt:       startedAt,
			Height:          theme.HeightControl,
			PaddingX:        theme.Space16,
			Radius:          theme.RadiusMD,
			CustomBG:        hc.AccentBG,
			CustomHoverBG:   hc.AccentHoverBG,
			CustomPressedBG: hc.AccentPressedBG,
			CustomFG:        hc.AccentFG,
		})
		btn.OnClick(func() {
			if !updating && !done && !disabled {
				ctrl.closeStoreMenus()
				ctrl.RequestInstallEntry(entry, ctrl.clearPluginState)
				bui.Invalidate()
			}
		})
		return false, false
	}

	if card.isInstalled && hasSettings {
		btn := renderStoreHeroSurfaceButton("app-store-hero-primary-"+entry.ID, theme.Tr("打开", "Open"), hc, busy)
		btn.OnClick(func() {
			if !busy {
				ctrl.closeStoreMenus()
				if onSelectTab != nil {
					onSelectTab(modals.TabPluginPrefix + entry.ID)
				} else {
					ctrl.openStoreReadme(entry, card.installed)
					bui.Invalidate()
				}
			}
		})
		return false, false
	}

	if card.isInstalled {
		pill := ui.Row().Key("app-store-hero-installed-"+entry.ID).
			Style(s.Height(theme.HeightControl), s.Padding(0, theme.Space12, 0, theme.Space12), s.Gap(theme.Space6), s.Radius(theme.RadiusMD), s.Background(hc.SurfaceBtnBG), s.BorderWidth(1), s.BorderColor(hc.SurfaceBtnBorder), s.Align(s.Center), s.NoShrink(true))
		pill.Children(func() {
			icons.Draw(icons.Check, theme.IconInline, pal.MinimalIconColors(pal.TextSecondary))
			ui.Text(theme.Tr("已安装", "Installed")).
				Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
					theme.WeightControl)), s.TextColor(pal.TextSecondary), s.SingleLine(true))
		})
		return false, false
	}

	label := theme.Tr("安装", "Install")
	if busy {
		label = theme.Tr("安装中", "Installing")
	}
	disabled := installingID != "" && !busy
	btn := renderStoreHeroAccentButton("app-store-hero-primary-"+entry.ID, label, hc, false, disabled, busy)
	btn.OnClick(func() {
		if !busy && !disabled {
			ctrl.closeStoreMenus()
			ctrl.RequestInstallEntry(entry, ctrl.clearPluginState)
			bui.Invalidate()
		}
	})
	return false, false
}

func renderStoreHeroAccentButton(
	id, label string,
	hc theme.StoreHeroColors,
	leadingDot, disabled, loading bool,
) ui.Element {
	btnAttrs := []s.Attr{s.Height(theme.HeightControl), s.Padding(0, theme.Space16, 0, theme.Space16), s.Gap(theme.Space6), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)}
	if disabled {
		btnAttrs = append(btnAttrs, s.Opacity(theme.DisabledOpacity))
	} else {
		btnAttrs = append(btnAttrs, s.Cursor(s.CursorPointer), s.Hover(s.Background(hc.AccentHoverBG)), s.Pressed(s.Background(hc.AccentPressedBG)))
	}
	btn := ui.ButtonBase().Key(id).Style(btnAttrs...).Disabled(disabled).Label(label)
	bui.AnimateSurfaceColors(btn, hc.AccentBG, s.Transparent, false)
	bui.TactileButton(btn, false, false, false)
	btn.Children(func() {
		if leadingDot && !loading {
			ui.Box().Style(s.Width(theme.StoreStatusDotSize), s.Height(theme.StoreStatusDotSize), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Background(hc.AccentFG))
		}
		ui.Text(label).
			Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
				theme.WeightControl)), s.TextColor(hc.AccentFG), s.SingleLine(true))
	})
	return btn
}

func renderStoreHeroSurfaceButton(
	id, label string,
	hc theme.StoreHeroColors,
	disabled bool,
) ui.Element {
	pal := theme.Ocean()
	btnAttrs := []s.Attr{s.Height(theme.HeightControl), s.Padding(0, theme.Space12, 0, theme.Space12), s.Gap(theme.Space6), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)}
	if disabled {
		btnAttrs = append(btnAttrs, s.Opacity(theme.DisabledOpacity))
	} else {
		btnAttrs = append(btnAttrs, s.Cursor(s.CursorPointer), s.Hover(s.Background(hc.SurfaceBtnHoverBG)), s.Pressed(s.Background(hc.SurfaceBtnHoverBG)))
	}
	btn := ui.ButtonBase().Key(id).Style(btnAttrs...).Disabled(disabled).Label(label)
	bui.AnimateSurfaceColors(btn, hc.SurfaceBtnBG, hc.SurfaceBtnBorder, true)
	bui.TactileButton(btn, false, false, false)
	btn.Children(func() {
		ui.Text(label).
			Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
				theme.WeightControl)), s.TextColor(pal.Text), s.SingleLine(true))
	})
	return btn
}

func renderStoreHeroDetailButton(
	ctrl *Controller,
	card storeCard,
	hc theme.StoreHeroColors,
) (handled, hovered bool) {
	label := theme.Tr("查看详情", "Details")
	btn := renderStoreHeroSurfaceButton("app-store-hero-detail-"+card.entry.ID, label, hc, false)
	btn.OnClick(func() {
		ctrl.closeStoreMenus()
		ctrl.openStoreReadme(card.entry, card.installed)
		bui.Invalidate()
	})
	return false, false
}
