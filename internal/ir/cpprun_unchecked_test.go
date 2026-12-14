package ir_test

import (
	"strings"
	"testing"
)

const (
	cppRunUnchecked = "testdata/e2e/cpprun/unchecked_keys.txtar"
	// uncheckedData is the binary data file ud's bin emit writes, under the build's directory.
	uncheckedData = "ud/out/exchanges.cbin"
	// uncheckedEntry is the entry of ud.exchanges, b, whose every position holds the key a.
	uncheckedEntry = 1
)

// uncheckedCases are b with one position naming zz, and the site of its refusal: a union or an optional ref under a map value or at a second list level, and one at a field's top or one list level deep.
var uncheckedCases = []struct {
	edit cbinEdit
	site string
}{
	{cbinEdit{"mv.cbin", uncheckedEntry, "mv.k"}, "Exchange.mv{value}"},
	{cbinEdit{"mu.cbin", uncheckedEntry, "mu.k"}, "Exchange.mu{value}"},
	{cbinEdit{"mr.cbin", uncheckedEntry, "mr.k"}, "Exchange.mr{value}"},
	{cbinEdit{"ml.cbin", uncheckedEntry, "ml.k[0]"}, "Exchange.ml{value}[]"},
	{cbinEdit{"nl.cbin", uncheckedEntry, "nl[0][0]"}, "Exchange.nl[][]"},
	{cbinEdit{"nr.cbin", uncheckedEntry, "nr[0][0]"}, "Exchange.nr[][]"},
	{cbinEdit{"p.cbin", uncheckedEntry, "p"}, "Exchange.p"},
	{cbinEdit{"l.cbin", uncheckedEntry, "l[1]"}, "Exchange.l[]"},
	{cbinEdit{"lo.cbin", uncheckedEntry, "lo[1]"}, "Exchange.lo[]"},
	{cbinEdit{"lr.cbin", uncheckedEntry, "lr[0]"}, "Exchange.lr[]"},
}

// TestCppUncheckedKeysRun is CODEGEN.md §5.8, DECISIONS 312, 385, 387 and BINARY.md §6.3 compiled and run: a cpp data reader of a binwire-written file whose union or optional ref names no entry of its own table, at a field's top, one or two list levels deep or under a map value, is refused `noEntry` there, at every one of the ten positions, with binwire.Verdict's text: a file's own key column is always looked up (the JSON loader left six of them unchecked, ADR-0028 §6).
func TestCppUncheckedKeysRun(t *testing.T) {
	t.Parallel()
	cppRunCheck(t, cppRunUnchecked, func(dir string) []cppRunFile {
		p, v := cppRunValue(t, dir, "ud", "exchanges")
		files := []cppRunFile{{name: "data:../" + uncheckedData, want: "ok"}}
		for _, c := range uncheckedCases {
			file, refusal := cppRunRekeyed(t, p, v, c.edit)
			if !strings.Contains(refusal, ": "+c.site+": no entry zz; ") {
				t.Errorf("%s: binwire gives %q, want noEntry at %s", c.edit.name, refusal, c.site)
			}
			files = append(files, cppRunFile{name: c.edit.name, body: string(file), quiet: true}, cppRunFile{name: "data:" + c.edit.name, want: "error " + refusal})
		}
		return files
	})
}
