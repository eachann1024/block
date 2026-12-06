package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"block/internal/files"
)

// installCrashOutput appends fatal Go panics to logs/crash.log; Finder-launched apps lose stderr.
func installCrashOutput() {
	dir := filepath.Join(files.AppDataDir(), "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "\n=== launch %s ===\n", time.Now().Format(time.RFC3339))
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	_ = f.Close()
}
