package files

import (
	"encoding/binary"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

type searchGetattrlistFunc func(string, *unix.Attrlist, *byte, uintptr, uintptr) int32

var searchGetattrlist = sync.OnceValue(func() searchGetattrlistFunc {
	sym, err := purego.Dlsym(purego.RTLD_DEFAULT, "getattrlist")
	if err != nil {
		return nil
	}
	var fn searchGetattrlistFunc
	purego.RegisterFunc(&fn, sym)
	return fn
})

// Fetch only the current entry, in traversal order. Darwin packs attributes
// on four-byte boundaries, so the timespec is not aligned for a Go struct.
func searchFileAttrs(path string) (size, modified int64, hidden, ok bool) {
	fn := searchGetattrlist()
	if fn == nil {
		return
	}
	const common = unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_OBJTYPE | unix.ATTR_CMN_MODTIME | unix.ATTR_CMN_FNDRINFO | unix.ATTR_CMN_FLAGS
	attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: common, Fileattr: unix.ATTR_FILE_DATALENGTH}
	// Length, returned attribute set, vnode type, mtime, FinderInfo, flags, data length.
	var buf [88]byte
	le := binary.LittleEndian
	if fn(path, &attrs, &buf[0], uintptr(len(buf)), unix.FSOPT_NOFOLLOW|unix.FSOPT_PACK_INVAL_ATTRS) != 0 ||
		le.Uint32(buf[:]) != uint32(len(buf)) || le.Uint32(buf[4:])|unix.ATTR_CMN_FNDRINFO != common ||
		le.Uint32(buf[16:]) != unix.ATTR_FILE_DATALENGTH || le.Uint32(buf[24:]) != 1 { // VREG
		return
	}
	modified = time.Unix(int64(le.Uint64(buf[28:])), int64(le.Uint64(buf[36:]))).UnixNano()
	hidden = buf[44+8]&0x40 != 0 || le.Uint32(buf[76:])&unix.UF_HIDDEN != 0
	if !hidden && le.Uint32(buf[4:])&unix.ATTR_CMN_FNDRINFO == 0 {
		hidden = nativeEntryHidden(path, nil)
	}
	return int64(le.Uint64(buf[80:])), modified, hidden, true
}
