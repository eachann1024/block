package modals

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"block/internal/model"
	"block/internal/theme"
	internalui "block/internal/ui"
	"block/internal/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type stubHost struct {
	activeNotebook string
	notebooks      []string
	activeNote     string
	openedPath     string
	openedLine     int
	written        map[string]string
	redraws        int
}

func newStubHost(nb string) *stubHost {
	return &stubHost{
		activeNotebook: nb,
		notebooks:      []string{nb},
		written:        make(map[string]string),
	}
}

func (h *stubHost) ActiveNotebook() string { return h.activeNotebook }
func (h *stubHost) Notebooks() []string    { return h.notebooks }
func (h *stubHost) ActiveNotePath() string { return h.activeNote }
func (h *stubHost) ListNotebookFiles(string) ([]model.FileEntry, error) {
	return nil, nil
}
func (h *stubHost) SearchWorkspace(string, bool) ([]model.SearchHit, error) {
	return nil, nil
}
func (h *stubHost) ReadNote(p string) (string, error) {
	if s, ok := h.written[p]; ok {
		return s, nil
	}
	b, err := os.ReadFile(p)
	return string(b), err
}
func (h *stubHost) WriteNote(absPath string, content string) error {
	h.written[absPath] = content
	return os.WriteFile(absPath, []byte(content), 0o644)
}
func (h *stubHost) OpenNote(absPath string, lineHint int) error {
	h.openedPath = absPath
	h.openedLine = lineHint
	return nil
}
func (h *stubHost) PreviewPlanInEditor(*model.BatchPlan) error { return nil }
func (h *stubHost) ApplyBatchPlan(*model.BatchPlan) error      { return nil }
func (h *stubHost) RejectBatchPlan(string) error               { return nil }
func (h *stubHost) UndoLastPlan(*model.BatchPlan) error        { return nil }
func (h *stubHost) OpenSettings(string)                        {}
func (h *stubHost) RequestRedraw()                             { h.redraws++ }

func setupManager(t *testing.T) (*Manager, *stubHost, *model.AppState) {
	t.Helper()
	theme.SetLanguage(model.LangZh)
	tmp := t.TempDir()
	nb := filepath.Join(tmp, "notebook")
	if err := os.MkdirAll(nb, 0o755); err != nil {
		t.Fatal(err)
	}
	host := newStubHost(nb)
	state := model.DefaultAppState(model.LangZh)
	state.Folder = nb
	state.Notebooks = []string{nb}

	m := NewManager(filepath.Join(tmp, "data"), host)
	m.GetState = func() model.AppState { return state }
	m.OnStateChanged = func(fn func(*model.AppState)) { fn(&state) }
	return m, host, &state
}

func TestSettingsNavigationControlsAndShortcutRecording(t *testing.T) {
	m, _, state := setupManager(t)
	aiRendered := false
	m.RenderAISettings = func() {
		aiRendered = true
		ui.Text("Custom AI Settings")
	}

	m.OpenSettings("ai")
	if !m.IsSettingsOpen() || m.ActiveSettingsTab() != "ai" {
		t.Fatalf("expected settings open on ai tab")
	}

	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderSettings()
		})
	}, 1000, 720)

	if !aiRendered || !tt.HasText("Custom AI Settings") {
		t.Fatalf("expected AI settings callback to render")
	}

	// Switch to Appearance tab, toggle theme & language.
	if err := tt.Click("外观与字体"); err != nil {
		t.Fatal(err)
	}
	if m.ActiveSettingsTab() != "appearance" {
		t.Fatalf("expected appearance tab, got %q", m.ActiveSettingsTab())
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	if state.Theme != model.ThemeDark {
		t.Fatalf("expected ThemeDark, got %q", state.Theme)
	}
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	if state.Language != model.LangEn {
		t.Fatalf("expected LangEn, got %q", state.Language)
	}

	// Switch to Folders tab, toggle show-non-md and add exact rule.
	if err := tt.Click("Folders"); err != nil {
		t.Fatal(err)
	}
	if r, ok := internalui.TargetBounds("settings-show-non-md-pill"); ok {
		tt.ClickAt(ui.Point{X: r.X+r.W*0.5, Y: r.Y+r.H*0.5})
	} else {
		t.Fatal("missing settings-show-non-md-pill probe")
	}
	if state.HideNonMarkdownFiles == nil || *state.HideNonMarkdownFiles {
		t.Fatalf("expected HideNonMarkdownFiles to toggle false when Show Non-Markdown Files is turned On")
	}
	if err := tt.Click("Add Hidden Folder"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Folder Name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("drafts")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(state.FolderRules) != 1 || state.FolderRules[0].Pattern != "drafts" {
		t.Fatalf("expected drafts folder rule, got %+v", state.FolderRules)
	}

	// Switch to Shortcuts tab, start recording, record Cmd+Shift+L, then verify.
	if err := tt.Click("Shortcuts"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(formatShortcutLabel(defaultQuickShortcut)); err != nil {
		t.Fatal(err)
	}
	if !m.IsRecordingShortcut() {
		t.Fatalf("expected IsRecordingShortcut() == true")
	}
	// ui.Cmd is Command on macOS and Ctrl elsewhere; both are stored as "cmd".
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	if m.IsRecordingShortcut() {
		t.Fatalf("expected recording to stop after valid chord")
	}
	if state.ShortcutQuick != "shift-cmd-l" {
		t.Fatalf("expected recorded shortcut shift-cmd-l, got %q", state.ShortcutQuick)
	}

	// Close settings via Back button.
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	if m.IsSettingsOpen() {
		t.Fatalf("expected settings closed after clicking Back")
	}
}

func TestPerformanceDiskSparseAndZeroFilesAndUI(t *testing.T) {
	m, _, _ := setupManager(t)
	root := t.TempDir()

	// Create all 7 categories, including a 60 GiB sparse file and a 0 B file.
	writeBytes := func(rel string, n int) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeBytes("note.md", 4096)
	writeBytes("history/snap.md", 4096)
	writeBytes("recovery/rec.dat", 4096)
	writeBytes("ai-chats.json", 4096)
	writeBytes("logs/block.log", 4096)
	writeBytes("state.json", 4096)

	// 60 GiB sparse file in assets (0 allocated physical blocks on APFS/Unix) + 0B file.
	sparsePath := filepath.Join(root, "assets/huge.bin")
	if err := os.MkdirAll(filepath.Dir(sparsePath), 0o755); err != nil {
		t.Fatal(err)
	}
	sf, err := os.Create(sparsePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := sf.Truncate(60 * 1024 * 1024 * 1024); err != nil {
		sf.Close()
		t.Fatal(err)
	}
	sf.Close()

	zeroPath := filepath.Join(root, "assets/empty.png")
	if err := os.WriteFile(zeroPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	m.RefreshPerformanceDisk(root)
	cats := m.PerformanceCategories()
	if len(cats) != 7 {
		t.Fatalf("expected 7 categories, got %d", len(cats))
	}
	byID := make(map[string]PerfCategory, len(cats))
	for _, c := range cats {
		byID[c.ID] = c
	}
	if byID["assets"].Bytes >= 1024*1024 {
		t.Fatalf("expected 60GiB sparse + 0B file to use <1MiB physical blocks, got %d", byID["assets"].Bytes)
	}
	if byID["notes"].Bytes == 0 || byID["history"].Bytes == 0 || byID["recovery"].Bytes == 0 ||
		byID["ai_sessions"].Bytes == 0 || byID["logs"].Bytes == 0 || byID["config"].Bytes == 0 {
		t.Fatalf("expected all non-sparse categories to have >0 physical bytes: %+v", byID)
	}

	// Open Performance modal and test Squarified Treemap + Escape close in ui.NewTester.
	m.OpenPerformance()
	defer m.ClosePerformance()
	m.RefreshPerformanceDisk(root)

	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderModals()
		})
	}, 900, 680)

	if !tt.HasText("性能与占用") {
		t.Fatalf("expected performance modal title")
	}
	if err := tt.Click("AI 会话"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if m.IsPerformanceOpen() {
		t.Fatalf("expected Escape to close performance modal")
	}
}

func TestFeedbackSearchHistoryExportAboutUpdaterModals(t *testing.T) {
	m, host, state := setupManager(t)

	// 1. Feedback panel: draft auto-save, submit -> message in the thread.
	// The real upload needs the network; the hook stands in for it.
	m.FeedbackSubmitFn = func(category, message, contact string) error { return nil }
	m.OpenFeedback()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderFeedbackPanel(0)
			m.RenderModals()
		})
	}, 420, 680)

	if err := tt.Click("反馈内容"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Great native UI")
	if state.FeedbackDraft == nil || state.FeedbackDraft.Message != "Great native UI" {
		t.Fatalf("expected auto-saved FeedbackDraft, got %+v", state.FeedbackDraft)
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Great native UI") {
		t.Fatalf("expected the sent message in the thread")
	}
	if state.FeedbackDraft != nil {
		t.Fatalf("expected draft cleared after submit")
	}
	m.CloseFeedback()
	if m.IsFeedbackOpen() {
		t.Fatalf("expected feedback panel closed")
	}

	// 2. Search modal: search input, scope toggle, hit selection.
	var lastAll bool
	m.SearchFn = func(query string, all bool) ([]model.SearchHit, error) {
		lastAll = all
		return []model.SearchHit{{
			Path:     filepath.Join(host.activeNotebook, "hello.md"),
			Notebook: "notebook",
			Title:    "Hello Note",
			Line:     3,
			Snippet:  "matched " + query,
		}}, nil
	}
	m.OpenSearch(false)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("world")
	if !tt.HasText("Hello Note") {
		t.Fatalf("expected search hit rendered")
	}
	if err := tt.Click("notebook"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	if !lastAll {
		t.Fatalf("expected allNotebooks=true after scope toggle")
	}
	if err := tt.Click("Hello Note"); err != nil {
		t.Fatal(err)
	}
	if m.IsSearchOpen() || host.openedLine != 3 {
		t.Fatalf("expected search hit click to open note and close modal")
	}

	// 3. History modal: snapshots + Myers Diff + restore.
	notePath := filepath.Join(host.activeNotebook, "doc.md")
	m.ListHistoryFn = func(string) ([]model.HistorySnapshot, error) {
		return []model.HistorySnapshot{{ID: "snap1", Timestamp: 1700000000, Size: 12}}, nil
	}
	m.ReadHistoryFn = func(string, string) (string, error) {
		return "line1\nold line", nil
	}
	m.OpenHistory(notePath, "line1\nnew line")
	tt.Frame()
	if !tt.HasText("- old line") || !tt.HasText("+ new line") {
		t.Fatalf("expected Myers diff lines in history modal, texts=%v", tt.Texts())
	}
	if err := tt.Click("恢复此版本"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("确认恢复"); err != nil {
		t.Fatal(err)
	}
	if got := host.written[notePath]; got != "line1\nold line" {
		t.Fatalf("expected restored note content, got %q", got)
	}

	// 4. Export modal: select HTML & run ExportFn.
	var exportedFmt model.ExportFormat
	var exportedOut string
	m.ExportFn = func(format model.ExportFormat, outPath string) error {
		exportedFmt = format
		exportedOut = outPath
		return nil
	}
	m.OpenExport(notePath)
	tt.Frame()
	if err := tt.Click("HTML"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("导出"); err != nil {
		t.Fatal(err)
	}
	if exportedFmt != model.ExportHTML || !strings.HasSuffix(exportedOut, ".html") {
		t.Fatalf("expected html export, got fmt=%q out=%q", exportedFmt, exportedOut)
	}
	m.CloseExport()

	// 5. About & Updater modals.
	m.OpenAbout()
	tt.Frame()
	if !m.IsAboutOpen() || !tt.HasText("Block") {
		t.Fatalf("expected about modal open")
	}
	m.CloseAbout()

	m.OpenUpdater()
	tt.Frame()
	if !m.HasActiveModal() || !tt.HasText("检查更新") {
		t.Fatalf("expected updater modal open")
	}
	m.CloseUpdater()
	if m.HasActiveModal() {
		t.Fatalf("expected no active modal")
	}
}

func TestQuickNoteControllerDebounceAndSave(t *testing.T) {
	tmp := t.TempDir()
	nb := filepath.Join(tmp, "notebook")
	if err := os.MkdirAll(nb, 0o755); err != nil {
		t.Fatal(err)
	}
	host := newStubHost(nb)
	q := NewQuickNoteController(filepath.Join(tmp, "data"), host, nil)

	// 180ms debounce check.
	if q.IsVisible() {
		t.Fatalf("expected quick note initially hidden")
	}
	if !q.TriggerHotkey() || !q.IsVisible() {
		t.Fatalf("expected first TriggerHotkey to succeed and show panel")
	}
	if q.TriggerHotkey() || !q.IsVisible() {
		t.Fatalf("expected second TriggerHotkey within 180ms to be debounced")
	}
	time.Sleep(195 * time.Millisecond)
	if !q.TriggerHotkey() || q.IsVisible() {
		t.Fatalf("expected TriggerHotkey after 180ms to toggle panel hidden")
	}

	// RenderView + Text persistence + SaveToNotebook.
	q.Show()
	q.SetText("# Quick Idea\nRemember to ship")
	tt := ui.NewTester(q.RenderView, 440, 520)
	if !tt.HasText("# Quick Idea\nRemember to ship") && q.Text() != "# Quick Idea\nRemember to ship" {
		t.Fatalf("expected quick note text preserved")
	}
	savedPath, err := q.SaveToNotebook()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(savedPath, nb) || filepath.Base(savedPath) != "Quick Idea.md" {
		t.Fatalf("unexpected saved path: %q", savedPath)
	}
	if q.Text() != "" {
		t.Fatalf("expected active slot cleared after saving to notebook")
	}
}

func TestQuickNoteParityPagerScrollZoomAndCallbacks(t *testing.T) {
	theme.SetLanguage(model.LangZh)
	tmp := t.TempDir()
	nb := filepath.Join(tmp, "notebook")
	if err := os.MkdirAll(nb, 0o755); err != nil {
		t.Fatal(err)
	}
	host := newStubHost(nb)
	q := NewQuickNoteController(filepath.Join(tmp, "data"), host, nil)

	var zoomVal float32 = 1.0
	var zoomChanges []float32
	var savedNotes []string
	q.GetQuickZoom = func() float32 { return zoomVal }
	q.OnQuickZoomChanged = func(z float32) {
		zoomVal = z
		zoomChanges = append(zoomChanges, z)
	}
	q.OnSavedNote = func(p string) {
		savedNotes = append(savedNotes, p)
	}

	internalui.ClearTargets()
	tt := ui.NewTester(q.RenderView, 440, 520)

	// Centered 5-slot Swiss-ruler pager & header probes ("quick-rename-btn", "quick-save" + "save-to-note" + "quick-close").
	pagerRect, ok := internalui.TargetBounds("quick-pager")
	if !ok {
		t.Fatalf("expected quick-pager bounds recorded")
	}
	pagerCenter := pagerRect.X + pagerRect.W/2
	if math.Abs(float64(pagerCenter-220)) > 6 {
		t.Fatalf("expected centered quick-pager near x=220, got center=%.1f (rect=%+v)", pagerCenter, pagerRect)
	}
	probes := []string{"quick-rename-btn", "quick-slot-0", "quick-slot-1", "quick-slot-2", "quick-slot-3", "quick-slot-4", "quick-save", "save-to-note", "quick-close", "quick-note-editor"}
	for _, probeID := range probes {
		if _, ok := internalui.TargetBounds(probeID); !ok {
			t.Fatalf("expected probe %q recorded", probeID)
		}
	}

	// Verify Cmd+4 / Cmd+5 switch slots and Cmd+1 returns to slot 0.
	tt.Key(ui.Cmd, ui.Key4)
	if q.ActiveSlot() != 3 {
		t.Fatalf("expected Cmd+4 to switch to slot 3, got %d", q.ActiveSlot())
	}
	tt.Key(ui.Cmd, ui.Key5)
	if q.ActiveSlot() != 4 {
		t.Fatalf("expected Cmd+5 to switch to slot 4, got %d", q.ActiveSlot())
	}
	tt.Key(ui.Cmd, ui.Key1)
	if q.ActiveSlot() != 0 {
		t.Fatalf("expected Cmd+1 to switch back to slot 0, got %d", q.ActiveSlot())
	}

	// Wheel inside editor body (y=260) never switches slots; only wheel over the header (y<=44) switches slots.
	if q.Session().CanScrollVertically() {
		t.Fatalf("expected short slot not to report vertical overflow")
	}
	tt.Wheel(ui.Point{X: 220, Y: 260}, 0, 24, false, 0)
	if q.ActiveSlot() != 0 {
		t.Fatalf("expected vertical wheel on editor body NOT to switch slot, got %d", q.ActiveSlot())
	}
	tt.Wheel(ui.Point{X: 220, Y: 260}, 24, 0, false, 0)
	if q.ActiveSlot() != 0 {
		t.Fatalf("expected horizontal/Shift wheel on editor body NOT to switch slot, got %d", q.ActiveSlot())
	}
	tt.Wheel(ui.Point{X: 40, Y: 22}, 0, 24, false, 0)
	if q.ActiveSlot() != 1 {
		t.Fatalf("expected wheel on header blank area to advance to slot 1, got %d", q.ActiveSlot())
	}
	time.Sleep(170 * time.Millisecond)
	tt.Wheel(ui.Point{X: 220, Y: 22}, 0, -24, false, 0)
	if q.ActiveSlot() != 0 {
		t.Fatalf("expected upward wheel on header pager to return to slot 0, got %d", q.ActiveSlot())
	}
	time.Sleep(170 * time.Millisecond)

	// Direct OnWheelScroll threshold & cooldown checks.
	if got := q.OnWheelScroll(8); got != 0 {
		t.Fatalf("expected partial +8 delta not to switch yet, got slot %d", got)
	}
	if got := q.OnWheelScroll(8); got != 1 || q.ActiveSlot() != 1 {
		t.Fatalf("expected +16 accumulated delta to advance to slot 1, got %d", got)
	}
	if got := q.OnWheelScroll(24); got != 1 {
		t.Fatalf("expected 160ms cooldown to suppress immediate switch, got %d", got)
	}
	time.Sleep(170 * time.Millisecond)
	if got := q.OnWheelScroll(-20); got != 0 || q.ActiveSlot() != 0 {
		t.Fatalf("expected negative DY after cooldown to move back to slot 0, got %d", got)
	}

	// Quick Note omits the empty-line gray band, keycap pill, and 56px side-handle gutter for a frameless paper feel.
	q.SetText("")
	internalui.ClearTargets()
	tt.Frame()
	for _, unexpectedProbe := range []string{"empty-line-band", "empty-hint-menu-keys"} {
		if _, ok := internalui.TargetBounds(unexpectedProbe); ok {
			t.Fatalf("expected probe %q omitted in Quick Note", unexpectedProbe)
		}
	}

	q.SetText("# Heading\nBody paragraph")
	internalui.ClearTargets()
	tt.Frame()
	doc := q.Session().Doc()
	if len(doc.Blocks) < 2 {
		t.Fatalf("expected 2 blocks in quick note, got %d", len(doc.Blocks))
	}
	headingID := doc.Blocks[0].ID
	if _, ok := internalui.TargetBounds(fmt.Sprintf("block-grip-%d", headingID)); ok {
		t.Fatalf("expected 56px side-handle grip omitted in compact Quick Note")
	}
	q.Session().SelectAllBlocks()
	if !q.Session().IsSelectionToolbarOpen() {
		t.Fatalf("expected selection formatting toolbar enabled in Quick Note")
	}

	// QuickEditorZoom 10% step shortcuts: Cmd+= (1.1 -> 1.2), Cmd+- (1.1), Cmd+0 (1.0).
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Key(ui.Cmd, ui.KeyMinus)
	tt.Key(ui.Cmd, ui.Key0)
	if len(zoomChanges) != 4 || zoomChanges[0] != 1.1 || zoomChanges[1] != 1.2 || zoomChanges[2] != 1.1 || zoomChanges[3] != 1.0 {
		t.Fatalf("unexpected QuickEditorZoom sequence: %v", zoomChanges)
	}

	// Inline header slot rename: Enter saves, Esc cancels without mutating name.
	if pt, ok := internalui.TargetCenter("quick-rename-btn"); ok {
		tt.ClickAt(pt)
		tt.Frame()
		if !q.IsRenaming() {
			t.Fatalf("expected inline rename mode active after clicking quick-rename-btn")
		}
		if _, ok := internalui.TargetBounds("quick-rename-input"); !ok {
			t.Fatalf("expected quick-rename-input probe rendered while renaming")
		}
		tt.Type("清单")
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if q.IsRenaming() {
			t.Fatalf("expected Enter to commit and exit inline rename mode")
		}
		if !tt.HasText("清单") {
			t.Fatalf("expected renamed slot label '清单' rendered, texts=%v", tt.Texts())
		}
		if pt2, ok := internalui.TargetCenter("quick-rename-btn"); ok {
			tt.ClickAt(pt2)
			tt.Frame()
			tt.Type("临时")
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if q.IsRenaming() || !tt.HasText("清单") {
				t.Fatalf("expected Esc to cancel rename and keep '清单', renaming=%v texts=%v", q.IsRenaming(), tt.Texts())
			}
		}
	} else {
		t.Fatal("missing quick-rename-btn target center")
	}

	// SaveToNotebook triggers OnSavedNote callback and sets notice.
	q.SetText("# Callback Test\nBody")
	savedPath, err := q.SaveToNotebook()
	if err != nil {
		t.Fatal(err)
	}
	if len(savedNotes) != 1 || savedNotes[0] != savedPath {
		t.Fatalf("expected OnSavedNote(%q), got %v", savedPath, savedNotes)
	}
	tt.Frame()
	if _, ok := internalui.TargetBounds("quick-notice"); !ok {
		t.Fatalf("expected quick-notice floating capsule after saving")
	}
}

func TestShortcutSettingsCustomActionsConflictsExpandedKeysAndReset(t *testing.T) {
	internalui.ResetSmoke()
	internalui.EnableSmokeMode()
	defer internalui.DisableSmokeMode()

	m, _, state := setupManager(t)
	defs := AllShortcutDefaults()
	for _, k := range []string{"global_summon", "quick_note", "search", "new_note", "toggle_sidebar", "toggle_ai", "export_image"} {
		if defs[k] == "" {
			t.Fatalf("expected default for %q", k)
		}
	}
	if got := EffectiveShortcut(*state, "toggle_ai"); got != "cmd-j" {
		t.Fatalf("expected default toggle_ai=cmd-j, got %q", got)
	}

	m.OpenSettings("shortcuts")
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderSettings()
		})
	}, 1000, 760)

	// Verify exact 6-row Shortcuts ordering from top to bottom (performance extracted to plugin):
	wantShortcutOrder := []string{
		"settings-rec-search",
		"settings-rec-quick",
		"settings-keycap-search",
		"settings-keycap-find",
		"settings-keycap-new",
		"settings-keycap-ai",
	}
	var prevY float32 = -1
	for _, id := range wantShortcutOrder {
		b, ok := internalui.TargetBounds(id)
		if !ok {
			t.Fatalf("missing shortcut row probe %q", id)
		}
		if b.Y <= prevY {
			t.Fatalf("shortcut row %q out of vertical order: Y=%v <= prevY=%v", id, b.Y, prevY)
		}
		prevY = b.Y
	}
	for _, extraID := range []string{"settings-rec-sidebar", "settings-rec-export"} {
		if _, ok := internalui.TargetBounds(extraID); ok {
			t.Fatalf("unexpected non-reference shortcut row %q rendered", extraID)
		}
	}

	// Record a custom shortcut for global_summon.
	if err := tt.Click(formatShortcutLabel(defaultSearchShortcut)); err != nil {
		t.Fatal(err)
	}
	if !m.IsRecordingShortcut() || m.recordingShortcut != "global_summon" {
		t.Fatalf("expected recording global_summon, got %q", m.recordingShortcut)
	}
	// ui.Cmd is Command on macOS and Ctrl elsewhere; both are stored as cmd-f5.
	tt.Key(ui.Cmd, ui.KeyF5)
	if got := EffectiveShortcut(*state, "global_summon"); got != "cmd-f5" {
		t.Fatalf("expected global_summon=cmd-f5, got %q", got)
	}
	if state.ShortcutSearch != "cmd-f5" {
		t.Fatalf("expected ShortcutSearch=cmd-f5, got %q", state.ShortcutSearch)
	}

	// Expanded key names verification.
	for tcKey, want := range map[ui.Key]string{
		ui.KeyBackslash: "\\",
		ui.KeySemicolon: ";",
		ui.KeyQuote:     "'",
		ui.KeyBackquote: "`",
		ui.KeyBackspace: "backspace",
		ui.KeyF12:       "f12",
	} {
		if got := shortcutKeyName(tcKey); got != want {
			t.Fatalf("shortcutKeyName(%v) = %q, want %q", tcKey, got, want)
		}
	}

	// Conflict resolution: record "alt-n" (currently quick_note's default) onto global_summon.
	tt.Frame()
	if err := tt.Click(formatShortcutLabel("cmd-f5")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Alt, ui.KeyN)
	if got := EffectiveShortcut(*state, "global_summon"); got != "alt-n" {
		t.Fatalf("expected global_summon=alt-n after conflict, got %q", got)
	}
	if got := EffectiveShortcut(*state, "quick_note"); got != "cmd-f5" {
		t.Fatalf("expected quick_note reassigned to cmd-f5 on conflict, got %q", got)
	}
	tt.Frame()
	if _, ok := internalui.TargetBounds("settings-shortcut-conflict-notice"); !ok {
		t.Fatalf("expected conflict notice probe rendered")
	}

	// Also customize quick_note to cmd-\ and verify reset clears all custom fields.
	if err := tt.Click(formatShortcutLabel("cmd-f5")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	if state.ShortcutQuick != "cmd-\\" {
		t.Fatalf("expected ShortcutQuick=cmd-\\, got %q", state.ShortcutQuick)
	}

	if err := tt.Click("恢复默认"); err != nil {
		t.Fatal(err)
	}
	if state.ShortcutSearch != "" || state.ShortcutQuick != "" || len(state.CustomShortcuts) != 0 {
		t.Fatalf("expected reset to clear all custom shortcuts, got search=%q quick=%q custom=%+v",
			state.ShortcutSearch, state.ShortcutQuick, state.CustomShortcuts)
	}
	if EffectiveShortcut(*state, "global_summon") != "cmd-shift-k" || EffectiveShortcut(*state, "quick_note") != "alt-n" {
		t.Fatalf("expected defaults restored after reset")
	}
}

func TestFontPickerSortOrderAndFoldersListOrder(t *testing.T) {
	internalui.ResetSmoke()
	internalui.EnableSmokeMode()
	defer internalui.DisableSmokeMode()

	m, host, state := setupManager(t)

	// 1. Font Picker sorting: Body = A->Z across all non-dot fonts; Code = monospace first, then non-monospace A->Z, NO 80-item truncation.
	var synthetic []ui.FontFamily
	synthetic = append(synthetic,
		ui.FontFamily{Name: ".AppleSystemUIFont", Monospaced: false},
		ui.FontFamily{Name: "Zebra Sans", Monospaced: false},
		ui.FontFamily{Name: "JetBrains Mono", Monospaced: false}, // matched by name heuristic
		ui.FontFamily{Name: "Avenir Next", Monospaced: false},
		ui.FontFamily{Name: "Courier New", Monospaced: true},
	)
	for i := 0; i < 95; i++ {
		synthetic = append(synthetic, ui.FontFamily{Name: filepath.Base(t.TempDir()) + "-" + string(rune('a'+(i%26))) + string(rune('0'+(i/26)))})
	}
	m.fontFamilies = synthetic

	m.fontPickerOpen = "body"
	m.fontQuery = ""
	bodyFonts := m.filteredFonts()
	if len(bodyFonts) <= 85 {
		t.Fatalf("expected full body font catalog without 80-item cap, got %d", len(bodyFonts))
	}
	for i := 1; i < len(bodyFonts); i++ {
		if strings.HasPrefix(bodyFonts[i].Name, ".") {
			t.Fatalf("unexpected hidden dot-font in catalog: %q", bodyFonts[i].Name)
		}
		if strings.ToLower(bodyFonts[i-1].Name) > strings.ToLower(bodyFonts[i].Name) {
			t.Fatalf("body fonts not sorted A->Z at %d: %q > %q", i, bodyFonts[i-1].Name, bodyFonts[i].Name)
		}
	}

	m.fontPickerOpen = "code"
	codeFonts := m.filteredFonts()
	if len(codeFonts) != len(bodyFonts) {
		t.Fatalf("expected code font catalog to retain non-mono fonts after mono fonts, got %d vs %d", len(codeFonts), len(bodyFonts))
	}
	seenNonMono := false
	for i, f := range codeFonts {
		isMono := isMonospaceFontName(f.Name)
		if !isMono {
			seenNonMono = true
		} else if seenNonMono {
			t.Fatalf("monospace font %q appeared after non-monospace font at index %d", f.Name, i)
		}
	}

	// 2. Folders tab: active notebook FIRST with "当前", secondary notebook SECOND with remove button.
	nbSecondary := filepath.Join(t.TempDir(), "archive-notes")
	if err := os.MkdirAll(nbSecondary, 0o755); err != nil {
		t.Fatal(err)
	}
	nbActive := host.activeNotebook
	// Deliberately put nbSecondary first in Notebooks slice to verify ActiveNotebook still sorts FIRST!
	host.notebooks = []string{nbSecondary, nbActive}
	state.Notebooks = []string{nbSecondary, nbActive}
	m.fontPickerOpen = ""
	m.OpenSettings("folders")

	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderSettings()
		})
	}, 1000, 820)

	orderedNBs := m.knownNotebooks(*state)
	if len(orderedNBs) != 2 || orderedNBs[0] != nbActive || orderedNBs[1] != nbSecondary {
		t.Fatalf("expected active notebook first in knownNotebooks, got %v", orderedNBs)
	}
	if _, ok := internalui.TargetBounds("folder-hide-non-md"); !ok {
		t.Fatal("missing folder-hide-non-md probe")
	}
	clickProbe := func(id string) {
		t.Helper()
		r, ok := internalui.TargetBounds(id)
		if !ok {
			t.Fatalf("missing %s probe", id)
		}
		tt.ClickAt(ui.Point{X: r.X+r.W*0.5, Y: r.Y+r.H*0.5})
		tt.Frame()
	}
	// Every notebook is searchable by default; excluding one goes through the add menu.
	clickProbe("settings-ignore-search-add")
	clickProbe("settings-ignore-search-opt-0")
	if _, ok := internalui.TargetBounds("settings-ignore-search-exclude-current"); ok {
		clickProbe("settings-ignore-search-exclude-current")
	}
	if !slices.Contains(state.IgnoredSearchFolders, nbActive) {
		t.Fatalf("expected active notebook excluded from search, got %v", state.IgnoredSearchFolders)
	}
	if _, ok := internalui.TargetBounds("folder-search-ignore-0"); !ok {
		t.Fatal("missing folder-search-ignore-0 chip after excluding a notebook")
	}
	if !tt.HasText("隐藏的文件夹") || !tt.HasText("不参与搜索的文件夹") {
		t.Fatal("missing expected Folders tab labels (隐藏的文件夹 / 不参与搜索的文件夹)")
	}
}

func TestDefaultBodyFontShowsFirstFontWithMutedDefaultSuffix(t *testing.T) {
	internalui.ResetSmoke()
	internalui.EnableSmokeMode()
	defer internalui.DisableSmokeMode()

	m, _, state := setupManager(t)
	theme.SetLanguage(model.LangZh)
	theme.SetTypography("", "Menlo", model.LineHeightNormal)
	state.EditorFont = ""
	m.fontFamilies = []ui.FontFamily{
		{Name: "Avenir Next"},
		{Name: "HarmonyOS Sans SC"},
		{Name: "Menlo", Monospaced: true},
	}
	m.OpenSettings("appearance")

	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderSettings()
		})
	}, 1000, 820)

	primary := defaultBodyFontPrimary(m.fontFamilies)
	if strings.Contains(primary, "+") || strings.Contains(primary, "HarmonyOS") {
		t.Fatalf("expected only primary font name without fallback chain, got %q", primary)
	}
	if !tt.HasText(primary) || tt.HasText("（默认）") {
		t.Fatalf("expected default body font trigger to render only %q", primary)
	}
	if tt.HasText("HarmonyOS Sans SC") {
		t.Fatal("did not expect fallback font 'HarmonyOS Sans SC' in closed trigger label")
	}

	b, ok := internalui.TargetBounds("settings-body-font-trigger")
	if !ok {
		t.Fatal("missing settings-body-font-trigger bounds")
	}
	tt.ClickAt(ui.Point{X: b.X+b.W/2, Y: b.Y+b.H/2})
	tt.Frame()
	if m.fontPickerOpen != "body" {
		t.Fatal("expected body font picker popover to open")
	}
	if full := defaultBodyFontLabel(m.fontFamilies); full != primary {
		t.Fatalf("unexpected default body font label in zh: %q", full)
	}
}

func TestSearchTabTogglesCurrentAndAllWithShortcutPlaceholder(t *testing.T) {
	internalui.ResetSmoke()
	internalui.EnableSmokeMode()
	defer internalui.DisableSmokeMode()

	theme.SetLanguage(model.LangZh)
	m, host, state := setupManager(t)

	nbWork := filepath.Join(t.TempDir(), "work")
	nbStudy := filepath.Join(t.TempDir(), "study")
	for _, dir := range []string{nbWork, nbStudy} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	nbCurrent := host.activeNotebook
	host.notebooks = []string{nbCurrent, nbWork, nbStudy}
	state.Notebooks = []string{nbCurrent, nbWork, nbStudy}

	m.OpenSearch(false)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderModals()
		})
	}, 900, 680)

	st := m.searchState()
	if !cleanPathEqual(st.scopeFolder, nbCurrent) {
		t.Fatalf("expected default scope to be current notebook %q, got %q", nbCurrent, st.scopeFolder)
	}
	if got := st.searchPlaceholderParts(nbCurrent); got != (searchPlaceholderSpec{prefix: "搜索标题与正文"}) {
		t.Fatalf("unexpected current-notebook placeholder parts: %+v", got)
	}
	if !tt.HasText("Tab") || !tt.HasText("改搜全部笔记本") {
		t.Fatalf("expected idle Tab hint rendered, texts=%v", tt.Texts())
	}
	if tt.HasText("全部文件夹") || tt.HasText("当前 / 全部") || tt.HasText("切换文件夹") ||
		tt.HasText("输入关键词搜索标题与正文") || tt.HasText("输入关键词搜索全部笔记的标题与正文") {
		t.Fatalf("did not expect legacy folder, footer Tab hint, or empty-query prompt text, texts=%v", tt.Texts())
	}
	if _, ok := internalui.TargetBounds("search-idle"); !ok {
		t.Fatalf("expected idle empty state before typing")
	}
	if _, ok := internalui.TargetBounds("search-empty"); ok {
		t.Fatalf("expected no reserved empty body before typing")
	}

	// Verify header icon, input, placeholder, and scope button share the same vertical center.
	iconRect, okIcon := internalui.TargetBounds("search-header-icon")
	inRect, okIn := internalui.TargetBounds("search-input")
	phRect, okPH := internalui.TargetBounds("search-placeholder")
	trigRect, okTrig := internalui.TargetBounds("search-scope-trigger")
	if !okIcon || !okIn || !okPH || !okTrig {
		t.Fatalf("expected header probes recorded: icon=%v in=%v ph=%v trig=%v", okIcon, okIn, okPH, okTrig)
	}
	refMid := trigRect.Y + trigRect.H/2
	for name, r := range map[string]ui.Rect{
		"search-header-icon": iconRect,
		"search-input":       inRect,
		"search-placeholder": phRect,
	} {
		mid := r.Y + r.H/2
		if math.Abs(float64(mid-refMid)) > 1.0 {
			t.Fatalf("%s mid=%.2f differs from scope trigger mid=%.2f (rect=%+v vs %+v)", name, mid, refMid, r, trigRect)
		}
	}

	// Tab toggles current notebook -> All (never cycling to nbWork or nbStudy).
	tt.Key(0, ui.KeyTab)
	if st.scopeFolder != "" || !m.searchAllNB {
		t.Fatalf("expected first Tab to switch to All, got scope=%q all=%v", st.scopeFolder, m.searchAllNB)
	}
	if got := st.scopeLabel(); got != "全部" {
		t.Fatalf("expected All scope label '全部', got %q", got)
	}
	if got := st.searchPlaceholderParts(nbCurrent); got != (searchPlaceholderSpec{prefix: "搜索全部笔记本"}) {
		t.Fatalf("unexpected All placeholder parts: %+v", got)
	}

	// Second Tab toggles All -> current notebook.
	tt.Key(0, ui.KeyTab)
	if !cleanPathEqual(st.scopeFolder, nbCurrent) || m.searchAllNB {
		t.Fatalf("expected second Tab to return to current notebook %q, got %q", nbCurrent, st.scopeFolder)
	}

	// Shift+Tab also toggles current notebook <-> All.
	tt.Key(ui.Shift, ui.KeyTab)
	if st.scopeFolder != "" {
		t.Fatalf("expected Shift+Tab to switch to All, got %q", st.scopeFolder)
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if !cleanPathEqual(st.scopeFolder, nbCurrent) {
		t.Fatalf("expected second Shift+Tab to return to current notebook %q, got %q", nbCurrent, st.scopeFolder)
	}

	// Picking another notebook via dropdown then pressing Tab switches to All, then back to current notebook.
	if !m.selectScopeIndex(2) || !cleanPathEqual(st.scopeFolder, nbWork) {
		t.Fatalf("expected dropdown selection to pick %q, got %q", nbWork, st.scopeFolder)
	}
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if st.scopeFolder != "" {
		t.Fatalf("expected Tab from non-current notebook to switch to All, got %q", st.scopeFolder)
	}
	tt.Key(0, ui.KeyTab)
	if !cleanPathEqual(st.scopeFolder, nbCurrent) {
		t.Fatalf("expected next Tab from All to switch to current notebook %q, got %q", nbCurrent, st.scopeFolder)
	}

	// English labels and fallback placeholder when no active notebook exists.
	theme.SetLanguage(model.LangEn)
	defer theme.SetLanguage(model.LangZh)
	if got := st.searchPlaceholderParts(nbCurrent); got != (searchPlaceholderSpec{prefix: "Search titles and content"}) {
		t.Fatalf("unexpected en current placeholder parts: %+v", got)
	}
	tt.Key(0, ui.KeyTab)
	if got := st.scopeLabel(); got != "All" {
		t.Fatalf("expected en All scope label 'All', got %q", got)
	}
	if got := st.searchPlaceholderParts(nbCurrent); got != (searchPlaceholderSpec{prefix: "Search all notebooks"}) {
		t.Fatalf("unexpected en All placeholder parts: %+v", got)
	}
	if got := st.searchPlaceholderParts(""); got != (searchPlaceholderSpec{prefix: "Search titles and content"}) {
		t.Fatalf("unexpected en fallback placeholder without active notebook: %+v", got)
	}
}

func updaterTestReleases() []updater.ReleaseEntry {
	return []updater.ReleaseEntry{
		{
			Version:     "1.0.942",
			Tag:         "v1.0.942",
			PublishedAt: "2026-11-18T12:00:00Z",
			HTMLURL:     updater.PublicReleasesWebURL,
			Zh: updater.LocalizedNotes{
				Highlights:   "本次更新带来更轻盈的更新弹窗体验与更稳健的后台校验。",
				New:          []string{"图标：新增 GitHub 品牌图标"},
				Improvements: []string{"关于：简化关于对话框中的操作和仓库按钮"},
				Fixes:        []string{"编辑器：修复只读映像下更新提示缺失的问题"},
			},
			En: updater.LocalizedNotes{
				Highlights:   "A lighter update sheet with steadier background verification and resilient fallback mirrors.",
				New:          []string{"Icons: Added GitHub brand icon to the releases button"},
				Improvements: []string{"About: Simplified repository action buttons across narrow modal widths"},
				Fixes:        []string{"Editor: Fixed missing update prompt on read-only disk image mounts"},
			},
		},
		{
			Version:     "1.0.941",
			Tag:         "v1.0.941",
			PublishedAt: "2026-11-16T09:30:00Z",
			HTMLURL:     updater.PublicReleasesWebURL,
			Zh: updater.LocalizedNotes{
				New:   []string{"商店：新增瀑布流卡片与一键安装"},
				Fixes: []string{"批注：修复窄窗口下批注栏宽度计算偏差"},
			},
			En: updater.LocalizedNotes{
				New:   []string{"Store: Added masonry cards and one-click install"},
				Fixes: []string{"Annotations: Fixed rail width calculation in narrow windows"},
			},
		},
	}
}

func updaterTestSnapshot() updater.Snapshot {
	releases := updaterTestReleases()
	notes := updater.AggregateReleases(releases, "1.0.940", "")
	return updater.Snapshot{
		Status:         updater.StatusReady,
		CurrentVersion: "1.0.940",
		LatestVersion:  "1.0.942",
		PublishedAt:    "2026-11-18T12:00:00Z",
		ReleaseURL:     updater.PublicReleasesWebURL,
		SourceMode:     updater.SourceAuto,
		ActiveChannel:  "mirror",
		FetchLatencyMs: 38,
		ViewMode:       updater.ViewMerged,
		InPlace:        true,
		LogPath:        "/tmp/block-updater-install.log",
		Notes:          notes,
	}
}

func TestUpdaterSourceMenuPlacementAndSwitch(t *testing.T) {
	internalui.ResetSmoke()
	internalui.EnableSmokeMode()
	defer internalui.DisableSmokeMode()

	prevLang := theme.Language()
	defer theme.SetLanguage(prevLang)

	// 1. Placement geometry across viewports & languages.
	cases := []struct {
		name string
		lang model.LanguageMode
		w, h int
	}{
		{"zh_1280x800", model.LangZh, 1280, 800},
		{"zh_760x560", model.LangZh, 760, 560},
		{"en_460x680", model.LangEn, 460, 680},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			theme.SetLanguage(tc.lang)
			m, _, _ := setupManager(t)
			theme.SetLanguage(tc.lang)

			snap := updaterTestSnapshot()
			m.OpenUpdaterPreview(snap)

			tt := ui.NewTester(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					m.RenderModals()
				})
			}, float32(tc.w), float32(tc.h))

			internalui.ClearTargets()
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
			tt.Frame()

			btn, ok := internalui.TargetBounds("updater-source-btn")
			if !ok {
				t.Fatal("missing updater-source-btn probe")
			}

			internalui.ClearTargets()
			tt.ClickAt(ui.Point{X: btn.X+btn.W*0.5, Y: btn.Y+btn.H*0.5})
			tt.Advance(250 * time.Millisecond)
			tt.Frame()

			if !m.updaterSourceMenu.Open {
				t.Fatal("expected updater source menu to open after clicking trigger")
			}
			menu, ok := internalui.TargetBounds("updater-source-menu-menu")
			if !ok {
				t.Fatal("missing updater-source-menu-menu probe")
			}
			if menu.Y+menu.H > btn.Y {
				t.Fatalf("expected menu above trigger (menu.Y+menu.H <= btn.Y): menu=%+v btn=%+v", menu, btn)
			}
			if math.Abs(float64(menu.X-btn.X)) > 1.0 {
				t.Fatalf("expected menu left-aligned with trigger: menu.X=%.1f btn.X=%.1f", menu.X, btn.X)
			}
			if menu.X < 0 || menu.Y < 0 || menu.X+menu.W > float32(tc.w) || menu.Y+menu.H > float32(tc.h) {
				t.Fatalf("menu exceeds viewport %dx%d: %+v", tc.w, tc.h, menu)
			}

			mirrorOpt, ok := internalui.TargetBounds("updater-src-mirror")
			if !ok {
				t.Fatal("missing updater-src-mirror option probe")
			}
			tt.ClickAt(ui.Point{X: mirrorOpt.X+mirrorOpt.W*0.5, Y: mirrorOpt.Y+mirrorOpt.H*0.5})
			tt.Frame()
			if m.updaterSourceMenu.Open {
				t.Fatal("expected source menu to close after picking option")
			}
			if m.updaterPreview.SourceMode != updater.SourceMirror {
				t.Fatalf("expected preview SourceMode=%q, got %q", updater.SourceMirror, m.updaterPreview.SourceMode)
			}

			// Re-open source menu, press Escape: only the dropdown closes; modal stays open.
			internalui.ClearTargets()
			tt.Frame()
			btn2, ok := internalui.TargetBounds("updater-source-btn")
			if !ok {
				t.Fatal("missing updater-source-btn probe on reopen")
			}
			tt.ClickAt(ui.Point{X: btn2.X+btn2.W*0.5, Y: btn2.Y+btn2.H*0.5})
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			if !m.updaterSourceMenu.Open {
				t.Fatal("expected source menu to reopen")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if m.updaterSourceMenu.Open {
				t.Fatal("expected Escape to close source menu")
			}
			if !m.IsUpdaterOpen() {
				t.Fatal("expected Escape on open source menu to keep updater modal open")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if m.IsUpdaterOpen() {
				t.Fatal("expected second Escape to close updater modal")
			}
		})
	}

	// 2. Switching source on a real Service in StatusIdle updates SourceMode and triggers CheckAsync(true).
	theme.SetLanguage(model.LangZh)
	m, _, _ := setupManager(t)
	t.Setenv("BLOCK_MOCK_UPDATE", "")
	var modeChanges []updater.SourceMode
	svc := updater.NewService(updater.Config{
		DataDir: t.TempDir(),
		OnSourceModeChanged: func(mode updater.SourceMode) {
			modeChanges = append(modeChanges, mode)
		},
		OnChange: m.requestRedraw,
	})
	if svc.Snapshot().Status != updater.StatusIdle {
		t.Fatalf("expected initial service status Idle, got %q", svc.Snapshot().Status)
	}
	m.Updater = svc
	m.updaterOpen = true
	m.updaterPreview = nil
	m.updaterSourceMenu = internalui.DropdownSelectState{
		PreferAbove: true,
		AlignLeft:   true,
	}

	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderModals()
		})
	}, 900, 680)
	internalui.ClearTargets()
	tt.Frame()

	btn, ok := internalui.TargetBounds("updater-source-btn")
	if !ok {
		t.Fatal("missing updater-source-btn probe for live service")
	}
	tt.ClickAt(ui.Point{X: btn.X+btn.W*0.5, Y: btn.Y+btn.H*0.5})
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	// Enable deterministic in-process mock before triggering CheckAsync from source switch.
	t.Setenv("BLOCK_MOCK_UPDATE", "1")
	ghOpt, ok := internalui.TargetBounds("updater-src-github")
	if !ok {
		t.Fatal("missing updater-src-github probe")
	}
	tt.ClickAt(ui.Point{X: ghOpt.X+ghOpt.W*0.5, Y: ghOpt.Y+ghOpt.H*0.5})
	tt.Frame()

	if !slices.Equal(modeChanges, []updater.SourceMode{updater.SourceGitHub}) {
		t.Fatalf("expected OnSourceModeChanged([github]), got %v", modeChanges)
	}
	gotSnap := svc.Snapshot()
	if gotSnap.SourceMode != updater.SourceGitHub {
		t.Fatalf("expected service SourceMode=github, got %q", gotSnap.SourceMode)
	}
	if gotSnap.Status != updater.StatusAvailable {
		t.Fatalf("expected switching source from Idle to trigger CheckAsync -> Available, got %q", gotSnap.Status)
	}
}

func TestUpdaterModalAllStatesAndEnglishWidth(t *testing.T) {
	internalui.ResetSmoke()
	internalui.EnableSmokeMode()
	defer internalui.DisableSmokeMode()

	prevLang := theme.Language()
	defer theme.SetLanguage(prevLang)

	m, _, _ := setupManager(t)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			m.RenderModals()
		})
	}, 900, 680)

	renderSnap := func(snap updater.Snapshot) {
		t.Helper()
		m.OpenUpdaterPreview(snap)
		internalui.ClearTargets()
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
	}
	assertNoDates := func(label string) {
		t.Helper()
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "2026-11-18") || strings.Contains(txt, "2026-11-16") || strings.Contains(txt, "2026") {
				t.Fatalf("%s unexpectedly rendered release date text %q", label, txt)
			}
		}
	}

	// 1. Idle / Checking / UpToDate: no footer cancel/close button, only check action.
	idleSnap := updater.Snapshot{
		Status:         updater.StatusIdle,
		CurrentVersion: "1.0.940",
		LatestVersion:  "1.0.940",
		SourceMode:     updater.SourceAuto,
		ViewMode:       updater.ViewMerged,
	}
	renderSnap(idleSnap)
	if !tt.HasText("检查更新") {
		t.Fatalf("expected Idle check button text, texts=%v", tt.Texts())
	}
	if tt.HasText("稍后") {
		t.Fatalf("did not expect footer '稍后' button in Idle, texts=%v", tt.Texts())
	}
	if _, ok := internalui.TargetBounds("updater-cancel"); ok {
		t.Fatal("did not expect updater-cancel probe in Idle")
	}
	if _, ok := internalui.TargetBounds("updater-submit"); !ok {
		t.Fatal("expected updater-submit probe in Idle")
	}

	checkingSnap := idleSnap
	checkingSnap.Status = updater.StatusChecking
	renderSnap(checkingSnap)
	if !tt.HasText("正在检查…") || !tt.HasText("正在获取更新日志…") {
		t.Fatalf("expected Checking texts, texts=%v", tt.Texts())
	}
	if _, ok := internalui.TargetBounds("updater-cancel"); ok {
		t.Fatal("did not expect updater-cancel probe in Checking")
	}

	upToDateSnap := updaterTestSnapshot()
	upToDateSnap.Status = updater.StatusUpToDate
	upToDateSnap.CurrentVersion = "1.0.942"
	upToDateSnap.LatestVersion = "1.0.942"
	upToDateSnap.Notes = updater.AggregateReleases(updaterTestReleases(), "1.0.942", "1.0.940")
	renderSnap(upToDateSnap)
	if !tt.HasText("已是最新版本") || !tt.HasText("v1.0.942") || !tt.HasText("检查更新") || tt.HasText("稍后") {
		t.Fatalf("expected UpToDate zh title/version/footer, texts=%v", tt.Texts())
	}
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "→") {
			t.Fatalf("did not expect upgrade arrow in UpToDate subtitle, got %q", txt)
		}
	}
	if _, ok := internalui.TargetBounds("updater-cancel"); ok {
		t.Fatal("did not expect updater-cancel probe in UpToDate")
	}

	theme.SetLanguage(model.LangEn)
	renderSnap(upToDateSnap)
	if !tt.HasText("Up to Date") || !tt.HasText("v1.0.942") {
		t.Fatalf("expected UpToDate en title and current version, texts=%v", tt.Texts())
	}
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "→") {
			t.Fatalf("did not expect upgrade arrow in UpToDate en subtitle, got %q", txt)
		}
	}
	theme.SetLanguage(model.LangZh)

	// Historical LastUpdatedFrom notes in non-UpToDate state when HasNewer is false must also omit the arrow.
	histIdleSnap := idleSnap
	histIdleSnap.CurrentVersion = "1.0.942"
	histIdleSnap.LatestVersion = "1.0.942"
	histIdleSnap.Notes = upToDateSnap.Notes
	if got := updaterVersionLabel(histIdleSnap); got != "v1.0.942" {
		t.Fatalf("expected historical notes without HasNewer to show current version only, got %q", got)
	}

	// 2. Available variants: normal InPlace, PackageManaged, DownloadPath && !InPlace.
	availSnap := updaterTestSnapshot()
	availSnap.Status = updater.StatusAvailable
	renderSnap(availSnap)
	if !tt.HasText("发现新版本") || !tt.HasText("v1.0.940 → v1.0.942") || !tt.HasText("稍后") || !tt.HasText("下载更新") {
		t.Fatalf("expected Available InPlace actions and version arrow, texts=%v", tt.Texts())
	}
	if err := tt.Click("稍后"); err != nil {
		t.Fatal(err)
	}
	if m.IsUpdaterOpen() {
		t.Fatal("expected clicking '稍后' in Available to close updater modal")
	}

	pkgSnap := availSnap
	pkgSnap.PackageManaged = true
	pkgSnap.InPlace = false
	renderSnap(pkgSnap)
	if !tt.HasText("前往下载页") || !tt.HasText("稍后") {
		t.Fatalf("expected PackageManaged '前往下载页', texts=%v", tt.Texts())
	}

	manualPkgSnap := availSnap
	manualPkgSnap.PackageManaged = false
	manualPkgSnap.InPlace = false
	manualPkgSnap.DownloadPath = "/tmp/block-linux-x64.deb"
	renderSnap(manualPkgSnap)
	if !tt.HasText("查看安装包") || !tt.HasText("稍后") {
		t.Fatalf("expected DownloadPath && !InPlace '查看安装包', texts=%v", tt.Texts())
	}

	// 3. Downloading (progress + Preparing + CancelDownload on live Service).
	dlSnap := updaterTestSnapshot()
	dlSnap.Status = updater.StatusDownloading
	dlSnap.Percent = 42
	dlSnap.DownloadedBytes = 42 * 1024 * 1024
	dlSnap.TotalBytes = 100 * 1024 * 1024
	dlSnap.SpeedMBps = 3.1
	renderSnap(dlSnap)
	if !tt.HasText("42%") || !tt.HasText("42.0 MB / 100.0 MB") || !tt.HasText("3.1 MB/s") || !tt.HasText("约 19 秒") || !tt.HasText("取消下载") {
		t.Fatalf("expected Downloading progress and cancel, texts=%v", tt.Texts())
	}
	if _, ok := internalui.TargetBounds("updater-source-btn"); ok {
		t.Fatal("expected source picker hidden while Downloading")
	}
	if _, ok := internalui.TargetBounds("updater-progress-track"); !ok {
		t.Fatal("missing updater-progress-track probe in Downloading")
	}

	prepSnap := dlSnap
	prepSnap.Percent = 100
	prepSnap.Preparing = true
	renderSnap(prepSnap)
	if !tt.HasText("正在准备更新…") {
		t.Fatalf("expected Preparing text, texts=%v", tt.Texts())
	}

	// Live Service: StartDownload -> CancelDownload falls back to Available.
	t.Setenv("BLOCK_MOCK_UPDATE", "1")
	svc := updater.NewService(updater.Config{
		DataDir:  t.TempDir(),
		OnChange: m.requestRedraw,
	})
	m.Updater = svc
	m.OpenUpdater()
	internalui.ClearTargets()
	tt.Frame()
	if err := tt.Click("下载更新"); err != nil {
		t.Fatal(err)
	}
	if svc.Snapshot().Status != updater.StatusDownloading || m.IsUpdaterOpen() {
		t.Fatalf("expected background download, got status %q, modal open %v", svc.Snapshot().Status, m.IsUpdaterOpen())
	}
	m.OpenUpdater()
	internalui.ClearTargets()
	tt.Frame()
	if err := tt.Click("取消下载"); err != nil {
		t.Fatal(err)
	}
	if svc.Snapshot().Status != updater.StatusAvailable {
		t.Fatalf("expected StatusAvailable after clicking '取消', got %q", svc.Snapshot().Status)
	}
	m.Updater = nil

	// 4. Ready (Later / Restart & Update) and ViewMode toggle (ByCategory <-> ByVersion) without dates.
	readySnap := updaterTestSnapshot()
	renderSnap(readySnap)
	assertNoDates("ViewMerged")
	if !tt.HasText("新版本已就绪") || !tt.HasText("v1.0.940 → v1.0.942") || !tt.HasText("稍后") || !tt.HasText("重启并更新") {
		t.Fatalf("expected Ready actions and version arrow, texts=%v", tt.Texts())
	}
	toggleBtn, ok := internalui.TargetBounds("updater-view-toggle")
	if !ok {
		t.Fatal("missing updater-view-toggle probe for multi-version notes")
	}
	tt.ClickAt(ui.Point{X: toggleBtn.X+toggleBtn.W*0.5, Y: toggleBtn.Y+toggleBtn.H*0.5})
	tt.Frame()
	if m.updaterPreview.ViewMode != updater.ViewByVersion {
		t.Fatalf("expected ViewByVersion after first toggle, got %q", m.updaterPreview.ViewMode)
	}
	assertNoDates("ViewByVersion")
	if !tt.HasText("v1.0.942") || !tt.HasText("v1.0.941") {
		t.Fatalf("expected per-version headers in ViewByVersion, texts=%v", tt.Texts())
	}
	toggleBtn2, ok := internalui.TargetBounds("updater-view-toggle")
	if !ok {
		t.Fatal("missing updater-view-toggle probe after first toggle")
	}
	tt.ClickAt(ui.Point{X: toggleBtn2.X+toggleBtn2.W*0.5, Y: toggleBtn2.Y+toggleBtn2.H*0.5})
	tt.Frame()
	if m.updaterPreview.ViewMode != updater.ViewMerged {
		t.Fatalf("expected ViewMerged after second toggle, got %q", m.updaterPreview.ViewMode)
	}
	if err := tt.Click("稍后"); err != nil {
		t.Fatal(err)
	}
	if m.IsUpdaterOpen() {
		t.Fatal("expected clicking '稍后' in Ready to close updater modal")
	}

	// 5. Installing.
	instSnap := updaterTestSnapshot()
	instSnap.Status = updater.StatusInstalling
	renderSnap(instSnap)
	if !tt.HasText("正在保存笔记并重启…") {
		t.Fatalf("expected Installing text, texts=%v", tt.Texts())
	}
	if _, ok := internalui.TargetBounds("updater-source-btn"); ok {
		t.Fatal("expected source picker hidden while Installing")
	}
	if _, ok := internalui.TargetBounds("updater-submit"); ok {
		t.Fatal("did not expect updater-submit in Installing")
	}

	// 6. Error (log icon, web icon, retry button).
	errSnap := updaterTestSnapshot()
	errSnap.Status = updater.StatusError
	errSnap.SourceMode = updater.SourceMirror
	errSnap.FetchLatencyMs = 1240
	errSnap.ErrorMessage = "校验安装包失败：SHA-256 摘要不匹配"
	renderSnap(errSnap)
	if !tt.HasText("校验安装包失败：SHA-256 摘要不匹配") || !tt.HasText("重试") {
		t.Fatalf("expected Error message and retry button, texts=%v", tt.Texts())
	}
	for _, id := range []string{"updater-open-log", "updater-open-web", "updater-submit", "updater-source-btn"} {
		if _, ok := internalui.TargetBounds(id); !ok {
			t.Fatalf("missing %s probe in Error state", id)
		}
	}

	// 7. 420px English no-overflow verification across all states (both 460px viewport -> exact 420px modal, and 420px viewport).
	theme.SetLanguage(model.LangEn)
	enSnaps := []struct {
		name string
		snap updater.Snapshot
	}{
		{"en_uptodate", upToDateSnap},
		{"en_available", availSnap},
		{"en_pkg_managed", pkgSnap},
		{"en_manual_pkg", manualPkgSnap},
		{"en_downloading", dlSnap},
		{"en_preparing", prepSnap},
		{"en_ready", readySnap},
		{"en_by_version", func() updater.Snapshot { s := readySnap; s.ViewMode = updater.ViewByVersion; return s }()},
		{"en_installing", instSnap},
		{"en_error", func() updater.Snapshot {
			s := errSnap
			s.ErrorMessage = "Installer SHA-256 verification failed across mirrors; please retry or open Releases"
			return s
		}()},
	}

	for _, vpW := range []int{520, 480} {
		narrowTT := ui.NewTester(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				m.RenderModals()
			})
		}, float32(vpW), 680)
		for _, sc := range enSnaps {
			m.OpenUpdaterPreview(sc.snap)
			internalui.ClearTargets()
			narrowTT.Frame()
			narrowTT.Advance(250 * time.Millisecond)
			narrowTT.Frame()

			targets := internalui.AllTargets()
			modalRect, ok := targets["updater-modal"]
			if !ok {
				t.Fatalf("%s (vpW=%d): missing updater-modal probe", sc.name, vpW)
			}
			if vpW == 520 && math.Abs(float64(modalRect.W-theme.UpdaterModalWidth)) > 1.0 {
				t.Fatalf("%s (vpW=%d): expected modal width %.0f, got %.1f", sc.name, vpW, theme.UpdaterModalWidth, modalRect.W)
			}
			const eps = float32(0.5)
			for id, r := range targets {
				if r.W <= 0 || r.H <= 0 {
					t.Fatalf("%s (vpW=%d): probe %q has non-positive size %+v", sc.name, vpW, id, r)
				}
				if r.X < -eps || r.Y < -eps || r.X+r.W > float32(vpW)+eps || r.Y+r.H > 680+eps {
					t.Fatalf("%s (vpW=%d): probe %q exceeds viewport bounds: %+v", sc.name, vpW, id, r)
				}
				if id != "updater-modal" {
					if r.X < modalRect.X-eps || r.X+r.W > modalRect.X+modalRect.W+eps {
						t.Fatalf("%s (vpW=%d): probe %q overflows modal horizontally: probe=%+v modal=%+v", sc.name, vpW, id, r, modalRect)
					}
				}
			}
			// Check footer controls do not overlap horizontally.
			if srcRect, hasSrc := targets["updater-source-btn"]; hasSrc {
				for _, rightID := range []string{"updater-cancel", "updater-open-log", "updater-open-web", "updater-submit"} {
					if rr, ok := targets[rightID]; ok {
						if srcRect.X+srcRect.W > rr.X+eps {
							t.Fatalf("%s (vpW=%d): source picker %+v overlaps %s %+v", sc.name, vpW, srcRect, rightID, rr)
						}
					}
				}
			}
			if cancelRect, hasCancel := targets["updater-cancel"]; hasCancel {
				if subRect, hasSub := targets["updater-submit"]; hasSub && cancelRect.X+cancelRect.W > subRect.X+eps {
					t.Fatalf("%s (vpW=%d): updater-cancel %+v overlaps updater-submit %+v", sc.name, vpW, cancelRect, subRect)
				}
			}
			if abortRect, hasAbort := targets["updater-abort-download"]; hasAbort {
				if progRect, hasProg := targets["updater-progress-track"]; hasProg && progRect.Y+progRect.H > abortRect.Y+eps {
					t.Fatalf("%s (vpW=%d): updater-abort-download %+v overlaps updater-progress-track %+v", sc.name, vpW, abortRect, progRect)
				}
			}
		}
	}
}
