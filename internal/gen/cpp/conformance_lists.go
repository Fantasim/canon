package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// pool is a list input's constexpr array of elements, k<Fn><Input>Pool: every vector's list in vector order (CONFORMANCE.md §7.2; DECISIONS 528 (D-STRUCTVEC), 543 (D-CPPCONFTABLE)).
type pool struct {
	items []string
}

// poolCell is a list input's member, the offset and length of its elements, which it appends to the pool.
func (g *gen) poolCell(in input, x value.Value, pools map[string]*pool) string {
	l, ok := x.(*value.List)
	if !ok {
		g.fail(fmt.Errorf("%w: a vector of %s without a list for %s", ErrMalformed, g.at, in.name))
		return cppInvalid
	}
	p := pools[in.pool]
	if p == nil {
		p = &pool{}
		pools[in.pool] = p
	}
	at := len(p.items)
	elem := g.listElem(in)
	for _, e := range l.Elems {
		if g.text(elem) {
			p.items = append(p.items, fmt.Sprintf(bracedFormat, g.vectorLit(elem, e)))
		} else {
			p.items = append(p.items, g.vectorLit(elem, e))
		}
	}
	return fmt.Sprintf("{%d, %d}", at, len(l.Elems))
}

// writePool writes a pool, a String's elements as their pointer and length; an array of no element being no C++, an empty pool holds one placeholder no vector reads.
func (g *gen) writePool(w *writer, in input, p *pool) {
	elem := g.listElem(in)
	items := []string{g.zeroCell(elem)}
	if g.text(elem) {
		items[0] = fmt.Sprintf(bracedFormat, items[0])
	}
	if p != nil && len(p.items) > 0 {
		items = p.items
	}
	typ := textStruct
	if !g.text(elem) {
		typ = g.globalVectorType(elem)
	}
	w.printf(arrayOpenFormat, typ, in.pool)
	line := ""
	for _, it := range items {
		it += comma
		switch {
		case line == "":
			line = it
		case len(indentUnit)+len(line)+len(space)+len(it) > callColumns:
			w.lineAt(1, line)
			line = it
		default:
			line += space + it
		}
	}
	w.lineAt(1, line)
	w.line(closeClass)
	w.blank()
}

// listArgument is the list the loop builds from the pool for the call: a std::vector of the getter element type, a String's elements copied from their pointer and length.
func (g *gen) listArgument(in input) string {
	m := vectorPrefix + in.field
	elem := g.listElem(in)
	if g.text(elem) {
		return fmt.Sprintf("[&]() { std::vector<std::string> l; for (std::size_t i = %[1]s.at; i < %[1]s.at + %[1]s.n; ++i) { l.emplace_back(%[2]s[i].p, %[2]s[i].n); } return l; }()", m, in.pool)
	}
	prev := g.qualify
	g.qualify = true
	vec := fmt.Sprintf(vectorFormat, g.storage(elem))
	g.qualify = prev
	return fmt.Sprintf("%[1]s(%[2]s + %[3]s.at, %[2]s + %[3]s.at + %[3]s.n)", vec, in.pool, m)
}

// listText is a list input as failures print it, `[e1, e2]`.
func (g *gen) listText(in input) string {
	m := vectorPrefix + in.field
	elem := g.listElem(in)
	item := in.pool + "[i]"
	text := g.showText(elem, item)
	if g.text(elem) {
		text = fmt.Sprintf(viewPairFormat, item)
	}
	return fmt.Sprintf("[&]() { std::string s = \"[\"; for (std::size_t i = %[1]s.at; i < %[1]s.at + %[1]s.n; ++i) { if (i != %[1]s.at) { s += \", \"; } s += %[2]s; } return s + \"]\"; }().c_str()", m, text)
}

// showText is a C++ std::string of a value v of type t as failures print it: an integer or a Duration's count in decimal, a float with 17 digits, an enum by its Canon name.
func (g *gen) showText(t ir.TypeRef, v string) string {
	switch t.Kind {
	case types.Int, types.Duration:
		return fmt.Sprintf(toStringFormat, fmt.Sprintf(longLongFormat, v))
	case types.Float:
		return fmt.Sprintf("[&]() { char b[32]; std::snprintf(b, sizeof b, \"%%.17g\", static_cast<double>(%s)); return std::string(b); }()", v)
	case types.Bool:
		return fmt.Sprintf(stringOfFormat, fmt.Sprintf(boolTextFormat, v))
	case types.Enum, types.Variant:
		return fmt.Sprintf(stringOfFormat, fmt.Sprintf(helperFormat, ir.CppToName, v))
	case types.Ref:
		return g.showRef(t, v)
	default:
		return fmt.Sprintf(stringOfFormat, v)
	}
}

// showRef is a ref's key as a std::string, as printArg prints it: an id enum's wire, else its key type's text (CONFORMANCE.md §6.4, §7.2).
func (g *gen) showRef(t ir.TypeRef, v string) string {
	_, open := g.openIDRef(t)
	if _, id := g.idEnum(t); id || open {
		return fmt.Sprintf(stringOfFormat, fmt.Sprintf(helperFormat, ir.CppToWire, v))
	}
	if t.Key != nil {
		return g.showText(*t.Key, v)
	}
	return fmt.Sprintf(stringOfFormat, v)
}

// listElem is a list input's element type; a list without one is malformed IR.
func (g *gen) listElem(in input) ir.TypeRef {
	if in.t.Elem == nil {
		g.malformed(noElem, g.at)
		return ir.TypeRef{Kind: types.Error}
	}
	return *in.t.Elem
}
