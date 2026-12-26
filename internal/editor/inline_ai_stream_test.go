package editor

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"block/internal/markdown"
	"block/internal/model"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

func TestInlineStreamPacerWordAndCJKBoundaries(t *testing.T) {
	var p inlineAIStreamPacer
	full := "Hello **streaming** world! 这是 **极速流畅** 的 `inline` 效果，支持 [Block](https://block.app) 链接。"
	p.SetTarget(full)

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	steps := 0
	prev := ""
	for p.DisplayText() != full {
		steps++
		if time.Duration(steps)*inlineStreamFrameStep > 320*time.Millisecond {
			t.Fatalf("stream did not catch up within 320ms, got %q", p.DisplayText())
		}
		advanced, _, _ := p.Step(now)
		now = now.Add(inlineStreamFrameStep)
		got := p.DisplayText()
		if !utf8.ValidString(got) {
			t.Fatalf("frame %d produced invalid UTF-8: %q", steps, got)
		}
		if !strings.HasPrefix(full, got) {
			t.Fatalf("frame %d diverged from target prefix: %q", steps, got)
		}
		if advanced && len(got) <= len(prev) {
			t.Fatalf("frame %d reported advanced but did not grow: %q -> %q", steps, prev, got)
		}
		// Check complete words independently of the pacer’s word classifier.
		if got != full && len(got) > 0 {
			for _, word := range []string{"Hello", "streaming", "world", "inline", "Block"} {
				start := strings.Index(full, word)
				if len(got) > start && len(got) < start+len(word) {
					t.Fatalf("frame %d split %q: %q", steps, word, got)
				}
			}
			// Never flash raw URL inside [Block](https://block.app) when ')' is already in target.
			if strings.Contains(got, "](") && !strings.Contains(got, "](https://block.app)") {
				t.Fatalf("frame %d exposed raw partial URL: %q", steps, got)
			}
			// Never stop right after a single '*' of '**'.
			if strings.HasSuffix(got, "*") && !strings.HasSuffix(got, "**") && strings.HasPrefix(full[len(got):], "*") {
				t.Fatalf("frame %d split '**' delimiter: %q", steps, got)
			}
		}
		prev = got
	}
	if steps < 3 {
		t.Fatalf("expected smooth multi-frame glide, converged too abruptly in %d step(s)", steps)
	}
}

func TestSnapInlineStreamBoundaryMarkdownPrefixes(t *testing.T) {
	for _, tc := range []struct {
		src, cut, minimum string
	}{
		{"### 快速流式标题", "##", "### 快"},
		{"- [ ] 完成第一项", "- [", "- [ ] 完"},
		{"这是 **加粗** 文本", "这是 *", "这是 **加"},
		{"调用 `ReplaceAIMarkdown` 写回", "调用 `", "调用 `ReplaceAIMarkdown`"},
		{"查看 [文档](https://example.com/docs) 说明", "查看 [文档](https://", "查看 [文档](https://example.com/docs)"},
	} {
		next := snapInlineStreamBoundary(tc.src, 0, len(tc.cut), len(tc.src))
		if next < 0 || next > len(tc.src) || !strings.HasPrefix(tc.src[:next], tc.minimum) || !utf8.ValidString(tc.src[:next]) {
			t.Errorf("cut at %q: offset %d must include %q on a UTF-8 boundary", tc.cut, next, tc.minimum)
		}
	}
}

func TestCleanInlineAIStreamTargetOuterFenceAndInnerCodeBlock(t *testing.T) {
	// Incomplete opening wrapper fence should be held back until newline arrives.
	if got := cleanInlineAIStreamTarget("```md", false); got != "" {
		t.Fatalf("expected incomplete wrapper fence to be held back, got %q", got)
	}
	inner := "说明如下：\n\n```go\nfmt.Println(1)\n```"
	for _, suffix := range []string{"", "\n`", "\n```"} {
		raw := "```markdown\n" + inner + "\n" + suffix
		if got := strings.TrimSpace(cleanInlineAIStreamTarget(raw, false)); got != inner {
			t.Errorf("wrapper suffix %q: got %q, want %q", suffix, got, inner)
		}
	}
}

// 优秀测试：分段解析曾在段落之间多插空块，让 7 个块变成 12 个。
func TestSplitSafeMarkdownSegmentsAndIncrementalCache(t *testing.T) {
	codec := markdown.NewCodec()

	// Verify open/closed code fences with internal blank lines are never split.
	withFence := strings.Join([]string{
		"### 概述",
		"",
		"第一段包含 **加粗**、*斜体*、`代码` 与 [链接](https://block.app)。",
		"",
		"- 列表项一",
		"- 列表项二",
		"",
		"```go",
		"func fast() {",
		"",
		"\treturn",
		"}",
		"```",
		"",
		"> 引用第一段",
		">",
		"> 引用第二段",
		"",
		"末尾生长段落：",
	}, "\n")

	segs := splitSafeMarkdownSegments(withFence)
	if len(segs) < 5 {
		t.Fatalf("expected at least 5 safe segments, got %d: %#v", len(segs), segs)
	}
	// Check the code block segment stayed intact (not split on its internal blank line).
	foundIntactFence := false
	for _, seg := range segs {
		if strings.Contains(seg.text, "func fast()") {
			if !strings.Contains(seg.text, "```go") || !strings.Contains(seg.text, "\n}\n```") {
				t.Fatalf("fenced code block was split across segments: %q", seg.text)
			}
			foundIntactFence = true
		}
	}
	if !foundIntactFence {
		t.Fatalf("did not find intact fenced code block segment")
	}

	// Verify loose numbered list stays in one segment across blank line.
	looseList := "1. First item\n\n2. Second item\n\nAfter list"
	looseSegs := splitSafeMarkdownSegments(looseList)
	if len(looseSegs) != 2 {
		t.Fatalf("expected loose list + trailing paragraph = 2 segments, got %d: %#v", len(looseSegs), looseSegs)
	}

	// Verify document-wide reference links fall back to a single segment safely.
	refDoc := "See [Block][b].\n\n[b]: https://block.app\n"
	if refSegs := splitSafeMarkdownSegments(refDoc); len(refSegs) != 1 {
		t.Fatalf("expected single fallback segment for reference defs, got %d", len(refSegs))
	}

	// Verify incremental cache reuses stable prefix blocks and only re-parses the tail.
	var cache inlineAIStreamBlockCache
	parseCalls := 0
	var lastParsed string
	parseFn := func(src string) *model.Doc {
		parseCalls++
		lastParsed = src
		return codec.Parse(src)
	}

	// First update parses stable prefix segments + initial tail.
	cache.Update(withFence, parseFn)
	initialParses := parseCalls
	if initialParses != len(segs) {
		t.Fatalf("expected %d initial segment parses, got %d", len(segs), initialParses)
	}

	// Repeated call with identical source must do 0 parses.
	cache.Update(withFence, parseFn)
	if parseCalls != initialParses {
		t.Fatalf("identical source should reuse cache with 0 parses, got +%d", parseCalls-initialParses)
	}

	// Stream 10 incremental appends into the trailing paragraph: each step must parse ONLY the tail (1 parse each).
	cur := withFence
	suffixTokens := []string{"这", "里", "是", " ", "**增量**", " ", "解析", " ", "缓存", "验证。"}
	for _, tok := range suffixTokens {
		cur += tok
		before := parseCalls
		cache.Update(cur, parseFn)
		if delta := parseCalls - before; delta != 1 {
			t.Fatalf("expected exactly 1 tail parse for token %q, got %d", tok, delta)
		}
		if strings.Contains(lastParsed, "### 概述") || strings.Contains(lastParsed, "func fast()") {
			t.Fatalf("prefix block was unexpectedly re-parsed: %q", lastParsed)
		}
	}

	// Compare the cached block structure and content with a one-shot parse.
	fullDoc := codec.Parse(cur)
	gotBlocks := cache.Blocks()
	if len(gotBlocks) != len(fullDoc.Blocks) {
		t.Fatalf("incremental block count mismatch: got %d, want %d", len(gotBlocks), len(fullDoc.Blocks))
	}
	for i := range fullDoc.Blocks {
		if gotBlocks[i].Kind != fullDoc.Blocks[i].Kind {
			t.Fatalf("block %d kind mismatch: got %v, want %v", i, gotBlocks[i].Kind, fullDoc.Blocks[i].Kind)
		}
		if gotBlocks[i].PlainText() != fullDoc.Blocks[i].PlainText() {
			t.Fatalf("block %d text mismatch: got %q, want %q", i, gotBlocks[i].PlainText(), fullDoc.Blocks[i].PlainText())
		}
		if gotBlocks[i].Code != fullDoc.Blocks[i].Code {
			t.Fatalf("block %d code mismatch: got %q, want %q", i, gotBlocks[i].Code, fullDoc.Blocks[i].Code)
		}
	}
}

func TestInlineStreamFadeAndApplyFadeToSpans(t *testing.T) {
	pal := theme.Ocean()
	var fade inlineAIStreamFade
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	// First 5 runes revealed at t0, next 5 runes revealed at t0 + 160ms.
	fade.Observe(5, t0)
	t1 := t0.Add(160 * time.Millisecond)
	fade.Observe(10, t1)

	// At t1 + 32ms: runes [0,5) are fully opaque (alpha == 1), runes [5,10) are mid-fade.
	fader := fade.Fader(t1.Add(32*time.Millisecond), false)
	if fader == nil {
		t.Fatal("expected active fader during 135ms fade window")
	}
	if a := fader(2); a < 0.999 {
		t.Fatalf("expected old rune to be opaque, got %v", a)
	}
	tailAlpha := fader(7)
	if tailAlpha <= 0 || tailAlpha >= 1 {
		t.Fatalf("expected freshly revealed rune alpha in (0,1), got %v", tailAlpha)
	}

	// applyFadeToSpans should split the span cleanly and assign faded alpha to the tail with baseColor fallback.
	spans := []ui.Span{
		{Text: "HelloWorld"}, // Color intentionally zero to test baseColor fallback.
	}
	faded := applyFadeToSpans(spans, pal.Text, 0, fader)
	if len(faded) != 2 {
		t.Fatalf("expected span split into [opaque, fading], got %d spans", len(faded))
	}
	if faded[0].Text != "Hello" || faded[1].Text != "World" {
		t.Fatalf("unexpected split texts: %q, %q", faded[0].Text, faded[1].Text)
	}
	if faded[1].Color == (ui.Color{}) {
		t.Fatal("expected fading tail span to inherit explicit faded baseColor instead of zero color")
	}

	// After 135ms fade expires, fader becomes nil and stable blocks avoid allocations.
	if expired := fade.Fader(t1.Add(inlineStreamFadeDuration+time.Millisecond), false); expired != nil {
		t.Fatal("expected fader to expire after 135ms")
	}

	// ReduceMotion disables fade immediately.
	fade.Observe(14, t1.Add(200*time.Millisecond))
	if rm := fade.Fader(t1.Add(210*time.Millisecond), true); rm != nil {
		t.Fatal("expected ReduceMotion to disable fade")
	}
	if a, b := inlineStreamCursorAlpha(t1, true, true), inlineStreamCursorAlpha(t1.Add(370*time.Millisecond), true, true); a <= 0 || a != b {
		t.Fatalf("reduced motion needs a steady visible cursor, got %v then %v", a, b)
	}
}

// Run inside synctest so aiRun's fast-response deadline advances only once
// the responder is blocked. Wait for the result to be queued before stepping.
func startGatedStream(sess *Session, first, tail, final string) func() {
	gate := make(chan struct{})
	sess.SetInlineAIStreamResponder(func(ctx context.Context, _, _, _, _ string, onDelta func(string)) (string, error) {
		onDelta(first)
		select {
		case <-gate:
			if tail != "" {
				onDelta(tail)
			}
			return final, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	sess.aiRun("润色", "润色")
	return func() {
		close(gate)
		synctest.Wait()
	}
}

func TestInlineAIStreamDrainAutoCommitAndSingleStepUndo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		codec := markdown.NewCodec()
		origMD := "原始段落需要改写。"
		doc := codec.Parse(origMD)
		sess := NewSession("note.md", doc, codec, nil)

		sess.OpenInlineAIOnBlock(0)
		if !sess.IsInlineAIOpen() {
			t.Fatal("expected inline AI to open on block 0")
		}

		const first = "### 改写结果\n\n这是 **极速流式** "
		const tail = "改写后的 `Markdown` 内容。\n\n- 支持原生样式\n- 支持单步撤销"
		finish := startGatedStream(sess, first, tail, first+tail)
		defer sess.cancelInlineAI()
		now := time.Now()
		// Step a couple frames while streaming: partial should glide smoothly without committing yet.
		needFrame, committed := sess.stepInlineAI(now, false)
		if committed {
			t.Fatal("should not commit before stream finishes")
		}
		if !needFrame || sess.inlineAI.Partial == "" {
			t.Fatalf("expected active streaming preview after first step, needFrame=%v partial=%q", needFrame, sess.inlineAI.Partial)
		}
		now = now.Add(inlineStreamFrameStep)
		sess.stepInlineAI(now, false)

		// Release second chunk and finish stream.
		finish()

		now = now.Add(inlineStreamFrameStep)
		needFrame, committed = sess.stepInlineAI(now, false)
		if committed {
			t.Fatal("expected smooth draining phase before committing remaining tail")
		}
		if sess.inlineAI == nil || !sess.inlineAI.Stream.Draining() {
			t.Fatal("expected pacer to enter draining state after final result arrived")
		}
		if !needFrame {
			t.Fatal("expected draining to keep requesting 60fps animation frames")
		}

		// Advance frames until drain commits; must finish within <= 120ms (+1 frame slack).
		drainStart := now
		for i := 0; i < 20 && !committed; i++ {
			now = now.Add(inlineStreamFrameStep)
			_, committed = sess.stepInlineAI(now, false)
		}
		if !committed {
			t.Fatalf("expected drain to auto-commit within <=120ms, still pending=%d", sess.inlineAI.Stream.PendingBytes())
		}
		if elapsed := now.Sub(drainStart); elapsed > inlineStreamDrainMax+inlineStreamFrameStep {
			t.Fatalf("drain took too long: %v (max %v)", elapsed, inlineStreamDrainMax)
		}
		if sess.IsInlineAIOpen() {
			t.Fatal("expected inline AI overlay to close seamlessly after commit")
		}

		// Verify native rich blocks landed in the document.
		if len(sess.doc.Blocks) < 4 {
			t.Fatalf("expected heading + paragraph + 2 list blocks, got %d blocks", len(sess.doc.Blocks))
		}
		if sess.doc.Blocks[0].Kind != model.BlockHeading3 || sess.doc.Blocks[0].PlainText() != "改写结果" {
			t.Fatalf("unexpected first committed block: kind=%v text=%q", sess.doc.Blocks[0].Kind, sess.doc.Blocks[0].PlainText())
		}

		// Single-step Undo must revert the entire AI replacement back to original text.
		if !sess.Undo() {
			t.Fatal("expected single-step Undo to succeed")
		}
		if got := strings.TrimSpace(sess.Markdown()); got != origMD {
			t.Fatalf("after single Undo got %q, want %q", got, origMD)
		}
	})
}

func startInlineDrain(t *testing.T, sess *Session, prompt string, chunks ...string) {
	t.Helper()
	sess.SetInlineAIStreamResponder(func(_ context.Context, _, _, _, _ string, onDelta func(string)) (string, error) {
		for _, chunk := range chunks {
			onDelta(chunk)
		}
		return strings.Join(chunks, ""), nil
	})
	sess.aiRun(prompt, prompt)
	if sess.inlineAI == nil || !sess.inlineAI.Stream.Draining() {
		t.Fatal("expected a completed response awaiting its first drain frame")
	}
}

// 优秀测试：收尾首帧曾直接写入正文，导致 Esc 来不及取消。
func TestInlineAICancelDuringDrainAbortsWithoutCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		codec := markdown.NewCodec()
		origMD := "保持原文不要被覆盖。"
		sess := NewSession("note.md", codec.Parse(origMD), codec, nil)
		sess.OpenInlineAIOnBlock(0)
		startInlineDrain(t, sess, "帮我改写", "这是一段足够长的流式改写结果，用来验证在收尾阶段按下 Esc 取消不会写入正文。")
		// A delayed first frame must start the drain clock, not exhaust it.
		if _, committed := sess.stepInlineAI(time.Now().Add(time.Second), false); committed {
			t.Fatal("first drain frame committed before Escape")
		}
		// Press Escape mid-drain: must abort immediately and restore input without modifying document.
		sess.aiEscape()
		if sess.inlineAI == nil || sess.inlineAI.Status != aiStatusInput {
			t.Fatalf("expected Esc during drain to return to aiStatusInput, got %v", sess.inlineAI)
		}
		if sess.inlineAI.InputText != "帮我改写" {
			t.Fatalf("expected input text restored, got %q", sess.inlineAI.InputText)
		}
		if got := strings.TrimSpace(sess.Markdown()); got != origMD {
			t.Fatalf("document was modified despite Esc cancel: got %q, want %q", got, origMD)
		}
	})
}

func TestInlineAIInstantSettleReduceMotionAndProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		codec := markdown.NewCodec()
		origMD := "需要立刻收敛的原段落。"
		doc := codec.Parse(origMD)
		sess := NewSession("note.md", doc, codec, nil)

		sess.OpenInlineAIOnBlock(0)
		chunk1 := "这是一段较长的流式草稿内容，用来验证减弱动态效果与 Probe 模式下能够瞬间显示全部已到达文本。"
		finish := startGatedStream(sess, chunk1, "", chunk1+"\n\n以及立即落盘的第二段。")
		defer sess.cancelInlineAI()
		now := time.Now()
		needFrame, committed := sess.stepInlineAI(now, true)
		if committed {
			t.Fatal("should not commit while stream is still open")
		}
		if needFrame {
			t.Fatal("instantSettle=true should not request extra AnimationFrame while waiting for chunks")
		}
		if sess.inlineAI.Partial != chunk1 {
			t.Fatalf("instantSettle=true should flush full arrived target immediately; got %q, want %q", sess.inlineAI.Partial, chunk1)
		}
		if sess.inlineAI.Fade.HasActive(now) {
			t.Fatal("instantSettle=true should keep fade marks empty")
		}

		// Finish stream: instantSettle=true must commit immediately on the very next step without 120ms drain.
		finish()
		needFrame, committed = sess.stepInlineAI(now.Add(inlineStreamFrameStep), true)
		if !committed || needFrame {
			t.Fatalf("expected immediate commit with no extra frame under instantSettle=true; committed=%v needFrame=%v", committed, needFrame)
		}
		if sess.IsInlineAIOpen() {
			t.Fatal("expected inline AI overlay closed after instantSettle commit")
		}
		if !strings.Contains(sess.Markdown(), "以及立即落盘的第二段。") {
			t.Fatalf("expected committed markdown in doc, got %q", sess.Markdown())
		}
		if !sess.Undo() || strings.TrimSpace(sess.Markdown()) != origMD {
			t.Fatalf("expected single-step Undo to restore %q, got %q", origMD, sess.Markdown())
		}

		// Also verify that if a streamed run already entered draining, instantSettle=true commits on the very first step.
		sess.OpenInlineAIOnBlock(0)
		startInlineDrain(t, sess, "改写", "已经进入收尾态的长文本在 Probe 或减弱动态效果下应当第一帧立刻落盘。")
		needFrame, committed = sess.stepInlineAI(now.Add(2*inlineStreamFrameStep), true)
		if !committed || needFrame || sess.IsInlineAIOpen() {
			t.Fatalf("expected draining run to commit immediately under instantSettle=true; committed=%v needFrame=%v open=%v", committed, needFrame, sess.IsInlineAIOpen())
		}
	})
}

func TestInlineAIDrainTargetInvalidatedAbortsCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		codec := markdown.NewCodec()
		sess := NewSession("note.md", codec.Parse("原始句子。"), codec, nil)
		sess.OpenInlineAIOnBlock(0)
		startInlineDrain(t, sess, "帮我扩写", "扩写后的较长流式内容，在收尾阶段原块被外部修改后应当安全中止写回。")
		now := time.Now()
		if _, committed := sess.stepInlineAI(now, false); committed {
			t.Fatal("first drain step committed early")
		}
		// Simulate external edit mutating the target block while draining.
		externalText := "外部已修改的新正文，绝不能被覆盖。"
		sess.doc.Blocks[0].SetText(externalText)

		// Advance past drain budget so commit is attempted.
		_, committed := sess.stepInlineAI(now.Add(inlineStreamDrainMax+inlineStreamFrameStep), false)
		if committed {
			t.Fatal("expected commit to abort when target block changed during drain")
		}
		if sess.inlineAI == nil || sess.inlineAI.Status != aiStatusInput {
			t.Fatalf("expected session restored to aiStatusInput on target invalidation, got %v", sess.inlineAI)
		}
		if sess.inlineAI.InputText != "帮我扩写" {
			t.Fatalf("expected RestoreInput restored, got %q", sess.inlineAI.InputText)
		}
		if strings.TrimSpace(sess.inlineAI.Error) == "" {
			t.Fatal("expected non-empty error message explaining target changed")
		}
		if got := strings.TrimSpace(sess.Markdown()); got != externalText {
			t.Fatalf("external edit was overwritten: got %q, want %q", got, externalText)
		}
	})
}

func TestInlineAIEmptySlashAndCrossBlockSelectionStreamCommitAndUndo(t *testing.T) {
	codec := markdown.NewCodec()
	commit := func(t *testing.T, sess *Session, prompt, first, tail string) {
		t.Helper()
		synctest.Test(t, func(t *testing.T) {
			startInlineDrain(t, sess, prompt, first, tail)
			now := time.Now()
			for i := 0; i < 20; i++ {
				if _, committed := sess.stepInlineAI(now, false); committed {
					return
				}
				now = now.Add(inlineStreamFrameStep)
			}
			t.Fatal("stream failed to drain and commit")
		})
	}

	t.Run("empty slash block", func(t *testing.T) {
		origMD := "/ai"
		doc := codec.Parse(origMD)
		sess := NewSession("note.md", doc, codec, nil)

		sess.OpenInlineAIOnBlock(0)
		if sess.inlineAI == nil || !sess.inlineAI.isEmptyCtx() {
			t.Fatal("expected /ai line to open inline AI with empty context")
		}
		commit(t, sess, "列大纲", "### 大纲\n\n", "- 要点一\n- 要点二")
		if len(sess.doc.Blocks) != 3 || sess.doc.Blocks[0].Kind != model.BlockHeading3 {
			t.Fatalf("unexpected committed blocks for /ai: %+v", sess.doc.Blocks)
		}
		if !sess.Undo() || strings.TrimSpace(sess.Markdown()) != origMD {
			t.Fatalf("single-step Undo did not restore %q, got %q", origMD, sess.Markdown())
		}
	})

	t.Run("cross block selection", func(t *testing.T) {
		origMD := "前缀保留，第一段选中\n\n中间整段选中\n\n第三段选中，后缀保留"
		doc := codec.Parse(origMD)
		sess := NewSession("note.md", doc, codec, nil)
		if len(sess.doc.Blocks) != 3 {
			t.Fatalf("expected 3 initial blocks, got %d", len(sess.doc.Blocks))
		}
		// Select from rune 5 ("第一段选中") of block 0 through rune 5 ("第三段选中") of block 2.
		sess.selAnchor = Position{Block: 0, Offset: 5}
		sess.selHead = Position{Block: 2, Offset: 5}
		sess.OpenInlineAIOnSelection()
		if sess.inlineAI == nil || len(sess.inlineAI.Parts) != 3 {
			t.Fatalf("expected 3 target parts for cross-block selection, got %v", sess.inlineAI)
		}

		commit(t, sess, "合并精简", "**跨块", "改写成功**")
		gotMD := strings.TrimSpace(sess.Markdown())
		if !strings.Contains(gotMD, "前缀保留，") || !strings.Contains(gotMD, "**跨块改写成功**") || !strings.Contains(gotMD, "，后缀保留") {
			t.Fatalf("cross-block replacement lost surrounding context or formatting: %q", gotMD)
		}
		if !sess.Undo() || strings.TrimSpace(sess.Markdown()) != origMD {
			t.Fatalf("single-step Undo did not restore cross-block original:\ngot:  %q\nwant: %q", strings.TrimSpace(sess.Markdown()), origMD)
		}
	})
}
