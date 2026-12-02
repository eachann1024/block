package markdown

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"block/internal/media"
	"block/internal/model"
	"block/internal/theme"

	"github.com/egoist/mygo/ui"
)

const (
	fileKindVideo   = "video"
	fileKindAudio   = "audio"
	fileKindPDF     = "pdf"
	fileKindDoc     = "doc"
	fileKindSheet   = "sheet"
	fileKindSlide   = "slide"
	fileKindArchive = "archive"
	fileKindCode    = "code"
	fileKindImage   = "image"
	fileKindOther   = "other"
)

func buildFileCard(b *model.Block, notePath string, bx, by, avail float32, pal PaperThemeSpec) paintedBlock {
	kind, ext := classifyFileCard(b.ImageSrc)
	name := resolveFileCardName(b.ImageAlt, b.ImageSrc)
	info := resolveFileCardInfo(notePath, b.ImageSrc)

	accent := fileCardAccent(kind, pal)
	cardBG := pal.CodeBG
	if cardBG.A == 0 {
		cardBG = pal.InnerCanvas
	}
	borderCol := pal.CodeBorder
	if borderCol.A == 0 {
		borderCol = pal.Divider
	}
	titleCol := pal.Title
	if titleCol.A == 0 {
		titleCol = pal.Text
	}
	secCol := pal.Secondary
	if secCol.A == 0 {
		secCol = pal.Text
	}

	const (
		padX     float32 = 14
		padY     float32 = 12
		iconSize float32 = 44
		iconGap  float32 = 14
		minH     float32 = 68
	)

	rightReserve := float32(0)
	if kind == fileKindVideo || kind == fileKindAudio {
		rightReserve = 48
	}

	textX := bx + padX + iconSize + iconGap
	textMaxW := maxFloat32(avail-padX*2-iconSize-iconGap-rightReserve, 80)

	nameFont := ui.Font{Family: pal.BodyFamily, Size: 14.5, Weight: 600, LineHeight: 1.35}
	nameSpan := ui.Span{Text: name, Font: pal.BodyFamily, Size: 14.5, Weight: 600}
	nameLay := ui.ShapeRichTextWith([]ui.Span{nameSpan}, nameFont, ui.TextShape{Width: textMaxW})
	_, nameH := nameLay.Size()

	extFont := ui.Font{Family: fontMono, Size: 10.5, Weight: 700, LineHeight: 1.2}
	extSpan := ui.Span{Text: ext, Font: fontMono, Size: 10.5, Weight: 700, LetterSpacing: 0.5}
	extLay := ui.ShapeRichTextWith([]ui.Span{extSpan}, extFont, ui.TextShape{Width: 90})
	extW, extH := extLay.Size()

	pillW := extW + 12
	pillH := maxFloat32(extH+4, 18)

	var infoLay *ui.TextLayout
	var infoH float32
	if info != "" {
		infoMaxW := maxFloat32(textMaxW-pillW-8, 60)
		infoFont := ui.Font{Family: pal.BodyFamily, Size: 12, LineHeight: 1.35}
		infoSpan := ui.Span{Text: info, Font: pal.BodyFamily, Size: 12}
		infoLay = ui.ShapeRichTextWith([]ui.Span{infoSpan}, infoFont, ui.TextShape{Width: infoMaxW})
		_, infoH = infoLay.Size()
	}

	metaRowH := maxFloat32(pillH, infoH)
	contentH := nameH + 6 + metaRowH
	cardH := maxFloat32(contentH+padY*2, minH)
	textY := by + (cardH-contentH)*0.5

	pillBG := fileCardWithAlpha(accent, 26)
	if pal.Dark {
		pillBG = fileCardWithAlpha(accent, 42)
	}

	return paintedBlock{
		kind:      model.BlockImage,
		x:         bx,
		y:         by,
		w:         avail,
		h:         cardH,
		textX:     textX,
		textY:     textY,
		layout:    nameLay,
		textColor: titleCol,
		bgColor:   cardBG,
		borderCol: borderCol,
		accentCol: accent,
		labelLay:  extLay,
		label2Lay: infoLay,
		labelX:    textX,
		labelY:    textY + nameH + 6,
		labelCol:  secCol,
		labelBG:   pillBG,
		radius:    pal.BlockRadius(),
		fileCard:  true,
		fileKind:  kind,
		fileExt:   ext,
		fileName:  name,
		fileInfo:  info,
	}
}

func paintFileCard(p *ui.Painter, b paintedBlock, pal PaperThemeSpec) {
	rect := ui.Rect{X: b.x, Y: b.y, W: b.w, H: b.h}
	r := b.radius
	p.Fill(rect, b.bgColor, r)
	if b.borderCol.A > 0 {
		p.Stroke(rect, b.borderCol, r, 1)
	}

	const (
		padX     float32 = 14
		iconSize float32 = 44
	)
	iconRect := ui.Rect{
		X: b.x + padX,
		Y: b.y + (b.h-iconSize)*0.5,
		W: iconSize,
		H: iconSize,
	}
	iconR := minFloat32(r, 8)
	if iconR < 4 && r > 0 {
		iconR = r
	}
	paintFileCardIcon(p, b.fileKind, iconRect, b.accentCol, b.labelBG, iconR)

	if b.layout != nil {
		p.TextLayout(b.layout, b.textX, b.textY, b.textColor)
	}

	pillX := b.labelX
	pillY := b.labelY
	var pillW, pillH float32
	if b.labelLay != nil {
		ew, eh := b.labelLay.Size()
		pillW = ew + 12
		pillH = maxFloat32(eh+4, 18)
		pillR := minFloat32(r, 4)
		p.Fill(ui.Rect{X: pillX, Y: pillY, W: pillW, H: pillH}, b.labelBG, pillR)
		p.TextLayout(b.labelLay, pillX+6, pillY+(pillH-eh)*0.5, b.accentCol)
	}

	if b.label2Lay != nil {
		_, ih := b.label2Lay.Size()
		infoX := pillX + pillW + 8
		infoY := pillY + (pillH-ih)*0.5
		p.TextLayout(b.label2Lay, infoX, infoY, b.labelCol)
	}

	if b.fileKind == fileKindVideo || b.fileKind == fileKindAudio {
		paintFileCardRightDeco(p, b.fileKind, b.x+b.w-padX-18, b.y+b.h*0.5, b.accentCol, pal.Dark)
	}
}

func paintFileCardIcon(p *ui.Painter, kind string, rect ui.Rect, fg, bg ui.Color, radius float32) {
	p.Fill(rect, bg, radius)
	cx := rect.X + rect.W*0.5
	cy := rect.Y + rect.H*0.5

	switch kind {
	case fileKindVideo:
		// Rounded frame + play triangle.
		box := ui.Rect{X: cx - 11, Y: cy - 8, W: 22, H: 16}
		p.Stroke(box, fg, 3, 1.7)
		tri := (&ui.Path{}).
			MoveTo(cx-3, cy-4.5).
			LineTo(cx+5, cy).
			LineTo(cx-3, cy+4.5).
			Close()
		p.FillPath(tri, fg)

	case fileKindAudio:
		// Beamed eighth notes.
		stem := (&ui.Path{}).
			MoveTo(cx-5, cy+5).
			LineTo(cx-5, cy-7).
			LineTo(cx+7, cy-9).
			LineTo(cx+7, cy+3)
		p.StrokePath(stem, 1.8, fg)
		p.Fill(ui.Rect{X: cx - 9, Y: cy + 3, W: 5.5, H: 4.5}, fg, 2.2)
		p.Fill(ui.Rect{X: cx + 3, Y: cy + 1, W: 5.5, H: 4.5}, fg, 2.2)

	case fileKindPDF:
		drawFoldedDoc(p, cx, cy, fg)
		p.Fill(ui.Rect{X: cx - 6, Y: cy + 3, W: 12, H: 3.2}, fg, 1)
		p.Line(cx-6, cy-1, cx+4, cy-1, 1.5, fg)

	case fileKindDoc:
		drawFoldedDoc(p, cx, cy, fg)
		p.Line(cx-6, cy-2, cx+6, cy-2, 1.5, fg)
		p.Line(cx-6, cy+2, cx+6, cy+2, 1.5, fg)
		p.Line(cx-6, cy+6, cx+2, cy+6, 1.5, fg)

	case fileKindSheet:
		box := ui.Rect{X: cx - 10, Y: cy - 9, W: 20, H: 18}
		p.Stroke(box, fg, 2, 1.6)
		p.Line(cx-10, cy-3, cx+10, cy-3, 1.4, fg)
		p.Line(cx-10, cy+3, cx+10, cy+3, 1.4, fg)
		p.Line(cx-3, cy-9, cx-3, cy+9, 1.4, fg)

	case fileKindSlide:
		screen := ui.Rect{X: cx - 11, Y: cy - 9, W: 22, H: 14}
		p.Stroke(screen, fg, 2, 1.6)
		stand := (&ui.Path{}).
			MoveTo(cx, cy+5).LineTo(cx, cy+10).
			MoveTo(cx-5, cy+10).LineTo(cx+5, cy+10)
		p.StrokePath(stand, 1.6, fg)
		p.Fill(ui.Rect{X: cx - 6, Y: cy - 2, W: 3, H: 4.5}, fg, 0.8)
		p.Fill(ui.Rect{X: cx - 1.5, Y: cy - 5, W: 3, H: 7.5}, fg, 0.8)
		p.Fill(ui.Rect{X: cx + 3, Y: cy - 3.5, W: 3, H: 6}, fg, 0.8)

	case fileKindArchive:
		box := ui.Rect{X: cx - 10, Y: cy - 9, W: 20, H: 18}
		p.Stroke(box, fg, 2.5, 1.6)
		p.Line(cx-10, cy-3.5, cx+10, cy-3.5, 1.4, fg)
		// Zipper teeth.
		for i := 0; i < 4; i++ {
			ty := cy - 1.5 + float32(i)*2.6
			p.Fill(ui.Rect{X: cx - 1.8, Y: ty, W: 3.6, H: 1.4}, fg, 0.5)
		}

	case fileKindCode:
		left := (&ui.Path{}).MoveTo(cx-5, cy-5).LineTo(cx-10, cy).LineTo(cx-5, cy+5)
		right := (&ui.Path{}).MoveTo(cx+5, cy-5).LineTo(cx+10, cy).LineTo(cx+5, cy+5)
		slash := (&ui.Path{}).MoveTo(cx+2, cy-6).LineTo(cx-2, cy+6)
		p.StrokePath(left, 1.8, fg)
		p.StrokePath(right, 1.8, fg)
		p.StrokePath(slash, 1.6, fg)

	case fileKindImage:
		box := ui.Rect{X: cx - 10, Y: cy - 8, W: 20, H: 16}
		p.Stroke(box, fg, 2, 1.6)
		mtn := (&ui.Path{}).
			MoveTo(cx-7, cy+5).
			LineTo(cx-2, cy-1).
			LineTo(cx+2, cy+3).
			LineTo(cx+5, cy).
			LineTo(cx+8, cy+5)
		p.StrokePath(mtn, 1.5, fg)
		// Slash indicating broken/missing image.
		p.Line(cx-9, cy-9, cx+9, cy+9, 1.8, fg)

	default:
		drawFoldedDoc(p, cx, cy, fg)
		p.Fill(ui.Rect{X: cx - 2, Y: cy + 1, W: 4, H: 4}, fg, 2)
	}
}

func drawFoldedDoc(p *ui.Painter, cx, cy float32, fg ui.Color) {
	doc := (&ui.Path{}).
		MoveTo(cx-8.5, cy-10.5).
		LineTo(cx+3, cy-10.5).
		LineTo(cx+8.5, cy-5).
		LineTo(cx+8.5, cy+10.5).
		LineTo(cx-8.5, cy+10.5).
		Close()
	p.StrokePath(doc, 1.6, fg)
	fold := (&ui.Path{}).
		MoveTo(cx+3, cy-10.5).
		LineTo(cx+3, cy-5).
		LineTo(cx+8.5, cy-5)
	p.StrokePath(fold, 1.4, fg)
}

func paintFileCardRightDeco(p *ui.Painter, kind string, cx, cy float32, accent ui.Color, dark bool) {
	switch kind {
	case fileKindVideo:
		ringBG := fileCardWithAlpha(accent, 22)
		if dark {
			ringBG = fileCardWithAlpha(accent, 38)
		}
		p.Fill(ui.Rect{X: cx - 14, Y: cy - 14, W: 28, H: 28}, ringBG, 14)
		p.Stroke(ui.Rect{X: cx - 14, Y: cy - 14, W: 28, H: 28}, fileCardWithAlpha(accent, 110), 14, 1.2)
		tri := (&ui.Path{}).
			MoveTo(cx-3.5, cy-5.5).
			LineTo(cx+6, cy).
			LineTo(cx-3.5, cy+5.5).
			Close()
		p.FillPath(tri, accent)

	case fileKindAudio:
		heights := []float32{8, 16, 22, 12, 18, 10}
		barW := float32(2.6)
		gap := float32(3.2)
		totalW := float32(len(heights))*barW + float32(len(heights)-1)*gap
		startX := cx - totalW*0.5
		col := fileCardWithAlpha(accent, 190)
		for i, h := range heights {
			bx := startX + float32(i)*(barW+gap)
			p.Fill(ui.Rect{X: bx, Y: cy - h*0.5, W: barW, H: h}, col, barW*0.5)
		}
	}
}

func fileCardAccent(kind string, pal PaperThemeSpec) ui.Color {
	base := pal.Accent
	if base.A == 0 {
		base = pal.Title
	}
	if base.A == 0 {
		base = pal.Text
	}
	// Blend theme accent with a subtle per-kind tint so every file type is
	// distinguishable while staying harmonious on both light and dark themes.
	var tint ui.Color
	switch kind {
	case fileKindVideo:
		tint = ui.RGB(214, 69, 69)
	case fileKindAudio:
		tint = ui.RGB(147, 84, 212)
	case fileKindPDF:
		tint = ui.RGB(204, 62, 54)
	case fileKindDoc:
		tint = ui.RGB(52, 116, 212)
	case fileKindSheet:
		tint = ui.RGB(42, 148, 92)
	case fileKindSlide:
		tint = ui.RGB(216, 114, 42)
	case fileKindArchive:
		tint = ui.RGB(184, 132, 40)
	case fileKindCode:
		tint = ui.RGB(46, 146, 168)
	case fileKindImage:
		tint = pal.Secondary
		if tint.A == 0 {
			tint = base
		}
		return tint
	default:
		return base
	}
	if pal.Dark {
		// Lift tint brightness for dark surfaces.
		tint = fileCardMixColor(tint, ui.RGB(245, 245, 245), 0.25)
	}
	return fileCardMixColor(base, tint, 0.55)
}

func fileCardWithAlpha(c ui.Color, a uint8) ui.Color {
	c.A = a
	return c
}

func fileCardMixColor(a, b ui.Color, t float32) ui.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	inv := 1 - t
	return ui.Color{
		R: uint8(float32(a.R)*inv + float32(b.R)*t),
		G: uint8(float32(a.G)*inv + float32(b.G)*t),
		B: uint8(float32(a.B)*inv + float32(b.B)*t),
		A: uint8(float32(a.A)*inv + float32(b.A)*t),
	}
}

func classifyFileCard(src string) (kind string, ext string) {
	clean := stripURLQuery(strings.TrimSpace(src))
	rawExt := strings.ToLower(strings.TrimPrefix(path.Ext(clean), "."))
	if rawExt == "" {
		rawExt = strings.ToLower(strings.TrimPrefix(filepath.Ext(clean), "."))
	}
	ext = strings.ToUpper(rawExt)
	if len(ext) > 6 {
		ext = ext[:6]
	}
	if ext == "" {
		ext = "FILE"
	}
	switch rawExt {
	case "mp4", "mov", "webm", "mkv", "avi", "m4v", "flv", "wmv":
		return fileKindVideo, ext
	case "mp3", "wav", "m4a", "flac", "ogg", "aac", "wma", "opus":
		return fileKindAudio, ext
	case "pdf":
		return fileKindPDF, ext
	case "doc", "docx", "odt", "rtf", "txt", "md", "markdown", "pages":
		return fileKindDoc, ext
	case "xls", "xlsx", "csv", "tsv", "ods", "numbers":
		return fileKindSheet, ext
	case "ppt", "pptx", "key", "odp":
		return fileKindSlide, ext
	case "zip", "tar", "gz", "tgz", "bz2", "xz", "7z", "rar", "zst":
		return fileKindArchive, ext
	case "go", "js", "ts", "tsx", "jsx", "py", "rs", "c", "cpp", "h", "hpp",
		"java", "kt", "swift", "rb", "php", "sh", "bash", "zsh", "json",
		"yaml", "yml", "toml", "xml", "html", "css", "sql", "lua", "zig":
		return fileKindCode, ext
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "svg", "avif", "heic", "heif", "tif", "tiff", "ico":
		return fileKindImage, ext
	default:
		return fileKindOther, ext
	}
}

func resolveFileCardName(alt, src string) string {
	if s := strings.TrimSpace(alt); s != "" {
		return s
	}
	clean := stripURLQuery(strings.TrimSpace(src))
	if clean != "" {
		if base := path.Base(strings.ReplaceAll(clean, "\\", "/")); base != "" && base != "." && base != "/" {
			if unescaped, err := url.PathUnescape(base); err == nil && unescaped != "" {
				return unescaped
			}
			return base
		}
	}
	return theme.Tr("附件", "Attachment")
}

func resolveFileCardInfo(notePath, src string) string {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return theme.Tr("文件缺失", "Missing file")
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		if u, err := url.Parse(trimmed); err == nil && u.Host != "" {
			return u.Host
		}
		return trimmed
	}
	if notePath != "" {
		if dir, err := filepath.Abs(filepath.Dir(notePath)); err == nil {
			if rel, err := media.RelativePath(dir, trimmed); err == nil {
				if info, err := os.Stat(filepath.Join(dir, rel)); err == nil && !info.IsDir() {
					return formatFileSize(info.Size())
				}
			}
		}
	}
	return theme.Tr("文件缺失", "Missing file")
}

func stripURLQuery(s string) string {
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		return s[:i]
	}
	return s
}

func formatFileSize(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
