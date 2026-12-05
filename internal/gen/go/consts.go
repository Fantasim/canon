package gogen

import (
	_ "embed"
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/const_decl_format.txt
	constDeclFormat string
	//go:embed text/var_decl_format.txt
	varDeclFormat string
)

// constants writes the public constants: Int and Float typed, lists and maps as functions (§5.1).
func (g *gen) constants() {
	for _, c := range g.p.Consts {
		g.constant(c)
	}
}

func (g *gen) constant(c *ir.Const) {
	defer g.enter(c.Name)()
	name := g.names.ConstName(c)
	g.body.WriteString(docFor(name, c.Doc))
	switch c.Type.Kind {
	case types.List, types.Map:
		g.printf("func %s() %s { return %s }\n\n", name, g.goType(c.Type), g.expr(c.Type, c.V))
	case types.Int, types.Float:
		g.printf("const %s %s = %s\n\n", name, g.goType(c.Type), g.constExpr(c))
	case types.Enum:
		g.printf(g.enumConstFormat(c.Type), name, g.constExpr(c)) // an opaque enum's member is a var (CODEGEN.md §5.2)
	case types.VariantKind:
		g.printf(varDeclFormat, name, g.constExpr(c)) // the kind enum is an opaque struct, so its member is a var (CODEGEN.md §5.2)
	case types.Bool, types.String, types.LitUnion, types.Duration:
		g.printf(constDeclFormat, name, g.constExpr(c))
	default:
		g.failKind(c.Type.Kind)
	}
}

// constExpr is a constant's value; -0.0 has no Go constant.
func (g *gen) constExpr(c *ir.Const) string {
	if f, ok := c.V.(*value.Float); ok && f.V == 0 && math.Signbit(f.V) {
		g.failf(ErrMalformed, "constant %s is -0.0, which Go constants cannot hold", c.Name) // stage E reports it
	}
	return g.expr(c.Type, c.V)
}
