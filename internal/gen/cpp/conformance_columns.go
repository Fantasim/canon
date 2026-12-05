package cppgen

import (
	_ "embed"
	"fmt"
	"strconv"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// showFloatText is the Show overload of an optional Float: its presence and its value at 17 digits (CONFORMANCE.md §7.2).
var (
	//go:embed text/show_float.txt
	showFloatText string
)

// vectorMember is an input's one member, a free constant: a String as an unnamed struct of its
// `const char*` and length, an optional as one of its presence and value (DECISIONS 543).
func (g *gen) vectorMember(in input) string {
	switch text := g.text(in.t); {
	case in.pool != "":
		return "struct { std::size_t at; std::size_t n; }"
	case in.optional && text:
		return optionalTextStruct
	case in.optional:
		return fmt.Sprintf(optionalStructFormat, g.globalVectorType(in.t))
	case text:
		return textStruct
	default:
		return g.vectorType(in.t)
	}
}

// globalVectorType is vectorType written from the global namespace, which no nested member, Show parameter or loop variable hides.
func (g *gen) globalVectorType(t ir.TypeRef) string {
	prev := g.qualify
	g.qualify = true
	defer func() { g.qualify = prev }()
	return g.vectorType(t)
}

// text reports a value the vector holds as a string: a String, or a ref's String key, unless the ref is a table id's enum.
func (g *gen) text(t ir.TypeRef) bool {
	if _, id := g.idEnum(t); id {
		return false
	}
	switch {
	case t.Kind == types.String:
		return true
	case t.Kind == types.Ref && t.Key != nil:
		return g.text(*t.Key)
	default:
		return false
	}
}

// vectorType is a vector value's type: the pure type, a view for a String or a ref's string key, a baked table id's enum (CODEGEN.md §5.8).
func (g *gen) vectorType(t ir.TypeRef) string {
	if id, ok := g.idEnum(t); ok {
		return id
	}
	switch {
	case t.Kind == types.String:
		return cppStringView
	case t.Kind == types.Ref && t.Key != nil:
		return g.vectorType(*t.Key)
	default:
		return g.pureType(t)
	}
}

// cell is the initializer of an input's member for value x, braced for a String or an optional;
// none, or nil for a result under an expected code, is the zero value after a false presence.
func (g *gen) cell(in input, x value.Value) string {
	present, v := !absent(x), g.zeroCell(in.t)
	if present {
		v = g.vectorLit(in.t, x)
	}
	if in.optional {
		v = strconv.FormatBool(present) + listSep + v
	}
	if in.optional || g.text(in.t) {
		return fmt.Sprintf(bracedFormat, v)
	}
	return v
}

// zeroCell is the placeholder of a value no vector reads: a result under an expected code, an absent optional.
func (g *gen) zeroCell(t ir.TypeRef) string {
	if _, id := g.idEnum(t); id {
		return initBraces
	}
	if g.text(t) {
		return g.inForm(pairForm, func() string { return g.strLit("") })
	}
	return zeroLit(t)
}

// vectorLit is a literal of a vector value, a string as its pointer and length; a variant read is its case kind.
func (g *gen) vectorLit(t ir.TypeRef, v value.Value) string {
	if _, none := v.(*value.None); none || t.Kind != types.Variant {
		return g.inForm(pairForm, func() string { return g.literal(t, v) })
	}
	variant, ok := t.Named.(*ir.Variant)
	index := -1
	switch x := v.(type) {
	case *value.CaseKind:
		index = x.Index
	case *value.Record:
		if c, isCase := x.T.(*types.CaseType); isCase {
			index = c.Index
		}
	}
	if !ok || index < 0 || index >= len(variant.Cases) {
		g.fail(fmt.Errorf("%w: variant read without its case at %s", ErrMalformed, g.at))
		return cppInvalid
	}
	return g.kindMember(variant, index)
}

// zeroLit is the placeholder of a value other than a string or a table id.
func zeroLit(t ir.TypeRef) string {
	switch t.Kind {
	case types.Bool:
		return falseLit
	case types.Int, types.Duration:
		return zeroInt
	case types.Float:
		return atWidthZero(t)
	case types.Ref:
		if t.Key != nil {
			return zeroLit(*t.Key)
		}
	default:
	}
	return initBraces
}

// atWidthZero is a float's placeholder: 0.0f in a float member, 0.0 in a double.
func atWidthZero(t ir.TypeRef) string {
	if f32(t) {
		return zeroFloat + float32Suffix
	}
	return zeroFloat
}

// argument is the value the call passes for an input, or the result compared: a view built
// from its pointer and length, an optional from its presence and value.
func (g *gen) argument(in input) string {
	if in.pool != "" {
		return g.listArgument(in)
	}
	m := vectorPrefix + in.field
	v := m
	switch {
	case g.text(in.t):
		v = fmt.Sprintf(viewPairFormat, m)
	case in.optional:
		v = fmt.Sprintf(optionalValueFormat, m)
	}
	if !in.optional {
		return v
	}
	return fmt.Sprintf(optionalArgFormat, m, g.globalVectorType(in.t), v)
}

// printInput is the printf conversion and arguments of an input or the expected result; an
// optional is printed through its Show helper.
func (g *gen) printInput(in input) (spec, arg string) {
	m := vectorPrefix + in.field
	text := g.text(in.t)
	switch {
	case in.pool != "":
		return specString, g.listText(in)
	case in.optional && text:
		return specString, fmt.Sprintf(showTextCallFormat, m)
	case in.optional:
		return specString, fmt.Sprintf(showValueCallFormat, m)
	case text:
		return specView, fmt.Sprintf(sizedArgsFormat, m)
	default:
		return g.printArg(in.t, m)
	}
}

// showHelpers writes one Show overload per type of an optional input, in first-use order:
// the value as printf would write it, or `none`.
func (g *gen) showHelpers(w *writer, sets []vectorSet) {
	seen := map[string]bool{}
	for _, s := range sets {
		for _, in := range s.inputs {
			typ := g.globalVectorType(in.t)
			if !in.optional || seen[typ] {
				continue
			}
			seen[typ] = true
			w.write(g.showHelper(in.t, typ))
			w.blank()
		}
	}
}

// showHelper is the Show overload of an optional of type t, typ in C++: from its presence and value.
func (g *gen) showHelper(t ir.TypeRef, typ string) string {
	switch {
	case g.text(t):
		return showTextLine
	case t.Kind == types.Int || t.Kind == types.Duration:
		return fmt.Sprintf(showIntFormat, typ)
	case t.Kind == types.Float:
		return fmt.Sprintf(showFloatText, typ)
	case t.Kind == types.Bool:
		return fmt.Sprintf(showBoolFormat, typ)
	default:
		return fmt.Sprintf(showNameFormat, typ)
	}
}
