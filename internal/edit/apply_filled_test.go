package edit_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// countingHost counts the defaults an edit computes.
type countingHost struct {
	wire.Host
	defaults *int
}

func (h countingHost) Default(ctx context.Context, f *types.Field, in wire.Instance, via *value.Prov) (value.Value, bool) {
	*h.defaults++
	return h.Host.Default(ctx, f, in, via)
}

// wideFS is a record of n fields and one of n fields inside it, plan holding both beside a spread.
func wideFS(n int) mapFS {
	var b strings.Builder
	for _, name := range []string{"Inner", "Wide"} {
		b.WriteString("record " + name + " {\n")
		for i := range n {
			fmt.Fprintf(&b, "  f%d: Int = %d\n", i, i)
		}
		if name == "Wide" {
			b.WriteString("  g: Inner = {}\n  l: [Inner] = []\n")
		}
		b.WriteString("}\n\n")
	}
	return mapFS{
		"law/project.canon": file(projectCanon),
		"law/d/d.canon":     file("package d\n\n" + b.String() + "let from: Wide = { f0: 7, g: { f0: 7 } }\n\nlet plan: Wide = { ...from, f1: 7 }\n"),
	}
}

// API.md E6, W9: a record beside a spread computes each default an op leaves its fields to once, whatever their number, and so
// does each record in it.
func TestDefaultsBesideSpreadOnce(t *testing.T) {
	t.Parallel()
	const fields, left = 40, 2 // left is g and l
	for _, c := range []struct {
		name, value string
		most        int
	}{
		{"every field left out", "{}", fields + left},
		{"every field of an inner record", "{ g: { f1: 3 }, l: [{ f1: 3 }] }", 3*fields + left},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, defaults := open(t, wideFS(fields), nil, "", "d"), 0
			s.env.Host = func(a *build.Analysis) wire.Host { return countingHost{hostOf(a), &defaults} }
			if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops1(setAt("plan", src(c.value))), Draft: true}); err != nil {
				t.Fatal(err)
			}
			if defaults > c.most {
				t.Errorf("API.md E6: %d defaults computed for %d fields, want at most %d", defaults, fields, c.most)
			}
		})
	}
}
