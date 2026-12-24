package testmeta

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Bind the range variable by object identity, including inside nested subtests.
type bindings map[types.Object]ast.Expr

type value struct {
	text  string
	pos   token.Pos
	known bool
}

func (c *checker) remember(lhs, rhs ast.Expr) {
	id, ok := lhs.(*ast.Ident)
	if !ok {
		return
	}
	if lit, ok := ast.Unparen(rhs).(*ast.CompositeLit); ok {
		c.tables[c.pass.TypesInfo.ObjectOf(id)] = lit
	}
}

func (c *checker) rows(loop *ast.RangeStmt) []ast.Expr {
	id, ok := loop.Value.(*ast.Ident)
	if !ok || id.Name == "_" || loop.Tok != token.DEFINE {
		return nil
	}
	var table *ast.CompositeLit
	switch x := ast.Unparen(loop.X).(type) {
	case *ast.CompositeLit:
		table = x
	case *ast.Ident:
		table = c.tables[c.pass.TypesInfo.ObjectOf(x)]
	}
	if table == nil {
		return nil
	}
	switch c.pass.TypesInfo.TypeOf(table).Underlying().(type) {
	case *types.Slice, *types.Array:
		for _, e := range table.Elts {
			if _, ok := e.(*ast.KeyValueExpr); ok {
				return nil
			}
		}
		return table.Elts
	}
	return nil
}

func (c *checker) stringValue(expr ast.Expr, env bindings) value {
	expr = ast.Unparen(expr)
	if s, ok := c.literal(expr); ok {
		return value{s, expr.Pos(), true}
	}
	switch x := expr.(type) {
	case *ast.Ident:
		if row := env[c.pass.TypesInfo.ObjectOf(x)]; row != nil {
			s, ok := c.literal(row)
			return value{s, row.Pos(), ok}
		}
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		if !ok {
			break
		}
		lit, ok := env[c.pass.TypesInfo.ObjectOf(id)].(*ast.CompositeLit)
		if !ok {
			break
		}
		st, ok := c.pass.TypesInfo.TypeOf(lit).Underlying().(*types.Struct)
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
			} else if i >= st.NumFields() || st.Field(i).Name() != x.Sel.Name {
				continue
			}
			s, ok := c.literal(e)
			return value{s, e.Pos(), ok}
		}
		// An omitted directly declared string field has its zero value.
		for field := range st.Fields() {
			if field.Name() == x.Sel.Name {
				return value{"", lit.Pos(), true}
			}
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			a, b := c.stringValue(x.X, env), c.stringValue(x.Y, env)
			if a.known && b.known {
				return value{a.text + b.text, x.Pos(), true}
			}
		}
	}
	return value{pos: expr.Pos()}
}
