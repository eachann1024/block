//go:build !unix && !windows

package wasmrt

import "github.com/tetratelabs/wazero/experimental"

func allocatePlatformLinearMemory(tracker *sessionMemoryAllocator, capBytes, maxBytes uint64) experimental.LinearMemory {
	return newFallbackLinearMemory(tracker, capBytes, maxBytes)
}
