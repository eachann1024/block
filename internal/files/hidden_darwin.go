package files

import (
	"io/fs"
	"syscall"

	"golang.org/x/sys/unix"
)

// nativeEntryHidden checks the entry itself: a hidden alias should not be
// displayed merely because its target is visible. Finder also supports the
// legacy invisible bit in com.apple.FinderInfo.
func nativeEntryHidden(path string, info fs.FileInfo) bool {
	if info != nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil && st.Flags&unix.UF_HIDDEN != 0 {
			return true
		}
	}
	var finderInfo [32]byte
	n, err := unix.Lgetxattr(path, "com.apple.FinderInfo", finderInfo[:])
	return err == nil && n >= 10 && finderInfo[8]&0x40 != 0
}
