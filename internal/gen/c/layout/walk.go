package clayout

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// storedFn is one stored fn's data for one receiver: a result, or a lookup's cells in domain order.
type storedFn struct {
	result value.Value
	cells  []value.Value
}

// occurrence is an instance of a recursive class met in the walk: its segment, the scope its body reads, the
// cell that holds its row, and the ordinal of the slot it was met at.
type occurrence struct {
	plan    *segPlan
	v       value.Value
	sc      scope
	col     *Column
	at      int
	ordinal int
	row     int
}

// walker fills one value's segments: rows in parent-row order, recursive instances by CL-02's queue.
type walker struct {
	p       *ir.Package
	stored  func(*value.Record) []storedFn
	order   func([]*occurrence)
	held    *heldTables
	pending []*occurrence
}

// fillers fill a slot's cells per kind of slot (DECISIONS 26).
var fillers [slotCount]func(*walker, *slot, int, value.Value, scope) error

func init() {
	fillers = [slotCount]func(*walker, *slot, int, value.Value, scope) error{
		slotLeaf: (*walker).leaf, slotRecord: (*walker).record, slotVariant: (*walker).variant,
		slotRow: (*walker).occur, slotColl: (*walker).coll, slotCells: (*walker).lookup, slotDep: (*walker).dependent,
	}
}

// value lays out v: its segments from its type, then its rows (CL-01, CL-02).
func (w *walker) value(g *graph, v *ir.Value) (*Value, error) {
	v = bareRoot(g, v)
	out := &Value{Name: v.Name}
	b := &builder{g: g, v: out, classes: map[any]*segPlan{}, held: w.held, defines: map[*ir.TypeRef]bool{}}
	root, rows, err := w.rootRows(b, v)
	if err != nil {
		return nil, err
	}
	out.Len = len(rows)
	for i, x := range rows {
		row := root.addRow()
		if err := w.rootRow(root, row, x, v.Type.Kind == types.Map || v.Type.Kind == types.DepMap); err != nil {
			return nil, fmt.Errorf(fmtRow, i, err)
		}
	}
	if v.Type.Kind == types.Table {
		out.IDs = &IDs{Table: v.Name, Keys: keysColumn(rows), Retired: root.retired}
	}
	out.finds = valueFinds(v)
	return out, w.drain()
}

// bareRoot is an optional list or map value as the collection it holds, its rows the collection's own, and an optional
// value of a recursive class as an instance of it, the first row of the class's segment (CL-02); a none one, which C
// acquires as NULL, has no row (DECISIONS 764).
func bareRoot(g *graph, v *ir.Value) *ir.Value {
	t := v.Type.Elem
	if v.Type.Kind != types.Optional || t == nil {
		return v
	}
	out := *v
	out.Type = *t
	_, none := v.V.(*value.None)
	switch {
	case (t.Kind == types.Record || t.Kind == types.Variant) && t.Named != nil && g.recursive(t.Named):
	case t.Kind == types.List && none:
		out.V = &value.List{}
	case (t.Kind == types.Map || t.Kind == types.DepMap) && none:
		out.V = &value.Map{}
	case t.Kind != types.List && t.Kind != types.Map && t.Kind != types.DepMap:
		return v
	}
	return &out
}

// rootRows makes the root segment, a recursive class's own when the value's rows are its instances, and
// returns the value's rows: a table's entries, a list's elements, a map's pairs, else the value itself.
func (w *walker) rootRows(b *builder, v *ir.Value) (*segPlan, []value.Value, error) {
	rows, elem := elements(&v.Type, v.V)
	var err error
	if elem.Kind == types.Record || elem.Kind == types.Variant {
		if elem.Named != nil && b.g.recursive(elem.Named) {
			if _, none := v.V.(*value.None); none {
				rows = nil
			}
			root := b.newSeg(v.Name, elem.Named.QName())
			b.classes[elem.Named] = root
			b.rootColumns(root, v)
			root.elem, err = b.body(root, "", elem)
			return root, rows, err
		}
	}
	root := b.newSeg(v.Name, "")
	b.rootColumns(root, v)
	if v.Type.Kind == types.Map || v.Type.Kind == types.DepMap {
		return root, rows, b.rows(root, &v.Type)
	}
	root.elem, err = b.rootElem(root, v, elem)
	return root, rows, err
}

// rootColumns adds a table value's retired column; its keys are the id's (CL-18).
func (b *builder) rootColumns(root *segPlan, v *ir.Value) {
	if v.Type.Kind == types.Table {
		root.retired = root.column("", RoleRetired, CellCode)
	}
}

// rootElem is the root row's slot: a coded table's code field has no column, the id's code table holds it;
// a recursive class's segment keeps it (CL-03, DECISIONS 735).
func (b *builder) rootElem(root *segPlan, v *ir.Value, elem *ir.TypeRef) (*slot, error) {
	if code, coded := ir.CodeField(v); coded {
		if rec, ok := elem.Named.(*ir.Record); ok && elem.Kind == types.Record {
			b.noColumn = rec.Fields[code]
			defer func() { b.noColumn = nil }()
		}
	}
	return b.slot(root, "", elem, false, nil)
}

// elements are the rows of a value of type t and their type: a table's entries, a list's elements, a map's
// pairs, else the value itself.
func elements(t *ir.TypeRef, v value.Value) ([]value.Value, *ir.TypeRef) {
	switch x := v.(type) {
	case *value.Table:
		if t.Kind == types.Table && t.Elem != nil {
			rows := make([]value.Value, len(x.Entries))
			for i, e := range x.Entries {
				rows[i] = e
			}
			return rows, t.Elem
		}
	case *value.List:
		if t.Kind == types.List && t.Elem != nil {
			return x.Elems, t.Elem
		}
	case *value.Map:
		rows := make([]value.Value, len(x.Keys))
		for i := range x.Keys {
			rows[i] = &value.Pair{A: x.Keys[i], B: x.Vals[i]}
		}
		return rows, t
	}
	return []value.Value{v}, t
}

// rootRow fills one root row: a recursive class's instance waits on the queue (CL-02).
func (w *walker) rootRow(root *segPlan, row int, x value.Value, pair bool) error {
	if root.retired != nil {
		e, _ := x.(*value.Record)
		root.retired.cells[row] = codeCell(boolCode(e != nil && e.Ident != nil && e.Ident.Retired))
	}
	if root.seg.Class != "" {
		w.pending = append(w.pending, &occurrence{plan: root, v: x, sc: scope{}, row: row})
		return nil
	}
	if pair {
		p := x.(*value.Pair)
		return w.pair(root, row, p.A, p.B, scope{})
	}
	if err := w.fill(root.elem, row, x, scope{}); err != nil {
		return err
	}
	return w.finish(root, row)
}

// pair fills a map's pair row: its key, then its value, a dependent map's in the scope of its key.
func (w *walker) pair(sp *segPlan, row int, k, v value.Value, sc scope) error {
	if err := w.fill(sp.key, row, k, sc); err != nil {
		return err
	}
	if err := w.fill(sp.elem, row, v, sc.withKey(k)); err != nil {
		return err
	}
	return w.finish(sp, row)
}

func (sp *segPlan) addRow() int {
	row := sp.seg.Rows
	sp.seg.Rows++
	for _, c := range sp.seg.Columns {
		c.cells = append(c.cells, cell{})
	}
	return row
}

// finish ends a row: an empty or absent collection ends where it begins, and a lookup whose guard did not
// hold still takes its D cells, so row r's cells start at r·D (CL-09).
func (w *walker) finish(sp *segPlan, row int) error {
	for _, s := range sp.tail {
		if s.kind == slotColl {
			endColl(s, row)
		}
		for s.kind == slotCells && s.child.seg.Rows < (row+1)*s.cells {
			if err := w.finish(s.child, s.child.addRow()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *walker) fill(s *slot, row int, v value.Value, sc scope) error {
	_, none := v.(*value.None)
	if s.opt && s.pres != nil {
		s.pres.cells[row] = codeCell(boolCode(!none))
	}
	switch {
	case s.opt && none:
		return nil
	case v == nil, none:
		return fmt.Errorf(fmtAt, ErrValue, s.t.Kind)
	}
	return fillers[s.kind](w, s, row, v, sc)
}

func (w *walker) leaf(s *slot, row int, v value.Value, _ scope) error {
	var c cell
	var err error
	switch {
	case s.col.Entries != nil:
		c, err = positionCell(s.col, v)
	case s.col.codes != nil:
		c, err = foreignCodeCell(s.col, v)
	default:
		c, err = w.code(s.t, v)
	}
	s.col.cells[row] = c
	if s.define == nil || err != nil {
		return err
	}
	s.define.cells[row], err = w.defineCell(s.t, v)
	return err
}

// defineCell is the value of the define a ref into a load.defines table names, beside its key (CS-20; DECISIONS 750 (6)).
func (w *walker) defineCell(t *ir.TypeRef, v value.Value) (cell, error) {
	r, ok := v.(*value.Ref)
	d := ir.DefinesOf(w.p, t.Ref)
	if !ok || d == nil {
		return cell{}, mismatch(t)
	}
	i, found := slices.BinarySearch(d.Names, r.Key.S)
	if !found || i >= len(d.Values) {
		return cell{}, fmt.Errorf(fmtAt, ErrValue, whyDefine)
	}
	return codeCell(twos(d.Values[i])), nil
}

// record fills a record flattened into the row, in its own scope.
func (w *walker) record(s *slot, row int, v value.Value, sc scope) error {
	r, ok := v.(*value.Record)
	if !ok {
		return fmt.Errorf(fmtAt, ErrValue, s.t.Kind)
	}
	inner := scope{rec: r}
	if s.t.Kind == types.Record {
		inner.params = w.args(s.t.Args, sc)
	}
	return w.body(s, row, r, inner)
}

// body fills a record's or case's fields in declaration order, then its stored fns (CL-02's walk order).
func (w *walker) body(s *slot, row int, r *value.Record, sc scope) error {
	if len(r.Fields) != len(s.fields) {
		return fmt.Errorf(fmtAt, ErrValue, s.t.Kind)
	}
	for i, f := range s.fields {
		if f == nil {
			continue
		}
		if err := w.fill(f, row, r.Fields[i], sc); err != nil {
			return fmt.Errorf(fmtWrap, s.decl[i].Name, err)
		}
	}
	if len(s.fns) == 0 {
		return nil
	}
	res := w.stored(r)
	if len(res) != len(s.fns) {
		return fmt.Errorf(fmtAt, ErrValue, callMark)
	}
	for i, f := range s.fns {
		if err := w.storedCell(f, row, res[i], sc); err != nil {
			return err
		}
	}
	return nil
}

func (w *walker) storedCell(f *slot, row int, res storedFn, sc scope) error {
	if f.kind == slotCells {
		return w.lookup(f, row, &value.List{Elems: res.cells}, sc)
	}
	return w.fill(f, row, res.result, sc)
}

// lookup fills a lookup's D cells, in domain order (CL-01).
func (w *walker) lookup(s *slot, row int, v value.Value, sc scope) error {
	l, ok := v.(*value.List)
	if !ok || len(l.Elems) != s.cells || s.child.seg.Rows != row*s.cells {
		return fmt.Errorf(fmtAt, ErrValue, whyCells)
	}
	for _, c := range l.Elems {
		at := s.child.addRow()
		if err := w.fill(s.child.elem, at, c, sc); err != nil {
			return err
		}
		if err := w.finish(s.child, at); err != nil {
			return err
		}
	}
	return nil
}

// variant fills a variant position: its case's ordinal, then that case's fields.
func (w *walker) variant(s *slot, row int, v value.Value, _ scope) error {
	r, ok := v.(*value.Record)
	vt, isVariant := s.t.Named.(*ir.Variant)
	c, isCase := caseOf(r)
	if !ok || !isVariant || !isCase {
		return fmt.Errorf(fmtAt, ErrValue, s.t.Kind)
	}
	for i, k := range vt.Cases {
		if k.Name == c.Name {
			s.col.cells[row] = codeCell(count(i))
			return w.body(s.cases[i], row, r, scope{rec: r})
		}
	}
	return fmt.Errorf(fmtAt, ErrValue, whyCase)
}

func caseOf(r *value.Record) (*types.CaseType, bool) {
	if r == nil || r.T == nil {
		return nil, false
	}
	c, ok := r.T.Base().(*types.CaseType)
	return c, ok
}

// occur notes an occurrence of a recursive class; it takes its row in its class's segment when its
// generation ends (CL-02).
func (w *walker) occur(s *slot, row int, v value.Value, sc scope) error {
	r, ok := v.(*value.Record)
	if !ok {
		return fmt.Errorf(fmtAt, ErrValue, s.t.Kind)
	}
	inner := scope{rec: r}
	if s.t.Kind == types.Record {
		inner.params = w.args(s.t.Args, sc)
	}
	w.pending = append(w.pending, &occurrence{plan: s.class, v: v, sc: inner, col: s.col, at: row, ordinal: s.ordinal, row: -1})
	return nil
}

// coll fills a collection's elements as its child segment's rows, then its end.
func (w *walker) coll(s *slot, row int, v value.Value, sc scope) error {
	rows, _ := elements(s.t, v)
	if len(rows) == 1 && rows[0] == v {
		return fmt.Errorf(fmtAt, ErrValue, s.t.Kind)
	}
	for _, x := range rows {
		if err := w.element(s.child, x, sc); err != nil {
			return err
		}
	}
	s.col.cells[row] = codeCell(count(s.child.seg.Rows))
	if m := s.col.mask; m != nil {
		mask, ok := maskOf(s.bits, rows)
		if !ok {
			s.col.mask = nil
			return nil
		}
		m.cells = append(m.cells, make([]cell, max(0, row+1-len(m.cells)))...)
		m.cells[row] = codeCell(mask)
	}
	return nil
}

// element fills one element row of a child segment: a pair, a table field's entry, or an element.
func (w *walker) element(sp *segPlan, x value.Value, sc scope) error {
	at := sp.addRow()
	if p, ok := x.(*value.Pair); ok && sp.key != nil {
		return w.pair(sp, at, p.A, p.B, sc)
	}
	if sp.keys != nil {
		e, ok := x.(*value.Record)
		if !ok || e.Ident == nil {
			return fmt.Errorf(fmtAt, ErrValue, types.Table)
		}
		sp.keys.cells[at] = cell{present: true, str: e.Ident.Key.Text()}
		sp.retired.cells[at] = codeCell(boolCode(e.Ident.Retired))
	}
	if err := w.fill(sp.elem, at, x, sc); err != nil {
		return err
	}
	return w.finish(sp, at)
}

// dependent fills a dependent value: its branch ordinal, then the branch, whose arm reads its arguments.
func (w *walker) dependent(s *slot, row int, v value.Value, sc scope) error {
	b, args, err := w.branchOf(s.t, sc)
	if err != nil {
		return err
	}
	if s.branch != nil {
		s.branch.cells[row] = codeCell(count(b))
	}
	return w.fill(s.branches[b], row, v, scope{params: args})
}

// drain gives each generation's occurrences their rows in the walk order, then fills those rows in row
// order, until no occurrence is left (CL-02 Rows).
func (w *walker) drain() error {
	for len(w.pending) > 0 {
		gen := w.pending
		w.pending = nil
		w.order(gen)
		for _, o := range gen {
			if o.row < 0 {
				o.row = o.plan.addRow()
				o.col.cells[o.at] = codeCell(count(o.row))
			}
		}
		for _, o := range gen {
			if err := w.instance(o); err != nil {
				return err
			}
		}
	}
	return nil
}

// instance fills a recursive class's row.
func (w *walker) instance(o *occurrence) error {
	r, ok := o.v.(*value.Record)
	if !ok {
		return fmt.Errorf(fmtAt, ErrValue, o.plan.seg.Class)
	}
	var err error
	if o.plan.elem.kind == slotVariant {
		err = w.variant(o.plan.elem, o.row, r, o.sc)
	} else {
		err = w.body(o.plan.elem, o.row, r, scope{rec: r, params: o.sc.params})
	}
	if err != nil {
		return err
	}
	return w.finish(o.plan, o.row)
}

func codeCell(c uint64) cell { return cell{present: true, code: c} }

func boolCode(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}
