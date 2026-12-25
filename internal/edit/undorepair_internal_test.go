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
