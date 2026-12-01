package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"block/internal/files"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	htmlPreviewScheme           = "block-html"
	htmlPreviewWinHostSuffix    = ".block-html.localhost"
	htmlPreviewMaxCached        = 3
	htmlPreviewPlaceholderCardW = float32(440)
	htmlPreviewCSP              = "default-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; font-src 'self' data: blob:; media-src 'self' data: blob:; connect-src 'none'; frame-src 'self'; object-src 'none'; base-uri 'self'"
)

const htmlPreviewOfflineRulesJSON = `[
  {"trigger":{"url-filter":"^https?://"},"action":{"type":"block"}},
  {"trigger":{"url-filter":"^http://[^/]+\\.block-html\\.localhost/"},"action":{"type":"ignore-previous-rules"}},
  {"trigger":{"url-filter":"^wss?://"},"action":{"type":"block"}}
]`

var (
	htmlPreviewRuntimeOnce sync.Once
	htmlPreviewRuntimeErr  error

	htmlPreviewRulesMu      sync.Mutex
	htmlPreviewRulesState   uint8 // 0=idle, 1=compiling, 2=done
	htmlPreviewRules        *mygo.ContentRules
	htmlPreviewRulesWaiters []func()
)

type htmlPreviewSession struct {
	page        *mygo.Page
	dir         string
	entryName   string
	filePath    string
	getLiveHTML func() (string, bool)
}

var htmlPreviewSessions = struct {
	mu sync.RWMutex
	m  map[string]*htmlPreviewSession
}{
	m: make(map[string]*htmlPreviewSession),
}

func newHTMLPreviewToken() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func registerHTMLPreviewSession(token string, sess *htmlPreviewSession) {
	if token == "" || sess == nil {
		return
	}
	htmlPreviewSessions.mu.Lock()
	htmlPreviewSessions.m[token] = sess
	htmlPreviewSessions.mu.Unlock()
}

func unregisterHTMLPreviewSession(token string) {
	if token == "" {
		return
	}
	htmlPreviewSessions.mu.Lock()
	delete(htmlPreviewSessions.m, token)
	htmlPreviewSessions.mu.Unlock()
}

func lookupHTMLPreviewSession(token string) (*htmlPreviewSession, bool) {
	if token == "" {
		return nil, false
	}
	htmlPreviewSessions.mu.RLock()
	sess, ok := htmlPreviewSessions.m[token]
	htmlPreviewSessions.mu.RUnlock()
	return sess, ok
}

// RegisterHTMLPreviewRuntime registers the read-only block-html:// protocol once.
func RegisterHTMLPreviewRuntime() error {
	htmlPreviewRuntimeOnce.Do(func() {
		if err := mygo.Protocol.Handle(htmlPreviewScheme, http.HandlerFunc(serveHTMLPreviewProtocol)); err != nil {
			htmlPreviewRuntimeErr = err
		}
	})
	return htmlPreviewRuntimeErr
}

// PrewarmHTMLPreviewContentRules compiles the offline content rules off the main
// thread so the UI render callback never blocks in mygo.CompileContentRules's
// nested runloop step (which deadlocks macOS CFRunLoopSource0 on GPU-paced frames).
func PrewarmHTMLPreviewContentRules(onReady func()) ([]*mygo.ContentRules, bool) {
	if !mygo.App.IsReady() {
		return nil, true
	}
	htmlPreviewRulesMu.Lock()
	switch htmlPreviewRulesState {
	case 2:
		rules := htmlPreviewRules
		htmlPreviewRulesMu.Unlock()
		if rules == nil {
			return nil, true
		}
		return []*mygo.ContentRules{rules}, true
	case 1:
		if onReady != nil {
			htmlPreviewRulesWaiters = append(htmlPreviewRulesWaiters, onReady)
		}
		htmlPreviewRulesMu.Unlock()
		return nil, false
	default:
		htmlPreviewRulesState = 1
		if onReady != nil {
			htmlPreviewRulesWaiters = append(htmlPreviewRulesWaiters, onReady)
		}
		htmlPreviewRulesMu.Unlock()
		go func() {
			rules, err := mygo.CompileContentRules("block-html-offline", htmlPreviewOfflineRulesJSON)
			if err != nil {
				files.LogWarnf("compile html preview offline content rules failed: %v", err)
			}
			htmlPreviewRulesMu.Lock()
			htmlPreviewRules = rules
			htmlPreviewRulesState = 2
			waiters := htmlPreviewRulesWaiters
			htmlPreviewRulesWaiters = nil
			htmlPreviewRulesMu.Unlock()
			for _, fn := range waiters {
				fn()
			}
		}()
		return nil, false
	}
}

func parseHTMLPreviewHost(rawHost string) (string, bool) {
	host := strings.TrimSpace(rawHost)
	if host == "" || strings.ContainsAny(host, ":/\\@\x00\r\n") {
		return "", false
	}
	lower := strings.ToLower(host)
	if strings.HasSuffix(lower, htmlPreviewWinHostSuffix) {
		host = host[:len(host)-len(htmlPreviewWinHostSuffix)]
	}
	if host == "" || host == "." || host == ".." || strings.Contains(host, "..") || strings.ContainsAny(host, "/\\:") {
		return "", false
	}
	return strings.ToLower(host), true
}

func normalizeHTMLPreviewRelPath(rawPath, entryName string) (string, error) {
	if strings.ContainsAny(rawPath, "\\\x00\r\n") {
		return "", errors.New("invalid html preview asset path")
	}
	lower := strings.ToLower(rawPath)
	if strings.Contains(lower, "..") || strings.Contains(lower, "%2e") {
		return "", errors.New("html preview path traversal is forbidden")
	}
	trimmed := strings.TrimPrefix(rawPath, "/")
	if trimmed == "" {
		return entryName, nil
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", errors.New("html preview path traversal is forbidden")
		}
	}
	clean := path.Clean(trimmed)
	if clean == "." || clean == "" {
		return entryName, nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", errors.New("html preview path escapes base directory")
	}
	return clean, nil
}

func htmlPreviewContentType(relPath string, data []byte) string {
	ext := strings.ToLower(path.Ext(relPath))
	switch ext {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".xhtml":
		return "application/xhtml+xml; charset=utf-8"
	default:
		if mt := mime.TypeByExtension(ext); mt != "" {
			return mt
		}
		if len(data) > 0 {
			return http.DetectContentType(data)
		}
		return "application/octet-stream"
	}
}

var errHTMLPreviewPathBlocked = errors.New("html preview asset path blocked")

func openHTMLPreviewFile(baseDir, relPath string) ([]byte, error) {
	if strings.TrimSpace(baseDir) == "" {
		return nil, errHTMLPreviewPathBlocked
	}
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	parts := strings.Split(relPath, "/")
	for i := 1; i < len(parts); i++ {
		prefix := path.Join(parts[:i]...)
		info, err := root.Lstat(prefix)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return nil, fmt.Errorf("%w: parent directory must not be a symlink", errHTMLPreviewPathBlocked)
		}
	}

	info, err := root.Lstat(relPath)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: target must be a regular non-symlink file", errHTMLPreviewPathBlocked)
	}
	if info.Size() > files.PreviewLimit {
		return nil, fmt.Errorf("%w: asset exceeds size limit", errHTMLPreviewPathBlocked)
	}

	f, err := root.Open(relPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return nil, fmt.Errorf("%w: file changed during open", errHTMLPreviewPathBlocked)
	}
	data, err := io.ReadAll(io.LimitReader(f, files.PreviewLimit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > files.PreviewLimit {
		return nil, fmt.Errorf("%w: asset exceeds size limit", errHTMLPreviewPathBlocked)
	}
	return data, nil
}

func setHTMLPreviewHeaders(h http.Header) {
	h.Set("Content-Security-Policy", htmlPreviewCSP)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
}

func serveHTMLPreviewProtocol(w http.ResponseWriter, r *http.Request) {
	setHTMLPreviewHeaders(w.Header())

	if r == nil || r.URL == nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.User != nil || r.URL.Port() != "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	token, hostOK := parseHTMLPreviewHost(r.URL.Host)
	if !hostOK {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	sess, ok := lookupHTMLPreviewSession(token)
	if !ok || sess == nil || sess.page == nil || mygo.CallerPage(r.Context()) != sess.page {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	rawLower := strings.ToLower(r.URL.RawPath)
	if strings.Contains(rawLower, "..") || strings.Contains(rawLower, "%2e") || strings.ContainsAny(r.URL.RawPath, "\\\x00\r\n") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	relPath, err := normalizeHTMLPreviewRelPath(r.URL.Path, sess.entryName)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if relPath == sess.entryName && sess.getLiveHTML != nil {
		if live, hasLive := sess.getLiveHTML(); hasLive {
			data := []byte(live)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(data)
			}
			return
		}
	}

	data, err := openHTMLPreviewFile(sess.dir, relPath)
	if err != nil {
		switch {
		case errors.Is(err, errHTMLPreviewPathBlocked):
			http.Error(w, "forbidden", http.StatusForbidden)
		case os.IsNotExist(err):
			http.Error(w, "not found", http.StatusNotFound)
		default:
			http.Error(w, "unable to read html preview asset", http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", htmlPreviewContentType(relPath, data))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func isExternalHTTPURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

func isAllowedHTMLPreviewNavigation(rawURL, token string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if strings.EqualFold(trimmed, "about:blank") {
		return true
	}
	if strings.TrimSpace(token) == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.User != nil || u.Port() != "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case htmlPreviewScheme:
		host, ok := parseHTMLPreviewHost(u.Host)
		return ok && strings.EqualFold(host, token)
	case "http":
		if !strings.HasSuffix(strings.ToLower(u.Host), htmlPreviewWinHostSuffix) {
			return false
		}
		host, ok := parseHTMLPreviewHost(u.Host)
		return ok && strings.EqualFold(host, token)
	default:
		return false
	}
}

func htmlPreviewEntryURL(token, entryName string, rev uint64) string {
	return fmt.Sprintf("%s://%s/%s?v=%d", htmlPreviewScheme, token, url.PathEscape(entryName), rev)
}

type htmlPreviewEntry struct {
	path      string
	token     string
	win       *mygo.Window
	wv        *mygo.WebView
	page      *mygo.Page
	unsubNav  func()
	entryName string
	lastRev   uint64
	lastUsed  uint64
	surf      atomic.Pointer[TabSurface]
}

func (e *htmlPreviewEntry) destroy() {
	if e == nil {
		return
	}
	unregisterHTMLPreviewSession(e.token)
	if e.unsubNav != nil {
		e.unsubNav()
		e.unsubNav = nil
	}
	if e.wv != nil && !e.wv.IsDestroyed() {
		e.wv.Destroy()
	}
	e.wv = nil
	e.page = nil
}

type htmlPreviewController struct {
	w *Workspace

	mu        sync.Mutex
	entries   map[string]*htmlPreviewEntry
	useClock  uint64
	failedWin *mygo.Window
	failedErr map[string]string
}

func newHTMLPreviewController(w *Workspace) *htmlPreviewController {
	return &htmlPreviewController{
		w:         w,
		entries:   make(map[string]*htmlPreviewEntry),
		failedErr: make(map[string]string),
	}
}

func (c *htmlPreviewController) ensureEntry(win *mygo.Window, pal theme.Palette, surf *TabSurface, rev uint64) (*htmlPreviewEntry, string, bool) {
	if c == nil || surf == nil || strings.TrimSpace(surf.Path) == "" {
		return nil, "", false
	}
	cleanPath := filepath.Clean(surf.Path)

	c.mu.Lock()
	if win == nil || win.IsDestroyed() {
		c.mu.Unlock()
		return nil, "", false
	}
	if existing, ok := c.entries[cleanPath]; ok {
		if existing.wv != nil && !existing.wv.IsDestroyed() && existing.win == win {
			c.useClock++
			existing.lastUsed = c.useClock
			existing.surf.Store(surf)
			needReload := existing.lastRev != rev
			existing.lastRev = rev
			page := existing.page
			targetURL := htmlPreviewEntryURL(existing.token, existing.entryName, rev)
			c.mu.Unlock()
			if needReload && page != nil {
				if err := page.LoadURL(targetURL); err != nil {
					files.LogWarnf("reload html preview URL %s failed: %v", targetURL, err)
				}
			}
			return existing, "", false
		}
		delete(c.entries, cleanPath)
		c.mu.Unlock()
		existing.destroy()
		c.mu.Lock()
	}

	if c.failedWin == win {
		if errMsg, ok := c.failedErr[cleanPath]; ok && errMsg != "" {
			c.mu.Unlock()
			return nil, errMsg, false
		}
	} else {
		c.failedWin = win
		clear(c.failedErr)
	}
	c.mu.Unlock()

	if err := RegisterHTMLPreviewRuntime(); err != nil {
		files.LogErrorf("register html preview runtime failed: %v", err)
		c.recordFailure(win, cleanPath, err.Error())
		return nil, err.Error(), false
	}

	var onReady func()
	if c.w != nil {
		onReady = c.w.RequestRedraw
	}
	rules, rulesReady := PrewarmHTMLPreviewContentRules(onReady)
	if !rulesReady {
		return nil, "", true
	}

	token, err := newHTMLPreviewToken()
	if err != nil {
		c.recordFailure(win, cleanPath, err.Error())
		return nil, err.Error(), false
	}

	wv, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: stagePaletteHex(pal.Paper),
		Page: mygo.PageOptions{
			Untrusted:    true,
			ContentRules: rules,
			DevTools:     mygo.DevToolsDisabled,
		},
	})
	if err != nil {
		c.recordFailure(win, cleanPath, err.Error())
		return nil, err.Error(), false
	}

	page := wv.Page()
	if page == nil {
		wv.Destroy()
		errMsg := "html preview webview page unavailable"
		c.recordFailure(win, cleanPath, errMsg)
		return nil, errMsg, false
	}

	entryName := filepath.Base(cleanPath)
	baseDir := filepath.Dir(cleanPath)
	entry := &htmlPreviewEntry{
		path:      cleanPath,
		token:     token,
		win:       win,
		wv:        wv,
		page:      page,
		entryName: entryName,
		lastRev:   rev,
	}
	entry.surf.Store(surf)

	registerHTMLPreviewSession(token, &htmlPreviewSession{
		page:      page,
		dir:       baseDir,
		entryName: entryName,
		filePath:  cleanPath,
		getLiveHTML: func() (string, bool) {
			s := entry.surf.Load()
			if s == nil || !s.HasSource || !s.IsDirty() {
				return "", false
			}
			return s.CurrentText(), true
		},
	})

	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if isExternalHTTPURL(req.URL) {
			go func(u string) {
				_ = mygo.Shell.OpenExternal(u)
			}(req.URL)
		}
		return nil
	})
	entry.unsubNav = page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if e == nil {
			return
		}
		if isAllowedHTMLPreviewNavigation(e.URL, token) {
			return
		}
		e.PreventDefault()
		if e.UserInitiated && isExternalHTTPURL(e.URL) {
			go func(u string) {
				_ = mygo.Shell.OpenExternal(u)
			}(e.URL)
		}
	})

	var evicted []*htmlPreviewEntry
	c.mu.Lock()
	if win.IsDestroyed() {
		c.mu.Unlock()
		entry.destroy()
		return nil, "", false
	}
	if existing, ok := c.entries[cleanPath]; ok && existing.wv != nil && !existing.wv.IsDestroyed() && existing.win == win {
		c.useClock++
		existing.lastUsed = c.useClock
		existing.surf.Store(surf)
		c.mu.Unlock()
		entry.destroy()
		return existing, "", false
	}
	c.useClock++
	entry.lastUsed = c.useClock
	c.entries[cleanPath] = entry
	delete(c.failedErr, cleanPath)

	for len(c.entries) > htmlPreviewMaxCached {
		var oldestKey string
		var oldest *htmlPreviewEntry
		for k, v := range c.entries {
			if k == cleanPath {
				continue
			}
			if oldest == nil || v.lastUsed < oldest.lastUsed {
				oldestKey = k
				oldest = v
			}
		}
		if oldest == nil {
			break
		}
		delete(c.entries, oldestKey)
		evicted = append(evicted, oldest)
	}
	c.mu.Unlock()

	for _, old := range evicted {
		old.destroy()
	}

	targetURL := htmlPreviewEntryURL(token, entryName, rev)
	if err := page.LoadURL(targetURL); err != nil {
		files.LogWarnf("load html preview URL %s failed: %v", targetURL, err)
	}
	return entry, "", false
}

func (c *htmlPreviewController) recordFailure(win *mygo.Window, cleanPath, errMsg string) {
	c.mu.Lock()
	if c.failedWin != win {
		c.failedWin = win
		clear(c.failedErr)
	}
	c.failedErr[cleanPath] = errMsg
	c.mu.Unlock()
}

func (c *htmlPreviewController) renderPlaceholder(uiCtx *ui.Context, pal theme.Palette, surf *TabSurface, errMsg string, onOpenInBrowser func(), onSwitchToSource func()) {
	title := ""
	if surf != nil {
		title = filepath.Base(surf.Path)
	}

	wrap := ui.Column(uiCtx.Key("html-preview-stage")).
		Fill().MinWidth(0).MinHeight(0).
		Background(pal.Shell).
		Padding(theme.Space24).
		Justify(ui.Center).
		AlignItems(ui.Center)
	blockui.Probe(wrap, "html-preview-stage")
	wrap.Children(func() {
		card := blockui.Elevate(
			ui.Column(uiCtx.Key("html-preview-placeholder")).
				Width(htmlPreviewPlaceholderCardW).MaxWidth(htmlPreviewPlaceholderCardW).MinWidth(0).
				Background(pal.Card).Border(1, pal.Hairline).Radius(theme.RadiusLG).
				Padding(theme.Space24).Gap(theme.Space12),
			theme.ElevationCard,
		)
		card.Children(func() {
			if title != "" {
				ui.Text(uiCtx, title).
					FillWidth().MinWidth(0).SingleLine().Ellipsis("…").
					FontSize(theme.FontTitle).FixedLineHeight(theme.LineTitle).
					FontWeight(theme.WeightTitle).TextColor(pal.Text)
			}

			if strings.TrimSpace(errMsg) != "" {
				ui.Text(uiCtx, errMsg).
					FillWidth().MinWidth(0).
					FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
					TextColor(pal.Danger)
			}

			actions := ui.Row(uiCtx.Key("html-preview-placeholder-actions")).
				FillWidth().MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(theme.Space8)
			actions.Children(func() {
				if surf != nil && surf.HasSource && onSwitchToSource != nil {
					srcLabel := theme.Tr("查看源码", "View Source")
					srcBtn := ui.ButtonBase(uiCtx.Key("html-preview-switch-source-btn")).
						Height(theme.HeightControl).Padding(0, theme.Space16).
						Radius(theme.RadiusMD).Center().Cursor(ui.CursorPointer).
						Background(pal.Hover).Border(1, pal.BtnBorder).
						Label(srcLabel)
					srcBtn.Children(func() {
						ui.Text(uiCtx, srcLabel).
							FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
							FontWeight(theme.WeightControl).TextColor(pal.Text)
					})
					if srcBtn.Clicked() {
						onSwitchToSource()
					}
				}

				if onOpenInBrowser != nil {
					openLabel := theme.Tr("在浏览器中打开", "Open in Browser")
					openBtn := ui.ButtonBase(uiCtx.Key("html-preview-open-browser-btn")).
						Height(theme.HeightControl).Padding(0, theme.Space16).
						Radius(theme.RadiusMD).Center().Cursor(ui.CursorPointer).
						Background(pal.Accent).Border(1, pal.Accent).
						Label(openLabel)
					openBtn.Children(func() {
						ui.Text(uiCtx, openLabel).
							FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
							FontWeight(theme.WeightControl).TextColor(pal.Paper)
					})
					if openBtn.Clicked() {
						onOpenInBrowser()
					}
				}
			})
		})
	})
}

// Render displays the native HTML preview WebView for surf, or a themed placeholder when headless or unavailable.
func (c *htmlPreviewController) Render(uiCtx *ui.Context, pal theme.Palette, surf *TabSurface, rev uint64, onOpenInBrowser func(), onSwitchToSource func()) {
	if c == nil || surf == nil {
		return
	}
	var win *mygo.Window
	if c.w != nil {
		win = c.w.Window()
	}
	if win == nil || win.IsDestroyed() {
		c.renderPlaceholder(uiCtx, pal, surf, "", onOpenInBrowser, onSwitchToSource)
		return
	}

	entry, errMsg, loading := c.ensureEntry(win, pal, surf, rev)
	if loading {
		wrap := ui.Column(uiCtx.Key("html-preview-stage")).Fill().MinWidth(0).MinHeight(0).Background(pal.Paper)
		blockui.Probe(wrap, "html-preview-stage")
		return
	}
	if entry == nil || entry.wv == nil || entry.wv.IsDestroyed() {
		c.renderPlaceholder(uiCtx, pal, surf, errMsg, onOpenInBrowser, onSwitchToSource)
		return
	}

	wrap := ui.Column(uiCtx.Key("html-preview-stage")).Fill().MinWidth(0).MinHeight(0)
	blockui.Probe(wrap, "html-preview-stage")
	wrap.Children(func() {
		ui.WebView(uiCtx.Key("html-preview-webview-"+entry.token), entry.wv).Fill()
	})
}

// ClosePath destroys and removes the cached WebView for the given file path.
func (c *htmlPreviewController) ClosePath(p string) {
	if c == nil || strings.TrimSpace(p) == "" {
		return
	}
	cleanPath := filepath.Clean(p)
	c.mu.Lock()
	entry := c.entries[cleanPath]
	delete(c.entries, cleanPath)
	delete(c.failedErr, cleanPath)
	c.mu.Unlock()
	if entry != nil {
		entry.destroy()
	}
}

// NotifyThemeChanged updates the background color of all active HTML preview WebViews.
func (c *htmlPreviewController) NotifyThemeChanged(pal theme.Palette) {
	if c == nil {
		return
	}
	bg := stagePaletteHex(pal.Paper)
	c.mu.Lock()
	views := make([]*mygo.WebView, 0, len(c.entries))
	for _, entry := range c.entries {
		if entry != nil && entry.wv != nil && !entry.wv.IsDestroyed() {
			views = append(views, entry.wv)
		}
	}
	c.mu.Unlock()
	for _, wv := range views {
		_ = wv.SetBackgroundColor(bg)
	}
}

// DestroyAll destroys all active HTML preview WebViews and unregisters their tokens.
func (c *htmlPreviewController) DestroyAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	all := make([]*htmlPreviewEntry, 0, len(c.entries))
	for _, entry := range c.entries {
		all = append(all, entry)
	}
	clear(c.entries)
	clear(c.failedErr)
	c.failedWin = nil
	c.mu.Unlock()
	for _, entry := range all {
		entry.destroy()
	}
}
