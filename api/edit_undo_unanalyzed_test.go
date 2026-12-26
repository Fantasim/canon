package canon_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// unanalyzedLaw is three packages: r reads p's a, q reads neither; a check refuses 3 in r and q.
var unanalyzedLaw = map[string]string{
	"project.canon": editLaw["project.canon"],
	"p/p.canon":     "/// P.\npackage p\n\n/// R.\nrecord R {\n  /// N.\n  n: Int = 0\n  /// M.\n  m: Int\n}\n\n/// A.\nlet a: R = { n: 1, m: 1 }\n",
	"q/q.canon":     "/// Q.\npackage q\n\n/// S.\nrecord S {\n  /// N.\n  n: Int = 0\n  /// M.\n  m: Int\n\n  check n != 3 else \"three\"\n}\n\n/// B.\nlet b: S = { n: 1, m: 2 }\n",
	"r/r.canon":     "/// R.\npackage r\n\nimport p\n\n/// S.\nrecord S {\n  /// N.\n  n: Int = 0\n  /// M.\n  m: Int\n\n  check n != 3 else \"three\"\n}\n\n/// B.\nlet b: S = { n: 1, m: p.a.m }\n",
}

// unanalyzedLayer amends r's b, whose base value is then no value to take away.
const unanalyzedLayer = "package r\nlayer dev\n\namend b {\n  n: 7\n}\n"

// API.md E17a, E22, E23, X1: the Undo of an edit is verified on every package its operations name, one an operation changed
// nothing in included, which the re-check of what was written leaves out: such an edit applies, with AllowErrors where it
// leaves an error, and its Undo gives every value back.
func TestEditUndoOfUnchangedPackage(t *testing.T) {
	t.Parallel()
	same, again := canon.Set("p:a.n", canon.Int(1)), canon.Set("p:a.n", canon.Int(5))
	poison := canon.Obj{"n": canon.Int(4)} // m, required, left out
	for _, c := range []struct {
		name   string
		layers []string
		ops    []canon.Op
	}{
		{"a value beside it", nil, []canon.Op{same, canon.Set("r:b.n", canon.Int(2))}},
		{"a value before it", nil, []canon.Op{canon.Set("r:b.n", canon.Int(2)), same}},
		{"an error beside it", nil, []canon.Op{same, canon.Set("r:b.n", canon.Int(3))}},
		{"an error in an unrelated package", nil, []canon.Op{same, canon.Set("q:b.n", canon.Int(3))}},
		{"no value beside it", nil, []canon.Op{same, canon.Set("r:b", poison)}},
		{"no value before it", nil, []canon.Op{canon.Set("r:b", poison), same}},
		{"no value in an unrelated package", nil, []canon.Op{same, canon.Set("q:b", poison)}},
		{"a value there and back", nil, []canon.Op{again, same, canon.Set("r:b", poison)}},
		{"an error, under a layer", []string{"dev"}, []canon.Op{same, canon.Set("q:b.n", canon.Int(3))}},
		{"no value, under a layer", []string{"dev"}, []canon.Op{same, canon.Set("q:b", poison)}},
	} {
		files := maps.Clone(unanalyzedLaw)
		if c.layers != nil {
			files["r/dev.layer.canon"] = unanalyzedLayer
		}
		opts := project(files)
		opts.Layers = c.layers
		p, err := canon.Open("/law", opts)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = p.Close() })
		m, _ := opts.FS.(*memFS)
		before := sources(m)
		res, err := p.Edit(context.Background(), canon.Edit{Ops: c.ops, AllowErrors: true})
		if err != nil {
			t.Errorf("API.md E22, %s: %v, want it applied", c.name, err)
			continue
		}
		if maps.Equal(before, sources(m)) {
			t.Errorf("API.md E22, %s: nothing is written", c.name)
		}
		if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo, AllowErrors: true}); err != nil {
			t.Errorf("API.md E22, %s, its Undo: %v", c.name, err)
		}
		for path, want := range map[string]string{"p:a.n": "1", "q:b.n": "1", "q:b.m": "2", "r:b.m": "1"} { //canon:unordered each value is read alone
			if got := valueText(t, p, path); got != want {
				t.Errorf("API.md E22, %s: the Undo leaves %s %s, want %s", c.name, path, got, want)
			}
		}
	}
}

// API.md E1, E17a, E22: an operation that changes nothing changes no verdict: with AllowErrors or not, an edit is applied or
// refused beside one, before it or after, as it is alone, and never as an error of the compiler's own (X1).
func TestEditUnchangedPackageKeepsVerdict(t *testing.T) {
	t.Parallel()
	files := maps.Clone(unanalyzedLaw)
	files["r/dev.layer.canon"] = unanalyzedLayer
	same := canon.Set("p:a.n", canon.Int(1))
	verdict := func(allow bool, ops ...canon.Op) string {
		p, _ := openLaw(t, files)
		_, err := p.Edit(context.Background(), canon.Edit{Ops: ops, AllowErrors: allow})
		if errors.Is(err, canon.ErrInternal) {
			t.Errorf("API.md X1, %v: %v", ops, err)
		}
		for _, sentinel := range []error{canon.ErrRejected, canon.ErrNoValue, canon.ErrNoPath, canon.ErrNotEditable} {
			if errors.Is(err, sentinel) {
				return sentinel.Error()
			}
		}
		return fmt.Sprint(err)
	}
	for _, op := range []canon.Op{
		canon.Set("r:b.n", canon.Int(2)), canon.Set("r:b.n", canon.Int(3)), canon.Set("r:b", canon.Obj{"n": canon.Int(4)}),
		canon.Set("q:b.n", canon.Int(3)), canon.Set("q:b", canon.Obj{"n": canon.Int(4)}),
	} {
		for _, allow := range []bool{false, true} {
			alone := verdict(allow, op)
			if before, after := verdict(allow, same, op), verdict(allow, op, same); before != alone || after != alone {
				t.Errorf("API.md E22, %s, AllowErrors %v: %q after a Set changing nothing, %q before it, %q alone", op.Path, allow, before, after, alone)
			}
		}
	}
}
