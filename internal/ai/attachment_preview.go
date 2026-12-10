package ai

import (
	"fmt"
	"slices"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type attachmentLightboxSource struct {
	isDraft       bool
	convID        uint64
	msgIdx        int
	textPath      string
	textBody      string
	textTruncated bool
	textLoaded    bool
}

func (c *Controller) openDraftLightbox(index int) {
	c.mu.Lock()
	if len(c.draftAttachments) == 0 {
		c.mu.Unlock()
		return
	}
	if index < 0 || index >= len(c.draftAttachments) {
		index = 0
	}
	c.historyOpen = false
	c.deckOpen = false
	c.pickerDismissed = true
	c.lightboxSource = attachmentLightboxSource{isDraft: true}
	c.lightboxOpen = true
	c.lightbox.Open = true
	c.lightbox.Index = index
	c.lightbox.ResetView()
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) openMessageLightbox(convID uint64, msgIdx int, index int) {
	c.mu.Lock()
	conv := c.findConvLocked(convID)
	if conv == nil || msgIdx < 0 || msgIdx >= len(conv.Messages) || len(conv.Messages[msgIdx].Attachments) == 0 {
		c.mu.Unlock()
		return
	}
	atts := conv.Messages[msgIdx].Attachments
	if index < 0 || index >= len(atts) {
		index = 0
	}
	c.historyOpen = false
	c.deckOpen = false
	c.pickerDismissed = true
	c.lightboxSource = attachmentLightboxSource{
		isDraft: false,
		convID:  convID,
		msgIdx:  msgIdx,
	}
	c.lightboxOpen = true
	c.lightbox.Open = true
	c.lightbox.Index = index
	c.lightbox.ResetView()
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) renderAttachmentLightbox() {
	cUI := ui.Current()
	c.mu.Lock()
	if !c.lightboxOpen {
		c.lightbox.Open = false
		c.mu.Unlock()
		return
	}
	c.lightbox.Open = true
	src := c.lightboxSource
	var atts []model.Attachment
	if src.isDraft {
		atts = slices.Clone(c.draftAttachments)
	} else if conv := c.findConvLocked(src.convID); conv != nil && src.convID == c.currentID && src.msgIdx >= 0 && src.msgIdx < len(conv.Messages) {
		atts = slices.Clone(conv.Messages[src.msgIdx].Attachments)
	}
	if len(atts) == 0 {
		c.lightboxOpen = false
		c.lightbox.Open = false
		c.mu.Unlock()
		return
	}
	if c.lightbox.Index < 0 {
		c.lightbox.Index = 0
	} else if c.lightbox.Index >= len(atts) {
		c.lightbox.Index = len(atts) - 1
	}
	activeIdx := c.lightbox.Index
	activeAtt := atts[activeIdx]
	needTextLoad := !activeAtt.IsImage() && attachmentIsText(activeAtt) && (!src.textLoaded || src.textPath != activeAtt.Path)
	cachedTextPath := src.textPath
	cachedTextBody := src.textBody
	cachedTextTrunc := src.textTruncated
	onReveal := c.onRevealPath
	c.mu.Unlock()

	if needTextLoad {
		body, truncated, ok := c.readAttachmentPreviewText(activeAtt)
		c.mu.Lock()
		c.lightboxSource.textPath = activeAtt.Path
		if ok {
			c.lightboxSource.textBody = body
			c.lightboxSource.textTruncated = truncated
		} else {
			c.lightboxSource.textBody = ""
			c.lightboxSource.textTruncated = false
		}
		c.lightboxSource.textLoaded = true
		cachedTextPath = c.lightboxSource.textPath
		cachedTextBody = c.lightboxSource.textBody
		cachedTextTrunc = c.lightboxSource.textTruncated
		c.mu.Unlock()
	}

	items := make([]bui.LightboxItem, len(atts))
	for i, att := range atts {
		item := bui.LightboxItem{
			ID:        fmt.Sprintf("%d:%s", i, att.Path),
			Name:      att.Name,
			IsImage:   att.IsImage(),
			CanRemove: src.isDraft,
		}
		if att.IsImage() {
			var imgSrc ui.ImageSource
			var iw, ih int
			var loading, failed bool
			if i == activeIdx {
				imgSrc, iw, ih, loading, failed = c.resolveAttachmentFullImage(att)
			} else {
				imgSrc, iw, ih, loading, failed = c.resolveAttachmentImage(att)
			}
			item.Image = imgSrc
			item.ImageW = iw
			item.ImageH = ih
			item.Loading = loading
			item.Unavailable = failed
			item.MetaTags = attachmentMetaTags(att, iw, ih)
		} else {
			item.MetaTags = attachmentMetaTags(att, 0, 0)
			if i == activeIdx && cachedTextPath == att.Path && cachedTextBody != "" {
				item.TextPreview = cachedTextBody
				item.TextTruncated = cachedTextTrunc
			}
		}
		items[i] = item
	}

	cb := bui.LightboxCallbacks{
		OnClose: func() {
			c.mu.Lock()
			c.lightboxOpen = false
			if src.isDraft {
				focusElement(c.composerHandle)
			}
			c.mu.Unlock()
			c.requestRedraw()
		},
		OnSelect: func(idx int) {
			c.requestRedraw()
		},
		OnCopy: func(idx int) bool {
			if idx < 0 || idx >= len(atts) {
				return false
			}
			return c.copyAttachmentToClipboard(bui.ServicesFrom(cUI), atts[idx])
		},
	}
	if onReveal != nil {
		cb.OnReveal = func(idx int) {
			if idx >= 0 && idx < len(atts) && atts[idx].Path != "" {
				onReveal(atts[idx].Path)
			}
		}
	}
	if src.isDraft {
		cb.OnRemove = func(idx int) {
			if idx < 0 || idx >= len(atts) {
				return
			}
			c.removeDraftAttachment(atts[idx])
			c.mu.Lock()
			if len(c.draftAttachments) == 0 {
				c.lightboxOpen = false
				c.lightbox.Open = false
				focusElement(c.composerHandle)
			} else {
				if c.lightbox.Index >= len(c.draftAttachments) {
					c.lightbox.Index = len(c.draftAttachments) - 1
				}
				c.lightbox.ResetView()
			}
			c.mu.Unlock()
			c.requestRedraw()
		}
	}

	bui.RenderLightbox("ai-attachment-lightbox", &c.lightbox, items, cb)
	c.mu.Lock()
	if !c.lightbox.Open {
		c.lightboxOpen = false
	}
	c.mu.Unlock()
}

type indexedAttachment struct {
	idx int
	att model.Attachment
}

func splitAttachmentsByKind(atts []model.Attachment) (images []indexedAttachment, files []indexedAttachment) {
	for i, a := range atts {
		if a.IsImage() {
			images = append(images, indexedAttachment{idx: i, att: a})
		} else {
			files = append(files, indexedAttachment{idx: i, att: a})
		}
	}
	return images, files
}

func (c *Controller) renderUserMessageAttachments(pal theme.Palette, convID uint64, msgIdx int, atts []model.Attachment, probeFirst bool) {
	images, files := splitAttachmentsByKind(atts)
	ais := pal.AISurface()

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(images) == 1 {
		ia := images[0]
		imgSrc, iw, ih, loading, failed := c.resolveAttachmentImage(ia.att)
		drawW, drawH := singleImageThumbSize(iw, ih)
		btnID := fmt.Sprintf("user-att-img-%d-%d-%d", convID, msgIdx, ia.idx)
		c.renderMessageImageTile(pal, ais, btnID, ia.att, imgSrc, iw, ih, drawW, drawH, loading, failed, probeFirst, func() {
			c.openMessageLightbox(convID, msgIdx, ia.idx)
		})
		probeFirst = false
	} else if len(images) > 1 {
		thumbSide := theme.AIAttachGridThumb
		if len(images) == 2 {
			thumbSide = theme.AIAttachGridThumb + theme.Space20
		}
		grid := ui.Row().Key(fmt.Sprintf("user-att-grid-%d-%d", convID, msgIdx)).
			Style(s.MaxWidth(s.Percent(theme.AIChatBubbleMaxPct)), s.Justify(s.End), s.Gap(theme.Space6), s.Wrap(true))
		grid.Children(func() {
			for i, ia := range images {
				imgSrc, iw, ih, loading, failed := c.resolveAttachmentImage(ia.att)
				btnID := fmt.Sprintf("user-att-img-%d-%d-%d", convID, msgIdx, ia.idx)
				c.renderMessageImageTile(pal, ais, btnID, ia.att, imgSrc, iw, ih, thumbSide, thumbSide, loading, failed, probeFirst && i == 0, func() {
					c.openMessageLightbox(convID, msgIdx, ia.idx)
				})
			}
		})
		probeFirst = false
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(files) > 0 {
		row := ui.Row().Key(fmt.Sprintf("user-att-files-%d-%d", convID, msgIdx)).
			Style(s.MaxWidth(s.Percent(theme.AIChatBubbleMaxPct)), s.Justify(s.End), s.Gap(theme.Space6), s.Wrap(true))
		row.Children(func() {
			for i, fa := range files {
				pillID := fmt.Sprintf("user-att-file-%d-%d-%d", convID, msgIdx, fa.idx)
				pill := ui.ButtonBase().Key(pillID).Style(
					s.Height(theme.HeightCompact), s.MaxWidth(s.Percent(100)), s.MinWidth(0),
					s.Padding(0, theme.Space8, 0, theme.Space8), s.Gap(theme.Space6), s.Align(s.Center),
					s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(ais.HoverBG), s.BorderColor(pal.Accent)),
				).Label(fa.att.Name)
				bui.AnimateSurfaceColors(pill, ais.CapsuleBG, ais.CapsuleBorder, true)
				bui.TactileButton(pill, false, false, false)
				if probeFirst && i == 0 {
					bui.Probe(pill, "ai-user-message")
				}
				bui.Probe(pill, "ai-user-attachment")
				c.attachFileTooltip(pill, fa.att, 0, 0, false, theme.Tr("点击查看详情", "Click to preview"))
				pill.Children(func() {
					icons.DrawAnimated(icons.Note, theme.IconAction, pal.DuoIconColors(pal.Accent), false)
					ui.Text(fa.att.Name).Style(s.FontSize(theme.FontSmall), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(pal.Text), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).TruncateMiddle()
					if sz := formatAttachmentSize(fa.att.Size); sz != "" {
						ui.Text(sz).Style(s.FontSize(theme.FontMeta), s.TextColor(pal.TextSecondary), s.NoShrink(true), s.SingleLine(true))
					}
				})
				faIdx := fa.idx
				pill.OnClick(func() {
					c.openMessageLightbox(convID, msgIdx, faIdx)
				})
			}
		})
	}
}

func (c *Controller) renderMessageImageTile(
	pal theme.Palette,
	ais theme.AISurfaceColors,
	id string,
	att model.Attachment,
	imgSrc ui.ImageSource,
	iw, ih int,
	w, h float32,
	loading, failed bool,
	asUserMsgProbe bool,
	onOpen func(),
) {
	tile := ui.ButtonBase().Key(id).Style(
		s.Width(w), s.Height(h), s.Radius(theme.RadiusLG), s.Overflow(s.Clip),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(pal.Accent)),
	).Label(att.Name)
	bui.AnimateSurfaceColors(tile, ais.MediaFrameBG, ais.CapsuleBorder, true)
	bui.TactileCard(tile, false, false, false, false)
	if asUserMsgProbe {
		bui.Probe(tile, "ai-user-message")
	}
	bui.Probe(tile, "ai-user-attachment")
	c.attachFileTooltip(tile, att, iw, ih, failed, theme.Tr("点击放大查看", "Click to zoom"))

	tile.Children(func() {
		switch {
		case imgSrc != nil:
			img := imgSrc
			ui.Image(func() ui.ImageSource { return img }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		case loading:
			icons.Draw(icons.Image, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
		default:
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Space4), s.Padding(theme.Space8)).Children(func() {
				icons.Draw(icons.Image, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
				ui.Text(att.Name).Style(s.FontSize(theme.FontMeta), s.TextColor(pal.TextSecondary), s.MaxWidth(max(w-theme.Space16, 40)), s.SingleLine(true), s.Ellipsis("…")).TruncateMiddle()
			})
		}
	})

	if onOpen != nil {
		tile.OnClick(onOpen)
	}
}

func (c *Controller) renderComposerAttachments(pal theme.Palette, atts []model.Attachment) {
	cUI := ui.Current()
	images, files := splitAttachmentsByKind(atts)
	ais := pal.AISurface()
	_, vpH := bui.WindowSize(cUI)
	maxAttH := float32(152)
	if vpH > 0 {
		maxAttH = min(max(vpH*0.22, 96), 180)
	}

	bui.Scroll().Key("ai-composer-att-scroll").Style(s.Direction(s.Vertical), s.Width(s.Fill), s.MaxHeight(maxAttH)).Children(func() {
		if len(images) > 0 {
			ui.Row().Key("ai-composer-att-images").Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Wrap(true), s.Padding(0, 0, theme.Space4, 0)).Children(func() {
				for _, ia := range images {
					c.renderComposerImageTile(pal, ais, ia.idx, ia.att)
				}
			})
		}
		if len(files) > 0 {
			ui.Row().Key("ai-composer-att-files").Style(s.Width(s.Fill), s.Gap(theme.Space6), s.Wrap(true), s.Padding(0, 0, theme.Space4, 0)).Children(func() {
				for _, fa := range files {
					c.renderComposerFileChip(pal, ais, fa.idx, fa.att)
				}
			})
		}
	})
}

func (c *Controller) renderComposerImageTile(pal theme.Palette, ais theme.AISurfaceColors, idx int, att model.Attachment) {
	id := fmt.Sprintf("chip-att-%d", idx)
	imgSrc, iw, ih, loading, failed := c.resolveAttachmentImage(att)

	frame := ui.Box().Key(id).Style(
		s.Width(theme.AIAttachComposerThumb), s.Height(theme.AIAttachComposerThumb),
		s.Radius(theme.RadiusMD), s.Overflow(s.Clip), s.Background(ais.MediaFrameBG),
		s.BorderWidth(1), s.BorderColor(ais.CapsuleBorder),
		s.Hover(s.BorderColor(pal.Accent)),
	)
	bui.Probe(frame, "ai-attachment-chip")

	frame.Children(func() {
		previewBtn := ui.ButtonBase().Key(id+"-preview").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label(theme.Tr("预览 ", "Preview ") + att.Name)
		bui.TactileCard(previewBtn, false, false, false, false)
		c.attachFileTooltip(previewBtn, att, iw, ih, failed, theme.Tr("点击放大预览", "Click to preview"))
		previewBtn.Children(func() {
			switch {
			case imgSrc != nil:
				img := imgSrc
				ui.Image(func() ui.ImageSource { return img }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			case loading:
				icons.Draw(icons.Image, theme.IconAction, pal.DuoIconColors(pal.TextSecondary))
			default:
				icons.Draw(icons.Image, theme.IconAction, pal.TintedIconColors(pal.Danger))
			}
		})
		previewBtn.OnClick(func() {
			c.openDraftLightbox(idx)
		})

		xStyle := []s.Attr{
			s.Position(s.Absolute), s.Top(theme.Space2), s.Right(theme.Space2),
			s.Width(theme.AIAttachComposerRemoveSize), s.Height(theme.AIAttachComposerRemoveSize),
			s.Radius(theme.RadiusPill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Background(pal.ImageOverlayBadgeBG()),
			s.Opacity(0.78),
			s.Hover(s.Background(pal.Danger), s.Opacity(1)),
		}
		if theme.GlassShellEnabled() {
			xStyle = append(xStyle, s.BorderWidth(1), s.BorderColor(ais.MediaFrameBG))
		}
		xBtn := ui.ButtonBase().Key(id+"-x").Style(xStyle...).
			Label(theme.Tr("移除 ", "Remove ") + att.Name)
		bui.Tooltip(xBtn, theme.Tr("移除附件", "Remove attachment"))
		xBtn.Children(func() {
			icons.DrawAnimated(icons.Close, theme.IconMicro, pal.MonoIconColors(pal.ImageOverlayBadgeFG()), false)
		})
		xBtn.OnClick(func() {
			c.removeDraftAttachment(att)
			c.mu.Lock()
			focusElement(c.composerHandle)
			c.mu.Unlock()
			c.requestRedraw()
		})
	})
}

func (c *Controller) renderComposerFileChip(pal theme.Palette, ais theme.AISurfaceColors, idx int, att model.Attachment) {
	id := fmt.Sprintf("chip-att-%d", idx)
	chip := ui.Row().Key(id).Style(
		s.Height(theme.HeightCompact), s.MaxWidth(s.Percent(100)), s.MinWidth(0),
		s.Padding(0, theme.Space4, 0, theme.Space8), s.Gap(theme.Space4), s.Align(s.Center), s.Radius(theme.RadiusMD),
		s.Hover(s.Background(ais.HoverBG), s.BorderColor(pal.Accent)),
	)
	if theme.GlassShellEnabled() {
		bui.GlassControlSurface(chip, false, false, false)
	} else {
		bui.AnimateSurfaceColors(chip, ais.CapsuleBG, ais.CapsuleBorder, true)
	}
	bui.Probe(chip, "ai-attachment-chip")

	chip.Children(func() {
		openBtn := ui.ButtonBase().Key(id+"-open").Style(s.Height(s.Fill), s.Shrink(1), s.MinWidth(0), s.Gap(theme.Space6), s.Align(s.Center), s.Cursor(s.CursorPointer)).Label(theme.Tr("查看 ", "Preview ") + att.Name)
		c.attachFileTooltip(openBtn, att, 0, 0, false, theme.Tr("点击查看详情", "Click to preview"))
		openBtn.Children(func() {
			icons.DrawAnimated(icons.Note, theme.IconAction, pal.DuoIconColors(pal.Accent), false)
			ui.Text(att.Name).Style(s.FontSize(theme.FontSmall), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(pal.Text), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).TruncateMiddle()
			if sz := formatAttachmentSize(att.Size); sz != "" {
				ui.Text(sz).Style(s.FontSize(theme.FontMeta), s.TextColor(pal.TextSecondary), s.NoShrink(true), s.SingleLine(true))
			}
		})
		openBtn.OnClick(func() {
			c.openDraftLightbox(idx)
		})

		xBtn := bui.IconButton(icons.Close, bui.IconButtonOptions{
			ID:       id + "-x",
			Label:    theme.Tr("移除 ", "Remove ") + att.Name,
			Tooltip:  theme.Tr("移除", "Remove"),
			Size:     theme.HeightMicro - theme.Space2,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusXS,
		}).Style(s.NoShrink(true))
		xBtn.OnClick(func() {
			c.removeDraftAttachment(att)
			c.mu.Lock()
			focusElement(c.composerHandle)
			c.mu.Unlock()
			c.requestRedraw()
		})
	})
}

func (c *Controller) attachFileTooltip(el ui.Element, att model.Attachment, iw, ih int, failed bool, actionHint string) {
	rows := []bui.TooltipRow{
		{
			Trigger: att.Name,
			Chips:   attachmentMetaTags(att, iw, ih),
		},
	}
	if failed {
		rows = append(rows, bui.TooltipRow{
			Detail:      theme.Tr("图片缓存不可用", "Cached image unavailable"),
			TriggerTone: bui.TooltipToneDanger,
		})
	} else if actionHint != "" {
		rows = append(rows, bui.TooltipRow{
			Detail: actionHint,
		})
	}
	bui.RichTooltip(el, bui.TooltipSpec{
		Placement: bui.TooltipAbove,
		Rows:      rows,
	})
}

func estimateAttachmentsHeight(atts []model.Attachment) float32 {
	if len(atts) == 0 {
		return 0
	}
	images, files := splitAttachmentsByKind(atts)
	var h float32
	if len(images) == 1 {
		h += theme.AIAttachSingleMaxH + theme.Space6
	} else if len(images) > 1 {
		rows := (len(images) + 2) / 3
		h += float32(rows)*(theme.AIAttachGridThumb+theme.Space6) + theme.Space4
	}
	if len(files) > 0 {
		h += theme.HeightCompact + theme.Space6
	}
	return h
}
