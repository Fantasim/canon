package cgen

import (
	"cmp"
	_ "embed"
	"fmt"
	"math"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A leaf of each kind, a literal union and a Bool's bits as the driver prints them (CONFORMANCE.md §9.2).
var (
	//go:embed text/driver/put_hash.txt
	putHash string
	//go:embed text/driver/put_at.txt
	putAt string
	//go:embed text/driver/put_union_base.txt
	putUnionBase string
	//go:embed text/driver/put_bool.txt
	putBoolFormat string
	//go:embed text/driver/put_int.txt
	putIntFormat string
	//go:embed text/driver/put_unsigned.txt
	putUnsignedFormat string
	//go:embed text/driver/put_millis.txt
	putMillisFormat string
	//go:embed text/driver/put_str.txt
	putStrFormat string
	//go:embed text/driver/put_f32.txt
	putF32Format string
	//go:embed text/driver/put_f64.txt
	putF64Format string
	//go:embed text/driver/put_position.txt
	putPositionFormat string
	//go:embed text/driver/union_decl.txt
	unionDeclFormat string
	//go:embed text/driver/union_lit.txt
	unionLitFormat string
	//go:embed text/driver/union_enum.txt
	unionEnumFormat string
	//go:embed text/driver/union_end.txt
	unionEndText string
	//go:embed text/driver/bits.txt
	bitsFormat string
	//go:embed text/driver/opt_bits.txt
	optBitsFormat string
	//go:embed text/driver/bits_count.txt
	bitsCountFormat string
	//go:embed text/driver/bit_find.txt
	bitFindFormat string
	//go:embed text/driver/bits_check.txt
	bitsCheckFormat string
)

// leafType is a leaf getter's C type, as the header declares it (CS-07, CS-15).
func (d *driver) leafType(t *ir.TypeRef) string {
	typ, _, err := d.g.cType(*t)
	if err != nil && d.g.err == nil {
		d.g.err = err
	}
	return typ
}

// refKey is the key type of a ref held by a key that is no string, nil for any other ref (CS-15).
func (d *driver) refKey(t *ir.TypeRef) *ir.TypeRef { return refKey(t) }

// refID is the id enum a ref returns, "" for a ref held by its key (CS-15).
func (d *driver) refID(t *ir.TypeRef) string {
	if d.refKey(t) != nil {
		return ""
	}
	if typ := d.leafType(t); typ != strType {
		return typ
	}
	return ""
}

// leaf prints a leaf expression x of type t in the dump's form.
func (d *driver) leaf(t *ir.TypeRef, x string) string {
	if show, ok := leafPrints[t.Kind]; ok {
		return show(d, t, x)
	}
	d.malformed(x)
	return ""
}

// boolPrint prints a Bool as T or F.
func boolPrint(_ *driver, _ *ir.TypeRef, x string) string { return fmt.Sprintf(putBoolFormat, x) }

// millisPrint prints a Duration's milliseconds and ms.
func millisPrint(_ *driver, _ *ir.TypeRef, x string) string { return fmt.Sprintf(putMillisFormat, x) }

// strPrint prints a canon_str as s and its bytes in hex.
func strPrint(_ *driver, _ *ir.TypeRef, x string) string { return fmt.Sprintf(putStrFormat, x) }

// enumPrint prints an enum value as # and its position.
func enumPrint(d *driver, t *ir.TypeRef, x string) string { return putHash + d.position(t.Named, x) }

// refPrint prints a ref as @ and its key.
func refPrint(d *driver, t *ir.TypeRef, x string) string { return putAt + d.refKeyText(t, x) }

// unionPrint prints a literal union's string.
func unionPrint(d *driver, t *ir.TypeRef, x string) string { return d.union(t, x) }

// intPrint prints an integer: a signed one as a long long, an unsigned one as an unsigned long long.
func intPrint(_ *driver, t *ir.TypeRef, x string) string {
	if t.Bits != 0 && !t.Signed {
		return fmt.Sprintf(putUnsignedFormat, x)
	}
	return fmt.Sprintf(putIntFormat, x)
}

// floatPrint prints a Float's bits, a Float32's as 8 hex digits.
func floatPrint(_ *driver, t *ir.TypeRef, x string) string {
	if t.Bits == bits32 {
		return fmt.Sprintf(putF32Format, x)
	}
	return fmt.Sprintf(putF64Format, x)
}

// position prints an enum value's declaration position: an @codes enum's through ToPosition.
func (d *driver) position(named ir.Type, x string) string {
	en, ok := named.(*ir.Enum)
	switch {
	case !ok:
		d.malformed(x)
		return ""
	case en.Codes != nil:
		return fmt.Sprintf(putPositionFormat, d.g.pl.Helper(d.enumName(en), cruntime.CToPosition), x)
	}
	return fmt.Sprintf(putIntFormat, x)
}

// refKeyText prints a ref's key: an id's wire key, else its key in its key type.
func (d *driver) refKeyText(t *ir.TypeRef, x string) string {
	if id := d.refID(t); id != "" {
		return fmt.Sprintf(putStrFormat, fmt.Sprintf(callFormat, d.g.pl.Helper(id, cruntime.CToWire), x))
	}
	if k := d.refKey(t); k != nil {
		return d.leaf(k, x)
	}
	return d.leaf(&ir.TypeRef{Kind: types.String}, x)
}

// union prints a literal union's pool string: L and its literal's number, else U and its base read from the wire string.
func (d *driver) union(t *ir.TypeRef, x string) string {
	s := d.fresh(unionVar)
	var b strings.Builder
	fmt.Fprintf(&b, unionDeclFormat, s, x)
	for i, lit := range t.Literals {
		fmt.Fprintf(&b, unionLitFormat, s, quote(lit, true), i+1)
	}
	b.WriteString(putUnionBase)
	base := t.Elem
	if base != nil && base.Kind == types.Ref {
		b.WriteString(putAt)
		base = d.refKey(base)
	}
	if base != nil && base.Kind == types.Enum {
		en, _ := base.Named.(*ir.Enum)
		m := d.fresh(memberVar)
		fmt.Fprintf(&b, unionEnumFormat, d.enumName(en), m, d.g.pl.Helper(d.enumName(en), cruntime.CFromWire), s, d.position(en, m))
	} else {
		fmt.Fprintf(&b, putStrFormat, s)
	}
	b.WriteString(unionEndText)
	return b.String()
}

// bits prints an enc=bits field: B and each member it holds, in code order (CONFORMANCE.md §9.2).
func (d *driver) bits(q, getter, args string, t *ir.TypeRef, opt bool) string {
	var en *ir.Enum
	if t.Elem != nil {
		en, _ = t.Elem.Named.(*ir.Enum)
	}
	if en == nil {
		d.malformed(q)
		return ""
	}
	order := make([]int, len(en.Members))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return codeCompare(en, a, b) })
	l, i, n := d.fresh(listVar), d.fresh(indexVar), d.fresh(countVar)
	length := fmt.Sprintf(callFormat, d.g.pl.Accessor(q, cruntime.CLen), handleArgs(l))
	var b strings.Builder
	if opt {
		fmt.Fprintf(&b, optBitsFormat, l, getter, args)
	} else {
		fmt.Fprintf(&b, bitsFormat, l, getter, args)
	}
	fmt.Fprintf(&b, bitsCountFormat, n)
	for _, m := range order {
		fmt.Fprintf(&b, bitFindFormat, i, length, d.g.pl.Accessor(q, cruntime.CAt), handleArgs(l), d.enumerator(en, en.Members[m]), m, n)
	}
	fmt.Fprintf(&b, bitsCheckFormat, n, length, q)
	return b.String()
}

// codeCompare orders members a and b by their codes as unsigned integers of the code width, as WIRE.md §5.3 writes them.
func codeCompare(en *ir.Enum, a, b int) int {
	if en.Codes == nil {
		return cmp.Compare(a, b)
	}
	x, y := en.Members[a].Code, en.Members[b].Code
	if w := en.Codes.Bits; w > 0 && w < bits64 {
		mask := int64(1)<<w - 1
		return cmp.Compare(x&mask, y&mask)
	}
	return cmp.Compare(x^math.MinInt64, y^math.MinInt64) // the sign bit flipped orders 64-bit codes as unsigned
}
