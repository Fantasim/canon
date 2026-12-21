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

// enumCell is an enum by its declaration position, never its code.
func enumCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.Member)
	if !ok {
		return cell{}, mismatch(t)
	}
	return codeCell(count(x.Index)), nil
}

func kindCell(_ *walker, t *ir.TypeRef, v value.Value) (cell, error) {
	x, ok := v.(*value.CaseKind)
	if !ok {
		return cell{}, mismatch(t)
	}
	return codeCell(count(x.Index)), nil
}

// union is a literal union's string, else its base's cell.
func (w *walker) union(t *ir.TypeRef, v value.Value) (cell, error) {
	if x, ok := v.(*value.Str); ok {
		return cell{present: true, str: x.V}, nil
	}
	if t.Elem == nil {
		return cell{}, mismatch(t)
	}
	return w.code(t.Elem, v)
}

// ref is a ref into a table C holds the rows of, or into a coded table, by the entry's position; any other
// by its key, in the key type's code (CL-04).
func (w *walker) ref(t *ir.TypeRef, v value.Value) (cell, error) {
	r, ok := v.(*value.Ref)
	if !ok {
		return cell{}, mismatch(t)
	}
	if keys, held := heldKeys(w.p, t); held {
		i := slices.Index(keys, r.Key.Text())
		if i < 0 {
			return cell{}, mismatch(t)
		}
		return codeCell(count(i)), nil
	}
	kt := keyType(t)
	switch {
	case kt.Kind == types.String && !r.Key.IsInt:
		return cell{present: true, str: r.Key.S}, nil
	case kt.Kind == types.Int && r.Key.IsInt:
		return codeCell(twos(r.Key.I)), nil
	case kt.Kind == types.Enum && !r.Key.IsInt:
		if en, isEnum := kt.Named.(*ir.Enum); isEnum && ir.MemberIndex(en, r.Key.S) >= 0 {
			return codeCell(count(ir.MemberIndex(en, r.Key.S))), nil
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

// heldKeys are the entry keys, in entry order, of the table a ref of type t names when C holds its rows
// (CL-04): a coded table's, or a table value of p; false for every other ref, which is held by its key.
func heldKeys(p *ir.Package, t *ir.TypeRef) ([]string, bool) {
	if t.Coded != nil {
		return t.Coded.Keys, true
	}
	if leaf := ir.RefLeaf(*t); leaf.Coded != nil {
		return leaf.Coded.Keys, true
	}
	r := t.Ref
	if r == nil || r.Coll != types.CollLet || r.Keyed || r.Local || len(r.Path) > 0 || r.Pkg != p.Name {
		return nil, false
	}
	for _, v := range p.Values {
		if v.Name == r.Value && v.Type.Kind == types.Table {
			return v.IDs, true
		}
	}
	return nil, false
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
