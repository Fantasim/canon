package eval

import (
	"context"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/value"
)

// Call is one call of a user fn: its declaration, receiver (nil for a package fn) and
// arguments, converted to the parameters' types.
type Call struct {
	Fn   check.Object
	Recv value.Value
	Args []value.Value
}

// recorder keeps the calls of some fns while RecordTests runs.
type recorder struct {
	fns   map[check.Object]bool
	calls []Call
}

// TestRecord is the calls of some fns made before any stop, in order, and each stopped test's name, in declaration order (CONFORMANCE.md §6.1).
type TestRecord struct {
	Calls   []Call
	Stopped []string
}

// RecordTests runs pkg's tests as `canon test <pkg>` does, recording fns' calls and the tests that stopped.
// e must be fresh, with project.budget and a host verifying through e into throwaway bags; e drops
// its own findings, b captures the subjects'.
func (e *Evaluator) RecordTests(ctx context.Context, pkg string, fns []check.Object, b Builder) (TestRecord, error) {
	// CONFORMANCE.md §6.1, EVALUATION.md §1, §10.1, §10.4
	if !e.fresh() {
		return TestRecord{}, ErrNotFresh
	}
	cp := e.pkgs[pkg]
	if cp == nil {
		return TestRecord{}, fmt.Errorf(fmtWrap, ErrNoPackage, pkg)
	}
	rec := &recorder{fns: map[check.Object]bool{}}
	for _, fn := range fns {
		rec.fns[fn] = true
	}
	saved := e.bags
	e.bags, e.recording = check.Bags{}, rec
	defer func() { e.bags, e.recording = saved, nil }()
	e.BeginVerification(ctx)
	var stopped []string
	for _, obj := range cp.Decls {
		t, ok := obj.Decl().(*syntax.TestDecl)
		if !ok || obj.Kind() != check.ObjTest {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		if e.Test(ctx, t, b).Cut { // once the budget is spent, Test runs nothing: every later test is kept from running
			stopped = append(stopped, TestName(t))
		}
	}
	return TestRecord{Calls: rec.calls, Stopped: stopped}, nil
}

// fresh reports an evaluator that has evaluated nothing yet.
func (e *Evaluator) fresh() bool {
	if e.parent != nil || e.steps != 0 || e.stopped() || e.verifying || len(e.stack) != 0 {
		return false
	}
	for _, st := range e.states { //canon:unordered a predicate over every state
		if st.status != idle {
			return false
		}
	}
	return true
}

// record keeps a call of a recorded fn once its arguments are converted; conform judges whether it gives a vector (DECISIONS 587).
func (e *Evaluator) record(c fnCall) {
	rec := e.recording
	if rec == nil || !rec.fns[c.obj] || slices.Contains(c.args, nil) {
		return
	}
	rec.calls = append(rec.calls, Call{Fn: c.obj, Recv: c.self, Args: slices.Clone(c.args)})
}
