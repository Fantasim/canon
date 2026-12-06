package binwire

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// keyForm is how a key is written in a key column (BINARY.md §5.5): a String, an integer or code, an enum ordinal.
type keyForm uint8

// keyOf is a key as the file writes it: its form, its text (keyString) or its number (an integer, a code, an
// ordinal), and for an integer whether it is a svarint.
type keyOf struct {
	form   keyForm
	s      string
	n      int64
	signed bool
}

// compareKeys orders keys as the order section and a ref domain do: strings by bytes, numbers by value (§5.5).
func compareKeys(a, b keyOf) int {
	if a.form == keyString {
		return cmp.Compare(a.s, b.s)
	}
	return cmp.Compare(a.n, b.n)
}

// refKeyOf is the key a ref of type t with key k writes (BINARY.md §4.9): at its chain's leaf, a coded table's code, else the key as a value of the leaf's key type.
func refKeyOf(t *ir.TypeRef, k value.Key) (keyOf, error) {
	leaf := ir.RefLeaf(*t)
	if leaf.Coded != nil {
		return codeOf(leaf.Coded, k.Text())
	}
	if leaf.Key == nil {
		return keyOf{}, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return plainKey(leaf.Key, k)
}

// plainKey is k as a value of the key type kt: a String, an integer, or an enum's ordinal.
func plainKey(kt *ir.TypeRef, k value.Key) (keyOf, error) {
	switch {
	case kt.Kind == types.Int && k.IsInt:
		return keyOf{form: keyInt, n: k.I, signed: kt.Signed}, nil
	case kt.Kind == types.Enum && !k.IsInt:
		if en, ok := kt.Named.(*ir.Enum); ok && ir.MemberIndex(en, k.S) >= 0 {
			return keyOf{form: keyEnum, n: int64(ir.MemberIndex(en, k.S))}, nil
		}
	case kt.Kind == types.String && !k.IsInt:
		return keyOf{form: keyString, s: k.S}, nil
	}
	return keyOf{}, fmt.Errorf(fmtKind, ErrInternal, kt.Kind)
}

// codeOf is the code of key in the coded table set: svarint for a signed code type (BINARY.md §4.9).
func codeOf(set *ir.IDSet, key string) (keyOf, error) {
	i := slices.Index(set.Keys, key)
	if i < 0 || i >= len(set.Codes) {
		return keyOf{}, fmt.Errorf(fmtAt, ErrInternal, whyCode)
	}
	return keyOf{form: keyInt, n: set.Codes[i], signed: set.Signed}, nil
}

// writeKey writes a ref's key: a String, a svarint or uvarint, an ordinal's uvarint.
func (e *encoder) writeKey(k keyOf) error {
	switch k.form {
	case keyString:
		return e.text(k.s)
	case keyInt:
		return e.intOf(k.signed, k.n)
	case keyEnum:
		if k.n < 0 {
			return fmt.Errorf(fmtAt, ErrInternal, whyRange)
		}
		e.uvarint(uint64(k.n))
	}
	return nil
}

// ref is a ref value: its key, a coded table's code (BINARY.md §4.9).
func (e *encoder) ref(t *ir.TypeRef, v value.Value) error {
	r, ok := v.(*value.Ref)
	if !ok {
		return mismatch(t, v)
	}
	k, err := refKeyOf(t, r.Key)
	if err != nil {
		return err
	}
	return e.writeKey(k)
}

// union is a literal union: selector 0 then a base value, or k for literal k; a base value whose wire is a string equal to a literal is that literal (BINARY.md §4.10, TYPES.md §13.2). The base adds no level.
func (e *encoder) union(t *ir.TypeRef, v value.Value) error {
	if t.Elem == nil {
		return mismatch(t, v)
	}
	if s, ok := wireString(t.Elem, v); ok {
		if i := slices.Index(t.Literals, s); i >= 0 {
			e.uvarint(uint64(i + 1))
			return nil
		}
	}
	e.uvarint(0)
	return e.value(t.Elem, v)
}

// wireString is v's JSON wire, a value of base, when it is a string (WIRE.md §5.9): a String's text, an enum member's wire without @json(codes), a ref's key at its chain's leaf when that key is a string, an enum leaf's member wire without @json(codes).
func wireString(base *ir.TypeRef, v value.Value) (string, bool) {
	switch x := v.(type) {
	case *value.Str:
		return x.V, true
	case *value.Member:
		if x.Enum != nil && !x.Enum.WireCodes && x.Index >= 0 && x.Index < len(x.Enum.Members) {
			return x.Enum.Members[x.Index].Wire, true
		}
	case *value.Ref:
		return refWire(base, x.Key)
	}
	return "", false
}

// refWire is the JSON wire of key k of a ref of type t when it is a string: an integer key's is a number, an enum leaf's its member's wire, or its code under @json(codes) (WIRE.md §5.9, DECISIONS 456).
func refWire(t *ir.TypeRef, k value.Key) (string, bool) {
	if k.IsInt || t == nil || t.Kind != types.Ref {
		return "", false
	}
	en, isEnum := ir.RefKeyEnum(*t)
	if !isEnum {
		return k.S, true
	}
	if i := ir.MemberIndex(en, k.S); i >= 0 && !en.JSONCodes {
		return en.Members[i].Wire, true
	}
	return "", false
}
