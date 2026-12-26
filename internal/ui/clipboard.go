package ui

import (
	"bytes"
	"runtime"

	"block/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// WriteClipboardData reports whether it is safe to finish a cut. Window
// services discard native write errors, so use them only for an in-memory host.
func WriteClipboardData(svc ui.Services, data transfer.Data, notify func(string, string)) bool {
	if len(data.Items()) == 0 {
		return false
	}
	if runtime.GOOS == "js" {
		// Web Write only queues a promise. Never authorize deletion from its return value.
		svc.WriteClipboardData(data)
		return false
	}
	if mygo.App.IsReady() {
		if mygo.Clipboard.Write(data) == nil {
			return true
		}
	} else if writeMemoryClipboard(svc, data) {
		return true
	}
	if notify != nil {
		notify(theme.Tr("写入剪贴板失败，已保留原内容", "Could not write to the clipboard. The original content is unchanged."), "warning")
	}
	return false
}

func writeMemoryClipboard(svc ui.Services, data transfer.Data) bool {
	formats := data.Formats()
	if len(formats) == 1 && formats[0] == transfer.Text {
		text, err := data.Read(transfer.Text)
		if err != nil {
			return false
		}
		svc.WriteClipboard(string(text))
	} else {
		svc.WriteClipboardData(data)
	}
	stored := svc.ReadClipboardData(formats...)
	for _, f := range formats {
		want, err := data.Read(f)
		got, readErr := stored.Read(f)
		if err != nil || readErr != nil || !bytes.Equal(want, got) {
			return false
		}
	}
	return len(formats) != 0
}

// WebCut mirrors text into MyGo's current DOM clipboard event. Input handlers
// run outside a build, so request the browser receipt on the next live frame.
// Only the receipt is updated asynchronously. The owner checks the selection
// and permissions again before applying the edit with current callbacks.
type WebCut struct {
	text          string
	started, done bool
	err           error
}

func BeginWebCut(svc ui.Services, text string) *WebCut {
	svc.WriteClipboard(text)
	svc.Invalidate()
	return &WebCut{text: text}
}

func (w *WebCut) Matches(text string) bool { return w.text == text }

func (w *WebCut) Poll(c *ui.Context) (finished, written bool) {
	if !c.WindowActive() || c.Services().ReadClipboard() != w.text {
		return true, false
	}
	if !w.started {
		w.started = true
		c.WriteClipboardThen(w.text, func(err error) { w.err, w.done = err, true })
	}
	return w.done, w.done && w.err == nil
}
