package files

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Both names are relative to open parents. Leave ReplaceIfExists unset.
func renameExclusiveAt(src *os.File, from string, target *os.File, to string, fileOnly bool) error {
	leaf, err := windows.NewNTUnicodeString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16FromString(to)
	if err != nil {
		return err
	}
	attrs := windows.OBJECT_ATTRIBUTES{
		RootDirectory: windows.Handle(src.Fd()),
		ObjectName:    leaf,
		Attributes:    windows.OBJ_CASE_INSENSITIVE,
	}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var h windows.Handle
	var status windows.IO_STATUS_BLOCK
	options := uint32(windows.FILE_SYNCHRONOUS_IO_NONALERT | windows.FILE_OPEN_REPARSE_POINT)
	if fileOnly {
		options |= windows.FILE_NON_DIRECTORY_FILE
	}
	err = windows.NtCreateFile(&h, windows.SYNCHRONIZE|windows.DELETE, &attrs, &status,
		nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		options, 0, 0)
	if err != nil {
		if code, ok := err.(windows.NTStatus); ok {
			return code.Errno()
		}
		return err
	}
	defer windows.CloseHandle(h)
	var rename struct {
		ReplaceIfExists uint32
		RootDirectory   windows.Handle
		FileNameLength  uint32
		FileName        [windows.MAX_PATH]uint16
	}
	if len(dst)-1 > len(rename.FileName) {
		return windows.ERROR_FILENAME_EXCED_RANGE
	}
	rename.RootDirectory = windows.Handle(target.Fd())
	rename.FileNameLength = uint32(len(dst)-1) * 2
	copy(rename.FileName[:], dst)
	size := uint32(unsafe.Sizeof(rename))
	err = windows.NtSetInformationFile(h, &status, (*byte)(unsafe.Pointer(&rename)), size, windows.FileRenameInformation)
	if code, ok := err.(windows.NTStatus); ok {
		return code.Errno()
	}
	return err
}
