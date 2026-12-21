package clayout

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// recordCtx is the record slot whose fields share a dependent value's row.
type recordCtx struct {
	rec *slot
}

// holdsDisc reports that a dependent value of type t at a field of the record ctx builds reads its
// discriminant down ir.DiscFields through required records flattened into the same row, so its branch is
// computed with no column (CL-03, CS-13).
func (c *recordCtx) holdsDisc(t *ir.TypeRef) bool {
	if c == nil {
		return false
	}
	route := ir.DiscFields(c.rec.decl, *t)
	s := c.rec
	for _, f := range route {
		if s == nil || s.kind != slotRecord {
			return false
		}
		i := slices.Index(s.decl, f)
		if i < 0 || i >= len(s.fields) || s.fields[i] == nil || s.fields[i].opt {
			return false
		}
		s = s.fields[i]
	}
	return len(route) > 0 && s.kind == slotLeaf
}

// scope is what a type argument reads: the record holding the value, the arguments of the application
// enclosing it, and the keys of the dependent maps holding it, innermost last.
type scope struct {
	rec    *value.Record
	params []value.Value
	keys   []value.Value
}

func (sc scope) withKey(k value.Value) scope {
	sc.keys = append(slices.Clip(sc.keys), k)
	return sc
}

// args are the values srcs read in sc, nil where one reads nothing.
func (w *walker) args(srcs []*ir.Source, sc scope) []value.Value {
	if len(srcs) == 0 {
		return nil
	}
	out := make([]value.Value, len(srcs))
	for i, s := range srcs {
		out[i] = w.arg(s, sc)
	}
	return out
}

func (w *walker) arg(s *ir.Source, sc scope) value.Value {
	if s == nil {
		return nil
	}
	var base value.Value
	switch s.From {
	case types.ArgField:
		if sc.rec != nil {
			base = sc.rec
		}
	case types.ArgParam:
		if s.Param >= 0 && s.Param < len(sc.params) {
			base = sc.params[s.Param]
		}
	case types.ArgKey:
		if i := len(sc.keys) - 1 - s.KeyDepth; i >= 0 && i < len(sc.keys) {
			base = sc.keys[i]
		}
	}
	return w.follow(base, s.WirePath)
}

// follow is v read down the wire path segs through records and refs, a ref through the entry it names; nil
// where the path reads nothing.
func (w *walker) follow(v value.Value, segs []string) value.Value {
	for len(segs) > 0 && v != nil {
		r := w.entry(v)
		if r == nil {
			return nil
		}
		f := slices.IndexFunc(valueFields(r.T), func(f *types.Field) bool {
			n := len(f.WirePath)
			return !f.Inline && f.Pairs == nil && n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n])
		})
		if f < 0 || f >= len(r.Fields) {
			return nil
		}
		v, segs = r.Fields[f], segs[len(valueFields(r.T)[f].WirePath):]
	}
	if _, none := v.(*value.None); none {
		return nil
	}
	return v
}

// entry is the record v is, or the entry the ref v names.
func (w *walker) entry(v value.Value) *value.Record {
	switch x := v.(type) {
	case *value.Record:
		return x
	case *value.Ref:
		if w.p.Entry != nil {
			return w.p.Entry(x)
		}
	}
	return nil
}

// valueFields are the fields of a record, applied record or case type.
func valueFields(t types.Type) []*types.Field {
	if t == nil {
		return nil
	}
	switch d := t.Base().(type) {
	case *types.RecordType:
		return d.Fields
	case *types.AppliedRecord:
		return d.Rec.Fields
	case *types.CaseType:
		return d.Fields
	}
	return nil
}

// branchOf is the branch a dependent value of type t takes in sc, as verification selects it from its
// discriminant, and the arguments its arm reads.
func (w *walker) branchOf(t *ir.TypeRef, sc scope) (int, []value.Value, error) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok || d.DiscParam < 0 || d.DiscParam >= len(t.Args) {
		return 0, nil, fmt.Errorf(fmtAt, ErrBranch, t.Kind)
	}
	args := w.args(t.Args, sc)
	m, ok := value.ArmIndex(w.follow(args[d.DiscParam], d.DiscPath))
	if !ok || m < 0 || m >= len(d.ByMember) || d.ByMember[m] < 0 || d.ByMember[m] >= len(d.Branches) {
		return 0, nil, fmt.Errorf(fmtAt, ErrBranch, d.QName())
	}
	return d.ByMember[m], args, nil
}
