package files

import (
	"os"
	"path/filepath"
)

// RenameLeafExclusive moves one entry between open parents without replacing
// an existing destination. Only leaf names may reach the native rename calls.
func RenameLeafExclusive(fromDir *os.Root, from string, toDir *os.Root, to string) error {
	if fromDir == nil || toDir == nil || !filepath.IsLocal(from) || filepath.Base(from) != from || from == "." ||
		!filepath.IsLocal(to) || filepath.Base(to) != to || to == "." {
		return os.ErrInvalid
	}
	return renameBetweenParents(fromDir, from, toDir, to, false)
}

func renameConditionalLeaf(dir *os.Root, from, to string) error {
	return renameBetweenParents(dir, from, dir, to, true)
}

func renameBetweenParents(fromDir *os.Root, from string, toDir *os.Root, to string, fileOnly bool) error {
	src, err := fromDir.Open(".")
	if err != nil {
		return err
	}
	defer src.Close()
	dst := src
	if fromDir != toDir {
		dst, err = toDir.Open(".")
		if err != nil {
			return err
		}
		defer dst.Close()
	}
	return renameExclusiveAt(src, from, dst, to, fileOnly)
}
