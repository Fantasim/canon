package ir_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// wayOutFix replaces old by fix in a case's file, in every file when file is empty.
type wayOutFix struct{ file, old, fix string }

// DECISIONS 305, 442: the way out each of these E8005 findings names clears it: a distinct package option on the import's emit for a parameter or local escaped to an import's name (reachedImport; in E8005_42 the two imports also give their emits distinct options, as its first finding asks), a Canon rename of an entry whose id meets another's (derived).
func TestE8005WayOutsClear(t *testing.T) {
	const label = `package: "label_"`
	for _, c := range []struct {
		path  string
		fixes []wayOutFix
	}{
		{"testdata/findings/E8005_7.txtar", []wayOutFix{{"q/q.canon", label, `package: "rank"`}}},
		{"testdata/findings/E8005_42.txtar", []wayOutFix{{"q/q.canon", label, `package: "rank"`}, {"r/r.canon", label, `package: "size"`}}},
		{"testdata/findings/E8005_186.txtar", []wayOutFix{{"n/n.canon", `package: "name_"`, `package: "sizes"`}}},
		{"testdata/findings/E8005_187.txtar", []wayOutFix{{"", "delete_", "removed"}}},
	} {
		cases, err := golden.Load(c.path)
		if err != nil {
			t.Fatal(err)
		}
		files, applied := map[string]string{}, 0
		for _, f := range cases[0].Archive.Files {
			if f.Name != findingsFile {
				var n int
				files[f.Name], n = fixed(f.Name, string(f.Data), c.fixes)
				applied += n
			}
		}
		if applied < len(c.fixes) {
			t.Fatalf("%s: %d of %d fixes applied", c.path, applied, len(c.fixes))
		}
		w, _ := definesWorld(t, files)
		if code := diag.E8005.Def().Code; slices.Contains(worldCodes(w), code) {
			t.Errorf("%s with its way out: still %s:\n%s", c.path, code, w.findings(t))
		}
	}
}

// fixed is data of file name with each fix of fixes for it applied, and how many of them met their old text.
func fixed(name, data string, fixes []wayOutFix) (string, int) {
	n := 0
	for _, f := range fixes {
		if (f.file == "" || f.file == name) && strings.Contains(data, f.old) {
			data = strings.ReplaceAll(data, f.old, f.fix)
			n++
		}
	}
	return data, n
}
