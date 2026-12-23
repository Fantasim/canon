package cgen

import (
	_ "embed"
	"fmt"
	"slices"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

//go:embed text/case_as.txt
var caseAsText string

// site is where a position's cells are (CL-01, CL-03): a segment of the value and its columns' path in it.
type site struct {
	seg  int
	path string
}

// to is the site of name below s: a field, a case, a branch, a stored result.
func (s site) to(name string) site { return site{s.seg, joinPath(s.path, name)} }

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + qnameSep + name
}

// place is a position (CN-04): its word path, its site, and its row type, "" for a record value's root, whose getters take the container alone (CS-10).
type place struct {
	name string
	site
	row, at string
}

// idx is the position's row index: at when set (a view filled at another row), its handle's, or a record value's one row.
func (p place) idx() string {
	switch {
	case p.at != "":
		return p.at
	case p.row == "":
		return zeroRow
	}
	return rowIndexText
}

// params are an accessor's parameters at p: the container, then the row handle.
func (p place) params(container string) string {
	if p.row == "" {
		return fmt.Sprintf(containerParam, container)
	}
	return fmt.Sprintf(rowParams, container, p.row)
}

// args are the arguments passing p's parameters on.
func (p place) args() string {
	if p.row == "" {
		return cruntime.CParamView
	}
	return rowArgs
}

// walker writes one value's accessors in the plan's order (CODEGEN.md §3.3 CN-04, CN-05; §8a.5): each position's row type and words, each field's getters, the positions below, each recursive class's segment once (CL-02, CS-17).
type walker struct {
	g         *gen
	vb        *vblock
	root      string
	segs      map[ir.Type]bool
	rows      map[string]bool
	rootClass ir.Type
	named     func(word string) string
	empty     string // the bytes an absent string points at, "" for the pool's (CS-21)
}

// accessor is word's accessor at position q (CN-05); a constant's root words are its plan's helpers (CS-08).
func (w *walker) accessor(q, word string) string {
	if w.named != nil && q == w.root {
		return w.named(word)
	}
	return w.g.pl.Accessor(q, word)
}

// value writes the value's root position: a record's or variant's one instance, or a collection's words and its elements (CS-10).
func (w *walker) value() error {
	t := &w.vb.iv.Type
	if c := classOf(bare(t)); c != nil { // an optional record or variant value reads as one (DECISIONS 764)
		if w.recursive(c) {
			w.rootClass = c // its getters read row 0; every other occurrence is a cut, a canon_rec (DECISIONS 750 (4))
		}
		return w.class(place{name: w.root}, c)
	}
	return w.rootColl(bare(t)) // an optional collection value reads as the collection it holds (DECISIONS 764)
}

// classOf is the record or variant t names, nil for another type.
func classOf(t *ir.TypeRef) ir.Type {
	if t.Kind == types.Record || t.Kind == types.Variant {
		return t.Named
	}
	return nil
}

// bare is t without its outer ?.
func bare(t *ir.TypeRef) *ir.TypeRef {
	if t.Kind == types.Optional && t.Elem != nil {
		return t.Elem
	}
	return t
}

// recursive reports a class on a cycle of the package's class graph (CL-02).
func (w *walker) recursive(c ir.Type) bool {
	lay := w.g.lay
	if pkg := ir.PkgOf(c); pkg != w.g.p.Name && w.g.foreignOf(pkg) != nil {
		lay = w.g.foreignOf(pkg).lay // a class graph is its owner's (CL-02), a recursive class its owner's rule (CS-16, CS-17)
	}
	return slices.ContainsFunc(lay.Classes, func(x *clayout.Class) bool { return x.Name == c.QName() })
}

// rowType declares position p's row handle once (CS-06).
func (w *walker) rowType(row string) {
	if row == "" || w.rows[row] {
		return
	}
	if w.rows == nil {
		w.rows = map[string]bool{}
	}
	w.rows[row] = true
	w.vb.h.line(0, rowTypeFormat, row)
}

// class writes position pl holding instances of record or variant c (CS-06, CS-17, CS-22): its row type, Read, ReadRec for a recursive class's segment, then its body.
func (w *walker) class(pl place, c ir.Type) error {
	w.rowType(pl.row)
	if w.recursive(c) {
		w.segs[c] = true
	}
	if err := w.read(pl, c); err != nil {
		return err
	}
	if w.recursive(c) {
		if err := w.readRec(pl, c); err != nil {
			return err
		}
	}
	switch x := c.(type) {
	case *ir.Record:
		return w.members(pl, x.Fields, x.Methods)
	case *ir.Variant:
		return w.variant(pl, x)
	}
	return fmt.Errorf(fmtWrap, errMalformed, c.QName())
}

// segment writes recursive class c's segment, once per value, at its position <V> or <V>_<C> (CL-02, CN-04, CS-17).
func (w *walker) segment(c ir.Type) error {
	if w.segs[c] {
		return nil
	}
	i := slices.IndexFunc(w.vb.lv.Segments, func(s *clayout.Segment) bool { return s.Class == c.QName() })
	if i < 0 {
		return fmt.Errorf(fmtWrap, errMalformed, c.QName())
	}
	name := w.g.pl.SegmentPosition(w.root, &w.vb.iv.Type, c)
	return w.class(place{name: name, site: site{seg: i}, row: w.g.pl.Row(name)}, c)
}

// members writes the getters of a record's or case's fields at pl, then of its stored results (CS-11): an input field and a Never? field have no value.
func (w *walker) members(pl place, fields []*ir.Field, fns []*ir.ExportFn) error {
	for _, f := range fields {
		if f.Input != nil || f.Type.Kind == types.Never {
			continue
		}
		if err := w.field(pl, f, fields); err != nil {
			return fmt.Errorf(fmtWrap, err, f.Name)
		}
	}
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		if err := w.stored(pl, fn); err != nil {
			return fmt.Errorf(fmtWrap, err, fn.Name)
		}
	}
	return nil
}

// field writes field f's getters at pl (CS-11-CS-15): Get<F>, a dependent field's branch getters, a list of dependent values' branch, then the position <P>_<F> of a record, variant or collection.
func (w *walker) field(pl place, f *ir.Field, fields []*ir.Field) error {
	s := pl.to(f.Name)
	if bare(&f.Type).Kind == types.TypeApp {
		return w.dependentField(pl, f, fields)
	}
	q := w.g.pl.FieldPosition(pl.name, f)
	a := &accessor{name: w.g.pl.Getter(pl.name, f, ""), params: pl.params(w.vb.container)}
	if err := w.slot(a, &f.Type, f.Optional, slotAt{s, pl.idx(), q}); err != nil {
		return err
	}
	w.vb.add(a)
	if w.find(s, clayout.RoleDefine) != nil { // a ref D field's Get<F>Value (CS-15)
		value := &accessor{name: w.g.pl.Getter(pl.name, f, cruntime.CValue), params: pl.params(w.vb.container)}
		if err := w.defineGetter(value, slotAt{s, pl.idx(), ""}, f.Optional); err != nil {
			return err
		}
	}
	if t := bare(&f.Type); t.Kind == types.List && t.Elem != nil && t.Elem.Kind == types.TypeApp {
		if err := w.listBranch(pl, f, fields); err != nil {
			return err
		}
	}
	return w.nested(q, &f.Type, s)
}

// stored writes method fn's getter at pl (CS-11): a stored result as a field, its structured result's position <P>_<Fn>; a finite method's cells.
func (w *walker) stored(pl place, fn *ir.ExportFn) error {
	s := pl.to(fn.Name + callMark)
	if len(fn.Params) > 0 {
		return w.cells(pl, fn, s)
	}
	q := w.g.pl.StoredPosition(pl.name, fn)
	a := &accessor{name: w.g.pl.Stored(pl.name, fn), params: pl.params(w.vb.container)}
	if err := w.slot(a, &fn.Result, fn.Result.Kind == types.Optional, slotAt{s, pl.idx(), q}); err != nil {
		return err
	}
	w.vb.add(a)
	return w.nested(q, &fn.Result, s)
}

// nested writes position q of a field, stored result or element of type t whose cells are at s (CN-04): a record's or variant's body, a collection's words; an occurrence of a recursive class reads its segment.
func (w *walker) nested(q string, t *ir.TypeRef, s site) error {
	t = bare(t)
	c := classOf(t)
	switch {
	case c != nil && w.recursive(c):
		return w.segment(c)
	case c != nil:
		return w.class(place{name: q, site: s, row: w.g.pl.Row(q)}, c)
	case containedKinds[t.Kind]:
		return w.coll(q, t, s)
	}
	return nil
}

// variant writes variant position pl's GetKind, then each case with fields' As<Case>, its row type and its getters (CS-06, CS-13).
func (w *walker) variant(pl place, x *ir.Variant) error {
	kind, err := w.column(pl.site, clayout.RoleKind)
	if err != nil {
		return err
	}
	a := &accessor{ret: w.g.plan(x).KindName(x), name: w.g.pl.Accessor(pl.name, cruntime.CGetKind), params: pl.params(w.vb.container)}
	k, err := w.cell(a, kind, pl.idx())
	if err != nil {
		return err
	}
	a.body.write(returned(fmt.Sprintf(castFormat, a.ret, paren(k.vals[0]))))
	w.vb.add(a)
	for i, c := range x.Cases {
		if len(c.Fields) == 0 {
			continue
		}
		q := place{name: w.g.pl.CasePosition(pl.name, c), site: pl.to(c.Name)}
		q.row = w.g.pl.Row(q.name)
		w.rowType(q.row)
		as := &accessor{ret: boolType, name: w.g.pl.CaseAs(pl.name, c), params: fmt.Sprintf(outParam, pl.params(w.vb.container), q.row)}
		as.body.write(fmt.Sprintf(caseAsText, paren(k.vals[0]), i, pl.idx()))
		w.vb.add(as)
		if err := w.members(q, c.Fields, c.Methods); err != nil {
			return fmt.Errorf(fmtWrap, err, c.Name)
		}
	}
	return nil
}

// column is the column of role at s, or malformed IR.
func (w *walker) column(s site, role clayout.Role) (*clayout.Column, error) {
	if c := w.find(s, role); c != nil {
		return c, nil
	}
	return nil, fmt.Errorf(fmtColumn, errMalformed, s.path, role)
}

// find is the column of role at s, nil for none.
func (w *walker) find(s site, role clayout.Role) *clayout.Column {
	if s.seg < 0 || s.seg >= len(w.vb.lv.Segments) {
		return nil
	}
	for _, c := range w.vb.lv.Segments[s.seg].Columns {
		if c.Path == s.path && c.Role == role {
			return c
		}
	}
	return nil
}

// cell renders column c's cell at idx for accessor a, its arrays read from the header when a is written there: a coded
// column's position (DECISIONS 751 (4)).
func (w *walker) cell(a *accessor, c *clayout.Column, idx string) (cellRead, error) {
	return readCell(&reading{b: w.vb.block, col: c, at: idx, inline: w.vb.header(a), position: true})
}

// leafCell renders column c's leaf of type t at idx for accessor a: a coded column's code through t's code table (CL-18).
func (w *walker) leafCell(a *accessor, c *clayout.Column, t *ir.TypeRef, idx string) (cellRead, error) {
	return readCell(&reading{b: w.vb.block, col: c, at: idx, inline: w.vb.header(a), codeTable: w.codeTable(t)})
}

// paren is s in parentheses.
func paren(s string) string { return "(" + s + ")" }
