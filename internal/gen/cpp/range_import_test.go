package cppgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"

	"github.com/fantasim/canonlang/internal/ir"
)

// rangeImportOrders is demo.app's value in the value notation (binread_values_test.go) that every refinement of demo.base and demo.app accepts.
const rangeImportOrders = `[{"id": "o1", "color": "blue", "at": {"x": 3}, "trail": [{"x": 1}, {"x": 2}], "paint": {"$case": "solid", "tint": "green", "n": 1}, "alt": null, "shade": null, "$hue": {"red": 1, "green": 2, "blue": 3}},` +
	` {"id": "o2", "color": "red", "at": {"x": -1}, "trail": [], "paint": {"$case": "clear"}, "alt": {"x": 9}, "shade": {"$arm": "red", "v": "warm"}, "$hue": {"red": 4, "green": 5, "blue": 6}}]`

// rangeImportPair is importPair with refinements on the classes demo.app reads through its readers: a field, a case field, both dependent branches and a lookup cell.
func rangeImportPair() (base, app *ir.Package) {
	base, app = importPair()
	base.Types[1].(*ir.Record).Fields[0].Type = within(tInt32, bound(-1, 9))
	paint := base.Types[2].(*ir.Variant)
	paint.Cases[0].Fields = append(paint.Cases[0].Fields, field("n", "n", "", within(tInt32, bound(0, 2))))
	shade := base.Types[3].(*ir.Dependent)
	shade.Branches[0].Type = within(tString, bound(1, 4))
	shade.Branches[1].Type = within(tInt32, bound(0, 9))
	app.Types[1].(*ir.Record).Methods[0].Result = within(tInt, bound(1, 6))
	return base, app
}

// importCases are rangeImportOrders with from replaced by to, and the reader's line; "" wants binwire.Verdict's refusal.
var importCases = []struct{ name, from, to, want string }{
	{"ok", "", "", "ok 2"},
	{"field-hi", `"at": {"x": 3}`, `"at": {"x": 10}`, ""},
	{"field-lo", `"at": {"x": 3}`, `"at": {"x": -2}`, ""},
	{"field-in", `"at": {"x": 3}`, `"at": {"x": -1}`, "ok 2"},
	{"elem", `{"x": 2}`, `{"x": 12}`, ""},
	{"optional", `"alt": {"x": 9}`, `"alt": {"x": 99}`, ""},
	{"case-hi", `"n": 1`, `"n": 3`, ""},
	{"case-lo", `"n": 1`, `"n": -1`, ""},
	{"branch-str", `"v": "warm"`, `"v": "toolong"`, ""},
	{"cell-hi", `"red": 1`, `"red": 7`, ""},
	{"cell-lo", `"blue": 6`, `"blue": 0`, ""},
}

// CODEGEN.md §2.8, §5.15; BINARY.md §6.3: a binary reader refuses a value outside its refinement in a class of another package, a case, a dependent branch and a lookup cell it reads through its readers, with binwire.Verdict's text, on binwire's files.
func TestCppRangeForeignReadersRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	base, app := rangeImportPair()
	for _, p := range []*ir.Package{base, app} {
		out := filepath.Join(dir, filepath.FromSlash(cppEmit(p).Dir))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, out, generate(t, p))
	}
	copyFile(t, filepath.Join("testdata", "main", "range_import_main.cpp"), filepath.Join(dir, "main.cpp"), same)
	args, wants := []string{dir}, map[string]string{}
	for _, c := range importCases {
		text := strings.Replace(rangeImportOrders, c.from, c.to, 1)
		if c.from != "" && text == rangeImportOrders {
			t.Fatalf("%s: %q not in the orders", c.name, c.from)
		}
		file := bvFile(t, app, app.Values[0], text)
		writeBytes(t, filepath.Join(dir, c.name+binExt), file)
		args = append(args, c.name)
		wants[c.name] = c.want
		if c.want == "" {
			wants[c.name] = "error " + bvVerdict(t, app, app.Values[0], file, binwire.Reader{Label: c.name + binExt})
		}
	}
	sources := []string{"demo/base/out/base.gen.cpp", "demo/app/out/app.gen.cpp", "demo/app/out/app_conformance.gen.cpp", "main.cpp"}
	for _, out := range buildAndRun(t, dir, sources, args...) {
		got := driverSections(strings.ReplaceAll(out, dir+"/", ""))
		for _, c := range importCases {
			if got[c.name] != wants[c.name]+"\n" {
				t.Errorf("%s: got %q, want %q", c.name, got[c.name], wants[c.name])
			}
		}
	}
}
