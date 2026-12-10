package pluginui

import (
	"strings"
	"sync"
	"time"

	"block/internal/icons"
	"block/internal/modals"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	storedata "block/store"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var _ modals.PluginSettingsHost = (*Controller)(nil)

// AICreatorHooks wires the App Store's "Create Plugin" flow to Block's built-in AI panel.
type AICreatorHooks struct {
	IsReady     func() bool
	OpenCreator func(prefillIdea string)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Controller bridges Block's Settings UI with the App Store catalog and installed plugin Supervisor.
type Controller struct {
	sup         *plugins.Supervisor
	storeReadme *storeReadmePreview
	logMedia    *logMediaStore

	mu                       sync.Mutex
	storeQuery               string
	storeQuerySig            *ui.Signal[string]
	storeSource              string
	storeSort                string
	storeFilterOpen          bool
	storeFilterAnchor        ui.Rect
	storeFilterCursor        int
	storeDevMenuOpen         bool
	storeDevMenuAnchor       ui.Rect
	storeDevMenuCursor       int
	storeMenuFocusPending    bool
	storeLinkDialogOpen      bool
	storeLinkFocusPending    bool
	storeSearchFocused       bool
	storePromptCopiedAt      time.Time
	storeEmptyPromptCopiedAt time.Time
	storeCreateBtnLocale     string
	storeCreateBtnNarrow     bool
	storeCreateBtnMinW       float32
	storeErrorCopiedAt       time.Time
	storeLocalImportOpen     bool
	storeDevErrDialogOpen    bool
	storeDevErrPlugin        plugins.DevPlugin
	storeDevErrCopiedAt      time.Time
	storeClipFallbackOpen    bool
	storeClipFallbackTitle   string
	storeClipFallbackText    string
	storeClipRetryAt         time.Time
	storeCategory            plugins.Category
	storeBaseSnap            *storeBaseSnapshot
	storeViewSnap            *storeViewSnapshot
	storeHeroIndex           int
	storeHeroDir             int
	storeHeroLastSwitch      time.Time
	storeHeroElapsed         time.Duration
	storeHeroPaused          bool
	storeHeroHovered         bool
	storeHeroLive            bool // countdown is advancing right now (not hovered)
	storeHeroTimerCancel     func()
	storeFileDragOver        bool
	storeWasUpdating         map[string]bool
	storeUpdateDoneAt        map[string]time.Time
	storeBatchWasUpdating    bool
	storeBatchDoneAt         time.Time
	storeArtMu               sync.Mutex
	storeArt                 map[storeArtKey]*ui.SVG
	aiHooks                  AICreatorHooks
	onSuggestPlugin          func(category plugins.Category)
	onOpenStore              func()
	isStoreVisibleFn         func() bool
	nextPromptID             uint64
	permQueue                []pendingPermissionPrompt
	manualSpec               string
	drafts                   map[string]map[string]string
	draftSigs                map[string]map[string]*ui.Signal[string]
	lastSynced               map[string]map[string]string
	secretRevealed           map[string]map[string]bool
	selectStates             map[string]map[string]*bui.DropdownSelectState
	treemapStates            map[string]map[string]*bui.TreemapState
	cardExpanded             map[string]map[string]bool

	titlebarMenuOpen      bool
	titlebarMenuTarget    string
	titlebarMenuAnchor    ui.Rect
	titlebarMenuCursor    int
	titlebarErrOpen       bool
	titlebarErrPluginID   string
	titlebarErrNotebook   string
	titlebarErrAnchor     ui.Rect
	titlebarErrScroll     *ui.ScrollState
	titlebarErrCopiedAt    time.Time
	titlebarErrAICopiedAt  time.Time
	titlebarErrCopyTimer   *time.Timer
	titlebarErrAICopyTimer *time.Timer
	activeSettingsTab      string
}

// NewController constructs a PluginSettingsHost controller backed by sup.
func NewController(sup *plugins.Supervisor) *Controller {
	if sup != nil {
		sup.StartCatalogAutoRefresh()
	}
	return &Controller{
		sup:               sup,
		logMedia:          newLogMediaStore(),
		storeWasUpdating:  make(map[string]bool),
		storeUpdateDoneAt: make(map[string]time.Time),
		drafts:            make(map[string]map[string]string),
		draftSigs:         make(map[string]map[string]*ui.Signal[string]),
		lastSynced:        make(map[string]map[string]string),
		secretRevealed:    make(map[string]map[string]bool),
		selectStates:      make(map[string]map[string]*bui.DropdownSelectState),
		treemapStates:     make(map[string]map[string]*bui.TreemapState),
		cardExpanded:      make(map[string]map[string]bool),
	}
}

// Supervisor returns the underlying plugin Supervisor.
func (c *Controller) Supervisor() *plugins.Supervisor {
	return c.sup
}

func (c *Controller) storeQuerySignal(initial string) *ui.Signal[string] {
	if c.storeQuerySig == nil {
		c.storeQuerySig = ui.NewSignal(initial)
	} else if c.storeQuerySig.Peek() != initial {
		bui.PostSignalSet(ui.Current(), c.storeQuerySig, initial)
	}
	return c.storeQuerySig
}

func (c *Controller) scheduleTitlebarErrCopyRedraw(ai bool) {
	sup := c.sup
	if sup == nil {
		return
	}
	c.mu.Lock()
	var slot **time.Timer
	if ai {
		slot = &c.titlebarErrAICopyTimer
	} else {
		slot = &c.titlebarErrCopyTimer
	}
	if *slot != nil {
		(*slot).Stop()
	}
	*slot = time.AfterFunc(1550*time.Millisecond, func() {
		if c.titlebarErrOpen {
			sup.NotifyRedraw()
		}
	})
	c.mu.Unlock()
}

// OpenStoreSource presents a linked source for review without installing it.
func (c *Controller) OpenStoreSource(source string) {
	if c.sup == nil {
		return
	}
	if source == "" {
		c.closeStoreReadme()
		return
	}
	repo := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(source, "github:"), "https://github.com/"), "/")
	if catalog := c.sup.Catalog(); source != "" && catalog != nil {
		for _, entry := range catalog.Apps {
			if source == entry.ID || (entry.Repo != "" && strings.EqualFold(repo, entry.Repo)) || source == entry.DownloadURL {
				installed, _ := c.sup.GetInstalled(entry.ID)
				c.openStoreReadme(entry, installed)
				return
			}
		}
	}
	c.closeStoreReadme()
}

// SettingsTabChanged follows settings navigation. Opening or closing a detail
// stays within the store tab and therefore does not reload the catalog.
func (c *Controller) SettingsTabChanged(previous, current string) {
	c.activeSettingsTab = current
	if c.sup == nil {
		return
	}
	c.sup.SetActiveSettingsTab(current)
	c.CloseTitlebarOverlays()
	if modals.IsStoreTab(previous) {
		c.closeStoreReadme()
	}
	if modals.IsStoreTab(current) {
		c.setStoreCategory("")
	}
	c.closeStoreMenus()
	if modals.IsStoreTab(current) && !modals.IsStoreTab(previous) {
		c.storeHeroIndex = 0
		c.storeHeroDir = 1
		c.storeHeroPaused = false
		c.storeHeroLastSwitch = time.Time{}
		c.storeHeroElapsed = 0
		c.storeHeroLive = false
		c.sup.RefreshCatalogAsync()
		c.sup.RefreshDevPluginsAsync()
	} else if previous == "" && current != "" {
		// The freshness probe may hop to the UI loop; never block the current frame on it.
		go c.sup.RefreshCatalogIfStaleAsync(2 * time.Minute)
	}
}

func (c *Controller) selectStoreHero(index, dir int, manual bool, now time.Time) {
	if dir == 0 {
		dir = 1
	}
	c.storeHeroIndex = index
	c.storeHeroDir = dir
	c.storeHeroLastSwitch = now
	c.storeHeroElapsed = 0
	if manual {
		c.storeHeroPaused = true
	}
}

func (c *Controller) StoreListing(tab string) bool {
	return c.sup != nil && modals.IsStoreTab(tab) && !c.storeDetailOpen()
}

// IsStoreLightboxOpen reports whether the App Store README full-window media lightbox is open.
func (c *Controller) IsStoreLightboxOpen() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	preview := c.storeReadme
	c.mu.Unlock()
	return preview != nil && preview.lightbox.Open
}

func (c *Controller) closeStoreMenus() {
	c.storeFilterOpen = false
	c.storeDevMenuOpen = false
	c.storeLinkDialogOpen = false
	c.storeLocalImportOpen = false
	c.storeDevErrDialogOpen = false
	c.storeClipFallbackOpen = false
}

// InstalledCount returns the number of installed plugins that provide a Settings page.
func (c *Controller) InstalledCount() int {
	if c.sup == nil {
		return 0
	}
	n := 0
	for _, inst := range c.sup.Installed() {
		if inst.Manifest.ID == plugins.DiagnosticsPluginID || !inst.Manifest.HasSettingsPage() {
			continue
		}
		n++
	}
	return n
}

// CommandShortcuts returns enabled plugin commands for shortcut customization.
// Passing an empty pluginID returns commands from every enabled plugin.
func (c *Controller) CommandShortcuts(pluginID string) []modals.PluginCommandShortcut {
	if c.sup == nil {
		return nil
	}
	cmds := c.sup.Commands()
	if len(cmds) == 0 {
		return nil
	}
	out := make([]modals.PluginCommandShortcut, 0, len(cmds))
	for _, cmd := range cmds {
		if pluginID != "" && cmd.PluginID != pluginID {
			continue
		}
		out = append(out, modals.PluginCommandShortcut{
			PluginID:        cmd.PluginID,
			PluginName:      cmd.PluginName,
			CommandID:       cmd.ID,
			Title:           cmd.Title,
			DefaultShortcut: cmd.Shortcut,
		})
	}
	return out
}

// NavEntries returns the lower-partition Settings sidebar entries: App Store followed by installed plugins with Settings pages.
func (c *Controller) NavEntries() []modals.PluginNavEntry {
	storeSpec := plugins.AppStoreIconSpec()
	var installed []plugins.InstalledApp
	if c.sup != nil {
		installed = c.sup.Installed()
	}
	entries := []modals.PluginNavEntry{
		{
			TabID:       modals.TabAppStore,
			Title:       theme.Tr("应用商店", "App Store"),
			UpdateCount: len(updatableStoreEntries(c)),
			DrawIcon: func(size float32, colors theme.IconColors, active bool) {
				DrawDuoSpecAnimated(storeSpec, size, colors, active)
			},
		},
	}
	if c.sup == nil {
		return entries
	}
	locale := c.sup.Locale()
	for _, inst := range installed {
		if inst.Manifest.ID == plugins.DiagnosticsPluginID || !inst.Manifest.HasSettingsPage() {
			continue
		}
		app := inst
		hasErr := c.sup.HasPluginError(app.Manifest.ID)
		lit := app.Enabled && !hasErr
		_, starting, _, _ := c.pluginVisualState(app.Manifest.ID, app)
		disabledLabel := ""
		if app.NeedsUpdate {
			disabledLabel = pluginUpdateRequiredLabel()
		}
		entries = append(entries, modals.PluginNavEntry{
			TabID:         modals.TabPluginPrefix + app.Manifest.ID,
			Title:         app.Manifest.Name.Resolve(locale),
			Beta:          app.Manifest.Beta,
			Delisted:      storedata.Blocklisted(app.Manifest.ID, app.Manifest.Repo),
			Lit:           lit,
			Starting:      starting,
			StatusDot:     app.Enabled,
			HasError:      hasErr,
			DisabledLabel: disabledLabel,
			DrawIcon: func(size float32, colors theme.IconColors, active bool) {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if svg := c.pluginIconArt(app.Manifest); svg != nil {
					ui.Image(svg.WithDark(theme.IsDark())).Style(s.Width(size), s.Height(size), s.NoShrink(true))
					return
				}
				DrawDuoSpecAnimated(app.Manifest.Icon, size, colors, active)
			},
		})
	}
	return entries
}

// TabTitle returns the localized header title for the App Store or an installed plugin tab.
func (c *Controller) TabTitle(tab string) string {
	if modals.IsStoreTab(tab) {
		return theme.Tr("应用商店", "App Store")
	}
	if pluginID, ok := strings.CutPrefix(tab, modals.TabPluginPrefix); ok {
		if c.sup != nil {
			if inst, found := c.sup.GetInstalled(pluginID); found {
				return inst.Manifest.Name.Resolve(c.sup.Locale())
			}
		}
		return pluginID
	}
	return ""
}

// pluginVisualState resolves the master switch and header icon states for one installed plugin.
func (c *Controller) pluginVisualState(pluginID string, inst plugins.InstalledApp) (vs plugins.PluginViewState, starting, failed, live bool) {
	declarative := inst.Manifest.IsDeclarativeOnly()
	if inst.Enabled && !declarative {
		vs = c.sup.EnsurePluginView(pluginID)
	}
	starting = inst.Enabled && !declarative && vs.Loading && vs.Page == nil
	failed = inst.Enabled && !declarative && !vs.Loading && vs.Error != "" && vs.Page == nil
	live = inst.Enabled && (declarative || (!starting && !failed))
	return vs, starting, failed, live
}

// TabIsBeta reports whether the given Settings tab is a plugin declaring beta=true in its manifest.
func (c *Controller) TabIsBeta(tab string) bool {
	pluginID, ok := strings.CutPrefix(tab, modals.TabPluginPrefix)
	if !ok || pluginID == "" || c.sup == nil {
		return false
	}
	if inst, found := c.sup.GetInstalled(pluginID); found {
		return inst.Manifest.Beta
	}
	return false
}

// RenderHeaderExtras renders the trailing controls in the Settings body header
// for App Store listing (search/source/sort) or standalone Settings fallback.
func (c *Controller) RenderHeaderExtras(tab string, onSelectTab func(nextTab string)) {
	if c.sup == nil {
		return
	}
	if modals.IsStoreTab(tab) {
		if c.storeDetailOpen() {
			renderStoreDetailBack(c)
		} else {
			renderStoreHeaderExtras(c, false)
		}
		return
	}
	c.closeStoreReadme()
	c.RenderTitlebarTrailing(tab, onSelectTab)
}

// RenderTabBody renders the main body of the App Store or an installed plugin Settings page.
func (c *Controller) RenderTabBody(tab string, onSelectTab func(nextTab string)) {
	if c.sup == nil {
		return
	}
	if modals.IsStoreTab(tab) {
		if c.storeDetailOpen() {
			renderStoreDetail(c, onSelectTab)
			return
		}
		renderStoreBody(c, onSelectTab)
		return
	}
	c.closeStoreReadme()
	pluginID, ok := strings.CutPrefix(tab, modals.TabPluginPrefix)
	if !ok || pluginID == "" {
		return
	}
	inst, isInstalled := c.sup.GetInstalled(pluginID)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !isInstalled {
		pal := theme.Ocean()
		ui.Column().Key("plugin-not-installed-"+pluginID).Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			bui.SettingsSection(func() {
				bui.SettingsRowFrame(ui.Row()).Style(s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(theme.Tr("该插件尚未安装", "This plugin is not installed")).
						Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary))
					pkgIc := icons.Package
					btn := bui.ActionButton("plugin-go-store-"+pluginID, theme.Tr("前往应用商店", "Go to App Store"), &pkgIc, bui.ButtonSecondary, false)
					btn.OnClick(func() {
						if onSelectTab != nil {
							onSelectTab(modals.TabAppStore)
						}
					})
				})
			})
		})
		return
	}
	delisted := storedata.Blocklisted(inst.Manifest.ID, inst.Manifest.Repo)
	if !inst.Manifest.HasSettingsPage() {
		if onSelectTab != nil {
			c.openInstalledPluginReadme(inst)
			onSelectTab(modals.TabAppStore)
			return
		}
		renderPluginDormantOverview(c, inst, onSelectTab)
		return
	}
	if !inst.Enabled {
		renderPluginDormantOverview(c, inst, onSelectTab)
		return
	}

	vs := c.sup.EnsurePluginView(pluginID)

	tabGap := theme.SettingsSectionGap
	if theme.GlassShellEnabled() {
		tabGap = theme.Space20
	}
	ui.Column().Key("plugin-tab-body-"+pluginID).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(tabGap)).Children(func() {
		if vs.Page == nil {
			renderPluginDormantOverview(c, inst, onSelectTab)
			return
		}
		if delisted {
			renderPluginDelistedBanner(c, inst, onSelectTab)
		}

		if vs.Page.RefreshIntervalMs > 0 {
			c.sup.ScheduleLiveRefresh(pluginID, vs.Page.RefreshIntervalMs)
		}
		renderPageCards(

			pluginID,
			vs.Page,
			vs.Values,
			actionFeedbackFromView(vs),
			c.inputBindingsFor(pluginID),
			func(controlID string, nextValue any, immediate bool) {
				c.sup.UpdateControlValue(pluginID, controlID, nextValue, immediate)
			},
			func(actionID string, _ map[string]any) {
				c.sup.TriggerActionAsync(pluginID, actionID)
			},
		)
	})
}

func renderPluginDelistedBanner(ctrl *Controller, inst plugins.InstalledApp, onSelectTab func(nextTab string)) {
	pal := theme.Ocean()
	pluginID := inst.Manifest.ID
	uninstBusy := ctrl.sup.IsPluginUninstalling(pluginID)
	bannerRadius := theme.RadiusXL
	if theme.GlassShellEnabled() {
		bannerRadius = theme.RadiusMenuG
	}
	// TODO(mygo 1.0): .Background(pal.WarningSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(pal.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("plugin-delisted-banner-"+pluginID).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.CardPadY, theme.CardPadX), s.Gap(theme.Space12), s.Align(s.Center), s.Radius(bannerRadius), s.Background(pal.WarningSurface), s.BorderWidth(1), s.BorderColor(pal.Warning)).Children(func() {
		// TODO(mygo 1.0): .Background(pal.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(theme.HeightLarge), s.Height(theme.HeightLarge), s.NoShrink(true), s.Radius(theme.RadiusLG), s.Background(pal.Card), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			icons.Draw(icons.PauseCircle, theme.IconRow, pal.TintedIconColors(pal.Warning))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(theme.Tr("该插件已下架", "This plugin has been delisted")).
				Style(s.FontSize(theme.FontTitle), s.FixedLineHeight(theme.LineTitle), s.FontWeight(s.Weight(
					theme.WeightTitle)), s.TextColor(pal.Text), s.SingleLine(true), s.Ellipsis("…"))
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(theme.Tr("商店不再提供此插件的更新与支持，建议卸载", "No longer available or maintained in the App Store. Uninstalling is recommended.")).
				Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary))
		})
		label := theme.Tr("卸载", "Uninstall")
		if uninstBusy {
			label = theme.Tr("卸载中…", "Uninstalling…")
		}
		btn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
			ID:       "plugin-delisted-uninstall-" + pluginID,
			Label:    label,
			Style:    bui.ButtonDanger,
			Disabled: uninstBusy,
			Loading:  uninstBusy,
			Height:   theme.HeightControl,
		})
		btn.OnClick(func() {
			if !uninstBusy {
				ctrl.uninstallPlugin(pluginID, func() {
					if onSelectTab != nil {
						onSelectTab(modals.TabAppStore)
					}
				})
			}
		})
	})
}

func pluginUpdateRequiredLabel() string {
	return theme.Tr("需要更新", "Update required")
}

func renderPluginUpdateRequired() {
	// TODO(mygo 1.0): .TextColor(theme.Ocean().Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(pluginUpdateRequiredLabel()).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(theme.Ocean().Warning), s.SingleLine(true), s.NoShrink(true))
}

func renderPluginDormantOverview(ctrl *Controller, inst plugins.InstalledApp, onSelectTab func(nextTab string)) {
	pal := theme.Ocean()
	locale := ctrl.sup.Locale()
	summary := strings.TrimSpace(inst.Manifest.Summary.Resolve(locale))
	category := plugins.CategoryLabel(inst.Manifest.EffectiveCategory(), locale)
	source := strings.TrimSpace(inst.Manifest.Author)
	if catalog := ctrl.sup.Catalog(); catalog != nil {
		for _, entry := range catalog.Apps {
			if entry.ID == inst.Manifest.ID {
				if storeAppSource(ctrl, entry, inst, true) == storeSourceOfficial {
					source = theme.Tr("官方", "Official")
				}
				break
			}
		}
	}
	if source == "" {
		source = theme.Tr("本地安装", "Local")
	}
	version := strings.TrimSpace(inst.Manifest.Version)

	ui.Column().Key("plugin-dormant-wrap-"+inst.Manifest.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.SettingsSectionGap), bui.SurfaceStageTransition()).Children(func() {
		if storedata.Blocklisted(inst.Manifest.ID, inst.Manifest.Repo) {
			renderPluginDelistedBanner(ctrl, inst, onSelectTab)
		}
		if !inst.Enabled {
			appName := strings.TrimSpace(inst.Manifest.Name.Resolve(locale))
			bannerTitle := theme.Tr("插件已停用", "Plugin disabled")
			if appName != "" {
				bannerTitle = theme.Tr(appName+"已停用", appName+" is disabled")
			}
			if inst.NeedsUpdate {
				bannerTitle = pluginUpdateRequiredLabel()
			}
			bannerRadius := theme.RadiusXL
			if theme.GlassShellEnabled() {
				bannerRadius = theme.RadiusMenuG
			}
			// TODO(mygo 1.0): .Background(pal.WarningSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(pal.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("plugin-disabled-banner-"+inst.Manifest.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.CardPadY, theme.CardPadX), s.Gap(theme.Space12), s.Align(s.Center), s.Radius(bannerRadius), s.Background(pal.WarningSurface), s.BorderWidth(1), s.BorderColor(pal.Warning)).Children(func() {
				// TODO(mygo 1.0): .Background(pal.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(theme.HeightLarge), s.Height(theme.HeightLarge), s.NoShrink(true), s.Radius(theme.RadiusLG), s.Background(pal.Card), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					icons.Draw(icons.PauseCircle, theme.IconRow, pal.TintedIconColors(pal.Warning))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space2)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(bannerTitle).Style(s.FontSize(theme.FontTitle), s.FixedLineHeight(theme.LineTitle), s.FontWeight(s.Weight(
						theme.WeightTitle)), s.TextColor(pal.Text), s.SingleLine(true), s.Ellipsis("…"))
					if !inst.NeedsUpdate {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(theme.Tr("启用后即可使用插件功能与设置项", "Enable to use this plugin's features and settings")).
							Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary))
					}
				})
				if inst.NeedsUpdate {
					entry := ctrl.findCatalogEntry(inst.Manifest.ID)
					if entry != nil && storeEntryHasUpdate(*entry, inst) {
						_, installingID, _, _ := ctrl.sup.StoreStatus()
						renderStoreCardAction(ctrl, storeCard{entry: *entry, installed: inst, isInstalled: true},
							ctrl.sup.IsInstalling(entry.ID), false, installingID, nil)
					}
					return
				}
				enableBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
					ID:     "plugin-dormant-enable-" + inst.Manifest.ID,
					Label:  theme.Tr("立即启用", "Enable"),
					Style:  bui.ButtonPrimary,
					Height: theme.HeightControl,
				})
				enableBtn.OnClick(func() {
					ctrl.sup.SetPluginEnabled(inst.Manifest.ID, true)
				})
			})
		}

		dormantCard := ui.Column().Key("plugin-dormant-"+inst.Manifest.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space12))
		if theme.GlassShellEnabled() {
			dormantCard.Style(s.Padding(theme.GlassGroupPadY, theme.GlassGroupPadX))
			bui.GroupCardSurface(dormantCard)
		} else {
			dormantCard.Style(s.Padding(theme.CardPadY, theme.CardPadX), s.Radius(theme.RadiusXL), s.Background(pal.Card), s.BorderWidth(1), s.BorderColor(pal.Hairline))
		}
		dormantCard.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if summary != "" {
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(summary).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineTitle), s.TextColor(pal.Text))
				// TODO(mygo 1.0): .Background(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Hairline))
			}
			metaRow := func(k, v string, truncateMiddle bool) {
				if strings.TrimSpace(v) == "" {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space16), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(k).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					val := ui.Text(v).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.TextSecondary), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					if truncateMiddle {
						val.TruncateMiddle()
					}
				})
			}
			metaRow(theme.Tr("分类", "Category"), category, false)
			metaRow(theme.Tr("来源", "Source"), source, false)
			if version != "" {
				metaRow(theme.Tr("版本", "Version"), "v"+strings.TrimPrefix(version, "v"), true)
			}
		})
	})
}

func (c *Controller) storeCategoryValue() plugins.Category {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.storeCategory
}

func (c *Controller) setStoreCategory(v plugins.Category) {
	c.mu.Lock()
	c.storeCategory = v
	c.mu.Unlock()
}

// SetAICreatorHooks registers callbacks that inspect AI availability and route
// plugin creation either directly to the AI panel or to AI setup.
func (c *Controller) SetAICreatorHooks(hooks AICreatorHooks) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.aiHooks = hooks
	c.mu.Unlock()
}

func (c *Controller) aiCreatorHooks() AICreatorHooks {
	if c == nil {
		return AICreatorHooks{}
	}
	c.mu.Lock()
	hooks := c.aiHooks
	c.mu.Unlock()
	return hooks
}

// SetOnSuggestPlugin registers the host callback triggered by the "Suggest a plugin"
// action in App Store empty states (typically opening the Feedback modal).
func (c *Controller) SetOnSuggestPlugin(fn func(category plugins.Category)) {
	c.mu.Lock()
	c.onSuggestPlugin = fn
	c.mu.Unlock()
}

func (c *Controller) suggestPlugin(cat plugins.Category) {
	c.mu.Lock()
	fn := c.onSuggestPlugin
	c.mu.Unlock()
	if fn != nil {
		fn(cat)
	}
}

func (c *Controller) manualSpecValue() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.manualSpec
}

func (c *Controller) setManualSpec(v string) {
	c.mu.Lock()
	c.manualSpec = v
	c.mu.Unlock()
}

func (c *Controller) clearManualSpec() {
	c.mu.Lock()
	c.manualSpec = ""
	c.mu.Unlock()
}

func (c *Controller) uninstallPlugin(pluginID string, onDone func()) {
	c.sup.UninstallAsync(pluginID, func() {
		c.clearPluginState(pluginID)
		if onDone == nil {
			return
		}
		// UninstallAsync finishes on a background goroutine; Settings state
		// (selected tab, shortcut recording) is owned by the main thread.
		if mygo.App.IsReady() {
			mygo.RunOnMain(onDone)
		} else {
			onDone()
		}
	})
}

func (c *Controller) pluginStateKey(pluginID string) string {
	return c.surfaceStateKey(pluginID, plugins.SurfaceSettingsPage)
}

func (c *Controller) surfaceStateKey(pluginID string, surface plugins.Surface) string {
	nbRoot := ""
	if c.sup != nil {
		nbRoot = c.sup.NotebookRoot()
	}
	if surface == "" || surface == plugins.SurfaceSettingsPage {
		return nbRoot + "\x00" + pluginID
	}
	return nbRoot + "\x00" + string(surface) + "\x00" + pluginID
}

func (c *Controller) clearPluginState(pluginID string) {
	suffix := "\x00" + pluginID
	c.mu.Lock()
	for k := range c.drafts {
		if strings.HasSuffix(k, suffix) {
			delete(c.drafts, k)
		}
	}
	for k := range c.lastSynced {
		if strings.HasSuffix(k, suffix) {
			delete(c.lastSynced, k)
		}
	}
	for k := range c.secretRevealed {
		if strings.HasSuffix(k, suffix) {
			delete(c.secretRevealed, k)
		}
	}
	for k := range c.selectStates {
		if strings.HasSuffix(k, suffix) {
			delete(c.selectStates, k)
		}
	}
	for k := range c.treemapStates {
		if strings.HasSuffix(k, suffix) {
			delete(c.treemapStates, k)
		}
	}
	for k := range c.cardExpanded {
		if strings.HasSuffix(k, suffix) {
			delete(c.cardExpanded, k)
		}
	}
	c.mu.Unlock()
}

func (c *Controller) inputBindingsFor(pluginID string) *InputBindings {
	return c.inputBindingsForSurface(pluginID, plugins.SurfaceSettingsPage)
}

func (c *Controller) inputBindingsForSurface(pluginID string, surface plugins.Surface) *InputBindings {
	var pickDirectory func(controlID, title string)
	if surface == "" {
		surface = plugins.SurfaceSettingsPage
	}
	if c.sup.CanPickDirectory() {
		pickDirectory = func(controlID, title string) {
			c.sup.PickSurfaceDirectoryForControl(pluginID, surface, controlID, title)
		}
	}
	var pickFile func(controlID, title string, extensions []string)
	if c.sup.CanPickFile() {
		pickFile = func(controlID, title string, extensions []string) {
			c.sup.PickSurfaceFileForControl(pluginID, surface, controlID, title, extensions)
		}
	}
	stateKey := c.surfaceStateKey(pluginID, surface)
	var pickChecklistFolder func(controlID, title string)
	if c.sup.CanPickDirectory() {
		pickChecklistFolder = func(controlID, title string) {
			c.sup.PickChecklistFolderForControl(pluginID, surface, controlID, title)
		}
	}
	return &InputBindings{
		LogMedia:            c.logMedia,
		CanCopyClipboard:    c.sup == nil || c.sup.PluginHasPermission(pluginID, plugins.PermClipboardWrite),
		PickDirectory:       pickDirectory,
		PickFile:            pickFile,
		PickChecklistFolder: pickChecklistFolder,
		SetInputFocus:       c.sup.SurfaceInputFocus(pluginID, surface),
		IsCardExpanded: func(cardID string, defaultCollapsed bool) bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.cardExpanded[stateKey] == nil {
				c.cardExpanded[stateKey] = make(map[string]bool)
			}
			if expanded, ok := c.cardExpanded[stateKey][cardID]; ok {
				return expanded
			}
			initial := !defaultCollapsed
			c.cardExpanded[stateKey][cardID] = initial
			return initial
		},
		ToggleCardExpanded: func(cardID string, defaultCollapsed bool) {
			c.mu.Lock()
			if c.cardExpanded[stateKey] == nil {
				c.cardExpanded[stateKey] = make(map[string]bool)
			}
			cur := !defaultCollapsed
			if prev, ok := c.cardExpanded[stateKey][cardID]; ok {
				cur = prev
			}
			c.cardExpanded[stateKey][cardID] = !cur
			c.mu.Unlock()
			c.sup.NotifyRedraw()
		},
		TreemapState: func(controlID string) *bui.TreemapState {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.treemapStates[stateKey] == nil {
				c.treemapStates[stateKey] = make(map[string]*bui.TreemapState)
			}
			st := c.treemapStates[stateKey][controlID]
			if st == nil {
				st = &bui.TreemapState{}
				c.treemapStates[stateKey][controlID] = st
			}
			return st
		},
		OnTreemapSelect: func() {
			c.sup.NotifyRedraw()
		},
		SelectState: func(controlID string) *bui.DropdownSelectState {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.selectStates[stateKey] == nil {
				c.selectStates[stateKey] = make(map[string]*bui.DropdownSelectState)
			}
			st := c.selectStates[stateKey][controlID]
			if st == nil {
				st = &bui.DropdownSelectState{Cursor: -1}
				c.selectStates[stateKey][controlID] = st
			}
			return st
		},
		ResolveDraft: func(controlID, fallback string) string {
			c.mu.Lock()
			defer c.mu.Unlock()
			pDrafts := c.drafts[stateKey]
			if pDrafts == nil {
				pDrafts = make(map[string]string)
				c.drafts[stateKey] = pDrafts
			}
			pSynced := c.lastSynced[stateKey]
			if pSynced == nil {
				pSynced = make(map[string]string)
				c.lastSynced[stateKey] = pSynced
			}
			prevSynced, hasSynced := pSynced[controlID]
			if !hasSynced || fallback != prevSynced {
				pSynced[controlID] = fallback
				pDrafts[controlID] = fallback
				return fallback
			}
			return pDrafts[controlID]
		},
		DraftSignal: func(controlID, draft string) *ui.Signal[string] {
			c.mu.Lock()
			if c.draftSigs == nil {
				c.draftSigs = make(map[string]map[string]*ui.Signal[string])
			}
			pSigs := c.draftSigs[stateKey]
			if pSigs == nil {
				pSigs = make(map[string]*ui.Signal[string])
				c.draftSigs[stateKey] = pSigs
			}
			sig := pSigs[controlID]
			if sig == nil {
				sig = ui.NewSignal(draft)
				pSigs[controlID] = sig
			}
			c.mu.Unlock()
			if sig.Peek() != draft {
				bui.PostSignalSet(ui.Current(), sig, draft)
			}
			return sig
		},
		OnDraftChanged: func(controlID, next string) {
			c.mu.Lock()
			if c.drafts[stateKey] == nil {
				c.drafts[stateKey] = make(map[string]string)
			}
			if c.lastSynced[stateKey] == nil {
				c.lastSynced[stateKey] = make(map[string]string)
			}
			c.drafts[stateKey][controlID] = next
			c.lastSynced[stateKey][controlID] = next
			c.mu.Unlock()
		},
		IsSecretShown: func(controlID string) bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.secretRevealed[stateKey][controlID]
		},
		ToggleSecret: func(controlID string) {
			c.mu.Lock()
			if c.secretRevealed[stateKey] == nil {
				c.secretRevealed[stateKey] = make(map[string]bool)
			}
			c.secretRevealed[stateKey][controlID] = !c.secretRevealed[stateKey][controlID]
			c.mu.Unlock()
		},
	}
}
