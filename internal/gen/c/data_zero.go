package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

//go:embed text/bin/zero.txt
var binZeroText string

// zero writes lv, a view's member of type t, as an absent value's (CODEGEN.md §8a.6 CS-21): a record's or a variant's view through its class's function, a dependent one in place, an empty string at the file's first byte.
func (r *reader) zero(w *writer, depth int, lv string, t *ir.TypeRef) {
	if c := classOf(t); c != nil {
		w.line(depth, binZeroCallFormat, r.zeroer(c), lv)
		return
	}
	if d, ok := t.Named.(*ir.Dependent); ok {
		r.zeroDependent(w, depth, lv+dot, d)
		return
	}
	typ, _, err := r.g.cType(*t)
	if err != nil {
		r.fail(lv)
	}
	if typ == listType || typ == mapType {
		w.line(depth, "%[1]s.p_ = b; %[1]s.at_ = 0u; %[1]s.n_ = 0u;", lv) // in the file, as an empty one's
		return
	}
	zero := fmt.Sprintf(binEmptyFormat, binFileVar)
	if typ != strType {
		zero = (&walker{}).zero(typ)
	}
	w.line(depth, assignFormat, lv, zero)
}

// zeroMember writes a view's member of type t as absent: a canon_rec, which a cut is, holds no place (CS-17).
func (r *reader) zeroMember(w *writer, depth int, lv string, t *ir.TypeRef, cut bool) {
	if cut {
		w.line(depth, "%[1]s.p_ = NULL; %[1]s.at_ = 0u;", lv)
		return
	}
	r.zero(w, depth, lv, t)
}

// zeroBranch writes what a dependent view at target zero holds beside its arm, in either mode: its branch 0 and every define arm's value (DECISIONS 747 (3), 751 (2)).
func (g *gen) zeroBranch(w *writer, depth int, target string, d *ir.Dependent) {
	w.line(depth, assignFormat, target+cruntime.CMemberBranch, fmt.Sprintf(castFormat, g.plan(d).BranchName(d), zeroText))
	for _, br := range d.Branches {
		if ir.DefinesRef(br.Type) {
			w.line(depth, assignFormat, target+g.pl.ViewBranchValueMember(br), zeroText)
		}
	}
}

// zeroDependent writes the dependent view target starts as zero: zeroBranch's, then branch 0's arm.
func (r *reader) zeroDependent(w *writer, depth int, target string, d *ir.Dependent) {
	r.g.zeroBranch(w, depth, target, d)
	if first := d.Branches[0]; first.Type.Kind != types.Never {
		r.zero(w, depth, target+cruntime.CMemberAs+dot+r.g.plan(d).ViewBranchMember(first), &first.Type)
	}
}

// zeroer is the function writing the view of class t as zero, written once and only for a class some value of which may be absent (§2.11).
func (r *reader) zeroer(t ir.Type) string {
	key := fnKey{word: binStemZero, of: t}
	if name, ok := r.made[key]; ok {
		return name
	}
	switch x := t.(type) {
	case *ir.Record:
		r.made[key] = r.cutZero(binStemZero+underscore+x.QName(), r.g.plan(x).ViewName(x), r.zeroUnits(recordClass(x)))
	case *ir.Variant:
		r.made[key] = r.zeroVariant(x)
	}
	return r.made[key]
}

// zeroVariant writes a variant's: its kind 0, then its first case's view, if it has one (CS-20).
func (r *reader) zeroVariant(x *ir.Variant) string {
	pl, first := r.g.plan(x), x.Cases[0]
	var w writer
	w.line(1, assignFormat, cruntime.CParamOut+arrow+cruntime.CMemberKind, fmt.Sprintf(castFormat, pl.KindName(x), zeroText))
	units := []string{w.String()}
	if c := caseClass(x, first); !r.g.pl.Viewless(first) {
		stem := binStemZero + underscore + c.qname
		units = append(units, indent+fmt.Sprintf(binZeroCallFormat, r.cutZero(stem, pl.ViewName(first), r.zeroUnits(c)), cruntime.CParamOut+arrow+cruntime.CMemberAs+dot+pl.ViewCaseMember(first))+newline)
	}
	return r.cutZero(binStemZero+underscore+x.QName(), pl.ViewName(x), units)
}

// zeroUnits are the stores of a class's view, one a member: its presence bytes, each field's member and a define's value, each stored result's.
func (r *reader) zeroUnits(c class) []string {
	pl, out := r.g.pl, cruntime.CParamOut+arrow
	_, bits, err := r.g.members(c)
	if err != nil {
		r.fail(c.qname)
	}
	var units []string
	add := func(lv string, t *ir.TypeRef, cut bool, value string) {
		var w writer
		r.zeroMember(&w, 1, lv, t, cut)
		if value != "" {
			w.line(1, assignFormat, value, zeroText)
		}
		units = append(units, w.String())
	}
	for _, f := range c.fields {
		if !r.g.pl.HoldsField(f) {
			continue
		}
		value := ""
		if ir.DefinesRef(f.Type) {
			value = out + pl.ViewValueMember(f)
		}
		add(out+pl.ViewMember(f), &f.Type, r.g.cutClass(c.qname, f), value)
	}
	for _, fn := range c.fns {
		if !r.g.pl.HoldsResult(fn) {
			continue
		}
		t := bare(&fn.Result)
		if len(fn.Params) > 0 {
			t = cellsType(fn)
		}
		add(out+pl.ViewResultMember(fn), t, false, "")
	}
	var has writer
	for i := range (bits + bitsPerByte - 1) / bitsPerByte {
		has.line(1, hasZeroFormat, out+cruntime.CMemberHas, i)
	}
	return append(units, has.String())
}

// cutZero writes the function of stem writing a view as zero from its units, cut into parts when it is too long.
func (r *reader) cutZero(stem, view string, units []string) string {
	name, calls := r.name(stem), units
	if parts := r.parts(units, binUnusedFile); parts != nil {
		calls = nil
		for i, p := range parts {
			part := r.name(fmt.Sprintf(numberedFormat, stem, i+1))
			r.zeroFn(part, view, p)
			calls = append(calls, fmt.Sprintf(binZeroPartCallFormat, part))
		}
	}
	r.zeroFn(name, view, calls)
	return name
}

// zeroFn writes the function name whose body is units, its stores its own on every compiler (CBR-13).
func (r *reader) zeroFn(name, view string, units []string) {
	body := strings.Join(units, "")
	if _, names := usedIn(body, binFileParameter); names == "" {
		body = binUnusedFile + body
	}
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binZeroText, name, view, body, r.use(binStemPlain)))
}
