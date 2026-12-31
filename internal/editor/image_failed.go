package editor

import (
	"net/url"
	"path"
	"strings"

	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	// Shorter placeholders keep everything on one line.
	imageFailedStackMinHeight float32 = 80
	imageFailedTipRunes               = 400
)

// imageLoadFailed separates a real failure from an image still waiting for
// a load slot, which is neither cached nor loading yet.
func (s *Session) imageLoadFailed(src string) bool {
	if strings.TrimSpace(src) == "" {
		return false
	}
	if s.blockViews.remote != nil && (!isDataImageURI(src) || s.blockViews.decode != nil) {
		return !s.remoteImagePending(src)
	}
	if !s.canResolveImageSource(src) {
		return true
	}
	s.imageMu.Lock()
	defer s.imageMu.Unlock()
	return s.imageFailed[src]
}

// imageSourceLabel names a source briefly: the site for a web image, the
// file name for a local one. Embedded data has no readable name.
func imageSourceLabel(src string) string {
	src = strings.TrimSpace(src)
	if src == "" || isDataImageURI(src) {
		return ""
	}
	if u, ok := parseRemoteImageURL(src); ok {
		return u.Hostname()
	}
	name := path.Base(strings.ReplaceAll(src, `\`, "/"))
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	return name
}

// imageFailedTip is the full address behind the short label.
func imageFailedTip(src string) string {
	src = strings.TrimSpace(src)
	if isDataImageURI(src) {
		return ""
	}
	if r := []rune(src); len(r) > imageFailedTipRunes {
		return string(r[:imageFailedTipRunes]) + "…"
	}
	return src
}

// renderImageFailed fills a placeholder whose image could not be loaded.
// The surrounding frame owns the click, action only names what it does.
func renderImageFailed(c *ui.Context, alt, src, action string, height float32, active bool) {
	pal := theme.Ocean()
	detail := strings.TrimSpace(alt)
	if detail == "" {
		detail = imageSourceLabel(src)
	}
	bg := pal.CodeBlockBG
	if active {
		bg = pal.Hover
	}
	drawIcon := func() {
		icons.DrawAnimated(c, icons.Image, theme.IconChrome, pal.HoverIconColors(active), active)
	}
	drawTitle := func() {
		ui.Text(c.Key("img-failed-title"), theme.Tr("图片加载失败", "Image failed to load")).
			FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightControl).
			TextColor(pal.Text).SingleLine().Shrink(0)
	}
	drawDetail := func() {
		if detail != "" {
			bui.FadeText(c.Key("img-failed-detail"), detail).
				FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
		}
	}
	drawAction := func() {
		if action != "" {
			bui.SemanticTag(c.Key("img-failed-action"), bui.TagOptions{
				Label:   action,
				Tone:    bui.TagAccent,
				Pill:    true,
				Compact: true,
			})
		}
	}

	if height < imageFailedStackMinHeight {
		row := ui.Row(c.Key("img-failed")).FillWidth().Height(height).Center().Gap(theme.Space8).PaddingX(theme.Space12)
		bui.AnimateSurfaceColors(row, bg, ui.Transparent, false)
		row.Children(func() {
			drawIcon()
			drawTitle()
			drawDetail()
			drawAction()
		})
		return
	}
	col := ui.Column(c.Key("img-failed")).FillWidth().Height(height).Center().Gap(theme.Space4).PaddingX(theme.Space12)
	bui.AnimateSurfaceColors(col, bg, ui.Transparent, false)
	col.Children(func() {
		drawIcon()
		ui.Row(c.Key("img-failed-head")).AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
			drawTitle()
			drawAction()
		})
		drawDetail()
	})
}
