package gogen

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of the statements dumping a value of each form (CONFORMANCE.md §9.2).
var (
	//go:embed text/bin_driver_enum_format.txt
	binDriverEnumFormat string
	//go:embed text/bin_driver_position_format.txt
	binDriverPositionFormat string
	//go:embed text/bin_driver_ordof_format.txt
	binDriverOrdOfFormat string
	//go:embed text/bin_driver_optional_format.txt
	binDriverOptionalFormat string
	//go:embed text/bin_driver_list_format.txt
	binDriverListFormat string
	//go:embed text/bin_driver_map_format.txt
	binDriverMapFormat string
	//go:embed text/bin_driver_nested_format.txt
	binDriverNestedFormat string
	//go:embed text/bin_driver_ref_format.txt
	binDriverRefFormat string
	//go:embed text/bin_driver_union_format.txt
	binDriverUnionFormat string
	//go:embed text/bin_driver_union_case_format.txt
	binDriverUnionCaseFormat string
)

// driverScalars are the statements dumping a Bool, an integer, a Float (of Bits bits), a String and a Duration.
var driverScalars = [types.Error + 1]string{
	types.Bool: "o.bl(%[1]s)\n", types.Int: "num(o, %[1]s)\n", types.Float: "o.f%[2]d(%[1]s)\n", types.String: "o.str(%[1]s)\n", types.Duration: "o.dur(%[1]s)\n",
}

// driverShapes write, by the kind of a type, the statements dumping the local x of that type as its getter gives it: nil has no form in a data-mode file.
var driverShapes [types.Error + 1]func(*driver, ir.TypeRef, string) string

func init() {
	driverShapes = [types.Error + 1]func(*driver, ir.TypeRef, string) string{
		types.Bool: (*driver).scalar, types.Int: (*driver).scalar, types.Float: (*driver).scalar, types.String: (*driver).scalar,
		types.Duration: (*driver).scalar, types.Enum: (*driver).enum,
		types.Record: (*driver).class0, types.Variant: (*driver).class0, types.TypeApp: (*driver).class0, types.Case: (*driver).class0,
		types.Optional: (*driver).optional, types.List: (*driver).list, types.Map: (*driver).mapOf, types.DepMap: (*driver).mapOf,
		types.Table: (*driver).table, types.Ref: (*driver).ref, types.LitUnion: (*driver).union,
	}
}

// shape is the statements dumping x, a value of type t; a kind with no form is malformed IR (stage E refuses it first, DECISIONS 320).
func (d *driver) shape(t ir.TypeRef, x string) string {
	if int(t.Kind) >= len(driverShapes) || driverShapes[t.Kind] == nil {
		d.g.failf(ErrMalformed, driverKindFormat, d.g.at, kindText(t.Kind))
		return ""
	}
	return driverShapes[t.Kind](d, t, x)
}

// scalar dumps a Bool, an integer, a Float, a String or a Duration.
func (d *driver) scalar(t ir.TypeRef, x string) string {
	return fmt.Sprintf(driverScalars[t.Kind], x, t.Bits)
}

// enum dumps an enum member as its position: its Position, or for an enum with @codes, its index in the members.
func (d *driver) enum(t ir.TypeRef, x string) string {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		d.g.failf(ErrMalformed, driverKindFormat, d.g.at, kindText(t.Kind))
		return ""
	}
	if e.Codes == nil {
		return fmt.Sprintf(binDriverEnumFormat, fmt.Sprintf(binDriverPositionFormat, x))
	}
	return fmt.Sprintf(binDriverEnumFormat, fmt.Sprintf(binDriverOrdOfFormat, d.ord(e), x))
}

// ord is the name of the table of the position of each member of the enum e with @codes, built once at the start of the driver.
func (d *driver) ord(e *ir.Enum) string {
	if n, ok := d.ords[e]; ok {
		return n
	}
	n := fmt.Sprintf("ord_%d", len(d.ords))
	d.ords[e] = n
	fmt.Fprintf(&d.ordDecls, binDriverOrdFormat, n, d.q(e.Pkg, d.g.names.MembersName(d.g.names.TypeName(e))))
	return n
}

// class0 dumps a record, a case, a variant or a dependent type by its dump function.
func (d *driver) class0(t ir.TypeRef, x string) string {
	var fn string
	switch c := t.Named.(type) {
	case *ir.Record:
		fn = d.record(c)
	case *ir.Variant:
		fn = d.variantOrCase(t, c)
	case *ir.Dependent:
		fn = d.dependent(c)
	default:
		d.g.failf(ErrMalformed, driverKindFormat, d.g.at, kindText(t.Kind))
	}
	return fmt.Sprintf(binDriverCallFormat, fn, x)
}

// variantOrCase is the dump function of a variant, or of the case t names.
func (d *driver) variantOrCase(t ir.TypeRef, v *ir.Variant) string {
	if t.Kind == types.Case && t.Case != nil {
		return d.caseClass(v, t.Case)
	}
	return d.variant(v)
}

// optional dumps an optional element of a list or map: `~`, or `?` and its value.
func (d *driver) optional(t ir.TypeRef, x string) string {
	if ir.GoPointerKind(t.Elem.Kind) {
		return fmt.Sprintf(binDriverOptionalFormat, x, d.shape(*t.Elem, x))
	}
	y := d.tmp()
	return fmt.Sprintf(binDriverOptionalFormat, x, fmt.Sprintf(binDriverGetFormat, y, pointer+x)+d.shape(*t.Elem, y))
}

// list dumps a list or keyed list: `[`, each element and a space, `]`.
func (d *driver) list(t ir.TypeRef, x string) string {
	i, e := d.tmp(), d.tmp()
	return fmt.Sprintf(binDriverListFormat, x, i, e, strconv.Quote(lbracket), d.shape(*t.Elem, e), strconv.Quote(space), strconv.Quote(rbracket))
}

// bits dumps an `enc=bits` list: `B` and each member's `#ordinal,` in the order the getter gives them.
func (d *driver) bits(t ir.TypeRef, x string) string {
	i, e := d.tmp(), d.tmp()
	return fmt.Sprintf(binDriverListFormat, x, i, e, strconv.Quote("B"), d.shape(*t.Elem, e), strconv.Quote(","), emptyString)
}

// mapOf dumps a map, in file order.
func (d *driver) mapOf(t ir.TypeRef, x string) string {
	k, v := d.tmp(), d.tmp()
	return fmt.Sprintf(binDriverMapFormat, x, k, v, d.shape(*t.Key, k), d.shape(*t.Elem, v))
}

// table dumps a nested table: each entry's id, its retired mark and its record; a record of another package than the table's holder is in a row, which holds it.
func (d *driver) table(t ir.TypeRef, x string) string {
	rec, ok := t.Elem.Named.(*ir.Record)
	if !ok {
		d.g.failf(ErrMalformed, driverKindFormat, d.g.at, kindText(t.Kind))
		return ""
	}
	i, row := d.tmp(), d.tmp()
	inner := row
	if rec.Pkg != d.holder {
		inner = d.call(row, "Record", "")
	}
	call := fmt.Sprintf(binDriverCallFormat, d.record(rec), inner)
	return fmt.Sprintf(binDriverNestedFormat, x, i, row, idFn(false), call)
}

// ref dumps `@` and its key.
func (d *driver) ref(t ir.TypeRef, x string) string {
	return fmt.Sprintf(binDriverRefFormat, d.refKey(t, x))
}

// refKey dumps a ref's key as its getter gives it: a table's id as its text, else the key of the keyed list at the end of the chain.
func (d *driver) refKey(t ir.TypeRef, x string) string {
	leaf := ir.RefLeaf(t)
	if ir.IsTableRef(leaf.Ref) || isFieldRef(leaf.Ref) {
		return fmt.Sprintf(binDriverStrFormat, idFn(d.g.idRef(leaf)), x)
	}
	if leaf.Key == nil {
		d.g.failf(ErrMalformed, noKeyType)
		return ""
	}
	return d.shape(*leaf.Key, x)
}

// keyShape dumps a keyed list's key column: the key field as its getter gives it, a ref's key without its `@`.
func (d *driver) keyShape(t ir.TypeRef, x string) string {
	if t.Kind == types.Ref {
		return d.refKey(t, x)
	}
	return d.shape(t, x)
}

// union dumps `L` and the selector of the literal x is, else `U` and the base's dump of its text.
func (d *driver) union(t ir.TypeRef, x string) string {
	var lits strings.Builder
	for i, l := range t.Literals {
		fmt.Fprintf(&lits, binDriverUnionCaseFormat, strconv.Quote(l), i+1)
	}
	return fmt.Sprintf(binDriverUnionFormat, x, lits.String(), d.unionBase(*t.Elem, x))
}

// unionBase dumps the wire text x of a union's first arm: a String, an enum member by its wire, a ref's key text (a String but for a ref keyed by an enum, whose key is that member's wire, CODEGEN.md §5.8).
func (d *driver) unionBase(t ir.TypeRef, x string) string {
	if t.Kind == types.Ref {
		return d.unionRef(t, x)
	}
	if e, ok := t.Named.(*ir.Enum); ok && t.Kind == types.Enum {
		return d.wireEnum(e, x)
	}
	return d.shape(t, x)
}

// wireEnum dumps the enum member the wire text x names, as its position.
func (d *driver) wireEnum(e *ir.Enum, x string) string {
	m, ok := d.tmp(), d.tmp()
	parse := d.q(e.Pkg, d.g.names.ParseName(d.g.names.TypeName(e)))
	read := fmt.Sprintf(binDriverPairFormat, m, ok, parse+lparen+x+rparen)
	return read + fmt.Sprintf(binDriverEntryFormat, ok) + d.enum(ir.TypeRef{Kind: types.Enum, Named: e}, m)
}

// unionRef dumps a union's ref arm: `@` and the key the text x names, a String even for a coded table's ref, unless the ref is keyed by an enum.
func (d *driver) unionRef(t ir.TypeRef, x string) string {
	if e, ok := ir.RefKeyEnum(t); ok {
		return fmt.Sprintf(binDriverRefFormat, d.wireEnum(e, x))
	}
	return fmt.Sprintf(binDriverRefFormat, fmt.Sprintf(driverScalars[types.String], x))
}
