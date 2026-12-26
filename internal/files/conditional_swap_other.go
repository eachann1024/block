//go:build !darwin && !linux && !windows

package files

import (
	"errors"
	"os"
)

func swapFilesInDir(_ *os.Root, _, _ string) (bool, error) {
	return false, nil
}

func renameExclusive(from, to string) error {
	// A separate existence check cannot make a replacing rename exclusive.
	return errors.ErrUnsupported
}
