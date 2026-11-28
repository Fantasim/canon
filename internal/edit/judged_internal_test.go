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
