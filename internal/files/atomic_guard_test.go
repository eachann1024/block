package files

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "nested", "state.json")

	if err := WriteFileAtomic(target, []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatalf("initial WriteFileAtomic failed: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if string(got) != `{"v":1}` {
		t.Fatalf("got %q, want %q", string(got), `{"v":1}`)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(target)
		if err != nil {
			t.Fatalf("stat target: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("got perm %#o, want 0600", perm)
		}
	}

	if err := WriteFileAtomic(target, []byte(`{"v":2}`), 0o644); err != nil {
		t.Fatalf("overwrite WriteFileAtomic failed: %v", err)
	}
	got, err = os.ReadFile(target)
	if err != nil {
		t.Fatalf("read overwritten file: %v", err)
	}
	if string(got) != `{"v":2}` {
		t.Fatalf("got %q, want %q", string(got), `{"v":2}`)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(target)
		if err != nil {
			t.Fatalf("stat overwritten target: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o644 {
			t.Fatalf("got perm %#o, want 0644", perm)
		}
	}

	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file after success: %s", e.Name())
		}
	}

	dirAsTarget := filepath.Join(dir, "as-dir")
	if err := os.MkdirAll(dirAsTarget, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := WriteFileAtomic(dirAsTarget, []byte("fail"), 0o644); err == nil {
		t.Fatalf("expected rename over directory to fail")
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir parent: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file after failed rename: %s", e.Name())
		}
	}
}

func checkAtomicWriteViolations(t *testing.T, rel string, src any) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	var violations []string
	inFilesPkg := strings.HasPrefix(rel, "internal/files/")

	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncDecl:
			if !inFilesPkg && node.Recv == nil {
				name := node.Name.Name
				low := strings.ToLower(name)
				if strings.HasPrefix(low, "write") && strings.HasSuffix(name, "Atomic") {
					pos := fset.Position(node.Pos())
					violations = append(violations, pos.String()+": duplicate atomic file writer "+name+" -> use files.WriteFileAtomic(path, data, perm)")
				}
			}
		case *ast.BinaryExpr:
			if node.Op == token.ADD {
				if _, isIdent := node.X.(*ast.Ident); isIdent || isSelector(node.X) {
					if lit, ok := node.Y.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if s, err := strconv.Unquote(lit.Value); err == nil && s == ".tmp" {
							pos := fset.Position(node.Pos())
							violations = append(violations, pos.String()+`: predictable ".tmp" suffix races and skips fsync -> use files.WriteFileAtomic(path, data, perm)`)
						}
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Sprintf" && len(node.Args) >= 2 {
				if lit, ok := node.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if fmtStr, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(fmtStr, ".tmp") {
						if hasSelectorIdent(node.Args[1:], "UnixNano") {
							pos := fset.Position(node.Pos())
							violations = append(violations, pos.String()+`: timestamp-based ".tmp" filename lacks O_EXCL and fsync -> use files.WriteFileAtomic(path, data, perm)`)
						}
					}
				}
			}
		}
		return true
	})
	return violations
}

func isSelector(e ast.Expr) bool {
	_, ok := e.(*ast.SelectorExpr)
	return ok
}

func hasSelectorIdent(exprs []ast.Expr, name string) bool {
	found := false
	for _, e := range exprs {
		ast.Inspect(e, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				found = true
				return false
			}
			return !found
		})
	}
	return found
}

func TestAtomicWriteGuardCatchesPatterns(t *testing.T) {
	bad := []struct {
		rel  string
		code string
		want string
	}{
		{
			rel:  "internal/plugins/fileassoc.go",
			code: "package plugins\nfunc writeFileAtomic(dst string, data []byte, mode int) error { return nil }\n",
			want: "duplicate atomic file writer writeFileAtomic",
		},
		{
			rel:  "internal/export/actions.go",
			code: "package export\nfunc writeExportFileAtomic(outPath string, data []byte) error { return nil }\n",
			want: "duplicate atomic file writer writeExportFileAtomic",
		},
		{
			rel:  "internal/modals/quick.go",
			code: "package modals\nfunc save(target string) { _ = target + \".tmp\" }\n",
			want: `predictable ".tmp" suffix`,
		},
		{
			rel:  "internal/ai/store.go",
			code: "package ai\nimport (\"fmt\"; \"time\")\nfunc save(p string) { _ = fmt.Sprintf(\"%s.tmp.%d\", p, time.Now().UnixNano()) }\n",
			want: `timestamp-based ".tmp" filename`,
		},
	}
	for _, tc := range bad {
		got := checkAtomicWriteViolations(t, tc.rel, tc.code)
		if len(got) != 1 || !strings.Contains(got[0], tc.want) {
			t.Errorf("%s: got %v, want 1 violation containing %q", tc.rel, got, tc.want)
		}
	}

	good := `package sample
import "block/internal/files"
func save(path string, data []byte) error {
	_ = ".block-swap-" + randomHex(8) + ".tmp"
	return files.WriteFileAtomic(path, data, 0o600)
}
`
	if got := checkAtomicWriteViolations(t, "internal/sample/save.go", good); len(got) != 0 {
		t.Fatalf("unexpected violations on clean code: %v", got)
	}
}

func TestAtomicWriteGuard(t *testing.T) {
	internalRoot := filepath.Clean("..")
	var all []string
	err := filepath.WalkDir(internalRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel := filepath.ToSlash(filepath.Join("internal", strings.TrimPrefix(path, internalRoot+string(filepath.Separator))))
		raw, rErr := os.ReadFile(path)
		if rErr != nil {
			return rErr
		}
		all = append(all, checkAtomicWriteViolations(t, rel, raw)...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}
	for _, v := range all {
		t.Error(v)
	}
}
