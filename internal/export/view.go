package export

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/markdown"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	exportPrefsFilename    = "export-preferences.json"
	optionsSidebarWidth    = float32(320)
	compactFooterHeight    = 2*38 + 2*theme.Space12 + theme.Space8 + 1
	previewPadX            = float32(32)
	previewPadTop          = float32(36)
	previewPadBottom       = float32(36)
	exportPageWidth        = float32(816)
	watermarkDebounceDelay = 220 * time.Millisecond
)

type persistedPrefs struct {
	MonoLayout      model.MonoLayout   `json:"mono_layout,omitempty"`
	Format          model.ExportFormat `json:"format"`
	Style           model.ExportTheme  `json:"style"`
	LightStyle      model.ExportTheme  `json:"light_style"`
	DarkStyle       model.ExportTheme  `json:"dark_style"`
	ShowTitle       *bool              `json:"show_title"`
	Watermark       *bool              `json:"watermark"`
	WatermarkText   string             `json:"watermark_text,omitempty"`
	AIDeco          *bool              `json:"ai_deco,omitempty"`
	ExportDirectory string             `json:"export_directory,omitempty"`
}

// Controller manages the full-window A-Export preview stage, preferences, and multi-format export actions.
type Controller struct {
	mu       sync.Mutex
	dataDir  string
	onRedraw func()

	open         bool
	title        string
	notePath     string
	wholeDoc     *model.Doc
	selectionDoc *model.Doc
	useSelection bool

	format        model.ExportFormat
	monoLayout    model.MonoLayout
	style         model.ExportTheme
	lightStyle    model.ExportTheme
	darkStyle     model.ExportTheme
	showTitle     bool
	watermark     bool
	watermarkText string
	aiDeco        bool
	exportDir     string

	watermarkDebounceTimer *time.Timer
	watermarkPendingSave   bool
	thumbPrewarmW          float32
	thumbPrewarmH          float32

	aiReadyFn     func() bool
	aiCompleteFn  func(ctx context.Context, systemPrompt, userPrompt string) (string, error)
	aiCache       map[string]aiDecoCacheEntry
	aiCacheLoaded bool
	aiDecoKey     string
	aiDecoData    *model.ExportAIDeco
	aiHint        string
	aiGen         uint64
	aiDecoRev     uint64
	aiLoading     bool
	aiErr         string
	aiCancel      context.CancelFunc

	preview        *paperPreview
	previewScroll  ui.ScrollState
	lastX, lastY   float32
	interaction    atomic.Int64
	TrackPNGBuffer func([]byte)
	previewErr     string
	previewRev     uint64
	previewCancel  context.CancelFunc
	previewRunning bool

	previewDocRev uint64

	previewDay       int64
	previewLanguage  model.LanguageMode
	recentPNG        *recentPNG
	previewFontEpoch uint64
	exportDataRev    uint64
	cachedExports    map[payloadKey]cachedExportPayload
	wordCount        int
	compactPreview   bool
	sizeKey          exportSizeKey
	sizeRunning      bool
	sizeDone         chan struct{}
	sizeCancel       context.CancelFunc
	sizeLabel        string
	sizeProgress     int
	pngSave          pngSaveState
	saving           bool
	pngCursor        int

	notice        string
	savedPath     string
	copied        bool
	actionRunning bool
	actionID      uint64
	inputFocused  bool

	services ui.Services

	// Optional test hook for interactive save dialog when mygo.App is not running.
	OnSaveDialog  func(dir, suggested string, done func(string))
	PluginFormats func() []PluginFormat
}

// NewController creates a full-window export preview controller backed by dataDir.
// onRedraw may be called from a background worker.
func NewController(dataDir string, onRedraw func()) *Controller {
	c := &Controller{
		dataDir:    strings.TrimSpace(dataDir),
		onRedraw:   onRedraw,
		format:     model.ExportPNG,
		style:      model.ExportThemeMono,
		lightStyle: model.ExportThemeMono,
		darkStyle:  model.ExportThemeInk,
		showTitle:  true,
		watermark:  true,
	}
	c.loadPreferencesLocked()
	return c
}

func (c *Controller) loadPreferencesLocked() {
	if c.dataDir == "" {
		return
	}
	path := filepath.Join(c.dataDir, exportPrefsFilename)
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var p persistedPrefs
	if err := json.Unmarshal(data, &p); err != nil {
		return
	}
	if isSupportedFormat(p.Format) {
		c.format = p.Format
	}
	if p.ShowTitle != nil {
		c.showTitle = *p.ShowTitle
	}
	if p.Watermark != nil {
		c.watermark = *p.Watermark
	}
	c.watermarkText = strings.TrimSpace(p.WatermarkText)
	if p.AIDeco != nil {
		c.aiDeco = *p.AIDeco
	}
	c.monoLayout = p.MonoLayout.Normalized()
	c.lightStyle = NormalizeTheme(p.LightStyle)
	if c.lightStyle.IsDark() {
		c.lightStyle = DefaultThemeFor(false)
	}
	c.darkStyle = NormalizeTheme(p.DarkStyle)
	if !c.darkStyle.IsDark() {
		c.darkStyle = DefaultThemeFor(true)
	}
	if p.Style != "" {
		c.style = NormalizeTheme(p.Style)
	}
	if c.style.IsDark() {
		c.darkStyle = c.style
	} else {
		c.lightStyle = c.style
	}
	c.exportDir = strings.TrimSpace(p.ExportDirectory)
}

func (c *Controller) savePreferencesLocked() {
	if c.watermarkDebounceTimer != nil {
		c.watermarkDebounceTimer.Stop()
		c.watermarkDebounceTimer = nil
	}
	c.watermarkPendingSave = false
	if c.dataDir == "" {
		return
	}
	showTitle := c.showTitle
	watermark := c.watermark
	aiDeco := c.aiDeco
	p := persistedPrefs{
		MonoLayout:      c.monoLayout,
		Format:          c.format,
		Style:           c.style,
		LightStyle:      c.lightStyle,
		DarkStyle:       c.darkStyle,
		ShowTitle:       &showTitle,
		Watermark:       &watermark,
		WatermarkText:   strings.TrimSpace(c.watermarkText),
		AIDeco:          &aiDeco,
		ExportDirectory: c.exportDir,
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	if err := files.WriteFileAtomic(filepath.Join(c.dataDir, exportPrefsFilename), append(raw, '\n'), 0o600); err != nil {
		files.LogWarnf("save export preferences failed: %v", err)
	}
}

// Flush cancels any pending watermark debounce timer and synchronously saves
// modified export preferences before application exit.
func (c *Controller) Flush() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.flushWatermarkPendingLocked()
	c.mu.Unlock()
}

func (c *Controller) notifyRedraw() {
	if c.onRedraw != nil {
		c.onRedraw()
	}
}

func (c *Controller) IsOpen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.open
}

func (c *Controller) Open(title, notePath string, wholeDoc *model.Doc, selectionDoc *model.Doc) {
	c.openPreview(title, notePath, wholeDoc, selectionDoc, false)
}

// OpenWithSelection previews the selection when available, falling back to the whole note.
func (c *Controller) OpenWithSelection(title, notePath string, wholeDoc, selectionDoc *model.Doc) {
	c.openPreview(title, notePath, wholeDoc, selectionDoc, true)
}

func (c *Controller) openPreview(title, notePath string, wholeDoc, selectionDoc *model.Doc, preferSelection bool) {
	c.mu.Lock()
	c.loadPreferencesLocked()
	c.actionID++
	c.actionRunning, c.saving = false, false
	c.open = true
	c.compactPreview = false
	t := strings.TrimSpace(title)
	if t == "" && wholeDoc != nil {
		t = strings.TrimSpace(wholeDoc.Title())
	}
	if t == "" && notePath != "" {
		base := filepath.Base(notePath)
		t = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if t == "" {
		t = theme.Tr("未命名", "Untitled")
	}
	c.title = t
	c.notePath = notePath
	if wholeDoc != nil {
		c.wholeDoc = wholeDoc.Clone()
	} else {
		c.wholeDoc = nil
	}
	if selectionDoc != nil && len(selectionDoc.Blocks) > 0 {
		c.selectionDoc = selectionDoc.Clone()
	} else {
		c.selectionDoc = nil
	}
	c.useSelection = preferSelection && c.selectionDoc != nil
	c.wordCount = markdown.ExportWordCount(c.activeDocLocked())
	c.previewDocRev++
	c.preview = nil
	c.previewScroll = ui.ScrollState{}
	c.lastX, c.lastY = 0, 0
	theme.EnsureBuiltinCodeFonts()
	c.previewFontEpoch = theme.FontEpoch()
	c.notice = ""
	c.savedPath = ""
	c.copied = false
	c.aiDecoKey = ""
	c.aiDecoData = nil
	c.aiHint = ""
	c.cancelAIDecoLocked()
	c.aiErr = ""
	style := c.style
	c.ensureAIDecoLocked(false)
	c.beginExportLocked()
	c.queuePreviewLocked()
	c.mu.Unlock()
	theme.EnsureExportFontsForFamilies(markdown.ThemeWebFontFamilies(style))
	c.notifyRedraw()
}

func (c *Controller) Close() {
	c.mu.Lock()
	if !c.open {
		c.mu.Unlock()
		return
	}
	c.flushWatermarkPendingLocked()
	c.keepRecentPNGLocked()
	c.actionID++
	c.actionRunning, c.saving = false, false
	c.open = false
	c.wholeDoc, c.selectionDoc = nil, nil
	c.preview = nil
	c.exportDataRev++
	c.pngSave = pngSaveState{}
	if c.sizeCancel != nil {
		c.sizeCancel()
	}
	if c.previewCancel != nil {
		c.previewCancel()
	}
	c.cancelAIDecoLocked()
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) ActiveFormat() model.ExportFormat {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.format
}

func (c *Controller) SetFormat(f model.ExportFormat) {
	if !isSupportedFormat(f) {
		return
	}
	c.mu.Lock()
	if c.format == f {
		c.mu.Unlock()
		return
	}
	wmChanged := c.watermark && formatSupportsWatermark(f) != formatSupportsWatermark(c.format)
	imageLayoutChanged := f == model.ExportPNG || c.format == model.ExportPNG
	c.format = f
	c.pngSave = pngSaveState{}
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	if formatSupportsAIDeco(f) {
		c.ensureAIDecoLocked(false)
	} else {
		c.cancelAIDecoLocked()
	}
	if wmChanged || imageLayoutChanged || c.aiDeco {
		c.queuePreviewLocked()
	}
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) ActiveStyle() model.ExportTheme {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.style
}

func (c *Controller) SetStyle(s model.ExportTheme) {
	c.setPaper(s, "")
}

func (c *Controller) setPaper(s model.ExportTheme, layout model.MonoLayout) {
	s = NormalizeTheme(s)
	c.mu.Lock()
	if s != model.ExportThemeMono || c.format != model.ExportPNG || layout == "" {
		layout = c.monoLayout
	}
	if c.style == s && c.monoLayout.Normalized() == layout.Normalized() {
		c.mu.Unlock()
		return
	}
	c.monoLayout = layout.Normalized()
	c.style = s
	if s.IsDark() {
		c.darkStyle = s
	} else {
		c.lightStyle = s
	}
	c.invalidateExportLocked()
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	c.queuePreviewLocked()
	c.mu.Unlock()
	theme.EnsureExportFontsForFamilies(markdown.ThemeWebFontFamilies(s))
	c.notifyRedraw()
}

func (c *Controller) setDarkGroup(dark bool) {
	c.mu.Lock()
	if dark == c.style.IsDark() {
		c.mu.Unlock()
		return
	}
	next := c.lightStyle
	if dark {
		next = c.darkStyle
	}
	next = NormalizeTheme(next)
	if next.IsDark() != dark {
		next = DefaultThemeFor(dark)
	}
	c.style = next
	c.invalidateExportLocked()
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	c.queuePreviewLocked()
	c.mu.Unlock()
	theme.EnsureExportFontsForFamilies(markdown.ThemeWebFontFamilies(next))
	c.notifyRedraw()
}

func (c *Controller) UseSelection() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.useSelection
}

func (c *Controller) SetUseSelection(sel bool) {
	c.mu.Lock()
	if sel && c.selectionDoc == nil {
		c.mu.Unlock()
		return
	}
	if c.useSelection == sel {
		c.mu.Unlock()
		return
	}
	c.cancelAIDecoLocked()
	c.useSelection = sel
	c.wordCount = markdown.ExportWordCount(c.activeDocLocked())
	c.flushWatermarkPendingLocked()
	c.invalidateExportLocked()
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.aiDecoKey = ""
	c.aiDecoData = nil
	c.aiErr = ""
	c.ensureAIDecoLocked(false)
	c.queuePreviewLocked()
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) ShowTitle() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.showTitle
}

func (c *Controller) ToggleShowTitle() {
	c.mu.Lock()
	c.showTitle = !c.showTitle
	c.invalidateExportLocked()
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	c.queuePreviewLocked()
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) Watermark() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.watermark
}

func (c *Controller) ToggleWatermark() {
	c.mu.Lock()
	c.watermark = !c.watermark
	c.invalidateExportLocked()
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	c.queuePreviewLocked()
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) WatermarkText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.watermarkText
}

func (c *Controller) SetWatermarkText(text string) {
	c.mu.Lock()
	if c.watermarkText == text {
		c.mu.Unlock()
		return
	}
	c.watermarkText = text
	c.invalidateExportLocked()
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.watermarkPendingSave = true
	if c.watermarkDebounceTimer != nil {
		c.watermarkDebounceTimer.Stop()
	}
	c.watermarkDebounceTimer = time.AfterFunc(watermarkDebounceDelay, c.flushWatermarkDebounce)
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) flushWatermarkDebounce() {
	c.mu.Lock()
	if !c.watermarkPendingSave {
		c.mu.Unlock()
		return
	}
	c.watermarkPendingSave = false
	c.watermarkDebounceTimer = nil
	c.savePreferencesLocked()
	if c.open {
		c.queuePreviewLocked()
	}
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) flushWatermarkPendingLocked() {
	if c.watermarkDebounceTimer != nil {
		c.watermarkDebounceTimer.Stop()
		c.watermarkDebounceTimer = nil
	}
	if c.watermarkPendingSave {
		c.watermarkPendingSave = false
		c.savePreferencesLocked()
	}
}

func allPaperThemes() []model.ExportTheme {
	out := make([]model.ExportTheme, 0, len(lightThemes)+len(darkThemes))
	out = append(out, lightThemes...)
	out = append(out, darkThemes...)
	return out
}

func (c *Controller) prewarmThemeThumbs(w, h float32) {
	if w <= 0 || h <= 0 {
		return
	}
	c.mu.Lock()
	if c.thumbPrewarmW == w && c.thumbPrewarmH == h {
		c.mu.Unlock()
		return
	}
	c.thumbPrewarmW, c.thumbPrewarmH = w, h
	c.mu.Unlock()
	markdown.PrewarmThemeThumbs(allPaperThemes(), w, h, c.notifyRedraw)
}

func (c *Controller) AIDeco() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.aiDeco
}

func (c *Controller) ToggleAIDeco() {
	c.mu.Lock()
	if !c.isAIReadyLocked() {
		c.mu.Unlock()
		return
	}
	c.aiDeco = !c.aiDeco
	c.invalidateExportLocked()
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	if c.aiDeco {
		c.ensureAIDecoLocked(true)
	} else {
		c.cancelAIDecoLocked()
		c.aiErr = ""
	}
	c.queuePreviewLocked()
	c.mu.Unlock()
	c.notifyRedraw()
}

func (c *Controller) SavedPath() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.savedPath
}

func (c *Controller) activeDocLocked() *model.Doc {
	if c.useSelection && c.selectionDoc != nil {
		return c.selectionDoc
	}
	return c.wholeDoc
}

func (c *Controller) renderPrefsLocked() model.ExportPreferences {
	showTitle := c.showTitle
	watermark := c.watermark && formatSupportsWatermark(c.format)
	aiDeco := c.aiDeco && formatSupportsAIDeco(c.format)
	var aiData *model.ExportAIDeco
	if aiDeco && c.aiDecoData != nil {
		aiData = cloneAIDeco(c.aiDecoData)
	}
	return model.ExportPreferences{
		MonoLayout:    c.monoLayout.Normalized(),
		Format:        c.format,
		Style:         c.style,
		LightStyle:    c.lightStyle,
		DarkStyle:     c.darkStyle,
		ShowTitle:     &showTitle,
		Watermark:     &watermark,
		WatermarkText: c.watermarkText,
		AIDeco:        &aiDeco,
		IncludeMeta:   showTitle,
		Width:         int(exportPageWidth),
		Title:         c.title,
		AIDecoData:    aiData,
	}
}

// Render builds the full-window A-Export preview UI.
func (c *Controller) Render(ctx *ui.Context) {
	c.RenderWithModal(ctx, false)
}

// RenderWithModal leaves keyboard handling to the host conversion dialog.
func (c *Controller) RenderWithModal(ctx *ui.Context, modal bool) {
	c.mu.Lock()
	if !c.open {
		c.mu.Unlock()
		return
	}
	c.services = ctx.Services()
	if epoch := theme.FontEpoch(); epoch != c.previewFontEpoch {
		c.previewFontEpoch = epoch
		c.clearExportsLocked()
		c.queuePreviewLocked()
	}
	// Leave keyboard navigation and Escape to the size menu while it is open.
	c.syncSizeKeyLocked()
	resumeSave := c.pngSave.pending && c.sizeLabel != ""
	if resumeSave {
		c.pngSave.pending = false
		if c.pngSave.large {
			c.pngSave.menu = true
			c.pngCursor = 0
			resumeSave = false
		}
	}
	menuOpen := c.pngSave.menu
	inputFocused := c.inputFocused
	c.inputFocused = false
	c.mu.Unlock()
	if resumeSave {
		c.triggerSave()
	}
	if !modal && !inputFocused && !menuOpen {
		switch {
		case ctx.Shortcut(0, ui.KeyEscape):
			c.Close()
			return
		case ctx.Shortcut(ui.Cmd, ui.KeyC):
			c.triggerCopy()
		case ctx.Shortcut(ui.Cmd, ui.KeyS):
			c.triggerSave()
		case ctx.Shortcut(ui.Cmd, ui.KeyP):
			c.triggerPrint()
		}
	}

	c.mu.Lock()
	title := c.title
	format := c.format
	style := c.style
	useSelection := c.useSelection
	hasSelection := c.selectionDoc != nil
	showTitle := c.showTitle
	watermark := c.watermark
	watermarkText := c.watermarkText
	preview := c.preview
	previewErr := c.previewErr
	notice := c.notice
	savedPath := c.savedPath
	copied := c.copied
	busy := c.actionRunning || c.pngSave.pending
	compactPreview := c.compactPreview
	metrics := c.metricsLocked()
	c.mu.Unlock()

	pal := theme.Ocean()
	vpW, vpH := ctx.Size()
	if vpW <= 0 {
		vpW = 1200
	}
	sideW := float32(optionsSidebarWidth)
	if vpW < 740 {
		sideW = 272
	}
	glassShell := theme.GlassShellEnabled()
	stageW := max(0, vpW-sideW)
	stageH := max(0, vpH-theme.TitleBarHeight)
	if glassShell {
		stageW = max(0, stageW-theme.GlassShellPad)
		stageH = vpH
	}

	ctx.Key("export-view")
	rootBG := pal.Shell
	if glassShell {
		rootBG = pal.Glass(false).ShellBG
	}
	if vpW < 560+2*theme.GlassShellPad {
		rootBG = pal.Paper
	}
	root := ui.Column(ctx).Fill().Background(rootBG).TextColor(pal.Text).Label(theme.Tr("导出预览", "Export preview"))
	root.Padding(theme.GlassShellPad, 0, 0, 0)
	stageH = max(0, stageH-theme.GlassShellPad)
	bui.Probe(root, "export-view")
	if root.PressedInside() || c.lastX != c.previewScroll.X || c.lastY != c.previewScroll.Y {
		c.NoteInteraction()
		c.lastX, c.lastY = c.previewScroll.X, c.previewScroll.Y
	}

	root.Children(func() {
		if vpW < 560+2*theme.GlassShellPad {
			// The options and a legible page cannot share this width. Keep one
			// header and both scroll positions while switching panes.
			tb := bui.TitleBar(ctx)
			lead := tb.Left + theme.Space8
			if bui.MacTrafficLightClear() {
				lead = max(lead, theme.TrafficLeadingMacOS+theme.Space12)
			}
			bui.WindowTitleBarRow(ctx).DragWindow().Padding(0, tb.Right+theme.Space8, 0, lead).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
				back := bui.IconButton(ctx, icons.ArrowLeft, bui.IconButtonOptions{ID: "export-back", Tooltip: theme.Tr("返回", "Back")})
				if back.Clicked() {
					c.Close()
				}
				idx := 0
				if compactPreview {
					idx = 1
				}
				if bui.SegmentedControl(ctx, "export-pane", &idx, []bui.SegmentOption{{ID: "export-options-tab", Label: theme.Tr("选项", "Options")}, {ID: "export-preview-tab", Label: theme.Tr("预览", "Preview")}}) {
					c.mu.Lock()
					c.compactPreview = idx == 1
					c.mu.Unlock()
					ctx.Invalidate()
				}
			})
			ui.Column(ctx).FillWidth().Grow(1).MinHeight(0).Children(func() {
				if compactPreview {
					ui.Row(ctx).FillWidth().Center().Children(func() { metrics.render(ctx, pal) })
					c.renderStage(ctx, pal, preview, vpW, max(0, vpH-theme.TitleBarHeight-theme.HeightControl-compactFooterHeight), previewErr, title, metrics, false)
				} else {
					c.renderSidebar(ctx, pal, format, style, useSelection, hasSelection, showTitle, watermark, watermarkText, notice, savedPath, copied, busy, vpW, true)
				}
			})
			c.renderFooter(ctx, pal, format, notice, savedPath, copied, busy)
			return
		}
		if !glassShell {
			c.renderHeader(ctx, pal, title, metrics, vpW)
		}
		row := ui.Row(ctx).FillWidth().Grow(1).MinHeight(0)
		if glassShell {
			row.Gap(theme.GlassShellPad)
		}
		row.Children(func() {
			c.renderStage(ctx, pal, preview, stageW, stageH, previewErr, title, metrics, true)
			c.renderSidebar(ctx, pal, format, style, useSelection, hasSelection, showTitle, watermark, watermarkText, notice, savedPath, copied, busy, sideW, false)
		})
	})
}

// Keep the same paper width for all note lengths.
func previewPaperSize(innerW float32, pw, ph int) (float32, float32) {
	if pw <= 0 || ph <= 0 {
		return 0, 0
	}
	w := min(exportPageWidth, max(0, innerW-2*previewPadX))
	return w, w * float32(ph) / float32(pw)
}

func (c *Controller) renderHeader(ctx *ui.Context, pal theme.Palette, title string, metrics exportMetrics, vpW float32) {
	tb := bui.TitleBar(ctx)
	compact := vpW > 0 && vpW < 780
	showTrafficLights := bui.MacTrafficLightClear()
	leftLead := theme.Space12
	leftMinW := float32(140)
	if showTrafficLights {
		leftLead = max(theme.TrafficLeadingMacOS+theme.Space12, tb.Left+theme.Space12)
		leftMinW = 200
	} else if tb.Left > 0 {
		leftLead = max(leftLead, tb.Left+theme.Space12)
		leftMinW = max(leftMinW, leftLead+theme.ChromeBoxSize+theme.Space16)
	}
	if compact {
		leftMinW = 0
	}

	bui.WindowTitleBarRow(ctx).DragWindow().Children(func() {
		// Left: macOS clearance + divider + export-back
		ui.Row(ctx).MinWidth(leftMinW).FillHeight().Shrink(0).AlignItems(ui.Center).
			Padding(0, 8, 0, leftLead).Gap(theme.Space10).Children(func() {
			if showTrafficLights {
				bui.VDivider(ctx, theme.Space16)
			}
			backBtn := bui.IconButton(ctx, icons.ArrowLeft, bui.IconButtonOptions{
				ID:      "export-back",
				Tooltip: theme.Tr("返回", "Back"),
			})
			if backBtn.Clicked() {
				c.Close()
			}
		})

		// Center: icon + Title + 导出预览
		ui.Row(ctx).Grow(1).MinWidth(0).FillHeight().PaddingX(theme.Space8).Center().Gap(theme.Space8).Clip().DragWindow().Children(func() {
			icons.Draw(ctx, icons.Image, 18, pal.DuoIconColors(pal.TextSecondary))
			bui.FadeText(ctx, title).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text).Shrink(1).MinWidth(0)
			if !compact {
				bui.SemanticTag(ctx, bui.TagOptions{
					Label:   theme.Tr("导出预览", "Export preview"),
					Tone:    bui.TagAccent,
					Pill:    true,
					Compact: true,
				})
			}
		})

		// Right: export metrics and platform caption-button clearance
		rightPr := float32(12)
		if theme.IsMacOS() {
			rightPr = 16
		} else if tb.Right > 0 {
			rightPr = tb.Right + 8
		}
		ui.Row(ctx).MinWidth(leftMinW).FillHeight().Shrink(0).AlignItems(ui.Center).
			Justify(ui.End).Padding(0, rightPr, 0, theme.Space8).Children(func() {
			metrics.render(ctx, pal)
		})
	})
}

func (c *Controller) renderStage(ctx *ui.Context, pal theme.Palette, preview *paperPreview, viewportW, viewportH float32, previewErr string, title string, metrics exportMetrics, header bool) {
	glassShell := theme.GlassShellEnabled()
	stageBorder := glassShell && theme.GlassUsesOpaqueSurface(ctx.Preferences())
	padTop := previewPadTop
	borderPad := float32(0)
	statusMaxW := float32(520)
	if glassShell && header {
		padTop += theme.GlassTopOverlayClear
		if stageBorder {
			borderPad = 2
		}
		statusMaxW = min(statusMaxW, max(viewportW-borderPad-2*previewPadX, 0))
	}
	innerW := max(0, viewportW-borderPad)
	innerH := max(0, viewportH-borderPad)
	var drawW, drawH float32
	if preview != nil {
		drawW, drawH = previewPaperSize(innerW, preview.page.Width, preview.page.Height)
	}
	contentW := max(innerW, drawW+previewPadX*2)
	contentH := max(innerH, drawH+padTop+previewPadBottom)

	stageBG := pal.Export().StageBG
	stage := ui.Box(ctx).Grow(1).MinWidth(0).FillHeight().Background(stageBG)
	if glassShell {
		stage.Radius(theme.RadiusSlab).Clip()
		if stageBorder {
			stage.Border(1, pal.Glass(false).PaperBorder)
		}
	}
	stage.Children(func() {
		ctx.Key("export-stage")
		scroller := bui.ScrollBoth(ctx, &c.previewScroll).Fill().Label(theme.Tr("预览区", "Preview"))
		bui.Probe(scroller, "export-stage")
		scroller.Children(func() {
			inner := ui.Column(ctx).Size(contentW, contentH).Shrink(0).Center().
				Padding(padTop, previewPadX, previewPadBottom, previewPadX)
			inner.Children(func() {
				if preview != nil && drawW > 0 {
					paperWrap := bui.Elevate(
						ui.Box(ctx.Key("export-preview-card")).Size(drawW, drawH).Shrink(0).
							Transition(bui.SurfaceStageTransition()),
						theme.ElevationDialog,
					)
					paperWrap.Children(func() {
						c.drawPreview(ctx, preview, drawW, drawH, innerH)
					})
				} else if previewErr != "" {
					errBox := ui.Box(ctx.Key("export-preview-err")).MaxWidth(statusMaxW).Padding(theme.Space16, theme.Space20).
						Transition(bui.SurfaceStageTransition())
					if glassShell {
						bui.GroupCardSurface(errBox).Border(0.5, pal.Danger.Alpha(0.5))
					} else {
						errBox.Radius(theme.RadiusXL).Background(pal.Paper).Border(1, pal.Danger.Alpha(0.5))
					}
					errBox.Children(func() {
						ui.Text(ctx, previewErr).FontSize(theme.FontBody).TextColor(pal.Danger)
					})
				} else {
					loadBox := ui.Box(ctx.Key("export-preview-loading")).MaxWidth(statusMaxW).Padding(theme.Space16, theme.Space20).
						Transition(bui.SurfaceStageTransition())
					if glassShell {
						bui.GroupCardSurface(loadBox)
					} else {
						loadBox.Radius(theme.RadiusXL).Background(pal.Paper).Border(1, pal.SidebarBorder)
					}
					loadBox.Children(func() {
						ui.Text(ctx, theme.Tr("生成预览…", "Rendering preview…")).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
					})
				}
			})
		})
		if glassShell && header {
			bui.GlassTopScrollEdge(ctx, "export-stage-top-edge", stageBG)
			tb := bui.TitleBar(ctx)
			leftLead := theme.GlassShellPad
			if bui.MacTrafficLightClear() {
				leftLead = max(float32(76), tb.Left-theme.GlassShellPad+theme.Space8)
			} else if tb.Left > 0 {
				leftLead = max(theme.GlassShellPad, tb.Left-theme.GlassShellPad+theme.Space12)
			}
			caption := theme.Tr("导出预览", "Export preview")
			titleW, _ := ctx.MeasureText(0, ui.Span{Text: title, Size: theme.FontSmall, Weight: theme.WeightControl})
			captionTextW, _ := ctx.MeasureText(0, ui.Span{Text: caption, Size: theme.FontSmall, Weight: theme.WeightControl})
			captionW := captionTextW + 2*theme.Space6
			dimW := metrics.width(ctx) + 2*theme.Space12
			chromeW := leftLead + theme.GlassShellPad + theme.GlassCapsuleHeight + 2*theme.Space8 + theme.IconRow + 2*theme.Space12 + 2*theme.Space6
			showTitle := chromeW+min(titleW, theme.Space24*2)+dimW <= viewportW
			showCaption := chromeW+titleW+captionW+dimW <= viewportW
			ui.Row(ctx.Key("export-glass-bar")).Absolute().Left(leftLead).Top(theme.GlassShellPad).Right(theme.GlassShellPad).
				Height(theme.GlassCapsuleHeight).Gap(theme.Space8).AlignItems(ui.Center).ZIndex(5).DragWindow().Children(func() {
				backCap := bui.GlassCapsuleSurface(
					ui.Row(ctx.Key("export-glass-back")).Shrink(0).PaddingX(theme.Space4).AlignItems(ui.Center),
				)
				backCap.Children(func() {
					backBtn := bui.IconButton(ctx, icons.ArrowLeft, bui.IconButtonOptions{
						ID:      "export-back",
						Tooltip: theme.Tr("返回", "Back"),
						Size:    theme.GlassCapsuleBtnSize,
						Radius:  theme.RadiusPill,
					})
					if backBtn.Clicked() {
						c.Close()
					}
				})
				if showTitle {
					titleCap := bui.GlassCapsuleSurface(
						ui.Row(ctx.Key("export-glass-title")).Shrink(1).MinWidth(0).PaddingX(theme.Space12).Gap(theme.Space6).AlignItems(ui.Center).DragWindow(),
					)
					titleCap.Children(func() {
						icons.Draw(ctx, icons.Image, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
						bui.FadeText(ctx, title).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(pal.Text).Shrink(1).MinWidth(0)
						if showCaption {
							bui.SemanticTag(ctx, bui.TagOptions{
								Label:   caption,
								Tone:    bui.TagAccent,
								Pill:    true,
								Compact: true,
							})
						}
					})
				}
				ui.Box(ctx).Grow(1).MinWidth(0).FillHeight().DragWindow()
				bui.GlassCapsuleSurface(
					ui.Row(ctx.Key("export-glass-metrics")).Shrink(0).PaddingX(theme.Space12).AlignItems(ui.Center),
				).Children(func() { metrics.render(ctx, pal) })
			})
		}
	})
}

func (c *Controller) renderSidebar(
	ctx *ui.Context,
	pal theme.Palette,
	format model.ExportFormat,
	style model.ExportTheme,
	useSelection bool,
	hasSelection bool,
	showTitle bool,
	watermark bool,
	watermarkText string,
	notice string,
	savedPath string,
	copied bool,
	busy bool,
	sideW float32,
	compact bool,
) {
	glassShell := theme.GlassShellEnabled()
	sidebar := ui.Column(ctx.Key("export-sidebar")).Width(sideW).Shrink(0).FillHeight().
		Transition(bui.DockedPanelTransition(true))
	if !compact && glassShell {
		bui.GlassSlabSurface(sidebar, false)
		if !theme.IsMacOS() && bui.TitleBar(ctx).Right > 0 {
			sidebar.Padding(theme.GlassTopOverlayClear, 0, 0, 0)
		}
	} else if !compact {
		sidebar.Background(pal.Paper).BorderWidth(0, 0, 0, 1).BorderColor(pal.SidebarBorder)
	}
	sidebar.Children(func() {
		ctx.Key("export-options")
		scrollBody := bui.Scroll(ctx).FillWidth().Grow(1).MinHeight(0).Label(theme.Tr("导出选项", "Export options"))
		bui.Probe(scrollBody, "export-options")
		scrollBody.Children(func() {
			colGap := float32(18)
			if glassShell {
				colGap = theme.GlassGroupGap
			}
			ui.Column(ctx).FillWidth().Padding(theme.Space16).Gap(colGap).Children(func() {
				ui.Column(ctx.Key("export-target")).FillWidth().Gap(theme.Space8).Children(func() {
					if hasSelection {
						scopeIdx := 0
						if useSelection {
							scopeIdx = 1
						}
						if picked, changed := renderExportSegmented(ctx, "export-scope", theme.Tr("范围", "Scope"), scopeIdx, []segChoice{
							{ID: "export-scope-whole", Label: theme.Tr("全文", "Full note"), Enabled: true},
							{ID: "export-scope-selection", Label: theme.Tr("选区", "Selection"), Enabled: true},
						}); changed {
							c.SetUseSelection(picked == 1)
						}

					} else {
						ui.Text(ctx, theme.Tr("全文", "Full note")).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
					}
					c.renderFormatBar(ctx, format)
					c.renderPluginFormats(ctx, busy)
				})
				renderOptionSection(ctx, pal, theme.Tr("主题", "Theme"), func() {
					ui.Column(ctx).FillWidth().Gap(theme.Space8).Children(func() {
						darkIdx := 0
						if style.IsDark() {
							darkIdx = 1
						}
						if picked, changed := renderExportSegmented(ctx, "export-appearance", "", darkIdx, []segChoice{
							{ID: "export-appearance-light", Label: theme.Tr("浅色", "Light"), Badge: strconv.Itoa(len(lightThemes)), Enabled: true},
							{ID: "export-appearance-dark", Label: theme.Tr("深色", "Dark"), Badge: strconv.Itoa(len(darkThemes)), Enabled: true},
						}); changed {
							c.setDarkGroup(picked == 1)
						}
						c.renderStyleGrid(ctx, pal, style, format)
					})
				})

				renderOptionSection(ctx, pal, theme.Tr("版面", "Layout"), func() {
					elems := ui.Column(ctx).FillWidth()
					if !glassShell {
						elems.Padding(theme.Space2, theme.Space12).Radius(theme.RadiusXL).Background(pal.Shell).Border(1, pal.Hairline)
					}
					elems.Children(func() {
						stVal := showTitle
						if renderSwitchRow(ctx, pal, "export-title-toggle", theme.Tr("标题", "Title"), &stVal) {
							c.ToggleShowTitle()
						}
						if formatSupportsWatermark(format) {
							ui.Column(ctx.Key("export-elem-watermark")).FillWidth().Children(func() {
								bui.Divider(ctx)
								wmVal := watermark
								if renderSwitchRow(ctx, pal, "export-watermark", theme.Tr("页脚水印", "Footer watermark"), &wmVal) {
									c.ToggleWatermark()
								}
								if watermark {
									c.renderWatermarkInput(ctx, watermarkText)
								}
							})
						}
						if formatSupportsAIDeco(format) {
							ui.Column(ctx.Key("export-elem-ai-deco")).FillWidth().Children(func() {
								c.mu.Lock()
								aiDeco := c.aiDeco
								aiReady := c.isAIReadyLocked()
								aiLoading := c.aiLoading
								aiErr := c.aiErr
								aiHint := c.aiHint
								aiHasData := c.aiDecoData != nil
								c.mu.Unlock()
								bui.Divider(ctx)
								aiVal := aiDeco && aiReady
								if renderSwitchRowDisabled(ctx, pal, "export-ai-deco", theme.Tr("AI 点缀", "AI accents"), &aiVal, !aiReady) {
									c.ToggleAIDeco()
								}
								if !aiReady {
									ui.Box(ctx.Key("export-ai-unready")).FillWidth().Padding(0, 0, theme.Space8, 0).Children(func() {
										ui.Text(ctx, theme.Tr("先在设置中启用 AI", "Set up AI in Settings")).
											FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
									})
								} else if aiDeco {
									c.renderAIDecoPrompt(ctx, pal, aiLoading, aiHasData, aiErr, aiHint)
								}
							})
						}
					})
				})
			})
		})

		if !compact {
			c.renderFooter(ctx, pal, format, notice, savedPath, copied, busy)
		}

	})
}

// A single action area survives compact pane changes, including the size menu.
func (c *Controller) renderFooter(ctx *ui.Context, pal theme.Palette, format model.ExportFormat, notice, savedPath string, copied, busy bool) {
	glassShell := theme.GlassShellEnabled()
	// Pinned Footer
	footer := ui.Column(ctx).FillWidth().Shrink(0).Padding(theme.Space12, theme.Space16).Gap(theme.Space10).
		BorderWidth(1, 0, 0, 0)
	if glassShell {
		footer.BorderWidth(0.5, 0, 0, 0).BorderColor(pal.Glass(false).SlabBorder)
	} else {
		footer.Background(pal.Paper).BorderColor(pal.Hairline)
	}
	footer.Children(func() {
		if notice != "" {
			noticeRow := ui.Row(ctx.Key("export-footer-notice")).FillWidth().Padding(theme.Space8, theme.Space12).Gap(theme.Space8).AlignItems(ui.Center)
			if glassShell {
				bui.GroupCardSurface(noticeRow.Column().AlignItems(ui.Start))
			} else {
				noticeRow.Radius(theme.RadiusMD).Background(pal.Selected).Border(1, ui.Transparent)
			}
			noticeRow.Children(func() {
				msg := ui.Text(ctx, notice).FontSize(theme.FontBody).TextColor(pal.Text).MinWidth(0)
				if glassShell {
					msg.FillWidth().MaxLines(2)
				} else {
					msg.Grow(1).SingleLine().Ellipsis("…")
				}
				if savedPath != "" {
					rev := bui.ActionButtonWithOptions(ctx, bui.ActionButtonOptions{
						ID: "export-reveal", Label: revealLabel(), Style: bui.ButtonLink,
						Height: theme.HeightCompact, PaddingX: theme.Space4,
					})
					if rev.Clicked() {
						c.revealSaved()
					}
				}
			})
		}

		ui.Column(ctx.Key("export-footer-actions")).FillWidth().Gap(theme.Space8).Children(func() {
			c.renderSaveButton(ctx, pal, format, busy)
			ui.Row(ctx).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
				copyIcon := icons.Copy
				copyLbl := theme.Tr("复制", "Copy")
				if copied {
					copyIcon = icons.Check
					copyLbl = theme.Tr("已复制", "Copied")
				}
				copyBtn := renderFooterButton(ctx, pal, "export-copy", copyLbl, copyIcon, false, busy)
				if copyBtn.Clicked() {
					c.triggerCopy()
				}

				printBtn := renderFooterButton(ctx, pal, "export-print", theme.Tr("打印", "Print"), "", false, busy)

				if printBtn.Clicked() {
					c.triggerPrint()
				}
			})
		})
	})
}

func renderOptionSection(ctx *ui.Context, pal theme.Palette, title string, content func()) {
	ui.Column(ctx).FillWidth().Gap(theme.Space8).Children(func() {
		ui.Text(ctx, title).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).FontWeight(theme.WeightControl).TextColor(pal.TextSecondary).SingleLine()
		content()
	})
}

type segChoice struct {
	ID      string
	Label   string
	Badge   string
	Enabled bool
}

func renderExportSegmented(ctx *ui.Context, id, label string, active int, items []segChoice) (int, bool) {
	cur := active
	opts := make([]bui.SegmentOption, len(items))
	for i, it := range items {
		opts[i] = bui.SegmentOption{
			ID:       it.ID,
			Label:    it.Label,
			Badge:    it.Badge,
			Disabled: !it.Enabled,
		}
	}
	segmentOpts := bui.SegmentedControlOptions{
		AccessibilityLabel: label,
		FillWidth:          true,
		TrackHeight:        38,
	}
	changed := bui.SegmentedControlWithOptions(ctx, id, &cur, opts, segmentOpts)
	return cur, changed
}

func (c *Controller) renderFormatBar(ctx *ui.Context, current model.ExportFormat) {
	formats := []struct {
		fmt   model.ExportFormat
		label string
	}{
		{model.ExportPNG, "PNG"},
		{model.ExportPDF, "PDF"},
		{model.ExportDOCX, "Word"},
		{model.ExportMarkdown, "MD"},
		{model.ExportHTML, "HTML"},
	}
	activeIdx := 0
	items := make([]segChoice, len(formats))
	for i, f := range formats {
		if f.fmt == current {
			activeIdx = i
		}
		items[i] = segChoice{
			ID:      "export-fmt-" + string(f.fmt),
			Label:   f.label,
			Enabled: true,
		}
	}
	if cur, changed := renderExportSegmented(ctx, "export-format", theme.Tr("格式", "Format"), activeIdx, items); changed && cur >= 0 && cur < len(formats) {
		c.SetFormat(formats[cur].fmt)
	}
}

func (c *Controller) renderMonoChoices(ctx *ui.Context, pal theme.Palette, active bool) {
	c.mu.Lock()
	current := c.monoLayout.Normalized()
	c.mu.Unlock()
	name := ThemeLabel(model.ExportThemeMono)
	ui.Column(ctx.Key("export-mono")).FillWidth().Gap(theme.Space4).Children(func() {
		ui.Row(ctx).FillWidth().AlignItems(ui.Center).PaddingX(theme.Space4).Children(func() {
			ui.Text(ctx, name).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(pal.Text).Grow(1).MinWidth(0)
			if active {
				icons.DrawAnimated(ctx.Key("mono-check"), icons.Check, theme.IconInline, pal.MinimalIconColors(pal.Text), false)
			}
		})
		ui.Row(ctx).FillWidth().Gap(theme.Space4).Children(func() {
			for _, layout := range []model.MonoLayout{model.MonoA, model.MonoB, model.MonoC} {
				selected := active && current == layout
				id := "export-style-mono-" + string(layout)
				btn := ui.ButtonBase(ctx.Key(id)).Column().Width(0).Grow(1).MinWidth(0).AlignItems(ui.Center).
					Padding(theme.Space4).Gap(theme.Space4).Radius(theme.RadiusMD).Cursor(ui.CursorPointer).
					Role(ui.RoleRadio).AccessSelected(selected).Label(name + " " + string(layout))
				bui.ChoiceRowSurface(btn, selected, btn.Hovered(), btn.Pressed(), false)
				btn.Children(func() {
					ui.Box(ctx.Key("thumb")).FillWidth().Height(theme.ExportThemeThumbHeight).Draw(func(p *ui.Painter, r ui.Rect) {
						markdown.PaintMonoThumb(p, r, layout, theme.RadiusSM)

					})
					fg, bg := pal.TextSecondary, ui.Transparent
					if selected {
						fg, bg = pal.Paper, pal.Text
					}
					ui.Box(ctx).PaddingX(theme.Space8).Radius(theme.RadiusLG).Background(bg).Children(func() {
						ui.Text(ctx, string(layout)).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(fg)
					})
				})
				bui.Probe(btn, id)
				if btn.Clicked() {
					c.setPaper(model.ExportThemeMono, layout)
				}
			}
		})
	})
}

func (c *Controller) renderStyleGrid(ctx *ui.Context, pal theme.Palette, current model.ExportTheme, format model.ExportFormat) {
	items := ThemeGroup(current.IsDark())
	ui.Column(ctx).FillWidth().Gap(theme.Space8).Children(func() {
		if format == model.ExportPNG && len(items) > 0 && items[0] == model.ExportThemeMono {
			c.renderMonoChoices(ctx, pal, current == model.ExportThemeMono)
			items = items[1:]
		}
		for row := 0; row < len(items); row += 2 {
			ui.Row(ctx).FillWidth().Gap(theme.Space8).Children(func() {
				for col := 0; col < 2 && row+col < len(items); col++ {
					st := items[row+col]
					if c.renderSwatchCard(ctx, pal, st, st == current) {
						c.SetStyle(st)
					}
				}
			})
		}
	})
}

type exportThemeSelectionMatch struct{ ctrl *Controller }

func renderExportThemeSelectionPill(ctx *ui.Context, match any) ui.Element {
	g := theme.Ocean().Glass(false)
	return ui.Box(ctx.Key("selection-pill")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Radius(theme.RadiusMenuG).Background(g.ListSelectedBG).Border(theme.GlassBorderWidth, g.ListSelectedBorder).
		IgnoreInput(true).ZIndex(-1).Transition(bui.SelectionPillTransition(match))
}

func (c *Controller) renderSwatchCard(ctx *ui.Context, pal theme.Palette, st model.ExportTheme, selected bool) bool {
	themeName := ThemeLabel(st)
	glassShell := theme.GlassShellEnabled()
	id := "export-style-" + string(st)
	ctx.Key(id)
	btn := ui.ButtonBase(ctx).Column().Grow(1).MinWidth(0).
		Padding(theme.Space6).Gap(theme.Space6).
		Radius(theme.RadiusLG).Cursor(ui.CursorPointer).
		Role(ui.RoleRadio).AccessSelected(selected).Label(themeName)
	if glassShell {
		btn.Width(0).MinHeight(theme.ExportThemeTileHeight)
	} else {
		btn.Height(theme.ExportThemeTileHeight)
	}

	hovered := btn.Hovered()
	pressed := btn.Pressed()
	bg, bd := ui.Transparent, ui.Transparent
	fg := pal.TextSecondary
	if selected {
		bg, bd = pal.Selected, pal.SelectedBorder
		fg = pal.Text
	} else if pressed {
		bg = pal.Selected
		fg = pal.Text
	} else if hovered {
		bg = pal.Hover
		fg = pal.Text
	}
	slidePill := glassShell && selected && bui.SlidesSelection(ctx)
	thumbRadius := theme.RadiusSM
	if glassShell {
		thumbRadius = theme.RadiusMD
		if slidePill {
			btn.Radius(theme.RadiusMenuG)
		} else if selected {
			bui.GlassListSelectedSurface(btn).Radius(theme.RadiusMenuG)
		} else {
			bui.ListRowSurface(btn, false, hovered || pressed)
		}
	} else {
		bui.AnimateSurfaceColors(btn, bg, bd, true)
	}
	bui.TactileCard(btn, hovered, pressed, selected, false)

	btn.Children(func() {
		ui.Box(ctx.Key("swatch-thumb")).FillWidth().Height(theme.ExportThemeThumbHeight).Shrink(0).
			Radius(thumbRadius).
			Draw(func(p *ui.Painter, r ui.Rect) {
				c.prewarmThemeThumbs(r.W, r.H)
				markdown.PaintThemeThumb(p, r, st, thumbRadius)

			})
		ui.Row(ctx.Key("swatch-footer")).FillWidth().PaddingX(theme.Space4).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space4).Children(func() {
			label := ui.Text(ctx.Key("swatch-label"), themeName).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(fg).Grow(1).MinWidth(0)
			if glassShell {
				label.FixedLineHeight(theme.LineSmall).MaxLines(2)
			} else {
				label.SingleLine().Ellipsis("…")
			}
			if selected {
				icons.DrawAnimated(ctx.Key("swatch-check"), icons.Check, theme.IconInline, pal.MinimalIconColors(pal.Text), hovered || pressed)
			}
		})
		if slidePill {
			renderExportThemeSelectionPill(ctx, exportThemeSelectionMatch{ctrl: c})
		}
	})
	bui.Probe(btn, id)
	return btn.Clicked()
}

func renderSwitchRow(ctx *ui.Context, pal theme.Palette, id, label string, value *bool) bool {
	return renderSwitchRowDisabled(ctx, pal, id, label, value, false)
}

func renderSwitchRowDisabled(ctx *ui.Context, pal theme.Palette, id, label string, value *bool, disabled bool) bool {
	var changed bool
	ui.Row(ctx.Key("export-row-" + id)).FillWidth().Height(40).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		col := pal.Text
		if disabled {
			col = pal.TextSecondary
		}
		ui.Text(ctx, label).FontSize(theme.FontBody).TextColor(col).SingleLine()
		changed = bui.TogglePill(ctx, id, label, value, disabled)
	})
	return changed
}

func (c *Controller) renderWatermarkInput(ctx *ui.Context, text string) {
	next := text
	focused := false
	ui.Box(ctx).FillWidth().Padding(0, 0, theme.Space10, 0).Children(func() {
		frame, in := bui.TextInput(ctx, &next, bui.TextInputOptions{
			ID:          "export-watermark-text",
			Placeholder: "cooool.top",
		})
		frame.FillWidth()
		focused = in.Focused()
	})
	if focused {
		c.mu.Lock()
		c.inputFocused = true
		c.mu.Unlock()
	}
	if next != text {
		c.SetWatermarkText(next)
	}
}

func (c *Controller) renderAIDecoPrompt(ctx *ui.Context, pal theme.Palette, loading, hasData bool, errMsg string, hint string) {
	next := hint
	regen := false
	focused := false
	placeholder := theme.Tr("生成要求（可选）", "Optional instructions")
	btnLabel := theme.Tr("生成", "Generate")
	if hasData {
		placeholder = theme.Tr("修改要求（可选）", "Optional changes")
		btnLabel = theme.Tr("重新生成", "Regenerate")
	}
	ui.Column(ctx).FillWidth().Padding(0, 0, theme.Space10, 0).Gap(theme.Space8).Children(func() {
		ui.Row(ctx).FillWidth().Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
			frame, in := bui.TextInput(ctx, &next, bui.TextInputOptions{
				ID:          "export-ai-hint",
				Placeholder: placeholder,
			})
			frame.Grow(1).MinWidth(0)
			focused = in.Focused()
			if in.Submitted() && !loading {
				regen = true
			}
			z := float32(0)
			btn := bui.ActionButtonWithOptions(ctx, bui.ActionButtonOptions{
				ID:               "export-ai-regen",
				Label:            btnLabel,
				Style:            bui.ButtonSecondary,
				Loading:          loading,
				Disabled:         loading,
				Height:           theme.InputHeight,
				Pill:             true,
				Shrink:           &z,
				SecondaryShellBG: true,
			})
			if btn.Clicked() && !loading {
				regen = true
			}
		})
		if loading {
			ui.Text(ctx, theme.Tr("生成中…", "Generating…")).
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.Accent).SingleLine()
		} else if errMsg != "" {
			ui.Text(ctx, errMsg).
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
		}
	})
	if focused {
		c.mu.Lock()
		c.inputFocused = true
		c.mu.Unlock()
	}
	if next != hint || regen {
		c.mu.Lock()
		c.aiHint = next
		if regen {
			c.regenerateAIDecoLocked()
		}
		c.mu.Unlock()
		c.notifyRedraw()
	}
}

func renderFooterButton(ctx *ui.Context, pal theme.Palette, id, label string, glyph icons.Icon, primary, disabled bool) ui.Element {
	style := bui.ButtonSecondary
	if primary {
		style = bui.ButtonPrimary
	}
	var leading *icons.Icon
	if glyph != "" {
		g := glyph
		leading = &g
	}
	padX := theme.Space16
	if theme.GlassShellEnabled() {
		padX = theme.Space12
	}
	return bui.ActionButtonWithOptions(ctx, bui.ActionButtonOptions{
		ID:               id,
		Label:            label,
		Leading:          leading,
		Style:            style,
		Disabled:         disabled,
		Height:           38,
		PaddingX:         padX,
		Grow:             1,
		SecondaryShellBG: true,
	})
}

func isSupportedFormat(f model.ExportFormat) bool {
	switch f {
	case model.ExportPNG, model.ExportPDF, model.ExportDOCX, model.ExportMarkdown, model.ExportHTML, model.ExportZIP:
		return true
	default:
		return false
	}
}

func formatSupportsWatermark(f model.ExportFormat) bool {
	return f != model.ExportMarkdown && f != model.ExportZIP
}

func formatSupportsAIDeco(f model.ExportFormat) bool {
	return f == model.ExportPNG || f == model.ExportHTML
}

func exportExtension(f model.ExportFormat) string {
	switch f {
	case model.ExportPNG:
		return "png"
	case model.ExportPDF:
		return "pdf"
	case model.ExportDOCX:
		return "docx"
	case model.ExportHTML:
		return "html"
	case model.ExportZIP:
		return "zip"
	default:
		return "md"
	}
}

func saveButtonLabel(f model.ExportFormat) string {
	switch f {
	case model.ExportPNG:
		return theme.Tr("保存 PNG", "Save PNG")
	case model.ExportPDF:
		return theme.Tr("保存 PDF", "Save PDF")
	case model.ExportDOCX:
		return theme.Tr("保存 Word", "Save Word")
	case model.ExportHTML:
		return theme.Tr("保存 HTML", "Save HTML")
	case model.ExportZIP:
		return theme.Tr("保存 ZIP", "Save ZIP")
	default:
		return theme.Tr("保存 Markdown", "Save Markdown")
	}
}

func revealLabel() string {
	if theme.IsMacOS() {
		return theme.Tr("在访达中显示", "Reveal in Finder")
	}
	return theme.Tr("在文件管理器中显示", "Show in File Manager")
}

type exportSizeKey struct {
	rev, epoch uint64
	format     model.ExportFormat
}

type exportMetrics struct {
	words, reading, size string
	png                  bool
}

func (c *Controller) currentSizeKeyLocked() exportSizeKey {
	return exportSizeKey{c.exportDataRev, c.previewFontEpoch, c.format}
}

// Explicit changes to the document or export options cancel any pending save.
// A background font or decoration refresh only restarts sizing.
func (c *Controller) invalidateExportLocked() {
	c.exportDataRev++
	c.clearExportsLocked()
	c.pngSave = pngSaveState{}
}

func (c *Controller) syncSizeKeyLocked() {
	key := c.currentSizeKeyLocked()
	if key != c.sizeKey {
		if c.sizeCancel != nil {
			c.sizeCancel()
		}
		c.sizeKey, c.sizeLabel, c.sizeProgress = key, "", 0
		c.pngSave = pngSaveState{pending: c.pngSave.pending}
	}
}

func (c *Controller) metricsLocked() exportMetrics {
	c.syncSizeKeyLocked()
	key := c.sizeKey
	// The encoder and live preview share the immutable layout.
	needSmall := c.pngSave.originalBytes > 0 && c.pngSave.smallLabel == "" && !c.pngSave.smallFailed
	if (c.sizeLabel == "" || needSmall) && !c.sizeRunning && !c.watermarkPendingSave && !c.actionRunning && c.activeDocLocked() != nil &&
		(!c.previewRunning || c.format == model.ExportPNG && c.currentPNGPageLocked() != nil) {
		c.sizeRunning = true
		if c.format == model.ExportPNG {
			go c.measureExportSize(key)
		} else {
			time.AfterFunc(350*time.Millisecond, func() { c.measureExportSize(key) })
		}
	}
	words := fmt.Sprintf(theme.Tr("%s 字", "%s words"), fmtInt(c.wordCount))
	if c.wordCount == 1 {
		words = theme.Tr("1 字", "1 word")
	}
	minutes := (c.wordCount + 239) / 240
	size := c.sizeLabel
	if c.pngSave.small {
		size = c.pngSave.smallLabel
	}
	if size == "" {
		size = theme.Tr("计算中…", "Sizing…")
		if c.format == model.ExportPNG {
			digits := strconv.Itoa(c.sizeProgress)
			if c.sizeProgress < 10 {
				digits = "\u2007" + digits
			}
			size = theme.Tr("生成中 ", "Rendering ") + digits + "%"
		}
	}
	return exportMetrics{words, fmt.Sprintf(theme.Tr("约 %d 分钟", "~%d min"), minutes), size, c.format == model.ExportPNG}
}

var interactionClock = time.Now()

// NoteInteraction is safe in native move/resize callbacks, including while
// the window is in a nested event loop. Never wait on controller state.
func (c *Controller) NoteInteraction() {
	c.interaction.Store(int64(time.Since(interactionClock) + 120*time.Millisecond))
}

func (c *Controller) interactionRemaining() time.Duration {
	return time.Duration(c.interaction.Load()) - time.Since(interactionClock)
}

// Let one ordered strip through every 300 ms even during a long drag.
func (c *Controller) waitForInteraction(ctx context.Context) error {
	left := c.interactionRemaining()
	if left <= 0 {
		return ctx.Err()
	}
	deadline := time.Now().Add(300 * time.Millisecond)
	timer := time.NewTimer(left)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			left = min(c.interactionRemaining(), time.Until(deadline))
			if left <= 0 {
				return ctx.Err()
			}
			timer.Reset(left)
		}
	}
}

func (c *Controller) measureBytes(ctx context.Context, req exportRequest) (int, error) {
	if req.format != model.ExportPNG || !hasExportMedia(req.doc) {
		data, err := c.exportBytesContext(ctx, req, req.format)
		return len(data), err
	}
	// Measure the visible snapshot without retaining a second copy of its
	// media or a full PNG. Save and Copy still resolve media afresh.
	c.mu.Lock()
	page := c.currentPNGPageLocked()
	current := c.exportDataRev == req.exportDataRev && c.previewFontEpoch == theme.FontEpoch()
	c.mu.Unlock()
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if !current {
		page = nil
	}
	if page == nil {
		var err error
		page, err = markdown.NewExportRaster(ctx, req.doc, req.notePath, req.prefs)
		if err != nil {
			return 0, err
		}
	}
	var n int
	_, err := page.EncodePNG(ctx, req.smallPNG, markdown.PNGOptions{
		Progress: req.progress, BeforeBand: c.waitForInteraction, CountOnly: &n,
	})
	return n, err
}

// Only one background encode may run at a time. Discard stale results and
// let the next redraw schedule the latest options after rapid edits.
func (c *Controller) measureExportSize(key exportSizeKey) {
	c.mu.Lock()
	defer func() {
		c.sizeRunning = false
		c.sizeCancel = nil
		if c.sizeDone != nil {
			close(c.sizeDone)
			c.sizeDone = nil
		}
		c.mu.Unlock()
		c.notifyRedraw()
	}()
	current := func() bool { return c.open && key == c.sizeKey && key == c.currentSizeKeyLocked() }
	if !current() || c.actionRunning {
		return
	}
	req := c.requestLocked()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.sizeCancel = cancel
	c.sizeDone = make(chan struct{})
	n := c.pngSave.originalBytes
	if n == 0 {
		if req.format == model.ExportPNG {
			lastRedraw := time.Now()
			req.progress = func(percent int) {
				c.mu.Lock()
				if !current() || ctx.Err() != nil || percent <= c.sizeProgress {
					c.mu.Unlock()
					return
				}
				c.sizeProgress = percent
				c.mu.Unlock()
				if c.interactionRemaining() > 0 || time.Since(lastRedraw) < 100*time.Millisecond {
					return
				}
				lastRedraw = time.Now()
				c.notifyRedraw()
			}
		}
		c.mu.Unlock()
		var err error
		n, err = c.measureBytes(ctx, req)
		c.mu.Lock()
		if !current() || ctx.Err() != nil {
			return
		}
		if err != nil {
			c.sizeLabel = "—"
			return
		}
		c.sizeLabel = exportSizeLabel(req.format, n)
		if req.format != model.ExportPNG || n <= largePNGBytes {
			return
		}

		// Publish the original size before working on the optional small PNG.
		c.pngSave.large = true
		c.pngSave.originalBytes = n
		if c.actionRunning {
			return
		}
		c.mu.Unlock()
		c.notifyRedraw()
	} else {
		c.mu.Unlock()
	}
	req.progress = nil
	req.smallPNG = true
	small, err := c.measureBytes(ctx, req)
	c.mu.Lock()
	if !current() || ctx.Err() != nil {
		return
	}
	if err != nil || small >= n {
		c.pngSave.smallFailed = true
		return
	}
	c.pngSave.smallLabel = exportSizeLabel(req.format, small)
}

// Reserve the same slot for every percentage and the final file size.
// The glass header also uses this width to decide whether the title fits.
func (m exportMetrics) sizeWidth(ctx *ui.Context) float32 {
	measure := func(label string) float32 {
		w, _ := ctx.MeasureText(0, ui.Span{Text: label, Size: theme.FontSmall, Weight: theme.WeightControl})
		return w
	}
	if !m.png {
		return measure(m.size)
	}
	return max(measure(theme.Tr("生成中 100%", "Rendering 100%")), measure("8888.8 MB"))
}

func (m exportMetrics) width(ctx *ui.Context) float32 {
	w := float32(4*theme.Space6 + 2*theme.Space8)
	for _, label := range []string{m.words, m.reading} {
		tw, _ := ctx.MeasureText(0, ui.Span{Text: label, Size: theme.FontSmall, Weight: theme.WeightControl})
		w += tw
	}
	return w + m.sizeWidth(ctx)
}

func (m exportMetrics) render(ctx *ui.Context, pal theme.Palette) {
	ui.Row(ctx).Gap(theme.Space8).AlignItems(ui.Center).Children(func() {
		bui.SemanticTag(ctx, bui.TagOptions{Label: m.words, Tone: bui.TagNeutral, Compact: true, Pill: true})
		ui.Text(ctx, m.reading).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
		bui.SemanticTag(ctx, bui.TagOptions{Tone: bui.TagNeutral, Compact: true, Pill: true, Leading: func(fg ui.Color) {
			ui.Text(ctx, m.size).Width(m.sizeWidth(ctx)).TextAlign(ui.Center).
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).FontWeight(theme.WeightControl).
				FontFeatures(append(theme.UIFontFeatures(), "tnum")...).TextColor(fg).SingleLine()
		}})
	})
}

func fmtInt(n int) string {
	if n < 0 {
		n = 0
	}
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

func suggestedExportFilename(title string, format model.ExportFormat) string {
	var clean strings.Builder
	for _, ch := range title {
		if ch < 0x20 || strings.ContainsRune(`/\:*?"<>|`, ch) {
			clean.WriteByte('-')
		} else {
			clean.WriteRune(ch)
		}
	}
	stem := strings.Trim(clean.String(), " \t\r\n.")
	if len(stem) > 180 {
		b := make([]byte, 0, 180)
		for _, ch := range stem {
			s := string(ch)
			if len(b)+len(s) > 180 {
				break
			}
			b = append(b, s...)
		}
		stem = strings.TrimRight(string(b), " \t\r\n.")
	}
	if stem == "" {
		stem = theme.Tr("未命名", "Untitled")
	}
	base := strings.ToUpper(strings.TrimSpace(strings.SplitN(stem, ".", 2)[0]))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CLOCK$":
		stem = "_" + stem
	default:
		if (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && len(base) == 4 && base[3] >= '1' && base[3] <= '9' {
			stem = "_" + stem
		}
	}
	return stem + "." + exportExtension(format)
}
