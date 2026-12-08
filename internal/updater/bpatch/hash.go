package bpatch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

const macBundleMainBinaryRel = "Contents/MacOS/block"

// HashFile computes the SHA-256 digest of a file using streaming I/O.
func HashFile(filePath string) ([32]byte, string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return [32]byte{}, "", err
	}
	defer f.Close()

	h := sha256.New()
	buf := make([]byte, 64*1024)
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return [32]byte{}, "", err
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, hex.EncodeToString(sum[:]), nil
}

// HashMacBundleBase computes the SHA-256 of Contents/MacOS/block inside appDir.
func HashMacBundleBase(appDir string) ([32]byte, string, error) {
	mainBin := filepath.Join(appDir, filepath.FromSlash(macBundleMainBinaryRel))
	return HashFile(mainBin)
}

type bundleEntry struct {
	relPath    string
	isSymlink  bool
	perm       uint32
	sha256Hex  string
	linkTarget string
}

// HashMacBundle computes the canonical manifest SHA-256 of a macOS .app bundle directory.
// Every regular file and symlink is sorted lexicographically by slash-normalized relative path:
//   - Regular file: "F <relpath>\t<04o perm>\t<hex_sha256>\n"
//   - Symlink:      "L <relpath>\t<link_target>\n"
func HashMacBundle(appDir string) ([32]byte, string, error) {
	info, err := os.Stat(appDir)
	if err != nil {
		return [32]byte{}, "", err
	}
	if !info.IsDir() {
		return [32]byte{}, "", fmt.Errorf("bpatch: %q is not a directory", appDir)
	}

	var entries []bundleEntry
	err = filepath.WalkDir(appDir, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if fullPath == appDir {
			return nil
		}
		relOS, err := filepath.Rel(appDir, fullPath)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(relOS)
		if err := validateSafeRelPath(rel); err != nil {
			return err
		}

		typ := d.Type()
		if typ.IsDir() {
			return nil
		}
		if typ&fs.ModeSymlink != 0 {
			target, err := os.Readlink(fullPath)
			if err != nil {
				return err
			}
			entries = append(entries, bundleEntry{
				relPath:    rel,
				isSymlink:  true,
				linkTarget: target,
			})
			return nil
		}
		if typ.IsRegular() {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			_, sumHex, err := HashFile(fullPath)
			if err != nil {
				return err
			}
			entries = append(entries, bundleEntry{
				relPath:   rel,
				perm:      uint32(fi.Mode().Perm() & 0o777),
				sha256Hex: sumHex,
			})
			return nil
		}
		return fmt.Errorf("bpatch: unsupported file mode %v for %q", typ, rel)
	})
	if err != nil {
		return [32]byte{}, "", err
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].relPath < entries[j].relPath
	})

	h := sha256.New()
	for _, e := range entries {
		if e.isSymlink {
			fmt.Fprintf(h, "L %s\t%s\n", e.relPath, e.linkTarget)
		} else {
			fmt.Fprintf(h, "F %s\t%04o\t%s\n", e.relPath, e.perm&0o777, e.sha256Hex)
		}
	}

	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, hex.EncodeToString(sum[:]), nil
}
