package gogen_test

import (
	"strconv"
	"strings"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The packages the nesting test reads: chains of records whose deepest value lies at level 4, 512 (the deepest a reader admits) and 513 (the first it refuses), a record of four members that holds itself, and the package another package's class comes from.
const (
	pushCall     = ".Push()"
	funcWord     = "\nfunc "
	shallowChain = 3
	deepChain    = 512
	selfMembers  = 4
	nestPkg      = "ch"
	otherPkg     = "fb"
	nodeRecord   = "Node"
	foreignNode  = "bin_fb_Node"
)

// nestChain is a data-mode package whose keyed list holds a record C0, keyed by k, whose field next holds C1, and so on down to C<n−1>, which holds an Int: a row's deepest value lies at level n + 1 (BINARY.md §7).
func nestChain(n int) *ir.Package {
	recs := make([]*ir.Record, n)
	for i := range recs {
		recs[i] = &ir.Record{Pkg: nestPkg, Name: "C" + strconv.Itoa(i)}
	}
	p := &ir.Package{Name: nestPkg, Dir: nestPkg, Emits: []*ir.Emit{goData(nestPkg, nestPkg)}}
	for i, rec := range recs {
		next := intT
		if i+1 < n {
			next = typed(recs[i+1], types.Record)
		}
		rec.Fields = append(rec.Fields, wired("next", "next", "", next))
		p.Types = append(p.Types, rec)
	}
	recs[0].Fields = append(recs[0].Fields, wired("k", "k", "", strT))
	elem := typed(recs[0], types.Record)
	p.Values = append(p.Values, &ir.Value{Name: "chain", Schema: "ch.C0@00000001", Type: ir.TypeRef{
		Kind: types.List, Elem: &elem, KeyedBy: &ir.KeyField{Name: "k", WirePath: []string{"k"}},
	}})
	return p
}

// nestTable is nestChain of n records whose last record holds, besides its Int, a nested table of records holding an Int (BINARY.md §4.7): its keys and records lie one level below it.
func nestTable(n int) *ir.Package {
	p := nestChain(n)
	slot := &ir.Record{Pkg: nestPkg, Name: "Slot", Fields: []*ir.Field{wired("n", "n", "", intT)}}
	row := typed(slot, types.Record)
	last := p.Types[len(p.Types)-1].(*ir.Record)
	last.Fields = append(last.Fields, wired("slots", "slots", "", ir.TypeRef{Kind: types.Table, Elem: &row}))
	p.Types = append(p.Types, slot)
	return p
}

// nestRows is a data-mode package of nestPkg whose keyed list rows holds a record R, keyed by k, with the fields fields gives it, which may name R, and the types they declare.
func nestRows(fields func(r ir.TypeRef) ([]*ir.Field, []ir.Type)) *ir.Package {
	rec := &ir.Record{Pkg: nestPkg, Name: "R"}
	row := typed(rec, types.Record)
	more, decls := fields(row)
	rec.Fields = append([]*ir.Field{wired("k", "k", "", strT)}, more...)
	p := &ir.Package{Name: nestPkg, Dir: nestPkg, Types: append([]ir.Type{rec}, decls...), Emits: []*ir.Emit{goData(nestPkg, nestPkg)}}
	p.Values = append(p.Values, &ir.Value{Name: "rows", Schema: "ch.R@00000001", Type: ir.TypeRef{
		Kind: types.List, Elem: &row, KeyedBy: &ir.KeyField{Name: "k", WirePath: []string{"k"}},
	}})
	return p
}

// nestList is R holding a list of R.
func nestList() *ir.Package {
	return nestRows(func(r ir.TypeRef) ([]*ir.Field, []ir.Type) {
		return []*ir.Field{wired("kids", "kids", "", listT(r))}, nil
	})
}

// nestMap is R holding a map from String to R.
func nestMap() *ir.Package {
	return nestRows(func(r ir.TypeRef) ([]*ir.Field, []ir.Type) {
		return []*ir.Field{wired("byName", "byName", "", ir.TypeRef{Kind: types.Map, Key: &strT, Elem: &r})}, nil
	})
}

// nestCase is R holding a variant V whose case more holds an R, and whose case none holds nothing.
func nestCase() *ir.Package {
	return nestRows(func(r ir.TypeRef) ([]*ir.Field, []ir.Type) {
		v := &ir.Variant{Pkg: nestPkg, Name: "V", Cases: []*ir.Case{
			{Name: "more", Wire: "more", Fields: []*ir.Field{wired("r", "r", "", r)}}, {Name: "none", Wire: "none"},
		}}
		return []*ir.Field{wired("v", "v", "", typed(v, types.Variant))}, []ir.Type{v}
	})
}

// nestNested is R holding a nested table of S, and S a nested table of S.
func nestNested() *ir.Package {
	return nestRows(func(ir.TypeRef) ([]*ir.Field, []ir.Type) {
		s := &ir.Record{Pkg: nestPkg, Name: "S"}
		row := typed(s, types.Record)
		s.Fields = []*ir.Field{wired("n", "n", "", intT), wired("subs", "subs", "", ir.TypeRef{Kind: types.Table, Elem: &row})}
		return []*ir.Field{wired("slots", "slots", "", ir.TypeRef{Kind: types.Table, Elem: &row})}, []ir.Type{s}
	})
}

// nestTranslated is R with a translated method taking an R, which has no byte in the file (WIRE.md §5.11).
func nestTranslated() *ir.Package {
	return nestRows(func(ir.TypeRef) ([]*ir.Field, []ir.Type) {
		return []*ir.Field{wired("n", "n", "", intT)}, nil
	})
}

// nestForeign is R holding fb's Node?, Node holding a Node? of its own; fb's own emit reads a flat record only, so the reader that must enter levels is this package's bin_fb_Node.
func nestForeign() *ir.Package {
	node := &ir.Record{Pkg: otherPkg, Name: nodeRecord}
	nodeT := typed(node, types.Record)
	node.Fields = []*ir.Field{wired("x", "x", "", intT), opt(wired("next", "next", "", nodeT))}
	flat := &ir.Record{Pkg: otherPkg, Name: "Flat", Fields: []*ir.Field{wired("x", "x", "", intT)}}
	other := &ir.Package{Name: otherPkg, Dir: otherPkg, Types: []ir.Type{node, flat}, Emits: []*ir.Emit{goData(otherPkg, otherPkg)}}
	other.Values = []*ir.Value{{Name: "flat", Schema: "fb.Flat@00000001", Type: typed(flat, types.Record)}}
	p := nestRows(func(ir.TypeRef) ([]*ir.Field, []ir.Type) {
		return []*ir.Field{opt(wired("node", "node", "", nodeT))}, nil
	})
	p.Imports = []*ir.PackageRef{{Name: otherPkg, Dir: otherPkg, Emits: other.Emits}}
	return p
}

// funcBody is the text of the function name in src, "" when src declares none.
func funcBody(src, name string) string {
	_, rest, ok := strings.Cut(src, "func "+name+"(")
	if !ok {
		return ""
	}
	body, _, _ := strings.Cut(rest, funcWord)
	return body
}

// nestCaseRow is one row of TestBinPushOnlyWhereNests: whether the reader of p calls Push, and the function that must when in is set.
type nestCaseRow struct {
	name string
	p    *ir.Package
	push bool
	in   string
}

// nestCases are TestBinPushOnlyWhereNests' rows.
func nestCases() []nestCaseRow {
	translated := nestTranslated()
	rec := translated.Types[0].(*ir.Record)
	rec.Methods = []*ir.ExportFn{{Name: "same", Kind: ir.FnTranslated, File: "r.canon", Order: 1, Result: intT,
		Params: []*ir.Param{{Name: "other", Type: typed(rec, types.Record)}}, Body: &ir.Lit{T: intT, V: &value.Int{}}}}
	return []nestCaseRow{
		{name: "a chain of 3 records", p: nestChain(shallowChain)},
		{name: "a chain of 510 records", p: nestChain(deepChain - 1 - 1)},
		{name: "a chain of 512 records", p: nestChain(deepChain), push: true},
		{name: "a chain of 3 records holding a nested table", p: nestTable(shallowChain)},
		{name: "a chain of 511 records holding a nested table", p: nestTable(deepChain - 1), push: true},
		{name: "a record holding itself", p: wideData(selfMembers, 0), push: true},
		{name: "a record holding a list of itself", p: nestList(), push: true},
		{name: "a record holding a map of itself", p: nestMap(), push: true},
		{name: "a record holding itself in a variant's case", p: nestCase(), push: true},
		{name: "a nested table of records holding a nested table of themselves", p: nestNested(), push: true},
		{name: "another package's class holding itself", p: nestForeign(), push: true, in: foreignNode},
		{name: "a record whose translated method takes itself", p: translated},
	}
}

// BINARY.md §7, §6.3 ("Nesting"): a reader enters each level with Push only where a value it reads can lie past level 512, so depth is judged wherever it can refuse: in the reader of a chain of 512 records, whose deepest value lies at level 513, of a chain of 511 holding a nested table, and of a class holding itself through a field, a list, a map, a variant's case, a nested table, or as another package's class (the Push in this package's reader of it); never in the reader of a chain of 3 or 510 records, whose deepest values lie at level 4 and 512, nor of a chain of 3 whose last record holds a nested table (its keys and records at level 5, their fields at 6), nor of a record whose only path to itself is a translated method, which has no byte in the file (WIRE.md §5.11).
func TestBinPushOnlyWhereNests(t *testing.T) {
	t.Parallel()
	for _, c := range nestCases() {
		files, err := gogen.Generate(c.p, c.p.Emits[0])
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		src := mainSource(files)
		if src == "" || !strings.Contains(src, "func bin") {
			t.Fatalf("%s: no binary reader was written", c.name)
		}
		if got := strings.Contains(src, pushCall); got != c.push {
			t.Errorf("%s: the reader calls Push: %v, want %v", c.name, got, c.push)
		}
		if c.in != "" && !strings.Contains(funcBody(src, c.in), pushCall) {
			t.Errorf("%s: %s calls no Push", c.name, c.in)
		}
	}
}
