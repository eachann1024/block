package files

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"block/internal/model"
)

const treeSnapshotVersion = 2

type treeSnapshotFile struct {
	Version int               `json:"version"`
	Folder  string            `json:"folder"`
	OptsKey string            `json:"opts_key"`
	Entries []model.FileEntry `json:"entries"`
}

func treeSnapshotPath(dataDir, folder string) string {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = AppDataDir()
	}
	clean := filepath.Clean(folder)
	sum := sha256.Sum256([]byte(clean))
	name := "tree-" + hex.EncodeToString(sum[:8]) + ".json"
	return filepath.Join(dir, "cache", name)
}

// TreeSnapshotOptsKey returns a stable fingerprint of ScanOptions for tree snapshot validation.
func TreeSnapshotOptsKey(opts ScanOptions) string {
	return searchOptsFingerprint(opts)
}

// LoadTreeSnapshot reads the cached file tree for folder when it matches opts.
// Returns (entries, true) on cache hit; misses and corrupt files quietly return (nil, false).
func LoadTreeSnapshot(dataDir, folder string, opts ScanOptions) ([]model.FileEntry, bool) {
	if strings.TrimSpace(folder) == "" {
		return nil, false
	}
	clean := filepath.Clean(folder)
	raw, err := os.ReadFile(treeSnapshotPath(dataDir, clean))
	if err != nil || len(raw) == 0 {
		return nil, false
	}
	var snap treeSnapshotFile
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, false
	}
	if snap.Version != treeSnapshotVersion || snap.Folder != clean || snap.OptsKey != TreeSnapshotOptsKey(opts) {
		return nil, false
	}
	return snap.Entries, true
}

// One writer per cache path. A busy writer keeps only the newest pending
// tree. Directory scans and re-sorts publish immutable entry slices.
var treeWrites = struct {
	sync.Mutex
	pending map[string]*treeSnapshotFile
}{pending: make(map[string]*treeSnapshotFile)}

// SaveTreeSnapshotAsync persists entries for folder in a background goroutine so
// the next launch can populate the sidebar tree immediately before a full disk walk.
func SaveTreeSnapshotAsync(dataDir, folder string, opts ScanOptions, entries []model.FileEntry) {
	if strings.TrimSpace(folder) == "" {
		return
	}
	clean := filepath.Clean(folder)
	path := treeSnapshotPath(dataDir, clean)
	snap := &treeSnapshotFile{
		Version: treeSnapshotVersion,
		Folder:  clean,
		OptsKey: TreeSnapshotOptsKey(opts),
		Entries: entries,
	}
	treeWrites.Lock()
	_, running := treeWrites.pending[path]
	treeWrites.pending[path] = snap
	treeWrites.Unlock()
	if !running {
		go writeTreeSnapshots(path)
	}
}

func writeTreeSnapshots(path string) {
	for {
		treeWrites.Lock()
		snap := treeWrites.pending[path]
		if snap == nil {
			delete(treeWrites.pending, path)
			treeWrites.Unlock()
			return
		}
		// Keep the key while writing so a new request can't start a second writer.
		treeWrites.pending[path] = nil
		treeWrites.Unlock()

		if raw, err := json.Marshal(snap); err == nil {
			_ = WriteFileAtomic(path, raw, 0o600)
		}
	}
}
