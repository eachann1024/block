//go:build !darwin && !linux && !windows

package wasmrt

func availableOSMemoryBytes() (uint64, bool) {
	return 0, false
}
