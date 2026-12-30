package ai

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"block/internal/files"
	"block/internal/model"
	"block/internal/theme"
)

type directFileOp struct {
	name     string
	page     string
	absPath  string
	isCreate bool
	before   string
	after    string
	pending  *files.PendingNoteWrite
}

func executeDirectBatchPlan(ctx context.Context, host model.WorkspaceHost, scope notebookScope, root *os.Root, args map[string]any) (string, []model.SourceNote) {
	fail := func(message string) (string, []model.SourceNote) {
		return marshalJSON(map[string]any{"error": message}), nil
	}
	rawOps, _ := args["operations"].([]any)
	if len(rawOps) == 0 {
		return fail(theme.Tr("计划至少需一步操作", "Plan needs an action"))
	}

	workspaceRoot := scope.root
	if host != nil {
		if _, resolvedWS, err := resolveNotebook(host, scope.root); err == nil && resolvedWS != "" {
			workspaceRoot = resolvedWS
		}
	}

	var ops []directFileOp
	byPage := make(map[string]int)
	for _, raw := range rawOps {
		if ctx.Err() != nil {
			return fail(theme.Tr("本轮已结束", "Turn ended"))
		}
		item, ok := raw.(map[string]any)
		if !ok {
			return fail(theme.Tr("计划操作无效", "Invalid plan action"))
		}
		kind, _ := item["type"].(string)
		page, _ := item["pageId"].(string)
		if kind == "create" {
			page, _ = item["title"].(string)
			if strings.TrimSpace(page) == "" {
				page = theme.Tr("未命名", "Untitled")
			}
		} else {
			page = strings.TrimSpace(page)
			if page == "" {
				if scope.pageSwitched || scope.page == "" {
					return fail(missingPageIDError(scope))
				}
				page = scope.page
			}
		}
		name, err := noteFilename(page)
		if err != nil {
			return fail(err.Error())
		}
		page = displayPageID(name)
		absPath := filepath.Join(workspaceRoot, name)

		idx, found := byPage[name]
		if !found {
			// The host resolves aliases, so reject links before asking it to save.
			if _, err := inspectNote(root, name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fail(err.Error())
			}
			if host != nil {
				if err := host.FlushNoteForExternalWrite(absPath); err != nil {
					return fail(fmt.Sprintf("%s: %s", page, theme.Tr("编辑未保存，计划已中止", "Unsaved edits. Plan stopped.")))
				}
			}
			before, exists, err := snapshotNotebookNote(ctx, root, name)
			if err != nil || exists == (kind == "create") {
				return fail(theme.Tr("笔记不可用，请核对原文和目标是否存在", "Note unavailable. Check original and target existence."))
			}
			idx = len(ops)
			byPage[name] = idx
			ops = append(ops, directFileOp{
				name:     name,
				page:     page,
				absPath:  absPath,
				isCreate: !exists,
				before:   before,
				after:    before,
			})
		} else if kind == "create" {
			return fail(theme.Tr("笔记不可重复创建", "Cannot create a note twice"))
		}

		op := &ops[idx]
		expected, _ := item["expectedRevision"].(string)
		if (expected != "" || kind == "edit" && !op.isCreate) && expected != fmt.Sprintf("%x", sha256.Sum256([]byte(op.before))) {
			return fail(theme.Tr("重读并传最新 expectedRevision，局部用 search_replace", "Reread for latest expectedRevision. Use search_replace for local edits"))
		}
		switch kind {
		case "create", "edit":
			md, ok := item["markdown"].(string)
			if !ok {
				return fail(theme.Tr("缺少 Markdown", "Missing Markdown"))
			}
			op.after = md
		case "search_replace":
			oldText, _ := item["oldString"].(string)
			newText, ok := item["newString"].(string)
			if !ok || oldText == "" {
				return fail(theme.Tr("操作无法依序执行，请核对原文", "Cannot apply in order. Check original."))
			}
			matches := strings.Count(op.after, oldText)
			if matches == 0 {
				return fail(theme.Tr("操作无法依序执行，请核对原文", "Cannot apply in order. Check original."))
			}
			all, _ := item["replaceAll"].(bool)
			if !all && matches > 1 {
				return fail(fmt.Sprintf(
					theme.Tr("oldString 匹配 %d 处，请补上下文或设 replaceAll: true", "%d matches for oldString. Add context or set replaceAll: true"),
					matches,
				))
			}
			count := matches
			if !all {
				count = 1
			}
			op.after = strings.Replace(op.after, oldText, newText, count)
		default:
			return fail(theme.Tr("不支持此计划操作", "Unsupported plan action"))
		}
	}

	for _, op := range ops {
		if err := ValidateMarkdownPreflight(op.before, op.after); err != nil {
			return fail(err.Error())
		}
	}

	written := make([]*directFileOp, 0, len(ops))
	defer func() {
		if host != nil {
			for _, op := range written {
				host.NotifyExternalFileChanged(op.absPath)
			}
		}
	}()
	abort := func(message string) (string, []model.SourceNote) {
		for i := len(written) - 1; i >= 0; i-- {
			op := written[i]
			if err := op.pending.Rollback(); err != nil {
				message += fmt.Sprintf("\n%s: %s (%v)", op.page, theme.Tr("回滚不全，请检查文件", "Partial rollback. Check file"), err)
			}
		}
		return fail(message)
	}

	conflict := errors.New(theme.Tr("笔记已变，请重读", "Note changed. Reread"))
	for i := range ops {
		op := &ops[i]
		if ctx.Err() != nil {
			return abort(theme.Tr("本轮已结束", "Turn ended"))
		}
		expected := ""
		if !op.isCreate {
			expected = fmt.Sprintf("%x", sha256.Sum256([]byte(op.before)))
		}
		pending, err := files.WriteNoteForBatchAt(root, op.name, op.after, expected, conflict)
		// A publication can fail verification. Record it before any exit, but
		// never claim an identical file that another writer already supplied.
		if pending != nil {
			op.pending = pending
			written = append(written, op)
		}
		if err != nil {
			return abort(fmt.Sprintf("%s: %v", op.page, err))
		}
		saved, err := readNotebookNote(ctx, root, op.name)
		if ctx.Err() != nil {
			return abort(theme.Tr("本轮已结束", "Turn ended"))
		}
		if err != nil || saved != op.after {
			return abort(fmt.Sprintf("%s: %s", op.page, theme.Tr("写后核对失败，请重读", "Readback failed. Reread.")))
		}
		if pending != nil {
			if info, err := inspectNote(root, op.name); err != nil || !pending.Matches(info) {
				return abort(fmt.Sprintf("%s: %v", op.page, conflict))
			}
		}
	}

	if ctx.Err() != nil {
		return abort(theme.Tr("本轮已结束", "Turn ended"))
	}
	writtenFiles := make([]string, 0, len(written))
	sources := make([]model.SourceNote, 0, len(written))
	for _, op := range written {
		op.pending.Commit()
		writtenFiles = append(writtenFiles, op.page)
		sources = append(sources, model.SourceNote{Title: op.page, Path: op.absPath})
	}

	return marshalJSON(map[string]any{
		"status": "applied", "verified": true,
		"files": writtenFiles,
	}), sources
}
