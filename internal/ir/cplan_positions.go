package ir

import (
	"slices"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/types"
)

// cValueWalk declares one stored value's names in the plan's scope, depth first in declaration order as clayout lays its segments out (CODEGEN.md §3.3 CN-03 to CN-05; §8a.2 CL-01, CL-02; §8a.5): each position's row type and words, each field's getters, the positions below, and each recursive class's one segment when first met.
type cValueWalk struct {
	pl     *CNamePlan
	v      *Value
	r      cValueRoot
	origin string
	item   any
	segs   map[Type]bool
}

// cValueRoot are a stored value's own names: its root position, container and acquisition, how a collision of them is reported (derived when built on Canon names alone), and whether its rows are a lookup's cells, each returned by the function (CS-25).
type cValueRoot struct {
	root, container, acquire string
	note                     foreignNote
	cells                    bool
}

// valueRoot are let v's own names: its container and root position on its Canon name alone, its acquisition renamed by @c(name:) (CN-03; DECISIONS 744 (3)).
func (pl *CNamePlan) valueRoot(v *Value) cValueRoot {
	return cValueRoot{pl.RootPosition(v), pl.Container(v), pl.Acquire(v), foreignNote{derived: true}, false}
}

// resultRoot are fn's stored result's own names, each renamed by fn's @c(name:) (DECISIONS 747 (1)).
func (pl *CNamePlan) resultRoot(fn *ExportFn) cValueRoot {
	return cValueRoot{pl.ResultPosition(fn), pl.ResultContainer(fn), pl.ResultAcquire(fn), foreignNote{}, fn.Kind == FnLookup}
}

// cWordSet are a collection position's own words below a value's root (CS-14) and at it (CS-10).
type cWordSet struct {
	field, root []string
}

// declareValue declares stored value v's names for origin at item (CN-03, CN-04; §8a.3 CS-04, §8a.5 CS-10): a scalar value's accessor alone; else its container, its acquisition, or in a data emit its open (cValueWalk.open), and its root position's names; a lookup's result the position of one cell's record, variant or collection, which the function returns (DECISIONS 747 (4)).
func (pl *CNamePlan) declareValue(v *Value, r cValueRoot, origin string, item any) {
	t := refBare(&v.Type)
	if !cContainedKinds[t.Kind] {
		pl.put(origin, item, nil, foreignNote{}, func() string { return r.acquire })
		return
	}
	w := &cValueWalk{pl: pl, v: v, r: r, origin: origin, item: item, segs: map[Type]bool{}}
	w.own(r.container)
	if pl.data() {
		w.open()
	} else {
		pl.put(origin, item, nil, foreignNote{}, func() string { return r.acquire })
	}
	if r.cells {
		w.nested(r.root, t.Elem, w.own)
		return
	}
	w.root(r.root, t)
}

// refBare is t without its outer `?`.
func refBare(t *TypeRef) *TypeRef {
	if t.Kind == types.Optional && t.Elem != nil {
		return t.Elem
	}
	return t
}

// put declares name for origin at item; a name origin holds already is a nested name of a second value at the same root position, whose meeting the root's own names report (E8005 derived), so it is not declared twice.
func (w *cValueWalk) put(name, origin string, item any) {
	if w.pl.sc.names[name] != origin {
		w.pl.put(origin, item, nil, foreignNote{}, func() string { return name })
	}
}

// own declares a name of the value's root position, reported as its container's collisions are.
func (w *cValueWalk) own(name string) {
	w.pl.put(w.origin, w.item, nil, w.r.note, func() string { return name })
}

// root declares the root position p of a value of type t (CS-10): a record's or variant's one instance; a container's words, then its rows' or its values' names.
func (w *cValueWalk) root(p string, t *TypeRef) {
	if c := classOf(t); c != nil {
		w.class(p, c, false, w.own)
		return
	}
	for _, word := range w.collWords(t, true) {
		w.own(w.pl.Accessor(p, word))
	}
	if t.Elem != nil {
		w.elems(p, t.Elem, w.own, true)
	}
}

// collWords are a collection position's words but its elements' positions (CS-10 at a value's root, CS-14 below it): its kind's own, no cursor over optional elements or values (DECISIONS 750 (2)) or those of a record without a view (780 (2)), a table's Get and GetId at the root, a coded one's alone in data mode, whose other ids are strings (CS-23), then its elements' or values'.
func (w *cValueWalk) collWords(t *TypeRef, root bool) []string {
	set := cCollWords[t.Kind]
	if t.Kind == types.List && t.KeyedBy != nil {
		set = cKeyedWords
	}
	words := slices.Clone(set.field)
	switch {
	case root:
		words = slices.Clone(set.root)
	case t.Elem != nil && (t.Elem.Kind == types.Optional || !w.pl.held(t.Elem)):
		words = slices.DeleteFunc(words, func(w string) bool { return w == cruntime.CBegin || w == cruntime.CNext })
	}
	if root && t.Kind == types.Table && tableRecord(w.v) != nil && (!w.pl.data() || w.v.Type.Coded != nil) {
		words = append(words, cruntime.CGet, cruntime.CGetID)
	}
	if t.Elem == nil {
		return words
	}
	return append(words, w.elemWords(t, root)...)
}

// elemWords are the words a collection's elements or values give its position (CS-14): a map's ValueAt; At below the root but for dependent elements, which have At<Branch>; ReadAt or ReadValueAt for records and variants below the root. A data emit has no row handles of nested records and variants, which At and ValueAt give (CS-23), and reads an optional one of a record without a view, whose rows a baked emit gives alone (DECISIONS 780 (2)).
func (w *cValueWalk) elemWords(t *TypeRef, root bool) []string {
	e, isMap := t.Elem, isMapKind(t.Kind)
	class, reads := classOf(refBare(e)) != nil, w.pl.held(e)
	if w.pl.data() {
		reads = w.pl.readsView(e)
	}
	var out []string
	switch {
	case w.pl.data() && class:
	case isMap:
		out = append(out, cruntime.CValueAt)
	case !root && dependentOf(e) == nil:
		out = append(out, cruntime.CAt)
	}
	if !root && class && reads {
		out = append(out, readWord(isMap))
	}
	return out
}

// readWord is the word reading a collection's record or variant element into its view: a map's ReadValueAt, a list's ReadAt (CS-14).
func readWord(isMap bool) string {
	if isMap {
		return cruntime.CReadValueAt
	}
	return cruntime.CReadAt
}

// elems declares the names the elements, or the values, of type e of a collection at p give it (CS-14, CS-17): a record's or variant's rows and body, the segment of a recursive class unless the value's rows are its instances, the position <P>_Elem of collections, a dependent value's At<Branch>.
func (w *cValueWalk) elems(p string, e *TypeRef, put func(string), root bool) {
	e = refBare(e)
	c := classOf(e)
	switch {
	case c != nil && w.pl.cycles.Recursive(c) && (!root || rowClass(&w.v.Type) != c):
		w.segment(c)
	case c != nil:
		w.class(p, c, true, put)
	case cContainedKinds[e.Kind]:
		w.coll(w.pl.ElemPosition(p), e, put)
	case dependentOf(e) != nil:
		for _, b := range dependentOf(e).Branches {
			put(w.pl.AtBranch(p, b))
		}
	}
}

// coll declares collection position p of type t: its words, then its elements' names.
func (w *cValueWalk) coll(p string, t *TypeRef, put func(string)) {
	for _, word := range w.collWords(t, false) {
		put(w.pl.Accessor(p, word))
	}
	if t.Elem != nil {
		w.elems(p, t.Elem, put, false)
	}
}

// class declares position p holding instances of record or variant c (CS-06, CS-17, CS-22): its row type where rows hold them, a recursive value's own being canon_recs, Read unless the class has no view, ReadRec for a recursive class's segment, then its body. A data emit has a row type and a Read at the root position alone, a record value's Read taking no row (§8a.12 CBR-04).
func (w *cValueWalk) class(p string, c Type, row bool, put func(string)) {
	recursive, data := w.pl.cycles.Recursive(c), w.pl.data()
	handles := !data || p == w.r.root
	if handles && row {
		put(w.pl.Row(p))
	}
	if handles && !w.pl.Viewless(c) {
		put(w.pl.Accessor(p, cruntime.CRead))
	}
	if recursive {
		w.segs[c] = true
		put(w.pl.Accessor(p, cruntime.CReadRec))
	}
	switch x := c.(type) {
	case *Record:
		w.members(p, x.QName(), x.Fields, x.Methods)
	case *Variant:
		w.variant(p, x)
	}
}

// segment declares recursive class c's segment, once per value, under c's names (CL-02, CS-17).
func (w *cValueWalk) segment(c Type) {
	if w.segs[c] {
		return
	}
	w.segs[c] = true
	w.class(w.pl.SegmentPosition(w.r.root, &w.v.Type, c), c, true, func(name string) { w.put(name, c.QName(), c) })
}

// variant declares variant position p's GetKind, then each case with fields' As<Case>, its position's row type and its members (CS-06, CS-13).
func (w *cValueWalk) variant(p string, v *Variant) {
	w.baked(w.pl.Accessor(p, cruntime.CGetKind), v.QName(), v)
	for _, c := range v.Cases {
		if len(c.Fields) == 0 {
			continue
		}
		at := v.QName() + qnameSep + c.Name
		q := w.pl.CasePosition(p, c)
		w.baked(w.pl.CaseAs(p, c), at, c)
		w.baked(w.pl.Row(q), at, c)
		w.members(q, at, c.Fields, c.Methods)
	}
}

// members declares the getters of a record's or case's fields at position p, then of its stored results (CS-11): an input field and a Never? field have no value (viewHolds), a translated method no column.
func (w *cValueWalk) members(p, owner string, fields []*Field, fns []*ExportFn) {
	for _, f := range fields {
		if viewHolds(f) {
			w.field(p, owner+qnameSep+f.Name, f)
		}
	}
	for _, fn := range fns {
		if fn.Kind != FnTranslated {
			w.stored(p, owner+qnameSep+fn.Name, fn)
		}
	}
}

// field declares field f's names at record position p (CS-11 to CS-15): Get<F>, a define ref's Get<F>Value, a dependent field's branch getters, all a baked emit's alone, the position <P>_<F> of a record, variant or collection, and a [ref D] list's AtValue, a field's list alone carrying its elements' define values (CS-14, CS-15).
func (w *cValueWalk) field(p, origin string, f *Field) {
	getter := func(name string) { w.baked(name, origin, f) }
	getter(w.pl.Getter(p, f, ""))
	if DefinesRef(f.Type) {
		getter(w.pl.Getter(p, f, cruntime.CValue))
	}
	w.branches(p, f, getter)
	put, q := func(name string) { w.put(name, origin, f) }, w.pl.FieldPosition(p, f)
	w.nested(q, &f.Type, put)
	if f.Type.Kind == types.List && DefineTarget(f.Type) != nil {
		put(w.pl.Accessor(q, cruntime.CAtValue))
	}
}

// branches declares a dependent field's Get<F>Branch and, for one value, each branch's Get<F>As<Branch> and a define ref's Get<F>As<Branch>Value (CS-13); a list of dependent values has its branch getter alone, its elements' At<Branch> being its position's (CS-14).
func (w *cValueWalk) branches(p string, f *Field, put func(string)) {
	t, list := &f.Type, f.Type.Kind == types.List && f.Type.Elem != nil
	if list {
		t = t.Elem
	}
	d := dependentOf(t)
	if d == nil {
		return
	}
	put(w.pl.Getter(p, f, cruntime.CBranch))
	for _, b := range d.Branches {
		if !list {
			put(w.pl.Getter(p, f, BranchAs(b)))
		}
		if !list && DefinesRef(b.Type) {
			put(w.pl.Getter(p, f, BranchAs(b)+cruntime.CValue))
		}
	}
}

// nested declares position q, which a record, variant or collection of type t takes below its record (CN-04); an occurrence of a recursive class takes none, reading its segment's rows.
func (w *cValueWalk) nested(q string, t *TypeRef, put func(string)) {
	t = refBare(t)
	switch c := classOf(t); {
	case c != nil && w.pl.cycles.Recursive(c):
		w.segment(c)
	case c != nil:
		w.class(q, c, true, put)
	case cContainedKinds[t.Kind]:
		w.coll(q, t, put)
	}
}

// stored declares method fn's names at record position p (CS-11, CS-20): its stored result, or its finite method, pfx_<P>_<Fn>, a baked emit's alone; a stored result's position <P>_<Fn> as a field's (CL-03: a stored result is a column as a field is); a finite method's cell reader, a data emit's of a record or variant Read<Fn>Cell, none for a required record without a view (DECISIONS 779 (1), 780 (2)), and its cells' position <P>_<Fn>Cell (CN-04).
func (w *cValueWalk) stored(p, origin string, fn *ExportFn) {
	put := func(name string) { w.put(name, origin, fn) }
	w.baked(w.pl.Stored(p, fn), origin, fn)
	if len(fn.Params) == 0 {
		w.nested(w.pl.StoredPosition(p, fn), &fn.Result, put)
		return
	}
	switch {
	case !w.pl.data() || classOf(refBare(&fn.Result)) == nil:
		put(w.pl.CellFn(p, fn))
	case w.pl.readsView(&fn.Result):
		put(w.pl.ReadCellFn(p, fn))
	}
	w.nested(w.pl.CellPosition(p, fn), &fn.Result, put)
}

// dependentOf is the dependent type of t, an application of one, nil for any other type.
func dependentOf(t *TypeRef) *Dependent {
	d, _ := t.Named.(*Dependent)
	if t.Kind != types.TypeApp {
		return nil
	}
	return d
}

// BranchAs is branch b's word As<Branch> (CN-05, CS-13).
func BranchAs(b *Branch) string { return cruntime.CAs + UpperCamel(b.Name) }

// CaseAs is case c's As<Case> at p (CN-05, CS-13).
func (pl *CNamePlan) CaseAs(p string, c *Case) string { return pl.name(p, cruntime.CAs+caseWord(c)) }

// AtBranch is branch b's At<Branch> at p (CN-05, CS-14).
func (pl *CNamePlan) AtBranch(p string, b *Branch) string {
	return pl.name(p, cruntime.CAt+UpperCamel(b.Name))
}

// StoredPosition is method fn's structured result's position, <P>_<Fn> (CN-04, CL-03).
func (pl *CNamePlan) StoredPosition(p string, fn *ExportFn) string {
	return p + underscore + fnWord(fn)
}

// Stored is method fn's stored result or finite method at p, pfx_<P>_<Fn> (CN-05, CS-11).
func (pl *CNamePlan) Stored(p string, fn *ExportFn) string { return pl.name(p, fnWord(fn)) }
