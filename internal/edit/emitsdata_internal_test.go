package edit

import (
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// API.md E34, L5: a go, cpp or ts emit in mode embedded, data or types writes data, so a rename keeps
// the wire name under it; in baked mode, the default, it does not.
func TestEmitsDataByTargetAndMode(t *testing.T) {
	for _, target := range []string{"go", "cpp", "ts"} {
		for _, c := range []struct {
			mode string
			want bool
		}{{"embedded", true}, {"data", true}, {"types", true}, {"baked", false}} {
			mode, want := c.mode, c.want
			text := "package a\n\nemit " + target + " { out: \"out/a\", mode: " + mode + " }\n"
			if got := emitsData(parsedEmit(t, text)); got != want {
				t.Errorf("API.md E34: emit %s, mode %s: %v, want %v", target, mode, got, want)
			}
		}
	}
}

// parsedEmit is the emit declaration of text.
func parsedEmit(t *testing.T, text string) *syntax.EmitDecl {
	t.Helper()
	var set source.FileSet
	src, err := set.Add("a/a.canon", "a/a.canon", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range syntax.Parse(src, syntax.FileSource, diag.NewBag(&set, "")).Decls {
		if e, ok := d.(*syntax.EmitDecl); ok {
			return e
		}
	}
	t.Fatalf("no emit in %q", text)
	return nil
}
