package files

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"block/internal/theme"
)

type pathLockEntry struct {
	mu   sync.Mutex
	refs int
}

var (
	conditionalPathLocksMu sync.Mutex
	conditionalPathLocks   = make(map[string]*pathLockEntry)
)

// lockConditionalWritePath serializes in-process conditional writes to the same
// canonical file path so concurrent RENAME_SWAP rollbacks inside the process
// cannot ping-pong against each other.
func lockConditionalWritePath(parentDir, base string) func() {
	cleanParent := filepath.Clean(parentDir)
	if resolved, err := filepath.EvalSymlinks(cleanParent); err == nil && resolved != "" {
		cleanParent = resolved
	}
	key := filepath.Join(cleanParent, base)
	conditionalPathLocksMu.Lock()
	entry := conditionalPathLocks[key]
	if entry == nil {
		entry = &pathLockEntry{}
		conditionalPathLocks[key] = entry
	}
	entry.refs++
	conditionalPathLocksMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		conditionalPathLocksMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(conditionalPathLocks, key)
		}
		conditionalPathLocksMu.Unlock()
	}
}

func conditionalSHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum)
}

type notRegularFileError struct{}

func (notRegularFileError) Error() string {
	return theme.Tr("目标不是常规文件", "Target is not a regular file")
}

var errNotRegularFile = notRegularFileError{}

func sanitizeStashBase(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
		if b.Len() >= 48 {
			break
		}
	}
	if b.Len() == 0 {
		return "note"
	}
	return b.String()
}

const (
	replacedMaxEntries      = 64
	replacedRetention       = 7 * 24 * time.Hour
	externalReplacedBucket  = "_external"
	legacyWalkMaxDepth      = 8
	legacyWalkMaxDirs       = 512
	legacyWalkMaxFiles      = 512
	legacyWalkTimeout       = 15 * time.Second
	pendingStashMaxEntries  = 256
	pendingStashRetryMax    = 24
	orphanTempRecoverMinAge = 10 * time.Minute
)

var (
	replacedStashMu sync.Mutex

	activeConditionalTempsMu sync.Mutex
	activeConditionalTemps   = make(map[string]int)

	pendingStashesMu sync.Mutex
	pendingStashes   = make(map[string]pendingStashEntry)

	legacyReplacedTSRe  = regexp.MustCompile(`^\d{15}-[0-9a-f]{8}-.+`)
	legacyReplacedBakRe = regexp.MustCompile(`^.+\.[0-9a-f]{6,}\.bak(?:-\d+)?$`)
	blockStashTmpRe     = regexp.MustCompile(`^\.block-(?:(?:old|tmp)-)?\d+-\d+\.tmp$`)
	blockDetachedRe     = regexp.MustCompile(`(?s)^\.block-old-\d+-\d+-(?:name-(.+)|sha256-[0-9a-f]{64})\.tmp$`)

	errSymlinkOrReparseBlocked = errors.New("refusing to traverse or modify symlink or reparse point")
)

type activeTempLease struct {
	key      string
	released bool
	mu       sync.Mutex
}

func conditionalTempDirKey(dir *os.Root) string {
	if dir == nil {
		return ""
	}
	live := liveRootDirPath(dir)
	if live == "" {
		live = dir.Name()
	}
	if st, err := dir.Stat("."); err == nil {
		if dev, ino, ok := statDirDevIno(live, st); ok && ino != 0 {
			return fmt.Sprintf("d:%d:%d", dev, ino)
		}
	}
	clean := filepath.Clean(live)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved != "" {
		clean = filepath.Clean(resolved)
	}
	if runtime.GOOS == "windows" {
		clean = strings.ToLower(clean)
	}
	return "p:" + clean
}

func conditionalTempKey(dir *os.Root, name string) string {
	dk := conditionalTempDirKey(dir)
	if dk == "" || name == "" {
		return ""
	}
	return dk + "\x00" + name
}

func acquireActiveConditionalTemp(dir *os.Root, name string) *activeTempLease {
	key := conditionalTempKey(dir, name)
	if key == "" {
		return &activeTempLease{released: true}
	}
	activeConditionalTempsMu.Lock()
	activeConditionalTemps[key]++
	activeConditionalTempsMu.Unlock()
	return &activeTempLease{key: key}
}

func (l *activeTempLease) release() {
	if l == nil {
		return
	}
	l.mu.Lock()
	if l.released || l.key == "" {
		l.released = true
		l.mu.Unlock()
		return
	}
	l.released = true
	key := l.key
	l.mu.Unlock()

	activeConditionalTempsMu.Lock()
	if n := activeConditionalTemps[key]; n <= 1 {
		delete(activeConditionalTemps, key)
	} else {
		activeConditionalTemps[key] = n - 1
	}
	activeConditionalTempsMu.Unlock()
}

func (l *activeTempLease) isHeld() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	held := !l.released && l.key != ""
	l.mu.Unlock()
	return held
}

func isActiveConditionalTemp(dir *os.Root, name string) bool {
	key := conditionalTempKey(dir, name)
	if key == "" {
		return false
	}
	activeConditionalTempsMu.Lock()
	n := activeConditionalTemps[key]
	activeConditionalTempsMu.Unlock()
	return n > 0
}

func removeConditionalTempIfUnused(dir *os.Root, name string, lease *activeTempLease, info os.FileInfo) bool {
	if dir == nil || name == "" {
		return false
	}
	key := conditionalTempKey(dir, name)
	expectedRefs := 0
	var leaseHeld bool
	if lease != nil {
		lease.mu.Lock()
		leaseHeld = !lease.released && lease.key != ""
		if leaseHeld {
			key = lease.key
			expectedRefs = 1
		}
		lease.mu.Unlock()
	}
	activeConditionalTempsMu.Lock()
	cur := 0
	if key != "" {
		cur = activeConditionalTemps[key]
	}
	defer activeConditionalTempsMu.Unlock()
	if cur > expectedRefs || !sameInodeInDir(dir, name, info) {
		return false
	}
	return dir.Remove(name) == nil
}

func touchFileMtimeNow(dir *os.Root, name string) {
	if dir == nil || name == "" {
		return
	}
	info, err := dir.Lstat(name)
	if err != nil || isSymlinkOrReparseInfo(info) || !info.Mode().IsRegular() {
		return
	}
	liveDir := liveRootDirPath(dir)
	if liveDir == "" {
		return
	}
	now := time.Now()
	_ = os.Chtimes(filepath.Join(liveDir, name), now, now)
}

type pendingStashEntry struct {
	appDataDir    string
	dirPath       string
	tmpName       string
	rootHint      string
	relOrBaseName string
	attempts      int
	queuedAt      time.Time
}

func isBlockStashTempName(name string) bool {
	return blockStashTmpRe.MatchString(name) || blockDetachedRe.MatchString(name)
}

func isLegacyReplacedFileName(name string) bool {
	return legacyReplacedTSRe.MatchString(name) || legacyReplacedBakRe.MatchString(name)
}

func isLegacyWalkSkippedDir(name string) bool {
	if name == "" || name == "." || name == ".." {
		return true
	}
	if strings.HasPrefix(name, ".") || isCommonIgnoredName(name) {
		return true
	}
	switch strings.ToLower(name) {
	case "node_modules", "__pycache__", "venv", ".venv", "dist", "build", "target":
		return true
	default:
		return false
	}
}

func enqueuePendingStash(appDataDir, dirPath, tmpName, rootHint, relOrBaseName string, prevAttempts int, queuedAt time.Time) {
	if dirPath == "" || tmpName == "" || !isBlockStashTempName(tmpName) {
		return
	}
	cleanDir := filepath.Clean(dirPath)
	key := cleanDir + "\x00" + tmpName
	base := resolveAppDataDir(appDataDir)
	now := queuedAt
	if now.IsZero() {
		now = time.Now()
	}
	pendingStashesMu.Lock()
	defer pendingStashesMu.Unlock()
	if cur, exists := pendingStashes[key]; exists {
		cur.attempts = max(cur.attempts, prevAttempts)
		pendingStashes[key] = cur
		return
	}
	if len(pendingStashes) >= pendingStashMaxEntries {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range pendingStashes {
			if oldestKey == "" || v.queuedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.queuedAt
			}
		}
		if oldestKey != "" {
			delete(pendingStashes, oldestKey)
		}
	}
	pendingStashes[key] = pendingStashEntry{
		appDataDir:    base,
		dirPath:       cleanDir,
		tmpName:       tmpName,
		rootHint:      rootHint,
		relOrBaseName: relOrBaseName,
		attempts:      prevAttempts,
		queuedAt:      now,
	}
}

func retryPendingStashes(appDataDir string) {
	base := resolveAppDataDir(appDataDir)
	pendingStashesMu.Lock()
	if len(pendingStashes) == 0 {
		pendingStashesMu.Unlock()
		return
	}
	batch := make([]pendingStashEntry, 0, len(pendingStashes))
	for k, ent := range pendingStashes {
		if ent.appDataDir == base || base == "" {
			batch = append(batch, ent)
			delete(pendingStashes, k)
		}
	}
	pendingStashesMu.Unlock()

	now := time.Now()
	for _, ent := range batch {
		if ent.attempts >= pendingStashRetryMax || (!ent.queuedAt.IsZero() && now.Sub(ent.queuedAt) > replacedRetention) {
			continue
		}
		dirRoot, err := openDirNoSymlinkAbs(ent.dirPath)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errSymlinkOrReparseBlocked) {
				enqueuePendingStash(ent.appDataDir, ent.dirPath, ent.tmpName, ent.rootHint, ent.relOrBaseName, ent.attempts+1, ent.queuedAt)
			}
			continue
		}
		if isActiveConditionalTemp(dirRoot, ent.tmpName) {
			_ = dirRoot.Close()
			continue
		}
		info, lErr := dirRoot.Lstat(ent.tmpName)
		if lErr != nil {
			_ = dirRoot.Close()
			if !errors.Is(lErr, os.ErrNotExist) {
				enqueuePendingStash(ent.appDataDir, ent.dirPath, ent.tmpName, ent.rootHint, ent.relOrBaseName, ent.attempts+1, ent.queuedAt)
			}
			continue
		}
		if isSymlinkOrReparseInfo(info) || !info.Mode().IsRegular() || !isBlockStashTempName(ent.tmpName) {
			_ = dirRoot.Close()
			continue
		}
		ok := stashReplacedInodeWithRetry(dirRoot, ent.rootHint, ent.tmpName, ent.relOrBaseName, ent.attempts+1, ent.queuedAt)
		_ = dirRoot.Close()
		_ = ok
	}
}

func replacedBucketName(appDataDir, rootHint string, dir *os.Root) string {
	base := resolveAppDataDir(appDataDir)
	nbID := ""
	if rootHint != "" {
		nbID = NotebookIDForPathIn(base, rootHint)
		if nbID == "" {
			nbID = NotebookIDForDescendantIn(base, rootHint)
		}
	}
	if nbID == "" && dir != nil {
		if liveDir := liveRootDirPath(dir); liveDir != "" {
			nbID = NotebookIDForDescendantIn(base, liveDir)
		}
	}
	if !IsSafeNotebookID(nbID) {
		nbID = externalReplacedBucket
	}
	return nbID
}

func openDirNoSymlinkAbs(absDir string) (*os.Root, error) {
	clean := filepath.Clean(absDir)
	if clean == "" || clean == "." {
		return nil, os.ErrInvalid
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return nil, err
	}
	if isSymlinkOrReparseInfo(info) || !info.IsDir() {
		return nil, errSymlinkOrReparseBlocked
	}
	root, err := os.OpenRoot(clean)
	if err != nil {
		return nil, err
	}
	rInfo, sErr := root.Stat(".")
	if sErr != nil || !os.SameFile(info, rInfo) {
		_ = root.Close()
		return nil, os.ErrInvalid
	}
	return root, nil
}

func openChildDirNoSymlink(parent *os.Root, seg string) (*os.Root, error) {
	if parent == nil || seg == "" || seg == "." || seg == ".." {
		return nil, os.ErrInvalid
	}
	info, err := parent.Lstat(seg)
	if err != nil {
		return nil, err
	}
	if isSymlinkOrReparseInfo(info) || !info.IsDir() {
		return nil, errSymlinkOrReparseBlocked
	}
	sub, err := parent.OpenRoot(seg)
	if err != nil {
		return nil, err
	}
	subInfo, sErr := sub.Stat(".")
	if sErr != nil || !os.SameFile(info, subInfo) {
		_ = sub.Close()
		return nil, os.ErrInvalid
	}
	return sub, nil
}

func ensureChildDirNoSymlink(parent *os.Root, seg string, perm os.FileMode) (*os.Root, error) {
	if parent == nil || seg == "" || seg == "." || seg == ".." {
		return nil, os.ErrInvalid
	}
	if _, err := parent.Lstat(seg); errors.Is(err, os.ErrNotExist) {
		if mkErr := parent.Mkdir(seg, perm); mkErr != nil && !errors.Is(mkErr, os.ErrExist) {
			return nil, mkErr
		}
	}
	return openChildDirNoSymlink(parent, seg)
}

func openRelDirNoSymlink(root *os.Root, rel string) (*os.Root, error) {
	if root == nil {
		return nil, os.ErrInvalid
	}
	cleanRel := filepath.ToSlash(filepath.Clean(rel))
	if cleanRel == "." || cleanRel == "" {
		return nil, os.ErrInvalid
	}
	segs := strings.Split(cleanRel, "/")
	cur := root
	var opened []*os.Root
	closeOpened := func() {
		for i := len(opened) - 1; i >= 0; i-- {
			_ = opened[i].Close()
		}
	}
	for _, seg := range segs {
		next, err := openChildDirNoSymlink(cur, seg)
		if err != nil {
			closeOpened()
			return nil, err
		}
		opened = append(opened, next)
		cur = next
	}
	for i := 0; i < len(opened)-1; i++ {
		_ = opened[i].Close()
	}
	return cur, nil
}

func openReplacedBucketRootsLocked(base, bucketName string, create bool) (appRoot, replacedRoot, bucketRoot *os.Root, err error) {
	baseClean := resolveAppDataDir(base)
	if baseClean == "" || bucketName == "" || bucketName == "." || bucketName == ".." {
		return nil, nil, nil, os.ErrInvalid
	}
	appRoot, err = openDirNoSymlinkAbs(baseClean)
	if err != nil {
		if create && errors.Is(err, os.ErrNotExist) {
			if mkErr := os.MkdirAll(baseClean, 0o700); mkErr != nil {
				return nil, nil, nil, mkErr
			}
			appRoot, err = openDirNoSymlinkAbs(baseClean)
		}
		if err != nil {
			return nil, nil, nil, err
		}
	}
	if create {
		replacedRoot, err = ensureChildDirNoSymlink(appRoot, "replaced", 0o700)
	} else {
		replacedRoot, err = openChildDirNoSymlink(appRoot, "replaced")
	}
	if err != nil {
		_ = appRoot.Close()
		return nil, nil, nil, err
	}
	if create {
		bucketRoot, err = ensureChildDirNoSymlink(replacedRoot, bucketName, 0o700)
	} else {
		bucketRoot, err = openChildDirNoSymlink(replacedRoot, bucketName)
	}
	if err != nil {
		_ = replacedRoot.Close()
		_ = appRoot.Close()
		return nil, nil, nil, err
	}
	return appRoot, replacedRoot, bucketRoot, nil
}

func replacedEntryTimestamp(name string, info os.FileInfo) time.Time {
	if tsStr, _, ok := strings.Cut(name, "-"); ok && tsStr != "" {
		if tsVal, err := strconv.ParseInt(tsStr, 10, 64); err == nil && tsVal >= 1_000_000_000_000 {
			return time.UnixMilli(tsVal)
		}
	}
	if info != nil {
		return info.ModTime()
	}
	return time.Time{}
}

func pruneReplacedDirInRootLocked(replacedRoot, bucketRoot *os.Root, bucketName, keepName string, now time.Time, removeIfEmpty bool) bool {
	if bucketRoot == nil {
		return false
	}
	names, err := readDirEntryNames(bucketRoot)
	if err != nil {
		return false
	}
	type candidate struct {
		name string
		ts   time.Time
	}
	expireBefore := now.Add(-replacedRetention)
	kept := make([]candidate, 0, len(names))
	for _, name := range names {
		info, iErr := bucketRoot.Lstat(name)
		if iErr != nil || isSymlinkOrReparseInfo(info) || info.IsDir() {
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		ts := replacedEntryTimestamp(name, info)
		if name != keepName && !ts.IsZero() && ts.Before(expireBefore) {
			_ = bucketRoot.Remove(name)
			continue
		}
		kept = append(kept, candidate{name: name, ts: ts})
	}
	if len(kept) > replacedMaxEntries {
		sort.Slice(kept, func(i, j int) bool {
			if !kept[i].ts.Equal(kept[j].ts) {
				return kept[i].ts.Before(kept[j].ts)
			}
			return kept[i].name < kept[j].name
		})
		excess := len(kept) - replacedMaxEntries
		for i := 0; i < excess; i++ {
			if kept[i].name == keepName {
				continue
			}
			_ = bucketRoot.Remove(kept[i].name)
		}
	}
	if removeIfEmpty && keepName == "" && replacedRoot != nil && bucketName != "" {
		if rem, rErr := readDirEntryNames(bucketRoot); rErr == nil && len(rem) == 0 {
			_ = bucketRoot.Close()
			_ = replacedRoot.Remove(bucketName)
			return true
		}
	}
	return false
}

// CleanupReplacedDirs prunes expired (>7 days) and excess (>64 per notebook)
// stashed inodes inside AppDataDir()/replaced/ and retries any pending archives.
func CleanupReplacedDirs() {
	CleanupReplacedDirsIn(AppDataDir())
}

// CleanupReplacedDirsIn is CleanupReplacedDirs scoped to appDataDir.
func CleanupReplacedDirsIn(appDataDir string) {
	base := resolveAppDataDir(appDataDir)
	retryPendingStashes(base)

	replacedStashMu.Lock()
	defer replacedStashMu.Unlock()

	appRoot, err := openDirNoSymlinkAbs(base)
	if err != nil {
		return
	}
	defer appRoot.Close()

	replacedRoot, err := openChildDirNoSymlink(appRoot, "replaced")
	if err != nil {
		return
	}
	defer replacedRoot.Close()

	names, err := readDirEntryNames(replacedRoot)
	if err != nil {
		return
	}
	now := time.Now()
	for _, bucketName := range names {
		bucketRoot, bErr := openChildDirNoSymlink(replacedRoot, bucketName)
		if bErr != nil {
			continue
		}
		closed := pruneReplacedDirInRootLocked(replacedRoot, bucketRoot, bucketName, "", now, true)
		if !closed {
			_ = bucketRoot.Close()
		}
	}
}

// MigrateLegacyReplacedDir silently moves any legacy regular files from
// <nbRoot>/.block-replaced/ (and bounded subdirs) into <AppDataDir()>/replaced/<notebookID>/
// and deletes empty legacy directories without touching unrecognized files.
func MigrateLegacyReplacedDir(nbRoot string) {
	MigrateLegacyReplacedDirIn(AppDataDir(), nbRoot)
}

// MigrateLegacyReplacedDirIn is MigrateLegacyReplacedDir scoped to appDataDir.
func MigrateLegacyReplacedDirIn(appDataDir, nbRoot string) {
	ctx, cancel := context.WithTimeout(context.Background(), legacyWalkTimeout)
	defer cancel()
	MigrateLegacyReplacedDirContext(ctx, appDataDir, nbRoot)
}

// MigrateLegacyReplacedDirContext runs bounded legacy .block-replaced migration under ctx.
func MigrateLegacyReplacedDirContext(ctx context.Context, appDataDir, nbRoot string) {
	cleanRoot := normalizeNotebookPath(nbRoot)
	if cleanRoot == "" {
		return
	}
	root, err := openDirNoSymlinkAbs(cleanRoot)
	if err != nil {
		return
	}
	defer root.Close()

	base := resolveAppDataDir(appDataDir)
	nbID := replacedBucketName(base, cleanRoot, root)

	type dirQueueItem struct {
		rel   string
		depth int
	}
	queue := []dirQueueItem{{rel: ".", depth: 0}}
	visitedDirs := 0
	migratedFiles := 0
	touchedDst := false

	for len(queue) > 0 && visitedDirs < legacyWalkMaxDirs && migratedFiles < legacyWalkMaxFiles {
		if ctx != nil && ctx.Err() != nil {
			break
		}
		cur := queue[0]
		queue = queue[1:]
		visitedDirs++

		var curRoot *os.Root
		var opened *os.Root
		if cur.rel == "." {
			curRoot = root
		} else {
			sub, sErr := openRelDirNoSymlink(root, cur.rel)
			if sErr != nil {
				continue
			}
			opened = sub
			curRoot = sub
		}

		// 1. Inspect <dir>/.block-replaced if present (without following symlinks/junctions).
		if linfo, lErr := curRoot.Lstat(".block-replaced"); lErr == nil && !isSymlinkOrReparseInfo(linfo) && linfo.IsDir() {
			if moved, ok := migrateOneLegacyReplacedDir(ctx, curRoot, base, nbID, legacyWalkMaxFiles-migratedFiles); moved > 0 {
				migratedFiles += moved
				if ok {
					touchedDst = true
				}
			}
		}

		// 2. Bounded scan of immediate subdirectories for nested legacy .block-replaced
		// or stale orphaned .block-*.tmp temp files left behind after crashes.
		names, rErr := readDirEntryNames(curRoot)
		if rErr == nil {
			now := time.Now()
			for _, name := range names {
				if ctx != nil && ctx.Err() != nil {
					break
				}
				if name == ".block-replaced" {
					continue
				}
				info, iErr := curRoot.Lstat(name)
				if iErr != nil || isSymlinkOrReparseInfo(info) {
					continue
				}
				if info.IsDir() {
					if cur.depth < legacyWalkMaxDepth && !isLegacyWalkSkippedDir(name) && len(queue)+visitedDirs < legacyWalkMaxDirs {
						nextRel := name
						if cur.rel != "." {
							nextRel = filepath.Join(cur.rel, name)
						}
						queue = append(queue, dirQueueItem{rel: nextRel, depth: cur.depth + 1})
					}
					continue
				}
				// Recover orphaned stash temp files only when NOT registered in activeConditionalTemps
				// AND unmodified for at least 10 minutes.
				if info.Mode().IsRegular() && isBlockStashTempName(name) &&
					!isActiveConditionalTemp(curRoot, name) &&
					now.Sub(info.ModTime()) >= orphanTempRecoverMinAge {
					original := name
					if parts := blockDetachedRe.FindStringSubmatch(name); parts != nil {
						// A crash between two exclusive renames can leave the only
						// copy here. Keep it beside the missing target for manual
						// recovery. A filename alone never authorizes restoration.
						target := parts[1]
						if target == "" || !filepath.IsLocal(target) || filepath.Base(target) != target {
							continue
						}
						current, err := curRoot.Lstat(target)
						if err != nil || !current.Mode().IsRegular() || isSymlinkOrReparseInfo(current) {
							continue
						}
						original = filepath.Join(cur.rel, target)
					}
					if stashReplacedInode(curRoot, cleanRoot, name, original) {
						migratedFiles++
						touchedDst = true
					}
				}
			}
		}

		if opened != nil {
			_ = opened.Close()
		}
	}

	if touchedDst {
		replacedStashMu.Lock()
		if appR, repR, buckR, rErr := openReplacedBucketRootsLocked(base, nbID, false); rErr == nil {
			closed := pruneReplacedDirInRootLocked(repR, buckR, nbID, "", time.Now(), false)
			if !closed {
				_ = buckR.Close()
			}
			_ = repR.Close()
			_ = appR.Close()
		}
		replacedStashMu.Unlock()
	}
}

func migrateOneLegacyReplacedDir(ctx context.Context, parentRoot *os.Root, base, nbID string, budget int) (int, bool) {
	if parentRoot == nil || budget <= 0 {
		return 0, false
	}
	legacyRoot, err := openChildDirNoSymlink(parentRoot, ".block-replaced")
	if err != nil {
		return 0, false
	}
	defer legacyRoot.Close()

	names, err := readDirEntryNames(legacyRoot)
	if err != nil {
		return 0, false
	}
	movedCount := 0
	ensuredDst := false
	for _, name := range names {
		if movedCount >= budget || (ctx != nil && ctx.Err() != nil) {
			break
		}
		if !isLegacyReplacedFileName(name) {
			continue
		}
		info, lErr := legacyRoot.Lstat(name)
		if lErr != nil || isSymlinkOrReparseInfo(info) || !info.Mode().IsRegular() {
			continue
		}

		replacedStashMu.Lock()
		appRoot, replacedRoot, dstRoot, dErr := openReplacedBucketRootsLocked(base, nbID, true)
		if dErr != nil {
			replacedStashMu.Unlock()
			return movedCount, ensuredDst
		}
		ensuredDst = true
		dstName := name
		picked := false
		for idx := 0; idx < 50; idx++ {
			cand := name
			if idx > 0 {
				cand = fmt.Sprintf("%s-%d", name, idx)
			}
			if _, sErr := dstRoot.Lstat(cand); errors.Is(sErr, os.ErrNotExist) {
				dstName = cand
				picked = true
				break
			}
		}
		if !picked {
			_ = dstRoot.Close()
			_ = replacedRoot.Close()
			_ = appRoot.Close()
			replacedStashMu.Unlock()
			continue
		}
		renErr := archiveReplacedFile(legacyRoot, name, dstRoot, dstName)
		if renErr == nil {
			_ = dstRoot.Close()
			_ = replacedRoot.Close()
			_ = appRoot.Close()
			replacedStashMu.Unlock()
			movedCount++
			continue
		}
		if runtime.GOOS != "windows" && isCrossDeviceErr(renErr) {
			moved := archiveCrossDevice(legacyRoot, name, dstRoot, dstName, nil)
			_ = dstRoot.Close()
			_ = replacedRoot.Close()
			_ = appRoot.Close()
			replacedStashMu.Unlock()
			if moved {
				movedCount++
			}
			continue
		}
		_ = dstRoot.Close()
		_ = replacedRoot.Close()
		_ = appRoot.Close()
		replacedStashMu.Unlock()
	}

	if rem, rErr := readDirEntryNames(legacyRoot); rErr == nil && len(rem) == 0 {
		_ = legacyRoot.Close()
		_ = parentRoot.Remove(".block-replaced")
	}
	return movedCount, ensuredDst
}

// A detached inode can still receive external saves. Only report the move
// complete after copying a stable snapshot and removing that same source.
func archiveCrossDevice(dir *os.Root, name string, dst *os.Root, dstName string, lease *activeTempLease) bool {
	src, info, err := OpenRootRegularNonBlockNoFollow(dir, name)
	if err != nil {
		return false
	}
	defer src.Close()
	if !copyArchiveSnapshot(src, dst, dstName, info.ModTime()) {
		return false
	}
	after, err := src.Stat()
	return err == nil && info.Size() == after.Size() && info.ModTime().Equal(after.ModTime()) &&
		removeConditionalTempIfUnused(dir, name, lease, info)
}

func copyArchiveSnapshot(src *os.File, dstRoot *os.Root, dstName string, mtime time.Time) bool {
	info, err := src.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	var (
		tmpName string
		tmpFile *os.File
	)
	for range 50 {
		cand := fmt.Sprintf(".migrate-%d-%d.tmp", os.Getpid(), opsSeq.Add(1))
		f, oErr := dstRoot.OpenFile(cand, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if oErr == nil {
			tmpName = cand
			tmpFile = f
			break
		}
		if !errors.Is(oErr, os.ErrExist) {
			return false
		}
	}
	if tmpFile == nil {
		return false
	}
	n, cErr := io.Copy(tmpFile, src)
	sErr := tmpFile.Sync()
	clErr := tmpFile.Close()
	if cErr != nil || n != info.Size() || sErr != nil || clErr != nil {
		_ = dstRoot.Remove(tmpName)
		return false
	}
	if !mtime.IsZero() {
		if dstLive := liveRootDirPath(dstRoot); dstLive != "" {
			if st, stErr := dstRoot.Lstat(tmpName); stErr == nil && !isSymlinkOrReparseInfo(st) && st.Mode().IsRegular() {
				_ = os.Chtimes(filepath.Join(dstLive, tmpName), mtime, mtime)
			}
		}
	}
	if renErr := dstRoot.Rename(tmpName, dstName); renErr != nil {
		_ = dstRoot.Remove(tmpName)
		return false
	}
	return true
}

// Preserve inode identity by default. Windows overrides this for cloud-backed
// notebooks, where a rename out of the sync root can block on a modal prompt.
var archiveReplacedFile = renameFileAcrossRoots

// stashReplacedInode archives the previous version under AppDataDir()/replaced/.
func stashReplacedInode(dir *os.Root, rootHint, tmpPath, relOrBaseName string) bool {
	return stashReplacedInodeWithHandoff(dir, rootHint, tmpPath, relOrBaseName, 0, time.Time{}, nil)
}

func stashReplacedInodeWithRetry(dir *os.Root, rootHint, tmpPath, relOrBaseName string, attempts int, queuedAt time.Time) bool {
	return stashReplacedInodeWithHandoff(dir, rootHint, tmpPath, relOrBaseName, attempts, queuedAt, nil)
}

func stashReplacedInodeWithHandoff(dir *os.Root, rootHint, tmpPath, relOrBaseName string, attempts int, queuedAt time.Time, lease *activeTempLease) bool {
	if dir == nil || tmpPath == "" {
		lease.release()
		return false
	}
	// If called without an owner lease (e.g. background patrol / pending retry),
	// never touch a temp file currently registered by an in-progress conditional write.
	if lease == nil || !lease.isHeld() {
		if isActiveConditionalTemp(dir, tmpPath) {
			return false
		}
	}
	touchFileMtimeNow(dir, tmpPath)

	appDir := AppDataDir()
	liveDir := liveRootDirPath(dir)
	nbID := replacedBucketName(appDir, rootHint, dir)
	now := time.Now()
	nowMs := now.UnixMilli()
	shortHash := conditionalSHA256Hex([]byte(relOrBaseName))
	if len(shortHash) > 8 {
		shortHash = shortHash[:8]
	}
	baseTag := fmt.Sprintf("%015d-%s-%s", nowMs, shortHash, sanitizeStashBase(filepath.Base(relOrBaseName)))

	replacedStashMu.Lock()
	appRoot, replacedRoot, dstRoot, err := openReplacedBucketRootsLocked(appDir, nbID, true)
	if err != nil {
		replacedStashMu.Unlock()
		enqueuePendingStash(appDir, liveDir, tmpPath, rootHint, relOrBaseName, attempts, queuedAt)
		lease.release()
		return false
	}

	var chosenName string
	for i := range 50 {
		candName := baseTag
		if i > 0 {
			candName = fmt.Sprintf("%s-%d", baseTag, i)
		}
		if _, err := dstRoot.Lstat(candName); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			break
		}
		err := archiveReplacedFile(dir, tmpPath, dstRoot, candName)
		if err == nil {
			chosenName = candName
			break
		}
		if runtime.GOOS != "windows" && isCrossDeviceErr(err) && archiveCrossDevice(dir, tmpPath, dstRoot, candName, lease) {
			chosenName = candName
		}
		break
	}
	if chosenName == "" {
		_ = dstRoot.Close()
		_ = replacedRoot.Close()
		_ = appRoot.Close()
		replacedStashMu.Unlock()
		enqueuePendingStash(appDir, liveDir, tmpPath, rootHint, relOrBaseName, attempts, queuedAt)
		lease.release()
		return false
	}
	closed := pruneReplacedDirInRootLocked(replacedRoot, dstRoot, nbID, chosenName, now, false)
	if !closed {
		_ = dstRoot.Close()
	}
	_ = replacedRoot.Close()
	_ = appRoot.Close()
	replacedStashMu.Unlock()
	lease.release()
	return true
}

func conditionalTempPrefix(kind string) string {
	return fmt.Sprintf(".block-%s-%d-%d", kind, os.Getpid(), opsSeq.Add(1))
}

// Both names are leaves in the same open directory. Neither the user-visible
// path nor a recovery path may replace an entry created by another writer.
func moveConditionalLeaf(dir *os.Root, from, to string) error {
	if !filepath.IsLocal(from) || filepath.Base(from) != from || from == "." ||
		!filepath.IsLocal(to) || filepath.Base(to) != to || to == "." {
		return os.ErrInvalid
	}
	return renameConditionalLeaf(dir, from, to)
}

func detachConditionalLeaf(dir *os.Root, base string) (string, *activeTempLease, error) {
	for range 50 {
		// Retain the target name even if the process dies before publication.
		// For a full-length leaf retain a matchable key without exceeding NAME_MAX.
		prefix := conditionalTempPrefix("old")
		name := prefix + "-name-" + base + ".tmp"
		if len(name) > 255 {
			name = prefix + "-sha256-" + conditionalSHA256Hex([]byte(base)) + ".tmp"
		}
		lease := acquireActiveConditionalTemp(dir, name)
		err := moveConditionalLeaf(dir, base, name)
		if err == nil {
			return name, lease, nil
		}
		lease.release()
		if !errors.Is(err, os.ErrExist) {
			return "", nil, err
		}
	}
	return "", nil, os.ErrExist
}

func preserveExternalConflictInDir(dir *os.Root, tmpPath, baseName, hashHex string) error {
	ext := filepath.Ext(baseName)
	stem := strings.TrimSuffix(baseName, ext)
	if ext == "" {
		ext = ".md"
	}
	short := hashHex
	if len(short) > 8 {
		short = short[:8]
	}
	if short == "" {
		short = "unknown"
	}
	for i := range 100 {
		suffix := ""
		if i > 0 {
			suffix = fmt.Sprintf("-%d", i)
		}
		cand := fmt.Sprintf("%s.conflict-external-%s%s%s", stem, short, suffix, ext)
		err := moveConditionalLeaf(dir, tmpPath, cand)
		if err == nil {
			return fmt.Errorf(theme.Tr("已保留冲突副本 %s", "Conflict copy saved as %s"), cand)
		}
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	return fmt.Errorf(theme.Tr("无法恢复文件，请检查 %s", "Could not restore file. Check %s"), tmpPath)
}

func restoreConditionalLeaf(dir *os.Root, tmpPath, base, hash string) error {
	if err := moveConditionalLeaf(dir, tmpPath, base); err != nil {
		return errors.Join(err, preserveExternalConflictInDir(dir, tmpPath, base, hash))
	}
	return nil
}

func sameInodeInDir(dir *os.Root, path string, want os.FileInfo) bool {
	if want == nil || path == "" {
		return false
	}
	cur, err := dir.Lstat(path)
	if err != nil {
		return false
	}
	return os.SameFile(want, cur)
}

// PendingNoteWrite owns the staged inode and the exact displaced file until
// the batch commits or rolls back. Keeping the file open prevents inode reuse.
type PendingNoteWrite struct {
	dir            *os.Root
	rootHint, name string
	info, oldInfo  os.FileInfo
	pin, oldPin    *os.File
	hash, oldHash  string
	old            string
	oldLease       *activeTempLease
	allowNoop      bool
}

// Matches reports whether the read-back file is the one actually published.
func (w *PendingNoteWrite) Matches(info os.FileInfo) bool {
	return info != nil && info.Mode().IsRegular() && os.SameFile(info, w.info)
}

// Commit releases the pending write and archives the displaced inode.
func (w *PendingNoteWrite) Commit() {
	defer w.dir.Close()
	w.commit()
}

func (w *PendingNoteWrite) commit() {
	_ = w.pin.Close()
	if w.old != "" {
		same := sameInodeInDir(w.dir, w.old, w.oldInfo)
		_ = w.oldPin.Close()
		if !same {
			w.oldLease.release()
			return
		}
		stashReplacedInodeWithHandoff(w.dir, w.rootHint, w.old, w.name, 0, time.Time{}, w.oldLease)
	}
}

// Rollback restores only a publication that is still ours.
func (w *PendingNoteWrite) Rollback() error {
	defer w.dir.Close()
	defer lockConditionalWritePath(w.dir.Name(), filepath.Base(w.name))()
	return w.rollback()
}

// The file actually displaced may itself be a racing save. Check that
// exact inode and its full digest, not the version expected before the swap.
func (w *PendingNoteWrite) restoreOld() error {
	base := filepath.Base(w.name)
	if w.oldInfo == nil || w.oldHash == "" {
		return w.preserveOld("")
	}
	_, hash, err := digestInDir(w.dir, w.old, w.oldInfo)
	if err != nil || hash != w.oldHash || !sameInodeInDir(w.dir, w.old, w.oldInfo) {
		return errors.Join(errors.New(theme.Tr("回滚副本已变化", "Rollback copy changed")), err, w.preserveOld(hash))
	}
	if err := restoreConditionalLeaf(w.dir, w.old, base, hash); err != nil {
		return err
	}
	if !sameInodeInDir(w.dir, base, w.oldInfo) {
		return errors.New(theme.Tr("恢复时目标文件已变化", "Target changed during restoration"))
	}
	return nil
}

func (w *PendingNoteWrite) preserveOld(hash string) error {
	if w.old == "" {
		return nil
	}
	if !sameInodeInDir(w.dir, w.old, w.oldInfo) {
		return fmt.Errorf(theme.Tr("回滚副本已丢失或被替换，请检查 %s", "Rollback copy missing or replaced. Check %s"), w.old)
	}
	return preserveExternalConflictInDir(w.dir, w.old, filepath.Base(w.name), hash)
}

func (w *PendingNoteWrite) rollback() error {
	defer w.pin.Close()
	if w.oldPin != nil {
		defer w.oldPin.Close()
	}
	defer w.oldLease.release()
	dir, base := w.dir, filepath.Base(w.name)
	conflict := errors.New(theme.Tr("回滚时文件已变化", "File changed during rollback"))
	// Do not disturb an already replaced or edited target. This check is only
	// a fast refusal. The decision is made on the actual detached inode below.
	if !sameInodeInDir(dir, base, w.info) || w.old != "" && !sameInodeInDir(dir, w.old, w.oldInfo) {
		return errors.Join(conflict, w.preserveOld(w.oldHash))
	}
	if _, hash, err := digestInDir(dir, base, w.info); err != nil || hash != w.hash {
		return errors.Join(conflict, err, w.preserveOld(w.oldHash))
	}
	moved, lease, err := detachConditionalLeaf(dir, base)
	if err != nil {
		return errors.Join(err, w.preserveOld(w.oldHash))
	}
	defer lease.release()
	_, hash, err := digestInDir(dir, moved, w.info)
	if err != nil || hash != w.hash || !sameInodeInDir(dir, moved, w.info) {
		return errors.Join(conflict, err, restoreConditionalLeaf(dir, moved, base, hash), w.preserveOld(w.oldHash))
	}
	// A third writer may have claimed base during verification. Never displace
	// it. Keep the detached inode recoverable for late writes via an open fd.
	if w.old != "" {
		err = w.restoreOld()
		if err != nil && !errors.Is(err, os.ErrExist) {
			// If the old copy became unavailable, avoid leaving a hole.
			// A concurrent replacement still wins the exclusive rename.
			return errors.Join(err, restoreConditionalLeaf(dir, moved, base, hash))
		}
	}
	stashReplacedInodeWithHandoff(dir, w.rootHint, moved, w.name, 0, time.Time{}, lease)
	return err
}

// WriteNoteConditionalAt writes content to name inside root, enforcing create-only
// (*expectedSHA256 == "") or conditional overwrite (*expectedSHA256 == prior SHA-256).
func WriteNoteConditionalAt(root *os.Root, name, content string, expectedSHA256 *string, errConflict error) (bool, error) {
	return writeNoteConditionalAt(root, name, content, expectedSHA256, errConflict, nil)
}

// WriteNoteForBatchAt returns nil on a no-op. A non-nil result must be
// committed or rolled back, including when post-publication checks failed.
func WriteNoteForBatchAt(root *os.Root, name, content, expectedSHA256 string, errConflict error) (*PendingNoteWrite, error) {
	pending := new(PendingNoteWrite)
	written, err := writeNoteConditionalAt(root, name, content, &expectedSHA256, errConflict, pending)
	if !written {
		return nil, err
	}
	return pending, err
}

func writeNoteConditionalAt(root *os.Root, name, content string, expectedSHA256 *string, errConflict error, pending *PendingNoteWrite) (bool, error) {
	if root == nil {
		return false, errors.New(theme.Tr("无效的笔记根目录", "Invalid notebook root"))
	}
	parent := filepath.Dir(name)
	requireExisting := expectedSHA256 != nil && *expectedSHA256 != ""
	if !requireExisting {
		if err := root.MkdirAll(parent, 0o755); err != nil {
			return false, err
		}
	}
	dir, err := root.OpenRoot(parent)
	if err != nil {
		if requireExisting && errors.Is(err, os.ErrNotExist) {
			return false, errConflict
		}
		return false, err
	}

	defer func() {
		if pending == nil || pending.dir == nil {
			_ = dir.Close()
		}
	}()
	base := filepath.Base(name)
	defer lockConditionalWritePath(dir.Name(), base)()
	if expectedSHA256 == nil {
		if err := writeBytesAtomicIn(dir, base, []byte(content), true); err != nil {
			return false, err
		}
		return true, nil
	}

	var before os.FileInfo
	if requireExisting {
		before, err = dir.Lstat(base)
		if errors.Is(err, os.ErrNotExist) || err == nil && !before.Mode().IsRegular() {
			return false, errConflict
		}
		if err != nil {
			return false, err
		}
		_, hash, err := digestInDir(dir, base, before)
		if err != nil {
			return false, err
		}
		if hash == conditionalSHA256Hex([]byte(content)) {
			return false, nil
		}
		if hash != *expectedSHA256 {
			return false, errConflict
		}
	}

	w := &PendingNoteWrite{dir: dir, rootHint: root.Name(), name: name, allowNoop: true}
	_, _, published, err := w.stageAndPublish(strings.NewReader(content), before, *expectedSHA256, errConflict, errConflict)
	// Another writer supplied the requested bytes during staging. Give
	// that exact file back before acknowledging the operation as a no-op.
	if published && err != nil && w.oldHash == w.hash {
		if rollbackErr := w.rollback(); rollbackErr != nil {
			return false, errors.Join(err, rollbackErr)
		}
		return false, nil
	}
	if published && pending != nil {
		*pending = *w
		return true, err
	}
	return w.finishSingle(published, err)
}

func (w *PendingNoteWrite) finishSingle(published bool, err error) (bool, error) {
	if !published {
		return false, err
	}
	if err != nil {
		return false, errors.Join(err, w.rollback())
	}
	w.commit()
	return true, nil
}

// digestInDir checks the full descriptor without retaining the previous
// document. Its SHA-256 is also used to preserve a racing external version.
func digestInDir(dir *os.Root, name string, expectedInfo os.FileInfo) (int64, string, error) {
	f, info, err := OpenRootRegularNonBlockNoFollow(dir, name)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	if expectedInfo != nil && !os.SameFile(info, expectedInfo) {
		return 0, "", errNotRegularFile
	}
	return digestConditionalFile(f, info)
}

func digestConditionalFile(f *os.File, info os.FileInfo) (int64, string, error) {
	fp, sum := fnv.New64a(), sha256.New()
	n, err := io.Copy(io.MultiWriter(fp, sum), f)
	if err != nil {
		return 0, "", err
	}
	after, err := f.Stat()
	if err != nil {
		return 0, "", err
	}
	if n != info.Size() || n != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		return 0, "", errors.New(theme.Tr("校验时文件发生变化", "File changed during verification"))
	}
	return int64(fp.Sum64()), fmt.Sprintf("%x", sum.Sum(nil)), nil
}

// WriteNoteConditionalFingerprint resolves an ordinary user-opened symlink
// before using the same checked swap and rollback as other editable files.
func WriteNoteConditionalFingerprint(path, content string, expected int64) (int64, os.FileInfo, string, error) {
	target := path
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSymlink != 0 {
		target, err = filepath.EvalSymlinks(path)
		if err != nil {
			return 0, nil, "", err
		}
	}
	fp, info, id, err := WriteStreamConditionalFingerprintChecked(target, strings.NewReader(content), expected, nil)
	if err != nil {
		return 0, nil, "", err
	}
	NotifySearchIndexFileChanged(path, []byte(content))
	// A tab opened through a link is bound to the link, not the swapped target.
	if target != path || info == nil {
		info, _ = os.Lstat(path)
		id = ""
		if info != nil {
			id = FileIdentityToken(info, nil)
		}
	}
	if id == "" && info != nil {
		id = PathIdentity(path)
	}
	return fp, info, id, nil
}

// ReadNoteInRoot reads a regular Markdown note strictly confined inside confineRoot
// via os.Root + O_NONBLOCK|O_NOFOLLOW, verifying both the root directory identity
// (expectedRootInfo) and target file identity (expectedInfo).
func ReadNoteInRoot(confineRoot, confineRel string, expectedRootInfo, expectedInfo os.FileInfo) (string, int64, error) {
	if strings.TrimSpace(confineRoot) == "" {
		return "", 0, errors.New(theme.Tr("无效的受限目录", "Invalid confined directory"))
	}
	cleanRel := filepath.Clean(confineRel)
	if cleanRel == "." || !filepath.IsLocal(cleanRel) {
		return "", 0, errors.New(theme.Tr("目标路径超出允许范围", "Target path escapes allowed directory"))
	}
	root, err := os.OpenRoot(confineRoot)
	if err != nil {
		return "", 0, err
	}
	defer root.Close()

	if expectedRootInfo != nil {
		rInfo, _, rErr := RootDirIdentityToken(root)
		if rErr != nil || !os.SameFile(rInfo, expectedRootInfo) {
			return "", 0, errors.New(theme.Tr("受限目录身份已变化", "Confined root directory identity changed"))
		}
	}
	if err := verifyNoSymlinkPathInRoot(root, cleanRel); err != nil {
		return "", 0, err
	}

	f, info, err := OpenRootRegularNonBlockNoFollow(root, cleanRel)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()

	if expectedInfo != nil && !os.SameFile(info, expectedInfo) {
		return "", 0, errors.New(theme.Tr("目标文件身份已变化", "Target file identity changed"))
	}
	return readVerifiedNote(f, info)
}

// ReadNoteChecked reads a regular Markdown note without following a leaf symlink,
// verifying that the opened descriptor still matches expectedInfo.
func ReadNoteChecked(path string, expectedInfo os.FileInfo) (string, int64, error) {
	f, info, err := OpenRegularNonBlockNoFollow(path)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()

	if expectedInfo != nil && !os.SameFile(info, expectedInfo) {
		return "", 0, errors.New(theme.Tr("目标文件身份已变化", "Target file identity changed"))
	}
	return readVerifiedNote(f, info)
}

// WriteNoteConditionalFingerprintInRoot atomically writes content to confineRel strictly
// inside confineRoot via os.Root, refusing symlinks and aborting if either the confined
// root directory identity, target file's inode identity, or content fingerprint changed.
func WriteNoteConditionalFingerprintInRoot(confineRoot, confineRel, content string, expected int64, expectedRootInfo, expectedInfo os.FileInfo) (int64, os.FileInfo, string, error) {
	data := []byte(content)
	fp, info, id, err := WriteBytesConditionalFingerprintInRoot(confineRoot, confineRel, data, expected, expectedRootInfo, expectedInfo)
	if err == nil {
		NotifySearchIndexFileChanged(filepath.Join(confineRoot, confineRel), data)
	}
	return fp, info, id, err
}

// WriteNoteConditionalFingerprintChecked atomically writes content to path without
// following a final-component symlink, aborting if either the target file's inode
// identity (expectedInfo) or content fingerprint (expected) changed.
func WriteNoteConditionalFingerprintChecked(path, content string, expected int64, expectedInfo os.FileInfo) (int64, os.FileInfo, string, error) {
	data := []byte(content)
	fp, info, id, err := WriteBytesConditionalFingerprintChecked(path, data, expected, expectedInfo)
	if err == nil {
		NotifySearchIndexFileChanged(path, data)
	}
	return fp, info, id, err
}

// WriteBytesConditionalFingerprintInRoot atomically writes raw bytes to confineRel
// strictly inside confineRoot via os.Root, enforcing root identity, regular-file,
// inode-identity, and fingerprint checks before and after swap.
func WriteBytesConditionalFingerprintInRoot(confineRoot, confineRel string, data []byte, expected int64, expectedRootInfo, expectedInfo os.FileInfo) (int64, os.FileInfo, string, error) {
	return WriteStreamConditionalFingerprintInRoot(confineRoot, confineRel, bytes.NewReader(data), expected, expectedRootInfo, expectedInfo)
}

// WriteStreamConditionalFingerprintInRoot stages a full snapshot without materializing a byte slice.
func WriteStreamConditionalFingerprintInRoot(confineRoot, confineRel string, data io.WriterTo, expected int64, expectedRootInfo, expectedInfo os.FileInfo) (int64, os.FileInfo, string, error) {
	if strings.TrimSpace(confineRoot) == "" {
		return 0, nil, "", errors.New(theme.Tr("无效的受限目录", "Invalid confined directory"))
	}
	cleanRel := filepath.Clean(confineRel)
	if cleanRel == "." || !filepath.IsLocal(cleanRel) {
		return 0, nil, "", errors.New(theme.Tr("目标路径超出允许范围", "Target path escapes allowed directory"))
	}
	root, err := os.OpenRoot(confineRoot)
	if err != nil {
		return 0, nil, "", err
	}
	defer root.Close()

	if expectedRootInfo != nil {
		rInfo, _, rErr := RootDirIdentityToken(root)
		if rErr != nil || !os.SameFile(rInfo, expectedRootInfo) {
			return 0, nil, "", errors.New(theme.Tr("受限目录身份已变化，未覆盖", "Confined root directory identity changed and was not overwritten"))
		}
	}
	if err := verifyNoSymlinkPathInRoot(root, cleanRel); err != nil {
		return 0, nil, "", errors.New(theme.Tr("目标文件身份已变化，未覆盖", "Target file identity changed and was not overwritten"))
	}

	parent := filepath.Dir(cleanRel)
	dir := root
	if parent != "." && parent != "" {
		sub, err := root.OpenRoot(parent)
		if err != nil {
			return 0, nil, "", err
		}
		defer sub.Close()
		dir = sub
	}
	return writeStreamConditionalFingerprintInDir(dir, confineRoot, filepath.Base(cleanRel), data, expected, expectedInfo)
}

// WriteBytesConditionalFingerprintChecked atomically writes raw bytes to path without
// following a final-component symlink, enforcing regular-file, inode-identity, and
// fingerprint checks before and after swap.
func WriteBytesConditionalFingerprintChecked(path string, data []byte, expected int64, expectedInfo os.FileInfo) (int64, os.FileInfo, string, error) {
	return WriteStreamConditionalFingerprintChecked(path, bytes.NewReader(data), expected, expectedInfo)
}

// WriteStreamConditionalFingerprintChecked stages a full snapshot without materializing a byte slice.
func WriteStreamConditionalFingerprintChecked(path string, data io.WriterTo, expected int64, expectedInfo os.FileInfo) (int64, os.FileInfo, string, error) {
	clean := filepath.Clean(path)
	dir, err := os.OpenRoot(filepath.Dir(clean))
	if err != nil {
		return 0, nil, "", err
	}
	defer dir.Close()
	return writeStreamConditionalFingerprintInDir(dir, "", filepath.Base(clean), data, expected, expectedInfo)
}

func writeStreamConditionalFingerprintInDir(dir *os.Root, rootHint, base string, data io.WriterTo, expected int64, expectedInfo os.FileInfo) (int64, os.FileInfo, string, error) {
	conflictErr := errors.New(theme.Tr("磁盘上的文件已修改，未覆盖", "The file changed on disk and was not overwritten"))
	identityErr := errors.New(theme.Tr("目标文件身份已变化，未覆盖", "Target file identity changed and was not overwritten"))

	unlockPath := lockConditionalWritePath(dir.Name(), base)
	defer unlockPath()

	linfo, err := dir.Lstat(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil, "", conflictErr
		}
		return 0, nil, "", err
	}
	if !linfo.Mode().IsRegular() {
		return 0, nil, "", identityErr
	}
	if expectedInfo != nil && !os.SameFile(linfo, expectedInfo) {
		return 0, nil, "", identityErr
	}
	currentFP, currentHash, rErr := digestInDir(dir, base, linfo)
	if rErr != nil {
		if errors.Is(rErr, errNotRegularFile) {
			return 0, nil, "", identityErr
		}
		return 0, nil, "", rErr
	}
	if currentFP != expected {
		return 0, nil, "", conflictErr
	}

	w := &PendingNoteWrite{dir: dir, rootHint: rootHint, name: base}
	newFP, id, published, err := w.stageAndPublish(data, linfo, currentHash, conflictErr, identityErr)
	if _, err := w.finishSingle(published, err); err != nil {
		return 0, nil, "", err
	}
	return newFP, w.info, id, nil
}

func (w *PendingNoteWrite) stageAndPublish(data io.WriterTo, before os.FileInfo, expected string, conflictErr, identityErr error) (int64, string, bool, error) {
	dir, base := w.dir, filepath.Base(w.name)
	perm := os.FileMode(0o644)
	if before != nil {
		perm = before.Mode().Perm()
	}
	var (
		tmpPath  string
		tmpFile  *os.File
		leaseTmp *activeTempLease
	)
	for range 100 {
		candidate := conditionalTempPrefix("tmp") + ".tmp"
		candLease := acquireActiveConditionalTemp(dir, candidate)
		f, openErr := dir.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if openErr == nil {
			tmpPath = candidate
			tmpFile = f
			leaseTmp = candLease
			break
		}
		candLease.release()
		if !errors.Is(openErr, os.ErrExist) {
			return 0, "", false, openErr
		}
	}
	if tmpFile == nil {
		return 0, "", false, errors.New(theme.Tr("无法创建临时文件", "Cannot allocate temporary file"))
	}

	var (
		ourTmpInfo os.FileInfo
		ourTmpID   string
	)
	consumed := false
	defer func() {
		if w.old == tmpPath {
			return // The displaced inode and lease now belong to w.
		}
		if !consumed && sameInodeInDir(dir, tmpPath, ourTmpInfo) {
			_ = dir.Remove(tmpPath)
		}
		leaseTmp.release()
	}()

	ourTmpInfo, _ = tmpFile.Stat()
	// Rope chunks can be only a few bytes long. Buffer the system calls,
	// fingerprint the actual encoded bytes, and verify the staged file before
	// any exchange. A short or failed write leaves the original in place.
	fp, hash := fnv.New64a(), sha256.New()
	out := bufio.NewWriterSize(io.MultiWriter(tmpFile, fp, hash), 64<<10)
	written, writeErr := data.WriteTo(out)
	if writeErr != nil {
		_ = tmpFile.Close()
		return 0, "", false, writeErr
	}
	if err := out.Flush(); err != nil {
		_ = tmpFile.Close()
		return 0, "", false, err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return 0, "", false, err
	}
	st, stErr := tmpFile.Stat()
	if stErr != nil || !st.Mode().IsRegular() {
		_ = tmpFile.Close()
		if stErr != nil {
			return 0, "", false, stErr
		}
		return 0, "", false, identityErr
	}
	ourTmpInfo = st
	if st.Size() != written {
		_ = tmpFile.Close()
		return 0, "", false, io.ErrShortWrite
	}
	ourTmpID = FileIdentityToken(ourTmpInfo, tmpFile)
	if err := tmpFile.Close(); err != nil {
		return 0, "", false, err
	}
	newFP := int64(fp.Sum64())
	if stagedFP, stagedHash, readErr := digestInDir(dir, tmpPath, ourTmpInfo); readErr != nil {
		return 0, "", false, readErr
	} else if stagedFP != newFP || stagedHash != fmt.Sprintf("%x", hash.Sum(nil)) {
		return 0, "", false, errors.New(theme.Tr("暂存内容校验失败，未覆盖原文件", "Staged file verification failed. Original unchanged."))
	}
	// Verify tmpPath still names our exact staged temp file before publishing.
	if !sameInodeInDir(dir, tmpPath, ourTmpInfo) {
		return 0, "", false, conflictErr
	}

	pin, info, err := OpenRootRegularNonBlockNoFollow(dir, tmpPath)
	if err != nil {
		return 0, "", false, err
	}
	if !os.SameFile(info, ourTmpInfo) {
		_ = pin.Close()
		return 0, "", false, identityErr
	}
	w.pin, w.info, w.hash = pin, ourTmpInfo, fmt.Sprintf("%x", hash.Sum(nil))
	published, err := w.publish(tmpPath, leaseTmp, before, expected, conflictErr, identityErr)
	consumed = published
	if !published {
		_ = pin.Close()
		return 0, "", false, err
	}
	if !sameInodeInDir(dir, base, w.info) {
		return 0, "", true, errors.Join(conflictErr, err)
	}
	if file, oErr := dir.Open("."); oErr == nil {
		_ = file.Sync()
		_ = file.Close()
	}
	return newFP, ourTmpID, true, err
}

func (w *PendingNoteWrite) publish(tmpPath string, lease *activeTempLease, before os.FileInfo, expected string, conflictErr, identityErr error) (bool, error) {
	dir, base := w.dir, filepath.Base(w.name)
	if before == nil {
		err := moveConditionalLeaf(dir, tmpPath, base)
		if errors.Is(err, os.ErrExist) {
			if _, hash, e := digestInDir(dir, base, nil); e == nil && hash == w.hash {
				return false, nil
			}
			return false, conflictErr
		}
		return err == nil, err
	}
	swapped, err := swapFilesInDir(dir, tmpPath, base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, conflictErr
		}
		return false, err
	}
	if swapped {
		w.old, w.oldLease = tmpPath, lease
	} else {
		w.old, w.oldLease, err = detachConditionalLeaf(dir, base)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return false, conflictErr
			}
			return false, err
		}
	}

	// Keep the displaced inode pinned until the write is resolved, even if
	// it differs from before. Reopening by name alone permits inode reuse.
	var readErr error
	w.oldPin, w.oldInfo, readErr = OpenRootRegularNonBlockNoFollow(dir, w.old)
	if readErr == nil {
		_, w.oldHash, readErr = digestConditionalFile(w.oldPin, w.oldInfo)
	}
	switch {
	case readErr != nil:
		err = readErr
	case !os.SameFile(w.oldInfo, before) || !sameInodeInDir(dir, w.old, w.oldInfo):
		err = identityErr
	case w.oldHash != expected:
		err = conflictErr
	}
	if swapped {
		return true, err
	}
	if err == nil {
		if !sameInodeInDir(dir, tmpPath, w.info) {
			err = identityErr
		} else if err = moveConditionalLeaf(dir, tmpPath, base); err == nil {
			return true, nil
		} else if errors.Is(err, os.ErrExist) {
			err = conflictErr
		}
	}
	defer w.oldLease.release()
	if w.oldPin != nil {
		defer w.oldPin.Close()
	}
	restoreErr := w.restoreOld()
	if restoreErr == nil && w.oldHash == w.hash && w.oldHash != expected && w.allowNoop {
		return false, nil
	}
	return false, errors.Join(err, restoreErr)
}
