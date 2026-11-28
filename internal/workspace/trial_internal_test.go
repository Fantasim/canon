package workspace

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
)

// trialFiles is a's table tb, whose one b reads.
func trialFiles() fstest.MapFS {
	return fstest.MapFS{
		"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.1\"\n}\n")},
		"law/a/a.canon":     {Data: []byte("package a\n\n/// A row.\nrecord T {\n  /// Value.\n  v: Int\n}\n\n/// The rows.\nlet tb: table T = {\n  one { v: 1 }\n  two { v: 2 }\n}\n")},
		"law/b/b.canon":     {Data: []byte("package b\n\nimport a\n\n/// One's value.\nlet w: Int = a.tb.one.v\n")},
	}
}

// API.md W5, E19, X2 (DECISIONS 591): the workspace's trial passes a plan Edit would write, withholds the
// way out for one Edit refuses (ErrRejected: b reads one), and returns a failure as Edit would: a file no
// package owns (ErrInternal), a cancelled context, a closed project.
func TestTrialClassifies(t *testing.T) {
	ctx := context.Background()
	b, err := build.Open(&writeMapFS{clockFS: clockFS{MapFS: trialFiles()}}, "/law", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := New(b)
	defer p.Close()
	s, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	a, err := AnalyzeOnly(ctx, s, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	req := EditRequest{Changes: Changes{Host: build.EditHost}}
	planOf := func(path string) *edit.Plan {
		plan, err := edit.Apply(ctx, s.editEnv(req.Changes, []string{"a"}), edit.NewSnapshot(a), edit.Request{Ops: []edit.Operation{{Kind: edit.OpRemove, Path: path}}})
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	stray := &edit.Plan{Changes: []edit.Change{{Kind: edit.ChangeCreated, Path: "stray.txt", After: []byte("x\n")}}}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	trial := s.trial(req, a)
	for _, c := range []struct {
		name string
		ctx  context.Context
		plan *edit.Plan
		pass bool
		fail error
	}{
		{"a Remove no one reads", ctx, planOf("a:tb.two"), true, nil},
		{"a Remove b's re-check rejects", ctx, planOf("a:tb.one"), false, nil},
		{"a file no package owns", ctx, stray, false, edit.ErrInternal},
		{"a cancelled context", cancelled, planOf("a:tb.two"), false, context.Canceled},
	} {
		ok, err := trial(c.ctx, c.plan)
		if ok != c.pass || c.fail == nil && err != nil || c.fail != nil && !errors.Is(err, c.fail) {
			t.Errorf("API.md W5, X2, %s: %v, %v; want pass %v, failure %v", c.name, ok, err, c.pass, c.fail)
		}
	}
	p.Close()
	if ok, err := trial(ctx, planOf("a:tb.two")); ok || !errors.Is(err, ErrClosed) {
		t.Errorf("API.md O6, a closed project: %v, %v; want ErrClosed returned", ok, err)
	}
}
