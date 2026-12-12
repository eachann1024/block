package collab

import (
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

// The production, development and relay builds compile the editor and copy
// its matching Go browser runtime before embedding these assets. No CDN.
//
//go:generate bun web/bundle.ts
//go:generate go run -C ../.. ./scripts/build-web.go
//go:embed web/index.html web/*.gz
var webFiles embed.FS

const webClientVersion = "3"

var webEditorAvailable = func() bool {
	for _, name := range []string{"web/wasm_exec.js.gz", "web/editor.wasm.gz"} {
		f, err := webFiles.Open(name)
		if err != nil {
			return false
		}
		_ = f.Close()
	}
	return true
}()

func (rs *RelayServer) registerWebClient(mux *http.ServeMux) {
	mux.HandleFunc("GET /collab/{$}", rs.webAsset("text/html; charset=utf-8", "index.html"))
	mux.HandleFunc("GET /collab/client.js", rs.webAsset("text/javascript; charset=utf-8", "client.js.gz"))
	mux.HandleFunc("GET /collab/client.css", rs.webAsset("text/css; charset=utf-8", "client.css.gz"))
	mux.HandleFunc("GET /collab/wasm_exec.js", rs.webAsset("text/javascript; charset=utf-8", "wasm_exec.js.gz"))
	mux.HandleFunc("GET /collab/editor.wasm", rs.webAsset("application/wasm", "editor.wasm.gz"))
}

func (rs *RelayServer) allowPeer(r *http.Request) bool {
	if rs.cfg.Mode != "embedded" {
		return true
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip.IsLoopback() || isLANPeer(ip)
}

func (rs *RelayServer) webAsset(kind, name string) http.HandlerFunc {
	path := "web/" + name
	tag := ""
	if strings.HasSuffix(name, ".gz") {
		if f, err := webFiles.Open(path); err == nil {
			h := sha256.New()
			_, _ = io.Copy(h, f)
			_ = f.Close()
			tag = fmt.Sprintf(`W/"%x"`, h.Sum(nil)[:12])
		}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !rs.allowPeer(r) {
			http.Error(w, "仅限局域网", http.StatusForbidden)
			return
		}
		f, err := webFiles.Open(path)
		if err != nil || !webEditorAvailable {
			http.Error(w, "请更新发起人的 Block 或协同服务。", http.StatusServiceUnavailable)
			return
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", kind)
		h.Set("Cache-Control", "no-store")
		h.Set("X-Block-Web-Client", webClientVersion)
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src data: blob:; media-src blob:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if tag != "" {
			// Revalidate the large, note-independent editor without caching documents.
			h.Set("Cache-Control", "private, no-cache")
			h.Set("ETag", tag)
			h.Set("Vary", "Accept-Encoding")
			if r.Header.Get("If-None-Match") == tag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				if r.Method == http.MethodHead {
					return
				}
				stream, err := gzip.NewReader(f)
				if err != nil {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				defer stream.Close()
				_, _ = io.Copy(w, stream)
				return
			}
			h.Set("Content-Encoding", "gzip")
		}
		if info, err := f.Stat(); err == nil {
			h.Set("Content-Length", fmt.Sprint(info.Size()))
		}
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, f)
		}
	}
}
