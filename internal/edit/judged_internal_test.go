package edit

import (
	"context"
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
)

// API.md W5, E15 (DECISIONS 591): the no-layer trial, an inner Apply and the caller's whole re-check, runs
// only for an op whose refusal Apply reports: a cascade's own drop (plan with its handler), whose refusal
// is left to the re-check, asks Recheck nothing; the same op as the request's asks it once.
func TestTrialOnlyForAskedOps(t *testing.T) {
	ctx := context.Background()
	fsys := rowsFS{
		"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.1\"\n}\n")},
		"law/a/a.canon":     {Data: []byte("package a\n\n/// A row.\nrecord E {\n  /// V.\n  v: Int = 0\n}\n\n/// Rows.\nlet tb: table E = { one { v: 1 } }\n")},
	}
	p, err := build.Open(fsys, "/law", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	an, err := p.Analyze(ctx, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	asked := 0
	op := Operation{Kind: OpRemove, Path: "a:tb.one"}
	for _, c := range []struct {
		name string
		h    func(*opCtx) error
		way  string
		runs int
	}{
		{"a cascade's drop", func(*opCtx) error { return nil }, "", 0},
		{"the request's op", nil, wayNoLayer, 1},
	} {
		a := newApplier(ctx, Env{Project: p, EditLayer: "zz", Host: build.EditHost}, NewSnapshot(an))
		a.recheck = func(context.Context, *Plan) (bool, error) { asked++; return true, nil }
		asked = 0
		_, err := a.plan(op, c.h)
		var ne *NotEditableError
		if !errors.As(err, &ne) || ne.Reason != ReasonLayer || ne.Detail != c.way || asked != c.runs {
			t.Errorf("API.md W5, %s: %v, Recheck asked %d times; want layer, way out %q, asked %d", c.name, err, asked, c.way, c.runs)
		}
	}
}

// errUndoFault stands for an internal fault the trial's Undo check meets on an inverse.
var errUndoFault = errors.New("inverse faulted")

// API.md W5, E22 (DECISIONS 591): an internal failure the re-check meets in the trial plan's Undo, which CheckUndo
// names by the plan's operation, is the request's error as Edit returns it, the operation it names being the one
// refused (op 1 after a Set, never op 0), its inverse's line kept.
func TestTrialUndoFailureNamesOp(t *testing.T) {
	ctx := context.Background()
	fsys := rowsFS{
		"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.1\"\n}\n")},
		"law/a/a.canon":     {Data: []byte("package a\n\n/// A row.\nrecord E {\n  /// V.\n  v: Int = 0\n}\n\n/// Rows.\nlet tb: table E = { one { v: 1 } }\n")},
	}
	p, err := build.Open(fsys, "/law", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	an, err := p.Analyze(ctx, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	var line string
	recheck := func(_ context.Context, plan *Plan) (bool, error) {
		line = plan.Undo[0].Path
		return false, plan.asked.undoRefusal(&undoLineError{line: line, err: errUndoFault})
	}
	env := Env{Project: p, EditLayer: "zz", Host: build.EditHost, Recheck: recheck}
	ops := []Operation{{Kind: OpSet, Path: "a:tb.one.v", Value: Int(7)}, {Kind: OpRemove, Path: "a:tb.one"}}
	_, err = Apply(ctx, env, NewSnapshot(an), Request{Ops: ops})
	var oe *OpError
	if !errors.As(err, &oe) || oe.Index != 1 || oe.Inverse != line || !errors.Is(err, ErrInternal) || !errors.Is(err, errUndoFault) {
		t.Errorf("API.md W5: %v (%+v), want the internal failure named by op 1 at inverse %q", err, oe, line)
	}
}
