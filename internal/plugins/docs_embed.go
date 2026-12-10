package plugins

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"io"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
)

//go:embed docs_embed.json.br
var embeddedPluginDocsBundle []byte

var (
	embeddedPluginDocsOnce sync.Once
	embeddedPluginDocsMap  map[string]string
)

func loadEmbeddedPluginDocs() map[string]string {
	embeddedPluginDocsOnce.Do(func() {
		raw, err := io.ReadAll(brotli.NewReader(bytes.NewReader(embeddedPluginDocsBundle)))
		if err != nil {
			embeddedPluginDocsMap = map[string]string{}
			return
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			embeddedPluginDocsMap = map[string]string{}
			return
		}
		embeddedPluginDocsMap = m
	})
	return embeddedPluginDocsMap
}

// EmbeddedPluginDoc describes one Markdown file embedded from docs/plugins or docs/zh/plugins.
type EmbeddedPluginDoc struct {
	URI      string
	Locale   string
	RelPath  string
	Topic    string
	Title    string
	MimeType string
}

// readEmbeddedPluginDoc loads an embedded Markdown document by locale ("zh" or "en")
// and relative path (e.g. "00-architecture-and-router.md" or "templates/01-single-file-tool.md").
func readEmbeddedPluginDoc(locale, relPath string) (string, bool) {
	lang := normalizeLocale(locale)
	clean := cleanEmbeddedDocRelPath(relPath)
	if clean == "" {
		return "", false
	}
	docs := loadEmbeddedPluginDocs()
	if content, ok := docs[path.Join(lang, clean)]; ok {
		return content, true
	}
	// Fall back to the other locale if a file only exists in one language.
	fallbackLang := "en"
	if lang == "en" {
		fallbackLang = "zh"
	}
	content, ok := docs[path.Join(fallbackLang, clean)]
	return content, ok
}

func cleanEmbeddedDocRelPath(raw string) string {
	p := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimPrefix(p, "plugins/")
	if p == "" {
		return ""
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return ""
	}
	if lower := strings.ToLower(clean); !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".d.ts") {
		clean += ".md"
	}
	return clean
}

// listEmbeddedPluginDocs returns all embedded Markdown docs sorted deterministically
// for MCP resources/list discovery.
func listEmbeddedPluginDocs() []EmbeddedPluginDoc {
	rawDocs := loadEmbeddedPluginDocs()
	var docs []EmbeddedPluginDoc
	for key, content := range rawDocs {
		slash := strings.IndexByte(key, '/')
		if slash <= 0 || slash >= len(key)-1 {
			continue
		}
		lang := key[:slash]
		rel := key[slash+1:]
		if lang != "zh" && lang != "en" {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(rel), ".md") {
			continue
		}
		title := extractMarkdownH1(content)
		if title == "" {
			title = rel
		}
		topic := strings.TrimSuffix(rel, ".md")
		docs = append(docs, EmbeddedPluginDoc{
			URI:      "block://docs/" + lang + "/" + rel,
			Locale:   lang,
			RelPath:  rel,
			Topic:    topic,
			Title:    title,
			MimeType: "text/markdown",
		})
	}
	sort.Slice(docs, func(i, j int) bool {
		if docs[i].Locale != docs[j].Locale {
			return docs[i].Locale == "zh"
		}
		return docs[i].RelPath < docs[j].RelPath
	})
	return docs
}

// readEmbeddedPluginDocByURI resolves block://docs/<zh|en>/<relpath>.md for MCP resources/read.
func readEmbeddedPluginDocByURI(rawURI string) (EmbeddedPluginDoc, string, bool) {
	uri := strings.TrimSpace(rawURI)
	const prefix = "block://docs/"
	if !strings.HasPrefix(uri, prefix) {
		return EmbeddedPluginDoc{}, "", false
	}
	rest := strings.TrimPrefix(uri, prefix)
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 || slash >= len(rest)-1 {
		return EmbeddedPluginDoc{}, "", false
	}
	lang := strings.ToLower(strings.TrimSpace(rest[:slash]))
	if lang != "zh" && lang != "en" {
		return EmbeddedPluginDoc{}, "", false
	}
	rel := cleanEmbeddedDocRelPath(rest[slash+1:])
	if rel == "" {
		return EmbeddedPluginDoc{}, "", false
	}
	content, ok := loadEmbeddedPluginDocs()[path.Join(lang, rel)]
	if !ok {
		return EmbeddedPluginDoc{}, "", false
	}
	title := extractMarkdownH1(content)
	if title == "" {
		title = rel
	}
	return EmbeddedPluginDoc{
		URI:      "block://docs/" + lang + "/" + rel,
		Locale:   lang,
		RelPath:  rel,
		Topic:    strings.TrimSuffix(rel, ".md"),
		Title:    title,
		MimeType: "text/markdown",
	}, content, true
}

func extractMarkdownH1(md string) string {
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}
