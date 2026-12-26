package files

import (
	"os"

	"golang.org/x/sys/unix"
)

func renameExclusiveAt(src *os.File, from string, dst *os.File, to string, _ bool) error {
	return unix.Renameat2(int(src.Fd()), from, int(dst.Fd()), to, unix.RENAME_NOREPLACE)
}
