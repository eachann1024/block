//go:build !darwin && !windows

package files

import "io/fs"

func nativeEntryHidden(_ string, _ fs.FileInfo) bool { return false }
