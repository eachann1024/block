package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	hostMethodRe           = regexp.MustCompile(`^host\.[a-z0-9_]+(?:\.[a-z0-9_]+)?$`)
	blockViewFreezeStartRe = regexp.MustCompile(`window\.blockView\s*=\s*Object\.freeze\(\s*\{`)
	blockViewMethodKeyRe   = regexp.MustCompile(`(?m)^\s*([A-Za-z_$][A-Za-z0-9_$]*)\s*:`)
)

type PermissionFacts struct {
	All       []string `json:"all"`
	Sensitive []string `json:"sensitive"`
	Events    []string `json:"events"`
	Exempt    []string `json:"exempt"`
}

type BlockViewMethods struct {
	InlineViews []string `json:"inline_views"`
	FileViewers []string `json:"file_viewers"`
	Stages      []string `json:"stages"`
}

type PluginFacts struct {
	HostMethods      []string         `json:"host_methods"`
	Permissions      PermissionFacts  `json:"permissions"`
	UIItemKinds      []string         `json:"ui_item_kinds"`
	ContributesKeys  []string         `json:"contributes_keys"`
	BlockViewMethods BlockViewMethods `json:"block_view_methods"`
}

type extractor struct {
	consts            map[string]ast.Expr
	vars              map[string]ast.Expr
	funcs             map[string][]*ast.FuncDecl
	hostConfigTargets map[string]string
	visited           map[*ast.FuncDecl]bool
	methods           map[string]bool

	permConsts     map[string]string
	uiItemKinds    map[string]bool
	contributesKey map[string]bool
}

func main() {
	dirFlag := flag.String("dir", filepath.Join("internal", "plugins"), "directory containing plugin host implementation")
	appDirFlag := flag.String("app-dir", filepath.Join("internal", "app"), "directory containing app WebView preload scripts")
	methodsOnly := flag.Bool("methods-only", false, "output only sorted host.* methods one per line (compat with extract_host_methods)")
	flag.Parse()

	facts, err := extractFacts(*dirFlag, *appDirFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "extract_plugin_facts: %v\n", err)
		os.Exit(1)
	}

	if *methodsOnly {
		for _, m := range facts.HostMethods {
			fmt.Println(m)
		}
		return
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(facts); err != nil {
		fmt.Fprintf(os.Stderr, "extract_plugin_facts: encode json: %v\n", err)
		os.Exit(1)
	}
}

func extractFacts(pluginsDir, appDir string) (*PluginFacts, error) {
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", pluginsDir, err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(pluginsDir, name), nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		files = append(files, f)
	}

	ex := &extractor{
		consts:            make(map[string]ast.Expr),
		vars:              make(map[string]ast.Expr),
		funcs:             make(map[string][]*ast.FuncDecl),
		hostConfigTargets: make(map[string]string),
		visited:           make(map[*ast.FuncDecl]bool),
		methods:           make(map[string]bool),
		permConsts:        make(map[string]string),
		uiItemKinds:       make(map[string]bool),
		contributesKey:    make(map[string]bool),
	}

	for _, f := range files {
		ex.collectDecls(f)
	}
	for _, f := range files {
		ex.collectTypedConstsAndStructs(f)
	}
	for _, fn := range ex.funcs["dispatchHostMethod"] {
		ex.walkFunc(fn, nil)
	}

	perms, err := ex.extractPermissions()
	if err != nil {
		return nil, err
	}

	fvMethods, err := extractBlockViewFromFile(filepath.Join(appDir, "plugin_file_viewer.go"), "pluginFileViewerPreloadScript")
	if err != nil {
		return nil, err
	}
	stageMethods, err := extractBlockViewFromFile(filepath.Join(appDir, "plugin_stage_webview.go"), "pluginStagePreloadScript")
	if err != nil {
		return nil, err
	}

	inlineMethods, err := extractBlockViewFromFile(filepath.Join(appDir, "plugin_inline_webview.go"), "pluginInlinePreloadScript")
	if err != nil {
		return nil, err
	}
	facts := &PluginFacts{
		HostMethods:     sortedKeys(ex.methods),
		Permissions:     perms,
		UIItemKinds:     sortedKeys(ex.uiItemKinds),
		ContributesKeys: sortedKeys(ex.contributesKey),
		BlockViewMethods: BlockViewMethods{
			InlineViews: inlineMethods,
			FileViewers: fvMethods,
			Stages:      stageMethods,
		},
	}

	if len(facts.HostMethods) == 0 {
		return nil, fmt.Errorf("extracted 0 host_methods from %s", pluginsDir)
	}
	if len(facts.Permissions.All) == 0 || len(facts.Permissions.Sensitive) == 0 || len(facts.Permissions.Events) == 0 || len(facts.Permissions.Exempt) == 0 {
		return nil, fmt.Errorf("incomplete permission extraction: all=%d sensitive=%d events=%d exempt=%d",
			len(facts.Permissions.All), len(facts.Permissions.Sensitive), len(facts.Permissions.Events), len(facts.Permissions.Exempt))
	}
	if len(facts.UIItemKinds) == 0 {
		return nil, fmt.Errorf("extracted 0 ui_item_kinds from %s", pluginsDir)
	}
	if len(facts.ContributesKeys) == 0 {
		return nil, fmt.Errorf("extracted 0 contributes_keys from %s", pluginsDir)
	}
	if len(facts.BlockViewMethods.InlineViews) == 0 || len(facts.BlockViewMethods.FileViewers) == 0 || len(facts.BlockViewMethods.Stages) == 0 {
		return nil, fmt.Errorf("incomplete block_view_methods extraction: inline_views=%d file_viewers=%d stages=%d",
			len(facts.BlockViewMethods.InlineViews), len(facts.BlockViewMethods.FileViewers), len(facts.BlockViewMethods.Stages))
	}

	return facts, nil
}

func (ex *extractor) collectTypedConstsAndStructs(f *ast.File) {
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		switch gd.Tok {
		case token.CONST:
			var lastType string
			var prevVals []ast.Expr
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				if vs.Type != nil {
					if id, ok := vs.Type.(*ast.Ident); ok {
						lastType = id.Name
					} else {
						lastType = ""
					}
				} else if len(vs.Values) > 0 {
					lastType = ""
				}
				vals := vs.Values
				if len(vals) == 0 {
					vals = prevVals
				} else {
					prevVals = vals
				}
				if lastType != "Permission" && lastType != "ItemKind" {
					continue
				}
				for i, name := range vs.Names {
					if name.Name == "_" || i >= len(vals) {
						continue
					}
					val, ok := ex.evalString(vals[i], nil, make(map[string]bool))
					if !ok || val == "" {
						continue
					}
					switch lastType {
					case "Permission":
						ex.permConsts[name.Name] = val
					case "ItemKind":
						ex.uiItemKinds[val] = true
					}
				}
			}
		case token.TYPE:
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name == nil || ts.Name.Name != "Contributes" {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok || st.Fields == nil {
					continue
				}
				for _, field := range st.Fields.List {
					if field.Tag == nil {
						continue
					}
					tagStr, err := strconv.Unquote(field.Tag.Value)
					if err != nil {
						continue
					}
					jsonTag := reflect.StructTag(tagStr).Get("json")
					if jsonTag == "" || jsonTag == "-" {
						continue
					}
					key := strings.Split(jsonTag, ",")[0]
					if key != "" && key != "-" {
						ex.contributesKey[key] = true
					}
				}
			}
		}
	}
}

func (ex *extractor) extractPermissions() (PermissionFacts, error) {
	allSet := make(map[string]bool, len(ex.permConsts))
	for _, val := range ex.permConsts {
		allSet[val] = true
	}

	sensitiveSet := make(map[string]bool)
	for _, fn := range ex.funcs["PermissionCategoryOf"] {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok || sw.Body == nil {
				return true
			}
			for _, stmt := range sw.Body.List {
				cc, ok := stmt.(*ast.CaseClause)
				if !ok {
					continue
				}
				for _, expr := range cc.List {
					if val, ok := ex.resolvePermissionExpr(expr); ok {
						sensitiveSet[val] = true
					}
				}
			}
			return true
		})
	}

	eventsSet := make(map[string]bool)
	for _, fn := range ex.funcs["IsExemptPermission"] {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			be, ok := n.(*ast.BinaryExpr)
			if !ok || be.Op != token.NEQ {
				return true
			}
			if val, ok := ex.resolvePermissionExpr(be.Y); ok {
				eventsSet[val] = true
			} else if val, ok := ex.resolvePermissionExpr(be.X); ok {
				eventsSet[val] = true
			}
			return true
		})
	}

	exemptSet := make(map[string]bool)
	for perm := range allSet {
		if sensitiveSet[perm] || eventsSet[perm] {
			continue
		}
		exemptSet[perm] = true
	}

	return PermissionFacts{
		All:       sortedKeys(allSet),
		Sensitive: sortedKeys(sensitiveSet),
		Events:    sortedKeys(eventsSet),
		Exempt:    sortedKeys(exemptSet),
	}, nil
}

func (ex *extractor) resolvePermissionExpr(expr ast.Expr) (string, bool) {
	switch e := expr.(type) {
	case *ast.Ident:
		val, ok := ex.permConsts[e.Name]
		return val, ok
	case *ast.ParenExpr:
		return ex.resolvePermissionExpr(e.X)
	default:
		return ex.evalString(expr, nil, make(map[string]bool))
	}
}

func extractBlockViewFromFile(filePath, constName string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filePath, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filePath, err)
	}
	var script string
	var found bool
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if name.Name != constName || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				unq, err := strconv.Unquote(lit.Value)
				if err != nil {
					return nil, fmt.Errorf("unquote %s in %s: %w", constName, filePath, err)
				}
				script = unq
				found = true
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("const %s not found in %s", constName, filePath)
	}

	loc := blockViewFreezeStartRe.FindStringIndex(script)
	if loc == nil {
		return nil, fmt.Errorf("window.blockView Object.freeze block not found in %s (%s)", constName, filePath)
	}
	body, ok := extractBalancedBraceBody(script[loc[1]:])
	if !ok {
		return nil, fmt.Errorf("unterminated window.blockView Object.freeze block in %s (%s)", constName, filePath)
	}
	matches := blockViewMethodKeyRe.FindAllStringSubmatch(body, -1)
	seen := make(map[string]bool, len(matches))
	for _, mm := range matches {
		if len(mm) >= 2 {
			seen[mm[1]] = true
		}
	}
	return sortedKeys(seen), nil
}

func extractBalancedBraceBody(s string) (string, bool) {
	depth := 1
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'', '`':
			quote = c
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[:i], true
			}
		}
	}
	return "", false
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func collectConstSpecs(d *ast.GenDecl, dst map[string]ast.Expr) {
	if d.Tok != token.CONST {
		return
	}
	var prev []ast.Expr
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		vals := vs.Values
		if len(vals) == 0 {
			vals = prev
		} else {
			prev = vals
		}
		for i, name := range vs.Names {
			if i < len(vals) && name.Name != "_" {
				dst[name.Name] = vals[i]
			}
		}
	}
}

func (ex *extractor) collectDecls(f *ast.File) {
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name != nil && d.Body != nil {
				ex.funcs[d.Name.Name] = append(ex.funcs[d.Name.Name], d)
			}
		case *ast.GenDecl:
			if d.Tok == token.CONST {
				collectConstSpecs(d, ex.consts)
			} else if d.Tok == token.VAR {
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range vs.Names {
						if i < len(vs.Values) && name.Name != "_" {
							ex.vars[name.Name] = vs.Values[i]
						}
					}
				}
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if id, ok := cl.Type.(*ast.Ident); ok && id.Name == "HostConfig" {
			for _, elt := range cl.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				field, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				if target := callTargetName(kv.Value); target != "" {
					ex.hostConfigTargets[field.Name] = target
				}
			}
		}
		return true
	})
}

func callTargetName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	default:
		return ""
	}
}

func (ex *extractor) evalString(expr ast.Expr, locals map[string]ast.Expr, visiting map[string]bool) (string, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		if err != nil {
			return "", false
		}
		return s, true
	case *ast.ParenExpr:
		return ex.evalString(e.X, locals, visiting)
	case *ast.Ident:
		if visiting[e.Name] {
			return "", false
		}
		target, ok := locals[e.Name]
		if !ok {
			target, ok = ex.consts[e.Name]
		}
		if !ok {
			return "", false
		}
		visiting[e.Name] = true
		val, ok := ex.evalString(target, locals, visiting)
		delete(visiting, e.Name)
		return val, ok
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, okL := ex.evalString(e.X, locals, visiting)
		if !okL {
			return "", false
		}
		right, okR := ex.evalString(e.Y, locals, visiting)
		if !okR {
			return "", false
		}
		return left + right, true
	default:
		return "", false
	}
}

func (ex *extractor) addIfMethod(expr ast.Expr, locals map[string]ast.Expr) {
	val, ok := ex.evalString(expr, locals, make(map[string]bool))
	if ok && hostMethodRe.MatchString(val) {
		ex.methods[val] = true
	}
}

func initialMethodVars(fn *ast.FuncDecl, paramIndices []int) map[string]bool {
	vars := make(map[string]bool)
	if fn.Type == nil || fn.Type.Params == nil {
		return vars
	}
	if len(paramIndices) > 0 {
		pos := 0
		want := make(map[int]bool, len(paramIndices))
		for _, idx := range paramIndices {
			want[idx] = true
		}
		for _, field := range fn.Type.Params.List {
			if len(field.Names) == 0 {
				pos++
				continue
			}
			for _, name := range field.Names {
				if want[pos] {
					vars[name.Name] = true
				}
				pos++
			}
		}
	}
	if len(vars) == 0 {
		for _, field := range fn.Type.Params.List {
			for _, name := range field.Names {
				if name.Name == "method" {
					vars[name.Name] = true
				}
			}
		}
	}
	return vars
}

func exprUsesMethodVar(expr ast.Expr, methodVars map[string]bool) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return methodVars[e.Name]
	case *ast.ParenExpr:
		return exprUsesMethodVar(e.X, methodVars)
	case *ast.CallExpr:
		for _, arg := range e.Args {
			if exprUsesMethodVar(arg, methodVars) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func (ex *extractor) walkFunc(fn *ast.FuncDecl, paramIndices []int) {
	if fn == nil || fn.Body == nil || ex.visited[fn] {
		return
	}
	ex.visited[fn] = true

	locals := make(map[string]ast.Expr)
	methodVars := initialMethodVars(fn, paramIndices)

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.GenDecl:
			collectConstSpecs(node, locals)
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && i < len(node.Rhs) {
					if exprUsesMethodVar(node.Rhs[i], methodVars) {
						methodVars[id.Name] = true
					}
				}
			}
		}
		return true
	})

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.SwitchStmt:
			if node.Tag != nil && exprUsesMethodVar(node.Tag, methodVars) && node.Body != nil {
				for _, stmt := range node.Body.List {
					cc, ok := stmt.(*ast.CaseClause)
					if !ok {
						continue
					}
					for _, expr := range cc.List {
						ex.addIfMethod(expr, locals)
					}
				}
			}
		case *ast.BinaryExpr:
			if node.Op == token.EQL {
				if exprUsesMethodVar(node.X, methodVars) {
					ex.addIfMethod(node.Y, locals)
				} else if exprUsesMethodVar(node.Y, methodVars) {
					ex.addIfMethod(node.X, locals)
				}
			}
		case *ast.IndexExpr:
			if exprUsesMethodVar(node.Index, methodVars) {
				if id, ok := node.X.(*ast.Ident); ok {
					if cl, ok := ex.vars[id.Name].(*ast.CompositeLit); ok {
						for _, elt := range cl.Elts {
							if kv, ok := elt.(*ast.KeyValueExpr); ok {
								ex.addIfMethod(kv.Key, locals)
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			var passed []int
			for idx, arg := range node.Args {
				if exprUsesMethodVar(arg, methodVars) {
					passed = append(passed, idx)
				}
			}
			if len(passed) == 0 {
				return true
			}
			target := callTargetName(node.Fun)
			if mapped, ok := ex.hostConfigTargets[target]; ok {
				target = mapped
			}
			for _, callee := range ex.funcs[target] {
				ex.walkFunc(callee, passed)
			}
		}
		return true
	})
}
