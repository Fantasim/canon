package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// intType is a sized integer's fixed-width C++ type (CODEGEN.md §4.1).
func intType(t ir.TypeRef) string {
	if t.Signed {
		return fmt.Sprintf(signedIntFormat, t.Bits)
	}
	return fmt.Sprintf(unsignedIntFormat, t.Bits)
}

// intRange is a narrow integer type's bounds as C++ literals; UInt64 stops at canon::kIntMax (TYPES.md §7.2).
func intRange(t ir.TypeRef) (lo, hi string) {
	if !t.Signed && t.Bits >= bits64 {
		return zeroInt, intMaxConst
	}
	if t.Signed {
		half := int64(1) << (t.Bits - 1)
		return intLit(-half), intLit(half - 1)
	}
	return zeroInt, intLit(int64(1)<<t.Bits - 1)
}

func floatType(t ir.TypeRef) string {
	if t.Bits == float32Bits {
		return cppFloat
	}
	return cppDouble
}

// storage is the C++ type a member holds for t; a ref holds its key (CODEGEN.md §4, §5.8, §7.2).
func (g *gen) storage(t ir.TypeRef) string {
	switch t.Kind {
	case types.Bool:
		return cppBool
	case types.Int:
		return intType(t)
	case types.Float:
		return floatType(t)
	case types.String:
		return cppString
	case types.Duration:
		return cppMillis
	case types.Enum, types.Record, types.Variant, types.TypeApp:
		return g.typeName(t.Named)
	case types.VariantKind:
		return g.kindOf(t)
	case types.LitUnion:
		return g.unionStorage(t)
	case types.List:
		return g.listStorage(t)
	case types.Ref:
		return g.refStorage(t)
	case types.Map, types.DepMap:
		return g.mapStorage(t)
	case types.Table:
		return g.tableStorage(t)
	case types.Optional:
		return g.optionalStorage(t)
	default:
		g.refuseKind(t.Kind, g.at)
		return cppInvalid
	}
}

// isMap reports a map kind: a dependent map `{e in t: R}` is a map of t's key, written as one (CODEGEN.md §4.2).
func isMap(k types.Kind) bool { return k == types.Map || k == types.DepMap }

// mapStorage is canon::FlatMap of the key's and the value's storage (CODEGEN.md §4.2).
func (g *gen) mapStorage(t ir.TypeRef) string {
	if t.Key == nil || t.Elem == nil {
		g.fail(fmt.Errorf("%w: map without its key or value type at %s", ErrMalformed, g.at))
		return cppInvalid
	}
	return fmt.Sprintf(flatMapFormat, g.storage(*t.Key), g.storage(*t.Elem))
}

// refuseUnion refuses the union being written, which stage E refuses first: its first arm has no string wire form (check's E3002, TYPES.md §13.2) or is a dependent type (E8019 DependentType).
func (g *gen) refuseUnion(t ir.TypeRef) {
	if t.Elem == nil || !ir.StringWire(t.Elem) {
		g.malformed(unionNonString, g.at)
		return
	}
	g.malformed(unionDependent, g.at)
}

// unionStorage is a string-literal union's wire text: always a string (CODEGEN.md §4.1).
func (g *gen) unionStorage(t ir.TypeRef) string {
	if !g.stringWire(t) {
		g.refuseUnion(t)
	}
	return cppString
}

// listStorage is std::vector, or canon::KeyedList for a keyed list (CODEGEN.md §4.2).
func (g *gen) listStorage(t ir.TypeRef) string {
	if t.Elem == nil {
		g.fail(fmt.Errorf("%w: list without an element type at %s", ErrMalformed, g.at))
		return cppInvalid
	}
	elem := g.storage(*t.Elem)
	if t.KeyedBy == nil {
		return fmt.Sprintf(vectorFormat, elem)
	}
	key := g.keyField(t)
	if key == nil {
		return cppInvalid
	}
	return fmt.Sprintf(keyedListFormat, g.storage(key.Type), elem)
}

// optionalStorage is an optional list element or map value: std::optional of its element's storage, a record or variant by value (CODEGEN.md §4.2, DECISIONS 385).
func (g *gen) optionalStorage(t ir.TypeRef) string {
	if t.Elem == nil {
		g.malformed(noElem, g.at)
		return cppInvalid
	}
	return fmt.Sprintf(optionalFormat, g.storage(*t.Elem))
}

// refStorage is a ref's key, a table's id enum where idEnum gives one (CODEGEN.md §5.3, §5.8); a define ref's value has members of its own (define_refs.go).
func (g *gen) refStorage(t ir.TypeRef) string {
	if id, ok := g.idEnum(t); ok {
		return id
	}
	if id, ok := g.openIDRef(t); ok {
		return id
	}
	if t.Key == nil {
		g.fail(fmt.Errorf("%w: ref without a key type at %s", ErrMalformed, g.at))
		return cppInvalid
	}
	return g.storage(*t.Key)
}

// byValue reports a type whose getter returns a copy: scalars, enums, a ref to one, a table id included (§5.4, §5.8).
func (g *gen) byValue(t ir.TypeRef) bool {
	switch t.Kind {
	case types.Bool, types.Int, types.Float, types.Duration, types.Enum:
		return true
	case types.Ref:
		_, id := g.idEnum(t)
		_, open := g.openIDRef(t)
		return id || open || t.Key != nil && g.byValue(*t.Key)
	default:
		return false
	}
}

// idEnum is the id enum keying a ref: a table of this package in a baked emit, a table of another package whose cpp emit is baked in any emit of this one, a coded table its owner does not open in every mode (CODEGEN.md §5.3, §5.8, DECISIONS 312, 619), qualified when imported; in another package's class, as its owner lays it out (§5.14); none for a ref through a let path, which ir's IDTable refuses, held by its key (the key field's type, a String for a table field).
func (g *gen) idEnum(t ir.TypeRef) (string, bool) {
	if g.view != "" && g.view != g.p.Name {
		return g.viewIDEnum(t)
	}
	v := g.pl.IDTable(t)
	if v == nil {
		return "", false
	}
	rec, _ := v.Type.Elem.Named.(*ir.Record)
	return g.qualifier(t.Ref.Pkg) + g.pl.IDName(rec), true
}

// viewIDEnum is idEnum as package g.view's emit plans it, as ir's IDTable does: the table's package is g.view or another one whose cpp emit is baked or embedded, or the table is coded and not opened (CODEGEN.md §5.3; gen/cpp writes no embedded emit, DECISIONS 320, 619); none for a ref through a let path, a key only (§5.8).
func (g *gen) viewIDEnum(t ir.TypeRef) (string, bool) {
	r := t.Ref
	if t.Kind != types.Ref || r == nil || r.Coll != types.CollLet || len(r.Path) > 0 || r.Local || r.Keyed || g.pl.CodedOpen(t) {
		return "", false
	}
	if t.Coded == nil && !g.enumIDs(r.Pkg) { // a coded id in every mode (CODEGEN.md §5.3, DECISIONS 619)
		return "", false
	}
	rec, ok := r.Elem.(*ir.Record)
	if !ok {
		return "", false
	}
	return g.qualifier(r.Pkg) + g.pl.IDName(rec), true
}

// enumIDs reports a package whose cpp emit keys its tables by id enums: this one when baked, an import whose emit is baked or embedded (CODEGEN.md §2.2).
func (g *gen) enumIDs(pkg string) bool {
	if pkg == g.p.Name {
		return g.baked()
	}
	e := g.importEmit(pkg)
	return e != nil && (e.Mode == ir.ModeBaked || e.Mode == ir.ModeEmbedded)
}

// getterType is what a getter of t returns (CODEGEN.md §4.1–§4.3).
func (g *gen) getterType(t ir.TypeRef, optional bool) string {
	s := g.storage(t)
	switch {
	case g.byValue(t) && optional:
		return fmt.Sprintf(optionalFormat, s)
	case g.byValue(t):
		return s
	case optional:
		return fmt.Sprintf(constPtrFormat, s)
	}
	return fmt.Sprintf(constRefFormat, s)
}

// memberType is the storage of a field, std::optional for `T?` (CODEGEN.md §7.2).
func (g *gen) memberType(t ir.TypeRef, optional bool) string {
	if optional {
		return fmt.Sprintf(optionalFormat, g.storage(t))
	}
	return g.storage(t)
}

// memberInit initializes a scalar member (CODEGEN.md §7.2: members are initialized); a ref held as a table id enum, down a chain of refs, is value-initialized.
func (g *gen) memberInit(t ir.TypeRef, optional bool) string {
	if _, id := g.idEnum(ir.RefLeaf(t)); id && !optional {
		return initBraces
	}
	return scalarInit(t, optional)
}

// scalarInit is memberInit for a type whose key, when a ref, is the IR's own.
func scalarInit(t ir.TypeRef, optional bool) string {
	switch {
	case optional:
		return ""
	case t.Kind == types.Bool:
		return initFalse
	case t.Kind == types.Int:
		return initZero
	case t.Kind == types.Float && t.Bits == float32Bits:
		return initZeroF
	case t.Kind == types.Float:
		return initZeroD
	case t.Kind == types.Duration:
		return initBraceZero
	case t.Kind == types.Enum:
		return initBraces
	case t.Kind == types.Ref && t.Key != nil:
		return scalarInit(*t.Key, false)
	}
	return ""
}

// caseName is a case's class, T + UpperCamel(c), or its @cpp(name:) (CODEGEN.md §3.3, §3.5).
func (g *gen) caseName(v *ir.Variant, c *ir.Case) string {
	return g.qualifier(v.Pkg) + g.pl.CaseName(v, c)
}

// kindName is a variant's kind enum, TKind, qualified when v is imported (CODEGEN.md §5.5).
func (g *gen) kindName(v *ir.Variant) string { return g.qualifier(v.Pkg) + g.pl.KindName(v) }

// kindOf is the kind enum a variant kind type names, qualified when its variant is imported (CODEGEN.md §5.1); malformed IR when Named is no variant.
func (g *gen) kindOf(t ir.TypeRef) string {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		g.malformed(kindNoVariant, g.at)
		return cppInvalid
	}
	return g.kindName(v)
}

// keyField is the key field of a keyed list's element record.
func (g *gen) keyField(t ir.TypeRef) *ir.Field {
	rec, ok := t.Elem.Named.(*ir.Record)
	if !ok {
		g.fail(fmt.Errorf("%w: keyed list of a non-record at %s", ErrMalformed, g.at))
		return nil
	}
	for _, f := range rec.Fields {
		if f.Name == t.KeyedBy.Name {
			return f
		}
	}
	g.fail(fmt.Errorf("%w: no key field %s in %s", ErrMalformed, t.KeyedBy.Name, rec.Name))
	return nil
}

// kindText names a kind in messages.
func kindText(k types.Kind) string {
	if int(k) < len(kindNames) && kindNames[k] != "" {
		return kindNames[k]
	}
	return fmt.Sprintf(kindNumberFormat, k)
}
