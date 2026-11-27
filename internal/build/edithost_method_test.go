package build_test

import (
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/value"
)

// methodHost is the capability edit asserts on an edit host to run a @files method (API.md N2).
type methodHost interface {
	Method(ctx context.Context, fn check.Object, self *value.Record) (value.Value, string, error)
}

// API.md N2, EVALUATION.md §12.2: EditHost runs a @files template's method, free, under the lock.
func TestEditHostMethod(t *testing.T) {
	fsys := mapFS{
		"law/project.canon": file("project acme {\n  canon: \"0.1\"\n}\n"),
		"law/a/a.canon": file("/// A.\npackage a\n\n/// P.\nrecord P {\n  /// N.\n  n: Int\n\n" +
			"  /// Twice.\n  fn twice(self) -> Int { return n * 2 }\n}\n\n/// Ps.\nlet ps: table P = { one { n: 3 } }\n"),
	}
	p, err := build.Open(fsys, "/law", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	a, err := p.Analyze(ctx, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	var twice check.Object
	for _, f := range a.Program().Packages[0].Files {
		syntax.Inspect(f, func(n syntax.Node) bool {
			if d, ok := n.(*syntax.FnDecl); ok && d.Name.Name == "twice" {
				twice = a.Program().Info.Defs[d.Name]
			}
			return true
		})
	}
	ps, ok := a.Force(eval.Root{Pkg: "a", Name: "ps"})
	h, isHost := build.EditHost(a).(methodHost)
	if !ok || !isHost || twice == nil {
		t.Fatalf("ps %t, a method host %t, twice %v", ok, isHost, twice)
	}
	v, code, err := h.Method(ctx, twice, ps.(*value.Table).Entries[0])
	if err != nil || code != "" || v.CanonText() != "6" {
		t.Errorf("API.md N2: twice() on n = 3: %v %q %v", v, code, err)
	}
}
