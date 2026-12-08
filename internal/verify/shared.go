package verify

import (
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// sharedKey is a container and the type it is walked against. A walk counts in spent the dependent
// judgements and type arguments it reads, and in effects its findings, marks, uses and reads.
type sharedKey struct {
	v value.Value
	t types.Type
}

// sharedVisit is a container's first visit that spent nothing: whether it was a past slot, and what it found, nil for nothing.
type sharedVisit struct {
	past  bool
	found *sharedFound
}

// sharedFound is where a visit that found something ran: its entries and its innermost instance being recorded.
type sharedFound struct {
	entry, retired string
	top            *recorder
}

// convKey is a list, map or pair, the type it is walked against and its whole scope: its entries,
// past slot, env, field, holder and dependent site (DECISIONS 577).
type convKey struct {
	v  value.Value
	t  types.Type
	sc scope
}

// convVisit is a visit that converted or spent, found nothing and charged no step: its result, how
// many values were marked invalid when it ended, and whether it skipped a part a finding visit stands for.
type convVisit struct {
	nv      value.Value
	marks   int
	covered bool
}

// memos are what a walk keeps of its shared visits: those that spent nothing (DECISIONS 509), those
// that converted or spent without a charge (DECISIONS 577), those at a closed type that charged (DECISIONS 654),
// and the record walks that read only their own arguments (appliedmemo.go).
type memos struct {
	visits    map[sharedKey]sharedVisit
	converted map[convKey]convVisit
	charged   map[chargedKey]chargedVisit
	applied   map[appliedKey]appliedVisit
}

// visitStart is the counters a visit starts from: judgements and reads, effects, key marks read,
// evaluator steps, then type-function steps and applications charged, targets looked up, unbound refs.
type visitStart struct {
	spent, effects, markReads int
	steps, chargedSteps       int64
	apps, looked, unbound     int
	covered                   int
}

// visit verifies v at at once per walk when it is a container: a later visit is skipped when the
// first spent nothing and would find nothing new, its findings kept at the first place (DECISIONS 509),
// or given its result when it found nothing and charged nothing (577), or charged at a closed type (654).
func (w *walker) visit(v value.Value, t types.Type, at *Path, sc scope) value.Value {
	switch v.(type) {
	case *value.Record, *value.List, *value.Map, *value.Pair:
	default:
		return w.verified(v, t, at, sc)
	}
	k := sharedKey{v: v, t: t}
	if sv, ok := w.shared.visits[k]; ok && w.covers(sv, sc) {
		if sv.found != nil {
			w.covered++
		}
		return v
	}
	ck := convKey{v: v, t: t, sc: sc}
	if nv, ok := w.reused(ck); ok {
		return nv
	}
	hk := chargedKey{v: v, t: t, sc: sc.unplaced()}
	if nv, ok := w.reusedCharged(hk); ok {
		return nv
	}
	from := w.started()
	collecting := w.enterCharged(v, t)
	nv := w.verified(v, t, at, sc)
	if collecting {
		w.keepCharged(hk, nv, from)
	}
	if nv != v || w.spent != from.spent || w.stopped() {
		w.keepConverted(ck, nv, from)
		return nv
	}
	sv := sharedVisit{past: sc.past}
	if w.effects != from.effects || w.markReads != from.markReads {
		sv.found = &sharedFound{entry: sc.entry, retired: sc.retired, top: w.top()}
	}
	if w.shared.visits == nil {
		w.shared.visits = map[sharedKey]sharedVisit{}
	}
	w.shared.visits[k] = sv
	return nv
}

// started is the counters now, the start of a visit.
func (w *walker) started() visitStart {
	s := visitStart{
		spent: w.spent, effects: w.effects, markReads: w.markReads,
		chargedSteps: w.chargedSteps, apps: w.charged, looked: w.looked, unbound: len(w.res.Unbound),
		covered: w.covered,
	}
	if w.stage != nil {
		s.steps = w.stage.Steps()
	}
	return s
}

// keepConverted keeps a list, map or pair's visit that converted or spent, for a later place at k,
// when it found nothing, the step counter did not move, the walk goes on and is no precomputed
// result's (DECISIONS 577); a key mark it read is none of these, the marks are checked at reuse.
func (w *walker) keepConverted(k convKey, nv value.Value, from visitStart) {
	if _, isRec := k.v.(*value.Record); isRec { // records are left to the instance memo
		return
	}
	if w.stage == nil || w.result != nil || w.stopped() {
		return
	}
	if w.effects != from.effects || w.stage.Steps() != from.steps {
		return
	}
	if w.shared.converted == nil {
		w.shared.converted = map[convKey]convVisit{}
	}
	w.shared.converted[k] = convVisit{nv: nv, marks: w.stage.Marks(), covered: w.covered != from.covered}
}

// reused is the result a kept visit at k made, when no value was marked invalid since: a later
// place gets the same converted value, read and judged as the first was (DECISIONS 577).
func (w *walker) reused(k convKey) (value.Value, bool) {
	cv, ok := w.shared.converted[k]
	if !ok || w.stage.Marks() != cv.marks {
		return nil, false
	}
	w.spent++ // it read the env as the first visit did: a visit around it is no 509 visit
	if cv.covered {
		w.covered++ // a visit around it skipped what it skipped
	}
	if cv.nv != k.v {
		w.unreplayable() // the copy is moved in, as moved does
	}
	return cv.nv, true
}

// covers reports sv's visit did all a visit in sc would: one that found nothing, in a slot no more
// hidden than sc's; one that found something, in sc's own scope, under instances it was recorded for.
func (w *walker) covers(sv sharedVisit, sc scope) bool {
	f := sv.found
	if f == nil {
		return !sv.past || sc.past
	}
	// Under a stage each table entry's instance pushes a recorder, so the recorder check implies the entry one; a fixture has no stage.
	if sv.past != sc.past || f.entry != sc.entry || f.retired != sc.retired {
		return false
	}
	top := w.top()
	for r := f.top; top != nil; r = r.parent {
		if r == top {
			return true
		}
		if r == nil {
			return false
		}
	}
	return true
}

// top is the innermost instance being recorded, nil for none.
func (w *walker) top() *recorder {
	if len(w.recording) == 0 {
		return nil
	}
	return w.recording[len(w.recording)-1]
}

// push records rec inside the instances being recorded.
func (w *walker) push(rec *recorder) {
	rec.parent = w.top()
	w.recording = append(w.recording, rec)
}

// apart gives a top-level collection's entry memos of its own, so what they keep is freed when the
// entry is verified; it hands back the memos around it.
func (w *walker) apart() memos {
	outer := w.shared
	w.shared, w.spare = w.spare, memos{}
	return outer
}

// together puts back the memos around an entry, keeping the entry's, emptied, for the next.
func (w *walker) together(outer memos) {
	clear(w.shared.visits)
	clear(w.shared.converted)
	clear(w.shared.charged)
	clear(w.shared.applied)
	w.spare, w.shared = w.shared, outer
}
