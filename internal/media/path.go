package media

import (
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

var ErrInvalid = errors.New("invalid or out-of-scope media")

// WebLink returns the URL that can be exposed as an external hyperlink.
func WebLink(raw string) string {
	s := strings.Trim(raw, " ")
	if !validReference(s) || strings.ContainsAny(s, "\\<>\"") || strings.ContainsFunc(s, unicode.IsSpace) {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil {
		return ""
	}
	switch u.Scheme {
	case "http", "https":
		if u.Hostname() != "" {
			return s
		}
	case "mailto":
		addr, err := url.PathUnescape(u.Opaque)
		if err == nil && validReference(addr) && strings.Contains(addr, "@") && !strings.ContainsAny(addr, "/\\") {
			return s
		}
	}
	return ""
}

// ReaderHost validates a link before showing an action or loading a web page.
// Public pages must use HTTPS. Loopback HTTP is allowed for local previews.
// Mail links keep their usual external handlers.
func ReaderHost(raw string) string {
	if raw == "" || WebLink(raw) != raw {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || strings.Contains(u.Host, "%") {
		return ""
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopbackHostname(u.Hostname()) {
			return ""
		}
	default:
		return ""
	}
	// Match the browser's ASCII host, including internationalized names.
	// An explicit default port usually disappears after navigation.
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	} else {
		host, err = idna.Lookup.ToASCII(host)
		if err != nil || len(host) == 0 || len(host) > 253 {
			return ""
		}
	}
	defaultPort := "443"
	if u.Scheme == "http" {
		defaultPort = "80"
	}
	if port := u.Port(); port != "" && port != defaultPort {
		host += ":" + port
	}
	return host
}

// SameReaderOrigin reports whether two embeddable URLs share scheme and host.
// Loopback names such as localhost, 127.0.0.1 and ::1 count as the same host.
func SameReaderOrigin(a, b string) bool {
	ha, hb := ReaderHost(a), ReaderHost(b)
	if ha == "" || hb == "" {
		return false
	}
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil || ua.Scheme != ub.Scheme {
		return false
	}
	return canonicalReaderHost(ha) == canonicalReaderHost(hb)
}

func isLoopbackHostname(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func canonicalReaderHost(host string) string {
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		name, port = host, ""
	}
	name = strings.Trim(name, "[]")
	if isLoopbackHostname(name) {
		name = "localhost"
	}
	if port != "" {
		return net.JoinHostPort(name, port)
	}
	if strings.Contains(name, ":") {
		return "[" + name + "]"
	}
	return name
}

func validReference(s string) bool {
	return s != "" && len(s) <= 16*1024 && !strings.ContainsFunc(s, unicode.IsControl)
}

// RelativePath resolves a document reference within an explicitly supplied
// directory. The result must still be opened through os.Root.
func RelativePath(dir, raw string) (string, error) {
	s := strings.Trim(raw, " ")
	if dir == "" || !validReference(s) {
		return "", ErrInvalid
	}
	if strings.HasPrefix(strings.ToLower(s), "file:") {
		if strings.Contains(s, `\`) {
			return "", ErrInvalid
		}
		u, err := url.Parse(s)
		if err != nil || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) || u.User != nil ||
			u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !strings.HasPrefix(u.Path, "/") {
			return "", ErrInvalid
		}
		s = u.Path
		if os.PathSeparator == '\\' && len(s) >= 4 && s[2] == ':' {
			s = s[1:]
		}
	} else {
		// Markdown permits literal percent signs as well as percent-encoded paths.
		if decoded, err := url.PathUnescape(s); err == nil {
			s = decoded
		}
		s = filepath.ToSlash(s)
	}
	if !validReference(s) || strings.Contains(s, `\`) || strings.HasPrefix(s, "//") || strings.Contains(s, "://") {
		return "", ErrInvalid
	}
	p := filepath.FromSlash(s)
	// Disallow URI schemes, drive-relative paths, and NTFS alternate data streams.
	if strings.Contains(strings.TrimPrefix(p, filepath.VolumeName(p)), ":") {
		return "", ErrInvalid
	}
	for _, part := range strings.Split(s, "/") {
		if part == ".." {
			return "", ErrInvalid
		}
	}
	if filepath.IsAbs(p) {
		root, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		p, err = filepath.Rel(root, p)
		if err != nil {
			return "", err
		}
	}
	p = filepath.Clean(p)
	if p == "." || !filepath.IsLocal(p) {
		return "", ErrInvalid
	}
	return p, nil
}

func OpenLocal(dir, ref string, limit int64) (*os.File, os.FileInfo, error) {
	rel, err := RelativePath(dir, ref)
	if err != nil {
		return nil, nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	info, err := root.Stat(rel)
	if err != nil || !fits(info, limit) {
		return nil, nil, ErrInvalid
	}
	f, err := openLocalFile(root, rel)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !fits(opened, limit) || !os.SameFile(opened, info) {
		f.Close()
		return nil, nil, ErrInvalid
	}
	return f, opened, nil
}

func fits(info os.FileInfo, limit int64) bool {
	return info != nil && info.Mode().IsRegular() && info.Size() >= 0 && info.Size() <= limit
}

func ReadFile(f *os.File, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || int64(len(raw)) > limit {
		return nil, ErrInvalid
	}
	return raw, nil
}

// LocalTarget checks a regular file before handing its canonical path to the
// OS for a user-initiated open. Byte consumers should use OpenLocal instead.
func LocalTarget(dir, ref string) (string, bool) {
	f, info, err := OpenLocal(dir, ref, 1<<62)
	if err != nil {
		return "", false
	}
	defer f.Close()
	path, err := filepath.EvalSymlinks(f.Name())
	if err != nil {
		return "", false
	}
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(base, path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	target, err := os.Stat(path)
	if err != nil || !os.SameFile(info, target) {
		return "", false
	}
	path, err = filepath.Abs(path)
	return path, err == nil
}
