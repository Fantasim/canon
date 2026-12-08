package verify

import (
	"sync/atomic"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// appliedOff turns the applied walk memo (DECISIONS 687) off, for the package's differential test only.
var appliedOff atomic.Bool

// appliedKey is a record, the type it is walked against and its entries: what its fields' walk reads of its place (TYPES.md §11.1).
type appliedKey struct {
	r              *value.Record
	t              types.Type
	entry, retired string
}

// appliedVisit is a walk of a record's fields that read its own arguments and found, converted,
// charged and stepped nothing: whether it looked a target up, the dependent map entries it
// judged, and the marks when it ended.
type appliedVisit struct {
	looked bool
	judged []judgedCall
	marks  int
}

// appliedKeyOf is r's key at t in sc; false when its own arguments leave unbound a parameter its fields may read, or in a precomputed result's walk.
func (w *walker) appliedKeyOf(r *value.Record, t types.Type, sc scope) (appliedKey, bool) {
	if w.result != nil || appliedOff.Load() {
		return appliedKey{}, false
	}
	app, ok := appliedOf(t)
	if !ok {
		app, ok = appliedOf(r.T) // the application within reads, as it picks it
	}
	if ok {
		bound := w.stage.Params(r)
		for _, p := range app.Rec.Params {
			if _, has := bound[p]; !has {
				return appliedKey{}, false
			}
		}
	}
	return appliedKey{r: r, t: t, entry: sc.entry, retired: sc.retired}, true
}

// walkedOnce is r's fields walked at k's place, or the walk kept at k when no value was marked invalid since. A walk is
// kept when it read only the record's own arguments, which no place changes, and found, converted and stepped nothing;
// the arguments are judged against each place's, by value, before it (appliedArgs).
func (w *walker) walkedOnce(k appliedKey, at *Path, sc scope) value.Value {
	if w.reusedApplied(k) {
		return k.r
	}
	from := w.started()
	w.frames = append(w.frames, chargeFrame{})
	nv := w.remembered(k.r, k.t, at, sc)
	f := w.popFrame()
	if nv != k.r || !w.quietSince(from) {
		return nv
	}
	if w.shared.applied == nil {
		w.shared.applied = map[appliedKey]appliedVisit{}
	}
	w.shared.applied[k] = appliedVisit{looked: w.looked != from.looked, judged: f.judged, marks: w.stage.Marks()}
	return nv
}

// quietSince reports a walk since from that read the env, went on, moved no step counter,
// charged nothing, found nothing but targets looked up, read no key mark, left no ref unbound
// and skipped no part a finding visit stands for.
func (w *walker) quietSince(from visitStart) bool {
	switch {
	case w.stopped(), w.spent == from.spent:
		return false
	case w.stage.Steps() != from.steps, w.charged != from.apps, w.chargedSteps != from.chargedSteps:
		return false
	case w.effects-from.effects != w.looked-from.looked, w.markReads != from.markReads:
		return false
	}
	return len(w.res.Unbound) == from.unbound && w.covered == from.covered
}

// reusedApplied reports the walk kept at k stands for this one, which then reads what it read,
// looks up and judges the entries it did, at no step.
func (w *walker) reusedApplied(k appliedKey) bool {
	av, ok := w.shared.applied[k]
	if !ok || w.stopped() || w.stage.Marks() != av.marks {
		return false
	}
	w.spent++ // it read the record's own arguments: a visit around it is no 509 visit
	if av.looked {
		w.effects++
		w.looked++
	}
	for _, c := range av.judged {
		w.judgedEntry(c.v, c.t, c.key)
	}
	return true
}
