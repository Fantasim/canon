package golden

import (
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// A const has no JSON golden (emit json writes none), so the reference reads its evaluated value (SHELL.md SH-04, ADR-0029 §5.2).
const (
	floatLow    = -6
	floatHigh   = 21
	bitsFloat32 = 32
	bitsFloat64 = 64
	textZero    = "0"
	expMark     = "e"
	expPlus     = "+"
	expMinus    = "-"
	noValueFmt  = "SH-13: the reference reads no const value of type %T"
	refChainFmt = "SH-09: a const ref into a keyed list has no reference here"
)

// floatText is WIRE.md §7.2's text of a float: the shortest digits that read back, laid out as ECMAScript's Number::toString.
func floatText(x float64, bits int) string {
	if x == 0 {
		return textZero
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(x, 'e', -1, bits), expMark)
	n, _ := strconv.Atoi(exp)
	if n+1 > floatLow && n+1 <= floatHigh {
		return strconv.FormatFloat(x, 'f', -1, bits)
	}
	sign := expPlus
	if n < 0 {
		sign, n = expMinus, -n
	}
	return mant + expMark + sign + strconv.Itoa(n)
}

// keyString is a key as SH-09 writes it: an integer in decimal, any other key as its string.
func keyString(k value.Key) string {
	if k.IsInt {
		return strconv.FormatInt(k.I, decimal)
	}
	return k.S
}

// scalarText is the text SH-09 writes for a scalar value, false for any other.
func scalarText(t *testing.T, v value.Value) (string, bool) {
	t.Helper()
	switch x := v.(type) {
	case *value.Bool:
		return strconv.FormatBool(x.V), true
	case *value.Int:
		return strconv.FormatInt(x.V, decimal), true
	case *value.Float:
		if x.T == types.Float32Type {
			return floatText(x.V, bitsFloat32), true
		}
		return floatText(x.V, bitsFloat64), true
	case *value.Dur:
		return strconv.FormatInt(x.Ms, decimal), true
	case *value.Str:
		return x.V, true
	case *value.Member:
		return x.Enum.Members[x.Index].Wire, true
	case *value.Ref:
		if rt, ok := x.T.Base().(*types.RefType); ok && rt.Target.KeyedBy != nil {
			t.Fatal(refChainFmt)
		}
		return keyString(x.Key), true
	}
	return "", false
}

// convValue reads an evaluated value as the reference's decoded value: a none, a scalar's text, a record's fields, a collection's elements and keys.
func convValue(t *testing.T, v value.Value) *rv {
	t.Helper()
	if text, ok := scalarText(t, v); ok {
		return scalarOf(text)
	}
	switch x := v.(type) {
	case nil, *value.None:
		return noneValue
	case *value.Record:
		return convRecord(t, x)
	case *value.List:
		return convList(t, x)
	case *value.Map:
		out := &rv{kind: rvColl, keyed: true}
		for i, k := range x.Keys {
			text, _ := scalarText(t, k)
			out.keys = append(out.keys, text)
			out.elems = append(out.elems, convValue(t, x.Vals[i]))
		}
		return out
	case *value.Table:
		out := &rv{kind: rvColl, keyed: true}
		for _, e := range x.Entries {
			out.keys = append(out.keys, keyString(e.Ident.Key))
			out.retired = append(out.retired, e.Ident.Retired)
			out.elems = append(out.elems, convRecord(t, e))
		}
		return out
	}
	t.Fatalf(noValueFmt, v)
	return nil
}

// convRecord is a record's fields by position, an input field absent.
func convRecord(t *testing.T, x *value.Record) *rv {
	t.Helper()
	rec := recordOf(x.T.Base())
	out := &rv{kind: rvRecord, elems: make([]*rv, len(x.Fields))}
	for i, f := range x.Fields {
		if rec.Fields[i].Input == nil {
			out.elems[i] = convValue(t, f)
		}
	}
	return out
}

// convList is a list's elements, and a keyed list's keys.
func convList(t *testing.T, x *value.List) *rv {
	t.Helper()
	lt := x.T.Base().(*types.ListType)
	out := &rv{kind: rvColl, keyed: lt.KeyedBy != nil}
	for _, e := range x.Elems {
		el := convValue(t, e)
		out.elems = append(out.elems, el)
		if lt.KeyedBy != nil {
			out.keys = append(out.keys, el.elems[lt.KeyedBy.Index].text)
		}
	}
	return out
}
