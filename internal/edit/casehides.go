package edit

import (
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// caseHides refuses `layered`, in a Draft made while layers are active, a SetCase of old to nc that writes a
// field beside a spread an active layer amends, given or kept from the base: judged as a Set of that field, its
// override hides the layer (API.md W9, W10, E14; DECISIONS 466, 467, 474); else spreadRow's refusal is its Undo's.
func (x *opCtx) caseHides(old *value.Record, nc *types.CaseType, given *value.Record) error {
	if !x.a.draft || x.a.session == nil {
		return nil
	}
	v, err := x.a.sessionNow()
	if err != nil {
		return err
	}
	p, err := Parse(x.res.Canonical)
	if err != nil {
		return err
	}
	res, ok := v.snap.resolves(p)
	if !ok {
		return nil
	}
	if layer, hides := v.snap.walk(res, OpSetCase, "").caseLayer(old, nc, given); hides {
		return &NotEditableError{Reason: ReasonLayered, Layer: layer}
	}
	return nil
}

// caseLayer is the active layer amending, on a spread's source, a field the SetCase of j's path writes: of a
// field a spread supplies, any of nc's fields, the override replacing the whole field (conservative: a line at or
// above it counts too); of a case literal beside a spread, one of caseWrites the literal does not state.
func (j *judge) caseLayer(old *value.Record, nc *types.CaseType, given *value.Record) (string, bool) {
	n := len(j.res.Steps)
	if n > 0 && j.last().state == stSpread {
		paths := make([][]Seg, 0, len(nc.Fields))
		for _, f := range nc.Fields {
			paths = append(paths, []Seg{j.res.Steps[n-1].Seg, {Kind: SegField, Name: f.Name}})
		}
		return j.s.spreadsAmend(braceOf(j.cur[n-1].node), paths)
	}
	c := j.last()
	if c.state != stTree || c.mode != ModeCanon || !hasSpread(c.node) {
		return "", false
	}
	var paths [][]Seg
	for _, name := range caseWrites(old, nc, given) {
		if fieldItem(c.node, name) == nil {
			paths = append(paths, []Seg{{Kind: SegField, Name: name}})
		}
	}
	return j.s.spreadsAmend(braceOf(c.node), paths)
}

// caseWrites are the fields of nc the SetCase of old writes: those given, and for another case than old's
// those E14 keeps from old (by name and identical type); old's own case keeps the rest to the spread (E14).
func caseWrites(old *value.Record, nc *types.CaseType, given *value.Record) []string {
	var out []string
	for i, f := range nc.Fields {
		if givenAt(given, i) {
			out = append(out, f.Name)
		}
	}
	if oc, isCase := old.T.Base().(*types.CaseType); !isCase || oc.Name == nc.Name {
		return out
	}
	for i, f := range fieldsOf(old.T) {
		k := fieldIndex(nc.Fields, f.Name)
		if old.Fields[i] != nil && k >= 0 && !givenAt(given, k) && types.Identical(f.Type, nc.Fields[k].Type) {
			out = append(out, f.Name)
		}
	}
	return out
}

// givenAt reports the SetCase's fields giving the new case's field i.
func givenAt(given *value.Record, i int) bool {
	return given.Set[i] && given.Fields[i] != nil
}
