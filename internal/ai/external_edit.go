package ai

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// ExternalTarget is local only. No path, editor pointer or unselected text
// is included in the tool schema or the snapshot sent to the model.
type ExternalTarget struct {
	Path, Full, Selection, SelectedText string
	Instance                            any
	Rich                                *EditorSelection
}

type ExternalWriteResult struct {
	Name, Label string
	Bytes       int
}

type externalEditor interface {
	ApplyExternalChange(ExternalTarget, string, string, string) (ExternalWriteResult, error)
}

func externalTool() any {
	str := func(desc string) any { return map[string]any{"type": "string", "description": desc} }
	return map[string]any{"type": "function", "function": map[string]any{
		"name": "editCurrentFile", "description": "Save changes to this turn's external editor text or selection immediately. For a new sibling file specify name and text. Delete moves the current file to Trash. Never use notebook tools for this file.",
		"parameters": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"action"}, "properties": map[string]any{
			"action":  map[string]any{"type": "string", "enum": []string{"replace", "append", "prepend", "write", "create", "delete"}},
			"name":    str("New filename including extension, only for create. No path."),
			"text":    str("Literal new text, including desired line breaks. Required except delete and replace. write replaces the entire supplied range."),
			"changes": map[string]any{"type": "array", "description": "For replace only. Exact unique matches, applied in order. Include all changes in one call.", "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"old", "new"}, "properties": map[string]any{"old": str("Unique literal substring"), "new": str("Replacement, empty to remove")}}},
		}}}}
}

func (s *externalSnapshot) editArgs(args map[string]any) (string, string, string, error) {
	invalid := errors.New("Invalid editCurrentFile action or arguments")
	action, _ := args["action"].(string)
	name, _ := args["name"].(string)
	text, hasText := args["text"].(string)
	switch action {
	case "create":
		if len(args) != 3 || !hasText || !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." || strings.ContainsAny(name, "/\\:\x00") {
			return "", "", "", invalid
		}
	case "delete":
		if len(args) != 1 || s.target == nil || s.target.Selection != "" {
			return "", "", "", errors.New("Delete requires the whole file, without a selection")
		}
	case "replace":
		edits, _ := args["changes"].([]any)
		if len(args) != 2 || len(edits) == 0 {
			return "", "", "", invalid
		}
		text = s.text
		for _, v := range edits {
			e, _ := v.(map[string]any)
			old, _ := e["old"].(string)
			next, ok := e["new"].(string)
			if len(e) != 2 || !ok || old == "" || strings.Index(text, old) < 0 || strings.Index(text, old) != strings.LastIndex(text, old) {
				return "", "", "", errors.New("Each old text must match exactly once; include surrounding context")
			}
			text = strings.Replace(text, old, next, 1)
		}
	case "append", "prepend", "write":
		if len(args) != 2 || !hasText {
			return "", "", "", invalid
		}
		if action == "append" {
			text = s.text + text
		}
		if action == "prepend" {
			text += s.text
		}
		if action == "write" && s.revision != "" && s.through.Load() != int64(len(s.text)) {
			return "", "", "", errors.New("Read every page before rewriting, or use replace for targeted edits")
		}
	default:
		return "", "", "", invalid
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", "", "", invalid
	}
	return action, name, text, nil
}

func (c *Controller) editExternal(ctx context.Context, scope notebookScope, args map[string]any) string {
	fail := func(err error) string { return marshalJSON(map[string]any{"error": err.Error()}) }
	host, ok := c.host.(externalEditor)
	s := scope.external
	if !ok || s == nil || s.target == nil {
		return fail(errors.New("No editable external file attached"))
	}
	action, name, text, err := s.editArgs(args)
	if err != nil {
		return fail(err)
	}
	done := make(chan string, 1)
	c.runAIMain(func() {
		if ctx.Err() != nil {
			done <- fail(ctx.Err())
			return
		}
		c.mu.RLock()
		active := c.currentID == scope.externalConv && c.external.mode == externalInclude && c.external.key == scope.externalKey
		c.mu.RUnlock()
		if !active {
			done <- fail(errors.New("External file or conversation changed. Send a new message."))
			return
		}
		change, err := host.ApplyExternalChange(*s.target, action, name, text)
		if err != nil {
			done <- fail(err)
			return
		}
		done <- marshalJSON(map[string]any{"ok": true, "action": action, "name": change.Name, "status": change.Label, "bytes": change.Bytes})
	})
	select {
	case result := <-done:
		return result
	case <-ctx.Done():
		return fail(ctx.Err())
	}
}
