package testmeta

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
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
			newChecker(pass, policy, uniqueReporter(pass)).check()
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
	report    reporter
}

func newChecker(pass *analysis.Pass, policy Policy, report reporter) *checker {
	return &checker{
		pass: pass, policy: policy,
		functions: map[types.Object]*ast.FuncDecl{},
		active:    map[*ast.BlockStmt]bool{},
		report:    report,
	}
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
	if len(tests) == 0 {
		return
	}
	env := indexTables(c.pass.Files, c.pass.TypesInfo)
	for _, fn := range tests {
		if f, ok := c.callback(fn.Name); ok {
			c.visit(f, newScenario(fn.Name.Pos(), c.report), env)
		}
	}
}

func uniqueReporter(pass *analysis.Pass) reporter {
	type diagnostic struct {
		pos           token.Pos
		rule, message string
	}
	seen := make(map[diagnostic]bool)
	return func(pos token.Pos, rule, format string, args ...any) {
		d := diagnostic{pos, rule, fmt.Sprintf(format, args...)}
		if seen[d] {
			return
		}
		seen[d] = true
		pass.Report(analysis.Diagnostic{Pos: pos, Category: rule, Message: d.message})
	}
}

// Resolve the declaration even when type arguments are explicit. An
// indexed variable cannot match a function object in the declaration map.
func (c *checker) declaration(expr ast.Expr) *ast.FuncDecl {
	expr = ast.Unparen(expr)
	switch x := expr.(type) {
	case *ast.IndexExpr:
		expr = ast.Unparen(x.X)
	case *ast.IndexListExpr:
		expr = ast.Unparen(x.X)
	}
	switch x := expr.(type) {
	case *ast.Ident:
		return c.functions[c.pass.TypesInfo.ObjectOf(x)]
	case *ast.SelectorExpr:
		if sel := c.pass.TypesInfo.Selections[x]; sel != nil && sel.Kind() == types.MethodVal {
			return c.functions[sel.Obj().(*types.Func).Origin()]
		}
	}
	return nil
}

// A simple factory exposes its result without evaluating control flow.
func returnedExpr(fn *ast.FuncDecl) ast.Expr {
	if fn == nil || len(fn.Body.List) != 1 {
		return nil
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil
	}
	return ast.Unparen(ret.Results[0])
}

// Match the instantiated signature, but follow the parameter object from
// the declaration: that is the object referenced by identifiers in the body.
func (c *checker) callback(expr ast.Expr) (function, bool) {
	if expr == nil {
		return function{}, false
	}
	info := c.pass.TypesInfo
	expr = ast.Unparen(expr)
	sig, ok := info.TypeOf(expr).Underlying().(*types.Signature)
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
	switch x := expr.(type) {
	case *ast.FuncLit:
		return function{param, x.Body}, true
	case *ast.CallExpr:
		lit, ok := returnedExpr(c.declaration(x.Fun)).(*ast.FuncLit)
		if !ok {
			return function{}, false
		}
		// The factory's instantiated result already matched func(*testing.T).
		// Its literal can still refer to the factory's type parameter.
		original := info.TypeOf(lit).(*types.Signature)
		return function{original.Params().At(0), lit.Body}, true
	}
	fn := c.declaration(expr)
	if fn == nil {
		return function{}, false
	}
	original := info.Defs[fn.Name].Type().(*types.Signature)
	return function{original.Params().At(0), fn.Body}, true
}

type testCall struct {
	name string
	pos  token.Pos
	args []ast.Expr
}

// Normalize method expressions and explicit dereferences before comparing
// the receiver with the current test handle.
func (c *checker) method(call *ast.CallExpr, param types.Object) testCall {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return testCall{}
	}
	recv, args := sel.X, call.Args
	if selection := c.pass.TypesInfo.Selections[sel]; selection != nil && selection.Kind() == types.MethodExpr {
		// A single tuple supplies both the receiver and the arguments. Keep
		// it intact so Run and Attr apply their existing tuple diagnostics.
		if len(args) == 1 && types.Identical(selection.Recv(), param.Type()) {
			if _, tuple := c.pass.TypesInfo.TypeOf(args[0]).(*types.Tuple); tuple {
				return testCall{sel.Sel.Name, call.Pos(), args}
			}
		}
		recv, args = args[0], args[1:]
	}
	recv = ast.Unparen(recv)
	if star, ok := recv.(*ast.StarExpr); ok {
		recv = ast.Unparen(star.X)
	}
	id, ok := recv.(*ast.Ident)
	if !ok || c.pass.TypesInfo.ObjectOf(id) != param {
		return testCall{}
	}
	return testCall{sel.Sel.Name, call.Pos(), args}
}

func (c *checker) visit(f function, s scope, env tableEnv) {
	c.active[f.body] = true
	defer delete(c.active, f.body)

	header := true
	for _, stmt := range f.body.List {
		if expr, ok := stmt.(*ast.ExprStmt); ok {
			if x, ok := ast.Unparen(expr.X).(*ast.CallExpr); ok {
				call := c.method(x, f.param)
				switch call.name {
				case "Parallel", "Helper":
					continue
				case "Attr":
					// An earlier Attr may have registered a subtest in its arguments.
					if !header || s.group {
						c.late(call)
					}
					for _, arg := range call.args {
						c.scan(arg, f.param, s.branch(), env)
					}
					attribute(call, s, env)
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
		c.scan(stmt, f.param, s.branch(), env)
	}
	s.finish(c.policy)
}

func (c *checker) late(call testCall) {
	c.report(call.pos, "placement", "declare attributes at the start of the test, after optional Helper or Parallel")
}

// scan never enters a closure unless it is a callback of this test's Run.
func (c *checker) scan(stmt ast.Node, param types.Object, s scope, env tableEnv) {
	ast.Inspect(stmt, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			if node != stmt {
				c.scan(node, param, s.branch(), env)
				return false
			}
		case *ast.RangeStmt:
			if c.expand(x, env, func(child tableEnv) { c.scan(x.Body, param, s.branch(), child) }) {
				c.scan(x.X, param, s, env)
				return false
			}
		case *ast.CallExpr:
			call := c.method(x, param)
			switch call.name {
			case "Attr":
				c.late(call)
				attribute(call, s, env)
			case "Run":
				c.run(call, s, env)
			}
		}
		return true
	})
}

func (c *checker) run(call testCall, s scope, env tableEnv) {
	// A tuple has no separate callback expression.
	var callback ast.Expr
	where := call.pos
	bodyEnv := env
	if len(call.args) == 2 {
		callback = ast.Unparen(call.args[1])
		for callback != nil {
			src, ok := bodyEnv.source(callback)
			if !ok {
				break
			}
			callback, where, bodyEnv = src.expr, src.pos, src.outer
		}
	}
	fn, ok := c.callback(callback)
	if !ok {
		s.unresolved(where, "cannot resolve subtest callback; verify metadata at runtime")
		return
	}
	if c.active[fn.body] {
		s.unresolved(where, "recursive subtest callback cannot be checked")
		return
	}
	// Only a function literal captures the loops at its declaration.
	if _, closure := callback.(*ast.FuncLit); !closure {
		bodyEnv.current = nil
	}
	c.visit(fn, s.subtest(env.stringValue(call.args[0])), bodyEnv)
}

func attribute(call testCall, s scope, env tableEnv) {
	// A tuple supplies both arguments but has no separate key or value expression.
	if len(call.args) != 2 {
		s.computedKey(call.pos)
		return
	}
	key, expr := env.stringValue(call.args[0]), call.args[1]
	// A rejected key makes the value irrelevant to table expansion.
	s.attribute(call.pos, key, func() value { return env.stringValue(expr) })
}
