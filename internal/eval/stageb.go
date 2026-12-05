package eval

import (
	"context"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// StageB serves the verification of one top-level value; each step it spends is charged to that value's root (EVALUATION.md §5).
type StageB struct {
	e       *Evaluator
	r       *run
	root    Root
	emitted []*diag.Builder
}

// Verifying is the evaluator serving the verification of root into bag, one run for all it spends.
func (e *Evaluator) Verifying(ctx context.Context, root Root, bag *diag.Bag) *StageB {
	s := &StageB{e: e, root: root}
	s.r = e.newRun(ctx, charge{pkg: root.Pkg, name: root.Name}, nil)
	s.r.fr.pkg, s.r.sink, s.r.emitted, s.r.stage = root.Pkg, bag, &s.emitted, s
	s.r.free = e.late.free || e.lits.free // phase 8's verifications, and a where re-run's literal, spend no budget (EVALUATION.md §2.1)
	return s
}

// Under makes the findings of this verification carry f, a precomputation's frame (EVALUATION.md §2.3).
func (s *StageB) Under(f diag.Frame) {
	s.r.outer = &f
}

// Where is Evaluator.Where with no value path, under the stage's frame.
func (s *StageB) Where(ctx context.Context, p *types.Predicate, it value.Value) (bool, bool) {
	return s.e.predicate(ctx, p, it, "", s)
}

// WhereAt is Evaluator.Where for the value this stage verifies: the kept literals it builds are that value's (TYPES.md §11.5).
func (s *StageB) WhereAt(ctx context.Context, p *types.Predicate, it value.Value, path string) (bool, bool) {
	return s.e.predicate(ctx, p, it, path, s)
}

// Unbound reports E3505 for ref with no value path, under the stage's frame, and marks it invalid (EVALUATION.md §3.4).
func (s *StageB) Unbound(ref *value.Ref) {
	if b := s.e.unbound(s.root, ref, "", s.r.outer); b != nil {
		s.r.emit(b)
		s.e.MarkInvalid(ref)
	}
}

// Emitted is every finding the evaluator reported for this verification, in order.
func (s *StageB) Emitted() []*diag.Builder {
	return s.emitted
}

// Steps is the evaluator's steps plus this run's free ones: a visit it did not move charged nothing (DECISIONS 577).
func (s *StageB) Steps() int64 {
	return s.r.spent()
}

// Marks is how many values are marked invalid, a vector's parent's included; marks are never taken back (DECISIONS 577).
func (s *StageB) Marks() int {
	return s.e.InvalidCount()
}

// Charge spends n steps of a type function; false once the budget ran out, E4401 at at (EVALUATION.md §12.1).
func (s *StageB) Charge(n int, at source.Span) bool {
	return s.r.spend(n, func() source.Span { return at })
}

// Left is the steps this verification may still charge, 0 once it can charge none: fewer charged at once never report E4401 (DECISIONS 654).
func (s *StageB) Left() int64 {
	r := s.r
	if r.failed || r.ev.exhausted || !r.free && r.ev.spentOut(r.charge.pkg) {
		return 0
	}
	return int64(r.remaining())
}

// Store converts v to t as any storage point does, its findings related to rel and at path; false: a hard error (TYPES.md §6.2).
func (s *StageB) Store(v value.Value, t types.Type, rel source.Span, path string) (value.Value, bool) {
	r, at := s.r, rootPath(path)
	if rt, isRef := unwrapOptional(t).Base().(*types.RefType); isRef {
		v = r.entryToRef(v, rt, at, nil)
	} else {
		v = r.coerce(v, t, nil)
	}
	if v == nil || r.failed {
		return nil, false
	}
	v = r.store(v, t, site{decl: rel, has: rel != source.Span{}}, at)
	return v, v != nil && !r.failed
}

// Params is the arguments applied record instance rec was built with, nil for none (TYPES.md §11.1).
func (s *StageB) Params(rec *value.Record) map[*types.Param]value.Value {
	return s.e.boundParams(rec)
}

// Bare fills rec, a case a symbol names bare, with its defaults: the required field it lacks, nil for none; false: a hard error.
func (s *StageB) Bare(rec *value.Record) (*types.Field, bool) {
	return s.r.bare(rec)
}

// Written reports a value kept as written: a literal given to a dependent field, or loaded into one (TYPES.md §11.4).
func (s *StageB) Written(v value.Value) bool {
	return s.e.isWritten(v)
}

// Refine checks t's outer refinements on v, a container at a dependent branch, its first where run charged (EVALUATION.md §12.1).
func (s *StageB) Refine(v value.Value, t types.Type, rel source.Span, path string) bool {
	r, at := s.r, rootPath(path)
	for t != nil && v != nil && !r.failed {
		switch x := t.(type) {
		case *types.Alias:
			t = x.Def
		case *types.Refined:
			v, t = r.refine(v, x, site{decl: rel, has: rel != source.Span{}}, at), x.Of
		default:
			return v != nil && !r.failed
		}
	}
	return v != nil && !r.failed
}

// Verified is what verification remembered of instance rec, its conversion done once for every root reaching it (EVALUATION.md §4.2).
func (s *StageB) Verified(rec *value.Record) (any, bool) {
	inst := s.e.Instance(rec)
	for e := s.e; e != nil; e = e.parent {
		if v, ok := e.verified[inst]; ok {
			return v, true
		}
	}
	return nil, false
}

// Remember records what verification made of instance rec, and of its copy cp.
func (s *StageB) Remember(rec, cp *value.Record, memo any) {
	s.e.verified[s.e.Instance(rec)] = memo
	s.e.verified[cp] = memo
}

// isWritten reports a value kept as written, marked by this evaluator or a vector's parent, whose stages A and B are done.
func (e *Evaluator) isWritten(v value.Value) bool {
	for ; e != nil; e = e.parent {
		if e.written[v] {
			return true
		}
	}
	return false
}

// loadedPart is a part of a loaded value and the type the load decoded it as.
type loadedPart struct {
	v value.Value
	t types.Type
}

// markLoaded marks each part of v, loaded as t, that the decoder wrote into a dependent position (TYPES.md §11.4).
func (e *Evaluator) markLoaded(v value.Value, t types.Type) {
	stack := []loadedPart{{v: v, t: t}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if p.v == nil || isNone(p.v) || !e.dependent(p.t) {
			continue
		}
		if std.IsDependent(branchBase(p.t)) {
			e.written[p.v], e.gens.written = true, e.gens.written+1
			continue
		}
		stack = append(stack, loadedParts(p.v, p.t)...)
	}
}

// loadedParts are the parts of v with the types they were decoded as.
func loadedParts(v value.Value, t types.Type) []loadedPart {
	var out []loadedPart
	switch x := v.(type) {
	case *value.Record:
		for i, f := range fieldsOf(x.T) {
			if i < len(x.Fields) {
				out = append(out, loadedPart{v: x.Fields[i], t: f.Type})
			}
		}
	case *value.List:
		for _, el := range x.Elems {
			out = append(out, loadedPart{v: el, t: elemOf(t)})
		}
	case *value.Map:
		out = mapParts(x, branchBase(t))
	case *value.Table:
		for _, en := range x.Entries {
			out = append(out, loadedPart{v: en, t: en.T})
		}
	}
	return out
}

// mapParts are a loaded map's keys and values with their types.
func mapParts(m *value.Map, t types.Type) []loadedPart {
	var kt, vt types.Type
	switch x := t.(type) {
	case *types.MapType:
		kt, vt = x.Key, x.Value
	case *types.DepMapType:
		vt = x.Value
	}
	out := make([]loadedPart, 0, len(m.Keys)+len(m.Vals))
	for i, k := range m.Keys {
		out = append(out, loadedPart{v: k, t: kt})
		if i < len(m.Vals) {
			out = append(out, loadedPart{v: m.Vals[i], t: vt})
		}
	}
	return out
}

// Moved records that to, a copy verification built, replaces from: its marks, its link to the value evaluated (DECISIONS 468), and a record's collections and refs (EVALUATION.md §3.4).
func (s *StageB) Moved(from, to value.Value) value.Value {
	e := s.e
	e.carry(from, to)
	if from != nil && to != nil && from != to {
		e.rebuilt[to] = from
	}
	rec, isRec := from.(*value.Record)
	if cp, ok := to.(*value.Record); ok && isRec && rec != cp {
		e.copiedFrom(rec, cp)
		e.transfer(rec, cp, nil)
	}
	return to
}

// Restamped records that cp, of under from's identity and provenance, replaces from: marks, link to the value evaluated, of's instance, collections and refs (EVALUATION.md §4.2, §13).
func (s *StageB) Restamped(from, cp, of *value.Record) {
	e := s.e
	e.carry(from, cp)
	e.rebuilt[cp] = from
	e.mark(of, cp)
	e.origin[cp] = of
}

// Replace gives the root the value verification converted (TYPES.md §11.6); a vector keeps its parent's.
func (s *StageB) Replace(v value.Value) {
	e := s.e
	st := e.rootState(s.root)
	if st == nil || st.status != done || e.parent != nil && e.parent.roots[s.root] == st {
		return
	}
	st.v = v
}

// bare fills rec, a case written bare, with its defaults via the symbol where it was written, in that place's layer (TYPES.md §8.2, DECISIONS 464): the required field it lacks, nil for none.
func (r *run) bare(rec *value.Record) (*types.Field, bool) {
	c, _ := rec.T.(*types.CaseType)
	via, layer := r.ev.bareVia(rec.P), r.fr.layer
	r.fr.layer = via.Layer()
	defer func() { r.fr.layer = layer }()
	for i, f := range c.Fields {
		_, optional := f.Type.Base().(*types.OptionalType)
		switch {
		case f.Input != nil:
			continue
		case f.Default == nil && !optional:
			return f, true
		case f.Default == nil:
			rec.Fields[i] = &value.None{T: f.Type, P: r.ev.leftOut(f, rec.T, via)}
			continue
		}
		if rec.Fields[i] = r.defaultValue(rec, f, nil, via); rec.Fields[i] == nil {
			return nil, false
		}
	}
	return nil, true
}

// bareVia is what omitted the fields of the case a symbol of provenance p names: the symbol where it was written, else a literal at p's site (EVALUATION.md §13).
func (e *Evaluator) bareVia(p *value.Prov) *value.Prov {
	for {
		if site := e.writtenAt(p); site != p {
			return site
		}
		if p == nil || p.Kind != value.ProvSpread || p.Via == nil {
			break
		}
		p = p.Via
	}
	if p == nil || p.Kind != value.ProvDefault && p.Kind != value.ProvLayer {
		return p
	}
	if layer := p.Layer(); layer != "" {
		return &value.Prov{Kind: value.ProvLiteral, Span: p.Span, Ext: &value.ProvExt{Layer: layer}}
	}
	return e.sharedProv(siteKey{kind: value.ProvLiteral, span: p.Span})
}

// literal marks v, a literal token evaluated for a dependent field, kept as written (TYPES.md §11.4).
func (r *run) literal(v value.Value) value.Value {
	if v != nil && r.dep != nil && r.ev.dependent(r.dep.field) {
		r.ev.written[v], r.ev.gens.written = true, r.ev.gens.written+1
	}
	return v
}

// dependent reports a type holding a dependent type, through optionals, unions, lists, maps and pairs.
func (e *Evaluator) dependent(t types.Type) bool {
	if t == nil {
		return false
	}
	if d, ok := e.deps[t]; ok {
		return d
	}
	d := std.IsDependent(t)
	switch x := t.Base().(type) {
	case *types.OptionalType:
		d = e.dependent(x.Elem)
	case *types.LitUnionType:
		d = e.dependent(x.Of)
	case *types.ListType:
		d = e.dependent(x.Elem)
	case *types.MapType:
		d = e.dependent(x.Key) || e.dependent(x.Value)
	case *types.DepMapType:
		d = e.dependent(x.Value)
	case *types.PairType:
		d = e.dependent(x.A) || e.dependent(x.B)
	}
	e.deps[t] = d
	return d
}
