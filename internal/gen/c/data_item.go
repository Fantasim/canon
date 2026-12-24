package cgen

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The checks of a value written as its own bytes (CODEGEN.md §8a.12 CBR-02; BINARY.md §4.1, §4.2, §6.3).
var (
	//go:embed text/bin/at.txt
	binAtText string
	//go:embed text/bin/read_int.txt
	binReadIntText string
	//go:embed text/bin/read_uint.txt
	binReadUintText string
	//go:embed text/bin/read_ordinal.txt
	binReadOrdinalText string
	//go:embed text/bin/read_item.txt
	binReadItemText string
)

// value checks a value of type t written outside a bit area and gives the local that holds what it read, "" for a class: one whose type an argument reading none makes Never is noted at its first byte, judged with its record (BINARY.md §6.3).
func (j *judging) value(depth int, t *ir.TypeRef) string {
	j.noteNones(depth, t.NoneArgs, cruntime.BinOffsetCall)
	if t.Kind == types.Record || t.Kind == types.Variant {
		j.classValue(depth, t)
		return ""
	}
	write, ok := judges[t.Kind]
	if !ok {
		j.r.fail(j.site)
		return ""
	}
	return write(j, depth, t)
}

// local numbers the next local and gives its name.
func (j *judging) local() (int, string) {
	j.n++
	return j.n, binLocalStem + strconv.Itoa(j.n)
}

// at keeps the offset of the item about to be read as at<n> when a check after it names it.
func (j *judging) at(depth, n int, named bool) string {
	if named {
		j.w.textf(depth, binAtText, n)
	}
	return atOf(n)
}

// atOf is the local that keeps the offset of the item whose local is numbered n.
func atOf(n int) string { return binAtStem + strconv.Itoa(n) }

// judgeBool is one byte, 00 or 01 (BINARY.md §4.1).
func judgeBool(j *judging, depth int, _ *ir.TypeRef) string {
	n, x := j.local()
	j.w.textf(depth, binReadItemText, n, boolType, cruntime.BinItemBool)
	return x
}

// judgeInt is a svarint for a signed type, else a uvarint, within the type (`intRange`), then within its refinement.
func judgeInt(j *judging, depth int, t *ir.TypeRef) string {
	return j.integer(depth, t, types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed || t.Bits == 0})
}

// judgeDuration is the svarint of its milliseconds, at most ±9,223,372,036,854 (`intRange`), then its refinement.
func judgeDuration(j *judging, depth int, t *ir.TypeRef) string {
	return j.integer(depth, t, types.DurationType)
}

// integer reads an integer item of basic form b, then checks t's refinement.
func (j *judging) integer(depth int, t *ir.TypeRef, b types.Basic) string {
	n, x := j.local()
	signed := b.K == types.Duration || b.Signed
	cond := outsideOf(t, x, signed)
	at := j.at(depth, n, cond != "")
	j.item(depth, n, b, signed)
	if cond != "" {
		j.refuse(depth, cond, at, j.r.refusal(cruntime.BinVariantValue, j.site, ir.RangeText(t)))
	}
	return x
}

// item reads an integer of basic form b into x<n>.
func (j *judging) item(depth, n int, b types.Basic, signed bool) {
	lo, hi, _ := b.Limits()
	typ := nullText // every int64_t is in range
	if lo != math.MinInt64 || hi != math.MaxInt64 {
		typ = j.r.textExpr(b.String())
	}
	if signed {
		j.w.textf(depth, binReadIntText, n, intMacro(bits64, true, lo), intMacro(bits64, true, hi), typ)
		return
	}
	j.w.textf(depth, binReadUintText, n, intMacro(bits64, false, hi), typ)
}

// outsideOf is the test of an integer x against t's refinement, the sides its stored type implies left out; "" for none.
func outsideOf(t *ir.TypeRef, x string, signed bool) string {
	cond := ""
	if !ir.Implied(t, false) {
		cond = fmt.Sprintf(belowFormat, x, intMacro(bits64, signed, t.Range.Lo.I))
	}
	if ir.Implied(t, true) {
		return cond
	}
	above := fmt.Sprintf(aboveFormat, x, intMacro(bits64, signed, t.Range.Hi.I))
	if !t.Range.HiIncluded {
		above = fmt.Sprintf(binFromFormat, x, intMacro(bits64, signed, t.Range.Hi.I))
	}
	return orOf(cond, above)
}

// orOf is a or b, one alone when the other is "".
func orOf(a, b string) string {
	if a == "" {
		return b
	}
	return a + orText + b
}

// judgeFloat is 8 bytes, or 4 for a Float32, finite and not negative zero, then its refinement: compared as bits, which no target without float registers needs a library for (CBR-13).
func judgeFloat(j *judging, depth int, t *ir.TypeRef) string {
	n, x := j.local()
	typ, bits, item, outside := doubleType, bits64, cruntime.BinItemF64, binStemOutside64
	if width(*t) == bits32 {
		typ, bits, item, outside = floatType, bits32, cruntime.BinItemF32, binStemOutside32
	}
	j.w.textf(depth, binReadItemText, n, typ, item)
	if ir.RangeFailure(t) == "" {
		return x
	}
	lo, hi, err := floatBounds(t.Range, bits)
	if err != nil {
		j.r.fail(j.site)
		return x
	}
	size := bits / bitsPerByte
	cond := fmt.Sprintf(cruntime.BinOutsideFormat, j.r.use(outside), bits, size, lo, hi)
	j.refuse(depth, cond, fmt.Sprintf(cruntime.BinBackFormat, size), j.r.refusal(cruntime.BinVariantValue, j.site, ir.RangeText(t)))
	return x
}

// floatBounds are a Float's refinement as the least and the most place its bits may have in the floats' order, a side it has not the end of that order.
func floatBounds(b *types.Bound, bits int) (lo, hi string, err error) {
	least, most := uint64(0), uint64(math.MaxUint64)>>(bits64-bits)
	if b.HasLo {
		least = floatPlace(b.Lo.F, bits)
	}
	if b.HasHi {
		most = floatPlace(b.Hi.F, bits)
		if !b.HiIncluded {
			most--
		}
	}
	if b.HasLo && !ir.ExactAt(b.Lo.F, bits) || b.HasHi && !ir.ExactAt(b.Hi.F, bits) {
		return "", "", errMalformed
	}
	return fmt.Sprintf(cruntime.BinFloatBitsFormat, bits, least), fmt.Sprintf(cruntime.BinFloatBitsFormat, bits, most), nil
}

// floatPlace is a float's place in the floats' order, as an unsigned integer of its width: its bits with the sign bit set for a positive one, all of them turned for a negative one (text/bin/outside.txt).
func floatPlace(v float64, bits int) uint64 {
	u := math.Float64bits(v + 0) // -0 is 0, which no file holds as -0
	if bits == bits32 {
		u = uint64(math.Float32bits(float32(v + 0)))
	}
	sign := uint64(1) << (bits - 1)
	if u&sign != 0 {
		return ^u & (sign<<1 - 1)
	}
	return u | sign
}

// judgeString is a String or an asset: its length, its UTF-8, then its byte length within its refinement (BINARY.md §4.1).
func judgeString(j *judging, depth int, t *ir.TypeRef) string {
	n, x := j.local()
	cond := lengthOutside(t, fmt.Sprintf(binLengthFormat, x))
	at := j.at(depth, n, cond != "")
	j.w.textf(depth, binReadItemText, n, strType, cruntime.BinItemStr)
	if cond != "" {
		j.refuse(depth, cond, at, j.r.refusal(cruntime.BinVariantByteLength, j.site, ir.RangeText(t)))
	}
	return x
}

// lengthOutside is the test of a length n against t's refinement, a bound no length of a file reaches (BINARY.md §7) taken as that file's size or left out.
func lengthOutside(t *ir.TypeRef, n string) string {
	cond := ""
	if !ir.Implied(t, false) {
		cond = fmt.Sprintf(belowFormat, n, uintText(min(t.Range.Lo.I, binMaxFile)))
	}
	if ir.Implied(t, true) || t.Range.Hi.I >= binMaxFile {
		return cond
	}
	if t.Range.HiIncluded {
		return orOf(cond, fmt.Sprintf(aboveFormat, n, uintText(t.Range.Hi.I)))
	}
	return orOf(cond, fmt.Sprintf(binFromFormat, n, uintText(t.Range.Hi.I)))
}

// uintText is a uint32_t constant.
func uintText(v int64) string { return strconv.FormatInt(v, decimalBase) + lowerUnsigned }

// judgeEnum is a member's ordinal, below the member count (`member`, BINARY.md §4.2).
func judgeEnum(j *judging, depth int, t *ir.TypeRef) string {
	en, ok := t.Named.(*ir.Enum)
	if !ok {
		j.r.fail(j.site)
		return ""
	}
	return j.ordinal(depth, len(en.Members), cruntime.BinVariantMember, t)
}

// ordinal reads an ordinal below count into a local, else variant naming type t.
func (j *judging) ordinal(depth, count int, variant string, t *ir.TypeRef) string {
	n, x := j.local()
	j.w.textf(depth, binReadOrdinalText, n, count, variant, j.r.textExpr(binwire.TypeName(t)))
	return x
}

// class checks a record or a variant through its class's function; a record that writes no byte has none.
func (j *judging) classValue(depth int, t *ir.TypeRef) {
	if t.Named == nil || ir.ZeroSize(t) {
		return
	}
	if j.steps.holds(t) {
		j.steps.down(&j.w, depth, t.Named)
		if j.steps.cycle.keyed {
			j.w.text(depth, "if (c->err->code != CANON_BIN_OK) return 0u;")
		}
		return
	}
	o := j.r.under(j.of, t)
	_, args := o.params()
	j.w.textf(depth, binJudgeCallText, j.r.judge(t, o), args)
}
