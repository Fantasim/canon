package tsgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// template concatenates text and interpolations: strings, integers in decimal, enums by Canon name, Floats, Float32s and Durations in their canonical text, each with its format spec (CONFORMANCE.md §2.2, §3; STDLIB.md §9; ADR-0027 §10.1).
func (t *tr) template(x *ir.Template) string {
	var terms []string
	for _, p := range x.Parts {
		if p.Text != "" {
			terms = append(terms, quote(p.Text))
		}
		if p.X != nil {
			terms = append(terms, t.interpolation(p.X, p.Spec))
		}
	}
	if len(terms) == 0 {
		return emptyString
	}
	return strings.Join(terms, plusSep)
}

// interpolation is a value as a string: its digits (STDLIB.md §9.5 step 1), then canonSpec for `,`, `+` and a width (steps 2-4); a bare `.N` is the digits alone.
func (t *tr) interpolation(x ir.PExpr, s *ir.FormatSpec) string {
	text := t.digits(x, s)
	if s == nil || (!s.Plus && !s.Comma && s.Width == 0) {
		return text
	}
	args := []string{text, strconv.FormatBool(s.Plus), strconv.FormatBool(s.Comma), strconv.FormatBool(s.Zero), strconv.Itoa(s.Width)}
	return fmt.Sprintf(callFormat, t.g.helper(canonSpecName), strings.Join(args, listSep))
}

// digits is the text of x before `,`, the sign and the padding: an enum by its Names, an integer in decimal, `x`/`X` or with `.N`, a Float by `String` or canonF32Text (its static type) or with `.N`, a Duration as a literal; a @ts(bigint) fn's integers and Durations are bigints, written by the …Big units.
func (t *tr) digits(x ir.PExpr, s *ir.FormatSpec) string {
	spec := s
	if spec == nil {
		spec = &ir.FormatSpec{Decimals: ir.NoDecimals}
	}
	switch typ := x.Type(); typ.Kind {
	case types.Int:
		return t.intDigits(x, spec)
	case types.Float:
		return t.floatDigits(x, typ.Bits == float32Bits, spec.Decimals)
	case types.Bool: // CONFORMANCE.md §3, DECISIONS 646: `true`/`false`, a string whatever the neighbours
		return fmt.Sprintf(callFormat, stringFn, t.expr(x))
	case types.Duration:
		return fmt.Sprintf(callFormat, t.g.helper(t.pick(canonDurationTextName)), t.expr(x))
	case types.Enum:
		e, _ := typ.Named.(*ir.Enum)
		if e == nil || t.g.open(e) { // E8019 OpenEnumFn refuses a translated fn that reads an opened enum (DECISIONS 365)
			t.g.failf(ErrMalformed, malformedDecl, t.g.at)
			return tsUndefined
		}
		return fmt.Sprintf(indexOfFormat, t.g.namesConst(e), t.expr(x))
	default:
		return t.operand(x)
	}
}

// pick is the number helper's name, or the bigint twin's (suffix Big) in a @ts(bigint) fn.
func (t *tr) pick(number string) string {
	if t.fn.BigInt {
		return number + bigHelperSuffix
	}
	return number
}

// intDigits is an integer in hexadecimal (`x`, `X`), in decimal with `.N` zeros, or in decimal.
func (t *tr) intDigits(x ir.PExpr, s *ir.FormatSpec) string {
	switch {
	case s.Hex:
		return fmt.Sprintf(call2Format, t.g.helper(t.pick(canonHexName)), t.expr(x), strconv.FormatBool(s.Upper))
	case s.Decimals != ir.NoDecimals:
		return fmt.Sprintf(call2Format, t.g.helper(t.pick(canonIntFixedName)), t.expr(x), strconv.Itoa(s.Decimals))
	}
	return fmt.Sprintf(callFormat, stringFn, t.expr(x))
}

// floatDigits is a Float with `.N` decimals (decimals ≥ 0), else its canonical text: `String(x)`, canonF32Text for a static Float32.
func (t *tr) floatDigits(x ir.PExpr, f32 bool, decimals int) string {
	switch {
	case decimals != ir.NoDecimals:
		return fmt.Sprintf(call2Format, t.g.helper(canonFixedName), t.expr(x), strconv.Itoa(decimals))
	case f32:
		return fmt.Sprintf(callFormat, t.g.helper(canonF32TextName), t.expr(x))
	}
	return fmt.Sprintf(callFormat, stringFn, t.expr(x))
}
