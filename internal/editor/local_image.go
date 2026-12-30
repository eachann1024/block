package editor

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"block/internal/media"

	"github.com/egoist/mygo/ui"
)

const maxEditorSVGBytes = 1 << 20

// stripMediaQueryFragment removes trailing ?query and/or #fragment from a
// local media reference (e.g. "logo.svg#gh-light-mode-only" or "pic.png?v=2").
func stripMediaQueryFragment(raw string) string {
	s := strings.TrimSpace(raw)
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		return s[:i]
	}
	return s
}

func loadLocalImageInScope(dir, projectRoot, src string, prefetch bool, previous, next *localBitmap) (ui.ImageSource, error) {
	limit := int64(media.MaxImageBytes)
	if prefetch {
		limit = min(limit, 512<<10)
	}
	f, err := openLocalImageFile(dir, projectRoot, src, limit)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := media.ReadFile(f, limit)
	if err != nil {
		return nil, err
	}
	if prefetch {
		cfg, format, err := media.ImageConfig(raw)
		if err != nil || format == "gif" || cfg.Width*cfg.Height > 512*1024 {
			return nil, nil // Leave large images, animations and SVGs for the visible request.
		}
		return ui.DecodeBitmap(raw)
	}
	next.digest = sha256.Sum256(raw)
	if previous != nil && previous.digest == next.digest && time.Now().Before(previous.expires) {
		if b := previous.parked.Swap(nil); b != nil {
			if _, _, err := media.ImageConfig(raw); err != nil {
				return nil, err
			}
			next.bytes = previous.bytes
			return b, nil
		}
	}
	img, err := decodeEditorImage(raw, filepath.Ext(f.Name()), "")
	if b, ok := img.(*ui.Bitmap); ok && b != nil && err == nil {
		next.bytes = localBitmapBytes(b, cap(raw))
	}
	return img, err
}

func openLocalImageFile(dir, projectRoot, src string, limit int64) (*os.File, error) {
	if f, _, err := media.OpenLocal(dir, src, limit); err == nil {
		return f, nil
	}
	if stripped := stripMediaQueryFragment(src); stripped != "" && stripped != strings.TrimSpace(src) {
		if f, _, err := media.OpenLocal(dir, stripped, limit); err == nil {
			return f, nil
		}
	}
	if rootDir, rel, ok := resolveProjectScopedMedia(dir, projectRoot, src); ok {
		if f, _, err := media.OpenLocal(rootDir, rel, limit); err == nil {
			return f, nil
		}
	}
	return nil, media.ErrInvalid
}

func canResolveLocalImageInScope(dir, projectRoot, src string) bool {
	if _, err := media.RelativePath(dir, src); err == nil {
		return true
	}
	if stripped := stripMediaQueryFragment(src); stripped != "" && stripped != strings.TrimSpace(src) {
		if _, err := media.RelativePath(dir, stripped); err == nil {
			return true
		}
	}
	_, _, ok := resolveProjectScopedMedia(dir, projectRoot, src)
	return ok
}

// resolveProjectScopedMedia resolves ../ or workspace-root-relative (/assets/...)
// local paths that remain strictly confined inside projectRoot when noteDir lives
// inside projectRoot.
func resolveProjectScopedMedia(noteDir, projectRoot, raw string) (string, string, bool) {
	if projectRoot == "" {
		return "", "", false
	}
	s := stripMediaQueryFragment(raw)
	if s == "" || strings.HasPrefix(strings.ToLower(s), "file:") ||
		strings.Contains(s, "://") || strings.HasPrefix(s, "//") || strings.Contains(s, `\`) {
		return "", "", false
	}
	if decoded, err := url.PathUnescape(s); err == nil {
		s = decoded
	}
	s = filepath.ToSlash(s)
	if strings.Contains(s, `\`) || strings.HasPrefix(s, "//") || strings.Contains(s, "://") {
		return "", "", false
	}
	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return "", "", false
	}
	var candidate string
	if strings.HasPrefix(s, "/") {
		candidate = filepath.Join(absRoot, filepath.FromSlash(strings.TrimLeft(s, "/")))
	} else {
		if noteDir == "" {
			return "", "", false
		}
		absNote, err := filepath.Abs(noteDir)
		if err != nil {
			return "", "", false
		}
		noteRel, err := filepath.Rel(absRoot, absNote)
		if err != nil || (!filepath.IsLocal(noteRel) && noteRel != ".") {
			return "", "", false
		}
		candidate = filepath.Join(absNote, filepath.FromSlash(s))
	}
	rel, err := filepath.Rel(absRoot, candidate)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", "", false
	}
	relSlash := filepath.ToSlash(rel)
	if _, err := media.RelativePath(absRoot, relSlash); err != nil {
		return "", "", false
	}
	return absRoot, relSlash, true
}

func isDataImageURI(src string) bool {
	s := strings.TrimSpace(src)
	if len(s) < len("data:image/") {
		return false
	}
	return strings.EqualFold(s[:len("data:image/")], "data:image/")
}

func decodeDataURIImageBytes(src string) ([]byte, string, error) {
	s := strings.TrimSpace(src)
	if !isDataImageURI(s) {
		return nil, "", media.ErrInvalid
	}
	comma := strings.IndexByte(s, ',')
	if comma <= len("data:image/") || comma >= len(s)-1 {
		return nil, "", media.ErrInvalid
	}
	meta := strings.ToLower(strings.TrimSpace(s[len("data:"):comma]))
	payload := strings.TrimSpace(s[comma+1:])
	isBase64 := false
	mimeType := meta
	if semi := strings.IndexByte(meta, ';'); semi >= 0 {
		mimeType = strings.TrimSpace(meta[:semi])
		for _, part := range strings.Split(meta[semi+1:], ";") {
			if strings.TrimSpace(part) == "base64" {
				isBase64 = true
			}
		}
	}
	switch mimeType {
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp", "image/svg+xml":
	default:
		return nil, "", media.ErrInvalid
	}
	limit := media.MaxImageBytes
	if mimeType == "image/svg+xml" {
		limit = maxEditorSVGBytes
	}
	if isBase64 {
		clean := strings.Map(func(r rune) rune {
			switch r {
			case ' ', '\t', '\r', '\n':
				return -1
			default:
				return r
			}
		}, payload)
		if clean == "" || base64.StdEncoding.DecodedLen(len(clean)) > limit+4 {
			return nil, "", media.ErrInvalid
		}
		raw, err := base64.StdEncoding.DecodeString(clean)
		if err != nil {
			raw, err = base64.RawStdEncoding.DecodeString(clean)
		}
		if err != nil || len(raw) == 0 || len(raw) > limit {
			return nil, "", media.ErrInvalid
		}
		return raw, mimeType, nil
	}
	if mimeType != "image/svg+xml" {
		return nil, "", media.ErrInvalid
	}
	if len(payload) > limit*3 {
		return nil, "", media.ErrInvalid
	}
	unescaped, err := url.PathUnescape(payload)
	if err != nil {
		unescaped = payload
	}
	raw := []byte(unescaped)
	if len(raw) == 0 || len(raw) > limit {
		return nil, "", media.ErrInvalid
	}
	return raw, mimeType, nil
}

func loadDataURIImage(src string) (ui.ImageSource, error) {
	raw, mimeType, err := decodeDataURIImageBytes(src)
	if err != nil {
		return nil, err
	}
	return decodeEditorImage(raw, "", mimeType)
}

func decodeEditorImage(raw []byte, hintExt, contentType string) (ui.ImageSource, error) {
	if len(raw) == 0 || len(raw) > media.MaxImageBytes {
		return nil, media.ErrInvalid
	}
	if _, _, err := media.ImageConfig(raw); err == nil {
		return ui.DecodeBitmap(raw)
	}
	if strings.EqualFold(hintExt, ".svg") ||
		strings.Contains(strings.ToLower(contentType), "svg") ||
		looksLikeSVG(raw) {
		return parseLocalSVG(raw)
	}
	return nil, media.ErrInvalid
}

func looksLikeSVG(raw []byte) bool {
	head := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	head = bytes.TrimSpace(head)
	if len(head) < 4 || head[0] != '<' {
		return false
	}
	if len(head) > 1024 {
		head = head[:1024]
	}
	lower := strings.ToLower(string(head))
	if strings.HasPrefix(lower, "<svg") && (len(lower) == 4 || lower[4] == ' ' || lower[4] == '\t' || lower[4] == '\r' || lower[4] == '\n' || lower[4] == '>') {
		return true
	}
	if strings.HasPrefix(lower, "<?xml") || strings.HasPrefix(lower, "<!--") || strings.HasPrefix(lower, "<!doctype") {
		return strings.Contains(lower, "<svg")
	}
	return false
}

// isSafeSVGDirective allows standard external-entity-free DOCTYPE declarations
// (such as Adobe Illustrator / Inkscape / W3C SVG 1.1 headers) while rejecting
// internal DTD subsets and ENTITY declarations.
func isSafeSVGDirective(dir xml.Directive) bool {
	s := strings.TrimSpace(string(dir))
	upper := strings.ToUpper(s)
	if !strings.HasPrefix(upper, "DOCTYPE") {
		return false
	}
	if strings.ContainsRune(s, '[') || strings.Contains(upper, "ENTITY") {
		return false
	}
	rest := strings.TrimSpace(upper[len("DOCTYPE"):])
	return strings.HasPrefix(rest, "SVG") && (len(rest) == 3 || rest[3] == ' ' || rest[3] == '\t' || rest[3] == '\r' || rest[3] == '\n')
}

// parseLocalSVG keeps SVG rendering in the native shape renderer while blocking
// active scripts, DTD entity subsets, and external resource hrefs.
func parseLocalSVG(raw []byte) (*ui.SVG, error) {
	if len(raw) == 0 || len(raw) > maxEditorSVGBytes {
		return nil, media.ErrInvalid
	}
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	depth, nodes := 0, 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch tok := token.(type) {
		case xml.Directive:
			if !isSafeSVGDirective(tok) {
				return nil, media.ErrInvalid
			}
		case xml.StartElement:
			localName := strings.ToLower(tok.Name.Local)
			if depth == 0 && (nodes != 0 || localName != "svg") {
				return nil, media.ErrInvalid
			}
			if localName == "script" {
				return nil, media.ErrInvalid
			}
			depth++
			nodes++
			if depth > 64 || nodes > 16_384 {
				return nil, media.ErrInvalid
			}
			if localName != "a" {
				for _, attr := range tok.Attr {
					if strings.EqualFold(attr.Name.Local, "href") && !strings.HasPrefix(strings.TrimSpace(attr.Value), "#") {
						return nil, media.ErrInvalid
					}
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if depth != 0 || nodes == 0 {
		return nil, media.ErrInvalid
	}
	svg, err := ui.ParseSVG(raw)
	if err != nil {
		return nil, err
	}
	w, h := svg.Size()
	if !(w > 0 && h > 0 && w <= media.MaxImageSide && h <= media.MaxImageSide && w*h <= media.MaxImagePixels) {
		return nil, media.ErrInvalid
	}
	return svg, nil
}
