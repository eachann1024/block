package editor

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"block/internal/media"
	"github.com/egoist/mygo/ui"
)

const (
	remoteImageTimeout       = 12 * time.Second
	remoteImageFallbackDelay = 1500 * time.Millisecond
	remoteImageRawCacheCount = 32
	remoteImageRawCacheBytes = 32 << 20
	remoteImageUserAgent     = "Block/1.0"
	remoteImageAcceptHeader  = "image/avif,image/webp,image/png,image/jpeg,image/gif,image/svg+xml,image/*;q=0.8,*/*;q=0.5"
)

var errRemoteImageBlocked = errors.New("remote image unavailable")

var remoteImageBlockedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fe80::/10"),
}

// remoteImageFakeIPNetwork is used by Surge/Clash/Mihomo TUN Fake-IP mode when
// resolving public domains locally; literal IP URLs still block it.
var remoteImageFakeIPNetwork = netip.MustParsePrefix("198.18.0.0/15")

var remoteImagePublicIPv6 = netip.MustParsePrefix("2000::/3")

func isRemoteImageSource(src string) bool {
	_, ok := parseRemoteImageURL(src)
	return ok
}

func parseRemoteImageURL(raw string) (*url.URL, bool) {
	s := strings.TrimSpace(raw)
	// Most images in a local notebook are relative paths. Avoid building a
	// URL for them on every cache hit. Keep full validation for HTTP(S).
	if len(s) > 16*1024 || !strings.Contains(s, "://") {
		return nil, false
	}
	u, err := url.Parse(s)
	if err != nil || !validRemoteImageURL(u) {
		return nil, false
	}
	return u, true
}

func validRemoteImageURL(u *url.URL) bool {
	if u == nil || u.User != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return false
	}
	host := strings.TrimSuffix(strings.TrimSpace(u.Hostname()), ".")
	if host == "" || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if validateRemoteImageAddr(ip, false) != nil {
			return false
		}
	}
	return true
}

func validateRemoteImageAddr(addr netip.Addr, allowFakeIP bool) error {
	ip := addr.Unmap().WithZone("")
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() ||
		(ip.Is6() && !remoteImagePublicIPv6.Contains(ip)) {
		return errRemoteImageBlocked
	}
	if !allowFakeIP && remoteImageFakeIPNetwork.Contains(ip) {
		return errRemoteImageBlocked
	}
	for _, subnet := range remoteImageBlockedNetworks {
		if subnet.Contains(ip) {
			return errRemoteImageBlocked
		}
	}
	return nil
}

func isConfiguredRemoteProxyAddr(addr string) bool {
	for _, sample := range []string{"https://example.com", "http://example.com"} {
		req, err := http.NewRequest(http.MethodGet, sample, nil)
		if err != nil {
			continue
		}
		p, err := proxyForRequest(req)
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

func newRemoteImageHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			if req != nil && req.URL != nil {
				if !validRemoteImageURL(req.URL) {
					return nil, errRemoteImageBlocked
				}
			}
			proxyURL, err := proxyForRequest(req)
			if err != nil || proxyURL == nil || req == nil || req.URL == nil {
				return proxyURL, err
			}
			host := strings.TrimSuffix(strings.TrimSpace(req.URL.Hostname()), ".")
			if _, perr := netip.ParseAddr(host); perr != nil {
				ips, lerr := net.DefaultResolver.LookupNetIP(req.Context(), "ip", host)
				if lerr == nil && len(ips) > 0 {
					for _, ip := range ips {
						if verr := validateRemoteImageAddr(ip, true); verr != nil {
							return nil, verr
						}
					}
				}
			}
			return proxyURL, nil
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if isConfiguredRemoteProxyAddr(addr) {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			trimmed := strings.TrimSuffix(strings.TrimSpace(host), ".")
			if ip, err := netip.ParseAddr(trimmed); err == nil {
				if err := validateRemoteImageAddr(ip, false); err != nil {
					return nil, err
				}
				return dialer.DialContext(ctx, network, addr)
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, errRemoteImageBlocked
			}
			for _, ip := range ips {
				if err := validateRemoteImageAddr(ip, true); err != nil {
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
				lastErr = errRemoteImageBlocked
			}
			return nil, lastErr
		},
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConnsPerHost:   4,
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || !validRemoteImageURL(req.URL) {
				return errRemoteImageBlocked
			}
			return nil
		},
	}
}

var remoteImageClient = newRemoteImageHTTPClient()

type remoteRawCacheEntry struct {
	raw         []byte
	contentType string
}

var remoteImageRawCache = struct {
	mu      sync.Mutex
	entries map[string]remoteRawCacheEntry
	order   []string
	bytes   int
}{
	entries: make(map[string]remoteRawCacheEntry),
}

func peekRemoteImageRaw(src string) ([]byte, string, bool) {
	key := strings.TrimSpace(src)
	if key == "" {
		return nil, "", false
	}
	remoteImageRawCache.mu.Lock()
	defer remoteImageRawCache.mu.Unlock()
	ent, ok := remoteImageRawCache.entries[key]
	if !ok {
		return nil, "", false
	}
	return ent.raw, ent.contentType, true
}

func storeRemoteImageRaw(src string, raw []byte, contentType string) {
	key := strings.TrimSpace(src)
	if key == "" || len(raw) == 0 || len(raw) > remoteImageRawCacheBytes/2 {
		return
	}
	remoteImageRawCache.mu.Lock()
	defer remoteImageRawCache.mu.Unlock()
	if old, ok := remoteImageRawCache.entries[key]; ok {
		remoteImageRawCache.bytes -= len(old.raw)
		for i, k := range remoteImageRawCache.order {
			if k == key {
				remoteImageRawCache.order = append(remoteImageRawCache.order[:i], remoteImageRawCache.order[i+1:]...)
				break
			}
		}
	}
	remoteImageRawCache.entries[key] = remoteRawCacheEntry{raw: raw, contentType: contentType}
	remoteImageRawCache.order = append(remoteImageRawCache.order, key)
	remoteImageRawCache.bytes += len(raw)
	for len(remoteImageRawCache.order) > 0 &&
		(len(remoteImageRawCache.entries) > remoteImageRawCacheCount || remoteImageRawCache.bytes > remoteImageRawCacheBytes) {
		evict := remoteImageRawCache.order[0]
		remoteImageRawCache.order = remoteImageRawCache.order[1:]
		if old, ok := remoteImageRawCache.entries[evict]; ok {
			remoteImageRawCache.bytes -= len(old.raw)
			delete(remoteImageRawCache.entries, evict)
		}
	}
}

// remoteImageCandidateURLs returns ordered fetch candidates for u, rewriting
// GitHub blob/raw links and adding jsDelivr CDN fallbacks for raw.githubusercontent.com.
func remoteImageCandidateURLs(u *url.URL) []string {
	if u == nil {
		return nil
	}
	primary := normalizeGitHubRawURL(u)
	candidates := []string{primary.String()}
	if cdn := rawGitHubToJsDelivrURLs(primary); len(cdn) > 0 {
		candidates = append(candidates, cdn...)
	}
	if primary.String() != u.String() {
		candidates = append(candidates, u.String())
	}
	return candidates
}

// normalizeGitHubRawURL converts github.com/<owner>/<repo>/(blob|raw)/<ref>/<path>
// into its raw.githubusercontent.com equivalent.
func normalizeGitHubRawURL(u *url.URL) *url.URL {
	if u == nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return u
	}
	escaped := strings.TrimPrefix(u.EscapedPath(), "/")
	parts := strings.SplitN(escaped, "/", 5)
	if len(parts) < 5 {
		return u
	}
	if parts[2] != "blob" && parts[2] != "raw" {
		return u
	}
	if parts[0] == "" || parts[1] == "" || parts[3] == "" || parts[4] == "" {
		return u
	}
	rawStr := "https://raw.githubusercontent.com/" + parts[0] + "/" + parts[1] + "/" + parts[3] + "/" + parts[4]
	if parsed, err := url.Parse(rawStr); err == nil {
		return parsed
	}
	return u
}

// rawGitHubToJsDelivrURLs maps raw.githubusercontent.com/<owner>/<repo>/<ref>/<path>
// (including refs/heads/<branch> and refs/tags/<tag>) to jsDelivr mirror URLs.
func rawGitHubToJsDelivrURLs(u *url.URL) []string {
	if u == nil || !strings.EqualFold(u.Hostname(), "raw.githubusercontent.com") {
		return nil
	}
	escaped := strings.TrimPrefix(u.EscapedPath(), "/")
	parts := strings.Split(escaped, "/")
	if len(parts) < 4 || parts[0] == "" || parts[1] == "" {
		return nil
	}
	owner, repo := parts[0], parts[1]
	var ref, rest string
	if len(parts) >= 6 && parts[2] == "refs" && (parts[3] == "heads" || parts[3] == "tags") && parts[4] != "" {
		ref = parts[4]
		rest = strings.Join(parts[5:], "/")
	} else {
		ref = parts[2]
		rest = strings.Join(parts[3:], "/")
	}
	if ref == "" || rest == "" {
		return nil
	}
	ghPath := owner + "/" + repo + "@" + ref + "/" + rest
	return []string{
		"https://cdn.jsdelivr.net/gh/" + ghPath,
		"https://fastly.jsdelivr.net/gh/" + ghPath,
	}
}

func loadRemoteImage(src string) (ui.ImageSource, error) {
	u, ok := parseRemoteImageURL(src)
	if !ok {
		return nil, errRemoteImageBlocked
	}
	hintExt := strings.ToLower(path.Ext(u.Path))
	if raw, ct, cached := peekRemoteImageRaw(src); cached {
		if decoded, err := decodeEditorImage(raw, hintExt, ct); err == nil {
			return decoded, nil
		}
	}

	candidates := remoteImageCandidateURLs(u)
	decoded, raw, ct, err := fetchRemoteImageWithFallback(candidates, hintExt)
	if err != nil {
		return nil, err
	}
	storeRemoteImageRaw(src, raw, ct)
	return decoded, nil
}

type remoteFetchOutcome struct {
	idx     int
	decoded ui.ImageSource
	raw     []byte
	ct      string
	err     error
}

func fetchRemoteImageWithFallback(candidates []string, hintExt string) (ui.ImageSource, []byte, string, error) {
	if len(candidates) == 0 {
		return nil, nil, "", errRemoteImageBlocked
	}
	fetchAndDecode := func(ctx context.Context, rawURL string) (ui.ImageSource, []byte, string, error) {
		raw, ct, err := fetchRemoteImageURL(ctx, rawURL)
		if err != nil {
			return nil, nil, "", err
		}
		decoded, err := decodeEditorImage(raw, hintExt, ct)
		if err != nil {
			return nil, nil, "", err
		}
		return decoded, raw, ct, nil
	}
	if len(candidates) == 1 {
		ctx, cancel := context.WithTimeout(context.Background(), remoteImageTimeout)
		defer cancel()
		return fetchAndDecode(ctx, candidates[0])
	}

	// Happy-eyeballs staggered fallback: try primary first; if it fails fast
	// (e.g. connection refused) or takes longer than remoteImageFallbackDelay,
	// kick off CDN fallback in parallel so blocked hosts never stall for 10s.
	ctx, cancel := context.WithTimeout(context.Background(), remoteImageTimeout)
	defer cancel()

	ch := make(chan remoteFetchOutcome, len(candidates))
	launch := func(idx int) {
		go func() {
			decoded, raw, ct, err := fetchAndDecode(ctx, candidates[idx])
			ch <- remoteFetchOutcome{idx: idx, decoded: decoded, raw: raw, ct: ct, err: err}
		}()
	}

	launch(0)
	launched := 1
	completed := 0
	var lastErr error

	timer := time.NewTimer(remoteImageFallbackDelay)
	defer timer.Stop()

	for completed < len(candidates) {
		if launched < len(candidates) {
			select {
			case out := <-ch:
				completed++
				if out.err == nil {
					return out.decoded, out.raw, out.ct, nil
				}
				lastErr = out.err
				// Primary failed quickly: start the next candidate right away.
				launch(launched)
				launched++
				if launched < len(candidates) {
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					timer.Reset(remoteImageFallbackDelay)
				}
			case <-timer.C:
				launch(launched)
				launched++
				if launched < len(candidates) {
					timer.Reset(remoteImageFallbackDelay)
				}
			case <-ctx.Done():
				return nil, nil, "", ctx.Err()
			}
		} else {
			select {
			case out := <-ch:
				completed++
				if out.err == nil {
					return out.decoded, out.raw, out.ct, nil
				}
				lastErr = out.err
			case <-ctx.Done():
				return nil, nil, "", ctx.Err()
			}
		}
	}
	if lastErr == nil {
		lastErr = errRemoteImageBlocked
	}
	return nil, nil, "", lastErr
}

func fetchRemoteImageURL(ctx context.Context, rawURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", remoteImageUserAgent)
	req.Header.Set("Accept", remoteImageAcceptHeader)
	resp, err := remoteImageClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > media.MaxImageBytes {
		return nil, "", errRemoteImageBlocked
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if ct != "" && !strings.HasPrefix(ct, "image/") &&
		ct != "application/octet-stream" && ct != "binary/octet-stream" &&
		ct != "text/plain" && ct != "application/xml" && ct != "text/xml" {
		return nil, "", errRemoteImageBlocked
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, media.MaxImageBytes+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > media.MaxImageBytes {
		return nil, "", errRemoteImageBlocked
	}
	return raw, ct, nil
}
