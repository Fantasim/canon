package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// brDataGoldens are the golden trees of data emits: those holding canon_runtime_bin.h, the runtime only a data emit writes (CODEGEN.md §2.3).
func brDataGoldens(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("testdata", "golden"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		dir := filepath.Join("testdata", "golden", e.Name())
		if _, err := os.Stat(filepath.Join(dir, "canon_runtime_bin.h")); err == nil {
			out = append(out, dir)
		}
	}
	if len(out) == 0 {
		t.Fatal("no data golden tree: a data emit writes no canon_runtime_bin.h")
	}
	return out
}

// brJSONMarks are what a data emit no longer holds: the JSON runtime, its loader and nlohmann, by name or in a comment (A7; CODEGEN.md §2.2, §7.1). The deleted to_json/from_json pair of an enum names no nlohmann type, only a template parameter, in every mode (§5.2); a data emit writes it without its T21 comment.
var brJSONMarks = []string{"canon_runtime_json.h", "ParseDataFile", "nlohmann", "canon::json::", "json_fwd.hpp"}

// A7 (ADR-0028 §6.13), CODEGEN.md §2.2, §2.3, §7.1: a data emit writes canon_runtime_bin.h and no canon_runtime_json.h, and none of its files includes nlohmann, names it or the JSON runtime, or calls ParseDataFile.
func TestDataModeNoJSON(t *testing.T) {
	for _, dir := range brDataGoldens(t) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			brNoJSON(t, dir, e.Name())
		}
	}
}

// brNoJSON checks the file name of data golden tree dir for brJSONMarks; the runtime header (CODEGEN.md §7.4) and the binary runtime are not the emit's own text.
func brNoJSON(t *testing.T, dir, name string) {
	t.Helper()
	switch name {
	case "canon_runtime_json.h":
		t.Errorf("%s: a data emit writes canon_runtime_json.h", dir)
		return
	case "canon_runtime_bin.h", "canon_runtime.h":
		return
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range brJSONMarks {
		if strings.Contains(string(b), m) {
			t.Errorf("%s/%s holds %q", dir, name, m)
		}
	}
}

// brHashes are what no reader may find repeated keys with: a hash of a key read from a file (BINARY.md §7).
var brHashes = []string{"std::unordered_set", "std::unordered_map", "std::hash"}

// BINARY.md §7 (ADR-0028 §6.8): no generated data reader and no binary runtime text holds an unordered container or a std::hash; repeats are found by sorting positions (KeysDistinct). A reader that hashed a key read from a file would fail it.
func TestBinReadNoHash(t *testing.T) {
	names, texts := []string{"canon_runtime_bin.h.txt"}, []string{cppruntime.Bin}
	for _, dir := range brDataGoldens(t) {
		for _, m := range brGenFiles(t, dir) {
			b, err := os.ReadFile(m)
			if err != nil {
				t.Fatal(err)
			}
			names, texts = append(names, m), append(texts, string(b))
		}
	}
	distinct := false
	for i, text := range texts {
		distinct = distinct || strings.Contains(text, "KeysDistinct(")
		for _, h := range brHashes {
			if strings.Contains(text, h) {
				t.Errorf("%s holds %s", names[i], h)
			}
		}
	}
	if !distinct {
		t.Error("no data golden judges repeated keys: the scan reaches no reader of a map, a nested table or a keyed list")
	}
}

// brGenFiles are the generated sources and headers of golden tree dir.
func brGenFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, name := range []string{"*.gen.cpp", "*.gen.h"} {
		matches, err := filepath.Glob(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, matches...)
	}
	return out
}

// brCutFields is the width of TestBinReadCut's record, past what one Read<T> of 1,000 lines holds.
const brCutFields = 300

// brWide is a data package holding a table of one record of brCutFields Int fields.
func brWide() *ir.Package {
	rec := &ir.Record{Pkg: "wide", Name: "Wide", Doc: "A wide record."}
	for i := range brCutFields {
		rec.Fields = append(rec.Fields, field(fmt.Sprintf("f%d", i), fmt.Sprintf("f%d", i), "A field.", tInt))
	}
	elem := ir.TypeRef{Kind: types.Record, Named: rec}
	v := &ir.Value{Name: "wides", Doc: "The wide rows.", Schema: "wide.Wide@0000abcd", Type: ir.TypeRef{Kind: types.Table, Elem: &elem}}
	return &ir.Package{
		Name: "wide", Dir: "wide", Types: []ir.Type{rec}, Values: []*ir.Value{v},
		Emits: []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "wide/out", Mode: ir.ModeData, Namespace: "wide"}},
	}
}

// CODEGEN.md §2.11, §7.6 (DECISIONS 435; ADR-0028 §6.6, §6.15): a 300-field record's Read<T> passes the 1,000-line budget and is cut into Read<T><N> parts, each at most 1,000 lines, that Read<T> calls in order; no function of the reader passes the budget.
func TestBinReadCut(t *testing.T) {
	files := generateAt(t, brWide(), ir.PartLines)
	src := sourceOf(t, files)
	for n := 1; n <= 2; n++ {
		if call := fmt.Sprintf("if (!ReadWide%d(c, st, out)) return false;", n); !strings.Contains(src, call) {
			t.Errorf("ReadWide does not call its part %d", n)
		}
	}
	for _, f := range bodies(t, files) {
		if f.Body > ir.PartLines {
			t.Errorf("%s: %d lines, past %d", f.Name, f.Body, ir.PartLines)
		}
	}
}
