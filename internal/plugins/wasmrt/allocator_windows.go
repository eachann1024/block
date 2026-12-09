//go:build windows

package wasmrt

import (
	"sync"
	"unsafe"

	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/sys/windows"
)

type windowsLinearMemory struct {
	tracker   *sessionMemoryAllocator
	mu        sync.Mutex
	base      uintptr
	reserve   uint64
	committed uint64
	freed     bool
}

func bytePtrFromAddr(addr uintptr) *byte {
	// VirtualAlloc returns a stable OS virtual address outside the Go heap.
	return *(**byte)(unsafe.Pointer(&addr))
}

func allocatePlatformLinearMemory(tracker *sessionMemoryAllocator, capBytes, maxBytes uint64) experimental.LinearMemory {
	if !is64BitArch {
		return newFallbackLinearMemory(tracker, capBytes, maxBytes)
	}
	reserve := computeReserveBytes(capBytes, maxBytes)
	base, err := windows.VirtualAlloc(0, uintptr(reserve), windows.MEM_RESERVE, windows.PAGE_NOACCESS)
	if err != nil || base == 0 {
		return newFallbackLinearMemory(tracker, capBytes, maxBytes)
	}
	return &windowsLinearMemory{
		tracker: tracker,
		base:    base,
		reserve: reserve,
	}
}

func (m *windowsLinearMemory) Reallocate(size uint64) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.freed || m.base == 0 || size > m.reserve {
		return nil
	}
	if size == 0 {
		return unsafe.Slice(bytePtrFromAddr(m.base), 0)
	}
	need := alignUpPage(size)
	if need > m.reserve {
		need = m.reserve
	}
	if need > m.committed {
		delta := need - m.committed
		if !m.tracker.checkOSMemoryHeadroom(delta) {
			return nil
		}
		commitAddr := m.base + uintptr(m.committed)
		if _, err := windows.VirtualAlloc(commitAddr, uintptr(delta), windows.MEM_COMMIT, windows.PAGE_READWRITE); err != nil {
			return nil
		}
		m.committed = need
		m.tracker.addCommitted(delta)
	}
	return unsafe.Slice(bytePtrFromAddr(m.base), int(size))
}

func (m *windowsLinearMemory) Free() {
	m.mu.Lock()
	if m.freed {
		m.mu.Unlock()
		return
	}
	m.freed = true
	base := m.base
	prev := m.committed
	m.base = 0
	m.committed = 0
	m.mu.Unlock()
	if base != 0 {
		_ = windows.VirtualFree(base, 0, windows.MEM_RELEASE)
	}
	m.tracker.subCommitted(prev)
}
