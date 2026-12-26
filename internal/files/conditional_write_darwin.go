package files

import (
	"os"

	"golang.org/x/sys/unix"
)

func renameExclusiveAt(src *os.File, from string, dst *os.File, to string, _ bool) error {
	return unix.RenameatxNp(int(src.Fd()), from, int(dst.Fd()), to, unix.RENAME_EXCL)
}
