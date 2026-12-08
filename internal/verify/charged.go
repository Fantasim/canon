package verify

import (
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// chargedKey is a list, map or pair, the closed type it is walked against, and its scope without
// the env, which a visit at a closed type never reads (DECISIONS 654).
type chargedKey struct {
	v  value.Value
	t  types.Type
	sc scope
}

// chargedVisit is a visit at a closed type that charged and found nothing: its result, the steps
// and applications it charged, its first charge's span, the entries it judged, whether it looked a
// target up or read a key mark, and the marks when it ended.
type chargedVisit struct {
	nv       value.Value
	steps    int64
	apps     int
	at       source.Span
	judged   []judgedCall
	looked   bool
	markRead bool
	marks    int
}

// judgedCall is one dependent map entry a walk told the evaluator it judged.
type judgedCall struct {
	v   value.Value
	t   *types.DepMapType
	key value.Value
}

// chargeFrame is what a visit at a closed type collects while it runs: its first charge's span,
// and the entries it judged, each once, in the order first judged.
type chargeFrame struct {
	at      source.Span
	charged bool
	judged  []judgedCall
	seen    map[judgedCall]bool
}

// chargeState is what a walk keeps to reuse its visits at closed types; covered counts the parts
// skipped because a visit that found something stands for them (DECISIONS 654).
type chargeState struct {
	chargedSteps int64
	looked       int
	covered      int
	frames       []chargeFrame
	closedTypes  map[types.Type]closedness
	closedFns    map[*types.TypeFunc]bool
}

// unplaced is sc without its env.
func (sc scope) unplaced() scope {
	sc.env = nil
	return sc
}

// enterCharged starts collecting for a visit of v at t that a later place may reuse: a list, map
// or pair at a chargeable type, in a walk with a stage and no precomputed or kept literal result.
func (w *walker) enterCharged(v value.Value, t types.Type) bool {
	if _, isRec := v.(*value.Record); isRec || w.stage == nil || w.result != nil || !w.chargeable(t) {
		return false
	}
	w.frames = append(w.frames, chargeFrame{})
	return true
}

// keepCharged ends the visit at k, keeping it when the walk goes on, it charged steps, the evaluator
// moved no other step, its only effects looked a target up and no part was skipped for a finding visit (DECISIONS 654).
func (w *walker) keepCharged(k chargedKey, nv value.Value, from visitStart) {
	f := w.popFrame()
	steps := w.chargedSteps - from.chargedSteps
	switch {
	case w.stopped(), steps == 0, w.stage.Steps()-from.steps != steps:
		return
	case w.effects-from.effects != w.looked-from.looked, len(w.res.Unbound) != from.unbound, w.covered != from.covered:
		return
	}
	if w.shared.charged == nil {
		w.shared.charged = map[chargedKey]chargedVisit{}
	}
	w.shared.charged[k] = chargedVisit{
		nv: nv, steps: steps, apps: w.charged - from.apps, at: f.at, judged: f.judged,
		looked: w.looked != from.looked, markRead: w.markReads != from.markReads, marks: w.stage.Marks(),
	}
}

// popFrame ends the innermost visit collecting, passing up what it collected, and is its frame.
func (w *walker) popFrame() chargeFrame {
	f := w.frames[len(w.frames)-1]
	w.frames = w.frames[:len(w.frames)-1]
	w.passUp(f)
	return f
}

// passUp gives the visit collecting around f, if any, f's first charge and the entries it judged.
func (w *walker) passUp(f chargeFrame) {
	if len(w.frames) == 0 {
		return
	}
	if f.charged {
		w.chargedAt(f.at)
	}
	for _, c := range f.judged {
		w.noteJudged(c)
	}
}

// chargedAt notes a charge at at for the innermost visit collecting, keeping its first.
func (w *walker) chargedAt(at source.Span) {
	if n := len(w.frames); n > 0 && !w.frames[n-1].charged {
		w.frames[n-1].at, w.frames[n-1].charged = at, true
	}
}

// noteJudged notes c for the innermost visit collecting, once.
func (w *walker) noteJudged(c judgedCall) {
	n := len(w.frames)
	if n == 0 {
		return
	}
	f := &w.frames[n-1]
	if f.seen[c] {
		return
	}
	if f.seen == nil {
		f.seen = map[judgedCall]bool{}
	}
	f.seen[c] = true
	f.judged = append(f.judged, c)
}

// reusedCharged is the result of the visit kept at k, its steps charged at once, when no value was
// marked invalid since and they stay below the budget left; else the visit is made (DECISIONS 654).
func (w *walker) reusedCharged(k chargedKey) (value.Value, bool) {
	cv, ok := w.shared.charged[k]
	if !ok || w.stage.Marks() != cv.marks || cv.steps >= w.stage.Left() {
		return nil, false
	}
	if !w.stage.Charge(int(cv.steps), cv.at) {
		w.halted, w.res.Valid = true, false
		return k.v, true
	}
	w.spent++
	w.charged += cv.apps
	w.chargedSteps += cv.steps
	w.chargedAt(cv.at)
	if cv.looked {
		w.effects++
		w.looked++
	}
	if cv.markRead {
		w.markReads++
	}
	w.unreplayable()
	for _, c := range cv.judged {
		w.judgedEntry(c.v, c.t, c.key)
	}
	return cv.nv, true
}
