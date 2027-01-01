package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// PasteImportKind identifies whether pasted user input parsed into a set of
// plugin files or a direct manual install source (path / archive / URL / repo).
type PasteImportKind int

const (
	PasteKindFiles PasteImportKind = iota
	PasteKindSource
)

// PasteImportResult holds the deterministic parse result of user-pasted AI
// output or a manual plugin source string.
type PasteImportResult struct {
	Kind     PasteImportKind
	Level    int // 1=FILE delimiters, 2=fenced blocks, 3=single JS, 4=source/path/URL
	Source   string
	PluginID string
	Files    map[string][]byte
	Manifest *Manifest
}

var (
	// Level 1: === FILE: relative/path === (tolerates optional markdown heading/bold/backticks).
	pasteFileHeaderRe = regexp.MustCompile(`(?i)^\s*(?:#{1,6}\s*|[-*>]+\s*)?(?:\*\*|__)?` + "`?" + `={2,}\s*FILE\s*:\s*(.+?)\s*={2,}` + "`?" + `(?:\*\*|__)?\s*$`)
	// Level 2: fenced code blocks ``` or ~~~.
	pasteFenceOpenRe = regexp.MustCompile("^\\s*(`{3,}|~{3,})([^`\\n]*)$")
	// Filename hint inside fence info string or preceding heading/label line.
	pasteHintFileRe = regexp.MustCompile(`(?i)(?:^|[\s:：(\[【"'` + "`" + `*_])([a-z0-9._-]+(?:/[a-z0-9._-]+)*\.(?:json|js|mjs|cjs|ts|html|htm|css|svg|txt|md|wasm|png|jpg|jpeg|webp|gif|xml|yaml|yml))(?:$|[\s)\]】"'` + "`" + `*_ ,;，。:])`)
	// Level 3: /* @block-plugin { ... } */ header block comment.
	pasteBlockPluginMetaRe = regexp.MustCompile(`(?s)/\*\s*@block-plugin\b(.*?)\*/`)
	// Trailing comma before } or ] in AI-generated JSON.
	pasteTrailingCommaRe = regexp.MustCompile(`,(\s*[}\]])`)
	// Windows drive prefix detection (e.g. C:\ or C:/).
	pasteWinDriveRe = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
)

// ParsePastedPlugin runs the 4-level deterministic parser on pasted text:
//  1. === FILE: relative/path === multi-file delimiter blocks
//  2. Markdown fenced code blocks with filename hints or content heuristics
//  3. Single-file JS with /* @block-plugin { ... } */ metadata (or plain JS)
//  4. Single-line local path / .zip / .tar.gz / owner/repo / HTTPS URL
func ParsePastedPlugin(raw string) (*PasteImportResult, error) {
	text := normalizePastedText(raw)
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("粘贴内容为空，请先粘贴 AI 生成的插件代码或本地路径")
	}

	// Level 4 fast check: single-line path / archive / repo / URL without code blocks.
	if src, ok := tryParsePasteSource(text); ok {
		return &PasteImportResult{
			Kind:   PasteKindSource,
			Level:  4,
			Source: src,
		}, nil
	}

	// Level 1: === FILE: path === blocks.
	if filesMap, matched, err := parseLevel1FileBlocks(text); matched {
		if err != nil {
			return nil, err
		}
		return finalizePastedFiles(1, filesMap)
	}

	// Level 2: Markdown fenced code blocks.
	if filesMap, matched, err := parseLevel2FencedBlocks(text); matched {
		if err != nil {
			return nil, err
		}
		return finalizePastedFiles(2, filesMap)
	}

	// Level 3: Single-file JS (raw or fenced without filename).
	if filesMap, matched, err := parseLevel3SingleJS(text); matched {
		if err != nil {
			return nil, err
		}
		return finalizePastedFiles(3, filesMap)
	}

	return nil, errors.New("未能从粘贴内容中识别到插件文件。请确认包含 === FILE: manifest.json ===、带文件名的 Markdown 代码块、单文件 JS，或本地 .zip / 目录路径")
}

func normalizePastedText(raw string) string {
	s := strings.TrimPrefix(raw, "\xef\xbb\xbf")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// SanitizePastedFilePath normalizes Windows slashes and rejects any path
// traversal, absolute path, drive letter, control character, or reserved file.
func SanitizePastedFilePath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "`\"'")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("文件路径不能为空")
	}
	if strings.ContainsAny(s, "\x00\r\n:") {
		return "", fmt.Errorf("非法文件路径 %q（不允许包含冒号、盘符或控制字符）", raw)
	}
	s = strings.ReplaceAll(s, "\\", "/")
	if strings.HasPrefix(s, "/") {
		return "", fmt.Errorf("不允许绝对路径 %q，请使用插件目录内的相对路径", raw)
	}
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	if s == "" || s == "." || s == ".." {
		return "", fmt.Errorf("非法文件路径 %q", raw)
	}
	segments := strings.Split(s, "/")
	if len(segments) > 16 {
		return "", fmt.Errorf("文件路径层级过深：%q", raw)
	}
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("非法路径段 %q（禁止使用 .. 或空目录段）", raw)
		}
		if strings.ContainsAny(seg, "<>|?*\"") {
			return "", fmt.Errorf("文件名包含非法字符：%q", raw)
		}
	}
	clean := path.Clean(s)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("文件路径越界：%q", raw)
	}
	if clean == installSourceFile || clean == localTrackFile || strings.HasPrefix(clean, ".git/") || clean == ".git" {
		return "", fmt.Errorf("不允许写入保留路径：%q", clean)
	}
	if len(clean) > 256 {
		return "", fmt.Errorf("文件路径过长：%q", raw)
	}
	return clean, nil
}

func tryParsePasteSource(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.Contains(trimmed, "\n") {
		return "", false
	}
	cleaned := CleanManualSourceSpec(trimmed)
	if cleaned == "" {
		return "", false
	}
	if strings.HasPrefix(cleaned, "https://") || strings.HasPrefix(cleaned, "http://") ||
		strings.HasPrefix(cleaned, "builtin://") || strings.HasPrefix(cleaned, "github:") {
		return cleaned, true
	}
	if validRepoSlug(cleaned) {
		return cleaned, true
	}
	if info, err := os.Stat(cleaned); err == nil && (info.IsDir() || info.Mode().IsRegular()) {
		return cleaned, true
	}
	lower := strings.ToLower(cleaned)
	if strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		return cleaned, true
	}
	if pasteWinDriveRe.MatchString(cleaned) || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "~/") {
		if !strings.Contains(cleaned, "/*") && !strings.Contains(cleaned, "=>") && !strings.HasPrefix(cleaned, "//") {
			return cleaned, true
		}
	}
	return "", false
}

func parseLevel1FileBlocks(text string) (map[string][]byte, bool, error) {
	lines := strings.Split(text, "\n")
	type section struct {
		rawPath string
		lines   []string
	}
	var sections []section
	var current *section

	for _, line := range lines {
		if m := pasteFileHeaderRe.FindStringSubmatch(line); m != nil {
			if current != nil {
				sections = append(sections, *current)
			}
			current = &section{rawPath: strings.TrimSpace(m[1])}
			continue
		}
		if current != nil {
			current.lines = append(current.lines, line)
		}
	}
	if current != nil {
		sections = append(sections, *current)
	}
	if len(sections) == 0 {
		return nil, false, nil
	}

	filesMap := make(map[string][]byte, len(sections))
	for i, sec := range sections {
		cleanPath, err := SanitizePastedFilePath(sec.rawPath)
		if err != nil {
			return nil, true, err
		}
		bodyLines := sec.lines
		hadFence := false
		// Trim trailing explanatory prose after the final file's closing fence.
		if i == len(sections)-1 {
			bodyLines, hadFence = trimTrailingProseAfterFence(bodyLines)
		}
		content := unwrapSingleMarkdownFence(strings.Join(bodyLines, "\n"))
		if i == len(sections)-1 && !hadFence {
			content = trimTrailingStepProse(content, cleanPath)
		}
		content = strings.TrimLeft(content, "\n")
		content = strings.TrimRight(content, " \t\n") + "\n"
		if strings.TrimSpace(content) == "" {
			return nil, true, fmt.Errorf("文件 %s 内容为空", cleanPath)
		}
		filesMap[cleanPath] = []byte(content)
	}
	return filesMap, true, nil
}

func trimTrailingProseAfterFence(lines []string) ([]string, bool) {
	firstNonEmpty := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) != "" {
			firstNonEmpty = i
			break
		}
	}
	if firstNonEmpty < 0 {
		return lines, false
	}
	m := pasteFenceOpenRe.FindStringSubmatch(lines[firstNonEmpty])
	if m == nil {
		return lines, false
	}
	fenceChar := m[1][0]
	fenceLen := len(m[1])
	for i := firstNonEmpty + 1; i < len(lines); i++ {
		if isClosingFence(lines[i], fenceChar, fenceLen) {
			return lines[firstNonEmpty : i+1], true
		}
	}
	return lines, false
}

var (
	pasteCircledStepRe   = regexp.MustCompile(`^[①②③④⑤⑥⑦⑧⑨⑩]`)
	pasteNumberedStepRe  = regexp.MustCompile(`^(?:\(\s*1\s*\)|（\s*1\s*）|1[\.、\)）]\s*)`)
	pasteStepHeadingRe   = regexp.MustCompile(`(?i)^(?:使用方式|使用方法|使用说明|安装步骤|安装方式|安装与使用|三步安装|操作步骤|安装说明|how to use|installation|install steps|usage|steps|next steps)\s*[:：]?$`)
	pasteMarkdownRuleRe  = regexp.MustCompile(`^(?:-{3,}|\*{3,}|_{3,})$`)
	pasteStepKeywordHint = []string{
		"复制", "粘贴", "安装", "应用商店", "打开", "使用",
		"copy", "paste", "install", "app store", "how to use",
	}
)

// trimTrailingStepProse strips trailing human-readable installation/usage steps
// (such as "① 复制回复 ② 粘贴安装 ③ 使用方式" or "(1) Copy reply...") appended
// after the final top-level code closing line when an AI replies without code fences.
func trimTrailingStepProse(content, filePath string) string {
	ext := strings.ToLower(path.Ext(filePath))
	if ext == ".json" {
		if trimmed, ok := trimTrailingAfterTopLevelJSON(content); ok {
			return trimmed
		}
	}

	lines := strings.Split(content, "\n")
	// Scan from the last top-level code closing line downward so multi-line string
	// literals inside the code body are never truncated.
	for i := len(lines) - 1; i >= 0; i-- {
		if !isTopLevelCodeCloseLine(lines[i], ext) {
			continue
		}
		j := i + 1
		for j < len(lines) {
			t := strings.TrimSpace(lines[j])
			if t == "" || pasteMarkdownRuleRe.MatchString(t) {
				j++
				continue
			}
			break
		}
		if j >= len(lines) {
			return content
		}
		tailBlock := strings.Join(lines[j:], "\n")
		if isTrailingStepProseStart(lines[j], tailBlock) {
			return strings.Join(lines[:i+1], "\n")
		}
		return content
	}
	return content
}

func isTopLevelCodeCloseLine(line, ext string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	// Require zero leading indentation (or HTML closing tags) so inner statements aren't mistaken for EOF.
	indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
	switch ext {
	case ".html", ".htm":
		lower := strings.ToLower(trimmed)
		return strings.HasSuffix(lower, "</html>") ||
			strings.HasSuffix(lower, "</body>") ||
			strings.HasSuffix(lower, "</script>")
	case ".json":
		return !indented && (trimmed == "}" || trimmed == "]")
	case ".css":
		return !indented && (strings.HasSuffix(trimmed, "}") || strings.HasSuffix(trimmed, "*/"))
	default: // .js, .mjs, .cjs, .ts
		if indented {
			return false
		}
		return strings.HasSuffix(trimmed, "});") ||
			strings.HasSuffix(trimmed, "})") ||
			trimmed == "}" ||
			strings.HasSuffix(trimmed, "};") ||
			strings.HasSuffix(trimmed, ");") ||
			strings.HasSuffix(trimmed, "*/")
	}
}

func isTrailingStepProseStart(firstLine, tailBlock string) bool {
	s := strings.TrimSpace(firstLine)
	// Strip optional markdown heading, quote, bullet, or bold wrappers.
	s = strings.TrimLeft(s, "#>*- ")
	s = strings.Trim(s, "*_` ")
	if s == "" {
		return false
	}
	if pasteCircledStepRe.MatchString(s) {
		return true
	}
	if pasteStepHeadingRe.MatchString(s) {
		return true
	}
	if pasteNumberedStepRe.MatchString(s) {
		lowerTail := strings.ToLower(tailBlock)
		for _, kw := range pasteStepKeywordHint {
			if strings.Contains(lowerTail, kw) {
				return true
			}
		}
	}
	return false
}

func trimTrailingAfterTopLevelJSON(content string) (string, bool) {
	start := strings.IndexByte(content, '{')
	if start < 0 {
		return "", false
	}
	depth := 0
	inStr := false
	escaped := false
	for i := start; i < len(content); i++ {
		c := content[i]
		if inStr {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				rest := strings.TrimSpace(content[i+1:])
				if rest == "" {
					return "", false
				}
				firstLine := rest
				if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
					firstLine = rest[:nl]
				}
				if pasteMarkdownRuleRe.MatchString(strings.TrimSpace(firstLine)) {
					lines := strings.Split(rest, "\n")
					for _, ln := range lines[1:] {
						if strings.TrimSpace(ln) != "" {
							firstLine = ln
							break
						}
					}
				}
				if isTrailingStepProseStart(firstLine, rest) {
					return content[:i+1], true
				}
				return "", false
			}
		}
	}
	return "", false
}

func unwrapSingleMarkdownFence(body string) string {
	lines := strings.Split(body, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := len(lines) - 1
	for end >= start && strings.TrimSpace(lines[end]) == "" {
		end--
	}
	if start >= end {
		return body
	}
	m := pasteFenceOpenRe.FindStringSubmatch(lines[start])
	if m == nil {
		return body
	}
	fenceChar := m[1][0]
	fenceLen := len(m[1])
	if !isClosingFence(lines[end], fenceChar, fenceLen) {
		return body
	}
	// Make sure there is no inner closing fence before end.
	for i := start + 1; i < end; i++ {
		if isClosingFence(lines[i], fenceChar, fenceLen) {
			return body
		}
	}
	return strings.Join(lines[start+1:end], "\n")
}

func isClosingFence(line string, ch byte, minLen int) bool {
	t := strings.TrimSpace(line)
	if len(t) < minLen {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != ch {
			return false
		}
	}
	return true
}

type pastedFencedBlock struct {
	lang        string
	info        string
	hintLine    string
	body        string
	rawPathHint string
}

func extractFencedBlocks(text string) []pastedFencedBlock {
	lines := strings.Split(text, "\n")
	var blocks []pastedFencedBlock
	var prevNonEmpty []string

	i := 0
	for i < len(lines) {
		line := lines[i]
		m := pasteFenceOpenRe.FindStringSubmatch(line)
		if m != nil {
			fenceChar := m[1][0]
			fenceLen := len(m[1])
			info := strings.TrimSpace(m[2])
			lang := ""
			if fields := strings.Fields(info); len(fields) > 0 {
				lang = strings.ToLower(strings.SplitN(fields[0], ":", 2)[0])
			}
			var bodyLines []string
			i++
			for i < len(lines) {
				if isClosingFence(lines[i], fenceChar, fenceLen) {
					i++
					break
				}
				bodyLines = append(bodyLines, lines[i])
				i++
			}
			hintLine := ""
			if len(prevNonEmpty) > 0 {
				hintLine = prevNonEmpty[len(prevNonEmpty)-1]
			}
			rawPath := extractFilenameFromFenceInfo(info)
			if rawPath == "" {
				for k := len(prevNonEmpty) - 1; k >= 0 && k >= len(prevNonEmpty)-2; k-- {
					if candidate := extractFilenameFromLine(prevNonEmpty[k]); candidate != "" {
						rawPath = candidate
						break
					}
				}
			}
			blocks = append(blocks, pastedFencedBlock{
				lang:        lang,
				info:        info,
				hintLine:    hintLine,
				body:        strings.Join(bodyLines, "\n"),
				rawPathHint: rawPath,
			})
			prevNonEmpty = nil
			continue
		}
		if strings.TrimSpace(line) != "" {
			prevNonEmpty = append(prevNonEmpty, line)
			if len(prevNonEmpty) > 3 {
				prevNonEmpty = prevNonEmpty[len(prevNonEmpty)-3:]
			}
		}
		i++
	}
	return blocks
}

func extractFilenameFromFenceInfo(info string) string {
	info = strings.TrimSpace(info)
	if info == "" {
		return ""
	}
	// Handle formats like "js:main.js", "json title=manifest.json", "html web/viewer.html".
	for _, tok := range strings.Fields(info) {
		cand := tok
		if idx := strings.IndexAny(cand, ":="); idx >= 0 {
			cand = cand[idx+1:]
		}
		cand = strings.Trim(cand, "\"'`()[]{}")
		if m := pasteHintFileRe.FindStringSubmatch(" " + cand + " "); m != nil {
			return m[1]
		}
	}
	return ""
}

func extractFilenameFromLine(line string) string {
	s := strings.TrimSpace(line)
	if s == "" || len(s) > 200 {
		return ""
	}
	// Strip markdown heading / list / bold markers.
	s = strings.TrimLeft(s, "#>*-0123456789. ")
	s = strings.TrimRight(s, "*_:`\"' ")
	s = strings.ReplaceAll(s, "\\", "/")
	if m := pasteHintFileRe.FindStringSubmatch(" " + s + " "); m != nil {
		return m[1]
	}
	return ""
}

func parseLevel2FencedBlocks(text string) (map[string][]byte, bool, error) {
	blocks := extractFencedBlocks(text)
	if len(blocks) == 0 {
		return nil, false, nil
	}

	filesMap := make(map[string][]byte, len(blocks))
	var unnamedHTML []string
	var unnamedJS []string
	hasNamed := false

	for _, blk := range blocks {
		body := strings.TrimSpace(blk.body)
		if body == "" {
			continue
		}
		targetPath := blk.rawPathHint
		if targetPath != "" {
			hasNamed = true
		} else {
			switch {
			case looksLikeManifestJSON(body):
				targetPath = "manifest.json"
			case looksLikeBlockPluginJS(blk.lang, body):
				unnamedJS = append(unnamedJS, blk.body)
				continue
			case blk.lang == "html" || blk.lang == "htm" || looksLikeHTMLDoc(body):
				unnamedHTML = append(unnamedHTML, blk.body)
				continue
			default:
				continue
			}
		}
		cleanPath, err := SanitizePastedFilePath(targetPath)
		if err != nil {
			return nil, true, err
		}
		filesMap[cleanPath] = []byte(strings.TrimRight(blk.body, " \t\n") + "\n")
	}

	// Attach unnamed JS as main.js if not already provided.
	if _, exists := filesMap["main.js"]; !exists && len(unnamedJS) > 0 {
		filesMap["main.js"] = []byte(strings.TrimRight(unnamedJS[0], " \t\n") + "\n")
	}
	// Attach unnamed HTML to the path referenced by manifest.json, or web/viewer.html.
	if len(unnamedHTML) > 0 {
		htmlPath := inferHTMLPathFromManifest(filesMap["manifest.json"])
		if htmlPath == "" {
			htmlPath = "web/viewer.html"
		}
		if _, exists := filesMap[htmlPath]; !exists {
			filesMap[htmlPath] = []byte(strings.TrimRight(unnamedHTML[0], " \t\n") + "\n")
		}
	}

	if len(filesMap) == 0 {
		return nil, false, nil
	}
	// If only a single unnamed JS block was found without manifest.json, let Level 3
	// extract /* @block-plugin */ metadata cleanly.
	if !hasNamed && len(filesMap) == 1 && filesMap["main.js"] != nil {
		return nil, false, nil
	}
	return filesMap, true, nil
}

func parseLevel3SingleJS(text string) (map[string][]byte, bool, error) {
	code := strings.TrimSpace(text)
	fromFence := false
	if blocks := extractFencedBlocks(text); len(blocks) > 0 {
		// Pick the first JS-looking fenced block.
		for _, blk := range blocks {
			if looksLikeBlockPluginJS(blk.lang, blk.body) || pasteBlockPluginMetaRe.MatchString(blk.body) {
				code = strings.TrimSpace(blk.body)
				fromFence = true
				break
			}
		}
	}
	if code == "" {
		return nil, false, nil
	}
	if !fromFence {
		code = strings.TrimSpace(trimTrailingStepProse(code, "main.js"))
	}
	hasMeta := pasteBlockPluginMetaRe.MatchString(code)
	if !hasMeta && !looksLikeBlockPluginJS("js", code) {
		return nil, false, nil
	}
	filesMap := map[string][]byte{
		"main.js": []byte(strings.TrimRight(code, " \t\n") + "\n"),
	}
	return filesMap, true, nil
}

func looksLikeManifestJSON(body string) bool {
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") {
		return false
	}
	clean := stripJSONTrailingCommas(trimmed)
	var obj map[string]any
	if err := json.Unmarshal([]byte(clean), &obj); err != nil {
		return false
	}
	if obj["app"] == TargetApp {
		return true
	}
	_, hasID := obj["id"]
	_, hasEntry := obj["entry"]
	_, hasContrib := obj["contributes"]
	_, hasPerms := obj["permissions"]
	_, hasSurfaces := obj["surfaces"]
	return hasID && (hasEntry || hasContrib || hasPerms || hasSurfaces)
}

func looksLikeBlockPluginJS(lang, body string) bool {
	if pasteBlockPluginMetaRe.MatchString(body) {
		return true
	}
	if strings.Contains(body, "/runtime/block-sdk.js") || strings.Contains(body, "block-sdk.js") {
		return true
	}
	if strings.Contains(body, "serve(") && (strings.Contains(body, "plugin.render") || strings.Contains(body, "plugin.initialize") || strings.Contains(body, "plugin.action")) {
		return true
	}
	if (lang == "js" || lang == "javascript" || lang == "mjs") &&
		(strings.Contains(body, "serve(") || strings.Contains(body, "callHost(")) {
		return true
	}
	return false
}

func looksLikeHTMLDoc(body string) bool {
	lower := strings.ToLower(strings.TrimSpace(body))
	return strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html")
}

func inferHTMLPathFromManifest(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	clean := stripJSONTrailingCommas(string(raw))
	var m struct {
		Contributes *struct {
			FileViewers []struct {
				Entry string `json:"entry"`
			} `json:"file_viewers"`
			InlineViews []InlineViewContrib `json:"inline_views"`
			Stages      []struct {
				Entry string `json:"entry"`
			} `json:"stages"`
		} `json:"contributes"`
	}
	if err := json.Unmarshal([]byte(clean), &m); err != nil || m.Contributes == nil {
		return ""
	}
	for _, fv := range m.Contributes.FileViewers {
		if p, err := SanitizePastedFilePath(fv.Entry); err == nil {
			return p
		}
	}
	for _, v := range m.Contributes.InlineViews {
		if p, err := SanitizePastedFilePath(v.Entry); err == nil {
			return p
		}
	}
	for _, st := range m.Contributes.Stages {
		if p, err := SanitizePastedFilePath(st.Entry); err == nil {
			return p
		}
	}
	return ""
}

func stripJSONTrailingCommas(s string) string {
	return pasteTrailingCommaRe.ReplaceAllString(s, "$1")
}

func finalizePastedFiles(level int, filesMap map[string][]byte) (*PasteImportResult, error) {
	if len(filesMap) == 0 {
		return nil, errors.New("未提取到任何插件文件")
	}

	var manifestRaw []byte
	if raw, ok := filesMap["manifest.json"]; ok {
		manifestRaw = raw
	} else if jsRaw, ok := filesMap["main.js"]; ok {
		if m := pasteBlockPluginMetaRe.FindSubmatch(jsRaw); m != nil {
			metaStr := strings.TrimSpace(string(m[1]))
			if start := strings.IndexByte(metaStr, '{'); start >= 0 {
				if end := strings.LastIndexByte(metaStr, '}'); end > start {
					manifestRaw = []byte(metaStr[start : end+1])
				}
			}
		}
	}

	manifestObj := map[string]any{}
	if len(manifestRaw) > 0 {
		cleaned := stripJSONTrailingCommas(strings.TrimSpace(string(manifestRaw)))
		if err := json.Unmarshal([]byte(cleaned), &manifestObj); err != nil {
			return nil, fmt.Errorf("manifest.json JSON 语法无效：%v（请检查是否有多余注释或逗号）", err)
		}
	}

	normManifest, normBytes, err := normalizePastedManifest(manifestObj, filesMap)
	if err != nil {
		return nil, err
	}
	filesMap["manifest.json"] = normBytes

	return &PasteImportResult{
		Kind:     PasteKindFiles,
		Level:    level,
		PluginID: normManifest.ID,
		Files:    filesMap,
		Manifest: normManifest,
	}, nil
}

func normalizePastedManifest(obj map[string]any, filesMap map[string][]byte) (*Manifest, []byte, error) {
	if obj == nil {
		obj = map[string]any{}
	}
	if _, hasName := obj["name"]; !hasName {
		if title, ok := obj["title"]; ok {
			obj["name"] = title
		}
	}
	if _, hasSummary := obj["summary"]; !hasSummary {
		if desc, ok := obj["description"]; ok {
			obj["summary"] = desc
		}
	}
	allowedTopKeys := map[string]bool{
		"app":                true,
		"schema_version":     true,
		"id":                 true,
		"category":           true,
		"name":               true,
		"version":            true,
		"beta":               true,
		"author":             true,
		"repo":               true,
		"summary":            true,
		"entry":              true,
		"permissions":        true,
		"permission_reasons": true,
		"network_domains":    true,
		"exec_allowlist":     true,
		"surfaces":           true,
		"icon":               true,
		"contributes":        true,
	}
	for k := range obj {
		if !allowedTopKeys[k] {
			delete(obj, k)
		}
	}
	obj["app"] = TargetApp
	obj["schema_version"] = CurrentSchemaVersion

	// Normalize localized string fields (allow plain string or partial {zh/en}).
	nameZh, nameEn := normalizePastedLocalizedField(obj["name"], "本地插件", "Local Plugin")
	idRaw, _ := obj["id"].(string)
	pluginID := sanitizePluginIDSlug(idRaw)
	if pluginID == "" {
		pluginID = sanitizePluginIDSlug(nameEn)
	}
	if pluginID == "" {
		pluginID = "ai-plugin"
	}
	obj["id"] = pluginID

	if _, hasName := obj["name"]; !hasName {
		nameZh, nameEn = pluginID, pluginID
	}
	obj["name"] = map[string]string{"zh": nameZh, "en": nameEn}

	sumZh, sumEn := normalizePastedLocalizedField(obj["summary"], "通过粘贴代码安装的本地插件", "Local plugin installed from pasted code")
	obj["summary"] = map[string]string{"zh": sumZh, "en": sumEn}

	ver, _ := obj["version"].(string)
	ver = strings.TrimPrefix(strings.TrimSpace(ver), "v")
	if !semverRe.MatchString(ver) {
		ver = "0.1.0"
	}
	obj["version"] = ver

	author, _ := obj["author"].(string)
	if strings.TrimSpace(author) == "" {
		obj["author"] = "Local"
	}

	if !hasValidDuoIconObject(obj["icon"]) {
		obj["icon"] = AppStoreIconSpec()
	}

	// Normalize entry paths (convert Windows backslashes) and auto-wire main.js.
	hasJSFile := filesMap["main.js"] != nil
	if entryStr, ok := obj["entry"].(string); ok && strings.TrimSpace(entryStr) != "" {
		if clean, err := SanitizePastedFilePath(entryStr); err == nil {
			if strings.HasSuffix(strings.ToLower(clean), ".wasm") {
				obj["entry"] = map[string]any{"wasm": clean}
			} else {
				obj["entry"] = map[string]any{"js": clean}
			}
		}
	}
	entryMap, _ := obj["entry"].(map[string]any)
	if entryMap != nil {
		if jsPath, ok := entryMap["js"].(string); ok && strings.TrimSpace(jsPath) != "" {
			if clean, err := SanitizePastedFilePath(jsPath); err == nil {
				entryMap["js"] = clean
			}
		}
		if wasmPath, ok := entryMap["wasm"].(string); ok && strings.TrimSpace(wasmPath) != "" {
			if clean, err := SanitizePastedFilePath(wasmPath); err == nil {
				entryMap["wasm"] = clean
			}
		}
	}

	hasDeclarativeOnly := false
	if contrib, ok := obj["contributes"].(map[string]any); ok {
		normalizeContribPaths(contrib)
		if fv, ok := contrib["file_viewers"].([]any); ok && len(fv) > 0 && !hasJSFile {
			hasDeclarativeOnly = true
		}
		if langs, ok := contrib["languages"].([]any); ok && len(langs) > 0 && !hasJSFile {
			hasDeclarativeOnly = true
		}
	}

	if (entryMap == nil || (entryMap["js"] == nil && entryMap["wasm"] == nil)) && hasJSFile {
		obj["entry"] = map[string]any{"js": "main.js"}
		entryMap, _ = obj["entry"].(map[string]any)
	}

	// Default surface to settings_page for runtime JS plugins without surfaces/contributes.
	hasRuntimeEntry := entryMap != nil && (entryMap["js"] != nil || entryMap["wasm"] != nil)
	if hasRuntimeEntry && !hasDeclarativeOnly {
		if surfaces, ok := obj["surfaces"].([]any); !ok || len(surfaces) == 0 {
			if _, hasContrib := obj["contributes"]; !hasContrib {
				obj["surfaces"] = []string{string(SurfaceSettingsPage)}
			}
		}
	}

	rawBytes, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("编码 manifest.json 失败：%w", err)
	}
	rawBytes = append(rawBytes, '\n')

	m, _, err := ParseManifestLenient(rawBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("manifest.json 校验失败：%w", err)
	}
	return m, rawBytes, nil
}

func normalizePastedLocalizedField(v any, defaultZh, defaultEn string) (string, string) {
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s != "" {
			return s, s
		}
	case map[string]any:
		zh, _ := t["zh"].(string)
		en, _ := t["en"].(string)
		zh = strings.TrimSpace(zh)
		en = strings.TrimSpace(en)
		if zh == "" && en != "" {
			zh = en
		}
		if en == "" && zh != "" {
			en = zh
		}
		if zh != "" && en != "" {
			return zh, en
		}
	}
	return defaultZh, defaultEn
}

func hasValidDuoIconObject(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	vb, _ := m["view_box"].(string)
	sp, _ := m["stroke_paths"].([]any)
	return strings.TrimSpace(vb) != "" && len(sp) > 0
}

func normalizeContribPaths(contrib map[string]any) {
	for _, key := range []string{"file_viewers", "stages", "inline_views"} {
		list, ok := contrib[key].([]any)
		if !ok {
			continue
		}
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if ep, ok := m["entry"].(string); ok {
				if clean, err := SanitizePastedFilePath(ep); err == nil {
					m["entry"] = clean
				}
			}
			if title, exists := m["title"]; exists {
				zh, en := normalizePastedLocalizedField(title, "查看器", "Viewer")
				m["title"] = map[string]string{"zh": zh, "en": en}
			}
		}
	}
}

func sanitizePluginIDSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 48 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) < 2 {
		return ""
	}
	if !pluginIDRe.MatchString(out) {
		return ""
	}
	return out
}

// WritePastedPluginToDev writes parsed plugin files atomically into
// <BlockAppData>/apps-dev/<pluginID>, replacing any previous dev folder with
// the same ID, and validates the written directory before committing.
func (s *StoreManager) WritePastedPluginToDev(res *PasteImportResult) (string, error) {
	if s == nil {
		return "", errors.New("store manager unavailable")
	}
	if res == nil || res.Kind != PasteKindFiles || len(res.Files) == 0 {
		return "", errors.New("没有可写入的插件文件")
	}
	pluginID := strings.TrimSpace(res.PluginID)
	if !pluginIDRe.MatchString(pluginID) {
		return "", fmt.Errorf("非法的插件 ID：%q", pluginID)
	}
	devRoot := s.DevRoot()
	if err := os.MkdirAll(devRoot, 0o755); err != nil {
		return "", err
	}

	tmpDir, err := os.MkdirTemp(devRoot, ".pasting-*")
	if err != nil {
		return "", err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	root, err := os.OpenRoot(tmpDir)
	if err != nil {
		return "", err
	}
	keys := make([]string, 0, len(res.Files))
	for k := range res.Files {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var totalBytes int64
	for _, rel := range keys {
		clean, err := SanitizePastedFilePath(rel)
		if err != nil {
			_ = root.Close()
			return "", err
		}
		data := res.Files[rel]
		if int64(len(data)) > maxPackageFile {
			_ = root.Close()
			return "", fmt.Errorf("文件 %s 超出大小限制", clean)
		}
		totalBytes += int64(len(data))
		if totalBytes > maxPackageBytes {
			_ = root.Close()
			return "", errors.New("插件总大小超出限制")
		}
		localPath, err := filepath.Localize(clean)
		if err != nil {
			_ = root.Close()
			return "", fmt.Errorf("非法文件路径 %q：%w", clean, err)
		}
		if dir := filepath.Dir(localPath); dir != "." {
			if err := root.MkdirAll(dir, 0o755); err != nil {
				_ = root.Close()
				return "", err
			}
		}
		if err := writePackageFile(root, localPath, bytes.NewReader(data), int64(len(data)), 0o644); err != nil {
			_ = root.Close()
			return "", err
		}
	}
	if err := root.Close(); err != nil {
		return "", err
	}

	if _, err := validateCandidateDirWithOptions(tmpDir, nil, true); err != nil {
		return "", err
	}

	finalDir := filepath.Join(devRoot, pluginID)
	backupDir := ""
	if _, err := os.Lstat(finalDir); err == nil {
		backupDir = filepath.Join(devRoot, fmt.Sprintf(".pasting-old-%s-%d", pluginID, os.Getpid()))
		_ = os.RemoveAll(backupDir)
		if err := os.Rename(finalDir, backupDir); err != nil {
			return "", fmt.Errorf("无法替换已有开发目录 %s：%w", pluginID, err)
		}
	}
	if err := os.Rename(tmpDir, finalDir); err != nil {
		if backupDir != "" {
			_ = os.Rename(backupDir, finalDir)
		}
		return "", err
	}
	cleanup = false
	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
	return finalDir, nil
}
