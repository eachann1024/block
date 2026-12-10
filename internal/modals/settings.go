package modals

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"block/internal/files"
	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/systemintegration"
	"block/internal/theme"
	internalui "block/internal/ui"
	"block/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	defaultSearchShortcut  = "cmd-shift-k"
	defaultQuickShortcut   = "alt-n"
	pluginShortcutDisabled = "-"
	globalShortcutDisabled = "none"
)

// PluginCommandShortcutAction returns the CustomShortcuts key for a plugin command.
func PluginCommandShortcutAction(pluginID, commandID string) string {
	return TabPluginPrefix + pluginID + "/" + commandID
}

// IsPluginCommandShortcutAction reports whether action refers to a plugin command shortcut.
func IsPluginCommandShortcutAction(action string) bool {
	return strings.HasPrefix(action, TabPluginPrefix)
}

// EffectivePluginCommandShortcut returns the active shortcut chord for a plugin
// command, applying user overrides from AppState.CustomShortcuts.
func EffectivePluginCommandShortcut(st model.AppState, pluginID, commandID, defaultShortcut string) string {
	if st.CustomShortcuts != nil {
		if raw, ok := st.CustomShortcuts[PluginCommandShortcutAction(pluginID, commandID)]; ok {
			v := strings.TrimSpace(raw)
			if v == pluginShortcutDisabled {
				return ""
			}
			if v != "" {
				return v
			}
		}
	}
	return strings.TrimSpace(defaultShortcut)
}

type shortcutActionSpec struct {
	action   string
	buttonID string
	def      string
	zh       string
	en       string
}

var shortcutActionSpecs = []shortcutActionSpec{
	{action: "global_summon", buttonID: "settings-rec-search", def: defaultSearchShortcut, zh: "全局唤出", en: "Global Summon"},
	{action: "quick_note", buttonID: "settings-rec-quick", def: defaultQuickShortcut, zh: "速记小窗", en: "Quick Note"},
	{action: "search", buttonID: "settings-rec-inapp-search", def: "cmd-k", zh: "搜索笔记", en: "Search Notes"},
	{action: "find", buttonID: "settings-keycap-find", def: "cmd-f", zh: "页内查找", en: "Find in Page"},
	{action: "new_note", buttonID: "settings-rec-new-note", def: "cmd-n", zh: "新建笔记", en: "New Note"},
	{action: "toggle_sidebar", buttonID: "settings-rec-sidebar", def: "alt-b", zh: "显示或隐藏侧栏", en: "Toggle Sidebar"},
	{action: "toggle_ai", buttonID: "settings-rec-ai", def: "cmd-j", zh: "AI Agent 面板", en: "AI Agent Panel"},
	{action: "export_image", buttonID: "settings-rec-export", def: "cmd-shift-e", zh: "导出与生成图片", en: "Export & Image"},
}

// AllShortcutDefaults returns a fresh map of every customizable shortcut action ID to its default chord.
func AllShortcutDefaults() map[string]string {
	out := make(map[string]string, len(shortcutActionSpecs))
	for _, spec := range shortcutActionSpecs {
		out[spec.action] = spec.def
	}
	return out
}

// EffectiveShortcut returns the active shortcut chord for `action`, falling back to its default.
func EffectiveShortcut(st model.AppState, action string) string {
	switch action {
	case "global_summon":
		if v := strings.TrimSpace(st.ShortcutSearch); v != "" {
			if strings.EqualFold(v, globalShortcutDisabled) {
				return ""
			}
			return v
		}
		if st.CustomShortcuts != nil {
			if v := strings.TrimSpace(st.CustomShortcuts[action]); v != "" {
				if strings.EqualFold(v, globalShortcutDisabled) {
					return ""
				}
				return v
			}
		}
		return defaultSearchShortcut
	case "quick_note":
		if v := strings.TrimSpace(st.ShortcutQuick); v != "" {
			if strings.EqualFold(v, globalShortcutDisabled) {
				return ""
			}
			return v
		}
		if st.CustomShortcuts != nil {
			if v := strings.TrimSpace(st.CustomShortcuts[action]); v != "" {
				if strings.EqualFold(v, globalShortcutDisabled) {
					return ""
				}
				return v
			}
		}
		return defaultQuickShortcut
	case "performance":
		return "cmd-shift-m"
	default:
		if st.CustomShortcuts != nil {
			if v := strings.TrimSpace(st.CustomShortcuts[action]); v != "" {
				return v
			}
		}
		for _, spec := range shortcutActionSpecs {
			if spec.action == action {
				return spec.def
			}
		}
		return ""
	}
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// Manager owns the full-window Settings page and every modal overlay in Block.
type Manager struct {
	dataDir string
	host    model.WorkspaceHost

	// Injectable callbacks for host state, AI settings, search, history, diff, and export.
	GetState              func() model.AppState
	OnStateChanged        func(func(*model.AppState))
	RenderAISettings      func()
	AIEnabled             func() bool
	PluginHost            PluginSettingsHost
	SidebarWidth          *float32
	OnSidebarWidthChanged func(float32)
	OnForgetNotebook      func(string)
	SearchFn              func(query string, allNotebooks bool) ([]model.SearchHit, error)
	// SearchShortcutFn 执行搜索框开着时按下的 App 快捷键（搜索框已先收起）。
	SearchShortcutFn func(action string)
	// OnStepAppZoom steps the global app UI zoom (+1 / -1) without closing the search modal.
	OnStepAppZoom func(delta int)
	ListHistoryFn func(notePath string) ([]model.HistorySnapshot, error)
	// DiagnosticSummaryFn describes the app's state for the top of the log a
	// feedback report carries. Called on the UI thread.
	DiagnosticSummaryFn func() []string
	ReadHistoryFn       func(notePath, snapID string) (string, error)
	DiffLinesFn         func(oldText, newText string) []model.DiffLine
	ExportFn            func(format model.ExportFormat, outPath string) error
	// FeedbackSubmitFn, when set, replaces the real upload with one synchronous
	// call (tests and smoke runs); attachments and the log are not sent.
	FeedbackSubmitFn func(category, message, contact string) error
	// FeedbackNoticeFn shows a toast for a report that finished in the background.
	FeedbackNoticeFn func(message, tone string)

	fallbackState model.AppState

	// Settings page state.
	settingsOpen           bool
	settingsTab            string
	storeVisible           atomic.Bool
	shortcutScope          int
	recordingShortcut      string
	justRecordedPasses     int
	shortcutConflictNotice string
	fontPickerOpen         string
	fontTriggerRects       map[string]ui.Rect
	fontTriggerSigs        map[string]*ui.Signal[ui.Rect]
	fontQuery              string
	fontCursor             int
	fontScrollToCursor     bool
	fontFamilies           []ui.FontFamily
	fontFamiliesEpoch      uint64
	fontCache              fontPickerCache
	fontScroll             *ui.ScrollState
	assetsDraft            string
	folderRuleDraft        string
	folderRuleAdding       bool
	searchIgnorePicker     internalui.DropdownSelectState
	searchIgnoreDir        string
	searchIgnoreDirs       []searchIgnoreEntry
	searchIgnoreLoaded     string
	regexRuleDraft         string
	folderRuleError        string
	regexRuleError         string
	advancedRulesOpen      bool
	settingsScroll         *ui.ScrollState
	settingsSidebarScroll  *ui.ScrollState
	storeScroll            *ui.ScrollState
	storeDetailScroll      *ui.ScrollState
	wasStoreDetail         bool
	settingsFocusHandle    ui.Element
	fontSearchHandle       *ui.TextInputElement
	defaultMdAppMu         sync.Mutex
	defaultMdAppIsDefault  bool
	defaultMdAppBusy       bool

	// Performance modal state.
	perfOffset     ui.Point
	perfMu         sync.Mutex
	perfOpen       bool
	perfCancel     chan struct{}
	perfCategories []PerfCategory
	perfCPU        float64
	perfRSS        uint64
	perfSamples    int
	perfLastScan   string
	perfScanErr    string
	perfTreemap    internalui.TreemapState
	perfState      perfExtraState

	// Search modal state.
	searchPalette        searchPaletteState
	onOpenSearchHit      func(hit model.SearchHit)
	searchOpen           bool
	searchQuery          string
	searchLastQuery      string
	searchAllNB          bool
	searchHits           []model.SearchHit
	searchSelected       int
	searchErr            string
	searchInputHandle    *ui.TextInputElement
	searchDialogW        float32
	searchDialogH        float32
	searchDialogResizing bool
	searchDialogDirty    bool

	// About modal state.
	aboutOpen        bool
	aboutCopiedAt    time.Time
	aboutCopiedTimer *time.Timer

	// Feedback modal state.
	feedbackOpen     bool
	feedbackCategory string
	feedbackMessage  string
	feedbackContact  string
	feedbackErr      string
	fb               feedbackUI

	// History modal state.
	historyOpen           bool
	historyNotePath       string
	historyCurrentContent string
	historySnapshots      []model.HistorySnapshot
	historySelectedID     string
	historySnapContent    string
	historyDiffLines      []model.DiffLine
	historyRowHeights     []float32
	historyMode           string // "diff" | "clean"
	historyConfirmRestore bool
	historyErr            string
	historyScroll         *ui.ScrollState

	// Export modal state.
	exportOpen        bool
	exportNotePath    string
	exportFormat      model.ExportFormat
	exportTheme       string
	exportIncludeMeta bool
	exportOutPath     string
	exportBusy        bool
	exportStatus      string
	exportErr         string

	// Updater modal state.
	Updater               *updater.Service
	updaterOpen           bool
	updaterScroll         *ui.ScrollState
	updaterSourceMenu     internalui.DropdownSelectState
	updaterPreview        *updater.Snapshot
	updaterProgressCheck  time.Time
	updaterProgressCancel func()
}

func (m *Manager) scheduleAboutCopiedRedraw() {
	if m.aboutCopiedTimer != nil {
		m.aboutCopiedTimer.Stop()
	}
	m.aboutCopiedTimer = time.AfterFunc(1450*time.Millisecond, func() {
		if m.aboutOpen || m.settingsOpen {
			m.requestRedraw()
		}
	})
}

func ensureScrollState(slot **ui.ScrollState) *ui.ScrollState {
	if *slot == nil {
		*slot = ui.NewScrollState()
	}
	return *slot
}

// NewManager creates a modal and settings manager bound to `dataDir` and `host`.
func NewManager(dataDir string, host model.WorkspaceHost) *Manager {
	m := &Manager{
		dataDir:          dataDir,
		host:             host,
		fallbackState:    model.DefaultAppState(theme.Language()),
		settingsTab:      "appearance",
		feedbackCategory: "bug",
		fb:               feedbackUI{includeLog: true},
		historyMode:      "diff",
		exportFormat:     model.ExportMarkdown,
		exportTheme:      "current",
	}
	m.initDefaultPerfCategories()
	return m
}

func (m *Manager) currentState() model.AppState {
	if m.GetState != nil {
		return m.GetState()
	}
	return m.fallbackState
}

func (m *Manager) mutateState(fn func(*model.AppState)) {
	if fn == nil {
		return
	}
	if m.OnStateChanged != nil {
		m.OnStateChanged(fn)
	} else {
		fn(&m.fallbackState)
	}
	if m.host != nil {
		m.host.RequestRedraw()
	}
}

func (m *Manager) requestRedraw() {
	if m.host != nil {
		m.host.RequestRedraw()
	}
}

// IsSettingsOpen reports whether the full-window Settings page is currently open.
func (m *Manager) IsSettingsOpen() bool {
	return m.settingsOpen
}

// IsStoreVisible reports whether the App Store settings tab is currently open.
// Safe to call from any goroutine.
func (m *Manager) IsStoreVisible() bool {
	return m != nil && m.storeVisible.Load()
}

func (m *Manager) syncStoreVisible() {
	m.storeVisible.Store(m.settingsOpen && IsStoreTab(m.ActiveSettingsTab()))
}

// ActiveSettingsTab returns the currently active Settings tab ID.
func (m *Manager) ActiveSettingsTab() string {
	if m.settingsTab == "" {
		return "appearance"
	}
	if m.settingsTab == TabStoreInstalled {
		return TabAppStore
	}
	return m.settingsTab
}

// ActiveSettingsTabTitle returns the localized display title for the active Settings tab.
func (m *Manager) ActiveSettingsTabTitle() string {
	return m.resolveSettingsTabTitle(m.ActiveSettingsTab())
}

// IsRecordingShortcut reports whether the shortcut recorder is actively capturing keys
// (including the remainder of the frame in which a key was just captured).
func (m *Manager) IsRecordingShortcut() bool {
	return m.settingsOpen && (m.recordingShortcut != "" || m.justRecordedPasses > 0)
}

// OpenSettings opens the full-window Settings page at `tab` ("ai", "appearance", "folders", "shortcuts", "about", "app-store", or "plugin:<id>").
func (m *Manager) OpenSettings(tab string) {
	previous := ""
	if m.settingsOpen {
		previous = m.ActiveSettingsTab()
	}
	switch {
	case tab == "ai" || tab == "appearance" || tab == "folders" || tab == "shortcuts" || tab == "about":
		m.settingsTab = tab
	case tab == TabStoreInstalled:
		m.settingsTab = TabAppStore
	case IsPluginSystemTab(tab):
		m.settingsTab = tab
	default:
		m.settingsTab = "appearance"
	}
	st := m.currentState()
	if strings.TrimSpace(st.AssetsFolder) != "" {
		m.assetsDraft = st.AssetsFolder
	} else {
		m.assetsDraft = "assets"
	}
	m.recordingShortcut = ""
	m.justRecordedPasses = 0
	m.shortcutConflictNotice = ""
	m.fontPickerOpen = ""
	m.folderRuleError = ""
	m.folderRuleAdding = false
	m.searchIgnorePicker = internalui.DropdownSelectState{Borderless: true}
	m.regexRuleError = ""
	m.settingsOpen = true
	m.refreshDefaultMarkdownAppAsync()
	m.syncStoreVisible()
	m.notifySettingsTabChanged(previous, m.ActiveSettingsTab())
	m.requestRedraw()
}

// RefreshDefaultMarkdownApp re-queries the OS for whether Block is currently
// the default Markdown application and updates the Settings UI asynchronously.
func (m *Manager) RefreshDefaultMarkdownApp() {
	m.refreshDefaultMarkdownAppAsync()
}

func (m *Manager) refreshDefaultMarkdownAppAsync() {
	go func() {
		isDefault, err := systemintegration.IsDefaultMarkdownApp()
		if err != nil {
			files.LogWarnf("check default markdown app failed: %v", err)
			isDefault = false
		}
		m.defaultMdAppMu.Lock()
		m.defaultMdAppIsDefault = isDefault
		m.defaultMdAppMu.Unlock()
		m.requestRedraw()
	}()
}

func (m *Manager) setDefaultMarkdownAppAsync() {
	m.defaultMdAppMu.Lock()
	if m.defaultMdAppBusy {
		m.defaultMdAppMu.Unlock()
		return
	}
	m.defaultMdAppBusy = true
	m.defaultMdAppMu.Unlock()
	m.requestRedraw()

	go func() {
		outcome, err := systemintegration.ApplyDefaultMarkdownApp()
		isDefault, checkErr := systemintegration.IsDefaultMarkdownApp()
		if checkErr != nil {
			files.LogWarnf("check default markdown app failed: %v", checkErr)
			if err == nil && outcome == systemintegration.DefaultMarkdownAppApplied && runtime.GOOS != "windows" {
				isDefault = true
			}
		}

		m.defaultMdAppMu.Lock()
		m.defaultMdAppBusy = false
		m.defaultMdAppIsDefault = isDefault
		m.defaultMdAppMu.Unlock()

		if err != nil {
			files.LogWarnf("set default markdown app failed: %v", err)
			if m.FeedbackNoticeFn != nil {
				m.FeedbackNoticeFn(fmt.Sprintf("%s: %v", theme.Tr("设为默认失败", "Failed to set as default"), err), "error")
			}
		} else if m.FeedbackNoticeFn != nil {
			switch outcome {
			case systemintegration.DefaultMarkdownAppCancelled:
				// User dismissed the OS picker; keep quiet and refresh state.
			case systemintegration.DefaultMarkdownAppOpenedWin11Settings:
				m.FeedbackNoticeFn(theme.Tr("已在系统设置中打开 Block，请为 .md 文件选择 Block", "Opened Block in Default Apps — select Block for .md files"), "info")
			case systemintegration.DefaultMarkdownAppOpenedSystemSettings:
				if runtime.GOOS == "windows" {
					m.FeedbackNoticeFn(theme.Tr("已打开系统默认应用设置，请在按文件类型指定默认应用中为 .md 选择 Block", "Opened Default Apps settings — choose Block for .md files"), "info")
				} else {
					m.FeedbackNoticeFn(theme.Tr("已打开系统默认应用设置，请为 Markdown 文件选择 Block", "Opened Default Apps settings — choose Block for Markdown files"), "info")
				}
			default:
				if isDefault {
					m.FeedbackNoticeFn(theme.Tr("已设为默认 Markdown 应用", "Set as default Markdown app"), "success")
				} else if runtime.GOOS == "windows" {
					m.FeedbackNoticeFn(theme.Tr("尚未将 Block 设为 .md 默认应用，请在弹窗中选择 Block 并勾选始终使用", "Block is not yet the default for .md — select Block and keep Always use this app checked"), "info")
				}
			}
		}
		m.requestRedraw()
	}()
}

// CloseSettings closes the full-window Settings page and stops any active recording.
func (m *Manager) CloseSettings() {
	if !m.settingsOpen {
		return
	}
	previous := m.ActiveSettingsTab()
	m.settingsOpen = false
	m.syncStoreVisible()
	m.notifySettingsTabChanged(previous, "")
	m.recordingShortcut = ""
	m.justRecordedPasses = 0
	m.shortcutConflictNotice = ""
	m.fontPickerOpen = ""
	m.requestRedraw()
}

type settingsTabSpec struct {
	id   string
	icon icons.Icon
	zh   string
	en   string
}

var settingsTabs = []settingsTabSpec{
	{id: "appearance", icon: icons.SettingsAppearance, zh: "外观与字体", en: "Appearance & Fonts"},
	{id: "ai", icon: icons.SettingsAI, zh: "AI Agent", en: "AI Agent"},
	{id: "folders", icon: icons.SettingsFolder, zh: "文件夹", en: "Folders"},
	{id: "shortcuts", icon: icons.SettingsShortcuts, zh: "快捷键", en: "Shortcuts"},
}

func (m *Manager) resolveSettingsTabTitle(tab string) string {
	if IsPluginSystemTab(tab) {
		if m.PluginHost != nil {
			if t := strings.TrimSpace(m.PluginHost.TabTitle(tab)); t != "" {
				return t
			}
		}
		if IsStoreTab(tab) {
			return theme.Tr("应用商店", "App Store")
		}
		return strings.TrimPrefix(tab, TabPluginPrefix)
	}
	return settingsTabTitle(tab)
}

func settingsTabTitle(tab string) string {
	if tab == "about" {
		return theme.Tr("关于与隐私", "About & Privacy")
	}
	for _, spec := range settingsTabs {
		if spec.id == tab {
			return theme.Tr(spec.zh, spec.en)
		}
	}
	return theme.Tr("外观与字体", "Appearance & Fonts")
}

// RenderSettings draws the full-window Settings page (standalone layout with responsive sidebar yielding).
func (m *Manager) RenderSettings() {
	c := ui.Current()
	if !m.settingsOpen {
		return
	}
	pal := theme.Ocean()
	vpW, _ := internalui.WindowSize(c)
	if vpW <= 0 {
		vpW = 1000
	}
	sbW := theme.SidebarDefaultWidth
	if m.SidebarWidth != nil && *m.SidebarWidth > 0 {
		sbW = min(max(*m.SidebarWidth, theme.SidebarMinWidth), theme.SidebarMaxWidth)
	}
	sbW = theme.SettingsSidebarWidth(sbW, vpW)
	st := m.currentState()
	showDockedSidebar := !st.SidebarCollapsed && sbW+theme.SettingsContentFloor <= vpW+0.5

	glassShell := theme.GlassShellEnabled()
	ground := pal.ShellChrome().Ground
	glassActive := theme.WindowGlassActive(st.WindowGlassOn())
	if glassShell {
		ground = pal.Glass(glassActive).ShellBG
		if glassActive {
			c.Root().Style(style.Background(style.Transparent))
		}
	} else if glassActive {
		ground = pal.GlassGround(ground)
		c.Root().Style(style.Background(style.Transparent))
	}
	rootAttrs := []style.Attr{style.Width(style.Fill), style.Height(style.Fill), style.Background(ground)}
	if glassShell {
		rootAttrs = append(rootAttrs, style.Padding(theme.GlassShellPad), style.Gap(theme.GlassShellPad))
	}
	standaloneRoot := ui.Row().Key("settings-standalone-root").Style(rootAttrs...)
	internalui.ApplyUIFontFeatures(standaloneRoot)
	standaloneRoot.Children(func() {
		if showDockedSidebar {
			if glassShell {
				sbSlab := internalui.GlassSlabSurface(ui.Row().Key("settings-standalone-sb").Style(style.Height(style.Fill), style.NoShrink(true)), glassActive)
				sbSlab.Children(func() {
					m.RenderSettingsSidebar(false, nil)
				})
			} else {
				m.RenderSettingsSidebar(false, nil)
			}
		}
		if glassShell {
			bodyCard := internalui.Elevate(
				ui.Column().Key("settings-standalone-body").Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Radius(theme.RadiusSlab), style.Overflow(style.Clip), style.Background(pal.Glass(false).SettingsCanvasBG)),
				theme.ElevationCard,
			)
			if theme.GlassUsesOpaqueSurface(c.Preferences()) {
				bodyCard.Style(style.BorderWidth(1), style.BorderColor(pal.Glass(false).PaperBorder))
			}
			bodyCard.Children(func() {
				m.renderSettingsBody(false, nil, true)
			})
		} else {
			m.renderSettingsBody(false, nil, true)
		}
	})
}

// RenderSettingsSidebar draws the left category navigation column (docked or inside the narrow floating drawer),
// matching Settings.dc.html.
func (m *Manager) RenderSettingsSidebar(isDrawer bool, onDismissDrawer func()) {
	c := ui.Current()
	if !m.settingsOpen {
		return
	}
	pal := theme.Ocean()
	chrome := pal.ShellChrome()
	tab := m.ActiveSettingsTab()
	sbW := theme.SidebarDefaultWidth
	if m.SidebarWidth != nil && *m.SidebarWidth > 0 {
		sbW = min(max(*m.SidebarWidth, theme.SidebarMinWidth), theme.SidebarMaxWidth)
	}
	winW, _ := internalui.WindowSize(c)
	if winW <= 0 {
		winW = 1000
	}
	if !isDrawer {
		sbW = theme.SettingsSidebarWidth(sbW, winW)
	}

	glassShell := theme.GlassShellEnabled()
	styleNavRow := func(btn ui.Element, active bool) {
		if glassShell {
			internalui.GlassListRowSurface(btn, active, false)
		} else if active {
			btn.Style(style.Background(pal.Selected), style.BorderWidth(1), style.BorderColor(style.Transparent))
		} else {
			btn.Style(
				style.BorderWidth(0.5),
				style.BorderColor(style.Transparent),
				style.Hover(style.Background(pal.Hover)),
				style.Pressed(style.Background(pal.Hover)),
			)
		}
		internalui.TactileCard(btn, false, false, active, false)
	}
	footerPadLeft := theme.Space12
	if glassShell {
		footerPadLeft = theme.Space8
	}

	// The docked slot and its open/close motion belong to the workspace shell.
	wrap := ui.Row().Key("settings-sidebar-wrap").Style(style.NoShrink(true), style.Height(style.Fill))
	internalui.ApplyUIFontFeatures(wrap)
	wrap.Children(func() {
		colAttrs := []style.Attr{style.Height(style.Fill), style.NoShrink(true)}
		if !isDrawer && m.SidebarWidth != nil {
			sbWSig := internalui.ResizeWidthSignal("settings-sidebar-resize", sbW)
			colAttrs = append(colAttrs, style.Dynamic(func() style.Attr { return style.Width(sbWSig.Get()) }))
		} else {
			colAttrs = append(colAttrs, style.Width(sbW))
		}
		if isDrawer && !glassShell {
			colAttrs = append(colAttrs, style.Background(pal.Sidebar))
		}
		col := ui.Column().Key("settings-sidebar").Style(colAttrs...)
		col.Children(func() {
			sbScrollState := ensureScrollState(&m.settingsSidebarScroll)
			sbScroll := internalui.Scroll(sbScrollState).Key("settings-sidebar-scroll").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill))
			internalui.ScrollEdgeFade(sbScroll, sbScrollState, 0)
			sbScroll.Children(func() {
				sbPadTop, sbPadLeft := theme.Space4, theme.Space12
				if glassShell {
					sbPadTop, sbPadLeft = 0, theme.Space8
				}
				ui.Column().Style(style.Width(style.Fill), style.Padding(sbPadTop, theme.Space8, theme.Space8, sbPadLeft), style.Gap(theme.Space2)).Children(func() {
					backRow := ui.ButtonBase().Key("settings-sidebar-back").Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space8), style.Margin(0, 0, theme.Space8, 0), style.Align(style.Center), style.Justify(style.Start), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).Label(theme.Tr("返回", "Back"))
					backFG := pal.TextSecondary
					if glassShell {
						styleNavRow(backRow, false)
					} else {
						internalui.AnimateSurfaceColors(backRow, style.Transparent, style.Transparent, false)
						backRow.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
					}
					internalui.TactileCard(backRow, false, false, false, false)
					backRow.Children(func() {
						icons.DrawAnimated(icons.ArrowLeft, theme.IconAction, pal.DuoIconColors(backFG), false)
						ui.Text(theme.Tr("返回", "Back")).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(theme.WeightRegular)), style.TextColor(backFG), style.SingleLine(true))
					})
					backRow.OnClick(func() {
						m.CloseSettings()
					})

					for i, spec := range settingsTabs {
						tabID := spec.id
						active := tab == tabID
						navID := "settings-tab-" + tabID
						title := theme.Tr(spec.zh, spec.en)
						btn := ui.ButtonBase().Key(navID).Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.Start), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), internalui.CascadeRowTransition(i)).
							Label(title)
						styleNavRow(btn, active)
						btn.Children(func() {
							ic := pal.DuoIconColors(pal.TextSecondary)
							if active {
								ic = pal.DuoIconColors(pal.Text)
							}
							icons.DrawAnimated(spec.icon, theme.IconAction, ic, active)
							col := pal.TextSecondary
							weight := theme.WeightRegular
							if active {
								col = pal.Text
								weight = theme.WeightControl
							}
							ui.Text(title).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						})
						btn.OnClick(func() {
							if isDrawer && onDismissDrawer != nil {
								onDismissDrawer()
							}
							m.selectSettingsTab(tabID)
						})
					}

					if m.PluginHost != nil {
						pluginNavs := m.PluginHost.NavEntries()
						if len(pluginNavs) > 0 {
							ui.Box().Key("settings-plugin-divider").Style(style.Width(style.Fill), style.Height(theme.Space8))
							baseIdx := len(settingsTabs)
							installedHeaderRendered := false
							renderInstalledHeader := func() {
								if installedHeaderRendered {
									return
								}
								installedHeaderRendered = true
								ui.Box().Key("settings-store-divider").Style(style.Width(style.Fill), style.Height(theme.Space8))
								ui.Row().Key("settings-installed-header").Style(style.Width(style.Fill), style.Height(theme.SettingsSectionTitleH), style.Padding(0, theme.Space4, 0, theme.Space8), style.Gap(theme.Space6), style.Align(style.Center)).Children(func() {
									ui.Text(theme.Tr("已安装", "Installed")).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
										theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
									ui.Text(strconv.Itoa(m.PluginHost.InstalledCount())).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
										theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.Grow(1))
									addBtn := internalui.IconButton(icons.Plus, internalui.IconButtonOptions{
										ID:       "settings-installed-add",
										Label:    theme.Tr("安装插件", "Install plugins"),
										Tooltip:  theme.Tr("安装插件", "Install plugins"),
										Variant:  internalui.IconPlain,
										IconSize: theme.IconAction,
									})
									addBtn.OnClick(func() {
										if isDrawer && onDismissDrawer != nil {
											onDismissDrawer()
										}
										m.selectSettingsTab(TabAppStore)
									})
								})
							}
							for j, entry := range pluginNavs {
								ent := entry
								if strings.HasPrefix(ent.TabID, TabPluginPrefix) {
									renderInstalledHeader()
								}
								active := tab == ent.TabID
								navID := "settings-tab-" + ent.TabID
								btn := ui.ButtonBase().Key(navID).Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.Start), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), internalui.CascadeRowTransition(baseIdx+j)).
									Label(ent.Title)
								styleNavRow(btn, active)
								isPlugin := strings.HasPrefix(ent.TabID, TabPluginPrefix)
								disabled := isPlugin && !ent.StatusDot
								iconSize := theme.IconAction
								if isPlugin {
									iconSize = theme.IconRow
								}
								btn.Children(func() {
									lit := ent.Lit || active
									ic := pal.DuoIconColors(pal.TextSecondary)
									if disabled && !active {
										ic = pal.DuoIconColors(pal.Placeholder)
										lit = false
									} else if lit {
										ic = pal.DuoIconColors(pal.Text)
									}
									if ent.DrawIcon != nil {
										if disabled {
											ui.Box().Style(style.NoShrink(true), style.Opacity(theme.DisabledOpacity)).Children(func() {
												ent.DrawIcon(iconSize, ic, lit)
											})
										} else {
											ent.DrawIcon(iconSize, ic, lit)
										}
									}
									col := pal.TextSecondary
									weight := theme.WeightRegular
									if disabled && !active {
										col = pal.Placeholder
									} else if active {
										col = pal.Text
										weight = theme.WeightControl
									}
									ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space6), style.Align(style.Center)).Children(func() {
										ui.Text(ent.Title).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…"))
										if ent.Beta {
											betaCol := pal.TextSecondary
											if disabled {
												betaCol = pal.Placeholder
											}
											ui.Text("Beta").Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
												theme.WeightRegular)), style.TextColor(betaCol), style.SingleLine(true), style.NoShrink(true))
										}
									})
									if ent.UpdateCount > 0 {
										ui.Row().Style(style.Height(theme.Space16), style.MinWidth(theme.Space16), style.Padding(0, theme.Space4, 0, theme.Space4), style.Justify(style.Center), style.Align(style.Center), style.Radius(theme.RadiusPill), style.Background(pal.Accent), style.NoShrink(true)).Children(func() {
											ui.Text(strconv.Itoa(ent.UpdateCount)).Style(style.FontSize(theme.FontMicro), style.LineHeight(1), style.FontWeight(style.Weight(
												theme.WeightControl)), style.TextColor(pal.AccentText), style.SingleLine(true), style.NoShrink(true))
										})
									} else if ent.CountText != "" {
										ui.Text(ent.CountText).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
											theme.WeightMono)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
									} else if isPlugin && ent.Starting {
										ui.Spinner().Style(style.FontSize(theme.IconMicro), style.TextColor(pal.Accent))
									} else if isPlugin && ent.HasError {
										ui.Text(theme.Tr("失败", "Failed")).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.Danger), style.SingleLine(true), style.NoShrink(true))
									} else if isPlugin && ent.Delisted {
										ui.Row().Style(style.Height(theme.Space20), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusPill), style.Background(pal.WarningSurface), style.NoShrink(true)).Children(func() {
											ui.Box().Style(style.Width(theme.UpdaterBadgeDotSize), style.Height(theme.UpdaterBadgeDotSize), style.Radius(theme.RadiusPill), style.Background(pal.Warning))
											ui.Text(theme.Tr("已下架", "Delisted")).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
												theme.WeightControl)), style.TextColor(pal.Warning), style.SingleLine(true), style.NoShrink(true))
										})
									} else if disabled {
										status := ent.DisabledLabel
										if status == "" {
											status = theme.Tr("未启用", "Disabled")
										}
										ui.Row().Style(style.Height(theme.Space20), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusPill), style.Background(pal.WarningSurface), style.NoShrink(true)).Children(func() {
											ui.Box().Style(style.Width(theme.UpdaterBadgeDotSize), style.Height(theme.UpdaterBadgeDotSize), style.Radius(theme.RadiusPill), style.Background(pal.Warning))
											ui.Text(status).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
												theme.WeightControl)), style.TextColor(pal.Warning), style.SingleLine(true), style.NoShrink(true))
										})
									}
								})
								btn.OnClick(func() {
									if isDrawer && onDismissDrawer != nil {
										onDismissDrawer()
									}
									m.selectSettingsTab(ent.TabID)
								})
							}
							if !installedHeaderRendered {
								renderInstalledHeader()
							}
						}
					}
				})
			})
			ui.Column().Key("settings-about-footer").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(theme.Space8, theme.Space8, theme.Space8, footerPadLeft), style.Gap(theme.Space8)).Children(func() {
				active := tab == "about"
				navID := "settings-tab-about"
				title := theme.Tr("关于与隐私", "About & Privacy")
				btn := ui.ButtonBase().Key(navID).Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.Start), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).
					Label(title)
				styleNavRow(btn, active)
				btn.Children(func() {
					ic := pal.DuoIconColors(pal.TextSecondary)
					if active {
						ic = pal.DuoIconColors(pal.Text)
					}
					icons.DrawAnimated(icons.ShieldCheck, theme.IconAction, ic, active)
					col := pal.TextSecondary
					weight := theme.WeightRegular
					if active {
						col = pal.Text
						weight = theme.WeightControl
					}
					ui.Text(title).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
				btn.OnClick(func() {
					if isDrawer && onDismissDrawer != nil {
						onDismissDrawer()
					}
					m.selectSettingsTab("about")
				})
			})
			if isDrawer && onDismissDrawer != nil {
				st := m.currentState()
				sbSpec := EffectiveShortcut(st, "toggle_sidebar")
				ui.Column().Key("settings-drawer-footer").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(theme.Space8, theme.Space8, theme.Space8, footerPadLeft), style.Gap(theme.Space8)).Children(func() {
					dismissBtn := ui.ButtonBase().Key("settings-drawer-dismiss").Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space8), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer)).
						Label(theme.Tr("收起浮窗导航", "Collapse Navigation"))
					dFG := pal.TextSecondary
					if glassShell {
						internalui.GlassControlSurface(dismissBtn, false, false, false)
					} else {
						internalui.AnimateSurfaceColors(dismissBtn, chrome.Hover, style.Transparent, false)
						dismissBtn.Style(style.Hover(style.Background(pal.Selected)), style.Pressed(style.Background(pal.Selected)))
					}
					internalui.TactileCard(dismissBtn, false, false, false, false)
					dismissBtn.Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space6), style.MinWidth(0), style.Shrink(1)).Children(func() {
							icons.DrawAnimated(icons.SidebarCollapse, theme.IconAction, pal.DuoIconColors(pal.Accent), false)
							ui.Text(theme.Tr("收起浮窗导航", "Collapse Navigation")).
								Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
									theme.WeightControl)), style.TextColor(dFG), style.SingleLine(true), style.Ellipsis("…"))
						})
						if sbSpec != "" {
							internalui.ShortcutKeycap(sbSpec)
						}
					})
					dismissBtn.OnClick(func() {
						onDismissDrawer()
					})
				})
			}
		})
		if !isDrawer && m.SidebarWidth != nil {
			// The drag works on the on-screen width; the saved preference is unscaled.
			scale := theme.SettingsSidebarScale(winW)
			minW, maxW := theme.SettingsSidebarRange(winW)
			internalui.SeamlessResizeHandle("settings-sidebar-resize", &sbW, minW, maxW, theme.SidebarDefaultWidth*scale, func(nextW float32) {
				*m.SidebarWidth = min(max(nextW/scale, theme.SidebarMinWidth), theme.SidebarMaxWidth)
				if m.OnSidebarWidthChanged != nil {
					m.OnSidebarWidthChanged(*m.SidebarWidth)
				}
			})
		}
	})
}

// RenderSettingsTitlebarLeading lets the active plugin/store tab render its own
// breadcrumb inside the window titlebar. Returns true if handled.
func (m *Manager) RenderSettingsTitlebarLeading() bool {
	if !m.settingsOpen || m.PluginHost == nil {
		return false
	}
	tab := m.ActiveSettingsTab()
	if !IsPluginSystemTab(tab) {
		return false
	}
	return m.PluginHost.RenderTitlebarLeading(tab, m.selectSettingsTab)
}

// HasSettingsTitlebarTrailing reports whether the active settings tab renders
// trailing controls in the titlebar (plugin pages, store listing and detail views).
func (m *Manager) HasSettingsTitlebarTrailing() bool {
	if !m.settingsOpen || m.PluginHost == nil {
		return false
	}
	tab := m.ActiveSettingsTab()
	if !IsPluginSystemTab(tab) {
		return false
	}
	return true
}

// SettingsTitlebarTrailingIsField reports whether the right-side titlebar
// capsule is itself a search field (the App Store listing).
func (m *Manager) SettingsTitlebarTrailingIsField() bool {
	return m.HasSettingsTitlebarTrailing() && m.PluginHost.StoreListing(m.ActiveSettingsTab())
}

// RenderSettingsTitlebarTrailing renders the unified right-side controls
// (status, primary action / running progress, compact switch, more menu) in the
// window titlebar for plugin and App Store detail tabs.
func (m *Manager) RenderSettingsTitlebarTrailing() {
	if !m.settingsOpen || m.PluginHost == nil {
		return
	}
	tab := m.ActiveSettingsTab()
	if !IsPluginSystemTab(tab) {
		return
	}
	m.PluginHost.RenderTitlebarTrailing(tab, m.selectSettingsTab)
}

// RenderSettingsTitlebarOverlays draws floating menus and error popovers owned
// by the Settings titlebar inside the top-level Overlay layer.
func (m *Manager) RenderSettingsTitlebarOverlays() {
	if !m.settingsOpen || m.PluginHost == nil {
		return
	}
	tab := m.ActiveSettingsTab()
	if !IsPluginSystemTab(tab) {
		return
	}
	m.PluginHost.RenderTitlebarOverlays(tab, m.selectSettingsTab)
}

// CloseSettingsTitlebarOverlays closes any open plugin titlebar menu/popover.
func (m *Manager) CloseSettingsTitlebarOverlays() bool {
	if m.PluginHost == nil {
		return false
	}
	return m.PluginHost.CloseTitlebarOverlays()
}

func settingsGroupGap() float32 {
	if theme.GlassShellEnabled() {
		return theme.Space20
	}
	return theme.SettingsCardGap
}

// RenderSettingsBody draws the scrollable Settings content page inside the workspace floating card.
func (m *Manager) RenderSettingsBody(drawerOpen bool, onDismissDrawer func()) {
	m.renderSettingsBody(drawerOpen, onDismissDrawer, false)
}

func (m *Manager) renderSettingsBody(drawerOpen bool, onDismissDrawer func(), showCloseBtn bool) {
	c := ui.Current()
	if !m.settingsOpen {
		return
	}
	pal := theme.Ocean()
	tab := m.ActiveSettingsTab()
	listing := m.PluginHost != nil && m.PluginHost.StoreListing(tab)
	inStoreDetail := IsStoreTab(tab) && !listing
	if inStoreDetail != m.wasStoreDetail {
		if inStoreDetail && m.storeDetailScroll != nil {
			m.storeDetailScroll.ScrollTo(0, 0)
		}
		m.wasStoreDetail = inStoreDetail
	}

	glassShell := theme.GlassShellEnabled()
	canvasBG := pal.ShellChrome().Card
	if glassShell {
		canvasBG = pal.Glass(false).SettingsCanvasBG
	}

	root := ui.Column().Key("settings-page").Style(style.Grow(1), style.MinWidth(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(canvasBG)).
		TabStop(false).FocusRing(false).Ref(&m.settingsFocusHandle)
	internalui.ApplyUIFontFeatures(root)

	// Capture keyboard for shortcut recording.
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputKeyDown || m.recordingShortcut == "" {
			return
		}
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			m.recordingShortcut = ""
			m.justRecordedPasses = 4
			m.requestRedraw()
			return
		}
		if (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0 {
			if IsPluginCommandShortcutAction(m.recordingShortcut) {
				m.clearRecordedPluginShortcut(m.recordingShortcut)
				return
			}
			if m.recordingShortcut == "global_summon" || m.recordingShortcut == "quick_note" {
				m.clearRecordedGlobalShortcut(m.recordingShortcut)
				return
			}
		}
		if spec, ok := inputEventToShortcutSpec(ev); ok {
			m.applyRecordedShortcut(m.recordingShortcut, spec)
		}
	})

	padX := theme.SettingsPagePad
	if glassShell {
		if winW, _ := internalui.WindowSize(c); winW > 0 && winW <= theme.SettingsContentMaxWidth {
			padX = theme.SettingsPagePadNarrow
		}
	} else if b := root.Bounds(); b.W > 0 && b.W < 560 {
		padX = theme.SettingsPagePadNarrow
	} else if b.W <= 0 {
		if winW, _ := internalui.WindowSize(c); winW > 0 && winW < 560 {
			padX = theme.SettingsPagePadNarrow
		}
	}

	scrollID, scroll := "settings-scroll", ensureScrollState(&m.settingsScroll)
	contentWidth, padBottom := theme.SettingsContentMaxWidth, theme.SettingsPagePadBottom
	if IsStoreTab(tab) {
		scrollID, scroll = "settings-store-detail-scroll", ensureScrollState(&m.storeDetailScroll)
	}
	if listing {
		scrollID, scroll = "settings-store-scroll", ensureScrollState(&m.storeScroll)
		contentWidth = theme.StoreContentMaxWidth
		if padX > theme.Space16 {
			padX = theme.StorePagePadding
		}
	}

	contentGap := settingsGroupGap()
	// 顶栏面包屑已显示「设置 / 页名」，页内不再重复画大标题；商店列表的搜索等控件也进顶栏右侧。
	hideBodyHeader := !showCloseBtn
	padTop := theme.SettingsPagePad
	if listing {
		padTop = theme.StorePagePadding
		contentGap = theme.Space24
		if glassShell {
			padTop = padX
		}
	} else if hideBodyHeader {
		padTop = theme.SettingsPagePad
	}
	if theme.GlassShellEnabled() && !showCloseBtn {
		padTop += theme.GlassTopOverlayClear
	}

	root.Children(func() {
		internalui.Scroll(scroll).Key(scrollID).Style(style.Grow(1), style.MinHeight(0), style.MinWidth(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(canvasBG), style.Padding(padTop, padX, padBottom, padX), style.Align(style.Center)).Children(func() {
			ui.Column().Key("settings-content").Style(style.Width(style.Fill), style.MinWidth(0), style.MaxWidth(contentWidth), style.Gap(contentGap)).Children(func() {
				if !hideBodyHeader {
					ui.Column().Key("settings-header-wrap").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space6)).Children(func() {
						header := ui.Row().Key("settings-header").Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space12))
						header.Children(func() {
							titleAttrs := []style.Attr{style.Gap(theme.Space12), style.Align(style.Center)}
							if listing {
								titleAttrs = append(titleAttrs, style.Shrink(0))
							} else {
								titleAttrs = append(titleAttrs, style.Grow(1), style.MinWidth(0))
							}
							title := ui.Row().Style(titleAttrs...)
							title.Children(func() {
								innerAttrs := []style.Attr{style.Gap(theme.Space8), style.Align(style.Center)}
								if !listing {
									innerAttrs = append(innerAttrs, style.Grow(1), style.MinWidth(0))
								}
								titleInner := ui.Row().Style(innerAttrs...)
								titleInner.Children(func() {
									titleSize, titleLine := theme.FontHeading, theme.LineHeading
									if listing || glassShell {
										titleSize, titleLine = theme.FontSettingsTitle, theme.LineSettingsTitle
									}
									ui.Text(m.resolveSettingsTabTitle(tab)).Style(style.FontSize(titleSize), style.FixedLineHeight(titleLine), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…"))
									if IsPluginSystemTab(tab) && m.PluginHost != nil && m.PluginHost.TabIsBeta(tab) {
										internalui.BetaBadge(false)
									}
								})
							})
							hasExtras := IsPluginSystemTab(tab) && m.PluginHost != nil
							if hasExtras || showCloseBtn {
								extrasAttrs := []style.Attr{style.Gap(theme.Space8), style.Align(style.Center), style.NoShrink(true)}
								if listing {
									extrasAttrs = append(extrasAttrs, style.Grow(1), style.MinWidth(0), style.Shrink(1), style.Justify(style.End))
								}
								extras := ui.Row().Style(extrasAttrs...)
								extras.Children(func() {
									if hasExtras {
										m.PluginHost.RenderHeaderExtras(tab, m.selectSettingsTab)
									}
									if showCloseBtn {
										backBtn := internalui.IconButton(icons.Close, internalui.IconButtonOptions{
											ID:       "settings-back",
											Label:    theme.Tr("返回", "Back"),
											Tooltip:  theme.Tr("关闭设置", "Close Settings"),
											Variant:  internalui.IconChrome,
											IconSize: theme.IconInline,
										})
										backBtn.OnClick(func() {
											m.CloseSettings()
										})
									}
								})
							}
						})
					})
				}

				ui.Column().Key("settings-tab-stage-"+tab).Style(style.Width(style.Fill), style.MinWidth(0), internalui.SurfaceStageTransition()).Children(func() {
					switch tab {
					case "ai":
						m.renderSettingsAITab()
					case "appearance":
						m.renderSettingsAppearanceTab()
					case "folders":
						m.renderSettingsFoldersTab()
					case "shortcuts":
						m.renderSettingsShortcutsTab()
					case "about":
						m.renderSettingsAboutTab()
					default:
						if IsPluginSystemTab(tab) && m.PluginHost != nil {
							m.PluginHost.RenderTabBody(tab, m.selectSettingsTab)
							if pluginID, ok := strings.CutPrefix(tab, TabPluginPrefix); ok && pluginID != "" {
								m.renderPluginShortcutsSection(pluginID)
							}
						}
					}
				})
			})
		})
		if glassShell && !theme.GlassUsesOpaqueSurface(c.Preferences()) {
			ui.Show(func() bool { return scroll.Y() < scroll.MaxY()-0.5 }, func() {
				internalui.GlassBottomScrollEdge("settings-bottom-scroll-edge", canvasBG, theme.Space16).Style(style.ZIndex(4))
			})
		}
	})

	if m.fontPickerOpen != "" {
		m.renderFontPickerOverlay()
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		if m.recordingShortcut != "" || m.justRecordedPasses != 0 || (m.PluginHost != nil && m.PluginHost.IsStoreLightboxOpen()) {
			return
		}
		switch {
		case m.fontPickerOpen != "":
			m.fontPickerOpen = ""
			m.requestRedraw()
		case m.searchIgnorePicker.Open:
			m.searchIgnorePicker.Open = false
			m.requestRedraw()
		case m.folderRuleAdding:
			m.folderRuleAdding = false
			m.folderRuleDraft = ""
			m.folderRuleError = ""
			m.requestRedraw()
		case m.CloseSettingsTitlebarOverlays():
			m.requestRedraw()
		case drawerOpen && onDismissDrawer != nil:
			onDismissDrawer()
		default:
			m.CloseSettings()
		}
	})
	if m.justRecordedPasses > 0 {
		m.justRecordedPasses--
	}
}

func (m *Manager) selectSettingsTab(tab string) {
	if tab == TabStoreInstalled {
		tab = TabAppStore
	}
	previous := m.ActiveSettingsTab()
	m.recordingShortcut = ""
	m.justRecordedPasses = 0
	m.shortcutConflictNotice = ""
	m.fontPickerOpen = ""
	m.searchIgnorePicker.Open = false
	m.settingsTab = tab
	m.syncStoreVisible()
	if previous == tab && IsStoreTab(tab) && m.PluginHost != nil && !m.PluginHost.StoreListing(tab) {
		m.PluginHost.SettingsTabChanged(previous, tab)
		m.requestRedraw()
		return
	}
	m.notifySettingsTabChanged(previous, tab)
	m.requestRedraw()
}

func (m *Manager) notifySettingsTabChanged(previous, current string) {
	if previous == current {
		return
	}
	if IsStoreTab(current) && m.storeScroll != nil {
		m.storeScroll.ScrollTo(0, 0)
	}
	if m.PluginHost != nil {
		m.PluginHost.SettingsTabChanged(previous, current)
	}
}

func (m *Manager) renderSettingsAITab() {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .Gap(settingsGroupGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("settings-ai-body").Style(style.Width(style.Fill), style.Gap(settingsGroupGap())).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.RenderAISettings != nil {
			m.RenderAISettings()
		} else {
			internalui.SettingsGroup(theme.Tr("AI Agent", "AI Agent"), nil, func() {
				internalui.SettingsRowFrame(ui.Row()).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(theme.Tr("在工作区接入 AI 提供商与模型配置。", "Configure AI providers and model backends in the workspace.")).
						Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
				})
			})
		}
		if m.PluginHost != nil {
			m.PluginHost.RenderSettingsSections("ai", m.selectSettingsTab)
		}
	})
}

func (m *Manager) renderSettingsAppearanceTab() {
	c := ui.Current()
	pal := theme.Ocean()
	st := m.currentState()

	// TODO(mygo 1.0): .Gap(settingsGroupGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("settings-appearance-body").Style(style.Width(style.Fill), style.Gap(settingsGroupGap())).Children(func() {
		// Card 1: Theme & Language (app_settings_tabs.rs:64-66).
		internalui.SettingsGroup(theme.Tr("主题与语言", "Theme & Language"), nil, func() {
			curTheme := st.Theme
			if curTheme == "" {
				curTheme = theme.CurrentThemeMode()
			}
			themeIdx := 0
			switch curTheme {
			case model.ThemeLight:
				themeIdx = 1
			case model.ThemeDark:
				themeIdx = 2
			}
			internalui.SettingsRow(theme.Tr("外观主题", "Theme"), func() {
				internalui.SettingsSegmented("settings-theme-seg", &themeIdx, []internalui.SegmentOption{
					{ID: "settings-theme-system", Label: theme.Tr("跟随系统", "System")},
					{ID: "settings-theme-light", Label: theme.Tr("浅色", "Light")},
					{ID: "settings-theme-dark", Label: theme.Tr("深色", "Dark")},
				}, func(idx int) {
					modes := []model.ThemeMode{model.ThemeSystem, model.ThemeLight, model.ThemeDark}
					if idx < 0 || idx >= len(modes) {
						return
					}
					picked := modes[idx]
					sysDark := c.Theme().Dark
					if mygo.App.IsReady() {
						sysDark = mygo.Theme.IsDark()
					}
					theme.SetThemeMode(picked, sysDark)
					if mygo.App.IsReady() {
						switch picked {
						case model.ThemeDark:
							mygo.Theme.SetSource(mygo.ThemeDark)
						case model.ThemeLight:
							mygo.Theme.SetSource(mygo.ThemeLight)
						default:
							mygo.Theme.SetSource(mygo.ThemeSystem)
						}
					}
					m.mutateState(func(s *model.AppState) {
						s.Theme = picked
					})
				})
			})

			langIdx := 0
			if theme.Language() == model.LangEn {
				langIdx = 1
			}
			internalui.SettingsRow(theme.Tr("界面语言", "Language"), func() {
				internalui.SettingsSegmented("settings-lang-seg", &langIdx, []internalui.SegmentOption{
					{ID: "settings-lang-zh", Label: "简体中文"},
					{ID: "settings-lang-en", Label: "English"},
				}, func(idx int) {
					langs := []model.LanguageMode{model.LangZh, model.LangEn}
					if idx < 0 || idx >= len(langs) {
						return
					}
					picked := langs[idx]
					theme.SetLanguage(picked)
					m.mutateState(func(s *model.AppState) {
						s.Language = picked
					})
				})
			})

			density := st.BrandDeco.EffectiveDensity()
			decoOn := st.BrandDeco.Mode != model.BrandDecoOff
			decoVal := "calm"
			switch {
			case !decoOn:
				decoVal = "off"
			case density == model.BrandDecoDensityMinimal:
				decoVal = "minimal"
			}
			decoVals := []string{"off", "minimal", "calm"}
			decoIdx := slices.Index(decoVals, decoVal)
			internalui.SettingsRow(theme.Tr("侧栏装饰动画", "Sidebar Decoration"), func() {
				internalui.SettingsSegmented("settings-brand-deco-seg", &decoIdx, []internalui.SegmentOption{
					{ID: "settings-brand-deco-off", Label: theme.Tr("关闭", "Off")},
					{ID: "settings-brand-deco-minimal", Label: theme.Tr("简约", "Minimal")},
					{ID: "settings-brand-deco-calm", Label: theme.Tr("舒缓", "Calm")},
				}, func(idx int) {
					if idx < 0 || idx >= len(decoVals) {
						return
					}
					pickedVal := decoVals[idx]
					m.mutateState(func(s *model.AppState) {
						s.BrandDeco.Density = density
						s.BrandDeco.Motion = model.BrandDecoMotionRich
						if pickedVal == "off" {
							s.BrandDeco.Mode = model.BrandDecoOff
							return
						}
						if s.BrandDeco.Mode == model.BrandDecoOff {
							s.BrandDeco.Mode = model.BrandDecoByTime
						}
						switch pickedVal {
						case "minimal":
							s.BrandDeco.Density = model.BrandDecoDensityMinimal
						default:
							s.BrandDeco.Density = model.BrandDecoDensityCalm
						}
					})
				})
			})

			if theme.GlassShellEnabled() && theme.WindowGlassSupported() {
				glassOn := st.WindowGlassOn()
				glassLabel := theme.Tr("窗口透明", "Window Translucency")
				internalui.SettingsRow(glassLabel, func() {
					if theme.WindowGlassNeedsRestart(glassOn) {
						ui.Text(theme.Tr("重启后生效", "Applies after restart")).
							Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
					}
					internalui.Switch("settings-window-glass", glassLabel, &glassOn, func(on bool) {
						v := on
						m.mutateState(func(s *model.AppState) {
							s.WindowGlass = &v
						})
					})
				})
			}
		})

		// Card 2: Editor Typography & Fonts (app_settings_tabs.rs:67-70).
		edFont, cdFont, lh := theme.Typography()
		if strings.TrimSpace(st.EditorFont) != "" {
			edFont = st.EditorFont
		}
		if strings.TrimSpace(st.CodeFont) != "" {
			cdFont = st.CodeFont
		}
		if st.LineHeight != "" {
			lh = st.LineHeight
		}
		curEpoch := theme.FontEpoch()
		if len(m.fontFamilies) == 0 || m.fontFamiliesEpoch != curEpoch {
			m.fontFamilies = filterEditorFontFamilies(ui.FontFamilies(), edFont, cdFont)
			m.fontFamiliesEpoch = curEpoch
		}
		isDefaultBody := strings.TrimSpace(edFont) == ""
		edDisplay := strings.TrimSpace(edFont)
		if isDefaultBody {
			edDisplay = defaultBodyFontPrimary(m.fontFamilies)
		}
		cdDisplay := strings.TrimSpace(cdFont)
		if cdDisplay == "" {
			cdDisplay = resolvedCodeFontName(m.fontFamilies)
		}

		internalui.SettingsGroup(theme.Tr("编辑器", "Editor"), nil, func() {
			internalui.SettingsRow(theme.Tr("正文字体", "Body Font"), func() {
				m.fontPickerTrigger("settings-body-font-trigger", "body", edDisplay, false)
			})
			internalui.SettingsRow(theme.Tr("代码字体", "Code Font"), func() {
				m.fontPickerTrigger("settings-code-font-trigger", "code", cdDisplay, false)
			})

			lhIdx := 1
			switch lh {
			case model.LineHeightTight:
				lhIdx = 0
			case model.LineHeightLoose:
				lhIdx = 2
			}
			internalui.SettingsRow(theme.Tr("行高", "Line Height"), func() {
				internalui.SettingsSegmented("settings-lh-seg", &lhIdx, []internalui.SegmentOption{
					{ID: "settings-lh-tight", Label: theme.Tr("紧凑", "Compact")},
					{ID: "settings-lh-normal", Label: theme.Tr("标准", "Standard")},
					{ID: "settings-lh-loose", Label: theme.Tr("宽松", "Relaxed")},
				}, func(idx int) {
					modes := []model.LineHeightMode{model.LineHeightTight, model.LineHeightNormal, model.LineHeightLoose}
					if idx < 0 || idx >= len(modes) {
						return
					}
					picked := modes[idx]
					theme.SetTypography(edFont, cdFont, picked)
					m.mutateState(func(s *model.AppState) {
						s.LineHeight = picked
					})
				})
			})

			showTitle := st.ShowNoteTitleOn()
			showTitleLabel := theme.Tr("页面顶部显示标题", "Show Note Title at Top")
			internalui.SettingsRow(showTitleLabel, func() {
				internalui.Switch("settings-show-note-title", showTitleLabel, &showTitle, func(on bool) {
					v := on
					m.mutateState(func(s *model.AppState) {
						s.ShowNoteTitle = &v
					})
				})
			})
		})

		internalui.SettingsGroup(theme.Tr("系统联动", "System Integration"), nil, func() {
			internalui.SettingsRow(theme.Tr("默认 Markdown 应用", "Default Markdown App"), func() {
				m.defaultMdAppMu.Lock()
				isDefault := m.defaultMdAppIsDefault
				busy := m.defaultMdAppBusy
				m.defaultMdAppMu.Unlock()

				actionLabel := theme.Tr("设为默认", "Set as Default")
				if busy {
					if runtime.GOOS == "windows" {
						actionLabel = theme.Tr("正在打开…", "Opening…")
					} else {
						actionLabel = theme.Tr("设置中…", "Setting…")
					}
				} else if isDefault {
					actionLabel = theme.Tr("已是默认", "Default")
				}
				internalui.SettingsTextAction("settings-default-md-app", actionLabel, nil).OnClick(func() {
					m.setDefaultMarkdownAppAsync()
				})
			})

			if runtime.GOOS != "darwin" {
				autoStartOn := st.LaunchAtLogin
				autoStartLabel := theme.Tr("开机自启动", "Launch at Login")
				internalui.SettingsRow(autoStartLabel, func() {
					internalui.Switch("settings-launch-at-login", autoStartLabel, &autoStartOn, func(on bool) {
						if err := systemintegration.SetAutoStart(on); err != nil {
							files.LogWarnf("set auto start (%v) failed: %v", on, err)
						} else {
							m.mutateState(func(s *model.AppState) {
								s.LaunchAtLogin = on
							})
						}
					})
				})
			}

			if !theme.IsMacOS() {
				closeToTrayOn := st.CloseToTray
				closeToTrayLabel := theme.Tr("关闭窗口保持后台运行", "Keep Running in Background on Close")
				internalui.SettingsRow(closeToTrayLabel, func() {
					internalui.Switch("settings-close-to-tray", closeToTrayLabel, &closeToTrayOn, func(on bool) {
						m.mutateState(func(s *model.AppState) {
							s.CloseToTray = on
						})
					})
				})
			}
		})

		if m.PluginHost != nil {
			m.PluginHost.RenderSettingsSections("appearance", m.selectSettingsTab)
		}
	})
	_ = pal
}

func (m *Manager) renderSettingsAboutTab() {
	c := ui.Current()
	pal := theme.Ocean()
	uPal := pal.UpdaterColors()
	st := m.currentState()

	curVer := updater.CurrentVersion()
	relCh := updater.NormalizeReleaseChannel(st.UpdateChannel)
	instCh := updater.BuildReleaseChannel()
	waitingForStable := false
	var snap updater.Snapshot
	if m.Updater != nil {
		snap = m.Updater.Snapshot()
		curVer = snap.CurrentVersion
		if snap.ReleaseChannel != "" {
			relCh = snap.ReleaseChannel
		}
		if snap.InstalledChannel != "" {
			instCh = snap.InstalledChannel
		}
		waitingForStable = snap.WaitingForStable
	}

	ui.Column().Key("settings-about-body").Style(style.Width(style.Fill), style.Gap(settingsGroupGap())).Children(func() {
		// Card 1: Brand, Version & Updates.
		internalui.SettingsSection(func() {
			internalui.SettingsRowFrame(ui.Row().Key("settings-about-brand-row")).
				Style(style.Padding(theme.Space12, 0, theme.Space12, 0), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space12)).Children(func() {
					ui.Box().Style(style.Width(48), style.Height(48), style.Radius(theme.RadiusLG), style.Overflow(style.Clip), style.NoShrink(true)).Children(func() {
						ui.Image(func() ui.ImageSource { return aboutLogo() }).Fit(ui.Cover).Key("settings-about-emblem").Style(style.Width(style.Fill), style.Height(style.Fill))
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space4), style.Align(style.Start)).Children(func() {
						ui.Text("Block").Style(style.FontSize(theme.FontHeading), style.FixedLineHeight(theme.LineHeading), style.FontWeight(style.Weight(
							theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true))

						ui.Row().Style(style.MaxWidth(style.Percent(100)), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
							copied := !m.aboutCopiedAt.IsZero() && time.Since(m.aboutCopiedAt) < 1400*time.Millisecond
							verLabel := fmt.Sprintf("v%s", curVer)
							verFG := pal.TextSecondary
							verBG := pal.CodeBG
							verBD := pal.Hairline
							if copied {
								verLabel = fmt.Sprintf("%s v%s", theme.Tr("已复制", "Copied"), curVer)
								verFG = pal.Success
								verBG = pal.SuccessSurface
								verBD = style.Transparent
							}
							verBtn := ui.ButtonBase().Key("settings-about-version").Style(style.Padding(theme.MonoChipPadY, theme.MonoChipPadX), style.MinWidth(0), style.Shrink(1), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer)).Label(verLabel)
							if theme.GlassShellEnabled() && !copied {
								internalui.GlassControlSurface(verBtn, false, false, false)
							} else {
								internalui.AnimateSurfaceColors(verBtn, verBG, verBD, true)
								if !copied {
									verBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
								}
							}
							internalui.TactileButton(verBtn, false, false, false)
							verBtn.Children(func() {
								ui.Text(verLabel).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
									theme.WeightMono)), style.TextColor(verFG), style.MaxWidth(style.Percent(
									100)), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
							})
							verBtn.OnClick(func() {
								c.WriteClipboard("v" + curVer)
								m.aboutCopiedAt = time.Now()
								m.requestRedraw()
								m.scheduleAboutCopiedRedraw()
							})

							badgeLabel := theme.Tr("稳定版", "Stable")
							badgeBG := uPal.BadgeAccentBG
							badgeFG := uPal.BadgeAccentFG
							if instCh == updater.ReleaseNightly {
								badgeLabel = theme.Tr("每日版", "Daily")
								badgeBG = uPal.BadgeWarnBG
								badgeFG = uPal.BadgeWarnFG
							}
							badge := ui.Row().Key("settings-about-channel-badge").
								Style(style.Height(theme.Space20), style.Padding(0, theme.Space8, 0, theme.Space8), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Background(badgeBG), style.NoShrink(true))
							badge.Children(func() {
								ui.Text(badgeLabel).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
									theme.WeightControl)), style.TextColor(badgeFG), style.SingleLine(true))
							})
						})
					})
				})

				ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(func() {
					if snap.HasActionableUpdate() {
						btnLabel := fmt.Sprintf(theme.Tr("更新至 v%s", "Update to v%s"), snap.LatestVersion)
						if snap.Status == updater.StatusReady {
							btnLabel = fmt.Sprintf(theme.Tr("重启更新到 v%s", "Restart to v%s"), snap.LatestVersion)
						}
						btn := ui.ButtonBase().Key("settings-open-updater").Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer)).Label(btnLabel)
						if theme.GlassShellEnabled() {
							internalui.GlassControlSurface(btn, false, false, false)
						} else {
							btn.Style(style.Hover(style.Background(pal.Selected)), style.Pressed(style.Background(pal.Selected)))
						}
						btn.Children(func() {
							ui.Box().Style(style.Width(theme.UpdaterBadgeDotSize), style.Height(theme.UpdaterBadgeDotSize), style.NoShrink(true), style.Radius(theme.RadiusPill), style.Background(pal.Accent))
							ui.Text(btnLabel).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
								theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
						})
						btn.OnClick(func() {
							m.OpenUpdater()
						})
					} else {
						checking := snap.Status == updater.StatusChecking
						btnLabel := theme.Tr("检查更新", "Check for Updates")
						if checking {
							btnLabel = theme.Tr("正在检查…", "Checking…")
						}
						refIc := icons.Refresh
						btn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
							ID:       "settings-check-updates",
							Label:    btnLabel,
							Leading:  &refIc,
							Style:    internalui.ButtonSecondary,
							Disabled: checking,
							Loading:  checking,
							Height:   theme.HeightChrome,
							PaddingX: theme.Space10,
						})
						btn.OnClick(func() {
							m.OpenUpdater()
							if m.Updater != nil {
								m.Updater.CheckAsync(true)
							}
						})
					}
				})
			})

			chModes := []updater.ReleaseChannel{updater.ReleaseStable, updater.ReleaseNightly}
			chIdx := max(slices.Index(chModes, relCh), 0)
			internalui.SettingsRow(theme.Tr("更新通道", "Update Channel"), func() {
				internalui.SettingsSegmented("settings-update-channel-seg", &chIdx, []internalui.SegmentOption{
					{ID: "settings-upd-ch-stable", Label: theme.Tr("稳定版", "Stable")},
					{ID: "settings-upd-ch-nightly", Label: theme.Tr("每日版", "Daily")},
				}, func(idx int) {
					if idx < 0 || idx >= len(chModes) {
						return
					}
					picked := chModes[idx]
					if m.Updater != nil {
						m.Updater.SetReleaseChannel(picked)
					} else {
						m.mutateState(func(s *model.AppState) {
							s.UpdateChannel = string(picked)
						})
					}
					m.requestRedraw()
				})
			})

			hintText := ""
			showStayNightly := false
			switch {
			case relCh == updater.ReleaseNightly:
				hintText = theme.Tr("每天自动推送最新改动，可能不稳定", "Pushes new builds daily; may be unstable.")
			case waitingForStable:
				hintText = fmt.Sprintf(theme.Tr("已切回稳定版，等稳定版追上 v%s 后再更新", "Switched to Stable; updates resume once Stable reaches v%s"), curVer)
				showStayNightly = true
			}
			if hintText != "" {
				hintAttrs := []style.Attr{
					style.Width(style.Fill),
					style.MinWidth(0),
					style.Margin(0, 0, theme.Space12, 0),
					style.Padding(theme.Space10, theme.Space12),
					style.Gap(theme.Space12),
					style.Align(style.Center),
					style.Justify(style.SpaceBetween),
				}
				if theme.GlassShellEnabled() {
					hintAttrs = append(hintAttrs, style.Radius(theme.RadiusListG), style.Background(pal.Warning.Alpha(0.08)))
				} else {
					hintAttrs = append(hintAttrs, style.Radius(theme.RadiusLG), style.Background(pal.Shell))
				}
				hintRow := ui.Row().Key("settings-update-channel-hint").Style(hintAttrs...)
				hintRow.Children(func() {
					ui.Text(hintText).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0))
					if showStayNightly {
						stayBtn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
							ID:          "settings-stay-nightly",
							Label:       theme.Tr("留在每日版", "Stay on Daily"),
							Style:       internalui.ButtonSecondary,
							Height:      theme.HeightChrome,
							PaddingX:    theme.Space10,
							CompactText: true,
						})
						stayBtn.OnClick(func() {
							if m.Updater != nil {
								m.Updater.SetReleaseChannel(updater.ReleaseNightly)
							} else {
								m.mutateState(func(s *model.AppState) {
									s.UpdateChannel = string(updater.ReleaseNightly)
								})
							}
							m.requestRedraw()
						})
					}
				})
			}

			autoDownloadOn := !st.UpdateAutoDownloadOff
			if m.Updater != nil {
				autoDownloadOn = snap.AutoDownload
			}
			autoDownloadLabel := theme.Tr("自动下载更新", "Auto-download updates")
			internalui.SettingsRow(autoDownloadLabel, func() {
				internalui.TogglePill("settings-update-auto-download-pill", autoDownloadLabel, &autoDownloadOn, false, func(enabled bool) {
					if m.Updater != nil {
						m.Updater.SetAutoDownload(enabled)
					} else {
						m.mutateState(func(s *model.AppState) {
							s.UpdateAutoDownloadOff = !enabled
						})
					}
					m.requestRedraw()
				})
			})

			srcMode := updater.NormalizeSourceMode(st.UpdateSource)
			if m.Updater != nil {
				srcMode = snap.SourceMode
			}
			srcModes := []updater.SourceMode{updater.SourceAuto, updater.SourceMirror, updater.SourceGitHub}
			srcIdx := max(slices.Index(srcModes, srcMode), 0)
			internalui.SettingsRow(theme.Tr("更新源", "Update Source"), func() {
				internalui.SettingsSegmented("settings-update-source-seg", &srcIdx, []internalui.SegmentOption{
					{ID: "settings-upd-src-auto", Label: theme.Tr("自动", "Auto")},
					{ID: "settings-upd-src-mirror", Label: theme.Tr("国内加速", "Mirror")},
					{ID: "settings-upd-src-github", Label: "GitHub"},
				}, func(idx int) {
					if idx < 0 || idx >= len(srcModes) {
						return
					}
					picked := srcModes[idx]
					if m.Updater != nil {
						m.Updater.SetSourceMode(picked)
					} else {
						m.mutateState(func(s *model.AppState) {
							s.UpdateSource = string(picked)
						})
					}
					m.requestRedraw()
				})
			})
		})

		// Card 2: Privacy.
		internalui.SettingsGroup(theme.Tr("隐私", "Privacy"), nil, func() {
			telemetryOn := !st.TelemetryOff
			telemetryLabel := theme.Tr("匿名使用统计", "Anonymous Usage Stats")
			internalui.SettingsRow(telemetryLabel, func() {
				internalui.TogglePill("settings-about-telemetry-pill", telemetryLabel, &telemetryOn, false, func(on bool) {
					off := !on
					m.mutateState(func(s *model.AppState) {
						s.TelemetryOff = off
					})
				})
			})

			internalui.SettingsRow(theme.Tr("隐私政策", "Privacy Policy"), func() {
				privacyIc := icons.ShieldCheck
				internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
					ID:       "settings-about-privacy-policy",
					Label:    theme.Tr("打开隐私政策", "Open Privacy Policy"),
					Leading:  &privacyIc,
					Style:    internalui.ButtonSecondary,
					Height:   theme.HeightChrome,
					PaddingX: theme.Space10,
				}).OnClick(func() {
					c.OpenURL("https://block.cooool.top/privacy/")
				})
			})
		})

		// Card 3: Open Source & Community.
		internalui.SettingsSection(func() {
			internalui.SettingsRow(theme.Tr("开源项目与社区", "Open Source & Community"), func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
					ghIc := icons.Github
					internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "settings-about-github",
						Label:    "GitHub",
						Leading:  &ghIc,
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightChrome,
						PaddingX: theme.Space10,
					}).OnClick(func() {
						c.OpenURL("https://github.com/eachann1024/block")
					})
					fbIc := icons.MessageSquare
					internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
						ID:       "settings-about-feedback",
						Label:    theme.Tr("问题反馈", "Feedback"),
						Leading:  &fbIc,
						Style:    internalui.ButtonSecondary,
						Height:   theme.HeightChrome,
						PaddingX: theme.Space10,
					}).OnClick(func() {
						c.OpenURL("https://github.com/eachann1024/block/issues")
					})
				})
			})
		})
	})
}

func pickInstalledFont(families []ui.FontFamily, candidates []string, fallback string) string {
	for _, cand := range candidates {
		for _, f := range families {
			if f.Name == cand {
				return cand
			}
		}
	}
	return fallback
}

func resolvedBodyFontName(families []ui.FontFamily) string {
	return pickInstalledFont(families, []string{
		"HarmonyOS Sans SC", "PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", "Noto Sans SC",
		"Hiragino Sans GB", "Helvetica Neue", "Segoe UI", "DejaVu Sans",
	}, defaultBodyFontName())
}

func resolvedCodeFontName(families []ui.FontFamily) string {
	return pickInstalledFont(families, []string{
		"JetBrains Mono", "Menlo", "Monaco", "Cascadia Mono",
		"Consolas", "DejaVu Sans Mono", "Liberation Mono",
	}, defaultCodeFontName())
}

func defaultBodyFontPrimary(_ []ui.FontFamily) string {
	return theme.Tr("默认", "Default")
}

func defaultFontSuffix() (text string, gap float32) {
	if theme.IsEn() {
		return "(Default)", 4
	}
	return "（默认）", 0
}

func defaultBodyFontLabel(families []ui.FontFamily) string {
	return defaultBodyFontPrimary(families)
}

func defaultBodyFontName() string {
	return "HarmonyOS Sans SC"
}

func defaultCodeFontName() string {
	switch runtime.GOOS {
	case "darwin", "js":
		return "Menlo"
	case "windows":
		return "Consolas"
	default:
		return "DejaVu Sans Mono"
	}
}

func (m *Manager) fontPickerTrigger(id, role, label string, isDefault bool) {
	pal := theme.Ocean()
	open := m.fontPickerOpen == role
	borderCol := style.Transparent
	accLabel := label
	if isDefault {
		suffix, gap := defaultFontSuffix()
		if gap > 0 {
			accLabel = label + " " + suffix
		} else {
			accLabel = label + suffix
		}
	}
	btnAttrs := []style.Attr{
		style.MaxWidth(248),
		style.Shrink(1),
		style.MinWidth(0),
		style.Height(theme.HeightCompact),
		style.Padding(0, theme.Space8, 0, theme.Space10),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Gap(8),
		style.Radius(theme.RadiusMD),
		style.Cursor(style.CursorPointer),
	}
	if theme.GlassShellEnabled() {
		btnAttrs = append(btnAttrs, style.MaxWidth(style.Percent(100)))
	}
	btn := ui.ButtonBase().Key(id).Style(btnAttrs...).Label(accLabel)
	bg := style.Transparent
	if open {
		bg = pal.Selected
	}
	if theme.GlassShellEnabled() {
		internalui.GlassControlSurface(btn, false, false, open)
	} else {
		internalui.AnimateSurfaceColors(btn, bg, borderCol, true)
		if !open {
			btn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
		}
	}
	internalui.TactileCard(btn, false, false, open, false)
	cUI := ui.Current()
	triggerSig := m.fontTriggerSignal(role)
	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if m.fontTriggerRects == nil {
			m.fontTriggerRects = make(map[string]ui.Rect)
		}
		prev := m.fontTriggerRects[role]
		if internalui.RectMoved(prev, r, 0.5) {
			m.fontTriggerRects[role] = r
			if open {
				internalui.PostSignalSet(cUI, triggerSig, r)
			}
		}
	})
	btn.Children(func() {
		if isDefault {
			suffix, gap := defaultFontSuffix()
			ui.Row().Style(style.Align(style.Center), style.Gap(gap), style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(label).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(suffix).Style(style.FontSize(theme.FontBody), style.TextColor(pal.MenuMuted), style.SingleLine(true), style.NoShrink(true))
			})
		} else {
			ui.Text(label).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		}
		glyph := icons.ChevronDown
		if open {
			glyph = icons.ChevronUp
		}
		ic := pal.DuoIconColors(pal.TextSecondary)
		if open {
			ic = pal.DuoIconColors(pal.Text)
		}
		icons.DrawAnimated(glyph, theme.IconMicro, ic, open)
	})
	btn.OnClick(func() {
		if open {
			m.fontPickerOpen = ""
		} else {
			m.openFontPicker(role)
		}
		m.requestRedraw()
	})
}

// fontPickerMaxRows is how many rows the font picker shows before it scrolls.
const fontPickerMaxRows = 7

type fontPickerCache struct {
	catalogRole        string
	catalogSrc         []ui.FontFamily
	catalog            []fontCandidateItem
	catalogGen         uint64
	filteredValid      bool
	filteredRole       string
	filteredQuery      string
	filteredCatalogGen uint64
	filtered           []ui.FontFamily
}

func (m *Manager) fontTriggerSignal(role string) *ui.Signal[ui.Rect] {
	if m.fontTriggerSigs == nil {
		m.fontTriggerSigs = make(map[string]*ui.Signal[ui.Rect])
	}
	sig, ok := m.fontTriggerSigs[role]
	if !ok {
		sig = ui.NewSignal(m.fontTriggerRects[role])
		m.fontTriggerSigs[role] = sig
	}
	return sig
}

func (m *Manager) openFontPicker(role string) {
	m.fontPickerOpen = role
	m.fontQuery = ""
	m.fontCursor = -1
	m.fontScrollToCursor = false
	m.fontScroll = ui.NewScrollState()
	base := m.fontFamilies
	if len(base) == 0 {
		edFont, cdFont, _ := theme.Typography()
		base = filterEditorFontFamilies(ui.FontFamilies(), edFont, cdFont)
	}
	if m.dataDir != "" {
		if entries, err := os.ReadDir(filepath.Join(m.dataDir, "fonts")); err == nil {
			seen := make(map[string]bool, len(base))
			for _, f := range base {
				if key := strings.ToLower(strings.TrimSpace(f.Name)); key != "" {
					seen[key] = true
				}
			}
			for _, ent := range entries {
				if ent.IsDir() || isManagedWebFontFile(ent.Name()) {
					continue
				}
				ext := strings.ToLower(filepath.Ext(ent.Name()))
				if ext == ".ttf" || ext == ".otf" || ext == ".ttc" {
					fam := strings.TrimSpace(strings.TrimSuffix(ent.Name(), filepath.Ext(ent.Name())))
					if fam == "" {
						continue
					}
					key := strings.ToLower(fam)
					if seen[key] {
						continue
					}
					seen[key] = true
					base = append(base, ui.FontFamily{Name: fam, Monospaced: isMonospaceFontName(fam)})
				}
			}
		}
	}
	m.fontFamilies = base
}

type fontCandidateItem struct {
	name      string
	searchKey string
	mono      bool
	words     []string
	subwords  []string
}

func filterEditorFontFamilies(families []ui.FontFamily, keep ...string) []ui.FontFamily {
	keepSet := make(map[string]bool, len(keep))
	for _, k := range keep {
		if trimmed := strings.ToLower(strings.TrimSpace(k)); trimmed != "" {
			keepSet[trimmed] = true
		}
	}
	out := make([]ui.FontFamily, 0, len(families))
	for _, f := range families {
		key := strings.ToLower(strings.TrimSpace(f.Name))
		if key != "" && !keepSet[key] && files.IsAppRegisteredExportFontFamily(f.Name) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func isManagedWebFontFile(name string) bool {
	return files.IsManagedWebFontFile(name)
}

func isMonospaceFontName(name string) bool {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "mono") ||
		strings.Contains(lower, "consolas") ||
		strings.Contains(lower, "menlo") ||
		strings.Contains(lower, "monaco") ||
		strings.Contains(lower, "courier") {
		return true
	}
	_, subwords := tokenizeFontName(name)
	return slices.Contains(subwords, "code")
}

func isFontNameDelimiter(r rune) bool {
	return unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '.' || r == '(' || r == ')'
}

func tokenizeFontName(name string) (words []string, subwords []string) {
	rawWords := strings.FieldsFunc(name, isFontNameDelimiter)
	for _, rw := range rawWords {
		if rw == "" {
			continue
		}
		words = append(words, strings.ToLower(rw))
		runes := []rune(rw)
		start := 0
		for i := 1; i < len(runes); i++ {
			prev, curr := runes[i-1], runes[i]
			var next rune
			hasNext := i+1 < len(runes)
			if hasNext {
				next = runes[i+1]
			}
			camel := (unicode.IsLower(prev) || unicode.IsDigit(prev)) && unicode.IsUpper(curr)
			acronym := unicode.IsUpper(prev) && unicode.IsUpper(curr) && hasNext && unicode.IsLower(next)
			digitEdge := (unicode.IsLetter(prev) != unicode.IsLetter(curr)) && (unicode.IsDigit(prev) || unicode.IsDigit(curr))
			if camel || acronym || digitEdge {
				subwords = append(subwords, strings.ToLower(string(runes[start:i])))
				start = i
			}
		}
		subwords = append(subwords, strings.ToLower(string(runes[start:])))
	}
	return words, subwords
}

func scoreFontCandidate(item fontCandidateItem, q string, qTokens []string) (tier int, pos int, ok bool) {
	if item.searchKey == q {
		return 0, 0, true
	}
	if strings.HasPrefix(item.searchKey, q) {
		return 1, 0, true
	}
	for i := 1; i < len(item.words); i++ {
		if strings.HasPrefix(item.words[i], q) {
			return 2, i, true
		}
	}
	for i := 1; i < len(item.subwords); i++ {
		if strings.HasPrefix(item.subwords[i], q) {
			return 3, i, true
		}
	}
	if len(qTokens) > 1 {
		swIdx := 0
		firstPos := -1
		allMatched := true
		for _, tok := range qTokens {
			found := false
			for swIdx < len(item.subwords) {
				if strings.HasPrefix(item.subwords[swIdx], tok) {
					if firstPos < 0 {
						firstPos = swIdx
					}
					swIdx++
					found = true
					break
				}
				swIdx++
			}
			if !found {
				allMatched = false
				break
			}
		}
		if allMatched {
			if firstPos < 0 {
				firstPos = 0
			}
			return 3, firstPos, true
		}
	}
	isASCII := true
	for _, r := range q {
		if r > 127 {
			isASCII = false
			break
		}
	}
	if !isASCII || len(q) >= 3 {
		if idx := strings.Index(item.searchKey, q); idx >= 0 {
			return 4, idx, true
		}
	}
	if sc, ok := fuzzy.Score(q, []string{item.name}, nil, false); ok {
		return 5, -sc, true
	}
	return 0, 0, false
}

func buildSortedFontCatalog(families []ui.FontFamily, role string) []fontCandidateItem {
	raw := make([]ui.FontFamily, 0, len(families)+3)
	raw = append(raw, families...)
	raw = append(raw,
		ui.FontFamily{Name: resolvedBodyFontName(families)},
		ui.FontFamily{Name: "HarmonyOS Sans SC"},
		ui.FontFamily{Name: resolvedCodeFontName(families), Monospaced: true},
	)

	seen := make(map[string]bool, len(raw))
	catalog := make([]fontCandidateItem, 0, len(raw))
	for _, f := range raw {
		trimmed := strings.TrimSpace(f.Name)
		if trimmed == "" || strings.HasPrefix(trimmed, ".") {
			continue
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		words, subwords := tokenizeFontName(trimmed)
		catalog = append(catalog, fontCandidateItem{
			name:      trimmed,
			searchKey: key,
			mono:      isMonospaceFontName(trimmed),
			words:     words,
			subwords:  subwords,
		})
	}

	slices.SortFunc(catalog, func(a, b fontCandidateItem) int {
		if role == "code" && a.mono != b.mono {
			if a.mono {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.searchKey, b.searchKey)
	})
	return catalog
}

func (m *Manager) sortedFontCatalog(role string) []fontCandidateItem {
	if m.fontCache.catalogRole == role && slices.Equal(m.fontCache.catalogSrc, m.fontFamilies) {
		return m.fontCache.catalog
	}
	catalog := buildSortedFontCatalog(m.fontFamilies, role)
	m.fontCache.catalogRole = role
	m.fontCache.catalogSrc = slices.Clone(m.fontFamilies)
	m.fontCache.catalog = catalog
	m.fontCache.catalogGen++
	m.fontCache.filteredValid = false
	return catalog
}

func (m *Manager) filteredFonts() []ui.FontFamily {
	role := m.fontPickerOpen
	if role == "" {
		role = "body"
	}
	catalog := m.sortedFontCatalog(role)
	if m.fontCache.filteredValid &&
		m.fontCache.filteredRole == role &&
		m.fontCache.filteredQuery == m.fontQuery &&
		m.fontCache.filteredCatalogGen == m.fontCache.catalogGen {
		return m.fontCache.filtered
	}

	q := strings.ToLower(strings.TrimSpace(m.fontQuery))
	var out []ui.FontFamily
	if q == "" {
		out = make([]ui.FontFamily, len(catalog))
		for i, c := range catalog {
			out[i] = ui.FontFamily{Name: c.name, Monospaced: c.mono}
		}
	} else {
		qTokens := strings.Fields(q)
		type scored struct {
			tier int
			pos  int
			item fontCandidateItem
		}
		var ranked []scored
		for _, item := range catalog {
			if tier, pos, ok := scoreFontCandidate(item, q, qTokens); ok {
				ranked = append(ranked, scored{tier: tier, pos: pos, item: item})
			}
		}
		slices.SortFunc(ranked, func(a, b scored) int {
			if c := cmp.Compare(a.tier, b.tier); c != 0 {
				return c
			}
			if c := cmp.Compare(a.pos, b.pos); c != 0 {
				return c
			}
			return cmp.Compare(a.item.searchKey, b.item.searchKey)
		})
		out = make([]ui.FontFamily, len(ranked))
		for i, r := range ranked {
			out[i] = ui.FontFamily{Name: r.item.name, Monospaced: r.item.mono}
		}
	}

	m.fontCache.filteredValid = true
	m.fontCache.filteredRole = role
	m.fontCache.filteredQuery = m.fontQuery
	m.fontCache.filteredCatalogGen = m.fontCache.catalogGen
	m.fontCache.filtered = out
	return out
}

func (m *Manager) selectFont(role, name string) {
	edFont, cdFont, lh := theme.Typography()
	if role == "body" {
		edFont = name
		theme.SetTypography(edFont, cdFont, lh)
		m.mutateState(func(s *model.AppState) {
			s.EditorFont = name
		})
	} else {
		cdFont = name
		theme.SetTypography(edFont, cdFont, lh)
		m.mutateState(func(s *model.AppState) {
			s.CodeFont = name
		})
	}
	m.fontPickerOpen = ""
}

func (m *Manager) renderFontPickerOverlay() {
	c := ui.Current()
	pal := theme.Ocean()
	role := m.fontPickerOpen
	st := m.currentState()
	edFont, cdFont, _ := theme.Typography()
	if strings.TrimSpace(st.EditorFont) != "" {
		edFont = st.EditorFont
	}
	if strings.TrimSpace(st.CodeFont) != "" {
		cdFont = st.CodeFont
	}
	current := strings.TrimSpace(edFont)
	if role == "code" {
		current = strings.TrimSpace(cdFont)
		if current == "" {
			current = resolvedCodeFontName(m.fontFamilies)
		}
	}

	winW, winH := internalui.WindowSize(c)
	if winW <= 0 {
		winW = 1100
	}
	if winH <= 0 {
		winH = 760
	}

	triggerSig := m.fontTriggerSignal(role)
	anchor := m.fontTriggerRects[role]
	if anchor.W <= 0 || anchor.H <= 0 {
		anchor = triggerSig.Peek()
	}
	if anchor.W <= 0 || anchor.H <= 0 {
		return
	}

	popW := min(float32(300), max(winW-16, 1))
	spec := internalui.PlaceBelow(anchor).WithAlignX(internalui.AlignX{Kind: internalui.AlignRight}).
		WithGap(6).WithMargin(8).WithReserveHeight(304)
	maxH := internalui.MaxHeightForSpec(spec, winW, winH, 304)
	listCapH := max(maxH-54, 48)

	fonts := m.filteredFonts()
	showDefaultBodyOpt := role == "body" && strings.TrimSpace(m.fontQuery) == ""
	rowCount := len(fonts)
	if showDefaultBodyOpt {
		rowCount++
	}
	listH := float32(48)
	if rowCount > 0 {
		listH = min(internalui.MenuListHeight(min(rowCount, fontPickerMaxRows), 0), listCapH)
	}
	popH := min(listH+54, maxH)
	pl := internalui.ResolvePlacement(spec, popW, popH, winW, winH)

	closeFontPicker := func() {
		m.fontPickerOpen = ""
		m.requestRedraw()
	}
	internalui.PersistentMenuOverlay(internalui.PersistentMenuSpec{
		ID:            "font-picker-menu-" + role,
		Placement:     pl,
		Width:         popW,
		MaxHeight:     maxH,
		NoPadding:     true,
		BackdropKey:   "font-picker-backdrop",
		CardExtraStyle: []style.Attr{
			style.Padding(theme.Space6),
			style.Gap(theme.Space4),
			style.Overflow(style.Clip),
			style.Dynamic(func() style.Attr {
				a := triggerSig.Get()
				if a.W <= 0 || a.H <= 0 {
					return style.Attr{}
				}
				sp := internalui.PlaceBelow(a).WithAlignX(internalui.AlignX{Kind: internalui.AlignRight}).
					WithGap(6).WithMargin(8).WithReserveHeight(304)
				mh := internalui.MaxHeightForSpec(sp, winW, winH, 304)
				ph := min(listH+54, mh)
				p := internalui.ResolvePlacement(sp, popW, ph, winW, winH)
				return style.Of(style.Left(p.X), style.Top(p.Y), style.MaxHeight(mh))
			}),
		},
		OnClose: closeFontPicker,
	}, func(panel ui.Element) {
		internalui.ObserveMenuPointer(panel, &m.fontCursor)
		panel.Children(func() {
			// Search bar matching font_picker.rs:100-105.
			searchBarAttrs := []style.Attr{style.Width(style.Fill), style.Gap(theme.Space8), style.Align(style.Center)}
			if theme.GlassShellEnabled() {
				searchBarAttrs = append(searchBarAttrs, style.Padding(0, theme.Space10))
			} else {
				searchBarAttrs = append(searchBarAttrs, style.Padding(theme.Space2, theme.Space8, theme.Space6, theme.Space8))
			}
			searchBar := ui.Row().Key("font-picker-search-bar").Style(searchBarAttrs...)
			// 玻璃菜单里搜索行直接平铺在面板上，下面用一条线和列表分开，不再套一枚胶囊。
			searchBar.Children(func() {
				icons.Draw(icons.FindSearch, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
				fontQuerySig := ui.NewSignal(m.fontQuery)
				in := ui.TextInput(fontQuerySig)
				in.Placeholder(theme.Tr("搜索字体", "Search fonts")).Key("font-picker-search").
					Style(style.PlaceholderColor(pal.Placeholder), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.Height(theme.HeightCompact), style.Padding(0), style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent), style.Grow(1), style.MinWidth(0)).
					Label(theme.Tr("搜索字体", "Search fonts")).
					AutoFocus()
				m.fontSearchHandle = in
				internalui.InputEditMenu(in.Element)
				in.OnChange(func() {
					m.fontQuery = fontQuerySig.Peek()
					m.fontCursor = 0
					m.fontScroll = ui.NewScrollState()
					m.requestRedraw()
				})
				in.OnTextKey(func(k ui.TextKey) bool {
					curFonts := m.filteredFonts()
					hasDef := role == "body" && strings.TrimSpace(m.fontQuery) == ""
					total := len(curFonts)
					if hasDef {
						total++
					}
					switch k.Key {
					case ui.KeyDown:
						if total > 0 {
							m.fontCursor = (m.fontCursor + 1 + total) % total
							m.fontScrollToCursor = true
							m.requestRedraw()
						}
						return true
					case ui.KeyUp:
						if total > 0 {
							if m.fontCursor <= 0 {
								m.fontCursor = total - 1
							} else {
								m.fontCursor--
							}
							m.fontScrollToCursor = true
							m.requestRedraw()
						}
						return true
					case ui.KeyEnter:
						if m.fontCursor >= 0 && m.fontCursor < total {
							if hasDef {
								if m.fontCursor == 0 {
									m.selectFont(role, "")
								} else {
									m.selectFont(role, curFonts[m.fontCursor-1].Name)
								}
							} else {
								m.selectFont(role, curFonts[m.fontCursor].Name)
							}
						}
						return true
					case ui.KeyEscape:
						m.fontPickerOpen = ""
						m.requestRedraw()
						return true
					}
					return false
				})
			})

			if theme.GlassShellEnabled() {
				internalui.MenuDivider(pal.MenuSeparator, 0)
			}

			hasDefaultRow := role == "body" && strings.TrimSpace(m.fontQuery) == ""
			curRows := len(fonts)
			if hasDefaultRow {
				curRows++
			}
			curListH := float32(48)
			if curRows > 0 {
				curListH = min(internalui.MenuListHeight(min(curRows, fontPickerMaxRows), 0), listCapH)
			}
			rowOffset := 0
			if hasDefaultRow {
				rowOffset = 1
			}
			internalui.VirtualMenuList(internalui.VirtualMenuListOptions{
				ID:           "font-picker-list-" + role,
				Scroll:       ensureScrollState(&m.fontScroll),
				Count:        curRows,
				Height:       curListH,
				Cursor:       m.fontCursor,
				RevealCursor: &m.fontScrollToCursor,
				EmptyText:    theme.Tr("没有匹配的字体", "No matching fonts"),
				Row: func(rowIdx int) {
					name, label, rowID := "", defaultBodyFontLabel(m.fontFamilies), "font-row-default"
					var marks [][2]int
					if rowIdx >= rowOffset {
						name = fonts[rowIdx-rowOffset].Name
						label, rowID = name, "font-row-"+name
						if strings.TrimSpace(m.fontQuery) != "" {
							marks = fuzzy.HighlightRanges(name, m.fontQuery)
						}
					}
					pickedName := name
					internalui.MenuRow(internalui.MenuItemSpec{
						ID:            rowID,
						Label:         label,
						LabelMarks:    marks,
						Checked:       strings.EqualFold(pickedName, current),
						SuppressHover: m.fontCursor >= 0,
						HoverScope:    "font-picker-menu",
						OnClick:       func() { m.selectFont(role, pickedName) },
					}, rowIdx == m.fontCursor)
				},
			})
		})
	})
}

func (m *Manager) renderSettingsFoldersTab() {
	pal := theme.Ocean()
	st := m.currentState()
	hideNonMD := st.HideNonMarkdownFiles == nil || *st.HideNonMarkdownFiles
	showNonMD := !hideNonMD
	showHidden := st.ShowHiddenFiles
	hideAssets := st.HideAssetsFolder == nil || *st.HideAssetsFolder
	assetsName := st.AssetsFolder
	if strings.TrimSpace(assetsName) == "" {
		assetsName = "assets"
	}

	ui.Column().Key("settings-folders-body").Style(style.Width(style.Fill), style.Gap(settingsGroupGap())).Children(func() {
		// Sidebar visibility card.
		internalui.SettingsGroup(theme.Tr("侧栏", "Sidebar"), nil, func() {
			showRow := internalui.SettingsRowFrame(ui.Row().Key("folder-row-non-md")).Style(style.Justify(style.SpaceBetween))
			showRow.DrawOver(func(_ *ui.Painter, r ui.Rect) {
			})
			showRow.Children(func() {
				ui.Text(theme.Tr("显示非 Markdown 文件", "Show Non-Markdown Files")).
					Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.SingleLine(true))
				internalui.TogglePill("settings-show-non-md-pill", theme.Tr("显示非 Markdown 文件", "Show Non-Markdown Files"), &showNonMD, false, func(on bool) {
					nextHide := !on
					m.mutateState(func(s *model.AppState) {
						v := nextHide
						s.HideNonMarkdownFiles = &v
					})
				})
			})

			hiddenFilesRow := internalui.SettingsRowFrame(ui.Row().Key("folder-row-hidden-files")).Style(style.Justify(style.SpaceBetween))
			hiddenFilesRow.DrawOver(func(_ *ui.Painter, r ui.Rect) {
			})
			hiddenFilesRow.Children(func() {
				ui.Text(theme.Tr("显示隐藏文件和文件夹", "Show Hidden Files and Folders")).
					Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text), style.SingleLine(true))
				internalui.TogglePill("settings-show-hidden-files-pill", theme.Tr("显示隐藏文件和文件夹", "Show Hidden Files and Folders"), &showHidden, false, func(on bool) {
					m.mutateState(func(s *model.AppState) {
						s.ShowHiddenFiles = on
					})
				})
			})
		}).Key("settings-folders-sidebar")

		// Hidden folders grid.
		hiddenWrap := ui.Column().Key("settings-folders-hidden").Style(style.Width(style.Fill), style.MinWidth(0))
		hiddenWrap.Children(func() {
			internalui.SettingsSectionTitle(theme.Tr("隐藏的文件夹", "Hidden Folders"), nil)
			hiddenCol := ui.Column().Key("settings-folders-hidden-card").Style(style.Width(style.Fill), style.MinWidth(0))
			if theme.GlassShellEnabled() {
				internalui.GroupCardSurface(hiddenCol).Style(style.Padding(theme.Space12))
			}
			hiddenCol.Children(func() {
				rules := st.FolderRules
				seenIDs := make(map[string]int, len(rules))
				internalui.FolderTileGrid("settings-folders-hidden-grid", func() {
					if hideAssets {
						internalui.FolderTile(internalui.FolderTileSpec{
							ID:       "settings-hide-assets",
							Name:     assetsName,
							FullName: assetsName,
							OnRemove: func() {
								m.mutateState(func(s *model.AppState) {
									v := false
									s.HideAssetsFolder = &v
								})
								next := make([]model.FolderRule, 0, len(rules))
								changed := false
								for _, r := range rules {
									if !r.Regex && r.Hidden && strings.EqualFold(r.Pattern, assetsName) {
										changed = true
										continue
									}
									next = append(next, r)
								}
								if changed {
									m.saveFolderRules(next)
								}
							},
						})
					}
					for i, r := range rules {
						if hideAssets && !r.Regex && r.Hidden && strings.EqualFold(r.Pattern, assetsName) {
							continue
						}
						baseID := "folder-rule-del-" + r.Pattern
						note := ""
						if r.Regex {
							baseID = "folder-rule-del-re-" + r.Pattern
							note = theme.Tr("正则", "Regex")
						}
						id := baseID
						if seenIDs[baseID] > 0 {
							id = fmt.Sprintf("%s-%d", baseID, i)
						}
						seenIDs[baseID]++
						removeIdx := i
						internalui.FolderTile(internalui.FolderTileSpec{
							ID:       id,
							Name:     r.Pattern,
							FullName: r.Pattern,
							Shown:    !r.Hidden,
							Note:     note,
							OnRemove: func() {
								if removeIdx < 0 || removeIdx >= len(rules) {
									return
								}
								next := make([]model.FolderRule, 0, len(rules)-1)
								next = append(next, rules[:removeIdx]...)
								next = append(next, rules[removeIdx+1:]...)
								m.saveFolderRules(next)
							},
						})
					}
					m.renderFolderRuleAdd(assetsName)
				})
				if m.folderRuleError != "" {
					ui.Row().Style(style.Width(style.Fill), style.Padding(theme.Space6, 0, 0, 0)).Children(func() {
						ui.Text(m.folderRuleError).Style(style.FontSize(theme.FontMeta), style.TextColor(pal.Danger))
					})
				}
			})
		})

		// Global search exclusions grid.
		ignoreWrap := ui.Column().Key("settings-ignore-search").Style(style.Width(style.Fill), style.MinWidth(0))
		ignoreWrap.Children(func() {
			internalui.SettingsSectionTitle(theme.Tr("不参与搜索的文件夹", "Excluded Folders"), nil)
			ignoreCol := ui.Column().Key("settings-ignore-search-card").Style(style.Width(style.Fill), style.MinWidth(0))
			if theme.GlassShellEnabled() {
				internalui.GroupCardSurface(ignoreCol).Style(style.Padding(theme.Space12))
			}
			ignoreCol.Children(func() {
				notebooks := m.knownNotebooks(st)
				labels := searchIgnoreLabels(st.IgnoredSearchFolders, notebooks)
				internalui.FolderTileGrid("settings-ignore-search-grid", func() {
					for i, folderPath := range st.IgnoredSearchFolders {
						fp := folderPath
						internalui.FolderTile(internalui.FolderTileSpec{
							ID:       fmt.Sprintf("folder-search-ignore-%d", i),
							Name:     labels[i],
							FullName: fp,
							OnRemove: func() {
								m.toggleSearchIgnoreFolder(fp)
							},
						})
					}
					if len(notebooks) == 0 {
						m.searchIgnorePicker.Open = false
						return
					}
					internalui.FolderAddTile("settings-ignore-search-add", theme.Tr("添加不参与搜索的文件夹", "Exclude Folder"), &m.searchIgnorePicker.TriggerRect, func() {
						m.searchIgnorePicker.Open = !m.searchIgnorePicker.Open
						m.searchIgnorePicker.Cursor = -1
						m.searchIgnoreDir = ""
						m.searchIgnoreLoaded = ""
						m.requestRedraw()
					})
				})
				if len(notebooks) > 0 {
					m.renderSearchIgnoreMenu(st, notebooks, hideAssets, assetsName, showHidden)
				}
			})
		})

		if m.PluginHost != nil {
			m.PluginHost.RenderSettingsSections("folders", m.selectSettingsTab)
		}
	})
}

// renderFolderRuleAdd renders the add tile or expands into an inline folder input tile.
func (m *Manager) renderFolderRuleAdd(assetsName string) {
	if !m.folderRuleAdding {
		internalui.FolderAddTile("settings-folder-rule-add", theme.Tr("添加隐藏文件夹", "Add Hidden Folder"), nil, func() {
			m.folderRuleAdding = true
			m.folderRuleDraft = ""
			m.folderRuleError = ""
			m.requestRedraw()
		})
		return
	}
	in := internalui.FolderInputTile(
		"settings-folder-rule-input",
		&m.folderRuleDraft,
		theme.Tr("文件夹名，如 build", "Folder, e.g. build"),
		theme.Tr("文件夹名称", "Folder Name"),
	)
	in.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyEscape {
			m.folderRuleAdding = false
			m.folderRuleDraft = ""
			m.folderRuleError = ""
			m.requestRedraw()
			return true
		}
		return false
	})
	in.OnChange(func() {
		if m.folderRuleError != "" {
			m.folderRuleError = ""
			m.requestRedraw()
		}
	})
	in.OnSubmit(func() {
		name := strings.TrimSpace(m.folderRuleDraft)
		switch {
		case name == "":
			m.folderRuleAdding = false
		case strings.EqualFold(name, assetsName):
			m.mutateState(func(s *model.AppState) {
				v := true
				s.HideAssetsFolder = &v
			})
			m.folderRuleDraft = ""
			m.folderRuleAdding = false
		default:
			m.addFolderRule(false)
			if m.folderRuleError == "" {
				m.folderRuleAdding = false
			}
		}
		m.requestRedraw()
	})
	in.OnFocus(func(focused bool) {
		if !focused && strings.TrimSpace(m.folderRuleDraft) == "" {
			m.folderRuleAdding = false
			m.folderRuleError = ""
			m.requestRedraw()
		}
	})
}

type searchIgnoreEntry struct {
	Path        string
	HasChildren bool
}

// pathWithin reports whether p equals root or sits below it.
func pathWithin(p, root string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

// listSearchIgnoreDirs reads the visible subfolders of dir, noting which have subfolders of their own.
func listSearchIgnoreDirs(dir string, hideAssets bool, assetsName string, showHidden bool) []searchIgnoreEntry {
	visible := func(d os.DirEntry) bool {
		return d.IsDir() && !theme.IsFolderHidden(d.Name(), assetsName, hideAssets, showHidden)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []searchIgnoreEntry
	for _, e := range entries {
		if !visible(e) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		sub, _ := os.ReadDir(p)
		out = append(out, searchIgnoreEntry{Path: p, HasChildren: slices.ContainsFunc(sub, visible)})
	}
	slices.SortFunc(out, func(a, b searchIgnoreEntry) int {
		return cmp.Compare(strings.ToLower(filepath.Base(a.Path)), strings.ToLower(filepath.Base(b.Path)))
	})
	return out
}

// renderSearchIgnoreMenu shows a drill-in folder picker: rows with subfolders open the next level,
// leaf rows exclude directly, and the header excludes the folder currently open.
func (m *Manager) renderSearchIgnoreMenu(st model.AppState, notebooks []string, hideAssets bool, assetsName string, showHidden bool) {
	c := ui.Current()
	state := &m.searchIgnorePicker
	if !state.Open || state.TriggerRect.W <= 0 {
		return
	}
	pal := theme.Ocean()
	ignored := func(p string) bool {
		clean := filepath.Clean(p)
		for _, ig := range st.IgnoredSearchFolders {
			if pathWithin(clean, filepath.Clean(ig)) {
				return true
			}
		}
		return false
	}

	dir := m.searchIgnoreDir
	var entries []searchIgnoreEntry
	if dir == "" {
		for _, nb := range notebooks {
			entries = append(entries, searchIgnoreEntry{Path: nb, HasChildren: true})
		}
	} else {
		if m.searchIgnoreLoaded != dir {
			m.searchIgnoreDirs = listSearchIgnoreDirs(dir, hideAssets, assetsName, showHidden)
			m.searchIgnoreLoaded = dir
		}
		entries = m.searchIgnoreDirs
	}
	isNotebook := func(p string) bool { return slices.Contains(notebooks, p) }

	const popW = float32(360)
	winW, winH := internalui.WindowSize(c)
	rows := len(entries)
	if dir != "" {
		rows += 2
	}
	spec := internalui.PlaceBelow(state.TriggerRect).
		WithAlignX(internalui.AlignX{Kind: internalui.AlignLeft}).
		WithGap(theme.Space6).WithMargin(theme.Space8)
	maxH := internalui.MaxHeightForSpec(spec, winW, winH, 320)
	estH := min(float32(rows)*(theme.MenuItemHeight+theme.MenuGap)+theme.MenuPadding*2, maxH)
	pl := internalui.ResolvePlacement(spec, popW, estH, winW, winH)

	resetIgnoreScroll := func() {
		if state.Scroll != nil {
			state.Scroll.ScrollTo(0, 0)
		}
	}
	closeIgnore := func() {
		state.Open = false
		m.requestRedraw()
	}
	ignoreGeom := internalui.OverlayGeom{X: pl.X, Y: pl.Y, Width: popW, MaxHeight: maxH, Placement: pl}
	internalui.PersistentOverlay("settings-ignore-search-menu", ignoreGeom, closeIgnore, func(slot *internalui.OverlaySlot) {
		backdrop := ui.Box().Key("settings-ignore-search-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
		backdrop.OnClick(slot.Close)
		backdrop.OverlayShortcut(0, ui.KeyEscape, slot.Close)
		panel := internalui.MenuSurface(internalui.Scroll(ensureScrollState(&state.Scroll)).Key("settings-ignore-search-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
			g := slot.Geom()
			return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width), style.MaxHeight(g.MaxHeight))
		})))
		internalui.ApplyPlacementMotion(panel, slot.GeomPeek().Placement)
		panel.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *internalui.OverlaySlot) {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.MenuGap)).Children(func() {
			if dir != "" {
				ui.Row().Key("settings-ignore-search-head").Style(style.Width(style.Fill), style.Height(theme.MenuItemHeight), style.Gap(theme.Space4), style.Align(style.Center)).Children(func() {
					backBtn := ui.ButtonBase().Key("settings-ignore-search-back").Style(style.Width(theme.MenuItemHeight), style.Height(theme.MenuItemHeight), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.MenuHover))).Label(theme.Tr("返回上一级", "Back"))
					backBtn.Children(func() {
						icons.DrawAnimated(icons.ChevronLeft, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), false)
					})
					backBtn.OnClick(func() {
						if isNotebook(dir) {
							m.searchIgnoreDir = ""
						} else {
							m.searchIgnoreDir = filepath.Dir(dir)
						}
						resetIgnoreScroll()
						m.requestRedraw()
					})
					label := filepath.Base(dir)
					if !isNotebook(dir) {
						label = filepath.Base(filepath.Dir(dir)) + " / " + label
					}
					ui.Text(label).Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.TextColor(pal.MenuMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
					if ignored(dir) {
						ui.Text(theme.Tr("已排除", "Excluded")).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.MenuMuted), style.SingleLine(true), style.NoShrink(true), style.Padding(0, theme.Space10, 0, theme.Space10))
						return
					}
					exBtn := ui.ButtonBase().Key("settings-ignore-search-exclude-current").Style(style.Height(theme.MenuItemHeight), style.Padding(0, theme.Space10, 0, theme.Space10), style.Align(style.Center), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer), style.NoShrink(true), style.Hover(style.Background(pal.MenuHover))).Label(theme.Tr("排除此文件夹", "Exclude This Folder"))
					exBtn.Children(func() {
						ui.Text(theme.Tr("排除", "Exclude")).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
					})
					exBtn.OnClick(func() {
						m.toggleSearchIgnoreFolder(dir)
						state.Open = false
						m.requestRedraw()
					})
				})
				internalui.MenuRow(internalui.MenuItemSpec{Separator: true}, false)
			}
			if len(entries) == 0 {
				ui.Row().Style(style.Width(style.Fill), style.Height(theme.MenuItemHeight), style.Padding(0, theme.Space10, 0, theme.Space10), style.Align(style.Center)).Children(func() {
					ui.Text(theme.Tr("没有子文件夹", "No subfolders")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.MenuMuted), style.SingleLine(true))
				})
			}
			for i, e := range entries {
				entry := e
				done := ignored(entry.Path)
				hint := ""
				if dir == "" {
					hint = folderLocationLabel(entry.Path)
				}
				if done {
					hint = theme.Tr("已排除", "Excluded")
				}
				internalui.MenuRow(internalui.MenuItemSpec{
					ID:         fmt.Sprintf("settings-ignore-search-opt-%d", i),
					Label:      filepath.Base(entry.Path),
					Hint:       hint,
					HintFlex:   dir == "" && !done,
					HasSubmenu: entry.HasChildren && !done,
					Disabled:   done,
					OnClick: func() {
						if entry.HasChildren {
							m.searchIgnoreDir = entry.Path
							resetIgnoreScroll()
						} else {
							m.toggleSearchIgnoreFolder(entry.Path)
							state.Open = false
						}
						m.requestRedraw()
					},
				}, false)
			}
		})
	})
}

// folderLocationLabel shows a notebook's parent folder, with iCloud Drive collapsed to a readable name.
func folderLocationLabel(absPath string) string {
	parent := theme.DisplayFolderPath(filepath.Dir(absPath))
	const icloud = "~/Library/Mobile Documents/com~apple~CloudDocs"
	if strings.HasPrefix(parent, icloud) {
		label := theme.Tr("iCloud 云盘", "iCloud Drive")
		if rest := strings.Trim(strings.TrimPrefix(parent, icloud), "/"); rest != "" {
			label += " / " + strings.ReplaceAll(rest, "/", " / ")
		}
		return label
	}
	return parent
}

func (m *Manager) activeNotebookPath(st model.AppState) string {
	if m.host != nil {
		if p := strings.TrimSpace(m.host.ActiveNotebook()); p != "" {
			return p
		}
	}
	return strings.TrimSpace(st.Folder)
}

func (m *Manager) forgetNotebook(folder string) {
	if m.OnForgetNotebook != nil {
		m.OnForgetNotebook(folder)
		return
	}
	clean := filepath.Clean(folder)
	m.mutateState(func(s *model.AppState) {
		var keep []string
		for _, nb := range s.Notebooks {
			if filepath.Clean(nb) != clean {
				keep = append(keep, nb)
			}
		}
		s.Notebooks = keep
		var keepIgnored []string
		for _, nb := range s.IgnoredSearchFolders {
			if !pathWithin(filepath.Clean(nb), clean) {
				keepIgnored = append(keepIgnored, nb)
			}
		}
		s.IgnoredSearchFolders = keepIgnored
		theme.SetIgnoredSearchFolders(keepIgnored)
		if s.Folder != "" && filepath.Clean(s.Folder) == clean {
			s.OpenTabs = nil
			s.ActiveTab = ""
			if len(keep) > 0 {
				s.Folder = keep[0]
			} else {
				s.Folder = ""
			}
		}
	})
}

func (m *Manager) knownNotebooks(st model.AppState) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	// Exact all_notebook_folders order: active notebook FIRST, then remaining notebooks in order.
	add(m.activeNotebookPath(st))
	if m.host != nil {
		for _, nb := range m.host.Notebooks() {
			add(nb)
		}
	}
	add(st.Folder)
	for _, nb := range st.Notebooks {
		add(nb)
	}
	return out
}

func (m *Manager) toggleSearchIgnoreFolder(folder string) {
	st := m.currentState()
	next := append([]string(nil), st.IgnoredSearchFolders...)
	if idx := slices.Index(next, folder); idx >= 0 {
		next = append(next[:idx], next[idx+1:]...)
	} else {
		next = append(next, folder)
	}
	theme.SetIgnoredSearchFolders(next)
	m.mutateState(func(s *model.AppState) {
		s.IgnoredSearchFolders = next
	})
}

func (m *Manager) addFolderRule(isRegex bool) {
	st := m.currentState()
	raw := m.folderRuleDraft
	if isRegex {
		raw = theme.NormalizeFolderPattern(m.regexRuleDraft)
	}
	valid, err := theme.ValidateFolderRule(raw, isRegex)
	if err != nil {
		if isRegex {
			m.regexRuleError = err.Error()
		} else {
			m.folderRuleError = err.Error()
		}
		return
	}
	for _, existing := range st.FolderRules {
		if existing.Regex == isRegex && strings.EqualFold(existing.Pattern, valid) {
			msg := theme.Tr("文件夹规则已存在", "Folder rule already exists")
			if isRegex {
				m.regexRuleError = theme.Tr("正则表达式规则已存在", "Regex rule already exists")
			} else {
				m.folderRuleError = msg
			}
			return
		}
	}
	rules := append([]model.FolderRule(nil), st.FolderRules...)
	rules = append(rules, model.FolderRule{Pattern: valid, Regex: isRegex, Hidden: true})
	if isRegex {
		m.regexRuleDraft = ""
		m.regexRuleError = ""
	} else {
		m.folderRuleDraft = ""
		m.folderRuleError = ""
	}
	m.saveFolderRules(rules)
}

func (m *Manager) saveFolderRules(rules []model.FolderRule) {
	theme.SetFolderRules(rules)
	m.mutateState(func(s *model.AppState) {
		s.FolderRules = rules
	})
}

// renderSettingsShortcutsTab renders the Shortcuts tab; every listed row is a recorder.
func (m *Manager) renderSettingsShortcutsTab() {
	st := m.currentState()
	searchSpec := EffectiveShortcut(st, "global_summon")
	quickSpec := EffectiveShortcut(st, "quick_note")
	customized := normalizeShortcutSpec(searchSpec) != normalizeShortcutSpec(defaultSearchShortcut) ||
		normalizeShortcutSpec(quickSpec) != normalizeShortcutSpec(defaultQuickShortcut) ||
		strings.TrimSpace(st.ShortcutSearch) != "" ||
		strings.TrimSpace(st.ShortcutQuick) != "" ||
		len(st.CustomShortcuts) > 0

	var pluginCmds []PluginCommandShortcut
	if m.PluginHost != nil {
		pluginCmds = m.PluginHost.CommandShortcuts("")
	}
	hasPlugins := len(pluginCmds) > 0
	if !hasPlugins {
		m.shortcutScope = 0
	}

	resetAll := func() {
		if !customized {
			return
		}
		internalui.SettingsTextAction("settings-shortcuts-reset", theme.Tr("恢复默认", "Reset"), nil).OnClick(func() {
			m.recordingShortcut = ""
			m.shortcutConflictNotice = ""
			m.mutateState(func(s *model.AppState) {
				s.ShortcutSearch = ""
				s.ShortcutQuick = ""
				s.CustomShortcuts = nil
			})
		})
	}

	ui.Column().Key("settings-shortcuts-body").Style(style.Width(style.Fill), style.Gap(settingsGroupGap())).Children(func() {
		if hasPlugins {
			ui.Row().Key("settings-shortcuts-toolbar").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space12)).Children(func() {
				internalui.SettingsSegmented("settings-shortcuts-scope", &m.shortcutScope, []internalui.SegmentOption{
					{Label: theme.Tr("全部", "All")},
					{Label: theme.Tr("内置", "Built-in")},
					{Label: theme.Tr("插件", "Plugins")},
				}, func(idx int) {
					m.shortcutScope = idx
					m.requestRedraw()
				})
				resetAll()
			})
		}

		m.renderShortcutConflictNotice()

		if m.shortcutScope == 0 || m.shortcutScope == 1 {
			var trailing func()
			if !hasPlugins {
				trailing = resetAll
			}
			internalui.SettingsGroup(theme.Tr("全局", "Global"), trailing, func() {
				internalui.SettingsRow(theme.Tr("全局唤出", "Global Summon"), func() {
					m.shortcutRecorderTray("settings-rec-search", "global_summon", searchSpec)
				})
				internalui.SettingsRow(theme.Tr("速记小窗", "Quick Note"), func() {
					m.shortcutRecorderTray("settings-rec-quick", "quick_note", quickSpec)
				})
			})

			internalui.SettingsGroup(theme.Tr("应用内", "In App"), nil, func() {
				internalui.SettingsRow(theme.Tr("搜索笔记", "Search Notes"), func() {
					m.shortcutRecorderTray("settings-keycap-search", "search", EffectiveShortcut(st, "search"))
				})
				internalui.SettingsRow(theme.Tr("页内查找", "Find in Page"), func() {
					m.shortcutRecorderTray("settings-keycap-find", "find", EffectiveShortcut(st, "find"))
				})
				internalui.SettingsRow(theme.Tr("新建笔记", "New Note"), func() {
					m.shortcutRecorderTray("settings-keycap-new", "new_note", EffectiveShortcut(st, "new_note"))
				})
				internalui.SettingsRow(theme.Tr("显示或隐藏侧栏", "Toggle Sidebar"), func() {
					m.shortcutRecorderTray("settings-keycap-sidebar", "toggle_sidebar", EffectiveShortcut(st, "toggle_sidebar"))
				})
				if m.AIEnabled == nil || m.AIEnabled() {
					internalui.SettingsRow(theme.Tr("AI Agent 面板", "AI Agent Panel"), func() {
						m.shortcutRecorderTray("settings-keycap-ai", "toggle_ai", EffectiveShortcut(st, "toggle_ai"))
					})
				}
				internalui.SettingsRow(theme.Tr("导出与生成图片", "Export & Image"), func() {
					m.shortcutRecorderTray("settings-keycap-export", "export_image", EffectiveShortcut(st, "export_image"))
				})
				internalui.SettingsRow(theme.Tr("偏好设置", "Settings"), func() {
					internalui.ShortcutKeycap(internalui.SettingsShortcut)
				})
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if (m.shortcutScope == 0 || m.shortcutScope == 2) && hasPlugins {
			pal := theme.Ocean()
			type pluginGroup struct {
				id   string
				name string
				cmds []PluginCommandShortcut
			}
			var groups []pluginGroup
			groupIdx := make(map[string]int, len(pluginCmds))
			for _, cmd := range pluginCmds {
				idx, ok := groupIdx[cmd.PluginID]
				if !ok {
					idx = len(groups)
					groupIdx[cmd.PluginID] = idx
					name := strings.TrimSpace(cmd.PluginName)
					if name == "" {
						name = cmd.PluginID
					}
					groups = append(groups, pluginGroup{id: cmd.PluginID, name: name})
				}
				groups[idx].cmds = append(groups[idx].cmds, cmd)
			}
			for _, grp := range groups {
				internalui.SettingsGroup(grp.name, func() {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(theme.Tr("插件", "Plugin")).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				}, func() {
					for _, cmd := range grp.cmds {
						action := PluginCommandShortcutAction(cmd.PluginID, cmd.CommandID)
						eff := EffectivePluginCommandShortcut(st, cmd.PluginID, cmd.CommandID, cmd.DefaultShortcut)
						probeID := "settings-keycap-plugin-" + cmd.PluginID + "-" + cmd.CommandID
						internalui.SettingsRow(cmd.Title, func() {
							m.shortcutRecorderTray(probeID, action, eff)
						})
					}
				})
			}
		}

		if m.PluginHost != nil && (m.shortcutScope == 0 || m.shortcutScope == 2) {
			m.PluginHost.RenderSettingsSections("shortcuts", m.selectSettingsTab)
		}
	})
}

func (m *Manager) renderPluginShortcutsSection(pluginID string) {
	if m.PluginHost == nil {
		return
	}
	cmds := m.PluginHost.CommandShortcuts(pluginID)
	if len(cmds) == 0 {
		return
	}
	st := m.currentState()
	customized := false
	for _, cmd := range cmds {
		eff := EffectivePluginCommandShortcut(st, cmd.PluginID, cmd.CommandID, cmd.DefaultShortcut)
		if normalizeShortcutSpec(eff) != normalizeShortcutSpec(cmd.DefaultShortcut) {
			customized = true
			break
		}
	}
	ui.Box().Key("plugin-shortcuts-wrap-"+pluginID).Style(style.Width(style.Fill), style.Margin(settingsGroupGap(), 0, 0, 0)).Children(func() {
		internalui.SettingsGroup(theme.Tr("快捷键", "Shortcuts"), func() {
			if customized {
				internalui.SettingsTextAction("plugin-shortcuts-reset-"+pluginID, theme.Tr("恢复默认", "Reset"), nil).OnClick(func() {
					m.recordingShortcut = ""
					m.shortcutConflictNotice = ""
					m.mutateState(func(s *model.AppState) {
						if s.CustomShortcuts == nil {
							return
						}
						for _, cmd := range cmds {
							delete(s.CustomShortcuts, PluginCommandShortcutAction(cmd.PluginID, cmd.CommandID))
						}
						if len(s.CustomShortcuts) == 0 {
							s.CustomShortcuts = nil
						}
					})
				})
			}
			internalui.SettingsTextAction("plugin-shortcuts-all-"+pluginID, theme.Tr("全部快捷键", "All Shortcuts"), nil).OnClick(func() {
				m.selectSettingsTab("shortcuts")
			})
		}, func() {
			m.renderShortcutConflictNotice()
			for _, cmd := range cmds {
				action := PluginCommandShortcutAction(cmd.PluginID, cmd.CommandID)
				eff := EffectivePluginCommandShortcut(st, cmd.PluginID, cmd.CommandID, cmd.DefaultShortcut)
				probeID := "plugin-keycap-" + cmd.PluginID + "-" + cmd.CommandID
				internalui.SettingsRow(cmd.Title, func() {
					m.shortcutRecorderTray(probeID, action, eff)
				})
			}
		})
	})
}

func (m *Manager) renderShortcutConflictNotice() {
	if m.shortcutConflictNotice == "" {
		return
	}
	pal := theme.Ocean()
	noticeRow := ui.Row().Key("settings-shortcut-conflict-notice").Style(style.Width(style.Fill), style.Padding(theme.Space8, theme.Space12, theme.Space8, theme.Space12), style.Margin(0, 0, theme.Space8, 0), style.Radius(theme.RadiusMD), style.Background(pal.WarningSurface))
	noticeRow.Children(func() {
		ui.Text(m.shortcutConflictNotice).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Warning))
	})
}

func (m *Manager) shortcutRecorderTray(id, kind, spec string) {
	pal := theme.Ocean()
	recording := m.recordingShortcut == kind
	emptySpec := strings.TrimSpace(spec) == ""
	accLabel := formatShortcutLabel(spec)
	if recording {
		accLabel = theme.Tr("按下快捷键…", "Press shortcut…")
	} else if emptySpec {
		if kind == "global_summon" || kind == "quick_note" {
			accLabel = theme.Tr("未设置", "Not Set")
		} else {
			accLabel = theme.Tr("点击设置", "Click to set")
		}
	}
	trayBG := style.Transparent
	borderCol := style.Transparent
	if recording {
		trayBG = pal.Selected
		borderCol = pal.Accent
	}
	btn := ui.ButtonBase().Key(id).Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space6, 0, theme.Space6), style.Gap(theme.Space4), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer)).Label(accLabel)
	if theme.GlassShellEnabled() {
		internalui.GlassControlSurface(btn, false, false, recording)
		if recording {
			btn.Style(style.BorderWidth(1), style.BorderColor(pal.Accent))
		}
	} else {
		internalui.AnimateSurfaceColors(btn, trayBG, borderCol, true)
		if !recording {
			btn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
		}
	}
	internalui.TactileCard(btn, false, false, recording, false)
	btn.Children(func() {
		if recording {
			ui.Box().Style(style.Padding(0, theme.Space6, 0, theme.Space6)).Children(func() {
				ui.Text(accLabel).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
			})
			return
		}
		if emptySpec {
			ui.Box().Style(style.Padding(0, theme.Space6, 0, theme.Space6)).Children(func() {
				ui.Text(accLabel).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			})
			return
		}
		for _, part := range hotkeyParts(spec) {
			internalui.ShortcutLabel(part, internalui.ShortcutLabelStyle{
				FontSize:   theme.KeycapFontSize,
				LineHeight: theme.LineMeta,
				FontWeight: theme.WeightMono,
				Color:      pal.TextSecondary,
				IsShortcut: true,
			})
		}
	})
	btn.OnClick(func() {
		if recording {
			m.recordingShortcut = ""
		} else {
			m.recordingShortcut = kind
		}
		m.requestRedraw()
	})
}

func hotkeyParts(spec string) []string {
	norm := normalizeShortcutSpec(spec)
	if norm == "" {
		if strings.TrimSpace(spec) == "" {
			return nil
		}
		return []string{spec}
	}
	tokens := strings.Split(norm, "-")
	keyTok := tokens[len(tokens)-1]
	modToks := tokens[:len(tokens)-1]
	var ctrl, alt, shift, cmd, win bool
	for _, m := range modToks {
		switch m {
		case "ctrl":
			ctrl = true
		case "alt":
			alt = true
		case "shift":
			shift = true
		case "cmd":
			cmd = true
		case "win":
			win = true
		}
	}

	keyLabel := strings.ToUpper(keyTok)
	switch keyTok {
	case "space":
		keyLabel = theme.Tr("空格", "Space")
	case "comma":
		keyLabel = ","
	case "period":
		keyLabel = "."
	case "slash":
		keyLabel = "/"
	case "minus":
		keyLabel = "-"
	case "equal":
		keyLabel = "="
	case "bracketleft":
		keyLabel = "["
	case "bracketright":
		keyLabel = "]"
	case "backspace":
		if theme.IsMacOS() {
			keyLabel = "⌫"
		} else {
			keyLabel = "Backspace"
		}
	case "delete":
		keyLabel = "Del"
	case "enter":
		if theme.IsMacOS() {
			keyLabel = "↩"
		} else {
			keyLabel = "Enter"
		}
	case "escape":
		keyLabel = "Esc"
	case "tab":
		keyLabel = "Tab"
	case "left":
		keyLabel = "←"
	case "right":
		keyLabel = "→"
	case "up":
		keyLabel = "↑"
	case "down":
		keyLabel = "↓"
	case "\\", ";", "'", "`":
		keyLabel = keyTok
	}

	var out []string
	if theme.IsMacOS() {
		if ctrl {
			out = append(out, "⌃")
		}
		if alt {
			out = append(out, "⌥")
		}
		if shift {
			out = append(out, "⇧")
		}
		if cmd {
			out = append(out, "⌘")
		}
	} else {
		if ctrl || cmd {
			out = append(out, "Ctrl")
		}
		if alt {
			out = append(out, "Alt")
		}
		if shift {
			out = append(out, "Shift")
		}
		if win {
			if runtime.GOOS == "windows" {
				out = append(out, "Win")
			} else {
				out = append(out, "Super")
			}
		}
	}
	out = append(out, keyLabel)
	return out
}

func setActionShortcut(s *model.AppState, action, spec string) {
	switch action {
	case "global_summon":
		if normalizeShortcutSpec(spec) == normalizeShortcutSpec(defaultSearchShortcut) {
			s.ShortcutSearch = ""
		} else {
			s.ShortcutSearch = spec
		}
	case "quick_note":
		if normalizeShortcutSpec(spec) == normalizeShortcutSpec(defaultQuickShortcut) {
			s.ShortcutQuick = ""
		} else {
			s.ShortcutQuick = spec
		}
	default:
		if spec == "" {
			if s.CustomShortcuts != nil {
				delete(s.CustomShortcuts, action)
				if len(s.CustomShortcuts) == 0 {
					s.CustomShortcuts = nil
				}
			}
			return
		}
		if s.CustomShortcuts == nil {
			s.CustomShortcuts = make(map[string]string)
		}
		s.CustomShortcuts[action] = spec
	}
}

func (m *Manager) pluginCommandShortcutByAction(action string) (PluginCommandShortcut, bool) {
	if m.PluginHost == nil || !IsPluginCommandShortcutAction(action) {
		return PluginCommandShortcut{}, false
	}
	for _, cmd := range m.PluginHost.CommandShortcuts("") {
		if PluginCommandShortcutAction(cmd.PluginID, cmd.CommandID) == action {
			return cmd, true
		}
	}
	return PluginCommandShortcut{}, false
}

func (m *Manager) effectiveActionShortcut(st model.AppState, action string) string {
	if IsPluginCommandShortcutAction(action) {
		if cmd, ok := m.pluginCommandShortcutByAction(action); ok {
			return EffectivePluginCommandShortcut(st, cmd.PluginID, cmd.CommandID, cmd.DefaultShortcut)
		}
		if st.CustomShortcuts != nil {
			v := strings.TrimSpace(st.CustomShortcuts[action])
			if v == pluginShortcutDisabled {
				return ""
			}
			return v
		}
		return ""
	}
	return EffectiveShortcut(st, action)
}

func setPluginCommandShortcut(s *model.AppState, action, defaultSpec, spec string) {
	normSpec := normalizeShortcutSpec(spec)
	normDef := normalizeShortcutSpec(defaultSpec)
	if normSpec == normDef {
		setActionShortcut(s, action, "")
		return
	}
	if normSpec == "" {
		setActionShortcut(s, action, pluginShortcutDisabled)
		return
	}
	setActionShortcut(s, action, spec)
}

func (m *Manager) clearRecordedGlobalShortcut(action string) {
	m.recordingShortcut = ""
	m.justRecordedPasses = 4
	m.shortcutConflictNotice = ""
	m.mutateState(func(s *model.AppState) {
		setActionShortcut(s, action, globalShortcutDisabled)
	})
}

func (m *Manager) clearRecordedPluginShortcut(action string) {
	m.recordingShortcut = ""
	m.justRecordedPasses = 4
	m.shortcutConflictNotice = ""
	defaultSpec := ""
	if cmd, ok := m.pluginCommandShortcutByAction(action); ok {
		defaultSpec = cmd.DefaultShortcut
	}
	m.mutateState(func(s *model.AppState) {
		setPluginCommandShortcut(s, action, defaultSpec, "")
	})
}

func (m *Manager) applyRecordedShortcut(action, spec string) {
	m.recordingShortcut = ""
	m.justRecordedPasses = 4
	normNew := normalizeShortcutSpec(spec)
	if mods, key, ok := internalui.ParseShortcut(spec); ok &&
		(internalui.IsFixedAppShortcut(mods, key) || (IsPluginCommandShortcutAction(action) && internalui.IsHostReservedShortcut(mods, key))) {
		m.shortcutConflictNotice = theme.Tr("该快捷键为系统保留，请选择其他组合", "This shortcut is reserved by Block")
		return
	}
	var conflictMsg string
	var pluginCmds []PluginCommandShortcut
	if m.PluginHost != nil {
		pluginCmds = m.PluginHost.CommandShortcuts("")
	}
	actionDefault := ""
	if IsPluginCommandShortcutAction(action) {
		for _, cmd := range pluginCmds {
			if PluginCommandShortcutAction(cmd.PluginID, cmd.CommandID) == action {
				actionDefault = cmd.DefaultShortcut
				break
			}
		}
	}

	m.mutateState(func(s *model.AppState) {
		prevSpec := m.effectiveActionShortcut(*s, action)
		if normalizeShortcutSpec(prevSpec) == normNew {
			if IsPluginCommandShortcutAction(action) {
				setPluginCommandShortcut(s, action, actionDefault, spec)
			} else {
				setActionShortcut(s, action, spec)
			}
			return
		}
		for _, other := range shortcutActionSpecs {
			if other.action == action {
				continue
			}
			if normalizeShortcutSpec(EffectiveShortcut(*s, other.action)) == normNew {
				otherLabel := theme.Tr(other.zh, other.en)
				if prevSpec == "" {
					conflictMsg = theme.Tr(
						fmt.Sprintf("该快捷键已被「%s」占用", otherLabel),
						fmt.Sprintf("Shortcut is already used by %s", otherLabel),
					)
					return
				}
				reassigned := prevSpec
				if normalizeShortcutSpec(prevSpec) == normalizeShortcutSpec(other.def) {
					reassigned = ""
				}
				setActionShortcut(s, other.action, reassigned)
				conflictMsg = theme.Tr(
					fmt.Sprintf("已将冲突快捷键从「%s」调整为 %s", otherLabel, formatShortcutLabel(prevSpec)),
					fmt.Sprintf("Reassigned conflicting shortcut from %s to %s", otherLabel, formatShortcutLabel(prevSpec)),
				)
				break
			}
		}
		if conflictMsg == "" {
			for _, other := range pluginCmds {
				otherAction := PluginCommandShortcutAction(other.PluginID, other.CommandID)
				if otherAction == action {
					continue
				}
				otherEff := EffectivePluginCommandShortcut(*s, other.PluginID, other.CommandID, other.DefaultShortcut)
				if otherEff != "" && normalizeShortcutSpec(otherEff) == normNew {
					swapSpec := prevSpec
					if swapSpec != "" {
						if mods, key, ok := internalui.ParseShortcut(swapSpec); ok && internalui.IsHostReservedShortcut(mods, key) {
							swapSpec = ""
						}
					}
					setPluginCommandShortcut(s, otherAction, other.DefaultShortcut, swapSpec)
					if swapSpec == "" {
						conflictMsg = theme.Tr(
							fmt.Sprintf("已清除冲突快捷键「%s」的绑定", other.Title),
							fmt.Sprintf("Cleared conflicting shortcut from %s", other.Title),
						)
					} else {
						conflictMsg = theme.Tr(
							fmt.Sprintf("已将冲突快捷键从「%s」调整为 %s", other.Title, formatShortcutLabel(swapSpec)),
							fmt.Sprintf("Reassigned conflicting shortcut from %s to %s", other.Title, formatShortcutLabel(swapSpec)),
						)
					}
					break
				}
			}
		}
		if IsPluginCommandShortcutAction(action) {
			setPluginCommandShortcut(s, action, actionDefault, spec)
		} else {
			setActionShortcut(s, action, spec)
		}
	})
	m.shortcutConflictNotice = conflictMsg
}

func normalizeShortcutSpec(spec string) string {
	s := strings.ToLower(strings.TrimSpace(spec))
	if s == "" {
		return ""
	}
	trailingMinus := strings.HasSuffix(s, "--") || strings.HasSuffix(s, "+-")
	s = strings.ReplaceAll(s, "+", "-")
	var ctrl, alt, shift, cmd, win bool
	var keyPart string
	for _, p := range strings.Split(s, "-") {
		switch p {
		case "":
			continue
		case "cmd", "cmdorctrl", "meta", "super", "command", "secondary":
			cmd = true
		case "win":
			win = true
		case "ctrl", "control":
			ctrl = true
		case "alt", "opt", "option":
			alt = true
		case "shift":
			shift = true
		case "comma", ",":
			keyPart = "comma"
		case "period", ".":
			keyPart = "period"
		case "slash", "/":
			keyPart = "slash"
		case "minus", "-":
			keyPart = "minus"
		case "equal", "=", "plus":
			keyPart = "equal"
		case "bracketleft", "[":
			keyPart = "bracketleft"
		case "bracketright", "]":
			keyPart = "bracketright"
		case "backslash", "\\":
			keyPart = "\\"
		case "semicolon", ";":
			keyPart = ";"
		case "quote", "apostrophe", "'":
			keyPart = "'"
		case "backquote", "grave", "`":
			keyPart = "`"
		case "return", "enter":
			keyPart = "enter"
		case "esc", "escape":
			keyPart = "escape"
		case "del", "delete":
			keyPart = "delete"
		case "arrowleft", "left":
			keyPart = "left"
		case "arrowright", "right":
			keyPart = "right"
		case "arrowup", "up":
			keyPart = "up"
		case "arrowdown", "down":
			keyPart = "down"
		default:
			keyPart = p
		}
	}
	if trailingMinus && keyPart == "" {
		keyPart = "minus"
	}
	if keyPart == "" {
		return ""
	}
	if theme.IsMacOS() && win {
		cmd, win = true, false
	}
	if !theme.IsMacOS() && ctrl {
		cmd, ctrl = true, false
	}
	var parts []string
	if ctrl {
		parts = append(parts, "ctrl")
	}
	if alt {
		parts = append(parts, "alt")
	}
	if shift {
		parts = append(parts, "shift")
	}
	if cmd {
		parts = append(parts, "cmd")
	}
	if win {
		parts = append(parts, "win")
	}
	parts = append(parts, keyPart)
	return strings.Join(parts, "-")
}

func formatShortcutLabel(spec string) string {
	parts := hotkeyParts(spec)
	if len(parts) == 0 {
		return spec
	}
	if theme.IsMacOS() {
		return strings.Join(parts, "")
	}
	return strings.Join(parts, "+")
}

func inputEventToShortcutSpec(ev ui.InputEvent) (string, bool) {
	if ev.Mods == 0 || ev.Key == ui.KeyUnknown {
		return "", false
	}
	keyPart := shortcutKeyName(ev.Key)
	if keyPart == "" {
		return "", false
	}
	var parts []string
	if theme.IsMacOS() && ev.Mods&ui.Ctrl != 0 {
		parts = append(parts, "ctrl")
	}
	if ev.Mods&ui.Alt != 0 {
		parts = append(parts, "alt")
	}
	if ev.Mods&ui.Shift != 0 {
		parts = append(parts, "shift")
	}
	if ev.Mods&ui.Cmd != 0 {
		parts = append(parts, "cmd")
	}
	if !theme.IsMacOS() && ev.Mods&ui.Super != 0 {
		parts = append(parts, "win")
	}
	parts = append(parts, keyPart)
	return strings.Join(parts, "-"), true
}

func shortcutKeyName(k ui.Key) string {
	switch k {
	case ui.KeySpace:
		return "space"
	case ui.KeyTab:
		return "tab"
	case ui.KeyEnter:
		return "enter"
	case ui.KeyBackspace:
		return "backspace"
	case ui.KeyDelete:
		return "delete"
	case ui.KeyLeft:
		return "left"
	case ui.KeyRight:
		return "right"
	case ui.KeyUp:
		return "up"
	case ui.KeyDown:
		return "down"
	case ui.KeyComma:
		return "comma"
	case ui.KeyPeriod:
		return "period"
	case ui.KeySlash:
		return "slash"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBackquote:
		return "`"
	case ui.KeyMinus:
		return "minus"
	case ui.KeyEqual:
		return "equal"
	case ui.KeyBracketLeft:
		return "bracketleft"
	case ui.KeyBracketRight:
		return "bracketright"
	default:
		if k >= ui.KeyF1 && k <= ui.KeyF12 {
			return fmt.Sprintf("f%d", 1+int(k-ui.KeyF1))
		}
		if k >= ui.KeyA && k <= ui.KeyZ {
			return string(rune('a' + (k - ui.KeyA)))
		}
		if k >= ui.Key0 && k <= ui.Key9 {
			return string(rune('0' + (k - ui.Key0)))
		}
		return ""
	}
}
