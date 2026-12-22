package cgen

import (
	"fmt"
	"slices"
	"strconv"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// constants writes each constant as a macro, a constant expression with no storage, in declaration order (CODEGEN.md §8a.4 CS-08, §2.7): its doc, then #define pfx_NAME and its literal.
func (g *gen) constants() error {
	for _, c := range g.p.Consts {
		if storedConsts[c.Type.Kind] {
			continue // stored like a value without a container, after the types it names (constValues)
		}
		write, ok := constTexts[c.Type.Kind]
		if !ok {
			return fmt.Errorf(fmtKind, ErrUnbuilt, c.Name, c.Type.Kind)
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

// constValues write each list or map constant like a value without a container, out of line, its elements scalars (CS-04, CS-08).
func (g *gen) constValues() error {
	for _, c := range g.p.Consts {
		if !storedConsts[c.Type.Kind] {
			continue
		}
		if err := g.constValue(c); err != nil {
			return fmt.Errorf(fmtWrap, err, c.Name)
		}
	}
	return nil
}

// constValue writes list or map constant c's accessors (CS-08).
func (g *gen) constValue(c *ir.Const) error {
	for _, t := range []*ir.TypeRef{c.Type.Key, c.Type.Elem} {
		if t != nil && !leafConst[bare(t).Kind] {
			return fmt.Errorf(fmtKind, ErrUnbuilt, c.Name, bare(t).Kind)
		}
	}
	i := slices.IndexFunc(g.lay.Consts, func(v *clayout.Value) bool { return v.Name == c.Name })
	if i < 0 {
		return fmt.Errorf(fmtWrap, errMalformed, c.Name)
	}
	name := g.pl.ConstName(c)
	vb := g.bareBlock(name, g.lay.Consts[i], &ir.Value{Name: c.Name, Type: c.Type, V: c.V}, false)
	if err := g.ownValue(vb); err != nil {
		return err
	}
	vb.h.doc(0, c.Doc)
	w := &walker{g: g, vb: vb, root: name, segs: map[ir.Type]bool{}, named: func(word string) string { return g.pl.Helper(name, word) }}
	if err := w.rootColl(&c.Type); err != nil {
		return err
	}
	g.closeBare(vb)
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

// enumConst is a member's enumerator, another package's by its owner's name (CS-08, CS-16).
func enumConst(g *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.Member](c)
	if err != nil {
		return "", err
	}
	e, ok := c.Type.Named.(*ir.Enum)
	switch {
	case !ok || v.Index < 0 || v.Index >= len(e.Members):
		return "", fmt.Errorf(fmtValue, errMalformed, c.Name, c.Type.Named)
	}
	return g.plan(e).Enumerator(e, e.Members[v.Index]), nil
}

// kindConst is a case's kind enumerator, another package's by its owner's name (CS-08, CS-16).
func kindConst(g *gen, c *ir.Const) (string, error) {
	v, err := valueOf[*value.CaseKind](c)
	if err != nil {
		return "", err
	}
	x, ok := c.Type.Named.(*ir.Variant)
	switch {
	case !ok || v.Index < 0 || v.Index >= len(x.Cases):
		return "", fmt.Errorf(fmtValue, errMalformed, c.Name, c.Type.Named)
	}
	return g.plan(x).KindMember(x, x.Cases[v.Index]), nil
}
