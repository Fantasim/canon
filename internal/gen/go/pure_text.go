package gogen

import (
	"fmt"
	"strconv"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// stringOf is an interpolated value v as a string: its canonical text (STDLIB.md §9.1-§9.3) as CONFORMANCE.md §3's template row says, then the steps of its format spec (STDLIB.md §9.5).
func (g *gen) stringOf(p ir.TemplatePart, v string) string {
	text := g.digitsOf(p, v)
	s := p.Spec
	if s == nil || !s.Plus && !s.Comma && s.Width <= 0 {
		return text
	}
	return g.rtCall(textHelper.spec, text, strconv.FormatBool(s.Plus), strconv.FormatBool(s.Comma), strconv.FormatBool(s.Zero), strconv.Itoa(s.Width))
}

// digitsOf is the text before `,`, the sign and the width: the canonical text, or a spec's `x`/`X` or `.N` (STDLIB.md §9.5 step 1).
func (g *gen) digitsOf(p ir.TemplatePart, v string) string {
	t, s := p.X.Type(), p.Spec
	switch {
	case t.Kind == types.Int && s != nil && s.Hex:
		return g.rtCall(textHelper.hex, v, strconv.FormatBool(s.Upper))
	case t.Kind == types.Int && s != nil && s.Decimals >= 0:
		return g.rtCall(textHelper.ints, v, strconv.Itoa(s.Decimals))
	case t.Kind == types.Float && s != nil && s.Decimals >= 0:
		return g.rtCall(textHelper.fixed, widened(p.X, v), strconv.Itoa(s.Decimals))
	}
	return g.canonText(t, v)
}

// canonText is the canonical text of v of type t.
func (g *gen) canonText(t ir.TypeRef, v string) string {
	switch {
	case t.Kind == types.Int:
		return fmt.Sprintf(formatIntFormat, g.use(strconvPkg, strconvPkg), v)
	case t.Kind == types.Enum:
		return v + dot + ir.GoString + callSuffix
	case t.Kind == types.Bool:
		return fmt.Sprintf(formatBoolFormat, g.use(strconvPkg, strconvPkg), v)
	case t.Kind == types.Ref:
		return g.refText(t, v)
	case f32(t):
		return g.rtCall(textHelper.float32, v)
	case t.Kind == types.Float:
		return g.rtCall(textHelper.float, v)
	case t.Kind == types.Duration:
		return g.rtCall(textHelper.duration, v)
	}
	return v
}

// refText is a table ref's key as text, by its id type: a struct id's String(), a string id converted; never its code (CONFORMANCE.md §2.2, DECISIONS 646).
func (g *gen) refText(t ir.TypeRef, v string) string {
	if !ir.IsTableRef(t.Ref) {
		g.failf(ErrMalformed, noTableRefFormat, g.at)
		return v
	}
	if g.stringIDRef(t.Ref) {
		return goString + lparen + v + rparen
	}
	return v + dot + ir.GoString + callSuffix
}

// widened is v, the Go text of x, as a float64: a Float32 converts, exactly; a Float32 literal first becomes a typed float32 constant, so the binary32 value is widened, never the untyped constant (DECISIONS 535).
func widened(x ir.PExpr, v string) string {
	if !f32(x.Type()) {
		return v
	}
	return goFloat64 + lparen + typedLit(x, v) + rparen
}
