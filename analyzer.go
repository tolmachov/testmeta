package testmeta

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
)

// New creates an independent analyzer. The standalone driver distinguishes
// recommendations and unverifiable expressions from policy violations.
func New(policy Policy) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "testmeta",
		Doc:  "check testing.T attributes and scenario names on Go tests",
		Run: func(pass *analysis.Pass) (any, error) {
			if err := policy.Validate(); err != nil {
				return nil, err
			}
			c := &checker{
				pass: pass, policy: policy,
				functions: map[types.Object]*ast.FuncDecl{},
				active:    map[*ast.BlockStmt]bool{},
				tables:    map[types.Object]*ast.CompositeLit{},
			}
			c.check()
			return nil, nil
		},
	}
}

func IsWarning(rule string) bool {
	return rule == "recommended" || rule == "dynamic"
}

type checker struct {
	pass      *analysis.Pass
	policy    Policy
	functions map[types.Object]*ast.FuncDecl
	active    map[*ast.BlockStmt]bool
	tables    map[types.Object]*ast.CompositeLit
}

type function struct {
	param types.Object
	body  *ast.BlockStmt
}

func (c *checker) check() {
	var tests []*ast.FuncDecl
	for _, file := range c.pass.Files {
		isTest := strings.HasSuffix(c.pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go")
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == "_" {
				continue
			}
			obj := c.pass.TypesInfo.Defs[fn.Name]
			c.functions[obj] = fn
			if isTest && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				r, _ := utf8.DecodeRuneInString(fn.Name.Name[4:])
				if !unicode.IsLower(r) {
					tests = append(tests, fn)
				}
			}
		}
	}
	for _, fn := range tests {
		if f, ok := c.callback(fn.Name); ok {
			c.visit(f, fn.Name.Pos(), nil, nil, nil)
		}
	}
}

func (c *checker) report(pos token.Pos, rule, format string, args ...any) {
	c.pass.Report(analysis.Diagnostic{Pos: pos, Category: rule, Message: fmt.Sprintf(format, args...)})
}

// A named subtest may live in another file or be a factory whose single
// return statement provides the callback.
func (c *checker) callback(expr ast.Expr) (function, bool) {
	var body *ast.BlockStmt
	expr = ast.Unparen(expr)
	switch x := expr.(type) {
	case *ast.FuncLit:
		body = x.Body
	case *ast.Ident:
		fn := c.functions[c.pass.TypesInfo.ObjectOf(x)]
		if fn == nil {
			return function{}, false
		}
		body = fn.Body
	case *ast.SelectorExpr:
		sel := c.pass.TypesInfo.Selections[x]
		if sel == nil || sel.Kind() != types.MethodVal {
			return function{}, false
		}
		fn := c.functions[sel.Obj().(*types.Func).Origin()]
		if fn == nil {
			return function{}, false
		}
		return c.callback(fn.Name)
	case *ast.CallExpr:
		id, ok := ast.Unparen(x.Fun).(*ast.Ident)
		if !ok {
			return function{}, false
		}
		fn := c.functions[c.pass.TypesInfo.ObjectOf(id)]
		if fn == nil || len(fn.Body.List) != 1 {
			return function{}, false
		}
		ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			return function{}, false
		}
		lit, ok := ast.Unparen(ret.Results[0]).(*ast.FuncLit)
		if !ok {
			return function{}, false
		}
		return c.callback(lit)
	default:
		return function{}, false
	}
	sig, ok := c.pass.TypesInfo.TypeOf(expr).Underlying().(*types.Signature)
	if !ok || sig.Params().Len() != 1 || sig.Results().Len() != 0 || sig.TypeParams().Len() != 0 {
		return function{}, false
	}
	param := sig.Params().At(0)
	ptr, ok := types.Unalias(param.Type()).(*types.Pointer)
	if !ok {
		return function{}, false
	}
	typ, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok || typ.Obj().Pkg() == nil || typ.Obj().Pkg().Path() != "testing" || typ.Obj().Name() != "T" {
		return function{}, false
	}
	return function{param, body}, true
}

// Only calls on the current test handle count. Identically named methods on
// unrelated objects and outer test handles must not leak into a scenario.
func (c *checker) method(call *ast.CallExpr, param types.Object) string {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok || c.pass.TypesInfo.ObjectOf(id) != param {
		return ""
	}
	return sel.Sel.Name
}

type attrs map[string]string

func (c *checker) visit(f function, pos token.Pos, name *value, inherited attrs, env bindings) {
	if c.active[f.body] {
		c.report(pos, "dynamic", "recursive subtest callback cannot be checked")
		return
	}
	c.active[f.body] = true
	defer delete(c.active, f.body)

	meta := attrs{}
	maps.Copy(meta, inherited)
	delete(meta, "title")
	var category string
	if name != nil && name.known {
		var title string
		category, title = SplitName(name.text)
		if category != "" {
			meta["category"] = category
		}
		if title != "" {
			meta["title"] = title
		}
		if name.pos.IsValid() {
			pos = name.pos
		}
	}

	local := map[string]bool{}
	header := true
	group := false
	for _, stmt := range f.body.List {
		if s, ok := stmt.(*ast.ExprStmt); ok {
			if call, ok := s.X.(*ast.CallExpr); ok {
				switch c.method(call, f.param) {
				case "Parallel", "Helper":
					continue
				case "Attr":
					if !header {
						c.late(call)
					}
					c.attribute(call, meta, local, env, category)
					continue
				}
			}
		}
		if d, ok := stmt.(*ast.DeclStmt); ok {
			if decl, ok := d.Decl.(*ast.GenDecl); ok && decl.Tok != token.VAR {
				continue
			}
		}
		header = false
		c.scan(stmt, f.param, meta, env, &group)
	}
	if group {
		return
	}
	c.checkLeaf(pos, name, meta, local, inherited["title"])
}

func (c *checker) checkLeaf(pos token.Pos, name *value, meta attrs, local map[string]bool, parentTitle string) {
	if name != nil && !name.known {
		if !local["title"] || meta["category"] == "" {
			c.report(pos, "dynamic", "subtest name is computed; verify title and category at runtime")
		}
		if !local["title"] {
			meta["title"] = ""
		}
		if _, ok := meta["category"]; !ok {
			meta["category"] = ""
		}
	}
	// A numeric row is meaningful in a named parent scenario, e.g.
	// "Boundary: accept exact prices/4.99". Generic case numbers are not.
	title := meta["title"]
	parameter := !local["title"] && numeric(title) && !placeholder(parentTitle)
	if title != "" && placeholder(title) && !parameter {
		c.report(pos, "title", "non-descriptive scenario title %q", title)
	}
	for _, key := range c.policy.Required {
		if _, ok := meta[key]; !ok {
			c.report(pos, "required", "missing required %q", key)
		}
	}
	for _, key := range c.policy.Recommended {
		if _, ok := meta[key]; !ok {
			c.report(pos, "recommended", "missing recommended %q", key)
		}
	}
}

func (c *checker) late(call *ast.CallExpr) {
	c.report(call.Pos(), "placement", "declare attributes at the start of the test, after optional Helper or Parallel")
}

// scan walks control flow for Run registrations, never entering a closure
// unless it is the callback of the current test's Run.
func (c *checker) scan(stmt ast.Stmt, param types.Object, meta attrs, env bindings, group *bool) {
	ast.Inspect(stmt, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if id, ok := lhs.(*ast.Ident); ok {
					delete(c.tables, c.pass.TypesInfo.ObjectOf(id))
				}
			}
			if x.Tok == token.DEFINE && len(x.Lhs) == 1 && len(x.Rhs) == 1 {
				c.remember(x.Lhs[0], x.Rhs[0])
			}
		case *ast.ValueSpec:
			if len(x.Names) == 1 && len(x.Values) == 1 {
				c.remember(x.Names[0], x.Values[0])
			}
		case *ast.RangeStmt:
			if rows := c.rows(x); len(rows) > 0 {
				for _, row := range rows {
					child := bindings{}
					maps.Copy(child, env)
					child[c.pass.TypesInfo.ObjectOf(x.Value.(*ast.Ident))] = row
					c.scan(x.Body, param, meta, child, group)
				}
				return false
			}
		case *ast.CallExpr:
			switch c.method(x, param) {
			case "Attr":
				c.late(x)
				// Conditional metadata cannot satisfy the unconditional policy.
				c.attribute(x, attrs{}, map[string]bool{}, env, "")
				return false
			case "Run":
				*group = true
				fn, ok := c.callback(x.Args[1])
				if !ok {
					c.report(x.Pos(), "dynamic", "cannot resolve subtest callback; verify metadata at runtime")
					return false
				}
				name := c.stringValue(x.Args[0], env)
				c.visit(fn, x.Pos(), &name, meta, env)
				return false
			}
		}
		return true
	})
}

func (c *checker) attribute(call *ast.CallExpr, meta attrs, local map[string]bool, env bindings, prefix string) {
	key := c.stringValue(call.Args[0], env)
	if !key.known {
		c.report(call.Pos(), "key", "attribute key must be statically known")
		return
	}
	k := key.text
	if !slices.Contains(keys, k) {
		c.report(key.pos, "key", "unknown attribute %q%s", k, suggestion(k))
		return
	}
	if local[k] && k != "tag" {
		c.report(call.Pos(), "duplicate", "duplicate attribute %q", k)
	}
	local[k] = true
	v := c.stringValue(call.Args[1], env)
	meta[k] = v.text
	switch {
	case !v.known:
		c.report(v.pos, "dynamic", "verify computed value of %q at runtime", k)
	case strings.TrimSpace(v.text) == "" || strings.ContainsAny(v.text, "\r\n"):
		c.report(v.pos, "value", "%q must be nonempty and single-line", k)
	case choices[k] != nil && !slices.Contains(choices[k], v.text):
		c.report(v.pos, "value", "invalid %s %q; want one of %s", k, v.text, strings.Join(choices[k], ", "))
	case k == "category" && prefix != "" && v.text != prefix:
		c.report(v.pos, "category", "category %q conflicts with name prefix %q", v.text, prefix)
	}
}

func suggestion(key string) string {
	for _, k := range keys {
		if len(k) != len(key) {
			continue
		}
		diff := 0
		for i := range len(k) {
			if k[i] != key[i] {
				diff++
			}
		}
		if diff == 1 {
			return fmt.Sprintf("; did you mean %q?", k)
		}
	}
	return ""
}

func (c *checker) literal(expr ast.Expr) (string, bool) {
	if v := c.pass.TypesInfo.Types[expr].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v), true
	}
	return "", false
}
