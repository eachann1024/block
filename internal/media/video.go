package media

import "bytes"

// IsVideo recognizes the file containers accepted for local media. The
// platform decoder still validates the container and its streams.
func IsVideo(raw []byte) bool {
	if len(raw) < 12 {
		return false
	}
	switch string(raw[4:8]) {
	case "ftyp", "moov", "mdat", "wide":
		return true // MP4, QuickTime, 3GP, 3G2
	}
	switch {
	case bytes.Equal(raw[:4], []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("AVI ")):
		return true
	case bytes.Equal(raw[:4], []byte("OggS")):
		return true
	case bytes.Equal(raw[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return true // Matroska, WebM
	case raw[0] == 0x00 && raw[1] == 0x00 && raw[2] == 0x01 && (raw[3] == 0xba || raw[3] == 0xb3):
		return true // MPEG-PS, MPEG-1/2 elementary video stream
	case len(raw) >= 389 && raw[4] == 0x47 && raw[196] == 0x47 && raw[388] == 0x47:
		return true // BDAV MPEG-2 Transport Stream (M2TS)
	case raw[0] == 0x1f && raw[1] == 0x07 && raw[2] == 0x00:
		return true // DV DIF stream
	default:
		return false
	}
}
