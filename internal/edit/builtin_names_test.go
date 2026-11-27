package edit_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/eval"
)

// builtinRoots are the values of the builtin_name goldens that read the renamed entry.
var builtinRoots = []string{"top", "found", "first", "nodes", "us", "slots"}

// builtinKeys are the keys the builtin_name goldens rename `slots.a` to.
var builtinKeys = []string{"min", "Bool", "it", "id", "label", "self", "value"}

// oldKey is the word the renamed entry had.
var oldKey = regexp.MustCompile(`\ba\b`)

// rootTexts is the text of each of builtinRoots in the project the files of fsys hold.
func rootTexts(t *testing.T, s session) []string {
	t.Helper()
	var out []string
	for _, name := range builtinRoots {
		v, ok := s.a.Force(eval.Root{Pkg: "g", Name: name})
		if !ok {
			t.Fatalf("root %s is not settled", name)
		}
		out = append(out, name+" = "+v.CanonText())
	}
	return out
}

// API.md M7, DECISIONS 496 and 334: a rename to a name in scope keeps every value.
func TestRenameToNameInScopeKeepsValues(t *testing.T) {
	for _, key := range builtinKeys {
		t.Run(key, func(t *testing.T) {
			ar, err := txtar.ParseFile(filepath.Join("testdata", "edits", "builtin_name_"+key+".txtar"))
			if err != nil {
				t.Fatal(err)
			}
			gc := readCase(t, ar)
			before := rootTexts(t, open(t, gc.fsys, gc.layers, gc.editLayer, gc.pkgs...))
			plan := applyGolden(t, gc)
			after := rootTexts(t, open(t, written(gc.fsys, plan), gc.layers, gc.editLayer, gc.pkgs...))
			want := oldKey.ReplaceAllLiteralString(strings.Join(before, "\n"), key)
			if got := strings.Join(after, "\n"); got != want {
				t.Errorf("values after the rename:\n%s\nwant\n%s", got, want)
			}
		})
	}
}
