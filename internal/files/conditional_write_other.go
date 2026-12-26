//go:build !darwin && !linux && !windows

package files

import (
	"errors"
	"os"
)

func renameExclusiveAt(*os.File, string, *os.File, string, bool) error {
	return errors.ErrUnsupported
}
