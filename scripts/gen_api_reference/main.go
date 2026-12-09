// gen_api_reference renders the plugin API reference from the Go spec data in
// internal/plugins/apiref*.go and checks it against the real code.
//
//	go run ./scripts/gen_api_reference          # write generated blocks + d.ts
//	go run ./scripts/gen_api_reference --check  # fail when stale or drifting
//
// Generated outputs:
//   - <!-- ui-reference:start/end -->   in {docs/plugins,docs/zh/plugins}/reference/manifest-and-ui-schema.md
//   - <!-- host-reference:start/end --> in {docs/plugins,docs/zh/plugins}/reference/host-api-reference.md
//   - docs/plugins/reference/block-plugin.d.ts
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"block/internal/plugins"
)

const pluginsDir = "internal/plugins"

type block struct {
	file   string
	marker string
	render func() string
}

func main() {
	check := flag.Bool("check", false, "check only; exit 1 when generated output is stale or specs drift from code")
	verbose := flag.Bool("v", false, "print warnings")
	specsOnly := flag.Bool("specs", false, "only check spec data against code; never write files (safe in parallel worktrees)")
	only := flag.String("only", "", "with -specs: only report problems whose text matches this regexp")
	preview := flag.String("preview", "", "print the rendered entry for a name (host.notes.read, host.fs, UIPage, segmented) and exit")
	lang := flag.String("lang", "zh", "locale for -preview: zh or en")
	printDTS := flag.Bool("dts", false, "print block-plugin.d.ts to stdout and exit (writes nothing)")
	flag.Parse()

	if *printDTS {
		fmt.Print(plugins.RenderPluginDTS())
		return
	}

	if *preview != "" {
		body, ok := plugins.APIRefLookup(*preview, *lang)
		if !ok {
			fail("no entry for %q", *preview)
		}
		fmt.Println(body)
		return
	}

	facts, err := gatherFacts()
	if err != nil {
		fail("gather facts: %v", err)
	}
	errs, warns := plugins.CheckAPIRef(facts)
	if *verbose && !*specsOnly {
		fmt.Printf("facts: %d dispatched, %d with params decode struct, %d with permission check\n", len(facts.Dispatched), len(facts.ParamFields), len(facts.Permissions))
		for _, w := range warns {
			fmt.Println("warn:", w)
		}
	}

	if *specsOnly {
		var re *regexp.Regexp
		if *only != "" {
			re = regexp.MustCompile(*only)
		}
		n := 0
		for _, e := range errs {
			if re == nil || re.MatchString(e) {
				fmt.Println("error:", e)
				n++
			}
		}
		for _, w := range warns {
			if re == nil || re.MatchString(w) {
				fmt.Println("warn:", w)
			}
		}
		if n > 0 {
			os.Exit(1)
		}
		fmt.Println("api-reference specs: ok")
		return
	}

	blocks := []block{
		{"docs/plugins/reference/manifest-and-ui-schema.md", "ui-reference", func() string { return plugins.RenderUIReferenceMarkdown("en") }},
		{"docs/zh/plugins/reference/manifest-and-ui-schema.md", "ui-reference", func() string { return plugins.RenderUIReferenceMarkdown("zh") }},
		{"docs/plugins/reference/host-api-reference.md", "host-reference", func() string { return plugins.RenderHostReferenceMarkdown("en") }},
		{"docs/zh/plugins/reference/host-api-reference.md", "host-reference", func() string { return plugins.RenderHostReferenceMarkdown("zh") }},
		{"docs/plugins/reference/host-api-reference.md", "host-methods-table", func() string { return plugins.RenderHostIndexTable("en", facts.Dispatched) }},
		{"docs/zh/plugins/reference/host-api-reference.md", "host-methods-table", func() string { return plugins.RenderHostIndexTable("zh", facts.Dispatched) }},
	}
	for _, b := range blocks {
		raw, err := os.ReadFile(b.file)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", b.file, err))
			continue
		}
		next, err := replaceMarker(string(raw), b.marker, b.render())
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", b.file, err))
			continue
		}
		if next == string(raw) {
			continue
		}
		if *check {
			errs = append(errs, fmt.Sprintf("%s: generated block %q is stale; run `bun run docs:sync`", b.file, b.marker))
		} else if err := os.WriteFile(b.file, []byte(next), 0o644); err != nil {
			fail("%v", err)
		}
	}

	dtsPath := "docs/plugins/reference/block-plugin.d.ts"
	dts := plugins.RenderPluginDTS()
	if cur, _ := os.ReadFile(dtsPath); string(cur) != dts {
		if *check {
			errs = append(errs, dtsPath+" is stale; run `bun run docs:sync`")
		} else if err := os.WriteFile(dtsPath, []byte(dts), 0o644); err != nil {
			fail("%v", err)
		}
	}

	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "api-reference:", e)
		}
		os.Exit(1)
	}
	fmt.Printf("api-reference: ok (%d warnings)\n", len(warns))
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "gen_api_reference: "+format+"\n", a...)
	os.Exit(1)
}

func replaceMarker(raw, marker, body string) (string, error) {
	start := "<!-- " + marker + ":start -->"
	end := "<!-- " + marker + ":end -->"
	i := strings.Index(raw, start)
	j := strings.Index(raw, end)
	if i < 0 || j < 0 || j < i {
		return raw, fmt.Errorf("markers %s / %s not found", start, end)
	}
	return raw[:i+len(start)] + "\n" + body + raw[j:], nil
}

// ---------------------------------------------------------------------------
// AST facts

func gatherFacts() (plugins.APIRefFacts, error) {
	out, err := exec.Command("go", "run", "./scripts/extract_host_methods").Output()
	if err != nil {
		return plugins.APIRefFacts{}, fmt.Errorf("extract_host_methods: %w", err)
	}
	var dispatched []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			dispatched = append(dispatched, l)
		}
	}

	fset := token.NewFileSet()
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		return plugins.APIRefFacts{}, err
	}
	var files []*ast.File
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(pluginsDir, n), nil, 0)
		if err != nil {
			return plugins.APIRefFacts{}, err
		}
		files = append(files, f)
	}

	g := &gatherer{
		consts:  map[string]string{},
		funcs:   map[string][]*ast.FuncDecl{},
		params:  map[string]map[string]bool{},
		perms:   map[string]map[string]bool{},
		decl:    map[string]map[string]bool{},
		visited: map[*ast.FuncDecl]bool{},
	}
	for _, f := range files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				if d.Tok != token.CONST {
					continue
				}
				for _, s := range d.Specs {
					vs := s.(*ast.ValueSpec)
					for i, name := range vs.Names {
						if i < len(vs.Values) {
							if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
								if v, err := strconv.Unquote(lit.Value); err == nil {
									g.consts[name.Name] = v
								}
							}
						}
					}
				}
			case *ast.FuncDecl:
				g.funcs[d.Name.Name] = append(g.funcs[d.Name.Name], d)
			}
		}
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			var methods []string
			var body []ast.Stmt
			switch n := n.(type) {
			case *ast.CaseClause:
				for _, e := range n.List {
					if v := hostLiteral(e); v != "" {
						methods = append(methods, v)
					}
				}
				body = n.Body
			case *ast.IfStmt:
				// if method == "host.x.y" { ... }
				if be, ok := n.Cond.(*ast.BinaryExpr); ok && be.Op == token.EQL {
					if v := hostLiteral(be.Y); v != "" {
						methods = append(methods, v)
					} else if v := hostLiteral(be.X); v != "" {
						methods = append(methods, v)
					}
				}
				body = n.Body.List
			}
			for _, m := range methods {
				fields := map[string]bool{}
				perms := map[string]bool{}
				declared := map[string]bool{}
				found := g.scanBody(body, m, fields, perms, declared, 0)
				g.merge(m, found, fields, perms, declared)
			}
			return true
		})
	}

	facts := plugins.APIRefFacts{
		Dispatched:  dispatched,
		ParamFields: map[string][]string{},
		Permissions: map[string][]string{},

		DeclaredPermissions: map[string][]string{},
	}
	for m, set := range g.decl {
		facts.DeclaredPermissions[m] = sortedKeys(set)
	}
	for m, set := range g.params {
		facts.ParamFields[m] = sortedKeys(set)
	}
	for m, set := range g.perms {
		facts.Permissions[m] = sortedKeys(set)
	}
	return facts, nil
}

func hostLiteral(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	v, err := strconv.Unquote(lit.Value)
	if err != nil || !strings.HasPrefix(v, "host.") {
		return ""
	}
	return v
}

func (g *gatherer) merge(m string, found bool, fields, perms, declared map[string]bool) {
	add := func(dst map[string]map[string]bool, src map[string]bool) {
		if len(src) == 0 {
			return
		}
		if dst[m] == nil {
			dst[m] = map[string]bool{}
		}
		for k := range src {
			dst[m][k] = true
		}
	}
	if found {
		if g.params[m] == nil {
			g.params[m] = map[string]bool{}
		}
		add(g.params, fields)
	}
	add(g.perms, perms)
	add(g.decl, declared)
}

// isForeignBranch reports whether n is a case clause / if block that handles
// host methods other than method (so its locals must not leak into method).
func isForeignBranch(n ast.Node, method string) bool {
	var lits []string
	switch n := n.(type) {
	case *ast.CaseClause:
		for _, e := range n.List {
			if v := hostLiteral(e); v != "" {
				lits = append(lits, v)
			}
		}
	case *ast.IfStmt:
		if be, ok := n.Cond.(*ast.BinaryExpr); ok && be.Op == token.EQL {
			if v := hostLiteral(be.X); v != "" {
				lits = append(lits, v)
			}
			if v := hostLiteral(be.Y); v != "" {
				lits = append(lits, v)
			}
		}
	}
	if len(lits) == 0 {
		return false
	}
	for _, l := range lits {
		if l == method {
			return false
		}
	}
	return true
}

type gatherer struct {
	consts  map[string]string
	funcs   map[string][]*ast.FuncDecl
	params  map[string]map[string]bool
	perms   map[string]map[string]bool
	decl    map[string]map[string]bool
	visited map[*ast.FuncDecl]bool
}

// scanBody collects JSON keys of struct-typed locals whose address is passed
// to a call (json.Unmarshal(params, &p), decode(&p)...) and Perm* constants
// passed to HasPermission. When nothing is decoded locally it follows calls
// that forward `params`/`raw` one level deep.
func (g *gatherer) scanBody(stmts []ast.Stmt, method string, fields, perms, declared map[string]bool, depth int) bool {
	structVars := map[string]*ast.StructType{}
	decoded := false
	var forwarded []string
	for _, st := range stmts {
		ast.Inspect(st, func(n ast.Node) bool {
			if isForeignBranch(n, method) {
				return false
			}
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ValueSpec:
				if stt, ok := n.Type.(*ast.StructType); ok {
					for _, name := range n.Names {
						structVars[name.Name] = stt
					}
				}
			case *ast.CallExpr:
				fn := callName(n.Fun)
				if fn == "HasPermission" || fn == "hasPermission" || fn == "requirePermission" || fn == "HasDeclaredPermission" {
					for _, a := range n.Args {
						if id := identName(a); id != "" {
							if v, ok := g.consts[id]; ok {
								perms[v] = true
								if fn == "HasDeclaredPermission" {
									declared[v] = true
								}
							}
						}
					}
				}
				for _, a := range n.Args {
					if u, ok := a.(*ast.UnaryExpr); ok && u.Op == token.AND {
						if id, ok := u.X.(*ast.Ident); ok {
							if stt, ok := structVars[id.Name]; ok {
								collectStructTags(stt, fields)
								decoded = true
							}
						}
					}
					if id, ok := a.(*ast.Ident); ok && (id.Name == "params" || id.Name == "raw") && fn != "" {
						forwarded = append(forwarded, fn)
					}
				}
			}
			return true
		})
	}
	if decoded || depth >= 1 {
		return decoded
	}
	for _, fn := range forwarded {
		for _, decl := range g.funcs[fn] {
			if decl.Body == nil || g.visited[decl] {
				continue
			}
			g.visited[decl] = true
			if g.scanBody(decl.Body.List, method, fields, perms, declared, depth+1) {
				decoded = true
			}
			delete(g.visited, decl)
		}
		if decoded {
			break
		}
	}
	return decoded
}

func collectStructTags(st *ast.StructType, out map[string]bool) {
	for _, f := range st.Fields.List {
		name := ""
		if f.Tag != nil {
			tag, _ := strconv.Unquote(f.Tag.Value)
			name = strings.Split(reflect.StructTag(tag).Get("json"), ",")[0]
			if name == "-" {
				continue
			}
		}
		if name == "" {
			for _, n := range f.Names {
				out[n.Name] = true
			}
			continue
		}
		out[name] = true
	}
}

func callName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	}
	return ""
}

func identName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	}
	return ""
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
