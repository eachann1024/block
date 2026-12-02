package app

import (
	"container/list"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"block/internal/editor"
	"block/internal/files"
	"block/internal/model"
)

const (
	// noteCacheMaxBytes caps the clean-document LRU cache so it stays well within
	// the 256 MiB GOMEMLIMIT budget configured in memory.go.
	noteCacheMaxBytes int64 = 48 << 20
	// noteCacheMaxItemBytes prevents a single huge document from monopolizing the cache.
	noteCacheMaxItemBytes int64 = 16 << 20
	// syncOpenThresholdBytes allows tiny local files to open synchronously on the UI
	// thread without perceptible latency, preserving existing feel.
	syncOpenThresholdBytes int64 = 64 << 10
	// maxConcurrentNoteLoads bounds background disk/parse workers under rapid clicking.
	maxConcurrentNoteLoads = 2
)

type cachedNoteEntry struct {
	path            string
	doc             *model.Doc
	fingerprint     int64
	rawSize         int64
	modTimeUnixNano int64
	fileInfo        os.FileInfo
	fileIdentity    string
	confineRoot     string
	confineRel      string
	confineRootInfo os.FileInfo
	rootIdentity    string
	enforceIdentity bool
	approxBytes     int64
}

type noteDocCache struct {
	mu       sync.Mutex
	maxBytes int64
	curBytes int64
	ll       *list.List
	items    map[string]*list.Element
}

func newNoteDocCache(maxBytes int64) *noteDocCache {
	if maxBytes <= 0 {
		maxBytes = noteCacheMaxBytes
	}
	return &noteDocCache{
		maxBytes: maxBytes,
		ll:       list.New(),
		items:    make(map[string]*list.Element),
	}
}

func estimateDocCacheBytes(doc *model.Doc, rawSize int64) int64 {
	est := rawSize * 3
	if doc != nil {
		blockEst := int64(len(doc.Blocks)) * 256
		if blockEst > est {
			est = blockEst
		}
		if int64(len(doc.CleanRaw))*2 > est {
			est = int64(len(doc.CleanRaw)) * 2
		}
	}
	if est < 4096 {
		est = 4096
	}
	return est
}

func (c *noteDocCache) Put(entry cachedNoteEntry) {
	if c == nil || entry.path == "" || entry.doc == nil || entry.fileInfo == nil {
		return
	}
	clean := filepath.Clean(entry.path)
	entry.path = clean
	if entry.approxBytes <= 0 {
		entry.approxBytes = estimateDocCacheBytes(entry.doc, entry.rawSize)
	}
	if entry.approxBytes > noteCacheMaxItemBytes || entry.approxBytes > c.maxBytes {
		return
	}
	// Store an isolated clone so cached AST slices are never shared with live sessions.
	entry.doc = entry.doc.Clone()

	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.items[clean]; ok {
		old := elem.Value.(*cachedNoteEntry)
		c.curBytes -= old.approxBytes
		*old = entry
		c.curBytes += entry.approxBytes
		c.ll.MoveToFront(elem)
	} else {
		cp := entry
		elem := c.ll.PushFront(&cp)
		c.items[clean] = elem
		c.curBytes += cp.approxBytes
	}
	for c.curBytes > c.maxBytes && c.ll.Len() > 0 {
		back := c.ll.Back()
		if back == nil {
			break
		}
		ev := back.Value.(*cachedNoteEntry)
		delete(c.items, ev.path)
		c.curBytes -= ev.approxBytes
		c.ll.Remove(back)
	}
}

func (c *noteDocCache) Invalidate(path string) {
	if c == nil || path == "" {
		return
	}
	clean := filepath.Clean(path)
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[clean]; ok {
		ev := elem.Value.(*cachedNoteEntry)
		c.curBytes -= ev.approxBytes
		c.ll.Remove(elem)
		delete(c.items, clean)
	}
}

func (c *noteDocCache) InvalidateUnder(target string) {
	if c == nil || target == "" {
		return
	}
	clean := filepath.Clean(target)
	prefix := clean + string(filepath.Separator)
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, elem := range c.items {
		if k == clean || strings.HasPrefix(k, prefix) {
			ev := elem.Value.(*cachedNoteEntry)
			c.curBytes -= ev.approxBytes
			c.ll.Remove(elem)
			delete(c.items, k)
		}
	}
}

func (c *noteDocCache) GetVerified(clean string, binding model.VerifiedFileTarget, hasBind bool) (cachedNoteEntry, bool) {
	if c == nil || clean == "" {
		return cachedNoteEntry{}, false
	}
	c.mu.Lock()
	elem, ok := c.items[clean]
	if !ok {
		c.mu.Unlock()
		return cachedNoteEntry{}, false
	}
	snap := *elem.Value.(*cachedNoteEntry)
	c.mu.Unlock()

	// Verify disk identity (size + mtime + inode via os.SameFile) and security bindings
	// before reusing the cached parsed document.
	var curInfo os.FileInfo
	if hasBind && binding.ConfineRoot != "" {
		if snap.confineRoot != binding.ConfineRoot || snap.confineRel != binding.ConfineRel {
			c.Invalidate(clean)
			return cachedNoteEntry{}, false
		}
		root, err := os.OpenRoot(binding.ConfineRoot)
		if err != nil {
			c.Invalidate(clean)
			return cachedNoteEntry{}, false
		}
		rInfo, rID, rErr := files.RootDirIdentityToken(root)
		var linfo os.FileInfo
		var lErr error
		if rErr == nil {
			if binding.ConfineRootInfo != nil && !os.SameFile(rInfo, binding.ConfineRootInfo) {
				rErr = errors.New("confined root changed")
			} else if binding.RootIdentity != "" && rID != binding.RootIdentity {
				rErr = errors.New("confined root identity changed")
			} else {
				linfo, lErr = root.Lstat(binding.ConfineRel)
			}
		}
		_ = root.Close()
		if rErr != nil || lErr != nil || !linfo.Mode().IsRegular() {
			c.Invalidate(clean)
			return cachedNoteEntry{}, false
		}
		if binding.FileInfo != nil && !os.SameFile(linfo, binding.FileInfo) {
			c.Invalidate(clean)
			return cachedNoteEntry{}, false
		}
		curInfo = linfo
	} else {
		linfo, err := os.Lstat(clean)
		if err != nil || !linfo.Mode().IsRegular() {
			c.Invalidate(clean)
			return cachedNoteEntry{}, false
		}
		if hasBind && binding.EnforceIdentity && binding.FileInfo != nil && !os.SameFile(linfo, binding.FileInfo) {
			c.Invalidate(clean)
			return cachedNoteEntry{}, false
		}
		curInfo = linfo
	}

	if snap.fileInfo == nil ||
		!os.SameFile(curInfo, snap.fileInfo) ||
		curInfo.Size() != snap.rawSize ||
		curInfo.ModTime().UnixNano() != snap.modTimeUnixNano {
		c.Invalidate(clean)
		return cachedNoteEntry{}, false
	}

	c.mu.Lock()
	if curElem, still := c.items[clean]; still {
		c.ll.MoveToFront(curElem)
	}
	c.mu.Unlock()

	// Return a fresh clone so the caller's session owns its own mutable slices.
	snap.doc = snap.doc.Clone()
	snap.fileInfo = curInfo
	return snap, true
}

type noteLoader struct {
	mu           sync.Mutex
	openSeq      atomic.Uint64
	activeCancel context.CancelFunc
	loadingPath  string
	loadingSeq   uint64
	sem          chan struct{}
	cache        *noteDocCache

	prefetchMu     sync.Mutex
	prefetchCancel context.CancelFunc
}

func newNoteLoader() *noteLoader {
	return &noteLoader{
		sem:   make(chan struct{}, maxConcurrentNoteLoads),
		cache: newNoteDocCache(noteCacheMaxBytes),
	}
}

func (l *noteLoader) isLoading(clean string) bool {
	if l == nil || clean == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.loadingPath == clean
}

func (l *noteLoader) cancelActive() {
	if l == nil {
		return
	}
	l.openSeq.Add(1)
	l.mu.Lock()
	cancel := l.activeCancel
	l.activeCancel = nil
	l.loadingPath = ""
	l.loadingSeq = 0
	l.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (l *noteLoader) cancelUnder(target string) {
	if l == nil || target == "" {
		return
	}
	clean := filepath.Clean(target)
	prefix := clean + string(filepath.Separator)
	l.mu.Lock()
	lp := l.loadingPath
	match := lp != "" && (lp == clean || strings.HasPrefix(lp, prefix))
	l.mu.Unlock()
	if match {
		l.cancelActive()
	}
	if l.cache != nil {
		l.cache.InvalidateUnder(clean)
	}
}

func (l *noteLoader) beginAsyncOpen(clean string) (uint64, context.Context) {
	seq := l.openSeq.Add(1)
	ctx, cancel := context.WithCancel(context.Background())
	l.mu.Lock()
	prevCancel := l.activeCancel
	l.activeCancel = cancel
	l.loadingPath = clean
	l.loadingSeq = seq
	l.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	return seq, ctx
}

func (l *noteLoader) finishAsyncOpen(seq uint64, clean string) bool {
	if l == nil {
		return false
	}
	if l.openSeq.Load() != seq {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.loadingSeq == seq && l.loadingPath == clean {
		l.loadingPath = ""
		l.loadingSeq = 0
		l.activeCancel = nil
	}
	return l.openSeq.Load() == seq
}

func (l *noteLoader) acquire(ctx context.Context) bool {
	select {
	case l.sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (l *noteLoader) release() {
	<-l.sem
}

type preparedNoteLoad struct {
	clean       string
	fromCache   bool
	cf          model.ClassifiedFile
	doc         *model.Doc
	sess        *editor.Session // built off the UI thread, unshared until installed
	fingerprint int64
	verified    model.VerifiedFileTarget
	prep        model.PreparedTabTarget
	err         error
}

func (w *Workspace) loadNotePayloadBackground(
	ctx context.Context,
	clean string,
	binding model.VerifiedFileTarget,
	hasBind bool,
	folder string,
) preparedNoteLoad {
	res := preparedNoteLoad{clean: clean}
	if ctx.Err() != nil {
		res.err = ctx.Err()
		return res
	}

	// 1. Try verified LRU cache first (zero full-file read & zero parse).
	if w.loader != nil && w.loader.cache != nil {
		if entry, ok := w.loader.cache.GetVerified(clean, binding, hasBind); ok {
			verified := model.VerifiedFileTarget{
				AbsPath:         clean,
				FileInfo:        entry.fileInfo,
				FileIdentity:    entry.fileIdentity,
				ConfineRoot:     entry.confineRoot,
				ConfineRel:      entry.confineRel,
				ConfineRootInfo: entry.confineRootInfo,
				RootIdentity:    entry.rootIdentity,
				EnforceIdentity: entry.enforceIdentity,
			}
			noteDir, noteDirInfo, projRoot, projRootInfo, belongs := capturePathScopeAnchor(clean, folder)
			res.fromCache = true
			res.doc = entry.doc
			res.fingerprint = entry.fingerprint
			res.cf = model.ClassifiedFile{Kind: model.OpenKindMarkdown, RawSize: entry.rawSize}
			res.verified = verified
			res.prep = model.PreparedTabTarget{
				TabPath:           clean,
				Verified:          verified,
				NoteDir:           noteDir,
				NoteDirInfo:       noteDirInfo,
				ProjRoot:          projRoot,
				ProjRootInfo:      projRootInfo,
				NoteBelongsToProj: belongs,
			}
			return res
		}
	}

	if ctx.Err() != nil {
		res.err = ctx.Err()
		return res
	}

	// 2. Read and classify from disk honoring ConfineRoot / EnforceIdentity semantics.
	var (
		cf       model.ClassifiedFile
		verified model.VerifiedFileTarget
		err      error
	)
	if hasBind && binding.ConfineRoot != "" {
		var fInfo, rInfo os.FileInfo
		var fID, rID string
		cf, fInfo, fID, rInfo, rID, err = files.ClassifyFileInRoot(
			binding.ConfineRoot, binding.ConfineRel,
			binding.ConfineRootInfo, binding.RootIdentity,
			binding.FileInfo, binding.FileIdentity,
		)
		if err != nil {
			files.LogErrorf("confined note read failed: path=%s err=%v", clean, err)
			res.err = err
			return res
		}
		binding.ConfineRootInfo = rInfo
		binding.RootIdentity = rID
		binding.FileInfo = fInfo
		binding.FileIdentity = fID
		binding.EnforceIdentity = true
		verified = binding
	} else if hasBind && binding.EnforceIdentity {
		f, fInfo, openErr := files.OpenRegularNonBlockNoFollow(clean)
		if openErr != nil {
			files.LogErrorf("checked note read failed: path=%s err=%v", clean, openErr)
			res.err = openErr
			return res
		}
		okID := true
		if binding.FileInfo != nil && !os.SameFile(fInfo, binding.FileInfo) {
			okID = false
		}
		if okID && binding.FileIdentity != "" && !files.FileIdentityMatches(fInfo, f, binding.FileIdentity) {
			okID = false
		}
		if okID {
			cf, err = files.ClassifyFileHandle(clean, f, fInfo)
		} else {
			err = errors.New("target file identity changed")
		}
		fID := files.FileIdentityToken(fInfo, f)
		_ = f.Close()
		if err != nil {
			files.LogErrorf("checked note read failed: path=%s err=%v", clean, err)
			res.err = err
			return res
		}
		binding.FileInfo = fInfo
		binding.FileIdentity = fID
		verified = binding
	} else {
		var fInfo os.FileInfo
		var fID string
		cf, fInfo, fID, err = files.ClassifyFileWithInfo(clean)
		if err != nil {
			files.LogErrorf("note read failed: path=%s err=%v", clean, err)
			res.err = err
			return res
		}
		verified = model.VerifiedFileTarget{
			AbsPath:         clean,
			FileInfo:        fInfo,
			FileIdentity:    fID,
			EnforceIdentity: false,
		}
	}

	if ctx.Err() != nil {
		res.err = ctx.Err()
		return res
	}

	noteDir, noteDirInfo, projRoot, projRootInfo, belongs := capturePathScopeAnchor(clean, folder)
	res.cf = cf
	res.verified = verified
	res.prep = model.PreparedTabTarget{
		TabPath:           clean,
		Verified:          verified,
		NoteDir:           noteDir,
		NoteDirInfo:       noteDirInfo,
		ProjRoot:          projRoot,
		ProjRootInfo:      projRootInfo,
		NoteBelongsToProj: belongs,
	}

	if cf.Kind == model.OpenKindMarkdown {
		res.doc = w.codec.Parse(cf.Text)
		res.fingerprint = files.TextFingerprint(cf.Text, false)
	}
	return res
}

func (w *Workspace) installPreparedNoteOnMain(res preparedNoteLoad) {
	clean := res.clean
	if res.cf.Kind == model.OpenKindMarkdown {
		files.LogInfof("note opened: path=%s bytes=%d kind=%s cached=%v", clean, res.cf.RawSize, openKindName(res.cf.Kind), res.fromCache)
		doc := res.doc
		if doc == nil {
			doc = w.codec.Parse(res.cf.Text)
		}
		sess := res.sess
		if sess == nil {
			sess = w.newEditorSession(clean, doc)
		} else {
			// Settings may have changed while the session was being built.
			st := w.State()
			sess.SetAIEnabled(w.ai.Enabled())
			sess.SetOutlineViewMode(st.OutlineView)
			sess.SetLastFormatColors(st.LastFormatColors)
		}
		sess.SetDiskFingerprint(res.fingerprint)
		sess.SetPathScopeAnchor(res.prep.NoteDir, res.prep.NoteDirInfo, res.prep.ProjRoot, res.prep.ProjRootInfo, res.prep.NoteBelongsToProj)
		w.mu.Lock()
		if oldSess := w.sessions[clean]; oldSess != nil && oldSess != sess {
			defer oldSess.Close()
		}
		if w.noteSourceActiveLocked(clean) {
			w.noteSource = noteSourceView{}
		}
		delete(w.surfaces, clean)
		w.sessions[clean] = sess
		if w.tabBindings == nil {
			w.tabBindings = make(map[string]model.VerifiedFileTarget)
		}
		v := res.verified
		v.AbsPath = clean
		w.tabBindings[clean] = v
		w.mu.Unlock()
		return
	}
	w.installClassifiedTabPrepared(clean, res.cf, &res.verified, &res.prep, true)
}

func (w *Workspace) cacheCleanSessionForEviction(path string, sess *editor.Session, binding model.VerifiedFileTarget) {
	if w.loader == nil || w.loader.cache == nil || sess == nil || binding.FileInfo == nil {
		return
	}
	doc := sess.Doc()
	if doc == nil {
		return
	}
	rawSize := binding.FileInfo.Size()
	entry := cachedNoteEntry{
		path:            filepath.Clean(path),
		doc:             doc,
		fingerprint:     sess.DiskFingerprint(),
		rawSize:         rawSize,
		modTimeUnixNano: binding.FileInfo.ModTime().UnixNano(),
		fileInfo:        binding.FileInfo,
		fileIdentity:    binding.FileIdentity,
		confineRoot:     binding.ConfineRoot,
		confineRel:      binding.ConfineRel,
		confineRootInfo: binding.ConfineRootInfo,
		rootIdentity:    binding.RootIdentity,
		enforceIdentity: binding.EnforceIdentity,
		approxBytes:     estimateDocCacheBytes(doc, rawSize),
	}
	go w.loader.cache.Put(entry)
}

// PrefetchNote warms the clean-document LRU cache for an adjacent or hovered file
// on a cancellable background goroutine without touching UI state.
func (w *Workspace) PrefetchNote(absPath string) {
	if w.loader == nil || strings.TrimSpace(absPath) == "" {
		return
	}
	clean := filepath.Clean(absPath)
	w.mu.RLock()
	_, hasSess := w.sessions[clean]
	_, hasSurf := w.surfaces[clean]
	binding, hasBind := w.tabBindings[clean]
	folder := w.state.Folder
	w.mu.RUnlock()
	if hasSess || hasSurf {
		return
	}
	w.loader.prefetchMu.Lock()
	if w.loader.prefetchCancel != nil {
		w.loader.prefetchCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.loader.prefetchCancel = cancel
	w.loader.prefetchMu.Unlock()

	go func() {
		defer cancel()
		if !w.loader.acquire(ctx) {
			return
		}
		defer w.loader.release()
		if ctx.Err() != nil {
			return
		}
		res := w.loadNotePayloadBackground(ctx, clean, binding, hasBind, folder)
		if res.err != nil || res.fromCache || res.cf.Kind != model.OpenKindMarkdown || res.doc == nil || res.verified.FileInfo == nil {
			return
		}
		w.loader.cache.Put(cachedNoteEntry{
			path:            clean,
			doc:             res.doc,
			fingerprint:     res.fingerprint,
			rawSize:         res.cf.RawSize,
			modTimeUnixNano: res.verified.FileInfo.ModTime().UnixNano(),
			fileInfo:        res.verified.FileInfo,
			fileIdentity:    res.verified.FileIdentity,
			confineRoot:     res.verified.ConfineRoot,
			confineRel:      res.verified.ConfineRel,
			confineRootInfo: res.verified.ConfineRootInfo,
			rootIdentity:    res.verified.RootIdentity,
			enforceIdentity: res.verified.EnforceIdentity,
			approxBytes:     estimateDocCacheBytes(res.doc, res.cf.RawSize),
		})
	}()
}

// finishAsyncNoteOpen runs on the UI thread. It never replaces a session that
// appeared while the file was loading, and never revives a tab closed meanwhile.
func (w *Workspace) finishAsyncNoteOpen(res preparedNoteLoad, prevTabs []string, prevActive string, lineHint, colHint int) {
	clean := res.clean
	installed := false
	defer w.RequestRedraw()
	defer func() {
		if res.sess != nil && !installed {
			res.sess.Close()
		}
	}()
	w.mu.RLock()
	active := w.state.ActiveTab
	wanted := active == clean || slices.Contains(w.state.OpenTabs, clean)
	_, loaded := w.sessions[clean]
	if !loaded {
		_, loaded = w.surfaces[clean]
	}
	w.mu.RUnlock()
	if !wanted {
		return
	}
	if res.err != nil && !loaded {
		w.abandonFailedOpen(clean, prevTabs, prevActive)
		w.setNotice(res.err.Error())
		return
	}
	if !loaded {
		w.installPreparedNoteOnMain(res)
		installed = true
	}
	w.mu.RLock()
	sess, surf := w.sessions[clean], w.surfaces[clean]
	w.mu.RUnlock()
	if lineHint > 0 {
		if sess != nil {
			sess.JumpToSourcePos(lineHint, colHint)
		} else if surf != nil {
			surf.JumpToLine(lineHint, colHint)
		}
	}
	if active == clean {
		w.emitNoteOpenedIfChanged(clean)
		w.ReconcileExternalChanges("tab-switch")
	}
}

// abandonFailedOpen drops the placeholder tab so a failed load is not retried
// on every frame, and returns to the note shown before it.
func (w *Workspace) abandonFailedOpen(clean string, prevTabs []string, prevActive string) {
	w.mu.Lock()
	slot := slices.Index(w.state.OpenTabs, clean)
	tabs := slices.DeleteFunc(slices.Clone(w.state.OpenTabs), func(p string) bool { return p == clean })
	if w.state.ActiveTab == clean {
		next := prevActive
		if next == clean {
			next = ""
		}
		if next != "" && !slices.Contains(tabs, next) {
			if slices.Contains(prevTabs, next) && slot >= 0 {
				tabs = slices.Insert(tabs, min(slot, len(tabs)), next)
			} else {
				next = ""
			}
		}
		if next == "" && len(tabs) > 0 {
			next = tabs[0]
		}
		w.state.ActiveTab = next
	}
	w.state.OpenTabs = tabs
	delete(w.tabBindings, clean)
	active := w.state.ActiveTab
	snapshot := slices.Clone(tabs)
	w.mu.Unlock()
	w.persistTabs(snapshot, active)
}

// flushReplacedSessionAsync snapshots a dirty replaced tab on the UI thread and
// writes it in the background through the autosave pipeline, which marks it
// saved only when nothing was typed since. On failure the session stays loaded.
func (w *Workspace) flushReplacedSessionAsync(path string) {
	w.mu.RLock()
	sess, surf := w.sessions[path], w.surfaces[path]
	source := w.noteSourceActiveLocked(path)
	inFlight := w.pluginInsertInFlight[path] > 0 || w.pluginInsertInFlight[filepath.Clean(path)] > 0
	generation := w.saveGeneration
	virtual := w.virtualPreview[path] || w.draftTabs[path]
	w.mu.RUnlock()
	if virtual || inFlight {
		return
	}
	if sess == nil || surf != nil || source {
		_ = w.flushSingleSession(path)
		return
	}
	md := sess.Markdown()
	batch := []pendingSessionSave{{path: path, sess: sess, rev: sess.DocRev(), md: md, sessMD: md, hasSessMD: true}}
	go func() {
		w.runAsyncSessionSaves(generation, batch)
		// Queued behind the pipeline's own completion callback.
		w.RunOnMain(func() { w.evictReplacedSession(path, sess) })
	}()
}

func (w *Workspace) evictReplacedSession(path string, sess *editor.Session) {
	clean := filepath.Clean(path)
	w.mu.Lock()
	keep := w.sessions[path] != sess || slices.Contains(w.state.OpenTabs, path) || w.state.ActiveTab == path ||
		w.noteSourceActiveLocked(path) || w.pluginInsertInFlight[path] > 0 || w.pluginInsertInFlight[clean] > 0 ||
		sess.Dirty() || sess.IsBusy() || !w.isSessionCleanAgainstLastDiskLocked(clean, sess)
	if keep {
		w.mu.Unlock()
		return
	}
	bind := w.tabBindings[clean]
	delete(w.sessions, path)
	delete(w.tabBindings, clean)
	delete(w.virtualPreview, path)
	delete(w.draftTabs, path)
	delete(w.lastSnapAt, path)
	delete(w.lastDiskMarkdown, clean)
	delete(w.lastDiskCleanRev, clean)
	w.mu.Unlock()
	w.cacheCleanSessionForEviction(clean, sess, bind)
	sess.Close()
}
