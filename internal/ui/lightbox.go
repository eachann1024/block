package ui

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	lightboxMinZoom        float32 = 0.25
	lightboxMaxZoom        float32 = 4.0
	lightboxZoomStep       float32 = 1.2
	lightboxPanStep        float32 = 80
	lightboxChromeIdleHide         = 2500 * time.Millisecond
)

// windowFullscreenCooldown blocks a new native fullscreen request while the
// previous macOS space transition may still be animating; toggling mid-transition
// can wedge the window server.
const windowFullscreenCooldown = 1500 * time.Millisecond

var (
	windowFullscreenMu  sync.RWMutex
	windowIsFullscreen  func() bool
	windowSetFullscreen func(bool)
	windowFullscreenAt  time.Time
)

// SetWindowFullscreenProvider registers host window fullscreen hooks so any
// RenderLightbox instance can enter or leave native OS fullscreen on demand.
func SetWindowFullscreenProvider(isFS func() bool, setFS func(bool)) {
	windowFullscreenMu.Lock()
	windowIsFullscreen = isFS
	windowSetFullscreen = setFS
	windowFullscreenMu.Unlock()
}

func hasWindowFullscreen() bool {
	windowFullscreenMu.RLock()
	ok := windowIsFullscreen != nil && windowSetFullscreen != nil
	windowFullscreenMu.RUnlock()
	return ok
}

func isWindowFullscreen() bool {
	windowFullscreenMu.RLock()
	fn := windowIsFullscreen
	windowFullscreenMu.RUnlock()
	if fn == nil {
		return false
	}
	return fn()
}

// MacTrafficLightClear reports whether the macOS traffic lights are on screen
// and need left clearance; they hide in full screen.
func MacTrafficLightClear() bool {
	return theme.IsMacOS() && !isWindowFullscreen()
}

func setWindowFullscreen(fs bool) {
	windowFullscreenMu.Lock()
	fn := windowSetFullscreen
	now := time.Now()
	if fn == nil || (!windowFullscreenAt.IsZero() && now.Sub(windowFullscreenAt) < windowFullscreenCooldown) {
		windowFullscreenMu.Unlock()
		return
	}
	windowFullscreenAt = now
	windowFullscreenMu.Unlock()
	fn(fs)
}

// LightboxItem describes one attachment, image, animated GIF, or video rendered inside RenderLightbox.
type LightboxItem struct {
	ID            string
	Name          string
	Meta          string
	MetaTags      []string
	IsImage       bool
	IsVideo       bool
	IsAnimation   bool
	Image         ui.ImageSource
	Video         *ui.VideoPlayer
	ImageW        int
	ImageH        int
	OpenURL       string
	TextPreview   string
	TextTruncated bool
	Unavailable   bool
	Loading       bool
	CanRemove     bool
}

// LightboxState holds the open/index/zoom/scroll/video state for RenderLightbox.
type LightboxState struct {
	Open          bool
	Index         int
	Zoom          float32
	FitMode       bool
	FitScale      float32
	Scroll        *ui.ScrollState
	CopiedUntil   time.Time
	Video         VideoControlState
	VideoFillMode bool

	panDragging       bool
	panScrollStartX   float32
	panScrollStartY   float32
	panPressX         float32
	panPressY         float32
	panMoved          bool
	enteredFullscreen bool
	chromeLastActive  time.Time
	chromePointerX    float32
	chromePointerY    float32
	chromeHasPointer  bool
	toolbarHovered    bool
	lastRenderedIndex int
	hasRenderedIndex  bool
}

func (s *LightboxState) scrollState() *ui.ScrollState {
	if s.Scroll == nil {
		s.Scroll = ui.NewScrollState()
	}
	return s.Scroll
}

// LightboxCallbacks supplies optional actions triggered from the lightbox chrome.
type LightboxCallbacks struct {
	OnClose       func()
	OnSelect      func(index int)
	OnCopy        func(index int) bool
	OnReveal      func(index int)
	OnOpenURL     func(index int)
	OnRequestLoad func(index int)
	OnRemove      func(index int)
}

// ResetView restores fit-to-viewport zoom, clears pan/scroll state, and resets transient video UI state.
func (s *LightboxState) ResetView() {
	if s == nil {
		return
	}
	s.Zoom = 1.0
	s.FitMode = true
	s.FitScale = 0
	s.scrollState().ScrollTo(0, 0)
	s.VideoFillMode = false
	s.panDragging = false
	s.panMoved = false
	s.chromeLastActive = time.Time{}
	s.chromeHasPointer = false
	s.toolbarHovered = false
	s.Video.ResetTransient()
}

func clampLightboxZoom(z, minZoom float32) float32 {
	if minZoom <= 0 || minZoom > lightboxMinZoom {
		minZoom = lightboxMinZoom
	}
	if z < minZoom {
		return minZoom
	}
	if z > lightboxMaxZoom {
		return lightboxMaxZoom
	}
	return z
}

func effectiveMinZoom(fitScale float32) float32 {
	if fitScale > 0 && fitScale < lightboxMinZoom {
		return fitScale
	}
	return lightboxMinZoom
}

func lightboxRevealLabel() string {
	if theme.IsMacOS() {
		return theme.Tr("在访达中显示", "Reveal in Finder")
	}
	return theme.Tr("在文件管理器中显示", "Reveal in File Manager")
}

// lightboxTitlebarClearance returns the height of the hidden-titlebar window
// controls band (macOS traffic lights, Windows/Linux caption buttons), or 0
// in fullscreen and natively framed windows.
func lightboxTitlebarClearance(tb ui.TitleBar) float32 {
	clearance := max(tb.Bottom, tb.Height)
	if clearance <= 0 && (tb.Left > 0 || tb.Right > 0) {
		clearance = theme.HeightControl
	}
	return clearance
}

func lightboxToolbarTopGap(clearance float32) float32 {
	if clearance > 0 {
		return theme.Space6
	}
	return theme.Space12
}

// RenderLightbox renders a full-window Ocean Paper attachment and image lightbox overlay.
func RenderLightbox(id string, st *LightboxState, items []LightboxItem, cb LightboxCallbacks) {
	c := ui.Current()
	if st == nil || !st.Open || len(items) == 0 {
		return
	}
	if id == "" {
		id = "lightbox"
	}
	if st.Index < 0 {
		st.Index = 0
	} else if st.Index >= len(items) {
		st.Index = len(items) - 1
	}
	if st.Zoom <= 0 {
		st.Zoom = 1.0
	}

	pal := theme.Ocean()
	item := items[st.Index]
	displayName := item.Name
	if displayName == "" {
		displayName = theme.Tr("未命名附件", "Untitled attachment")
	}
	multi := len(items) > 1
	itemCanZoom := func(it LightboxItem) bool {
		if it.Loading || it.Unavailable || it.IsVideo {
			return false
		}
		return (it.IsImage && it.Image != nil) || (it.IsAnimation && it.Video != nil)
	}
	itemHasActiveVideo := func(it LightboxItem) bool {
		return it.IsVideo && it.Video != nil && !it.Loading && !it.Unavailable
	}
	itemHasVideoPoster := func(it LightboxItem) bool {
		return it.IsVideo && it.Video == nil && it.Image != nil && !it.Unavailable
	}
	canZoom := itemCanZoom(item)
	activeVideo := itemHasActiveVideo(item)
	videoPosterPreview := itemHasVideoPoster(item)

	closeLightbox := func() {
		if item.Video != nil {
			st.Video.EndPlayerBoost(item.Video)
		}
		if st.enteredFullscreen {
			st.enteredFullscreen = false
			if isWindowFullscreen() {
				setWindowFullscreen(false)
			}
		}
		st.Open = false
		if cb.OnClose != nil {
			cb.OnClose()
		}
	}

	toggleWindowFullscreen := func() {
		if !hasWindowFullscreen() {
			return
		}
		if isWindowFullscreen() {
			st.enteredFullscreen = false
			setWindowFullscreen(false)
		} else {
			st.enteredFullscreen = true
			setWindowFullscreen(true)
		}
	}

	selectItem := func(idx int) {
		if idx < 0 || idx >= len(items) || idx == st.Index {
			return
		}
		if item.IsVideo && item.Video != nil {
			st.Video.EndPlayerBoost(item.Video)
			item.Video.Pause()
		}
		st.Index = idx
		st.ResetView()
		st.CopiedUntil = time.Time{}
		if cb.OnSelect != nil {
			cb.OnSelect(idx)
		}
	}

	scrollSt := st.scrollState()
	panStage := func(dx, dy float32) {
		nx := min(max(scrollSt.X()+dx, 0), max(scrollSt.MaxX(), 0))
		ny := min(max(scrollSt.Y()+dy, 0), max(scrollSt.MaxY(), 0))
		scrollSt.ScrollTo(nx, ny)
	}

	stepZoom := func(factor float32) {
		minZ := effectiveMinZoom(st.FitScale)
		base := st.Zoom
		if st.FitMode && st.FitScale > 0 {
			base = st.FitScale
		}
		next := clampLightboxZoom(base*factor, minZ)
		if factor < 1 && next <= minZ+0.001 && st.FitScale > 0 && st.FitScale <= lightboxMinZoom {
			st.FitMode = true
			st.Zoom = 1.0
			scrollSt.ScrollTo(0, 0)
			Invalidate()
			return
		}
		st.Zoom = next
		st.FitMode = false
		Invalidate()
	}

	setActualZoom := func() {
		st.FitMode = false
		st.Zoom = 1.0
		scrollSt.ScrollTo(0, 0)
		Invalidate()
	}

	setFitZoom := func() {
		st.FitMode = true
		st.Zoom = 1.0
		scrollSt.ScrollTo(0, 0)
		st.panDragging = false
		st.panMoved = false
		Invalidate()
	}

	ui.Overlay(func() {
		loadVideoIcons()
		immersiveMedia := activeVideo || canZoom || videoPosterPreview
		scrimColor := pal.LightboxScrim()
		if immersiveMedia {
			scrimColor = pal.LightboxStageBG()
		}
		scrim := ui.Box().Key(id+"-scrim").
			Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), style.Background(scrimColor), ScrimFadeTransition())
		Probe(scrim, id+"-scrim")

		layer := ui.Column().Key(id+"-layer").
			Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), lightboxLayerTransition()).
			Modal().TabStop(false).FocusRing(false).Role(ui.RoleDialog).Label(displayName)
		ApplyUIFontFeatures(layer)
		Probe(layer, id)

		indexChanged := !st.hasRenderedIndex || st.lastRenderedIndex != st.Index
		st.hasRenderedIndex = true
		st.lastRenderedIndex = st.Index

		now := c.Now()
		wakeChrome := func() {
			st.chromeLastActive = time.Now()
			InvalidateContext(c)
		}
		if st.chromeLastActive.IsZero() || indexChanged {
			st.chromeLastActive = now
		}
		layer.OnPointerMove(func(px, py float32) {
			if !st.chromeHasPointer || math.Abs(float64(px-st.chromePointerX)) > 1.0 || math.Abs(float64(py-st.chromePointerY)) > 1.0 {
				st.chromePointerX = px
				st.chromePointerY = py
				st.chromeHasPointer = true
				wakeChrome()
			}
		})

		// Keyboard shortcuts on the modal overlay.
		layer.OverlayShortcut(0, ui.KeyEscape, func() {
			if st.enteredFullscreen && isWindowFullscreen() {
				st.enteredFullscreen = false
				setWindowFullscreen(false)
				wakeChrome()
				return
			}
			closeLightbox()
			InvalidateContext(c)
		})
		if multi {
			prevNav := func() {
				selectItem((st.Index - 1 + len(items)) % len(items))
				wakeChrome()
			}
			nextNav := func() {
				selectItem((st.Index + 1) % len(items))
				wakeChrome()
			}
			layer.OverlayShortcut(ui.Cmd, ui.KeyLeft, prevNav)
			layer.OverlayShortcut(0, ui.KeyPageUp, prevNav)
			layer.OverlayShortcut(0, ui.KeyBracketLeft, prevNav)
			layer.OverlayShortcut(ui.Cmd, ui.KeyRight, nextNav)
			layer.OverlayShortcut(0, ui.KeyPageDown, nextNav)
			layer.OverlayShortcut(0, ui.KeyBracketRight, nextNav)
		}

		if activeVideo {
			if !st.Video.menuOpen {
				var onF func()
				if hasWindowFullscreen() {
					onF = func() {
						wakeChrome()
						toggleWindowFullscreen()
					}
				}
				handleVideoShortcuts(&layer, &layer, item.Video, &st.Video, true, onF, nil, nil)
			}
		} else {
			if hasWindowFullscreen() {
				layer.OverlayShortcut(0, ui.KeyF, func() {
					toggleWindowFullscreen()
					wakeChrome()
				})
			}
			layer.OverlayShortcut(0, ui.KeyLeft, func() {
				if canZoom && !st.FitMode && scrollSt.MaxX() > 0.5 {
					panStage(-lightboxPanStep, 0)
				} else if multi {
					selectItem((st.Index - 1 + len(items)) % len(items))
					InvalidateContext(c)
				}
			})
			layer.OverlayShortcut(0, ui.KeyRight, func() {
				if canZoom && !st.FitMode && scrollSt.MaxX() > 0.5 {
					panStage(lightboxPanStep, 0)
				} else if multi {
					selectItem((st.Index + 1) % len(items))
					InvalidateContext(c)
				}
			})
			layer.OverlayShortcut(0, ui.KeyUp, func() {
				if canZoom && !st.FitMode && scrollSt.MaxY() > 0.5 {
					panStage(0, -lightboxPanStep)
				} else if multi {
					selectItem((st.Index - 1 + len(items)) % len(items))
					InvalidateContext(c)
				}
			})
			layer.OverlayShortcut(0, ui.KeyDown, func() {
				if canZoom && !st.FitMode && scrollSt.MaxY() > 0.5 {
					panStage(0, lightboxPanStep)
				} else if multi {
					selectItem((st.Index + 1) % len(items))
					InvalidateContext(c)
				}
			})
			if item.IsAnimation && item.Video != nil {
				vid := item.Video
				toggleAnim := func() {
					st.Video.TogglePlayPause(uiVideoTarget{p: vid}, time.Now())
					InvalidateContext(c)
				}
				layer.OnShortcut(0, ui.KeySpace, toggleAnim)
				layer.OverlayShortcut(0, ui.KeySpace, toggleAnim)
			}
		}

		if canZoom {
			zoomIn := func() { stepZoom(lightboxZoomStep) }
			zoomOut := func() { stepZoom(1.0 / lightboxZoomStep) }
			layer.OverlayShortcut(0, ui.KeyEqual, zoomIn)
			layer.OverlayShortcut(ui.Shift, ui.KeyEqual, zoomIn)
			layer.OverlayShortcut(ui.Cmd, ui.KeyEqual, zoomIn)
			layer.OverlayShortcut(ui.Cmd|ui.Shift, ui.KeyEqual, zoomIn)
			layer.OverlayShortcut(0, ui.KeyMinus, zoomOut)
			layer.OverlayShortcut(ui.Cmd, ui.KeyMinus, zoomOut)
			layer.OverlayShortcut(0, ui.Key0, setFitZoom)
			layer.OverlayShortcut(ui.Cmd, ui.Key0, setFitZoom)
			layer.OverlayShortcut(0, ui.Key1, setActualZoom)
		}
		if cb.OnCopy != nil && (canZoom || item.TextPreview != "" || item.OpenURL != "") {
			layer.OverlayShortcut(ui.Cmd, ui.KeyC, func() {
				if cb.OnCopy(st.Index) {
					st.CopiedUntil = time.Now().Add(1500 * time.Millisecond)
					ScheduleInvalidate(1505 * time.Millisecond)
					InvalidateContext(c)
				}
			})
		}

		chromeHidden := false
		if activeVideo && item.Video.Playing() &&
			!st.Video.Scrubbing && !st.Video.VolScrubbing && !st.Video.SpeedMenuOpen &&
			!st.Video.DockHovered && !st.toolbarHovered {
			idle := now.Sub(st.chromeLastActive)
			if idle >= lightboxChromeIdleHide {
				chromeHidden = true
			} else {
				ScheduleInvalidate(lightboxChromeIdleHide - idle + 20*time.Millisecond)
			}
		}

		vpWinW, vpWinH := WindowSize(c)
		tb := TitleBar()
		titleClearance := lightboxTitlebarClearance(tb)
		toolbarTopGap := lightboxToolbarTopGap(titleClearance)
		isWinFS := isWindowFullscreen()
		canWinFS := hasWindowFullscreen()
		glassMode := theme.GlassShellEnabled()

		var (
			titleStripEl   ui.Element
			toolbarEl      ui.Element
			stageEl        ui.Element
			contentEl      ui.Element
			prevBtn        ui.Element
			nextBtn        ui.Element
			filmstripEl    ui.Element
			stageW         float32
			stageH         float32
			stagePadX      = theme.LightboxStagePad
			stagePadTop    = theme.LightboxStagePad
			stagePadBottom = theme.LightboxStagePad
			drawW          float32
			drawH          float32
		)

		headerH := max(titleClearance, theme.LightboxToolbarHeight)
		if glassMode && immersiveMedia {
			headerH = max(titleClearance, theme.GlassCapsuleHeight+2*theme.GlassShellPad)
		}
		filmstripBandH := theme.LightboxFilmstripThumb + theme.Space6*2 + theme.Space2 + theme.Space12
		if immersiveMedia {
			if activeVideo {
				stagePadX = 0
				stagePadTop = 0
				stagePadBottom = 0
			} else {
				stagePadX = theme.Space12
				stagePadTop = theme.Space12
				stagePadBottom = theme.Space12
				if !chromeHidden {
					stagePadTop = headerH + theme.Space12
					if multi {
						stagePadBottom = filmstripBandH + theme.Space12
					}
				}
			}
		} else if multi {
			stagePadX = theme.LightboxStagePad + theme.HeightLarge
		}

		renderTopChrome := func() {
			darkChrome := immersiveMedia
			if darkChrome && chromeHidden {
				// Keep the hidden titlebar band draggable while controls are auto-hidden.
				if titleClearance > 0 {
					// TODO(mygo 1.0): .Height(titleClearance) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(tb.Right) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					titleStripEl = ui.Row().Key(id+"-titlebar-strip").
						Style(style.Width(style.Fill), style.Height(titleClearance), style.NoShrink(true), style.Padding(0, tb.Right, 0, tb.Left))
					titleStripEl.Children(func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).DragWindow()
					})
				}
				return
			}

			toolbarBG := pal.Menu
			titleFG := pal.Text
			mutedFG := pal.TextSecondary
			countBG := pal.Hover
			if darkChrome {
				toolbarBG = pal.LightboxChromeBG()
				titleFG = pal.LightboxChromeFG()
				mutedFG = pal.LightboxChromeMutedFG()
				countBG = pal.LightboxChromeHover()
			}

			toolbarH, actionGap := headerH, theme.Space6
			if glassMode && darkChrome {
				toolbarH, actionGap = theme.GlassCapsuleHeight, theme.Space2
			}

			renderLeftItems := func() {
				closeBtn := renderLightboxToolbarIcon(id+"-close", icons.Close, theme.Tr("关闭", "Close"), "esc", theme.IconButtonBox, theme.IconAction, darkChrome, false, false, false)
				closeBtn.OnClick(func() {
					closeLightbox()
				})

				leadIcon := icons.Note
				if item.IsVideo {
					leadIcon = icons.Video
				} else if item.IsImage || item.IsAnimation {
					leadIcon = icons.Image
				}
				leadColors := pal.DuoIconColors(mutedFG)
				if darkChrome {
					leadColors = pal.MonoIconColors(mutedFG)
				}
				icons.Draw(leadIcon, theme.IconAction, leadColors)

				// TODO(mygo 1.0): .TextColor(titleFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(displayName).
					Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
						theme.WeightControl)), style.TextColor(titleFG), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).TruncateMiddle()

				if tags := lightboxMetaTags(item); len(tags) > 0 {
					renderLightboxMetaTags(tags, glassMode, mutedFG, countBG)
				}

				if multi {
					countText := fmt.Sprintf("%d / %d", st.Index+1, len(items))
					countRad := theme.RadiusSM
					if glassMode {
						countRad = theme.RadiusPill
					}
					countEl := ui.Row().Key(id+"-count").
						Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space6, 0, theme.Space6), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(countRad), style.Background(countBG))
					countEl.Children(func() {
						ui.Text(countText).
							Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
								theme.WeightMono)), style.TextColor(mutedFG), style.SingleLine(true))
					})
					Probe(countEl, id+"-count")
				}
			}

			renderRightItems := func() {
				itemKey := item.ID
				if itemKey == "" {
					itemKey = fmt.Sprintf("idx-%d", st.Index)
				}
				if canZoom {
					minZ := effectiveMinZoom(st.FitScale)
					effectiveZoom := clampLightboxZoom(st.Zoom, minZ)
					if st.FitMode {
						if st.FitScale > 0 {
							effectiveZoom = st.FitScale
						} else if item.ImageW > 0 && item.ImageH > 0 && vpWinW > 0 && vpWinH > 0 {
							estAvailW := max(vpWinW-2*stagePadX, 1)
							estAvailH := max(vpWinH-stagePadTop-stagePadBottom, 1)
							effectiveZoom = min(float32(1.0), min(estAvailW/float32(item.ImageW), estAvailH/float32(item.ImageH)))
							minZ = effectiveMinZoom(effectiveZoom)
						} else {
							effectiveZoom = 1.0
						}
					}
					pctText := fmt.Sprintf("%d%%", int(math.Round(float64(effectiveZoom*100))))

					zoomBG := pal.Card
					zoomBorder := pal.BtnBorder
					if darkChrome {
						zoomBG = pal.LightboxChromeHover()
						zoomBorder = pal.LightboxChromeBorder()
					}
					zoomCluster := ui.Row().Key(id+"-zoom").
						Style(style.Align(style.Center), style.Gap(theme.Space2))
					zoomButtonH := theme.HeightMicro
					if glassMode {
						zoomButtonH = theme.GlassCapsuleBtnSize
						zoomCluster.Style(style.Height(theme.GlassCapsuleBtnSize))
					} else {
						zoomCluster.Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space4, 0, theme.Space4),
							style.Radius(theme.RadiusMD), style.Background(zoomBG), style.BorderWidth(1), style.BorderColor(zoomBorder))
					}
					Probe(zoomCluster, id+"-zoom")

					zoomCluster.Children(func() {
						outBtn := renderLightboxToolbarIcon(id+"-zoom-out", icons.TbMinus, theme.Tr("缩小", "Zoom Out"), "-", zoomButtonH, theme.IconInline, darkChrome, false, false, effectiveZoom <= minZ+0.001)
						outBtn.OnClick(func() {
							stepZoom(1.0 / lightboxZoomStep)
						})

						pctRad := theme.RadiusXS
						if glassMode {
							pctRad = theme.RadiusPill
						}
						pctBtn := ui.ButtonBase().Key(id+"-zoom-pct").
							Style(style.Height(zoomButtonH), style.Padding(0, theme.Space6, 0, theme.Space6), style.Align(style.Center), style.Justify(style.Center), style.Radius(pctRad), style.Cursor(style.CursorPointer)).Label(pctText)
						if glassMode {
							styleLightboxToolbarButton(pctBtn, pal, darkChrome, false, false)
						} else if darkChrome {
							pctBtn.Style(style.Hover(style.Background(pal.LightboxChromeHover())))
						} else {
							pctBtn.Style(style.Hover(style.Background(pal.Hover)))
						}
						RichTooltip(pctBtn, TooltipSpec{
							Placement: TooltipBelow,
							Rows: []TooltipRow{{
								Trigger:  theme.Tr("切换 100% / 适应窗口", "Toggle 100% / Fit"),
								Shortcut: "1",
							}},
						})
						pctBtn.Children(func() {
							ApplyUIFontFeatures(
								ui.Text(pctText).
									Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
										theme.WeightControl)), style.TextColor(titleFG), style.SingleLine(true)),
								"tnum",
							)
						})
						Probe(pctBtn, id+"-zoom-pct")
						pctBtn.OnClick(func() {
							if st.FitMode {
								setActualZoom()
							} else {
								setFitZoom()
							}
						})

						inBtn := renderLightboxToolbarIcon(id+"-zoom-in", icons.TbPlus, theme.Tr("放大", "Zoom In"), "=", zoomButtonH, theme.IconInline, darkChrome, false, false, effectiveZoom >= lightboxMaxZoom-0.001)
						inBtn.OnClick(func() {
							stepZoom(lightboxZoomStep)
						})

						fitLabel := theme.Tr("适应", "Fit")
						fitHovSig := ui.NewSignal(false)
						fitPrsSig := ui.NewSignal(false)
						fitRad, fitPadX := theme.RadiusXS, theme.Space6
						if glassMode {
							fitRad, fitPadX = theme.RadiusPill, theme.Space10
						}
						fitBtn := ui.ButtonBase().Key(id+"-zoom-fit").
							Style(style.Height(zoomButtonH), style.Padding(0, fitPadX, 0, fitPadX), style.Align(style.Center), style.Justify(style.Center), style.Radius(fitRad), style.BorderWidth(1), style.BorderColor(style.Transparent), style.Cursor(style.CursorPointer)).Label(fitLabel)
						fitBtn.OnHover(func(in bool) { fitHovSig.Set(in) })
						fitBtn.OnPress(func(down bool) { fitPrsSig.Set(down) })
						if glassMode {
							styleLightboxToolbarButton(fitBtn, pal, darkChrome, st.FitMode, false)
						} else if st.FitMode {
							if darkChrome {
								fitBtn.Style(style.Background(pal.LightboxChromeActive()), style.BorderWidth(1), style.BorderColor(pal.LightboxChromeBorder()))
							} else {
								fitBtn.Style(style.Background(pal.Selected), style.BorderWidth(1), style.BorderColor(pal.SelectedBorder))
							}
						} else if darkChrome {
							fitBtn.Style(style.Hover(style.Background(pal.LightboxChromeHover())))
						} else {
							fitBtn.Style(style.Hover(style.Background(pal.Hover)))
						}
						RichTooltip(fitBtn, TooltipSpec{
							Placement: TooltipBelow,
							Rows: []TooltipRow{{
								Trigger:  theme.Tr("适应窗口", "Fit to Window"),
								Shortcut: "0",
							}},
						})
						fitBtn.Children(func() {
							ui.Text(fitLabel).
								Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
									theme.WeightControl)), style.TextColor(func() style.Color {
									if glassMode && !st.FitMode && !fitHovSig.Get() && !fitPrsSig.Get() {
										return mutedFG
									}
									return titleFG
								}), style.SingleLine(true))
						})
						Probe(fitBtn, id+"-zoom-fit")
						fitBtn.OnClick(func() {
							setFitZoom()
						})
					})
					if glassMode {
						divCol := pal.Hairline
						if darkChrome {
							divCol = pal.LightboxChromeBorder()
						}
						ui.Box().Style(style.Width(1), style.Height(14), style.NoShrink(true), style.Margin(0, theme.Space2, 0, theme.Space2), style.Background(divCol))
					}
				}

				isImageItem := !item.IsVideo && (item.IsImage || item.IsAnimation)
				canCopy := canZoom || item.TextPreview != "" || item.OpenURL != ""
				if cb.OnCopy != nil && canCopy {
					copiedActive := !st.CopiedUntil.IsZero() && now.Before(st.CopiedUntil)
					if copiedActive {
						if rem := st.CopiedUntil.Sub(now); rem > 0 {
							ScheduleInvalidate(rem + 5*time.Millisecond)
						}
					}
					copyIcon := icons.Copy
					copyTip := theme.Tr("复制", "Copy")
					if item.IsVideo && item.OpenURL != "" {
						copyTip = theme.Tr("复制链接", "Copy Link")
					}
					if copiedActive {
						copyIcon = icons.Check
						copyTip = theme.Tr("已复制", "Copied")
					}
					copyShortcut := ""
					if canZoom || item.OpenURL != "" {
						copyShortcut = "cmd-c"
					}
					copyBtn := renderLightboxToolbarIcon(id+"-copy-"+itemKey, copyIcon, copyTip, copyShortcut, theme.IconButtonBox, theme.IconAction, darkChrome, copiedActive, false, item.Unavailable || item.Loading)
					Probe(copyBtn, id+"-copy")
					copyBtn.OnClick(func() {
						if cb.OnCopy(st.Index) {
							st.CopiedUntil = time.Now().Add(1500 * time.Millisecond)
							ScheduleInvalidate(1505 * time.Millisecond)
							InvalidateContext(c)
						}
					})
				}

				if !isImageItem && cb.OnOpenURL != nil && item.OpenURL != "" {
					openBtn := renderLightboxToolbarIcon(id+"-open-url-"+itemKey, icons.LinkOpen, theme.Tr("在浏览器中打开", "Open in Browser"), "", theme.IconButtonBox, theme.IconAction, darkChrome, false, false, false)
					Probe(openBtn, id+"-open-url")
					openBtn.OnClick(func() {
						cb.OnOpenURL(st.Index)
					})
				}

				if cb.OnReveal != nil && !item.Unavailable {
					revBtn := renderLightboxToolbarIcon(id+"-reveal-"+itemKey, icons.FolderReveal, lightboxRevealLabel(), "", theme.IconButtonBox, theme.IconAction, darkChrome, false, false, false)
					Probe(revBtn, id+"-reveal")
					revBtn.OnClick(func() {
						cb.OnReveal(st.Index)
					})
				}

				if canWinFS && !activeVideo && !isImageItem {
					fsGlyph := svgVidExpand
					fsTip := theme.Tr("系统全屏", "System Fullscreen")
					if isWinFS {
						fsGlyph = svgVidExitExpand
						fsTip = theme.Tr("退出全屏", "Exit Fullscreen")
					}
					fsBtn := renderLightboxToolbarSVG(id+"-fullscreen", fsGlyph, fsTip, "F", darkChrome, isWinFS)
					Probe(fsBtn, id+"-fullscreen")
					fsBtn.OnClick(func() {
						wakeChrome()
						toggleWindowFullscreen()
					})
				}

				// Contextual keyboard/mouse shortcuts help button.
				helpBtn := renderLightboxToolbarIcon(id+"-help", icons.HelpCircle, "", "", theme.IconButtonBox, theme.IconAction, darkChrome, false, false, false)
				if glassMode {
					helpBtn.Label(theme.Tr("快捷键", "Shortcuts"))
				}
				if activeVideo {
					rows := []lightboxShortcutRow{
						{Label: theme.Tr("播放 / 暂停", "Play / Pause"), Keys: []string{theme.Tr("空格", "Space")}},
						{Label: theme.Tr("后退 / 快进 5 秒", "Seek ±5s"), Keys: []string{"←", "→"}},
						{Label: theme.Tr("3x 倍速播放", "Hold for 3x"), Keys: []string{theme.Tr("按住 →", "Hold →"), theme.Tr("右键", "Right-click")}},
						{Label: theme.Tr("调节音量", "Volume"), Keys: []string{"↑", "↓"}},
						{Label: theme.Tr("静音 / 循环", "Mute / Loop"), Keys: []string{"M", "R"}},
						{Label: theme.Tr("调节倍速", "Speed"), Keys: []string{"<", ">"}},
					}
					if canWinFS {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("系统全屏", "Fullscreen"),
							Keys:  []string{"F", theme.Tr("双击", "Double-click")},
						})
					}
					if multi {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("切换媒体", "Switch media"),
							Keys:  []string{FormatShortcutDisplay("cmd-left"), FormatShortcutDisplay("cmd-right")},
						})
					}
					rows = append(rows, lightboxShortcutRow{
						Label: theme.Tr("关闭预览", "Close"),
						Keys:  []string{"Esc"},
					})
					renderLightboxShortcutTooltip(helpBtn, theme.Tr("视频快捷键", "Video Shortcuts"), rows, darkChrome)
				} else if canZoom {
					rows := []lightboxShortcutRow{
						{Label: theme.Tr("切换 100% / 适应窗口", "Toggle 100% / Fit"), Keys: []string{theme.Tr("点击图片", "Click")}},
						{Label: theme.Tr("平移大图", "Pan image"), Keys: []string{theme.Tr("拖拽", "Drag")}},
						{Label: theme.Tr("缩放与复位", "Zoom & reset"), Keys: []string{"+", "-", "0", "1"}},
					}
					if multi {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("平移或切换", "Pan or switch"),
							Keys:  []string{"←", "→"},
						})
					} else {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("方向平移", "Pan zoomed"),
							Keys:  []string{"←", "→", "↑", "↓"},
						})
					}
					if item.IsAnimation && item.Video != nil {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("播放 / 暂停", "Play / Pause"),
							Keys:  []string{theme.Tr("空格", "Space")},
						})
					}
					if canWinFS {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("系统全屏", "Fullscreen"),
							Keys:  []string{"F"},
						})
					}
					rows = append(rows, lightboxShortcutRow{
						Label: theme.Tr("关闭预览", "Close"),
						Keys:  []string{"Esc"},
					})
					renderLightboxShortcutTooltip(helpBtn, theme.Tr("预览快捷键", "Viewer Shortcuts"), rows, darkChrome)
				} else {
					var rows []lightboxShortcutRow
					if multi {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("切换附件", "Switch item"),
							Keys:  []string{"←", "→"},
						})
					}
					if canWinFS {
						rows = append(rows, lightboxShortcutRow{
							Label: theme.Tr("系统全屏", "Fullscreen"),
							Keys:  []string{"F"},
						})
					}
					rows = append(rows, lightboxShortcutRow{
						Label: theme.Tr("关闭预览", "Close"),
						Keys:  []string{"Esc"},
					})
					renderLightboxShortcutTooltip(helpBtn, theme.Tr("预览快捷键", "Viewer Shortcuts"), rows, darkChrome)
				}

				if item.CanRemove && cb.OnRemove != nil {
					remBtn := renderLightboxToolbarIcon(id+"-remove-"+itemKey, icons.Trash, theme.Tr("移除附件", "Remove Attachment"), "", theme.IconButtonBox, theme.IconAction, darkChrome, false, true, false)
					Probe(remBtn, id+"-remove")
					remBtn.OnClick(func() {
						cb.OnRemove(st.Index)
					})
				}
			}

			renderToolbarContent := func() {
				// Left: close + icon + filename + meta + index counter.
				// TODO(mygo 1.0): .Height(toolbarH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				leftRow := ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(toolbarH), style.Align(style.Center), style.Gap(theme.Space8))
				if darkChrome && titleClearance > 0 {
					leftRow.DragWindow()
				}
				leftRow.Children(renderLeftItems)

				// Right: zoom cluster (image only) + copy + open + reveal + fullscreen (non-video) + help + remove.
				ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(actionGap)).Children(renderRightItems)
			}

			if darkChrome && glassMode {
				padL := tb.Left + theme.GlassShellPad
				padR := tb.Right + theme.GlassShellPad
				toolbarEl = ui.Row().Key(id+"-toolbar").Style(style.Width(style.Fill), style.Height(headerH), style.NoShrink(true), style.Padding(0, padR, 0, padL), style.Gap(theme.Space8), style.Align(style.Center), lightboxChromeTransition())
				Probe(toolbarEl, id+"-toolbar")
				toolbarEl.Children(func() {
					leftCapsule := ui.Row().Key(id+"-toolbar-left").Style(style.Height(toolbarH), style.Shrink(1), style.MinWidth(0), style.Padding(0, theme.Space12, 0, theme.Space4), style.Gap(theme.Space8), style.Align(style.Center))
					FloatingSurface(leftCapsule, FloatingMediaToolbar)
					Probe(leftCapsule, id+"-toolbar-left")
					leftCapsule.OnHover(func(in bool) { st.toolbarHovered = in })
					leftCapsule.Children(renderLeftItems)

					ui.Box().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(headerH)).DragWindow()

					rightCapsule := ui.Row().Key(id+"-toolbar-right").Style(style.Height(toolbarH), style.NoShrink(true), style.Padding(0, theme.Space4, 0, theme.Space4), style.Gap(actionGap), style.Align(style.Center))
					FloatingSurface(rightCapsule, FloatingMediaToolbar)
					Probe(rightCapsule, id+"-toolbar-right")
					rightCapsule.OnHover(func(in bool) { st.toolbarHovered = in })
					rightCapsule.Children(renderRightItems)
				})
			} else if darkChrome {
				padL := max(tb.Left+theme.Space12, theme.Space16)
				padR := max(tb.Right+theme.Space12, theme.Space16)
				toolbarEl = ui.Row().Key(id+"-toolbar").
					Style(style.Width(style.Fill), style.Height(headerH), style.NoShrink(true), style.Padding(0, padR, 0, padL), style.Gap(theme.Space12), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Background(toolbarBG), lightboxChromeTransition())
				Probe(toolbarEl, id+"-toolbar")
				toolbarEl.OnHover(func(in bool) { st.toolbarHovered = in })
				toolbarEl.Children(renderToolbarContent)
			} else {
				padL := max(tb.Left+theme.Space12, theme.Space16)
				padR := max(tb.Right+theme.Space12, theme.Space16)
				leftDragW := max(padL-tb.Left, 0)
				rightDragW := max(padR-tb.Right, 0)
				titleStripEl = ui.Row().Key(id+"-toolbar-band").
					Style(style.Width(style.Fill), style.Padding(toolbarTopGap, tb.Right, 0, tb.Left), style.NoShrink(true), style.Align(style.Center))
				titleStripEl.Children(func() {
					if leftDragW > 0 {
						ui.Box().Style(style.Width(leftDragW), style.Height(headerH), style.NoShrink(true)).DragWindow()
					}
					toolbarEl = ui.Row().Key(id+"-toolbar").
						Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(headerH), style.Padding(0, theme.Space12, 0, theme.Space12), style.Gap(theme.Space12), style.Align(style.Center), style.Justify(style.SpaceBetween), ModalSpringTransition())
					FloatingSurface(toolbarEl, FloatingLightboxCard)
					Probe(toolbarEl, id+"-toolbar")
					toolbarEl.OnHover(func(in bool) { st.toolbarHovered = in })
					toolbarEl.Children(renderToolbarContent)
					if rightDragW > 0 {
						ui.Box().Style(style.Width(rightDragW), style.Height(headerH), style.NoShrink(true)).DragWindow()
					}
				})
			}
		}

		renderFilmstrip := func() {
			if !multi || chromeHidden {
				return
			}
			thumbBG := pal.AISurface().MediaFrameBG
			thumbBorder := pal.Hairline
			if immersiveMedia {
				thumbBG = pal.LightboxStageBG()
				thumbBorder = pal.LightboxChromeBorder()
			}
			kind := FloatingLightboxCard
			if glassMode {
				thumbBG = pal.Glass(false).ControlBG
				if immersiveMedia {
					kind = FloatingMediaChrome
					thumbBG = pal.LightboxKeycapBG()
				}
			}
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, theme.Space16, theme.Space12, theme.Space16), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				filmstripEl = ui.Row().Key(id+"-filmstrip").
					Style(style.MaxWidth(max(vpWinW-2*theme.Space16, 1)), style.Padding(theme.Space6), ModalSpringTransition())
				if !glassMode && immersiveMedia {
					filmstripEl.Style(style.Radius(theme.RadiusXL), style.Background(pal.LightboxChromeBG()), style.BorderWidth(1), style.BorderColor(thumbBorder))
					Elevate(filmstripEl, theme.ElevationDialog)
				} else {
					FloatingSurface(filmstripEl, kind)
				}
				Probe(filmstripEl, id+"-filmstrip")
				filmstripEl.OnHover(func(in bool) { st.toolbarHovered = in })

				filmstripEl.Children(func() {
					stripScroll := ScrollHorizontal().Key(id + "-filmstrip-scroll").Style(style.Shrink(1), style.MinWidth(0))
					stripScroll.Children(func() {
						ui.Row().Style(style.Gap(theme.Space6), style.Align(style.Center)).Children(func() {
							const filmstripHalfWindow = 20
							startIdx := max(0, st.Index-filmstripHalfWindow)
							endIdx := min(len(items), st.Index+filmstripHalfWindow+1)
							for i := startIdx; i < endIdx; i++ {
								it := items[i]
								idx := i
								isSelected := idx == st.Index
								thumbID := fmt.Sprintf("%s-thumb-%d", id, idx)
								thumbLabel := it.Name
								if thumbLabel == "" {
									thumbLabel = fmt.Sprintf("#%d", idx+1)
								}

								borderW := float32(1)
								borderCol := thumbBorder
								if isSelected {
									borderW = 2
									borderCol = pal.Accent
								}
								hoverBorderCol := pal.TextSecondary
								if immersiveMedia {
									hoverBorderCol = pal.LightboxChromeFG()
								}
								thumbRad := theme.RadiusMD
								if glassMode {
									thumbRad = theme.RadiusSlab - theme.Space6
									if theme.GlassUsesOpaqueSurface(c.Preferences()) {
										borderW = theme.GlassAccessibleBorderWidth
										borderCol = pal.GlassOutlineOn(thumbBG)
										if isSelected {
											borderCol = pal.Accent
										}
									}
								}
								thumbAttrs := []style.Attr{
									style.Width(theme.LightboxFilmstripThumb), style.Height(theme.LightboxFilmstripThumb),
									style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
									style.Radius(thumbRad), style.Background(thumbBG),
									style.BorderWidth(borderW), style.BorderColor(borderCol),
									style.Overflow(style.Clip), style.Cursor(style.CursorPointer),
								}
								if !isSelected {
									thumbAttrs = append(thumbAttrs, style.Hover(style.BorderColor(hoverBorderCol)))
								}
								thumb := ui.ButtonBase().Key(thumbID).
									Style(thumbAttrs...).
									Role(ui.RoleTab).AccessSelected(isSelected).Label(thumbLabel)
								if glassMode {
									applyMediaControlColors(thumb, pal, thumbBG, style.Transparent, immersiveMedia)
								}
								TactileCard(thumb, false, false, isSelected, false)

								thumbImg := it.Image
								thumb.Children(func() {
									switch {
									case it.IsImage && !it.IsAnimation && thumbImg != nil && !it.Unavailable:
										ui.Image(func() ui.ImageSource { return thumbImg }).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip))
									case it.IsVideo && thumbImg != nil && !it.Unavailable:
										ui.Image(func() ui.ImageSource { return thumbImg }).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip))
										badge := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true)
										badge.Children(func() {
											pill := ui.Box().Style(style.Width(theme.HeightMicro), style.Height(theme.HeightMicro), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Background(pal.ImageOverlayBadgeBG()))
											pill.Children(func() {
												if svgVidPlay != nil {
													ui.Icon(svgVidPlay).Style(style.Width(theme.IconMicro), style.Height(theme.IconMicro), style.TextColor(pal.ImageOverlayBadgeFG()))
												}
											})
										})
									case it.Loading:
										ui.Spinner().Style(style.FontSize(theme.IconInline), style.TextColor(pal.Accent))
									case it.IsVideo:
										if immersiveMedia {
											fg := pal.LightboxChromeMutedFG()
											if isSelected {
												fg = pal.LightboxChromeFG()
											}
											icons.Draw(icons.Video, theme.IconRow, pal.MonoIconColors(fg))
										} else {
											icons.Duo(icons.Video, theme.IconRow, isSelected)
										}
									default:
										glyph := icons.Note
										if it.IsImage || it.IsAnimation {
											glyph = icons.Image
										}
										if immersiveMedia {
											fg := pal.LightboxChromeMutedFG()
											if isSelected {
												fg = pal.LightboxChromeFG()
											}
											icons.Draw(glyph, theme.IconRow, pal.MonoIconColors(fg))
										} else {
											icons.Duo(glyph, theme.IconRow, isSelected)
										}
									}
								})
								Probe(thumb, thumbID)
								if isSelected && indexChanged {
									thumb.ScrollIntoView(ui.ScrollIntoViewOptions{})
								}
								thumb.OnClick(func() {
									selectItem(idx)
									InvalidateContext(c)
								})
							}
						})
					})
				})
			})
		}

		layer.Children(func() {
			if !immersiveMedia {
				renderTopChrome()
			}

			// Central stage + floating prev/next navigation.
			stageWrapAttrs := []style.Attr{style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.MinWidth(0), style.MinHeight(0)}
			if immersiveMedia {
				stageWrapAttrs = append(stageWrapAttrs, style.Height(style.Fill))
			}
			stageWrap := ui.Box().Key(id + "-stage-wrap").Style(stageWrapAttrs...)

			if b := stageWrap.LayoutBounds(); b.W > 0 && b.H > 0 {
				stageW, stageH = b.W, b.H
			} else if immersiveMedia {
				stageW = max(vpWinW, 1)
				stageH = max(vpWinH, 1)
			} else {
				stageW = max(vpWinW, 1)
				chromeH := toolbarTopGap + headerH + theme.Space12
				if multi {
					chromeH += theme.LightboxFilmstripThumb + theme.Space12*3 + theme.Space2
				}
				stageH = max(vpWinH-chromeH, 1)
			}

			stageWrap.Children(func() {
				stageEl = ScrollBoth(scrollSt).Key(id + "-stage-scroll").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0))
				Probe(stageEl, id+"-stage")

				stageEl.Children(func() {
					ui.Column().
						Style(style.MinWidth(stageW), style.MinHeight(stageH), style.Padding(stagePadTop, stagePadX, stagePadBottom, stagePadX), style.Align(style.Center), style.Justify(style.Center)).
						Children(func() {
							switch {
							case item.IsVideo && item.Video == nil && item.Image != nil && !item.Unavailable:
								vidKey := item.ID
								if vidKey == "" {
									vidKey = fmt.Sprintf("idx-%d", st.Index)
								}
								var onToggleFS func()
								if canWinFS {
									onToggleFS = func() {
										wakeChrome()
										toggleWindowFullscreen()
									}
								}
								var onRequestPlay func()
								if cb.OnRequestLoad != nil {
									idxCopy := st.Index
									onRequestPlay = func() {
										st.Video.PendingPlay = true
										cb.OnRequestLoad(idxCopy)
									}
								}
								bottomInset := float32(0)
								if multi {
									bottomInset = theme.LightboxFilmstripThumb + theme.Space12*2 + theme.Space8
								}
								topInset := theme.Space16
								if !chromeHidden {
									topInset = headerH + theme.Space12
								}
								contentEl = RenderVideoPlayer(nil, &st.Video, VideoPlayerOptions{
									ID:                 id + "-video-" + vidKey,
									Label:              displayName,
									StageWidth:         max(stageW, 240),
									StageHeight:        max(stageH, 180),
									InLightbox:         true,
									FillMode:           st.VideoFillMode,
									IsFullscreen:       isWinFS,
									ChromeHidden:       chromeHidden,
									TopInset:           topInset,
									BottomInset:        bottomInset,
									Poster:             item.Image,
									PosterLoading:      item.Loading,
									OnRequestPlay:      onRequestPlay,
									OnToggleFullscreen: onToggleFS,
									OnToggleFill: func() {
										st.VideoFillMode = !st.VideoFillMode
										InvalidateContext(c)
									},
									OnInteract: wakeChrome,
								})

							case item.Loading:
								msg := theme.Tr("正在加载预览…", "Loading preview…")
								if item.IsVideo {
									msg = theme.Tr("正在加载视频…", "Loading video…")
								}
								contentEl = renderLightboxStatusCard(id+"-card", pal, displayName, lightboxMetaTags(item),
									msg, true, item.IsImage || item.IsAnimation, item.IsVideo, nil)

							case item.Unavailable || (item.IsImage && !item.IsAnimation && item.Image == nil) || (item.IsAnimation && item.Video == nil):
								msg := theme.Tr("附件文件不可用或已被移动", "Attachment is unavailable or was moved")
								if item.IsVideo {
									msg = theme.Tr("视频无法播放", "Video unavailable")
								} else if item.IsImage || item.IsAnimation {
									msg = theme.Tr("图片无法加载", "Image unavailable")
								}
								var onOpen func()
								if cb.OnOpenURL != nil && item.OpenURL != "" {
									idxCopy := st.Index
									onOpen = func() { cb.OnOpenURL(idxCopy) }
								}
								contentEl = renderLightboxStatusCard(id+"-card", pal, displayName, lightboxMetaTags(item),
									msg, false, item.IsImage || item.IsAnimation, item.IsVideo, onOpen)

							case item.IsVideo && item.Video == nil:
								if cb.OnRequestLoad != nil {
									cb.OnRequestLoad(st.Index)
								}
								contentEl = renderLightboxStatusCard(id+"-card", pal, displayName, lightboxMetaTags(item),
									theme.Tr("正在加载视频…", "Loading video…"), true, false, true, nil)

							case activeVideo:
								vidKey := item.ID
								if vidKey == "" {
									vidKey = fmt.Sprintf("idx-%d", st.Index)
								}
								var onToggleFS func()
								if canWinFS {
									onToggleFS = func() {
										wakeChrome()
										toggleWindowFullscreen()
									}
								}
								bottomInset := float32(0)
								if multi {
									bottomInset = theme.LightboxFilmstripThumb + theme.Space12*2 + theme.Space8
								}
								topInset := theme.Space16
								if !chromeHidden {
									topInset = headerH + theme.Space12
								}
								contentEl = RenderVideoPlayer(item.Video, &st.Video, VideoPlayerOptions{
									ID:                 id + "-video-" + vidKey,
									Label:              displayName,
									StageWidth:         max(stageW, 240),
									StageHeight:        max(stageH, 180),
									InLightbox:         true,
									FillMode:           st.VideoFillMode,
									IsFullscreen:       isWinFS,
									ChromeHidden:       chromeHidden,
									TopInset:           topInset,
									BottomInset:        bottomInset,
									Poster:             item.Image,
									CaptureKeys:        true,
									OnToggleFullscreen: onToggleFS,
									OnToggleFill: func() {
										st.VideoFillMode = !st.VideoFillMode
										InvalidateContext(c)
									},
									OnInteract: wakeChrome,
								})

							case canZoom:
								iw, ih := float32(item.ImageW), float32(item.ImageH)
								if item.IsAnimation && item.Video != nil {
									vw, vh := item.Video.Size()
									if iw <= 0 && vw > 0 {
										iw = float32(vw)
									}
									if ih <= 0 && vh > 0 {
										ih = float32(vh)
									}
								} else if iw <= 0 || ih <= 0 {
									sw, sh := ui.ImageSize(item.Image)
									if iw <= 0 {
										iw = sw
									}
									if ih <= 0 {
										ih = sh
									}
								}
								if iw <= 0 {
									iw = 320
								}
								if ih <= 0 {
									ih = 240
								}

								availW := max(stageW-2*stagePadX, 1)
								availH := max(stageH-stagePadTop-stagePadBottom, 1)
								fitScale := min(float32(1.0), min(availW/iw, availH/ih))
								if fitScale <= 0 {
									fitScale = 0.01
								}
								st.FitScale = fitScale

								minZ := effectiveMinZoom(fitScale)
								effectiveZoom := clampLightboxZoom(st.Zoom, minZ)
								if st.FitMode {
									effectiveZoom = fitScale
								} else {
									st.Zoom = effectiveZoom
								}
								drawW = max(iw*effectiveZoom, 4)
								drawH = max(ih*effectiveZoom, 4)
								if drawW > availW && drawW <= availW+1 {
									drawW = availW
								}
								if drawH > availH && drawH <= availH+1 {
									drawH = availH
								}

								overflows := drawW > availW+1 || drawH > availH+1
								cursor := style.CursorZoomIn
								if !st.FitMode {
									if overflows {
										if st.panDragging {
											cursor = style.CursorGrabbing
										} else {
											cursor = style.CursorGrab
										}
									} else {
										cursor = style.CursorZoomOut
									}
								}
								imgKey := item.ID
								if imgKey == "" {
									imgKey = fmt.Sprintf("idx-%d", st.Index)
								}
								frame := ui.ButtonBase().Key(id+"-image-"+imgKey).
									Style(style.NoShrink(true), style.Cursor(cursor)).Label(displayName)
								Probe(frame, id+"-image")
								itemImg := item.Image
								frame.Children(func() {
									if item.IsAnimation && item.Video != nil {
										ui.Video(item.Video).Style(style.Width(drawW), style.Height(drawH), style.NoShrink(true), style.Overflow(style.Clip)).Label(displayName)
									} else {
										ui.Image(func() ui.ImageSource { return itemImg }).Style(style.Width(drawW), style.Height(drawH), style.NoShrink(true), style.Overflow(style.Clip))
									}
								})
								frame.OnPointer(func(ev ui.PointerEvent) {
									if !overflows || ev.Button != 0 {
										return
									}
									switch ev.Kind {
									case ui.PointerPress:
										st.panDragging = true
										st.panMoved = false
										st.panPressX, st.panPressY = ev.Window.X, ev.Window.Y
										st.panScrollStartX, st.panScrollStartY = scrollSt.X(), scrollSt.Y()
									case ui.PointerMove:
										if !st.panDragging {
											return
										}
										dx := ev.Window.X - st.panPressX
										dy := ev.Window.Y - st.panPressY
										if math.Abs(float64(dx)) > 2 || math.Abs(float64(dy)) > 2 {
											st.panMoved = true
											nx := min(max(st.panScrollStartX-dx, 0), max(scrollSt.MaxX(), 0))
											ny := min(max(st.panScrollStartY-dy, 0), max(scrollSt.MaxY(), 0))
											scrollSt.ScrollTo(nx, ny)
										}
									case ui.PointerRelease, ui.PointerCancel:
										st.panDragging = false
									}
								})
								frame.OnClick(func() {
									if st.panMoved {
										st.panMoved = false
									} else {
										if st.FitMode {
											st.FitMode = false
											if math.Abs(float64(fitScale-1.0)) < 0.05 {
												st.Zoom = 2.0
											} else {
												st.Zoom = 1.0
											}
										} else {
											st.FitMode = true
											st.Zoom = 1.0
										}
										scrollSt.ScrollTo(0, 0)
										InvalidateContext(c)
									}
								})
								contentEl = frame

							default:
								contentEl = renderLightboxFileCard(id, st, item, cb, pal, displayName, stageW-2*stagePadX, stageH-stagePadTop-stagePadBottom)
							}
						})
				})

				if multi && !chromeHidden {
					navSize := theme.HeightLarge
					navTop := max(stagePadTop+max(stageH-stagePadTop-stagePadBottom-navSize, 0)*0.5, theme.Space8)
					prevShortcut := "←"
					nextShortcut := "→"
					if activeVideo {
						prevShortcut = "cmd-left"
						nextShortcut = "cmd-right"
					}

					prevBtn = renderLightboxNavButton(id+"-prev", icons.ChevronLeft, navSize, theme.Tr("上一个", "Previous"), prevShortcut, immersiveMedia).
						Style(style.Position(style.Absolute), style.Left(theme.Space16), style.Top(navTop), lightboxChromeTransition())
					if !glassMode {
						Elevate(prevBtn, theme.ElevationDialog)
					}
					prevBtn.OnHover(func(in bool) { st.toolbarHovered = in })
					prevBtn.OnClick(func() {
						selectItem((st.Index - 1 + len(items)) % len(items))
						InvalidateContext(c)
					})

					nextBtn = renderLightboxNavButton(id+"-next", icons.ChevronRight, navSize, theme.Tr("下一个", "Next"), nextShortcut, immersiveMedia).
						Style(style.Position(style.Absolute), style.Right(theme.Space16), style.Top(navTop), lightboxChromeTransition())
					if !glassMode {
						Elevate(nextBtn, theme.ElevationDialog)
					}
					nextBtn.OnHover(func(in bool) { st.toolbarHovered = in })
					nextBtn.OnClick(func() {
						selectItem((st.Index + 1) % len(items))
						InvalidateContext(c)
					})
				}
			})

			if immersiveMedia {
				ui.Column().Key(id+"-floating-top").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0)).Children(func() {
					renderTopChrome()
				})
				if multi && !chromeHidden {
					ui.Column().Key(id+"-floating-bottom").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), lightboxChromeTransition()).Children(func() {
						renderFilmstrip()
					})
				}
			} else {
				renderFilmstrip()
			}
		})

		// Close lightbox when clicking the backdrop outside interactive chrome and content.
		// Using a flag cleared on child presses keeps clicks on toolbar/content/nav/filmstrip open.
		interactivePressed := false
		markInteractive := func(el ui.Element) {
			if el.Valid() {
				el.OnPressInside(func() { interactivePressed = true })
			}
		}
		markInteractive(titleStripEl)
		markInteractive(toolbarEl)
		markInteractive(contentEl)
		markInteractive(prevBtn)
		markInteractive(nextBtn)
		markInteractive(filmstripEl)
		onBackdropPress := func() {
			if interactivePressed {
				interactivePressed = false
				return
			}
			closeLightbox()
			InvalidateContext(c)
		}
		scrim.OnPressInside(onBackdropPress)
		layer.OnPressInside(onBackdropPress)
	})
}

func lightboxLayerTransition() style.Attr {
	if testing.Testing() {
		return style.Attr{}
	}
	return style.Of(
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{
			Colors:       true,
			Opacity:      true,
			Animation:    ui.Animation{Duration: 140 * time.Millisecond, Ease: motionEase},
			ExitDuration: 110 * time.Millisecond,
		}),
	)
}

func lightboxChromeTransition() style.Attr {
	if testing.Testing() {
		return style.Attr{}
	}
	return style.Of(
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{
			Opacity:      true,
			Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: motionEase},
			ExitDuration: 140 * time.Millisecond,
		}),
	)
}

func renderLightboxToolbarIcon(

	id string,
	icon icons.Icon,
	tooltip string,
	shortcut string,
	size float32,
	iconSize float32,
	dark bool,
	active bool,
	danger bool,
	disabled bool,
) ui.Element {
	if !dark {
		return IconButton(icon, IconButtonOptions{
			ID:       id,
			Variant:  IconChrome,
			Size:     size,
			IconSize: iconSize,
			Tooltip:  tooltip,
			Shortcut: shortcut,
			Active:   active,
			Danger:   danger,
			Disabled: disabled,
		})
	}
	pal := theme.Ocean()
	glassMode := theme.GlassShellEnabled()
	if glassMode {
		size = theme.GlassCapsuleBtnSize
		if iconSize <= 0 || iconSize == theme.IconAction {
			iconSize = theme.IconChrome
		}
	}
	hovSig := ui.NewSignal(false)
	prsSig := ui.NewSignal(false)
	btnAttrs := []style.Attr{style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM)}
	if !disabled {
		btnAttrs = append(btnAttrs, style.Cursor(style.CursorPointer))
	}
	if glassMode {
		btnAttrs = append(btnAttrs, style.Shrink(0))
	}
	btn := ui.ButtonBase().Key(id).Style(btnAttrs...).Label(tooltip)
	btn.OnHover(func(in bool) { hovSig.Set(in) })
	btn.OnPress(func(down bool) { prsSig.Set(down) })
	resolveColors := func(hov, prs bool) (bg, fg style.Color) {
		bg, fg = style.Transparent, pal.LightboxChromeMutedFG()
		switch {
		case disabled:
			fg = pal.LightboxChromeMutedFG().Alpha(0.42)
		case danger:
			if hov || prs {
				bg = pal.Danger.Alpha(0.18)
				fg = pal.Danger
				if glassMode {
					fg = theme.OceanDark.MenuDangerFG
				}
			}
		case active || prs:
			bg = pal.LightboxChromeActive()
			fg = pal.LightboxChromeFG()
		case hov:
			bg = pal.LightboxChromeHover()
			fg = pal.LightboxChromeFG()
		}
		return bg, fg
	}
	if glassMode {
		btn.Disabled(disabled).DimDisabled(false)
		styleLightboxToolbarButton(btn, pal, true, active, danger)
	} else {
		btn.Style(style.Background(func() style.Color {
			bg, _ := resolveColors(hovSig.Get(), prsSig.Get())
			return bg
		}), ui.Animate(&ui.Transition{Animation: FadeColor}))
	}
	if tooltip != "" {
		if shortcut != "" {
			RichTooltip(btn, TooltipSpec{
				Placement: TooltipBelow,
				Rows:      []TooltipRow{{Trigger: tooltip, Shortcut: shortcut}},
			})
		} else {
			Tooltip(btn, tooltip)
		}
	}
	btn.Children(func() {
		ui.Dynamic(func() {
			_, fg := resolveColors(hovSig.Get(), prsSig.Get())
			icons.Draw(icon, iconSize, pal.MonoIconColors(fg))
		})
	})
	return btn
}

type lightboxShortcutRow struct {
	Label string
	Keys  []string
}

func renderLightboxShortcutTooltip(anchor ui.Element, title string, rows []lightboxShortcutRow, darkChrome bool) {
	c := ui.Current()
	if title == "" && len(rows) == 0 {
		return
	}
	var a11y []string
	if title != "" {
		a11y = append(a11y, title)
	}
	for _, r := range rows {
		if r.Label != "" {
			if len(r.Keys) > 0 {
				a11y = append(a11y, r.Label+": "+strings.Join(r.Keys, " "))
			} else {
				a11y = append(a11y, r.Label)
			}
		}
	}
	desc := strings.Join(a11y, " · ")

	pal := tooltipPalette()
	glassMode := theme.GlassShellEnabled()
	ui.TooltipBase(anchor, desc, func(tip ui.Element) {
		width, height := WindowSize(c)
		maxW := float32(360)
		minW := float32(272)
		if width > 2*theme.Space12 {
			maxW = min(maxW, width-2*theme.Space12)
			minW = min(minW, maxW)
		}

		padY, titleGap, rowGap := theme.Space12, theme.Space10, theme.Space8
		fullH := padY*2 + theme.LineSmall + titleGap + float32(len(rows))*(theme.HeightMicro+rowGap)
		if b := anchor.Bounds(); height > 0 && b.Y+b.H+theme.TooltipOffset+fullH > height {
			// Short window: tighten spacing so the last rows stay visible.
			padY, titleGap, rowGap = theme.Space6, theme.Space4, 0
		}

		bg := pal.TooltipBG
		border := pal.TooltipBorder
		titleFG := pal.TooltipPrimaryFG()
		labelFG := pal.TooltipSecondaryFG()
		keyBG := pal.Shell
		keyBorder := pal.BtnBorder
		keyFG := pal.TooltipPrimaryFG()
		if darkChrome {
			bg = pal.LightboxPopoverBG()
			border = pal.LightboxChromeBorder()
			titleFG = pal.LightboxChromeFG()
			labelFG = pal.LightboxChromeMutedFG()
			keyBG = pal.LightboxKeycapBG()
			keyBorder = pal.LightboxChromeBorder()
			keyFG = pal.LightboxChromeFG()
		}

		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		tip.Style(
			style.MinWidth(minW), style.MaxWidth(maxW),
			style.Padding(padY, theme.Space16),
			style.Margin(theme.TooltipOffset, 0, 0, 0),
			ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}),
		)
		ApplyUIFontFeatures(tip)

		if glassMode {
			kind := FloatingTooltip
			if darkChrome {
				kind = FloatingMediaTooltip
			} else {
				g := pal.Glass(false)
				keyBG, keyBorder = g.SegmentTrackBG, g.ControlBorder
			}
			FloatingSurface(tip, kind)
		} else {
			// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			tip.Style(style.Radius(theme.RadiusLG), style.Background(bg), style.BorderWidth(1), style.BorderColor(border), style.Overflow(style.Clip))
			if darkChrome {
				ElevateLightboxPopover(tip)
			} else {
				Elevate(tip, theme.ElevationPopover)
			}
		}

		tip.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(titleGap)).Children(func() {
				if title != "" {
					// TODO(mygo 1.0): .TextColor(titleFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).
						Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
							theme.WeightTitle)), style.TextColor(titleFG), style.SingleLine(true))
				}
				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(rowGap)).Children(func() {
					for _, r := range rows {
						row := r
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space16)).
							Children(func() {
								// TODO(mygo 1.0): .TextColor(labelFG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(row.Label).
									Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
										theme.WeightRegular)), style.TextColor(labelFG), style.SingleLine(true), style.NoShrink(true))
								if len(row.Keys) > 0 {
									ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space4), style.NoShrink(true)).Children(func() {
										for _, k := range row.Keys {
											keyLabel := k
											key := ui.Row().Style(style.Height(theme.HeightMicro), style.MinWidth(theme.HeightMicro), style.Padding(0, theme.Space6, 0, theme.Space6), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM))
											if glassMode {
												applyMediaControlColors(key, pal, keyBG, keyBorder, darkChrome)
											} else {
												key.Style(style.Background(keyBG), style.BorderWidth(1), style.BorderColor(keyBorder))
											}
											key.Children(func() {
												ShortcutLabel(keyLabel, ShortcutLabelStyle{
													FontSize:   theme.FontMeta,
													LineHeight: theme.LineMeta,
													FontWeight: theme.WeightMono,
													Color:      keyFG,
													IsShortcut: true,
												})
											})
										}
									})
								}
							})
					}
				})
			})
		})
	})
}

func renderLightboxToolbarSVG(

	id string,
	glyph *ui.SVG,
	tooltip string,
	shortcut string,
	dark bool,
	active bool,
) ui.Element {
	pal := theme.Ocean()
	glassMode := theme.GlassShellEnabled()
	size := theme.IconButtonBox
	if glassMode && dark {
		size = theme.GlassCapsuleBtnSize
	}
	hovSig := ui.NewSignal(false)
	prsSig := ui.NewSignal(false)
	btn := ui.ButtonBase().Key(id).
		Style(style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).Label(tooltip)
	btn.OnHover(func(in bool) { hovSig.Set(in) })
	btn.OnPress(func(down bool) { prsSig.Set(down) })
	resolveColors := func(hov, prs bool) (bg, fg style.Color) {
		bg, fg = style.Transparent, pal.TextSecondary
		if dark {
			fg = pal.LightboxChromeMutedFG()
			if active || prs {
				bg, fg = pal.LightboxChromeActive(), pal.LightboxChromeFG()
			} else if hov {
				bg, fg = pal.LightboxChromeHover(), pal.LightboxChromeFG()
			}
		} else {
			if active {
				bg, fg = pal.Selected, pal.Accent
			} else if prs {
				bg, fg = pal.Selected, pal.Text
			} else if hov {
				bg, fg = pal.Hover, pal.Text
			}
		}
		return bg, fg
	}
	if glassMode {
		styleLightboxToolbarButton(btn, pal, dark, active, false)
	} else {
		btn.Style(style.Background(func() style.Color {
			bg, _ := resolveColors(hovSig.Get(), prsSig.Get())
			return bg
		}), ui.Animate(&ui.Transition{Animation: FadeColor}))
	}
	if tooltip != "" {
		if shortcut != "" {
			RichTooltip(btn, TooltipSpec{
				Placement: TooltipBelow,
				Rows:      []TooltipRow{{Trigger: tooltip, Shortcut: shortcut}},
			})
		} else {
			Tooltip(btn, tooltip)
		}
	}
	btn.Children(func() {
		if glyph != nil {
			ui.Icon(glyph).Style(style.Width(theme.IconAction), style.Height(theme.IconAction), style.TextColor(func() style.Color {
				_, fg := resolveColors(hovSig.Get(), prsSig.Get())
				return fg
			}))
		}
	})
	return btn
}

func renderLightboxNavButton(

	id string,
	icon icons.Icon,
	size float32,
	tooltip string,
	shortcut string,
	dark bool,
) ui.Element {
	glassMode := theme.GlassShellEnabled()
	if !dark && !glassMode {
		return IconButton(icon, IconButtonOptions{
			ID:       id,
			Variant:  IconBordered,
			Size:     size,
			IconSize: theme.IconChrome,
			Radius:   theme.RadiusPill,
			Tooltip:  tooltip,
			Shortcut: shortcut,
		})
	}
	pal := theme.Ocean()
	btn := ui.ButtonBase().Key(id).
		Style(style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(pal.LightboxChromeBorder())).Label(tooltip)
	fg := pal.LightboxChromeFG()
	if glassMode {
		kind := FloatingMediaChrome
		if !dark {
			kind, fg = FloatingPopover, pal.Text
		}
		FloatingSurface(btn, kind).Style(
			style.Radius(theme.RadiusPill),
			style.Hover(style.BorderColor(fg.Alpha(0.35))),
			style.Pressed(style.BorderColor(fg.Alpha(0.65))),
		)
		applyMediaControlColors(btn, pal, style.Transparent, style.Transparent, dark)
	} else {
		btn.Style(
			style.Background(pal.LightboxChromeBG()),
			style.Hover(style.Background(pal.ImageOverlayBadgeHoverBG())),
			style.Pressed(style.Background(pal.LightboxChromeActive())),
			ui.Animate(&ui.Transition{Animation: FadeColor}),
		)
	}
	if tooltip != "" {
		RichTooltip(btn, TooltipSpec{
			Placement: TooltipBelow,
			Rows:      []TooltipRow{{Trigger: tooltip, Shortcut: shortcut}},
		})
	}
	btn.Children(func() {
		icons.Draw(icon, theme.IconChrome, pal.MonoIconColors(fg))
	})
	return btn
}

func styleLightboxToolbarButton(btn ui.Element, pal theme.Palette, dark, active, danger bool) {
	controlPalette := pal
	if dark {
		controlPalette = theme.OceanDark
	}
	g := controlPalette.Glass(false)
	bgRest := glassGhostBackground(g, false, false, active)
	bgHover := glassGhostBackground(g, true, false, active)
	bgPress := glassGhostBackground(g, true, true, active)
	if danger {
		bgHover = glassToneBackground(controlPalette.Danger, true, false)
		bgPress = glassToneBackground(controlPalette.Danger, true, true)
	}
	btn.Style(
		style.Radius(theme.RadiusPill),
		style.Hover(style.Background(bgHover)),
		style.Pressed(style.Background(bgPress)),
	)
	applyMediaControlColors(btn, pal, bgRest, style.Transparent, dark)
}

func applyMediaControlColors(el ui.Element, pal theme.Palette, bg, border style.Color, dark bool) {
	c := ui.Current()
	if dark {
		ground := pal.LightboxPopoverBG()
		ground.A = 255
		pal.Card, pal.Menu = ground, ground
	}
	applyGlassControlColors(el, pal, c.Preferences(), bg, border)
	glassControlFocus(el, pal, bg)
}

func lightboxMetaTags(item LightboxItem) []string {
	if len(item.MetaTags) > 0 {
		out := make([]string, 0, len(item.MetaTags))
		for _, t := range item.MetaTags {
			if s := strings.TrimSpace(t); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	if strings.TrimSpace(item.Meta) == "" {
		return nil
	}
	parts := strings.Split(item.Meta, "·")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func renderLightboxMetaTags(tags []string, glassMode bool, fg, bg style.Color) {
	if len(tags) == 0 {
		return
	}
	rad := theme.RadiusXS
	if glassMode {
		rad = theme.RadiusPill
	}
	ui.Row().Style(style.Gap(theme.Space4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		for _, tag := range tags {
			ui.Row().Style(style.Height(theme.KeycapHeight), style.Padding(0, theme.Space6, 0, theme.Space6), style.Align(style.Center), style.Justify(style.Center), style.Radius(rad), style.Background(bg), style.NoShrink(true)).Children(func() {
				ui.Text(tag).
					Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
						theme.WeightMono)), style.TextColor(fg), style.SingleLine(true), UIFontFeaturesAttr("tnum"))
			})
		}
	})
}

func renderLightboxStatusCard(

	cardID string,
	pal theme.Palette,
	name string,
	metaTags []string,
	message string,
	loading bool,
	isImage bool,
	isVideo bool,
	onOpenURL func(),
) ui.Element {
	card := ui.Column().Key(cardID).
		Style(style.Width(theme.EmptyActionWidth), style.Padding(theme.Space24, theme.Space24, theme.Space24, theme.Space24), style.Gap(theme.Space10), style.Align(style.Center), ModalSpringTransition())
	FloatingSurface(card, FloatingLightboxCard)
	Probe(card, cardID)

	card.Children(func() {
		if loading {
			SparkleLoader(theme.IconChrome, pal.Accent, pal.AccentHover)
		} else {
			glyph := icons.Note
			if isVideo {
				glyph = icons.Video
			} else if isImage {
				glyph = icons.Image
			}
			icons.Duo(glyph, theme.EmptyMascotCompactSize, false)
		}
		ui.Text(name).
			Style(style.FontSize(theme.FontTitle), style.FixedLineHeight(theme.LineTitle), style.FontWeight(style.Weight(
				theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(theme.EmptyActionWidth-theme.Space24*2)).TruncateMiddle()
		if len(metaTags) > 0 {
			ui.Row().Style(style.Gap(theme.Space6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				for _, tag := range metaTags {
					SemanticTag(TagOptions{Label: tag, Tone: TagNeutral, Mono: true, Compact: true})
				}
			})
		}
		ui.Text(message).
			Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary))
		if !loading && onOpenURL != nil {
			ic := icons.LinkOpen
			btn := ActionButton(cardID+"-open-url", theme.Tr("在浏览器中打开", "Open in Browser"), &ic, ButtonSecondary, false)
			btn.OnClick(func() {
				onOpenURL()
			})
		}
	})
	return card
}

func renderLightboxFileCard(

	id string,
	st *LightboxState,
	item LightboxItem,
	cb LightboxCallbacks,
	pal theme.Palette,
	displayName string,
	maxStageW float32,
	maxStageH float32,
) ui.Element {
	c := ui.Current()
	cardID := id + "-card"
	if item.TextPreview != "" {
		cardW := min(theme.LightboxMaxTextWidth, max(maxStageW, 1))
		cardH := min(theme.LightboxMaxTextHeight, max(maxStageH, 1))
		card := ui.Column().Key(cardID).
			Style(style.Width(cardW), style.MaxHeight(cardH), style.NoShrink(true), style.Overflow(style.Clip), ModalSpringTransition())
		FloatingSurface(card, FloatingLightboxCard)
		Probe(card, cardID)

		card.Children(func() {
			textScrollKey := fmt.Sprintf("%s-text-scroll-%d", id, st.Index)
			textScroll := Scroll().Key(textScrollKey).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
			Probe(textScroll, id+"-text-scroll")
			textScroll.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(theme.Space16, theme.Space20, theme.Space16, theme.Space20)).Children(func() {
					txt := ui.Text(item.TextPreview).
						Style(style.Width(style.Fill), style.MinWidth(0), style.Font("monospace"), style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
							theme.WeightMono)), style.TextColor(pal.Text)).
						Selectable()
					InputEditMenu(txt)
				})
			})

			if item.TextTruncated {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(pal.Hairline))
				footer := ui.Row().Style(style.Width(style.Fill), style.Padding(theme.Space8, theme.Space16, theme.Space8, theme.Space16), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween), style.NoShrink(true))
				if theme.GlassShellEnabled() {
					applyGlassControlColors(footer, pal, c.Preferences(), pal.Glass(false).SegmentTrackBG, style.Transparent)
				} else {
					footer.Style(style.Background(pal.Shell))
				}
				footer.Children(func() {
					ui.Text(theme.Tr("预览已截断，仅展示部分内容", "Preview truncated; showing partial content")).
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))

					if cb.OnReveal != nil && !item.Unavailable {
						revIc := icons.FolderReveal
						revBtn := ActionButtonWithOptions(ActionButtonOptions{
							ID:       id + "-text-reveal",
							Label:    lightboxRevealLabel(),
							Leading:  &revIc,
							Style:    ButtonGhost,
							Height:   theme.HeightMicro,
							PaddingX: theme.Space8,
						})
						revBtn.OnClick(func() {
							cb.OnReveal(st.Index)
						})
					}
				})
			}
		})
		return card
	}

	cardW := min(theme.EmptyActionWidth, max(maxStageW, 1))
	card := ui.Column().Key(cardID).
		Style(style.Width(cardW), style.NoShrink(true), style.Padding(theme.Space24, theme.Space24, theme.Space24, theme.Space24), style.Gap(theme.Space10), style.Align(style.Center), ModalSpringTransition())
	FloatingSurface(card, FloatingLightboxCard)
	Probe(card, cardID)

	card.Children(func() {
		icons.Duo(icons.Note, theme.EmptyMascotCompactSize, true)
		// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MaxWidth(max(cardW-theme.Space24*2, 1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(displayName).
			Style(style.FontSize(theme.FontTitle), style.FixedLineHeight(theme.LineTitle), style.FontWeight(style.Weight(
				theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(max(cardW-theme.Space24*2, 1))).TruncateMiddle()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tags := lightboxMetaTags(item); len(tags) > 0 {
			ui.Row().Style(style.Gap(theme.Space6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				for _, tag := range tags {
					SemanticTag(TagOptions{Label: tag, Tone: TagNeutral, Mono: true, Compact: true})
				}
			})
		}
		// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(theme.Tr("此文件暂不支持直接预览，可打开所在目录查看。", "Preview unavailable for this file type; open its folder to inspect.")).
			Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))

		if cb.OnReveal != nil && !item.Unavailable {
			ic := icons.FolderReveal
			revBtn := ActionButton(id+"-text-reveal", lightboxRevealLabel(), &ic, ButtonSecondary, false)
			revBtn.OnClick(func() {
				cb.OnReveal(st.Index)
			})
		}
	})
	return card
}
