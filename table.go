package testmeta

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

type value struct {
	text  string
	pos   token.Pos
	known bool
}

type tableIndex struct {
	info    *types.Info
	tables  map[types.Object]*ast.CompositeLit
	copies  map[types.Object]types.Object
	changed map[types.Object]bool
}

type tableEnv struct {
	*tableIndex
	current *binding
}

// Each row is evaluated in the enclosing loop's environment. A nil expression
// represents an omitted element, whose zero value comes from the table.
type binding struct {
	object types.Object
	rowSource
	used bool
}

func (env tableEnv) row(id *ast.Ident) *binding {
	// A loop capture such as tc := tc creates a new object. Follow only
	// unchanged copies, keeping the original row's source position.
	obj := env.info.Uses[id]
	for env.copies[obj] != nil && !env.changed[obj] {
		obj = env.copies[obj]
	}
	for b := env.current; b != nil; b = b.outer.current {
		if b.object == obj {
			b.used = true
			// A nested literal can contain an entire enclosing row.
			if src, ok := b.expr.(*ast.Ident); ok && b.outer.current != nil {
				if original := b.outer.row(src); original != nil {
					return original
				}
			}
			return b
		}
	}
	return nil
}

// Index by declaration, not scan order: tables may live in other files.
// Resolve direct ranges and simple reads, but discard tables and range
// variables that are written to or whose addresses escape.
func indexTables(files []*ast.File, info *types.Info) tableEnv {
	env := tableEnv{tableIndex: &tableIndex{
		info:    info,
		tables:  map[types.Object]*ast.CompositeLit{},
		copies:  map[types.Object]types.Object{},
		changed: map[types.Object]bool{},
	}}
	reads := map[*ast.Ident]bool{}
	read := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			reads[id] = true
		}
	}
	markWritten := func(e ast.Expr) {
		for e != nil {
			switch x := ast.Unparen(e).(type) {
			case *ast.IndexExpr:
				// A slice field points outside the row. Direct indexing of
				// the table itself (rows[i]) can still change its contents.
				switch info.TypeOf(x.X).Underlying().(type) {
				case *types.Array:
				case *types.Slice:
					if _, direct := ast.Unparen(x.X).(*ast.Ident); !direct {
						return
					}
				default:
					return
				}
				e = x.X
			case *ast.SelectorExpr:
				if sel := info.Selections[x]; sel != nil && sel.Indirect() {
					return
				}
				e = x.X
			case *ast.Ident:
				if obj := info.Uses[x]; obj != nil {
					env.changed[obj] = true
				}
				return
			default:
				return
			}
		}
	}
	remember := func(lhs ast.Expr, rhs ast.Expr) {
		id, ok := lhs.(*ast.Ident)
		if !ok || id.Name == "_" || info.Defs[id] == nil {
			return
		}
		switch x := ast.Unparen(rhs).(type) {
		case *ast.CompositeLit:
			env.tables[info.Defs[id]] = x
		case *ast.Ident:
			env.copies[info.Defs[id]] = info.Uses[x]
		}
	}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.RangeStmt:
				read(x.X)
				if x.Tok == token.ASSIGN {
					markWritten(x.Key)
					markWritten(x.Value)
				}
			case *ast.IndexExpr:
				read(x.X)
			case *ast.SelectorExpr:
				// Method values can implicitly take the receiver's address,
				// even when the call happens later through a saved function.
				if sel := info.Selections[x]; sel != nil && sel.Kind() == types.MethodVal && !sel.Indirect() {
					recv := sel.Obj().Type().(*types.Signature).Recv()
					if _, pointer := types.Unalias(recv.Type()).(*types.Pointer); pointer {
						markWritten(x.X)
					}
				}
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					markWritten(x.X)
				}
			case *ast.IncDecStmt:
				markWritten(x.X)
			case *ast.CallExpr:
				if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok && len(x.Args) == 1 {
					if fn, ok := info.Uses[id].(*types.Builtin); ok && (fn.Name() == "len" || fn.Name() == "cap") {
						read(x.Args[0])
					}
				}
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					markWritten(lhs)
				}
				if x.Tok == token.DEFINE && len(x.Lhs) == len(x.Rhs) {
					for i, lhs := range x.Lhs {
						remember(lhs, x.Rhs[i])
					}
				}
			case *ast.ValueSpec:
				if len(x.Names) == len(x.Values) {
					for i, id := range x.Names {
						remember(id, x.Values[i])
					}
				}
			}
			return true
		})
	}
	if len(env.tables) == 0 {
		return env
	}
	for id, obj := range info.Uses {
		if !reads[id] || env.changed[obj] {
			delete(env.tables, obj)
		}
	}
	return env
}

func (c *checker) expand(loop *ast.RangeStmt, env tableEnv, visit func(tableEnv)) bool {
	id, ok := loop.Value.(*ast.Ident)
	if !ok || id.Name == "_" || loop.Tok != token.DEFINE {
		return false
	}
	obj := env.info.Defs[id]
	if env.changed[obj] {
		return false
	}
	var table *ast.CompositeLit
	switch x := ast.Unparen(loop.X).(type) {
	case *ast.CompositeLit:
		table = x
	case *ast.Ident:
		table = env.tables[env.info.ObjectOf(x)]
	case *ast.CallExpr:
		fn := c.declaration(x.Fun)
		if fn != nil && fn.Recv == nil && fn.Type.Params.NumFields() == 0 {
			table, _ = returnedExpr(fn).(*ast.CompositeLit)
		}
	}
	if table == nil {
		return false
	}
	var length int64
	switch t := env.info.TypeOf(table).Underlying().(type) {
	case *types.Array:
		length = t.Len()
	case *types.Slice:
	default:
		return false
	}
	row := &binding{object: obj, rowSource: rowSource{outer: env}}
	env.current = row
	var index int64
	for _, e := range table.Elts {
		if pair, ok := e.(*ast.KeyValueExpr); ok {
			index, _ = constant.Int64Val(env.info.Types[pair.Key].Value)
			e = pair.Value
		}
		index++
		length = max(length, index)
		row.expr, row.pos = ast.Unparen(e), e.Pos()
		visit(env)
		// Only metadata evaluation reads a binding. If the first traversal
		// never read it, all remaining iterations would be identical.
		if !row.used {
			return true
		}
	}
	// All holes have the same value and location, even in a huge sparse array.
	if length > int64(len(table.Elts)) {
		row.expr, row.pos = nil, table.Pos()
		visit(env)
	}
	return true
}

// A field or element is evaluated where its literal was declared. A nil
// expression is an implicit zero, including a missing keyed field.
type rowSource struct {
	expr  ast.Expr
	pos   token.Pos
	outer tableEnv
}

func (env tableEnv) source(expr ast.Expr) (rowSource, bool) {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		if row := env.row(x); row != nil {
			return row.rowSource, true
		}
	case *ast.SelectorExpr:
		id, ok := ast.Unparen(x.X).(*ast.Ident)
		sel := env.info.Selections[x]
		if !ok || sel == nil || sel.Kind() != types.FieldVal || len(sel.Index()) != 1 {
			break
		}
		row := env.row(id)
		if row == nil {
			break
		}
		if _, ok := row.object.Type().Underlying().(*types.Struct); !ok {
			break
		}
		if row.expr == nil {
			return row.rowSource, true
		}
		lit, ok := row.expr.(*ast.CompositeLit)
		if !ok {
			break
		}
		for i, e := range lit.Elts {
			if pair, ok := e.(*ast.KeyValueExpr); ok {
				key, ok := pair.Key.(*ast.Ident)
				if !ok || key.Name != x.Sel.Name {
					continue
				}
				e = pair.Value
			} else if i != sel.Index()[0] {
				continue
			}
			return rowSource{ast.Unparen(e), e.Pos(), row.outer}, true
		}
		return rowSource{nil, lit.Pos(), row.outer}, true
	}
	return rowSource{}, false
}

func (env tableEnv) stringValue(expr ast.Expr) value {
	v, _ := env.stringPart(expr)
	return v
}

// The flag identifies an unresolved expression outside the table. Such
// expressions have one source location shared by every row.
func (env tableEnv) stringPart(expr ast.Expr) (value, bool) {
	expr = ast.Unparen(expr)
	if s, ok := env.literal(expr); ok {
		return value{s, expr.Pos(), true}, false
	}
	if src, ok := env.source(expr); ok {
		if src.expr == nil {
			return value{"", src.pos, true}, false
		}
		return src.outer.stringValue(src.expr), false
	}
	if call, ok := expr.(*ast.CallExpr); ok {
		return env.stringCall(call)
	}
	if x, ok := expr.(*ast.BinaryExpr); ok && x.Op == token.ADD {
		a, sharedA := env.stringPart(x.X)
		b, sharedB := env.stringPart(x.Y)
		if sharedB {
			return b, true
		}
		if sharedA {
			return a, true
		}
		// Among row fields the rightmost nonconstant part identifies the row.
		pos := b.pos
		if _, ok := env.literal(x.Y); ok {
			pos = a.pos
		}
		if !a.known || !b.known {
			return value{pos: pos}, false
		}
		return value{a.text + b.text, pos, true}, false
	}
	return value{pos: expr.Pos()}, true
}

func (env tableEnv) literal(expr ast.Expr) (string, bool) {
	if v := env.info.Types[expr].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v), true
	}
	return "", false
}
