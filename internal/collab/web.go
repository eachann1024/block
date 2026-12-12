package collab

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"net"
	"net/http"
	"strings"
)

// All three resources travel with the desktop and standalone binaries. The page
// also works on an isolated LAN, without a CDN or a separate web server.
//go:generate bun web/bundle.ts

//go:embed web/index.html
var webIndex []byte

//go:embed web/client.js.gz
var webScript []byte

//go:embed web/client.css.gz
var webStyle []byte

func (rs *RelayServer) registerWebClient(mux *http.ServeMux) {
	mux.HandleFunc("GET /collab/{$}", rs.webAsset("text/html", webIndex, false))
	mux.HandleFunc("GET /collab/client.js", rs.webAsset("text/javascript", webScript, true))
	mux.HandleFunc("GET /collab/client.css", rs.webAsset("text/css", webStyle, true))
}

func (rs *RelayServer) allowPeer(r *http.Request) bool {
	if rs.cfg.Mode != "embedded" {
		return true
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip.IsLoopback() || isLANPeer(ip)
}

func (rs *RelayServer) webAsset(kind string, body []byte, compressed bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !rs.allowPeer(r) {
			http.Error(w, "仅限局域网", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Type", kind+"; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Block-Web-Client", "2")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src data:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if compressed {
			h.Set("Vary", "Accept-Encoding")
			if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				stream, err := gzip.NewReader(bytes.NewReader(body))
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
		_, _ = w.Write(body)
	}
}
