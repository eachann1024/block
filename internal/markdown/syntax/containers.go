package syntax

import (
	"strconv"
	"strings"

	"block/internal/model"
)

// QuoteBody strips one blockquote prefix, preserving indentation in its body.
func QuoteBody(line string) (string, bool) {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > 3 || !strings.HasPrefix(rest, ">") {
		return "", false
	}
	return strings.TrimPrefix(rest[1:], " "), true
}

func LeadingColumns(line string) (int, string) {
	cols := 0
	i := 0
	for i < len(line) {
		switch line[i] {
		case ' ':
			cols++
			i++
		case '\t':
			cols += 4
			i++
		default:
			return cols, line[i:]
		}
	}
	return cols, ""
}

func ClosesFenceBody(body string, marker byte, width int) bool {
	if marker == '$' {
		return strings.TrimSpace(body) == "$$"
	}
	count := 0
	for count < len(body) && body[count] == marker {
		count++
	}
	if count < width {
		return false
	}
	return strings.TrimSpace(body[count:]) == ""
}

func InlineMathBlock(line string) (int, string, bool) {
	indent, body := LeadingColumns(line)
	trimmed := strings.TrimRight(body, " \t")
	if strings.HasPrefix(trimmed, "$$") && strings.HasSuffix(trimmed, "$$") && len(trimmed) > 4 {
		inner := strings.TrimSpace(trimmed[2 : len(trimmed)-2])
		if !strings.Contains(inner, "$$") {
			return indent, inner, true
		}
	}
	return 0, "", false
}

type ListMarker struct {
	Kind        model.BlockKind
	Checked     bool
	Indent      int
	MarkerWidth int
	Start       int
	Body        string
}

func ParseListMarker(line string) (ListMarker, bool) {
	if IsThematicBreak(line) {
		return ListMarker{}, false
	}
	indent, body := LeadingColumns(line)
	for _, tc := range []struct {
		prefix  string
		checked bool
	}{
		{"- [ ] ", false}, {"- [x] ", true}, {"- [X] ", true},
		{"+ [ ] ", false}, {"+ [x] ", true}, {"+ [X] ", true},
		{"* [ ] ", false}, {"* [x] ", true}, {"* [X] ", true},
	} {
		if strings.HasPrefix(body, tc.prefix) {
			return ListMarker{
				Kind:        model.BlockTodo,
				Checked:     tc.checked,
				Indent:      indent,
				MarkerWidth: 2,
				Body:        body[len(tc.prefix):],
			}, true
		}
	}
	trimmedEnd := strings.TrimRight(body, " \t")
	for _, tc := range []struct {
		exact   string
		checked bool
	}{
		{"- [ ]", false}, {"- [x]", true}, {"- [X]", true},
		{"+ [ ]", false}, {"+ [x]", true}, {"+ [X]", true},
		{"* [ ]", false}, {"* [x]", true}, {"* [X]", true},
	} {
		if trimmedEnd == tc.exact {
			return ListMarker{
				Kind:        model.BlockTodo,
				Checked:     tc.checked,
				Indent:      indent,
				MarkerWidth: 2,
				Body:        "",
			}, true
		}
	}
	for _, p := range []string{"- ", "+ ", "* ", "-\t", "+\t", "*\t"} {
		if strings.HasPrefix(body, p) {
			return ListMarker{
				Kind:        model.BlockBullet,
				Indent:      indent,
				MarkerWidth: 2,
				Body:        body[len(p):],
			}, true
		}
	}
	if body == "-" || body == "+" || body == "*" {
		return ListMarker{
			Kind:        model.BlockBullet,
			Indent:      indent,
			MarkerWidth: 2,
			Body:        "",
		}, true
	}
	digits := 0
	for digits < len(body) && body[digits] >= '0' && body[digits] <= '9' {
		digits++
	}
	if digits >= 1 && digits <= 9 {
		rest := body[digits:]
		startNum, err := strconv.Atoi(body[:digits])
		if err == nil {
			for _, sep := range []string{". ", ") ", ".\t", ")\t"} {
				if strings.HasPrefix(rest, sep) {
					return ListMarker{
						Kind:        model.BlockNumbered,
						Indent:      indent,
						MarkerWidth: digits + 2,
						Start:       startNum,
						Body:        rest[len(sep):],
					}, true
				}
			}
			if rest == "." || rest == ")" {
				return ListMarker{
					Kind:        model.BlockNumbered,
					Indent:      indent,
					MarkerWidth: digits + 2,
					Start:       startNum,
					Body:        "",
				}, true
			}
		}
	}
	return ListMarker{}, false
}

// FenceAnyIndent recognizes the editor's fenced blocks, including math.
func FenceAnyIndent(line string) (indentCols, indentBytes int, marker byte, width int, info string, ok bool) {
	cols, body := LeadingColumns(line)
	m, w, inf, ok := FenceBody(body)
	if !ok {
		return 0, 0, 0, 0, "", false
	}
	return cols, len(line) - len(body), m, w, inf, true
}

func ClosesFenceAnyIndent(line string, marker byte, width int) bool {
	_, body := LeadingColumns(line)
	return ClosesFenceBody(body, marker, width)
}

func ParseAlertTag(line string) (model.CalloutKind, bool) {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "[!") || !strings.HasSuffix(s, "]") {
		return "", false
	}
	tag := strings.ToUpper(strings.TrimSpace(s[2 : len(s)-1]))
	switch tag {
	case "NOTE":
		return model.CalloutNote, true
	case "TIP":
		return model.CalloutTip, true
	case "IMPORTANT":
		return model.CalloutImportant, true
	case "WARNING":
		return model.CalloutWarning, true
	case "CAUTION":
		return model.CalloutCaution, true
	}
	return "", false
}

func IsThematicBreak(line string) bool {
	body := strings.TrimLeft(line, " ")
	if len(line)-len(body) > 3 {
		return false
	}
	if IsHTMLHR(body) {
		return true
	}
	var ch byte
	count := 0
	for i := 0; i < len(body); i++ {
		b := body[i]
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			continue
		}
		if b != '-' && b != '*' && b != '_' {
			return false
		}
		if ch == 0 {
			ch = b
		} else if ch != b {
			return false
		}
		count++
	}
	return count >= 3
}

func IsHTMLHR(body string) bool {
	b := strings.TrimSpace(body)
	return strings.EqualFold(b, "<hr>") || strings.EqualFold(b, "<hr/>") || strings.EqualFold(b, "<hr />")
}
