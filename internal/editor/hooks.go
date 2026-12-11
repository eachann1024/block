package editor

import (
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	codeed "github.com/egoist/mygo/ui/editor"
)

// CodeRuneToken is a rune-offset syntax token produced by an optional external
// highlighter (such as Block's plugin host).
type CodeRuneToken struct {
	Start int
	End   int
	Kind  codeed.TokenKind
}

// SyntaxHooks lets the host application plug external language definitions and
// tokenizers into the editor without importing block/internal/plugins.
type SyntaxHooks struct {
	ResolveLanguageTagDisplay       func(tag, locale string) (string, bool)
	TokenizeCodeByTagBudget         func(tag, src string, maxTime time.Duration) ([]CodeRuneToken, bool)
	TokenizeTextWithTokenizerBudget func(tok codeed.Tokenizer, src string, maxTime time.Duration) ([]CodeRuneToken, bool)
	LanguageGeneration              func() uint64
}

var (
	syntaxHooksPtr atomic.Pointer[SyntaxHooks]
	proxyHookPtr   atomic.Pointer[func(*http.Request) (*url.URL, error)]
)

// SetSyntaxHooks registers optional external syntax highlighting hooks.
// Passing nil restores the default built-in lightweight highlighter.
func SetSyntaxHooks(h *SyntaxHooks) {
	if h == nil {
		syntaxHooksPtr.Store(nil)
		return
	}
	cp := *h
	syntaxHooksPtr.Store(&cp)
}

// SetProxyResolver registers an optional HTTP proxy resolver used when fetching
// remote images. Passing nil falls back to http.ProxyFromEnvironment.
func SetProxyResolver(fn func(*http.Request) (*url.URL, error)) {
	if fn == nil {
		proxyHookPtr.Store(nil)
		return
	}
	proxyHookPtr.Store(&fn)
}

func resolveLanguageTagDisplay(tag, locale string) (string, bool) {
	if h := syntaxHooksPtr.Load(); h != nil && h.ResolveLanguageTagDisplay != nil {
		return h.ResolveLanguageTagDisplay(tag, locale)
	}
	return "", false
}

func tokenizeCodeByTagBudget(tag, src string, maxTime time.Duration) ([]CodeRuneToken, bool) {
	if h := syntaxHooksPtr.Load(); h != nil && h.TokenizeCodeByTagBudget != nil {
		return h.TokenizeCodeByTagBudget(tag, src, maxTime)
	}
	return nil, false
}

func tokenizeTextWithTokenizerBudget(tok codeed.Tokenizer, src string, maxTime time.Duration) ([]CodeRuneToken, bool) {
	if h := syntaxHooksPtr.Load(); h != nil && h.TokenizeTextWithTokenizerBudget != nil {
		return h.TokenizeTextWithTokenizerBudget(tok, src, maxTime)
	}
	return nil, false
}

func languageGeneration() uint64 {
	if h := syntaxHooksPtr.Load(); h != nil && h.LanguageGeneration != nil {
		return h.LanguageGeneration()
	}
	return 0
}

func proxyForRequest(req *http.Request) (*url.URL, error) {
	if fn := proxyHookPtr.Load(); fn != nil && *fn != nil {
		return (*fn)(req)
	}
	return http.ProxyFromEnvironment(req)
}
