package files

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"block/internal/model"
	"block/internal/theme"
)

const maxScanDepth = 256

// ScanOptions configures directory filtering and custom sibling ordering.
type ScanOptions struct {
	HideNonMarkdown bool
	HideAssets      bool
	ShowHidden      bool
	AssetsFolder    string
	IgnoredDirs     map[string]struct{}
	FileOrder       map[string][]string
	SortMode        model.TreeSortMode
}

var ignoredCommonNames = map[string]bool{
	"node_modules": true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"__pycache__":  true,
	".next":        true,
	".nuxt":        true,
	".venv":        true,
	"venv":         true,
}

var markdownExtensions = map[string]bool{
	"md":       true,
	"markdown": true,
	"mdown":    true,
	"mkd":      true,
	"mkdn":     true,
	"mdwn":     true,
	"mdtxt":    true,
	"mdtext":   true,
	"mdx":      true,
}

// IsMarkdown reports whether name has a supported Markdown file extension.
func IsMarkdown(name string) bool {
	if spec, ok := MatchPath(name); ok && spec.RendererKind == RendererMarkdown {
		return true
	}
	return markdownExtension(name) != ""
}

// MarkdownExtensions returns the sorted dot-prefixed Markdown file extensions
// recognized by Block (e.g. ".markdown", ".md", ".mdx").
func MarkdownExtensions() []string {
	seen := make(map[string]struct{}, len(markdownExtensions))
	for ext := range markdownExtensions {
		seen["."+ext] = struct{}{}
	}
	for _, spec := range DefaultFileTypeRegistry().AllFormats() {
		if spec.RendererKind != RendererMarkdown {
			continue
		}
		for _, bare := range spec.Extensions {
			if bare != "" {
				seen["."+bare] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for ext := range seen {
		out = append(out, ext)
	}
	sort.Strings(out)
	return out
}

// HasHiddenExtension reports whether name uses the canonical ".md" extension
// that Block hides in note titles and auto-preserves on rename. Variant
// Markdown extensions (e.g. ".mdx", ".markdown") stay visible to avoid
// collisions with sibling ".md" notes.
func HasHiddenExtension(name string) bool {
	ext := filepath.Ext(name)
	return strings.EqualFold(ext, ".md") && len(name) > len(ext)
}

// DisplayName returns the user-facing title for a file name, stripping only
// the canonical ".md" extension while keeping other extensions visible.
func DisplayName(name string) string {
	if HasHiddenExtension(name) {
		return strings.TrimSuffix(name, filepath.Ext(name))
	}
	return name
}

func markdownExtension(name string) string {
	ext := filepath.Ext(name)
	if markdownExtensions[strings.ToLower(strings.TrimPrefix(ext, "."))] {
		return ext
	}
	return ""
}

func isCommonIgnoredName(name string) bool {
	if strings.HasPrefix(name, "~$") {
		return true
	}
	if ignoredCommonNames[name] {
		return true
	}
	return strings.EqualFold(name, "thumbs.db") ||
		strings.EqualFold(name, "desktop.ini") ||
		strings.EqualFold(name, ".ds_store")
}

var allowedConfigDotfiles = map[string]bool{
	".env":            true,
	".htaccess":       true,
	".justfile":       true,
	".editorconfig":   true,
	".gitignore":      true,
	".gitattributes":  true,
	".gitmodules":     true,
	".gitconfig":      true,
	".gitkeep":        true,
	".dockerignore":   true,
	".npmignore":      true,
	".prettierignore": true,
	".eslintignore":   true,
	".cursorignore":   true,
	".hgignore":       true,
	".ignore":         true,
	".vscodeignore":   true,
	".helmignore":     true,
	".gcloudignore":   true,
	".cfignore":       true,
	".npmrc":          true,
	".yarnrc":         true,
	".pypirc":         true,
	".flake8":         true,
	".pylintrc":       true,
	".coveragerc":     true,
	".wgetrc":         true,
	".curlrc":         true,
	".prettierrc":     true,
	".eslintrc":       true,
	".babelrc":        true,
	".clang-tidy":     true,
	".tmux.conf":      true,
	".zprofile":       true,
	".zshenv":         true,
	".zlogin":         true,
	".zshrc":          true,
	".bashrc":         true,
	".bash_aliases":   true,
	".bash_logout":    true,
	".profile":        true,
}

func isAllowedConfigDotfile(name string) bool {
	if !strings.HasPrefix(name, ".") {
		return false
	}
	low := strings.ToLower(name)
	if allowedConfigDotfiles[low] {
		return true
	}
	if strings.HasPrefix(low, ".env.") && len(low) > len(".env.") &&
		!strings.HasSuffix(low, ".swp") && !strings.HasSuffix(low, "~") {
		return true
	}
	return false
}

func isBlockTempFileName(name string) bool {
	return strings.HasPrefix(name, ".block-") && strings.HasSuffix(name, ".tmp")
}

func isIgnoredFile(name string, opts ScanOptions) bool {
	if isCommonIgnoredName(name) || isBlockTempFileName(name) {
		return true
	}
	if !strings.HasPrefix(name, ".") {
		return false
	}
	if opts.ShowHidden {
		return false
	}
	return opts.HideNonMarkdown || !isAllowedConfigDotfile(name)
}

func isIgnoredDir(name string, opts ScanOptions) bool {
	// Internal recovery and plugin exclusions also apply when hidden files are visible.
	if _, ignored := opts.IgnoredDirs[name]; ignored || name == ".block-replaced" || (strings.HasPrefix(name, ".block-copy-") && isBlockTempFileName(name)) {
		return true
	}
	if theme.IsFolderHidden(name, opts.AssetsFolder, opts.HideAssets, opts.ShowHidden) {
		return true
	}
	return isCommonIgnoredName(name)
}

// ScanNotebook walks root recursively and returns sorted FileEntry trees.
// Directory symlinks are not followed to avoid cycles and workspace escapes.
func ScanNotebook(root string, opts ScanOptions) ([]model.FileEntry, error) {
	return scanNotebookWithReader(root, opts, os.ReadDir)
}

func scanNotebookWithReader(root string, opts ScanOptions, readDir func(string) ([]os.DirEntry, error)) ([]model.FileEntry, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("notebook root is empty")
	}
	cleanRoot := filepath.Clean(root)
	workers := min(max(runtime.GOMAXPROCS(0), 4), 16)
	sem := make(chan struct{}, workers)
	initialRoot, err := os.Stat(cleanRoot)
	if err != nil {
		return nil, err
	}
	list, err := readScanLevel(cleanRoot, opts, 0, sem, readDir)
	// A disconnected filesystem may recover quickly; retry at most once.
	if errors.Is(err, syscall.ENOTCONN) {
		time.Sleep(50 * time.Millisecond)
		list, err = readScanLevel(cleanRoot, opts, 0, sem, readDir)
	}
	if err != nil {
		return nil, err
	}
	finalRoot, err := os.Stat(cleanRoot)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(initialRoot, finalRoot) {
		return nil, errors.New("notebook root changed during scan")
	}
	return list, nil
}

func readScanLevel(dir string, opts ScanOptions, depth int, sem chan struct{}, readDir func(string) ([]os.DirEntry, error)) ([]model.FileEntry, error) {
	if depth > maxScanDepth {
		return nil, errors.New(theme.Tr("目录超过 256 层", "Folder depth exceeds 256"))
	}
	dirEntries, err := readDir(dir)
	if err != nil {
		return nil, err
	}

	type pendingDir struct {
		idx      int
		fullPath string
	}

	out := make([]model.FileEntry, 0, len(dirEntries))
	var pendingDirs []pendingDir

	const parallelFileThreshold = 256
	if len(dirEntries) >= parallelFileThreshold {
		// Each worker owns disjoint slots in the output buffer.
		results := out[:len(dirEntries)]

		chunkSize := max(len(dirEntries)/cap(sem), 64)
		var fileWG sync.WaitGroup
		processChunk := func(start, end int) {
			for i := start; i < end; i++ {
				de := dirEntries[i]
				rawName := de.Name()
				mode := de.Type()
				if mode.IsDir() {
					if isIgnoredDir(rawName, opts) {
						continue
					}
					fullPath := filepath.Join(dir, rawName)
					var modUnix int64
					var identity string
					if info, infoErr := de.Info(); infoErr == nil {
						if !opts.ShowHidden && nativeEntryHidden(fullPath, info) {
							continue
						}
						modUnix = info.ModTime().Unix()
						identity = FileIdentityToken(info, nil)
					}
					results[i] = model.FileEntry{
						Path:       fullPath,
						Name:       rawName,
						RawName:    rawName,
						IsDir:      true,
						IsMarkdown: false,
						ModUnix:    modUnix,
						Identity:   identity,
					}
					continue
				}
				if entry, ok := scanFileDirEntry(dir, de, opts); ok {
					results[i] = entry
				}
			}
		}

		for start := 0; start < len(dirEntries); start += chunkSize {
			end := min(start+chunkSize, len(dirEntries))
			select {
			case sem <- struct{}{}:
				fileWG.Add(1)
				go func(s, e int) {
					defer func() {
						<-sem
						fileWG.Done()
					}()
					processChunk(s, e)
				}(start, end)
			default:
				processChunk(start, end)
			}
		}
		fileWG.Wait()

		// Compact after Wait. Skipped slots have no path, and writes never pass i.
		n := 0
		for i := range results {
			if results[i].Path == "" {
				continue
			}
			if n != i {
				results[n] = results[i]
			}
			if results[n].IsDir {
				pendingDirs = append(pendingDirs, pendingDir{idx: n, fullPath: results[n].Path})
			}
			n++
		}
		clear(results[n:])
		out = results[:n]
	} else {
		for _, de := range dirEntries {
			rawName := de.Name()
			mode := de.Type()

			if mode.IsDir() {
				if isIgnoredDir(rawName, opts) {
					continue
				}
				fullPath := filepath.Join(dir, rawName)
				var modUnix int64
				var identity string
				if info, infoErr := de.Info(); infoErr == nil {
					if !opts.ShowHidden && nativeEntryHidden(fullPath, info) {
						continue
					}
					modUnix = info.ModTime().Unix()
					identity = FileIdentityToken(info, nil)
				}
				outIdx := len(out)
				out = append(out, model.FileEntry{
					Path:       fullPath,
					Name:       rawName,
					RawName:    rawName,
					IsDir:      true,
					IsMarkdown: false,
					ModUnix:    modUnix,
					Identity:   identity,
				})
				pendingDirs = append(pendingDirs, pendingDir{idx: outIdx, fullPath: fullPath})
				continue
			}

			if entry, ok := scanFileDirEntry(dir, de, opts); ok {
				out = append(out, entry)
			}
		}
	}

	if len(pendingDirs) > 0 {
		var dirWG sync.WaitGroup
		scanErrors := make([]error, len(out))
		scanChild := func(target pendingDir) {
			children, childErr := readScanLevel(target.fullPath, opts, depth+1, sem, readDir)
			if childErr != nil {
				// Disappearance after enumeration is not an unreadable subtree. Recheck
				// presence rather than treating a stale directory listing as complete.
				if errors.Is(childErr, fs.ErrNotExist) {
					if _, statErr := os.Lstat(target.fullPath); errors.Is(statErr, fs.ErrNotExist) {
						out[target.idx] = model.FileEntry{}
						return
					}
				}
				scanErrors[target.idx] = fmt.Errorf("scan directory %s: %w", target.fullPath, childErr)
				return
			}
			out[target.idx].Children = children
		}
		for _, pd := range pendingDirs {
			select {
			case sem <- struct{}{}:
				dirWG.Add(1)
				go func(target pendingDir) {
					defer func() { <-sem; dirWG.Done() }()
					scanChild(target)
				}(pd)
			default:
				scanChild(pd)
			}
		}
		dirWG.Wait()
		// Never publish a partial tree as a complete snapshot.
		if err := errors.Join(scanErrors...); err != nil {
			return nil, err
		}
		out = slices.DeleteFunc(out, func(entry model.FileEntry) bool { return entry.Path == "" })
	}

	sortEntries(dir, out, opts.FileOrder, opts.SortMode)
	return out, nil
}

func scanFileDirEntry(dir string, de os.DirEntry, opts ScanOptions) (model.FileEntry, bool) {
	rawName := de.Name()
	if isIgnoredFile(rawName, opts) {
		return model.FileEntry{}, false
	}
	mdExt := markdownExtension(rawName)
	if opts.HideNonMarkdown && mdExt == "" {
		return model.FileEntry{}, false
	}
	fullPath := filepath.Join(dir, rawName)
	mode := de.Type()
	// Regular files, or symlinks that resolve to regular files (never dir symlinks).
	var info fs.FileInfo
	if mode.IsRegular() {
		info, _ = de.Info()
		if !opts.ShowHidden && nativeEntryHidden(fullPath, info) {
			return model.FileEntry{}, false
		}
	} else if mode&os.ModeSymlink != 0 {
		if !opts.ShowHidden {
			linkInfo, _ := de.Info()
			if nativeEntryHidden(fullPath, linkInfo) {
				return model.FileEntry{}, false
			}
		}
		st, statErr := os.Stat(fullPath)
		if statErr != nil || !st.Mode().IsRegular() {
			return model.FileEntry{}, false
		}
		info = st
	} else {
		return model.FileEntry{}, false
	}

	var modUnix, modNano, size int64
	var identity string
	if info != nil {
		modUnix = info.ModTime().Unix()
		modNano = info.ModTime().UnixNano()
		size = info.Size()
		identity = FileIdentityToken(info, nil)
	}
	return model.FileEntry{
		Path:       fullPath,
		Name:       DisplayName(rawName),
		RawName:    rawName,
		IsDir:      false,
		IsMarkdown: mdExt != "",
		ModUnix:    modUnix,
		ModNano:    modNano,
		Size:       size,
		Identity:   identity,
	}, true
}

func isDefaultNewFolderName(rawName string) bool {
	for _, base := range []string{"新建文件夹", "New Folder"} {
		if rawName == base {
			return true
		}
		if len(rawName) > len(base)+1 && strings.HasPrefix(rawName, base+" ") {
			rest := rawName[len(base)+1:]
			allDigits := true
			for i := 0; i < len(rest); i++ {
				if !isASCIIDigit(rest[i]) {
					allDigits = false
					break
				}
			}
			if allDigits {
				return true
			}
		}
	}
	return false
}

type sortableFileEntry struct {
	entry        model.FileEntry
	lowerRaw     string
	isDefaultNew bool
	rank         int
}

func toLowerNatural(s string) string {
	hasUpperOrNonASCII := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= utf8.RuneSelf || (c >= 'A' && c <= 'Z') {
			hasUpperOrNonASCII = true
			break
		}
	}
	if !hasUpperOrNonASCII {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func sortEntries(parentDir string, entries []model.FileEntry, fileOrder map[string][]string, mode model.TreeSortMode) {
	if len(entries) <= 1 {
		return
	}
	ranks := manualRanks(fileOrder, parentDir, mode)
	items := make([]sortableFileEntry, len(entries))
	for i, e := range entries {
		rank := math.MaxInt
		if len(ranks) > 0 {
			if v, ok := ranks[e.Path]; ok {
				rank = v
			} else if v, ok := ranks[filepath.Clean(e.Path)]; ok {
				rank = v
			}
		}
		items[i] = sortableFileEntry{
			rank:         rank,
			entry:        e,
			lowerRaw:     toLowerNatural(e.RawName),
			isDefaultNew: e.IsDir && isDefaultNewFolderName(e.RawName),
		}
	}
	slices.SortFunc(items, func(ai, bi sortableFileEntry) int {
		a, b := &ai.entry, &bi.entry
		if a.IsDir != b.IsDir {
			if a.IsDir {
				return -1
			}
			return 1
		}
		// Manual rank used to be a second stable sort. Its ties are
		// resolved by the exact same natural ordering below.
		if ai.rank != bi.rank {
			if ai.rank < bi.rank {
				return -1
			}
			return 1
		}
		if a.IsDir {
			if ai.isDefaultNew != bi.isDefaultNew {
				if !ai.isDefaultNew {
					return -1
				}
				return 1
			}
			if ai.isDefaultNew && bi.isDefaultNew {
				if a.ModUnix != b.ModUnix {
					if a.ModUnix < b.ModUnix {
						return -1
					}
					return 1
				}
				if c := naturalCmpLower(ai.lowerRaw, bi.lowerRaw); c != 0 {
					return c
				}
				if a.RawName != b.RawName {
					if a.RawName < b.RawName {
						return -1
					}
					return 1
				}
				if a.Path < b.Path {
					return -1
				}
				if a.Path > b.Path {
					return 1
				}
				return 0
			}
		}
		if mode == model.TreeSortModified && a.ModUnix != b.ModUnix {
			if a.ModUnix > b.ModUnix {
				return -1
			}
			return 1
		}
		if c := naturalCmpLower(ai.lowerRaw, bi.lowerRaw); c != 0 {
			return c
		}
		if a.RawName != b.RawName {
			if a.RawName < b.RawName {
				return -1
			}
			return 1
		}
		if a.Path < b.Path {
			return -1
		}
		if a.Path > b.Path {
			return 1
		}
		return 0
	})
	for i := range items {
		entries[i] = items[i].entry
	}
}

// ResortNotebook keeps published trees immutable. For a sibling drop only
// the target level and its ancestor slices need fresh storage. An empty
// target reorders all levels, e.g. when the user changes sort mode.
func ResortNotebook(root string, entries []model.FileEntry, opts ScanOptions, target string) ([]model.FileEntry, bool) {
	if target != "" && target != root {
		for i := range entries {
			e := &entries[i]
			if !e.IsDir || !isPathWithinCleanRoot(target, e.Path) {
				continue
			}
			children, found := ResortNotebook(e.Path, e.Children, opts, target)
			if !found {
				return nil, false
			}
			out := slices.Clone(entries)
			out[i].Children = children
			return out, true
		}
		return nil, false
	}
	out := slices.Clone(entries)
	if target == "" {
		for i := range out {
			if out[i].IsDir && len(out[i].Children) > 0 {
				out[i].Children, _ = ResortNotebook(out[i].Path, out[i].Children, opts, "")
			}
		}
	}
	sortEntries(root, out, opts.FileOrder, opts.SortMode)
	return out, true
}

func manualRanks(fileOrder map[string][]string, parentDir string, mode model.TreeSortMode) map[string]int {
	if mode != model.TreeSortManual || len(fileOrder) == 0 {
		return nil
	}
	order, _ := lookupFileOrder(fileOrder, parentDir)
	if len(order) == 0 {
		return nil
	}
	ranks := make(map[string]int, len(order))
	for idx, item := range order {
		if item == "" {
			continue
		}
		p := item
		if !filepath.IsAbs(p) {
			p = filepath.Join(parentDir, p)
		}
		p = filepath.Clean(p)
		if _, exists := ranks[p]; !exists {
			ranks[p] = idx
		}
	}
	return ranks
}

func lookupFileOrder(fileOrder map[string][]string, parentDir string) ([]string, bool) {
	if order, ok := fileOrder[parentDir]; ok {
		return order, true
	}
	clean := filepath.Clean(parentDir)
	if order, ok := fileOrder[clean]; ok {
		return order, true
	}
	return nil, false
}

// naturalCmpLower compares two pre-lowercased valid UTF-8 strings with the same
// semantics as naturalCmp. Because UTF-8 preserves Unicode code-point order and
// continuation bytes (>= 0x80) never collide with ASCII digits, byte-by-byte
// comparison between digit runs is exact without decoding runes or re-lowercasing.
func naturalCmpLower(a, b string) int {
	if a == b {
		return 0
	}
	for len(a) > 0 && len(b) > 0 {
		if isASCIIDigit(a[0]) && isASCIIDigit(b[0]) {
			na, restA := takeNumber(a)
			nb, restB := takeNumber(b)
			a, b = restA, restB

			sa := strings.TrimLeft(na, "0")
			sb := strings.TrimLeft(nb, "0")
			if len(sa) != len(sb) {
				if len(sa) < len(sb) {
					return -1
				}
				return 1
			}
			if sa != sb {
				if sa < sb {
					return -1
				}
				return 1
			}
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			continue
		}
		if a[0] != b[0] {
			if a[0] < b[0] {
				return -1
			}
			return 1
		}
		a = a[1:]
		b = b[1:]
	}

	if len(a) == len(b) {
		return 0
	}
	if len(a) == 0 {
		return -1
	}
	return 1
}

// naturalCmp performs deterministic natural ordering matching src/files/sort.rs:
// ASCII digit runs compare numerically (stripping leading zeros, breaking ties
// by digit run length), and non-digit Unicode runes compare case-insensitively.
func naturalCmp(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		if isASCIIDigit(a[0]) && isASCIIDigit(b[0]) {
			na, restA := takeNumber(a)
			nb, restB := takeNumber(b)
			a, b = restA, restB

			sa := strings.TrimLeft(na, "0")
			sb := strings.TrimLeft(nb, "0")
			if len(sa) != len(sb) {
				if len(sa) < len(sb) {
					return -1
				}
				return 1
			}
			if sa != sb {
				if sa < sb {
					return -1
				}
				return 1
			}
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			continue
		}

		ra, sizeA := utf8.DecodeRuneInString(a)
		rb, sizeB := utf8.DecodeRuneInString(b)
		a = a[sizeA:]
		b = b[sizeB:]

		la := unicode.ToLower(ra)
		lb := unicode.ToLower(rb)
		if la != lb {
			if la < lb {
				return -1
			}
			return 1
		}
	}

	if len(a) == len(b) {
		return 0
	}
	if len(a) == 0 {
		return -1
	}
	return 1
}

func isASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func takeNumber(s string) (string, string) {
	i := 0
	for i < len(s) && isASCIIDigit(s[i]) {
		i++
	}
	return s[:i], s[i:]
}
