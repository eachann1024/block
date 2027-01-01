package app

import (
	"io"
	"os"
)

// ServeContent may resume a stream or issue many reads after the initial
// permission check. Drop bytes if access changed during a read.
type pluginAccessReader struct {
	io.ReadSeeker
	allowed func() bool
}

func (r pluginAccessReader) Read(buf []byte) (int, error) {
	if r.allowed != nil && !r.allowed() {
		return 0, os.ErrPermission
	}
	n, err := r.ReadSeeker.Read(buf)
	if r.allowed != nil && !r.allowed() {
		return 0, os.ErrPermission
	}
	return n, err
}
