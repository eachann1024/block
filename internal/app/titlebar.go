package app

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	"block/internal/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TabMenuState tracks open titlebar floating menus (tab context menu or page "more" menu),
// plus horizontal tab strip scroll, middle-click close, and drag-reorder state.
type TabMenuState struct {
	MenuCursor       int
	MenuCursorID     string
	MenuRevealCursor bool
	// Persistent trigger refs bound to live titlebar elements so Escape restores
	// focus without registering new refs each frame.
	MenuTrigger      *ui.Element
	BrandTrigger     ui.Element
	PageMoreTrigger  ui.Element
	PluginCtxTrigger ui.Element
	TabCtxTrigger    ui.Element
	ExtPathTrigger   ui.Element

	TabMenuOpen  bool
	TabMenuIndex int
	TabMenuPath  string
	TabMenuX     float32
	TabMenuY     float32

	ExtPathMenuOpen   bool
	ExtPathMenuPath   string
	ExtPathMenuAnchor ui.Rect
	TabListOpen       bool
	TabListAnchor     ui.Rect
	TabListTrigger    ui.Element
	tabListReveal     bool
	// tabsOverflow: the pills no longer fit the tab cell, so the strip scrolls.
	tabsOverflow bool

	PageMenuOpen   bool
	PageMenuAnchor ui.Rect

	// Brand menu (cat mark) and context menu for plugin titlebar buttons.
	BrandMenuOpen     bool
	BrandMenuAnchor   ui.Rect
	HoverPluginSlotID string
	PluginCtxOpen     bool
	PluginCtxSlotID   string
	PluginCtxAnchor   ui.Rect
	leftPluginDrop    bool
	hoverTabPath      string

	// tabCenterW is the tab cell width the pills were last sized from (-1: not laid out yet).
	tabCenterW       float32
	measuredBarW     float32
	measuredTabSlotW float32
	// plugin*: last laid-out center cell width and plugin zone, so inline plugin
	// buttons fill real free space instead of fixed window breakpoints.
	pluginCenterW    float32
	pluginZoneW      float32
	pluginInlineN    int
	pluginLimitReady bool
	// tabsNeedW is the tab cell width that shows every multi-tab title in full.
	tabsNeedW float32
	// brandHidden: the collapsed-sidebar brand mark yielded its width to the tabs.
	brandHidden     bool
	lastViewportW         float32
	revealActiveTab       bool
	tabRevealFollowup     bool
	tabRevealUntil        time.Time
	tabRevealTarget       float32
	tabStripRect          ui.Rect
	resizeSettleCancel    func()
	tabCenterSettleCancel func()
	cueElapsedSig         *ui.Signal[float32]
	cueStartAt            time.Time
	cueHoldCancel         func()

	TabScroll            *ui.ScrollState
	LastActiveTab        string
	LastTabCount         int
	DragTargetPath       string
	DragAfter            bool
	TabDragGate          blockui.DragGate
	PluginDragGate       blockui.DragGate
	PluginMoreHoverSince time.Time
	MiddleClosePath      string

	natTabsKey      string
	natActiveTab    string
	natGlassShell   bool
	natNotebookPath string
	natFileIconsLen int
	natWidths       []float32

	// Ghost slot drag-and-drop state (DrawOver preview without full-tree Invalidate).
	GhostActive     bool
	GhostIndex      int
	GhostLabel      string
	GhostExternal   bool
	GhostSourcePath string
	GhostWidth      float32
	ghostTabMids    []float32
	ghostTabRects   []ui.Rect
	ghostLastHitX   float32
	ghostHasHitX    bool
}

func (s *TabMenuState) tabScroll() *ui.ScrollState {
	if s.TabScroll == nil {
		s.TabScroll = ui.NewScrollState()
	}
	return s.TabScroll
}

func (s *TabMenuState) scheduleResizeSettle(c *ui.Context) {
	if s == nil || c == nil {
		return
	}
	if s.resizeSettleCancel != nil {
		s.resizeSettleCancel()
		s.resizeSettleCancel = nil
	}
	s.resizeSettleCancel = c.After(48*time.Millisecond, func() {
		s.resizeSettleCancel = nil
		blockui.InvalidateContext(c)
	})
}

func (s *TabMenuState) scheduleTabCenterSettle(c *ui.Context) {
	if s == nil || c == nil {
		return
	}
	if s.tabCenterSettleCancel != nil {
		s.tabCenterSettleCancel()
		s.tabCenterSettleCancel = nil
	}
	s.tabCenterSettleCancel = c.After(16*time.Millisecond, func() {
		s.tabCenterSettleCancel = nil
		blockui.InvalidateContext(c)
	})
}

func (s *TabMenuState) cueElapsedSignal(initial float32) *ui.Signal[float32] {
	if s.cueElapsedSig == nil {
		s.cueElapsedSig = ui.NewSignal(initial)
	}
	return s.cueElapsedSig
}

// ClearGhost resets all transient tab-bar ghost slot drag state.
func (s *TabMenuState) ClearGhost() {
	if s == nil {
		return
	}
	s.GhostActive = false
	s.GhostIndex = 0
	s.GhostLabel = ""
	s.GhostExternal = false
	s.GhostSourcePath = ""
	s.GhostWidth = 0
	s.ghostHasHitX = false
}

type tabDragItem struct {
	Path string
}

// NewTabMenuState returns a TabMenuState with no active keyboard menu selection.
func NewTabMenuState() *TabMenuState {
	return &TabMenuState{MenuCursor: -1, TabScroll: ui.NewScrollState()}
}

// Close dismisses any open titlebar menu.
func (s *TabMenuState) Close() bool {
	had := s.anyOpen()
	s.TabMenuOpen = false
	s.PageMenuOpen = false
	s.BrandMenuOpen = false
	s.HoverPluginSlotID = ""
	s.PluginCtxOpen = false
	s.PluginCtxSlotID = ""
	s.ExtPathMenuOpen = false
	s.ExtPathMenuPath = ""
	s.TabListOpen = false
	s.PluginMoreHoverSince = time.Time{}
	s.MenuCursor = -1
	s.MenuCursorID = ""
	s.MenuRevealCursor = false
	s.MenuTrigger = nil
	return had
}

// CloseAndRestoreFocus dismisses any open titlebar menu (e.g. via Escape) and returns
// keyboard focus to the live titlebar trigger button that opened it.
func (s *TabMenuState) CloseAndRestoreFocus() bool {
	trigger := s.MenuTrigger
	had := s.Close()
	if had && trigger != nil {
		trigger.Focus()
	}
	return had
}

func (s *TabMenuState) anyOpen() bool {
	return s.TabMenuOpen || s.PageMenuOpen || s.BrandMenuOpen || s.PluginCtxOpen || s.ExtPathMenuOpen || s.TabListOpen
}

// navigateTitlebarMenu reconciles the keyboard cursor against stable MenuItemSpec IDs
// before running NavigateMenu, so dynamic item insertions or reordering (e.g. window
// resize across breakpoints or plugin pinning) never shift Enter onto a different action.
// Tab / Shift+Tab are also consumed at the menu layer so focus cannot drift onto a
// different row button behind MenuCursor.
func navigateTitlebarMenu(card ui.Element, items []blockui.MenuItemSpec, s *TabMenuState) {
	if s == nil {
		return
	}
	card.OverlayShortcut(0, ui.KeyTab, func() {})
	card.OverlayShortcut(ui.Shift, ui.KeyTab, func() {})
	s.MenuRevealCursor = false
	// If pointer movement/scroll cleared MenuCursor to -1 since the last frame,
	// drop the remembered ID too so hover stays in control.
	if s.MenuCursor < 0 {
		s.MenuCursorID = ""
	}
	prevCursor := s.MenuCursor
	if s.MenuCursorID != "" {
		found := -1
		for i, it := range items {
			if it.ID == s.MenuCursorID && !it.Separator && !it.Disabled {
				found = i
				break
			}
		}
		s.MenuCursor = found
		if found < 0 {
			s.MenuCursorID = ""
		} else if found != prevCursor {
			s.MenuRevealCursor = true
		}
	}
	blockui.NavigateMenu(card, items, &s.MenuCursor)
	if s.MenuCursor >= 0 && s.MenuCursor < len(items) && items[s.MenuCursor].ID != "" {
		s.MenuCursorID = items[s.MenuCursor].ID
	} else {
		s.MenuCursorID = ""
	}
}

// TitlebarProps supplies current state and callbacks to RenderTitlebar.
type TitlebarProps struct {
	// DeferMenus, when set, queues the menu overlays so they are built after
	// the editor and stack above its floating toolbars.
	DeferMenus             func(fn func())
	SidebarWide            bool
	SidebarAutoHidden      bool
	SidebarWidth           float32
	InSettings             bool
	SettingsTabLabel       string
	RenderSettingsLeading  func() bool
	RenderSettingsTrailing func()
	// SettingsTrailingIsField: the right capsule is itself a search field, so hovering it stays subtle.
	SettingsTrailingIsField bool
	RenderSettingsOverlays func()
	AIImmersive            bool
	AIEnabled              bool
	AIOpen                 bool
	FeedbackOpen           bool
	HasFeedbackDraft       bool

	NotebookPath               string
	NotebookIcon               *plugins.ResolvedFileIcon
	NotebookIconPicker         bool
	NotebookIconPickerActive   bool
	OnClickNotebookIcon        func(iconRect, rowRect ui.Rect)
	OnUpdateNotebookIconBounds func(iconRect, rowRect ui.Rect)
	Tabs                       []string
	ActiveTab                  string
	TitleScrolledPast          bool
	IsDirty                    func(path string) bool
	FileIcons                  map[string]plugins.ResolvedFileIcon

	ActiveSurface   TitlebarSurfaceKind
	SourceStatus    string
	PreviewZoomPct  string
	PreviewZoomFit  bool
	SVGShowSource   bool
	HTMLShowSource  bool
	HTMLHasSource   bool
	NoteSourceView  bool
	SourceWrap      bool
	HasCopyableText bool
	CanFormatJSON   bool

	CanBack    bool
	CanForward bool

	ShortcutSidebar    string
	SidebarFloating    bool
	SidebarExpandCueAt time.Time
	ShortcutNewTab     string
	ShortcutAI         string
	ShortcutExport     string

	// Annotation summary for the titlebar send segment (thinkly-fast annotation_summary).
	AnnotDrafts       int
	AnnotGenerating   bool
	AnnotHasAny       bool
	OnSendAnnotations func()

	MenuState *TabMenuState

	// Sidebar actions shown in the left cell while the sidebar is expanded.
	SearchOpen      bool
	ShortcutSearch  string
	ShortcutNewNote string
	OnOpenSearch    func()
	NewNoteDisabled bool

	OnToggleSidebar    func()
	OnCloseSettings    func()
	OnBack             func()
	OnForward          func()
	OnSelectTab        func(path string)
	OnFocusNoteTitle   func()
	OnCloseTab         func(path string)
	OnCloseOthers      func(keepPath string)
	OnCloseRight       func(pivotPath string)
	OnCloseAll         func()
	OnReorderTab       func(srcPath, targetPath string, after bool)
	AcceptsFileDrop    bool
	OnDropNoteToTab    func(path string, insertIdx int)
	OnDropFilesToTab   func(paths []string, insertIdx int)
	OnNewNote          func()
	OnNewTab           func()
	OnToggleFeedback   func()
	OnToggleAI         func()
	OnOpenHistory      func()
	OnOpenExport       func()
	OnCopyMarkdown     func()
	OnToggleNoteSource func()
	OnCopyContent      func()
	OnFormatJSON       func()
	OnCopyImage        func()
	OnOpenExternal     func()
	OnCopyPath         func(path string)
	OnRevealPath       func(path string)
	NoteStats          func() (characters, blocks int)
	PageStats          func() []PageMenuStat
	OnPreviewZoomStep  func(factor float32)
	OnPreviewActual    func()
	OnPreviewFit       func()
	OnSelectSVGSource  func(showSource bool)
	OnSelectHTMLSource func(showSource bool)
	OnToggleSourceWrap func()
	OnOpenInBrowser    func()

	PluginButtons              []plugins.ResolvedTitlebarButton
	PinnedPluginSlots          []string
	UnpinnedPluginSlots        []string
	PluginToolbarPosition      string
	OnTogglePinPlugin          func(slotID string) bool
	OnReorderPluginButton      func(slotID, targetSlotID string, after, targetPinned bool) bool
	OnSetPluginToolbarPosition func(pos string) bool
	OnPluginButton             func(plugins.ResolvedTitlebarButton)
	PluginPageMenu             []plugins.ResolvedMenuItem
	OnPluginMenuItem           func(plugins.ResolvedMenuItem)
	PluginTabMenu              []plugins.ResolvedMenuItem
	OnPluginTabMenu            func(item plugins.ResolvedMenuItem, path string)

	// Brand mark: version shown in its tooltip and menu, plus the update hint it carries.
	AppVersion        string
	HasUpdate         bool
	UpdateChecking    bool
	UpdateTooltip     string
	UpdateMenuLabel   string
	UpdateHint        string
	Update            updater.Snapshot
	OnOpenUpdater     func()
	OnInstallUpdate   func()
	OnOpenPluginStore func()
	OnOpenAbout       func()
}

func noteDisplayTitle(p string, isDir bool) string {
	if p == "" {
		return ""
	}
	if !isDir && isDraftTabPath(p) {
		return theme.Tr("未命名", "Untitled")
	}
	base := filepath.Base(p)
	if !isDir {
		return files.DisplayName(base)
	}
	return base
}

func localizeSettingsTabLabel(tab string) string {
	switch tab {
	case "ai":
		return theme.Tr("AI Agent", "AI Agent")
	case "appearance":
		return theme.Tr("外观与字体", "Appearance & Fonts")
	case "folders":
		return theme.Tr("文件夹", "Folders")
	case "shortcuts":
		return theme.Tr("快捷键", "Shortcuts")
	default:
		return tab
	}
}

// RenderTitlebar renders the 36px T3-inspired floating-shell title bar
// plus any anchored tab context menu or page "More" menu.
func RenderTitlebar(p TitlebarProps) {
	c := ui.Current()
	pal := theme.Ocean()
	tb := blockui.TitleBar()
	leftLead := float32(10)
	if blockui.MacTrafficLightClear() {
		leftLead = max(80, tb.Left+12)
	}

	hideMark := false
	if p.SidebarWide {
		// A narrowed sidebar keeps its edge-aligned controls intact; the brand mark yields first.
		need := leftLead + theme.ChromeBoxSize + brandMarkGap + blockui.AppMarkButtonWidth + 6
		if !p.InSettings {
			need += 26*2 + 2
		}
		hideMark = p.SidebarWidth < min(need, SidebarDefaultW)
	} else if !p.AIImmersive {
		hideMark = !titlebarBrandFits(p)
	}

	leftW := leftLead + theme.ChromeBoxSize + 6
	if !hideMark {
		leftW += brandMarkGap + blockui.AppMarkButtonWidth
	}
	if p.AIImmersive {
		leftW = leftLead
	} else if p.SidebarWide {
		minLeftW := SidebarMinW
		if p.InSettings {
			minLeftW = theme.SettingsSidebarMinWidth
		}
		leftW = max(p.SidebarWidth, minLeftW)
	}
	vpW, _ := blockui.WindowSize(c)
	availW := titlebarAvailableWidth(vpW, leftW, tb.Right)
	viewportResized := false
	if m := p.MenuState; m != nil && vpW > 0 {
		if m.lastViewportW > 0 && vpW != m.lastViewportW {
			viewportResized = true
			if vpW < m.lastViewportW {
				m.revealActiveTab = true
			}
			// Debounce a single post-layout settle frame so updated button anchors and centerW settle without flooding resize.
			m.scheduleResizeSettle(c)
		}
		m.lastViewportW = vpW
	}

	bar := ui.Row().Key("titlebar").Style(style.Width(style.Fill), style.Height(TitlebarHeight), style.NoShrink(true), style.Align(style.Center))

	bar.Children(func() {
		// 1. Left cell: traffic-light clearance, fixed sidebar toggle, brand wordmark, and Back/Forward.
		left := ui.Row().Key("titlebar-left").Style(style.Height(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Padding(0, 6, 0, leftLead)).DragWindow()
		if p.AIImmersive {
			left.Style(style.Width(leftW))
		} else if p.SidebarWide {
			left.Style(style.MinWidth(leftW))
		}
		if !p.InSettings && !p.AIImmersive && p.OnSetPluginToolbarPosition != nil {
			left.OnDragOver(func(dragged pluginButtonDragItem, over bool) {
				if p.MenuState != nil {
					next := over && dragged.SlotID != ""
					if p.MenuState.leftPluginDrop != next {
						p.MenuState.leftPluginDrop = next
						left.Repaint()
					}
				}
			})
			left.OnDrop(func(dropped pluginButtonDragItem, _ ui.Point) {
				if p.MenuState != nil {
					p.MenuState.leftPluginDrop = false
				}
				if dropped.SlotID != "" {
					if dropped.FromTray && p.OnReorderPluginButton != nil {
						p.OnReorderPluginButton(dropped.SlotID, "", true, true)
					}
					p.OnSetPluginToolbarPosition(model.PluginToolbarLeftRail)
				}
				blockui.Invalidate()
			})
			accent := pal.Accent
			left.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				if p.MenuState != nil && p.MenuState.leftPluginDrop {
					pt.Fill(ui.Rect{X: r.X + r.W - 2, Y: r.Y + 6, W: 2, H: max(r.H-12, 12)}, accent, 1)
				}
			})
		}
		left.Children(func() {
			if p.AIImmersive {
				return
			}
			renderSidebarToggleButton(p)

			if !hideMark {
				renderBrandMark(p, brandMarkGap, true)
			} else if p.HasUpdate {
				renderHiddenMarkUpdateButton(p, brandMarkGap)
			}
			if p.SidebarWide {
				ui.Spacer()

				if !p.InSettings {
					ui.Row().Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
						backBtn := blockui.IconButton(icons.ArrowLeft, blockui.IconButtonOptions{
							ID:          "nav-back",
							Size:        26,
							IconSize:    16,
							Tooltip:     theme.Tr("后退", "Back"),
							Shortcut:    blockui.FormatShortcutDisplay("cmd-["),
							Disabled:    !p.CanBack,
							ChromeHover: true,
						})
						if p.CanBack && p.OnBack != nil {
							backBtn.OnClick(func() { p.OnBack() })
						}
						fwdBtn := blockui.IconButton(icons.ArrowRight, blockui.IconButtonOptions{
							ID:          "nav-forward",
							Size:        26,
							IconSize:    16,
							Tooltip:     theme.Tr("前进", "Forward"),
							Shortcut:    blockui.FormatShortcutDisplay("cmd-]"),
							Disabled:    !p.CanForward,
							ChromeHover: true,
						})
						if p.CanForward && p.OnForward != nil {
							fwdBtn.OnClick(func() { p.OnForward() })
						}
					})
				}
			}
			if !p.InSettings && p.PluginToolbarPosition == model.PluginToolbarLeftRail {
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					renderPluginTitlebarButtons(p, true, false, availW)
				})
			}
		})

		// 2. Center cell: settings breadcrumb, empty notebook title, single-tab breadcrumb, or multi-tab strip.
		center := ui.Row().Key("titlebar-tabs").Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Align(style.Center), style.Gap(4), style.Padding(0, 4, 0, 4), style.Overflow(style.Clip))
		centerW := center.Bounds().W
		if p.MenuState != nil {
			p.MenuState.pluginCenterW = centerW
		}
		ghostActive := handleTitlebarTabDrop(p, center)
		if ghostActive {
			center.Style(style.Radius(theme.RadiusMD), style.BorderWidth(1), style.BorderColor(pal.Accent.Alpha(0.45)), style.Background(pal.Accent.Alpha(0.06)))
		}
		center.Children(func() {
			if p.InSettings {
				if p.RenderSettingsLeading != nil && p.RenderSettingsLeading() {
					return
				}
				crumb := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(4), style.Padding(0, 6, 0, 6)).DragWindow()
				crumb.Children(func() {
					ui.Text(theme.Tr("设置", "Settings")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
					ui.Text("/").Style(style.FontSize(theme.FontBody), style.TextColor(pal.Placeholder), style.SingleLine(true), style.NoShrink(true))
					ui.Text(localizeSettingsTabLabel(p.SettingsTabLabel)).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightRegular)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
				return
			}
			if len(p.Tabs) == 0 {
				if ghostActive && p.MenuState != nil {
					renderTabGhostPill(p, p.MenuState)
					ui.Box().Style(style.Grow(1), style.MinWidth(16), style.Height(style.Fill)).DragWindow()
					return
				}
				dragGap := float32(7)
				if p.NotebookPath != "" && p.NotebookIconPicker && p.OnClickNotebookIcon != nil {
					dragGap = 5
				}
				drag := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(dragGap), style.Padding(0, 6, 0, 6)).DragWindow()
				drag.Children(func() {
					if p.NotebookPath != "" {
						nbTitle := noteDisplayTitle(p.NotebookPath, true)
						renderTitlebarNotebookIcon(p, nbTitle, drag)
						ui.Text(nbTitle).Style(style.FontSize(theme.FontBody), style.LineHeight(20.0/theme.FontBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					} else {
						ui.Text("Block").Style(style.FontSize(theme.FontBody), style.LineHeight(20.0/theme.FontBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					}
				})
				return
			}

			multi := len(p.Tabs) > 1
			renderTabStrip(p, centerW, availW, viewportResized)

			if multi {
				newTabBtn := blockui.IconButton(icons.Plus, blockui.IconButtonOptions{
					ID:          "tab-new",
					Size:        theme.ChromeBoxSize,
					IconSize:    16,
					Tooltip:     theme.Tr("新建标签页", "New Tab"),
					Shortcut:    blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewTab, "cmd-t")),
					ChromeHover: true,
				})
				newTabBtn.OnClick(func() {
					if p.OnNewTab != nil {
						p.OnNewTab()
					} else if p.OnNewNote != nil {
						p.OnNewNote()
					}
				})
				renderTabListButton(p)
			}

			ui.Box().Style(style.Grow(1), style.MinWidth(16), style.Height(style.Fill)).DragWindow()
		})

		// 3. Right tail: Settings plugin/store controls + close button (when docked sidebar's
		// "返回" is hidden), or contextual file tools + Feedback + AI Panel + Page More pill.
		if p.InSettings {
			pad := float32(titlebarActionTrailing)
			if !theme.IsMacOS() {
				pad = 0
				if tb.Right > 0 {
					pad = tb.Right + 8
				}
			}
			ui.Row().Style(style.Height(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Gap(theme.Space8), style.Padding(0, pad, 0, 0)).Children(func() {
				if p.RenderSettingsTrailing != nil {
					p.RenderSettingsTrailing()
				}
				renderTitlebarUpdate(p)
				if !p.SidebarWide {
					closeBtn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{
						ID:          "settings-back",
						Label:       theme.Tr("关闭设置", "Close Settings"),
						Tooltip:     theme.Tr("关闭设置", "Close Settings"),
						ChromeHover: true,
					})
					if p.OnCloseSettings != nil {
						closeBtn.OnClick(func() { p.OnCloseSettings() })
					}
				}
			})
		} else if !p.AIImmersive {
			renderTitlebarTail(p, tb.Right, availW)
		}
	})

	if p.DeferMenus != nil {
		p.DeferMenus(func() { renderTitlebarMenus(p, availW) })
		return
	}
	renderTitlebarMenus(p, availW)
}

// RenderGlassSidebarHeader draws the top 52px row inside the floating glass
// sidebar slab (center-aligned at Y=34 with traffic lights and floating capsules).
func RenderGlassSidebarHeader(p TitlebarProps) {
	tb := blockui.TitleBar()
	leftLead := theme.Space8
	if blockui.MacTrafficLightClear() {
		// Sidebar slab sits 8px inside the window shell; tb.Left is in window coordinates.
		leftLead = max(float32(72), tb.Left-theme.GlassShellPad+theme.Space4)
	}
	actionsW := theme.GlassCapsuleBtnSize
	if !p.InSettings {
		actionsW = theme.GlassCapsuleBtnSize*3 + theme.Space2*2
	}
	markW := blockui.AppMarkButtonWidth
	if p.MenuState != nil && p.MenuState.BrandMenuAnchor.W > 0 {
		markW = p.MenuState.BrandMenuAnchor.W
	}
	// Mark and icon buttons already carry internal horizontal padding, so a 2px
	// clearance keeps the logo visible whenever there is room for it.
	padR := theme.Space6
	need := leftLead + markW + theme.Space2 + actionsW + padR
	hideMark := p.SidebarWidth < need
	updateNeed := leftLead + theme.GlassCapsuleBtnSize + theme.Space2 + actionsW + padR
	showHiddenUpdate := hideMark && p.HasUpdate && p.SidebarWidth >= updateNeed
	hdr := ui.Row().Key("titlebar-left").Style(style.Width(style.Fill), style.Height(theme.GlassTitlebarHeight), style.NoShrink(true), style.Padding(0, padR, 0, leftLead), style.Align(style.Center)).DragWindow()
	hdr.Children(func() {
		if !hideMark {
			renderBrandMark(p, 0, p.SidebarWide)
		} else if showHiddenUpdate {
			renderHiddenMarkUpdateButton(p, 0)
		}
		ui.Spacer()
		ui.Row().Key("sidebar-top-actions").Style(style.Gap(theme.Space2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			if !p.InSettings {
				searchBtn := blockui.IconButton(icons.FindSearch, blockui.IconButtonOptions{
					ID:          "search-button",
					Size:        theme.GlassCapsuleBtnSize,
					IconSize:    theme.IconChrome,
					Radius:      theme.RadiusPill,
					Tooltip:     theme.Tr("搜索", "Search"),
					Shortcut:    blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutSearch, "cmd-k")),
					Active:      p.SearchOpen,
					ChromeHover: true,
				})
				if p.OnOpenSearch != nil {
					searchBtn.OnClick(func() { p.OnOpenSearch() })
				}
				newBtn := blockui.IconButton(icons.Plus, blockui.IconButtonOptions{
					ID:          "new-note",
					Size:        theme.GlassCapsuleBtnSize,
					IconSize:    theme.IconChrome,
					Radius:      theme.RadiusPill,
					Tooltip:     theme.Tr("新建页面", "New Page"),
					Shortcut:    blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewNote, "cmd-n")),
					Disabled:    p.NewNoteDisabled,
					ChromeHover: true,
				})
				if !p.NewNoteDisabled && p.OnNewNote != nil {
					newBtn.OnClick(func() { p.OnNewNote() })
				}
			}
			renderSidebarToggleButton(p)
		})
	})
}

// RenderGlassTitlebarOverlay draws the Scheme C floating Liquid Glass capsules
// hovering at the top of the solid paper card (navigation capsule, tab/breadcrumb
// capsule, and right action capsule) while leaving empty space draggable.
func RenderGlassTitlebarOverlay(p TitlebarProps) {
	c := ui.Current()
	pal := theme.Ocean()
	tb := blockui.TitleBar()
	vpW, _ := blockui.WindowSize(c)

	leftLead := theme.GlassShellPad
	if !p.SidebarWide && blockui.MacTrafficLightClear() {
		leftLead = max(float32(76), tb.Left-theme.GlassShellPad+theme.Space8)
	}
	rightLead := theme.GlassShellPad
	if blockui.WindowControlsDrawn() {
		// tb.Right is in window coordinates and this row sits inside the card,
		// GlassShellPad in: the conversion and the capsule gap cancel out.
		rightLead = tb.Right
	} else if !theme.IsMacOS() && tb.Right > 0 {
		rightLead = tb.Right + theme.Space8
	}

	leftW := leftLead
	if p.SidebarWide {
		leftW = p.SidebarWidth + theme.GlassShellPad
	}
	viewportResized := false
	if m := p.MenuState; m != nil && vpW > 0 {
		if m.lastViewportW > 0 && vpW != m.lastViewportW {
			viewportResized = true
			if vpW < m.lastViewportW {
				m.revealActiveTab = true
			}
			m.scheduleResizeSettle(c)
		}
		m.lastViewportW = vpW
	}

	bar := ui.Row().Key("titlebar").Style(style.Position(style.Absolute), style.Left(leftLead), style.Top(theme.GlassShellPad), style.Right(rightLead), style.Height(theme.GlassCapsuleHeight), style.Gap(theme.GlassShellPad), style.Align(style.Center), style.ZIndex(5)).DragWindow()
	// The paper column fixes this row's width independently of the capsules.
	availW := float32(0)
	if p.MenuState != nil && p.MenuState.measuredBarW > 0 {
		availW = p.MenuState.measuredBarW
	}
	if availW <= 0 && vpW > 0 {
		availW = max(vpW-leftW-rightLead-2*theme.GlassShellPad, 1)
	}
	bar.Draw(func(_ *ui.Painter, r ui.Rect) {
		if p.MenuState != nil && r.W > 0 {
			diff := r.W - p.MenuState.measuredBarW
			if diff > 0.5 || diff < -0.5 {
				p.MenuState.measuredBarW = r.W
				blockui.Invalidate()
			}
		}
	})
	compact := isTightTitlebar(availW)

	bar.Children(func() {
		// 1. Left glass capsule: expand sidebar (when collapsed) + Back/Forward nav + optional left-rail plugins.
		showExpand := !p.SidebarWide && !p.AIImmersive
		showNav := !p.InSettings && !p.AIImmersive
		leftPluginsEnabled := !p.InSettings && !p.AIImmersive && p.PluginToolbarPosition == model.PluginToolbarLeftRail
		hasLeftPlugins := false
		if leftPluginsEnabled {
			leftInline, _, _ := splitPluginTitlebarButtons(p, vpW, availW)
			hasLeftPlugins = len(leftInline) > 0
		}
		if showExpand || showNav || hasLeftPlugins {
			leftCap := blockui.GlassToolbarCapsuleSurface(
				ui.Row().Key("glass-cap-nav").Style(style.NoShrink(true), style.Padding(0, theme.Space4, 0, theme.Space4), style.Gap(theme.Space2), style.Align(style.Center)),
			)
			if !p.InSettings && !p.AIImmersive && p.OnSetPluginToolbarPosition != nil {
				leftCap.OnDragOver(func(dragged pluginButtonDragItem, over bool) {
					if p.MenuState != nil {
						next := over && dragged.SlotID != ""
						if p.MenuState.leftPluginDrop != next {
							p.MenuState.leftPluginDrop = next
							leftCap.Repaint()
						}
					}
				})
				leftCap.OnDrop(func(dropped pluginButtonDragItem, _ ui.Point) {
					if p.MenuState != nil {
						p.MenuState.leftPluginDrop = false
					}
					if dropped.SlotID != "" {
						if dropped.FromTray && p.OnReorderPluginButton != nil {
							p.OnReorderPluginButton(dropped.SlotID, "", true, true)
						}
						p.OnSetPluginToolbarPosition(model.PluginToolbarLeftRail)
					}
					blockui.Invalidate()
				})
				accent := pal.Accent
				leftCap.DrawOver(func(pt *ui.Painter, r ui.Rect) {
					if p.MenuState != nil && p.MenuState.leftPluginDrop {
						pt.Fill(ui.Rect{X: r.X + r.W - 2, Y: r.Y + 6, W: 2, H: max(r.H-12, 12)}, accent, 1)
					}
				})
			}
			leftCap.Children(func() {
				if showExpand {
					navProps := p
					if compact {
						navProps.SidebarExpandCueAt = time.Time{}
					}
					renderSidebarToggleButton(navProps)
					if !p.InSettings && !compact && titlebarBrandFits(p) {
						renderBrandMark(p, brandMarkGap, true)
					} else if p.HasUpdate && !compact {
						renderHiddenMarkUpdateButton(p, brandMarkGap)
					}
				}
				if showNav {
					backBtn := blockui.IconButton(icons.ArrowLeft, blockui.IconButtonOptions{
						ID:          "nav-back",
						Size:        theme.GlassCapsuleBtnSize,
						IconSize:    theme.IconChrome,
						Radius:      theme.RadiusPill,
						Tooltip:     theme.Tr("后退", "Back"),
						Shortcut:    blockui.FormatShortcutDisplay("cmd-["),
						Disabled:    !p.CanBack,
						ChromeHover: true,
					})
					if p.CanBack && p.OnBack != nil {
						backBtn.OnClick(func() { p.OnBack() })
					}
					fwdBtn := blockui.IconButton(icons.ArrowRight, blockui.IconButtonOptions{
						ID:          "nav-forward",
						Size:        theme.GlassCapsuleBtnSize,
						IconSize:    theme.IconChrome,
						Radius:      theme.RadiusPill,
						Tooltip:     theme.Tr("前进", "Forward"),
						Shortcut:    blockui.FormatShortcutDisplay("cmd-]"),
						Disabled:    !p.CanForward,
						ChromeHover: true,
					})
					if p.CanForward && p.OnForward != nil {
						fwdBtn.OnClick(func() { p.OnForward() })
					}
				}
				if leftPluginsEnabled {
					renderPluginTitlebarButtons(p, showExpand || showNav, false, availW)
				}
			})
		}

		// 2. Center glass capsule: tab strip / single note title / settings breadcrumb.
		// A zero basis gives the tab slot the room left after the fixed rails.
		// Its width stays independent of the pills it contains.
		tabSlot := ui.Row().Key("titlebar-tabs-slot").Style(style.Basis(0), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(style.Fill), style.Align(style.Center)).DragWindow()
		centerW := float32(0)
		if p.MenuState != nil {
			centerW = p.MenuState.measuredTabSlotW
			p.MenuState.pluginCenterW = centerW
		}
		tabSlot.Draw(func(_ *ui.Painter, r ui.Rect) {
			if p.MenuState != nil && r.W > 0 {
				diff := r.W - p.MenuState.measuredTabSlotW
				if diff > 0.5 || diff < -0.5 {
					p.MenuState.measuredTabSlotW = r.W
					p.MenuState.pluginCenterW = r.W
					blockui.Invalidate()
				}
			}
		})
		ghostActive := handleTitlebarTabDrop(p, tabSlot)
		tabSlot.Children(func() {
			centerCap := blockui.GlassToolbarCapsuleSurface(
				ui.Row().Key("titlebar-tabs").Style(style.Shrink(1), style.MinWidth(0), style.Padding(0, theme.Space4, 0, theme.Space4), style.Gap(theme.Space2), style.Align(style.Center), style.Overflow(style.Clip)),
			)
			if ghostActive {
				centerCap.Style(style.BorderWidth(1), style.BorderColor(pal.Accent.Alpha(0.45)), style.Background(pal.Accent.Alpha(0.06)))
			}
			centerCap.Children(func() {
				if p.InSettings {
					if p.RenderSettingsLeading != nil && p.RenderSettingsLeading() {
						return
					}
					ui.Row().Style(style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space4), style.Padding(0, theme.Space16, 0, theme.Space16)).DragWindow().Children(func() {
						ui.Text(theme.Tr("设置", "Settings")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
						ui.Text("/").Style(style.FontSize(theme.FontBody), style.TextColor(pal.Placeholder), style.SingleLine(true), style.NoShrink(true))
						ui.Text(localizeSettingsTabLabel(p.SettingsTabLabel)).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					})
					return
				}
				if len(p.Tabs) == 0 {
					if ghostActive && p.MenuState != nil {
						renderTabGhostPill(p, p.MenuState)
						return
					}
					drag := ui.Row().Style(style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space6), style.Padding(0, theme.Space8, 0, theme.Space8)).DragWindow()
					drag.Children(func() {
						if p.NotebookPath != "" {
							nbTitle := noteDisplayTitle(p.NotebookPath, true)
							renderTitlebarNotebookIcon(p, nbTitle, drag)
							ui.Text(nbTitle).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						} else {
							ui.Text("Block").Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Text), style.SingleLine(true))
						}
					})
					return
				}

				multi := len(p.Tabs) > 1
				renderTabStrip(p, centerW, availW, viewportResized)

				if multi {
					newTabBtn := blockui.IconButton(icons.Plus, blockui.IconButtonOptions{
						ID:          "tab-new",
						Size:        theme.GlassCapsuleBtnSize,
						IconSize:    theme.IconAction,
						Radius:      theme.RadiusPill,
						Tooltip:     theme.Tr("新建标签页", "New Tab"),
						Shortcut:    blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewTab, "cmd-t")),
						ChromeHover: true,
					})
					newTabBtn.OnClick(func() {
						if p.OnNewTab != nil {
							p.OnNewTab()
						} else if p.OnNewNote != nil {
							p.OnNewNote()
						}
					})
					renderTabListButton(p)
				}
			})
		})

		// 3. Right glass capsule: settings trailing controls or workspace actions.
		if p.InSettings {
			if glassTitlebarHasRightCapsule(p) {
				capSurface := blockui.GlassToolbarCapsuleSurface
				if p.SettingsTrailingIsField {
					capSurface = blockui.GlassToolbarFieldCapsuleSurface
				}
				rightCap := capSurface(
					ui.Row().Key("glass-cap-settings-tail").Style(style.NoShrink(true), style.Padding(0, theme.Space12, 0, theme.Space12), style.Gap(theme.Space6), style.Align(style.Center)),
				)
				rightCap.Children(func() {
					if p.RenderSettingsTrailing != nil {
						p.RenderSettingsTrailing()
					}
					renderTitlebarUpdate(p)
					if !p.SidebarWide {
						closeBtn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{
							ID:          "settings-back",
							Size:        theme.GlassCapsuleBtnSize,
							Radius:      theme.RadiusPill,
							Label:       theme.Tr("关闭设置", "Close Settings"),
							Tooltip:     theme.Tr("关闭设置", "Close Settings"),
							ChromeHover: true,
						})
						if p.OnCloseSettings != nil {
							closeBtn.OnClick(func() { p.OnCloseSettings() })
						}
					}
				})
			}
		} else if glassTitlebarHasRightCapsule(p) {
			rightCap := blockui.GlassToolbarCapsuleSurface(
				ui.Row().Key("glass-cap-tail").Style(style.NoShrink(true), style.Padding(0, theme.Space4, 0, theme.Space4), style.Gap(theme.Space2), style.Align(style.Center)),
			)
			rightCap.Children(func() {
				renderTitlebarTail(p, 0, availW)
			})
		}
	})

	if p.DeferMenus != nil {
		p.DeferMenus(func() { renderTitlebarMenus(p, availW) })
		return
	}
	renderTitlebarMenus(p, availW)
}

func glassTitlebarHasRightCapsule(p TitlebarProps) bool {
	if p.InSettings {
		return p.RenderSettingsTrailing != nil || !p.SidebarWide || showTitlebarUpdate(p.Update.Status)
	}
	return !p.AIImmersive && hasTitlebarTail(p)
}

func renderSourceStatusText(status string, isError bool) {
	pal := theme.Ocean()
	col := pal.TextSecondary
	if isError {
		col = pal.Danger
	}
	txt := ui.Text(status).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(col), style.MaxWidth(140), style.SingleLine(true), style.Ellipsis("…"))
	if theme.GlassShellEnabled() {
		txt.Style(style.Padding(0, theme.Space6, 0, theme.Space6))
	}
	if isError {
		blockui.RichTooltip(txt, blockui.TooltipSpec{
			Danger:    true,
			Placement: blockui.TooltipBelow,
			Rows: []blockui.TooltipRow{
				{Trigger: theme.Tr("保存失败", "Save failed"), TriggerTone: blockui.TooltipToneDanger},
				{Detail: status},
			},
		})
	}
}

func renderNonNoteTitlebarChrome(p TitlebarProps, surface TitlebarSurfaceKind, availW float32) bool {
	c := ui.Current()
	vpW, _ := blockui.WindowSize(c)
	isReadOnlyHint := p.SourceStatus == theme.Tr("只读预览", "Read-only")
	isSaveError := p.SourceStatus != "" && !isReadOnlyHint
	showStatus := isSaveError || (p.SourceStatus != "" && (vpW <= 0 || (vpW >= 860 && (availW <= 0 || availW >= 620))))
	rendered := false
	switch surface {
	case SurfaceSVG:
		if showStatus {
			renderSourceStatusText(p.SourceStatus, isSaveError)
			rendered = true
		}
		if renderOpenInBrowserButton(p, availW) {
			rendered = true
		}
		svgIdx := 0
		if p.SVGShowSource {
			svgIdx = 1
		}
		segOpts := blockui.SegmentedControlOptions{
			InCapsule: true,
			OnChange: func(idx int) {
				if p.OnSelectSVGSource != nil {
					p.OnSelectSVGSource(idx == 1)
				}
			},
		}
		blockui.SegmentedControlWithOptions("svg-mode", &svgIdx, []blockui.SegmentOption{
			{ID: "svg-mode-preview", Label: theme.Tr("预览", "Preview")},
			{ID: "svg-mode-source", Label: theme.Tr("源码", "Source")},
		}, segOpts)
		rendered = true
	case SurfaceHTML:
		if showStatus {
			renderSourceStatusText(p.SourceStatus, isSaveError)
			rendered = true
		}
		if renderOpenInBrowserButton(p, availW) {
			rendered = true
		}
		if p.HTMLHasSource {
			htmlIdx := 0
			if p.HTMLShowSource {
				htmlIdx = 1
			}
			segOpts := blockui.SegmentedControlOptions{
				InCapsule: true,
				OnChange: func(idx int) {
					if p.OnSelectHTMLSource != nil {
						p.OnSelectHTMLSource(idx == 1)
					}
				},
			}
			blockui.SegmentedControlWithOptions("html-mode", &htmlIdx, []blockui.SegmentOption{
				{ID: "html-mode-preview", Label: theme.Tr("预览", "Preview")},
				{ID: "html-mode-source", Label: theme.Tr("源码", "Source")},
			}, segOpts)
			rendered = true
		}
	case SurfaceMediaPreview:
		if renderOpenExternalButton(p, availW) {
			rendered = true
		}
	case SurfaceCode:
		if showStatus {
			renderSourceStatusText(p.SourceStatus, isSaveError)
			rendered = true
		}
	}
	return rendered
}

func renderOpenExternalButton(p TitlebarProps, availW float32) bool {
	c := ui.Current()
	vpW, _ := blockui.WindowSize(c)
	if isNarrowTitlebar(vpW, availW) {
		return false
	}
	opts := blockui.IconButtonOptions{
		ID:          "media-open-external",
		Tooltip:     theme.Tr("用默认应用打开", "Open in Default App"),
		ChromeHover: true,
	}
	if theme.GlassShellEnabled() {
		opts.Size = theme.GlassCapsuleBtnSize
		opts.Radius = theme.RadiusPill
	}
	openBtn := blockui.IconButton(icons.LinkOpen, opts)
	if p.OnOpenExternal != nil {
		openBtn.OnClick(func() { p.OnOpenExternal() })
	}
	return true
}

func renderOpenInBrowserButton(p TitlebarProps, availW float32) bool {
	c := ui.Current()
	vpW, _ := blockui.WindowSize(c)
	if isNarrowTitlebar(vpW, availW) {
		return false
	}
	opts := blockui.IconButtonOptions{
		ID:          "html-browser",
		Tooltip:     theme.Tr("在浏览器中打开", "Open in Browser"),
		ChromeHover: true,
	}
	if theme.GlassShellEnabled() {
		opts.Size = theme.GlassCapsuleBtnSize
		opts.Radius = theme.RadiusPill
	}
	openBtn := blockui.IconButton(icons.LinkOpen, opts)
	if p.OnOpenInBrowser != nil {
		openBtn.OnClick(func() { p.OnOpenInBrowser() })
	}
	return true
}

func renderSourceWrapButton(p TitlebarProps, availW float32) bool {
	c := ui.Current()
	vpW, _ := blockui.WindowSize(c)
	if isNarrowTitlebar(vpW, availW) {
		return false
	}
	def, _ := plugins.BuiltinTitlebarSlotDef(plugins.TitlebarSlotWrap)
	opts := blockui.IconButtonOptions{
		ID:          "tb-source-wrap",
		Tooltip:     def.UIText(),
		ChromeHover: true,
		Active:      p.SourceWrap,
	}
	if theme.GlassShellEnabled() {
		opts.Size = theme.GlassCapsuleBtnSize
		opts.Radius = theme.RadiusPill
	}
	btn := blockui.IconButton(def.Icon, opts)
	if p.OnToggleSourceWrap != nil {
		btn.OnClick(func() { p.OnToggleSourceWrap() })
	}
	return true
}

func renderZoomCluster(id string, p TitlebarProps, availW float32) bool {
	if isTightTitlebar(availW) {
		return false
	}
	pal := theme.Ocean()
	glassMode := theme.GlassShellEnabled()
	cluster := ui.Row().Key(id).Style(style.Align(style.Center), style.Gap(theme.Space2))
	if glassMode {
		cluster.Style(style.Height(theme.GlassCapsuleBtnSize))
	} else {
		cluster.Style(
			style.Height(theme.HeightCompact),
			style.Padding(0, theme.Space4, 0, theme.Space4),
			style.Radius(theme.RadiusMD),
			style.Background(pal.Card),
			style.BorderWidth(1),
			style.BorderColor(pal.BtnBorder),
		)
	}
	cluster.Children(func() {
		for _, part := range plugins.TitlebarSlotControls(plugins.TitlebarSlotZoom) {
			tip := part.UIText()
			switch part.ID {
			case "out":
				outOpts := blockui.IconButtonOptions{
					ID:       id + "-out",
					Size:     theme.HeightMicro,
					IconSize: theme.IconInline,
					Tooltip:  tip,
					Shortcut: blockui.FormatShortcutDisplay(part.Shortcut),
				}
				if glassMode {
					outOpts.Size = theme.GlassCapsuleBtnSize
					outOpts.Radius = theme.RadiusPill
					outOpts.ChromeHover = true
				}
				outBtn := blockui.IconButton(part.Icon, outOpts)
				if p.OnPreviewZoomStep != nil {
					outBtn.OnClick(func() { p.OnPreviewZoomStep(1.0 / 1.2) })
				}
			case "pct":
				pct := p.PreviewZoomPct
				if pct == "" {
					pct = tip
				}
				pctBtn := ui.ButtonBase().Key(id+"-pct").Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space6, 0, theme.Space6), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer)).Label(pct)
				if glassMode {
					g := pal.Glass(false)
					pctBtn.Style(
						style.Height(theme.GlassCapsuleBtnSize),
						style.Radius(theme.RadiusPill),
						style.Hover(style.Background(g.CapsuleHoverBG)),
						style.Pressed(style.Background(g.CapsuleActiveBG)),
					)
					blockui.TactileButton(pctBtn, false, false, false)
				} else {
					pctBtn.Style(style.Hover(style.Background(pal.Hover)))
				}
				pctBtn.Children(func() {
					if glassMode {
						blockui.ApplyUIFontFeatures(
							ui.Text(pct).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true)),
							"tnum",
						)
					} else {
						ui.Text(pct).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.SingleLine(true))
					}
				})
				if p.OnPreviewActual != nil {
					pctBtn.OnClick(func() { p.OnPreviewActual() })
				}
			case "in":
				inOpts := blockui.IconButtonOptions{
					ID:       id + "-in",
					Size:     theme.HeightMicro,
					IconSize: theme.IconInline,
					Tooltip:  tip,
					Shortcut: blockui.FormatShortcutDisplay(part.Shortcut),
				}
				if glassMode {
					inOpts.Size = theme.GlassCapsuleBtnSize
					inOpts.Radius = theme.RadiusPill
					inOpts.ChromeHover = true
				}
				inBtn := blockui.IconButton(part.Icon, inOpts)
				if p.OnPreviewZoomStep != nil {
					inBtn.OnClick(func() { p.OnPreviewZoomStep(1.2) })
				}
			case "fit":
				fitBtn := ui.ButtonBase().Key(id+"-fit").Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space6, 0, theme.Space6), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer)).Label(tip)
				if glassMode {
					g := pal.Glass(false)
					fitBtn.Style(
						style.Height(theme.GlassCapsuleBtnSize),
						style.Padding(0, theme.Space10, 0, theme.Space10),
						style.Radius(theme.RadiusPill),
						style.Hover(style.Background(g.CapsuleHoverBG)),
						style.Pressed(style.Background(g.CapsuleActiveBG)),
					)
					blockui.GlassBareControlSurface(fitBtn, false, false, p.PreviewZoomFit, !p.PreviewZoomFit)
					blockui.TactileButton(fitBtn, false, false, false)
				} else {
					fitBtn.Style(style.BorderWidth(1), style.BorderColor(style.Transparent))
					if p.PreviewZoomFit {
						fitBtn.Style(style.Background(pal.Selected), style.BorderWidth(1), style.BorderColor(pal.SelectedBorder))
					} else {
						fitBtn.Style(style.Hover(style.Background(pal.Hover)))
					}
				}
				fitBtn.Children(func() {
					if glassMode {
						fg := pal.TextSecondary
						if p.PreviewZoomFit {
							fg = pal.Text
						}
						ui.Text(tip).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true))
					} else {
						ui.Text(tip).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.SingleLine(true))
					}
				})
				if p.OnPreviewFit != nil {
					fitBtn.OnClick(func() { p.OnPreviewFit() })
				}
			}
		}
	})
	return true
}

func revealFileLabel() string {
	if theme.IsMacOS() {
		return theme.Tr("在访达中显示", "Reveal in Finder")
	}
	return theme.Tr("在文件管理器中显示", "Reveal in File Manager")
}

func resolveTitlebarSurface(p TitlebarProps) TitlebarSurfaceKind {
	if len(p.Tabs) == 0 {
		return SurfaceEmpty
	}
	if p.ActiveSurface == SurfaceEmpty {
		return SurfaceNote
	}
	return p.ActiveSurface
}

func resolvePageMenuStats(p TitlebarProps, surface TitlebarSurfaceKind) []PageMenuStat {
	if surface == SurfaceNote {
		if p.NoteStats == nil {
			return nil
		}
		characters, blocks := p.NoteStats()
		return []PageMenuStat{
			{ID: "page-stat-characters", Label: theme.Tr("字符数", "Characters"), Value: strconv.Itoa(characters)},
			{ID: "page-stat-blocks", Label: theme.Tr("内容块", "Blocks"), Value: strconv.Itoa(blocks)},
		}
	}
	if p.PageStats == nil {
		return nil
	}
	return p.PageStats()
}

// placeBelowTitlebarAnchor positions a menu below a titlebar button. When the
// button sits centered inside a glass capsule, its bottom edge is inset from
// the capsule rim by (GlassCapsuleHeight - anchor.H)/2, so we include that
// inset plus a clear breathing gap to keep the menu from kissing the capsule.
func placeBelowTitlebarAnchor(anchor ui.Rect, inGlassCapsule bool) blockui.PlacementSpec {
	spec := blockui.PlaceBelow(anchor)
	if inGlassCapsule && theme.GlassShellEnabled() {
		inset := max((theme.GlassCapsuleHeight-anchor.H)*0.5, 0)
		spec = spec.WithGap(inset + theme.Space6)
	}
	return spec
}

func renderTitlebarMenus(p TitlebarProps, availW float32) {
	if p.InSettings && p.RenderSettingsOverlays != nil {
		p.RenderSettingsOverlays()
	}
	if p.MenuState == nil || !p.MenuState.anyOpen() {
		return
	}
	if p.InSettings && (p.MenuState.PluginCtxOpen || p.MenuState.PageMenuOpen || p.MenuState.TabMenuOpen || p.MenuState.ExtPathMenuOpen || p.MenuState.TabListOpen) {
		p.MenuState.Close()
		return
	}
	c := ui.Current()
	vpW, vpH := blockui.WindowSize(c)

	renderOpen := func() {
		if p.MenuState.BrandMenuOpen {
			renderBrandMenu(p)
			return
		}
		if p.MenuState.PluginCtxOpen {
			renderPluginContextMenu(p, availW)
			return
		}
		if p.MenuState.PageMenuOpen {
			surface := resolveTitlebarSurface(p)
			_, tray, pinnedSet := splitPluginTitlebarButtons(p, vpW, availW)
			if surface == SurfaceEmpty && len(tray) == 0 {
				p.MenuState.Close()
				return
			}
			menuW := min(float32(244), max(vpW-16, 1))
			var stats []PageMenuStat
			var items []blockui.MenuItemSpec
			if surface != SurfaceEmpty {
				stats = resolvePageMenuStats(p, surface)
				items = buildPageMenuItems(p, surface, vpW, availW)
			}
			navItems := make([]blockui.MenuItemSpec, 0, len(items)+len(tray))
			navItems = append(navItems, items...)
			trayStartIdx := len(navItems)
			for _, raw := range tray {
				b := raw
				slotID := pluginButtonSlotID(b)
				navItems = append(navItems, blockui.MenuItemSpec{
					ID:      "titlebar-plugin-menu:" + slotID,
					Label:   pluginButtonLabel(b),
					Checked: b.Active,
					OnClick: func() {
						if b.Panel == "" {
							p.MenuState.CloseAndRestoreFocus()
						} else {
							p.MenuState.Close()
						}
						if p.OnPluginButton != nil {
							p.OnPluginButton(b)
						}
					},
				})
			}

			hasAbove := len(stats) > 0 || len(items) > 0
			estH := estimateMenuHeight(items)
			if len(stats) > 0 {
				estH += float32(len(stats))*blockui.MenuRowHeight() + 7 + float32(len(stats)+1)*theme.MenuGap
			}
			traySectionH := float32(0)
			if len(tray) > 0 {
				visibleTrayRows := min(len(tray), 5)
				traySectionH = theme.LineSmall + theme.Space6 + float32(visibleTrayRows)*theme.MenuItemHeight + float32(max(visibleTrayRows-1, 0))*theme.MenuGap + theme.MenuGap
				if hasAbove {
					traySectionH += 7 + theme.MenuGap
				}
				estH += traySectionH
			}
			anchor := p.MenuState.PageMenuAnchor
			if anchor.W <= 0 {
				anchor = ui.Rect{X: vpW - 40, Y: 6, W: theme.ChromeBoxSize, H: theme.ChromeBoxSize}
			}
			spec := placeBelowTitlebarAnchor(anchor, true).WithAlignX(blockui.AlignX{Kind: blockui.AlignRight})
			maxH := blockui.MaxHeightForSpec(spec, vpW, vpH, 460)
			popH := min(estH, maxH)
			pl := blockui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

			innerMaxH := blockui.MenuInnerMaxHeight(maxH)
			topScrollMaxH := innerMaxH
			if traySectionH > 0 {
				topScrollMaxH = max(innerMaxH-traySectionH, theme.MenuItemHeight*2)
			}
			closePage := func() {
				p.MenuState.Close()
				blockui.Invalidate()
			}
			geom := blockui.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, MaxHeight: maxH, Placement: pl}
			blockui.PersistentOverlay("page-more-menu", geom, closePage, func(slot *blockui.OverlaySlot) {
				backdrop := ui.Box().Key("page-more-menu-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
				backdrop.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						slot.Close()
					}
				})
				card := ui.Column().Key("page-more-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
					g := slot.Geom()
					return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width), style.MaxHeight(g.MaxHeight))
				})).Focusable().FocusRing(false).AutoFocus().Role(ui.RoleMenu)
				blockui.MenuSurface(card)
				blockui.ApplyPlacementMotion(card, slot.GeomPeek().Placement)
				card.Children(func() {
					slot.RenderBody()
				})
			}, func(slot *blockui.OverlaySlot) {
				inner := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.MenuGap))
				inner.OverlayShortcut(0, ui.KeyEscape, func() {
					p.MenuState.CloseAndRestoreFocus()
					blockui.Invalidate()
				})
				navigateTitlebarMenu(inner, navItems, p.MenuState)
				if len(tray) > 0 && p.OnTogglePinPlugin != nil {
					inner.OverlayShortcut(0, ui.KeyP, func() {
						if c.ShortcutRepeated() {
							return
						}
						targetSlot := ""
						if idx := p.MenuState.MenuCursor - trayStartIdx; idx >= 0 && idx < len(tray) {
							targetSlot = pluginButtonSlotID(tray[idx])
						} else if p.MenuState.HoverPluginSlotID != "" {
							for _, b := range tray {
								if pluginButtonSlotID(b) == p.MenuState.HoverPluginSlotID {
									targetSlot = p.MenuState.HoverPluginSlotID
									break
								}
							}
						}
						if targetSlot != "" {
							p.OnTogglePinPlugin(targetSlot)
							blockui.Invalidate()
						}
					})
				}
				inner.Children(func() {
					if hasAbove {
						blockui.Scroll(slot.Scroll()).Style(style.Width(style.Fill), style.MaxHeight(topScrollMaxH)).Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(theme.MenuGap)).Children(func() {
								if len(stats) > 0 {
									for _, st := range stats {
										renderPageStat(st)
									}
									blockui.MenuRow(blockui.MenuItemSpec{Separator: true}, false)
								}
								for i, it := range items {
									row := blockui.MenuRow(it, i == p.MenuState.MenuCursor)
									if i == p.MenuState.MenuCursor && p.MenuState.MenuRevealCursor {
										blockui.RevealActiveItem(row)
									}
								}
							})
						})
					}
					if len(tray) > 0 {
						renderPageMoreExtensionsSection(p, tray, pinnedSet, navItems, trayStartIdx, hasAbove, availW)
					}
				})
			})
			return
		}

		if p.MenuState.TabMenuOpen {
			items := buildTabContextItems(p)
			if len(items) == 0 {
				p.MenuState.Close()
				return
			}
			menuW := min(float32(204), max(vpW-16, 1))
			estH := estimateMenuHeight(items)
			spec := blockui.PlaceAtPoint(p.MenuState.TabMenuX, p.MenuState.TabMenuY)
			maxH := blockui.MaxHeightForSpec(spec, vpW, vpH, 0)
			popH := min(estH, maxH)
			pl := blockui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

			closeTab := func() {
				p.MenuState.Close()
				blockui.Invalidate()
			}
			geom := blockui.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, MaxHeight: maxH, Placement: pl}
			blockui.PersistentOverlay("tab-context-menu", geom, closeTab, func(slot *blockui.OverlaySlot) {
				backdrop := ui.Box().Key("tab-context-menu-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
				backdrop.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						slot.Close()
					}
				})
				card := ui.Column().Key("tab-context-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
					g := slot.Geom()
					return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width), style.MaxHeight(g.MaxHeight))
				})).Focusable().FocusRing(false).AutoFocus().Role(ui.RoleMenu)
				blockui.MenuSurface(card)
				blockui.ApplyPlacementMotion(card, slot.GeomPeek().Placement)
				card.Children(func() {
					slot.RenderBody()
				})
			}, func(slot *blockui.OverlaySlot) {
				inner := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.MenuGap))
				inner.OverlayShortcut(0, ui.KeyEscape, func() {
					p.MenuState.CloseAndRestoreFocus()
					blockui.Invalidate()
				})
				navigateTitlebarMenu(inner, items, p.MenuState)
				inner.Children(func() {
					blockui.Scroll(slot.Scroll()).Style(style.Width(style.Fill), style.MaxHeight(blockui.MenuInnerMaxHeight(maxH))).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(theme.MenuGap)).Children(func() {
							for i, it := range items {
								row := blockui.MenuRow(it, i == p.MenuState.MenuCursor)
								if i == p.MenuState.MenuCursor && p.MenuState.MenuRevealCursor {
									blockui.RevealActiveItem(row)
								}
							}
						})
					})
				})
			})
			return
		}

		if p.MenuState.ExtPathMenuOpen {
			renderExtPathMenu(p, vpW, vpH)
			return
		}
		if p.MenuState.TabListOpen {
			renderTabListMenu(p, vpW, vpH)
			return
		}
	}
	renderOpen()
	if p.MenuState != nil && p.MenuState.anyOpen() {
		blockui.ReserveMenuNavKeys()
		ui.Shortcut(0, ui.KeyTab, func() {})
		ui.Shortcut(ui.Shift, ui.KeyTab, func() {})
		if p.MenuState.PageMenuOpen {
			ui.Shortcut(0, ui.KeyP, func() {})
		}
	}
}

func renderExtPathMenu(p TitlebarProps, vpW, vpH float32) {
	absPath := p.MenuState.ExtPathMenuPath
	if absPath == "" || absPath != p.ActiveTab || !isExternalFile(absPath, p.NotebookPath) {
		p.MenuState.Close()
		return
	}
	pal := theme.Ocean()
	displayPath := theme.DisplayFolderPath(absPath)
	copyIcon := icons.Copy
	revealIcon := icons.FolderReveal
	items := []blockui.MenuItemSpec{
		{
			ID:    "ext-path-copy",
			Icon:  &copyIcon,
			Label: theme.Tr("复制路径", "Copy Path"),
			OnClick: func() {
				blockui.CurrentServices().WriteClipboard(absPath)
				if p.OnCopyPath != nil {
					p.OnCopyPath(absPath)
				}
				p.MenuState.Close()
			},
		},
		{
			ID:       "ext-path-reveal",
			Icon:     &revealIcon,
			Label:    revealFileLabel(),
			Disabled: p.OnRevealPath == nil,
			OnClick: func() {
				if p.OnRevealPath != nil {
					p.OnRevealPath(absPath)
				}
				p.MenuState.Close()
			},
		},
	}

	menuW := min(float32(320), max(vpW-16, 1))
	estH := estimateMenuHeight(items) + 44
	anchor := p.MenuState.ExtPathMenuAnchor
	if anchor.W <= 0 {
		anchor = ui.Rect{X: vpW * 0.5, Y: theme.TitleBarHeight, W: 22, H: 22}
	}
	spec := placeBelowTitlebarAnchor(anchor, true)
	maxH := blockui.MaxHeightForSpec(spec, vpW, vpH, 304)
	popH := min(estH, maxH)
	pl := blockui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

	blockui.PersistentMenuOverlay(blockui.PersistentMenuSpec{
		ID:            "ext-path-menu",
		Placement:     pl,
		Width:         menuW,
		MaxHeight:     maxH,
		Role:          ui.RoleMenu,
		Focusable:     true,
		AutoFocus:     true,
		BackdropPress: true,
		DisableEsc:    true,
		OnClose: func() {
			p.MenuState.Close()
			blockui.Invalidate()
		},
	}, func(card ui.Element) {
		card.OverlayShortcut(0, ui.KeyEscape, func() {
			p.MenuState.CloseAndRestoreFocus()
			blockui.Invalidate()
		})
		navigateTitlebarMenu(card, items, p.MenuState)
		card.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(theme.MenuGap)).Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Padding(theme.Space6, theme.Space10, theme.Space6, theme.Space10)).Children(func() {
					ui.Text(displayPath).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary))
				})
				blockui.MenuRow(blockui.MenuItemSpec{Separator: true}, false)
				for i, it := range items {
					row := blockui.MenuRow(it, i == p.MenuState.MenuCursor)
					if i == p.MenuState.MenuCursor && p.MenuState.MenuRevealCursor {
						blockui.RevealActiveItem(row)
					}
				}
			})
		})
	})
}

func renderPageStat(st PageMenuStat) {
	pal := theme.Ocean()
	row := ui.Row().Key(st.ID).Style(style.Width(style.Fill), style.Height(theme.MenuItemHeight), style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space8), style.Align(style.Center))
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(st.Label).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(36), style.SingleLine(true), style.Ellipsis("…"))
		var badges []string
		for _, b := range st.Badges {
			if b != "" {
				badges = append(badges, b)
			}
		}
		if len(badges) > 0 {
			ui.Row().Style(style.Gap(theme.Space4), style.Shrink(1), style.MinWidth(0), style.Justify(style.End), style.Align(style.Center)).Children(func() {
				for _, b := range badges {
					blockui.MetaBadge(b)
				}
			})
			return
		}
		// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(st.Value).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
	})
}

func estimateMenuHeight(items []blockui.MenuItemSpec) float32 {
	return blockui.EstimateMenuHeight(items)
}

// buildPageMenuItems builds the titlebar "more" menu tailored to the active surface.
func buildPageMenuItems(p TitlebarProps, surface TitlebarSurfaceKind, vpW, availW float32) []blockui.MenuItemSpec {
	icHist := icons.History
	icImg := icons.Image
	icCopy := icons.Copy
	icCode := icons.Code
	icFormat := icons.Sparkles
	icOpen := icons.LinkOpen
	icReveal := icons.FolderReveal
	icWrap := icons.Wrap
	icSend := icons.Send
	icZoomIn := icons.TbPlus
	icZoomOut := icons.TbMinus
	icZoomReset := icons.TbReset
	narrow := isNarrowTitlebar(vpW, availW)
	tight := isTightTitlebar(availW)
	item := func(id, label, shortcut string, ic *icons.Icon, fn func()) blockui.MenuItemSpec {
		return blockui.MenuItemSpec{ID: id, Label: label, Shortcut: shortcut, Icon: ic, OnClick: func() {
			p.MenuState.Close()
			if fn != nil {
				fn()
			}
		}}
	}

	appendSep := func(items []blockui.MenuItemSpec) []blockui.MenuItemSpec {
		if len(items) > 0 && !items[len(items)-1].Separator {
			items = append(items, blockui.MenuItemSpec{Separator: true})
		}
		return items
	}

	// Plugin page_menu items apply to every surface (notes, code, images…),
	// deduplicated against visible plugin titlebar buttons from the same plugin.
	isDuplicateOfPluginButton := func(pm plugins.ResolvedMenuItem) bool {
		for _, b := range p.PluginButtons {
			if b.PluginID != pm.PluginID {
				continue
			}
			if pm.Command != "" && b.Command != "" && pm.Command == b.Command {
				return true
			}
			if b.Panel != "" && len(pm.Icon.StrokePaths) > 0 && slices.Equal(pm.Icon.StrokePaths, b.Icon.StrokePaths) {
				if pm.ID == b.ID || pm.ID == b.Panel || pm.ID == "show" || pm.ID == "open" || pm.ID == "toggle" ||
					strings.Contains(strings.ToLower(pm.Command), strings.ToLower(b.Panel)) ||
					strings.Contains(pm.Title, "面板") || strings.Contains(strings.ToLower(pm.Title), "panel") {
					return true
				}
			}
		}
		return false
	}
	appendPluginPageItems := func(items []blockui.MenuItemSpec) []blockui.MenuItemSpec {
		if len(p.PluginPageMenu) == 0 {
			return items
		}
		filtered := make([]plugins.ResolvedMenuItem, 0, len(p.PluginPageMenu))
		for _, pm := range p.PluginPageMenu {
			if !isDuplicateOfPluginButton(pm) {
				filtered = append(filtered, pm)
			}
		}
		if len(filtered) == 0 {
			return items
		}
		items = appendSep(items)
		for _, pm := range filtered {
			pmItem := pm
			id := "page-plugin:" + pmItem.PluginID + "/" + pmItem.ID
			spec := item(id, pmItem.Title, "", nil, func() {
				if p.OnPluginMenuItem != nil {
					p.OnPluginMenuItem(pmItem)
				}
			})
			if len(pmItem.Icon.StrokePaths) > 0 {
				icSpec := pmItem.Icon
				spec.CustomIcon = func(size float32, colors theme.IconColors) {
					pluginui.DrawDuoSpec(icSpec, size, colors)
				}
			}
			items = append(items, spec)
		}
		return items
	}

	if surface == SurfaceNote {
		var items []blockui.MenuItemSpec
		if narrow && p.AnnotHasAny {
			enabled := p.AnnotDrafts > 0 && !p.AnnotGenerating && p.OnSendAnnotations != nil
			sendLabel := theme.Tr("统一发送批注", "Send All Annotations")
			sendHint := ""
			if p.AnnotGenerating {
				sendLabel = theme.Tr("批注生成中…", "Generating Annotations…")
			} else if p.AnnotDrafts > 0 {
				sendHint = strconv.Itoa(p.AnnotDrafts)
			}
			items = append(items,
				blockui.MenuItemSpec{
					ID:       "page-annotations-send-all",
					Label:    sendLabel,
					Hint:     sendHint,
					Icon:     &icSend,
					Disabled: !enabled,
					OnClick: func() {
						p.MenuState.Close()
						if p.OnSendAnnotations != nil {
							p.OnSendAnnotations()
						}
					},
				},
				blockui.MenuItemSpec{Separator: true},
			)
		}
		items = append(items,
			item("page-history", theme.Tr("页面历史…", "Page History…"), "", &icHist, p.OnOpenHistory),
			item("page-export-image", theme.Tr("生成图片…", "Export as Image…"), blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutExport, "cmd-shift-e")), &icImg, p.OnOpenExport),
			item("page-copy-md", theme.Tr("复制笔记", "Copy Note"), "", &icCopy, p.OnCopyMarkdown),
		)
		if p.OnToggleNoteSource != nil {
			srcLabel := theme.Tr("查看源码", "View Source")
			if p.NoteSourceView {
				srcLabel = theme.Tr("返回编辑", "Back to Editor")
			}
			items = append(items, item("page-view-source", srcLabel, "", &icCode, p.OnToggleNoteSource))
		}
		items = appendPluginPageItems(items)
		items = append(items,
			blockui.MenuItemSpec{Separator: true},
			item("page-reveal", revealFileLabel(), "", &icReveal, func() {
				if p.OnRevealPath != nil {
					p.OnRevealPath(p.ActiveTab)
				}
			}),
		)
		return items
	}

	var items []blockui.MenuItemSpec
	appendZoomItems := func() {
		if !tight {
			return
		}
		items = append(items,
			item("page-zoom-in", theme.Tr("放大", "Zoom In"), blockui.FormatShortcutDisplay("cmd-="), &icZoomIn, func() {
				if p.OnPreviewZoomStep != nil {
					p.OnPreviewZoomStep(1.2)
				}
			}),
			item("page-zoom-out", theme.Tr("缩小", "Zoom Out"), blockui.FormatShortcutDisplay("cmd--"), &icZoomOut, func() {
				if p.OnPreviewZoomStep != nil {
					p.OnPreviewZoomStep(1.0 / 1.2)
				}
			}),
			blockui.MenuItemSpec{
				ID:       "page-zoom-actual",
				Label:    theme.Tr("实际大小", "Actual Size"),
				Hint:     "100%",
				Shortcut: blockui.FormatShortcutDisplay("cmd-0"),
				Icon:     &icZoomReset,
				OnClick: func() {
					p.MenuState.Close()
					if p.OnPreviewActual != nil {
						p.OnPreviewActual()
					}
				},
			},
			blockui.MenuItemSpec{
				ID:      "page-zoom-fit",
				Label:   theme.Tr("适应窗口", "Fit to Window"),
				Hint:    nonEmptyOr(p.PreviewZoomPct, "100%"),
				Checked: p.PreviewZoomFit,
				OnClick: func() {
					p.MenuState.Close()
					if p.OnPreviewFit != nil {
						p.OnPreviewFit()
					}
				},
			},
			blockui.MenuItemSpec{Separator: true},
		)
	}
	switch surface {
	case SurfaceCode, SurfaceHTML, SurfaceSVG:
		if surface == SurfaceSVG && !p.SVGShowSource {
			appendZoomItems()
		}
		if narrow && (surface != SurfaceSVG || p.SVGShowSource) && (surface != SurfaceHTML || (p.HTMLShowSource && p.HTMLHasSource)) {
			items = append(items, blockui.MenuItemSpec{
				ID:      "page-source-wrap",
				Label:   theme.Tr("自动换行", "Word Wrap"),
				Icon:    &icWrap,
				Checked: p.SourceWrap,
				OnClick: func() {
					p.MenuState.Close()
					if p.OnToggleSourceWrap != nil {
						p.OnToggleSourceWrap()
					}
				},
			})
		}
		if p.HasCopyableText {
			copyLabel := theme.Tr("复制全部内容", "Copy Content")
			if surface == SurfaceSVG {
				copyLabel = theme.Tr("复制 SVG 源码", "Copy SVG Source")
			} else if surface == SurfaceHTML {
				copyLabel = theme.Tr("复制 HTML 源码", "Copy HTML Source")
			}
			items = append(items, item("page-copy-content", copyLabel, "", &icCopy, p.OnCopyContent))
		}
		if p.CanFormatJSON {
			items = append(items, item("page-format-json", theme.Tr("格式化 JSON", "Format JSON"), "", &icFormat, p.OnFormatJSON))
		}
		if (surface == SurfaceHTML || surface == SurfaceSVG) && narrow {
			items = append(items, item("page-open-browser", theme.Tr("在浏览器中打开", "Open in Browser"), "", &icOpen, p.OnOpenInBrowser))
		}
	case SurfaceImagePreview:
		appendZoomItems()
		items = append(items, item("page-copy-image", theme.Tr("复制图片", "Copy Image"), "", &icCopy, p.OnCopyImage))
	case SurfaceMediaPreview:
		if p.PreviewZoomPct != "" && p.OnPreviewZoomStep != nil {
			appendZoomItems()
		}
	}

	items = appendPluginPageItems(items)
	items = appendSep(items)
	if surface != SurfaceHTML && !(surface == SurfaceMediaPreview && !narrow) {
		items = append(items, item("page-open-external", theme.Tr("用默认应用打开", "Open in Default App"), "", &icOpen, p.OnOpenExternal))
	}
	items = append(items,
		item("page-reveal", revealFileLabel(), "", &icReveal, func() {
			if p.OnRevealPath != nil {
				p.OnRevealPath(p.ActiveTab)
			}
		}),
	)
	return items
}

func nonEmptyOr(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func buildTabContextItems(p TitlebarProps) []blockui.MenuItemSpec {
	target := p.MenuState.TabMenuPath
	ix := -1
	for i, t := range p.Tabs {
		if t == target {
			ix = i
			break
		}
	}
	if ix < 0 {
		return nil
	}
	hasOthers := len(p.Tabs) > 1
	hasRight := ix+1 < len(p.Tabs)
	icClose := icons.TabClose
	icOthers := icons.TabCloseOthers
	icRight := icons.TabCloseRight
	icAll := icons.TabCloseAll
	icReveal := icons.FolderReveal
	var pluginItems []blockui.MenuItemSpec
	for _, pm := range p.PluginTabMenu {
		pmItem := pm
		spec := blockui.MenuItemSpec{
			ID:    "tab-plugin:" + pmItem.PluginID + "/" + pmItem.ID,
			Label: pmItem.Title,
			OnClick: func() {
				p.MenuState.Close()
				if p.OnPluginTabMenu != nil {
					p.OnPluginTabMenu(pmItem, target)
				}
			},
		}
		if len(pmItem.Icon.StrokePaths) > 0 {
			icSpec := pmItem.Icon
			spec.CustomIcon = func(size float32, colors theme.IconColors) {
				pluginui.DrawDuoSpec(icSpec, size, colors)
			}
		}
		pluginItems = append(pluginItems, spec)
	}
	if len(pluginItems) > 0 {
		pluginItems = append(pluginItems, blockui.MenuItemSpec{Separator: true})
	}
	return append(pluginItems, []blockui.MenuItemSpec{
		{
			ID:       "tab-menu-reveal",
			Label:    revealFileLabel(),
			Icon:     &icReveal,
			Disabled: isDraftTabPath(target),
			OnClick: func() {
				p.MenuState.Close()
				if p.OnRevealPath != nil {
					p.OnRevealPath(target)
				}
			},
		},
		{Separator: true},
		{
			ID:    "tab-menu-close",
			Label: theme.Tr("关闭", "Close"),
			Icon:  &icClose,
			OnClick: func() {
				p.MenuState.Close()
				if p.OnCloseTab != nil {
					p.OnCloseTab(target)
				}
			},
		},
		{
			ID:       "tab-menu-close-others",
			Label:    theme.Tr("关闭其他", "Close Others"),
			Icon:     &icOthers,
			Disabled: !hasOthers,
			OnClick: func() {
				p.MenuState.Close()
				if p.OnCloseOthers != nil {
					p.OnCloseOthers(target)
				}
			},
		},
		{
			ID:       "tab-menu-close-right",
			Label:    theme.Tr("关闭右侧", "Close to the Right"),
			Icon:     &icRight,
			Disabled: !hasRight,
			OnClick: func() {
				p.MenuState.Close()
				if p.OnCloseRight != nil {
					p.OnCloseRight(target)
				}
			},
		},
		{Separator: true},
		{
			ID:     "tab-menu-close-all",
			Label:  theme.Tr("关闭全部", "Close All"),
			Icon:   &icAll,
			Danger: true,
			OnClick: func() {
				p.MenuState.Close()
				if p.OnCloseAll != nil {
					p.OnCloseAll()
				}
			},
		},
	}...)
}

func renderSidebarToggleButton(p TitlebarProps) {
	c := ui.Current()
	pal := theme.Ocean()
	sidebarOpen := p.SidebarWide || p.SidebarFloating
	glyph := icons.SidebarExpand
	if sidebarOpen {
		glyph = icons.SidebarCollapse
	}
	sbSc := nonEmptyOr(p.ShortcutSidebar, "alt-b")
	var tip string
	if p.InSettings {
		if sidebarOpen {
			tip = theme.Tr("收起导航", "Collapse Navigation")
		} else {
			tip = theme.Tr("展开导航", "Expand Navigation")
		}
	} else {
		if sidebarOpen {
			tip = theme.Tr("收起侧栏", "Collapse Sidebar")
		} else {
			tip = theme.Tr("展开侧栏", "Expand Sidebar")
		}
	}

	now := c.Now()
	if now.IsZero() {
		now = time.Now()
	}
	cueHold := theme.SidebarExpandCueHoldMs * time.Millisecond
	var elapsedMs float32
	cueActive := false
	if !sidebarOpen && !p.SidebarExpandCueAt.IsZero() {
		el := now.Sub(p.SidebarExpandCueAt)
		if el >= 0 && el < cueHold {
			cueActive = true
			elapsedMs = float32(el.Seconds() * 1000)
		}
	}

	ringStart := float32(theme.SidebarExpandCueRingDelayMs)
	ringDur := float32(theme.SidebarExpandCueRingMs)
	ringEnd := ringStart + ringDur
	nudgeStart := float32(theme.SidebarExpandCueNudgeDelayMs)
	nudgeDur := float32(theme.SidebarExpandCueNudgeMs)
	nudgeEnd := nudgeStart + nudgeDur
	activeMotionEnd := max(max(ringEnd, nudgeEnd), float32(theme.SidebarExpandCuePillMs))

	reduceMotion := c.Preferences().ReduceMotion
	var cueSig *ui.Signal[float32]
	if m := p.MenuState; m != nil {
		if m.cueHoldCancel != nil {
			m.cueHoldCancel()
			m.cueHoldCancel = nil
		}
		if cueActive {
			cueSig = m.cueElapsedSignal(elapsedMs)
			if m.cueStartAt != p.SidebarExpandCueAt {
				m.cueStartAt = p.SidebarExpandCueAt
				blockui.PostSignalSet(c, cueSig, elapsedMs)
			}
			remaining := cueHold - now.Sub(p.SidebarExpandCueAt)
			if remaining > 0 {
				m.cueHoldCancel = c.After(remaining, func() {
					m.cueHoldCancel = nil
					blockui.InvalidateContext(c)
				})
			}
		} else {
			m.cueStartAt = time.Time{}
		}
		ui.OnCleanup(func() {
			if m.cueHoldCancel != nil {
				m.cueHoldCancel()
				m.cueHoldCancel = nil
			}
		})
	} else if cueActive {
		remaining := cueHold - now.Sub(p.SidebarExpandCueAt)
		if remaining > 0 {
			blockui.ScheduleInvalidate(remaining)
		}
	}

	pillProgressAt := func(elMs float32) float32 {
		if !cueActive {
			return 0
		}
		if reduceMotion || elMs >= theme.SidebarExpandCuePillMs {
			return 1
		}
		if elMs <= 0 {
			return 0
		}
		u := elMs / theme.SidebarExpandCuePillMs
		inv := 1 - u
		return 1 - inv*inv*inv
	}

	toggleSize := theme.ChromeBoxSize
	toggleRad := theme.RadiusMD
	if theme.GlassShellEnabled() {
		toggleSize = theme.GlassCapsuleBtnSize
		toggleRad = theme.RadiusPill
	}
	btn := ui.ButtonBase().Key("sidebar-toggle").Style(style.Height(toggleSize), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(toggleRad), style.Cursor(style.CursorPointer)).Label(tip)
	blockui.RichTooltip(btn, blockui.TooltipSpec{
		Placement: blockui.TooltipBelow,
		Rows: []blockui.TooltipRow{{
			Trigger:  tip,
			Shortcut: blockui.FormatShortcutDisplay(sbSc),
		}},
	})

	pillP := pillProgressAt(elapsedMs)
	basePad := (toggleSize - theme.IconChrome) / 2
	if cueActive && cueSig != nil && !reduceMotion {
		btn.Style(style.Dynamic(func() style.Attr {
			pp := pillProgressAt(cueSig.Get())
			padL := basePad + (theme.Space8-basePad)*pp
			padR := basePad + (theme.Space10-basePad)*pp
			return style.Padding(0, padR, 0, padL)
		}))
	} else {
		padL := basePad + (theme.Space8-basePad)*pillP
		padR := basePad + (theme.Space10-basePad)*pillP
		btn.Style(style.Padding(0, padR, 0, padL))
	}

	bgCol := style.Transparent
	bdCol := style.Transparent
	hasBorder := false
	hoverBG := pal.ShellChrome().Hover
	pressBG := pal.ShellChrome().Hover
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		hoverBG = g.CapsuleHoverBG
		pressBG = g.CapsuleActiveBG
	}
	switch {
	case cueActive:
		bgCol = pal.Accent.Alpha(0.18)
		bdCol = pal.Accent.Alpha(0.56)
		hasBorder = true
		hoverBG = pal.Accent.Alpha(0.26)
		pressBG = pal.Accent.Alpha(0.26)
	case p.SidebarFloating:
		if theme.GlassShellEnabled() {
			bgCol = pal.Glass(false).CapsuleActiveBG
		} else {
			bgCol = pal.Selected
		}
	}
	blockui.AnimateSurfaceColors(btn, bgCol, bdCol, hasBorder)
	btn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pressBG)))
	blockui.TactileButton(btn, false, false, false)

	iconColors := pal.DuoIconColors(pal.TextSecondary)
	if cueActive || p.SidebarFloating {
		iconColors = pal.DuoIconColors(pal.Accent)
	}
	playIconHover := cueActive && elapsedMs < nudgeEnd

	labelText := theme.Tr("展开", "Expand")
	labelFullW := theme.SidebarExpandCueLabelWidthZH
	if labelText == "Expand" {
		labelFullW = theme.SidebarExpandCueLabelWidthEN
	}

	btn.Children(func() {
		iconWrap := ui.Box().Style(style.Width(theme.IconChrome), style.Height(theme.IconChrome), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
		if cueActive && cueSig != nil && !reduceMotion {
			iconWrap.Style(style.Dynamic(func() style.Attr {
				return style.X(sidebarCueArrowNudge(cueSig.Get(), nudgeStart, nudgeDur))
			}))
		} else if cueActive {
			if nudgeX := sidebarCueArrowNudge(elapsedMs, nudgeStart, nudgeDur); nudgeX != 0 {
				iconWrap.Style(style.X(nudgeX))
			}
		}
		iconWrap.Children(func() {
			icons.DrawAnimated(glyph, theme.IconChrome, iconColors, playIconHover)
		})

		if cueActive {
			labelRow := ui.Row().Key("sidebar-toggle-pill-label").Style(style.Height(theme.ChromeBoxSize), style.NoShrink(true), style.Align(style.Center), style.Overflow(style.Clip))
			if cueSig != nil && !reduceMotion {
				labelRow.Style(style.Dynamic(func() style.Attr {
					pp := pillProgressAt(cueSig.Get())
					ta := min(max((pp-0.15)/0.85, 0), 1)
					return style.Of(style.Width(labelFullW*pp), style.Opacity(ta))
				}))
			} else {
				ta := min(max((pillP-0.15)/0.85, 0), 1)
				labelRow.Style(style.Width(labelFullW*pillP), style.Opacity(ta))
			}
			labelRow.Children(func() {
				ui.Box().Style(style.Width(theme.Space4), style.NoShrink(true))
				ui.Text(labelText).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
					theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
			})
		}
	})
	if cueActive && !reduceMotion {
		cueAt := p.SidebarExpandCueAt
		accent := pal.Accent
		btn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			elMs := float32(painter.Now().Sub(cueAt).Seconds() * 1000)
			if elMs < 0 {
				elMs = 0
			}
			if cueSig != nil {
				clamped := min(elMs, activeMotionEnd)
				if clamped != cueSig.Peek() {
					blockui.PostSignalSet(c, cueSig, clamped)
				}
			}
			if elMs >= ringStart && elMs <= ringEnd {
				u := (elMs - ringStart) / ringDur
				inv := 1 - u
				e := 1 - inv*inv*inv
				ex := (r.W*0.14 + 3) * e
				ey := (r.H * 0.26) * e
				ringRect := ui.Rect{
					X: r.X - ex,
					Y: r.Y - ey,
					W: r.W + ex*2,
					H: r.H + ey*2,
				}
				alpha := 0.78 * (1 - e)
				if alpha > 0.005 {
					painter.Border(ringRect, accent.Alpha(alpha), theme.SidebarExpandCueRingWidth, theme.RadiusMD+ey*0.35)
				}
			}
			if elMs < activeMotionEnd {
				painter.AnimationFrame()
			}
		})
	}
	if p.OnToggleSidebar != nil {
		btn.OnClick(func() { p.OnToggleSidebar() })
	}
}

func sidebarCueArrowNudge(elapsedMs, startMs, durMs float32) float32 {
	if elapsedMs < startMs || elapsedMs > startMs+durMs || durMs <= 0 {
		return 0
	}
	u := (elapsedMs - startMs) / durMs
	smooth := func(t float32) float32 {
		if t <= 0 {
			return 0
		}
		if t >= 1 {
			return 1
		}
		return t * t * (3 - 2*t)
	}
	switch {
	case u < 0.28:
		return 2.4 * smooth(u/0.28)
	case u < 0.52:
		return 2.4 * (1 - smooth((u-0.28)/0.24))
	case u < 0.74:
		return 2.0 * smooth((u-0.52)/0.22)
	default:
		return 2.0 * (1 - smooth((u-0.74)/0.26))
	}
}
