package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// besideLiteral is a package whose maps are keyed by a ref beside a literal of an entry's text, a name among their values.
const besideLiteral = `/// Waves.
package d

/// A wave.
record Wave {
  /// Its size.
  n: Int = 0
}

/// The waves.
let waves: table Wave = {
  one { n: 1 }
  two { n: 2 }
  all { n: 3 }
}

/// A size.
const SIZE = 7

/// By wave.
let m: {(ref waves | "all"): Int} = { all: 1, two: SIZE }

/// By wave, one a line.
let long: {(ref waves | "all"): Int} = {
  // The first.
  two: 2
  all: 1
}
`

// CLI.md 3.15, API.md E22, E25; DECISIONS 790: where a string names the literal, the undo canon edit prints gives the key as
// `keySource`, whole, written or not, and given back to canon edit it restores the file.
func TestEditUndoKeyBesideLiteral(t *testing.T) {
	for _, c := range []struct{ name, op, undo string }{
		{"rename", `{"op":"rename","path":"d:m[all]","key":"one"}`, `[{"op":"rename","path":"d:m[one]","keySource":"all"}]`},
		{"rename to the literal", `{"op":"rename","path":"d:m[all]","key":"all"}`, `[{"op":"rename","path":"d:m[\"all\"]","keySource":"all"}]`},
		{"remove", `{"op":"remove","path":"d:m[all]"}`, `[{"op":"addEntry","path":"d:m","keySource":"all","source":"1"},{"op":"move","path":"d:m[all]","index":0}]`},
		{"remove the last", `{"op":"remove","path":"d:long[all]"}`, `[{"op":"addEntry","path":"d:long","keySource":"all","source":"1"}]`},
	} {
		dir := t.TempDir()
		for name, text := range map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n}\n", "d/d.canon": besideLiteral} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		before := snapshot(t, dir)
		for _, dry := range []string{`"dryRun":true,`, ""} {
			code, out, errs := editRun(t, dir, nil, "{"+dry+`"ops":[`+c.op+"]}")
			if code != 0 || errs != "" {
				t.Errorf("%s, %s: exit %d, %s%s, the file changed: %v", c.name, dry, code, out, errs, !equalFiles(before, snapshot(t, dir)))
				continue
			}
			o := parseEdit(t, out)
			if o.Edit.Applied != (dry == "") || o.Edit.Applied == equalFiles(before, snapshot(t, dir)) || !strings.Contains(string(o.Edit.Undo), c.undo) {
				t.Errorf("API.md E25, %s: %s, want the undo %s", c.name, out, c.undo)
			}
			if dry != "" {
				continue
			}
			if code, out, errs := editRun(t, dir, nil, string(o.Edit.Undo)); code != 0 || !equalFiles(before, snapshot(t, dir)) {
				t.Errorf("API.md E22, %s, its undo: exit %d, %s%s\nthe files are %v", c.name, code, out, errs, snapshot(t, dir))
			}
		}
	}
}
