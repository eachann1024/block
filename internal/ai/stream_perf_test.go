package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"block/internal/model"
)

func TestStreamingScrollAnimation(t *testing.T) {
	if anim := streamingScrollAnimation(); anim != nil {
		t.Fatalf("probe mode should scroll immediately, got %v", anim)
	}
}

func TestRecentThinkPreviewLines(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{name: "empty", raw: "   \n\t\r\n  ", want: nil},
		{name: "single", raw: "  分析上下文  ", want: []string{"分析上下文"}},
		{name: "two_with_blanks", raw: "第一行\n\n  第二行 \n\n", want: []string{"第一行", "第二行"}},
		{
			name: "many_lines_keeps_last_two",
			raw:  strings.Repeat("历史思考行\n", 500) + "\n倒数第二行\n   \n最后一行\r\n\n",
			want: []string{"倒数第二行", "最后一行"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := recentThinkPreviewLines(tc.raw)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("recentThinkPreviewLines() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestConvRunStatePartialSnapshots(t *testing.T) {
	var st convRunState
	st.partialText.WriteString("hello")
	first := st.partialTextSnapshotLocked()
	st.partialText.WriteString(" world")
	if next := st.partialTextSnapshotLocked(); first != "hello" || next != "hello world" {
		t.Fatalf("snapshots before and after append: %q, %q", first, next)
	}
	st.resetPartialLocked()
	if got := st.partialTextSnapshotLocked(); got != "" {
		t.Fatalf("after reset got %q", got)
	}
}

func claudeTestStream(host model.WorkspaceHost) (*convRunState, func(map[string]any)) {
	st := &convRunState{streaming: true, serial: 7}
	c := &Controller{host: host, runs: map[uint64]*convRunState{1: st}, currentID: 1}
	return st, func(frame map[string]any) { c.handleCLIStreamFrame(1, 7, frame) }
}

func claudeDelta(kind, value string) map[string]any {
	return map[string]any{
		"type": "stream_event",
		"event": map[string]any{
			"type":  "content_block_delta",
			"delta": map[string]any{"type": kind + "_delta", kind: value},
		},
	}
}

func claudeSummary(content ...any) map[string]any {
	return map[string]any{"type": "assistant", "message": map[string]any{"content": content}}
}

func TestClaudeStreamEventDeduplication(t *testing.T) {
	st, send := claudeTestStream(nil)
	send(claudeDelta("thinking", "先看结构"))
	send(claudeDelta("text", "你好，"))
	send(claudeDelta("text", "世界！"))
	if got := st.partialTextSnapshotLocked(); got != "你好，世界！" {
		t.Fatalf("streamed text = %q", got)
	}
	if got := st.partialThinkSnapshotLocked(); got != "先看结构" {
		t.Fatalf("streamed thinking = %q", got)
	}

	send(claudeSummary(
		map[string]any{"type": "thinking", "thinking": "先看结构"},
		map[string]any{"type": "text", "text": "你好，世界！"},
	))
	if got := st.partialTextSnapshotLocked(); got != "你好，世界！" {
		t.Fatalf("text after summary = %q", got)
	}
	if got := st.partialThinkSnapshotLocked(); got != "" {
		t.Fatalf("thinking after summary = %q", got)
	}
	if len(st.partialSteps) != 1 || st.partialSteps[0].Kind != model.ToolKindThink || st.partialSteps[0].Detail != "先看结构" {
		t.Fatalf("unexpected partialSteps: %#v", st.partialSteps)
	}
}

func TestClaudeSplitAssistantFramesAndToolInterleave(t *testing.T) {
	st, send := claudeTestStream(nil)
	send(claudeDelta("thinking", "先检索再总结"))
	send(claudeDelta("text", "第一段结论。"))
	send(claudeSummary(map[string]any{
		"type": "tool_use", "id": "call-1", "name": "readPage", "input": map[string]any{"path": "note.md"},
	}))
	send(claudeSummary(map[string]any{"type": "text", "text": "第一段结论。"}))
	if got := st.partialTextSnapshotLocked(); got != "第一段结论。" {
		t.Fatalf("text after tool and summary = %q", got)
	}
	if got := st.partialThinkSnapshotLocked(); got != "先检索再总结" {
		t.Fatalf("text-only summary changed pending thinking to %q", got)
	}
	send(claudeSummary(map[string]any{"type": "thinking", "thinking": "先检索再总结"}))
	if got := st.partialThinkSnapshotLocked(); got != "" {
		t.Fatalf("thinking after summary = %q", got)
	}
	thinkSteps := 0
	for _, s := range st.partialSteps {
		if s.Kind == model.ToolKindThink {
			thinkSteps++
		}
	}
	if thinkSteps != 1 {
		t.Fatalf("want one thinking step, got %#v", st.partialSteps)
	}

	send(claudeDelta("text", "工具执行完成。"))
	send(claudeSummary(map[string]any{"type": "text", "text": "工具执行完成。"}))
	// Older CLI versions send only a summary.
	send(claudeSummary(map[string]any{"type": "text", "text": "旧版回退段。"}))
	if got := st.partialTextSnapshotLocked(); got != "第一段结论。\n\n工具执行完成。\n\n旧版回退段。" {
		t.Fatalf("text after second turn and legacy fallback = %q", got)
	}
}

type stubRedrawHost struct {
	model.WorkspaceHost
	redraws atomic.Int32
}

func (h *stubRedrawHost) RequestRedraw() {
	h.redraws.Add(1)
}

func TestScheduleStreamRedrawCoalescesWithinInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := &stubRedrawHost{}
		_, send := claudeTestStream(host)
		send(claudeDelta("text", "先"))
		if got := host.redraws.Load(); got != 1 {
			t.Fatalf("first delta should redraw immediately, got %d redraws", got)
		}
		send(claudeDelta("text", "思"))
		send(claudeDelta("text", "考"))
		if got := host.redraws.Load(); got != 1 {
			t.Fatalf("extra redraws before the interval elapsed: %d", got-1)
		}
		time.Sleep(streamRedrawInterval)
		synctest.Wait()
		if got := host.redraws.Load(); got != 2 {
			t.Fatalf("want one immediate and one trailing redraw, got %d", got)
		}
	})
}

func TestDoStreamJSONRequestHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); !strings.Contains(got, "text/event-stream") {
			t.Errorf("Accept = %q, want text/event-stream", got)
		}
		if got := r.Header.Get("Cache-Control"); got != "no-cache" {
			t.Errorf("Cache-Control = %q, want no-cache", got)
		}
		if got := r.Header.Get("Accept-Encoding"); got != "identity" {
			t.Errorf("Accept-Encoding = %q, want identity", got)
		}
	}))
	defer srv.Close()
	resp, err := doStreamJSONRequest(context.Background(), model.AIProviderConfig{
		BaseURL:  srv.URL,
		Protocol: model.ProtocolOpenAI,
	}, "/chat/completions", map[string]any{"stream": true})
	if err != nil {
		t.Fatalf("doStreamJSONRequest failed: %v", err)
	}
	_ = resp.Body.Close()
}
