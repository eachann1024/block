package markdown

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"block/internal/media"
	"block/internal/model"
	"block/internal/theme"

	"github.com/egoist/mygo/style"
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

type fileCardPalette struct {
	accent    style.Color
	cardBG    style.Color
	borderCol style.Color
	titleCol  style.Color
	secCol    style.Color
	pillBG    style.Color
}

func resolveFileCardPalette(kind string, pal PaperThemeSpec) fileCardPalette {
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
	titleCol, secCol = fileCardReadable(cardBG, titleCol, secCol)
	pillBG := fileCardWithAlpha(accent, 26)
	if pal.Dark {
		pillBG = fileCardWithAlpha(accent, 42)
	}
	return fileCardPalette{
		accent:    accent,
		cardBG:    cardBG,
		borderCol: borderCol,
		titleCol:  titleCol,
		secCol:    secCol,
		pillBG:    pillBG,
	}
}

func shapeFileCardMeta(name, ext, info string, textMaxW float32, pal PaperThemeSpec) (nameLay, extLay, infoLay *shapedTextLayout, nameH, contentH float32) {
	nameFont := exportFont{Family: pal.BodyFamily, Size: 14.5, Weight: 600, LineHeight: 1.35}
	nameSpan := ui.Span{Text: name, Style: style.Of(style.Font(pal.BodyFamily), style.FontSize(14.5), style.FontWeight(600))}
	nameLay = shapeRichTextWith([]ui.Span{nameSpan}, nameFont, ui.TextShape{Width: textMaxW})
	_, nameH = nameLay.Size()

	extFont := exportFont{Family: fontMono, Size: 10.5, Weight: 700, LineHeight: 1.2}
	extSpan := ui.Span{Text: ext, Style: style.Of(style.Font(fontMono), style.FontSize(10.5), style.FontWeight(700), style.LetterSpacing(0.5))}
	extLay = shapeRichTextWith([]ui.Span{extSpan}, extFont, ui.TextShape{Width: minFloat32(90, maxFloat32(textMaxW-12, 1))})
	extW, extH := extLay.Size()

	pillW := extW + 12
	pillH := maxFloat32(extH+4, 18)

	var infoH float32
	if info != "" {
		if infoMaxW := textMaxW - pillW - 8; infoMaxW > 12 {
			infoFont := exportFont{Family: pal.BodyFamily, Size: 12, LineHeight: 1.35}
			infoSpan := ui.Span{Text: info, Style: style.Of(style.Font(pal.BodyFamily), style.FontSize(12))}
			infoLay = shapeRichTextWith([]ui.Span{infoSpan}, infoFont, ui.TextShape{Width: infoMaxW})
			_, infoH = infoLay.Size()
		}
	}

	metaRowH := maxFloat32(pillH, infoH)
	contentH = nameH + 6 + metaRowH
	return nameLay, extLay, infoLay, nameH, contentH
}

func buildVideoPosterCard(b *model.Block, name, ext, info string, bx, by, avail float32, pal PaperThemeSpec, cols fileCardPalette, posterBM *ui.Bitmap) (paintedBlock, bool) {
	bw, bh := posterBM.Size()
	if bw <= 0 || bh <= 0 {
		return paintedBlock{}, false
	}
	posterW := avail
	posterH := posterW * float32(bh) / float32(bw)
	maxPosterH := avail * 0.75
	if posterH > maxPosterH {
		posterH = maxPosterH
	}
	if posterH < 96 {
		posterH = 96
	}

	sx, sy, sw, sh := float32(0), float32(0), float32(bw), float32(bh)
	targetAR := posterW / posterH
	srcAR := float32(bw) / float32(bh)
	if srcAR < targetAR {
		cropH := float32(bw) / targetAR
		sy = (float32(bh) - cropH) * 0.5
		sh = cropH
	} else if srcAR > targetAR {
		cropW := float32(bh) * targetAR
		sx = (float32(bw) - cropW) * 0.5
		sw = cropW
	}

	const (
		padX float32 = 14
		padY float32 = 12
	)
	textX := bx + padX
	textMaxW := maxFloat32(avail-padX*2, 1)
	nameLay, extLay, infoLay, nameH, contentH := shapeFileCardMeta(name, ext, info, textMaxW, pal)
	textY := by + posterH + padY
	cardH := posterH + padY*2 + contentH

	return paintedBlock{
		kind:      model.BlockImage,
		x:         bx,
		y:         by,
		w:         avail,
		h:         cardH,
		textX:     textX,
		textY:     textY,
		layout:    nameLay,
		textColor: cols.titleCol,
		bgColor:   cols.cardBG,
		borderCol: cols.borderCol,
		accentCol: cols.accent,
		labelLay:  extLay,
		label2Lay: infoLay,
		labelX:    textX,
		labelY:    textY + nameH + 6,
		labelCol:  cols.secCol,
		labelBG:   cols.pillBG,
		radius:    pal.BlockRadius(),
		img: &paintedImage{
			bitmap: posterBM,
			src:    ui.Rect{X: sx, Y: sy, W: sw, H: sh},
			dst:    ui.Rect{X: bx, Y: by, W: posterW, H: posterH},
		},
		fileCard: true,
		fileKind: fileKindVideo,
		fileExt:  ext,
		fileName: name,
		fileInfo: info,
	}, true
}

func buildFileCard(b *model.Block, notePath string, bx, by, avail float32, pal PaperThemeSpec, pixels *int) paintedBlock {
	kind, ext := classifyFileCard(b.ImageSrc)
	name := resolveFileCardName(b.ImageAlt, b.ImageSrc)
	info := resolveFileCardInfo(notePath, b.ImageSrc)
	cols := resolveFileCardPalette(kind, pal)

	if kind == fileKindVideo {
		if posterBM := takeExportVideoPosterBitmap(notePath, b.ImageSrc, b.ImagePoster, pixels); posterBM != nil {
			if pb, ok := buildVideoPosterCard(b, name, ext, info, bx, by, avail, pal, cols, posterBM); ok {
				return pb
			}
		}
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
	textMaxW := maxFloat32(avail-padX*2-iconSize-iconGap-rightReserve, 1)
	nameLay, extLay, infoLay, nameH, contentH := shapeFileCardMeta(name, ext, info, textMaxW, pal)

	cardH := maxFloat32(contentH+padY*2, minH)
	textY := by + (cardH-contentH)*0.5

	return paintedBlock{
		kind:      model.BlockImage,
		x:         bx,
		y:         by,
		w:         avail,
		h:         cardH,
		textX:     textX,
		textY:     textY,
		layout:    nameLay,
		textColor: cols.titleCol,
		bgColor:   cols.cardBG,
		borderCol: cols.borderCol,
		accentCol: cols.accent,
		labelLay:  extLay,
		label2Lay: infoLay,
		labelX:    textX,
		labelY:    textY + nameH + 6,
		labelCol:  cols.secCol,
		labelBG:   cols.pillBG,
		radius:    pal.BlockRadius(),
		fileCard:  true,
		fileKind:  kind,
		fileExt:   ext,
		fileName:  name,
		fileInfo:  info,
	}
}

func paintFileCardFooterMeta(p *ui.Painter, b paintedBlock) {
	if b.layout != nil {
		paintTextLayout(p, b.layout, b.textX, b.textY, b.textColor)
	}

	pillX := b.labelX
	pillY := b.labelY
	var pillW, pillH float32
	if b.labelLay != nil {
		ew, eh := b.labelLay.Size()
		pillW = ew + 12
		pillH = maxFloat32(eh+4, 18)
		pillR := minFloat32(b.radius, 4)
		p.Fill(ui.Rect{X: pillX, Y: pillY, W: pillW, H: pillH}, b.labelBG, pillR)
		paintTextLayout(p, b.labelLay, pillX+6, pillY+(pillH-eh)*0.5, b.accentCol)
	}

	if b.label2Lay != nil {
		_, ih := b.label2Lay.Size()
		infoX := pillX + pillW + 8
		infoY := pillY + (pillH-ih)*0.5
		paintTextLayout(p, b.label2Lay, infoX, infoY, b.labelCol)
	}
}

func paintFileCard(p *ui.Painter, b paintedBlock, pal PaperThemeSpec) {
	rect := ui.Rect{X: b.x, Y: b.y, W: b.w, H: b.h}
	r := b.radius
	p.Fill(rect, b.bgColor, r)

	if b.img != nil && b.img.bitmap != nil {
		p.Clip(rect, r, func() {
			p.ImageRegion(b.img.bitmap, b.img.src, b.img.dst, ui.ImageOptions{})
			if b.borderCol.A > 0 {
				divY := b.img.dst.Y + b.img.dst.H
				p.Line(b.x, divY, b.x+b.w, divY, 1, b.borderCol)
			}
			cx := b.img.dst.X + b.img.dst.W*0.5
			cy := b.img.dst.Y + b.img.dst.H*0.5
			scrimBase, iconBase := pal.Text, pal.Canvas
			if pal.Dark {
				scrimBase, iconBase = pal.Canvas, pal.Text
			}
			if scrimBase.A == 0 {
				scrimBase = style.RGB(18, 22, 28)
			}
			if iconBase.A == 0 {
				iconBase = style.RGB(248, 248, 248)
			}
			const badgeR float32 = 26
			badgeRect := ui.Rect{X: cx - badgeR, Y: cy - badgeR, W: badgeR * 2, H: badgeR * 2}
			p.Fill(badgeRect, fileCardWithAlpha(scrimBase, 140), badgeR)
			p.Border(badgeRect, fileCardWithAlpha(iconBase, 210), 1.5, badgeR)
			tri := (&ui.Path{}).
				MoveTo(cx-6, cy-10).
				LineTo(cx+11, cy).
				LineTo(cx-6, cy+10).
				Close()
			p.FillPath(tri, fileCardWithAlpha(iconBase, 235))
		})
		p.Clip(rect, r, func() {
			paintFileCardFooterMeta(p, b)
		})
		if b.borderCol.A > 0 {
			p.Border(rect, b.borderCol, 1, r)
		}
		return
	}

	if b.borderCol.A > 0 {
		p.Border(rect, b.borderCol, 1, r)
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
	p.Clip(rect, r, func() {
		paintFileCardIcon(p, b.fileKind, iconRect, b.accentCol, b.labelBG, iconR)
		paintFileCardFooterMeta(p, b)

		if b.fileKind == fileKindVideo || b.fileKind == fileKindAudio {
			paintFileCardRightDeco(p, b.fileKind, b.x+b.w-padX-18, b.y+b.h*0.5, b.accentCol, pal.Dark)
		}
	})
}

func paintFileCardIcon(p *ui.Painter, kind string, rect ui.Rect, fg, bg style.Color, radius float32) {
	p.Fill(rect, bg, radius)
	cx := rect.X + rect.W*0.5
	cy := rect.Y + rect.H*0.5

	switch kind {
	case fileKindVideo:
		// Rounded frame + play triangle.
		box := ui.Rect{X: cx - 11, Y: cy - 8, W: 22, H: 16}
		p.Border(box, fg, 1.7, 3)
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
		p.Border(box, fg, 1.6, 2)
		p.Line(cx-10, cy-3, cx+10, cy-3, 1.4, fg)
		p.Line(cx-10, cy+3, cx+10, cy+3, 1.4, fg)
		p.Line(cx-3, cy-9, cx-3, cy+9, 1.4, fg)

	case fileKindSlide:
		screen := ui.Rect{X: cx - 11, Y: cy - 9, W: 22, H: 14}
		p.Border(screen, fg, 1.6, 2)
		stand := (&ui.Path{}).
			MoveTo(cx, cy+5).LineTo(cx, cy+10).
			MoveTo(cx-5, cy+10).LineTo(cx+5, cy+10)
		p.StrokePath(stand, 1.6, fg)
		p.Fill(ui.Rect{X: cx - 6, Y: cy - 2, W: 3, H: 4.5}, fg, 0.8)
		p.Fill(ui.Rect{X: cx - 1.5, Y: cy - 5, W: 3, H: 7.5}, fg, 0.8)
		p.Fill(ui.Rect{X: cx + 3, Y: cy - 3.5, W: 3, H: 6}, fg, 0.8)

	case fileKindArchive:
		box := ui.Rect{X: cx - 10, Y: cy - 9, W: 20, H: 18}
		p.Border(box, fg, 1.6, 2.5)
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
		p.Border(box, fg, 1.6, 2)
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

func drawFoldedDoc(p *ui.Painter, cx, cy float32, fg style.Color) {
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

func paintFileCardRightDeco(p *ui.Painter, kind string, cx, cy float32, accent style.Color, dark bool) {
	switch kind {
	case fileKindVideo:
		ringBG := fileCardWithAlpha(accent, 22)
		if dark {
			ringBG = fileCardWithAlpha(accent, 38)
		}
		p.Fill(ui.Rect{X: cx - 14, Y: cy - 14, W: 28, H: 28}, ringBG, 14)
		p.Border(ui.Rect{X: cx - 14, Y: cy - 14, W: 28, H: 28}, fileCardWithAlpha(accent, 110), 1.2, 14)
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

func fileCardAccent(kind string, pal PaperThemeSpec) style.Color {
	base := pal.Accent
	if base.A == 0 {
		base = pal.Title
	}
	if base.A == 0 {
		base = pal.Text
	}
	// Blend theme accent with a subtle per-kind tint so every file type is
	// distinguishable while staying harmonious on both light and dark themes.
	var tint style.Color
	switch kind {
	case fileKindVideo:
		tint = style.RGB(214, 69, 69)
	case fileKindAudio:
		tint = style.RGB(147, 84, 212)
	case fileKindPDF:
		tint = style.RGB(204, 62, 54)
	case fileKindDoc:
		tint = style.RGB(52, 116, 212)
	case fileKindSheet:
		tint = style.RGB(42, 148, 92)
	case fileKindSlide:
		tint = style.RGB(216, 114, 42)
	case fileKindArchive:
		tint = style.RGB(184, 132, 40)
	case fileKindCode:
		tint = style.RGB(46, 146, 168)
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
		tint = fileCardMixColor(tint, style.RGB(245, 245, 245), 0.25)
	}
	return fileCardMixColor(base, tint, 0.55)
}

func fileCardWithAlpha(c style.Color, a uint8) style.Color {
	return style.RGBA(c.R, c.G, c.B, float32(a)/255.0)
}

func fileCardMixColor(a, b style.Color, t float32) style.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	inv := 1 - t
	return style.RGBA(
		uint8(float32(a.R)*inv+float32(b.R)*t),
		uint8(float32(a.G)*inv+float32(b.G)*t),
		uint8(float32(a.B)*inv+float32(b.B)*t),
		(float32(a.A)*inv+float32(b.A)*t)/255.0,
	)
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
	case "mp4", "mov", "qt", "webm", "mkv", "ogv", "avi", "m4v", "mpg", "mpeg", "m2v", "3gp", "3g2", "m2ts", "dv", "flv", "wmv":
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

func renderHTMLFileCard(out *strings.Builder, b *model.Block, notePath string, pal PaperThemeSpec, budget *int) {
	kind, ext := classifyFileCard(b.ImageSrc)
	name := resolveFileCardName(b.ImageAlt, b.ImageSrc)
	info := resolveFileCardInfo(notePath, b.ImageSrc)
	cols := resolveFileCardPalette(kind, pal)

	r := pal.BlockRadius()
	pillR := minFloat32(r, 4)

	borderCSS := ""
	if cols.borderCol.A > 0 {
		borderCSS = fmt.Sprintf("border:1px solid %s;", uiColorCSS(cols.borderCol))
	}

	if kind == fileKindVideo && budget != nil && *budget > 0 {
		if poster, ok := loadExportVideoPoster(notePath, b.ImageSrc, b.ImagePoster, *budget); ok && len(poster.raw) <= *budget {
			if mime := media.ImageMIME(poster.format); mime != "" {
				*budget -= len(poster.raw)
				dataURI := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(poster.raw)
				var cardCSS strings.Builder
				cardCSS.WriteString("overflow:hidden;box-sizing:border-box;margin:14px 0;")
				if b.ImageWidth > 0 && b.ImageWidth <= 100 {
					cardCSS.WriteString(fmt.Sprintf("width:%.6g%%;max-width:100%%;", b.ImageWidth))
					switch b.ImageAlign {
					case model.ImageAlignCenter:
						cardCSS.WriteString("margin-inline:auto;")
					case model.ImageAlignRight:
						cardCSS.WriteString("margin-left:auto;")
					}
				}
				cardCSS.WriteString(fmt.Sprintf("background:%s;%sborder-radius:%.0fpx;", uiColorCSS(cols.cardBG), borderCSS, r))

				posterBorderCSS := ""
				if cols.borderCol.A > 0 {
					posterBorderCSS = fmt.Sprintf("border-bottom:1px solid %s;", uiColorCSS(cols.borderCol))
				}

				out.WriteString(fmt.Sprintf(`<div class="file-card" style="%s">`, cardCSS.String()))
				out.WriteString(fmt.Sprintf(`<div style="position:relative;overflow:hidden;%s">`, posterBorderCSS))
				out.WriteString(fmt.Sprintf(
					`<img src="%s" alt="%s" style="display:block;width:100%%;height:auto;max-height:480px;object-fit:cover">`,
					escapeAttrValue(dataURI), escapeAttrValue(name),
				))
				out.WriteString(
					`<div style="position:absolute;inset:0;display:flex;align-items:center;justify-content:center;pointer-events:none">` +
						`<svg width="56" height="56" viewBox="0 0 56 56" aria-hidden="true">` +
						`<circle cx="28" cy="28" r="26" fill="rgba(15,23,42,0.52)" stroke="rgba(255,255,255,0.86)" stroke-width="1.5"/>` +
						`<polygon points="23,18 40,28 23,38" fill="#ffffff"/>` +
						`</svg></div>`,
				)
				out.WriteString(`</div>`)
				out.WriteString(`<div style="padding:12px 14px;display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap">`)
				out.WriteString(fmt.Sprintf(
					`<div style="flex:1;min-width:160px;font-family:%s;font-size:14.5px;font-weight:600;line-height:1.35;color:%s;word-break:break-word">%s</div>`,
					htmlFontStack(pal.BodyFamily), uiColorCSS(cols.titleCol), escapeHTMLText(name),
				))
				out.WriteString(`<div style="display:flex;align-items:center;gap:8px;flex-shrink:0">`)
				out.WriteString(fmt.Sprintf(
					`<span style="display:inline-flex;align-items:center;padding:2px 6px;min-height:18px;box-sizing:border-box;border-radius:%.0fpx;background:%s;color:%s;font-family:%s;font-size:10.5px;font-weight:700;line-height:1.2;letter-spacing:.5px">%s</span>`,
					pillR, uiColorCSS(cols.pillBG), uiColorCSS(cols.accent), htmlFontStack(fontMono), escapeHTMLText(ext),
				))
				if info != "" {
					out.WriteString(fmt.Sprintf(
						`<span style="font-family:%s;font-size:12px;line-height:1.35;color:%s">%s</span>`,
						htmlFontStack(pal.BodyFamily), uiColorCSS(cols.secCol), escapeHTMLText(info),
					))
				}
				out.WriteString("</div></div></div>\n")
				return
			}
		}
	}

	iconR := minFloat32(r, 8)
	if iconR < 4 && r > 0 {
		iconR = r
	}

	out.WriteString(fmt.Sprintf(
		`<div class="file-card" style="display:flex;align-items:center;gap:14px;padding:12px 14px;min-height:68px;box-sizing:border-box;margin:14px 0;background:%s;%sborder-radius:%.0fpx">`,
		uiColorCSS(cols.cardBG), borderCSS, r,
	))
	out.WriteString(fmt.Sprintf(
		`<div style="flex-shrink:0;width:44px;height:44px;border-radius:%.0fpx;background:%s;display:flex;align-items:center;justify-content:center">%s</div>`,
		iconR, uiColorCSS(cols.pillBG), fileCardIconSVG(kind, uiColorCSS(cols.accent)),
	))
	out.WriteString(`<div style="flex:1;min-width:0">`)
	out.WriteString(fmt.Sprintf(
		`<div style="font-family:%s;font-size:14.5px;font-weight:600;line-height:1.35;color:%s;word-break:break-word">%s</div>`,
		htmlFontStack(pal.BodyFamily), uiColorCSS(cols.titleCol), escapeHTMLText(name),
	))
	out.WriteString(`<div style="display:flex;align-items:center;gap:8px;margin-top:6px;flex-wrap:wrap">`)
	out.WriteString(fmt.Sprintf(
		`<span style="display:inline-flex;align-items:center;padding:2px 6px;min-height:18px;box-sizing:border-box;border-radius:%.0fpx;background:%s;color:%s;font-family:%s;font-size:10.5px;font-weight:700;line-height:1.2;letter-spacing:.5px">%s</span>`,
		pillR, uiColorCSS(cols.pillBG), uiColorCSS(cols.accent), htmlFontStack(fontMono), escapeHTMLText(ext),
	))
	if info != "" {
		out.WriteString(fmt.Sprintf(
			`<span style="font-family:%s;font-size:12px;line-height:1.35;color:%s">%s</span>`,
			htmlFontStack(pal.BodyFamily), uiColorCSS(cols.secCol), escapeHTMLText(info),
		))
	}
	out.WriteString(`</div></div>`)
	if kind == fileKindVideo || kind == fileKindAudio {
		out.WriteString(fileCardRightDecoSVG(kind, cols.accent, pal.Dark))
	}
	out.WriteString("</div>\n")
}

func fileCardIconSVG(kind, fg string) string {
	var inner string
	switch kind {
	case fileKindVideo:
		inner = fmt.Sprintf(
			`<rect x="11" y="14" width="22" height="16" rx="3" fill="none" stroke="%s" stroke-width="1.7"/>`+
				`<polygon points="19,17.5 27,22 19,26.5" fill="%s"/>`,
			fg, fg,
		)
	case fileKindAudio:
		inner = fmt.Sprintf(
			`<path d="M17 27V15L29 13V25" fill="none" stroke="%s" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`+
				`<rect x="13" y="25" width="5.5" height="4.5" rx="2.2" fill="%s"/>`+
				`<rect x="25" y="23" width="5.5" height="4.5" rx="2.2" fill="%s"/>`,
			fg, fg, fg,
		)
	case fileKindPDF:
		inner = fileCardFoldedDocSVG(fg) + fmt.Sprintf(
			`<rect x="16" y="25" width="12" height="3.2" rx="1" fill="%s"/>`+
				`<line x1="16" y1="21" x2="26" y2="21" stroke="%s" stroke-width="1.5" stroke-linecap="round"/>`,
			fg, fg,
		)
	case fileKindDoc:
		inner = fileCardFoldedDocSVG(fg) + fmt.Sprintf(
			`<line x1="16" y1="20" x2="28" y2="20" stroke="%s" stroke-width="1.5" stroke-linecap="round"/>`+
				`<line x1="16" y1="24" x2="28" y2="24" stroke="%s" stroke-width="1.5" stroke-linecap="round"/>`+
				`<line x1="16" y1="28" x2="24" y2="28" stroke="%s" stroke-width="1.5" stroke-linecap="round"/>`,
			fg, fg, fg,
		)
	case fileKindSheet:
		inner = fmt.Sprintf(
			`<rect x="12" y="13" width="20" height="18" rx="2" fill="none" stroke="%s" stroke-width="1.6"/>`+
				`<line x1="12" y1="19" x2="32" y2="19" stroke="%s" stroke-width="1.4"/>`+
				`<line x1="12" y1="25" x2="32" y2="25" stroke="%s" stroke-width="1.4"/>`+
				`<line x1="19" y1="13" x2="19" y2="31" stroke="%s" stroke-width="1.4"/>`,
			fg, fg, fg, fg,
		)
	case fileKindSlide:
		inner = fmt.Sprintf(
			`<rect x="11" y="13" width="22" height="14" rx="2" fill="none" stroke="%s" stroke-width="1.6"/>`+
				`<path d="M22 27V32M17 32H27" fill="none" stroke="%s" stroke-width="1.6" stroke-linecap="round"/>`+
				`<rect x="16" y="20" width="3" height="4.5" rx="0.8" fill="%s"/>`+
				`<rect x="20.5" y="17" width="3" height="7.5" rx="0.8" fill="%s"/>`+
				`<rect x="25" y="18.5" width="3" height="6" rx="0.8" fill="%s"/>`,
			fg, fg, fg, fg, fg,
		)
	case fileKindArchive:
		inner = fmt.Sprintf(
			`<rect x="12" y="13" width="20" height="18" rx="2.5" fill="none" stroke="%s" stroke-width="1.6"/>`+
				`<line x1="12" y1="18.5" x2="32" y2="18.5" stroke="%s" stroke-width="1.4"/>`+
				`<rect x="20.2" y="20.5" width="3.6" height="1.4" rx="0.5" fill="%s"/>`+
				`<rect x="20.2" y="23.1" width="3.6" height="1.4" rx="0.5" fill="%s"/>`+
				`<rect x="20.2" y="25.7" width="3.6" height="1.4" rx="0.5" fill="%s"/>`+
				`<rect x="20.2" y="28.3" width="3.6" height="1.4" rx="0.5" fill="%s"/>`,
			fg, fg, fg, fg, fg, fg,
		)
	case fileKindCode:
		inner = fmt.Sprintf(
			`<path d="M17 17L12 22L17 27" fill="none" stroke="%s" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`+
				`<path d="M27 17L32 22L27 27" fill="none" stroke="%s" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`+
				`<line x1="24" y1="16" x2="20" y2="28" stroke="%s" stroke-width="1.6" stroke-linecap="round"/>`,
			fg, fg, fg,
		)
	case fileKindImage:
		inner = fmt.Sprintf(
			`<rect x="12" y="14" width="20" height="16" rx="2" fill="none" stroke="%s" stroke-width="1.6"/>`+
				`<path d="M15 27L20 21L24 25L27 22L30 27" fill="none" stroke="%s" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>`+
				`<line x1="13" y1="13" x2="31" y2="31" stroke="%s" stroke-width="1.8" stroke-linecap="round"/>`,
			fg, fg, fg,
		)
	default:
		inner = fileCardFoldedDocSVG(fg) + fmt.Sprintf(`<circle cx="22" cy="25" r="2" fill="%s"/>`, fg)
	}
	return fmt.Sprintf(`<svg width="44" height="44" viewBox="0 0 44 44" aria-hidden="true">%s</svg>`, inner)
}

func fileCardFoldedDocSVG(fg string) string {
	return fmt.Sprintf(
		`<path d="M13.5 11.5H25L30.5 17V32.5H13.5Z" fill="none" stroke="%s" stroke-width="1.6" stroke-linejoin="round"/>`+
			`<path d="M25 11.5V17H30.5" fill="none" stroke="%s" stroke-width="1.4" stroke-linejoin="round"/>`,
		fg, fg,
	)
}

func fileCardRightDecoSVG(kind string, accent style.Color, dark bool) string {
	switch kind {
	case fileKindVideo:
		ringBG := fileCardWithAlpha(accent, 22)
		if dark {
			ringBG = fileCardWithAlpha(accent, 38)
		}
		ringStroke := fileCardWithAlpha(accent, 110)
		return fmt.Sprintf(
			`<svg width="32" height="32" viewBox="0 0 32 32" style="flex-shrink:0" aria-hidden="true">`+
				`<circle cx="16" cy="16" r="14" fill="%s" stroke="%s" stroke-width="1.2"/>`+
				`<polygon points="12.5,10.5 22,16 12.5,21.5" fill="%s"/>`+
				`</svg>`,
			uiColorCSS(ringBG), uiColorCSS(ringStroke), uiColorCSS(accent),
		)
	case fileKindAudio:
		heights := []float32{8, 16, 22, 12, 18, 10}
		col := uiColorCSS(fileCardWithAlpha(accent, 190))
		var sb strings.Builder
		sb.WriteString(`<svg width="34" height="24" viewBox="0 0 34 24" style="flex-shrink:0" aria-hidden="true">`)
		for i, h := range heights {
			bx := 1.2 + float32(i)*5.8
			by := (24 - h) * 0.5
			sb.WriteString(fmt.Sprintf(`<rect x="%.1f" y="%.1f" width="2.6" height="%.1f" rx="1.3" fill="%s"/>`, bx, by, h, col))
		}
		sb.WriteString(`</svg>`)
		return sb.String()
	}
	return ""
}

// fileCardReadable swaps the card's text colours for light or dark ones when
// they would vanish into the card (Poster's black code box under black ink).
func fileCardReadable(bg, title, sec style.Color) (style.Color, style.Color) {
	luma := func(c style.Color) float32 {
		return (0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)) / 255
	}
	if d := luma(title) - luma(bg); d > 0.4 || d < -0.4 {
		return title, sec
	}
	if luma(bg) < 0.5 {
		return style.RGB(245, 242, 236), style.RGBA(245, 242, 236, 0.68)
	}
	return style.RGB(24, 22, 20), style.RGBA(24, 22, 20, 0.62)
}
