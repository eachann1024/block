package ai

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// ExternalTarget is local only. No path, editor pointer or unselected text
// is included in the tool schema or the snapshot sent to the model.
type ExternalTarget struct {
	Path, Full, Selection, SelectedText string
	Instance                            any
	Rich                                *EditorSelection
}

type ExternalChange struct {
	Name, Before, After, Label string
	Undo                       func() error
}

type externalEditor interface {
	ApplyExternalChange(ExternalTarget, string, string, string) (ExternalChange, error)
}

type externalReview struct {
	ExternalChange
	conv    uint64
	lines   []model.DiffLine
	warning string
	page    int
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
		if change.Undo != nil {
			c.mu.Lock()
			c.externalReviews = append(c.externalReviews, &externalReview{ExternalChange: change, conv: scope.externalConv})
			if len(c.externalReviews) > 8 {
				c.externalReviews[0] = nil
				c.externalReviews = c.externalReviews[1:]
			}
			c.mu.Unlock()
			c.requestRedraw()
		}
		done <- marshalJSON(map[string]any{"ok": true, "action": action, "name": change.Name, "status": change.Label, "bytes": len(change.After)})
	})
	select {
	case result := <-done:
		return result
	case <-ctx.Done():
		return fail(ctx.Err())
	}
}

func (c *Controller) lastExternalReviewLocked() *externalReview {
	for i := len(c.externalReviews) - 1; i >= 0; i-- {
		if r := c.externalReviews[i]; r.conv == c.currentID {
			return r
		}
	}
	return nil
}

func (c *Controller) renderExternalReview(u *ui.Context, pal theme.Palette, r *externalReview) {
	if r.lines == nil {
		r.lines = []model.DiffLine{}
		for _, line := range files.DiffLines(r.Before, r.After) {
			if line.Kind != model.DiffEqual {
				// Wrap very long single-line changes into bounded UTF-8 chunks.
				for len(line.Text) > 2048 {
					n := 2048
					for !utf8.RuneStart(line.Text[n]) {
						n--
					}
					part := line
					part.Text, line.Text = line.Text[:n], line.Text[n:]
					r.lines = append(r.lines, part)
				}
				r.lines = append(r.lines, line)
			}
		}
	}
	ui.Row(u).FillWidth().AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
		bui.FadeText(u, r.Label+" "+r.Name).FontSize(theme.FontSmall).TextColor(pal.Text)
		keep, undo := bui.InlineConfirm(u, bui.InlineConfirmOptions{ID: "external-change", ConfirmLabel: theme.Tr("保留", "Keep"), CancelLabel: theme.Tr("撤回", "Revert")})
		if undo {
			if err := r.Undo(); err != nil {
				r.warning = err.Error()
				return
			}
		}
		if keep || undo {
			c.mu.Lock()
			for i, item := range c.externalReviews {
				if item == r {
					c.externalReviews = slices.Delete(c.externalReviews, i, i+1)
					break
				}
			}
			c.mu.Unlock()
			c.requestRedraw()
		}
	})
	if r.warning != "" {
		ui.Text(u, r.warning).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
	}
	if len(r.lines) > 0 {
		const pageSize = 32
		pages := (len(r.lines) + pageSize - 1) / pageSize
		if pages > 1 {
			ui.Row(u).FillWidth().AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
				if bui.IconButton(u, icons.ChevronLeft, bui.IconButtonOptions{ID: "external-prev", Label: theme.Tr("上一页差异", "Previous changes"), Variant: bui.IconPlain}).Clicked() {
					r.page = max(0, r.page-1)
				}
				ui.Text(u, fmt.Sprintf("%d / %d", r.page+1, pages)).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
				if bui.IconButton(u, icons.ChevronRight, bui.IconButtonOptions{ID: "external-next", Label: theme.Tr("下一页差异", "Next changes"), Variant: bui.IconPlain}).Clicked() {
					r.page = min(pages-1, r.page+1)
				}
			})
		}
		start := r.page * pageSize
		bui.Scroll(u.Key(fmt.Sprintf("external-changes-%d", r.page))).Column().FillWidth().MaxHeight(5 * theme.LineSmall).Children(func() {
			for _, line := range r.lines[start:min(len(r.lines), start+pageSize)] {
				prefix, color := "+ ", pal.Accent
				if line.Kind == model.DiffDelete {
					prefix, color = "− ", pal.TextSecondary
				}
				ui.Text(u, prefix+line.Text).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(color)
			}
		})
	}
}
