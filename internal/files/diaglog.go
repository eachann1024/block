package files

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DiagnosticLine is one masked log entry as the feedback dialog shows it.
type DiagnosticLine struct {
	Time    string // local HH:MM:SS; empty on a section heading
	Level   string // ENV, ACT, INFO, WARN, ERROR, CRASH; empty on a heading
	Message string
	Count   int // >1 when that many identical entries in a row were folded
}

// IsHeading reports whether the line opens a section (a run of the app).
func (l DiagnosticLine) IsHeading() bool { return l.Level == "" }

// DiagnosticLog is the masked log attached to a feedback report: exactly the
// bytes that are uploaded, and the lines behind them.
type DiagnosticLog struct {
	Lines      []DiagnosticLine
	Text       string
	CapturedAt time.Time
	ValidUntil time.Time
}

// FreshAt keeps the preview and actual attachment identical: an expired preview
// must be replaced and reviewed before the next explicit copy or send.
func (d DiagnosticLog) FreshAt(now time.Time) bool {
	return !d.CapturedAt.IsZero() && !d.ValidUntil.IsZero() && now.UnixNano() >= d.CapturedAt.UnixNano() && now.UnixNano() < d.ValidUntil.UnixNano() && now.Sub(d.CapturedAt) < 5*time.Minute
}

// Bytes is the upload size of the log.
func (d DiagnosticLog) Bytes() int64 { return int64(len(d.Text)) }

// logLineTime parses the "[unix.millis]" prefix of a log line.
func logLineTime(line string) (time.Time, string, bool) {
	if !strings.HasPrefix(line, "[") {
		return time.Time{}, line, false
	}
	end := strings.IndexByte(line, ']')
	if end < 0 {
		return time.Time{}, line, false
	}
	stamp := line[1:end]
	secsText, millisText, _ := strings.Cut(stamp, ".")
	secs, err := strconv.ParseInt(secsText, 10, 64)
	if err != nil {
		return time.Time{}, line, false
	}
	millis, _ := strconv.ParseInt(millisText, 10, 64)
	return time.Unix(secs, millis*int64(time.Millisecond)), strings.TrimSpace(line[end+1:]), true
}

// pruneLogs enforces the retention window: the rotated log is deleted once
// it is older than the cutoff, and expired lines are dropped from the head
// of the live log. Runs when the log file is opened.
func pruneLogs(path, prev string, cutoff time.Time) {
	if info, err := os.Stat(prev); err == nil && info.ModTime().Before(cutoff) {
		_ = os.Remove(prev)
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return
	}
	keepFrom := 0
	offset := 0
	for offset < len(raw) {
		nl := bytes.IndexByte(raw[offset:], '\n')
		lineEnd := len(raw)
		if nl >= 0 {
			lineEnd = offset + nl + 1
		}
		at, _, ok := logLineTime(string(raw[offset:lineEnd]))
		if ok && !at.Before(cutoff) {
			break
		}
		keepFrom = lineEnd
		offset = lineEnd
	}
	if keepFrom == 0 {
		return
	}
	_ = WriteFileAtomic(path, raw[keepFrom:], 0o644)
}

type diagEntry struct {
	at    time.Time
	level string
	msg   string
	count int
}

// diagRun is one launch of the app: from its "app started" line to the next.
type diagRun struct {
	start    time.Time
	launched bool // opened by an "app launch" line
	entries  []diagEntry
	crashed  bool
}

const (
	// diagOlderProblems caps the warnings and errors kept from older runs.
	diagOlderProblems = 40
)

// Lines from before the cleanup carry routine churn that says nothing about
// a problem; they are dropped when read.
var diagNoise = []string{
	"plugin runtime idle-evicted:",
	"[updater] ",
}

func isDiagNoise(msg string) bool {
	for _, n := range diagNoise {
		if strings.HasPrefix(msg, n) {
			return true
		}
	}
	return false
}

// foldKey is a message with its numbers and mask hashes blanked, so "ui
// stall: frame=812ms" and "ui stall: frame=640ms" fold into one line.
func foldKey(level, msg string) string {
	// Preserve distinctions between failures (status, version, checksum, path).
	if level == "WARN" || level == "ERROR" || level == "CRASH" {
		return level + " " + msg
	}
	var b strings.Builder
	b.WriteString(level)
	b.WriteByte(' ')
	digits := false
	for i := 0; i < len(msg); i++ {
		ch := msg[i]
		isDigit := ch >= '0' && ch <= '9' || digits && (ch >= 'a' && ch <= 'f')
		if isDigit {
			if !digits {
				b.WriteByte('#')
			}
			digits = true
			continue
		}
		digits = false
		b.WriteByte(ch)
	}
	return b.String()
}

// fold merges each run of entries that differ only in numbers into its last
// entry, counting them.
func fold(in []diagEntry) []diagEntry {
	out := make([]diagEntry, 0, len(in))
	lastKey := ""
	for _, e := range in {
		key := foldKey(e.level, e.msg)
		if len(out) > 0 && key == lastKey {
			prev := out[len(out)-1]
			e.count = prev.count + max(e.count, 1)
			out[len(out)-1] = e
			continue
		}
		e.count = max(e.count, 1)
		out = append(out, e)
		lastKey = key
	}
	return out
}

// readLogRuns reads the main log inside the retention window and splits it
// into runs of the app.
func readLogRuns(path string, cutoff, now time.Time) []diagRun {
	var runs []diagRun
	seenStart := map[string]bool{}
	for _, name := range []string{filepath.Join(filepath.Dir(path), "block.prev.log"), path} {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			at, rest, ok := logLineTime(sc.Text())
			if !ok || at.Before(cutoff) || at.After(now) {
				continue
			}
			level := "INFO"
			if strings.HasPrefix(rest, "[") {
				if end := strings.IndexByte(rest, ']'); end > 0 {
					level = rest[1:end]
					rest = strings.TrimSpace(rest[end+1:])
				}
			}
			// Older builds tagged every line "(startup)" whatever the moment.
			rest = strings.TrimPrefix(rest, "(startup) ")
			if isDiagNoise(rest) {
				continue
			}
			isLaunch := strings.HasPrefix(rest, "app launch:")
			isStarted := strings.HasPrefix(rest, "app started:")
			if isLaunch || len(runs) == 0 ||
				isStarted && !(runs[len(runs)-1].launched && at.Sub(runs[len(runs)-1].start) < 2*time.Minute) {
				next := diagRun{start: at, launched: isLaunch}
				if isStarted && len(runs) > 0 {
					// Builds without the launch line logged the workspace and
					// its notes opening just before "app started".
					prev := &runs[len(runs)-1]
					k := len(prev.entries)
					for k > 0 && at.Sub(prev.entries[k-1].at) < 3*time.Second {
						k--
					}
					if k < len(prev.entries) {
						next.start = prev.entries[k].at
						next.entries = append(next.entries, prev.entries[k:]...)
						prev.entries = prev.entries[:k]
					}
				}
				runs = append(runs, next)
				seenStart = map[string]bool{}
			}
			// Before the cleanup every idle restart logged a start again.
			if strings.HasPrefix(rest, "plugin started:") {
				if seenStart[rest] {
					continue
				}
				seenStart[rest] = true
			}
			r := &runs[len(runs)-1]
			r.entries = append(r.entries, diagEntry{at: at, level: level, msg: Redact(rest)})
		}
		_ = f.Close()
	}
	return slices.DeleteFunc(runs, func(r diagRun) bool { return len(r.entries) == 0 })
}

type diagCrash struct {
	launch time.Time
	msg    string
}

// readCrashes summarizes the Go panics in crash.log: the panic message and
// the app's own frames nearest to it, newest launch last.
func readCrashes(dir string, cutoff time.Time) []diagCrash {
	f, err := os.Open(filepath.Join(dir, "crash.log"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []diagCrash
	var launch time.Time
	var cur *diagCrash
	frames := 0
	pendingFunc := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "=== launch "):
			stamp := strings.TrimSuffix(strings.TrimPrefix(line, "=== launch "), " ===")
			if t, err := time.Parse(time.RFC3339, stamp); err == nil {
				launch = t
			}
			cur, frames, pendingFunc = nil, 0, ""
			continue
		case strings.HasPrefix(line, "panic: ") || strings.HasPrefix(line, "fatal error: "):
			if launch.IsZero() || launch.Before(cutoff) {
				cur = nil
				continue
			}
			out = append(out, diagCrash{launch: launch, msg: Redact(line)})
			cur, frames, pendingFunc = &out[len(out)-1], 0, ""
			continue
		}
		if cur == nil || frames >= 4 {
			continue
		}
		if strings.HasPrefix(line, "block/") {
			fn := line
			if i := strings.LastIndexByte(fn, '('); i > 0 {
				fn = fn[:i]
			}
			pendingFunc = strings.TrimPrefix(strings.TrimPrefix(fn, "block/"), "internal/")
			continue
		}
		if pendingFunc != "" && strings.HasPrefix(line, "\t") {
			loc := strings.TrimSpace(line)
			if i := strings.LastIndexByte(loc, ' '); i > 0 {
				loc = loc[:i]
			}
			loc = filepath.Base(loc)
			sep := " at "
			if frames > 0 {
				sep = " <- "
			}
			cur.msg += sep + pendingFunc + " (" + loc + ")"
			frames++
			pendingFunc = ""
		}
	}
	return out
}

// On a long-lived process, do not mistake the last retained prior launch for
// the current app or attach a whole day's activity.
var diagnosticProcessStart = time.Now().Truncate(time.Millisecond)

const diagnosticRecentWindow = time.Hour

// ReadDiagnosticLog includes only the current process's recent diagnostics.
// History remains on disk and must be selected explicitly in the preview.
func ReadDiagnosticLog(maxLines int, env []string) DiagnosticLog {
	return readDiagnosticLogAt(maxLines, env, false, time.Now(), diagnosticProcessStart)
}

// ReadDiagnosticLogWithHistory includes retained historical failures only
// after the user opts in to that preview.
func ReadDiagnosticLogWithHistory(maxLines int, env []string) DiagnosticLog {
	return readDiagnosticLogAt(maxLines, env, true, time.Now(), diagnosticProcessStart)
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func readDiagnosticLogAt(maxLines int, env []string, includeHistory bool, now, processStart time.Time) DiagnosticLog {
	path := resolveLogPath()
	logger.mu.Lock()
	if logger.file != nil {
		_ = logger.file.Sync()
	}
	logger.mu.Unlock()

	validUntil := now.Add(5 * time.Minute)
	narrowExpiry := func(at time.Time, window time.Duration) {
		if end := at.Add(window); end.Before(validUntil) {
			validUntil = end
		}
	}
	cutoff := now.Add(-logRetention)
	runs := readLogRuns(path, cutoff, now)
	if includeHistory {
		for _, c := range readCrashes(filepath.Dir(path), cutoff) {
			if c.launch.After(now) || !c.launch.Before(processStart) {
				continue
			}
			// Crash retention is keyed by the original launch; display may use
			// later activity time but must not extend the attachment lifetime.
			narrowExpiry(c.launch, logRetention)
			// A crash belongs to the run its process started; the crash itself
			// happened later, so it closes that run.
			idx, best := -1, 2*time.Minute
			for i, r := range runs {
				// Crash association is approximate for old builds; never associate an
				// orphan crash with the live process, even within two minutes.
				if !r.launched || !r.start.Before(processStart) {
					continue
				}
				if d := r.start.Sub(c.launch).Abs(); d < best {
					idx, best = i, d
				}
			}
			e := diagEntry{at: c.launch, level: "CRASH", msg: c.msg}
			if idx < 0 {
				runs = append(runs, diagRun{start: c.launch, entries: []diagEntry{e}, crashed: true})
				continue
			}
			r := &runs[idx]
			if n := len(r.entries); n > 0 {
				e.at = r.entries[n-1].at
			}
			r.entries = append(r.entries, e)
			r.crashed = true
		}
	}
	sortRuns(runs)

	type section struct {
		title   string
		entries []diagEntry
	}
	var sections []section

	// Exclude startup leftovers, future timestamps, and stale same-process
	// entries. Filter before folding, so stale repeated errors cannot inflate
	// the current count. If the wall clock runs backwards past launch, fail
	// closed to the environment summary instead of importing older errors.
	currentCutoff := maxTime(processStart, now.Add(-diagnosticRecentWindow))
	currentIdx := -1
	for i := len(runs) - 1; i >= 0; i-- {
		r := runs[i]
		if r.crashed {
			continue
		}
		if r.launched && r.start.Before(processStart) {
			break
		}
		if r.start.After(now) {
			continue
		}
		currentIdx = i
		break
	}
	if currentIdx >= 0 {
		cur := runs[currentIdx]
		var recent []diagEntry
		for _, e := range cur.entries {
			if !e.at.Before(currentCutoff) && !e.at.After(now) {
				recent = append(recent, e)
				narrowExpiry(e.at, diagnosticRecentWindow)
			}
		}
		if len(recent) > 0 {
			sections = append(sections, section{title: "this run, last 1 hour", entries: fold(recent)})
		}
	}
	if includeHistory {
		// The optional historical section contains prior-session problems only.
		// Keep current-session old activity excluded even on explicit opt-in.
		var older []diagEntry
		for i, r := range runs {
			if i == currentIdx {
				continue
			}
			if (!r.launched && !r.crashed) || !r.start.Before(processStart) {
				// Rotated/retained fragments without a launch boundary cannot be
				// attributed to a previous process. Never call them history.
				continue
			}
			for _, e := range r.entries {
				if e.level == "WARN" || e.level == "ERROR" || e.level == "CRASH" {
					older = append(older, e)
					narrowExpiry(e.at, logRetention)
				}
			}
		}
		older = foldAll(older)
		if len(older) > diagOlderProblems {
			older = older[len(older)-diagOlderProblems:]
		}
		if len(older) > 0 {
			sections = append(sections, section{title: "earlier runs, problems only", entries: older})
		}
	}

	// Trim to maxLines: older sections give way first, each from its start.
	if maxLines > 0 {
		envCost := 0
		if len(env) > 0 {
			env = env[:min(len(env), max(0, maxLines-1))]
			if len(env) > 0 {
				envCost = len(env) + 1
			}
		}
		budget := max(0, maxLines-envCost-len(sections))
		total := 0
		for _, sec := range sections {
			total += len(sec.entries)
		}
		for i := len(sections) - 1; i >= 0 && total > budget; i-- {
			drop := min(total-budget, len(sections[i].entries))

			sections[i].entries = sections[i].entries[drop:]
			total -= drop
		}
	}

	var lines []DiagnosticLine
	var b strings.Builder
	write := func(l DiagnosticLine) {
		lines = append(lines, l)
		if l.IsHeading() {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString("== ")
			b.WriteString(l.Message)
			b.WriteString(" ==\n")
			return
		}
		if l.Time != "" {
			b.WriteString(l.Time)
			b.WriteByte(' ')
		}
		b.WriteString(l.Level)
		b.WriteByte(' ')
		b.WriteString(l.Message)
		if l.Count > 1 {
			b.WriteString(" (x")
			b.WriteString(strconv.Itoa(l.Count))
			b.WriteByte(')')
		}
		b.WriteByte('\n')
	}
	if len(env) > 0 {
		write(DiagnosticLine{Message: "environment"})
		for _, e := range env {
			write(DiagnosticLine{Level: "ENV", Message: Redact(e)})
		}
	}
	today := now.Local().Format("2006-01-02")
	// Keep the current session first; historical diagnostics cannot imply a current fault.
	for _, sec := range sections {
		if len(sec.entries) == 0 {
			continue
		}
		write(DiagnosticLine{Message: sec.title})
		for _, e := range sec.entries {
			stamp := e.at.Local().Format("15:04:05")
			if e.at.Local().Format("2006-01-02") != today {
				stamp = e.at.Local().Format("01-02 15:04:05")
			}
			write(DiagnosticLine{Time: stamp, Level: e.level, Message: e.msg, Count: e.count})
		}
	}
	return DiagnosticLog{Lines: lines, Text: b.String(), CapturedAt: now, ValidUntil: validUntil}
}

// foldAll merges entries that differ only in numbers anywhere in the list,
// keeping the newest of each with the total count.
func foldAll(in []diagEntry) []diagEntry {
	idx := map[string]int{}
	var out []diagEntry
	for _, e := range in {
		key := foldKey(e.level, e.msg)
		if i, ok := idx[key]; ok {
			n := out[i].count + max(e.count, 1)
			out = append(out[:i], out[i+1:]...)
			for k, v := range idx {
				if v > i {
					idx[k] = v - 1
				}
			}
			e.count = n
		} else {
			e.count = max(e.count, 1)
		}
		idx[key] = len(out)
		out = append(out, e)
	}
	return out
}

func sortRuns(runs []diagRun) {
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].start.Before(runs[j].start) })
}

func runTitle(name string, r diagRun) string {
	return name + ", started " + r.start.Local().Format("01-02 15:04")
}
