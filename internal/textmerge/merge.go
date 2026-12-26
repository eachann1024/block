package textmerge

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Options tunes Merge3.
type Options struct {
	// ConflictTitle opens the callout that keeps the disk side of a conflict.
	ConflictTitle string
	// DeletedNote fills that callout when the disk side removed the part.
	DeletedNote string
	// Timeout bounds the time spent diffing; parts not compared in time are
	// treated as conflicting, which keeps both sides.
	Timeout time.Duration
}

// Result is the outcome of Merge3.
type Result struct {
	Text      string
	Conflicts int // conflicting regions kept as callouts
}

const byteOrderMark = "\uFEFF"

const (
	defaultTimeout = 250 * time.Millisecond
	// refineLimit caps the bytes a conflicting line region may hold before
	// a word-level merge is attempted inside it.
	refineLimit = 256 << 10
)

// Merge3 merges the changes base→local and base→disk. Changes that do not
// overlap are combined; text inserted by both sides at the same place is kept
// in local-then-disk order. Where both sides changed the same text
// differently, local wins in place and the disk version follows in a
// [!CAUTION] callout after the enclosing Markdown block, so neither side's
// text is dropped.
//
// Line endings are compared as \n and written back in the style the disk
// text uses; a BOM and the final newline merge as their own three-way flags.
func Merge3(base, local, disk string, opt Options) Result {
	if opt.Timeout <= 0 {
		opt.Timeout = defaultTimeout
	}
	switch {
	case local == base || local == disk:
		return Result{Text: disk}
	case disk == base:
		return Result{Text: local}
	}
	crlf := usesCRLF(disk)
	if disk == "" {
		crlf = usesCRLF(local)
	}
	b, l, d := split(base), split(local), split(disk)
	withBOM := pick(b.bom, l.bom, d.bom)
	trailing := pick(b.trailing, l.trailing, d.trailing)

	m := &merger{opt: opt, ids: make(map[string]int)}
	out := m.mergeLines(b.lines, l.lines, d.lines)
	out = insertConflicts(out, m.conflicts, opt)

	text := strings.Join(out, "\n")
	if trailing && len(out) > 0 {
		text += "\n"
	}
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if withBOM {
		text = byteOrderMark + text
	}
	return Result{Text: text, Conflicts: len(m.conflicts)}
}

type parts struct {
	lines    []string
	bom      bool
	trailing bool
}

func split(s string) parts {
	var p parts
	if strings.HasPrefix(s, byteOrderMark) {
		p.bom = true
		s = s[len(byteOrderMark):]
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if strings.HasSuffix(s, "\n") {
		p.trailing = true
		s = s[:len(s)-1]
	}
	if s != "" || p.trailing {
		p.lines = strings.Split(s, "\n")
	}
	return p
}

// usesCRLF reports whether most line breaks in s are \r\n.
func usesCRLF(s string) bool {
	crlf := strings.Count(s, "\r\n")
	return crlf > 0 && crlf*2 >= strings.Count(s, "\n")
}

func pick[T comparable](base, local, disk T) T {
	if local != base {
		return local
	}
	return disk
}

type conflict struct {
	at   int // index in the merged lines right after the local side
	disk []string
}

type merger struct {
	opt       Options
	ids       map[string]int
	conflicts []conflict
}

// deadline gives each diff its own time budget, so one slow side does not
// starve the other.
func (m *merger) deadline() time.Time { return time.Now().Add(m.opt.Timeout) }

func (m *merger) intern(items []string) []int {
	out := make([]int, len(items))
	for i, s := range items {
		id, ok := m.ids[s]
		if !ok {
			id = len(m.ids)
			m.ids[s] = id
		}
		out[i] = id
	}
	return out
}

func (m *merger) mergeLines(base, local, disk []string) []string {
	o, a, b := m.intern(base), m.intern(local), m.intern(disk)
	chunks := diff3(len(o), len(a), len(b), diffInts(o, a, m.deadline()), diffInts(o, b, m.deadline()))
	out := make([]string, 0, max(len(local), len(disk)))
	for _, c := range chunks {
		if c.stable {
			out = append(out, base[c.o0:c.o1]...)
			continue
		}
		oc, ac, bc := o[c.o0:c.o1], a[c.a0:c.a1], b[c.b0:c.b1]
		switch {
		case slices.Equal(ac, oc) || slices.Equal(ac, bc):
			out = append(out, disk[c.b0:c.b1]...)
		case slices.Equal(bc, oc):
			out = append(out, local[c.a0:c.a1]...)
		case len(oc) == 0:
			// Both sides added lines here: keep both.
			out = append(out, local[c.a0:c.a1]...)
			out = append(out, disk[c.b0:c.b1]...)
		default:
			if merged, ok := m.refine(base[c.o0:c.o1], local[c.a0:c.a1], disk[c.b0:c.b1]); ok {
				out = append(out, merged...)
				continue
			}
			out = append(out, local[c.a0:c.a1]...)
			m.conflicts = append(m.conflicts, conflict{at: len(out), disk: disk[c.b0:c.b1]})
		}
	}
	return out
}

// refine merges one conflicting line region word by word. It fails when the
// two sides changed the same words differently.
func (m *merger) refine(base, local, disk []string) ([]string, bool) {
	bs, ls, ds := strings.Join(base, "\n"), strings.Join(local, "\n"), strings.Join(disk, "\n")
	if len(bs)+len(ls)+len(ds) > refineLimit {
		return nil, false
	}
	ot, lt, dt := tokenize(bs), tokenize(ls), tokenize(ds)
	o, a, b := m.intern(ot), m.intern(lt), m.intern(dt)
	po, pa, pb := prefixWeights(ot), prefixWeights(lt), prefixWeights(dt)
	deadline := m.deadline()
	runsA := diffInts(o, a, deadline)
	runsB := diffInts(o, b, deadline)
	if time.Now().After(deadline) {
		return nil, false
	}
	runsA = cleanupSemantic(runsA, po, pa)
	runsB = cleanupSemantic(runsB, po, pb)
	var sb strings.Builder
	sb.Grow(max(len(ls), len(ds)))
	for _, c := range diff3(len(o), len(a), len(b), runsA, runsB) {
		if c.stable {
			writeAll(&sb, ot[c.o0:c.o1])
			continue
		}
		oc, ac, bc := o[c.o0:c.o1], a[c.a0:c.a1], b[c.b0:c.b1]
		switch {
		case slices.Equal(ac, oc) || slices.Equal(ac, bc):
			writeAll(&sb, dt[c.b0:c.b1])
		case slices.Equal(bc, oc):
			writeAll(&sb, lt[c.a0:c.a1])
		case len(oc) == 0:
			writeAll(&sb, lt[c.a0:c.a1])
			writeAll(&sb, dt[c.b0:c.b1])
		default:
			return nil, false
		}
	}
	return strings.Split(sb.String(), "\n"), true
}

func writeAll(sb *strings.Builder, toks []string) {
	for _, t := range toks {
		sb.WriteString(t)
	}
}

func prefixWeights(toks []string) []int {
	p := make([]int, len(toks)+1)
	for i, t := range toks {
		p[i+1] = p[i] + utf8.RuneCountInString(t)
	}
	return p
}

// tokenize splits s into words, runs of blanks, line breaks and single other
// characters; each CJK character is its own token.
func tokenize(s string) []string {
	toks := make([]string, 0, len(s)/3+1)
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		j := i + sz
		switch {
		case r == ' ' || r == '\t':
			for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
				j++
			}
		case isWordRune(r):
			for j < len(s) {
				r2, sz2 := utf8.DecodeRuneInString(s[j:])
				if !isWordRune(r2) {
					break
				}
				j += sz2
			}
		}
		toks = append(toks, s[i:j])
		i = j
	}
	return toks
}

func isWordRune(r rune) bool {
	if r < utf8.RuneSelf {
		return r == '_' || ('0' <= r && r <= '9') || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z')
	}
	if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
		return false
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}

// insertConflicts places a callout holding the disk side of each conflict
// after the Markdown block that ends the local side: at the next blank line
// outside fenced code, math or front matter, or at the end.
func insertConflicts(lines []string, conflicts []conflict, opt Options) []string {
	if len(conflicts) == 0 {
		return lines
	}
	breakable := blockBreaks(lines)
	at := make([]int, len(conflicts))
	for i, c := range conflicts {
		j := c.at
		for j < len(lines) && !breakable[j] {
			j++
		}
		at[i] = j
	}
	out := make([]string, 0, len(lines)+8*len(conflicts))
	next := 0
	for i, c := range conflicts {
		out = append(out, lines[next:at[i]]...)
		next = at[i]
		if n := len(out); n > 0 && strings.TrimSpace(out[n-1]) != "" {
			out = append(out, "")
		}
		// lines[next], when present, is the blank line that closes the callout.
		out = append(out, calloutLines(c.disk, opt)...)
	}
	return append(out, lines[next:]...)
}

func calloutLines(disk []string, opt Options) []string {
	title := opt.ConflictTitle
	if title == "" {
		title = "Disk version (conflicts with local edits)"
	}
	out := []string{"> [!CAUTION]", "> " + title, ">"}
	if len(disk) == 0 || (len(disk) == 1 && strings.TrimSpace(disk[0]) == "") {
		note := opt.DeletedNote
		if note == "" {
			note = "(removed on disk)"
		}
		return append(out, "> "+note)
	}
	for _, l := range disk {
		if l == "" {
			out = append(out, ">")
		} else {
			out = append(out, "> "+l)
		}
	}
	return out
}

// blockBreaks marks blank lines that end a Markdown block, skipping those
// inside fenced code, $$ math and leading front matter.
func blockBreaks(lines []string) []bool {
	out := make([]bool, len(lines))
	var fence string
	math := false
	front := len(lines) > 0 && strings.TrimRight(lines[0], " \t") == "---"
	for i, raw := range lines {
		if front {
			if i > 0 {
				t := strings.TrimRight(raw, " \t")
				if t == "---" || t == "..." {
					front = false
				}
			}
			continue
		}
		t := strings.TrimLeft(raw, " \t>")
		t = strings.TrimLeft(t, " \t")
		switch {
		case fence != "":
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			continue
		case math:
			if strings.TrimSpace(t) == "$$" {
				math = false
			}
			continue
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			n := 0
			for n < len(t) && t[n] == t[0] {
				n++
			}
			fence = t[:n]
			continue
		case strings.TrimSpace(t) == "$$":
			math = true
			continue
		}
		out[i] = strings.TrimSpace(raw) == ""
	}
	return out
}

// Edit replaces the bytes [Start, End) of a text with Text.
type Edit struct {
	Start, End int
	Text       string
}

// Edits returns line-granular edits that turn from into to, with offsets in
// from; applying them in order (all offsets refer to from) yields to.
func Edits(from, to string) []Edit {
	if from == to {
		return nil
	}
	fl := strings.SplitAfter(from, "\n")
	tl := strings.SplitAfter(to, "\n")
	ids := make(map[string]int)
	intern := func(items []string) []int {
		out := make([]int, len(items))
		for i, s := range items {
			id, ok := ids[s]
			if !ok {
				id = len(ids)
				ids[s] = id
			}
			out[i] = id
		}
		return out
	}
	runs := diffInts(intern(fl), intern(tl), time.Now().Add(defaultTimeout))
	off := make([]int, len(fl)+1)
	for i, l := range fl {
		off[i+1] = off[i] + len(l)
	}
	var edits []Edit
	ai, bi := 0, 0
	flush := func(a1, b1 int) {
		if a1 > ai || b1 > bi {
			edits = append(edits, Edit{Start: off[ai], End: off[a1], Text: strings.Join(tl[bi:b1], "")})
		}
	}
	for _, r := range runs {
		flush(r.a, r.b)
		ai, bi = r.a+r.n, r.b+r.n
	}
	flush(len(fl), len(tl))
	return edits
}
