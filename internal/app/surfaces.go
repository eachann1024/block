package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/markdown"
	"block/internal/model"
	"block/internal/pdf"
	"block/internal/plugins"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	codeed "github.com/egoist/mygo/ui/editor"
)

// TitlebarSurfaceKind mirrors thinkly-fast's TitlebarSurface enum.
type TitlebarSurfaceKind uint8

const (
	SurfaceEmpty TitlebarSurfaceKind = iota
	SurfaceNote
	SurfaceImagePreview
	SurfaceSVG
	SurfaceHTML
	SurfaceCode
	SurfaceBlocked
	SurfaceMediaPreview
)

// TabSurface stores per-tab state for non-Markdown open files (raster images, SVG, HTML, media/PDF, code/text, or blocked).
type TabSurface struct {
	Path                 string
	Kind                 model.OpenKind
	Source               model.SourceFile
	HasSource            bool
	IsSVG                bool
	IsHTML               bool
	IsVideo              bool
	IsAudio              bool
	IsPDF                bool
	PluginViewerPluginID string
	PluginViewerID       string
	PluginViewerEditable bool
	PluginViewerDirty    atomic.Bool
	SavedText            string
	DiskFingerprint      int64
	FileSize             int64
	BlockedReason        string
	StatusMsg            string
	GetBinding           func() (model.VerifiedFileTarget, bool)
	OnSavedIdentity      func(newInfo os.FileInfo, newID string)

	SVGShowSource  bool
	HTMLShowSource bool
	HTMLPreviewRev uint64
	Zoom           float32
	ZoomFitMode    bool

	imgMu        sync.Mutex
	PreviewBytes []byte
	ImgSrc       ui.ImageSource
	ImgLoaded    bool
	ImgLoading   bool
	ImgErr       string
	OnRedraw     func()
	svgMu        sync.Mutex
	svgParseGen  uint64
	SVGSrc       *ui.SVG
	SVGText      string
	SVGParsed    bool

	// FitScale is the scale Fit mode drew the preview at in the last frame,
	// shown as the titlebar zoom percentage.
	FitScale float32

	videoPlayer *ui.VideoPlayer
	videoCtrl   blockui.VideoControlState
	videoFailed bool
	videoFill   bool
	// videoTheater is the tab player's true fullscreen mode.
	videoTheater blockui.VideoTheaterState
	// videoCover is the poster frame shown before playback first starts; guarded by imgMu.
	videoCover      ui.ImageSource
	videoCoverAsked bool
	// videoPrev and videoNext are the neighbouring videos of the folder; guarded by imgMu.
	videoPrev, videoNext string
	videoSiblingsAsked   bool
	// OnOpenSiblingVideo swaps this tab over to another video of the folder.
	OnOpenSiblingVideo func(from *TabSurface, path string)
	// videoStart is applied to the next player this tab opens.
	videoStart         videoStartState
	videoResumeChecked bool
	videoProgressAt    time.Time
	videoWasPlaying    bool
	// videoOpenPos is where the open player started; videoMoved turns true once it has left there,
	// and only then is its position worth writing down.
	videoOpenPos time.Duration
	videoMoved   bool

	pdf pdfViewerState

	code        *codeed.State
	codeVersion uint64
	codeLangGen uint64
	scrollbars  blockui.EditorScrollbars
	tabArrows   blockui.EditorTabWhitespace
	findOpen    bool
	saveState   sourceSaveState
}

// NewTabSurface constructs a TabSurface from a ClassifiedFile.
func NewTabSurface(path string, cf model.ClassifiedFile) *TabSurface {
	return newTabSurfaceOpts(path, cf, false)
}

// NewTabSurfacePreloaded constructs a TabSurface from an already-verified and
// classified file without performing any fallback filesystem I/O on the UI thread.
func NewTabSurfacePreloaded(path string, cf model.ClassifiedFile) *TabSurface {
	return newTabSurfaceOpts(path, cf, true)
}

var htmlPreviewRevCounter atomic.Uint64

func nextHTMLPreviewRev() uint64 {
	return htmlPreviewRevCounter.Add(1)
}

// BumpHTMLPreviewRev advances this HTML surface's preview revision so the WebView reloads.
func (s *TabSurface) BumpHTMLPreviewRev() {
	if s == nil {
		return
	}
	s.HTMLPreviewRev = nextHTMLPreviewRev()
}

func newTabSurfaceOpts(path string, cf model.ClassifiedFile, preloaded bool) *TabSurface {
	var src model.SourceFile
	hasSource := cf.Source != nil
	if hasSource {
		src = *cf.Source
		if !src.ReadOnly {
			if _, tag := plugins.ResolveCodeLanguageForFile(path); tag != "" {
				src.Language = tag
			}
		}
	}
	isSVG := files.IsSVGPath(path) || src.SVG
	isHTML := files.IsHTMLPath(path) || src.HTML || strings.EqualFold(src.Language, "html")
	isVideo := files.IsVideoPath(path)
	isAudio := files.IsAudioPath(path)
	isPDF := files.IsPDFPath(path)
	var pluginViewerPluginID, pluginViewerID string
	var pluginViewerEditable bool
	if spec, ok := files.MatchPath(path); ok && spec.RendererKind == files.RendererPluginViewer {
		pluginViewerPluginID = spec.PluginID
		pluginViewerID = spec.ViewerID
		pluginViewerEditable = spec.Editable
	}
	fileSize := cf.RawSize
	if fileSize == 0 {
		switch {
		case hasSource:
			fileSize = int64(len(src.Text))
		case len(cf.PreviewBytes) > 0:
			fileSize = int64(len(cf.PreviewBytes))
		case !preloaded:
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				fileSize = info.Size()
			}
		}
	}
	diskFP := src.DiskFingerprint
	if hasSource && !src.ReadOnly && diskFP == 0 {
		diskFP = files.TextFingerprint(src.Text, src.BOM)
	}
	savedText := src.Text
	if src.ReadOnly {
		savedText = ""
	}
	var previewBytes []byte
	if !isSVG && !isHTML && !isVideo && !isAudio && !isPDF && len(cf.PreviewBytes) > 0 {
		previewBytes = cf.PreviewBytes
	}
	var htmlRev uint64
	if isHTML || isSVG || isVideo || isAudio || isPDF || pluginViewerID != "" {
		htmlRev = nextHTMLPreviewRev()
	}
	s := &TabSurface{
		Path:                 path,
		Kind:                 cf.Kind,
		Source:               src,
		HasSource:            hasSource,
		IsSVG:                isSVG,
		IsHTML:               isHTML,
		IsVideo:              isVideo,
		IsAudio:              isAudio,
		IsPDF:                isPDF,
		PluginViewerPluginID: pluginViewerPluginID,
		PluginViewerID:       pluginViewerID,
		PluginViewerEditable: pluginViewerEditable,
		HTMLPreviewRev:       htmlRev,
		SavedText:            savedText,
		DiskFingerprint:      diskFP,
		FileSize:             fileSize,
		BlockedReason:        cf.Reason,
		Zoom:                 1.0,
		ZoomFitMode:          true,
		PreviewBytes:         previewBytes,
	}
	if isSVG {
		if !hasSource {
			if len(cf.PreviewBytes) > 0 {
				s.Source.Text = string(cf.PreviewBytes)
			} else if !preloaded && cf.Kind == model.OpenKindPreview && (cf.RawSize == 0 || cf.RawSize <= files.PreviewLimit) {
				if raw, over, err := files.ReadBoundedRegular(path, files.PreviewLimit); err == nil && !over {
					s.Source.Text = string(raw)
				}
			}
		}
		if len(s.Source.Text) <= svgAsyncParseThreshold {
			s.reparseSVG()
		}
	}
	return s
}

const svgAsyncParseThreshold = 64 * 1024

func (s *TabSurface) reparseSVG() {
	text := s.Source.Text
	s.svgMu.Lock()
	if s.SVGParsed && s.SVGText == text {
		s.svgMu.Unlock()
		return
	}
	s.svgParseGen++
	gen := s.svgParseGen
	s.SVGParsed = true
	s.SVGText = text
	onRedraw := s.OnRedraw
	if len(text) > svgAsyncParseThreshold && onRedraw != nil && !testing.Testing() && !blockui.IsProbeEnabled() {
		s.svgMu.Unlock()
		go func(raw string, myGen uint64) {
			parsed, err := ui.ParseSVG([]byte(raw))
			s.svgMu.Lock()
			if s.svgParseGen == myGen {
				if err == nil {
					s.SVGSrc = parsed
				} else {
					s.SVGSrc = nil
				}
			}
			s.svgMu.Unlock()
			onRedraw()
		}(text, gen)
		return
	}
	s.svgMu.Unlock()

	parsed, err := ui.ParseSVG([]byte(text))
	s.svgMu.Lock()
	if s.svgParseGen == gen {
		if err == nil {
			s.SVGSrc = parsed
		} else {
			s.SVGSrc = nil
		}
	}
	s.svgMu.Unlock()
}

func (s *TabSurface) ensureImageLoaded() {
	s.imgMu.Lock()
	if s.ImgLoaded || s.ImgLoading {
		s.imgMu.Unlock()
		return
	}
	onRedraw := s.OnRedraw
	path := s.Path
	preBytes := s.PreviewBytes
	loadImage := func() (ui.ImageSource, string) {
		raw := preBytes
		if len(raw) == 0 {
			var over bool
			var err error
			raw, over, err = files.ReadBoundedRegular(path, files.PreviewLimit)
			if err != nil {
				return nil, err.Error()
			}
			if over {
				return nil, theme.Tr("文件超过预览大小上限", "File exceeds preview size limit")
			}
		}
		decoded, decErr := ui.DecodeImage(raw)
		if decErr != nil {
			return nil, decErr.Error()
		}
		return decoded, ""
	}
	if onRedraw != nil && !testing.Testing() && !blockui.IsProbeEnabled() {
		s.ImgLoading = true
		s.imgMu.Unlock()
		go func() {
			src, errStr := loadImage()
			s.imgMu.Lock()
			s.ImgLoading = false
			s.ImgLoaded = true
			s.ImgSrc = src
			s.ImgErr = errStr
			s.PreviewBytes = nil
			s.imgMu.Unlock()
			onRedraw()
		}()
		return
	}
	s.ImgLoaded = true
	s.imgMu.Unlock()

	src, errStr := loadImage()
	s.imgMu.Lock()
	s.ImgSrc = src
	s.ImgErr = errStr
	s.PreviewBytes = nil
	s.imgMu.Unlock()
}

// IsPluginViewer reports whether this surface is handled by a plugin file viewer.
func (s *TabSurface) IsPluginViewer() bool {
	return s != nil && s.PluginViewerPluginID != "" && s.PluginViewerID != ""
}

// UsesWebViewPreview reports whether this surface renders its preview inside a WebView.
func (s *TabSurface) UsesWebViewPreview() bool {
	if s == nil || s.Kind == model.OpenKindBlocked {
		return false
	}
	if s.IsPluginViewer() {
		return true
	}
	if s.IsHTML {
		return !s.HTMLShowSource || !s.HasSource
	}
	if s.IsVideo {
		return false
	}
	if s.IsPDF {
		return !pdf.NativeSupported()
	}
	if s.IsAudio {
		return true
	}
	if s.IsSVG {
		return !s.SVGShowSource || !s.HasSource
	}
	if s.Kind == model.OpenKindPreview {
		return files.IsAnimatedImagePath(s.Path) || s.FileSize > 4*1024*1024
	}
	return false
}

// TitlebarSurface maps this tab surface to its contextual titlebar tool set.
func (s *TabSurface) TitlebarSurface() TitlebarSurfaceKind {
	if s == nil {
		return SurfaceEmpty
	}
	switch s.Kind {
	case model.OpenKindBlocked:
		return SurfaceBlocked
	case model.OpenKindPreview:
		if s.IsPluginViewer() || s.IsVideo || s.IsAudio || s.IsPDF {
			return SurfaceMediaPreview
		}
		if s.IsSVG {
			return SurfaceSVG
		}
		if s.IsHTML {
			return SurfaceHTML
		}
		return SurfaceImagePreview
	case model.OpenKindSource:
		if s.IsSVG {
			return SurfaceSVG
		}
		if s.IsHTML {
			return SurfaceHTML
		}
		return SurfaceCode
	default:
		return SurfaceNote
	}
}

// IsEditableSource reports whether this surface carries editable text source.
func (s *TabSurface) IsEditableSource() bool {
	if s == nil || s.Source.ReadOnly {
		return false
	}
	return s.HasSource && (s.Kind == model.OpenKindSource || (s.Kind == model.OpenKindPreview && (s.IsSVG || s.IsHTML)))
}

// ShowsSource reports whether the surface currently displays its code editor
// rather than a preview.
func (s *TabSurface) ShowsSource() bool {
	switch {
	case s == nil || !s.HasSource || s.Kind == model.OpenKindBlocked:
		return false
	case s.IsSVG:
		return s.SVGShowSource
	case s.IsHTML:
		return s.HTMLShowSource
	default:
		return s.Kind == model.OpenKindSource
	}
}

// IsDirty reports whether an editable source surface differs from its saved disk text.
func (s *TabSurface) IsDirty() bool {
	if s != nil && s.IsPluginViewer() {
		return s.PluginViewerDirty.Load()
	}
	if !s.IsEditableSource() {
		return false
	}
	// Callers may hold Workspace.mu, so a finished save is never applied here:
	// until the UI applies it, the surface simply counts as dirty.
	if s.hasUnsettledSave() {
		return true
	}
	if s.code != nil && s.code.Buffer != nil {
		return s.code.Buffer.Modified()
	}
	if len(s.Source.Text) != len(s.SavedText) {
		return true
	}
	return s.Source.Text != s.SavedText
}

// ZoomPctString returns the formatted zoom percentage (e.g. "100%").
func (s *TabSurface) ZoomPctString() string {
	if s == nil || s.Zoom <= 0 {
		return "100%"
	}
	z := s.Zoom
	if s.ZoomFitMode && s.FitScale > 0 {
		z = s.FitScale
	}
	return fmt.Sprintf("%d%%", int(z*100+0.5))
}

// previewCaptionH is the height of the caption row (filename + dimensions badge)
// under an image preview plus the gap above it.
const (
	previewCaptionH    float32 = 20 + theme.Space10
	previewCaptionMinW float32 = 160
)

// previewStageSize returns the preview stage's own size from the previous frame:
// the pane between the sidebar and any side panels, not the whole window. Before
// the first layout it falls back to the window size.
func previewStageSize(stage ui.Element) (float32, float32) {
	c := ui.Current()
	if b := stage.LayoutBounds(); b.W > 0 && b.H > 0 {
		return b.W, b.H
	}
	return blockui.WindowSize(c)
}

// fitPreviewScale returns the scale that fits an iw×ih preview inside a stage of
// stageW×stageH (padded by Space24, inside a card padded by cardPad with a 1px
// border, above a caption of captionH). Fit only shrinks, never enlarges.
func fitPreviewScale(iw, ih, stageW, stageH, cardPad, captionH float32) float32 {
	if iw <= 0 || ih <= 0 {
		return 1
	}
	chrome := 2*theme.Space24 + 2*(cardPad+1)
	availW := max(stageW-chrome, 1)
	availH := max(stageH-chrome-captionH, 1)
	return min(float32(1), min(availW/iw, availH/ih))
}

// ZoomStep multiplies preview zoom and exits Fit mode.
func (s *TabSurface) ZoomStep(factor float32) {
	if s == nil {
		return
	}
	if s.IsPDF && pdf.NativeSupported() {
		base := s.pdf.lastScale
		if base <= 0 {
			base = s.Zoom
		}
		if base <= 0 {
			base = 1.0
		}
		s.setPDFZoomManual(base * factor)
		return
	}
	base := s.Zoom
	if s.ZoomFitMode && s.FitScale > 0 {
		base = s.FitScale
	}
	z := base * factor
	if z < 0.1 {
		z = 0.1
	}
	if z > 8.0 {
		z = 8.0
	}
	s.Zoom = z
	s.ZoomFitMode = false
}

// ZoomActual resets zoom to 100% (1:1).
func (s *TabSurface) ZoomActual() {
	if s == nil {
		return
	}
	if s.IsPDF && pdf.NativeSupported() {
		s.setPDFZoomManual(1.0)
		return
	}
	s.Zoom = 1.0
	s.ZoomFitMode = false
}

// ZoomFit enables Fit-to-viewport mode.
func (s *TabSurface) ZoomFit() {
	if s == nil {
		return
	}
	if s.IsPDF && pdf.NativeSupported() {
		s.setPDFZoomFit(pdfZoomFitWidth)
		return
	}
	s.Zoom = 1.0
	s.ZoomFitMode = true
}

// IsPreviewZoomActive reports whether this surface is currently displaying a zoomable image, SVG, or native PDF preview.
func (s *TabSurface) IsPreviewZoomActive() bool {
	if s == nil {
		return false
	}
	if s.IsVideo || s.IsAudio || s.IsHTML {
		return false
	}
	if s.IsPDF {
		return pdf.NativeSupported()
	}
	if s.IsSVG {
		return !s.SVGShowSource || !s.HasSource
	}
	return s.Kind == model.OpenKindPreview
}

// HandlePreviewZoom applies a zoom shortcut when this surface is showing an image, SVG, or native PDF preview.
// A zero delta restores the actual size.
func (s *TabSurface) HandlePreviewZoom(delta int) bool {
	if !s.IsPreviewZoomActive() {
		return false
	}
	if s.IsPDF {
		return s.handlePDFZoom(delta)
	}
	switch {
	case delta > 0:
		s.ZoomStep(1.2)
	case delta < 0:
		s.ZoomStep(1.0 / 1.2)
	default:
		s.ZoomActual()
	}
	return true
}

// SourceStatusLabel returns an exceptional status notice (e.g. read-only preview
// or transient error/status message) for titlebar display. Routine language and
// encoding metadata stay hidden to keep the titlebar uncluttered.
func (s *TabSurface) SourceStatusLabel() string {
	if s == nil {
		return ""
	}
	s.applyPendingSaveResult()
	if s.StatusMsg != "" {
		return s.StatusMsg
	}
	if s.Source.ReadOnly {
		return theme.Tr("只读（大文件）", "Read-only (large file)")
	}
	if s.Kind == model.OpenKindPreview && (s.IsSVG || s.IsHTML) && !s.HasSource {
		return theme.Tr("只读预览", "Read-only")
	}
	return ""
}

// Render draws the non-Markdown file surface inside the main workspace column.
// Preview top clearance belongs to the scroll contents when the titlebar overlays it.
func (s *TabSurface) Render(

	previewTop float32,
	onReveal func(path string),
	onOpenExternal func(path string),
) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	previewBG := pal.Shell
	if glassShell {
		previewBG = pal.Paper
	}
	switch {
	case s.Kind == model.OpenKindBlocked:
		box := blockui.EmptyStage(pal.Paper, theme.EmptyStateWidth, func() {
			icons.Mascot(icons.MascotReadError, theme.EmptyMascotSize)
			blockui.EmptyHeading(filepath.Base(s.Path))
			reason := s.BlockedReason
			if reason == "" {
				reason = theme.Tr("此文件为二进制或超出编辑器大小限制，无法作为文本打开。", "This file is binary or exceeds the editor size limit.")
			}
			lead := blockui.EmptyLead(reason).Style(style.MaxWidth(theme.EmptyActionWidth))
			actions := ui.Row().Style(style.Gap(theme.Space8), style.Align(style.Center), style.Wrap(true), style.Margin(theme.Space20, 0, 0, 0))
			if glassShell {
				lead.Style(style.MinWidth(0), style.Wrap(true))
				blockui.GroupCardSurface(actions).Style(style.Padding(theme.Space8))
			}
			actions.Children(func() {
				icRev := icons.FolderReveal
				revBtn := blockui.ActionButton("blocked-reveal", revealFileLabel(), &icRev, blockui.ButtonSecondary, false)
				revBtn.OnClick(func() {
					if onReveal != nil {
						onReveal(s.Path)
					}
				})
				icExt := icons.LinkOpen
				openBtn := blockui.ActionButton("blocked-open-external", theme.Tr("用默认应用打开", "Open in Default App"), &icExt, blockui.ButtonSecondary, false)
				openBtn.OnClick(func() {
					if onOpenExternal != nil {
						onOpenExternal(s.Path)
					}
				})
			})
		}).Key("blocked-file-view")
		blockui.Probe(box, "blocked-file-view")

	case s.IsSVG:
		if !s.SVGShowSource || !s.HasSource {
			if s.IsDirty() {
				_ = s.saveSource()
			}
			s.reparseSVG()
			stage := blockui.ScrollBoth().Key("svg-preview-stage").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(previewBG))
			blockui.Probe(stage, "svg-preview-stage")
			stage.Children(func() {
				vpW, vpH := previewStageSize(stage)
				ui.Column().Style(style.MinWidth(vpW), style.MinHeight(vpH), style.Padding(theme.Space24+previewTop, theme.Space24, theme.Space24, theme.Space24), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space12)).Children(func() {
					card := ui.Column().Style(style.Padding(theme.Space24), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space10))
					if glassShell {
						blockui.GroupCardSurface(card)
					} else {
						blockui.Elevate(card.Style(style.Radius(theme.RadiusXL), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.Hairline)), theme.ElevationDialog)
					}
					card.Children(func() {
						s.svgMu.Lock()
						svgSrc := s.SVGSrc
						s.svgMu.Unlock()
						if svgSrc != nil {
							iw, ih := ui.ImageSize(svgSrc)
							if iw <= 0 {
								iw = 240
							}
							if ih <= 0 {
								ih = 240
							}
							drawW, drawH := iw*s.Zoom, ih*s.Zoom
							if s.ZoomFitMode {
								scale := fitPreviewScale(iw, ih, vpW, vpH-previewTop, theme.Space24, 0)
								s.FitScale = scale
								drawW, drawH = iw*scale, ih*scale
							}
							ui.Image(svgSrc).Style(style.Width(max(drawW, 4)), style.Height(max(drawH, 4)))
						} else {
							icons.Duo(icons.FileSvg, 42, true)
							ui.Text(theme.Tr("SVG 预览不可用，可切换到源码编辑", "SVG preview unavailable — switch to Source")).
								Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
						}
					})
				})
			})
			return
		}
		s.renderSourceEditor()

	case s.IsVideo:
		s.renderVideoPreview(onOpenExternal)

	case s.IsPDF:
		s.renderPDFPreview(previewTop, onReveal, onOpenExternal)

	case s.Kind == model.OpenKindPreview && !s.IsHTML && !s.IsVideo && !s.IsAudio && !s.IsPDF:
		s.ensureImageLoaded()
		stage := blockui.ScrollBoth().Key("image-preview-stage").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(previewBG))
		blockui.Probe(stage, "image-preview-stage")
		stage.Children(func() {
			vpW, vpH := previewStageSize(stage)
			ui.Column().Style(style.MinWidth(vpW), style.MinHeight(vpH), style.Padding(theme.Space24+previewTop, theme.Space24, theme.Space24, theme.Space24), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space12)).Children(func() {
				card := ui.Column().Style(style.Padding(theme.Space16), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space10))
				if glassShell {
					blockui.GroupCardSurface(card)
				} else {
					blockui.Elevate(card.Style(style.Radius(theme.RadiusXL), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.Hairline)), theme.ElevationDialog)
				}
				card.Children(func() {
					s.imgMu.Lock()
					imgSrc := s.ImgSrc
					imgErr := s.ImgErr
					s.imgMu.Unlock()
					if imgSrc != nil {
						iw, ih := ui.ImageSize(imgSrc)
						if iw <= 0 {
							iw = 320
						}
						if ih <= 0 {
							ih = 240
						}
						drawW, drawH := iw*s.Zoom, ih*s.Zoom
						if s.ZoomFitMode {
							scale := fitPreviewScale(iw, ih, vpW, vpH-previewTop, theme.Space16, previewCaptionH)
							s.FitScale = scale
							drawW, drawH = iw*scale, ih*scale
						}
						img := imgSrc
						ui.Image(func() ui.ImageSource { return img }).Style(style.Width(max(drawW, 4)), style.Height(max(drawH, 4)))
						captionW := max(drawW, previewCaptionMinW)
						// TODO(mygo 1.0): .Width(captionW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(captionW), style.Height(20), style.Gap(theme.Space8), style.Align(style.Center)).Children(func() {
							// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(filepath.Base(s.Path)).
								Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
							ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(func() {
								blockui.MetaBadge(fmt.Sprintf("%d×%d", int(iw), int(ih)))
							})
						})
					} else {
						icons.Duo(icons.Image, 48, true)
						// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(filepath.Base(s.Path)).Style(style.FontSize(theme.FontTitle), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text))
						if imgErr != "" {
							// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(imgErr).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
						}
					}
				})
			})
		})

	default: // OpenKindSource (HTML, JSON, code, plain text)
		s.renderSourceEditor()
	}
}

func formatSnapshotTime(ts int64, format string) string {
	var tm time.Time
	if ts > 1e11 {
		tm = time.UnixMilli(ts)
	} else {
		tm = time.Unix(ts, 0)
	}
	return tm.Local().Format(format)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// PageHistoryView manages the full-window Page History stage (`app_history_view.rs` 1:1).
type PageHistoryView struct {
	Open             bool
	NotePath         string
	CurrentText      string
	IsReadOnly       bool
	ExternalConflict bool
	Entries          []model.HistorySnapshot
	SelectedID       string
	SelectedText     string
	DiffLines        []model.DiffLine
	Mode             string // "diff" or "clean"
	ConfirmOpen      bool
	ErrorMsg         string

	lastStatCheck   time.Time
	lastStatMod     time.Time
	lastStatSize    int64
	hasStat         bool
	cleanCachedText string
	cleanCachedDoc  *model.Doc
	previewScroll   *ui.ScrollState
	timelineScroll  *ui.ScrollState
	revealSelected  bool
	diffHeights     []float32
	diffPrefix      []float32
	diffWidthBucket int
	diffCacheID     string
}

// HistoryToast represents the undoable toast card docked at the top-right of the note pane after restoring a snapshot.
type HistoryToast struct {
	Active              bool
	NotePath            string
	Message             string
	UndoContent         string
	RestoredFingerprint int64
	CanUndo             bool
}

// OpenForNote opens the full-window Page History stage for `notePath`.
func (h *PageHistoryView) OpenForNote(
	notePath, currentText string,
	entries []model.HistorySnapshot,
	loadSnap func(id string) (string, error),
	diffFn func(oldText, newText string) []model.DiffLine,
) {
	h.Open = true
	h.NotePath = notePath
	h.CurrentText = currentText
	h.IsReadOnly = false
	h.hasStat = false
	h.lastStatCheck = time.Time{}
	if info, err := os.Stat(notePath); err == nil {
		if info.Mode().Perm()&0o200 == 0 {
			h.IsReadOnly = true
		}
		h.lastStatMod = info.ModTime()
		h.lastStatSize = info.Size()
		h.hasStat = true
		h.lastStatCheck = time.Now()
	}
	h.ExternalConflict = false
	h.Entries = append([]model.HistorySnapshot(nil), entries...)
	if h.Mode == "" {
		h.Mode = "diff"
	}
	h.ConfirmOpen = false
	h.ErrorMsg = ""
	h.SelectedID = ""
	h.SelectedText = ""
	h.DiffLines = nil
	h.cleanCachedText = ""
	h.cleanCachedDoc = nil
	h.previewScroll = ui.NewScrollState()
	h.timelineScroll = ui.NewScrollState()
	h.revealSelected = false
	h.diffHeights = nil
	h.diffPrefix = nil
	h.diffWidthBucket = 0
	h.diffCacheID = ""
	if len(h.Entries) > 0 {
		h.SelectVersion(h.Entries[0].ID, loadSnap, diffFn)
	}
}

// CheckExternalConflict checks whether the underlying file on disk changed since Page History was opened.
func (h *PageHistoryView) CheckExternalConflict() bool {
	if !h.Open || h.NotePath == "" {
		return false
	}
	if h.ExternalConflict {
		return true
	}
	now := time.Now()
	if !testing.Testing() && !blockui.IsProbeEnabled() && !h.lastStatCheck.IsZero() && now.Sub(h.lastStatCheck) < 1500*time.Millisecond {
		return h.ExternalConflict
	}
	h.lastStatCheck = now
	if info, err := os.Stat(h.NotePath); err == nil {
		if h.hasStat && info.ModTime().Equal(h.lastStatMod) && info.Size() == h.lastStatSize {
			return h.ExternalConflict
		}
		h.lastStatMod = info.ModTime()
		h.lastStatSize = info.Size()
		h.hasStat = true
	}
	diskTxt, _, err := files.ReadNote(h.NotePath)
	if err == nil && diskTxt != h.CurrentText {
		h.ExternalConflict = true
	}
	return h.ExternalConflict
}

// Close exits the full-window Page History stage.
func (h *PageHistoryView) Close() {
	h.Open = false
	h.ConfirmOpen = false
}

// SelectVersion loads and diffs a snapshot by ID.
func (h *PageHistoryView) SelectVersion(
	id string,
	loadSnap func(id string) (string, error),
	diffFn func(oldText, newText string) []model.DiffLine,
) {
	h.SelectedID = id
	h.ConfirmOpen = false
	if loadSnap == nil || id == "" {
		h.SelectedText = ""
		h.DiffLines = nil
		return
	}
	txt, err := loadSnap(id)
	if err != nil {
		h.ErrorMsg = err.Error()
		h.SelectedText = ""
		h.DiffLines = nil
		return
	}
	h.ErrorMsg = ""
	h.SelectedText = txt
	if diffFn != nil {
		h.DiffLines = diffFn(h.CurrentText, txt)
	}
}

// Navigate steps up (-1) or down (+1) in the snapshot timeline.
func (h *PageHistoryView) Navigate(
	delta int,
	loadSnap func(id string) (string, error),
	diffFn func(oldText, newText string) []model.DiffLine,
) {
	if len(h.Entries) == 0 || h.ConfirmOpen {
		return
	}
	cur := 0
	for i, e := range h.Entries {
		if e.ID == h.SelectedID {
			cur = i
			break
		}
	}
	next := cur + delta
	if next < 0 {
		next = 0
	}
	if next >= len(h.Entries) {
		next = len(h.Entries) - 1
	}
	if h.Entries[next].ID != h.SelectedID {
		h.SelectVersion(h.Entries[next].ID, loadSnap, diffFn)
		h.revealSelected = true
	}
}

func (h *PageHistoryView) selectedTimestamp() string {
	for _, e := range h.Entries {
		if e.ID == h.SelectedID {
			return formatSnapshotTime(e.Timestamp, "2006-01-02 15:04:05")
		}
	}
	return ""
}

// Render renders the full-window Page History stage (40px titlebar + split diff/clean preview + timeline + confirm dialog).
func (h *PageHistoryView) Render(

	onBack func(),
	onSelect func(id string),
	onNavigate func(delta int),
	onRetry func(),
	onConfirmRestore func(snapID, content string),
) {
	c := ui.Current()
	pal := theme.Ocean()
	tb := blockui.TitleBar()
	vpW, _ := blockui.WindowSize(c)
	if vpW <= 0 {
		vpW = 1100
	}
	narrowHist := vpW < 780
	leftLead := float32(12)
	if blockui.MacTrafficLightClear() {
		leftLead = max(82, tb.Left+12)
	}
	trailingPad := float32(12)
	if !theme.IsMacOS() && tb.Right > 0 {
		trailingPad = tb.Right + 8
	}

	root := ui.Column().Key("history-view").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(pal.Paper))
	blockui.Probe(root, "history-view")
	ui.Shortcut(0, ui.KeyEscape, func() {
		if h.ConfirmOpen {
			h.ConfirmOpen = false
			blockui.Invalidate()
		} else if onBack != nil {
			onBack()
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		if onNavigate != nil {
			onNavigate(-1)
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		if onNavigate != nil {
			onNavigate(1)
		}
	})

	root.Children(func() {
		// 1. Dedicated 40px Page History Titlebar.
		glassShell := theme.GlassShellEnabled()
		bar := ui.Row().Style(style.Width(style.Fill), style.Height(TitlebarHeight), style.NoShrink(true), style.Align(style.Center))
		if !glassShell {
			bar.Style(style.Background(pal.Shell), style.BorderWidth(0, 0, 1, 0), style.BorderColor(pal.SidebarBorder))
		}
		bar.Children(func() {
			left := ui.Row().Style(style.Height(style.Fill), style.NoShrink(true), style.Padding(0, 12, 0, leftLead), style.Align(style.Center), style.Gap(8)).DragWindow()
			if !glassShell {
				left.Style(style.BorderWidth(0, 1, 0, 0), style.BorderColor(pal.SidebarBorder))
			}
			left.Children(func() {
				backBtn := blockui.IconButton(icons.ArrowLeft, blockui.IconButtonOptions{
					ID:      "history-back",
					Tooltip: theme.Tr("返回", "Back"),
				})
				backBtn.OnClick(func() {
					if onBack != nil {
						onBack()
					}
				})
			})

			center := ui.Row().Style(style.Grow(1), style.MinWidth(16), style.Height(style.Fill), style.Padding(0, 12, 0, 12), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(10), style.Overflow(style.Clip)).DragWindow()
			blockui.Probe(center, "history-titlebar-drag")
			center.Children(func() {
				noteName := noteDisplayTitle(h.NotePath, false)
				pill := ui.Row().Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space10, 0, theme.Space10), style.MaxWidth(360), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space8), style.Radius(theme.RadiusMD), style.Background(pal.Selected), style.BorderWidth(1), style.BorderColor(pal.Hairline))
				pill.Children(func() {
					ui.Text(noteName).
						Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(func() {
						blockui.MetaBadge(theme.Tr("历史", "History"))
					})
				})
				ts := h.selectedTimestamp()
				if ts != "" && !narrowHist {
					ui.Text(ts).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.Shrink(2), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				}
			})

			right := ui.Row().Style(style.Height(style.Fill), style.NoShrink(true), style.Padding(0, trailingPad, 0, 0), style.Align(style.Center), style.Gap(8))
			right.Children(func() {
				modeIdx := 0
				if h.Mode == "clean" {
					modeIdx = 1
				}
				blockui.SegmentedControlWithOptions("history-mode-seg", &modeIdx, []blockui.SegmentOption{
					{ID: "history-mode-diff", Label: theme.Tr("差异对比", "Diff")},
					{ID: "history-mode-clean", Label: theme.Tr("阅读视图", "Clean")},
				}, blockui.SegmentedControlOptions{
					OnChange: func(next int) {
						if next == 1 {
							h.Mode = "clean"
						} else {
							h.Mode = "diff"
						}
						blockui.Invalidate()
					},
				})

				canRestore := h.SelectedID != "" && !h.IsReadOnly && !h.ExternalConflict && h.ErrorMsg == "" && h.SelectedText != h.CurrentText
				restoreHint := theme.Tr("恢复此版本", "Restore this version")
				switch {
				case h.IsReadOnly:
					restoreHint = theme.Tr("此页面只读，无法恢复。", "This page is read-only; cannot restore.")
				case h.ExternalConflict:
					restoreHint = theme.Tr("页面已更新，请重新对比。", "Page has been updated externally; please re-diff.")
				case h.SelectedID != "" && h.SelectedText == h.CurrentText:
					restoreHint = theme.Tr("与当前版本内容相同", "Identical to current version")
				}
				histIc := icons.History
				resBtn := blockui.ActionButton(
					"history-restore",
					theme.Tr("恢复此版本", "Restore Version"),
					&histIc,
					blockui.ButtonPrimary,
					!canRestore || h.ConfirmOpen,
				)
				if restoreHint != "" {
					blockui.Tooltip(resBtn, restoreHint)
				}
				resBtn.OnClick(func() {
					if canRestore {
						h.ConfirmOpen = true
						blockui.Invalidate()
					}
				})
			})
		})

		// 2. Split body: Left preview + Right 268px timeline sidebar.
		if !h.CheckExternalConflict() {
			pollDelay := 1500 * time.Millisecond
			if testing.Testing() {
				pollDelay = 16 * time.Millisecond
			}
			var cancel func()
			var arm func()
			stopped := false
			arm = func() {
				cancel = c.After(pollDelay, func() {
					if stopped || !h.Open {
						return
					}
					if h.CheckExternalConflict() {
						blockui.InvalidateNow(c)
						return
					}
					arm()
				})
			}
			arm()
			ui.OnCleanup(func() {
				stopped = true
				if cancel != nil {
					cancel()
				}
			})
		}
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
			leftWrap := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Background(pal.Paper))
			leftWrap.Children(func() {
				if h.ExternalConflict {
					bannerMarginX := float32(28)
					if narrowHist {
						bannerMarginX = 16
					}
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Margin(12, bannerMarginX, 0, bannerMarginX), style.Padding(10, 12, 10, 14), style.Radius(theme.RadiusMD), style.Background(pal.Shell), style.BorderWidth(1), style.BorderColor(pal.Hairline), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(12)).Children(func() {
						ui.Text(theme.Tr("页面已更新，请重新对比。", "Page has been updated externally; please re-diff.")).
							Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0))
						refIc := icons.Refresh
						reBtn := blockui.ActionButton("history-error-action", theme.Tr("重新对比", "Re-diff"), &refIc, blockui.ButtonSecondary, false)
						reBtn.OnClick(func() {
							if onRetry != nil {
								onRetry()
							}
						})
					})
				}

				previewPadX := float32(36)
				if narrowHist {
					previewPadX = 20
				}
				if h.previewScroll == nil {
					h.previewScroll = ui.NewScrollState()
				}
				previewCol := blockui.Scroll(h.previewScroll).Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(28, previewPadX, 40, previewPadX), style.Background(pal.Paper))
				blockui.Probe(previewCol, "history-preview")
				previewBounds := previewCol.Bounds()
				codeFont := theme.ResolvedCodeFont()
				edFont := theme.ResolvedEditorFont()
				previewCol.Children(func() {
					inner := ui.Column().Key("history-stage:"+h.Mode+":"+h.SelectedID).Style(style.Width(style.Fill), style.MaxWidth(672), style.Gap(8), style.Margin(0, 0, 0, 0), blockui.SurfaceStageTransition())
					inner.Children(func() {
						if len(h.Entries) == 0 {
							ui.Column().Style(style.Width(style.Fill), style.Padding(48, 0, 48, 0), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
								icons.Duo(icons.History, 36, true)
								ui.Text(theme.Tr("当前笔记还没有历史版本快照（保存修改后自动生成）", "No history snapshots recorded for this note yet.")).
									Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
							})
							return
						}
						if h.ErrorMsg != "" {
							ui.Column().Style(style.Width(style.Fill), style.Padding(16), style.Radius(theme.RadiusMD), style.Background(pal.DangerSurface), style.Gap(8)).Children(func() {
								ui.Text(h.ErrorMsg).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Danger))
								retryBtn := blockui.BtnRetry("history-retry", blockui.PresetOptions{})
								retryBtn.OnClick(func() {
									if onRetry != nil {
										onRetry()
									}
								})
							})
							return
						}
						if h.Mode == "clean" {
							if h.cleanCachedDoc == nil || h.cleanCachedText != h.SelectedText {
								h.cleanCachedText = h.SelectedText
								h.cleanCachedDoc = markdown.ParseMarkdown(h.SelectedText)
							}
							renderHistoryCleanDoc(h.cleanCachedDoc, edFont, codeFont)
							return
						}
						const estDiffRowPitch float32 = 34
						const diffRowGap float32 = 8
						nDiff := len(h.DiffLines)
						widthBucket := int(previewBounds.W) / 8
						if len(h.diffHeights) != nDiff || h.diffCacheID != h.SelectedID || h.diffWidthBucket != widthBucket {
							h.diffCacheID = h.SelectedID
							h.diffWidthBucket = widthBucket
							h.diffHeights = make([]float32, nDiff)
							h.diffPrefix = make([]float32, nDiff+1)
							for i := 0; i < nDiff; i++ {
								h.diffHeights[i] = estDiffRowPitch
								h.diffPrefix[i+1] = h.diffPrefix[i] + estDiffRowPitch
							}
						}
						firstIdx, lastIdx := 0, nDiff
						if nDiff > 160 && !blockui.IsProbeEnabled() {
							vpH := previewBounds.H
							if vpH <= 0 {
								vpH = 900
							}
							scrollY := max(h.previewScroll.Y(), 0)
							topTarget := max(scrollY-400, 0)
							botTarget := scrollY + vpH + 400
							firstIdx = sort.Search(nDiff, func(i int) bool { return h.diffPrefix[i+1] > topTarget })
							lastIdx = sort.Search(nDiff, func(i int) bool { return h.diffPrefix[i] >= botTarget })
							if lastIdx <= firstIdx {
								lastIdx = min(firstIdx+1, nDiff)
							}
						}
						if firstIdx > 0 {
							ui.Box().Key("hist-diff-top").Style(style.Width(style.Fill), style.Height(max(h.diffPrefix[firstIdx]-diffRowGap, 0)))
						}
						heightChanged := false
						for ix := firstIdx; ix < lastIdx; ix++ {
							dl := h.DiffLines[ix]
							prefix := "  "
							bg := style.Transparent
							fg := pal.Text
							switch dl.Kind {
							case model.DiffInsert:
								prefix = "+ "
								bg = pal.DiffAddBG
								fg = pal.DiffAddFG
							case model.DiffDelete:
								prefix = "- "
								bg = pal.DiffDelBG
								fg = pal.DiffDelFG
							}
							row := ui.Row().Key(fmt.Sprintf("hist-diff-%d", ix)).Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(3, 10, 3, 10), style.Radius(theme.RadiusXS), style.Background(bg))
							row.Children(func() {
								ui.Text(prefix+dl.Text).Style(style.Font(codeFont), style.FontSize(theme.FontBody), style.LineHeight(1.5), style.TextColor(fg), style.Grow(1), style.MinWidth(0))
							})
							if rb := row.Bounds(); rb.H > 0 {
								measured := rb.H + diffRowGap
								if math.Abs(float64(measured-h.diffHeights[ix])) > 0.5 {
									h.diffHeights[ix] = measured
									heightChanged = true
								}
							}
						}
						if heightChanged {
							for i := firstIdx; i < nDiff; i++ {
								h.diffPrefix[i+1] = h.diffPrefix[i] + h.diffHeights[i]
							}
						}
						if lastIdx < nDiff {
							botH := h.diffPrefix[nDiff] - h.diffPrefix[lastIdx]
							ui.Box().Key("hist-diff-bot").Style(style.Width(style.Fill), style.Height(max(botH-diffRowGap, 0)))
						}
					})
				})
			})

			// Right Timeline Sidebar.
			timelineW := float32(268)
			if narrowHist {
				timelineW = 220
			}
			side := ui.Column().Key("history-timeline").Style(style.Width(timelineW), style.NoShrink(true), style.Height(style.Fill), style.Background(pal.Sidebar), style.BorderColor(pal.SidebarBorder), style.BorderWidth(0, 0, 0, 1), blockui.DockedPanelTransition(true))
			blockui.Probe(side, "history-timeline")
			side.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(38), style.Padding(0, 14, 0, 14), style.Align(style.Center), style.Justify(style.SpaceBetween), style.BorderColor(pal.Hairline), style.BorderWidth(0, 0, 1, 0)).Children(func() {
					ui.Textf("%s (%d)", theme.Tr("历史版本", "Snapshots"), len(h.Entries)).
						Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text))
				})
				if h.timelineScroll == nil {
					h.timelineScroll = ui.NewScrollState()
				}
				blockui.Scroll(h.timelineScroll).Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(8)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
						for ix, entry := range h.Entries {
							entry := entry
							sel := entry.ID == h.SelectedID
							rowID := fmt.Sprintf("history-snap-%d", ix)
							lbl := entry.Summary
							if strings.TrimSpace(lbl) == "" {
								lbl = fmt.Sprintf("%d B", entry.Size)
							}
							btn := ui.ButtonBase().Key(rowID).Style(style.Width(style.Fill), style.Padding(8, 10, 8, 10), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer), blockui.CascadeItemTransition(ix, true)).Label(lbl)
							if sel && h.revealSelected {
								btn.ScrollIntoView(ui.ScrollIntoViewOptions{})
								h.revealSelected = false
							}
							rowBG := style.Transparent
							rowBD := style.Transparent
							if sel {
								rowBG = pal.Selected
								rowBD = pal.SelectedBorder
							}
							blockui.AnimateSurfaceColors(btn, rowBG, rowBD, true)
							if !sel {
								btn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
							}
							blockui.TactileCard(btn, false, false, sel, false)
							btn.Children(func() {
								col := ui.Column().Style(style.Width(style.Fill), style.Gap(3))
								col.Children(func() {
									ts := formatSnapshotTime(entry.Timestamp, "01-02 15:04:05")
									ui.Text(ts).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true))
									ui.Text(lbl).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.Ellipsis("…"))
								})
							})
							blockui.Probe(btn, rowID)
							btn.OnClick(func() {
								if onSelect != nil {
									onSelect(entry.ID)
								}
							})
						}
					})
				})
			})
		})
	})

	// 3. Restore confirmation modal overlay.
	title := fmt.Sprintf(theme.Tr("恢复到「%s」？", `Restore to "%s"?`), h.selectedTimestamp())
	blockui.Dialog("history-confirm-modal", title, &h.ConfirmOpen, blockui.ModalLayout{
		Width:    400,
		Centered: true,
		OnClose: func() {
			h.ConfirmOpen = false
			blockui.Invalidate()
		},
	}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(20), style.Gap(14)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text(title).Style(style.FontSize(theme.FontTitle), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text))
				btn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{ID: "history-restore-close", Label: theme.Tr("关闭", "Close")})
				btn.OnClick(func() {
					h.ConfirmOpen = false
					blockui.Invalidate()
				})
			})
			ui.Text(theme.Tr("当前内容会保留在历史中。", "Current content will be retained in history.")).Style(style.FontSize(theme.FontBody), style.TextColor(pal.TextSecondary))
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8)).Children(func() {
				cancelBtn := blockui.BtnCancel("history-cancel-restore", blockui.PresetOptions{})
				cancelBtn.OnClick(func() {
					h.ConfirmOpen = false
					blockui.Invalidate()
				})
				histIc := icons.History
				okBtn := blockui.ActionButton("history-confirm-restore", theme.Tr("确认恢复", "Restore"), &histIc, blockui.ButtonPrimary, false)
				okBtn.OnClick(func() {
					snapID := h.SelectedID
					txt := h.SelectedText
					h.ConfirmOpen = false
					if onConfirmRestore != nil {
						onConfirmRestore(snapID, txt)
					}
					blockui.Invalidate()
				})
			})
		})
	})
}

func renderHistoryCleanMarkdown(rawText, edFont, codeFont string) {
	renderHistoryCleanDoc(markdown.ParseMarkdown(rawText), edFont, codeFont)
}

func renderHistoryCleanDoc(doc *model.Doc, edFont, codeFont string) {
	pal := theme.Ocean()
	if doc == nil || len(doc.Blocks) == 0 {
		ui.Text(theme.Tr("（空笔记）", "(Empty note)")).Style(style.FontSize(theme.FontTitle), style.TextColor(pal.TextSecondary))
		return
	}
	for ix, b := range doc.Blocks {
		blkKey := fmt.Sprintf("hist-clean-blk-%d", ix)
		switch b.Kind {
		case model.BlockDivider:
			ui.Box().Key(blkKey).Style(style.Width(style.Fill), style.Height(1), style.Margin(8, 0, 8, 0), style.Background(pal.Hairline))
		case model.BlockCode, model.BlockRawHTML:
			ui.Box().Key(blkKey).Style(style.Width(style.Fill), style.Padding(10, 14), style.Radius(theme.RadiusSM), style.Background(pal.CodeBlockBG)).Children(func() {
				ui.Text(b.Code).Style(style.Font(codeFont), style.FontSize(theme.FontBody), style.LineHeight(1.5), style.TextColor(pal.Text))
			})
		case model.BlockTable:
			if b.Table != nil && len(b.Table.Rows) > 0 {
				ui.Column().Key(blkKey).Style(style.Width(style.Fill), style.Radius(theme.RadiusSM), style.BorderWidth(1), style.BorderColor(pal.Hairline), style.Overflow(style.Clip)).Children(func() {
					for rIdx, r := range b.Table.Rows {
						rowEl := ui.Row().Style(style.Width(style.Fill))
						if rIdx+1 < len(b.Table.Rows) {
							rowEl.Style(style.BorderWidth(0, 0, 1, 0), style.BorderColor(pal.Hairline))
						}
						if rIdx == 0 {
							rowEl.Style(style.Background(pal.CodeBlockBG))
						}
						rowEl.Children(func() {
							for _, cell := range r {
								ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Padding(6, 10)).Children(func() {
									t := ui.Text(cell.PlainText()).Style(style.FontSize(theme.FontBody), style.TextColor(pal.Text))
									if rIdx == 0 {
										t.Style(style.FontWeight(style.Weight(theme.WeightTitle)))
									}
								})
							}
						})
					}
				})
			}
		case model.BlockQuote, model.BlockCallout:
			txt := b.PlainText()
			if b.Kind == model.BlockCallout && b.Callout != "" {
				txt = fmt.Sprintf("[%s] %s", b.Callout, txt)
			}
			ui.Box().Key(blkKey).Style(style.Width(style.Fill), style.Padding(6, 12, 6, 14), style.BorderColor(pal.Accent), style.Background(pal.CodeBlockBG), style.Radius(theme.RadiusXS), style.BorderWidth(0, 0, 0, 3)).Children(func() {
				t := ui.Text(txt).Style(style.FontSize(theme.FontTitle), style.LineHeight(1.6), style.TextColor(pal.Text))
				if edFont != "" {
					t.Style(style.Font(edFont))
				}
			})
		default:
			fs, fw := float32(16), 400
			switch b.Kind {
			case model.BlockHeading1:
				fs, fw = 28, 700
			case model.BlockHeading2:
				fs, fw = 22, 650
			case model.BlockHeading3:
				fs, fw = 19, 600
			case model.BlockHeading4, model.BlockHeading5, model.BlockHeading6:
				fs, fw = 17, 600
			}
			prefix := ""
			switch b.Kind {
			case model.BlockBullet:
				prefix = "• "
			case model.BlockNumbered:
				prefix = "1. "
			case model.BlockTodo:
				if b.Checked {
					prefix = "☑ "
				} else {
					prefix = "☐ "
				}
			}
			txt := prefix + b.PlainText()
			if strings.TrimSpace(txt) == "" {
				ui.Box().Key(blkKey).Style(style.Height(10))
			} else {
				t := ui.Text(txt).Key(blkKey).Style(style.FontSize(fs), style.FontWeight(style.Weight(fw)), style.LineHeight(1.55), style.TextColor(pal.Text))
				if edFont != "" {
					t.Style(style.Font(edFont))
				}
			}
		}
	}
}

// RenderBanner registers the post-restore undo toast in the editor's top-right corner dock.
func (t *HistoryToast) RenderBanner(colW float32, onUndo func(), onDismiss func()) {
	if t == nil || !t.Active {
		return
	}
	blockui.RegisterCornerDockItem(blockui.CornerDockEditor, blockui.CornerDockItem{
		Key:   "history-toast",
		Order: blockui.CornerDockOrderToast + 1,
		Render: func() {
			pal := theme.Ocean()
			glassShell := theme.GlassShellEnabled()
			minW, maxW := blockui.ToastWidthBounds(colW)
			card := ui.Row().Key("history-toast").
				Style(style.MinWidth(minW), style.MaxWidth(maxW), style.MinHeight(theme.ToastBannerPillMinHeight), style.Padding(theme.Space6, theme.Space8, theme.Space6, theme.Space12), style.Gap(theme.Space8), style.Align(style.Center), blockui.ToastBannerTransition())
			blockui.FloatingSurface(card, blockui.FloatingPopover)
			if glassShell {
				card.Style(style.Radius(theme.RadiusPill))
			} else {
				card.Style(style.BorderWidth(1), style.BorderColor(pal.MenuBorder))
			}
			blockui.Probe(card, "history-toast")
			card.Children(func() {
				ui.Text(t.Message).
					Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(

						theme.WeightControl)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.MaxLines(2))
				ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(theme.Space8)).Children(func() {
					if t.CanUndo {
						undoIc := icons.TbReset
						undoBtn := blockui.ActionButtonWithOptions(blockui.ActionButtonOptions{
							ID:          "history-toast-undo",
							Label:       theme.Tr("撤销恢复", "Undo Restore"),
							Leading:     &undoIc,
							Style:       blockui.ButtonSecondary,
							CompactText: true,
							Pill:        glassShell,
							Height:      theme.ToastBannerActionHeight,
							PaddingX:    theme.Space10,
						})
						undoBtn.OnClick(func() {
							if onUndo != nil {
								onUndo()
							}
						})
					}
					closeRadius := theme.RadiusSM
					if glassShell {
						closeRadius = theme.RadiusPill
					}
					closeBtn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{
						ID:       "history-toast-dismiss",
						Variant:  blockui.IconPlain,
						Size:     theme.ToastBannerCloseSize,
						Radius:   closeRadius,
						IconSize: theme.IconMicro,
						Label:    theme.Tr("关闭提示", "Dismiss"),
					})
					closeBtn.OnClick(func() {
						if onDismiss != nil {
							onDismiss()
						}
					})
				})
			})
		},
	})
}
