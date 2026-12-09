package wasmrt

import (
	"os"
	"sync"
	"sync/atomic"

	"github.com/tetratelabs/wazero/experimental"
)

const (
	wasmPageSize uint64 = 64 * 1024
	// wasmReserveMaxBytes reserves up to 4 GiB of virtual address space with 0 physical
	// commit on 64-bit platforms so Wasm linear memory grows in place without copying.
	wasmReserveMaxBytes uint64 = 4 << 30
	// defaultMinOSFreeBytes keeps at least 1 GiB of OS physical memory free so a
	// misbehaving plugin triggers clean Wasm OOM instead of starving the host or OS.
	defaultMinOSFreeBytes uint64 = 1 << 30
	is64BitArch                  = ^uint(0)>>63 == 1
)

// sessionMemoryAllocator backs one Wasm Session with off-heap OS virtual memory
// while tracking committed physical bytes and enforcing the OS headroom floor.
type sessionMemoryAllocator struct {
	minFreeBytes uint64
	committed    atomic.Uint64

	mu     sync.Mutex
	mems   []experimental.LinearMemory
	closed bool
}

func newSessionMemoryAllocator() *sessionMemoryAllocator {
	return &sessionMemoryAllocator{
		minFreeBytes: defaultMinOSFreeBytes,
	}
}

// CommittedBytes returns the total off-heap bytes currently committed by this session.
func (a *sessionMemoryAllocator) CommittedBytes() uint64 {
	if a == nil {
		return 0
	}
	return a.committed.Load()
}

func (a *sessionMemoryAllocator) addCommitted(delta uint64) {
	if a == nil || delta == 0 {
		return
	}
	a.committed.Add(delta)
}

func (a *sessionMemoryAllocator) subCommitted(delta uint64) {
	if a == nil || delta == 0 {
		return
	}
	for {
		cur := a.committed.Load()
		var next uint64
		if cur > delta {
			next = cur - delta
		}
		if a.committed.CompareAndSwap(cur, next) {
			return
		}
	}
}

func (a *sessionMemoryAllocator) checkOSMemoryHeadroom(delta uint64) bool {
	if delta == 0 {
		return true
	}
	minFree := defaultMinOSFreeBytes
	if a != nil && a.minFreeBytes > 0 {
		minFree = a.minFreeBytes
	}
	avail, ok := availableOSMemoryBytes()
	if !ok || avail == 0 {
		return true
	}
	if avail <= minFree {
		return false
	}
	return avail-minFree >= delta
}

func (a *sessionMemoryAllocator) Allocate(capBytes, maxBytes uint64) experimental.LinearMemory {
	mem := allocatePlatformLinearMemory(a, capBytes, maxBytes)
	if a != nil && mem != nil {
		a.mu.Lock()
		if a.closed {
			a.mu.Unlock()
			mem.Free()
			return nil
		}
		a.mems = append(a.mems, mem)
		a.mu.Unlock()
	}
	return mem
}

// FreeAll releases every linear memory allocated through this allocator. Safe to call
// multiple times; memories already freed by wazero are no-ops.
func (a *sessionMemoryAllocator) FreeAll() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.closed = true
	mems := a.mems
	a.mems = nil
	a.mu.Unlock()
	for _, m := range mems {
		if m != nil {
			m.Free()
		}
	}
}

func alignUpPage(n uint64) uint64 {
	ps := uint64(os.Getpagesize())
	if ps == 0 {
		ps = 4096
	}
	if n == 0 {
		return 0
	}
	rem := n % ps
	if rem == 0 {
		return n
	}
	return n + (ps - rem)
}

func computeReserveBytes(capBytes, maxBytes uint64) uint64 {
	reserve := maxBytes
	if reserve == 0 || reserve > wasmReserveMaxBytes {
		reserve = wasmReserveMaxBytes
	}
	if capBytes > reserve {
		reserve = capBytes
	}
	if reserve < wasmPageSize {
		reserve = wasmPageSize
	}
	if reserve > wasmReserveMaxBytes {
		reserve = wasmReserveMaxBytes
	}
	return alignUpPage(reserve)
}

// fallbackLinearMemory is used on unsupported or 32-bit architectures when
// 4 GiB virtual address reservation is unavailable.
type fallbackLinearMemory struct {
	tracker   *sessionMemoryAllocator
	maxBytes  uint64
	mu        sync.Mutex
	buf       []byte
	committed uint64
	freed     bool
}

func newFallbackLinearMemory(tracker *sessionMemoryAllocator, capBytes, maxBytes uint64) experimental.LinearMemory {
	maxLimit := maxBytes
	if maxLimit == 0 || maxLimit > uint64(MemoryLimitPages)*wasmPageSize {
		maxLimit = uint64(MemoryLimitPages) * wasmPageSize
	}
	return &fallbackLinearMemory{
		tracker:  tracker,
		maxBytes: maxLimit,
	}
}

func (m *fallbackLinearMemory) Reallocate(size uint64) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.freed || size > m.maxBytes {
		return nil
	}
	if size == 0 {
		if m.buf == nil {
			m.buf = make([]byte, 0)
		}
		return m.buf[:0]
	}
	if size > m.committed {
		delta := size - m.committed
		if !m.tracker.checkOSMemoryHeadroom(delta) {
			return nil
		}
		next := make([]byte, int(size))
		copy(next, m.buf)
		m.buf = next
		m.committed = size
		m.tracker.addCommitted(delta)
		return m.buf
	}
	return m.buf[:size]
}

func (m *fallbackLinearMemory) Free() {
	m.mu.Lock()
	if m.freed {
		m.mu.Unlock()
		return
	}
	m.freed = true
	prev := m.committed
	m.committed = 0
	m.buf = nil
	m.mu.Unlock()
	m.tracker.subCommitted(prev)
}
