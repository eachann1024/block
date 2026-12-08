package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxEmbeddedCoverBytes = 10 << 20
	maxISOBMFFTopBoxes    = 4096
	maxISOBMFFChildBoxes  = 512
	maxEBMLTopElements    = 256
	maxEBMLAttachments    = 64
)

func extractEmbeddedCover(cleanPath string, fileSize int64) (image.Image, bool) {
	if fileSize < 12 {
		return nil, false
	}
	f, err := os.Open(cleanPath)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	var head [12]byte
	if _, err := f.ReadAt(head[:], 0); err != nil {
		return nil, false
	}

	switch string(head[4:8]) {
	case "ftyp", "moov", "mdat", "wide":
		if img, ok := extractMP4Cover(f, fileSize); ok {
			return img, true
		}
	}
	if bytes.Equal(head[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		if img, ok := extractMKVCover(f, fileSize); ok {
			return img, true
		}
	}
	return nil, false
}

// --- ISOBMFF (MP4 / MOV / M4V) ---

type isoBox struct {
	typ     [4]byte
	dataOff int64
	dataEnd int64
	nextOff int64
}

func readISOBox(r io.ReaderAt, off, limit int64) (isoBox, bool) {
	if off < 0 || off+8 > limit {
		return isoBox{}, false
	}
	var hdr [16]byte
	if _, err := r.ReadAt(hdr[:8], off); err != nil {
		return isoBox{}, false
	}
	size32 := binary.BigEndian.Uint32(hdr[0:4])
	var typ [4]byte
	copy(typ[:], hdr[4:8])

	var size int64
	var headerLen int64 = 8
	switch size32 {
	case 0:
		size = limit - off
	case 1:
		if off+16 > limit {
			return isoBox{}, false
		}
		if _, err := r.ReadAt(hdr[8:16], off+8); err != nil {
			return isoBox{}, false
		}
		size64 := binary.BigEndian.Uint64(hdr[8:16])
		if size64 < 16 || size64 > uint64(limit-off) {
			return isoBox{}, false
		}
		size = int64(size64)
		headerLen = 16
	default:
		size = int64(size32)
	}

	if size < headerLen || off+size > limit {
		return isoBox{}, false
	}
	return isoBox{
		typ:     typ,
		dataOff: off + headerLen,
		dataEnd: off + size,
		nextOff: off + size,
	}, true
}

func findISOBox(r io.ReaderAt, start, end int64, target string, maxBoxes int) (isoBox, bool) {
	off := start
	for i := 0; i < maxBoxes && off+8 <= end; i++ {
		box, ok := readISOBox(r, off, end)
		if !ok {
			return isoBox{}, false
		}
		if string(box.typ[:]) == target {
			return box, true
		}
		if box.nextOff <= off {
			return isoBox{}, false
		}
		off = box.nextOff
	}
	return isoBox{}, false
}

func extractMP4Cover(r io.ReaderAt, fileSize int64) (image.Image, bool) {
	moov, ok := findISOBox(r, 0, fileSize, "moov", maxISOBMFFTopBoxes)
	if !ok {
		return nil, false
	}

	var meta isoBox
	if udta, ok := findISOBox(r, moov.dataOff, moov.dataEnd, "udta", maxISOBMFFChildBoxes); ok {
		meta, ok = findISOBox(r, udta.dataOff, udta.dataEnd, "meta", maxISOBMFFChildBoxes)
		if !ok {
			meta = isoBox{}
		}
	}
	if meta.dataEnd == 0 {
		var found bool
		meta, found = findISOBox(r, moov.dataOff, moov.dataEnd, "meta", maxISOBMFFChildBoxes)
		if !found {
			return nil, false
		}
	}

	metaStart := resolveISOMetaChildStart(r, meta.dataOff, meta.dataEnd)
	ilst, ok := findISOBox(r, metaStart, meta.dataEnd, "ilst", maxISOBMFFChildBoxes)
	if !ok {
		return nil, false
	}

	off := ilst.dataOff
	for i := 0; i < maxISOBMFFChildBoxes && off+8 <= ilst.dataEnd; i++ {
		item, ok := readISOBox(r, off, ilst.dataEnd)
		if !ok || item.nextOff <= off {
			break
		}
		off = item.nextOff
		if string(item.typ[:]) != "covr" {
			continue
		}
		if img, ok := extractMP4CovrBox(r, item.dataOff, item.dataEnd); ok {
			return img, true
		}
	}
	return nil, false
}

func resolveISOMetaChildStart(r io.ReaderAt, start, end int64) int64 {
	if end-start < 12 {
		return start + 4
	}
	var peek [12]byte
	if _, err := r.ReadAt(peek[:], start); err != nil {
		return start + 4
	}
	if isKnownMetaChild(string(peek[8:12])) {
		return start + 4
	}
	if isKnownMetaChild(string(peek[4:8])) {
		return start
	}
	return start + 4
}

func isKnownMetaChild(fourcc string) bool {
	switch fourcc {
	case "hdlr", "ilst", "keys", "mhdr", "free", "skip", "pitm", "iinf", "iloc":
		return true
	default:
		return false
	}
}

func extractMP4CovrBox(r io.ReaderAt, start, end int64) (image.Image, bool) {
	off := start
	for i := 0; i < 32 && off+8 <= end; i++ {
		dataBox, ok := readISOBox(r, off, end)
		if !ok || dataBox.nextOff <= off {
			break
		}
		off = dataBox.nextOff
		if string(dataBox.typ[:]) != "data" {
			continue
		}
		payloadOff := dataBox.dataOff + 8 // skip 4-byte type + 4-byte locale
		payloadLen := dataBox.dataEnd - payloadOff
		if payloadLen <= 0 || payloadLen > maxEmbeddedCoverBytes {
			continue
		}
		raw := make([]byte, payloadLen)
		if _, err := r.ReadAt(raw, payloadOff); err != nil {
			continue
		}
		if img, _, _, err := DecodeRaster(raw); err == nil {
			return img, true
		}
	}
	return nil, false
}

// --- EBML (MKV / WebM) ---

const (
	ebmlIDHeader       uint64 = 0x1A45DFA3
	ebmlIDSegment      uint64 = 0x18538067
	ebmlIDSeekHead     uint64 = 0x114D9B74
	ebmlIDSeek         uint64 = 0x4DBB
	ebmlIDSeekID       uint64 = 0x53AB
	ebmlIDSeekPosition uint64 = 0x53AC
	ebmlIDCluster      uint64 = 0x1F43B675
	ebmlIDAttachments  uint64 = 0x1941A469
	ebmlIDAttachedFile uint64 = 0x61A7
	ebmlIDFileName     uint64 = 0x466E
	ebmlIDFileMimeType uint64 = 0x4660
	ebmlIDFileData     uint64 = 0x465C
)

type ebmlElem struct {
	id          uint64
	dataOff     int64
	dataSize    int64
	unknownSize bool
	nextOff     int64
}

func readEBMLVINT(r io.ReaderAt, off, limit int64, maskLeading bool) (val uint64, width int64, unknown bool, ok bool) {
	if off < 0 || off >= limit {
		return 0, 0, false, false
	}
	var buf [8]byte
	if _, err := r.ReadAt(buf[:1], off); err != nil {
		return 0, 0, false, false
	}
	first := buf[0]
	if first == 0 {
		return 0, 0, false, false
	}
	var n int64 = 1
	mask := byte(0x80)
	for first&mask == 0 {
		mask >>= 1
		n++
		if n > 8 {
			return 0, 0, false, false
		}
	}
	if off+n > limit {
		return 0, 0, false, false
	}
	if n > 1 {
		if _, err := r.ReadAt(buf[1:n], off+1); err != nil {
			return 0, 0, false, false
		}
	}

	b0 := first
	if maskLeading {
		b0 &^= mask
	}
	val = uint64(b0)
	for i := int64(1); i < n; i++ {
		val = (val << 8) | uint64(buf[i])
	}
	if maskLeading {
		allOnes := (uint64(1) << (7 * uint(n))) - 1
		if val == allOnes {
			unknown = true
		}
	}
	return val, n, unknown, true
}

func readEBMLElem(r io.ReaderAt, off, limit int64) (ebmlElem, bool) {
	id, idLen, _, ok := readEBMLVINT(r, off, limit, false)
	if !ok {
		return ebmlElem{}, false
	}
	size, sizeLen, unknown, ok := readEBMLVINT(r, off+idLen, limit, true)
	if !ok {
		return ebmlElem{}, false
	}
	dataOff := off + idLen + sizeLen
	if unknown {
		return ebmlElem{
			id:          id,
			dataOff:     dataOff,
			dataSize:    limit - dataOff,
			unknownSize: true,
			nextOff:     limit,
		}, true
	}
	if size > uint64(limit-dataOff) {
		return ebmlElem{}, false
	}
	nextOff := dataOff + int64(size)
	return ebmlElem{
		id:       id,
		dataOff:  dataOff,
		dataSize: int64(size),
		nextOff:  nextOff,
	}, true
}

func extractMKVCover(r io.ReaderAt, fileSize int64) (image.Image, bool) {
	// Skip EBML header and find Segment.
	off := int64(0)
	var seg ebmlElem
	foundSeg := false
	for i := 0; i < 8 && off < fileSize; i++ {
		elem, ok := readEBMLElem(r, off, fileSize)
		if !ok {
			return nil, false
		}
		if elem.id == ebmlIDSegment {
			seg = elem
			foundSeg = true
			break
		}
		if elem.unknownSize || elem.nextOff <= off {
			return nil, false
		}
		off = elem.nextOff
	}
	if !foundSeg {
		return nil, false
	}

	segStart := seg.dataOff
	segEnd := seg.nextOff
	cur := segStart

	for i := 0; i < maxEBMLTopElements && cur < segEnd; i++ {
		elem, ok := readEBMLElem(r, cur, segEnd)
		if !ok {
			break
		}
		switch elem.id {
		case ebmlIDAttachments:
			if img, ok := parseMKVAttachments(r, elem.dataOff, elem.nextOff); ok {
				return img, true
			}
		case ebmlIDSeekHead:
			if attPos, ok := findMKVAttachmentsInSeekHead(r, elem.dataOff, elem.nextOff); ok {
				target := segStart + attPos
				if target >= segStart && target < segEnd {
					if attElem, ok := readEBMLElem(r, target, segEnd); ok && attElem.id == ebmlIDAttachments {
						if img, ok := parseMKVAttachments(r, attElem.dataOff, attElem.nextOff); ok {
							return img, true
						}
					}
				}
			}
		case ebmlIDCluster:
			if elem.unknownSize {
				return nil, false
			}
		}
		if elem.unknownSize || elem.nextOff <= cur {
			break
		}
		cur = elem.nextOff
	}
	return nil, false
}

func findMKVAttachmentsInSeekHead(r io.ReaderAt, start, end int64) (int64, bool) {
	off := start
	for i := 0; i < 64 && off < end; i++ {
		elem, ok := readEBMLElem(r, off, end)
		if !ok || elem.unknownSize || elem.nextOff <= off {
			break
		}
		off = elem.nextOff
		if elem.id != ebmlIDSeek {
			continue
		}
		var seekID uint64
		var seekPos int64 = -1
		sub := elem.dataOff
		for j := 0; j < 8 && sub < elem.nextOff; j++ {
			child, ok := readEBMLElem(r, sub, elem.nextOff)
			if !ok || child.unknownSize || child.nextOff <= sub {
				break
			}
			sub = child.nextOff
			switch child.id {
			case ebmlIDSeekID:
				if child.dataSize > 0 && child.dataSize <= 8 {
					var b [8]byte
					if _, err := r.ReadAt(b[:child.dataSize], child.dataOff); err == nil {
						var v uint64
						for k := int64(0); k < child.dataSize; k++ {
							v = (v << 8) | uint64(b[k])
						}
						seekID = v
					}
				}
			case ebmlIDSeekPosition:
				if child.dataSize > 0 && child.dataSize <= 8 {
					var b [8]byte
					if _, err := r.ReadAt(b[:child.dataSize], child.dataOff); err == nil {
						var v uint64
						for k := int64(0); k < child.dataSize; k++ {
							v = (v << 8) | uint64(b[k])
						}
						if v <= uint64(1<<62) {
							seekPos = int64(v)
						}
					}
				}
			}
		}
		if seekID == ebmlIDAttachments && seekPos >= 0 {
			return seekPos, true
		}
	}
	return 0, false
}

type mkvAttachmentCandidate struct {
	priority int
	dataOff  int64
	dataSize int64
}

func parseMKVAttachments(r io.ReaderAt, start, end int64) (image.Image, bool) {
	var candidates []mkvAttachmentCandidate
	off := start
	for i := 0; i < maxEBMLAttachments && off < end; i++ {
		elem, ok := readEBMLElem(r, off, end)
		if !ok || elem.unknownSize || elem.nextOff <= off {
			break
		}
		off = elem.nextOff
		if elem.id != ebmlIDAttachedFile {
			continue
		}

		var name, mime string
		var dataOff, dataSize int64
		sub := elem.dataOff
		for j := 0; j < 32 && sub < elem.nextOff; j++ {
			child, ok := readEBMLElem(r, sub, elem.nextOff)
			if !ok || child.unknownSize || child.nextOff <= sub {
				break
			}
			sub = child.nextOff
			switch child.id {
			case ebmlIDFileName:
				if child.dataSize > 0 && child.dataSize <= 512 {
					buf := make([]byte, child.dataSize)
					if _, err := r.ReadAt(buf, child.dataOff); err == nil {
						name = string(buf)
					}
				}
			case ebmlIDFileMimeType:
				if child.dataSize > 0 && child.dataSize <= 256 {
					buf := make([]byte, child.dataSize)
					if _, err := r.ReadAt(buf, child.dataOff); err == nil {
						mime = string(buf)
					}
				}
			case ebmlIDFileData:
				dataOff = child.dataOff
				dataSize = child.dataSize
			}
		}

		if dataSize <= 0 || dataSize > maxEmbeddedCoverBytes {
			continue
		}
		prio := mkvCoverPriority(name, mime)
		if prio == 0 {
			continue
		}
		candidates = append(candidates, mkvAttachmentCandidate{
			priority: prio,
			dataOff:  dataOff,
			dataSize: dataSize,
		})
	}

	if len(candidates) == 0 {
		return nil, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].priority < candidates[j].priority
	})

	for _, c := range candidates {
		raw := make([]byte, c.dataSize)
		if _, err := r.ReadAt(raw, c.dataOff); err != nil {
			continue
		}
		if img, _, _, err := DecodeRaster(raw); err == nil {
			return img, true
		}
	}
	return nil, false
}

func mkvCoverPriority(name, mime string) int {
	lowerName := strings.ToLower(strings.TrimSpace(filepath.Base(name)))
	lowerMime := strings.ToLower(strings.TrimSpace(mime))

	if strings.HasPrefix(lowerName, "cover_land.") {
		return 1
	}
	if strings.HasPrefix(lowerName, "cover.") {
		return 2
	}
	if strings.HasPrefix(lowerName, "small_cover_land.") || strings.HasPrefix(lowerName, "small_cover.") {
		return 3
	}
	if strings.HasPrefix(lowerMime, "image/") {
		return 4
	}
	switch filepath.Ext(lowerName) {
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".gif":
		return 5
	default:
		return 0
	}
}
