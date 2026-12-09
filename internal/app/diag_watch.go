package app

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"block/internal/files"
	"block/internal/theme"
	"block/internal/updater"
)

// A frame build that blocks the UI thread long enough for the user to feel it
// is logged, so a "it froze" report has the moment and the steps before it.
const (
	uiStallThreshold = 300 * time.Millisecond
	uiStallWarmup    = 30 // frames: the first ones load fonts and notes
	uiStallQuiet     = 5 * time.Second
)

type uiStallWatch struct {
	vpW, vpH float32 // window size in DIPs, for the feedback summary
	stalls   int
	frames   int
	lastWarn time.Time
	worst    time.Duration
	skipped  int
}

var mainStallWatch uiStallWatch

func (w *uiStallWatch) observe(d time.Duration) {
	w.frames++
	if w.frames <= uiStallWarmup || d < uiStallThreshold {
		return
	}
	w.stalls++
	now := time.Now()
	if now.Sub(w.lastWarn) < uiStallQuiet {
		w.skipped++
		w.worst = max(w.worst, d)
		return
	}
	if w.skipped > 0 {
		files.LogWarnf("ui stall: frame=%dms (+%d more, worst %dms)", d.Milliseconds(), w.skipped, max(w.worst, d).Milliseconds())
	} else {
		files.LogWarnf("ui stall: frame=%dms", d.Milliseconds())
	}
	w.lastWarn, w.skipped, w.worst = now, 0, 0
}

var processStart = time.Now()

// diagnosticSummary describes the app's state right now for the top of a
// feedback log. Called on the UI thread. Counts and ids only: no names,
// paths or note text.
func (w *Workspace) diagnosticSummary() []string {
	st := w.State()
	notes, dirs := countWorkspaceEntries(w.Entries())
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	lines := []string{
		fmt.Sprintf("app %s %s/%s lang=%s uptime=%s",
			updater.CurrentVersion(), runtime.GOOS, runtime.GOARCH, theme.Language(), time.Since(processStart).Round(time.Second)),
		fmt.Sprintf("window %.0fx%.0f zoom=%d%% app-zoom=%d%% theme=%s glass=%s sidebar=%s",
			mainStallWatch.vpW, mainStallWatch.vpH, w.ZoomPct(), w.AppZoomPct(), st.Theme,
			onOff(theme.GlassShellEnabled()), onOff(!st.SidebarCollapsed)),
	}
	active := "none"
	if path := w.ActiveNotePath(); path != "" {
		if surf := w.ActiveSurface(); surf != nil {
			active = openKindName(surf.Kind)
		} else if sess := w.ActiveSession(); sess != nil {
			active = fmt.Sprintf("markdown bytes=%d", len(sess.Markdown()))
		}
	}
	lines = append(lines, fmt.Sprintf("notebook notes=%d dirs=%d tabs=%d active=%s", notes, dirs, len(st.OpenTabs), active))
	panels := []string{}
	if w.ai != nil && w.ai.IsOpen() {
		panels = append(panels, "ai")
	}
	if w.pluginUI != nil && w.pluginUI.hasOpenPanel() {
		panels = append(panels, "plugin")
	}
	if w.modals.IsFeedbackOpen() {
		panels = append(panels, "feedback")
	}
	lines = append(lines, "panels open="+strings.Join(panels, ","))
	if w.pluginsUI != nil {
		if sup := w.pluginsUI.Supervisor(); sup != nil {
			ids := sup.EnabledTelemetryPluginIDs()
			lines = append(lines, fmt.Sprintf("plugins enabled=%d %s", len(ids), strings.Join(ids, ",")))
		}
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	lines = append(lines, fmt.Sprintf("memory heap=%dMB sys=%dMB goroutines=%d ui-stalls=%d",
		ms.HeapAlloc>>20, ms.Sys>>20, runtime.NumGoroutine(), mainStallWatch.stalls))
	return lines
}
