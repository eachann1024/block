package ai

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"block/internal/media"
	"github.com/egoist/mygo/ui"
)

const maxAIMarkdownSVGBytes = 1 << 20

// loadMarkdownImage loads a reply's image from the active note, the notebooks,
// the attachments folder or a data: URI; remote addresses do not load. It runs
// off the UI goroutine, and markdown.Options caches the result by URL.
func (c *Controller) loadMarkdownImage(rawURL string) (ui.ImageSource, error) {
	src := strings.TrimSpace(rawURL)
	if src == "" {
		return nil, media.ErrInvalid
	}
	if isAIDataImageURI(src) {
		return loadAIDataURIImage(src)
	}
	f, err := c.openAIMarkdownLocalImage(src)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := media.ReadFile(f, media.MaxImageBytes)
	if err != nil {
		return nil, err
	}
	return decodeAIMarkdownImage(raw, filepath.Ext(f.Name()), "")
}

func (c *Controller) openAIMarkdownLocalImage(src string) (*os.File, error) {
	cleaned := stripAIMediaQueryFragment(src)
	if cleaned == "" {
		return nil, media.ErrInvalid
	}
	lower := strings.ToLower(cleaned)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "file:") || strings.HasPrefix(cleaned, "//") {
		return nil, media.ErrInvalid
	}

	var noteDir, activeRoot string
	var roots []string
	if c.host != nil {
		if notePath := strings.TrimSpace(c.host.ActiveNotePath()); notePath != "" {
			noteDir = filepath.Dir(notePath)
		}
		if nb := strings.TrimSpace(c.host.ActiveNotebook()); nb != "" {
			activeRoot = nb
			roots = append(roots, nb)
		}
		for _, nb := range c.host.Notebooks() {
			nb = strings.TrimSpace(nb)
			if nb != "" && nb != activeRoot {
				roots = append(roots, nb)
			}
		}
	}
	if dataDir := strings.TrimSpace(c.dataDir); dataDir != "" {
		roots = append(roots, filepath.Join(dataDir, "attachments"))
	}

	tryOpen := func(dir, rel string) (*os.File, bool) {
		if dir == "" || rel == "" {
			return nil, false
		}
		f, _, err := media.OpenLocal(dir, rel, media.MaxImageBytes)
		return f, err == nil
	}

	// 1. Absolute path strictly confined to a known workspace/attachments root.
	if filepath.IsAbs(cleaned) {
		absClean := filepath.Clean(cleaned)
		for _, root := range roots {
			absRoot, err := filepath.Abs(root)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(absRoot, absClean)
			if err != nil || rel == "." || !filepath.IsLocal(rel) {
				continue
			}
			if f, ok := tryOpen(absRoot, filepath.ToSlash(rel)); ok {
				return f, nil
			}
		}
		return nil, media.ErrInvalid
	}

	// 2. Relative to active note directory.
	if noteDir != "" {
		if f, ok := tryOpen(noteDir, src); ok {
			return f, nil
		}
		if cleaned != strings.TrimSpace(src) {
			if f, ok := tryOpen(noteDir, cleaned); ok {
				return f, nil
			}
		}
		if rootDir, rel, ok := resolveAIScopedMedia(noteDir, activeRoot, src); ok {
			if f, ok := tryOpen(rootDir, rel); ok {
				return f, nil
			}
		}
	}

	// 3. Relative to workspace notebook roots or attachments dir.
	for _, root := range roots {
		if f, ok := tryOpen(root, cleaned); ok {
			return f, nil
		}
		if rootDir, rel, ok := resolveAIScopedMedia(root, root, src); ok {
			if f, ok := tryOpen(rootDir, rel); ok {
				return f, nil
			}
		}
	}

	return nil, media.ErrInvalid
}

func stripAIMediaQueryFragment(raw string) string {
	s := strings.TrimSpace(raw)
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		return s[:i]
	}
	return s
}

func resolveAIScopedMedia(baseDir, rootDir, raw string) (string, string, bool) {
	if rootDir == "" {
		return "", "", false
	}
	s := stripAIMediaQueryFragment(raw)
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
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", "", false
	}
	var candidate string
	if strings.HasPrefix(s, "/") {
		candidate = filepath.Join(absRoot, filepath.FromSlash(strings.TrimLeft(s, "/")))
	} else {
		if baseDir == "" {
			return "", "", false
		}
		absBase, err := filepath.Abs(baseDir)
		if err != nil {
			return "", "", false
		}
		baseRel, err := filepath.Rel(absRoot, absBase)
		if err != nil || (!filepath.IsLocal(baseRel) && baseRel != ".") {
			return "", "", false
		}
		candidate = filepath.Join(absBase, filepath.FromSlash(s))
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

func isAIDataImageURI(src string) bool {
	s := strings.TrimSpace(src)
	if len(s) < len("data:image/") {
		return false
	}
	return strings.EqualFold(s[:len("data:image/")], "data:image/")
}

func loadAIDataURIImage(src string) (ui.ImageSource, error) {
	s := strings.TrimSpace(src)
	comma := strings.IndexByte(s, ',')
	if comma <= len("data:image/") || comma >= len(s)-1 {
		return nil, media.ErrInvalid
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
		return nil, media.ErrInvalid
	}
	limit := media.MaxImageBytes
	if mimeType == "image/svg+xml" {
		limit = maxAIMarkdownSVGBytes
	}
	var raw []byte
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
			return nil, media.ErrInvalid
		}
		var err error
		raw, err = base64.StdEncoding.DecodeString(clean)
		if err != nil {
			raw, err = base64.RawStdEncoding.DecodeString(clean)
		}
		if err != nil || len(raw) == 0 || len(raw) > limit {
			return nil, media.ErrInvalid
		}
	} else {
		if mimeType != "image/svg+xml" || len(payload) > limit*3 {
			return nil, media.ErrInvalid
		}
		unescaped, err := url.PathUnescape(payload)
		if err != nil {
			unescaped = payload
		}
		raw = []byte(unescaped)
		if len(raw) == 0 || len(raw) > limit {
			return nil, media.ErrInvalid
		}
	}
	return decodeAIMarkdownImage(raw, "", mimeType)
}

func decodeAIMarkdownImage(raw []byte, hintExt, contentType string) (ui.ImageSource, error) {
	if len(raw) == 0 || len(raw) > media.MaxImageBytes {
		return nil, media.ErrInvalid
	}
	if _, _, err := media.ImageConfig(raw); err == nil {
		return ui.DecodeBitmap(raw)
	}
	if strings.EqualFold(hintExt, ".svg") ||
		strings.Contains(strings.ToLower(contentType), "svg") ||
		looksLikeAISVG(raw) {
		return parseAIMarkdownSVG(raw)
	}
	return nil, media.ErrInvalid
}

func looksLikeAISVG(raw []byte) bool {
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

func isSafeAISVGDirective(dir xml.Directive) bool {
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

func parseAIMarkdownSVG(raw []byte) (*ui.SVG, error) {
	if len(raw) == 0 || len(raw) > maxAIMarkdownSVGBytes {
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
			if !isSafeAISVGDirective(tok) {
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
