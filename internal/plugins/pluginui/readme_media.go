package pluginui

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"block/internal/editor"
	"block/internal/plugins"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	readmeImageLimit = 6 << 20
	readmeVideoLimit = 24 << 20
	readmePixelLimit = 8_000_000
)

type readmeMediaKey struct {
	source string
	video  bool
}

type readmeMedia struct {
	ctx      context.Context
	doc      plugins.PluginReadme
	services ui.Services
	slots    chan struct{}
	pixels   atomic.Int64
	mu       sync.Mutex
	assets   map[readmeMediaKey]editor.PreviewAsset
	rawImage map[string][]byte
	videos   int
}

func (m *readmeMedia) asset(src string, video, load bool) editor.PreviewAsset {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.assets == nil {
		m.assets = make(map[readmeMediaKey]editor.PreviewAsset)
	}
	key := readmeMediaKey{src, video}
	if a, ok := m.assets[key]; ok {
		return a
	}
	if src == "" || len(m.assets) >= 24 || (video && m.videos >= 2) {
		return editor.PreviewAsset{Unavailable: true}
	}
	if !load || m.ctx == nil || m.ctx.Err() != nil {
		return editor.PreviewAsset{}
	}
	if video {
		m.videos++
	}
	pending := editor.PreviewAsset{Loading: true}
	m.assets[key] = pending
	go m.load(key)
	return pending
}

func (m *readmeMedia) load(key readmeMediaKey) {
	select {
	case m.slots <- struct{}{}:
		defer func() { <-m.slots }()
	case <-m.ctx.Done():
		return
	}
	var asset editor.PreviewAsset
	limit := int64(readmeImageLimit)
	if key.video {
		limit = readmeVideoLimit
	}
	data, err := m.read(key.source, limit)
	if err == nil && m.ctx.Err() == nil {
		if key.video && isReadmeVideoData(data) {
			asset.Video = data
		} else if !key.video {
			asset.Animation = m.decodeAnimation(data)
			if asset.Animation == nil {
				asset.Image = m.decodeImage(data)
			}
		}
	}
	asset.Unavailable = len(asset.Video) == 0 && asset.Image == nil && asset.Animation == nil
	m.mu.Lock()
	if m.ctx.Err() != nil {
		m.mu.Unlock()
		if asset.Animation != nil {
			asset.Animation.Close()
		}
		return
	}
	m.assets[key] = asset
	if !key.video && !asset.Unavailable && len(data) > 0 {
		if m.rawImage == nil {
			m.rawImage = make(map[string][]byte)
		}
		m.rawImage[key.source] = data
	}
	if key.video && asset.Unavailable {
		m.videos--
	}
	m.mu.Unlock()
	if m.ctx.Err() == nil {
		m.services.Invalidate()
	}
}

func (m *readmeMedia) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, asset := range m.assets {
		if asset.Animation != nil {
			asset.Animation.Close()
		}
	}
	clear(m.assets)
	clear(m.rawImage)
}

// resolveOpenURL resolves src to a safe external HTTPS URL when the README media
// comes from a remote repository or HTTPS link. Local/embedded assets return "".
func (m *readmeMedia) resolveOpenURL(src string) string {
	ref, err := url.Parse(strings.TrimSpace(src))
	if err != nil || ref.Path == "" || strings.Contains(ref.Path, "\\") {
		return ""
	}
	if ref.Scheme == "" && ref.Host == "" {
		if m.doc.LocalRoot != "" || m.doc.LocalFS != nil || m.doc.RemoteBase == nil {
			return ""
		}
		base := m.doc.RemoteBase
		parts := strings.SplitN(base.EscapedPath(), "/", 5)
		if len(parts) < 5 {
			return ""
		}
		repoRoot := strings.Join(parts[:4], "/") + "/"
		escapedRef := ref.EscapedPath()
		if strings.HasPrefix(escapedRef, "/") {
			joined := repoRoot + strings.TrimLeft(escapedRef, "/")
			if parsedRoot, err := url.Parse(joined); err == nil {
				ref.Path = parsedRoot.Path
				ref.RawPath = parsedRoot.RawPath
			}
		}
		ref = base.ResolveReference(ref)
		if !strings.HasPrefix(ref.EscapedPath(), repoRoot) {
			return ""
		}
	}
	if !validReadmeMediaURL(ref) {
		return ""
	}
	return ref.String()
}

var pngMagicHeader = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// copyMedia copies an image bitmap as PNG to the clipboard when available, or
// falls back to copying the resolved HTTPS media URL.
func (m *readmeMedia) copyMedia(svc ui.Services, src string, isVideo bool) bool {
	if m == nil {
		return false
	}
	if !isVideo {
		m.mu.Lock()
		raw := m.rawImage[src]
		m.mu.Unlock()
		if len(raw) > 0 {
			if bytes.HasPrefix(raw, pngMagicHeader) {
				svc.WriteClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, raw))))
				return true
			}
			if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
				var buf bytes.Buffer
				if err := png.Encode(&buf, img); err == nil {
					svc.WriteClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, buf.Bytes()))))
					return true
				}
			}
		}
	}
	if u := m.resolveOpenURL(src); u != "" {
		svc.WriteClipboard(u)
		return true
	}
	return false
}

func (m *readmeMedia) decodeAnimation(data []byte) *ui.VideoPlayer {
	var pixels int64
	var makeDecoder func() (ui.VideoDecoder, error)
	if dec, svgPixels, ok := newSVGAnimationDecoder(data); ok {
		pixels = svgPixels
		makeDecoder = func() (ui.VideoDecoder, error) { return dec, nil }
	} else if gifPixels := gifAnimationPixels(data); gifPixels > 0 {
		pixels = gifPixels
		makeDecoder = func() (ui.VideoDecoder, error) { return ui.NewGIFDecoder(data) }
	} else {
		return nil
	}
	if m.pixels.Add(pixels) <= 3*readmePixelLimit {
		if decoder, err := makeDecoder(); err == nil {
			if player, err := ui.NewVideoPlayer(decoder); err == nil {
				return player.SetLoop(true)
			}
		}
	}
	m.pixels.Add(-pixels)
	return nil
}

func isReadmeVideoData(data []byte) bool {
	if len(data) < 12 {
		return false
	}
	switch string(data[4:8]) {
	case "ftyp", "moov", "mdat", "wide":
		return true
	}
	return bytes.HasPrefix(data, []byte{0x1a, 0x45, 0xdf, 0xa3}) ||
		bytes.HasPrefix(data, []byte("OggS")) ||
		(string(data[:4]) == "RIFF" && string(data[8:12]) == "AVI ")
}

func (m *readmeMedia) decodeImage(data []byte) ui.ImageSource {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= readmePixelLimit/cfg.Height {
		pixels := int64(cfg.Width) * int64(cfg.Height)
		if m.pixels.Add(pixels) <= 3*readmePixelLimit {
			if img, err := ui.DecodeBitmap(data); err == nil {
				return img
			}
		}
		m.pixels.Add(-pixels)
	} else if err != nil && len(data) <= 1<<20 {
		if svg, err := parseSafeReadmeSVG(data); err == nil {
			return svg
		}
	}
	return nil
}

func parseSafeReadmeSVG(raw []byte) (*ui.SVG, error) {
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
			s := strings.TrimSpace(string(tok))
			upper := strings.ToUpper(s)
			if !strings.HasPrefix(upper, "DOCTYPE") || strings.ContainsRune(s, '[') || strings.Contains(upper, "ENTITY") {
				return nil, errReadmeMedia
			}
			rest := strings.TrimSpace(upper[len("DOCTYPE"):])
			if !strings.HasPrefix(rest, "SVG") {
				return nil, errReadmeMedia
			}
		case xml.StartElement:
			localName := strings.ToLower(tok.Name.Local)
			if depth == 0 && (nodes != 0 || localName != "svg") {
				return nil, errReadmeMedia
			}
			if localName == "script" {
				return nil, errReadmeMedia
			}
			depth++
			nodes++
			if depth > 64 || nodes > 16_384 {
				return nil, errReadmeMedia
			}
			if localName != "a" {
				for _, attr := range tok.Attr {
					if strings.EqualFold(attr.Name.Local, "href") && !strings.HasPrefix(strings.TrimSpace(attr.Value), "#") {
						return nil, errReadmeMedia
					}
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if depth != 0 || nodes == 0 {
		return nil, errReadmeMedia
	}
	svg, err := ui.ParseSVG(raw)
	if err != nil {
		return nil, err
	}
	w, h := svg.Size()
	if !(w > 0 && h > 0 && w <= 4096 && h <= 4096) {
		return nil, errReadmeMedia
	}
	return svg, nil
}

var errReadmeMedia = errors.New("README media unavailable")

func (m *readmeMedia) read(src string, limit int64) ([]byte, error) {
	ref, err := url.Parse(strings.TrimSpace(src))
	if err != nil || ref.Path == "" || strings.Contains(ref.Path, "\\") {
		return nil, errReadmeMedia
	}
	if ref.Scheme == "" && ref.Host == "" {
		if m.doc.LocalRoot != "" {
			return readLocalMedia(m.doc.LocalRoot, ref.Path, limit)
		}
		if m.doc.LocalFS != nil {
			return readEmbeddedMedia(m.doc.LocalFS, m.doc.LocalFSSub, ref.Path, limit)
		}
		if m.doc.RemoteBase == nil {
			return nil, errReadmeMedia
		}
		base := m.doc.RemoteBase
		parts := strings.SplitN(base.EscapedPath(), "/", 5)
		if len(parts) < 5 {
			return nil, errReadmeMedia
		}
		repoRoot := strings.Join(parts[:4], "/") + "/"
		escapedRef := ref.EscapedPath()
		if strings.HasPrefix(escapedRef, "/") {
			joined := repoRoot + strings.TrimLeft(escapedRef, "/")
			if parsedRoot, err := url.Parse(joined); err == nil {
				ref.Path = parsedRoot.Path
				ref.RawPath = parsedRoot.RawPath
			}
		}
		ref = base.ResolveReference(ref)
		if !strings.HasPrefix(ref.EscapedPath(), repoRoot) {
			return nil, errReadmeMedia
		}
	}
	if !validReadmeMediaURL(ref) {
		return nil, errReadmeMedia
	}
	if strings.EqualFold(ref.Hostname(), "github.com") {
		parts := strings.SplitN(ref.EscapedPath(), "/", 6)
		if len(parts) == 6 && (parts[3] == "blob" || parts[3] == "raw") {
			rawJoined := "/" + parts[1] + "/" + parts[2] + "/" + parts[4] + "/" + parts[5]
			if parsedRaw, err := url.Parse("https://raw.githubusercontent.com" + rawJoined); err == nil {
				ref = parsedRaw
			}
		}
	}
	return fetchRepositoryMedia(m.ctx, ref, limit)
}

func fetchRepositoryMedia(ctx context.Context, ref *url.URL, limit int64) ([]byte, error) {
	fallback := rawGitHubToJsDelivr(ref)
	if fallback == "" {
		primaryCtx, primaryCancel := context.WithTimeout(ctx, 8*time.Second)
		defer primaryCancel()
		return fetchReadmeMediaURL(primaryCtx, ref.String(), limit)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	type fetchRes struct {
		data []byte
		err  error
	}
	ch := make(chan fetchRes, 2)
	launch := func(u string) {
		go func() {
			data, err := fetchReadmeMediaURL(reqCtx, u, limit)
			ch <- fetchRes{data: data, err: err}
		}()
	}
	launch(ref.String())
	timer := time.NewTimer(1500 * time.Millisecond)
	defer timer.Stop()
	launchedFallback := false
	completed := 0
	var lastErr error
	for completed < 2 {
		if !launchedFallback {
			select {
			case res := <-ch:
				completed++
				if res.err == nil {
					return res.data, nil
				}
				lastErr = res.err
				launchedFallback = true
				launch(fallback)
			case <-timer.C:
				launchedFallback = true
				launch(fallback)
			case <-reqCtx.Done():
				return nil, errReadmeMedia
			}
		} else {
			select {
			case res := <-ch:
				completed++
				if res.err == nil {
					return res.data, nil
				}
				lastErr = res.err
			case <-reqCtx.Done():
				return nil, errReadmeMedia
			}
		}
	}
	if lastErr == nil {
		lastErr = errReadmeMedia
	}
	return nil, lastErr
}

func fetchReadmeMediaURL(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errReadmeMedia
	}
	req.Header.Set("User-Agent", "Block/1.0")
	req.Header.Set("Accept", "image/*,*/*;q=0.8")
	resp, err := readmeMediaClient.Do(req)
	if err != nil {
		return nil, errReadmeMedia
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return nil, errReadmeMedia
	}
	return readMediaBytes(resp.Body, limit)
}

func rawGitHubToJsDelivr(u *url.URL) string {
	if u == nil || !strings.EqualFold(u.Hostname(), "raw.githubusercontent.com") {
		return ""
	}
	escaped := strings.TrimPrefix(u.EscapedPath(), "/")
	parts := strings.Split(escaped, "/")
	if len(parts) < 4 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	var ref, rest string
	if len(parts) >= 6 && parts[2] == "refs" && (parts[3] == "heads" || parts[3] == "tags") && parts[4] != "" {
		ref = parts[4]
		rest = strings.Join(parts[5:], "/")
	} else {
		ref = parts[2]
		rest = strings.Join(parts[3:], "/")
	}
	if ref == "" || rest == "" {
		return ""
	}
	return "https://cdn.jsdelivr.net/gh/" + parts[0] + "/" + parts[1] + "@" + ref + "/" + rest
}

func readEmbeddedMedia(fsys fs.FS, sub, name string, limit int64) ([]byte, error) {
	clean := strings.TrimPrefix(path.Clean("/"+name), "/")
	if clean == "" || !fs.ValidPath(clean) {
		return nil, errReadmeMedia
	}
	full := clean
	if sub != "" {
		full = path.Join(sub, clean)
	}
	f, err := fsys.Open(full)
	if err != nil {
		return nil, errReadmeMedia
	}
	defer f.Close()
	return readMediaBytes(f, limit)
}

func readLocalMedia(dir, name string, limit int64) ([]byte, error) {
	name = filepath.FromSlash(path.Clean(name))
	if !filepath.IsLocal(name) {
		return nil, errReadmeMedia
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	st, err := root.Stat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errReadmeMedia
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readMediaBytes(f, limit)
}

func readMediaBytes(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(data) == 0 || int64(len(data)) > limit {
		return nil, errReadmeMedia
	}
	return data, nil
}

func validReadmeMediaURL(u *url.URL) bool {
	return u.Scheme == "https" && u.Hostname() != "" && u.User == nil && (u.Port() == "" || u.Port() == "443")
}

var privateMediaNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
}

var readmeFakeIPNetwork = netip.MustParsePrefix("198.18.0.0/15")

var publicIPv6Network = netip.MustParsePrefix("2000::/3")

func validateReadmeMediaAddr(addr netip.Addr, allowFakeIP bool) error {
	ip := addr.Unmap().WithZone("")
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !publicIPv6Network.Contains(ip)) {
		return errReadmeMedia
	}
	if !allowFakeIP && readmeFakeIPNetwork.Contains(ip) {
		return errReadmeMedia
	}
	for _, subnet := range privateMediaNetworks {
		if subnet.Contains(ip) {
			return errReadmeMedia
		}
	}
	return nil
}

func isConfiguredReadmeProxyAddr(addr string) bool {
	for _, sample := range []string{"https://example.com", "http://example.com"} {
		req, err := http.NewRequest(http.MethodGet, sample, nil)
		if err != nil {
			continue
		}
		p, err := plugins.ProxyForRequest(req)
		if err != nil || p == nil {
			continue
		}
		pHost := p.Host
		if _, _, err := net.SplitHostPort(pHost); err != nil {
			switch strings.ToLower(p.Scheme) {
			case "https":
				pHost = net.JoinHostPort(pHost, "443")
			case "socks5", "socks5h":
				pHost = net.JoinHostPort(pHost, "1080")
			default:
				pHost = net.JoinHostPort(pHost, "80")
			}
		}
		if strings.EqualFold(pHost, addr) {
			return true
		}
	}
	return false
}

var readmeMediaClient = &http.Client{
	Transport: &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			if req != nil && req.URL != nil {
				host := strings.TrimSuffix(strings.TrimSpace(req.URL.Hostname()), ".")
				if ip, err := netip.ParseAddr(host); err == nil {
					if err := validateReadmeMediaAddr(ip, false); err != nil {
						return nil, err
					}
				}
			}
			proxyURL, err := plugins.ProxyForRequest(req)
			if err != nil || proxyURL == nil || req == nil || req.URL == nil {
				return proxyURL, err
			}
			host := strings.TrimSuffix(strings.TrimSpace(req.URL.Hostname()), ".")
			if _, perr := netip.ParseAddr(host); perr != nil {
				ips, lerr := net.DefaultResolver.LookupNetIP(req.Context(), "ip", host)
				if lerr == nil && len(ips) > 0 {
					for _, ip := range ips {
						if verr := validateReadmeMediaAddr(ip, true); verr != nil {
							return nil, verr
						}
					}
				}
			}
			return proxyURL, nil
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			if isConfiguredReadmeProxyAddr(addr) {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			trimmed := strings.TrimSuffix(strings.TrimSpace(host), ".")
			if ip, err := netip.ParseAddr(trimmed); err == nil {
				if err := validateReadmeMediaAddr(ip, false); err != nil {
					return nil, err
				}
				return dialer.DialContext(ctx, network, addr)
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, errReadmeMedia
			}
			for _, ip := range ips {
				if err := validateReadmeMediaAddr(ip, true); err != nil {
					return nil, err
				}
			}
			var lastErr error
			for _, ip := range ips {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			if lastErr == nil {
				lastErr = errReadmeMedia
			}
			return nil, lastErr
		},
		DisableKeepAlives: true,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !validReadmeMediaURL(req.URL) {
			return errReadmeMedia
		}
		return nil
	},
}
