// Package syntax shares Markdown recognition rules between the block parser
// and byte-preserving file operations without importing either package.
package syntax

import (
	"iter"
	"strings"
)

// IsFrontmatterOpen recognizes a leading YAML delimiter, optionally after a BOM.
func IsFrontmatterOpen(line string) bool {
	l := strings.TrimPrefix(strings.TrimRight(line, "\r\n"), "\uFEFF")
	return strings.TrimRight(l, " \t") == "---"
}

// IsFrontmatterClose recognizes the closing delimiter used by the editor.
func IsFrontmatterClose(line string) bool {
	return strings.TrimRight(strings.TrimRight(line, "\r\n"), " \t") == "---"
}

func hasYAMLKey(trimmed string) bool {
	if len(trimmed) > 0 && (trimmed[0] == '"' || trimmed[0] == '\'') {
		q := trimmed[0]
		escaped := false
		for i := 1; i < len(trimmed); i++ {
			if q == '"' && trimmed[i] == '\\' && !escaped {
				escaped = true
				continue
			}
			if trimmed[i] == q && !escaped {
				rest := strings.TrimLeft(trimmed[i+1:], " \t")
				return strings.HasPrefix(rest, ":") && (len(rest) == 1 || rest[1] == ' ' || rest[1] == '\t')
			}
			escaped = false
		}
		return false
	}
	if strings.HasPrefix(trimmed, ">") || strings.HasPrefix(trimmed, "`") || strings.HasPrefix(trimmed, "|") {
		return false
	}
	digits := 0
	for digits < len(trimmed) && trimmed[digits] >= '0' && trimmed[digits] <= '9' {
		digits++
	}
	if digits > 0 && digits < len(trimmed) && (trimmed[digits] == '.' || trimmed[digits] == ')') {
		return false
	}
	for i := 1; i < len(trimmed); i++ {
		if trimmed[i] == ':' {
			rest := trimmed[i:]
			if len(rest) == 1 || rest[1] == ' ' || rest[1] == '\t' {
				return true
			}
		}
	}
	return false
}

// LooksLikeFrontmatter distinguishes YAML from prose between horizontal rules.
func LooksLikeFrontmatter(inner iter.Seq[string]) bool {
	allEmpty := true
	hasBlank := false
	hasConstruct := false
	for raw := range inner {
		l := strings.TrimRight(raw, "\r\n")
		if strings.TrimSpace(l) == "" {
			hasBlank = true
			continue
		}
		allEmpty = false
		if _, _, _, ok := FenceMax3(l); ok {
			return false
		}
		trimmed := strings.TrimLeft(l, " \t")
		if strings.HasPrefix(trimmed, "#") || len(l) > len(trimmed) {
			continue
		}
		construct := trimmed == "-" || strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "-\t") ||
			strings.ContainsRune("%{}[]&*?", rune(trimmed[0])) || hasYAMLKey(trimmed)
		if !construct {
			return false
		}
		hasConstruct = true
	}
	if allEmpty {
		return true
	}
	return hasConstruct || !hasBlank
}

// FenceMax3 recognizes an opening fence after up to three spaces.
func FenceMax3(line string) (marker byte, width int, info string, ok bool) {
	body := strings.TrimLeft(line, " ")
	if len(line)-len(body) > 3 {
		return 0, 0, "", false
	}
	return FenceBody(body)
}

// FenceBody recognizes a fence after the caller has removed indentation.
func FenceBody(body string) (marker byte, width int, info string, ok bool) {
	if strings.TrimSpace(body) == "$$" {
		return '$', 2, "math", true
	}
	if len(body) == 0 {
		return 0, 0, "", false
	}
	m := body[0]
	if m != '`' && m != '~' {
		return 0, 0, "", false
	}
	w := 0
	for w < len(body) && body[w] == m {
		w++
	}
	if w < 3 {
		return 0, 0, "", false
	}
	inf := strings.TrimSpace(body[w:])
	if m == '`' && strings.ContainsRune(inf, '`') {
		return 0, 0, "", false
	}
	return m, w, inf, true
}
