package testmeta

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/types/typeutil"
)

func (env tableEnv) stringCall(call *ast.CallExpr) (value, bool) {
	unknown := value{pos: call.Pos()}
	if env.info.Types[call.Fun].IsType() && len(call.Args) == 1 {
		// A conversion between string types preserves the bytes even if
		// the source type defines String. A rune or byte slice does not.
		if types.Identical(env.info.TypeOf(call.Args[0]).Underlying(), types.Typ[types.String]) {
			return env.stringPart(call.Args[0])
		}
		return unknown, true
	}
	fn, ok := typeutil.Callee(env.info, call).(*types.Func)
	if !ok || fn.FullName() != "fmt.Sprintf" || call.Ellipsis.IsValid() {
		return unknown, true
	}
	format, ok := env.literal(call.Args[0])
	if !ok {
		return unknown, true
	}

	args := call.Args[1:]
	var text strings.Builder
	result := value{pos: call.Pos(), known: true}
	for {
		before, after, found := strings.Cut(format, "%")
		text.WriteString(before)
		if !found {
			break
		}
		if after == "" {
			return unknown, true
		}
		verb := after[0]
		format = after[1:]
		if verb == '%' {
			text.WriteByte('%')
			continue
		}
		if len(args) == 0 {
			return unknown, true
		}
		arg := args[0]
		args = args[1:]
		// Named types can implement fmt.Formatter, fmt.Stringer or error.
		typ, basic := types.Unalias(env.info.TypeOf(arg)).(*types.Basic)
		var part value
		var shared bool
		switch {
		case basic && verb == 's' && typ.Info()&types.IsString != 0:
			part, shared = env.stringPart(arg)
		case basic && verb == 'd' && typ.Info()&types.IsInteger != 0:
			part, shared = env.scalarPart(arg, "0")
		case basic && verb == 't' && typ.Info()&types.IsBoolean != 0:
			part, shared = env.scalarPart(arg, "false")
		default:
			return unknown, true
		}
		if shared {
			return part, true
		}
		if env.info.Types[arg].Value == nil {
			result.pos = part.pos
		}
		result.known = result.known && part.known
		text.WriteString(part.text)
	}
	if len(args) != 0 {
		return unknown, true
	}
	result.text = text.String()
	return result, false
}

func (env tableEnv) scalarPart(expr ast.Expr, zero string) (value, bool) {
	if v := env.info.Types[expr].Value; v != nil && (v.Kind() == constant.Int || v.Kind() == constant.Bool) {
		return value{v.ExactString(), expr.Pos(), true}, false
	}
	if src, ok := env.source(expr); ok {
		if src.expr == nil {
			return value{zero, src.pos, true}, false
		}
		v, _ := src.outer.scalarPart(src.expr, zero)
		return v, false
	}
	return value{pos: expr.Pos()}, true
}
