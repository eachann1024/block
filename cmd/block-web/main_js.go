//go:build js && wasm

// The invitation page owns transport and browser permissions. All document
// layout, input, undo and block interaction run in the regular Block editor.
package main

import (
	"context"
	"encoding/json"
	"syscall/js"
	"time"

	"block/editorkit"
	"block/internal/blockview"
	"block/internal/editor"
	"block/internal/markdown"
	"block/internal/model"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type guest struct {
	page         js.Value
	window       *mygo.Window
	kit          *editorkit.Session
	rev          uint64
	source       string
	writable     bool
	anchor, head int
	history      int
	// WebSocket callbacks only enqueue state. Update the live session on
	// the next UI frame, before handling any local input for that frame.
	next     *string
	catalog  *blockview.Catalog
	peers    []editor.CollabPeerOverlay
	actions  []string
	scroll   []ui.InputEvent
	previews map[int]chan []byte
	serial   int
}

func main() {
	g := &guest{page: js.Global().Get("blockPage"), anchor: -1, head: -1, history: -1, previews: make(map[int]chan []byte)}
	js.Global().Delete("blockPage")
	mygo.App.SetName("Block")
	mygo.App.WhenReady(func() {
		appearance := func() { editorkit.SetAppearance(editorkit.Appearance{Dark: mygo.Theme.IsDark(), Lang: "zh"}) }
		appearance()
		mygo.Theme.OnUpdated(func() { appearance(); g.redraw() })
		editorkit.EnsureFonts()
		g.source = g.page.Call("document").String()
		g.kit = editorkit.New(g.source, editorkit.Options{OnRedraw: g.redraw, OpenURL: func(raw string) { g.page.Call("open", raw) }})
		s := g.kit.Editor()
		s.OnOpenLocalLink = func(src string) { g.page.Call("attachment", blockview.AssetKey(src)) }
		s.SetRemoteBlocks(blockview.Catalog{}, g.fetch)
		s.SetCollabReadOnly(true)
		s.SetOutlineForceNarrow(true)
		g.rev = g.kit.Revision()
		g.window = mygo.NewWindow(mygo.WindowOptions{Title: js.Global().Get("document").Get("title").String(), Content: ui.View(g.render)})
		g.page.Call("ready", js.FuncOf(g.receive))
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
}

func (g *guest) redraw() {
	if g.window != nil {
		g.window.Invalidate()
	}
}

func (g *guest) receive(_ js.Value, args []js.Value) any {
	switch args[0].String() {
	case "document":
		md := args[1].String()
		g.next = &md
	case "access":
		g.writable = args[1].Bool()
		if !g.writable {
			g.actions = nil
		}
	case "peers":
		var peers []editor.CollabPeerOverlay
		if json.Unmarshal([]byte(args[1].String()), &peers) == nil {
			for i := range peers {
				peers[i].LastSeen = time.Now()
			}
			g.peers = peers
		}
	case "catalog":
		var cat blockview.Catalog
		if json.Unmarshal([]byte(args[1].String()), &cat) == nil {
			g.catalog = &cat
		}
	case "preview":
		id := args[1].Int()
		if ch := g.previews[id]; ch != nil {
			delete(g.previews, id)
			var data []byte
			if payload := args[2]; payload.Truthy() && payload.Length() <= 10<<20 {
				data = make([]byte, payload.Length())
				js.CopyBytesToGo(data, payload)
			}
			ch <- data
		}
		return nil
	case "scroll":
		g.scroll = append(g.scroll, ui.InputEvent{Kind: ui.InputScroll, DY: float32(args[1].Float()), Precise: args[2].Bool()})
	case "action":
		if g.writable {
			g.actions = append(g.actions, args[1].String())
		}
	}
	g.redraw()
	return nil
}

// Called by the editor's background image and plugin loaders, never by a
// JavaScript event handler. The host resolves the digest against this note.
func (g *guest) fetch(ctx context.Context, key string) []byte {
	g.serial++
	id := g.serial
	ch := make(chan []byte, 1)
	g.previews[id] = ch
	defer delete(g.previews, id)
	g.page.Call("preview", id, key)
	select {
	case data := <-ch:
		return data
	case <-ctx.Done():
		return nil
	}
}

func (g *guest) render(c *ui.Context) {
	s := g.kit.Editor()
	if md := g.next; md != nil {
		g.next = nil
		if *md != g.source {
			g.source = *md
			s.ApplyCollabRemoteDoc(markdown.ParseMarkdown(*md), *md)
			g.rev = g.kit.Revision()
		}
	}
	if g.catalog != nil {
		s.SetRemoteBlocks(*g.catalog, g.fetch)
		s.SetBlockDecorators(editor.BlockDecorators(g.catalog.Decorations))
		g.catalog = nil
	}
	if g.peers != nil {
		s.SetCollabPeers(g.peers)
		g.peers = nil
	}
	s.SetCollabReadOnly(!g.writable)
	for _, ev := range g.scroll {
		s.ForwardDocumentScroll(ev)
	}
	g.scroll = g.scroll[:0]
	for _, action := range g.actions {
		switch action {
		case "undo":
			s.Undo()
		case "redo":
			s.Redo()
		case "bold":
			s.ToggleMarkOnSelection(model.MarkBold)
		case "heading":
			s.SetSelectionBlockKind(model.BlockHeading2, true)
		case "list":
			s.SetSelectionBlockKind(model.BlockBullet, true)
		case "task":
			s.SetSelectionBlockKind(model.BlockTodo, true)
		}
		s.EnsureEditorFocus()
	}
	g.actions = nil
	w, h := c.Size()
	s.SetCompactGutter(w < 600)
	g.kit.Render(c, w, h)
	if rev := g.kit.Revision(); rev != g.rev {
		g.rev = rev
		if g.writable {
			md := g.kit.Markdown()
			if md != g.source {
				g.source = md
				g.page.Call("change", md)
			}
		}
	}
	history := 0
	if s.CanUndo() {
		history |= 1
	}
	if s.CanRedo() {
		history |= 2
	}
	if history != g.history {
		g.history = history
		g.page.Call("history", history)
	}
	anchor, head, ok := s.CollabCursorUTF16()
	if !ok {
		anchor, head = -1, -1
	}
	if anchor != g.anchor || head != g.head {
		g.anchor, g.head = anchor, head
		g.page.Call("cursor", anchor, head)
	}
}
