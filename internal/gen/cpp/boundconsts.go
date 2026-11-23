package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// boundConsts writes the bound constants of the fields a class writes, at the start of its public members (CODEGEN.md §5.15, DECISIONS 400).
func (g *gen) boundConsts(c class, fields []*ir.Field) {
	for _, f := range fields {
		if f.Optional && f.Type.Kind == types.Never || f.Input != nil && c.rec == nil {
			continue
		}
		for _, b := range ir.FieldBounds(f) {
			g.h.linef(1, boundDocFormat, ir.BoundSideSentence(b.Side), ir.BoundSubject(f, b), ir.RangeText(b.Level))
			g.h.linef(1, boundDeclFormat, g.boundType(b), g.pl.BoundName(f, b), g.boundValue(b))
		}
	}
}

// boundType is the C++ type of a bound constant: int64_t, double or std::chrono::milliseconds (CODEGEN.md §5.15).
func (g *gen) boundType(b ir.BoundConst) string {
	switch b.Kind {
	case types.Float:
		return cppDouble
	case types.Duration:
		return cppMillis
	default:
		return cppInt64
	}
}

// boundValue is the folded bound as it is, never shifted or clamped; a float one a value of its level's width, written with binary64 digits (CODEGEN.md §5.15, DECISIONS 535).
func (g *gen) boundValue(b ir.BoundConst) string {
	switch b.Kind {
	case types.Float:
		return g.boundText(b.Limit.F, levelWidth(b))
	case types.Duration:
		return fmt.Sprintf(boundMillisFormat, intLit(b.Limit.I))
	default:
		return intLit(b.Limit.I)
	}
}

// levelWidth is the float width of a bound constant's level, binary64 when it names none.
func levelWidth(b ir.BoundConst) int {
	if b.Level == nil {
		return bits64
	}
	return floatWidth(*b.Level)
}
