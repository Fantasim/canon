package eval_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// methodSrc is a record whose view names its methods: one that computes, one that fails, one
// that loops past any budget, one with a parameter; and an applied record's arguments.
const methodSrc = `package a

record Mode {
  size: Int
}

record Q(m: ref modes) {
  n: Int
}

record P {
  n: Int
  mode: ref modes
  q: Q(mode)

  fn twice(self) -> Int { return n * 2 }

  fn boom(self) -> Int { return n / 0 }

  fn spin(self) -> Int {
    var i = 0
    while i < 100000 { i += 1 }
    return i
  }

  fn scaled(self, k: Int) -> Int { return n * k }
}

view P {
  twice "Twice"
  boom "Boom"
  spin "Spin"
  scaled "Scaled"
}

let modes: table Mode = { m1 { size: 4 } }

let ps: table P = { one { n: 3, mode: m1, q: { n: 1 } } }
`

// methodItems are the view's member items of methodSrc, by name.
func methodItems(p *program) map[string]*syntax.Ident {
	out := map[string]*syntax.Ident{}
	for _, f := range p.files {
		syntax.Inspect(f, func(n syntax.Node) bool {
			if vf, ok := n.(*syntax.ViewField); ok && vf.Name != nil {
				out[vf.Name.Name] = vf.Name
			}
			return true
		})
	}
	return out
}

// VIEWMODEL.md L21, 3.3, X7, API.md V11, V13: a view-named method evaluates on the record shown,
// spends no step and reports nothing; an error, a run past the budget's size, a method with
// parameters, a missing record fail silently.
func TestViewMethod(t *testing.T) {
	const budget = 5000
	p := parseFiles(t, []string{"a/a.canon"}, [][]byte{[]byte(methodSrc)})
	b := runBuild(t, p, eval.Options{Budget: budget})
	one := b.values[eval.Root{Pkg: "a", Name: "ps"}].(*value.Table).Entries[0]
	items := methodItems(p)
	ctx := context.Background()
	for _, c := range []struct {
		name, want string // want "" fails
		self       *value.Record
		rule       string
	}{
		{"twice", "6", one, "L21: the method's value"},
		{"boom", "", one, "X7: an evaluation error"},
		{"spin", "", one, "API.md V13, DECISIONS 195: past the budget's size, that run alone fails"},
		{"scaled", "", one, "3.3: a method with a parameter"},
		{"twice", "", nil, "X7: no record"},
	} {
		v, ok := b.ev.ViewMethod(ctx, items[c.name], c.self)
		got := ""
		if ok {
			got = v.CanonText()
		}
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s (%s): %q %t, want %q", c.name, c.rule, got, ok, c.want)
		}
	}
	if b.bags["a"].Summary().Errors != 0 || b.ev.Err() != nil {
		t.Errorf("a view method reported: %s %v", b.findings(t), b.ev.Err())
	}
	if v, ok := b.ev.ViewMethod(ctx, items["twice"], one); !ok || v.CanonText() != "6" {
		t.Errorf("API.md V13: the budget was spent: %v %t", v, ok)
	}
	roomy := runBuild(t, p, eval.Options{})
	self := roomy.values[eval.Root{Pkg: "a", Name: "ps"}].(*value.Table).Entries[0]
	if v, ok := roomy.ev.ViewMethod(ctx, items["spin"], self); !ok || v.CanonText() != "100000" {
		t.Errorf("API.md V13: spin within the default budget: %v %t", v, ok)
	}
}

// brokenSrc is a record whose view names two methods the checker marks broken.
const brokenSrc = `package a

record P {
  n: Int

  fn bad(self) -> Int { return n + "x" }

  fn lost(self) -> Int { return nope(n) }
}

view P {
  bad "Bad"
  lost "Lost"
}

let ps: table P = { one { n: 3 } }
`

// EVALUATION.md §1, X7, V11 (log-2026-09-29 M4 U9b-r): a broken method fails, no internal error.
func TestViewMethodBroken(t *testing.T) {
	p := parseFiles(t, []string{"a/a.canon"}, [][]byte{[]byte(brokenSrc)})
	b := runBuild(t, p, eval.Options{})
	one := b.values[eval.Root{Pkg: "a", Name: "ps"}].(*value.Table).Entries[0]
	items := methodItems(p)
	for _, name := range []string{"bad", "lost"} {
		if v, ok := b.ev.ViewMethod(context.Background(), items[name], one); ok || b.ev.Err() != nil {
			t.Errorf("%s: %v %t, internal error %v", name, v, ok, b.ev.Err())
		}
	}
}

// TYPES.md 11.1, DECISIONS 147: BoundParams are the arguments an applied record keeps, a copy.
func TestBoundParams(t *testing.T) {
	p := parseFiles(t, []string{"a/a.canon"}, [][]byte{[]byte(methodSrc)})
	b := runBuild(t, p, eval.Options{})
	one := b.values[eval.Root{Pkg: "a", Name: "ps"}].(*value.Table).Entries[0]
	q := one.Fields[2].(*value.Record)
	param := q.T.Base().(*types.AppliedRecord).Rec.Params[0]
	got := b.ev.BoundParams(q)
	if m, ok := got[param].(*value.Ref); !ok || m.Key.Text() != "m1" {
		t.Fatalf("TYPES.md 11.1: q is bound to %v", got)
	}
	delete(got, param)
	if len(b.ev.BoundParams(q)) != 1 || b.ev.BoundParams(one) != nil {
		t.Errorf("DECISIONS 147: a copy of q's, none for one: %v, %v", b.ev.BoundParams(q), b.ev.BoundParams(one))
	}
}

// freeSrc's methods compute, loop past a budget of 50, slice out of range, break their result's
// refinement, take a parameter, and (lost, broken) would slice out of range first if run.
const freeSrc = `package a

record P {
  n: Int
  s: String

  fn twice(self) -> Int { return n * 2 }

  fn spin(self) -> Int {
    var i = 0
    while i < 100000 { i += 1 }
    return i
  }

  fn cut(self) -> String { return s[0..3] }

  fn neg(self) -> Int32(0..) { return n - 10 }

  fn scaled(self, k: Int) -> Int { return n * k }

  fn lost(self) -> String {
    let k = s[0..3]
    return k + nope
  }
}

let ps: table P = { one { n: 3, s: "ab" } }
`

// methodObjects are the methods b's files declare, by name.
func methodObjects(b *build) map[string]check.Object {
	out := map[string]check.Object{}
	for _, f := range b.prog.files {
		syntax.Inspect(f, func(n syntax.Node) bool {
			if d, ok := n.(*syntax.FnDecl); ok {
				out[d.Name.Name] = b.checked.Info.Defs[d.Name]
			}
			return true
		})
	}
	return out
}

// cancelLater is a context cancelled from its second look on: a run it reaches is cancelled mid-run.
type cancelLater struct {
	context.Context
	looks int
}

func (c *cancelLater) Err() error {
	c.looks++
	if c.looks > 1 {
		return context.Canceled
	}
	return nil
}

// API.md N2, X2, EVALUATION.md §12.2, DECISIONS 570 (D-FILESMETHOD): a @files method runs free.
func TestMethodRunsFree(t *testing.T) {
	const budget = 50
	p := parseFiles(t, []string{"a/a.canon"}, [][]byte{[]byte(freeSrc)})
	b := runBuild(t, p, eval.Options{Budget: budget})
	one := b.values[eval.Root{Pkg: "a", Name: "ps"}].(*value.Table).Entries[0]
	fns := methodObjects(b)
	if !b.checked.Info.Broken[fns["lost"]] || b.checked.Info.Broken[fns["cut"]] {
		t.Fatalf("lost broken, cut sound: %v %v", b.checked.Info.Broken[fns["lost"]], b.checked.Info.Broken[fns["cut"]])
	}
	before, reported := slices.Clone(b.ev.Charged()), b.findings(t)
	ctx := context.Background()
	for _, c := range []struct {
		name, want, code string // want "" for no value
		err              error
		rule             string
	}{
		{"twice", "6", "", nil, "N2: the method's value"},
		{"spin", "", "", eval.ErrMethodBudget, "§12.2: past a count the size of the budget, that run alone stops, no finding"},
		{"cut", "", string(diag.E4002.Def().Code), eval.ErrMethodFailed, "N2: the first finding's code"},
		{"neg", "-7", string(diag.E3204.Def().Code), nil, "N2: a value with a finding, which the caller refuses"},
		{"scaled", "", "", eval.ErrNotRunnable, "N2: a method with a parameter is not run"},
		{"lost", "", "", eval.ErrNotRunnable, "N2: a broken method is never run, so its slice reports nothing"},
	} {
		v, code, err := b.ev.Method(ctx, fns[c.name], one)
		got := ""
		if v != nil {
			got = v.CanonText()
		}
		if got != c.want || code != c.code || !errors.Is(err, c.err) || (err == nil) != (c.err == nil) {
			t.Errorf("%s (%s): %q %q %v, want %q %q %v", c.name, c.rule, got, code, err, c.want, c.code, c.err)
		}
	}
	if !slices.Equal(b.ev.Charged(), before) {
		t.Errorf("EVALUATION.md §12.2: a free run charged a counter: %v, was %v", b.ev.Charged(), before)
	}
	for _, f := range b.bags["a"].Findings() {
		if f.Code == diag.E4401.Def().Code {
			t.Errorf("EVALUATION.md §12.2: a free run spent the budget: %s", b.findings(t))
		}
	}
	if b.findings(t) != reported || b.ev.Err() != nil {
		t.Errorf("API.md N2: a run's findings stay apart: %s, was %s %v", b.findings(t), reported, b.ev.Err())
	}
	roomy := runBuild(t, p, eval.Options{})
	self := roomy.values[eval.Root{Pkg: "a", Name: "ps"}].(*value.Table).Entries[0]
	spin := methodObjects(roomy)["spin"]
	if v, code, err := roomy.ev.Method(ctx, spin, self); err != nil || code != "" || v.CanonText() != "100000" {
		t.Errorf("§12.2: spin within the default budget: %v %q %v", v, code, err)
	}
	if v, code, err := roomy.ev.Method(&cancelLater{Context: ctx}, spin, self); v != nil || code != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("N2: a run cancelled mid-run returns the context's error: %v %q %v", v, code, err)
	}
	if v, code, err := roomy.ev.Method(ctx, spin, self); err != nil || v.CanonText() != "100000" {
		t.Errorf("N2: a cancelled run leaves the next one whole: %v %q %v", v, code, err)
	}
	unfilled := &value.Record{T: self.T, Fields: []value.Value{nil, self.Fields[1]}} // n left out, no default filled
	if v, code, err := roomy.ev.Method(ctx, methodObjects(roomy)["twice"], unfilled); v != nil || code != "" ||
		!errors.Is(err, eval.ErrMethodInternal) || roomy.ev.Err() == nil {
		t.Errorf("X2: a state the checker excludes is an internal error: %v %q %v, Err %v", v, code, err, roomy.ev.Err())
	}
}
