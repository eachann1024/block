//go:build unix

package wasmrt

import (
	"sync"
	"syscall"

	"github.com/tetratelabs/wazero/experimental"
)

type unixLinearMemory struct {
	tracker   *sessionMemoryAllocator
	mu        sync.Mutex
	buf       []byte
	reserve   uint64
	committed uint64
	freed     bool
}

func allocatePlatformLinearMemory(tracker *sessionMemoryAllocator, capBytes, maxBytes uint64) experimental.LinearMemory {
	if !is64BitArch {
		return newFallbackLinearMemory(tracker, capBytes, maxBytes)
	}
	reserve := computeReserveBytes(capBytes, maxBytes)
	// Reserve virtual address space with PROT_NONE (zero physical memory committed).
	buf, err := syscall.Mmap(-1, 0, int(reserve), syscall.PROT_NONE, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		return newFallbackLinearMemory(tracker, capBytes, maxBytes)
	}
	return &unixLinearMemory{
		tracker: tracker,
		buf:     buf,
		reserve: reserve,
	}
}

func (m *unixLinearMemory) Reallocate(size uint64) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.freed || m.buf == nil || size > m.reserve {
		return nil
	}
	if size == 0 {
		return m.buf[:0]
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
		if err := syscall.Mprotect(m.buf[m.committed:need], syscall.PROT_READ|syscall.PROT_WRITE); err != nil {
			return nil
		}
		m.committed = need
		m.tracker.addCommitted(delta)
	}
	return m.buf[:size]
}

func (m *unixLinearMemory) Free() {
	m.mu.Lock()
	if m.freed {
		m.mu.Unlock()
		return
	}
	m.freed = true
	buf := m.buf
	prev := m.committed
	m.buf = nil
	m.committed = 0
	m.mu.Unlock()
	if buf != nil {
		_ = syscall.Munmap(buf)
	}
	m.tracker.subCommitted(prev)
}
