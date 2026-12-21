package cgen

import (
	"fmt"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// bounds writes the bound constants of each record's and case's fields, in declaration order, where C declares a type's view (CODEGEN.md §5.15, §2.7, §8a.4 CS-08): T19's text, then the macro pfx_<T>_k<F>Min, Max or End.
func (g *gen) bounds() error {
	for _, t := range g.p.Types {
		switch x := t.(type) {
		case *ir.Record:
			if err := g.classBounds(x, x.Fields); err != nil {
				return err
			}
		case *ir.Variant:
			if err := g.caseBounds(x); err != nil {
				return err
			}
		}
	}
	return nil
}

// caseBounds writes the bound constants of each case's fields.
func (g *gen) caseBounds(v *ir.Variant) error {
	for _, c := range v.Cases {
		if err := g.classBounds(c, c.Fields); err != nil {
			return err
		}
	}
	return nil
}

// classBounds writes the bound constants of class's fields.
func (g *gen) classBounds(class any, fields []*ir.Field) error {
	for _, f := range fields {
		for _, b := range ir.FieldBounds(f) {
			text, err := boundValue(b)
			if err != nil {
				return fmt.Errorf(fmtWrap, err, f.Name)
			}
			g.h.doc(0, fmt.Sprintf(boundDoc, ir.BoundSideSentence(b.Side), ir.BoundSubject(f, b), ir.RangeText(b.Level)))
			g.h.line(0, cppruntime.DefineFormat, g.pl.BoundName(class, f, b), text)
			g.h.blank()
		}
	}
	return nil
}

// boundValue is the folded bound as it is, as C++'s bound constant holds it (§5.15, DECISIONS 535): an Int or a length INT64_C, a Duration its milliseconds, a Float a binary64 hex float of a value of its level's width.
func boundValue(b ir.BoundConst) (string, error) {
	switch b.Kind {
	case types.Float:
		level := bits64
		if b.Level != nil && b.Level.Kind == types.Float {
			level = width(*b.Level)
		}
		if !ir.ExactAt(b.Limit.F, level) {
			return "", fmt.Errorf(fmtFloat, errMalformed, b.Limit.F, level)
		}
		return hexFloat(b.Limit.F, bits64)
	default:
		return intMacro(bits64, true, b.Limit.I), nil
	}
}
