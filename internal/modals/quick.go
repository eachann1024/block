package modals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"block/internal/editor"
	"block/internal/files"
	"block/internal/icons"
	"block/internal/markdown"
	"block/internal/model"
	"block/internal/theme"
	internalui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var appQuitting atomic.Bool

// SetAppQuitting marks whether the application is in the middle of quitting,
// so resident hidden windows (Quick Note, Search Window) allow close instead
// of calling PreventDefault and aborting Cmd+Q.
func SetAppQuitting(quitting bool) {
	appQuitting.Store(quitting)
}

// IsAppQuitting reports whether an application quit is currently in progress.
func IsAppQuitting() bool {
	return appQuitting.Load()
}

const (
	quickSlotCount      = 5
	quickHotkeyDebounce = 70 * time.Millisecond
	quickNoticeTTL      = 3 * time.Second
	quickBoundsDebounce = 250 * time.Millisecond
	quickMetaDebounce   = 300 * time.Millisecond
	quickDefaultWidth   = 440
	quickDefaultHeight  = 520
	quickMinWidth       = 380
	quickMinHeight      = 320

	quickMinZoomPct     = 70
	quickMaxZoomPct     = 200
	quickStepZoomPct    = 10
	quickDefaultZoomPct = 100
)

type quickMeta struct {
	Names  []string `json:"names"`
	Active int      `json:"active"`
}

type quickSessionHost struct {
	q *QuickNoteController
}

func (h *quickSessionHost) ActiveNotebook() string {
	if h.q.host != nil {
		return h.q.host.ActiveNotebook()
	}
	return ""
}

func (h *quickSessionHost) Notebooks() []string {
	if h.q.host != nil {
		return h.q.host.Notebooks()
	}
	return nil
}

func (h *quickSessionHost) ActiveNotePath() string {
	return h.q.slotFilePath(h.q.ActiveSlot())
}

func (h *quickSessionHost) ListNotebookFiles(root string) ([]model.FileEntry, error) {
	if h.q.host != nil {
		return h.q.host.ListNotebookFiles(root)
	}
	return nil, nil
}

func (h *quickSessionHost) IgnoredDirs() map[string]struct{} {
	return searchIgnoredDirs(h.q.host)
}

func (h *quickSessionHost) SearchWorkspace(query string, allNotebooks bool) ([]model.SearchHit, error) {
	if h.q.host != nil {
		return h.q.host.SearchWorkspace(query, allNotebooks)
	}
	return nil, nil
}

func (h *quickSessionHost) ReadNote(absPath string) (string, error) {
	if h.q.host != nil {
		return h.q.host.ReadNote(absPath)
	}
	b, err := os.ReadFile(absPath)
	return string(b), err
}

func (h *quickSessionHost) WriteNote(absPath string, content string) error {
	if h.q.host != nil {
		return h.q.host.WriteNote(absPath, content)
	}
	return os.WriteFile(absPath, []byte(content), 0o644)
}

func (h *quickSessionHost) OpenNote(absPath string, lineHint int) error {
	if h.q.host != nil {
		return h.q.host.OpenNote(absPath, lineHint)
	}
	return nil
}

func (h *quickSessionHost) OpenNoteAt(absPath string, lineHint, colHint int) error {
	if h.q.host != nil {
		if ph, ok := h.q.host.(interface {
			OpenNoteAt(absPath string, lineHint, colHint int) error
		}); ok {
			return ph.OpenNoteAt(absPath, lineHint, colHint)
		}
		return h.q.host.OpenNote(absPath, lineHint)
	}
	return nil
}

func (h *quickSessionHost) OpenClassifiedAt(target model.VerifiedFileTarget, cf model.ClassifiedFile, lineHint, colHint int) error {
	if h.q.host != nil {
		if ch, ok := h.q.host.(interface {
			OpenClassifiedAt(target model.VerifiedFileTarget, cf model.ClassifiedFile, lineHint, colHint int) error
		}); ok {
			return ch.OpenClassifiedAt(target, cf, lineHint, colHint)
		}
		return h.OpenNoteAt(target.AbsPath, lineHint, colHint)
	}
	return nil
}

func (h *quickSessionHost) PrepareClassifiedTarget(target model.VerifiedFileTarget) (model.PreparedTabTarget, error) {
	if h.q.host != nil {
		if ph, ok := h.q.host.(interface {
			PrepareClassifiedTarget(target model.VerifiedFileTarget) (model.PreparedTabTarget, error)
		}); ok {
			return ph.PrepareClassifiedTarget(target)
		}
	}
	return model.PreparedTabTarget{TabPath: target.AbsPath, Verified: target}, nil
}

func (h *quickSessionHost) ApplyPreparedClassifiedAt(prep model.PreparedTabTarget, cf model.ClassifiedFile, lineHint, colHint int) error {
	if h.q.host != nil {
		if ph, ok := h.q.host.(interface {
			ApplyPreparedClassifiedAt(prep model.PreparedTabTarget, cf model.ClassifiedFile, lineHint, colHint int) error
		}); ok {
			return ph.ApplyPreparedClassifiedAt(prep, cf, lineHint, colHint)
		}
		return h.OpenClassifiedAt(prep.Verified, cf, lineHint, colHint)
	}
	return nil
}

func (h *quickSessionHost) PrepareRevealDirectory(absPath string) model.PreparedDirectoryTarget {
	if h.q.host != nil {
		if ph, ok := h.q.host.(interface {
			PrepareRevealDirectory(absPath string) model.PreparedDirectoryTarget
		}); ok {
			return ph.PrepareRevealDirectory(absPath)
		}
	}
	return model.PreparedDirectoryTarget{AbsPath: absPath}
}

func (h *quickSessionHost) ApplyPreparedRevealDirectory(prep model.PreparedDirectoryTarget) {
	if h.q.host != nil {
		if ph, ok := h.q.host.(interface {
			ApplyPreparedRevealDirectory(prep model.PreparedDirectoryTarget)
		}); ok {
			ph.ApplyPreparedRevealDirectory(prep)
			return
		}
	}
	h.RevealDirectory(prep.AbsPath)
}

func (h *quickSessionHost) RunOnMain(fn func()) bool {
	if h.q.host != nil {
		if ah, ok := h.q.host.(interface{ RunOnMain(func()) bool }); ok {
			return ah.RunOnMain(fn)
		}
	}
	return false
}

func (h *quickSessionHost) RevealPath(absPath string) {
	if h.q.host != nil {
		if rh, ok := h.q.host.(interface{ RevealPath(string) }); ok {
			rh.RevealPath(absPath)
		}
	}
}

func (h *quickSessionHost) RevealDirectory(absPath string) {
	if h.q.host != nil {
		if dh, ok := h.q.host.(interface{ RevealDirectory(string) }); ok {
			dh.RevealDirectory(absPath)
			return
		}
		if rh, ok := h.q.host.(interface{ RevealPath(string) }); ok {
			rh.RevealPath(absPath)
		}
	}
}

func (h *quickSessionHost) NotifyPathError(msg string) {
	h.q.setNotice(msg, false)
	if h.q.host != nil {
		if nh, ok := h.q.host.(interface{ NotifyPathError(string) }); ok {
			nh.NotifyPathError(msg)
		}
	}
}

func (h *quickSessionHost) PreviewPlanInEditor(*model.BatchPlan) error { return nil }
func (h *quickSessionHost) ApplyBatchPlan(*model.BatchPlan) error      { return nil }
func (h *quickSessionHost) RejectBatchPlan(string) error               { return nil }
func (h *quickSessionHost) UndoLastPlan(*model.BatchPlan) error        { return nil }
func (h *quickSessionHost) OpenSettings(tab string) {
	if h.q.host != nil {
		h.q.host.OpenSettings(tab)
	}
}
func (h *quickSessionHost) RequestRedraw() {
	// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
	h.q.Invalidate()
}

// QuickNoteController manages the standalone 5-slot Quick Note floating panel.
type QuickNoteController struct {
	dataDir string
	host    model.WorkspaceHost
	codec   model.MarkdownCodec

	// Optional workspace persistence & notification hooks.
	OnSavedNote              func(path string)
	OnSummonSearch           func()
	GetQuickShortcut         func() string
	GetQuickZoom             func() float32
	OnQuickZoomChanged       func(zoom float32)
	GetQuickBounds           func() *model.SavedWindowBounds
	OnQuickBoundsChanged     func(b model.SavedWindowBounds)
	OnLastFormatColorsChange func(colors model.LastFormatColors)

	mu                 sync.Mutex
	diskMu             sync.Mutex
	persistOnce        sync.Once
	persistCh          chan func()
	writeSeq           [quickSlotCount]atomic.Uint64
	metaSeq            atomic.Uint64
	win                *mygo.Window
	ctx                *ui.Context
	visible            bool
	activeSlot         int
	activeSlotSig      *ui.Signal[int]
	slots              [quickSlotCount]string
	slotDisk           [quickSlotCount]string
	slotDiskKnown      [quickSlotCount]bool
	slotFileEnsured    [quickSlotCount]bool
	names              [quickSlotCount]string
	metaDirty          bool
	metaTimer          *time.Timer
	sessions           [quickSlotCount]*editor.Session
	sessHost           *quickSessionHost
	renaming           bool
	renameBuf          string
	renameSig          *ui.Signal[string]
	renameHoverSig     *ui.Signal[bool]
	renameFocusPending bool
	pagerScrubbing     bool
	lastTrigger        time.Time
	wheelAccum         float32
	lastWheelEvent     time.Time
	lastWheelSwitch    time.Time
	aiDisabled         bool
	lastFormatColors   *model.LastFormatColors
	inlineAIRespond    func(ctx context.Context, ctxBefore, orig, draft, instruction string, onDelta func(string)) (string, error)
	zoom               float32
	notice             string
	savedFlash         bool
	noticeUntil        time.Time
	noticeSeq          uint64
	noticeTimer        *time.Timer
	savedBounds        *model.SavedWindowBounds
	boundsDirty        bool
	boundsTimer        *time.Timer
	syncTimer          *time.Timer
	saveFlashAt        time.Time
}

// NewQuickNoteController creates a QuickNoteController backed by `dataDir/quick`.
func NewQuickNoteController(dataDir string, host model.WorkspaceHost, codec model.MarkdownCodec) *QuickNoteController {
	if codec == nil {
		codec = markdown.NewCodec()
	}
	q := &QuickNoteController{
		dataDir: dataDir,
		host:    host,
		codec:   codec,
		zoom:    1.0,
		names: [quickSlotCount]string{
			defaultQuickSlotName(0),
			defaultQuickSlotName(1),
			defaultQuickSlotName(2),
			defaultQuickSlotName(3),
			defaultQuickSlotName(4),
		},
	}
	q.sessHost = &quickSessionHost{q: q}
	q.loadFromDisk()
	q.initSessionsLocked()
	q.sessions[q.activeSlot].EnsureEditorFocus()
	return q
}

func (q *QuickNoteController) initSessionsLocked() {
	for i := 0; i < quickSlotCount; i++ {
		slotIdx := i
		doc := q.codec.Parse(q.slots[i])
		sess := editor.NewSession(q.slotFilePath(i), doc, q.codec, q.sessHost)
		sess.SetMinimal(true)
		sess.SetDataDir(q.dataDir)
		sess.SetAIEnabled(!q.aiDisabled)
		sess.SetLastFormatColors(q.lastFormatColors)
		sess.OnLastFormatColorsChange = func(colors model.LastFormatColors) {
			cp := colors
			q.mu.Lock()
			q.lastFormatColors = &cp
			sessions := q.sessions
			cb := q.OnLastFormatColorsChange
			q.mu.Unlock()
			for _, other := range sessions {
				if other != nil && other != sess {
					other.SetLastFormatColors(&cp)
				}
			}
			if cb != nil {
				cb(cp)
			}
		}
		sess.SetInlineAIStreamResponder(q.inlineAIRespond)
		sess.OnPickImages = func(blockID model.BlockID, replace bool) {
			q.pickImagesForSlot(slotIdx, blockID, replace)
		}
		q.sessions[i] = sess
	}
}

// SetLastFormatColors updates the remembered text/background colors across all Quick Note slots.
func (q *QuickNoteController) SetLastFormatColors(colors *model.LastFormatColors) {
	var cp *model.LastFormatColors
	if colors != nil {
		c := *colors
		cp = &c
	}
	q.mu.Lock()
	q.lastFormatColors = cp
	sessions := q.sessions
	q.mu.Unlock()
	for _, sess := range sessions {
		if sess != nil {
			sess.SetLastFormatColors(cp)
		}
	}
}

// SetInlineAIStreamResponder configures the Inline AI responder for all Quick Note editor slots.
func (q *QuickNoteController) SetInlineAIStreamResponder(fn func(ctx context.Context, ctxBefore, orig, draft, instruction string, onDelta func(string)) (string, error)) {
	q.mu.Lock()
	q.inlineAIRespond = fn
	sessions := q.sessions
	q.mu.Unlock()
	for _, sess := range sessions {
		if sess != nil {
			sess.SetInlineAIStreamResponder(fn)
		}
	}
}

// SetAIEnabled updates the AI controls in every Quick Note slot.
func (q *QuickNoteController) SetAIEnabled(enabled bool) {
	q.mu.Lock()
	q.aiDisabled = !enabled
	sessions := q.sessions
	q.mu.Unlock()
	for _, sess := range sessions {
		if sess != nil {
			sess.SetAIEnabled(enabled)
		}
	}
	// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
	q.Invalidate()
}

func (q *QuickNoteController) serializeSessionLocked(slot int) string {
	sess := q.sessions[slot]
	if sess == nil {
		return q.slots[slot]
	}
	doc := sess.Doc()
	if doc == nil || len(doc.Blocks) == 0 {
		return ""
	}
	if len(doc.Blocks) == 1 &&
		doc.Blocks[0].Kind == model.BlockParagraph &&
		doc.Blocks[0].Indent == 0 &&
		doc.Blocks[0].PlainText() == "" {
		return ""
	}
	return q.codec.Serialize(doc)
}

func (q *QuickNoteController) syncSessionToDiskLocked(slot int) error {
	if slot < 0 || slot >= quickSlotCount {
		return nil
	}
	sess := q.sessions[slot]
	if sess != nil && sess.Dirty() {
		q.slots[slot] = q.serializeSessionLocked(slot)
	}
	if q.slotDiskKnown[slot] && q.slotDisk[slot] == q.slots[slot] {
		if sess != nil && sess.Dirty() {
			sess.MarkSaved()
		}
		return nil
	}
	if err := q.saveSlotLocked(slot); err != nil {
		q.notice, q.savedFlash = err.Error(), false
		return err
	}
	if sess != nil && sess.Dirty() {
		sess.MarkSaved()
	}
	return nil
}

func defaultQuickSlotName(slot int) string {
	if slot == 0 {
		return theme.Tr("灵感", "Ideas")
	}
	return ""
}

func isDefaultQuickSlotName(slot int, name string) bool {
	trimmed := strings.TrimSpace(name)
	return trimmed == "" ||
		trimmed == fmt.Sprintf("速记 %d", slot+1) ||
		trimmed == fmt.Sprintf("Quick %d", slot+1) ||
		(slot == 0 && (trimmed == "灵感" || trimmed == "Ideas"))
}

func isLegacyAutoQuickSlotName(slot int, name string) bool {
	trimmed := strings.TrimSpace(name)
	if slot == 0 {
		return trimmed == "速记 1" || trimmed == "Quick 1"
	}
	return trimmed == fmt.Sprintf("速记 %d", slot+1) || trimmed == fmt.Sprintf("Quick %d", slot+1)
}

func (q *QuickNoteController) quickDir() string {
	if strings.TrimSpace(q.dataDir) == "" {
		return ""
	}
	return filepath.Join(q.dataDir, "quick")
}

func (q *QuickNoteController) slotFilePath(slot int) string {
	dir := q.quickDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, fmt.Sprintf("slot-%d.md", slot+1))
}

func (q *QuickNoteController) enqueuePersist(fn func()) {
	if fn == nil {
		return
	}
	q.persistOnce.Do(func() {
		q.persistCh = make(chan func(), 64)
		go func() {
			for task := range q.persistCh {
				task()
			}
		}()
	})
	select {
	case q.persistCh <- fn:
	default:
		go fn()
	}
}

func (q *QuickNoteController) ensureSlotFileLocked(slot int) {
	if slot < 0 || slot >= quickSlotCount || q.slotFileEnsured[slot] {
		return
	}
	p := q.slotFilePath(slot)
	if p == "" {
		return
	}
	q.slotFileEnsured[slot] = true
	if q.win == nil {
		q.diskMu.Lock()
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
			_ = f.Close()
			if !q.slotDiskKnown[slot] {
				q.slotDisk[slot] = ""
				q.slotDiskKnown[slot] = true
			}
		}
		q.diskMu.Unlock()
		return
	}
	q.enqueuePersist(func() {
		q.diskMu.Lock()
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		created := false
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
			_ = f.Close()
			created = true
		}
		q.diskMu.Unlock()
		if created {
			q.mu.Lock()
			if !q.slotDiskKnown[slot] {
				q.slotDisk[slot] = ""
				q.slotDiskKnown[slot] = true
			}
			q.mu.Unlock()
		}
	})
}

func (q *QuickNoteController) loadFromDisk() {
	dir := q.quickDir()
	if dir == "" {
		return
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "names.json")); err == nil {
		var meta quickMeta
		if json.Unmarshal(raw, &meta) == nil {
			for i := 0; i < quickSlotCount; i++ {
				if i < len(meta.Names) {
					trimmed := strings.TrimSpace(meta.Names[i])
					switch {
					case trimmed == "":
						q.names[i] = ""
					case !isLegacyAutoQuickSlotName(i, trimmed):
						q.names[i] = trimmed
					case i > 0:
						q.names[i] = ""
					}
				}
			}
			if meta.Active >= 0 && meta.Active < quickSlotCount {
				q.activeSlot = meta.Active
			}
		}
	}
	for i := 0; i < quickSlotCount; i++ {
		if b, err := os.ReadFile(q.slotFilePath(i)); err == nil {
			q.slots[i] = string(b)
			q.slotDisk[i] = q.slots[i]
			q.slotDiskKnown[i] = true
			q.slotFileEnsured[i] = true
		}
	}
	q.ensureSlotFileLocked(q.activeSlot)
}

func (q *QuickNoteController) writeMetaSnapshot(dir string, meta quickMeta, seq uint64) bool {
	if dir == "" {
		return false
	}
	q.diskMu.Lock()
	defer q.diskMu.Unlock()
	if seq != 0 && q.metaSeq.Load() != seq {
		return false
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return false
	}
	target := filepath.Join(dir, "names.json")
	return files.WriteFileAtomic(target, b, 0o644) == nil
}

func (q *QuickNoteController) saveMetaLocked() {
	if q.metaTimer != nil {
		q.metaTimer.Stop()
		q.metaTimer = nil
	}
	dir := q.quickDir()
	if dir == "" {
		return
	}
	meta := quickMeta{
		Names:  append([]string(nil), q.names[:]...),
		Active: q.activeSlot,
	}
	seq := q.metaSeq.Add(1)
	if q.writeMetaSnapshot(dir, meta, seq) {
		q.metaDirty = false
	}
}

func (q *QuickNoteController) enqueueMetaSaveNowLocked() {
	if q.metaTimer != nil {
		q.metaTimer.Stop()
		q.metaTimer = nil
	}
	if !q.metaDirty {
		return
	}
	if q.win == nil {
		q.saveMetaLocked()
		return
	}
	dir := q.quickDir()
	if dir == "" {
		return
	}
	meta := quickMeta{
		Names:  append([]string(nil), q.names[:]...),
		Active: q.activeSlot,
	}
	seq := q.metaSeq.Add(1)
	q.enqueuePersist(func() {
		if q.writeMetaSnapshot(dir, meta, seq) {
			q.mu.Lock()
			if q.metaSeq.Load() == seq {
				q.metaDirty = false
			}
			q.mu.Unlock()
		}
	})
}

func (q *QuickNoteController) scheduleSaveMetaLocked() {
	q.metaDirty = true
	if q.win == nil {
		q.saveMetaLocked()
		return
	}
	if q.metaTimer != nil {
		q.metaTimer.Reset(quickMetaDebounce)
		return
	}
	q.metaTimer = time.AfterFunc(quickMetaDebounce, func() {
		q.mu.Lock()
		q.metaTimer = nil
		if q.metaDirty {
			q.enqueueMetaSaveNowLocked()
		}
		q.mu.Unlock()
	})
}

func (q *QuickNoteController) enqueueSlotSaveLocked(slot int) {
	if slot < 0 || slot >= quickSlotCount {
		return
	}
	sess := q.sessions[slot]
	var revision uint64
	if sess != nil && sess.Dirty() {
		q.slots[slot] = q.serializeSessionLocked(slot)
		revision = sess.DocRev()
	}
	content := q.slots[slot]
	if q.slotDiskKnown[slot] && q.slotDisk[slot] == content {
		if sess != nil && sess.Dirty() {
			sess.MarkSaved()
		}
		return
	}
	if q.win == nil {
		if err := q.saveSlotLocked(slot); err != nil {
			q.notice, q.savedFlash = err.Error(), false
			return
		}
		if sess != nil && sess.Dirty() {
			sess.MarkSaved()
		}
		return
	}
	path := q.slotFilePath(slot)
	if path == "" {
		return
	}
	seq := q.writeSeq[slot].Add(1)
	q.enqueuePersist(func() {
		err := q.writeSlotFileAsync(slot, path, content, seq)
		mygo.RunOnMain(func() {
			q.mu.Lock()
			defer q.mu.Unlock()
			if q.writeSeq[slot].Load() != seq {
				return
			}
			if err != nil {
				q.notice, q.savedFlash = err.Error(), false
				return
			}
			q.slotDisk[slot] = content
			q.slotDiskKnown[slot] = true
			q.slotFileEnsured[slot] = true
			if q.sessions[slot] == sess && sess != nil && revision != 0 {
				sess.MarkSavedIfUnchanged(revision, content)
			}
		})
	})
}

func (q *QuickNoteController) saveSlotLocked(slot int) error {
	if slot < 0 || slot >= quickSlotCount {
		return nil
	}
	q.writeSeq[slot].Add(1)
	p := q.slotFilePath(slot)
	if p == "" {
		return errors.New("missing Quick Note data directory")
	}
	q.diskMu.Lock()
	defer q.diskMu.Unlock()
	_, err := files.WriteNoteAtomic(p, q.slots[slot])
	if err == nil {
		q.slotDisk[slot] = q.slots[slot]
		q.slotDiskKnown[slot] = true
		q.slotFileEnsured[slot] = true
	}
	return err
}

func isFiniteFloat32(vals ...float32) bool {
	for _, v := range vals {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

func displayWorkArea(d mygo.Display) mygo.Rectangle {
	if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
		return d.WorkArea
	}
	return d.Bounds
}

func displayOverlapArea(a, b mygo.Rectangle) int64 {
	x1 := max(a.X, b.X)
	y1 := max(a.Y, b.Y)
	x2 := min(a.X+a.Width, b.X+b.Width)
	y2 := min(a.Y+a.Height, b.Y+b.Height)
	if x2 <= x1 || y2 <= y1 {
		return 0
	}
	return int64(x2-x1) * int64(y2-y1)
}

func findDisplayForSavedBounds(saved model.SavedWindowBounds, displays []mygo.Display) (mygo.Display, bool) {
	if len(displays) == 0 {
		return mygo.Display{}, false
	}
	if saved.DisplayID != nil {
		wantID := *saved.DisplayID
		for _, d := range displays {
			if uint32(d.ID) == wantID {
				return d, true
			}
		}
	} else {
		r := mygo.Rectangle{
			X:      int(math.Round(float64(saved.X))),
			Y:      int(math.Round(float64(saved.Y))),
			Width:  int(math.Round(float64(saved.Width))),
			Height: int(math.Round(float64(saved.Height))),
		}
		var bestArea int64
		var best mygo.Display
		for _, d := range displays {
			area := displayOverlapArea(displayWorkArea(d), r)
			if area > bestArea {
				bestArea = area
				best = d
			}
		}
		if bestArea > 0 {
			return best, true
		}
	}
	for _, d := range displays {
		if d.Primary {
			return d, true
		}
	}
	return displays[0], true
}

func resolveQuickWindowBoundsFromDisplays(saved *model.SavedWindowBounds, displays []mygo.Display, cursor *mygo.Point) (mygo.Rectangle, bool) {
	return resolveFloatingWindowBoundsFromDisplays(saved, displays, cursor, quickDefaultWidth, quickDefaultHeight, quickMinWidth, quickMinHeight)
}

func resolveFloatingWindowBoundsFromDisplays(saved *model.SavedWindowBounds, displays []mygo.Display, cursor *mygo.Point, defaultW, defaultH, minW, minH int) (mygo.Rectangle, bool) {
	if saved != nil &&
		isFiniteFloat32(saved.X, saved.Y, saved.Width, saved.Height) &&
		saved.Width > 0 && saved.Height > 0 {
		width := max(saved.Width, float32(minW))
		height := max(saved.Height, float32(minH))
		x := saved.X
		y := saved.Y

		if d, ok := findDisplayForSavedBounds(*saved, displays); ok {
			area := displayWorkArea(d)
			dx, dy := float32(area.X), float32(area.Y)
			dw, dh := float32(area.Width), float32(area.Height)
			if dw >= float32(minW) {
				width = min(width, dw)
			}
			if dh >= float32(minH) {
				height = min(height, dh)
			}
			minX := dx - width + 80
			maxX := max(dx+dw-80, minX)
			minY := dy
			maxY := max(dy+dh-60, minY)
			x = min(max(x, minX), maxX)
			y = min(max(y, minY), maxY)
		}

		return mygo.Rectangle{
			X:      int(math.Round(float64(x))),
			Y:      int(math.Round(float64(y))),
			Width:  int(math.Round(float64(width))),
			Height: int(math.Round(float64(height))),
		}, true
	}

	if len(displays) > 0 {
		target := displays[0]
		found := false
		if cursor != nil {
			for _, d := range displays {
				b := d.Bounds
				if cursor.X >= b.X && cursor.X < b.X+b.Width && cursor.Y >= b.Y && cursor.Y < b.Y+b.Height {
					target = d
					found = true
					break
				}
			}
		}
		if !found {
			for _, d := range displays {
				if d.Primary {
					target = d
					break
				}
			}
		}
		area := displayWorkArea(target)
		if area.Width > 0 && area.Height > 0 {
			w := min(defaultW, max(area.Width, minW))
			h := min(defaultH, max(area.Height, minH))
			return mygo.Rectangle{
				X:      area.X + max((area.Width-w)/2, 0),
				Y:      area.Y + max((area.Height-h)/2, 0),
				Width:  w,
				Height: h,
			}, false
		}
	}

	return mygo.Rectangle{Width: defaultW, Height: defaultH}, false
}

func isRectVisibleOnDisplays(r mygo.Rectangle, displays []mygo.Display) bool {
	if len(displays) == 0 {
		return true
	}
	for _, d := range displays {
		a := displayWorkArea(d)
		iw := min(a.X+a.Width, r.X+r.Width) - max(a.X, r.X)
		ih := min(a.Y+a.Height, r.Y+r.Height) - max(a.Y, r.Y)
		if iw >= min(80, r.Width) && ih >= min(60, r.Height) {
			return true
		}
	}
	return false
}

func captureQuickWindowBounds(win *mygo.Window) (model.SavedWindowBounds, bool) {
	return captureFloatingWindowBounds(win, 320, 260)
}

func captureFloatingWindowBounds(win *mygo.Window, minW, minH int) (model.SavedWindowBounds, bool) {
	if win == nil {
		return model.SavedWindowBounds{}, false
	}
	r := win.Bounds()
	if r.Width < minW || r.Height < minH {
		return model.SavedWindowBounds{}, false
	}
	b := model.SavedWindowBounds{
		X:      float32(r.X),
		Y:      float32(r.Y),
		Width:  float32(r.Width),
		Height: float32(r.Height),
	}
	if mygo.App.IsReady() {
		d := mygo.Screen.DisplayMatching(r)
		if d.ID != 0 || d.Bounds.Width > 0 {
			did := uint32(d.ID)
			b.DisplayID = &did
		}
	}
	return b, true
}

func (q *QuickNoteController) currentSavedBounds() *model.SavedWindowBounds {
	q.mu.Lock()
	var cached *model.SavedWindowBounds
	if q.savedBounds != nil {
		cp := *q.savedBounds
		cached = &cp
	}
	getFn := q.GetQuickBounds
	q.mu.Unlock()
	if cached != nil {
		return cached
	}
	if getFn != nil {
		return getFn()
	}
	return nil
}

func (q *QuickNoteController) resolveBoundsWithDisplays(displays []mygo.Display) (mygo.Rectangle, bool) {
	saved := q.currentSavedBounds()
	if !mygo.App.IsReady() {
		return resolveQuickWindowBoundsFromDisplays(saved, nil, nil)
	}
	pt := mygo.Screen.CursorScreenPoint()
	return resolveQuickWindowBoundsFromDisplays(saved, displays, &pt)
}

func (q *QuickNoteController) resolveBounds() (mygo.Rectangle, bool) {
	if !mygo.App.IsReady() {
		return q.resolveBoundsWithDisplays(nil)
	}
	return q.resolveBoundsWithDisplays(mygo.Screen.Displays())
}

func quickBoundsEqual(a, b *model.SavedWindowBounds) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.X != b.X || a.Y != b.Y || a.Width != b.Width || a.Height != b.Height ||
		a.Maximized != b.Maximized || a.Fullscreen != b.Fullscreen {
		return false
	}
	if a.DisplayID == nil || b.DisplayID == nil {
		return a.DisplayID == nil && b.DisplayID == nil
	}
	return *a.DisplayID == *b.DisplayID
}

func (q *QuickNoteController) persistBoundsNow(win *mygo.Window) {
	b, ok := captureQuickWindowBounds(win)
	if !ok {
		return
	}
	q.mu.Lock()
	q.boundsDirty = false
	prev := q.savedBounds
	getBounds := q.GetQuickBounds
	if prev == nil && getBounds != nil {
		prev = getBounds()
	}
	if quickBoundsEqual(prev, &b) {
		q.mu.Unlock()
		return
	}
	cp := b
	if b.DisplayID != nil {
		did := *b.DisplayID
		cp.DisplayID = &did
	}
	q.savedBounds = &cp
	onBounds := q.OnQuickBoundsChanged
	q.mu.Unlock()
	if onBounds != nil {
		onBounds(cp)
	}
}

func (q *QuickNoteController) scheduleSaveBounds() {
	q.mu.Lock()
	if !q.visible || q.win == nil {
		q.mu.Unlock()
		return
	}
	q.boundsDirty = true
	if q.boundsTimer != nil {
		q.boundsTimer.Reset(quickBoundsDebounce)
		q.mu.Unlock()
		return
	}
	q.boundsTimer = time.AfterFunc(quickBoundsDebounce, func() {
		mygo.RunOnMain(func() {
			q.mu.Lock()
			q.boundsTimer = nil
			vis := q.visible
			w := q.win
			q.mu.Unlock()
			if vis && w != nil {
				q.persistBoundsNow(w)
			}
		})
	})
	q.mu.Unlock()
}

// AttachDesktop registers the standalone floating Quick Note panel window.
// Red-light close is intercepted as Hide() so the main window is unaffected.
func (q *QuickNoteController) AttachDesktop() {
	q.mu.Lock()
	already := q.win != nil
	q.mu.Unlock()
	if already {
		return
	}

	create := func() {
		q.mu.Lock()
		if q.win != nil {
			q.mu.Unlock()
			return
		}
		q.mu.Unlock()

		rect, hasExplicit := q.resolveBounds()

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:             theme.Tr("速记", "Quick Note"),
			X:                 rect.X,
			Y:                 rect.Y,
			Width:             rect.Width,
			Height:            rect.Height,
			MinWidth:          quickMinWidth,
			MinHeight:         quickMinHeight,
			Hidden:            true,
			Panel:             true,
			AlwaysOnTop:       true,
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			BackgroundColor:   "light-dark(#ffffff, #181818)",
			Content:           ui.View(q.RenderView),
			Page:              mygo.PageOptions{DevTools: mygo.DevToolsDisabled},
		})
		if hasExplicit || rect.X != 0 || rect.Y != 0 {
			win.SetBounds(rect)
		}
		keepWindowOnAppHide(win)
		EnsureWindowSurfaceFocus(win)
		win.OnFocus(func() {
			EnsureWindowSurfaceFocus(win)
			q.mu.Lock()
			sess := q.sessions[q.activeSlot]
			q.mu.Unlock()
			if sess != nil {
				sess.EnsureEditorFocus()
			}
		})
		win.OnMove(func() { q.scheduleSaveBounds() })
		win.OnResize(func() { q.scheduleSaveBounds() })
		win.OnFileDrop(func(e *mygo.FileDropEvent) {
			if e != nil && len(e.Paths) > 0 {
				q.ImportDroppedFiles(e.Paths)
			}
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if IsAppQuitting() {
				return
			}
			e.PreventDefault()
			q.Hide()
		})
		win.OnClosed(func() {
			q.mu.Lock()
			if q.win == win {
				q.win = nil
				q.visible = false
			}
			q.mu.Unlock()
		})

		q.mu.Lock()
		q.win = win
		vis := q.visible
		q.mu.Unlock()
		if vis {
			win.Show()
			if !win.IsFocused() {
				win.Focus()
			}
			EnsureWindowSurfaceFocus(win)
			q.invalidateView()
		}
	}

	if mygo.App.IsReady() {
		create()
	} else {
		mygo.App.WhenReady(create)
	}
}

func (q *QuickNoteController) invalidateView() {
	q.mu.Lock()
	ctx := q.ctx
	win := q.win
	q.mu.Unlock()
	if ctx != nil {
		internalui.InvalidateContext(ctx)
		return
	}
	if win != nil {
		win.Invalidate()
	}
}

// Invalidate requests a redraw of the Quick Note window and refreshes its localized title.
func (q *QuickNoteController) Invalidate() {
	q.invalidateView()
}

// RefreshStyle updates the Quick Note window title and invalidates its surface after theme/font changes.
func (q *QuickNoteController) RefreshStyle() {
	q.mu.Lock()
	win := q.win
	q.mu.Unlock()
	if win != nil {
		win.SetTitle(theme.Tr("速记", "Quick Note"))
	}
	q.invalidateView()
}

// IsVisible reports whether the Quick Note panel is currently visible.
func (q *QuickNoteController) IsVisible() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.visible
}

// IsFocused reports whether the Quick Note panel currently has keyboard focus.
func (q *QuickNoteController) IsFocused() bool {
	q.mu.Lock()
	win := q.win
	vis := q.visible
	q.mu.Unlock()
	return vis && win != nil && win.IsFocused()
}

// Show displays and focuses the Quick Note panel, restoring/clamping its cross-screen bounds.
func (q *QuickNoteController) Show() {
	q.mu.Lock()
	q.visible = true
	q.ensureSlotFileLocked(q.activeSlot)
	sess := q.sessions[q.activeSlot]
	win := q.win
	q.mu.Unlock()

	if sess != nil {
		sess.EnsureEditorFocus()
	}
	if win != nil {
		var displays []mygo.Display
		if mygo.App.IsReady() {
			displays = mygo.Screen.Displays()
		}
		rect, hasExplicit := q.resolveBoundsWithDisplays(displays)
		cur := win.Bounds()
		offScreen := mygo.App.IsReady() && !isRectVisibleOnDisplays(cur, displays)
		if offScreen || hasExplicit && (absInt(cur.X-rect.X) > 2 || absInt(cur.Y-rect.Y) > 2 || absInt(cur.Width-rect.Width) > 2 || absInt(cur.Height-rect.Height) > 2) {
			win.SetBounds(rect)
		}
		win.Show()
		if !win.IsFocused() {
			win.Focus()
		}
		EnsureWindowSurfaceFocus(win)
	}
	q.invalidateView()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Hide flushes the active slot asynchronously and hides the Quick Note panel without closing the app.
func (q *QuickNoteController) Hide() {
	q.mu.Lock()
	wasVisible := q.visible
	boundsDirty := q.boundsDirty
	q.visible = false
	if q.boundsTimer != nil {
		q.boundsTimer.Stop()
		q.boundsTimer = nil
	}
	if q.syncTimer != nil {
		q.syncTimer.Stop()
		q.syncTimer = nil
	}
	win := q.win
	q.mu.Unlock()

	if win != nil {
		if wasVisible && boundsDirty {
			q.persistBoundsNow(win)
		}
		win.Hide()
	}

	q.mu.Lock()
	q.enqueueSlotSaveLocked(q.activeSlot)
	if q.metaDirty {
		q.enqueueMetaSaveNowLocked()
	}
	q.mu.Unlock()
}

// Flush saves active slot content, metadata, and window bounds before application exit.
func (q *QuickNoteController) Flush() error {
	q.mu.Lock()
	if q.boundsTimer != nil {
		q.boundsTimer.Stop()
		q.boundsTimer = nil
	}
	if q.syncTimer != nil {
		q.syncTimer.Stop()
		q.syncTimer = nil
	}
	if q.metaTimer != nil {
		q.metaTimer.Stop()
		q.metaTimer = nil
	}
	var saveErr error
	for i := 0; i < quickSlotCount; i++ {
		if i == q.activeSlot || (q.sessions[i] != nil && q.sessions[i].Dirty()) {
			saveErr = errors.Join(saveErr, q.syncSessionToDiskLocked(i))
		}
	}
	if q.metaDirty {
		q.saveMetaLocked()
	}
	win := q.win
	vis := q.visible
	q.mu.Unlock()

	if win != nil && vis {
		q.persistBoundsNow(win)
	}
	return saveErr
}

// Toggle toggles the Quick Note panel: if already visible AND focused (or in headless mode),
// hides it; if visible in the background without focus, brings it to focus (matching thinkly-fast).
func (q *QuickNoteController) Toggle() {
	q.mu.Lock()
	vis := q.visible
	win := q.win
	q.mu.Unlock()

	if !vis {
		q.Show()
		return
	}
	if win != nil && mygo.App.IsReady() && (!win.IsVisible() || !win.IsFocused()) {
		q.Show()
		return
	}
	q.Hide()
}

// TriggerHotkey toggles the panel with a built-in 180ms debounce window.
// Returns false when called again within 180ms of the previous accepted trigger.
func (q *QuickNoteController) TriggerHotkey() bool {
	now := time.Now()
	q.mu.Lock()
	if !q.lastTrigger.IsZero() && now.Sub(q.lastTrigger) < quickHotkeyDebounce {
		q.mu.Unlock()
		return false
	}
	q.lastTrigger = now
	q.mu.Unlock()

	q.Toggle()
	return true
}

// Session returns the minimal block editor Session for the active Quick Note slot.
func (q *QuickNoteController) Session() *editor.Session {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.sessions[q.activeSlot]
}

// OpenFind triggers find or find-and-replace in the active Quick Note slot.
func (q *QuickNoteController) OpenFind(replace bool) {
	q.mu.Lock()
	sess := q.sessions[q.activeSlot]
	q.mu.Unlock()
	if sess == nil {
		return
	}
	if replace {
		sess.OpenFindReplace()
	} else if !sess.OpenMindMapFind() {
		sess.ToggleFind()
	}
	q.invalidateView()
}

// HandleZoomShortcut routes zoom shortcuts to a focused MindMap block in the
// active Quick Note slot first, falling back to Quick Note panel zoom.
func (q *QuickNoteController) HandleZoomShortcut(mode int) {
	q.mu.Lock()
	sess := q.sessions[q.activeSlot]
	q.mu.Unlock()
	if sess != nil && sess.HandleMindMapZoom(mode) {
		q.invalidateView()
		return
	}
	switch {
	case mode > 0:
		q.StepZoom(quickStepZoomPct)
	case mode < 0:
		q.StepZoom(-quickStepZoomPct)
	default:
		q.ResetZoom()
	}
}

// Text returns the Markdown text of the currently active Quick Note slot.
func (q *QuickNoteController) Text() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	if sess := q.sessions[q.activeSlot]; sess != nil && sess.Dirty() {
		q.slots[q.activeSlot] = q.serializeSessionLocked(q.activeSlot)
		sess.MarkSaved()
		q.saveSlotLocked(q.activeSlot)
	}
	return q.slots[q.activeSlot]
}

// SetText updates the active Quick Note slot text, refreshes its block editor, and persists it to disk.
func (q *QuickNoteController) SetText(s string) {
	q.mu.Lock()
	slot := q.activeSlot
	q.slots[slot] = s
	if sess := q.sessions[slot]; sess != nil {
		sess.SetDoc(q.codec.Parse(s))
		sess.EnsureEditorFocus()
	}
	q.saveSlotLocked(slot)
	q.mu.Unlock()

	q.invalidateView()
}

// ActiveSlot returns the currently selected Quick Note slot index (0..4).
func (q *QuickNoteController) ActiveSlot() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.activeSlot
}

// ImportDroppedFiles imports local images, videos, and arbitrary attachment files into the active Quick Note slot.
func (q *QuickNoteController) ImportDroppedFiles(paths []string) int {
	q.mu.Lock()
	slot := q.activeSlot
	q.ensureSlotFileLocked(slot)
	sess := q.sessions[slot]
	q.mu.Unlock()

	if sess == nil {
		return 0
	}
	n := sess.ImportFiles(paths, 0, false)
	if n > 0 {
		q.mu.Lock()
		q.syncSessionToDiskLocked(slot)
		q.mu.Unlock()
		q.invalidateView()
	}
	return n
}

// ImportDroppedImages imports local image files into the active Quick Note slot.
func (q *QuickNoteController) ImportDroppedImages(paths []string) int {
	q.mu.Lock()
	slot := q.activeSlot
	q.ensureSlotFileLocked(slot)
	sess := q.sessions[slot]
	q.mu.Unlock()

	if sess == nil {
		return 0
	}
	n := sess.ImportImageFiles(paths, 0, false)
	if n > 0 {
		q.mu.Lock()
		q.syncSessionToDiskLocked(slot)
		q.mu.Unlock()
		q.invalidateView()
	}
	return n
}

func (q *QuickNoteController) pickImagesForSlot(slot int, blockID model.BlockID, replace bool) {
	if !mygo.App.IsReady() {
		return
	}
	q.mu.Lock()
	win := q.win
	q.mu.Unlock()
	go func() {
		paths, err := files.OpenDialog(win, mygo.OpenDialogOptions{
			Title:    theme.Tr("导入图片", "Import Image"),
			Multiple: true,
			Filters: []mygo.FileFilter{
				{
					Name:       theme.Tr("图片", "Images"),
					Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "ico", "avif"},
				},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		mygo.RunOnMain(func() {
			q.mu.Lock()
			q.ensureSlotFileLocked(slot)
			sess := q.sessions[slot]
			win := q.win
			q.mu.Unlock()
			if sess == nil {
				return
			}
			if sess.ImportImageFiles(paths, blockID, replace) > 0 {
				q.mu.Lock()
				q.syncSessionToDiskLocked(slot)
				q.mu.Unlock()
				if win != nil {
					win.Focus()
				}
				q.invalidateView()
			}
		})
	}()
}

// OnWheelScroll switches Quick Note slots from standard vertical/horizontal scroll deltas
// (mygo ui.InputScroll convention: positive DY scrolls down -> next slot; negative DY -> previous slot).
func (q *QuickNoteController) OnWheelScroll(delta float32) int {
	return q.OnShiftScroll(-delta)
}

// OnShiftScroll accumulates scroll deltas (16px threshold, 160ms cooldown)
// and switches slots across 1..5.
func (q *QuickNoteController) OnShiftScroll(delta float32) int {
	if math.Abs(float64(delta)) < 0.5 {
		return q.ActiveSlot()
	}
	now := time.Now()
	q.mu.Lock()
	expired := !q.lastWheelEvent.IsZero() && now.Sub(q.lastWheelEvent) > 180*time.Millisecond
	if expired || (q.wheelAccum != 0 && delta*q.wheelAccum < 0) {
		q.wheelAccum = 0
	}
	q.lastWheelEvent = now
	if !q.lastWheelSwitch.IsZero() && now.Sub(q.lastWheelSwitch) < 160*time.Millisecond {
		active := q.activeSlot
		q.mu.Unlock()
		return active
	}
	q.wheelAccum += delta
	if math.Abs(float64(q.wheelAccum)) < 16 {
		active := q.activeSlot
		q.mu.Unlock()
		return active
	}
	step := 1
	if q.wheelAccum > 0 {
		step = quickSlotCount - 1
	}
	q.wheelAccum = 0
	q.lastWheelSwitch = now
	next := (q.activeSlot + step) % quickSlotCount
	q.mu.Unlock()

	q.switchSlot(next)
	return next
}

func (q *QuickNoteController) activeSlotSignalLocked() *ui.Signal[int] {
	if q.activeSlotSig == nil {
		q.activeSlotSig = ui.NewSignal(q.activeSlot)
	}
	return q.activeSlotSig
}

func (q *QuickNoteController) switchSlot(slot int) {
	q.switchSlotInternal(slot, true)
}

func (q *QuickNoteController) switchSlotInternal(slot int, invalidate bool) {
	if slot < 0 || slot >= quickSlotCount {
		return
	}
	q.mu.Lock()
	if q.renaming {
		trimmed := strings.TrimSpace(q.renameBuf)
		q.names[q.activeSlot] = trimmed
		q.renaming = false
		q.renameBuf = ""
		q.renameFocusPending = false
		q.scheduleSaveMetaLocked()
	}
	if q.activeSlot != slot {
		q.enqueueSlotSaveLocked(q.activeSlot)
		q.activeSlot = slot
		q.ensureSlotFileLocked(slot)
		q.noticeSeq++
		if q.noticeTimer != nil {
			q.noticeTimer.Stop()
			q.noticeTimer = nil
		}
		q.notice = ""
		q.savedFlash = false
		q.noticeUntil = time.Time{}
		q.scheduleSaveMetaLocked()
	}
	sig := q.activeSlotSignalLocked()
	sess := q.sessions[slot]
	q.mu.Unlock()

	if sig.Peek() != slot {
		sig.Set(slot)
	}
	if invalidate {
		if sess != nil {
			sess.EnsureEditorFocus()
		}
		q.invalidateView()
	}
}

// IsRenaming reports whether the active slot header name is currently being edited inline.
func (q *QuickNoteController) IsRenaming() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.renaming
}

func (q *QuickNoteController) beginRename() {
	q.mu.Lock()
	q.renaming = true
	q.renameBuf = q.names[q.activeSlot]
	q.renameFocusPending = true
	q.mu.Unlock()
	q.invalidateView()
}

func (q *QuickNoteController) commitRename(save bool) {
	q.mu.Lock()
	if !q.renaming {
		q.mu.Unlock()
		return
	}
	if save {
		q.names[q.activeSlot] = strings.TrimSpace(q.renameBuf)
		q.scheduleSaveMetaLocked()
	}
	q.renaming = false
	q.renameBuf = ""
	q.renameFocusPending = false
	sess := q.sessions[q.activeSlot]
	q.mu.Unlock()
	if sess != nil {
		sess.EnsureEditorFocus()
	}
	q.invalidateView()
}

func (q *QuickNoteController) setPagerScrubbing(on bool) {
	q.mu.Lock()
	q.pagerScrubbing = on
	q.mu.Unlock()
}

func (q *QuickNoteController) isPagerScrubbing() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pagerScrubbing
}

func (q *QuickNoteController) hasNonEmptySlotContentLocked(slot int) bool {
	if slot < 0 || slot >= quickSlotCount {
		return false
	}
	if sess := q.sessions[slot]; sess != nil {
		return hasNonEmptyQuickDoc(sess.Doc())
	}
	return strings.TrimSpace(q.slots[slot]) != ""
}

func hasNonEmptyQuickDoc(doc *model.Doc) bool {
	if doc == nil || len(doc.Blocks) == 0 {
		return false
	}
	if len(doc.Blocks) > 1 {
		return true
	}
	b := doc.Blocks[0]
	if strings.TrimSpace(b.PlainText()) != "" {
		return true
	}
	switch b.Kind {
	case model.BlockImage, model.BlockDivider, model.BlockTable, model.BlockCode, model.BlockRawHTML:
		return true
	}
	return false
}

// SaveToNotebook exports the active slot's Markdown as a new note inside the active notebook.
func (q *QuickNoteController) SaveToNotebook() (string, error) {
	q.mu.Lock()
	slot := q.activeSlot
	if err := q.syncSessionToDiskLocked(slot); err != nil {
		q.mu.Unlock()
		q.setNotice(err.Error(), false)
		return "", err
	}
	name := q.names[slot]
	raw := q.slots[slot]
	doc := (*model.Doc)(nil)
	if q.sessions[slot] != nil {
		doc = q.sessions[slot].Doc()
	}
	q.mu.Unlock()

	if strings.TrimSpace(raw) == "" {
		msg := theme.Tr("速记为空，无需保存", "Quick note is empty")
		q.setNotice(msg, false)
		return "", errors.New(msg)
	}

	folder := q.targetNotebookFolder()
	if folder == "" {
		msg := theme.Tr("请先在主窗口选择文件夹", "Choose a folder in the main window first")
		q.setNotice(msg, false)
		return "", errors.New(msg)
	}

	q.copyReferencedAssetsToNotebook(doc, folder)

	content := raw
	if q.codec != nil {
		parsed := q.codec.Parse(raw)
		if serialized := q.codec.Serialize(parsed); serialized != "" {
			content = serialized
		}
	}

	title := quickNoteTitle(slot, name, raw)
	outPath, err := createUniqueQuickNoteFile(folder, title, content)
	if err != nil {
		q.setNotice(err.Error(), false)
		return "", err
	}

	if q.host != nil {
		if err := q.host.WriteNote(outPath, content); err != nil {
			_ = os.Remove(outPath)
			q.setNotice(err.Error(), false)
			return "", err
		}
		q.host.RequestRedraw()
	}

	q.SetText("")
	q.mu.Lock()
	q.saveFlashAt = time.Now()
	q.mu.Unlock()
	q.setNotice(theme.Tr("已存入 ", "Saved to ")+filepath.Base(outPath), true)
	if q.OnSavedNote != nil {
		q.OnSavedNote(outPath)
	}
	return outPath, nil
}

func (q *QuickNoteController) copyReferencedAssetsToNotebook(doc *model.Doc, notebookFolder string) {
	if doc == nil || notebookFolder == "" {
		return
	}
	qDir := q.quickDir()
	if qDir == "" {
		return
	}
	source, err := os.OpenRoot(qDir)
	if err != nil {
		return
	}
	defer source.Close()
	dest, err := os.OpenRoot(notebookFolder)
	if err != nil {
		return
	}
	defer dest.Close()
	copyRel := func(rawRef string) {
		rel := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rawRef)))
		if !filepath.IsLocal(rel) || !strings.HasPrefix(rel, "assets"+string(filepath.Separator)) {
			return
		}
		if err := copyQuickFile(source, dest, rel); err != nil && !errors.Is(err, os.ErrExist) {
			files.LogWarnf("copy Quick Note attachment %q: %v", rel, err)
		}
	}
	for _, b := range doc.Blocks {
		if b.Kind == model.BlockImage {
			copyRel(b.ImageSrc)
		}
		for _, sp := range b.Spans {
			if sp.Link != "" {
				copyRel(sp.Link)
			}
		}
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				for _, cell := range row {
					for _, sp := range cell.Spans {
						if sp.Link != "" {
							copyRel(sp.Link)
						}
					}
				}
			}
		}
	}
}

func copyQuickFile(source, dest *os.Root, name string) error {
	const maxAttachmentBytes = 64 << 20
	info, err := source.Stat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxAttachmentBytes {
		return errors.New("invalid Quick Note attachment")
	}
	in, err := source.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := dest.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	out, err := dest.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(in, maxAttachmentBytes+1))
	closeErr := out.Close()
	if n > maxAttachmentBytes {
		copyErr = errors.New("Quick Note attachment is too large")
	}
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = dest.Remove(name)
		return err
	}
	return nil
}

func (q *QuickNoteController) targetNotebookFolder() string {
	if q.host == nil {
		return ""
	}
	if active := strings.TrimSpace(q.host.ActiveNotebook()); active != "" {
		if st, err := os.Stat(active); err == nil && st.IsDir() {
			return active
		}
	}
	for _, nb := range q.host.Notebooks() {
		nb = strings.TrimSpace(nb)
		if nb == "" {
			continue
		}
		if st, err := os.Stat(nb); err == nil && st.IsDir() {
			return nb
		}
	}
	return ""
}

func (q *QuickNoteController) setNotice(text string, flash bool) {
	q.mu.Lock()
	q.notice = text
	q.savedFlash = flash
	q.noticeSeq++
	seq := q.noticeSeq
	if q.noticeTimer != nil {
		q.noticeTimer.Stop()
		q.noticeTimer = nil
	}
	if text != "" || flash {
		q.noticeUntil = time.Now().Add(quickNoticeTTL)
		q.noticeTimer = time.AfterFunc(quickNoticeTTL, func() {
			q.clearNoticeIfSeq(seq)
		})
	} else {
		q.noticeUntil = time.Time{}
	}
	q.mu.Unlock()

	q.invalidateView()
}

func (q *QuickNoteController) clearNoticeIfSeq(seq uint64) {
	q.mu.Lock()
	if q.noticeSeq != seq {
		q.mu.Unlock()
		return
	}
	q.notice = ""
	q.savedFlash = false
	q.noticeUntil = time.Time{}
	q.noticeTimer = nil
	q.mu.Unlock()

	q.invalidateView()
}

func snapQuickZoomPct(val float32) int {
	if math.IsNaN(float64(val)) || math.IsInf(float64(val), 0) || val <= 0 {
		return quickDefaultZoomPct
	}
	pct := int(math.Round(float64(val * 100)))
	pct = max(quickMinZoomPct, min(pct, quickMaxZoomPct))
	snapped := ((pct + 5) / 10) * 10
	return max(quickMinZoomPct, min(snapped, quickMaxZoomPct))
}

func (q *QuickNoteController) currentZoom() float32 {
	if q.GetQuickZoom != nil {
		if z := q.GetQuickZoom(); z > 0 {
			return float32(snapQuickZoomPct(z)) / 100.0
		}
	}
	q.mu.Lock()
	z := q.zoom
	q.mu.Unlock()
	if z <= 0 {
		return 1.0
	}
	return float32(snapQuickZoomPct(z)) / 100.0
}

// StepZoom adjusts Quick Note editor zoom in 10% increments within [70%, 200%].
func (q *QuickNoteController) StepZoom(deltaPct int) float32 {
	cur := snapQuickZoomPct(q.currentZoom())
	next := max(quickMinZoomPct, min(cur+deltaPct, quickMaxZoomPct))
	return q.setQuickZoom(float32(next) / 100.0)
}

// ResetZoom resets Quick Note editor zoom back to 100%.
func (q *QuickNoteController) ResetZoom() float32 {
	return q.setQuickZoom(1.0)
}

func (q *QuickNoteController) setQuickZoom(z float32) float32 {
	z = float32(snapQuickZoomPct(z)) / 100.0
	q.mu.Lock()
	q.zoom = z
	q.mu.Unlock()
	if q.OnQuickZoomChanged != nil {
		q.OnQuickZoomChanged(z)
	}
	q.invalidateView()
	return z
}

func quickNoteTitle(slot int, slotName, content string) string {
	if !isDefaultQuickSlotName(slot, slotName) {
		if clean := sanitizeQuickTitle(slotName); clean != "" {
			return clean
		}
	}
	body := stripQuickFrontmatter(content)
	if strings.TrimSpace(body) == "" {
		body = content
	}
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimLeft(strings.TrimSpace(line), "#>-* ")
		if clean := sanitizeQuickTitle(trimmed); clean != "" {
			return clean
		}
	}
	return theme.Tr("速记", "Quick Note")
}

func stripQuickFrontmatter(src string) string {
	if !strings.HasPrefix(src, "---\n") && !strings.HasPrefix(src, "---\r\n") {
		return src
	}
	rest := src[4:]
	if idx := strings.Index(rest, "\n---"); idx >= 0 {
		after := rest[idx+4:]
		if nl := strings.IndexByte(after, '\n'); nl >= 0 {
			return after[nl+1:]
		}
		return ""
	}
	return src
}

func sanitizeQuickTitle(raw string) string {
	var b strings.Builder
	count := 0
	for _, r := range raw {
		switch r {
		case '/', '\\', ':', '\x00', '\n', '\r', '*', '?', '"', '<', '>', '|':
			continue
		}
		b.WriteRune(r)
		count++
		if count >= 40 {
			break
		}
	}
	out := strings.TrimSpace(b.String())
	out = strings.TrimLeft(out, ".")
	out = strings.TrimSpace(out)
	if !utf8.ValidString(out) {
		return ""
	}
	return out
}

func createUniqueQuickNoteFile(folder, title, content string) (string, error) {
	for n := 0; n < 200; n++ {
		name := title + ".md"
		if n > 0 {
			name = fmt.Sprintf("%s %d.md", title, n+1)
		}
		cand := filepath.Join(folder, name)
		f, err := os.OpenFile(cand, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", err
		}
		_, wErr := f.WriteString(content)
		cErr := f.Close()
		if wErr != nil {
			_ = os.Remove(cand)
			return "", wErr
		}
		if cErr != nil {
			_ = os.Remove(cand)
			return "", cErr
		}
		return cand, nil
	}
	return "", errors.New(theme.Tr("无法分配唯一笔记名称", "Could not allocate a unique note name"))
}

// RenderView renders the standalone Quick Note panel UI.
func (q *QuickNoteController) RenderView() {
	internalui.RenderRoot(ui.Current(), func(c *ui.Context) {
		q.mu.Lock()
		q.ctx = c
		vis := q.visible
		q.mu.Unlock()
		if !vis {
			return
		}
		theme.WithSurface("paper", func() {
			q.renderViewPaper()
		})
	})
}

func (q *QuickNoteController) renderViewPaper() {
	q.mu.Lock()
	vis := q.visible
	activeSlot := q.activeSlot
	sess := q.sessions[activeSlot]
	q.mu.Unlock()
	if !vis {
		return
	}

	c := ui.Current()
	pal := theme.Ocean()
	qn := pal.QuickNote()
	internalui.ApplyWindowTheme(c, "paper", pal)
	c.SetMenuPresentation(ui.PopoverMenus)

	if !theme.IsMacOS() {
		ui.Shortcut(ui.Ctrl, ui.KeyQ, func() {
			if mygo.App.IsReady() {
				mygo.App.Quit()
			}
		})
		ui.Shortcut(ui.Ctrl, ui.KeyF4, func() { q.Hide() })
	}
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { q.Hide() })
	if q.GetQuickShortcut != nil {
		if mods, key, ok := internalui.ParseShortcut(q.GetQuickShortcut()); ok {
			ui.Shortcut(mods, key, func() { q.TriggerHotkey() })
		}
	}
	// A focused MindMap owns ⌘1/2/3 (view switch); only yield Esc while the
	// MindMap has an active cancelable edit, popup, find bar, gesture, or zoom.
	mindMapFocused := sess != nil && sess.HasMindMapFocus()
	mindMapOwnsEsc := sess != nil && sess.HasMindMapEscapeOwner()
	if !mindMapOwnsEsc {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if q.IsRenaming() {
				q.commitRename(false)
				return
			}
			if sess != nil && sess.DismissTransientOverlay() {
				q.syncActiveSlotIfDirty()
				q.invalidateView()
				return
			}
			q.Hide()
		})
	}
	summonSearch := func() {
		if q.OnSummonSearch != nil {
			q.OnSummonSearch()
		}
	}
	ui.Shortcut(ui.Cmd, ui.KeyP, summonSearch)
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyK, summonSearch)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyK, summonSearch)
	ui.Shortcut(ui.Cmd, ui.KeyK, summonSearch)
	// Leave ⌘1..⌘5 to the MindMap view switcher while a MindMap is focused.
	if !mindMapFocused {
		ui.Shortcut(ui.Cmd, ui.Key1, func() { q.switchSlot(0) })
		ui.Shortcut(ui.Cmd, ui.Key2, func() { q.switchSlot(1) })
		ui.Shortcut(ui.Cmd, ui.Key3, func() { q.switchSlot(2) })
		ui.Shortcut(ui.Cmd, ui.Key4, func() { q.switchSlot(3) })
		ui.Shortcut(ui.Cmd, ui.Key5, func() { q.switchSlot(4) })
	}
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() {
		_, _ = q.SaveToNotebook()
		q.invalidateView()
	})

	zoom := q.currentZoom()
	mindMapZoomOwner := sess != nil && sess.HasMindMapZoomOwner()
	zoomIn := func() {
		if mindMapZoomOwner && sess.HandleMindMapZoomContext(1) {
			q.invalidateView()
		} else {
			c.SetZoom(q.StepZoom(quickStepZoomPct))
			q.invalidateView()
		}
	}
	zoomOut := func() {
		if mindMapZoomOwner && sess.HandleMindMapZoomContext(-1) {
			q.invalidateView()
		} else {
			c.SetZoom(q.StepZoom(-quickStepZoomPct))
			q.invalidateView()
		}
	}
	ui.Shortcut(ui.Cmd, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd, ui.KeyMinus, zoomOut)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyMinus, zoomOut)
	if mindMapZoomOwner {
		fitZoom := func() {
			if sess.HandleMindMapZoomContext(2) {
				q.invalidateView()
			}
		}
		ui.Shortcut(ui.Cmd|ui.Shift, ui.Key0, fitZoom)
		ui.Shortcut(ui.Cmd|ui.Alt, ui.Key0, fitZoom)
	}
	ui.Shortcut(ui.Cmd, ui.Key0, func() {
		if mindMapZoomOwner && sess.HandleMindMapZoomContext(0) {
			q.invalidateView()
		} else {
			c.SetZoom(q.ResetZoom())
			q.invalidateView()
		}
	})
	if c.Zoom() != zoom {
		c.SetZoom(zoom)
	}

	now := time.Now()
	q.mu.Lock()
	if (q.notice != "" || q.savedFlash) && !q.noticeUntil.IsZero() && !now.Before(q.noticeUntil) {
		q.notice = ""
		q.savedFlash = false
		q.noticeUntil = time.Time{}
		q.noticeSeq++
		if q.noticeTimer != nil {
			q.noticeTimer.Stop()
			q.noticeTimer = nil
		}
	}
	activeSlot = q.activeSlot
	activeSlotSig := q.activeSlotSignalLocked()
	sess = q.sessions[activeSlot]
	notice := q.notice
	savedFlash := q.savedFlash
	noticeUntil := q.noticeUntil
	saveFlashAt := q.saveFlashAt
	renaming := q.renaming
	renameBuf := q.renameBuf
	renameFocusPending := q.renameFocusPending
	if renameFocusPending {
		q.renameFocusPending = false
	}
	slotNames := q.names
	var slotOccupied [quickSlotCount]bool
	for i := 0; i < quickSlotCount; i++ {
		slotOccupied[i] = q.hasNonEmptySlotContentLocked(i)
	}
	q.mu.Unlock()
	if activeSlotSig.Peek() != activeSlot {
		activeSlotSig.Set(activeSlot)
	}

	if (notice != "" || savedFlash) && !noticeUntil.IsZero() {
		if rem := noticeUntil.Sub(now); rem > 0 {
			internalui.ScheduleInvalidate(rem)
		}
	}

	winW, winH := internalui.WindowSize(c)
	if winW <= 0 {
		winW = quickDefaultWidth
	}
	if winH <= 0 {
		winH = quickDefaultHeight
	}
	const headerHeight = theme.QuickHeaderHeight
	editorW, editorH := winW, winH-headerHeight
	if sess != nil {
		sess.SetMinCanvasHeight(max(editorH, 0))
	}

	var qnSkin *theme.ThemeSkinQuickNote
	if skin := theme.ActiveSkin(); skin != nil {
		qnSkin = skin.QuickNote
	}

	borderAccent := style.Transparent
	if qnSkin != nil && strings.TrimSpace(qnSkin.BorderAccent) != "" {
		if accent, err := theme.ParseHexColor(qnSkin.BorderAccent); err == nil {
			borderAccent = accent
		}
	}
	paperEdge := pal.Hairline
	if borderAccent.A > 0 {
		paperEdge = borderAccent
	}
	root := ui.Column().Key("quick-note-root").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(pal.Paper),
		style.BorderWidth(theme.QuickPaperBorderWidth),
		style.BorderColor(paperEdge),
		style.TextColor(pal.Text),
		style.Overflow(style.Clip),
	)
	if qnSkin != nil && strings.TrimSpace(qnSkin.FlashAccent) != "" && !saveFlashAt.IsZero() && !c.Preferences().ReduceMotion {
		if el := now.Sub(saveFlashAt).Seconds(); el >= 0 && el < 0.9 {
			if flashColor, err := theme.ParseHexColor(qnSkin.FlashAccent); err == nil {
				root.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if r.W <= 2 || r.H <= 2 {
						return
					}
					el := p.Now().Sub(saveFlashAt).Seconds()
					if el < 0 || el >= 0.9 {
						return
					}
					alpha := float32(1.0 - el/0.9)
					p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, flashColor.Alpha(0.75*alpha), 2, 0)
					p.AnimationFrame()
				})
			}
		}
	}

	root.Children(func() {
		headerBG := pal.Paper
		headerDark := pal.Dark
		if qnSkin != nil && strings.TrimSpace(qnSkin.HeaderTint) != "" {
			if tint, err := theme.ParseHexColor(qnSkin.HeaderTint); err == nil {
				headerBG = tint
				lum := (0.299*float64(tint.R) + 0.587*float64(tint.G) + 0.114*float64(tint.B)) / 255.0
				headerDark = lum <= 0.5
			}
		}
		header := ui.Row().Key("quick-header").Style(
			style.Width(style.Fill),
			style.Height(headerHeight),
			style.NoShrink(true),
			style.Padding(0, theme.QuickHeaderPadRight, 0, theme.QuickHeaderPadLeft),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Background(headerBG),
		).KeepFocus()

		if borderAccent.A > 0 {
			header.Style(style.BorderWidth(0, 0, 1, 0), style.BorderColor(borderAccent.Alpha(0.35)))
		}
		internalui.ApplyUIFontFeatures(header)
		header.DragWindow()
		header.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.Momentum {
				return false
			}
			if ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
				return false
			}
			if sess != nil && sess.HasScrollablePopupOpen() {
				return false
			}
			axis := ev.DY
			if math.Abs(float64(ev.DX)) > math.Abs(float64(ev.DY)) {
				axis = ev.DX
			}
			if math.Abs(float64(axis)) < 0.5 {
				return false
			}
			q.OnWheelScroll(axis)
			return true
		})

		header.Children(func() {
			badgeText := ""
			if qnSkin != nil {
				badgeText = strings.TrimSpace(qnSkin.BadgeText.Resolve(string(theme.Language())))
			}

			// Left: clickable slot name / inline rename input (+ optional skin badge).
			leftRow := ui.Row().Key("quick-header-left").Style(
				style.Align(style.Center),
				style.Gap(theme.Space6),
				style.MaxWidth(style.Percent(32)),
				style.MinWidth(0),
			)
			leftRow.Children(func() {
				if renaming {
					renameBox := ui.Row().Key("quick-rename-box").Style(
						style.Width(theme.QuickRenameWidth),
						style.Height(theme.QuickRenameHeight),
						style.Padding(0, theme.Space8, 0, theme.Space8),
						style.Align(style.Center),
						style.Radius(theme.RadiusSM),
						style.Background(qn.RenameInputBG),
						style.BorderWidth(1),
						style.BorderColor(pal.Accent),
					)
					renameBox.Children(func() {
						if q.renameSig == nil {
							q.renameSig = ui.NewSignal(renameBuf)
						} else if q.renameSig.Peek() != renameBuf {
							internalui.PostSignalSet(c, q.renameSig, renameBuf)
						}
						renameSig := q.renameSig
						inp := ui.TextInputBase(renameSig).OnTextKey(internalui.TakeHostChord)
						inp.Key("quick-rename-input")
						inp.Placeholder(theme.Tr("便签名称", "Note name"))
						inp.MaxLength(16)
						inp.Label(theme.Tr("便签名称", "Note name"))
						inp.Style(
							style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
							style.Padding(0), style.Background(style.Transparent), style.BorderWidth(0), style.Radius(0),
							style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)),
							style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.PlaceholderColor(pal.Placeholder),
						).FocusRing(false)
						inp.OnChange(func() {
							q.mu.Lock()
							q.renameBuf = renameSig.Peek()
							q.mu.Unlock()
						})
						inp.OnSubmit(func() {
							q.commitRename(true)
						})
						inp.OnShortcut(0, ui.KeyEscape, func() {
							q.commitRename(false)
						})
						inp.OnFocusLeave(func() {
							q.commitRename(true)
						})
						if renameFocusPending {
							inp.AutoFocus()
							inp.SetTextSelection(0, utf8.RuneCountInString(renameBuf))
						}
						internalui.InputEditMenu(inp.Element)
					})
				} else {
					if q.renameHoverSig == nil {
						q.renameHoverSig = ui.NewSignal(false)
					}
					renameHoverSig := q.renameHoverSig
					renameBtn := ui.ButtonBase().Key("quick-rename-btn").Style(
						style.Height(theme.QuickRenameHeight), style.Padding(0, theme.Space6, 0, theme.Space6),
						style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer),
						style.MinWidth(0), style.Shrink(1), style.Hover(style.Background(qn.SlotHoverBG)),
					).KeepFocus().Label(theme.Tr("修改便签名称", "Rename note"))
					renameBtn.OnHover(func(in bool) { renameHoverSig.Set(in) })
					renameBtn.OnClick(func() {
						q.beginRename()
					})
					internalui.Tooltip(renameBtn, theme.Tr("点击修改页名", "Click to rename"))
					renameBtn.Children(func() {
						ui.DynamicOn(activeSlotSig.Get, func(cur int) {
							curName := ""
							if cur >= 0 && cur < quickSlotCount {
								curName = strings.TrimSpace(slotNames[cur])
							}
							displayName := curName
							unnamed := displayName == ""
							if unnamed {
								displayName = theme.Tr("未命名", "Untitled")
							}
							ui.Text(displayName).Style(
								style.FontSize(theme.FontSmall),
								style.FontWeight(style.Weight(theme.WeightControl)),
								style.SingleLine(true),
								style.MinWidth(0),
								style.Shrink(1),
								style.Ellipsis("…"),
								style.Dynamic(func() style.Attr {
									if renameHoverSig.Get() {
										return style.TextColor(pal.Text)
									}
									col := qn.RenameText
									if unnamed {
										col = col.Alpha(theme.QuickRenameEmptyOpacity)
									}
									return style.TextColor(col)
								}),
							)
						})
					})
				}

				if badgeText != "" {
					badgeFG := pal.TextSecondary
					badgeBG := pal.Hover
					if headerDark && !pal.Dark {
						badgeFG = style.Hex("#e8dec6")            // design:allow dark skin header badge
						badgeBG = style.RGBA(255, 255, 255, 0.12) // design:allow dark skin header badge
					}
					if qnSkin != nil && strings.TrimSpace(qnSkin.BorderAccent) != "" {
						if accent, err := theme.ParseHexColor(qnSkin.BorderAccent); err == nil {
							badgeFG = accent
							badgeBG = accent.Alpha(0.14)
						}
					}
					badge := ui.Row().Key("quick-skin-badge").Style(style.Height(20), style.Padding(0, theme.Space8, 0, theme.Space8), style.Align(style.Center), style.Radius(theme.RadiusPill), style.Background(badgeBG), style.Shrink(1), style.MinWidth(0))
					badge.Children(func() {
						ui.Text(badgeText).Style(
							style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(badgeFG),
							style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"),
						)
					})
				}
			})

			// Center: Swiss-ruler 1..5 numeric pager inside a pass-through layer.
			ui.Row().Key("quick-pager-layer").Style(
				style.Position(style.Absolute),
				style.Left(0),
				style.Top(0),
				style.Right(0),
				style.Bottom(0),
				style.Align(style.Center),
				style.Justify(style.Center),
			).PassThrough(true).Children(func() {
				pager := ui.Row().Key("quick-pager").Style(
					style.Align(style.Center),
					style.Gap(theme.QuickSlotGap),
				).KeepFocus()

				var slotBounds [quickSlotCount]ui.Rect
				scrubToWindowX := func(winX float32) {
					for k := 0; k < quickSlotCount; k++ {
						r := slotBounds[k]
						if r.W <= 0 {
							continue
						}
						if winX >= r.X-theme.QuickSlotGap*0.5 && winX <= r.X+r.W+theme.QuickSlotGap*0.5 {
							if k != q.ActiveSlot() {
								q.switchSlotInternal(k, false)
							}
							return
						}
					}
				}

				pager.Children(func() {
					for i := 0; i < quickSlotCount; i++ {
						slot := i
						isOcc := slotOccupied[slot]
						slotID := fmt.Sprintf("quick-slot-%d", slot)

						btn := ui.ButtonBase().Key(slotID).Style(
							style.Width(theme.QuickSlotWidth),
							style.Height(theme.QuickSlotHeight),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Padding(0, 0, theme.QuickSlotLabelPadBottom, 0),
							style.Radius(theme.RadiusSM),
							style.Cursor(style.CursorPointer),
							style.Dynamic(func() style.Attr {
								if activeSlotSig.Get() == slot {
									return style.Background(style.Transparent)
								}
								return style.Hover(style.Background(qn.SlotHoverBG))
							}),
						).KeepFocus().
							Role(ui.RoleTab).
							AccessSelected(slot == activeSlot).
							Label(fmt.Sprintf(theme.Tr("速记页 %d", "Note %d"), slot+1))
						btn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
							slotBounds[slot] = r
						})

						tipTitle := fmt.Sprintf(theme.Tr("速记页 %d", "Note %d"), slot+1)
						if sName := strings.TrimSpace(slotNames[slot]); sName != "" {
							tipTitle = fmt.Sprintf("%s · %d", sName, slot+1)
						}
						internalui.RichTooltip(btn, internalui.TooltipSpec{
							Placement: internalui.TooltipBelow,
							Rows: []internalui.TooltipRow{{
								Trigger:  tipTitle,
								Shortcut: internalui.FormatShortcutDisplay(fmt.Sprintf("cmd-%d", slot+1)),
							}},
						})

						btn.OnPointer(func(ev ui.PointerEvent) {
							switch ev.Kind {
							case ui.PointerPress:
								if ev.Button != 0 {
									return
								}
								q.setPagerScrubbing(true)
								if slot != q.ActiveSlot() {
									q.switchSlotInternal(slot, false)
								}
							case ui.PointerMove:
								if q.isPagerScrubbing() {
									scrubToWindowX(ev.Window.X)
								}
							case ui.PointerRelease, ui.PointerCancel:
								if q.isPagerScrubbing() {
									q.setPagerScrubbing(false)
									q.mu.Lock()
									curSess := q.sessions[q.activeSlot]
									q.mu.Unlock()
									if curSess != nil {
										curSess.EnsureEditorFocus()
									}
									q.invalidateView()
								}
							}
						})
						btn.OnClick(func() {
							if slot != q.ActiveSlot() {
								q.switchSlot(slot)
							}
						})

						btn.Children(func() {
							ui.Text(fmt.Sprintf("%d", slot+1)).Style(
								style.FontSize(theme.FontSmall),
								style.SingleLine(true),
								internalui.UIFontFeaturesAttr("tnum"),
								style.Dynamic(func() style.Attr {
									numCol := qn.SlotEmptyFG
									numWeight := theme.WeightRegular
									switch {
									case activeSlotSig.Get() == slot:
										numCol = qn.SlotActiveFG
										numWeight = theme.WeightTitle
									case isOcc:
										numCol = qn.SlotOccupiedFG
										numWeight = theme.WeightControl
									}
									return style.Of(
										style.FontWeight(style.Weight(numWeight)),
										style.TextColor(numCol),
									)
								}),
							)
							ui.Show(func() bool { return activeSlotSig.Get() == slot }, func() {
								ui.Box().Key(slotID + "-bar").Style(
									style.Position(style.Absolute),
									style.Left((theme.QuickSlotWidth-theme.QuickSlotActiveBarW)/2),
									style.Bottom(theme.QuickSlotActiveBarY),
									style.Width(theme.QuickSlotActiveBarW),
									style.Height(theme.QuickSlotActiveBarH),
									style.Radius(theme.RadiusPill),
									style.Background(qn.SlotActiveFG),
								)
							})
							if isOcc {
								ui.Show(func() bool { return activeSlotSig.Get() != slot }, func() {
									ui.Box().Key(slotID + "-dot").Style(
										style.Position(style.Absolute),
										style.Left((theme.QuickSlotWidth-theme.QuickSlotDotSize)/2),
										style.Bottom(theme.QuickSlotDotY),
										style.Width(theme.QuickSlotDotSize),
										style.Height(theme.QuickSlotDotSize),
										style.Radius(theme.RadiusPill),
										style.Background(qn.SlotOccupiedDot),
									)
								})
							}
						})
						internalui.TrackClick(btn, slotID, false)
					}
				})
			})

			// Right: uniform 1.5px monochrome hairline actions (TrayIn / Check + Close).
			rightRow := ui.Row().Key("quick-header-right").Style(
				style.Align(style.Center),
				style.Gap(theme.Space2),
			)
			rightRow.Children(func() {
				saveIcon := icons.TrayIn
				saveTip := theme.Tr("存入正式笔记", "Save to Note")
				saveSc := internalui.FormatShortcutDisplay("cmd-shift-s")
				if savedFlash {
					saveIcon = icons.Check
					saveTip = theme.Tr("已存入正式笔记", "Saved to Note")
					saveSc = ""
				}
				saveHoverSig := ui.NewSignal(false)
				saveBtn := ui.ButtonBase().Key("quick-save").Style(
					style.Width(theme.HeightChrome),
					style.Height(theme.HeightChrome),
					style.NoShrink(true),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(theme.RadiusSM),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(qn.ActionIconHoverBG)),
				).KeepFocus().Label(theme.Tr("存入正式笔记", "Save to Note"))
				saveBtn.OnHover(func(in bool) { saveHoverSig.Set(in) })
				internalui.RichTooltip(saveBtn, internalui.TooltipSpec{
					Placement: internalui.TooltipBelow,
					Rows: []internalui.TooltipRow{{
						Trigger:  saveTip,
						Shortcut: saveSc,
					}},
				})
				internalui.TactileButton(saveBtn, false, false, false)
				saveBtn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				})
				internalui.TrackClick(saveBtn, "quick-save", false)
				saveBtn.OnClick(func() {
					_, _ = q.SaveToNotebook()
					q.invalidateView()
				})
				saveBtn.Children(func() {
					ui.Dynamic(func() {
						tint := qn.ActionIconFG
						if savedFlash {
							tint = qn.SaveSuccessFG
						} else if saveHoverSig.Get() {
							tint = qn.ActionIconHoverFG
						}
						icons.DrawStroke(saveIcon, theme.QuickActionIconSize, tint)
					})
				})

				closeHoverSig := ui.NewSignal(false)
				closeBtn := ui.ButtonBase().Key("quick-close").Style(
					style.Width(theme.HeightChrome),
					style.Height(theme.HeightChrome),
					style.NoShrink(true),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(theme.RadiusSM),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(qn.ActionIconHoverBG)),
				).KeepFocus().Label(theme.Tr("关闭", "Close"))
				closeBtn.OnHover(func(in bool) { closeHoverSig.Set(in) })
				internalui.RichTooltip(closeBtn, internalui.TooltipSpec{
					Placement: internalui.TooltipBelow,
					Rows: []internalui.TooltipRow{{
						Trigger:  theme.Tr("收起小窗", "Hide Quick Note"),
						Shortcut: "Esc",
					}},
				})
				internalui.TactileButton(closeBtn, false, false, false)
				internalui.TrackClick(closeBtn, "quick-close", false)
				closeBtn.OnClick(func() {
					q.Hide()
				})
				closeBtn.Children(func() {
					ui.Dynamic(func() {
						tint := qn.ActionIconFG
						if closeHoverSig.Get() {
							tint = qn.ActionIconHoverFG
						}
						icons.DrawStroke(icons.Close, theme.QuickCloseIconSize, tint)
					})
				})
			})
		})

		// Minimal full-featured Block Markdown editor per slot.
		ui.DynamicOn(activeSlotSig.Get, func(curSlot int) {
			q.mu.Lock()
			if curSlot >= 0 && curSlot < quickSlotCount {
				q.ensureSlotFileLocked(curSlot)
			}
			var curSess *editor.Session
			if curSlot >= 0 && curSlot < quickSlotCount {
				curSess = q.sessions[curSlot]
			}
			q.mu.Unlock()
			if curSess != nil {
				curSess.SetMinCanvasHeight(max(editorH, 0))
			}
			editorBox := ui.Box().Key(fmt.Sprintf("quick-editor-slot-%d", curSlot)).
				Style(style.Grow(1), style.Width(style.Fill), style.Overflow(style.Clip))
			editorBox.Children(func() {
				if curSess != nil {
					curSess.Render(editorW, false)
				}
			})
		})
	})

	q.scheduleSyncActiveSlot()

	if notice != "" {
		dotCol := pal.Warning
		if savedFlash {
			dotCol = qn.NoticeDot
		}
		noticeRow := ui.Row().Key("quick-notice").Style(
			style.Position(style.Absolute),
			style.Right(theme.QuickNoticeInset),
			style.Bottom(theme.QuickNoticeInset),
			style.Height(theme.QuickNoticeHeight),
			style.MaxWidth(min(360, max(winW-2*theme.QuickNoticeInset, 1))),
			style.Padding(0, theme.Space10, 0, theme.Space10),
			style.Gap(theme.Space6),
			style.Align(style.Center),
			style.Radius(theme.RadiusPill),
			style.Background(qn.NoticeBG),
			style.BorderWidth(theme.QuickPaperBorderWidth),
			style.BorderColor(qn.NoticeBorder),
			internalui.TooltipFadeTransition(),
		)
		internalui.Elevate(noticeRow, theme.ElevationPopover)
		noticeRow.Children(func() {
			ui.Box().Key("quick-notice-dot").Style(
				style.Width(theme.QuickNoticeDotSize),
				style.Height(theme.QuickNoticeDotSize),
				style.NoShrink(true),
				style.Radius(theme.RadiusPill),
				style.Background(dotCol),
			)
			ui.Text(notice).Style(
				style.FontSize(theme.FontSmall),
				style.FontWeight(style.Weight(theme.WeightControl)),
				style.TextColor(qn.NoticeText),
				style.MinWidth(0),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
		})
		internalui.ApplyUIFontFeatures(noticeRow)
	}
}

const quickSyncDebounce = 300 * time.Millisecond

func (q *QuickNoteController) scheduleSyncActiveSlot() {
	q.mu.Lock()
	slot := q.activeSlot
	sess := q.sessions[slot]
	if sess == nil || !sess.Dirty() {
		q.mu.Unlock()
		return
	}
	if q.win == nil {
		q.syncSessionToDiskLocked(slot)
		q.mu.Unlock()
		return
	}
	if q.syncTimer != nil {
		q.syncTimer.Reset(quickSyncDebounce)
		q.mu.Unlock()
		return
	}
	q.syncTimer = time.AfterFunc(quickSyncDebounce, func() {
		mygo.RunOnMain(func() {
			q.syncActiveSlotAsync()
		})
	})
	q.mu.Unlock()
}

func (q *QuickNoteController) syncActiveSlotAsync() {
	q.mu.Lock()
	if q.syncTimer != nil {
		q.syncTimer.Stop()
		q.syncTimer = nil
	}
	slot := q.activeSlot
	sess := q.sessions[slot]
	if sess == nil || !sess.Dirty() {
		q.mu.Unlock()
		return
	}
	q.enqueueSlotSaveLocked(slot)
	q.mu.Unlock()
}

func (q *QuickNoteController) writeSlotFileAsync(slot int, path, content string, seq uint64) error {
	q.diskMu.Lock()
	defer q.diskMu.Unlock()
	if q.writeSeq[slot].Load() != seq {
		return nil
	}
	_, err := files.WriteNoteAtomic(path, content)
	return err
}

func (q *QuickNoteController) syncActiveSlotIfDirty() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.syncTimer != nil {
		q.syncTimer.Stop()
		q.syncTimer = nil
	}
	slot := q.activeSlot
	if sess := q.sessions[slot]; sess != nil && sess.Dirty() {
		q.enqueueSlotSaveLocked(slot)
	}
}
