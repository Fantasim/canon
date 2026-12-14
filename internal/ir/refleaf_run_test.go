package ir_test

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

const (
	nestedRefsCpp = "testdata/e2e/cpprun/nested_refs.txtar"
	nestedRefsOut = "nr/out"
	nestedRefsPkg = "nr"
	nestedRefsExt = ".json"
	nestedHolder  = "h"
)

// nestedRefsFiles are the data files of nested_refs.txtar's lets, each the file the bin emit writes.
var nestedRefsFiles = []string{"aa", "bs", "cs", "ss", "ts", "us", "ks", "ls", "ms", "byItem", "over", nestedHolder}

// nestedRefsLists are the lists the holder refs, each with the wire text of its keys (Tone.second is "z2").
var nestedRefsLists = binwire.Held{
	"nr.cs": {"first": true, "third": true, "z2": true}, "nr.us": {"p": true, "q": true},
	"nr.ms": {"alpha": true, "beta": true}, "nr.over": {"sword": true, "shield": true},
}

// nestedRefsIDs is lb's items, whose closed id the C++ reader of nr holds: a chain ending at it names a member, else `unknownValue` there (DECISIONS 689).
var nestedRefsIDs = binwire.Held{"lb.items": {"sword": true, "shield": true, "axe": true}}

// nestedRefsUnknown are the cases whose key no member of lb's items has: refused `unknownValue`, before any list is looked up.
var nestedRefsUnknown = []string{"foreign_union_name"}

// nestedRefsCase is the holder file with the key at edit's path replaced, and the site and the key the loader names, none for the build's own file.
type nestedRefsCase struct {
	edit      cbinRekey
	site, key string
}

// nestedRefsCases: the holder's refs to the end of each chain, named by the key that ends it: an enum's wire (Tone.fourth is "w4"), a String, a table's id, the id enum of another package's table (axe is an item over lacks, zz one no item is), and a union over each (BINARY.md §4.9, §4.10, CODEGEN.md §5.3, §5.8, §5.9, DECISIONS 387, 456). A file writes an enum as its ordinal: no file names a member by its Canon name.
var nestedRefsCases = []nestedRefsCase{
	{},
	{cbinRekey{cbinEdit{name: "enum_one", path: "e"}, "fourth"}, "Holder.e", "w4"},
	{cbinRekey{cbinEdit{name: "enum_many", path: "es[1]"}, "fourth"}, "Holder.es[]", "w4"},
	{cbinRekey{cbinEdit{name: "enum_key", path: "em<second>"}, "fourth"}, "Holder.em{key}", "w4"},
	{cbinRekey{cbinEdit{name: "string_one", path: "s"}, ""}, "Holder.s", "zz"},
	{cbinRekey{cbinEdit{name: "string_many", path: "ss[1]"}, ""}, "Holder.ss[]", "zz"},
	{cbinRekey{cbinEdit{name: "string_key", path: "sm<p>"}, ""}, "Holder.sm{key}", "zz"},
	{cbinRekey{cbinEdit{name: "table_one", path: "k"}, ""}, "Holder.k", "zz"},
	{cbinRekey{cbinEdit{name: "table_many", path: "ks[1]"}, ""}, "Holder.ks[]", "zz"},
	{cbinRekey{cbinEdit{name: "table_key", path: "km<alpha>"}, ""}, "Holder.km{key}", "zz"},
	{cbinRekey{cbinEdit{name: "union_one", path: "u"}, "fourth"}, "Holder.u", "w4"},
	{cbinRekey{cbinEdit{name: "union_many", path: "us[2]"}, "fourth"}, "Holder.us[]", "w4"},
	{cbinRekey{cbinEdit{name: "foreign_one", path: "f"}, "axe"}, "Holder.f", "axe"},
	{cbinRekey{cbinEdit{name: "foreign_many", path: "fs[1]"}, "axe"}, "Holder.fs[]", "axe"},
	{cbinRekey{cbinEdit{name: "foreign_key", path: "fm<sword>"}, "axe"}, "Holder.fm{key}", "axe"},
	{cbinRekey{cbinEdit{name: "foreign_union_one", path: "fu"}, "axe"}, "Holder.fu", "axe"},
	{cbinRekey{cbinEdit{name: "foreign_union_name", path: "fu"}, ""}, "Holder.fu", "zz"},
	{cbinRekey{cbinEdit{name: "foreign_union_many", path: "fus[1]"}, "axe"}, "Holder.fus[]", "axe"},
}

// TestCppNestedRefsRun is CODEGEN.md §5.8, §5.9, BINARY.md §6.3 and DECISIONS 456, 689 compiled and run: a data loader with @reload resolves a ref whose list is keyed by a ref, three deep, and refuses as it reads it a key the chain lacks (`noEntry`), named by the type that keys the chain's end, an enum's wire, a String or a table's id, at a field, a list element, a map key and a union; a key no member of the held id the chain ends at has is `unknownValue` first.
func TestCppNestedRefsRun(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, nestedRefsCpp)
	p, v := cppRunValue(t, dir, nestedRefsPkg, nestedHolder)
	var args []string
	var want strings.Builder
	for _, c := range nestedRefsCases {
		name := cmp.Or(c.edit.name, "good")
		var edits []cbinRekey
		if c.key != "" {
			edits = append(edits, c.edit)
		}
		file := cbinFile(t, p, v, edits...)
		nestedRefsWrite(t, dir, filepath.Join(dir, cppRunCases, name), file)
		verdict := nestedRefsVerdict(t, cbinRead{p, v, file, name + "/h" + cbinExt})
		words := ": no entry "
		if slices.Contains(nestedRefsUnknown, name) {
			words = ": unknown value "
		}
		if c.key != "" && !strings.Contains(verdict, ": "+c.site+words+c.key+"; ") {
			t.Errorf("%s: the reference gives %q, want %s naming %s", name, verdict, c.site, c.key)
		}
		args = append(args, name)
		want.WriteString(name + ": " + verdict + "\n")
	}
	for _, got := range cppRunOutputs(t, dir, args) {
		if got != want.String() {
			t.Errorf("got:\n%s\nwant:\n%s", got, want.String())
		}
	}
}

// nestedRefsVerdict is the reference's verdict on f: `unknownValue` where a key no member of lb's items has ends a chain (DECISIONS 689), else the loader's `noEntry` where the chain's lists lack the key (cbinNoEntry).
func nestedRefsVerdict(t *testing.T, f cbinRead) string {
	t.Helper()
	if r := cbinRefusal(t, f.p, f.v, f.file, nestedRefsIDs); r != nil {
		return "error " + r.Text(f.label)
	}
	return cbinNoEntry(t, f, nestedRefsLists)
}

// nestedRefsWrite writes the data files of the build in dir to out, the holder's being holder.
func nestedRefsWrite(t *testing.T, dir, out string, holder []byte) {
	t.Helper()
	if err := os.MkdirAll(out, e2eDirMode); err != nil {
		t.Fatal(err)
	}
	for _, f := range nestedRefsFiles {
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(nestedRefsOut), f+cbinExt))
		if err != nil {
			t.Fatal(err)
		}
		if f == nestedHolder {
			body = holder
		}
		if err := os.WriteFile(filepath.Join(out, f+cbinExt), body, e2eFileMode); err != nil {
			t.Fatal(err)
		}
	}
}
