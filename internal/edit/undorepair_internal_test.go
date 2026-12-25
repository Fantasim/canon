package edit

import (
	"context"
	"fmt"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/value"
)

// API.md W9, E22, E23: a record an Undo gives back field by field has each value a spread gave written, no operation letting
// a spread give it again; a field left to its default is Reset.
func TestRestoreFieldsOfSpread(t *testing.T) {
	ctx := context.Background()
	state := func(one, two string) (*build.Project, *Snapshot) {
		text := "package d\n\n/// P.\nrecord Part {\n  /// A.\n  a: Int = 0\n  /// B.\n  b: Int = a\n  /// C.\n  c: Int = 1\n}\n\n/// From.\nlet from: Part = {}\n\n" +
			"/// One.\nlet one: Part = " + one + "\n\n/// Two.\nlet two: Part = " + two + "\n"
		p, err := build.Open(rowsFS{"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.2\"\n}\n")}, "law/d/d.canon": {Data: []byte(text)}}, "/law", build.Options{})
		if err != nil {
			t.Fatal(err)
		}
		an, err := p.Analyze(ctx, []string{"d"})
		if err != nil {
			t.Fatal(err)
		}
		return p, NewSnapshot(an)
	}
	p, base := state("{ ...from, a: 5 }", "{ a: 5 }")
	_, last := state("{ a: 5, c: 3 }", "{ a: 5, b: 2, c: 3 }")
	a, err := newPlanner(ctx, Env{Project: p, Host: build.EditHost}, base)
	if err != nil {
		t.Fatal(err)
	}
	c := &undoCheck{a: a, last: last}
	for _, want := range []struct{ path, ops string }{
		{"d:one", "[{0 d:one.b 0 <nil> 0  } {0 d:one.c 1 <nil> 0  }]"},
		{"d:two", "[{1 d:two.b <nil> <nil> 0  } {1 d:two.c <nil> <nil> 0  }]"},
	} {
		res, err := base.openText(want.path)
		if err != nil {
			t.Fatal(err)
		}
		at, _ := Parse(want.path)
		rec, _ := res.Target.(*value.Record)
		if got := fmt.Sprint(c.restoreFields(res, at, rec)); got != want.ops {
			t.Errorf("API.md E22, %s: %s, want %s", want.path, got, want.ops)
		}
	}
}

// DECISIONS 793, API.md E22, E23: a record an Undo gives back field by field, under a layer whose line changes what a default of a
// field's value reads, has that value's field written; the lines are read in the base, whose value it is.
func TestRestoreFieldsUnderLayer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, base, last, path, want string }{
		{"its fields", `{ p: { a: 5, b: 5 }, q: { "x": { a: 5, b: 5 }, "y": { a: 5, b: 5 } } }`, `{ p: { a: 6 }, q: { "y": { a: 6 } } }`, "d:one",
			`[{0 d:one.p { a: 5, b: 5 } <nil> 0  } {0 d:one.q { "x": { a: 5, b: 5 }, "y": { a: 5, b: 5 } } <nil> 0  }]`},
		{"left out of a value a spread gave", "{ ...from }", "{ ...from, p: { a: 6 } }", "d:one.p", `[{0 d:one.p.a 5 <nil> 0  } {0 d:one.p.b 5 <nil> 0  }]`},
		{"left out of a value a name gave", "{ p: from.p, q: {} }", "{ p: { a: 6 }, q: {} }", "d:one.p", `[{0 d:one.p.a 5 <nil> 0  } {0 d:one.p.b 5 <nil> 0  }]`},
		{"left out of its own value", "{ p: { a: 5 }, q: {} }", "{ p: { a: 6 }, q: {} }", "d:one.p", `[{0 d:one.p.a 5 <nil> 0  } {1 d:one.p.b <nil> <nil> 0  }]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := restoredFields(t, c.base, c.last, c.path); got != c.want {
				t.Errorf("DECISIONS 793: %s, want %s", got, c.want)
			}
		})
	}
}

// restoredFields are the operations restoreFields gives for the record at path where d:one is base before the edit, last after it.
func restoredFields(t *testing.T, base, last, path string) string {
	t.Helper()
	ctx := context.Background()
	state := func(one string) (*build.Project, *Snapshot) {
		text := "package d\n\nrecord Part {\n  a: Int = 0\n  b: Int = a\n}\n\nrecord Whole {\n  p: Part\n  q: {String: Part}\n}\n\nconst last = \"y\"\n\nlet from: Whole = { p: { a: 5 }, q: {} }\n\nlet one: Whole = " + one + "\n"
		p, err := build.Open(rowsFS{"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.2\"\n}\n")}, "law/d/d.canon": {Data: []byte(text)},
			"law/d/dev.layer.canon": {Data: []byte("package d\nlayer dev\n\namend one { p.a: 9, q[last].a: 9 }\n")}}, "/law", build.Options{Layers: []string{"dev"}})
		if err != nil {
			t.Fatal(err)
		}
		an, err := p.Analyze(ctx, []string{"d"})
		if err != nil {
			t.Fatal(err)
		}
		return p, NewSnapshot(an)
	}
	p, before := state(base)
	_, after := state(last)
	a, err := newPlanner(ctx, Env{Project: p, Host: build.EditHost}, before)
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.base.openText(path)
	if err != nil {
		t.Fatal(err)
	}
	at, _ := Parse(path)
	rec, _ := res.Target.(*value.Record)
	a.snap = after
	return fmt.Sprint((&undoCheck{a: a, last: after}).restoreFields(res, at, rec))
}
