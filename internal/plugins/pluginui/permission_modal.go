package pluginui

import (
	"fmt"
	"slices"
	"strings"

	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pendingPermissionPrompt struct {
	id             uint64
	pluginID       string
	name           plugins.LocalizedText
	icon           plugins.DuoIconSpec
	author         string
	currentVersion string
	nextVersion    string
	isUpdate       bool
	sourceChanged  bool
	requested      []plugins.Permission
	existing       []plugins.Permission
	allNext        []plugins.Permission
	reasons        map[plugins.Permission]plugins.LocalizedText
	entry          *plugins.StoreAppEntry
	staged         *plugins.StagedPlugin
	onInstalled    func(pluginID string)
}

// SetOnOpenStore registers a host callback that navigates to the App Store tab.
func (c *Controller) SetOnOpenStore(fn func()) {
	c.mu.Lock()
	c.onOpenStore = fn
	c.mu.Unlock()
}

// SetIsStoreVisible registers a host predicate reporting whether the App Store
// view is currently open and visible to the user.
func (c *Controller) SetIsStoreVisible(fn func() bool) {
	c.mu.Lock()
	c.isStoreVisibleFn = fn
	c.mu.Unlock()
}

func (c *Controller) openStore() {
	c.mu.Lock()
	fn := c.onOpenStore
	c.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (c *Controller) isStoreVisible() bool {
	c.mu.Lock()
	fn := c.isStoreVisibleFn
	c.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return false
}

// HasPermissionModal reports whether a plugin install/update permission
// confirmation dialog is currently active.
func (c *Controller) HasPermissionModal() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	n := len(c.permQueue)
	c.mu.Unlock()
	return n > 0
}

// ClearPermissionPrompts discards all queued permission prompts and cleans up
// any staged manual packages.
func (c *Controller) ClearPermissionPrompts() {
	if c == nil {
		return
	}
	c.mu.Lock()
	queue := c.permQueue
	c.permQueue = nil
	c.mu.Unlock()
	for _, p := range queue {
		if p.staged != nil {
			p.staged.Cleanup()
		}
	}
}

// RequestInstallEntry installs or updates a catalog entry, prompting the user
// first when a fresh install requests sensitive permissions or an update adds
// new sensitive permissions.
func (c *Controller) RequestInstallEntry(entry plugins.StoreAppEntry, onInstalled func(pluginID string)) {
	if c == nil || c.sup == nil {
		return
	}
	installed, isInstalled := c.sup.GetInstalled(entry.ID)
	if !isInstalled {
		sensitive := plugins.SensitivePermissions(entry.Permissions)
		if len(sensitive) == 0 {
			c.sup.InstallEntryConfirmedAsync(entry, nil, true, onInstalled)
			return
		}
		entryCopy := entry
		c.enqueuePermissionPrompt(pendingPermissionPrompt{
			pluginID:    entry.ID,
			name:        entry.Name,
			icon:        entry.Icon,
			author:      entry.Author,
			nextVersion: strings.TrimPrefix(entry.Version, "v"),
			isUpdate:    false,
			requested:   sensitive,
			allNext:     sensitive,
			reasons:     plugins.ClonePermissionReasons(entry.PermissionReasons),
			entry:       &entryCopy,
			onInstalled: onInstalled,
		})
		return
	}

	allNext := plugins.SensitivePermissions(entry.Permissions)
	added := plugins.AddedSensitivePermissions(installed.Manifest.Permissions, entry.Permissions)
	if len(added) == 0 {
		c.sup.InstallEntryConfirmedAsync(entry, installed.Manifest.Permissions, true, onInstalled)
		return
	}
	entryCopy := entry
	c.enqueuePermissionPrompt(pendingPermissionPrompt{
		pluginID:       entry.ID,
		name:           entry.Name,
		icon:           entry.Icon,
		author:         entry.Author,
		currentVersion: installed.Manifest.Version,
		nextVersion:    strings.TrimPrefix(entry.Version, "v"),
		isUpdate:       true,
		requested:      added,
		existing:       plugins.SensitivePermissions(installed.Manifest.Permissions),
		allNext:        allNext,
		reasons:        plugins.ClonePermissionReasons(entry.PermissionReasons),
		entry:          &entryCopy,
		onInstalled:    onInstalled,
	})
}

// RequestUpdateAll updates all entries that require no new sensitive
// permissions immediately, and holds back any permission-escalating updates
// for explicit user review.
func (c *Controller) RequestUpdateAll(entries []plugins.StoreAppEntry, onInstalled func(pluginID string)) {
	if c == nil || c.sup == nil || len(entries) == 0 {
		return
	}
	safe := make([]plugins.StoreAppEntry, 0, len(entries))
	escalated := make([]plugins.StoreAppEntry, 0)
	for _, entry := range entries {
		inst, ok := c.sup.GetInstalled(entry.ID)
		if !ok {
			if len(plugins.SensitivePermissions(entry.Permissions)) > 0 {
				escalated = append(escalated, entry)
			} else {
				safe = append(safe, entry)
			}
			continue
		}
		if len(plugins.AddedSensitivePermissions(inst.Manifest.Permissions, entry.Permissions)) > 0 {
			escalated = append(escalated, entry)
		} else {
			safe = append(safe, entry)
		}
	}

	if len(safe) == 0 {
		c.enqueueEscalatedEntries(escalated, onInstalled)
		return
	}

	c.sup.UpdateEntriesAsync(safe, onInstalled, func(extraEscalated []plugins.StoreAppEntry) {
		merged := mergeUniqueEntries(escalated, extraEscalated)
		if len(merged) == 0 {
			return
		}
		if c.isStoreVisible() {
			c.enqueueEscalatedEntries(merged, onInstalled)
			return
		}
		c.notifyEscalatedUpdates(merged, onInstalled)
	})
}

func mergeUniqueEntries(a, b []plugins.StoreAppEntry) []plugins.StoreAppEntry {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]plugins.StoreAppEntry, 0, len(a)+len(b))
	for _, list := range [][]plugins.StoreAppEntry{a, b} {
		for _, entry := range list {
			if entry.ID == "" || seen[entry.ID] {
				continue
			}
			seen[entry.ID] = true
			out = append(out, entry)
		}
	}
	return out
}

func (c *Controller) enqueueEscalatedEntries(entries []plugins.StoreAppEntry, onInstalled func(pluginID string)) {
	for _, entry := range entries {
		inst, isInstalled := c.sup.GetInstalled(entry.ID)
		if isInstalled {
			allNext := plugins.SensitivePermissions(entry.Permissions)
			added := plugins.AddedSensitivePermissions(inst.Manifest.Permissions, entry.Permissions)
			if len(added) == 0 {
				continue
			}
			entryCopy := entry
			c.enqueuePermissionPrompt(pendingPermissionPrompt{
				pluginID:       entry.ID,
				name:           entry.Name,
				icon:           entry.Icon,
				author:         entry.Author,
				currentVersion: inst.Manifest.Version,
				nextVersion:    strings.TrimPrefix(entry.Version, "v"),
				isUpdate:       true,
				requested:      added,
				existing:       plugins.SensitivePermissions(inst.Manifest.Permissions),
				allNext:        allNext,
				reasons:        plugins.ClonePermissionReasons(entry.PermissionReasons),
				entry:          &entryCopy,
				onInstalled:    onInstalled,
			})
			continue
		}
		sensitive := plugins.SensitivePermissions(entry.Permissions)
		if len(sensitive) == 0 {
			continue
		}
		entryCopy := entry
		c.enqueuePermissionPrompt(pendingPermissionPrompt{
			pluginID:    entry.ID,
			name:        entry.Name,
			icon:        entry.Icon,
			author:      entry.Author,
			nextVersion: strings.TrimPrefix(entry.Version, "v"),
			isUpdate:    false,
			requested:   sensitive,
			allNext:     sensitive,
			reasons:     plugins.ClonePermissionReasons(entry.PermissionReasons),
			entry:       &entryCopy,
			onInstalled: onInstalled,
		})
	}
}

func (c *Controller) notifyEscalatedUpdates(entries []plugins.StoreAppEntry, onInstalled func(pluginID string)) {
	if c == nil || c.sup == nil || len(entries) == 0 {
		return
	}
	locale := c.sup.Locale()
	isEn := strings.HasPrefix(strings.ToLower(locale), "en")
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		n := entry.Name.Resolve(locale)
		if n == "" {
			n = entry.ID
		}
		names = append(names, n)
	}
	title := fmt.Sprintf("%d 个插件更新需要确认新权限", len(entries))
	body := strings.Join(names, "、")
	actionLabel := "查看"
	if isEn {
		if len(entries) == 1 {
			title = "1 plugin update needs new permissions"
		} else {
			title = fmt.Sprintf("%d plugin updates need new permissions", len(entries))
		}
		body = strings.Join(names, ", ")
		actionLabel = "Review"
	}
	entriesCopy := append([]plugins.StoreAppEntry(nil), entries...)
	c.sup.NotifyHost(plugins.ToastRequest{
		Message: title,
		Body:    body,
		Tone:    "warning",
		Action:  &plugins.ToastAction{ID: "review_permissions", Label: actionLabel},
		OnAction: func() {
			c.openStore()
			c.enqueueEscalatedEntries(entriesCopy, onInstalled)
		},
	})
}

func buildStagedPermissionPrompt(staged *plugins.StagedPlugin, sourceChanged bool, onInstalled func(pluginID string)) pendingPermissionPrompt {
	allNext := plugins.SensitivePermissions(staged.Manifest.Permissions)
	requested := staged.RequestedPermissions()
	if sourceChanged {
		requested = allNext
	}
	prompt := pendingPermissionPrompt{
		pluginID:      staged.Manifest.ID,
		name:          staged.Manifest.Name,
		icon:          staged.Manifest.Icon,
		author:        staged.Manifest.Author,
		nextVersion:   staged.Manifest.Version,
		isUpdate:      staged.IsUpdate,
		sourceChanged: sourceChanged,
		requested:     requested,
		allNext:       allNext,
		reasons:       plugins.ClonePermissionReasons(staged.Manifest.PermissionReasons),
		staged:        staged,
		onInstalled:   onInstalled,
	}
	if staged.Previous != nil {
		prompt.currentVersion = staged.Previous.Version
		prompt.existing = plugins.SensitivePermissions(staged.Previous.Permissions)
	}
	return prompt
}

func (c *Controller) wrapOnInstalled(onInstalled func(pluginID string)) func(pluginID string) {
	return func(pluginID string) {
		if onInstalled != nil {
			onInstalled(pluginID)
		}
	}
}

// RequestManualInstall stages and validates a local/URL/GitHub manual plugin
// source before installing, showing a permission confirmation dialog when needed.
func (c *Controller) RequestManualInstall(spec string, onInstalled func(pluginID string)) {
	if c == nil || c.sup == nil {
		return
	}
	wrapped := c.wrapOnInstalled(onInstalled)
	c.sup.StageManualInstallAsync(spec, func(staged *plugins.StagedPlugin) {
		if staged == nil {
			return
		}
		c.enqueuePermissionPrompt(buildStagedPermissionPrompt(staged, false, wrapped))
	}, wrapped)
}

// RequestDevInstall stages and installs a plugin from the development folder,
// showing confirmation when it needs permissions or replaces a plugin from
// another source.
func (c *Controller) RequestDevInstall(dir string, onInstalled func(pluginID string)) {
	if c == nil || c.sup == nil {
		return
	}
	wrapped := c.wrapOnInstalled(onInstalled)
	c.sup.StageDevInstallAsync(dir, func(staged *plugins.StagedPlugin) {
		if staged == nil {
			return
		}
		c.enqueuePermissionPrompt(buildStagedPermissionPrompt(staged, staged.IsUpdate && staged.SourceChanged, wrapped))
	}, wrapped)
}

// EnqueueExternalPermissionPrompt queues a native permission confirmation card
// for a plugin staged outside the Store UI (e.g. local MCP or apps-dev watch).
func (c *Controller) EnqueueExternalPermissionPrompt(staged *plugins.StagedPlugin, sourceChanged bool, onInstalled func(pluginID string)) {
	if c == nil || staged == nil {
		if staged != nil {
			staged.Cleanup()
		}
		return
	}
	prompt := buildStagedPermissionPrompt(staged, sourceChanged, c.wrapOnInstalled(onInstalled))
	if len(prompt.requested) == 0 && !prompt.sourceChanged && len(prompt.allNext) > 0 {
		prompt.requested = prompt.allNext
	}
	c.enqueuePermissionPrompt(prompt)
}

func (c *Controller) enqueuePermissionPrompt(prompt pendingPermissionPrompt) {
	if len(prompt.requested) == 0 && !prompt.sourceChanged {
		if prompt.staged != nil {
			prompt.staged.Cleanup()
		}
		return
	}
	var replacedStaged *plugins.StagedPlugin
	c.mu.Lock()
	c.nextPromptID++
	prompt.id = c.nextPromptID
	replaced := false
	for i := range c.permQueue {
		if c.permQueue[i].pluginID == prompt.pluginID {
			replacedStaged = c.permQueue[i].staged
			c.permQueue[i] = prompt
			replaced = true
			break
		}
	}
	if !replaced {
		c.permQueue = append(c.permQueue, prompt)
	}
	c.mu.Unlock()
	if replacedStaged != nil && replacedStaged != prompt.staged {
		replacedStaged.Cleanup()
	}
}

func (c *Controller) frontPermissionPrompt() (pendingPermissionPrompt, int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.permQueue) == 0 {
		return pendingPermissionPrompt{}, 0, false
	}
	return c.permQueue[0], len(c.permQueue), true
}

func (c *Controller) dismissPermissionPrompt(promptID uint64) {
	var staged *plugins.StagedPlugin
	c.mu.Lock()
	if len(c.permQueue) > 0 && c.permQueue[0].id == promptID {
		staged = c.permQueue[0].staged
		c.permQueue = c.permQueue[1:]
	}
	c.mu.Unlock()
	if staged != nil {
		staged.Cleanup()
	}
}

func (c *Controller) confirmPermissionPrompt(promptID uint64) {
	if c == nil || c.sup == nil {
		return
	}
	c.mu.Lock()
	if len(c.permQueue) == 0 || c.permQueue[0].id != promptID {
		c.mu.Unlock()
		return
	}
	prompt := c.permQueue[0]
	c.permQueue = c.permQueue[1:]
	c.mu.Unlock()

	var started bool
	if prompt.staged != nil {
		started = c.sup.CommitStagedInstallAsync(prompt.staged, prompt.allNext, prompt.onInstalled)
	} else if prompt.entry != nil {
		started = c.sup.InstallEntryConfirmedAsync(*prompt.entry, prompt.allNext, true, prompt.onInstalled)
	}
	if !started {
		var dropStaged *plugins.StagedPlugin
		c.mu.Lock()
		hasReplacement := false
		for i := range c.permQueue {
			if c.permQueue[i].pluginID == prompt.pluginID {
				hasReplacement = true
				break
			}
		}
		if hasReplacement {
			dropStaged = prompt.staged
		} else {
			c.permQueue = append([]pendingPermissionPrompt{prompt}, c.permQueue...)
		}
		c.mu.Unlock()
		if dropStaged != nil {
			dropStaged.Cleanup()
		}
	}
}

// RenderPermissionModal draws the Ocean Paper permission confirmation modal
// whenever a fresh install requests sensitive permissions or an update adds
// new sensitive permissions.
func (c *Controller) RenderPermissionModal() {
	ctx := ui.Current()
	if c == nil || c.sup == nil {
		return
	}
	prompt, queueLen, ok := c.frontPermissionPrompt()
	if !ok {
		return
	}
	pal := theme.Ocean()
	locale := c.sup.Locale()
	_, installingID, _, _ := c.sup.StoreStatus()
	busy := installingID != "" || c.sup.IsInstalling(prompt.pluginID)

	modalTitle := theme.Tr("确认插件权限", "Confirm Plugin Permissions")
	if prompt.sourceChanged {
		modalTitle = theme.Tr("确认替换插件", "Confirm Plugin Replacement")
	} else if prompt.isUpdate {
		modalTitle = theme.Tr("更新请求了新权限", "Update Requests New Permissions")
	}
	pluginName := prompt.name.Resolve(locale)
	if pluginName == "" {
		pluginName = prompt.pluginID
	}
	fromVer, toVer := "", ""
	if prompt.isUpdate && prompt.currentVersion != "" && prompt.nextVersion != "" && prompt.currentVersion != prompt.nextVersion {
		fromVer, toVer = "v"+prompt.currentVersion, "v"+prompt.nextVersion
	} else if prompt.nextVersion != "" {
		toVer = "v" + prompt.nextVersion
	}
	queueTag := ""
	if queueLen > 1 {
		queueTag = fmt.Sprintf("1/%d", queueLen)
	}

	_, vpH := bui.WindowSize(ctx)
	dialogMaxH := max(vpH-theme.Space20*2, 1)
	if theme.PermissionModalMaxHeight > 0 {
		dialogMaxH = min(dialogMaxH, theme.PermissionModalMaxHeight)
	}
	// Reserve vertical space for fixed header, two 1px hairlines, fixed footer, and card border.
	const modalChromeHeight float32 = 144
	bodyMaxH := max(dialogMaxH-modalChromeHeight, 80)

	open := true
	bui.Dialog("plugin-permission-modal", modalTitle, &open, bui.ModalLayout{
		Width:     theme.PermissionModalWidth,
		MaxHeight: theme.PermissionModalMaxHeight,
		Centered:  true,
		NoScroll:  true,
		OnClose: func() {
			c.dismissPermissionPrompt(prompt.id)
			bui.Invalidate()
		},
	}, func() {
		// Fixed Header
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(theme.Space20, theme.Space20, theme.Space16, theme.Space20), s.Gap(theme.Space12), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(pal.Shell) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(theme.PermissionModalIconBox), s.Height(theme.PermissionModalIconBox), s.Radius(theme.RadiusMD), s.Background(pal.Shell), s.BorderWidth(1), s.BorderColor(pal.Hairline), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				iconSpec := prompt.icon
				if len(iconSpec.StrokePaths) == 0 {
					iconSpec = plugins.AppStoreIconSpec()
				}
				DrawDuoSpec(iconSpec, theme.IconAction, pal.DuoIconColors(pal.Accent))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(modalTitle).
						Style(s.FontSize(theme.FontTitle), s.FixedLineHeight(theme.LineTitle), s.FontWeight(s.Weight(
							theme.WeightTitle)), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					if queueTag != "" {
						ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(func() {
							bui.MetaBadge(queueTag)
						})
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(theme.Space6), s.Align(s.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(pluginName).
							Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.MinWidth(0), s.Shrink(1), s.SingleLine(true), s.Ellipsis("…"))
						if prompt.author != "" {
							bui.SemanticTag(bui.TagOptions{
								Label:    prompt.author,
								Tone:     bui.TagNeutral,
								Pill:     true,
								Compact:  true,
								Truncate: true,
							})
						}
					})
					if toVer != "" {
						ui.Row().Style(s.Gap(theme.Space4), s.Shrink(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
							if fromVer != "" {
								ui.Row().Style(s.Shrink(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
									bui.MetaBadge(fromVer)
								})
								// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("→").
									Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.NoShrink(true), s.SingleLine(true))
							}
							ui.Row().Style(s.Shrink(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
								bui.MetaBadge(toVer)
							})
						})
					}
				})
			})
		})

		// TODO(mygo 1.0): .Background(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.NoShrink(true), s.Background(pal.Hairline))

		// Grouped sensitive permissions (scrollable middle body)
		byCat := make(map[plugins.PermissionCategory][]plugins.Permission, len(plugins.PermissionCategoryOrder))
		for _, p := range prompt.requested {
			if cat, ok := plugins.PermissionCategoryOf(p); ok {
				byCat[cat] = append(byCat[cat], p)
			}
		}

		bodyScroll := bui.Scroll(bui.PersistScroll(fmt.Sprintf("plugin-permission-body-%d", prompt.id))).Key(fmt.Sprintf("plugin-permission-body-%d", prompt.id)).
			Style(s.Direction(s.Vertical), s.Width(s.Fill), s.MinWidth(0), s.Shrink(1), s.MinHeight(0), s.MaxHeight(bodyMaxH))
		bodyScroll.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.Space16, theme.Space20), s.Gap(theme.Space12)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if prompt.sourceChanged {
					// Name what is being replaced, not what the candidate calls itself.
					replaced := pluginName
					if prompt.staged != nil && prompt.staged.Previous != nil {
						if n := prompt.staged.Previous.Name.Resolve(locale); n != "" {
							replaced = n
						}
					}
					replaceNote := theme.Tr(
						"将替换已安装的 "+replaced+"，改用开发文件夹里的版本",
						"This will replace the installed "+replaced+" with the version from your development folder.",
					)
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(replaceNote).
						Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.MinWidth(0))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if permissionPromptIsThirdParty(prompt) {
					author := strings.TrimSpace(prompt.author)
					note := theme.Tr("此插件由第三方开发者独立开发和维护，并非 Block 出品，Block 未审核其代码。请确认你信任它的来源。",
						"This plugin is built and maintained by an independent developer, not by Block, and Block has not reviewed its code. Install only if you trust its source.")
					if author != "" {
						note = theme.Tr("此插件由 "+author+" 独立开发和维护，并非 Block 出品，Block 未审核其代码。请确认你信任它的来源。",
							"This plugin is built and maintained by "+author+", not by Block, and Block has not reviewed its code. Install only if you trust its source.")
					}
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(note).
						Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.MinWidth(0))
				}
				for _, cat := range plugins.PermissionCategoryOrder {
					perms := byCat[cat]
					if len(perms) == 0 {
						continue
					}
					catTitle := plugins.PermissionCategoryLabel(cat, locale)
					ui.Column().Key("perm-cat-"+string(cat)).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6)).Children(func() {
						// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(catTitle).
							Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(
								theme.WeightControl)), s.TextColor(pal.TextSecondary), s.MinWidth(0), s.SingleLine(true))

						// TODO(mygo 1.0): .Background(pal.Shell) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Radius(theme.RadiusMD), s.Background(pal.Shell), s.Padding(theme.Space10, theme.Space12), s.Gap(theme.Space10)).Children(func() {
							// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							for i, p := range perms {
								if i > 0 {
									// TODO(mygo 1.0): .Background(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(pal.Hairline))
								}
								label := plugins.PermissionLabel(p, locale)
								customReason := ""
								if prompt.reasons != nil {
									customReason = prompt.reasons[p].Resolve(locale)
								}
								desc := customReason
								if desc == "" {
									desc = plugins.PermissionDescription(p, locale)
								}
								ui.Column().Key("perm-item-"+string(p)).Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space4)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6), s.Align(s.Center)).Children(func() {
										// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(label).
											Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
												theme.WeightControl)), s.TextColor(pal.Text), s.MinWidth(0), s.Shrink(1), s.SingleLine(true), s.Ellipsis("…"))
										if prompt.isUpdate && !slices.Contains(prompt.existing, p) {
											// TODO(mygo 1.0): .Background(pal.WarningSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(s.Height(theme.KeycapHeight), s.Padding(0, theme.Space6, 0, theme.Space6), s.Radius(theme.RadiusXS), s.Background(pal.WarningSurface), s.Align(s.Center), s.NoShrink(true)).Children(func() {
												// TODO(mygo 1.0): .TextColor(pal.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(theme.Tr("新增", "New")).
													Style(s.FontSize(theme.FontMicro), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(
														theme.WeightControl)), s.TextColor(pal.Warning), s.SingleLine(true))
											})
										}
									})
									// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(desc).
										Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.MinWidth(0))
									if examples := plugins.PermissionImpactExamples(p, locale); len(examples) > 0 {
										ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space2)).Children(func() {
											// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(theme.Tr("可能的效果：", "What it could do:")).
												Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(
													theme.WeightControl)), s.TextColor(pal.TextSecondary), s.MinWidth(0))
											for _, ex := range examples {
												ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6), s.Align(s.Start)).Children(func() {
													ui.Row().Style(s.Height(theme.LineMeta), s.Align(s.Center), s.NoShrink(true)).Children(func() {
														// TODO(mygo 1.0): .Background(pal.Placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Box().Style(s.Width(theme.Space4), s.Height(theme.Space4), s.Radius(theme.RadiusPill), s.Background(pal.Placeholder))
													})
													// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Text(ex).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.MinWidth(0), s.Grow(1), s.Shrink(1))
												})
											}
										})
									}
									if p == plugins.PermNetwork && customReason != "" {
										// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(theme.Tr("Block 不在进程层拦截联网，此项为插件自述。", "Self-declared by the plugin; Block does not sandbox outbound network access.")).
											Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.MinWidth(0))
									}
								})
							}
						})
					})
				}

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if permissionPromptNeedsOSConfirmation(prompt.requested) {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(theme.Tr(
						"部分系统能力首次使用时，操作系统还会弹出原生确认框。",
						"Some system capabilities will also ask for an OS confirmation on first use.",
					)).
						Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.MinWidth(0))
				}

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if prompt.isUpdate && !prompt.sourceChanged && len(prompt.existing) > 0 {
					labels := make([]string, 0, len(prompt.existing))
					for _, p := range prompt.existing {
						labels = append(labels, plugins.PermissionLabel(p, locale))
					}
					sep := "、"
					if strings.HasPrefix(strings.ToLower(locale), "en") {
						sep = ", "
					}
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(theme.Tr("已有权限：", "Already granted: ")+strings.Join(labels, sep)).
						Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.MinWidth(0))
				}
			})
		})

		// TODO(mygo 1.0): .Background(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.NoShrink(true), s.Background(pal.Hairline))

		// Fixed Footer actions
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(theme.Space12, theme.Space20, theme.Space16, theme.Space20), s.Gap(theme.Space8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			cancelLabel := theme.Tr("取消", "Cancel")
			if queueLen > 1 {
				cancelLabel = theme.Tr("跳过", "Skip")
			}
			cancelBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:     fmt.Sprintf("plugin-permission-cancel-%d", prompt.id),
				Label:  cancelLabel,
				Style:  bui.ButtonSecondary,
				Height: theme.HeightControl,
			})
			cancelBtn.OnClick(func() {
				c.dismissPermissionPrompt(prompt.id)
				bui.Invalidate()
			})

			confirmLabel := theme.Tr("允许并安装", "Allow & Install")
			if prompt.sourceChanged {
				confirmLabel = theme.Tr("允许并替换", "Allow & Replace")
			} else if prompt.isUpdate {
				confirmLabel = theme.Tr("允许并更新", "Allow & Update")
			}
			confirmBtn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:       fmt.Sprintf("plugin-permission-confirm-%d", prompt.id),
				Label:    confirmLabel,
				Style:    bui.ButtonPrimary,
				Height:   theme.HeightControl,
				Disabled: busy,
				Loading:  busy,
			})
			confirmBtn.OnClick(func() {
				if !busy {
					c.confirmPermissionPrompt(prompt.id)
					bui.Invalidate()
				}
			})
		})
	})
}

// permissionPromptIsThirdParty reports whether the prompted plugin comes from
// outside the verified official Block catalog.
func permissionPromptIsThirdParty(prompt pendingPermissionPrompt) bool {
	entry := prompt.entry
	if entry == nil && prompt.staged != nil {
		entry = prompt.staged.CatalogEntry
	}
	return entry == nil || !(entry.Verified && plugins.IsOfficialRepo(entry.Repo))
}

func permissionPromptNeedsOSConfirmation(requested []plugins.Permission) bool {
	for _, p := range requested {
		switch p {
		case plugins.PermSystemNotify, plugins.PermSystemSecrets, plugins.PermSystemDialogs:
			return true
		}
	}
	return false
}
