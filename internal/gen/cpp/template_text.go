package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// stringOf is an interpolated value as a std::string: its canonical text (STDLIB.md §9.1-§9.3), then its format spec (§9.5; CONFORMANCE.md §2.2, §3).
func (g *gen) stringOf(p ir.TemplatePart, v string) string {
	ty := p.X.Type()
	var text string
	switch ty.Kind {
	case types.Int:
		text = intText(p.Spec, v)
	case types.Float:
		text = floatText(p.Spec, ty.Bits == float32Bits, v)
	case types.Duration:
		text = fmt.Sprintf(durationTextFmt, v)
	case types.Enum:
		return fmt.Sprintf(stringOfFormat, fmt.Sprintf(helperFormat, ir.CppToName, v))
	case types.Bool:
		return g.showText(ty, fmt.Sprintf(parenFormat, v)) // the operand's own ?: must not join the text's (CONFORMANCE.md §2.2, DECISIONS 646)
	case types.Ref:
		return g.showText(ty, v) // true or false; a table's id by its key: ToWire of an enum class id, the std::string id itself (CONFORMANCE.md §2.2, DECISIONS 646)
	default:
		return fmt.Sprintf(stringOfFormat, v)
	}
	return withSpec(p.Spec, text)
}

// intText is an integer's digits: hexadecimal, with N decimals, or plain (STDLIB.md §9.5).
func intText(s *ir.FormatSpec, v string) string {
	switch {
	case s != nil && s.Hex:
		return fmt.Sprintf(hexTextFormat, v, s.Upper)
	case s != nil && s.Decimals != ir.NoDecimals:
		return fmt.Sprintf(intTextFormat, v, s.Decimals)
	}
	return fmt.Sprintf(toStringFormat, v)
}

// floatText is a Float's canonical text, or its `.N` text, by its static width (STDLIB.md §9.1, §9.2, §9.5).
func floatText(s *ir.FormatSpec, narrow bool, v string) string {
	switch {
	case s != nil && s.Decimals != ir.NoDecimals && narrow:
		return fmt.Sprintf(fixed32TextCast, v, s.Decimals)
	case s != nil && s.Decimals != ir.NoDecimals:
		return fmt.Sprintf(fixedTextFormat, v, s.Decimals)
	case narrow:
		return fmt.Sprintf(float32TextCast, v)
	}
	return fmt.Sprintf(floatTextFormat, v)
}

// withSpec applies `,`, `+`, the width and `0` to a digits text; a bare `.N` or no spec leaves it (D-FPTEXT).
func withSpec(s *ir.FormatSpec, text string) string {
	if s == nil || (!s.Plus && !s.Comma && s.Width == 0) {
		return text
	}
	return fmt.Sprintf(formatSpecFormat, text, s.Plus, s.Comma, s.Zero, s.Width)
}
