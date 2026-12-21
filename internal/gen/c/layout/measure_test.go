package clayout_test

import (
	"flag"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// The measurements of the spec's two open layout choices (CODEGEN.md §8a.2 CL-02, CL-16): off unless asked.
var (
	measureStrings = flag.String("measure.strings", "", "project directory whose packages CL-16's two string forms are costed over (\"examples\" for examples/)")
	measureKeep    = flag.String("measure.keep", "", "comma-separated roots of -measure.strings kept as declared; every other root is redirected to an empty directory")
	measureWalk    = flag.Bool("measure.walk", false, "cost CL-02's two walk orders over the recursive fixture")
)

// costP is CL-05's P(m, w): the bytes of m packed codes of width w.
func costP(m, w int) int {
	switch {
	case w == 0 || m == 0:
		return 0
	case w <= 25:
		return (m*w+7)/8 + 3
	case w <= 57:
		return (m*w+7)/8 + 7
	}
	return 8 * m
}

func costB(n int) int { return 8 * ((n + 63) / 64) }

// costR is CL-08's rank directory: a counter per 64 rows at the narrowest of 1, 2 or 4 bytes holding k.
func costR(n, k int) int {
	width := 4
	if k < 1<<8 {
		width = 1
	} else if k < 1<<16 {
		width = 2
	}
	return width * ((n + 63) / 64)
}

func wOf(x uint64) int { return bits.Len64(x) }

// codeCells are a column's rows: presence and code.
type codeCells struct {
	present []bool
	codes   []uint64
}

func (c codeCells) k() int {
	k := 0
	for _, p := range c.present {
		if p {
			k++
		}
	}
	return k
}

// costInt is CL-06's fewest bytes of an integer column over its forms and codings: frame of reference,
// dictionary when dict, identity when identity (a row-index column; never dictionary-coded).
func costInt(c codeCells, dict, identity bool) int {
	n, k := len(c.present), c.k()
	if k == 0 {
		return 0
	}
	var present []uint64
	for i, p := range c.present {
		if p {
			present = append(present, c.codes[i])
		}
	}
	lo, hi := slices.Min(present), slices.Max(present)
	distinct := slices.Compact(slices.Sorted(slices.Values(present)))
	if len(distinct) == 1 && k == n {
		return 0
	}
	type coding struct {
		top   uint64
		extra int
	}
	codings := []coding{{hi - lo, 0}}
	if dict {
		codings = append(codings, coding{uint64(len(distinct) - 1), len(distinct) * entryBytes(hi)})
	}
	best := -1
	for _, cd := range codings {
		best = minCost(best, formsCost(n, k, cd.top, cd.extra, len(distinct) == 1))
	}
	if identity {
		best = minCost(best, identityCost(c, n, k))
	}
	return best
}

// formsCost is the fewest bytes over CL-06's forms for one coding whose largest code is top, with extra
// dictionary bytes; the sentinel form is refused when top is the largest code.
func formsCost(n, k int, top uint64, extra int, equal bool) int {
	w := wOf(top)
	if k == n {
		return costP(n, w) + extra
	}
	best := -1
	if top != ^uint64(0) {
		best = costP(n, wOf(top+1)) + extra
	}
	best = minCost(best, costB(n)+costP(n, w)+extra)
	best = minCost(best, costB(n)+costR(n, k)+costP(k, w)+extra)
	if equal {
		best = minCost(best, costB(n))
	}
	return best
}

// identityCost is the identity coding's bytes where every present index is its row, or its rank, plus one base.
func identityCost(c codeCells, n, k int) int {
	byRow, byRank, rank := true, true, 0
	var rowBase, rankBase uint64
	for i, p := range c.present {
		if !p {
			continue
		}
		if rank == 0 {
			rowBase, rankBase = c.codes[i]-uint64(i), c.codes[i]
		}
		byRow = byRow && c.codes[i]-uint64(i) == rowBase
		byRank = byRank && c.codes[i]-uint64(rank) == rankBase
		rank++
	}
	switch {
	case byRow && k == n:
		return 0
	case byRow:
		return costB(n)
	case byRank:
		return costB(n) + costR(n, k)
	}
	return -1
}

func minCost(a, b int) int {
	if a < 0 || b >= 0 && b < a {
		return b
	}
	return a
}

func entryBytes(hi uint64) int {
	for _, b := range []int{1, 2, 4} {
		if hi < 1<<(8*b) {
			return b
		}
	}
	return 8
}

// costFloat is the fewest bytes of a float column: raw at its width, or a float dictionary.
func costFloat(c codeCells, size int) int {
	n, k := len(c.present), c.k()
	if k == 0 {
		return 0
	}
	raw := n * size
	if k < n {
		raw = min(costB(n)+n*size, costB(n)+costR(n, k)+k*size)
	}
	var present []uint64
	for i, p := range c.present {
		if p {
			present = append(present, c.codes[i])
		}
	}
	d := len(slices.Compact(slices.Sorted(slices.Values(present))))
	return min(raw, formsCost(n, k, uint64(d-1), d*size, d == 1))
}

// stringCells are a string column's rows: presence, offset and length.
type stringCells struct {
	codeCells
	lengths []uint64
}

// costLengthColumn is CL-16 (a): offset and length columns sharing one presence, or a pair dictionary.
func costLengthColumn(c stringCells) int {
	n, k := len(c.present), c.k()
	if k == 0 {
		return 0
	}
	var offs, lens []uint64
	for i, p := range c.present {
		if p {
			offs, lens = append(offs, c.codes[i]), append(lens, c.lengths[i])
		}
	}
	wo, lo, hi := wOf(slices.Max(offs)), slices.Min(lens), slices.Max(lens)
	lcost := func(m int) int { return costP(m, wOf(hi-lo)) }
	best := costP(n, wo) + lcost(n)
	if k < n {
		best = costB(n) + costP(n, wo) + lcost(n)
		best = min(best, costP(n, wOf(slices.Max(offs)+1))+lcost(n))
		best = min(best, costB(n)+costR(n, k)+costP(k, wo)+lcost(k))
	}
	return min(best, pairDictionary(c, offs, lens))
}

// pairDictionary is (a)'s pair dictionary: the distinct (offset, length) pairs and a code column under CL-06's forms.
func pairDictionary(c stringCells, offs, lens []uint64) int {
	type pair struct{ off, n uint64 }
	var pairs []pair
	for i := range offs {
		pairs = append(pairs, pair{offs[i], lens[i]})
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		if a.off != b.off {
			return int(a.off) - int(b.off)
		}
		return int(a.n) - int(b.n)
	})
	pairs = slices.Compact(pairs)
	index := codeCells{present: c.present, codes: make([]uint64, len(c.present))}
	for i, p := range c.present {
		if p {
			index.codes[i] = uint64(slices.Index(pairs, pair{c.codes[i], c.lengths[i]}))
		}
	}
	d := len(pairs)
	lo, hi := slices.Min(lens), slices.Max(lens)
	return costP(d, wOf(slices.Max(offs))) + costP(d, wOf(hi-lo)) + costInt(index, false, false)
}

// readCells are a column's rows read back from its arrays.
func readCells(c *clayout.Column, rows int) stringCells {
	out := stringCells{codeCells: codeCells{present: make([]bool, rows), codes: make([]uint64, rows)}, lengths: make([]uint64, rows)}
	for r := range rows {
		out.present[r], out.codes[r], out.lengths[r] = cellAt(c, r)
	}
	return out
}

// valueBytes are every column's fewest bytes but strings', a row-index column's identity coding allowed.
func valueBytes(v *clayout.Value) int {
	total := 0
	for _, s := range v.Segments {
		for _, c := range s.Columns {
			cc := readCells(c, s.Rows).codeCells
			switch c.Kind {
			case clayout.CellFloat32:
				total += costFloat(cc, 4)
			case clayout.CellFloat64:
				total += costFloat(cc, 8)
			case clayout.CellCode:
				total += costInt(cc, c.Role != clayout.RoleRow && c.Role != clayout.RoleEnds, c.Role == clayout.RoleRow)
			case clayout.CellString:
			}
		}
	}
	return total
}

// formBytes are a package's pool and string cells in form f: every string column of every value, the id
// keys, and the name and wire tables of its enums and variants.
type formBytes struct {
	pool, cells, columns, strCells int
}

func stringBytes(p *ir.Package, lay *clayout.Package) formBytes {
	out := formBytes{pool: len(lay.Pool.Bytes)}
	cost := func(c stringCells) {
		out.columns++
		out.strCells += c.k()
		if lay.Pool.Form == clayout.LengthPrefix {
			out.cells += costInt(c.codeCells, true, false)
		} else {
			out.cells += costLengthColumn(c)
		}
	}
	for _, v := range lay.Values {
		for _, c := range stringColumns(v) {
			cost(c)
		}
	}
	for _, table := range nameTables(p) {
		cost(poolCells(lay.Pool, table))
	}
	return out
}

// nameTables are the strings of each enum's and variant's name and wire tables, by position.
func nameTables(p *ir.Package) [][]string {
	var out [][]string
	for _, t := range p.Types {
		var names, wires []string
		switch x := t.(type) {
		case *ir.Enum:
			for _, m := range x.Members {
				names, wires = append(names, m.Name), append(wires, m.Wire)
			}
		case *ir.Variant:
			for _, c := range x.Cases {
				names, wires = append(names, c.Name), append(wires, c.Wire)
			}
		default:
			continue
		}
		out = append(out, names, wires)
	}
	return out
}

func poolCells(pool *clayout.Pool, strs []string) stringCells {
	out := stringCells{codeCells: codeCells{present: make([]bool, len(strs)), codes: make([]uint64, len(strs))}, lengths: make([]uint64, len(strs))}
	for i, s := range strs {
		out.present[i], out.codes[i], out.lengths[i] = s != "", clayout.PoolOffset(pool, s), uint64(len(s))
	}
	return out
}

// CODEGEN.md §8a.2 CL-16's measurement: pool and string-cell bytes of each form, per package and overall.
func TestMeasureStringForms(t *testing.T) {
	if *measureStrings == "" {
		t.Skip("a measurement: run with -measure.strings=<project dir> (or examples)")
	}
	pkgs := measuredIR(t)
	var b strings.Builder
	var total [2]formBytes
	fmt.Fprintf(&b, "package\tcolumns\tcells\ta.pool\ta.cells\ta.total\tb.pool\tb.cells\tb.total\n")
	for _, p := range pkgs {
		var row [2]formBytes
		for i, f := range stringForms {
			lay, err := clayout.Layout(p, f)
			if err != nil {
				fmt.Fprintf(&b, "%s\trefused: %v\n", p.Name, err)
				row[1] = formBytes{pool: -1}
				break
			}
			row[i] = stringBytes(p, lay)
			total[i].pool, total[i].cells = total[i].pool+row[i].pool, total[i].cells+row[i].cells
			total[i].columns, total[i].strCells = total[i].columns+row[i].columns, total[i].strCells+row[i].strCells
		}
		if row[1].pool < 0 {
			continue
		}
		fmt.Fprintf(&b, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", p.Name, row[0].columns, row[0].strCells,
			row[0].pool, row[0].cells, row[0].pool+row[0].cells, row[1].pool, row[1].cells, row[1].pool+row[1].cells)
	}
	a, bb := total[0].pool+total[0].cells, total[1].pool+total[1].cells
	fmt.Fprintf(&b, "TOTAL\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", total[0].columns, total[0].strCells,
		total[0].pool, total[0].cells, a, total[1].pool, total[1].cells, bb)
	choice := "(a) length column"
	if bb < a {
		choice = "(b) length prefix"
	}
	fmt.Fprintf(&b, "fewer bytes: %s\n", choice)
	t.Log("\n" + b.String())
}

// measuredIR is the IR of the project -measure.strings names, its roots but -measure.keep's on empty directories.
func measuredIR(t *testing.T) []*ir.Package {
	t.Helper()
	if *measureStrings == "examples" {
		return exampleIR(t)
	}
	dir := *measureStrings
	roots := rootsOf(t, dir)
	for _, keep := range strings.Split(*measureKeep, ",") {
		if _, ok := roots[keep]; ok && keep != "" {
			delete(roots, keep)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "project.canon")); err != nil {
		t.Fatal(err)
	}
	return analyzed(t, dir, roots, false)
}

// CODEGEN.md §8a.2 CL-02's measurement: the recursive fixture's bytes under CL-06's costs in each walk order.
func TestMeasureWalkOrders(t *testing.T) {
	if !*measureWalk {
		t.Skip("a measurement: run with -measure.walk")
	}
	pkgs := fixtureIR(t, recursiveDir)
	var b strings.Builder
	fmt.Fprintf(&b, "value\trow-major\tfield-major\n")
	var sum [2]int
	for _, p := range pkgs {
		row, err := clayout.Layout(p, clayout.LengthColumn)
		if err != nil {
			t.Fatal(err)
		}
		field, err := clayout.LayoutFieldMajor(p, clayout.LengthColumn)
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range row.Values {
			r := valueBytes(v) + valueStrings(v)
			f := valueBytes(field.Values[i]) + valueStrings(field.Values[i])
			sum[0], sum[1] = sum[0]+r, sum[1]+f
			fmt.Fprintf(&b, "%s.%s\t%d\t%d\n", p.Name, v.Name, r, f)
		}
	}
	fmt.Fprintf(&b, "TOTAL\t%d\t%d\n", sum[0], sum[1])
	t.Log("\n" + b.String())
}

func valueStrings(v *clayout.Value) int {
	total := 0
	for _, s := range v.Segments {
		for _, c := range s.Columns {
			if c.Kind == clayout.CellString {
				total += costLengthColumn(readCells(c, s.Rows))
			}
		}
	}
	return total
}

// stringColumns are v's string columns, its id keys last, read back.
func stringColumns(v *clayout.Value) []stringCells {
	var out []stringCells
	for _, s := range v.Segments {
		for _, c := range s.Columns {
			if c.Kind == clayout.CellString {
				out = append(out, readCells(c, s.Rows))
			}
		}
	}
	if v.Keys != nil {
		out = append(out, readCells(v.Keys, v.Len))
	}
	return out
}
