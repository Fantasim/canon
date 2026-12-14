package cppgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// driverShapes write, by the kind of a type, the C++ callable `f(O&, const T&)` that dumps a value of it as its getter gives it (CONFORMANCE.md §9.2): the one-line texts of the table are the frame's combinators (text/bin_driver.txt).
var driverShapes map[types.Kind]func(*driver, ir.TypeRef) string

func init() {
	driverShapes = map[types.Kind]func(*driver, ir.TypeRef) string{
		types.Bool: (*driver).scalar, types.Int: (*driver).scalar, types.Float: (*driver).scalar, types.String: (*driver).scalar,
		types.Duration: (*driver).scalar, types.Enum: (*driver).scalar,
		types.Record: (*driver).class0, types.Variant: (*driver).class0, types.TypeApp: (*driver).class0,
		types.Optional: (*driver).optional, types.List: (*driver).list, types.Map: (*driver).mapOf, types.DepMap: (*driver).mapOf,
		types.Table: (*driver).table, types.Ref: (*driver).ref, types.LitUnion: (*driver).union,
	}
}

// shape is the callable dumping a value of type t; a kind with no form is malformed IR (stage E refuses it first, DECISIONS 320).
func (d *driver) shape(t ir.TypeRef) string {
	h := driverShapes[t.Kind]
	if h == nil {
		d.g.malformed(kindText(t.Kind), d.g.at)
		return cppInvalid
	}
	return h(d, t)
}

// scalar is the frame's Dump of the C++ type of a Bool, an integer, a Float, a String, a Duration or an enum position.
func (d *driver) scalar(ir.TypeRef) string { return driverDump }

// class0 is Dump of a record, a variant or a dependent type, whose dump function is written once.
func (d *driver) class0(t ir.TypeRef) string {
	d.need(t.Named)
	return driverDump
}

// optional is an optional element of a list or map: `~`, or `?` and its value.
func (d *driver) optional(t ir.TypeRef) string { return fmt.Sprintf("OptOf(%s)", d.shape(*t.Elem)) }

// list is a list or keyed list: `[`, each element and a space, `]`.
func (d *driver) list(t ir.TypeRef) string { return fmt.Sprintf("ListOf(%s)", d.shape(*t.Elem)) }

// mapOf is a map, in file order.
func (d *driver) mapOf(t ir.TypeRef) string {
	return fmt.Sprintf("MapOf(%s, %s)", d.shape(*t.Key), d.shape(*t.Elem))
}

// table is a nested table: each entry's id, its retired mark and its record.
func (d *driver) table(t ir.TypeRef) string {
	d.need(t.Elem.Named)
	return "TableOf(" + driverDump + ")"
}

// ref is `@` and its key's dump.
func (d *driver) ref(t ir.TypeRef) string { return refOf(d.refKey(t)) }

// refOf is the callable dumping `@` and what key does.
func refOf(key string) string { return "RefOf(" + key + ")" }

// refKey dumps a ref's key as its getter gives it: the wire of an id enum, else the key itself.
func (d *driver) refKey(t ir.TypeRef) string {
	leaf := ir.RefLeaf(t)
	_, id := d.g.idEnum(leaf)
	_, open := d.g.openIDRef(leaf)
	if id || open {
		return driverID
	}
	return driverDump
}

// union is `L` and the selector of the literal its wire text is, else `U` and the base's dump of that text. Its literals are a
// static built on the first call, which `alloc` counts in the read of the first file reaching it: so the warm-up must be a file
// of the value measured, in these tests and in the B4 bench alike, or the measured read is charged the static's news.
func (d *driver) union(t ir.TypeRef) string {
	lits := make([]string, len(t.Literals))
	for i, l := range t.Literals {
		lits[i] = quote(l)
	}
	return fmt.Sprintf("UnionOf([]() -> const std::vector<std::string>& { static const std::vector<std::string> v{%s}; return v; }(), %s)", strings.Join(lits, listSep), d.unionBase(*t.Elem))
}

// unionBase dumps the wire text of a union's first arm: a String, an enum member by its wire, a ref's key text (a String but for a ref keyed by an enum, whose key is that member's wire, CODEGEN.md §5.8).
func (d *driver) unionBase(t ir.TypeRef) string {
	if t.Kind == types.Ref {
		return d.unionRef(t)
	}
	if e, ok := t.Named.(*ir.Enum); ok && t.Kind == types.Enum {
		return d.wireEnum(e)
	}
	return driverDump
}

// wireEnum dumps the enum member a wire text names, as its position.
func (d *driver) wireEnum(e *ir.Enum) string {
	return fmt.Sprintf("[](auto& o, const std::string& s) { Dump(o, *%s(s)); }", d.g.enumHelpers(e).FromWire)
}

// unionRef dumps a union's ref arm: `@` and the key a text names, which is a String, even for a coded table's ref or an id enum's, unless the ref is keyed by an enum.
func (d *driver) unionRef(t ir.TypeRef) string {
	if e, ok := ir.RefKeyEnum(t); ok {
		return fmt.Sprintf("[](auto& o, const std::string& s) { o += '@'; Dump(o, *%s(s)); }", d.g.enumHelpers(e).FromWire)
	}
	return refOf(driverDump)
}
