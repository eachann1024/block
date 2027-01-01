package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const sampleNotePath = "Sample.md"

// SimulationResult deliberately excludes guest-controlled output and RPC arguments.
type SimulationResult struct {
	Event     string `json:"event"`
	Timestamp string `json:"timestamp"`
	Status    string `json:"status"`
	Blocked   int64  `json:"blocked_calls"`
	Reads     int64  `json:"sample_reads"`
}

type devSimulations struct {
	running atomic.Bool
	latest  sync.Map // plugin ID -> SimulationResult
}

type sampleHost struct {
	blocked, reads atomic.Int64
}

func (h *sampleHost) call(rt *Runtime, method string, params json.RawMessage) (any, *rpcError) {
	if method == "host.notes.read" && rt.manifest.HasPermission(PermNotesRead) {
		var p struct {
			Path string `json:"path"`
			Root string `json:"notebook_root"`
		}
		if json.Unmarshal(params, &p) == nil && p.Path == sampleNotePath && (p.Root == "" || p.Root == rt.notebookRoot()) {
			const body = "# Sample\n\nVirtual note for local testing.\n"
			h.reads.Add(1)
			return map[string]any{"path": sampleNotePath, "content": body, "revision": noteRevision([]byte(body))}, nil
		}
	}
	h.blocked.Add(1)
	return nil, rpcErr(-32001, "host call blocked in event simulation")
}

func (app InstalledApp) CanSimulateNoteSaved() bool {
	return app.Dev && app.Enabled && !app.NeedsUpdate && !app.Manifest.IsDeclarativeOnly() && app.Manifest.HasPermission(PermEventNoteSaved)
}

func (s *Supervisor) SimulateNoteSaved(id string) (SimulationResult, error) {
	app, ok := s.GetInstalled(id)
	if !ok || !app.CanSimulateNoteSaved() {
		return SimulationResult{}, errors.New("requires an enabled development plugin with events:note_saved")
	}
	if !s.simulations.running.CompareAndSwap(false, true) {
		return SimulationResult{}, errors.New("simulation busy")
	}
	defer s.simulations.running.Store(false)
	h := new(sampleHost)
	result := SimulationResult{Event: "note.saved", Timestamp: time.Now().UTC().Format(time.RFC3339)}
	result.Status = s.runSample(app, h)
	result.Blocked = h.blocked.Load()
	result.Reads = h.reads.Load()
	s.simulations.latest.Store(id, result)
	return result, nil
}

func (s *Supervisor) runSample(app InstalledApp, h *sampleHost) string {
	dir, err := os.MkdirTemp("", "block-simulation-")
	if err != nil {
		return "setup_failed"
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// A fresh guest gets no live callbacks, notebook or plugin state, even at initialize.
	rt, err := StartRuntime(ctx, app.Manifest, HostConfig{
		PluginDir: app.InstallDir, DataDir: dir, DownloadsDir: dir, NotebookRoot: dir,
		LocalDev: true, Locale: s.Locale(), HostVersion: s.HostVersion(), wasmEngine: s.wasmEngine, sample: h,
	})
	if err != nil {
		return "start_failed"
	}
	defer func() { cancel(); rt.abort(); <-rt.reaped }()
	if err = rt.Initialize(ctx); err != nil {
		return "initialize_failed"
	}
	outcome, err := rt.NotifyNoteSavedResult(ctx, dir, sampleNotePath)
	if err != nil {
		return "event_failed"
	}
	if outcome == "skipped" {
		return "skipped"
	}
	return "completed"
}
