package collab

import (
	"crypto/rand"
	"encoding/binary"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/reearth/ygo/crdt"
)

const ytextRootName = "md"

// CRDTDocument wraps a pure-Go ygo CRDT document synchronized over encrypted Yjs updates.
type CRDTDocument struct {
	mu      sync.Mutex
	doc     *crdt.Doc
	text    *crdt.YText
	lastMD  string
	pending [][]byte
}

const maxYjsClientIDMask = uint64(0x0000FFFFFFFFFFFF) // keep strictly within Yjs 53-bit varuint safe range

func randomCRDTClientID() uint64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return (binary.BigEndian.Uint64(b[:]) & maxYjsClientIDMask) | 1
}

// NewCRDTDocument creates a fresh CRDT document initialized with optional Markdown text.
func NewCRDTDocument(clientID uint64, initialMD string) *CRDTDocument {
	clientID &= maxYjsClientIDMask
	if clientID == 0 {
		clientID = randomCRDTClientID()
	}
	doc := crdt.New(crdt.WithClientID(crdt.ClientID(clientID)), crdt.WithGC(true))
	txt := doc.GetText(ytextRootName)
	d := &CRDTDocument{
		doc:  doc,
		text: txt,
	}
	doc.OnUpdate(func(u []byte, origin any) {
		if origin == "local" || origin == "merge-disk" {
			cp := make([]byte, len(u))
			copy(cp, u)
			d.pending = append(d.pending, cp)
		}
	})
	if initialMD != "" {
		doc.Transact(func(tx *crdt.Transaction) {
			txt.Insert(tx, 0, initialMD, nil)
		}, "init")
		d.lastMD = initialMD
	}
	return d
}

// Markdown returns the current CRDT Markdown string.
func (d *CRDTDocument) Markdown() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.text.ToString()
}

// SetBaseSyncedMD records the last text synchronized with the editor model
// without rewriting the CRDT (prevents normalization ping-pong loops).
func (d *CRDTDocument) SetBaseSyncedMD(md string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lastMD = md
}

// StateVector returns encoded Yjs state vector bytes (clocks only, zero content).
func (d *CRDTDocument) StateVector() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return crdt.EncodeStateVectorV1(d.doc)
}

// EncodeStateAsUpdate returns the full Yjs state update (or diff against remoteSV).
func (d *CRDTDocument) EncodeStateAsUpdate(remoteSV []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(remoteSV) > 0 {
		sv, err := crdt.DecodeStateVectorV1(remoteSV)
		if err == nil {
			return crdt.EncodeStateAsUpdateV1(d.doc, sv), nil
		}
	}
	return crdt.EncodeStateAsUpdateV1(d.doc, nil), nil
}

// SnapshotState encodes the full Yjs doc binary snapshot (for disk fork merges & caching).
func (d *CRDTDocument) SnapshotState() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return crdt.EncodeStateAsUpdateV1(d.doc, nil)
}

// LoadSnapshot applies a stored snapshot into this document with "init" origin (no outgoing echo).
func (d *CRDTDocument) LoadSnapshot(snap []byte) error {
	if len(snap) == 0 {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := crdt.ApplyUpdateV1(d.doc, snap, "init"); err != nil {
		return err
	}
	d.lastMD = d.text.ToString()
	return nil
}

// CommitLocalMarkdown diffs nextMD against the current CRDT text and produces
// the incremental Yjs update bytes if anything changed.
func (d *CRDTDocument) CommitLocalMarkdown(nextMD string) ([]byte, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cur := d.text.ToString()
	// Use lastMD only to avoid spurious commits when editor normalizes cleanly;
	// actual CRDT edits always diff against cur so positions stay exact.
	if nextMD == d.lastMD || nextMD == cur {
		d.lastMD = nextMD
		return nil, false
	}
	pos, del, ins := DiffUTF16(cur, nextMD)
	if del == 0 && ins == "" {
		d.lastMD = cur
		return nil, false
	}
	d.pending = nil
	d.doc.Transact(func(tx *crdt.Transaction) {
		if del > 0 {
			d.text.Delete(tx, pos, del)
		}
		if ins != "" {
			d.text.Insert(tx, pos, ins, nil)
		}
	}, "local")
	d.lastMD = d.text.ToString()
	if len(d.pending) == 0 {
		return nil, false
	}
	if len(d.pending) == 1 {
		u := d.pending[0]
		d.pending = nil
		return u, true
	}
	merged, err := crdt.MergeUpdatesV1(d.pending...)
	d.pending = nil
	if err != nil {
		return crdt.EncodeStateAsUpdateV1(d.doc, nil), true
	}
	return merged, true
}

// ApplyRemoteUpdate integrates a decrypted Yjs V1 update from another peer.
// Returns the updated Markdown string and whether the rendered text actually changed.
func (d *CRDTDocument) ApplyRemoteUpdate(update []byte) (md string, changed bool, err error) {
	if len(update) == 0 {
		return d.Markdown(), false, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	before := d.text.ToString()
	if err := crdt.ApplyUpdateV1(d.doc, update, "remote"); err != nil {
		return before, false, err
	}
	after := d.text.ToString()
	if after == before {
		return after, false, nil
	}
	repaired := RepairConcurrentMarkdown(after)
	d.lastMD = repaired
	return repaired, true, nil
}

// ForkAndMergeDisk merges an external on-disk Markdown edit (originating from baseStateSnap -> diskMD)
// into the active collaborative CRDT document without discarding remote peers' edits.
func (d *CRDTDocument) ForkAndMergeDisk(baseStateSnap []byte, diskMD string) (mergedMD string, outgoingUpdate []byte, changed bool, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	var baseDoc *crdt.Doc
	var baseText *crdt.YText
	forkID := randomCRDTClientID()
	baseDoc = crdt.New(crdt.WithClientID(crdt.ClientID(forkID)), crdt.WithGC(true))
	baseText = baseDoc.GetText(ytextRootName)

	if len(baseStateSnap) > 0 {
		if err := crdt.ApplyUpdateV1(baseDoc, baseStateSnap, "fork-init"); err != nil {
			return "", nil, false, err
		}
	} else {
		// Fall back to current snapshot if caller didn't capture S0
		snap := crdt.EncodeStateAsUpdateV1(d.doc, nil)
		_ = crdt.ApplyUpdateV1(baseDoc, snap, "fork-init")
	}

	baseStr := baseText.ToString()
	if baseStr == diskMD {
		return d.text.ToString(), nil, false, nil
	}
	pos, del, ins := DiffUTF16(baseStr, diskMD)
	baseDoc.Transact(func(tx *crdt.Transaction) {
		if del > 0 {
			baseText.Delete(tx, pos, del)
		}
		if ins != "" {
			baseText.Insert(tx, pos, ins, nil)
		}
	}, "disk")

	svBefore := crdt.EncodeStateVectorV1(d.doc)
	beforeLive := d.text.ToString()
	forkState := crdt.EncodeStateAsUpdateV1(baseDoc, nil)
	if err := crdt.ApplyUpdateV1(d.doc, forkState, "remote"); err != nil {
		return beforeLive, nil, false, err
	}
	afterLive := d.text.ToString()
	sv, err := crdt.DecodeStateVectorV1(svBefore)
	if err != nil {
		outgoingUpdate = crdt.EncodeStateAsUpdateV1(d.doc, nil)
	} else {
		outgoingUpdate = crdt.EncodeStateAsUpdateV1(d.doc, sv)
	}
	d.lastMD = afterLive
	return afterLive, outgoingUpdate, afterLive != beforeLive || len(outgoingUpdate) > 0, nil
}

// EncodeRelativeCursor encodes a UTF-16 offset into Yjs RelativePosition bytes.
func (d *CRDTDocument) EncodeRelativeCursor(u16Offset int) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := d.text.Len()
	if u16Offset < 0 {
		u16Offset = 0
	}
	if u16Offset > n {
		u16Offset = n
	}
	assoc := 0
	if u16Offset == n {
		assoc = -1
	}
	rp := crdt.CreateRelativePositionFromIndex(d.text, u16Offset, assoc)
	return crdt.EncodeRelativePosition(rp)
}

// ResolveRelativeCursor decodes a peer's RelativePosition back to a current UTF-16 offset.
func (d *CRDTDocument) ResolveRelativeCursor(encoded []byte) (int, bool) {
	if len(encoded) == 0 {
		return 0, false
	}
	rp, err := crdt.DecodeRelativePosition(encoded)
	if err != nil {
		return 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	abs, ok := crdt.ToAbsolutePosition(d.doc, rp)
	if !ok {
		return 0, false
	}
	return abs.Index, true
}

// DiffUTF16 computes the single contiguous common-prefix/common-suffix diff between a and b
// returning UTF-16 start offset, deleted UTF-16 code units, and inserted UTF-8 string.
func DiffUTF16(a, b string) (pos, del int, ins string) {
	if a == b {
		return 0, 0, ""
	}
	ar, br := []rune(a), []rune(b)
	p := 0
	for p < len(ar) && p < len(br) && ar[p] == br[p] {
		p++
	}
	s := 0
	for s < len(ar)-p && s < len(br)-p && ar[len(ar)-1-s] == br[len(br)-1-s] {
		s++
	}
	return UTF16LenRunes(ar[:p]), UTF16LenRunes(ar[p : len(ar)-s]), string(br[p : len(br)-s])
}

func UTF16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

func UTF16LenRunes(r []rune) int {
	n := 0
	for _, ch := range r {
		if ch > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// RepairConcurrentMarkdown repairs benign concurrent formatting boundary splits
// (such as concurrent bold edits leaving dangling unmatched `**` outside code blocks).
func RepairConcurrentMarkdown(src string) string {
	lines := strings.Split(src, "\n")
	inFence := false
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		// Skip inline code tokens when counting bold delimiters
		outside := stripInlineCodeSpans(line)
		if strings.Count(outside, "**")%2 == 1 {
			lines[i] = line + "**"
			changed = true
		}
	}
	if !changed {
		return src
	}
	return strings.Join(lines, "\n")
}

func stripInlineCodeSpans(s string) string {
	if !strings.ContainsRune(s, '`') {
		return s
	}
	var sb strings.Builder
	inCode := false
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			inCode = !inCode
			continue
		}
		if !inCode {
			sb.WriteByte(s[i])
		}
	}
	return sb.String()
}
