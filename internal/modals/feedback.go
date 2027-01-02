package modals

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"block/internal/feedback"
	"block/internal/files"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"block/internal/updater"
)

// Feedback is a chat with the author in the right-hand dock: the thread the
// service keeps for this device, the report being sent as a pending bubble,
// and a composer that takes text, pasted or picked files and the masked log.

const feedbackLogLines = 300

type feedbackView uint8

const (
	feedbackViewForm feedbackView = iota
	feedbackViewLog
)

type feedbackAttachments struct {
	attachments []feedback.Attachment
	pending     []string
	notice      string
	generation  uint64
	picking     bool
}

func (fb *feedbackUI) draftFiles() *feedbackAttachments {
	if fb.updaterMode {
		return &fb.updaterFiles
	}
	return &fb.regularFiles
}

func (d *feedbackAttachments) cancelPending() {
	d.generation++
	d.picking = false
	d.pending = nil
}

// feedbackUI is the dialog state beyond the text draft: attachments, the
// diagnostic log choice and the upload in flight. Attachments live for the
// session only; the text draft is what persists.
type feedbackUI struct {
	view             feedbackView
	regularFiles     feedbackAttachments
	updaterFiles     feedbackAttachments
	includeLog       bool
	includeHistory   bool
	logExpiryNotice  bool
	logRequest       uint64
	regularLogChosen bool
	logLoading       bool
	log              files.DiagnosticLog
	logScroll        ui.ScrollState
	copiedAt         time.Time

	sender        *feedback.Sender
	submitting    bool
	sendText      string                // message of the report in flight, shown as a pending bubble
	sendAtts      []feedback.Attachment // attachments the report in flight owns
	sendLog       bool
	failToasted   bool
	lastRequestID string // reused when resending identical content after cancel
	lastSubmitKey string

	// The thread with the author, refreshed by the sync loop.
	conv        feedback.Conversation
	convLoaded  bool
	convFailed  bool
	echo        []feedback.Message // sent here, not yet in conv
	markingRead bool
	chatScroll  ui.ScrollState
	scrollToEnd bool
	lastCount   int
	media       map[string]*feedbackMedia
	lightbox    bui.LightboxState
	lightboxKey string
	panelOpen   atomic.Bool
	wake        chan struct{}

	// Isolated state when opened from the updater diagnostics feedback flow so
	// ordinary user feedback drafts and personal attachments are never clobbered
	// or accidentally attached.
	updaterMode       bool
	updaterDraftMsg   string
	stashedMessage    string
	stashedCategory   string
	stashedContact    string
	sendUpdater       bool
	stashedIncludeLog bool

	mu    sync.Mutex
	inbox []func() // worker results, applied on the UI thread by pumpFeedback
}

// postFeedback hands a worker's result to the UI thread.
func (m *Manager) postFeedback(fn func()) {
	m.fb.mu.Lock()
	m.fb.inbox = append(m.fb.inbox, fn)
	m.fb.mu.Unlock()
	m.requestRedraw()
}

// pumpFeedback applies worker results and settles an upload that finished,
// whether or not the dialog is showing. It runs every frame.
func (m *Manager) pumpFeedback() {
	m.fb.mu.Lock()
	inbox := m.fb.inbox
	m.fb.inbox = nil
	m.fb.mu.Unlock()
	for _, fn := range inbox {
		fn()
	}
	s := m.fb.sender
	if s == nil {
		return
	}
	switch s.Snapshot().Phase {
	case feedback.PhaseDone:
		m.finishFeedbackSent(s.ReportID())
		if !m.feedbackOpen && m.FeedbackNoticeFn != nil {
			m.FeedbackNoticeFn(theme.Tr("反馈已发送", "Feedback sent"), "success")
		}
	case feedback.PhaseFailed:
		if !m.feedbackOpen && !m.fb.failToasted && m.FeedbackNoticeFn != nil {
			// The pending bubble in the panel carries the retry.
			m.fb.failToasted = true
			m.FeedbackNoticeFn(theme.Tr("发送失败，请打开反馈重试", "Open Feedback to retry sending"), "error")
		}
	case feedback.PhaseCanceled:
		m.fb.sender = nil
		m.restoreFeedbackComposer()
	}
}

// OpenFeedback opens the feedback panel, restoring any saved FeedbackDraft
// into the composer and refreshing the thread.
func (m *Manager) OpenFeedback() {
	m.setFeedbackUpdaterMode(false)
	m.restoreRegularFeedbackDraft()
	m.showFeedbackPanel()
}

func (m *Manager) restoreRegularFeedbackDraft() {
	if (m.fb.sender == nil || m.fb.sendUpdater) && strings.TrimSpace(m.feedbackMessage) == "" {
		st := m.currentState()
		if st.FeedbackDraft != nil {
			m.feedbackCategory = normalizeFeedbackCat(st.FeedbackDraft.Category)
			m.feedbackMessage = st.FeedbackDraft.Message
			m.feedbackContact = st.FeedbackDraft.Contact
		} else {
			m.feedbackCategory = "bug"
			m.feedbackMessage = ""
			m.feedbackContact = ""
		}
	}
}

// showFeedbackPanel opens the panel on the composer, scrolled to the newest
// message, and loads the log the composer can attach.
func (m *Manager) showFeedbackPanel() {
	m.feedbackErr = ""
	m.fb.view = feedbackViewForm
	m.fb.draftFiles().notice = ""
	m.fb.scrollToEnd = true
	m.feedbackOpen = true
	m.fb.panelOpen.Store(true)
	m.pokeFeedbackSync()
	m.fb.includeHistory = false
	m.fb.logExpiryNotice = false
	m.refreshFeedbackLog()
	m.requestRedraw()
}

func (m *Manager) refreshFeedbackLog() {
	request := m.fb.beginLogRequest()
	includeHistory := m.fb.includeHistory
	var env []string
	if m.DiagnosticSummaryFn != nil {
		env = m.DiagnosticSummaryFn()
	}
	go func() {
		var log files.DiagnosticLog
		if includeHistory {
			log = files.ReadDiagnosticLogWithHistory(feedbackLogLines, env)
		} else {
			log = files.ReadDiagnosticLog(feedbackLogLines, env)
		}
		m.postFeedback(func() { m.fb.acceptLog(request, log) })
	}()
	m.requestRedraw()
}

// Opening the same draft twice can produce two reads in reverse order.
// Invalidate the old preview immediately, including on a scope change.
func (fb *feedbackUI) beginLogRequest() uint64 {
	fb.logRequest++
	fb.logLoading = true
	fb.log = files.DiagnosticLog{}
	fb.logScroll = ui.ScrollState{}
	fb.copiedAt = time.Time{}
	return fb.logRequest
}

func (fb *feedbackUI) acceptLog(request uint64, log files.DiagnosticLog) {
	if request == fb.logRequest && fb.logLoading {
		fb.logLoading = false
		fb.log = log
	}
}

func (m *Manager) setFeedbackUpdaterMode(updaterMode bool) {
	fb := &m.fb
	if fb.updaterMode == updaterMode {
		return
	}
	if updaterMode {
		fb.stashedMessage, fb.stashedCategory = m.feedbackMessage, m.feedbackCategory
		fb.stashedIncludeLog = fb.includeLog
		fb.stashedContact, m.feedbackContact = m.feedbackContact, ""
		m.feedbackMessage, m.feedbackCategory = fb.updaterDraftMsg, "bug"
		fb.includeLog = false
	} else {
		fb.updaterDraftMsg = m.feedbackMessage
		m.feedbackMessage, m.feedbackCategory = fb.stashedMessage, fb.stashedCategory
		fb.stashedMessage, fb.stashedCategory = "", ""
		fb.includeLog = fb.stashedIncludeLog
		m.feedbackContact, fb.stashedContact = fb.stashedContact, ""
	}
	fb.updaterMode = updaterMode
}

// OpenFeedbackWithCategory opens the Feedback modal pre-selecting category
// ("bug", "idea", or "other") when no non-empty draft is currently in progress.
func (m *Manager) OpenFeedbackWithCategory(category string) {
	m.OpenFeedback()
	if strings.TrimSpace(m.feedbackMessage) == "" {
		m.feedbackCategory = normalizeFeedbackCat(category)
	}
}

const updaterDiagMarker = "--- Updater Diagnostics ---"

func mergeUpdaterFeedbackMessage(existingDraft, freshDiagnostics string) string {
	existing := strings.TrimSpace(existingDraft)
	if existing == "" {
		return freshDiagnostics
	}
	userPrefix := ""
	if idx := strings.Index(existing, updaterDiagMarker); idx >= 0 {
		rawPrefix := strings.TrimSpace(existing[:idx])
		if rawPrefix != "" && rawPrefix != "（可在上方补充问题描述）" && rawPrefix != "(Optional: add details above)" {
			userPrefix = rawPrefix
		}
	} else {
		userPrefix = existing
	}
	if userPrefix == "" {
		return freshDiagnostics
	}
	diagBody := freshDiagnostics
	if idx := strings.Index(freshDiagnostics, updaterDiagMarker); idx >= 0 {
		diagBody = freshDiagnostics[idx:]
	}
	const maxTotalRunes = 3900
	const maxPrefixRunes = 1000
	if utf8.RuneCountInString(userPrefix) > maxPrefixRunes {
		userPrefix = string([]rune(userPrefix)[:maxPrefixRunes])
	}
	combined := userPrefix + "\n\n" + diagBody
	if utf8.RuneCountInString(combined) <= maxTotalRunes {
		return combined
	}
	budget := maxTotalRunes - utf8.RuneCountInString(userPrefix) - 5
	runes := []rune(diagBody)
	if len(runes) > budget {
		diagBody = string(runes[:budget]) + "..."
	}
	return userPrefix + "\n\n" + diagBody
}

// OpenFeedbackForUpdater opens the Feedback modal in an isolated updater-diagnostics
// session: selects "bug", stashes unrelated drafts/attachments without overwriting
// AppState.FeedbackDraft, defaults includeLog off (the scrubbed updater report and
// updater.log tail are already embedded), and preserves user text above the marker.
func (m *Manager) OpenFeedbackForUpdater(diagnostics string) {
	// Diagnostics can be the first feedback panel opened after a restart.
	if !m.feedbackOpen && !m.fb.updaterMode {
		m.restoreRegularFeedbackDraft()
	}
	m.setFeedbackUpdaterMode(true)
	m.fb.includeLog = false
	m.feedbackMessage = mergeUpdaterFeedbackMessage(m.feedbackMessage, diagnostics)
	m.fb.updaterDraftMsg = m.feedbackMessage
	m.showFeedbackPanel()
}

// CloseFeedback closes the feedback panel, persisting the composer draft.
// An upload in flight keeps running in the background.
func (m *Manager) CloseFeedback() {
	if !m.feedbackOpen {
		return
	}
	m.persistFeedbackDraft()
	m.fb.logRequest++
	m.fb.logLoading = false
	m.fb.log = files.DiagnosticLog{}
	m.fb.regularFiles.cancelPending()
	m.fb.updaterFiles.cancelPending()
	if m.fb.updaterMode && m.fb.sender == nil && strings.TrimSpace(m.feedbackMessage) == "" && len(m.fb.updaterFiles.attachments) == 0 {
		m.setFeedbackUpdaterMode(false)
	}
	m.feedbackOpen = false
	m.fb.panelOpen.Store(false)
	m.fb.view = feedbackViewForm
	m.requestRedraw()
}

// IsFeedbackOpen reports whether the feedback panel is open.
func (m *Manager) IsFeedbackOpen() bool {
	return m.feedbackOpen
}

// IsFeedbackLightboxOpen reports whether the feedback image lightbox is open.
func (m *Manager) IsFeedbackLightboxOpen() bool {
	return m != nil && m.feedbackOpen && m.fb.lightbox.Open
}

// IsFeedbackViewingLog reports whether the feedback panel is showing the
// diagnostic log preview subview.
func (m *Manager) IsFeedbackViewingLog() bool {
	return m.feedbackOpen && m.fb.view == feedbackViewLog
}

// IsFeedbackLogIncluded reports whether the next report will attach the
// diagnostic log.
func (m *Manager) IsFeedbackLogIncluded() bool {
	return m.feedbackLogAttached()
}

// CloseFeedbackLog leaves the diagnostic log preview and returns to the
// feedback chat view.
func (m *Manager) CloseFeedbackLog() {
	if m.fb.view == feedbackViewForm {
		return
	}
	m.fb.view = feedbackViewForm
	m.requestRedraw()
}

func normalizeFeedbackCat(raw string) string {
	switch raw {
	case "idea", "other":
		return raw
	default:
		return "bug"
	}
}

func (m *Manager) persistFeedbackDraft() {
	if m.fb.updaterMode {
		m.fb.updaterDraftMsg = m.feedbackMessage
		return
	}
	msg := m.feedbackMessage
	contact := m.feedbackContact
	cat := normalizeFeedbackCat(m.feedbackCategory)
	nonEmpty := strings.TrimSpace(msg) != "" || strings.TrimSpace(contact) != "" || cat != "bug"
	m.mutateState(func(s *model.AppState) {
		if !nonEmpty {
			s.FeedbackDraft = nil
			return
		}
		s.FeedbackDraft = &model.FeedbackDraft{
			Category: cat,
			Message:  msg,
			Contact:  contact,
		}
	})
}

func validFeedbackEmail(s string) bool {
	if strings.Count(s, "@") != 1 || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 || at >= len(s)-1 {
		return false
	}
	domain := s[at+1:]
	dot := strings.LastIndexByte(domain, '.')
	return dot > 0 && dot < len(domain)-1
}

// --- Attachments ---

func (m *Manager) feedbackOverLimit() int {
	n := 0
	for _, a := range m.fb.draftFiles().attachments {
		if a.OverLimit() {
			n++
		}
	}
	return n
}

// feedbackBlocked reports whether the attachments keep the report from
// being sent: one is too large, they are too large together, or one is
// still being prepared.
func (m *Manager) feedbackBlocked() bool {
	return m.fb.draftFiles().picking || m.feedbackOverLimit() > 0 || len(m.fb.draftFiles().pending) > 0 ||
		feedback.TotalBytes(m.fb.draftFiles().attachments) > feedback.MaxTotalBytes
}

func (d *feedbackAttachments) hasPath(path string) bool {
	for _, a := range d.attachments {
		if a.Path == path {
			return true
		}
	}
	for _, p := range d.pending {
		if p == path {
			return true
		}
	}
	return false
}

func (m *Manager) prepareFeedbackAttachment(d *feedbackAttachments, token string, prepare func() (feedback.Attachment, error), rejected string) {
	generation := d.generation
	d.pending = append(d.pending, token)
	go func() {
		att, err := prepare()
		m.postFeedback(func() {
			if d.generation != generation {
				att.Discard()
				return
			}
			for i, pending := range d.pending {
				if pending == token {
					d.pending = append(d.pending[:i], d.pending[i+1:]...)
					break
				}
			}
			if err != nil {
				files.LogWarnf("feedback attachment rejected: %v", err)
				d.notice = rejected
				return
			}
			d.attachments = append(d.attachments, att)
		})
	}()
}

// addFeedbackFiles probes picked or dropped files off the UI thread (images
// are compressed there) and adds them as they come back.
func (m *Manager) addFeedbackFiles(fb *feedbackAttachments, paths []string) {
	fb.notice = ""
	if fb == m.fb.draftFiles() {
		m.feedbackErr = ""
	}
	full, dup := 0, 0
	for _, rawPath := range paths {
		path := filepath.Clean(rawPath)
		switch {
		case fb.hasPath(path):
			dup++
			continue
		case len(fb.attachments)+len(fb.pending) >= feedback.MaxAttachments:
			full++
			continue
		}
		m.prepareFeedbackAttachment(fb, path, func() (feedback.Attachment, error) {
			return feedback.Probe(path)
		}, theme.Tr("已跳过不可读文件", "Unreadable files skipped"))
	}
	switch {
	case full > 0:
		fb.notice = fmt.Sprintf(theme.Tr("附件上限 %d 个，已跳过 %d 个。", "Attachment limit: %d. Skipped: %d."),
			feedback.MaxAttachments, full)
	case dup > 0:
		fb.notice = theme.Tr("附件已添加", "Already attached")
	}
}

func (m *Manager) pickFeedbackFiles(media bool) {
	if !mygo.App.IsReady() || m.fb.draftFiles().picking {
		return
	}
	opts := mygo.OpenDialogOptions{Title: theme.Tr("添加附件", "Attach files"), Multiple: true}
	if media {
		opts.Filters = []mygo.FileFilter{{
			Name:       theme.Tr("图片和视频", "Images and videos"),
			Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "bmp", "heic", "tiff", "mp4", "mov", "m4v", "webm", "mkv", "avi"},
		}}
	}
	draft := m.fb.draftFiles()
	generation := draft.generation
	draft.picking = true
	go func() {
		paths, err := files.OpenDialog(nil, opts)
		m.postFeedback(func() {
			if generation != draft.generation {
				return
			}
			draft.picking = false
			if err == nil && len(paths) > 0 {
				m.addFeedbackFiles(draft, paths)
			}
		})
	}()
}

func (m *Manager) removeFeedbackAttachment(id string) {
	fb := m.fb.draftFiles()
	for i, a := range fb.attachments {
		if a.ID == id {
			a.Discard()
			fb.attachments = append(fb.attachments[:i], fb.attachments[i+1:]...)
			break
		}
	}
	fb.notice = ""
}

func (m *Manager) removeFeedbackOverLimit() {
	fb := m.fb.draftFiles()
	kept := fb.attachments[:0]
	for _, a := range fb.attachments {
		if a.OverLimit() {
			a.Discard()
			continue
		}
		kept = append(kept, a)
	}
	fb.attachments = kept
	fb.notice = ""
}

func (m *Manager) feedbackLogAttached() bool {
	return m.fb.includeLog && len(m.fb.log.Lines) > 0
}

// --- Sending ---

const feedbackMessageLimit = 4000

func (m *Manager) feedbackValidation() (msg, problem string) {
	msg = strings.TrimSpace(m.feedbackMessage)
	if msg == "" {
		return "", theme.Tr("请先填写反馈", "Enter feedback first")
	}
	if n := utf8.RuneCountInString(msg); n > feedbackMessageLimit || len(msg) > 16_000 {
		return "", fmt.Sprintf(theme.Tr("反馈过长，请缩短（%d/%d）", "Shorten feedback (%d/%d)"), n, feedbackMessageLimit)
	}
	return msg, ""
}

func (m *Manager) feedbackCanSend() bool {
	_, problem := m.feedbackValidation()
	return problem == "" && !m.feedbackBusy()
}

func (m *Manager) feedbackBusy() bool {
	return m.fb.sender != nil || m.fb.submitting || m.feedbackBlocked() || (m.fb.includeLog && m.fb.logLoading)
}

// refresh for action never copies or sends a different snapshot than the user
// saw. It switches to the updated preview and requires a fresh explicit action.
func (m *Manager) feedbackLogReadyForAction(now time.Time) bool {
	if m.fb.logLoading {
		return false
	}
	if m.fb.log.FreshAt(now) {
		return true
	}
	m.fb.logExpiryNotice = true
	m.fb.view = feedbackViewLog
	m.refreshFeedbackLog()
	return false
}

func (m *Manager) submitFeedback() {
	if m.feedbackBusy() {
		return
	}
	msg, problem := m.feedbackValidation()
	if problem != "" {
		m.feedbackErr = problem
		return
	}
	if m.fb.includeLog && !m.feedbackLogReadyForAction(time.Now()) {
		return
	}
	m.fb.logExpiryNotice = false
	m.fb.submitting = true
	defer func() { m.fb.submitting = false }()
	// The reply now comes back here; a saved email still rides along.
	contact := strings.TrimSpace(m.feedbackContact)
	if contact != "" && (len(contact) > 254 || !validFeedbackEmail(contact)) {
		contact = ""
	}
	m.feedbackErr = ""
	cat := normalizeFeedbackCat(m.feedbackCategory)
	draft := m.fb.draftFiles()
	atts := draft.attachments
	logText := ""
	if m.feedbackLogAttached() {
		logText = m.fb.log.Text
	}
	m.fb.sendUpdater = m.fb.updaterMode
	m.fb.sendText = msg
	m.fb.sendAtts = atts
	m.fb.sendLog = logText != ""
	draft.cancelPending()
	draft.attachments = nil
	draft.notice = ""
	if m.fb.sendUpdater {
		m.fb.updaterDraftMsg = ""
	}
	m.feedbackMessage = ""
	m.fb.scrollToEnd = true
	if m.FeedbackSubmitFn != nil {
		if err := m.FeedbackSubmitFn(cat, msg, contact); err != nil {
			m.feedbackErr = err.Error()
			m.restoreFeedbackComposer()
			return
		}
		m.finishFeedbackSent("")
		return
	}
	submitKey := feedbackSubmitKey(cat, msg, contact, atts, logText)
	reqID := m.fb.lastRequestID
	if reqID == "" || m.fb.lastSubmitKey != submitKey {
		reqID = feedback.NewClientRequestID()
		m.fb.lastRequestID = reqID
		m.fb.lastSubmitKey = submitKey
	}
	report := feedback.Report{
		ClientRequestID: reqID,
		Category:        cat,
		Message:         msg,
		Contact:         contact,
		AppVersion:      updater.CurrentVersion(),
		Lang:            string(theme.Language()),
		Attachments:     atts,
		Log:             logText,
	}
	m.fb.failToasted = false
	m.fb.sender = feedback.NewSender(report, m.requestRedraw)
	m.fb.sender.Start()
}

func feedbackSubmitKey(category, msg, contact string, atts []feedback.Attachment, logText string) string {
	h := sha256.New()
	writeField := func(s string) {
		h.Write([]byte(strconv.Itoa(len(s))))
		h.Write([]byte{':'})
		h.Write([]byte(s))
		h.Write([]byte{'\n'})
	}
	writeField(category)
	writeField(msg)
	writeField(contact)
	writeField(strconv.Itoa(len(atts)))
	for _, a := range atts {
		writeField(a.ID)
		writeField(a.Path)
		writeField(a.UploadPath)
		writeField(a.Name)
		writeField(strconv.FormatInt(a.Bytes, 10))
	}
	writeField(logText)
	return hex.EncodeToString(h.Sum(nil))
}

// finishFeedbackSent turns the pending bubble into a sent message, drops
// what the report carried and fetches the thread so it shows the service's
// copy.
func (m *Manager) finishFeedbackSent(reportID string) {
	if reportID == "" {
		reportID = "local-" + feedback.NewClientRequestID()
	}
	parts := make([]feedback.MessageFile, 0, len(m.fb.sendAtts)+1)
	for i, a := range m.fb.sendAtts {
		parts = append(parts, feedback.MessageFile{Index: -1 - i, Name: a.Name, Size: a.Bytes, Kind: feedbackKindName(a.Kind)})
	}
	if m.fb.sendLog {
		parts = append(parts, feedback.MessageFile{Index: -1 - len(parts), Name: "block.log", Kind: "log"})
	}
	m.fb.echo = append(m.fb.echo, feedback.Message{
		ID:      reportID,
		Role:    feedback.RoleUser,
		Message: m.fb.sendText,
		At:      time.Now().UTC().Format(time.RFC3339Nano),
		Files:   parts,
	})
	m.fb.sender = nil
	m.fb.lastRequestID = ""
	m.fb.lastSubmitKey = ""
	for _, a := range m.fb.sendAtts {
		a.Discard()
	}
	m.fb.sendAtts = nil
	m.fb.sendText = ""
	// The author has the log now; later replies go without it unless the
	// user turns it back on.
	if m.fb.sendLog && !m.fb.sendUpdater {
		if m.fb.updaterMode {
			m.fb.stashedIncludeLog = false
		} else {
			m.fb.includeLog = false
		}
	}
	m.fb.sendLog = false
	m.fb.scrollToEnd = true
	if m.fb.sendUpdater {
		if m.fb.updaterMode && m.feedbackMessage == "" && len(m.fb.updaterFiles.attachments) == 0 && len(m.fb.updaterFiles.pending) == 0 {
			m.setFeedbackUpdaterMode(false)
		}
	} else {
		regularMessage := m.feedbackMessage
		if m.fb.updaterMode {
			regularMessage = m.fb.stashedMessage
		}
		if strings.TrimSpace(regularMessage) == "" {
			m.mutateState(func(s *model.AppState) {
				s.FeedbackDraft = nil
			})
		}
	}
	m.pokeFeedbackSync()
}

// backToFeedbackForm abandons the upload and puts its text and attachments
// back in the composer.
func (m *Manager) backToFeedbackForm() {
	if s := m.fb.sender; s != nil {
		s.Cancel()
	}
	m.fb.sender = nil
	m.restoreFeedbackComposer()
}

func (m *Manager) restoreFeedbackComposer() {
	m.setFeedbackUpdaterMode(m.fb.sendUpdater)
	if strings.TrimSpace(m.feedbackMessage) == "" {
		m.feedbackMessage = m.fb.sendText
	} else if m.fb.sendText != "" {
		m.feedbackMessage = m.fb.sendText + "\n\n" + m.feedbackMessage
	}
	draft := m.fb.draftFiles()
	draft.attachments = append(m.fb.sendAtts, draft.attachments...)
	m.fb.sendAtts = nil
	m.fb.sendText = ""
	m.fb.sendLog = false
	m.fb.view = feedbackViewForm
	m.persistFeedbackDraft()
}

func feedbackKindName(k feedback.Kind) string {
	switch k {
	case feedback.KindImage:
		return "image"
	case feedback.KindVideo:
		return "video"
	}
	return "file"
}

// feedbackSendErrorText says what went wrong in terms of what to do next.
func feedbackSendErrorText(e *feedback.SendError) string {
	if e == nil {
		return ""
	}
	switch e.Kind {
	case feedback.ErrNotConfigured:
		return theme.Tr("服务未开通，未发送。草稿已存。", "Service unavailable. Unsent draft saved.")
	case feedback.ErrOffline:
		return theme.Tr("连接失败，检查网络后续传", "Offline. Check network and resume.")
	case feedback.ErrServer:
		return fmt.Sprintf(theme.Tr("服务异常（%d），稍后续传", "Server error (%d). Resume later."), e.Status)
	case feedback.ErrRateLimited:
		if secs := int((e.RetryAfter + time.Second - 1) / time.Second); secs > 0 {
			return fmt.Sprintf(theme.Tr("请求频繁，约 %d 秒后续传", "Rate limited. Resume in ~%d s."), secs)
		}
		return theme.Tr("请求频繁，稍后续传", "Rate limited. Resume later.")
	case feedback.ErrTooLarge:
		return theme.Tr("超限，请移除大附件再发", "Too large. Remove large files and resend.")
	case feedback.ErrLocalFile:
		return theme.Tr("移除不可读附件后重发", "Remove unreadable files and resend")
	default:
		return fmt.Sprintf(theme.Tr("反馈被拒（%d）", "Feedback rejected (%d)"), e.Status)
	}
}

func feedbackRetryable(e *feedback.SendError) bool {
	return e != nil && (e.Kind == feedback.ErrOffline || e.Kind == feedback.ErrServer || e.Kind == feedback.ErrRateLimited)
}

// --- Rendering helpers ---

func feedbackMeta(c *ui.Context, text string, color ui.Color) ui.Element {
	return ui.Text(c, text).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
		FontFeatures(append(theme.UIFontFeatures(), "tnum")...).TextColor(color).SingleLine().Shrink(0)
}

func feedbackAttachmentIcon(k feedback.Kind, name string) icons.Icon {
	switch k {
	case feedback.KindImage:
		if strings.EqualFold(filepath.Ext(name), ".svg") {
			return icons.FileSvg
		}
		return icons.Image
	case feedback.KindVideo:
		return icons.Video
	}
	if name != "" {
		if ic, ok := icons.FileIcon(name); ok {
			return ic
		}
	}
	return icons.Note
}

// feedbackBand is a one-paragraph notice with an optional action: danger
// for something that blocks sending, neutral otherwise.
func feedbackBand(c *ui.Context, key, text string, danger bool, action func()) {
	pal := theme.Ocean()
	bg, bd, fg := pal.HintBand, pal.Hairline, pal.TextSecondary
	if danger {
		bg, bd, fg = pal.DangerSurface, pal.Danger.Alpha(0.35), pal.MenuDangerFG
	}
	ui.Row(c.Key(key)).FillWidth().MinWidth(0).Wrap().Padding(theme.Space8, theme.Space12).Gap(theme.Space8).
		AlignItems(ui.Center).Radius(theme.RadiusMD).Background(bg).Border(1, bd).
		Transition(bui.CascadeRowTransition(0)).Children(func() {
		ui.Text(c, text).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
			TextColor(fg).Grow(1).MinWidth(0)
		if action != nil {
			action()
		}
	})
}

func feedbackLogSectionTitle(raw string) string {
	switch {
	case raw == "environment":
		return theme.Tr("运行环境", "Environment")
	case raw == "earlier runs, problems only":
		return theme.Tr("历史异常（非本次启动）", "Historical errors (not this launch)")
	case raw == "previous run, crashed":
		return theme.Tr("上次崩溃", "Last crash")
	case raw == "previous run, last steps":
		return theme.Tr("上次结束前的操作", "Last session’s final actions")
	case strings.HasPrefix(raw, "this run, started "):
		return theme.Tr("本次启动 ", "Started ") + strings.TrimPrefix(raw, "this run, started ")
	case strings.HasPrefix(raw, "previous run, started "):
		rest := strings.TrimPrefix(raw, "previous run, started ")
		if strings.HasSuffix(rest, ", crashed") {
			rest = strings.TrimSuffix(rest, ", crashed") + theme.Tr("（崩溃）", " (crashed)")
		}
		return theme.Tr("上次启动 ", "Last start ") + rest
	case raw == "this run, last 1 hour":
		return theme.Tr("本次运行（最近 1 小时）", "This run (last hour)")
	case raw == "this run":
		return theme.Tr("本次运行", "This run")
	case raw == "previous run":
		return theme.Tr("上次运行", "Previous run")
	default:
		return raw
	}
}

// feedbackLogLine draws one masked log line with its mask tags highlighted.
func feedbackLogLine(c *ui.Context, line files.DiagnosticLine) {
	pal := theme.Ocean()
	if line.IsHeading() {
		ui.Text(c, feedbackLogSectionTitle(line.Message)).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
			FontWeight(theme.WeightTitle).TextColor(pal.Text).SingleLine().Ellipsis("…").
			FillWidth().MinWidth(0).Shrink(0).Margin(theme.Space6, 0, theme.Space2, 0)
		return
	}
	span := func(text string, fg, bg ui.Color) ui.Span {
		return ui.Span{Text: text, Font: "monospace", Size: theme.FontMeta, Weight: theme.WeightMono, Color: fg, Background: bg}
	}
	levelFG := pal.TextSecondary
	switch line.Level {
	case "ERROR", "CRASH":
		levelFG = pal.Danger
	case "WARN":
		levelFG = pal.Text
	case "ACT":
		levelFG = pal.Accent
	}
	var spans []ui.Span
	if line.Time != "" {
		spans = append(spans, span(line.Time+" ", pal.Placeholder, ui.Transparent))
	}
	spans = append(spans, span(line.Level+" ", levelFG, ui.Transparent))
	prev := 0
	for _, loc := range files.RedactionTagSpans(line.Message) {
		if loc[0] > prev {
			spans = append(spans, span(line.Message[prev:loc[0]], pal.TextSecondary, ui.Transparent))
		}
		spans = append(spans, span(line.Message[loc[0]:loc[1]], pal.SelectionFG, pal.SelectionBG))
		prev = loc[1]
	}
	if prev < len(line.Message) {
		spans = append(spans, span(line.Message[prev:], pal.TextSecondary, ui.Transparent))
	}
	if line.Count > 1 {
		spans = append(spans, span(fmt.Sprintf(" ×%d", line.Count), pal.Placeholder, ui.Transparent))
	}
	ui.RichText(c, spans...).FixedLineHeight(theme.LineSmall).FillWidth().MinWidth(0).Shrink(0)
}
