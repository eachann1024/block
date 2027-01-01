package files_test

import (
	"os"
	"path/filepath"
	"testing"

	"block/internal/files"
	"block/internal/markdown"
)

func TestMoveKeepsSharedImageAfterQuote(t *testing.T) {
	root := t.TempDir()
	path := func(name string) string { return filepath.Join(root, name) }
	if err := os.Mkdir(path("archive"), 0700); err != nil {
		t.Fatal(err)
	}
	stay := "> 引用\n    看图 ![图](p.png)"
	doc := markdown.ParseMarkdown(stay)
	var image string
	for _, b := range doc.Blocks {
		for _, span := range b.Spans {
			if span.ImageSrc != "" {
				image = span.ImageSrc
			}
		}
	}
	if image != "p.png" {
		t.Fatal("missing inline image after quote")
	}
	for name, data := range map[string]string{"stay.md": stay, "archive/moved.md": "![图](p.png)", "p.png": "original"} {
		if err := os.WriteFile(path(name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	files.RelocateMovedAssets([]files.MovedPath{{OldPath: path("moved.md"), NewPath: path("archive/moved.md")}}, []string{root}, "assets")
	for name, want := range map[string]string{"stay.md": stay, "p.png": "original", "archive/p.png": "original"} {
		if got, err := os.ReadFile(path(name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
}
