package edit_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// keySourceSrc holds a map of each type a key may have.
const keySourceSrc = `package d

/// A mark.
record Mark {
  /// Its size.
  n: Int = 0
}

/// The marks.
let marks: table Mark = {
  one { n: 1 }
  all { n: 2 }
  if { n: 3 }
}

/// A colour.
enum Hue { red, blue }

/// The maps.
record Maps {
  /// By word.
  s: {String: Int} = {}
  /// By number.
  n: {Int: Int} = {}
  /// By colour.
  h: {Hue: Int} = {}
  /// By mark.
  r: {ref marks: Int} = {}
  /// By mark, or by a text.
  u: {(ref marks | "all"): Int} = {}
}

/// The maps.
let maps: Maps = {}
`

// API.md E25; DECISIONS 790: a key given as Source is read as a map literal's key is: a bare word or one between
// backticks, a string or an integer; anything else, and a word no key of the type has, is a *ValueError.
func TestKeyAsSource(t *testing.T) {
	t.Parallel()
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(keySourceSrc)}
	for _, c := range []struct{ field, key, want string }{
		{"s", `"a b"`, `"a b"`},
		{"s", `"one"`, `"one"`},
		{"n", "7", "7"},
		{"n", "-7", "-7"},
		{"h", "red", "red"},
		{"r", "one", "one"},
		{"r", `"one"`, `"one"`},
		{"r", "`if`", "if"},
		{"u", "all", "all"},
		{"u", `"all"`, `"all"`},
		{"u", "one", "one"},
		{"s", "one", ""},
		{"s", "7", ""},
		{"n", `"7"`, ""},
		{"n", "7.5", ""},
		{"h", "Hue.red", ""},
		{"h", "(red)", ""},
		{"h", "green", ""},
		{"r", "marks.one", ""},
		{"r", "(\"one\")", ""},
		{"u", "(all)", ""},
		{"u", "`all`", ""},
		{"u", "true", ""},
		{"u", "none", ""},
		{"u", "[all]", ""},
		{"u", "{ all }", ""},
		{"u", "5s", ""},
		{"u", "", ""},
		{"u", "one all", ""},
		{"s", `"a${1}"`, ""},
		{"s", `"a" + "b"`, ""},
	} {
		op := addKeyAt("maps."+c.field, edit.Source(c.key), edit.Int(5))
		if c.want == "" {
			s := open(t, fs, nil, "", "d")
			_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
			var ve *edit.ValueError
			if !errors.As(err, &ve) {
				t.Errorf("API.md E25, the key %s of maps.%s: %v, want a *ValueError", c.key, c.field, err)
			}
			continue
		}
		edited, ok := applied(t, c.key, fs, asJSON(t, c.key, []edit.Operation{op}))
		if !ok {
			continue
		}
		_, got, _ := strings.Cut(fileText(edited.fsys, "law/d/d.canon"), "let maps: Maps = ")
		if want := "{ " + c.field + ": { " + c.want + ": 5 } }\n"; got != want {
			t.Errorf("API.md E25, the key %s of maps.%s: %swant %s", c.key, c.field, got, want)
		}
	}
}
