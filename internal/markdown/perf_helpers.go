package markdown

import "strings"

// inlineSpecialTable marks ASCII bytes that can start or affect an inline Markdown construct.
var inlineSpecialTable = func() [256]bool {
	var t [256]bool
	for _, b := range []byte("\\`*_~![<&$^=") {
		t[b] = true
	}
	return t
}()

// hasInlineSyntaxFast reports whether raw contains any byte that could trigger
// inline Markdown/HTML parsing or a bare "://" URL.
func hasInlineSyntaxFast(raw string) bool {
	n := len(raw)
	for i := 0; i < n; i++ {
		c := raw[i]
		if inlineSpecialTable[c] {
			return true
		}
		if c == ':' && i+2 < n && raw[i+1] == '/' && raw[i+2] == '/' {
			return true
		}
	}
	return false
}

// isBlankLineFast reports whether line contains only whitespace, matching strings.TrimSpace(line) == "".
func isBlankLineFast(line string) bool {
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\v' || c == '\f' {
			continue
		}
		if c < 0x80 {
			return false
		}
		return strings.TrimSpace(line[i:]) == ""
	}
	return true
}

// trimLeftSpaceTab skips leading ASCII spaces and tabs without allocation.
func trimLeftSpaceTab(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[i:]
}

// hasASCIIPrefixFold reports whether s starts with lowercase ASCII prefix p, case-insensitively.
func hasASCIIPrefixFold(s, p string) bool {
	if len(s) < len(p) {
		return false
	}
	for i := 0; i < len(p); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != p[i] {
			return false
		}
	}
	return true
}
