package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

//go:embed text/public_decode.txt
var publicDecodeText string

// typesRefusals refuses in types mode what stage E refuses first: a stored export fn and a computed default (E8014, no data to read), an input field (E8019 InputField: CODEGEN.md §2.2 writes no LoadInputs in this mode).
func (g *gen) typesRefusals() {
	if !g.types() {
		return
	}
	for _, c := range g.declared() {
		fields, fns := c.shape()
		if i := slices.IndexFunc(fns, func(fn *ir.ExportFn) bool { return fn.Kind != ir.FnTranslated }); i >= 0 {
			g.malformed(typesStoredFn, c.canonName()+qnameSep+fns[i].Name) // E8014
		}
		if i := slices.IndexFunc(fields, func(f *ir.Field) bool { return f.Computed }); i >= 0 {
			g.malformed(typesComputed, c.canonName()+qnameSep+fields[i].Name) // E8014
		}
	}
	if len(g.inputs) > 0 {
		g.malformed(typesInputs, g.inputs[0].rec.Name+qnameSep+g.inputs[0].f.Name)
	}
}

// publicDecodeDeclText declares a class's static Decode of both JSON types and its Parse (CODEGEN.md §5.13).
var (
	//go:embed text/public_decode_decl.txt
	publicDecodeDeclText string
)

// publicDecodeDecl declares a record's or variant's static Decode (of an nlohmann::json, then of an nlohmann::ordered_json, DECISIONS 437) and Parse, first in its class (CODEGEN.md §5.13, §7.2).
func (g *gen) publicDecodeDecl(sc *scope, name string) {
	g.fail(sc.add(ir.CppDecode, name))
	g.fail(sc.add(ir.CppParse, name))
	g.h.textf(1, publicDecodeDeclText, name, ir.CppDecode, ir.CppParse)
}

// publicDecoders define each record's and variant's static Decode (twice) and Parse, in class order (CODEGEN.md §2.7, §5.13): a decoder of its own whose paths start at `$`, and no value unless all of the JSON decodes.
func (g *gen) publicDecoders() {
	if !g.types() {
		return
	}
	for _, c := range g.classes {
		if c.cs == nil && c.dependent == nil && c.row == nil {
			name := g.className(c)
			blank := g.blankExpr(name, c.key())
			g.c.printf(publicDecodeText, name, ir.CppDecode, quote(name), quote(dollar), ir.CppParse, blank, g.blankArg(name, c.key())) // the runtime's DecodeOrdered starts from New<T>() for a blankClass (CODEGEN.md §5.14)
		}
	}
}

// fieldDefault is the constant default a types-mode decoder gives f when its key is absent, nil for none or without one (CODEGEN.md §5.13; WIRE.md §5.4).
func (g *gen) fieldDefault(f *ir.Field) value.Value {
	if _, none := f.Default.(*value.None); none || !g.types() {
		return nil
	}
	return f.Default
}

// absentDefault writes the default an absent key takes, and returns the `} else ` the key's read then opens with; "" without a default.
func (g *gen) absentDefault(depth int, obj, key string, l leaf) string {
	if l.def == nil {
		return ""
	}
	g.c.linef(depth, absentOpenFormat, obj, key)
	g.assignDefault(depth+1, l)
	return elseLead
}

// defaultLit is the C++ expression of a constant default v of type t; a list is written with its storage type, so that it assigns a std::optional too (CODEGEN.md §5.1).
func (g *gen) defaultLit(t ir.TypeRef, v value.Value) string {
	switch {
	case ir.HeldApp(t) != nil && present(v):
		g.malformed(dependentDefault, g.at) // E8019 DependentType
		return cppInvalid
	case t.Kind == types.List:
		return g.storage(t) + g.literal(t, v)
	case t.Kind == types.Table:
		return g.literal(t, v)
	}
	return g.element(t, v)
}

// present reports a value a literal writes: not none, and a list holding one.
func present(v value.Value) bool {
	switch x := v.(type) {
	case nil, *value.None:
		return false
	case *value.List:
		return slices.ContainsFunc(x.Elems, present)
	}
	return true
}

// wireKeys are the keys a decoder checks an object's against (strict.go's Keys); none in types mode, which ignores unknown keys (CODEGEN.md §5.13).
func (g *gen) wireKeys(keys []string) []string {
	if g.types() {
		return nil
	}
	return keys
}

// decodeDuration reads a Duration: an integer count of units, or, in types mode, any number that is a whole number of milliseconds (WIRE.md §5.1, §5.13).
func (g *gen) decodeDuration(depth int, src, key string, l leaf) {
	if g.types() {
		g.c.linef(depth, sourceDurationFormat, src, key, l.unit.Millis(), l.dst)
		return
	}
	g.c.linef(depth, decCallFormat, asDuration, src, key, g.shortcutExtra(l), l.dst)
}

// unionMembership refuses a union's text that is no literal nor enum wire (CODEGEN.md §5.13).
func (g *gen) unionMembership(depth int, key, dst string, t ir.TypeRef) {
	e := g.unionEnum(t)
	if e == nil {
		return
	}
	conds := differs(dst, t.Literals)
	if len(e.Members) >= bulkMinElems && g.headerDeclares(e.Pkg) { // its sorted search, not a test per wire (DECISIONS 392)
		conds = append(conds, fmt.Sprintf(notFromWireFormat, g.enumHelpers(e).FromWire, dst))
	} else {
		wires := make([]string, len(e.Members))
		for i, m := range e.Members {
			wires[i] = m.Wire
		}
		conds = append(conds, differs(dst, wires)...)
	}
	g.c.linef(depth, unionCheckFormat, strings.Join(conds, andSep), key, dst)
}

// unionEnum is the enum arm of a union whose membership a loader checks, so which no read shortcut takes; nil otherwise.
func (g *gen) unionEnum(t ir.TypeRef) *ir.Enum {
	if t.Kind != types.LitUnion || t.Elem == nil {
		return nil
	}
	e, _ := t.Elem.Named.(*ir.Enum)
	return e
}
