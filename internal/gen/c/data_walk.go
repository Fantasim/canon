package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The accessors of the collections a row holds (CODEGEN.md §8a.6 CS-14, CS-20, CS-23; §8a.12 CBS-06).
var (
	//go:embed text/bin/within.txt
	binWithinText string
	//go:embed text/bin/len_in.txt
	binLenInText string
	//go:embed text/bin/begin_in.txt
	binBeginText string
	//go:embed text/bin/find_in.txt
	binFindInText string
	//go:embed text/bin/found.txt
	binFoundText string
	//go:embed text/bin/read_rec.txt
	binReadRecText string
)

// dataWalk writes the accessors of a data value's positions below its root, by the names ir.CNamePlan gives them (CN-04, CN-05): the collections, whatever records hold them, and the segment of each recursive class met so far.
type dataWalk struct {
	d        *dataValue
	segments map[ir.Type]bool
}

// root walks the value's rows: those of a recursive class are its segment (CN-04).
func (w *dataWalk) root(t ir.Type) {
	if w.d.r.cycles.Recursive(t) {
		w.segment(t)
		return
	}
	w.class(w.d.root, t)
}

// segment writes, once a value, the words of recursive class t's own position, which every one of its occurrences below the rows reads through: its ReadRec, which gives the view a canon_rec holds (CL-02, CS-17), and what its members have.
func (w *dataWalk) segment(t ir.Type) {
	if w.segments[t] {
		return
	}
	w.segments[t] = true
	r := w.d.r
	p, view, fill := r.g.pl.SegmentPosition(w.d.root, &w.d.v.Type, t), r.g.plan(t).ViewName(t), r.filler(t)
	w.d.add(word{
		ret: voidType, name: r.g.pl.Accessor(p, cruntime.CReadRec), params: fmt.Sprintf(readRecParams, w.d.typ, view), args: "v, h, out",
		body: fmt.Sprintf(binReadRecText, w.within(), fill, r.pass(fill)),
	}, "")
	w.class(p, t)
}

// class walks the values of a record or a variant at position p.
func (w *dataWalk) class(p string, t ir.Type) {
	switch x := t.(type) {
	case *ir.Record:
		w.members(p, x.Fields, x.Methods)
	case *ir.Variant:
		for _, c := range x.Cases {
			if len(c.Fields) > 0 {
				w.members(w.d.r.g.pl.CasePosition(p, c), c.Fields, c.Methods)
			}
		}
	}
}

// members walks what a record or a case at position p writes: each field, its lists of a define's keys with their values, each stored result, each finite method's cells.
func (w *dataWalk) members(p string, fields []*ir.Field, fns []*ir.ExportFn) {
	pl := w.d.r.g.pl
	for _, s := range writtenOf(fields, fns).order {
		switch {
		case isCells(s):
			w.cells(p, s.Fn)
			w.nested(pl.CellPosition(p, s.Fn), bare(&s.Fn.Result), false)
		case s.Fn != nil:
			w.nested(pl.StoredPosition(p, s.Fn), bare(&s.Fn.Result), false)
		default:
			q, t := pl.FieldPosition(p, s.Field), &s.Field.Type
			w.nested(q, t, isMask(s))
			if t.Kind == types.List && ir.DefinesOf(w.d.r.g.p, ir.DefineTarget(*t)) != nil {
				w.defineValue(q, t)
			}
		}
	}
}

// nested walks a value of type t at position q: a class's values, a collection's words and its elements', a list written as a mask when mask says so.
func (w *dataWalk) nested(q string, t *ir.TypeRef, mask bool) {
	switch c := classOf(t); {
	case c != nil && w.d.r.cycles.Recursive(c):
		w.segment(c)
	case c != nil:
		w.class(q, c)
	case containedKinds[t.Kind]:
		w.collection(&sequence{q: q, t: t, mask: mask})
	}
}

// sequence is a collection at position q: its type, whether it is a mask of its members' codes, and the parameter naming its handle.
type sequence struct {
	q    string
	t    *ir.TypeRef
	mask bool
}

// isMap reports a map or a dependent map.
func (s *sequence) isMap() bool { return s.t.Kind == types.Map || s.t.Kind == types.DepMap }

// param names the handle, and handle is its type.
func (s *sequence) param() string {
	if s.isMap() {
		return cruntime.CParamMap
	}
	return cruntime.CParamList
}

func (s *sequence) handle() string {
	if s.isMap() {
		return mapType
	}
	return listType
}

// placeOf is the place handle h holds (ADR-0031 §4.4).
func placeOf(h string) string { return h + ".p_" }

// values is the run of a collection's elements, or of a map's values: after its keys, for one that has them.
func (s *sequence) values() run {
	from := placeOf(s.param())
	if s.isMap() || s.t.Kind == types.Table {
		from = fmt.Sprintf(addRowFormat, from, fmt.Sprintf(handleAtFormat, s.param()))
	}
	return run{handle: s.param(), from: from, t: s.t.Elem, mask: s.mask}
}

// keys is the run of a map's keys, or of a table field's, which its retired bits stand before.
func (s *sequence) keys() run {
	if s.isMap() {
		return run{handle: s.param(), from: placeOf(s.param()), t: s.t.Key}
	}
	from := fmt.Sprintf(addRowFormat, placeOf(s.param()), fmt.Sprintf(binSetBytesFormat, fmt.Sprintf(handleCountFormat, s.param())))
	return run{handle: s.param(), from: from, t: &ir.TypeRef{Kind: types.String}}
}

// collection writes the words of s, then those of what its elements or values hold (CS-14).
func (w *dataWalk) collection(s *sequence) {
	pl, d := w.d.r.g.pl, w.d
	d.inl.write(fmt.Sprintf(binLenInText, pl.Accessor(s.q, cruntime.CLen), d.typ, s.handle(), s.param()))
	word, read := cruntime.CAt, cruntime.CReadAt
	switch {
	case s.isMap():
		word, read = cruntime.CValueAt, cruntime.CReadValueAt
		w.element(s, cruntime.CKeyAt, s.keys())
		w.find(s)
	case s.t.Kind == types.Table:
		w.element(s, cruntime.CKey, s.keys())
		w.retired(s)
		w.find(s)
	case s.t.KeyedBy != nil:
		w.find(s)
	}
	e := bare(s.t.Elem)
	c := classOf(e)
	switch dep, _ := e.Named.(*ir.Dependent); {
	case dep != nil:
		w.branches(s, dep)
	case c == nil:
		w.element(s, word, s.values())
	case !pl.Viewless(c) || s.t.Elem.Kind == types.Optional:
		w.element(s, read, s.values())
	}
	if s.t.Elem.Kind != types.Optional && (c == nil || !pl.Viewless(c)) {
		w.cursor(s)
	}
	q := s.q
	if c == nil {
		q = pl.ElemPosition(q)
	}
	w.nested(q, e, false)
}

// params are the parameters of an accessor of s: the container and the handle.
func (w *dataWalk) params(s *sequence) string {
	return fmt.Sprintf(handleParams, w.d.typ, s.handle(), s.param())
}

// element writes the accessor word of a value of r by its index.
func (w *dataWalk) element(s *sequence, name string, r run) {
	args := selfName + argSep + s.param() + ", i"
	w.d.add(w.value(word{name: w.d.r.g.pl.Accessor(s.q, name), params: fmt.Sprintf(indexParams, w.params(s)), args: args}, r), "")
}

// retired writes a table field's Retired.
func (w *dataWalk) retired(s *sequence) {
	bits := run{handle: s.param(), from: placeOf(s.param()), t: &ir.TypeRef{Kind: types.Bool}}
	w.element(s, cruntime.CRetired, bits)
}

// defineValue writes the AtValue of a list of a define table's keys (CBS-07): the value of element i's.
func (w *dataWalk) defineValue(q string, t *ir.TypeRef) {
	s := &sequence{q: q, t: t}
	body := w.at(s.values(), func(f *fill) {
		f.w.line(1, declFormat, strType, binLocalStem)
		f.w.line(1, declFormat, durationType, heldVar+" = 0")
		f.load(1, binLocalStem, heldVar, t.Elem)
		f.w.write(returned(heldVar))
	})
	w.d.add(word{ret: durationType, name: w.d.r.g.pl.Accessor(q, cruntime.CAtValue), params: fmt.Sprintf(indexParams, w.params(s)), args: "v, l, i", body: body}, "")
}

// branches writes a dependent element's At<Branch>, each true when element i's tag names it; a branch of no value has none.
func (w *dataWalk) branches(s *sequence, dep *ir.Dependent) {
	for b, br := range dep.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		typ := w.typeOf(&br.Type)
		body := w.at(s.values(), func(f *fill) {
			f.w.textf(1, binSwitchOpenText, binOrdinalCall)
			f.w.textf(1, binSwitchArmText, caseLabels(dep, b))
			f.load(nestedDepth, outValue, "", &br.Type)
			f.w.lines(nestedDepth, returned(trueText))
			f.w.text(1, blockClose)
			f.w.lines(1, binSwitchAllText)
			f.r.zero(&f.w, 1, outValue, &br.Type)
			f.w.write(returned(falseText))
		})
		params := fmt.Sprintf(outParam, fmt.Sprintf(indexParams, w.params(s)), typ)
		w.d.add(word{ret: boolType, name: w.d.r.g.pl.AtBranch(s.q, br), params: params, args: "v, l, i, out", body: body}, "")
	}
}

// cells writes the reader of finite method fn's cells by its parameters (CS-20): <Fn>Cell, or Read<Fn>Cell for a record's or a variant's view, none for a required one that holds nothing (DECISIONS 782 (2)): the ordinal of the cell in the names of the method's parameters, then a function of its own, whose names they cannot take.
func (w *dataWalk) cells(p string, fn *ir.ExportFn) {
	var name string
	pl := w.d.r.g.pl
	switch c := classOf(bare(&fn.Result)); {
	case c == nil:
		name = pl.CellFn(p, fn)
	case !pl.Viewless(c) || fn.Result.Kind == types.Optional:
		name = pl.ReadCellFn(p, fn)
	default:
		return
	}
	at, err := (&walker{g: w.d.r.g}).ordinals(fn, false)
	if err != nil {
		w.d.r.fail(fn.Name)
		return
	}
	r, l := w.d.r, cruntime.CParamList
	params := fmt.Sprintf(cellsParams, w.d.typ, l)
	cell := w.value(word{name: r.name("cell_" + pl.CellPosition(p, fn)), params: fmt.Sprintf(indexParams, params)}, run{handle: l, from: placeOf(l), t: &fn.Result})
	levels, _ := usedIn(cell.body, binLevelsParameter)
	r.fns.blank()
	r.fns.write("static " + fmt.Sprintf(definedFnFormat, cell.ret, cell.name, cell.params+levels, cell.body))
	x := word{ret: cell.ret, name: name, params: fmt.Sprintf(cellsParams, w.d.typ, cruntime.CParamCells) + argSep + at.params}
	x.args = selfName + argSep + cruntime.CParamCells + argSep + at.args
	call := fmt.Sprintf("%s(v, %s, (uint32_t)(%s)%s)", cell.name, cruntime.CParamCells, at.ordinal, cell.args)
	if levels != "" {
		call = strings.TrimSuffix(call, ")") + argSep + binLevelsVar + ")"
	}
	if out := cell.args; out != "" {
		x.params, x.args = x.params+strings.TrimPrefix(cell.params, fmt.Sprintf(indexParams, params)), x.args+out
	}
	for _, check := range at.checks {
		x.body += indented(check+newline, 1)
	}
	if cell.ret == voidType {
		x.body += fmt.Sprintf("    %s;\n", call)
	} else {
		x.body += returned(call)
	}
	w.d.add(x, "")
}

// typeOf is the C type of a value of type t.
func (w *dataWalk) typeOf(t *ir.TypeRef) string {
	typ, _, err := w.d.r.g.cType(*t)
	if err != nil {
		w.d.r.fail(w.d.v.Name)
	}
	return typ
}
