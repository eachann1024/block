package modals

import (
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"block/internal/feedback"
	"block/internal/files"
	"block/internal/icons"
	"block/internal/theme"
	internalui "block/internal/ui"
)

// feedbackMedia is a picture of the thread or the composer, decoded off the
// UI thread.
type feedbackMedia struct {
	loading bool
	failed  bool
	img     ui.ImageSource
	w, h    float32
}

// feedbackShot is the region screenshot: the window is captured first, then
// the user drags a box over the note area and the box is cut from the capture.
// --- Sync ---

// StartFeedbackSync starts the loop that keeps the thread and its unread
// count fresh: every 20 seconds while the panel is open, else every minute
// once this device has ever sent feedback, so an author reply lights the
// titlebar dot soon after it lands.
func (m *Manager) StartFeedbackSync() {
	if m.fb.wake != nil {
		return
	}
	m.fb.wake = make(chan struct{}, 1)
	go m.feedbackSyncLoop(m.fb.wake)
}

func (m *Manager) pokeFeedbackSync() {
	if m.fb.wake == nil {
		return
	}
	select {
	case m.fb.wake <- struct{}{}:
	default:
	}
}

func (m *Manager) feedbackSyncLoop(wake chan struct{}) {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
		case <-wake:
		}
		if feedback.Endpoint() != "" && (m.fb.panelOpen.Load() || feedback.HasOwner()) {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			conv, err := feedback.LoadConversation(ctx)
			cancel()
			m.postFeedback(func() { m.applyFeedbackConversation(conv, err) })
		}
		next := time.Minute
		if m.fb.panelOpen.Load() {
			next = 20 * time.Second
		}
		timer.Reset(next)
	}
}

func (m *Manager) applyFeedbackConversation(conv feedback.Conversation, err error) {
	fb := &m.fb
	if err != nil {
		if !fb.convLoaded {
			fb.convFailed = true
		}
		files.LogWarnf("feedback conversation load failed: %v", err)
		return
	}
	// An ongoing thread already gave the author a log, so replies start
	// with it off; only the first message attaches it by default.
	if !fb.convLoaded && len(conv.Messages) > 0 && !fb.updaterMode {
		fb.includeLog = false
	}
	fb.convLoaded, fb.convFailed = true, false
	known := make(map[string]bool, len(conv.Messages))
	for _, msg := range conv.Messages {
		known[msg.ID] = true
	}
	kept := fb.echo[:0]
	for _, msg := range fb.echo {
		if !known[msg.ID] {
			kept = append(kept, msg)
		}
	}
	fb.echo = kept
	if n := len(conv.Messages) + len(fb.echo); n != fb.lastCount {
		fb.lastCount = n
		fb.scrollToEnd = true
	}
	fb.conv = conv
	if m.feedbackOpen {
		m.markFeedbackRead()
	}
}

// PreviewFeedbackConversation shows conv as the thread without the service,
// for offscreen snapshots.
func (m *Manager) PreviewFeedbackConversation(conv feedback.Conversation) {
	m.applyFeedbackConversation(conv, nil)
}

// markFeedbackRead clears the unread count here at once and tells the
// service in the background.
func (m *Manager) markFeedbackRead() {
	fb := &m.fb
	if fb.conv.UnreadCount == 0 || fb.markingRead || len(fb.conv.Messages) == 0 {
		return
	}
	last := fb.conv.Messages[len(fb.conv.Messages)-1].ID
	fb.conv.UnreadCount = 0
	fb.markingRead = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := feedback.MarkRead(ctx, last)
		cancel()
		m.postFeedback(func() {
			fb.markingRead = false
			if err != nil {
				files.LogWarnf("feedback mark read failed: %v", err)
			}
		})
	}()
}

// FeedbackUnread reports whether the author replied since the panel was
// last open.
func (m *Manager) FeedbackUnread() bool {
	return !m.feedbackOpen && m.fb.conv.UnreadCount > 0
}

func (m *Manager) feedbackMessages() []feedback.Message {
	if len(m.fb.echo) == 0 {
		return m.fb.conv.Messages
	}
	out := make([]feedback.Message, 0, len(m.fb.conv.Messages)+len(m.fb.echo))
	out = append(out, m.fb.conv.Messages...)
	return append(out, m.fb.echo...)
}

func (m *Manager) feedbackMediaFor(key string, load func() ([]byte, error)) *feedbackMedia {
	if m.fb.media == nil {
		m.fb.media = map[string]*feedbackMedia{}
	}
	if med, ok := m.fb.media[key]; ok {
		return med
	}
	med := &feedbackMedia{loading: true}
	m.fb.media[key] = med
	go func() {
		data, err := load()
		var src ui.ImageSource
		if err == nil {
			src, err = ui.DecodeImage(data)
		}
		m.postFeedback(func() {
			med.loading = false
			if err != nil {
				med.failed = true
				return
			}
			med.img = src
			med.w, med.h = ui.ImageSize(src)
		})
	}()
	return med
}

// --- Panel ---

// RenderFeedbackPanel draws the feedback chat below the dock's header;
// padTop clears a header that floats over the content.
func (m *Manager) RenderFeedbackPanel(padTop float32) {
	if m.fb.view == feedbackViewLog {
		m.renderFeedbackLogPane(padTop)
		return
	}
	pad := theme.Space12
	if theme.GlassShellEnabled() {
		pad = theme.GlassShellPad
	}
	if m.fb.chatScroll == nil {
		m.fb.chatScroll = ui.NewScrollState()
	}
	if m.fb.scrollToEnd {
		m.fb.chatScroll.ScrollTo(0, math.MaxFloat32)
		m.fb.scrollToEnd = false
	}
	list := internalui.Scroll(m.fb.chatScroll).Key("feedback-chat-scroll").Style(
		s.Direction(s.Vertical), s.Grow(1), s.MinHeight(0), s.Width(s.Fill),
	)
	internalui.ScrollEdgeFade(list, m.fb.chatScroll, 0)
	list.Children(func() {
		ui.Column().Key("feedback-chat-list").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(padTop+theme.Space8, pad, theme.Space12, pad), s.Gap(theme.Space10)).
			Children(func() { m.renderFeedbackThread() })
	})
	m.renderFeedbackComposer(pad)
}

func (m *Manager) renderFeedbackThread() {
	pal := theme.Ocean()
	msgs := m.feedbackMessages()
	if len(msgs) == 0 && m.fb.sender == nil {
		if !m.fb.convLoaded && !m.fb.convFailed && feedback.Endpoint() != "" {
			ui.Box().Key("feedback-chat-loading").Style(s.Width(s.Fill), s.Padding(theme.Space24, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Spinner().Style(s.FontSize(theme.FontTitle), s.TextColor(pal.TextSecondary))
			})
			return
		}
		ui.Column().Key("feedback-empty").Style(s.Width(s.Fill), s.Padding(theme.Space24, theme.Space8), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
			icons.Draw(icons.MessageSquare, 28, pal.DuoIconColors(pal.TextSecondary))
			internalui.EmptyHeading(theme.Tr("直接跟作者说", "Talk to the author"))
			internalui.EmptyLead(theme.Tr("截图和日志可以一起发，作者的回复会出现在这里。",
				"Send screenshots and logs along. The author's replies show up here.")).Style(s.TextAlign(s.Center))
		})
		return
	}
	var prev time.Time
	for i, msg := range msgs {
		t := msg.Time().Local()
		if i == 0 || t.Sub(prev) > 15*time.Minute {
			ui.Text(feedbackTimeLabel(t)).Key("feedback-time-"+msg.ID).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.AlignSelf(s.Center), s.SingleLine(true))
		}
		prev = t
		if msg.Role == feedback.RoleAuthor {
			m.renderFeedbackAuthorMessage(msg)
		} else {
			m.renderFeedbackUserMessage(msg)
		}
	}
	if m.fb.sender != nil {
		m.renderFeedbackPending(m.fb.sender.Snapshot())
	}
}

func feedbackTimeLabel(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := time.Now()
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return theme.Tr("今天 ", "Today ") + t.Format("15:04")
	case y1 == y2 && now.Sub(t) < 48*time.Hour && now.AddDate(0, 0, -1).Day() == d2:
		return theme.Tr("昨天 ", "Yesterday ") + t.Format("15:04")
	case y1 == y2:
		return fmt.Sprintf(theme.Tr("%d月%d日 %s", "%[1]d/%[2]d %[3]s"), int(m2), d2, t.Format("15:04"))
	}
	return t.Format("2006-01-02 15:04")
}

func feedbackUserBubble(key, text string) {
	c := ui.Current()
	pal := theme.Ocean()
	bubble := ui.Box().Key(key).Style(s.MaxWidth(s.Percent(theme.AIChatBubbleMaxPct)), s.Padding(theme.Space8, theme.Space12))
	if theme.GlassShellEnabled() {
		internalui.GlassUserBubbleSurface(bubble)
		if theme.GlassUsesOpaqueSurface(c.Preferences()) {
			bubble.Style(s.Background(pal.Glass(false).AIUserBubbleBG.Over(pal.Sidebar)))
		}
	} else {
		bubble.Style(s.Radius(theme.RadiusXL), s.Background(pal.AISurface().UserBubbleBG))
	}
	bubble.Children(func() {
		ui.Text(text).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text))
	})
}

func (m *Manager) renderFeedbackUserMessage(msg feedback.Message) {
	ui.Column().Key("feedback-msg-"+msg.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.End), s.Gap(theme.Space6), internalui.CascadeRowTransition(0)).Children(func() {
		m.renderFeedbackMessageFiles(msg, s.End)
		if strings.TrimSpace(msg.Message) != "" {
			feedbackUserBubble("feedback-msg-text-"+msg.ID, msg.Message)
		}
	})
}

func (m *Manager) renderFeedbackAuthorMessage(msg feedback.Message) {
	pal := theme.Ocean()
	ui.Column().Key("feedback-msg-"+msg.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Start), s.Gap(theme.Space6), internalui.CascadeRowTransition(0)).Children(func() {
		if strings.TrimSpace(msg.Message) != "" {
			bubble := ui.Box().Key("feedback-msg-text-"+msg.ID).Style(s.MaxWidth(s.Percent(theme.AIChatBubbleMaxPct)), s.Padding(theme.Space8, theme.Space12))
			if theme.GlassShellEnabled() {
				internalui.GroupCardSurface(bubble)
			} else {
				bubble.Style(s.Radius(theme.RadiusXL), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(pal.Hairline))
			}
			internalui.Probe(bubble, "feedback-author-message")
			bubble.Children(func() {
				ui.Text(msg.Message).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text))
			})
		}
		m.renderFeedbackMessageFiles(msg, s.Start)
	})
}

func (m *Manager) renderFeedbackMessageFiles(msg feedback.Message, align s.Alignment) {
	if len(msg.Files) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6), s.Align(align)).Children(func() {
		for _, f := range msg.Files {
			if f.Kind == "image" && f.Index >= 0 {
				m.renderFeedbackRemoteImage(msg.ID, f)
				continue
			}
			feedbackFileChip("feedback-file-"+msg.ID+"-"+strconv.Itoa(f.Index), f)
		}
	})
}

func feedbackFileChip(key string, f feedback.MessageFile) {
	pal := theme.Ocean()
	glyph := feedbackAttachmentIcon(feedbackKindOf(f.Kind), f.Name)
	label := f.Name
	if f.Kind == "log" {
		glyph = icons.ShieldCheck
		label = theme.Tr("已附诊断日志", "Diagnostic log attached")
	}
	chip := ui.Row().Key(key).Style(s.Height(theme.HeightCompact), s.MaxWidth(s.Percent(theme.AIChatBubbleMaxPct)), s.MinWidth(0), s.Padding(0, theme.Space10, 0, theme.Space10), s.Gap(theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusPill))
	if theme.GlassShellEnabled() {
		chip.Style(s.Background(pal.Hover))
	} else {
		chip.Style(s.Background(pal.Shell))
	}
	chip.Children(func() {
		icons.Draw(glyph, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
		ui.Text(label).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0)).TruncateMiddle()
	})
}

func feedbackKindOf(kind string) feedback.Kind {
	switch kind {
	case "image":
		return feedback.KindImage
	case "video":
		return feedback.KindVideo
	}
	return feedback.KindFile
}

func (m *Manager) renderFeedbackRemoteImage(messageID string, f feedback.MessageFile) {
	key := messageID + "/" + strconv.Itoa(f.Index)
	med := m.feedbackMediaFor(key, func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return feedback.FetchMedia(ctx, messageID, f.Index, feedback.MaxImageBytes)
	})
	feedbackImageThumb("feedback-img-"+key, f.Name, med, 180, 220, func() {
		if med.img != nil {
			m.fb.lightboxKey = key
			m.fb.lightbox = internalui.LightboxState{Open: true, FitMode: true}
			m.requestRedraw()
		}
	})
}

// feedbackImageThumb draws a picture scaled into maxW×maxH (a placeholder
// while it loads) and runs onClick on click.
func feedbackImageThumb(key, name string, med *feedbackMedia, maxW, maxH float32, onClick func()) {
	pal := theme.Ocean()
	w, h := maxW, maxH*0.6
	if med.img != nil && med.w > 0 && med.h > 0 {
		w = min(maxW, med.w)
		h = w * med.h / med.w
		if h > maxH {
			h = maxH
			w = h * med.w / med.h
		}
	}
	btn := ui.ButtonBase().Key(key).Style(s.Width(w), s.Height(h), s.NoShrink(true), s.Radius(theme.RadiusMD), s.Overflow(s.Clip), s.Background(pal.Shell)).Label(name)
	if med.img != nil {
		btn.Style(s.Cursor(s.CursorPointer))
	}
	btn.Children(func() {
		switch {
		case med.img != nil:
			img := med.img
			ui.Image(func() ui.ImageSource { return img }).Fit(ui.Cover).Style(s.Width(w), s.Height(h))
		case med.failed:
			ui.Box().Style(s.Width(w), s.Height(h), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				icons.Draw(icons.Image, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
			})
		default:
			ui.Box().Style(s.Width(w), s.Height(h), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Spinner().Style(s.FontSize(theme.FontBody), s.TextColor(pal.TextSecondary))
			})
		}
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func (m *Manager) renderFeedbackPending(snap feedback.Snapshot) {
	pal := theme.Ocean()
	failed := snap.Phase == feedback.PhaseFailed
	ui.Column().Key("feedback-pending").Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.End), s.Gap(theme.Space6), internalui.CascadeRowTransition(0)).Children(func() {
		for i, a := range m.fb.sendAtts {
			feedbackFileChip("feedback-pending-att-"+a.ID, feedback.MessageFile{Index: i, Name: a.Name, Kind: feedbackKindName(a.Kind)})
		}
		if m.fb.sendLog {
			feedbackFileChip("feedback-pending-log", feedback.MessageFile{Name: "block.log", Kind: "log"})
		}
		feedbackUserBubble("feedback-pending-text", m.fb.sendText)
		if !failed {
			ui.Spinner().Style(s.FontSize(theme.FontMeta), s.TextColor(pal.TextSecondary))
			return
		}
		feedbackBand("feedback-send-error", feedbackSendErrorText(snap.Err), true, nil)
		ui.Row().Style(s.Gap(theme.Space6), s.Align(s.Center)).Children(func() {
			internalui.BtnBack("feedback-send-back", internalui.PresetOptions{
				Label:  theme.Tr("撤回编辑", "Edit again"),
				Style:  internalui.StyleRef(internalui.ButtonSecondary),
				Height: theme.HeightCompact,
			}).OnClick(func() {
				m.backToFeedbackForm()
				m.requestRedraw()
			})
			if feedbackRetryable(snap.Err) {
				internalui.BtnRetry("feedback-send-retry", internalui.PresetOptions{
					Style:  internalui.StyleRef(internalui.ButtonPrimary),
					Height: theme.HeightCompact,
				}).OnClick(func() {
					m.fb.failToasted = false
					m.fb.sender.Retry()
					m.requestRedraw()
				})
			}
		})
	})
}

// --- Composer ---

func (m *Manager) renderFeedbackComposer(pad float32) {
	pal := theme.Ocean()
	fb := &m.fb
	glass := theme.GlassShellEnabled()
	outer := ui.Column().Key("feedback-composer-outer").Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(theme.Space4, pad, pad, pad), s.Gap(theme.Space8))
	outer.Children(func() {
		total := feedback.TotalBytes(fb.attachments)
		switch {
		case m.feedbackErr != "":
			feedbackBand("feedback-error", m.feedbackErr, true, nil)
		case m.feedbackOverLimit() > 0:
			feedbackBand("feedback-limit", fmt.Sprintf(theme.Tr(
				"视频最大 %s，其他文件最大 %s。把录屏剪短到出问题的那几秒再试。",
				"Videos up to %s, other files up to %s. Trim the recording to the few seconds that show the problem."),
				feedback.FormatBytes(feedback.MaxVideoBytes), feedback.FormatBytes(feedback.MaxFileBytes)), true, func() {
				internalui.BtnDelete("feedback-remove-over", internalui.PresetOptions{
					Label:  theme.Tr("移除超限项", "Remove oversized"),
					Style:  internalui.StyleRef(internalui.ButtonSecondary),
					Height: theme.HeightCompact,
				}).OnClick(func() {
					m.removeFeedbackOverLimit()
					m.requestRedraw()
				})
			})
		case total > feedback.MaxTotalBytes:
			feedbackBand("feedback-limit", fmt.Sprintf(theme.Tr(
				"附件合计最多 %s，现在是 %s。移除一些再发。",
				"Attachments can total %s; these total %s. Remove some to send."),
				feedback.FormatBytes(feedback.MaxTotalBytes), feedback.FormatBytes(total)), true, nil)
		case fb.notice != "":
			feedbackBand("feedback-notice", fb.notice, false, nil)
		}

		shell := ui.Column().Key("feedback-composer").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.Space12), s.Gap(theme.Space8))
		if glass {
			internalui.GlassAIInputSurface(shell, shell.FocusWithin())
		} else {
			shell.Style(s.Radius(theme.RadiusXL), s.Background(pal.AISurface().ComposerBG))
		}
		shell.OnFileDrop(func(dropped []string) {
			if len(dropped) > 0 {
				m.addFeedbackFiles(dropped)
				m.requestRedraw()
			}
		})
		shell.Children(func() {
			if len(fb.attachments) > 0 || len(fb.pending) > 0 {
				ui.Row().Key("feedback-composer-atts").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space6), s.Wrap(true)).Children(func() {
					for _, a := range fb.attachments {
						m.renderFeedbackComposerAtt(a)
					}
					if len(fb.pending) > 0 {
						ui.Box().Key("feedback-att-pending").Style(s.Width(64), s.Height(44), s.Radius(theme.RadiusSM), s.Background(pal.Shell), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Spinner().Style(s.FontSize(theme.FontBody), s.TextColor(pal.Accent))
						})
					}
				})
			}

			ph := theme.Tr("说说遇到的问题或想法", "Describe a problem or an idea")
			if len(fb.conv.Messages) > 0 || len(fb.echo) > 0 {
				ph = theme.Tr("回复作者", "Reply to the author")
			}
			msgSig := ui.NewSignal(m.feedbackMessage)
			in := ui.TextAreaBase(msgSig).Lines(1, 8).Placeholder(ph)
			in.Key("feedback-message").
				Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0), s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.TextColor(pal.Text), s.CaretColor(pal.Accent), s.PlaceholderColor(pal.Placeholder)).Label(theme.Tr("反馈内容", "Feedback message"))
			internalui.AutoHideScrollbars(in.Element)
			internalui.Probe(in.Element, "feedback-message")
			svc := internalui.CurrentServices()
			in.OnPaste(func(string) bool { return m.handleFeedbackPaste(svc) })
			internalui.InputEditMenu(in.Element)
			in.OnTextKey(internalui.WithHostChords(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				m.feedbackMessage = k.Text()
				if m.feedbackCanSend() {
					m.submitFeedback()
					k.SetText(m.feedbackMessage)
					msgSig.Set(m.feedbackMessage)
					m.requestRedraw()
				}
				return true
			}))
			in.OnChange(func() {
				m.feedbackMessage = msgSig.Peek()
				m.feedbackErr = ""
				m.persistFeedbackDraft()
				m.requestRedraw()
			})

			full := len(fb.attachments)+len(fb.pending) >= feedback.MaxAttachments
			ui.Row().Key("feedback-composer-actions").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space4), s.Align(s.Center)).Children(func() {
				ui.Spacer()
				attach := internalui.IconButton(icons.Paperclip, internalui.IconButtonOptions{
					ID:           "feedback-add-file",
					Label:        theme.Tr("添加图片或文件", "Add images or files"),
					Tooltip:      theme.Tr("添加图片或文件", "Add images or files"),
					TooltipAbove: true,
					Size:         theme.AIComposerActionSize,
					IconSize:     theme.IconInline,
					Disabled:     full,
				})
				if glass {
					internalui.GlassControlSurface(attach, false, false, false)
				}
				attach.OnClick(func() {
					if !full {
						m.pickFeedbackFiles(false)
					}
				})
				canSend := m.feedbackCanSend()
				sendBG, sendFG, cursor := pal.Selected, pal.TextSecondary, s.CursorDefault
				if canSend {
					sendBG, sendFG, cursor = pal.Accent, pal.AccentText, s.CursorPointer
				}
				send := ui.ButtonBase().Key("feedback-send").
					Style(s.Width(theme.AIComposerActionSize), s.Height(theme.AIComposerActionSize), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.Cursor(cursor), s.Background(sendBG)).Disabled(!canSend).DimDisabled(false).
					Label(theme.Tr("发送", "Send"))
				if canSend {
					send.Style(s.Hover(s.Background(pal.AccentHover)))
				}
				internalui.Probe(send, "feedback-send")
				internalui.TrackClick(send, "feedback-send", !canSend)
				send.Children(func() {
					icons.Draw(icons.ArrowUp, theme.IconMicro, pal.MonoIconColors(sendFG))
				})
				send.OnClick(func() {
					if canSend {
						m.submitFeedback()
						m.requestRedraw()
					}
				})
			})
		})

		m.renderFeedbackLogStrip()
	})
}

func (m *Manager) renderFeedbackLogStrip() {
	pal := theme.Ocean()
	fb := &m.fb
	hasLog := len(fb.log.Lines) > 0
	logOn := fb.includeLog && hasLog

	ui.Row().Key("feedback-log-strip").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, theme.Space4, 0, theme.Space2), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
		btn := ui.ButtonBase().Key("feedback-log-view").Style(s.Grow(1), s.MinWidth(0), s.Height(theme.HeightCompact), s.Padding(0, theme.Space6, 0, theme.Space6), s.Gap(theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusSM)).Disabled(!hasLog).DimDisabled(false).
			Label(theme.Tr("查看将要发送的日志", "View the log that will be sent"))
		if hasLog {
			btn.Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.Hover)), s.Pressed(s.Background(pal.Selected)))
		}
		internalui.AnimateSurfaceColors(btn, s.Transparent, s.Transparent, false)
		internalui.Probe(btn, "feedback-log-view")
		internalui.TrackClick(btn, "feedback-log-view", !hasLog)
		if hasLog {
			internalui.RichTooltip(btn, internalui.TooltipSpec{
				Placement: internalui.TooltipAbove,
				Rows: []internalui.TooltipRow{{
					Trigger: theme.Tr("点击查看将要发送的日志", "Inspect the log before sending"),
					Detail: theme.Tr("用户名、路径、标题、密钥与邮箱均已打码，从不含笔记正文、AI 对话与剪贴板。",
						"Names, paths, titles, keys and emails are masked. Never includes note text, AI chats or clipboard."),
				}},
			})
		}
		iconFG, labelFG := pal.TextSecondary, pal.TextSecondary
		if logOn {
			iconFG, labelFG = pal.Accent, pal.Text
		}
		viewFG := pal.TextSecondary
		btn.Children(func() {
			icons.Draw(icons.ShieldCheck, theme.IconInline, pal.DuoIconColors(iconFG))
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space4), s.Align(s.Center)).Children(func() {
				ui.Text(theme.Tr("附带脱敏日志", "Masked log")).
					Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
						theme.WeightControl)), s.TextColor(labelFG), s.SingleLine(true), s.NoShrink(true))
				ui.Text(theme.Tr("· 不含笔记", "· No notes")).
					Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			})
			if hasLog {
				ui.Row().Style(s.NoShrink(true), s.Gap(theme.Space2), s.Align(s.Center)).Children(func() {
					ui.Text(theme.Tr("查看", "View")).
						Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(viewFG), s.SingleLine(true))
					icons.Draw(icons.ChevronRight, theme.IconMicro, pal.MonoIconColors(viewFG))
				})
			}
		})
		btn.OnClick(func() {
			if hasLog {
				fb.view = feedbackViewLog
				m.requestRedraw()
			}
		})
		internalui.SwitchWithOptions(internalui.SwitchOptions{
			ID:       "feedback-log-check",
			Label:    theme.Tr("附带脱敏日志", "Attach masked log"),
			Value:    &fb.includeLog,
			Size:     internalui.SwitchCompact,
			Disabled: !hasLog,
		})
	})
}

func (m *Manager) renderFeedbackComposerAtt(a feedback.Attachment) {
	pal := theme.Ocean()
	over := a.OverLimit()
	box := ui.Box().Key("feedback-att-" + a.ID).Style(s.NoShrink(true), internalui.CascadeRowTransition(0))
	box.Children(func() {
		if a.Kind == feedback.KindImage {
			path := a.UploadPath
			med := m.feedbackMediaFor("local/"+a.ID, func() ([]byte, error) {
				st, err := os.Stat(path)
				if err != nil {
					return nil, err
				}
				if st.Size() > feedback.MaxImageBytes {
					return nil, fmt.Errorf("feedback: preview too large")
				}
				return os.ReadFile(path)
			})
			tw, th := float32(64), float32(44)
			if med.img != nil && med.w > 0 && med.h > 0 {
				tw = min(max(th*med.w/med.h, th), 2*th+th/4)
			}
			thumb := ui.Box().Style(s.Width(tw), s.Height(th), s.Radius(theme.RadiusSM), s.Overflow(s.Clip), s.Background(pal.Shell), s.BorderWidth(1), s.BorderColor(pal.Hairline))
			if over {
				thumb.Style(s.BorderWidth(1.5), s.BorderColor(pal.Danger))
			}
			thumb.Children(func() {
				if med.img != nil {
					img := med.img
					ui.Image(func() ui.ImageSource { return img }).Fit(ui.Cover).Style(s.Width(tw), s.Height(th))
				}
			})
		} else {
			chip := ui.Row().Style(s.Height(44), s.MaxWidth(180), s.Padding(0, theme.Space10, 0, theme.Space10), s.Gap(theme.Space6), s.Align(s.Center), s.Radius(theme.RadiusSM), s.Background(pal.Shell))
			if over {
				chip.Style(s.Background(pal.DangerSurface))
			}
			chip.Children(func() {
				icons.Draw(feedbackAttachmentIcon(a.Kind, a.Name), theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
				ui.Column().Style(s.Shrink(1), s.MinWidth(0)).Children(func() {
					ui.Text(a.Name).Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(pal.Text), s.SingleLine(true), s.Ellipsis("…")).TruncateMiddle()
					color := pal.TextSecondary
					if over {
						color = pal.MenuDangerFG
					}
					if a.Kind == feedback.KindVideo && a.Duration > 0 {
						tagTone := internalui.TagNeutral
						if over {
							tagTone = internalui.TagDanger
						}
						ui.Row().Style(s.Gap(theme.Space6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
							internalui.SemanticTag(internalui.TagOptions{
								Label:   feedback.FormatDuration(a.Duration),
								Tone:    tagTone,
								Mono:    true,
								Compact: true,
							})
							feedbackMeta(feedback.FormatBytes(a.Bytes), color)
						})
					} else {
						feedbackMeta(feedback.FormatBytes(a.Bytes), color)
					}
				})
			})
		}
		ui.Box().Style(s.Position(s.Absolute), s.Top(-6), s.Right(-6)).Children(func() {
			attID := a.ID
			rm := internalui.IconButton(icons.Close, internalui.IconButtonOptions{
				ID:         "feedback-att-remove-" + attID,
				Label:      fmt.Sprintf(theme.Tr("移除 %s", "Remove %s"), a.Name),
				Size:       18,
				IconSize:   10,
				Radius:     theme.RadiusPill,
				CardBorder: true,
			})
			rm.OnClick(func() {
				delete(m.fb.media, "local/"+attID)
				m.removeFeedbackAttachment(attID)
				m.requestRedraw()
			})
		})
	})
}

// --- Log preview ---

func (m *Manager) renderFeedbackLogPane(padTop float32) {
	pal := theme.Ocean()
	fb := &m.fb
	pad := theme.Space12
	if theme.GlassShellEnabled() {
		pad = theme.GlassShellPad
	}
	ui.Column().Key("feedback-logview").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(padTop+theme.Space4, pad, pad, pad), s.Gap(theme.Space10), internalui.SurfaceStageTransition()).Children(func() {
		privacy := ui.Row().Key("feedback-log-privacy").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.Space10, theme.Space12), s.Gap(theme.Space10), s.Align(s.Start), s.Radius(theme.RadiusMD))
		if theme.GlassShellEnabled() {
			privacy.Style(s.Background(pal.Hover))
		} else {
			privacy.Style(s.Background(pal.HintBand), s.BorderWidth(1), s.BorderColor(pal.Hairline))
		}
		privacy.Children(func() {
			ui.Box().Style(s.Padding(theme.Space2, 0, 0, 0), s.NoShrink(true)).Children(func() {
				icons.Draw(icons.ShieldCheck, theme.IconRow, pal.DuoIconColors(pal.Accent))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space2)).Children(func() {
				ui.Text(theme.Tr("不含笔记正文、AI 对话与剪贴板内容",
					"Never includes note text, AI chats, or clipboard")).
					Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
						theme.WeightControl)), s.TextColor(pal.Text), s.Width(s.Fill), s.MinWidth(0))
				ui.Text(theme.Tr("用户名、路径、标题、密钥、邮箱与网址已替换为打码标签，以下就是将要发送的全部内容。",
					"User names, paths, titles, keys, emails, and URLs are replaced with mask tags. Everything below is all that will be sent.")).
					Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.Width(s.Fill), s.MinWidth(0))
			})
		})
		if fb.logScroll == nil {
			fb.logScroll = ui.NewScrollState()
		}
		box := internalui.Scroll(fb.logScroll).Key("feedback-log-lines").Style(
			s.Direction(s.Vertical), s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.MinHeight(0), s.Padding(theme.Space8, theme.Space10),
		)
		if theme.GlassShellEnabled() {
			internalui.GroupCardSurface(box)
		} else {
			box.Style(s.Radius(theme.RadiusMD), s.Background(pal.Shell), s.BorderWidth(1), s.BorderColor(pal.Hairline))
		}
		box.Children(func() {
			for _, line := range fb.log.Lines {
				feedbackLogLine(line)
			}
		})
		ui.Row().Key("feedback-log-footer").Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space12), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
				internalui.SwitchWithOptions(internalui.SwitchOptions{
					ID:    "feedback-log-include",
					Label: theme.Tr("随反馈附带", "Include with report"),
					Value: &fb.includeLog,
					Size:  internalui.SwitchCompact,
				})
				toggleLabel := theme.Tr("随反馈附带", "Include with report")
				if !fb.includeLog {
					toggleLabel = theme.Tr("暂不附带", "Not included")
				}
				ui.Text(toggleLabel).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			})
			copied := time.Since(fb.copiedAt) < 1500*time.Millisecond
			label, glyph := theme.Tr("复制", "Copy"), icons.Copy
			if copied {
				label, glyph = theme.Tr("已复制", "Copied"), icons.Check
			}
			internalui.ActionButton("feedback-log-copy", label, &glyph, internalui.ButtonSecondary, false).OnClick(func() {
				internalui.CurrentServices().WriteClipboard(fb.log.Text)
				fb.copiedAt = time.Now()
				m.requestRedraw()
				time.AfterFunc(1600*time.Millisecond, m.requestRedraw)
			})
		})
	})
}

// --- Overlays: picture viewer and pasted images ---

func (m *Manager) renderFeedbackOverlays() {
	if m.fb.lightbox.Open {
		m.renderFeedbackLightbox()
	}
}

// handleFeedbackPaste turns a pasted file list or bitmap into attachments.
// It reports false for ordinary text so the input pastes it as usual.
func (m *Manager) handleFeedbackPaste(svc internalui.Services) bool {
	if data := svc.ReadClipboardData(transfer.FileList); len(data.Items()) > 0 {
		if paths, _ := data.Files(); len(paths) > 0 {
			files.LogActionf("feedback paste files=%d", len(paths))
			m.addFeedbackFiles(paths)
			return true
		}
	}
	// Browsers can put an image and its URL on the clipboard together.
	data := svc.ReadClipboardData(transfer.PNG, "image/jpeg", "image/webp", "image/gif")
	for _, f := range []struct {
		format transfer.Format
		ext    string
	}{{transfer.PNG, "png"}, {"image/jpeg", "jpg"}, {"image/webp", "webp"}, {"image/gif", "gif"}} {
		if raw, err := data.Read(f.format); err == nil && len(raw) > 0 {
			files.LogActionf("feedback paste image=%s bytes=%d", f.ext, len(raw))
			m.addFeedbackImageBytes(raw, f.ext)
			return true
		}
	}
	return false
}

func (m *Manager) addFeedbackImageBytes(raw []byte, ext string) {
	fb := &m.fb
	fb.notice = ""
	m.feedbackErr = ""
	if len(fb.attachments)+len(fb.pending) >= feedback.MaxAttachments {
		fb.notice = fmt.Sprintf(theme.Tr("最多 %d 个附件。", "Up to %d attachments."), feedback.MaxAttachments)
		return
	}
	token := "paste:" + strconv.FormatInt(time.Now().UnixNano(), 36)
	fb.pending = append(fb.pending, token)
	go func() {
		att, err := feedback.PastedImage(raw, ext)
		m.postFeedback(func() {
			for i, p := range fb.pending {
				if p == token {
					fb.pending = append(fb.pending[:i], fb.pending[i+1:]...)
					break
				}
			}
			if err != nil {
				files.LogWarnf("feedback pasted image rejected: ext=%s bytes=%d err=%v", ext, len(raw), err)
				fb.notice = theme.Tr("这张图片读不了，没有加入。", "That image could not be read and was not added.")
				return
			}
			fb.attachments = append(fb.attachments, att)
		})
	}()
}

func (m *Manager) renderFeedbackLightbox() {
	med := m.fb.media[m.fb.lightboxKey]
	if med == nil || med.img == nil {
		m.fb.lightbox.Open = false
		return
	}
	items := []internalui.LightboxItem{{
		ID:      m.fb.lightboxKey,
		Name:    theme.Tr("图片", "Image"),
		IsImage: true,
		Image:   med.img,
		ImageW:  int(med.w),
		ImageH:  int(med.h),
	}}
	internalui.RenderLightbox("feedback-lightbox", &m.fb.lightbox, items, internalui.LightboxCallbacks{
		OnClose: func() { m.fb.lightbox.Open = false },
	})
}
