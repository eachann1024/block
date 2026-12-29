package app

import (
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultGoMemLimitBytes   int64 = 256 << 20 // 256 MiB soft Go heap ceiling (headroom for large PNG exports)
	defaultGoGCPercent             = 75
	minMemoryReleaseInterval       = 15 * time.Second
)

var (
	configureMemoryOnce sync.Once

	memReleaseMu     sync.Mutex
	memReleaseTimer  *time.Timer
	memReleaseSeq    uint64
	lastMemReleaseAt time.Time
)

// ConfigureRuntimeMemory configures Go's soft memory limit and GC target ratio
// at startup unless the user explicitly set GOMEMLIMIT or GOGC in the environment.
func ConfigureRuntimeMemory() {
	configureMemoryOnce.Do(func() {
		if v, ok := os.LookupEnv("GOMEMLIMIT"); !ok || strings.TrimSpace(v) == "" {
			debug.SetMemoryLimit(defaultGoMemLimitBytes)
			managedMemory.Store(true)
		}
		if v, ok := os.LookupEnv("GOGC"); !ok || strings.TrimSpace(v) == "" {
			debug.SetGCPercent(defaultGoGCPercent)
		}
	})
}

// ScheduleMemoryRelease debounces and rate-limits debug.FreeOSMemory so unused
// Go heap pages are returned gently to the OS after startup or inactivity settles.
func ScheduleMemoryRelease(delay time.Duration) {
	if delay < 0 {
		delay = 0
	}
	memReleaseMu.Lock()
	defer memReleaseMu.Unlock()

	if !lastMemReleaseAt.IsZero() {
		if cooldown := minMemoryReleaseInterval - time.Since(lastMemReleaseAt); cooldown > delay {
			delay = cooldown
		}
	}

	memReleaseSeq++
	seq := memReleaseSeq
	if memReleaseTimer != nil {
		memReleaseTimer.Stop()
	}
	memReleaseTimer = time.AfterFunc(delay, func() {
		memReleaseMu.Lock()
		if memReleaseSeq != seq {
			memReleaseMu.Unlock()
			return
		}
		memReleaseTimer = nil
		lastMemReleaseAt = time.Now()
		memReleaseMu.Unlock()

		debug.FreeOSMemory()
	})
}

// CancelScheduledMemoryRelease cancels any pending debounced memory release timer.
func CancelScheduledMemoryRelease() {
	memReleaseMu.Lock()
	defer memReleaseMu.Unlock()
	memReleaseSeq++
	if memReleaseTimer != nil {
		memReleaseTimer.Stop()
		memReleaseTimer = nil
	}
}

// Large PNG buffers can outlive encoding (cache, save, clipboard). Charging
// those live bytes to the normal heap budget forces GC on every frame.
// Keep the normal headroom until each backing array becomes unreachable.
// An explicit GOMEMLIMIT always stays under the user's control.
var managedMemory atomic.Bool
var pngBudget struct {
	sync.Mutex
	bytes int64
}

func trackPNGBuffer(data []byte) {
	if cap(data) < 16<<20 {
		return
	}
	n := int64(cap(data))
	adjustPNGBudget(n)
	runtime.AddCleanup(&data[0], adjustPNGBudget, -n)
}

func adjustPNGBudget(delta int64) {
	pngBudget.Lock()
	defer pngBudget.Unlock()
	pngBudget.bytes += delta
	debug.SetMemoryLimit(defaultGoMemLimitBytes + pngBudget.bytes)
}
