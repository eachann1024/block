package files

import (
	"io/fs"
	"syscall"
)

func nativeEntryHidden(_ string, info fs.FileInfo) bool {
	if info == nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && st != nil && st.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}
