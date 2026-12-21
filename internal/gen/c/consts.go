package cgen

import (
	"fmt"
	"strconv"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// constants writes each constant as a macro, a constant expression with no storage, in declaration order (CODEGEN.md §8a.4 CS-08, §2.7): its doc, then #define pfx_NAME and its literal.
func (g *gen) constants() error {
	for _, c := range g.p.Consts {
		write, ok := constTexts[c.Type.Kind]
		if !ok {
			return fmt.Errorf(fmtKind, ErrUnbuilt, c.Name, c.Type.Kind) // a list or map constant is stored, CS-08
		}
		text, err := write(g, c)
		if err != nil {
			return fmt.Errorf(fmtWrap, err, c.Name)
		}
		g.h.doc(0, c.Doc)
		g.h.line(0, cppruntime.DefineFormat, g.pl.ConstName(c), text)
		g.h.blank()
	}
	return nil
}

// valueOf is a constant's value as T, or malformed IR.
func valueOf[T value.Value](c *ir.Const) (T, error) {
	v, ok := c.V.(T)
	if !ok {
		return v, fmt.Errorf(fmtValue, errMalformed, c.Name, c.V)
	}
	return v, nil
}

func boolConst(_ *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.Bool](c)
	if err != nil {
		return "", err
	}
	return strconv.FormatBool(v.V), nil
}

func intConst(_ *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.Int](c)
	if err != nil {
		return "", err
	}
	return intMacro(width(c.Type), c.Type.Signed, v.V), nil
}

func floatConst(_ *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.Float](c)
	if err != nil {
		return "", err
	}
	return hexFloat(v.V, width(c.Type))
}

func stringConst(_ *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.Str](c)
	if err != nil {
		return "", err
	}
	return quote(v.V, true), nil
}

// durationConst is a Duration's milliseconds (CS-07).
func durationConst(_ *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.Dur](c)
	if err != nil {
		return "", err
	}
	return intMacro(bits64, true, v.Ms), nil
}

// enumConst is a member's enumerator; another package's enum, whose names carry its own prefix, is not written here.
func enumConst(g *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.Member](c)
	if err != nil {
		return "", err
	}
	e, ok := c.Type.Named.(*ir.Enum)
	switch {
	case !ok || v.Index < 0 || v.Index >= len(e.Members):
		return "", fmt.Errorf(fmtValue, errMalformed, c.Name, c.Type.Named)
	case e.Pkg != g.p.Name:
		return "", fmt.Errorf(fmtForeign, ErrUnbuilt, c.Name, e.Name, e.Pkg)
	}
	return g.pl.Enumerator(e, e.Members[v.Index]), nil
}

// kindConst is a case's kind enumerator (CS-08).
func kindConst(g *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.CaseKind](c)
	if err != nil {
		return "", err
	}
	x, ok := c.Type.Named.(*ir.Variant)
	switch {
	case !ok || v.Index < 0 || v.Index >= len(x.Cases):
		return "", fmt.Errorf(fmtValue, errMalformed, c.Name, c.Type.Named)
	case x.Pkg != g.p.Name:
		return "", fmt.Errorf(fmtForeign, ErrUnbuilt, c.Name, x.Name, x.Pkg)
	}
	return g.pl.KindMember(x, x.Cases[v.Index]), nil
}
