package app

import (
	"time"

	"block/internal/editor"
	"block/internal/plugins"
	codeed "github.com/egoist/mygo/ui/editor"
)

func init() {
	editor.SetSyntaxHooks(&editor.SyntaxHooks{
		ResolveLanguageTagDisplay: plugins.ResolveLanguageTagDisplay,
		TokenizeCodeByTagBudget: func(tag, src string, maxTime time.Duration) ([]editor.CodeRuneToken, bool) {
			toks, ok := plugins.TokenizeCodeByTagBudget(tag, src, maxTime)
			if !ok {
				return nil, false
			}
			return convertPluginCodeTokens(toks), true
		},
		TokenizeTextWithTokenizerBudget: func(tok codeed.Tokenizer, src string, maxTime time.Duration) ([]editor.CodeRuneToken, bool) {
			toks, ok := plugins.TokenizeTextWithTokenizerBudget(tok, src, maxTime)
			if !ok {
				return nil, false
			}
			return convertPluginCodeTokens(toks), true
		},
		LanguageGeneration: plugins.LanguageGeneration,
	})
	editor.SetProxyResolver(plugins.ProxyForRequest)
}

func convertPluginCodeTokens(src []plugins.CodeRuneToken) []editor.CodeRuneToken {
	if len(src) == 0 {
		return nil
	}
	out := make([]editor.CodeRuneToken, len(src))
	for i, t := range src {
		out[i] = editor.CodeRuneToken{
			Start: t.Start,
			End:   t.End,
			Kind:  t.Kind,
		}
	}
	return out
}
