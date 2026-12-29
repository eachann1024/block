package ai

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"block/internal/fuzzy"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"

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
	backend     model.BackendKind
	foldersHash uint64
	foldersLen  int
	pagesHash   uint64
	pagesLen    int
	skillsHash  uint64
	skillsLen   int
	cmdsHash    uint64
	cmdsLen     int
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
	selected := c.selectedBackendLocked()
	foldersHash := hashStringSlice64(c.pickerFolders)
	pagesHash := hashStringSlice64(c.pickerPages)
	skillsHash := hashSkillSlice64(c.pickerSkills)
	cmdsHash, cmdsLen := c.backendCommandsHashLocked(selected)
	refsHash := hashStringSlice64(c.draftRefs)
	localeEn := theme.IsEn()

	if c.pickerCache.valid &&
		c.pickerCache.token == token &&
		c.pickerCache.folder == c.pickerFolder &&
		c.pickerCache.rawRoot == rawRoot &&
		c.pickerCache.rawNotePath == rawNotePath &&
		c.pickerCache.pickerRoot == c.pickerRoot &&
		c.pickerCache.backend == selected &&
		c.pickerCache.foldersLen == len(c.pickerFolders) &&
		c.pickerCache.foldersHash == foldersHash &&
		c.pickerCache.pagesLen == len(c.pickerPages) &&
		c.pickerCache.pagesHash == pagesHash &&
		c.pickerCache.skillsLen == len(c.pickerSkills) &&
		c.pickerCache.skillsHash == skillsHash &&
		c.pickerCache.cmdsLen == cmdsLen &&
		c.pickerCache.cmdsHash == cmdsHash &&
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
		backend:     selected,
		foldersHash: foldersHash,
		foldersLen:  len(c.pickerFolders),
		pagesHash:   pagesHash,
		pagesLen:    len(c.pickerPages),
		skillsHash:  skillsHash,
		skillsLen:   len(c.pickerSkills),
		cmdsHash:    cmdsHash,
		cmdsLen:     cmdsLen,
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
		existingLower := map[string]bool{
			"create-plugin": true,
			"new":           true,
		}
		for _, sk := range c.pickerSkills {
			existingLower[strings.ToLower(strings.TrimSpace(sk.Name))] = true
			all = append(all, pickItem{
				kind:  pickSkill,
				value: sk.Name,
				label: "/" + sk.Name,
				hint:  sk.Description,
			})
		}
		all = append(all, c.pickerBackendCommandItemsLocked(c.selectedBackendLocked(), existingLower)...)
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
			case pickBackendCommand:
				primary = make([]string, 0, 2+len(it.aliases))
				primary = append(primary, it.value, it.label)
				primary = append(primary, it.aliases...)
				secondary = []string{it.hint, it.inputHint}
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
	case pickBackendCommand:
		return c.applyBackendCommandPickLocked(it, token)
	case pickNewConv, pickCreatePlugin:
		return "", true
	}
	c.pickIndex = 0
	c.draftText = rest
	c.composerSelectEnd = true
	c.persistActiveDraftLocked()
	return c.draftText, true
}

func (c *Controller) renderPicker(cUI *ui.Context, pal theme.Palette, fullscreen bool, below bool) {
	c.mu.Lock()
	token, open := activePickerToken(c.draftText, c.composerComposing, c.pickerDismissed)
	if open && textEndsInsideAttachmentToken(c.draftText, c.draftAttachments) {
		open = false
	}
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
	selectedBackend := c.selectedBackendLocked()
	cmdLoading := c.backendCommandsLoadingLocked(selectedBackend)
	hasBackendCmds := len(c.backendCommandsLocked(selectedBackend)) > 0
	c.mu.Unlock()

	_, winH := cUI.Size()
	if winH <= 0 {
		winH = 760
	}
	pickerMaxH := min(max(winH-260, 80), 236)

	isRef := strings.HasPrefix(token, "@")
	probeID := "ai-skill-picker"
	headerTitle := pickerSlashHeaderTitle(selectedBackend, cmdLoading, hasBackendCmds)
	emptyMsg := theme.Tr("没有匹配的指令或技能", "No matching commands or skills")
	if isRef {
		probeID = "ai-ref-picker"
		headerTitle = theme.Tr("引用文件", "Reference file")
		emptyMsg = theme.Tr("没有匹配的文件", "No matching files")
	} else if cmdLoading && !hasBackendCmds {
		loading = true
	}

	padTop, padBottom := float32(0), theme.PopoverGap
	inset := theme.AIComposerInset
	glassShell := c.panelGlassStyle()
	if glassShell {
		inset = theme.GlassShellPad
	}
	originX, originY := float32(0.5), float32(1)
	pickerTrans := bui.PopoverSpringTransitionDir(0, 5)
	if below {
		padTop, padBottom = theme.PopoverGap, 0
		originX, originY = 0.5, 0
		pickerTrans = bui.PopoverSpringTransitionDir(0, -5)
	}
	wrap := ui.Column(cUI.Key("ai-picker-wrap")).FillWidth().Padding(padTop, inset, padBottom, inset).
		PassThrough().
		TransformOrigin(originX, originY).
		Transition(probeSafeTransition(pickerTrans))
	if fullscreen {
		wrap.MaxWidth(theme.AIComposerColumnMax).Margin(0, ui.Auto)
	}
	wrap.Children(func() {
		card := ui.Column(cUI.Key(probeID)).FillWidth().MaxHeight(pickerMaxH).Padding(0, 0, theme.Space6, 0)
		card = bui.MenuShellSurface(card)
		type pickerNavKey struct{}
		type pickerNavState struct {
			lastSelected int
			pointerMode  bool
		}
		nav := ui.Local(card, pickerNavKey{}, func() pickerNavState {
			return pickerNavState{lastSelected: selected}
		})
		if selected != nav.lastSelected {
			nav.lastSelected = selected
			nav.pointerMode = false
		}
		svc := cUI.Services()
		card.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerMove:
				if !nav.pointerMode {
					nav.pointerMode = true
					return true
				}
			case ui.InputScroll:
				if !nav.pointerMode {
					nav.pointerMode = true
					svc.Invalidate()
				}
			}
			return false
		})
		bui.Probe(card, probeID)
		card.Children(func() {
			ui.Text(cUI, headerTitle).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.TextSecondary).Padding(theme.Space8, theme.Space12, theme.Space4, theme.Space12)
			if len(items) == 0 {
				msg := emptyMsg
				if loading {
					msg = theme.Tr("正在加载…", "Loading…")
				}
				ui.Text(cUI, msg).FontSize(theme.FontBody).TextColor(pal.TextSecondary).Padding(theme.Space10, theme.Space12)
				return
			}

			listH := min(bui.MenuListHeight(len(items), 36), max(pickerMaxH-38, 36))
			c.pickerList.Key = func(i int) any {
				return fmt.Sprintf("%s:%d:%s", pickerRootSnap, items[i].kind, items[i].value)
			}
			var activeRowEl ui.Element
			var activeItem pickItem
			hasActiveRow := false
			pickerListEl := ui.List(cUI.Key("ai-picker-virtual-list"), &c.pickerList, len(items), func(i int) {
				it := items[i]
				rowID := fmt.Sprintf("ai-pick-%d", i)
				isFeatured := it.kind == pickCreatePlugin
				row := ui.ButtonBase(cUI.Key(fmt.Sprintf("ai-pick-%s:%d:%s", pickerRootSnap, it.kind, it.value))).FillWidth().Height(36).PaddingX(theme.Space12).Gap(theme.Space8).
					AlignItems(ui.Center).Radius(theme.RadiusSM).Cursor(ui.CursorPointer).Label(it.label)
				if it.hint != "" {
					row.Description(it.hint)
				}
				isSel := !nav.pointerMode && i == selected
				bui.RevealOnHighlight(row, isSel)
				hovered := nav.pointerMode && row.Hovered()
				pressed := row.Pressed()
				ais := pal.AISurface()
				accentFG := pal.Accent
				type aiComposerPickerSelectionMatch struct{}
				slide := !isFeatured && glassShell && isSel && bui.SlidesSelection(cUI)
				if isFeatured {
					bg := pal.Accent.Alpha(0.10)
					border := pal.Accent.Alpha(0.24)
					if isSel || pressed {
						bg = pal.Accent.Alpha(0.20)
						border = pal.Accent.Alpha(0.46)
					} else if hovered {
						bg = pal.Accent.Alpha(0.15)
						border = pal.Accent.Alpha(0.34)
					}
					if glassShell {
						accentFG = pal.GlassTextColor(pal.Accent, bg.Over(pal.Glass(false).MenuBG))
						row.Radius(theme.RadiusListG).Background(bg).Border(theme.GlassBorderWidth, border)
					} else {
						bui.AnimateSurfaceColors(row, bg, border, true)
					}
				} else {
					bg := ui.Transparent
					if isSel || pressed {
						bg = ais.SelectedBG
					} else if hovered {
						bg = ais.HoverBG
					}
					if slide {
						row.Radius(theme.RadiusListG)
					} else if glassShell && isSel {
						bui.GlassListSelectedSurface(row)
					} else {
						bui.AnimateSurfaceColors(row, bg, ui.Transparent, false)
						if glassShell {
							row.Radius(theme.RadiusListG)
						}
					}
				}
				bui.TactileCard(row, hovered, pressed, false, false)
				bui.Probe(row, rowID)
				if isSel || hovered {
					activeRowEl = row
					activeItem = it
					hasActiveRow = true
				}
				row.Children(func() {
					active := isSel || hovered || pressed
					if it.kind == pickBackendCommand {
						brandTint := pal.TextSecondary
						if active {
							brandTint = pal.Text
						}
						icons.Brand(cUI, it.backend, theme.IconRow, brandTint)
					} else {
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
						iconColors := pal.DuoIconColors(pal.TextSecondary)
						iconLit := active
						if isFeatured {
							iconColors = pal.DuoIconColors(accentFG)
							iconLit = true
						}
						icons.DrawAnimated(cUI, ic, theme.IconRow, iconColors, iconLit).Shrink(0)
					}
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
					labelEl := bui.HighlightedFadeText(cUI, it.label, labelMarks, theme.FontBody, labelWeight, labelColor, pal.SearchHighlight)
					if it.hint == "" {
						labelEl.Grow(1).Shrink(1).MinWidth(0)
					} else {
						labelEl.Shrink(0).MaxWidthPercent(65).MinWidth(0)
					}
					if it.hint != "" {
						var hintMarks [][2]int
						if pickQ != "" && len(labelMarks) == 0 {
							hintMarks = fuzzy.HighlightRanges(it.hint, pickQ)
						}
						bui.HighlightedText(cUI, it.hint, hintMarks, theme.FontSmall, 0, pal.TextSecondary, pal.SearchHighlight).
							Grow(1).Shrink(1).Basis(0).MinWidth(0).Margin(0, 0, 0, theme.Space8).TextAlign(ui.End)
					}
					if it.kind == pickFolder {
						icons.DrawAnimated(cUI, icons.ChevronRight, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), active).Shrink(0)
					} else if isFeatured {
						icons.DrawAnimated(cUI, icons.ChevronRight, theme.IconMicro, pal.DuoIconColors(accentFG), active).Shrink(0)
					}
					if slide {
						bui.SlidingSelectionPill(cUI, aiComposerPickerSelectionMatch{})
					}
				})
				if row.Clicked() {
					switch it.kind {
					case pickCreatePlugin:
						_ = c.triggerCreatePluginFromPicker(token)
						return
					case pickNewConv:
						c.NewConversation()
						return
					}
					c.mu.Lock()
					_, _ = c.applyPickerChoiceLocked(it, token)
					c.composerHandle.Focus()
					c.mu.Unlock()
				}
			}).FillWidth().Height(listH).Gap(theme.MenuGap)
			if glassShell {
				pickerListEl.PaddingX(theme.MenuPadding)
			}
			bui.AutoHideScrollbars(cUI, pickerListEl)

			if !isRef && hasActiveRow && (strings.TrimSpace(activeItem.hint) != "" || strings.TrimSpace(activeItem.inputHint) != "") {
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
					body := pickerTooltipBody(activeItem.hint)
					if activeItem.kind == pickBackendCommand {
						body = formatBackendCommandTooltipBody(activeItem)
					}
					bui.AttachedTooltipCard(cUI, "ai-picker-selection-tooltip", activeRowEl, bui.TooltipCardSpec{
						Title:     activeItem.label,
						TitleTone: titleTone,
						Body:      body,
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

func (c *Controller) renderComposerArea(cUI *ui.Context, pal theme.Palette, fullscreen bool, panelW float32, centered bool) {
	c.mu.Lock()
	current := c.composerContextLocked()
	file := current.external
	choice := c.external
	draft := c.draftText
	refs := append([]string(nil), c.draftRefs...)
	skills := append([]string(nil), c.draftSkills...)
	atts := append([]model.Attachment(nil), c.draftAttachments...)
	var sel *EditorSelection
	if !current.off && c.open && !c.fullscreen && c.providerCfg.Enabled && c.draftSelection != nil {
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
	access := c.backendsCfg.Adapters[string(backend)].Access
	nativeTools := supportsCLI(backend) && !restrictedAccess(access)
	if pluginMode {
		nativeTools = true
	}
	host := c.host
	selectEnd := c.composerSelectEnd
	_, pickerOpen := activePickerToken(c.draftText, c.composerComposing, c.pickerDismissed)
	if pickerOpen && textEndsInsideAttachmentToken(c.draftText, c.draftAttachments) {
		pickerOpen = false
	}
	onPickAttachments := c.onPickAttachments
	c.mu.Unlock()
	if file.Path != "" {
		sel = nil
	}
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

	glassShell := c.panelGlassStyle()
	padTop, inset := theme.Space8, theme.AIComposerInset
	if glassShell {
		padTop, inset = theme.GlassGroupGap, theme.GlassShellPad
	}
	if pickerOpen && !centered {
		padTop = 0
	}
	outer := ui.Column(cUI.Key("ai-composer-outer")).FillWidth().Padding(padTop, inset, inset, inset).PassThrough()
	if fullscreen {
		outer.MaxWidth(theme.AIComposerColumnMax).Margin(0, ui.Auto)
	}

	ais := pal.AISurface()
	var deckAnchor ui.Element
	outer.Children(func() {
		shell := ui.Column(cUI.Key("ai-composer-shell")).FillWidth().Padding(theme.Space12).Gap(theme.Space8)
		if glassShell {
			bui.GlassAIInputSurface(shell, shell.FocusWithin())
		} else {
			shell.Radius(theme.RadiusXL).Background(ais.ComposerBG)
		}
		dragOver := shell.FileDragOver()
		var chipOrActionPressed bool
		shell.Children(func() {
			if pluginMode {
				modeRow := ui.Row(cUI.Key("ai-plugin-mode-bar")).FillWidth().AlignItems(ui.Center).Gap(theme.Space4)
				bui.Probe(modeRow, "ai-plugin-mode-bar")
				modeRow.Children(func() {
					icons.Draw(cUI, icons.Sparkles, theme.IconMicro, pal.DuoIconColors(pal.Accent)).Shrink(0)
					ui.Text(cUI, theme.Tr("插件模式", "Plugin mode")).
						FontSize(theme.FontSmall).
						FixedLineHeight(theme.LineSmall).
						FontWeight(theme.WeightControl).
						TextColor(pal.Accent).
						SingleLine().
						Shrink(0)
					if isDraftPlugin {
						exitBtn := bui.IconButton(cUI, icons.Close, bui.IconButtonOptions{
							ID:       "ai-plugin-mode-exit",
							Label:    theme.Tr("退出插件模式", "Exit plugin mode"),
							Tooltip:  theme.Tr("退出插件模式", "Exit plugin mode"),
							Size:     theme.HeightMicro - theme.Space4,
							IconSize: theme.IconMicro,
							Radius:   theme.RadiusXS,
						}).Shrink(0)
						if exitBtn.Clicked() {
							c.mu.Lock()
							c.draftPluginMode = false
							c.persistActiveDraftLocked()
							c.mu.Unlock()
							c.requestRedraw()
						}
					}
				})
				if modeRow.PressedInside() {
					chipOrActionPressed = true
				}
			}
			if dragOver {
				dropRadius := theme.RadiusSM
				if theme.GlassShellEnabled() {
					dropRadius = theme.RadiusListG
				}
				ui.Row(cUI.Key("ai-composer-drop-hint")).FillWidth().Height(theme.HeightMicro).
					PaddingX(theme.Space8).Gap(theme.Space6).AlignItems(ui.Center).
					Radius(dropRadius).Background(ais.TintedSelectedBG).Children(func() {
					icons.Draw(cUI, icons.Image, theme.IconMicro, pal.DuoIconColors(pal.Accent))
					ui.Text(cUI, theme.Tr("松开以添加图片或文件", "Drop images or files to attach")).
						FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(pal.Accent).SingleLine()
				})
			}
			if slices.ContainsFunc(atts, func(a model.Attachment) bool { return !a.IsImage() }) {
				attWrap := ui.Column(cUI.Key("ai-composer-atts")).FillWidth()
				attWrap.Children(func() {
					c.renderComposerAttachments(cUI, pal, atts)
				})
				if attWrap.PressedInside() {
					chipOrActionPressed = true
				}
			}
			if current.path != "" && (file.Path == "" || file.Read != nil || file.Unavailable != "") {
				row := ui.Column(cUI.Key("ai-external-file")).FillWidth().Gap(theme.Space6)
				row.Children(func() {
					c.renderContextRow(cUI, pal, current, choice, !busy && (strings.TrimSpace(draft) != "" || len(atts) > 0))
				})
				if row.PressedInside() {
					chipOrActionPressed = true
				}
			}
			if sel != nil || len(refs) > 0 || len(skills) > 0 {
				tagRow := ui.Row(cUI.Key("ai-composer-tags")).FillWidth().Gap(theme.Space6).Wrap()
				tagRow.Children(func() {
					if sel != nil {
						c.renderSelectionChip(cUI, pal, sel)
					}
					for i, r := range refs {
						c.renderDraftChip(cUI, pal, fmt.Sprintf("chip-ref-%d", i), true, r, fullscreen)
					}
					for i, s := range skills {
						c.renderDraftChip(cUI, pal, fmt.Sprintf("chip-skill-%d", i), false, s, fullscreen)
					}
				})
				if tagRow.PressedInside() {
					chipOrActionPressed = true
				}
			}

			c.mu.Lock()
			c.composerMounted = true
			labels := c.imageLabelsLocked()
			prevDraft := labels.display(c.draftText)
			draft = prevDraft
			atts = append(atts[:0], c.draftAttachments...)
			pendingInsert := c.pendingInlineInsert
			c.pendingInlineInsert = nil
			hasPendingCaret := c.composerHasPendingCaret
			pendingCaret := c.composerPendingCaret
			c.composerHasPendingCaret = false
			selectEnd = c.composerSelectEnd
			c.mu.Unlock()

			m := chatMetricsFor(fullscreen)
			composerKey := fmt.Sprintf("ai-composer-%d", epoch)
			inputEl := ui.TextAreaBase(cUI.Key(composerKey), &draft).
				FillWidth().Lines(1, 6).Padding(0).FontSize(m.font).LineHeight(theme.LineBody / theme.AIChatFont).TextColor(pal.Text).
				CaretColor(pal.Accent).CaretWidth(2).
				Placeholder(ph).PlaceholderColor(pal.Placeholder).Bind(&c.composerHandle).
				Label(theme.Tr("AI 输入框", "AI composer"))
			if len(labels) > 0 {
				inputEl.Font(cUI.Theme().Font + ", Block Inline")
			}
			bui.AutoHideScrollbars(cUI, inputEl)
			bui.Probe(inputEl, "ai-composer")
			svc := cUI.Services()
			inputEl.OnPaste(func(string) bool {
				return c.handleComposerPaste(svc)
			})
			bui.InputEditMenu(inputEl)
			type imageEditKey struct{}
			edit := ui.Local(inputEl, imageEditKey{}, func() imageEdit { return imageEdit{} })
			if edit.text != "" {
				if edit.text == draft && !inputEl.Composing() {
					inputEl.ReplaceText(edit.start, edit.end, "")
				}
				*edit = imageEdit{}
			}
			var caretA, caretB int

			if len(pendingInsert) > 0 {
				selA, selB := inputEl.TextSelection()
				c.mu.Lock()
				toInsert := c.filterPendingInlineAttachmentsLocked(labels.source(draft), pendingInsert)
				c.mu.Unlock()
				if len(toInsert) > 0 {
					repStart, repEnd, repText := inlineAttachmentReplacement(draft, selA, selB, toInsert)
					inputEl.ReplaceText(repStart, repEnd, labels.display(repText))
				}
			}

			composingNow := inputEl.Composing()
			inputEl.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
				c.mu.Lock()
				prevText := labels.display(c.draftText)
				curText := k.Text()
				if !composingNow && caretA == caretB && curText == prevText && edit.deleteKey(k, curText, caretA, atts, labels) {
					c.mu.Unlock()
					c.requestRedraw()
					return true
				}

				if curText != prevText {
					if remStart, remEnd, hasRem := c.reconcileDraftAttachmentsLocked(prevText, curText, labels); hasRem {
						bStart := runeOffsetToByteOffset(curText, remStart)
						bEnd := runeOffsetToByteOffset(curText, remEnd)
						curText = curText[:bStart] + curText[bEnd:]
						k.SetText(curText)
					}
					c.draftText = labels.source(curText)
				}
				curText = c.draftText
				tok, open := activePickerToken(curText, c.composerComposing, c.pickerDismissed)
				if open && textEndsInsideAttachmentToken(curText, c.draftAttachments) {
					open = false
				}
				var items []pickItem
				if open {
					items = c.pickerItemsLocked(tok)
				}
				switch {
				case k.Key == ui.KeyEscape && open:
					c.pickerDismissed = true
					c.mu.Unlock()
					return true
				case k.Key == ui.KeyUp && open && len(items) > 0:
					if c.pickIndex > 0 {
						c.pickIndex--
					} else {
						c.pickIndex = len(items) - 1
					}
					if first, last := c.pickerList.Visible(); c.pickIndex < first || c.pickIndex > last {
						c.pickerList.ScrollTo(c.pickIndex, ui.Center)
					}
					c.mu.Unlock()
					return true
				case k.Key == ui.KeyDown && open && len(items) > 0:
					c.pickIndex = (c.pickIndex + 1) % len(items)
					if first, last := c.pickerList.Visible(); c.pickIndex < first || c.pickIndex > last {
						c.pickerList.ScrollTo(c.pickIndex, ui.Center)
					}
					c.mu.Unlock()
					return true
				case k.Key == ui.KeyTab && k.Mods == 0 && open && len(items) > 0:
					idx := min(c.pickIndex, len(items)-1)
					it := items[idx]
					switch it.kind {
					case pickCreatePlugin:
						c.mu.Unlock()
						next := c.triggerCreatePluginFromPicker(tok)
						k.SetText(labels.display(next))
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
						k.SetText(labels.display(next))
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
							k.SetText(labels.display(next))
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
							k.SetText(labels.display(next))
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
					k.SetText(labels.display(remainingDraft))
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
			} else if hasPendingCaret {
				if len(labels) > 0 {
					raw := labels.source(draft)
					pendingCaret = utf8.RuneCountInString(labels.display(raw[:runeOffsetToByteOffset(raw, pendingCaret)]))
				}
				inputEl.SetTextSelection(pendingCaret, pendingCaret)
			}

			if inputEl.Changed() || composingNow != c.composerComposing {
				var remStart, remEnd int
				var hasRemnant bool
				var attChanged bool
				c.mu.Lock()
				c.composerComposing = composingNow
				if inputEl.Changed() {
					prevAttCount := len(c.draftAttachments)
					remStart, remEnd, hasRemnant = c.reconcileDraftAttachmentsLocked(prevDraft, draft, labels)
					attChanged = len(c.draftAttachments) != prevAttCount
					if !hasRemnant {
						c.draftText = labels.source(draft)
						c.pickerDismissed = false
						c.pickIndex = 0
						c.saveTabDraftLocked()
						c.schedulePersistActiveDraftLocked()
					}
				}
				c.mu.Unlock()
				if hasRemnant {
					inputEl.ReplaceText(remStart, remEnd, "")
					c.mu.Lock()
					c.draftText = labels.source(draft)
					c.pickerDismissed = false
					c.pickIndex = 0
					c.saveTabDraftLocked()
					c.schedulePersistActiveDraftLocked()
					c.mu.Unlock()
				}
				if attChanged {
					c.requestRedraw()
				}
			}

			// MyGo shares the input font with its placeholder. Keep the original
			// line box when the last character or inline attachment disappears.
			if draft == "" && !composingNow {
				inputEl.FontSize(m.font - 1).FixedLineHeight(m.font * (theme.LineBody / theme.AIChatFont))
			}

			c.mu.RLock()
			atts = append(atts[:0], c.draftAttachments...)
			c.mu.RUnlock()
			c.styleComposerAttachments(inputEl, draft, atts, labels, pal, composingNow)
			caretA, caretB = inputEl.TextSelection()
			c.mu.Lock()
			c.composerSelStart, c.composerSelEnd = labels.sourceOffset(draft, caretA), labels.sourceOffset(draft, caretB)
			c.composerSelValid = true
			c.mu.Unlock()

			actionsRow := ui.Row(cUI.Key("ai-composer-actions")).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space8)
			bui.Probe(actionsRow, "ai-composer-actions")
			actionsRow.Children(func() {
				deckAnchor = c.renderDeckTrigger(cUI, pal)

				actionButtons := ui.Row(cUI).AlignItems(ui.Center).Gap(theme.Space4)
				if glassShell {
					actionButtons.Shrink(0)
				}
				actionButtons.Children(func() {
					if onPickAttachments != nil {
						attachTip := theme.Tr("添加图片或文件", "Add images or files")
						attachBtn := bui.IconButton(cUI, icons.Image, bui.IconButtonOptions{
							ID:           "ai-attach-file",
							Label:        attachTip,
							Tooltip:      attachTip,
							TooltipAbove: true,
							Size:         theme.AIComposerActionSize,
							IconSize:     theme.IconInline,
							Disabled:     busy,
						})
						if glassShell {
							bui.GlassControlSurface(attachBtn, !busy && attachBtn.Hovered(), !busy && attachBtn.Pressed(), false)
						}
						if attachBtn.Clicked() {
							onPickAttachments()
						}
					}

					if busy {
						stopTip := theme.Tr("停止生成", "Stop generating")
						stopBtn := ui.ButtonBase(cUI.Key("ai-chat-stop")).
							Size(theme.AIComposerActionSize, theme.AIComposerActionSize).Shrink(0).Center().
							Radius(theme.RadiusPill).Cursor(ui.CursorPointer).
							Background(pal.Text).Label(stopTip)
						bui.Tooltip(cUI, stopBtn, stopTip)
						bui.TactileCard(stopBtn, stopBtn.Hovered(), stopBtn.Pressed(), false, false)
						bui.Probe(stopBtn, "ai-chat-stop")
						stopBtn.Children(func() {
							ui.Box(cUI).Size(theme.Space10, theme.Space10).Radius(theme.Space2).Background(pal.Paper)
						})
						if stopBtn.Clicked() {
							c.StopStreaming()
						}
					} else {
						canSend := strings.TrimSpace(draft) != "" || len(atts) > 0
						dest := c.agentLabel(backend)
						scope := theme.Tr("发送聊天文字与附件", "Sends chat text and attachments")
						if pluginMode {
							scope = theme.Tr("使用无沙箱本机与 Block 插件工具自动构建并安装", "Uses unsandboxed local and Block plugin tools to build and install")
						} else {
							switch backend {
							case model.BackendBuiltin:
								scope = theme.Tr("发送聊天文字、附件、当前页名称与本轮笔记工具结果", "Sends chat text, attachments, the current page name, and this turn’s notebook tool results")
							default:
								if access == "chat" || !usesMCPBridge(backend) {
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
						if current.off {
							scope = theme.Tr("已关闭自动识别，保留聊天记录、手动引用和工具权限", "Automatic context off. History, manual references and tool access remain.")
						} else if current.folder {
							scope = theme.Tr("仅附上文件夹位置，不自动读取目录内容", "Includes the folder location without reading its contents")
						} else if file.Path != "" && !pluginMode {
							switch choice.mode {
							case externalInclude:
								if file.Editable {
									scope = theme.Tr("随消息附上外部文件，可直接修改", "Include and edit the external file")
									break
								}
								scope = theme.Tr("随消息发送当前外部文件的只读快照", "Includes a read-only snapshot of the external file")
							case externalSkip:
								scope = theme.Tr("不附上外部文件", "Excludes the external file")
							default:
								if file.Read != nil {
									scope = theme.Tr("发送前选择是否附上外部文件", "Choose whether to include the file before sending")
								}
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
						if access != "chat" && !pluginMode && notebook != "" && (backend == model.BackendBuiltin || usesMCPBridge(backend)) {
							label := fmt.Sprintf(theme.Tr("Block 笔记工具可读取「%s」内已保存的 Markdown", "Block’s note tools may read saved Markdown in %s"), notebook)
							sendTip.Rows = append(sendTip.Rows, bui.TooltipRow{Detail: label})
						}
						if nativeTools {
							sendTip.Rows = append(sendTip.Rows, bui.TooltipRow{
								Detail: theme.Tr("本机工具已启用，可运行命令和访问本机文件。", "Local tools are enabled and can run commands and access local files."),
							})
						}
						sendBtn := bui.SendButton(cUI, bui.SendButtonOptions{
							ID:      "ai-chat-send",
							Label:   theme.Tr("发送", "Send") + ", " + scope + ", " + dest,
							Enabled: canSend,
						})
						bui.RichTooltip(cUI, sendBtn, sendTip)
						if sendBtn.Clicked() && canSend {
							c.SendPrompt(labels.source(draft))
						}
					}
				})
			})
			if actionsRow.PressedInside() {
				chipOrActionPressed = true
			}
			applyComposerStreamingRim(cUI, shell, pal, streaming, panelW, glassShell)
		})
		if shell.Clicked() && !chipOrActionPressed {
			c.composerHandle.Focus()
		}
		if dropped := shell.DroppedFiles(); len(dropped) > 0 {
			c.AddAttachmentFiles(dropped)
		}
	})

	if deckAnchor.Valid() {
		c.renderDeckPopover(cUI, pal, deckAnchor, fullscreen, panelW)
	}
}

func (c *Controller) renderSelectionChip(cUI *ui.Context, pal theme.Palette, sel *EditorSelection) {
	if sel == nil {
		return
	}
	glassShell := c.panelGlassStyle()
	label := selectionExcerpt(sel, 16)
	chip := bui.ChipSurface(ui.Row(cUI.Key("ai-selection-chip")), false)
	if glassShell {
		if sel.PlainPreview != "" {
			label = sel.PlainPreview
		}
		bui.GlassControlSurface(chip, chip.Hovered(), false, false).MaxWidthPercent(100).MinWidth(0)
	}
	bui.Probe(chip, "ai-selection-chip")
	tip := sel.Tooltip
	if tip == "" {
		tip = sel.PlainPreview
	}
	if tip != "" {
		bui.Tooltip(cUI, chip, tip)
	}
	chipIcon := icons.Quote
	if sel.IsMindMap {
		chipIcon = icons.Diagram
	}
	chip.Children(func() {
		icons.Draw(cUI, chipIcon, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
		bui.FadeText(cUI, label).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
		if sel.IsMindMap && sel.MindMapDescendantCount > 0 {
			ui.Row(cUI).Shrink(0).AlignItems(ui.Center).Children(func() {
				bui.MetaBadge(cUI, fmt.Sprintf(theme.Tr("+%d 子节点", "+%d children"), sel.MindMapDescendantCount))
			})
		}
		xBtn := bui.IconButton(cUI, icons.Close, bui.IconButtonOptions{
			ID:       "ai-selection-chip-x",
			Label:    theme.Tr("移除选中内容", "Remove selection"),
			Size:     theme.HeightMicro - theme.Space6,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusXS,
		})
		if xBtn.Clicked() {
			c.DismissEditorSelection()
		}
	})
}

func (c *Controller) renderDraftChip(cUI *ui.Context, pal theme.Palette, id string, isRef bool, name string, fullscreen bool) {
	ais := pal.AISurface()
	label := name
	ic := icons.Note
	if isRef {
		label = filepath.Base(name)
	} else {
		label = "/" + name
		ic = icons.Sparkles
	}
	chip := ui.Row(cUI.Key(id)).Height(theme.HeightCompact).MaxWidthPercent(100).MinWidth(0).Padding(0, theme.Space4, 0, theme.Space8).Gap(theme.Space4).AlignItems(ui.Center).Radius(theme.RadiusMD)
	hovered := chip.Hovered()
	border := ais.CapsuleBorder
	bg := ais.CapsuleBG
	if hovered {
		border = pal.BtnBorder
		bg = ais.HoverBG
	}
	if c.panelGlassStyle() {
		bui.GlassControlSurface(chip, hovered, false, false)
	} else {
		bui.AnimateSurfaceColors(chip, bg, border, true)
	}
	labelFont := theme.FontSmall
	if fullscreen {
		labelFont = theme.FontBody
	}
	chip.Children(func() {
		icons.DrawAnimated(cUI, ic, theme.IconAction, pal.DuoIconColors(pal.Accent), hovered)
		ui.Text(cUI, label).FontSize(labelFont).FontWeight(theme.WeightControl).TextColor(pal.Text).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
		xBtn := bui.IconButton(cUI, icons.Close, bui.IconButtonOptions{
			ID:       id + "-x",
			Label:    theme.Tr("移除 ", "Remove ") + label,
			Size:     theme.HeightMicro - theme.Space2,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusXS,
		}).Shrink(0)
		if xBtn.Clicked() {
			c.mu.Lock()
			if isRef {
				c.draftRefs = removeString(c.draftRefs, name)
			} else {
				c.draftSkills = removeString(c.draftSkills, name)
			}
			c.saveTabDraftLocked()
			c.persistActiveDraftLocked()
			c.mu.Unlock()
		}
	})
}

func (c *Controller) renderDeckTrigger(cUI *ui.Context, pal theme.Palette) ui.Element {
	c.mu.RLock()
	kind := c.selectedBackendLocked()
	// Reopening a conversation can change the agent without opening the picker.
	needModels := !c.mockResponder && c.modelStatus[kind] == "" && len(c.backendModels[kind]) == 0
	mdl := c.effectiveBackendModelLocked(kind)
	mdlLbl := c.modelLabelLocked(kind, mdl)
	tipGroup, tipModel := c.modelLabelPartsLocked(kind, mdl)
	thinking := c.backendThinkingLocked(kind)
	_, effThinking := c.modelThinkingStateLocked(kind, mdl, thinking)
	open := c.deckOpen
	fullscreen := c.open && c.fullscreen
	panelW := c.renderWidth
	if panelW <= 0 {
		panelW = c.panelWidth
	}
	c.mu.RUnlock()
	if needModels {
		c.probeModelBackendsAsync(kind)
		c.refreshModelsAsync(kind)
	}

	label := c.agentLabel(kind)
	if mdlLbl != "" {
		label = mdlLbl
	}
	thinkLbl := thinkingDisplayLabel(effThinking)
	if tipModel == "" {
		tipModel = label
	}

	maxTrigW := float32(212)
	if fullscreen {
		maxTrigW = 360
	} else if panelW > 0 {
		maxTrigW = min(max(panelW-68, 140), 340)
	}

	glassShell := c.panelGlassStyle()
	ais := pal.AISurface()
	btn := ui.ButtonBase(cUI.Key("ai-deck-trigger")).Height(theme.AIComposerActionSize).PaddingX(theme.Space6).Gap(theme.Space4).
		Shrink(1).MinWidth(0).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Radius(theme.RadiusMD).Cursor(ui.CursorPointer).Label(label)
	if !glassShell {
		btn.Margin(0, 0, 0, -theme.Space6).MaxWidth(maxTrigW)
	}
	bui.RichTooltip(cUI, btn, bui.TooltipSpec{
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
	hovered := btn.Hovered()
	pressed := btn.Pressed()
	bg := ui.Transparent
	if open {
		bg = ais.TintedSelectedBG
	} else if pressed {
		bg = ais.SelectedBG
	} else if hovered {
		bg = ais.HoverBG
	}
	if glassShell {
		bui.GlassControlSurface(btn, hovered, pressed, open).PaddingX(theme.Space8)
	} else {
		bui.AnimateSurfaceColors(btn, bg, ui.Transparent, false)
	}
	bui.TactileCard(btn, hovered, pressed, false, false)
	if b := btn.Bounds(); b.W > 0 {
		c.mu.Lock()
		c.deckTriggerBox = b
		c.mu.Unlock()
	}
	bui.Probe(btn, "ai-deck-trigger")

	trigFont := theme.FontSmall
	if fullscreen {
		trigFont = theme.FontBody
	}
	btn.Children(func() {
		ui.Row(cUI).Gap(theme.Space6).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
			icons.Brand(cUI, kind, theme.IconRow, pal.TextSecondary)
			ui.Text(cUI, label).FontSize(trigFont).TextColor(pal.TextSecondary).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
		})
		ui.Row(cUI).Gap(theme.Space4).AlignItems(ui.Center).Shrink(0).Children(func() {
			trailingMetaBadge(cUI, thinkLbl)
			modelPickerChevron(cUI, btn, 10, pal.DuoIconColors(pal.Placeholder), open, hovered || pressed)
		})
	})
	if btn.Clicked() {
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
		if shouldProbe {
			c.refreshPickerModelsAsync()
		}
	}
	return btn
}

func (c *Controller) renderContextRow(u *ui.Context, pal theme.Palette, current composerContext, choice externalChoice, canSend bool) {
	f := current.external
	name := filepath.Base(current.path)
	if f.Unavailable != "" {
		bui.FadeText(u, f.Unavailable).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
		return
	}
	label := ""
	if f.Selection != "" {
		label = theme.Tr("仅选区", "Selection only")
	}
	chip := ui.Row(u.Key("ai-external-chip")).FillWidth().Height(theme.HeightChrome).AlignItems(ui.Center).Gap(theme.Space6)
	bui.Probe(chip, "ai-external-chip")
	tip := theme.Tr("附上后，每次发送都会将最新文本交给当前模型。只读，不会添加到笔记本。", "When included, the latest text goes to the selected model with each message. Read-only. No notebook is added.")
	if f.Editable && f.Selection != "" {
		tip = theme.Tr("仅发送选中内容，AI 可以直接编辑选区。", "Only the selection is sent. AI can edit it directly.")
	} else if f.Editable {
		tip = theme.Tr("发送时附上最新文本，AI 可直接编辑、新建同目录文件或将当前文件移到废纸篓。", "Includes the latest text. AI can edit, create a sibling file or move the current file to Trash.")
	}
	leading := icons.Note
	if current.folder {
		leading = icons.Folder
		tip = theme.Tr("仅提供文件夹位置，不自动读取目录内容", "Only the folder location is included")
	} else if f.Path == "" {
		tip = theme.Tr("提供文件位置，首条消息可附上已保存的 Markdown 正文", "Includes the file location. The first message can include saved Markdown.")
	}
	chip.Children(func() {
		target := ui.ButtonBase(u.Key("ai-context-open")).Justify(ui.Start).Grow(1).Shrink(1).MinWidth(0).FillHeight().Gap(theme.Space6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(theme.Tr("打开 ", "Open ") + name)
		bui.Tooltip(u, target, current.path+"\n"+tip)
		target.Children(func() {
			color := pal.Text
			if target.Hovered() {
				color = pal.Accent
			}
			icons.Draw(u, leading, theme.IconRow, pal.DuoIconColors(pal.TextSecondary)).Shrink(0)
			ui.Text(u, name).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(color).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").TruncateMiddle()
		})
		if target.Clicked() {
			c.openComposerItem(current)
		}
		if label != "" {
			ui.Text(u, label).SingleLine().Shrink(0).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
		}
		if f.Read != nil && !f.Editable {
			hint := theme.Tr("AI 只能读取此文件", "AI can only read this file")
			glyph := icons.Draw(u, icons.FileLock, theme.IconInline, pal.DuoIconColors(pal.TextSecondary)).Shrink(0).Label(hint)
			bui.Tooltip(u, glyph, hint)
		}
		action := theme.Tr("关闭本会话的自动识别，可在模型菜单中恢复", "Turn off automatic context for this chat. Restore it in the model menu.")
		btn := bui.IconButton(u, icons.Close, bui.IconButtonOptions{ID: "ai-external-toggle", Label: action, Tooltip: action, Size: theme.HeightMicro, IconSize: theme.IconInline, Radius: theme.RadiusXS}).Shrink(0)
		if btn.Clicked() {
			c.setContextOff(true)
		}
	})
	if choice.mode == externalConfirm && canSend {
		msg := theme.Tr("将最新正文发给当前模型？后续提问沿用此选择。", "Send the latest text to this model? This also applies to follow-ups.")
		if f.Selection != "" {
			msg = theme.Tr("仅将选中内容发给当前模型？", "Send only the selected text to this model?")
		}
		ui.Text(u, msg).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
		ui.Row(u).FillWidth().Justify(ui.End).Children(func() {
			include, skip := bui.InlineConfirm(u, bui.InlineConfirmOptions{ID: "ai-external", ConfirmLabel: theme.Tr("附上并发送", "Include & send"), CancelLabel: theme.Tr("仅发问题", "Skip file")})
			if include {
				c.sendExternalChoice(choice.key, externalInclude)
			} else if skip {
				c.sendExternalChoice(choice.key, externalSkip)
			}
		})
	}
}
