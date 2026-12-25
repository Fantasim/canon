package edit

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// hasDefault reports a field that may be left out: it has a default, or it is optional (WIRE.md §5.4).
func hasDefault(f *types.Field) bool {
	return f.Input == nil && (f.Default != nil || isOptional(f.Type))
}

// defaultOf is field i's default in rec, computed from rec's earlier fields, each left out
// taking its own default first (TYP-15); false when the field has none or the host cannot
// compute it (a default reading a field no value was given).
func (a *applier) defaultOf(rec *value.Record, i int) (value.Value, bool) {
	return a.defaultIn(rec, i, nil)
}

// defaultIn is defaultOf in a record bound to params, as the decoder computes it (TYPES.md 11.1).
func (a *applier) defaultIn(rec *value.Record, i int, params map[*types.Param]value.Value) (value.Value, bool) {
	fields := fieldsOf(rec.T)
	if i >= len(fields) || !hasDefault(fields[i]) {
		return nil, false
	}
	full := &value.Record{T: rec.T, Fields: slices.Clone(rec.Fields), Set: slices.Clone(rec.Set), Ident: rec.Ident, P: rec.P}
	for j := range i {
		if full.Fields[j] == nil && hasDefault(fields[j]) {
			full.Fields[j], _ = a.host.Default(a.ctx, fields[j], wire.Instance{Record: full, Params: params}, nil)
		}
	}
	return a.host.Default(a.ctx, fields[i], wire.Instance{Record: full, Params: params}, nil)
}

// isDefault reports field i of rec holding its default (E6), its parameters unknown (defaultVerdict).
func (a *applier) isDefault(rec *value.Record, i int) bool {
	vd, _ := a.defaultVerdict(depFrame{rec: rec, a: a}, i)
	return vd == vEqual
}

// defaultVerdict judges field i of fr's record against its default, computed with the record's
// parameters fr binds (E6, sameIn), and gives that default; never equal for a value an operation
// must write, nor one holding such a value the default leaves out (mustWrite; DECISIONS 793).
func (a *applier) defaultVerdict(fr depFrame, i int) (verdict, value.Value) {
	rec := fr.rec
	fields := fieldsOf(rec.T)
	if i >= len(rec.Fields) || i >= len(fields) || !hasDefault(fields[i]) || a.pinned[rec.Fields[i]] {
		return vUnequal, nil
	}
	d, ok := a.defaultIn(rec, i, fr.params)
	if !ok {
		return vUndecided, nil
	}
	vd := a.sameIn(d, rec.Fields[i], fr, fr)
	if vd == vEqual && len(a.pinned) > 0 && a.adds(d, rec.Fields[i], a.mustBeWritten) {
		return vUnequal, d
	}
	return vd, d
}

// unchanged reports nw, a value the diff compares, equal to old and writing no field more: none an operation must write, and
// none of an applied record whose default no longer gives it, the operation changing the record's argument (TYPES.md 11.1).
func (a *applier) unchanged(old, nw value.Value) bool {
	return sameValue(old, nw) && !a.adds(old, nw, a.writtenAnew)
}

// writtenAnew reports mustBeWritten, or field i of applied record rec holding a value its default may not give under the
// arguments the value being written leaves: none where they all come from around that value, which leaves them alone.
func (a *applier) writtenAnew(rec *value.Record, i int) bool {
	if a.mustBeWritten(rec, i) || len(recordParams(rec.T)) == 0 {
		return a.mustBeWritten(rec, i)
	}
	in, known := a.written.frameOf(rec)
	if !known {
		return true
	}
	vd, _ := a.defaultVerdict(in, i)
	return vd == vUnequal || vd == vUndecided && len(in.params) > 0
}

// mustBeWritten reports field i of rec holding a value an operation must write (mustWrite).
func (a *applier) mustBeWritten(rec *value.Record, i int) bool { return a.pinned[rec.Fields[i]] }

// adds reports nw, equal to old, writing a field old leaves to its default, one of those counted.
func (a *applier) adds(old, nw value.Value, counted func(*value.Record, int) bool) bool {
	if old == nw {
		return false
	}
	was, wasRec := old.(*value.Record)
	rec, isRec := nw.(*value.Record)
	isRec = isRec && wasRec
	olds, news := childValues(old), childValues(nw)
	for i := range min(len(olds), len(news)) {
		if isRec && counted(rec, i) && a.toWrite(rec, i) && !a.toWrite(was, i) || a.adds(olds[i], news[i], counted) {
			return true
		}
	}
	return false
}

// sameDefault reports x and y equal by sameIn, outside any record: E6's equality, a literal `{}`
// equal to a default whose evaluation gives every field.
func (a *applier) sameDefault(x, y value.Value) bool {
	top := depFrame{a: a}
	return a.sameIn(x, y, top, top) == vEqual
}

// unwritten reports field j of r holding a value its source does not write: its default.
func unwritten(r *value.Record, j int) bool {
	return r.Fields[j] != nil && (j >= len(r.Set) || !r.Set[j])
}

// recField is field i of rec.
type recField struct {
	rec *value.Record
	i   int
}

// toWrite reports field i of rec holding a value its literal writes, or a spread in it gave, which no operation lets a
// spread give again (API.md W9), or one restated.
func (a *applier) toWrite(rec *value.Record, i int) bool {
	if i >= len(rec.Set) || i >= len(rec.Fields) || rec.Fields[i] == nil {
		return false
	}
	p := provOf(rec.Fields[i])
	return rec.Set[i] || p != nil && p.Kind == value.ProvSpread || a.restated[recField{rec, i}]
}

// printed reports a field a new literal writes: toWrite, and not equal to its default (M7) in fr,
// the frame of its record; an undecided one is written.
func (a *applier) printed(fr depFrame, i int) bool {
	rec := fr.rec
	if !a.toWrite(rec, i) || fieldsOf(rec.T)[i].Input != nil {
		return false
	}
	vd, _ := a.defaultVerdict(fr, i)
	return vd != vEqual
}

// sameValue is value equality (TYP-08) of values that may carry no identity or
// provenance, records field by field and a ref by its key; maps and tables in order, since
// their order is text an edit keeps.
func sameValue(x, y value.Value) bool {
	if x == nil || y == nil {
		return x == y
	}
	switch a := x.(type) {
	case *value.Record:
		b, ok := y.(*value.Record)
		return ok && sameRecord(a, b)
	case *value.List:
		b, ok := y.(*value.List)
		return ok && sameValues(a.Elems, b.Elems)
	case *value.Map:
		b, ok := y.(*value.Map)
		return ok && sameMap(a, b)
	case *value.Table:
		b, ok := y.(*value.Table)
		return ok && sameTable(a, b)
	case *value.Ref:
		b, ok := y.(*value.Ref)
		return ok && a.Key == b.Key
	}
	return value.Equal(x, y)
}

func sameValues(xs, ys []value.Value) bool {
	return slices.EqualFunc(xs, ys, sameValue)
}

// sameRecord compares the case or record and every field.
func sameRecord(a, b *value.Record) bool {
	return sameShape(a.T, b.T) && sameValues(a.Fields, b.Fields)
}

// sameShape reports two record or case types of one declaration.
func sameShape(x, y types.Type) bool {
	switch a := x.Base().(type) {
	case *types.CaseType:
		b, ok := y.Base().(*types.CaseType)
		return ok && a.Variant == b.Variant && a.Index == b.Index
	case *types.AppliedRecord:
		b, ok := y.Base().(*types.AppliedRecord)
		return ok && a.Rec == b.Rec
	}
	return x.Base() == y.Base()
}

// sameMap is the same keys in the same order, each key's values equal.
func sameMap(a, b *value.Map) bool {
	return sameValues(a.Keys, b.Keys) && sameValues(a.Vals, b.Vals)
}

func sameTable(a, b *value.Table) bool {
	return slices.EqualFunc(a.Entries, b.Entries, func(x, y *value.Record) bool {
		return entryKey(x) == entryKey(y) && isRetired(x) == isRetired(y) && sameRecord(x, y)
	})
}

// entryKey is a table entry's key, zero for a record without identity.
func entryKey(r *value.Record) value.Key {
	if r.Ident == nil {
		return value.Key{}
	}
	return r.Ident.Key
}

// isRetired reports a retired table entry.
func isRetired(r *value.Record) bool {
	return r.Ident != nil && r.Ident.Retired
}
