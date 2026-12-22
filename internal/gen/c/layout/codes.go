package clayout

import (
	"fmt"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// coders code a leaf per kind of its type (CL-04; DECISIONS 26).
var coders [types.Error + 1]func(*walker, *ir.TypeRef, value.Value) (cell, error)

func init() {
	coders[types.Bool], coders[types.Int], coders[types.Float] = boolCell, intCell, floatCell
	coders[types.String], coders[types.Duration], coders[types.Enum] = strCell, durCell, enumCell
	coders[types.VariantKind], coders[types.Ref], coders[types.LitUnion] = kindCell, (*walker).ref, (*walker).union
}

// code is the cell of leaf v of type t.
func (w *walker) code(t *ir.TypeRef, v value.Value) (cell, error) {
	if int(t.Kind) >= len(coders) || coders[t.Kind] == nil {
		return cell{}, fmt.Errorf(fmtAt, ErrKind, t.Kind)
	}
	return coders[t.Kind](w, t, v)
}

func mismatch(t *ir.TypeRef) error { return fmt.Errorf(fmtAt, ErrValue, t.Kind) }

func boolCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.Bool)
	if !ok {
		return cell{}, mismatch(t)
	}
	return codeCell(boolCode(x.V)), nil
}

// intCell is an integer by value, a signed one through its two's-complement bits.
func intCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.Int)
	if !ok {
		return cell{}, mismatch(t)
	}
	return codeCell(twos(x.V)), nil
}

// floatCell is a float's bits, a Float32's as binary32.
func floatCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.Float)
	if !ok {
		return cell{}, mismatch(t)
	}
	if t.Bits == float32Bits {
		return codeCell(uint64(math.Float32bits(float32(x.V)))), nil
	}
	return codeCell(math.Float64bits(x.V)), nil
}

func strCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.Str)
	if !ok {
		return cell{}, mismatch(t)
	}
	return cell{present: true, str: x.V}, nil
}

func durCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.Dur)
	if !ok {
		return cell{}, mismatch(t)
	}
	return codeCell(twos(x.Ms)), nil
}

// enumCell is an enum by its declaration position, never its code; another package's @codes enum by its code
// (DECISIONS 754 (3)).
func enumCell(w *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.Member)
	if !ok {
		return cell{}, mismatch(t)
	}
	return codeCell(enumCode(w.p, t, x.Index)), nil
}

// foreignCodes is the @codes enum of another package than p that t is, held by its code (DECISIONS 754 (3)); nil
// otherwise.
func foreignCodes(p *ir.Package, t *ir.TypeRef) *ir.Enum {
	en, ok := t.Named.(*ir.Enum)
	if !ok || t.Kind != types.Enum || en.Codes == nil || en.Pkg == p.Name {
		return nil
	}
	return en
}

// enumCode is member i of enum type t as a column holds it: its declaration position, or another package's @codes
// enum's code (CL-04; DECISIONS 754 (3)).
func enumCode(p *ir.Package, t *ir.TypeRef, i int) uint64 {
	if en := foreignCodes(p, t); en != nil && i >= 0 && i < len(en.Members) {
		return twos(en.Members[i].Code)
	}
	return count(i)
}

func kindCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.CaseKind)
	if !ok {
		return cell{}, mismatch(t)
	}
	return codeCell(count(x.Index)), nil
}

// union is a literal union by its wire string, as C++ baked writes it (CL-04): a literal, an enum member's
// wire name, or a ref's key as its wire spells it, an enum key by its member's wire name.
func (w *walker) union(t *ir.TypeRef, v value.Value) (cell, error) {
	switch x := v.(type) {
	case *value.Str:
		return cell{present: true, str: x.V}, nil
	case *value.Member:
		if en, ok := t.Elem.Named.(*ir.Enum); ok && x.Index >= 0 && x.Index < len(en.Members) {
			return cell{present: true, str: en.Members[x.Index].Wire}, nil
		}
	case *value.Ref:
		if r := ir.UnionRef(*t); r != nil {
			return cell{present: true, str: ir.KeyWire(*r, x.Key)}, nil
		}
	}
	return cell{}, mismatch(t)
}

// ref is a ref held by its key, in the key type's code (CL-04); one held by entry position is the walker's (positionCell).
func (w *walker) ref(t *ir.TypeRef, v value.Value) (cell, error) {
	r, ok := v.(*value.Ref)
	if !ok {
		return cell{}, mismatch(t)
	}
	kt := keyType(t)
	switch {
	case kt.Kind == types.String && !r.Key.IsInt:
		return cell{present: true, str: r.Key.S}, nil
	case kt.Kind == types.Int && r.Key.IsInt:
		return codeCell(twos(r.Key.I)), nil
	case kt.Kind == types.Enum && !r.Key.IsInt:
		if en, isEnum := kt.Named.(*ir.Enum); isEnum && ir.MemberIndex(en, r.Key.S) >= 0 {
			return codeCell(enumCode(w.p, kt, ir.MemberIndex(en, r.Key.S))), nil
		}
	default:
	}
	return cell{}, fmt.Errorf(fmtAt, ErrValue, whyRef)
}

// keyType is the type of a ref's key at its chain's leaf.
func keyType(t *ir.TypeRef) *ir.TypeRef {
	if leaf := ir.RefLeaf(*t); leaf.Key != nil {
		return leaf.Key
	}
	return &ir.TypeRef{Kind: types.String}
}

// heldTables are the tables whose rows C holds, a ref into which is stored by its entry position (CL-04): a
// coded table, a table value of this package, or one of an import whose emit c is baked (DECISIONS 752 (1)).
type heldTables struct {
	p     *ir.Package
	index map[string]map[string]int
}

// entries are the entry keys, in entry order, of the table a ref of type t names and each key's position,
// computed once per table; false for a ref held by its key.
func (h *heldTables) entries(t *ir.TypeRef) ([]string, map[string]int, bool) {
	keys, table, ok := h.target(t)
	if !ok {
		return nil, nil, false
	}
	if h.index[table] == nil {
		ix := make(map[string]int, len(keys))
		for i, k := range keys {
			ix[k] = i
		}
		h.index[table] = ix
	}
	return keys, h.index[table], true
}

// target is the held table a ref of type t names: its keys and its qualified let.
func (h *heldTables) target(t *ir.TypeRef) ([]string, string, bool) {
	if h.foreignCoded(t) != nil {
		return nil, "", false
	}
	leaf := ir.RefLeaf(*t) // a ref into a list keyed by a ref is held as that ref (CL-04, CODEGEN.md §5.9)
	if leaf.Coded != nil {
		return leaf.Coded.Keys, leaf.Coded.Table, true
	}
	r := leaf.Ref
	if r == nil || r.Coll != types.CollLet || r.Keyed || r.Local || len(r.Path) > 0 {
		return nil, "", false
	}
	owner := h.owner(r.Pkg)
	if owner == nil {
		return nil, "", false
	}
	i := slices.IndexFunc(owner.Values, func(v *ir.Value) bool { return v.Name == r.Value && v.Type.Kind == types.Table })
	if i < 0 {
		return nil, "", false
	}
	return owner.Values[i].IDs, r.Pkg + sepField + r.Value, true
}

// owner is the package whose tables a ref into pkg reads by entry position: this one, or an import whose emit c (the
// first, as copy resolution leaves it) is baked and whose IR the import carries; nil otherwise.
func (h *heldTables) owner(pkg string) *ir.Package {
	if pkg == h.p.Name {
		return h.p
	}
	for _, ref := range h.p.Imports {
		if ref.Name != pkg || ref.Package == nil {
			continue
		}
		if j := slices.IndexFunc(ref.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC }); j >= 0 && ref.Emits[j].Mode == ir.ModeBaked {
			return ref.Package
		}
	}
	return nil
}

// foreignCoded is the coded table of another package a ref of type t names, whose code, not its position, the column
// holds (DECISIONS 753 (1)); nil otherwise.
func (h *heldTables) foreignCoded(t *ir.TypeRef) *ir.IDSet {
	set, r := codedSet(t), ir.RefLeaf(*t).Ref
	if set == nil || r == nil || r.Pkg == h.p.Name {
		return nil
	}
	return set
}

// codeCell of a ref into another package's coded table is its target's code (DECISIONS 753 (1)).
func foreignCodeCell(c *Column, v value.Value) (cell, error) {
	r, ok := v.(*value.Ref)
	if !ok {
		return cell{}, fmt.Errorf(fmtAt, ErrValue, types.Ref)
	}
	i := slices.Index(c.codes.Keys, r.Key.Text())
	if i < 0 || i >= len(c.codes.Codes) {
		return cell{}, fmt.Errorf(fmtAt, ErrValue, whyEntry)
	}
	return codeCell(twos(c.codes.Codes[i])), nil
}

// positionCell is a ref held by entry position: its key's position among the column's entries.
func positionCell(c *Column, v value.Value) (cell, error) {
	r, ok := v.(*value.Ref)
	if !ok {
		return cell{}, fmt.Errorf(fmtAt, ErrValue, types.Ref)
	}
	i, held := c.index[r.Key.Text()]
	if !held {
		return cell{}, fmt.Errorf(fmtAt, ErrValue, whyEntry)
	}
	return codeCell(count(i)), nil
}

// twos is x's two's-complement bits, so that frame of reference subtracts in unsigned 64-bit (CL-04).
func twos(x int64) uint64 {
	if x < 0 {
		return ^nonNegative(^x)
	}
	return nonNegative(x)
}

func nonNegative(x int64) uint64 {
	if x < 0 {
		return 0
	}
	return uint64(x)
}

// count is a position, a length or a row count as a code.
func count(n int) uint64 { return nonNegative(int64(n)) }
