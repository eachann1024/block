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
		if e.page != nil {
			if url := e.page.Address(); url != "" && url != e.link {
				add("current", "用当前网址更新链接…", "Use current address…")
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

func (s *Session) validWebAction(a *webAction) bool {
	e := a.entry
	if s.notePath != a.note || s.docRev != a.rev || e.page != a.page || s.webEmbedFor(e.webTarget) != e || !s.host.(webEmbedHost).WebNoteActive(s) {
		return false
	}
	if s.readOnly && (a.kind == "current" || a.kind == "paste") {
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
	case "current", "paste":
		opts.Title = theme.Tr("更新笔记中的链接？", "Update the link in the note?")
		opts.Description = theme.Tr("新地址将写入 Markdown，原网页会关闭。请检查地址中是否含有私人信息或临时凭证。", "The new URL will be written to Markdown and the page will close. Check for private information or temporary credentials.") + "\n\n" + a.url
		opts.ConfirmLabel = theme.Tr("更新链接", "Update link")
	case "forget":
		opts.Title = theme.Tr("清除所有网页数据？", "Clear all web data?")
		opts.Description = theme.Tr("这会清除本机 Block 中所有嵌入网站的登录状态和网站存储。已展开的网页会重新加载，未保存的编辑可能丢失。笔记和附件不变。", "This clears sign-ins and site storage for all embedded sites in Block on this device. Expanded pages will reload and may lose unsaved edits. Notes and attachments stay intact.")
		opts.ConfirmLabel = theme.Tr("清除数据", "Clear data")
		opts.Danger = true
	}
	open := true
	ok, _ := bui.ConfirmDialog(c, &open, opts)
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
	case "forget":
		host.ClearWebData()
	}
}
