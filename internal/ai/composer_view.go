package ai

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func activePickerToken(text string, composing bool, dismissed bool) (string, bool) {
	if composing || dismissed {
		return "", false
	}
	idx := strings.LastIndexAny(text, " \t\n\r")
	tok := text
	if idx >= 0 {
		tok = text[idx+1:]
	}
	if strings.HasPrefix(tok, "@") || strings.HasPrefix(tok, "/") {
		return tok, true
	}
	return "", false
}

type pickerItemsCache struct {
	valid       bool
	token       string
	folder      string
	rawRoot     string
	rawNotePath string
	pickerRoot  string
	foldersHash uint64
	foldersLen  int
	pagesHash   uint64
	pagesLen    int
	skillsHash  uint64
	skillsLen   int
	refsHash    uint64
	refsLen     int
	localeEn    bool
	items       []pickItem
}

const (
	fnvOffset64 uint64 = 14695981039346656037
	fnvPrime64  uint64 = 1099511628211
)

func hashString64(h uint64, s string) uint64 {
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= fnvPrime64
	}
	h ^= 0xff
	h *= fnvPrime64
	return h
}

func hashStringSlice64(xs []string) uint64 {
	h := fnvOffset64
	for _, s := range xs {
		h = hashString64(h, s)
	}
	return h
}

func hashSkillSlice64(xs []model.SkillSpec) uint64 {
	h := fnvOffset64
	for i := range xs {
		h = hashString64(h, xs[i].Name)
		h = hashString64(h, xs[i].Description)
	}
	return h
}

func hashModelOptions64(xs []ModelOption) uint64 {
	h := fnvOffset64
	for i := range xs {
		h = hashString64(h, xs[i].Value)
		h = hashString64(h, xs[i].Label)
		h = hashString64(h, xs[i].Group)
	}
	return h
}

func (c *Controller) pickerItemsLocked(token string) []pickItem {
	rawRoot := c.activeRootLocked()
	if strings.HasPrefix(token, "@") && !c.pickerInjected && c.pickerRoot != "" && rawRoot != "" && filepath.Clean(c.pickerRoot) != filepath.Clean(rawRoot) {
		return nil
	}
	rawNotePath := ""
	if c.host != nil {
		rawNotePath = c.host.ActiveNotePath()
	}
	foldersHash := hashStringSlice64(c.pickerFolders)
	pagesHash := hashStringSlice64(c.pickerPages)
	skillsHash := hashSkillSlice64(c.pickerSkills)
	refsHash := hashStringSlice64(c.draftRefs)
	localeEn := theme.IsEn()

	if c.pickerCache.valid &&
		c.pickerCache.token == token &&
		c.pickerCache.folder == c.pickerFolder &&
		c.pickerCache.rawRoot == rawRoot &&
		c.pickerCache.rawNotePath == rawNotePath &&
		c.pickerCache.pickerRoot == c.pickerRoot &&
		c.pickerCache.foldersLen == len(c.pickerFolders) &&
		c.pickerCache.foldersHash == foldersHash &&
		c.pickerCache.pagesLen == len(c.pickerPages) &&
		c.pickerCache.pagesHash == pagesHash &&
		c.pickerCache.skillsLen == len(c.pickerSkills) &&
		c.pickerCache.skillsHash == skillsHash &&
		c.pickerCache.refsLen == len(c.draftRefs) &&
		c.pickerCache.refsHash == refsHash &&
		c.pickerCache.localeEn == localeEn {
		return c.pickerCache.items
	}

	currentPage := c.activePageLocked(rawRoot)
	items := c.computePickerItemsLocked(token, currentPage)
	c.pickerCache = pickerItemsCache{
		valid:       true,
		token:       token,
		folder:      c.pickerFolder,
		rawRoot:     rawRoot,
		rawNotePath: rawNotePath,
		pickerRoot:  c.pickerRoot,
		foldersHash: foldersHash,
		foldersLen:  len(c.pickerFolders),
		pagesHash:   pagesHash,
		pagesLen:    len(c.pickerPages),
		skillsHash:  skillsHash,
		skillsLen:   len(c.pickerSkills),
		refsHash:    refsHash,
		refsLen:     len(c.draftRefs),
		localeEn:    localeEn,
		items:       items,
	}
	return items
}

func (c *Controller) computePickerItemsLocked(token, currentPage string) []pickItem {
	type scoredPickItem struct {
		item  pickItem
		score int
	}
	if strings.HasPrefix(token, "@") {
		q := strings.TrimSpace(strings.TrimPrefix(token, "@"))
		folder := c.pickerFolder
		if q == "" {
			var items []pickItem
			if folder != "" {
				parent := pathDirSlash(folder)
				items = append(items, pickItem{
					kind:  pickFolder,
					value: parent,
					label: theme.Tr("返回上级", "Parent folder"),
					root:  c.pickerRoot,
				})
			}
			for _, f := range c.pickerFolders {
				if pathDirSlash(f) == folder {
					items = append(items, pickItem{kind: pickFolder, value: f, label: pathBaseSlash(f), root: c.pickerRoot})
				}
			}
			refSet := make(map[string]bool, len(c.draftRefs))
			for _, r := range c.draftRefs {
				refSet[referencePageID(c.pickerRoot, r)] = true
			}
			if currentPage != "" && !refSet[currentPage] && pathDirSlash(currentPage) == folder {
				items = append(items, pickItem{
					kind:  pickPage,
					value: currentPage,
					label: pathBaseSlash(currentPage),
					hint:  theme.Tr("当前文件", "Current file"),
					root:  c.pickerRoot,
				})
			}
			for _, p := range c.pickerPages {
				if p == currentPage || refSet[p] {
					continue
				}
				if pathDirSlash(p) == folder {
					items = append(items, pickItem{kind: pickPage, value: p, label: pathBaseSlash(p), root: c.pickerRoot})
				}
			}
			return items
		}

		var scored []scoredPickItem
		for _, f := range c.pickerFolders {
			if sc, ok := fuzzy.ScoreFields(q, pathBaseSlash(f), f); ok {
				scored = append(scored, scoredPickItem{
					item:  pickItem{kind: pickFolder, value: f, label: f, root: c.pickerRoot},
					score: sc,
				})
			}
		}
		refSet := make(map[string]bool, len(c.draftRefs))
		for _, r := range c.draftRefs {
			refSet[referencePageID(c.pickerRoot, r)] = true
		}
		if currentPage != "" && !refSet[currentPage] {
			if sc, ok := fuzzy.ScoreFields(q, pathBaseSlash(currentPage), currentPage); ok {
				scored = append(scored, scoredPickItem{
					item: pickItem{
						kind:  pickPage,
						value: currentPage,
						label: currentPage,
						hint:  theme.Tr("当前文件", "Current file"),
						root:  c.pickerRoot,
					},
					score: sc + 50,
				})
			}
		}
		for _, p := range c.pickerPages {
			if p == currentPage || refSet[p] {
				continue
			}
			if sc, ok := fuzzy.ScoreFields(q, pathBaseSlash(p), p); ok {
				scored = append(scored, scoredPickItem{
					item:  pickItem{kind: pickPage, value: p, label: p, root: c.pickerRoot},
					score: sc,
				})
			}
		}
		sort.SliceStable(scored, func(i, j int) bool {
			return scored[i].score > scored[j].score
		})
		items := make([]pickItem, len(scored))
		for i, s := range scored {
			items[i] = s.item
		}
		return items
	}

	if strings.HasPrefix(token, "/") {
		q := strings.TrimSpace(strings.TrimPrefix(token, "/"))
		createPluginLabel := theme.Tr("/创建插件", "/create-plugin")
		newLabel := theme.Tr("/新会话", "/new")
		all := []pickItem{
			{
				kind:  pickCreatePlugin,
				value: "create-plugin",
				label: createPluginLabel,
				hint:  theme.Tr("用 AI 生成并安装插件", "Build & install a plugin with AI"),
			},
			{
				kind:  pickNewConv,
				value: "",
				label: newLabel,
				hint:  theme.Tr("开启空白对话", "Start a new chat"),
			},
		}
		for _, sk := range c.pickerSkills {
			all = append(all, pickItem{
				kind:  pickSkill,
				value: sk.Name,
				label: "/" + sk.Name,
				hint:  sk.Description,
			})
		}
		if q == "" {
			return all
		}
		var scored []scoredPickItem
		for _, it := range all {
			var primary []string
			var secondary []string
			switch it.kind {
			case pickCreatePlugin:
				primary = []string{"plugin", "create-plugin", "create", "创建插件", "插件", it.label}
				secondary = []string{it.hint, "用 AI 生成并安装插件", "Build & install a plugin with AI"}
			case pickNewConv:
				primary = []string{"new", "新会话", it.label}
				secondary = []string{it.hint, "开启空白对话", "Start a new chat"}
			default:
				primary = []string{it.value, it.label}
				secondary = []string{it.hint}
			}
			if sc, ok := fuzzy.Score(q, primary, secondary, false); ok {
				scored = append(scored, scoredPickItem{item: it, score: sc})
			}
		}
		sort.SliceStable(scored, func(i, j int) bool {
			return scored[i].score > scored[j].score
		})
		out := make([]pickItem, len(scored))
		for i, s := range scored {
			out[i] = s.item
		}
		return out
	}
	return nil
}

func (c *Controller) applyPickerChoiceLocked(it pickItem, token string) (newDraft string, handled bool) {
	if !strings.HasSuffix(c.draftText, token) {
		return c.draftText, false
	}
	rest := c.draftText[:len(c.draftText)-len(token)]
	switch it.kind {
	case pickFolder:
		rawRoot := c.activeRootLocked()
		if it.root != "" && rawRoot != "" && filepath.Clean(it.root) != filepath.Clean(rawRoot) {
			return c.draftText, false
		}
		if it.value != "" {
			if !c.pickerInjected && c.pickerRoot != "" && rawRoot != "" && filepath.Clean(c.pickerRoot) != filepath.Clean(rawRoot) {
				return c.draftText, false
			}
			if !containsString(c.pickerFolders, it.value) {
				return c.draftText, false
			}
		}
		c.pickerFolder = it.value
		c.pickIndex = 0
		c.draftText = rest + "@"
		c.composerSelectEnd = true
		c.persistActiveDraftLocked()
		return c.draftText, true
	case pickPage:
		rawRoot := c.activeRootLocked()
		if it.root != "" && rawRoot != "" && filepath.Clean(it.root) != filepath.Clean(rawRoot) {
			return c.draftText, false
		}
		root, err := AuthorizedNotebookRoot(c.host, rawRoot)
		filename, nameErr := noteFilename(it.value)
		if err != nil || nameErr != nil {
			return c.draftText, false
		}
		if c.pickerRoot != "" {
			cached, err := canonicalNotebook(c.pickerRoot)
			if err != nil || cached != root {
				return c.draftText, false
			}
		}
		ref := filepath.Join(root, filename)
		if !c.pickerInjected {
			info, statErr := os.Stat(ref)
			if statErr != nil || info.IsDir() {
				return c.draftText, false
			}
		}
		if !containsString(c.draftRefs, ref) {
			c.draftRefs = append(c.draftRefs, ref)
		}
	case pickSkill:
		if !containsString(c.draftSkills, it.value) {
			c.draftSkills = append(c.draftSkills, it.value)
		}
	case pickNewConv, pickCreatePlugin:
		return "", true
	}
	c.pickIndex = 0
	c.draftText = rest
	c.composerSelectEnd = true
	c.persistActiveDraftLocked()
	return c.draftText, true
}

func (c *Controller) renderPicker(pal theme.Palette, fullscreen bool, below bool) {
	cUI := ui.Current()
	c.mu.Lock()
	token, open := activePickerToken(c.draftText, c.composerComposing, c.pickerDismissed)
	if !open {
		c.mu.Unlock()
		return
	}
	items := c.pickerItemsLocked(token)
	selected := c.pickIndex
	if selected >= len(items) {
		selected = max(len(items)-1, 0)
	}
	loading := c.pickerLoading
	pickerRootSnap := c.pickerRoot
	c.mu.Unlock()

	_, winH := bui.WindowSize(cUI)
	if winH <= 0 {
		winH = 760
	}
	pickerMaxH := min(max(winH-260, 80), 236)

	isRef := strings.HasPrefix(token, "@")
	probeID := "ai-skill-picker"
	headerTitle := theme.Tr("指令与技能", "Commands & Skills")
	emptyMsg := theme.Tr("没有匹配的指令或技能", "No matching commands or skills")
	if isRef {
		probeID = "ai-ref-picker"
		headerTitle = theme.Tr("引用文件", "Reference File")
		emptyMsg = theme.Tr("没有匹配的文件", "No matching files")
	}

	padTop, padBottom := float32(0), theme.Space4
	inset := theme.AIComposerInset
	glassShell := theme.GlassShellEnabled()
	if glassShell {
		inset = theme.GlassShellPad
	}
	originX, originY := float32(0.5), float32(1)
	pickerTrans := bui.PopoverSpringTransitionDir(0, 5)
	if below {
		padTop, padBottom = theme.Space4, 0
		originX, originY = 0.5, 0
		pickerTrans = bui.PopoverSpringTransitionDir(0, -5)
	}
	wrapAttrs := []style.Attr{
		style.Width(style.Fill), style.Padding(padTop, inset, padBottom, inset),
		style.Origin(originX, originY),
		probeSafeTransition(pickerTrans),
	}
	if fullscreen {
		wrapAttrs = append(wrapAttrs, style.MaxWidth(theme.AIComposerColumnMax), style.Margin(0, style.AutoMargin))
	}
	wrap := ui.Column().Key("ai-picker-wrap").Style(wrapAttrs...).PassThrough(true)
	wrap.Children(func() {
		card := ui.Column().Key(probeID).Style(style.Width(style.Fill), style.MaxHeight(pickerMaxH), style.Padding(0, 0, theme.Space6, 0))
		card = bui.MenuShellSurface(card)
		c.mu.Lock()
		if selected != c.pickerNavSelected {
			c.pickerNavSelected = selected
			c.pickerNavPointer = false
		}
		pointerMode := c.pickerNavPointer
		needSyncScroll := c.pickerScrollNeedSync
		c.pickerScrollNeedSync = false
		pickerScroll := ensureScrollState(&c.pickerScroll)
		c.mu.Unlock()
		card.OnPointerMove(func(_, _ float32) {
			c.mu.Lock()
			changed := !c.pickerNavPointer
			c.pickerNavPointer = true
			c.mu.Unlock()
			if changed {
				c.requestRedraw()
			}
		})
		card.OnScroll(func(ev ui.ScrollEvent) bool {
			c.mu.Lock()
			changed := !c.pickerNavPointer
			c.pickerNavPointer = true
			c.mu.Unlock()
			if changed {
				c.requestRedraw()
			}
			return false
		})
		bui.Probe(card, probeID)
		card.Children(func() {
			ui.Text(headerTitle).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.Padding(8, 12, 4, 12))
			if len(items) == 0 {
				msg := emptyMsg
				if loading {
					msg = theme.Tr("正在加载…", "Loading…")
				}
				ui.Text(msg).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.Padding(10, 12))
				return
			}

			listH := min(bui.MenuListHeight(len(items), 36), max(pickerMaxH-38, 36))
			var activeRowEl ui.Element
			var activeItem pickItem
			hasActiveRow := false
			listAttrs := []style.Attr{style.Direction(style.Vertical), style.Width(style.Fill), style.Height(listH), style.Gap(theme.MenuGap)}
			if glassShell {
				listAttrs = append(listAttrs, style.Padding(0, theme.MenuPadding))
			}
			pickerListEl := bui.Scroll(pickerScroll).Key("ai-picker-virtual-list").Style(listAttrs...)
			pickerListEl.Children(func() {
				for i, it := range items {
					rowID := fmt.Sprintf("ai-pick-%d", i)
					isFeatured := it.kind == pickCreatePlugin
					isSel := !pointerMode && i == selected
					ais := pal.AISurface()
					accentFG := pal.Accent
					type aiComposerPickerSelectionMatch struct{}
					slide := !isFeatured && glassShell && isSel && bui.SlidesSelection()
					rowRad := theme.RadiusSM
					if glassShell {
						rowRad = theme.RadiusListG
					}
					rowAttrs := []style.Attr{
						style.Width(style.Fill), style.Height(36), style.Padding(0, theme.Space12, 0, theme.Space12),
						style.Gap(theme.Space8), style.Align(style.Center), style.Radius(rowRad), style.Cursor(style.CursorPointer),
					}
					if isFeatured {
						bg := pal.Accent.Alpha(0.10)
						border := pal.Accent.Alpha(0.24)
						if isSel {
							bg = pal.Accent.Alpha(0.20)
							border = pal.Accent.Alpha(0.46)
						} else {
							rowAttrs = append(rowAttrs,
								style.Hover(style.Background(pal.Accent.Alpha(0.15)), style.BorderColor(pal.Accent.Alpha(0.34))),
								style.Pressed(style.Background(pal.Accent.Alpha(0.20)), style.BorderColor(pal.Accent.Alpha(0.46))),
							)
						}
						if glassShell {
							accentFG = pal.GlassTextColor(pal.Accent, bg.Over(pal.Glass(false).MenuBG))
							rowAttrs = append(rowAttrs, style.Background(bg), style.BorderWidth(theme.GlassBorderWidth), style.BorderColor(border))
						}
					} else if !isSel {
						rowAttrs = append(rowAttrs,
							style.Hover(style.Background(ais.HoverBG)),
							style.Pressed(style.Background(ais.SelectedBG)),
						)
					}
					row := ui.ButtonBase().Key(fmt.Sprintf("ai-pick-%s:%d:%s", pickerRootSnap, it.kind, it.value)).Style(rowAttrs...).Label(it.label)
					if it.hint != "" {
						row.Description(it.label + " · " + it.hint)
					}
					bui.RevealOnHighlight(row, isSel)
					if isFeatured && !glassShell {
						bg := pal.Accent.Alpha(0.10)
						border := pal.Accent.Alpha(0.24)
						if isSel {
							bg = pal.Accent.Alpha(0.20)
							border = pal.Accent.Alpha(0.46)
						}
						bui.AnimateSurfaceColors(row, bg, border, true)
					} else if !isFeatured {
						bg := style.Transparent
						if isSel {
							bg = ais.SelectedBG
						}
						if !slide {
							if glassShell && isSel {
								bui.GlassListSelectedSurface(row)
							} else {
								bui.AnimateSurfaceColors(row, bg, style.Transparent, false)
							}
						}
					}
					bui.TactileCard(row, false, false, false, false)
					bui.Probe(row, rowID)
					if isSel {
						activeRowEl = row
						activeItem = it
						hasActiveRow = true
						if needSyncScroll {
							row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
						}
					}
					row.Children(func() {
						if slide {
							bui.SlidingSelectionPill(aiComposerPickerSelectionMatch{})
						}
						ic := icons.Sparkles
						switch it.kind {
						case pickFolder:
							ic = icons.FolderIcon(it.label, false)
						case pickPage:
							ic = icons.FileIconOrDefault(it.value)
						case pickNewConv:
							ic = icons.AiPlus
						case pickCreatePlugin:
							ic = icons.Sparkles
						}
						active := isSel
						iconColors := pal.DuoIconColors(pal.TextSecondary)
						iconLit := active
						if isFeatured {
							iconColors = pal.DuoIconColors(accentFG)
							iconLit = true
						}
						icons.DrawAnimated(ic, theme.IconRow, iconColors, iconLit).Style(style.NoShrink(true))
						pickQ := strings.TrimSpace(token[1:])
						var labelMarks [][2]int
						if pickQ != "" {
							labelMarks = fuzzy.HighlightRanges(it.label, pickQ)
						}
						labelColor := pal.Text
						labelWeight := 0
						if isFeatured {
							labelColor = accentFG
							labelWeight = theme.WeightControl
						}
						labelEl := bui.HighlightedText(it.label, labelMarks, theme.FontBody, labelWeight, labelColor, pal.SearchHighlight)
						if it.hint == "" {
							labelEl.Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
						} else {
							labelEl.Style(style.NoShrink(true), style.MaxWidth(style.Percent(65)), style.MinWidth(0))
						}
						if it.hint != "" {
							var hintMarks [][2]int
							if pickQ != "" && len(labelMarks) == 0 {
								hintMarks = fuzzy.HighlightRanges(it.hint, pickQ)
							}
							bui.HighlightedText(it.hint, hintMarks, theme.FontSmall, 0, pal.TextSecondary, pal.SearchHighlight).
								Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.Margin(0, 0, 0, theme.Space8), style.TextAlign(style.End))
						}
						if it.kind == pickFolder {
							icons.DrawAnimated(icons.ChevronRight, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), active).Style(style.NoShrink(true))
						} else if isFeatured {
							icons.DrawAnimated(icons.ChevronRight, theme.IconMicro, pal.DuoIconColors(accentFG), active).Style(style.NoShrink(true))
						}
					})
					picked := it
					row.OnClick(func() {
						switch picked.kind {
						case pickCreatePlugin:
							_ = c.triggerCreatePluginFromPicker(token)
							return
						case pickNewConv:
							c.NewConversation()
							return
						}
						c.mu.Lock()
						_, _ = c.applyPickerChoiceLocked(picked, token)
						focusElement(c.composerHandle)
						c.mu.Unlock()
						c.requestRedraw()
					})
				}
			})
			bui.AutoHideScrollbars(pickerListEl, pickerScroll)

			if !isRef && hasActiveRow && strings.TrimSpace(activeItem.hint) != "" {
				showTooltip := true
				if rb, lb := activeRowEl.Bounds(), pickerListEl.Bounds(); rb.H > 0 && lb.H > 0 {
					midY := rb.Y + rb.H*0.5
					if midY < lb.Y-1 || midY > lb.Y+lb.H+1 {
						showTooltip = false
					}
				}
				if showTooltip {
					titleTone := bui.TooltipToneDefault
					if activeItem.kind == pickCreatePlugin {
						titleTone = bui.TooltipToneAccent
					}
					bui.AttachedTooltipCard("ai-picker-selection-tooltip", activeRowEl, bui.TooltipCardSpec{
						Title:     activeItem.label,
						TitleTone: titleTone,
						Body:      pickerTooltipBody(activeItem.hint),
						Placement: bui.TooltipLeading,
						MaxWidth:  280,
					}, "ai-picker-tooltip")
				}
			}
		})
	})
}

func pickerTooltipBody(hint string) string {
	hint = strings.TrimSpace(hint)
	runes := []rune(hint)
	const maxRunes = 220
	if len(runes) <= maxRunes {
		return hint
	}
	return strings.TrimRight(string(runes[:maxRunes]), " ，,。.;；") + "…"
}

func (c *Controller) renderComposerArea(pal theme.Palette, fullscreen bool, panelW float32, centered bool) {
	cUI := ui.Current()
	c.mu.RLock()
	draft := c.draftText
	refs := append([]string(nil), c.draftRefs...)
	skills := append([]string(nil), c.draftSkills...)
	atts := append([]model.Attachment(nil), c.draftAttachments...)
	var sel *EditorSelection
	if c.open && !c.fullscreen && c.providerCfg.Enabled && c.draftSelection != nil {
		cp := *c.draftSelection
		sel = &cp
	}
	epoch := c.composerEpoch
	streaming := c.isConvStreamingLocked(c.currentID)
	busy := streaming || c.hasPendingQuestionLocked()
	hasConv := c.currentID != 0
	pluginMode := c.isCurrentPluginModeLocked()
	isDraftPlugin := c.currentID == 0 && c.draftPluginMode
	backend := c.selectedBackendLocked()
	provider := c.effectiveBuiltinExecutionConfigLocked()
	nativeTools := supportsCLI(backend)
	if pluginMode {
		nativeTools = true
	}
	host := c.host
	selectEnd := c.composerSelectEnd
	_, pickerOpen := activePickerToken(c.draftText, c.composerComposing, c.pickerDismissed)
	onPickAttachments := c.onPickAttachments
	c.mu.RUnlock()
	var notebook string
	if host != nil {
		if root := host.ActiveNotebook(); root != "" {
			notebook = filepath.Base(root)
		}
	}

	ph := theme.Tr("向 AI 提问，/ 技能，@ 文件", "Ask AI, / skills, @ files")
	if pluginMode {
		if hasConv {
			ph = theme.Tr("继续调整这个插件…", "Refine this plugin…")
		} else {
			ph = theme.Tr("描述你想做的插件，支持粘贴或拖入截图…", "Describe the plugin, or drop a screenshot…")
		}
	} else if hasConv {
		ph = theme.Tr("继续追问…", "Ask a follow-up…")
	}

	glassShell := theme.GlassShellEnabled()
	padTop, inset := theme.Space8, theme.AIComposerInset
	if glassShell {
		padTop, inset = theme.GlassGroupGap, theme.GlassShellPad
	}
	if pickerOpen && !centered {
		padTop = 0
	}
	outerAttrs := []style.Attr{style.Width(style.Fill), style.Padding(padTop, inset, inset, inset)}
	if fullscreen {
		outerAttrs = append(outerAttrs, style.MaxWidth(theme.AIComposerColumnMax), style.Margin(0, style.AutoMargin))
	}
	outer := ui.Column().Key("ai-composer-outer").Style(outerAttrs...).PassThrough(true)

	ais := pal.AISurface()
	var deckAnchor ui.Element
	outer.Children(func() {
		shellAttrs := []style.Attr{style.Width(style.Fill), style.Padding(theme.Space12)}
		if !glassShell {
			shellAttrs = append(shellAttrs, style.Radius(theme.RadiusXL), style.Background(ais.ComposerBG))
		}
		shell := ui.Column().Key("ai-composer-shell").Style(shellAttrs...)
		if glassShell {
			bui.GlassAIInputSurface(shell, shell.FocusWithin())
		}
		c.mu.RLock()
		dragOver := c.composerDragOver
		c.mu.RUnlock()
		shell.OnFileDragOver(func(over bool) {
			c.mu.Lock()
			changed := c.composerDragOver != over
			c.composerDragOver = over
			c.mu.Unlock()
			if changed {
				c.requestRedraw()
			}
		})
		shell.OnFileDrop(func(dropped []string) {
			c.mu.Lock()
			c.composerDragOver = false
			c.mu.Unlock()
			if len(dropped) > 0 {
				c.AddAttachmentFiles(dropped)
			} else {
				c.requestRedraw()
			}
		})
		c.applyComposerStreamingRim(shell, pal, streaming)
		var chipOrActionPressed bool
		shell.Children(func() {
			hasHeader := pluginMode || dragOver || len(atts) > 0 || sel != nil || len(refs) > 0 || len(skills) > 0
			headerAttrs := []style.Attr{style.Width(style.Fill), style.Gap(theme.Space8)}
			if hasHeader {
				headerAttrs = append(headerAttrs, style.Margin(0, 0, theme.Space8, 0))
			}
			ui.Column().Key("ai-composer-header-slot").Style(headerAttrs...).Children(func() {
				if pluginMode {
					modeRow := ui.Row().Key("ai-plugin-mode-bar").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space4))
					bui.Probe(modeRow, "ai-plugin-mode-bar")
					modeRow.Children(func() {
						icons.Draw(icons.Sparkles, theme.IconMicro, pal.DuoIconColors(pal.Accent)).Style(style.NoShrink(true))
						ui.Text(theme.Tr("插件模式", "Plugin mode")).
							Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
								theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true), style.NoShrink(true))
						if isDraftPlugin {
							exitBtn := bui.IconButton(icons.Close, bui.IconButtonOptions{
								ID:       "ai-plugin-mode-exit",
								Label:    theme.Tr("退出插件模式", "Exit plugin mode"),
								Tooltip:  theme.Tr("退出插件模式", "Exit plugin mode"),
								Size:     theme.HeightMicro - theme.Space4,
								IconSize: theme.IconMicro,
								Radius:   theme.RadiusXS,
							}).Style(style.NoShrink(true))
							exitBtn.OnClick(func() {
								c.mu.Lock()
								c.draftPluginMode = false
								c.mu.Unlock()
								c.requestRedraw()
							})
						}
					})
					modeRow.OnPressInside(func() {
						chipOrActionPressed = true
					})
				}
				if dragOver {
					dropRadius := theme.RadiusSM
					if theme.GlassShellEnabled() {
						dropRadius = theme.RadiusListG
					}
					ui.Row().Key("ai-composer-drop-hint").Style(style.Width(style.Fill), style.Height(theme.HeightMicro), style.Padding(0, theme.Space8, 0, theme.Space8), style.Gap(theme.Space6), style.Align(style.Center), style.Radius(dropRadius), style.Background(ais.TintedSelectedBG)).Children(func() {
						icons.Draw(icons.Image, theme.IconMicro, pal.DuoIconColors(pal.Accent))
						ui.Text(theme.Tr("松开以添加图片或文件", "Drop images or files to attach")).
							Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
					})
				}
				if len(atts) > 0 {
					attWrap := ui.Column().Key("ai-composer-atts").Style(style.Width(style.Fill))
					attWrap.Children(func() {
						c.renderComposerAttachments(pal, atts)
					})
					attWrap.OnPressInside(func() {
						chipOrActionPressed = true
					})
				}
				if sel != nil || len(refs) > 0 || len(skills) > 0 {
					tagRow := ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space6), style.Wrap(true))
					tagRow.Children(func() {
						if sel != nil {
							c.renderSelectionChip(pal, sel)
						}
						for i, r := range refs {
							c.renderDraftChip(pal, fmt.Sprintf("chip-ref-%d", i), true, r, fullscreen)
						}
						for i, sk := range skills {
							c.renderDraftChip(pal, fmt.Sprintf("chip-skill-%d", i), false, sk, fullscreen)
						}
					})
					tagRow.OnPressInside(func() {
						chipOrActionPressed = true
					})
				}
			})

			m := chatMetricsFor(fullscreen)
			composerKey := fmt.Sprintf("ai-composer-%d", epoch)
			draftSig := ui.NewSignal(draft)
			inputEl := ui.TextAreaBase(draftSig)
			inputEl.Lines(1, 6).Placeholder(ph)
			inputEl.Key(composerKey).
				Style(style.Width(style.Fill), style.Padding(0), style.FontSize(m.font), style.LineHeight(20.0/14.0), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.CaretWidth(2), style.PlaceholderColor(pal.Placeholder)).
				Ref(&c.composerHandle).
				Label(theme.Tr("AI 输入框", "AI composer"))
			bui.AutoHideScrollbars(inputEl.Element)
			bui.Probe(inputEl.Element, "ai-composer")
			svc := bui.ServicesFrom(cUI)
			inputEl.OnPaste(func(string) bool {
				return c.handleComposerPaste(svc)
			})
			bui.InputEditMenu(inputEl.Element)

			composingNow := inputEl.Composing()
			inputEl.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
				c.mu.Lock()
				curText := k.Text()
				c.draftText = curText
				tok, open := activePickerToken(curText, c.composerComposing, c.pickerDismissed)
				var items []pickItem
				if open {
					items = c.pickerItemsLocked(tok)
				}
				switch {
				case k.Key == ui.KeyEscape && open:
					c.pickerDismissed = true
					c.mu.Unlock()
					c.requestRedraw()
					return true
				case k.Key == ui.KeyUp && open && len(items) > 0:
					if c.pickIndex > 0 {
						c.pickIndex--
					} else {
						c.pickIndex = len(items) - 1
					}
					c.pickerScrollNeedSync = true
					c.mu.Unlock()
					c.requestRedraw()
					return true
				case k.Key == ui.KeyDown && open && len(items) > 0:
					c.pickIndex = (c.pickIndex + 1) % len(items)
					c.pickerScrollNeedSync = true
					c.mu.Unlock()
					c.requestRedraw()
					return true
				case k.Key == ui.KeyTab && k.Mods == 0 && open && len(items) > 0:
					idx := min(c.pickIndex, len(items)-1)
					it := items[idx]
					switch it.kind {
					case pickCreatePlugin:
						c.mu.Unlock()
						next := c.triggerCreatePluginFromPicker(tok)
						k.SetText(next)
						return true
					case pickNewConv:
						c.mu.Unlock()
						c.NewConversation()
						k.SetText("")
						return true
					}
					next, ok := c.applyPickerChoiceLocked(it, tok)
					c.mu.Unlock()
					if ok {
						k.SetText(next)
						c.requestRedraw()
					}
					return true
				case k.Key == ui.KeyEnter && k.Mods == 0:
					if open && len(items) == 0 && (c.pickerLoading || (strings.HasPrefix(tok, "@") && !c.pickerInjected && c.pickerRefreshed.IsZero())) {
						c.mu.Unlock()
						return true
					}
					if open && len(items) > 0 {
						idx := min(c.pickIndex, len(items)-1)
						it := items[idx]
						switch it.kind {
						case pickCreatePlugin:
							c.mu.Unlock()
							next := c.triggerCreatePluginFromPicker(tok)
							k.SetText(next)
							return true
						case pickNewConv:
							c.mu.Unlock()
							c.NewConversation()
							k.SetText("")
							return true
						}
						next, ok := c.applyPickerChoiceLocked(it, tok)
						c.mu.Unlock()
						if ok {
							k.SetText(next)
							c.requestRedraw()
						}
						return true
					}
					if c.isConvStreamingLocked(c.currentID) || (strings.TrimSpace(curText) == "" && len(c.draftAttachments) == 0) {
						c.mu.Unlock()
						return true
					}
					c.mu.Unlock()
					c.SendPrompt(curText)
					c.mu.RLock()
					remainingDraft := c.draftText
					c.mu.RUnlock()
					k.SetText(remainingDraft)
					return true
				}
				c.mu.Unlock()
				return false
			}))

			if selectEnd {
				n := utf8.RuneCountInString(draft)
				inputEl.SetTextSelection(n, n)
				c.mu.Lock()
				c.composerSelectEnd = false
				c.mu.Unlock()
			}

			if composingNow != c.composerComposing {
				c.mu.Lock()
				c.composerComposing = composingNow
				c.mu.Unlock()
			}
			inputEl.OnChange(func() {
				next := draftSig.Peek()
				c.mu.Lock()
				c.composerComposing = inputEl.Composing()
				c.draftText = next
				c.pickerDismissed = false
				c.pickIndex = 0
				c.saveTabDraftLocked()
				c.schedulePersistActiveDraftLocked()
				c.mu.Unlock()
				c.requestRedraw()
			})

			actionsRow := ui.Row().Key("ai-composer-actions").Style(style.Width(style.Fill), style.Margin(theme.Space8, 0, 0, 0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8))
			bui.Probe(actionsRow, "ai-composer-actions")
			actionsRow.Children(func() {
				deckAnchor = c.renderDeckTrigger(pal)

				actAttrs := []style.Attr{style.Align(style.Center), style.Gap(theme.Space4)}
				if glassShell {
					actAttrs = append(actAttrs, style.NoShrink(true))
				}
				actionButtons := ui.Row().Style(actAttrs...)
				actionButtons.Children(func() {
					if onPickAttachments != nil {
						attachTip := theme.Tr("添加图片或文件", "Attach image or file")
						attachBtn := bui.IconButton(icons.Image, bui.IconButtonOptions{
							ID:           "ai-attach-file",
							Label:        attachTip,
							Tooltip:      attachTip,
							TooltipAbove: true,
							Size:         theme.AIComposerActionSize,
							IconSize:     theme.IconInline,
							Disabled:     busy,
						})
						if glassShell {
							bui.GlassControlSurface(attachBtn, false, false, false)
						}
						if !busy {
							attachBtn.OnClick(func() {
								onPickAttachments()
							})
						}
					}

					if busy {
						stopTip := theme.Tr("停止生成", "Stop generating")
						stopBtn := ui.ButtonBase().Key("ai-chat-stop").
							Style(style.Width(theme.AIComposerActionSize), style.Height(theme.AIComposerActionSize), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Cursor(style.CursorPointer), style.Background(pal.Text)).Label(stopTip)
						bui.Tooltip(stopBtn, stopTip)
						bui.TactileCard(stopBtn, false, false, false, false)
						bui.Probe(stopBtn, "ai-chat-stop")
						stopBtn.Children(func() {
							ui.Box().Style(style.Width(theme.Space10), style.Height(theme.Space10), style.Radius(theme.Space2), style.Background(pal.Paper))
						})
						stopBtn.OnClick(func() {
							c.StopStreaming()
						})
					} else {
						canSend := strings.TrimSpace(draft) != "" || len(atts) > 0
						dest := backend.DisplayName()
						scope := theme.Tr("发送聊天文字与附件", "Sends chat text and attachments")
						if pluginMode {
							scope = theme.Tr("使用无沙箱本机与 Block 插件工具自动构建并安装", "Uses unsandboxed local and Block plugin tools to build and install")
						} else {
							switch backend {
							case model.BackendBuiltin:
								scope = theme.Tr("发送聊天文字、附件、当前页名称与本轮笔记工具结果", "Sends chat text, attachments, the current page name, and this turn’s notebook tool results")
							default:
								if !usesMCPBridge(backend) {
									break
								}
								scope = theme.Tr("发送聊天文字、附件与本轮笔记工具结果", "Sends chat text, attachments, and this turn’s notebook tool results")
							}
						}
						if backend == model.BackendBuiltin {
							if hostLbl := endpointHostLabel(provider.BaseURL); hostLbl != "" {
								dest = hostLbl
							}
						}
						sendTip := bui.TooltipSpec{
							Placement: bui.TooltipAbove,
							Rows: []bui.TooltipRow{
								{
									Trigger:   theme.Tr("发送目标", "Destination"),
									Badge:     dest,
									BadgeTone: bui.TooltipToneAccent,
								},
								{Detail: scope},
								{
									Trigger:     "Enter",
									TriggerTone: bui.TooltipToneAccent,
									Detail:      theme.Tr("发送消息", "to send"),
								},
								{
									Trigger: "⇧ + Enter",
									Detail:  theme.Tr("换行输入", "for new line"),
								},
							},
						}
						if !pluginMode && notebook != "" && (backend == model.BackendBuiltin || usesMCPBridge(backend)) {
							label := fmt.Sprintf(theme.Tr("Block 笔记工具可读取「%s」内已保存的 Markdown", "Block’s note tools may read saved Markdown in %s"), notebook)
							sendTip.Rows = append(sendTip.Rows, bui.TooltipRow{Detail: label})
						}
						if nativeTools {
							sendTip.Rows = append(sendTip.Rows, bui.TooltipRow{
								Detail: theme.Tr("本机工具已启用，可运行命令和访问本机文件。", "Local tools are enabled and can run commands and access local files."),
							})
						}
						sendCursor := style.CursorDefault
						sendBG := pal.Selected
						sendFG := pal.TextSecondary
						sendAttrs := []style.Attr{
							style.Width(theme.AIComposerActionSize), style.Height(theme.AIComposerActionSize),
							style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
							style.Radius(theme.RadiusPill),
						}
						if canSend {
							sendCursor = style.CursorPointer
							sendBG = pal.Accent
							sendFG = pal.AccentText
							sendAttrs = append(sendAttrs, style.Hover(style.Background(pal.AccentHover)))
						}
						sendAttrs = append(sendAttrs, style.Cursor(sendCursor), style.Background(sendBG))
						sendBtn := ui.ButtonBase().Key("ai-chat-send").
							Style(sendAttrs...).Disabled(!canSend).DimDisabled(false).
							Label(theme.Tr("发送", "Send") + ", " + scope + ", " + dest)
						bui.RichTooltip(sendBtn, sendTip)
						if canSend {
							bui.TactileCard(sendBtn, false, false, false, false)
						}
						bui.Probe(sendBtn, "ai-chat-send")
						sendBtn.Children(func() {
							icons.Draw(icons.ArrowUp, theme.IconMicro, pal.MonoIconColors(sendFG))
						})
						if canSend {
							sendBtn.OnClick(func() {
								c.mu.RLock()
								cur := c.draftText
								c.mu.RUnlock()
								c.SendPrompt(cur)
							})
						}
					}
				})
			})
			actionsRow.OnPressInside(func() {
				chipOrActionPressed = true
			})
		})
		shell.OnClick(func() {
			if !chipOrActionPressed {
				focusElement(c.composerHandle)
			}
		})
	})

	if deckAnchor.Valid() {
		c.renderDeckPopover(pal, deckAnchor, fullscreen, panelW)
	}
}

func (c *Controller) renderSelectionChip(pal theme.Palette, sel *EditorSelection) {
	if sel == nil {
		return
	}
	glassShell := theme.GlassShellEnabled()
	label := selectionExcerpt(sel, 16)
	chip := bui.ChipSurface(ui.Row().Key("ai-selection-chip"), false)
	if glassShell {
		if sel.PlainPreview != "" {
			label = sel.PlainPreview
		}
		bui.GlassControlSurface(chip, false, false, false).Style(style.MaxWidth(style.Percent(100)), style.MinWidth(0))
	}
	bui.Probe(chip, "ai-selection-chip")
	if sel.PlainPreview != "" {
		bui.Tooltip(chip, sel.PlainPreview)
	}
	chip.Children(func() {
		icons.Draw(icons.Quote, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
		prevAttrs := []style.Attr{style.FontSize(theme.FontMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true)}
		if glassShell {
			prevAttrs = append(prevAttrs, style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
		}
		ui.Text(label).Style(prevAttrs...)
		bui.IconButton(icons.Close, bui.IconButtonOptions{
			ID:       "ai-selection-chip-x",
			Label:    theme.Tr("移除选中内容", "Remove selection"),
			Size:     theme.HeightMicro - theme.Space6,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusXS,
		}).OnClick(func() {
			c.DismissEditorSelection()
		})
	})
}

func (c *Controller) renderDraftChip(pal theme.Palette, id string, isRef bool, name string, fullscreen bool) {
	ais := pal.AISurface()
	label := name
	ic := icons.Note
	if isRef {
		label = filepath.Base(name)
	} else {
		label = "/" + name
		ic = icons.Sparkles
	}
	chip := ui.Row().Key(id).Style(
		style.Height(theme.HeightCompact), style.MaxWidth(style.Percent(100)), style.MinWidth(0),
		style.Padding(0, theme.Space4, 0, theme.Space8), style.Gap(theme.Space4), style.Align(style.Center), style.Radius(theme.RadiusMD),
		style.Hover(style.Background(ais.HoverBG), style.BorderColor(pal.BtnBorder)),
	)
	if theme.GlassShellEnabled() {
		bui.GlassControlSurface(chip, false, false, false)
	} else {
		bui.AnimateSurfaceColors(chip, ais.CapsuleBG, ais.CapsuleBorder, true)
	}
	labelFont := theme.FontSmall
	if fullscreen {
		labelFont = theme.FontBody
	}
	chip.Children(func() {
		icons.DrawAnimated(ic, theme.IconAction, pal.DuoIconColors(pal.Accent), false)
		ui.Text(label).Style(style.FontSize(labelFont), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
		bui.IconButton(icons.Close, bui.IconButtonOptions{
			ID:       id + "-x",
			Label:    theme.Tr("移除 ", "Remove ") + label,
			Size:     theme.HeightMicro - theme.Space2,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusXS,
		}).Style(style.NoShrink(true)).OnClick(func() {
			c.mu.Lock()
			if isRef {
				c.draftRefs = removeString(c.draftRefs, name)
			} else {
				c.draftSkills = removeString(c.draftSkills, name)
			}
			c.saveTabDraftLocked()
			c.persistActiveDraftLocked()
			c.mu.Unlock()
			c.requestRedraw()
		})
	})
}

func (c *Controller) renderDeckTrigger(pal theme.Palette) ui.Element {
	c.mu.RLock()
	kind := c.selectedBackendLocked()
	mdl := c.effectiveBackendModelLocked(kind)
	mdlLbl := c.modelLabelLocked(kind, mdl)
	tipGroup, tipModel := c.modelLabelPartsLocked(kind, mdl)
	thinking := c.backendThinkingLocked(kind)
	open := c.deckOpen
	fullscreen := c.fullscreen
	panelW := c.renderWidth
	if panelW <= 0 {
		panelW = c.panelWidth
	}
	c.mu.RUnlock()

	label := backendLabel(kind)
	if mdlLbl != "" {
		label = mdlLbl
	}
	thinkLbl := thinkingDisplayLabel(thinking)
	if tipModel == "" {
		tipModel = label
	}

	maxTrigW := float32(212)
	if fullscreen {
		maxTrigW = 360
	} else if panelW > 0 {
		maxTrigW = min(max(panelW-68, 140), 340)
	}

	glassShell := theme.GlassShellEnabled()
	ais := pal.AISurface()
	btnAttrs := []style.Attr{
		style.Height(theme.AIComposerActionSize), style.Padding(0, theme.Space6, 0, theme.Space6),
		style.Gap(theme.Space4), style.Shrink(1), style.MinWidth(0), style.Align(style.Center),
		style.Justify(style.SpaceBetween), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer),
	}
	if !glassShell {
		btnAttrs = append(btnAttrs, style.Margin(0, 0, 0, -theme.Space6), style.MaxWidth(maxTrigW))
		if !open {
			btnAttrs = append(btnAttrs, style.Hover(style.Background(ais.HoverBG)), style.Pressed(style.Background(ais.SelectedBG)))
		}
	} else {
		btnAttrs = append(btnAttrs, style.Padding(0, theme.Space8))
	}
	btn := ui.ButtonBase().Key("ai-deck-trigger").Style(btnAttrs...).Label(label)
	bui.RichTooltip(btn, bui.TooltipSpec{
		Placement: bui.TooltipAbove,
		Rows: []bui.TooltipRow{
			{
				LeadingBadge: tipGroup,
				Trigger:      tipModel,
				Badge:        thinkLbl,
				BadgeTone:    bui.TooltipToneAccent,
			},
		},
	})
	bg := style.Transparent
	if open {
		bg = ais.TintedSelectedBG
	}
	if glassShell {
		bui.GlassControlSurface(btn, false, false, open)
	} else {
		bui.AnimateSurfaceColors(btn, bg, style.Transparent, false)
	}
	bui.TactileCard(btn, false, false, false, false)
	btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if r.W > 0 {
			c.mu.Lock()
			c.deckTriggerBox = r
			c.mu.Unlock()
		}
	})
	bui.Probe(btn, "ai-deck-trigger")

	trigFont := theme.FontSmall
	if fullscreen {
		trigFont = theme.FontBody
	}
	btn.Children(func() {
		ui.Row().Style(style.Gap(theme.Space4), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).Children(func() {
			icons.Brand(kind, theme.IconMicro, pal.TextSecondary)
			ui.Text(label).Style(style.FontSize(trigFont), style.TextColor(pal.TextSecondary), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
		})
		ui.Row().Style(style.Gap(theme.Space4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			trailingMetaBadge(thinkLbl)
			chev := icons.ChevronDown
			if open {
				chev = icons.ChevronUp
			}
			icons.DrawAnimated(chev, 10, pal.DuoIconColors(pal.Placeholder), open)
		})
	})
	btn.OnClick(func() {
		c.mu.Lock()
		c.deckOpen = !c.deckOpen
		nextOpen := c.deckOpen
		if nextOpen {
			c.historyOpen = false
			c.pickerDismissed = true
			c.deckSearch = ""
		}
		shouldProbe := nextOpen && !c.mockResponder
		c.mu.Unlock()
		c.requestRedraw()
		if shouldProbe {
			c.probeAllBackendsAsync()
			c.refreshVisibleModelsAsync()
		}
	})
	return btn
}
