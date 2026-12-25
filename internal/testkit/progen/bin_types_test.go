package progen_test

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// bkind is a field type of the generated records (ADR-0028 §9 PROGEN-BIN: random types).
type bkind uint8

const (
	bkBool bkind = iota
	bkInt
	bkInt8
	bkUInt8
	bkInt16
	bkUInt16
	bkInt32
	bkUInt32
	bkUInt64
	bkFloat
	bkF32
	bkDur
	bkString
	bkK    // a plain enum
	bkE    // a coded enum with a retired member
	bkV    // a variant with a field-less case
	bkIn   // a record
	bkRef  // a ref into keys, the table of its own package
	bkHeld // a ref into mats, a table of the ids package its readers hold (BINARY.md §6.3)
	bkList
	bkMap
	bkScalars = bkString + 1 // the kinds before it are scalars
	bkLeaves  = bkHeld + 1   // the kinds before it hold no other type
)

// btype is a generated type: its kind, the element of a list or map, a map's key, and whether it is optional.
type btype struct {
	kind bkind
	elem *btype
	key  *btype
	opt  bool
}

// bkindText is the source text of each kind that holds no other type.
var bkindText = map[bkind]string{
	bkBool: "Bool", bkInt: "Int", bkInt8: "Int8", bkUInt8: "UInt8", bkInt16: "Int16", bkUInt16: "UInt16",
	bkInt32: "Int32", bkUInt32: "UInt32", bkUInt64: "UInt64", bkFloat: "Float", bkF32: "Float32",
	bkDur: "Duration", bkString: "String", bkK: "K", bkE: "E", bkV: "V", bkIn: "In", bkRef: "ref keys", bkHeld: "ref mats",
}

// bintRange is each integer kind's bounds; Int and UInt64 are held to TypeScript's safe integers outside the scalars
// production, which marks its lists @ts(bigint).
var bintRange = map[bkind][2]int64{
	bkInt: {-binSafeInt, binSafeInt}, bkInt8: {math.MinInt8, math.MaxInt8}, bkUInt8: {0, math.MaxUint8},
	bkInt16: {math.MinInt16, math.MaxInt16}, bkUInt16: {0, math.MaxUint16}, bkInt32: {math.MinInt32, math.MaxInt32},
	bkUInt32: {0, math.MaxUint32}, bkUInt64: {0, binSafeInt},
}

// text is t's source text.
func (t btype) text() string {
	s := bkindText[t.kind]
	switch t.kind {
	case bkList:
		s = "[" + t.elem.text() + "]"
	case bkMap:
		s = "{" + t.key.text() + ": " + t.elem.text() + "}"
	}
	if t.opt {
		s += "?"
	}
	return s
}

// genType draws a field type: a leaf, a list of leaves or optional scalars, or a map.
func (g *bgen) genType(depth int) btype {
	k := bkind(g.r.Intn(int(bkMap) + 1))
	if depth <= 0 && k >= bkList {
		k = bkind(g.r.Intn(int(bkLeaves)))
	}
	switch k {
	case bkList:
		e := g.genType(0)
		e.opt = e.kind < bkScalars && g.r.OneIn(binOptOneIn)
		return btype{kind: bkList, elem: &e}
	case bkMap:
		keys := []bkind{bkString, bkInt, bkK, bkE, bkRef, bkHeld}
		key := btype{kind: keys[g.r.Intn(len(keys))]}
		e := btype{kind: bkind(g.r.Intn(int(bkScalars)))}
		return btype{kind: bkMap, key: &key, elem: &e}
	}
	return btype{kind: k, opt: g.r.OneIn(binOptOneIn)}
}

// value is a value of t, its constructs counted.
func (g *bgen) value(t btype) string {
	if t.opt {
		g.tag(covOptional)
		if g.r.OneIn(binOptOneIn) {
			return "none"
		}
		t.opt = false
	}
	switch t.kind {
	case bkList:
		return g.listValue(t)
	case bkMap:
		return g.mapValue(t)
	}
	return g.leaf(t.kind)
}

// listValue is a list of t's element.
func (g *bgen) listValue(t btype) string {
	switch {
	case t.elem.kind == bkBool && t.elem.opt:
		g.tag(covBoolOptList)
	case t.elem.kind == bkBool:
		g.tag(covBoolList)
	}
	n := g.r.Intn(binMaxList + 1)
	items := make([]string, n)
	for i := range items {
		items[i] = g.value(*t.elem)
	}
	return "[" + strings.Join(items, ", ") + "]"
}

// mapValue is a map of distinct keys.
func (g *bgen) mapValue(t btype) string {
	seen := map[string]bool{}
	var items []string
	negative := false
	for range binMapKeys {
		k := g.leaf(t.key.kind)
		if seen[k] {
			continue
		}
		seen[k] = true
		negative = negative || strings.HasPrefix(k, "-")
		items = append(items, k+": "+g.value(*t.elem))
	}
	g.tagIf(t.key.kind == bkInt && negative, covMapNegInt)
	g.tag(bmapRows[t.key.kind])
	return "{ " + strings.Join(items, ", ") + " }"
}

// leaf is a value of a kind that holds no other type.
func (g *bgen) leaf(k bkind) string {
	if r, ok := bintRange[k]; ok {
		return strconv.FormatInt(g.intIn(r[0], r[1]), decimalBase)
	}
	switch k {
	case bkBool:
		return strconv.FormatBool(g.r.OneIn(binHalf))
	case bkFloat:
		return g.float()
	case bkF32:
		return g.float32()
	case bkDur:
		g.tag(covDuration)
		return g.duration()
	case bkString:
		return g.str()
	}
	return g.named(k)
}

// named is a value of an enum, the variant, the record or a ref.
func (g *bgen) named(k bkind) string {
	switch k {
	case bkK:
		return pick(g.r, []string{"k0", "k1", "k2"})
	case bkE:
		g.tag(covEnumCodes)
		g.tag(covEnumRetired)
		return pick(g.r, []string{"e1", "e2", "e4"})
	case bkV:
		return g.variant()
	case bkIn:
		return fmt.Sprintf("{ key: %s, n: %s }", g.str(), g.leaf(bkInt8))
	case bkHeld:
		return pick(g.r, []string{"iron", "wood"})
	}
	return pick(g.r, []string{"a", "b"})
}

// variant is a case of V, the field-less one counted.
func (g *bgen) variant() string {
	switch g.r.Intn(binVariantCases) {
	case 0:
		return "c1 { n: " + g.leaf(bkInt16) + " }"
	case 1:
		return "c3 { s: " + g.str() + " }"
	}
	g.tag(covFieldless)
	return "c2"
}

// intIn is an integer of [lo, hi]: a bound one time in binBoundOneIn, else any.
func (g *bgen) intIn(lo, hi int64) int64 {
	if g.r.OneIn(binBoundOneIn) {
		return pick(g.r, []int64{lo, hi, 0, max(lo, -1), min(hi, 1)})
	}
	span := uint64(hi - lo)
	if span == math.MaxUint64 {
		return int64(g.draw())
	}
	return lo + int64(g.draw()%(span+1))
}

// float is a finite Float: an edge one time in binBoundOneIn, else any finite bits.
func (g *bgen) float() string {
	if g.r.OneIn(binBoundOneIn) {
		f := pick(g.r, []string{"0.0", "-0.0", "0.1", "5e-324", "1.7976931348623157e308", "-2.5"})
		g.tagIf(f == "-0.0", covNegZero)
		return f
	}
	f := math.Float64frombits(g.draw())
	if math.IsNaN(f) || math.IsInf(f, 0) {
		f = 1
	}
	return floatLit(strconv.FormatFloat(f, 'g', -1, binFloatBits))
}

// float32 is a finite Float32: an edge one time in binBoundOneIn, the subnormal and -0.0 counted.
func (g *bgen) float32() string {
	if g.r.OneIn(binBoundOneIn) {
		f := pick(g.r, []string{"1.4e-45", "-0.0", "3.4028235e38", "0.5", "-16777216.0"})
		g.tagIf(f == "1.4e-45", covF32Subnormal)
		g.tagIf(f == "-0.0", covNegZero)
		return f
	}
	f := math.Float32frombits(uint32(g.draw()))
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
		f = 1
	}
	return floatLit(strconv.FormatFloat(float64(f), 'g', -1, binFloat32Bits))
}

// floatLit is digits as a Canon float literal: a fraction or an exponent, the exponent unsigned when positive.
func floatLit(s string) string {
	s = strings.Replace(s, "e+", "e", 1)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

// duration is a Duration literal.
func (g *bgen) duration() string {
	if g.r.OneIn(binBoundOneIn) {
		return pick(g.r, []string{"0s", "1ms", "90s", "1h"})
	}
	return strconv.FormatInt(int64(g.draw()%binMaxDurMs), decimalBase) + "ms"
}

// str is a String literal: the empty, non-ASCII and NUL strings counted.
func (g *bgen) str() string {
	s := pick(g.r, []string{"", "é", "日本", `a\u{0}b`, strings.Repeat("z", binLongStr), "repeat", g.ascii()})
	if g.r.OneIn(binAstralOneIn) {
		s = pick(g.r, binAstral)
	}
	g.tagIf(s == "", covStrEmpty)
	g.tagIf(s == "é" || s == "日本" || slices.Contains(binAstral, s), covStrNonASCII)
	g.tagIf(strings.Contains(s, `\u{0}`), covStrNUL)
	return `"` + s + `"`
}

// ascii is a short string of letters, digits and spaces.
func (g *bgen) ascii() string {
	b := make([]byte, g.r.Intn(binMaxStr))
	for i := range b {
		b[i] = binLetters[g.r.Intn(len(binLetters))]
	}
	return string(b)
}

// draw is a uniform 64-bit draw, from three of Rand's 31-bit ones.
func (g *bgen) draw() uint64 {
	return uint64(g.r.Intn(math.MaxInt32))<<binDrawShift ^ uint64(g.r.Intn(math.MaxInt32))<<binDrawMid ^ uint64(g.r.Intn(math.MaxInt32))
}

// pick is one of xs.
func pick[T any](r *progen.Rand, xs []T) T { return xs[r.Intn(len(xs))] }
