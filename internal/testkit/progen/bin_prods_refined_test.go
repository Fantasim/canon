package progen_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// brange is a range refinement of an integer, a byte length or an element count: its bounds, its form (an index of
// brangeFormats), the width an open end is drawn in, and the least value it admits (0 for a length).
type brange struct {
	lo, hi, width, floor int64
	form                 int
}

// brangeFormats write a refinement by its form: `(lo..=hi)`, `(lo..hi)`, `(lo..)`, `(..=hi)`.
var brangeFormats = []string{"(%[1]d..=%[2]d)", "(%[1]d..%[2]d)", "(%[1]d..)", "(..=%[2]d)"}

// text is r as Canon writes it after its base type.
func (r brange) text() string { return fmt.Sprintf(brangeFormats[r.form], r.lo, r.hi) }

// span is the values r admits that the production draws from, least and greatest.
func (r brange) span() (int64, int64) {
	switch r.form {
	case binRefExclusive:
		return r.lo, r.hi - 1
	case binRefOpenHi:
		return r.lo, r.lo + r.width
	case binRefOpenLo:
		return max(r.floor, r.hi-r.width), r.hi
	}
	return r.lo, r.hi
}

// refine is a refinement whose lower bound lies in floor..=floor+width and its upper one past it by at most width+1.
func (g *bgen) refine(floor, width int64) brange {
	from := floor + int64(g.r.Intn(int(width)+1))
	return brange{lo: from, hi: from + 1 + int64(g.r.Intn(int(width)+1)), width: width, floor: floor, form: g.r.Intn(len(brangeFormats))}
}

// inRange is a value r admits: one of its ends one time in binBoundOneIn, so that a mutant's ±1 leaves it.
func (g *bgen) inRange(r brange) int64 {
	lo, hi := r.span()
	if g.r.OneIn(binBoundOneIn) {
		return pick(g.r, []int64{lo, hi})
	}
	return lo + int64(g.r.Intn(int(hi-lo)+1))
}

// atLow is a length or a count r admits, its least one time in two: a mutant one shorter is then refused by the
// refinement (byteLength, elementCount), judged right after the value, before any later rule. A `(..=hi)` range past
// its width has no such least value (span's is hi - width, which a shorter value also meets), so it draws as inRange.
func (g *bgen) atLow(r brange) int64 {
	lo, _ := r.span()
	if g.r.OneIn(binHalf) && (r.form != binRefOpenLo || lo == r.floor) {
		return lo
	}
	return g.inRange(r)
}

// prodRefined is owed 162: a table of refined Ints (a sized one too), Strings by byte length, lists by count and their
// elements, and an optional refined Int; its rows respect them, so value, byteLength and elementCount come from the
// mutants.
func (g *bgen) prodRefined(bool) {
	g.begin()
	n, w := g.refine(-binCodeSpan, 2*binCodeSpan), g.refine(-binCodeSpan, 2*binCodeSpan)
	s, c := g.refine(0, binRefLen), g.refine(0, binRefCount)
	s2, c2 := g.refine(0, binRefLen), g.refine(0, binRefCount)
	g.record("Rf", "n: Int"+n.text(), "w: Int16"+w.text(), "s: String"+s.text(),
		fmt.Sprintf("xs: [Int(0..=%d)]%s", binRefDigit, c.text()), "o: Int"+n.text()+"?", "t: String"+s2.text(), "ys: [Int8]"+c2.text())
	k := 1 + g.r.Intn(binMaxRows)
	rows := make([]string, k)
	for j := range rows {
		o := "none"
		if !g.r.OneIn(binOptOneIn) {
			o = strconv.FormatInt(g.inRange(n), decimalBase)
		}
		rows[j] = fmt.Sprintf("q%d %s", j, fields("n", strconv.FormatInt(g.inRange(n), decimalBase),
			"w", strconv.FormatInt(g.inRange(w), decimalBase), "s", g.strOfBytes(g.atLow(s)), "xs", g.digits(g.atLow(c)), "o", o,
			"t", g.strOfBytes(g.atLow(s2)), "ys", g.digits(g.atLow(c2))))
	}
	g.entries("let refined: table Rf", rows)
	g.tag(covRefInt)
	g.tag(covRefString)
	g.tag(covRefList)
	g.rows(k)
	g.end("refined")
}

// strOfBytes is a String literal of n UTF-8 bytes, a two-byte é now and then.
func (g *bgen) strOfBytes(n int64) string {
	var b strings.Builder
	for left := n; left > 0; {
		if left >= int64(len(binTwoByte)) && g.r.OneIn(binTwoByteOneIn) {
			b.WriteString(binTwoByte)
			left -= int64(len(binTwoByte))
			continue
		}
		b.WriteByte(binLetters[g.r.Intn(len(binLetters))])
		left--
	}
	return strconv.Quote(b.String())
}

// digits is a list of n integers of 0..=binRefDigit, its elements' refinement.
func (g *bgen) digits(n int64) string {
	items := make([]string, n)
	for i := range items {
		items[i] = strconv.Itoa(g.r.Intn(binRefDigit + 1))
	}
	return "[" + strings.Join(items, ", ") + "]"
}

// binRefVariants are the refusals owed 162's refinements are for: some mutant of a run must be refused first with each.
var binRefVariants = []string{variantValue, variantByteLength, variantCount}

// judgeBinVariants fails a run that read at least binRefReads refined values (reads) when no file is refused first with
// one of binRefVariants: a refined file's mutants give elementCount about one time in five, so fewer reads prove nothing.
func judgeBinVariants(t *testing.T, first bindiff.Coverage, reads int) {
	t.Helper()
	if reads < binRefReads {
		return
	}
	for _, v := range binRefVariants {
		if first[v] == 0 {
			t.Errorf("coverage: no file of the %d refined values this run read, nor of their mutants, is refused first with %s", reads, v)
		}
	}
}
