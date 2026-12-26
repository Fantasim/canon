package edit

import (
	"context"
	"slices"
)

// CheckUndo refuses an edit made with AllowErrors, once re-checked, whose Undo an operation would
// refuse (API.md E22; DECISIONS 273, 466): after is the re-check's analysis of plan's result, so
// it analyses nothing unless an inverse lands on a root without a value (E17a, NFR-01).
func CheckUndo(ctx context.Context, env Env, after *Snapshot, plan *Plan) error {
	if !slices.ContainsFunc(plan.Undo, func(op Operation) bool { return plan.asked.unvaluedIn(after, op.Path) }) {
		return nil
	}
	after, err := env.replayBase(ctx, after, plan.asked.scope)
	if err != nil {
		return refusal(err)
	}
	b, err := newPlanner(ctx, env, after)
	if err != nil {
		return refusal(err)
	}
	b.replaying, b.allowErrors = true, true
	if err := b.replay(plan.Undo, after); err != nil {
		return plan.asked.undoRefusal(err)
	}
	return nil
}

// unvaluedIn reports path, an inverse's, on a root the edit's result has no value of: as after, the re-check's analysis, reads
// it or, in a package the re-check does not judge since the edit leaves it as it was (E17), as the edit found it.
func (q asked) unvaluedIn(after *Snapshot, path string) bool {
	if p, err := Parse(path); err == nil && after.a.Bag(p.Package) == nil {
		return slices.Contains(q.unvalued, path)
	}
	return after.unvalued(path)
}

// unvaluedOf are the paths of undo whose root has no value in s.
func (s *Snapshot) unvaluedOf(undo []Operation) []string {
	var out []string
	for _, op := range undo {
		if s.unvalued(op.Path) {
			out = append(out, op.Path)
		}
	}
	return out
}

// replayBase is the state an Undo is replayed on: after, unless it leaves out a package of scope, the ones the edit's operations
// were planned over: an operation that changed nothing leaves its package out of the re-check (E17, E17a).
func (e Env) replayBase(ctx context.Context, after *Snapshot, scope []string) (*Snapshot, error) {
	if !slices.ContainsFunc(scope, func(pkg string) bool { return after.a.Bag(pkg) == nil }) {
		return after, nil
	}
	an, err := e.Project.AnalyzeOnly(ctx, scope)
	if err != nil {
		return nil, asIO(err)
	}
	return NewSnapshot(an), nil
}
