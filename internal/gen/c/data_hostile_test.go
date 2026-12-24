package cgen_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// mutants is how many seeded mutants of each good file the hostile test reads besides its directed ones, pairs how many files with two items replaced.
const (
	mutants = 100
	pairs   = 400
)

// hostile are the files of bindiff's directed set of each file of goods, then n seeded mutants of it (ADR-0028 §9.6).
func hostile(t *testing.T, goods []asked, n int) []asked {
	t.Helper()
	var out []asked
	for _, g := range goods {
		cases, err := bindiff.Hostile(g.bytes, g.p, g.v, nil)
		if err != nil {
			t.Fatalf("%s: %v", g.name, err)
		}
		for _, c := range cases {
			if c.Mode == binwire.Strict {
				out = append(out, asked{g.name + " " + c.Name, g.p, g.v, c.File})
			}
		}
		for i, m := range bindiff.Mutants(g.bytes, n) {
			out = append(out, asked{fmt.Sprintf("%s mutant %d", g.name, i), g.p, g.v, m.File})
		}
	}
	return out
}

// pokes are the files of goods with one byte changed, resealed: to each of a few values the wire gives a meaning.
func pokes(goods []asked) []asked {
	var out []asked
	for _, g := range goods {
		for at := range g.bytes {
			out = append(out, pokesAt(g, at)...)
		}
	}
	return out
}

// pokesAt are g's files with byte at changed.
func pokesAt(g asked, at int) []asked {
	b := g.bytes[at]
	puts := slices.Sorted(slices.Values([]byte{0, 1, 2, 3, 4, 0x7f, 0x80, 0xff, b ^ 1, b ^ 0x20, b ^ 0x40, b + 1, b - 1, b + 2}))
	var out []asked
	for _, x := range slices.Compact(puts) {
		if x == b {
			continue
		}
		file := slices.Clone(g.bytes)
		file[at] = x
		out = append(out, asked{fmt.Sprintf("%s byte %d is %#x", g.name, at, x), g.p, g.v, bindiff.Reseal(file)})
	}
	return out
}

// CODEGEN.md §8a.12 CBR-02, CBR-09, BINARY.md §6 (ADR-0031 §9.2): every directed hostile file of each fixture value, seeded mutants, and each byte, item and key of it changed, read under -fsanitize=address,undefined, get binwire.Verdict's variant, offset and text, or its dump; a refusal leaves the container empty; every refusal the readers name is met.
func TestCBinReadHostile(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	files, met, variants := 0, map[namedRefusal]bool{}, map[string]int{}
	for _, g := range b.good(t, hostileNames...) {
		one := []asked{g} // a value at a time: the files of all of them are too much memory under -race
		asks := slices.Concat(hostile(t, one, mutants), pokes(one), keySwaps(t, one), turns(t, one), swaps(t, one, pairs))
		files += len(asks)
		for _, r := range b.judged(t, sharedProgram(t), asks) {
			if r.refusal == nil {
				continue
			}
			variants[r.refusal.Variant]++
			for _, x := range namesOf(r.refusal) {
				met[namedRefusal{g.p.Name + "." + g.v.Name, x}] = true
			}
		}
	}
	t.Log(files, variants)
	for _, x := range namedRefusals(t, b) {
		if !met[x] && x.Variant != "elementCount" { // TestCBinRefCount's
			t.Errorf("no file of %s is refused %+v", x.value, x.DataRefusal)
		}
	}
}

// namedRefusal is a refusal a value's reader names.
type namedRefusal struct {
	value string
	cgen.DataRefusal
}

// namesOf are what a reader may name of refusal r: its variant, with its site, with its last text.
func namesOf(r *binwire.RefusalError) []cgen.DataRefusal {
	x := cgen.DataRefusal{Variant: r.Variant}
	out := []cgen.DataRefusal{x}
	if len(r.Args) > 1 { // the offset, then the site
		x.Site = fmt.Sprint(r.Args[1])
		out = append(out, x)
	}
	if len(r.Args) > 2 {
		x.What = fmt.Sprint(r.Args[2])
		out = append(out, x)
	}
	return out
}

// namedRefusals are the refusals the readers of the fixtures' values name.
func namedRefusals(t *testing.T, b *dataBuild) []namedRefusal {
	t.Helper()
	var out []namedRefusal
	for _, name := range hostileNames {
		p := b.pkg(t, name)
		all, err := cgen.DataRefusals(p, cEmit(p))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range p.Values {
			if ir.IsContainer(v) && rowCount(b.bins[name+"."+v.Name]) == 0 {
				continue // no change of a file of no row makes one
			}
			for _, x := range all[v.Name] {
				out = append(out, namedRefusal{name + "." + v.Name, x})
			}
		}
	}
	return out
}
