package editor

import (
	"strings"

	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

type webAction struct {
	entry           *webEmbed
	page            WebPreview
	note, kind, url string
	rev             uint64
	png             []byte
	preview         ui.ImageSource
}

func (s *Session) webMenu(c *ui.Context, e *webEmbed) {
	label := theme.Tr("网页选项", "Page options")
	more := bui.IconButton(c, icons.More, bui.IconButtonOptions{ID: "web-actions", Label: label, Tooltip: label, Size: theme.HeightCompact}).KeepFocus()
	more.DrawOver(func(_ *ui.Painter, r ui.Rect) { e.menu.TriggerRect = r })
	if more.Clicked() {
		e.menu.Open = !e.menu.Open
		e.menu.Cursor = -1
	}
	if !e.menu.Open {
		return
	}
	var options []bui.SelectOption
	add := func(id, zh, en string) {
		options = append(options, bui.SelectOption{ID: id, Value: id, Label: theme.Tr(zh, en)})
	}
	if !s.readOnly {
		url := ""
		if e.page != nil {
			url = e.page.Address()
		}
		if url != "" {
			if url != e.link {
				add("current", "用当前网址更新链接…", "Use current address…")
			}
			if !e.pending {
				add("capture", "保存网页快照…", "Save page snapshot…")
			}
		}
		add("paste", "粘贴分享链接…", "Paste share link…")
	}
	add("forget", "清除所有网页数据…", "Clear all web data…")
	pick := bui.SelectMenu(c, "web-options", options, &e.menu, "")
	if pick < 0 {
		return
	}
	a := &webAction{entry: e, page: e.page, note: s.notePath, rev: s.docRev, kind: options[pick].ID}
	host := s.host.(webEmbedHost)
	switch a.kind {
	case "current":
		a.url = e.page.Address()
	case "paste":
		a.url = strings.TrimSpace(c.ReadClipboard())
	case "capture":
		s.captureWebPage(a)
		return
	}
	if a.kind == "current" || a.kind == "paste" {
		if !s.canEmbedWeb(a.url) {
			host.NotifyPathError(theme.Tr("需要有效的 HTTPS 网址", "A valid HTTPS URL is required"))
			return
		}
		if a.url == e.link {
			host.NotifyPathError(theme.Tr("笔记已经使用这个网址", "The note already uses this address"))
			return
		}
	}
	s.webAction = a
	c.Invalidate()
}

func (s *Session) captureWebPage(a *webAction) {
	host := s.host.(webEmbedHost)
	e := a.entry
	e.pending = true
	go func() {
		raw, err := a.page.Capture()
		var img ui.ImageSource
		if err == nil {
			img, err = decodeEditorImage(raw, ".png", "image/png")
		}
		host.RunOnMain(func() {
			e.pending = false
			if !s.validWebAction(a) || s.webAction != nil {
				return
			}
			if err != nil || img == nil {
				host.NotifyPathError(theme.Tr("未能截取网页，请在加载完成后重试", "Could not capture the page. Retry after loading."))
				return
			}
			a.png, a.preview = raw, img
			s.webAction = a
			s.requestRedraw()
		})
	}()
}

func (s *Session) validWebAction(a *webAction) bool {
	e := a.entry
	if s.notePath != a.note || s.docRev != a.rev || e.page != a.page || s.webEmbedFor(e.webTarget) != e || !s.host.(webEmbedHost).WebNoteActive(s) {
		return false
	}
	if s.readOnly && (a.kind == "current" || a.kind == "paste" || a.kind == "capture") {
		return false
	}
	idx := s.blockIndexByID(e.id)
	return idx >= 0 && len(e.spans(&s.doc.Blocks[idx])) > 0 && (a.page == nil || !a.page.Closed())
}

func (s *Session) renderWebAction(c *ui.Context) {
	a := s.webAction
	if a == nil {
		return
	}
	if !s.validWebAction(a) {
		s.webAction = nil
		return
	}
	e := a.entry
	host := s.host.(webEmbedHost)
	opts := bui.ConfirmDialogOptions{ID: "web-confirm", Width: 500}
	switch a.kind {
	case "capture":
		opts.Title = theme.Tr("将快照插入笔记？", "Insert snapshot into the note?")
	case "current", "paste":
		opts.Title = theme.Tr("更新笔记中的链接？", "Update the link in the note?")
		opts.Description = theme.Tr("新地址将写入 Markdown，原网页会关闭。请检查地址中是否含有私人信息或临时凭证。", "The new URL will be written to Markdown and the page will close. Check for private information or temporary credentials.") + "\n\n" + a.url
		opts.ConfirmLabel = theme.Tr("更新链接", "Update link")
	case "forget":
		opts.Title = theme.Tr("清除所有网页数据？", "Clear all web data?")
		opts.Description = theme.Tr("这会清除本机 Block 中所有嵌入网站的登录、存储和阅读位置。已展开的网页会重新加载，未保存的编辑可能丢失。笔记和附件不变。", "This clears sign-ins, storage and reading positions for all embedded sites in Block on this device. Expanded pages will reload and may lose unsaved edits. Notes and attachments stay intact.")
		opts.ConfirmLabel = theme.Tr("清除数据", "Clear data")
		opts.Danger = true
	}
	open, ok := true, false
	if a.kind == "capture" {
		bui.Dialog(c, "web-snapshot", opts.Title, &open, bui.ModalLayout{Centered: true, Width: 520}, func() {
			bui.ModalBody(c, func() {
				bui.ModalTitle(c, opts.Title)
				_, h := c.Size()
				ui.Image(c.Key("snapshot"), a.preview).FillWidth().Height(max(48, min(320, h-230))).Fit(ui.Contain)
				bui.ModalDescription(c, theme.Tr("图片会作为附件插入链接下方。请先检查画面中是否有隐私信息。", "The image will be attached below the link. Check for private information first."))
				bui.ModalFooter(c, func() {
					if bui.ActionButton(c, "cancel", theme.Tr("取消", "Cancel"), nil, bui.ButtonSecondary, false).Clicked() {
						open = false
					}
					ok = bui.ActionButton(c, "insert", theme.Tr("插入快照", "Insert snapshot"), nil, bui.ButtonPrimary, false).Clicked()
				})
			})
		})
	} else {
		ok, _ = bui.ConfirmDialog(c, &open, opts)
	}
	if !ok && open {
		return
	}
	s.webAction = nil
	c.Invalidate()
	if !ok || !s.validWebAction(a) {
		return
	}
	switch a.kind {
	case "current", "paste":
		if !s.replaceWebLink(e, a.url) {
			host.NotifyPathError(theme.Tr("无法单独更新此链接", "Could not update this link independently"))
		}
	case "capture":
		if !s.importImageBytes(a.png, e.id, false, theme.Tr("网页快照", "Web snapshot"), 0) {
			host.NotifyPathError(theme.Tr("无法保存网页快照", "Could not save snapshot"))
		}
	case "forget":
		host.ClearWebData()
	}
}
