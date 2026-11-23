package ir

import (
	"slices"
	"strconv"

	"github.com/fantasim/canonlang/internal/types"
)

// ResultColumn is one expected-value column of a translated fn's conformance vector: Name in every target, Path the field names from the result to it (nil for the result itself), Type the value it holds (Bool for a presence), Presence for the presence of the optional result or of the optional sub-record at Path, Optional for an optional scalar field, one column holding its value and its presence.
type ResultColumn struct {
	Name     string
	Path     []string
	Type     TypeRef
	Presence bool
	Optional bool
}

// ResultColumns is the one sequence of a translated fn's expected-value columns, which the plans, the generators and conform walk alike (CONFORMANCE.md §7.2; DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC)): a scalar result is `want`; an optional result first its presence `wantOk`, then `want`, or for a record its fields; a record's scalar fields depth first in declaration order, each `want<N>` numbered from 1 in the sequence, an optional sub-record a presence `want<N>` then its fields. A number is a position, never a field's name, so every consumer must take this sequence and never rebuild it.
func ResultColumns(fn *ExportFn) []ResultColumn {
	t, optional := goUnwrap(fn.Result)
	var out []ResultColumn
	if optional {
		out = append(out, ResultColumn{Name: goWant + goOKSuffix, Type: TypeRef{Kind: types.Bool}, Presence: true})
	}
	rec, isRec := t.Named.(*Record)
	if t.Kind != types.Record || !isRec {
		return append(out, ResultColumn{Name: goWant, Type: t})
	}
	w := columnWalk{out: out, open: map[*Record]bool{}}
	w.record(rec, nil)
	return w.out
}

// columnWalk numbers a record's columns in sequence; open guards a refused recursive result (E9004), whose plan is still built.
type columnWalk struct {
	out  []ResultColumn
	n    int
	open map[*Record]bool
}

func (w *columnWalk) record(r *Record, path []string) {
	if w.open[r] {
		return
	}
	w.open[r] = true
	for _, f := range r.Fields {
		at := append(slices.Clone(path), f.Name)
		sub, isRec := f.Type.Named.(*Record)
		switch {
		case f.Type.Kind == types.Record && isRec && f.Optional:
			w.add(ResultColumn{Path: at, Type: TypeRef{Kind: types.Bool}, Presence: true})
			w.record(sub, at)
		case f.Type.Kind == types.Record && isRec:
			w.record(sub, at)
		default:
			w.add(ResultColumn{Path: at, Type: f.Type, Optional: f.Optional})
		}
	}
	delete(w.open, r)
}

func (w *columnWalk) add(c ResultColumn) {
	w.n++
	c.Name = goWant + strconv.Itoa(w.n)
	w.out = append(w.out, c)
}

// vectorOwn are the names a translated fn's vector struct holds besides its inputs: each expected-value column, Go's ok of an optional field's column with okSuffix, and the code; an input taking one is escaped with `_` (CONFORMANCE.md §7.2).
func vectorOwn(fn *ExportFn, okSuffix string) []string {
	var out []string
	for _, c := range ResultColumns(fn) {
		out = append(out, c.Name)
		if c.Optional && okSuffix != "" {
			out = append(out, c.Name+okSuffix)
		}
	}
	return append(out, goVectorCode)
}
