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
	"time"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/markdown"
	"block/internal/model"
	"block/internal/theme"
	internalui "block/internal/ui"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	exportPrefsFilename    = "export-preferences.json"
	optionsSidebarWidth    = float32(320)
	previewPadX            = float32(32)
	previewPadTop          = float32(36)
	previewPadBottom       = float32(36)
	minFitScale            = float32(0.45)
	exportPageWidth        = float32(816)
	exportRasterScale      = float32(markdown.ExportScale)
	watermarkDebounceDelay = 220 * time.Millisecond
)

type persistedPrefs struct {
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

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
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

	previewBitmap  *ui.Bitmap
	previewW       int
	previewH       int
	previewErr     string
	previewRev     uint64
	previewCancel  context.CancelFunc
	previewRunning bool

	previewCache  []previewCacheEntry
	previewDocRev uint64

	previewFontEpoch uint64
	exportDataRev    uint64
	cachedExports    map[model.ExportFormat]cachedExportPayload

	notice        string
	savedPath     string
	copied        bool
	actionRunning bool
	inputFocused  bool

	services internalui.Services

	// Optional test hook for interactive save dialog when mygo.App is not running.
	OnSaveDialog func(dir, suggested string, done func(string))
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
	_ = files.WriteFileAtomic(filepath.Join(c.dataDir, exportPrefsFilename), append(raw, '\n'), 0o600)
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

func (c *Controller) PreviewReady() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.previewRunning && (c.previewBitmap != nil || c.previewErr != "")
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
	c.open = true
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
	c.previewDocRev++
	c.previewCache = nil
	c.previewBitmap, c.previewW, c.previewH = nil, 0, 0
	theme.EnsureBuiltinCodeFonts()
	c.previewFontEpoch = theme.FontEpoch()
	c.exportDataRev++
	clear(c.cachedExports)
	c.notice = ""
	c.savedPath = ""
	c.copied = false
	c.aiDecoKey = ""
	c.aiDecoData = nil
	c.aiHint = ""
	c.aiLoading = false
	c.aiErr = ""
	if c.aiCancel != nil {
		c.aiCancel()
		c.aiCancel = nil
	}
	style := c.style
	c.ensureAIDecoLocked()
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
	c.open = false
	c.wholeDoc, c.selectionDoc = nil, nil
	c.previewBitmap = nil
	c.previewCache = nil
	c.exportDataRev++
	c.cachedExports = nil
	if c.previewCancel != nil {
		c.previewCancel()
	}
	if c.aiCancel != nil {
		c.aiCancel()
		c.aiCancel = nil
	}
	c.aiLoading = false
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
	densityChanged := false
	if f == model.ExportPNG || c.format == model.ExportPNG {
		if c.previewBitmap == nil || c.previewW <= 0 || c.previewH <= 0 {
			densityChanged = true
		} else if f == model.ExportPNG {
			const maxSide = 32768
			const maxPixels = int64(32 * 1024 * 1024)
			densityChanged = c.previewW > maxSide || c.previewH > maxSide || int64(c.previewW)*int64(c.previewH) > maxPixels
		} else {
			fullW := int(exportPageWidth * exportRasterScale)
			densityChanged = c.previewW < fullW-1
		}
	}
	c.format = f
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	if formatSupportsAIDeco(f) {
		c.ensureAIDecoLocked()
	}
	if wmChanged || densityChanged || c.aiDeco {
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
	s = NormalizeTheme(s)
	c.mu.Lock()
	if c.style == s {
		c.mu.Unlock()
		return
	}
	c.style = s
	if s.IsDark() {
		c.darkStyle = s
	} else {
		c.lightStyle = s
	}
	c.exportDataRev++
	clear(c.cachedExports)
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
	c.exportDataRev++
	clear(c.cachedExports)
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
	c.useSelection = sel
	c.flushWatermarkPendingLocked()
	c.exportDataRev++
	clear(c.cachedExports)
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.aiDecoKey = ""
	c.aiDecoData = nil
	c.aiErr = ""
	c.ensureAIDecoLocked()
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
	c.exportDataRev++
	clear(c.cachedExports)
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
	c.exportDataRev++
	clear(c.cachedExports)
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
	c.exportDataRev++
	clear(c.cachedExports)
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
	c.exportDataRev++
	clear(c.cachedExports)
	c.copied = false
	c.notice = ""
	c.savedPath = ""
	c.savePreferencesLocked()
	if c.aiDeco {
		c.ensureAIDecoLocked()
	} else {
		if c.aiCancel != nil {
			c.aiCancel()
			c.aiCancel = nil
		}
		c.aiGen++
		c.aiLoading = false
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
func (c *Controller) Render() {
	ctx := ui.Current()
	c.mu.Lock()
	if !c.open {
		c.mu.Unlock()
		return
	}
	c.services = internalui.ServicesFrom(ctx)
	if epoch := theme.FontEpoch(); epoch != c.previewFontEpoch {
		c.previewFontEpoch = epoch
		clear(c.cachedExports)
		c.queuePreviewLocked()
	}
	c.mu.Unlock()

	// Keyboard shortcuts: Esc close, Cmd+C copy, Cmd+S save (disabled while editing text inputs).
	c.mu.Lock()
	inputFocused := c.inputFocused
	c.inputFocused = false
	c.mu.Unlock()
	if !inputFocused {
		ui.Shortcut(0, ui.KeyEscape, func() {
			c.Close()
		})
		ui.Shortcut(ui.Cmd, ui.KeyC, func() {
			c.triggerCopy()
		})
		ui.Shortcut(ui.Cmd, ui.KeyS, func() {
			c.triggerSave()
		})
		ui.Shortcut(ui.Cmd, ui.KeyP, func() {
			c.triggerPrint()
		})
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
	bm := c.previewBitmap
	pw := c.previewW
	ph := c.previewH
	previewErr := c.previewErr
	notice := c.notice
	savedPath := c.savedPath
	copied := c.copied
	busy := c.actionRunning
	c.mu.Unlock()

	pal := theme.Ocean()
	vpW, vpH := internalui.WindowSize(ctx)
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
	minScale := minFitScale
	borderPad := float32(0)
	if glassShell {
		stageW = max(0, stageW-3*theme.GlassShellPad)
		stageH = max(0, vpH-2*theme.GlassShellPad)
		borderPad = 2
		minScale = 0
	}
	room := max(180, stageW-borderPad-previewPadX*2)
	scale := computeFitScale(room, pw, minScale)

	rootBG := pal.Shell
	if glassShell {
		rootBG = pal.Glass(false).ShellBG
	}
	rootAttrs := []mygostyle.Attr{mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Background(rootBG), mygostyle.TextColor(pal.Text)}
	if glassShell {
		rootAttrs = append(rootAttrs, mygostyle.Padding(theme.GlassShellPad), mygostyle.Gap(theme.GlassShellPad))
	}
	root := ui.Column().Key("export-view").Style(rootAttrs...).Label("export-view")
	internalui.Probe(root, "export-view")

	root.Children(func() {
		if !glassShell {
			c.renderHeader(pal, title, format, style, pw, ph, vpW)
		}
		rowAttrs := []mygostyle.Attr{mygostyle.Width(mygostyle.Fill), mygostyle.Grow(1), mygostyle.MinHeight(0)}
		if glassShell {
			rowAttrs = append(rowAttrs, mygostyle.Gap(theme.GlassShellPad))
		}
		row := ui.Row().Style(rowAttrs...)
		row.Children(func() {
			c.renderStage(pal, bm, pw, ph, scale, stageW, stageH, previewErr, title, format, style)
			c.renderSidebar(pal, format, style, useSelection, hasSelection, showTitle, watermark, watermarkText, notice, savedPath, copied, busy, sideW)
		})
	})
}

func computeFitScale(room float32, pw int, minScale float32) float32 {
	logicalW := exportPageWidth
	if pw > 0 {
		logicalW = float32(pw) / exportRasterScale
	}
	return min(max(room/logicalW, minScale), 1)
}

func (c *Controller) renderHeader(pal theme.Palette, title string, format model.ExportFormat, style model.ExportTheme, pw, ph int, vpW float32) {
	tb := internalui.TitleBar()
	compact := vpW > 0 && vpW < 780
	leftLead := float32(12)
	leftMinW := float32(140)
	if theme.IsMacOS() {
		leftLead = max(78, tb.Left+12)
		leftMinW = 200
	}
	if compact {
		leftMinW = 0
	}

	bar := ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(theme.TitleBarHeight), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Background(pal.Shell), mygostyle.BorderColor(pal.SidebarBorder), mygostyle.BorderWidth(0, 0, 1, 0)).DragWindow()
	bar.Children(func() {
		// Left: macOS clearance + divider + export-back
		ui.Row().Style(mygostyle.MinWidth(leftMinW), mygostyle.Height(mygostyle.Fill), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, 8, 0, leftLead), mygostyle.Gap(10)).Children(func() {
			if theme.IsMacOS() {
				ui.Box().Style(mygostyle.Width(1), mygostyle.Height(16), mygostyle.Background(pal.SidebarBorder))
			}
			internalui.IconButton(icons.ArrowLeft, internalui.IconButtonOptions{
				ID:      "export-back",
				Label:   "export-back",
				Tooltip: theme.Tr("返回", "Back"),
			}).OnClick(func() {
				c.Close()
			})
		})

		// Center: icon + Title + 导出预览
		ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(mygostyle.Fill), mygostyle.Padding(0, 8, 0, 8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(8), mygostyle.Overflow(mygostyle.Clip)).DragWindow().Children(func() {
			icons.Draw(icons.Image, 18, pal.DuoIconColors(pal.TextSecondary))
			ui.Text(title).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			if !compact {
				internalui.SemanticTag(internalui.TagOptions{
					Label:   theme.Tr("导出预览", "Export Preview"),
					Tone:    internalui.TagAccent,
					Pill:    true,
					Compact: true,
				})
			}
		})

		// Right: read-only output size + platform caption-button clearance
		dimBadge, dimDetail := formatDimensionParts(format, style, pw, ph)
		rightPr := float32(12)
		if theme.IsMacOS() {
			rightPr = 16
		} else if tb.Right > 0 {
			rightPr = tb.Right + 8
		}
		ui.Row().Style(mygostyle.MinWidth(leftMinW), mygostyle.Height(mygostyle.Fill), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.End), mygostyle.Padding(0, rightPr, 0, 8)).Children(func() {
			if !compact && dimBadge != "" {
				ui.Row().Style(mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center)).Children(func() {
					internalui.SemanticTag(internalui.TagOptions{
						Label:   dimBadge,
						Tone:    internalui.TagNeutral,
						Mono:    true,
						Compact: true,
					})
					if dimDetail != "" {
						ui.Text(dimDetail).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontSmall), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true), mygostyle.NoShrink(true), internalui.UIFontFeaturesAttr("tnum"))
					}
				})
			}
		})
	})
}

func measureExportSpanW(text string, st mygostyle.Attr) float32 {
	l := ui.ShapeRichText([]ui.Span{{Text: text, Style: st}}, mygostyle.Attr{}, 0)
	if l == nil {
		return 0
	}
	return l.Width
}

func (c *Controller) renderStage(pal theme.Palette, bm *ui.Bitmap, pw, ph int, scale, viewportW, viewportH float32, previewErr string, title string, format model.ExportFormat, style model.ExportTheme) {
	ctx := ui.Current()
	glassShell := theme.GlassShellEnabled()
	stageBorder := glassShell && theme.GlassUsesOpaqueSurface(ctx.Preferences())
	padTop := previewPadTop
	borderPad := float32(0)
	statusMaxW := float32(520)
	if glassShell {
		padTop += theme.GlassTopOverlayClear
		if stageBorder {
			borderPad = 2
		}
		statusMaxW = min(statusMaxW, max(viewportW-borderPad-2*previewPadX, 0))
	}
	innerW := max(0, viewportW-borderPad)
	innerH := max(0, viewportH-borderPad)
	drawW := float32(pw) / exportRasterScale * scale
	drawH := float32(ph) / exportRasterScale * scale
	contentW := max(innerW, drawW+previewPadX*2)
	contentH := max(innerH, drawH+padTop+previewPadBottom)

	stageBG := pal.Export().StageBG
	stageAttrs := []mygostyle.Attr{mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(mygostyle.Fill), mygostyle.Background(stageBG)}
	if glassShell {
		stageAttrs = append(stageAttrs, mygostyle.Radius(theme.RadiusSlab), mygostyle.Overflow(mygostyle.Clip))
		if stageBorder {
			stageAttrs = append(stageAttrs, mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Glass(false).PaperBorder))
		}
	}
	stage := ui.Box().Style(stageAttrs...)
	stage.Children(func() {
		scroller := internalui.ScrollBoth().Key("export-stage").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill)).Label("export-stage")
		internalui.Probe(scroller, "export-stage")
		scroller.Children(func() {
			inner := ui.Column().Style(mygostyle.Width(contentW), mygostyle.Height(contentH), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Padding(padTop, previewPadX, previewPadBottom, previewPadX))
			inner.Children(func() {
				if bm != nil && pw > 0 && ph > 0 {
					paperWrap := internalui.Elevate(
						ui.Box().Key("export-preview-card").Style(mygostyle.Width(drawW), mygostyle.Height(drawH), mygostyle.NoShrink(true), internalui.SurfaceStageTransition()),
						theme.ElevationDialog,
					)
					paperWrap.Children(func() {
						ui.Image(bm).Style(mygostyle.Width(drawW), mygostyle.Height(drawH))
					})
				} else if previewErr != "" {
					errBox := ui.Box().Key("export-preview-err").Style(mygostyle.MaxWidth(statusMaxW), mygostyle.Padding(theme.Space16, theme.Space20), internalui.SurfaceStageTransition())
					if glassShell {
						internalui.GroupCardSurface(errBox).Style(mygostyle.BorderWidth(0.5), mygostyle.BorderColor(pal.Danger.Alpha(0.5)))
					} else {
						errBox.Style(mygostyle.Radius(theme.RadiusXL), mygostyle.Background(pal.Paper), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Danger.Alpha(0.5)))
					}
					errBox.Children(func() {
						ui.Text(previewErr).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Danger))
					})
				} else {
					loadBox := ui.Box().Key("export-preview-loading").Style(mygostyle.MaxWidth(statusMaxW), mygostyle.Padding(theme.Space16, theme.Space20), internalui.SurfaceStageTransition())
					if glassShell {
						internalui.GroupCardSurface(loadBox)
					} else {
						loadBox.Style(mygostyle.Radius(theme.RadiusXL), mygostyle.Background(pal.Paper), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.SidebarBorder))
					}
					loadBox.Children(func() {
						ui.Text(theme.Tr("正在生成预览…", "Rendering preview…")).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.TextSecondary))
					})
				}
			})
		})
		if glassShell {
			internalui.GlassTopScrollEdge("export-stage-top-edge", stageBG)
			tb := internalui.TitleBar()
			leftLead := theme.GlassShellPad
			if internalui.MacTrafficLightClear() {
				leftLead = max(float32(76), tb.Left+theme.Space8)
			}
			dimBadge, dimDetail := formatDimensionParts(format, style, pw, ph)
			caption := theme.Tr("导出预览", "Export Preview")
			titleW := measureExportSpanW(title, mygostyle.Of(mygostyle.FontSize(theme.FontSmall), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl))))
			captionTextW := measureExportSpanW(caption, mygostyle.Of(mygostyle.FontSize(theme.FontMeta), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl))))
			captionW := captionTextW + 2*theme.Space6
			dimW := float32(0)
			if dimBadge != "" {
				badgeTextW := measureExportSpanW(dimBadge, mygostyle.Of(mygostyle.FontSize(theme.FontMeta), mygostyle.FontWeight(mygostyle.Weight(theme.WeightMono))))
				dimW = badgeTextW + 2*theme.Space6 + 2*theme.Space12 + theme.Space8
				if dimDetail != "" {
					detailW := measureExportSpanW(dimDetail, mygostyle.FontSize(theme.FontMeta))
					dimW += theme.Space6 + detailW
				}
			}
			chromeW := leftLead + theme.GlassShellPad + theme.GlassCapsuleHeight + 2*theme.Space8 + theme.IconRow + 2*theme.Space12 + 2*theme.Space6
			showCaption := chromeW+titleW+captionW+dimW <= viewportW
			ui.Row().Key("export-glass-bar").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(leftLead), mygostyle.Top(theme.GlassShellPad), mygostyle.Right(theme.GlassShellPad), mygostyle.Height(theme.GlassCapsuleHeight), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.ZIndex(5)).DragWindow().Children(func() {
				backCap := internalui.GlassCapsuleSurface(
					ui.Row().Key("export-glass-back").Style(mygostyle.NoShrink(true), mygostyle.Padding(0, theme.Space4, 0, theme.Space4), mygostyle.Align(mygostyle.Center)),
				)
				backCap.Children(func() {
					internalui.IconButton(icons.ArrowLeft, internalui.IconButtonOptions{
						ID:      "export-back",
						Label:   "export-back",
						Tooltip: theme.Tr("返回", "Back"),
						Size:    theme.GlassCapsuleBtnSize,
						Radius:  theme.RadiusPill,
					}).OnClick(func() {
						c.Close()
					})
				})
				titleCap := internalui.GlassCapsuleSurface(
					ui.Row().Key("export-glass-title").Style(mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Padding(0, theme.Space12, 0, theme.Space12), mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center)).DragWindow(),
				)
				titleCap.Children(func() {
					icons.Draw(icons.Image, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
					ui.Text(title).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.Text), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					if showCaption {
						internalui.SemanticTag(internalui.TagOptions{
							Label:   caption,
							Tone:    internalui.TagAccent,
							Pill:    true,
							Compact: true,
						})
					}
				})
				ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(mygostyle.Fill)).DragWindow()
				if dimBadge != "" {
					dimCap := internalui.GlassCapsuleSurface(
						ui.Row().Key("export-glass-dim").Style(mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Padding(0, theme.Space12, 0, theme.Space12), mygostyle.Gap(theme.Space6), mygostyle.Align(mygostyle.Center)),
					)
					dimCap.Children(func() {
						internalui.SemanticTag(internalui.TagOptions{
							Label:   dimBadge,
							Tone:    internalui.TagNeutral,
							Mono:    true,
							Compact: true,
						})
						if dimDetail != "" {
							ui.Text(dimDetail).Style(mygostyle.Font("monospace"), mygostyle.FontSize(theme.FontMeta), mygostyle.TextColor(pal.TextSecondary), mygostyle.MinWidth(0), mygostyle.Shrink(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), internalui.UIFontFeaturesAttr("tnum"))
						}
					})
				}
			})
		}
	})
}

func (c *Controller) renderSidebar(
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
) {
	glassShell := theme.GlassShellEnabled()
	sidebarAttrs := []mygostyle.Attr{mygostyle.Width(sideW), mygostyle.NoShrink(true), mygostyle.Height(mygostyle.Fill), internalui.DockedPanelTransition(true)}
	if glassShell {
		if !theme.IsMacOS() && internalui.TitleBar().Right > 0 {
			sidebarAttrs = append(sidebarAttrs, mygostyle.Padding(theme.GlassTopOverlayClear, 0, 0, 0))
		}
	} else {
		sidebarAttrs = append(sidebarAttrs, mygostyle.Background(pal.Paper), mygostyle.BorderWidth(0, 0, 0, 1), mygostyle.BorderColor(pal.SidebarBorder))
	}
	sidebar := ui.Column().Key("export-sidebar").Style(sidebarAttrs...)
	if glassShell {
		internalui.GlassSlabSurface(sidebar, false)
	}
	sidebar.Children(func() {
		scrollBody := internalui.Scroll().Key("export-options").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Grow(1), mygostyle.MinHeight(0)).Label("export-options")
		internalui.Probe(scrollBody, "export-options")
		scrollBody.Children(func() {
			colGap := float32(18)
			if glassShell {
				colGap = theme.GlassGroupGap
			}
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(16), mygostyle.Gap(colGap)).Children(func() {
				// 1. Format selector
				renderOptionSection(pal, theme.Tr("导出格式", "Format"), func() {
					c.renderFormatBar(pal, format)
				})

				// 2. Scope selector
				renderOptionSection(pal, theme.Tr("导出范围", "Scope"), func() {
					scopeIdx := 0
					if useSelection {
						scopeIdx = 1
					}
					renderExportSegmented(pal, "export-scope", scopeIdx, []segChoice{
						{ID: "export-scope-whole", Label: theme.Tr("整篇笔记", "Full Note"), Enabled: true},
						{ID: "export-scope-selection", Label: theme.Tr("选中导出", "Selection"), Enabled: hasSelection},
					}, func(picked int) {
						c.SetUseSelection(picked == 1)
					})
				})

				// 3. Paper Theme (Light/Dark + 2x3 swatch grid)
				renderOptionSection(pal, theme.Tr("纸面主题", "Paper Theme"), func() {
					ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8)).Children(func() {
						darkIdx := 0
						if style.IsDark() {
							darkIdx = 1
						}
						renderExportSegmented(pal, "export-appearance", darkIdx, []segChoice{
							{ID: "export-appearance-light", Label: theme.Tr("浅色", "Light"), Badge: strconv.Itoa(len(lightThemes)), Enabled: true},
							{ID: "export-appearance-dark", Label: theme.Tr("深色", "Dark"), Badge: strconv.Itoa(len(darkThemes)), Enabled: true},
						}, func(picked int) {
							c.setDarkGroup(picked == 1)
						})
						c.renderStyleGrid(pal, style)
					})
				})

				// 4. Page Elements (Show Title + Watermark)
				renderOptionSection(pal, theme.Tr("版面元素", "Page Elements"), func() {
					elemsAttrs := []mygostyle.Attr{mygostyle.Width(mygostyle.Fill)}
					if !glassShell {
						elemsAttrs = append(elemsAttrs, mygostyle.Padding(2, 12), mygostyle.Radius(theme.RadiusXL), mygostyle.Background(pal.Shell), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.Hairline))
					}
					elems := ui.Column().Style(elemsAttrs...)
					elems.Children(func() {
						stVal := showTitle
						renderSwitchRow(pal, "export-title-toggle", theme.Tr("显示标题", "Show Title"), &stVal, func(bool) {
							c.ToggleShowTitle()
						})
						if formatSupportsWatermark(format) {
							ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(pal.Hairline))
							wmVal := watermark
							renderSwitchRow(pal, "export-watermark", theme.Tr("底部水印", "Watermark"), &wmVal, func(bool) {
								c.ToggleWatermark()
							})
							if watermark {
								c.renderWatermarkInput(watermarkText)
							}
						}
						if formatSupportsAIDeco(format) {
							c.mu.Lock()
							aiDeco := c.aiDeco
							aiReady := c.isAIReadyLocked()
							aiLoading := c.aiLoading
							aiErr := c.aiErr
							aiHint := c.aiHint
							c.mu.Unlock()
							ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(pal.Hairline))
							aiVal := aiDeco && aiReady
							renderSwitchRowDisabled(pal, "export-ai-deco", theme.Tr("AI 点缀", "AI Accents"), &aiVal, !aiReady, func(bool) {
								c.ToggleAIDeco()
							})
							if !aiReady {
								ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 0, 8, 0)).Children(func() {
									ui.Text(theme.Tr("需先在设置里配置 AI", "Configure AI in Settings first")).
										Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
								})
							} else if aiDeco {
								c.renderAIDecoPrompt(pal, aiLoading, aiErr, aiHint)
							}
						}
					})
				})
			})
		})

		// Pinned Footer
		footerAttrs := []mygostyle.Attr{mygostyle.Width(mygostyle.Fill), mygostyle.NoShrink(true), mygostyle.Padding(14, 16), mygostyle.Gap(10)}
		if glassShell {
			footerAttrs = append(footerAttrs, mygostyle.BorderWidth(0.5, 0, 0, 0), mygostyle.BorderColor(pal.Glass(false).SlabBorder))
		} else {
			footerAttrs = append(footerAttrs, mygostyle.Background(pal.Paper), mygostyle.BorderWidth(1, 0, 0, 0), mygostyle.BorderColor(pal.Hairline))
		}
		footer := ui.Column().Style(footerAttrs...)
		footer.Children(func() {
			if notice != "" {
				var noticeRow ui.Element
				if glassShell {
					noticeRow = internalui.GroupCardSurface(ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(theme.Space8, theme.Space12), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Start)))
				} else {
					noticeRow = ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(theme.Space8, theme.Space12), mygostyle.Gap(theme.Space8), mygostyle.Align(mygostyle.Center), mygostyle.Radius(theme.RadiusMD), mygostyle.Background(pal.Selected), mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Transparent))
				}
				noticeRow.Children(func() {
					msgAttrs := []mygostyle.Attr{mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(pal.Text), mygostyle.MinWidth(0)}
					if glassShell {
						msgAttrs = append(msgAttrs, mygostyle.Width(mygostyle.Fill), mygostyle.MaxLines(2))
					} else {
						msgAttrs = append(msgAttrs, mygostyle.Grow(1), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
					}
					ui.Text(notice).Style(msgAttrs...)
					if savedPath != "" {
						rev := ui.ButtonBase().Key("export-reveal").Style(mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer)).
							Label("export-reveal")
						internalui.TactileCard(rev, false, false, false, false)
						rev.Children(func() {
							ui.Text(revealLabel()).Style(mygostyle.FontSize(theme.FontBody), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.Accent), mygostyle.SingleLine(true))
						})
						internalui.Probe(rev, "export-reveal")
						rev.OnClick(func() {
							c.revealSaved()
						})
					}
				})
			}

			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(theme.Space8)).Children(func() {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center)).Children(func() {
					saveLbl := saveButtonLabel(format)
					saveBtn := renderFooterButton(pal, "export-save", saveLbl, icons.Download, true, busy)
					saveBtn.OnClick(func() {
						c.triggerSave()
					})
				})

				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(theme.Space8)).Children(func() {
					copyIcon := icons.Copy
					copyLbl := theme.Tr("复制", "Copy")
					if copied {
						copyIcon = icons.Check
						copyLbl = theme.Tr("已复制", "Copied")
					}
					copyBtn := renderFooterButton(pal, "export-copy", copyLbl, copyIcon, false, busy)
					copyBtn.OnClick(func() {
						c.triggerCopy()
					})

					printBtn := renderFooterButton(pal, "export-print", theme.Tr("打印", "Print"), "", false, busy).
						Tooltip(theme.Tr("打印当前文档", "Print document"))
					printBtn.OnClick(func() {
						c.triggerPrint()
					})
				})
			})
		})
	})
}

func renderOptionSection(pal theme.Palette, title string, content func()) {
	if theme.GlassShellEnabled() {
		card := internalui.GroupCardSurface(ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(theme.GlassGroupPadY, theme.Space12), mygostyle.Gap(theme.Space8)))
		card.Children(func() {
			ui.Text(title).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
			content()
		})
		return
	}
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8)).Children(func() {
		ui.Text(title).Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(pal.TextSecondary), mygostyle.SingleLine(true))
		content()
	})
}

type segChoice struct {
	ID      string
	Label   string
	Badge   string
	Enabled bool
}

func renderExportSegmented(pal theme.Palette, id string, active int, items []segChoice, onChange func(int)) {
	cur := active
	opts := make([]internalui.SegmentOption, len(items))
	for i, it := range items {
		opts[i] = internalui.SegmentOption{
			ID:       it.ID,
			Label:    it.Label,
			Badge:    it.Badge,
			Disabled: !it.Enabled,
		}
	}
	segmentOpts := internalui.SegmentedControlOptions{
		FillWidth:     true,
		TrackHeight:   38,
		TrackPadding:  theme.Space2,
		SegmentHeight: 30,
		SegmentRadius: theme.RadiusMD,
		ShellTrack:    true,
		OnChange:      onChange,
	}
	if theme.GlassShellEnabled() {
		segmentOpts.SegmentRadius = theme.RadiusPill
	}
	internalui.SegmentedControlWithOptions(id, &cur, opts, segmentOpts)
}

func (c *Controller) renderFormatBar(pal theme.Palette, current model.ExportFormat) {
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
	renderExportSegmented(pal, "export-format", activeIdx, items, func(cur int) {
		if cur >= 0 && cur < len(formats) {
			c.SetFormat(formats[cur].fmt)
		}
	})
}

func (c *Controller) renderStyleGrid(pal theme.Palette, current model.ExportTheme) {
	items := ThemeGroup(current.IsDark())
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8)).Children(func() {
		for row := 0; row < len(items); row += 2 {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8)).Children(func() {
				for col := 0; col < 2 && row+col < len(items); col++ {
					st := items[row+col]
					c.renderSwatchCard(pal, st, st == current, func() {
						c.SetStyle(st)
					})
				}
			})
		}
	})
}

type exportThemeSelectionMatch struct{ ctrl *Controller }

func renderExportThemeSelectionPill(match any) ui.Element {
	g := theme.Ocean().Glass(false)
	return ui.Box().Key("selection-pill").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Radius(theme.RadiusMenuG), mygostyle.Background(g.ListSelectedBG), mygostyle.BorderWidth(theme.GlassBorderWidth), mygostyle.BorderColor(g.ListSelectedBorder), mygostyle.ZIndex(-1), internalui.SelectionPillTransition(match)).IgnoreInput(true)
}

func (c *Controller) renderSwatchCard(pal theme.Palette, st model.ExportTheme, selected bool, onClick func()) {
	spec := ThemeSpec(st)
	glassShell := theme.GlassShellEnabled()
	id := "export-style-" + string(st)
	btnAttrs := []mygostyle.Attr{mygostyle.Direction(mygostyle.Vertical), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(theme.Space6), mygostyle.Gap(theme.Space6), mygostyle.Radius(theme.RadiusLG), mygostyle.Cursor(mygostyle.CursorPointer)}
	if glassShell {
		btnAttrs = append(btnAttrs, mygostyle.Width(0), mygostyle.MinHeight(theme.ExportThemeTileHeight))
	} else {
		btnAttrs = append(btnAttrs, mygostyle.Height(theme.ExportThemeTileHeight))
	}
	btn := ui.ButtonBase().Key(id).Style(btnAttrs...).
		Role(ui.RoleRadio).AccessSelected(selected).Label(id)

	bg, bd := pal.Paper, pal.BtnBorder
	fg := pal.TextSecondary
	if selected {
		bg, bd = pal.Selected, pal.SelectedBorder
		fg = pal.Text
	}
	slidePill := glassShell && selected && internalui.SlidesSelection()
	thumbRadius := theme.RadiusSM
	if glassShell {
		thumbRadius = theme.RadiusMD
		if slidePill {
			btn.Style(mygostyle.Radius(theme.RadiusMenuG))
		} else if selected {
			internalui.GlassListSelectedSurface(btn).Style(mygostyle.Radius(theme.RadiusMenuG))
		} else {
			internalui.GlassControlSurface(btn, false, false, false).Style(mygostyle.Radius(theme.RadiusMenuG))
		}
	} else {
		internalui.AnimateSurfaceColors(btn, bg, bd, true)
		if !selected {
			btn.Style(mygostyle.Hover(mygostyle.Background(pal.Hover)), mygostyle.Pressed(mygostyle.Background(pal.Selected)))
		}
	}
	internalui.TactileCard(btn, false, false, selected, false)

	chipBorder := pal.Export().ChipBorder

	btn.Children(func() {
		if slidePill {
			renderExportThemeSelectionPill(exportThemeSelectionMatch{ctrl: c})
		}
		ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(theme.ExportThemeThumbHeight), mygostyle.NoShrink(true), mygostyle.Radius(thumbRadius)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				c.prewarmThemeThumbs(r.W, r.H)
				markdown.PaintThemeThumb(p, r, st, thumbRadius)
				p.Border(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, chipBorder, 1, max(thumbRadius-0.5, 0))
			})
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, theme.Space4, 0, theme.Space4), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.Gap(theme.Space4)).Children(func() {
			lblAttrs := []mygostyle.Attr{mygostyle.FontSize(theme.FontSmall), mygostyle.FontWeight(mygostyle.Weight(theme.WeightControl)), mygostyle.TextColor(fg), mygostyle.Grow(1), mygostyle.MinWidth(0)}
			if glassShell {
				lblAttrs = append(lblAttrs, mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.MaxLines(2))
			} else {
				lblAttrs = append(lblAttrs, mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			}
			ui.Text(spec.Label).Style(lblAttrs...)
			if selected {
				icons.DrawAnimated(icons.Check, theme.IconInline, pal.MinimalIconColors(pal.Text), false)
			}
		})
	})
	internalui.Probe(btn, id)
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func renderSwitchRow(pal theme.Palette, id, label string, value *bool, onChange func(bool)) {
	renderSwitchRowDisabled(pal, id, label, value, false, onChange)
}

func renderSwitchRowDisabled(pal theme.Palette, id, label string, value *bool, disabled bool, onChange func(bool)) {
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(40), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
		col := pal.Text
		if disabled {
			col = pal.TextSecondary
		}
		ui.Text(label).Style(mygostyle.FontSize(theme.FontBody), mygostyle.TextColor(col), mygostyle.SingleLine(true))
		internalui.SwitchWithOptions(internalui.SwitchOptions{
			ID:       id,
			Label:    id,
			Value:    value,
			Size:     internalui.SwitchCompact,
			Disabled: disabled,
			OnChange: onChange,
		})
	})
}

func (c *Controller) renderWatermarkInput(text string) {
	next := text
	focused := false
	ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 0, 10, 0)).Children(func() {
		frame, in := internalui.TextInput(&next, internalui.TextInputOptions{
			ID:          "export-watermark-text",
			Placeholder: "cooool.top",
			OnChange: func(v string) {
				c.SetWatermarkText(v)
			},
		})
		frame.Style(mygostyle.Width(mygostyle.Fill))
		focused = in.Focused()
	})
	if focused {
		c.mu.Lock()
		c.inputFocused = true
		c.mu.Unlock()
	}
}

func (c *Controller) renderAIDecoPrompt(pal theme.Palette, loading bool, errMsg string, hint string) {
	next := hint
	focused := false
	triggerRegen := func() {
		if loading {
			return
		}
		c.mu.Lock()
		c.regenerateAIDecoLocked()
		c.mu.Unlock()
		c.notifyRedraw()
	}
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 0, 10, 0), mygostyle.Gap(8)).Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
			frame, in := internalui.TextInput(&next, internalui.TextInputOptions{
				ID:          "export-ai-hint",
				Placeholder: theme.Tr("想怎么改？留空按默认", "Any request? Blank uses default"),
				OnChange: func(v string) {
					c.mu.Lock()
					c.aiHint = v
					c.mu.Unlock()
					c.notifyRedraw()
				},
				OnSubmit: func(v string) {
					c.mu.Lock()
					c.aiHint = v
					c.mu.Unlock()
					triggerRegen()
				},
			})
			frame.Style(mygostyle.Grow(1), mygostyle.MinWidth(0))
			focused = in.Focused()
			z := float32(0)
			btn := internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
				ID:               "export-ai-regen",
				Label:            theme.Tr("重新生成", "Regenerate"),
				Style:            internalui.ButtonSecondary,
				Loading:          loading,
				Disabled:         loading,
				Height:           theme.InputHeight,
				Pill:             true,
				Shrink:           &z,
				SecondaryShellBG: true,
			})
			btn.OnClick(triggerRegen)
		})
		if loading {
			ui.Text(theme.Tr("生成中…", "Generating…")).
				Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.Accent), mygostyle.SingleLine(true))
		} else if errMsg != "" {
			ui.Text(errMsg).
				Style(mygostyle.FontSize(theme.FontSmall), mygostyle.FixedLineHeight(theme.LineSmall), mygostyle.TextColor(pal.TextSecondary))
		}
	})
	if focused {
		c.mu.Lock()
		c.inputFocused = true
		c.mu.Unlock()
	}
}

func renderFooterButton(pal theme.Palette, id, label string, glyph icons.Icon, primary, disabled bool) ui.Element {
	style := internalui.ButtonSecondary
	if primary {
		style = internalui.ButtonPrimary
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
	return internalui.ActionButtonWithOptions(internalui.ActionButtonOptions{
		ID:                 id,
		Label:              label,
		AccessibilityLabel: id,
		Leading:            leading,
		Style:              style,
		Disabled:           disabled,
		Height:             38,
		PaddingX:           padX,
		Grow:               1,
		SecondaryShellBG:   true,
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
	return theme.Tr("在文件管理器中显示", "Reveal in File Manager")
}

func formatDimensionParts(f model.ExportFormat, st model.ExportTheme, pw, ph int) (badge, detail string) {
	switch f {
	case model.ExportPNG:
		if pw > 0 && ph > 0 {
			return "PNG", fmt.Sprintf("%s × %s px", fmtInt(pw), fmtInt(ph))
		}
		return "PNG", fmt.Sprintf(theme.Tr("%g px 纸宽", "%g px page"), exportPageWidth)
	case model.ExportPDF:
		if pw > 0 && ph > 0 {
			ptW := int(float32(pw)/exportRasterScale + 0.5)
			ptH := int(float32(ph)/exportRasterScale + 0.5)
			return "PDF", fmt.Sprintf("%s × %s pt", fmtInt(ptW), fmtInt(ptH))
		}
		return "PDF", theme.Tr("高清纸面", "HD Page")
	case model.ExportDOCX:
		return "DOCX", ThemeLabel(st)
	case model.ExportMarkdown:
		return "MD", theme.Tr("纯文本", "Plain Text")
	case model.ExportHTML:
		return "HTML", ThemeLabel(st)
	case model.ExportZIP:
		return "ZIP", ""
	default:
		return "", ""
	}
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
