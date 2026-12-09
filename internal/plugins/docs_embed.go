package plugins

import (
	"embed"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed docs_embed
var embeddedPluginDocsFS embed.FS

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
	fullPath := path.Join("docs_embed", lang, clean)
	raw, err := embeddedPluginDocsFS.ReadFile(fullPath)
	if err != nil {
		// Fall back to the other locale if a file only exists in one language.
		fallbackLang := "en"
		if lang == "en" {
			fallbackLang = "zh"
		}
		raw, err = embeddedPluginDocsFS.ReadFile(path.Join("docs_embed", fallbackLang, clean))
		if err != nil {
			return "", false
		}
	}
	return string(raw), true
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
	var docs []EmbeddedPluginDoc
	for _, lang := range []string{"zh", "en"} {
		root := path.Join("docs_embed", lang)
		_ = fs.WalkDir(embeddedPluginDocsFS, root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				return nil
			}
			rel := strings.TrimPrefix(p, root+"/")
			raw, readErr := embeddedPluginDocsFS.ReadFile(p)
			title := rel
			if readErr == nil {
				if h := extractMarkdownH1(string(raw)); h != "" {
					title = h
				}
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
			return nil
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
	raw, err := embeddedPluginDocsFS.ReadFile(path.Join("docs_embed", lang, rel))
	if err != nil {
		return EmbeddedPluginDoc{}, "", false
	}
	content := string(raw)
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
