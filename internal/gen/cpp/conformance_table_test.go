package cppgen_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	// scaleVectors is past the ~56,600 rows where v0.3's std::string_view table stopped clang (DECISIONS 543).
	scaleVectors = 60_000
	// scaleMain runs demo.scale's conformance vectors.
	scaleMain = `#include "scale.gen.h"
#include <cstdio>
int main() {
    std::printf("failures: %d\n", demo::scale::conformance::RunScaleConformance());
    return 0;
}
`
)

// scalePackage is demo.scale: one translated fn echoing its String, with scaleVectors distinct
// test calls, each row holding a String input, an expected String and the expected code.
func scalePackage() *ir.Package {
	fn := fnSpec{name: "echo", params: params(tString, "s"), result: tString, body: param(0, tString)}
	for i := range scaleVectors {
		s := "v" + strconv.Itoa(i)
		fn.vectors = append(fn.vectors, vals(str(s), str(s)))
	}
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/scale/out", Mode: ir.ModeData, Namespace: "demo::scale"}
	return &ir.Package{Name: "demo.scale", Dir: "demo/scale", Fns: []*ir.ExportFn{fn.build()}, Emits: []*ir.Emit{emit}}
}

// DECISIONS 543 (D-CPPCONFTABLE): a conformance table of 60,000 vectors compiles under clang++,
// whose constant evaluation measured every std::string_view member, and passes.
func TestConformanceTableScales(t *testing.T) {
	t.Parallel()
	compilers, _ := cxx.Toolchain(t)
	if !slices.ContainsFunc(compilers, func(cc string) bool { return strings.Contains(filepath.Base(cc), "clang") }) {
		if config.RequireCxx() {
			t.Fatal("no clang++ on PATH: DECISIONS 543's table is proved under clang++")
		}
		t.Skip("no clang++ on PATH")
	}
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, scalePackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(scaleMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range buildAndRun(t, dir, []string{"scale.gen.cpp", "scale_conformance.gen.cpp", "main.cpp"}) {
		if out != "failures: 0\n" {
			t.Errorf("driver output:\n%s", out)
		}
	}
}

// namesMain runs demo.names' conformance vectors.
const namesMain = `#include "names.gen.h"
#include <cstdio>
int main() {
    std::printf("failures: %d\n", demo::names::conformance::RunNamesConformance());
    return 0;
}
`

// namesPackage is demo.names: inputs named as a String's, an optional's and the result's parts
// would be if the table split them into members of their own (sLen, xOk, wantLen), and size_t.
func namesPackage() *ir.Package {
	s, sLen := param(0, tString), param(1, tInt)
	pad := fnSpec{
		name: "pad", params: []*ir.Param{{Name: "s", Type: tString}, {Name: "sLen", Type: tInt}}, result: tString,
		body:    &ir.Template{T: tString, Parts: []ir.TemplatePart{{X: s}, {Text: ":", X: sLen}}},
		vectors: [][]value.Value{vals(str("a"), num(1), str("a:1")), vals(str("b\x00c"), num(2), str("b\x00c:2"))},
	}.build()
	cut := fnSpec{
		name: "cut", params: []*ir.Param{{Name: "size_t", Type: tInt}, {Name: "s", Type: tString}}, result: tString,
		body:    &ir.Template{T: tString, Parts: []ir.TemplatePart{{X: param(1, tString)}, {Text: ":", X: param(0, tInt)}}},
		vectors: [][]value.Value{vals(num(4), str("d"), str("d:4"))},
	}.build()
	label := fnSpec{
		name: "label", params: params(tInt, "wantLen"), result: tString,
		body:    &ir.Template{T: tString, Parts: []ir.TemplatePart{{X: param(0, tInt)}}},
		vectors: [][]value.Value{vals(num(3), str("3"))},
	}.build()
	box := &ir.Record{Pkg: "demo.names", Name: "Box", Fields: []*ir.Field{field("x", "x", "", tInt)}}
	box.Fields[0].Optional = true
	none := &value.None{}
	box.Methods = []*ir.ExportFn{{
		Name: "xOr", File: "box.canon", Kind: ir.FnTranslated, Result: tInt, Params: []*ir.Param{{Name: "xOk", Type: tInt}},
		Reads: []*ir.Read{{Name: "x", Path: []string{"x"}, Type: tInt, Optional: true}},
		Body:  &ir.Coalesce{T: tInt, X: &ir.ReadRef{T: tInt, Index: 0}, Y: param(0, tInt)},
		Vectors: []*ir.Vector{
			vec([]value.Value{none}, []value.Value{num(7)}, num(7), ""),
			vec([]value.Value{num(5)}, []value.Value{num(7)}, num(5), ""),
		},
	}}
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/names/out", Mode: ir.ModeTypes, Namespace: "demo::names"}
	return &ir.Package{Name: "demo.names", Dir: "demo/names", Types: []ir.Type{box}, Fns: []*ir.ExportFn{pad, cut, label}, Emits: []*ir.Emit{emit}}
}

// DECISIONS 543 (D-CPPCONFTABLE): the table adds no member name, so inputs named sLen, xOk, wantLen and size_t beside s, x and a String result still generate, compile and pass.
func TestConformanceTableAddsNoNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, namesPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(namesMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range buildAndRun(t, dir, []string{"names.gen.cpp", "names_conformance.gen.cpp", "main.cpp"}) {
		if out != "failures: 0\n" {
			t.Errorf("driver output:\n%s", out)
		}
	}
}

// hiddenPackage is demo.hidden: a translated method reading an optional of enum Mood, whose C++
// name cpp is spelled like a nested member of the table or the loop's variable.
func hiddenPackage(cpp string) *ir.Package {
	mood := &ir.Enum{Pkg: "demo.hidden", Name: "Mood", Cpp: ir.NameOptions{Name: cpp}, Members: []*ir.EnumMember{
		{Name: "calm", Wire: "calm", Index: 0}, {Name: "angry", Wire: "angry", Index: 1},
	}}
	tMood := ir.TypeRef{Kind: types.Enum, Named: mood}
	calm, angry := &value.Member{Index: 0}, &value.Member{Index: 1}
	box := &ir.Record{Pkg: "demo.hidden", Name: "Box", Fields: []*ir.Field{field("mood", "mood", "", tMood)}}
	box.Fields[0].Optional = true
	read := &ir.Coalesce{T: tMood, X: &ir.ReadRef{T: tMood, Index: 0}, Y: lit(tMood, calm)}
	box.Methods = []*ir.ExportFn{{
		Name: "angry", File: "box.canon", Kind: ir.FnTranslated, Result: tBool,
		Reads: []*ir.Read{{Name: "mood", Path: []string{"mood"}, Type: tMood, Optional: true}},
		Body:  bin(ir.OpEq, tBool, read, lit(tMood, angry)),
		Vectors: []*ir.Vector{
			vec([]value.Value{&value.None{}}, nil, boolean(false), ""),
			vec([]value.Value{calm}, nil, boolean(false), ""),
			vec([]value.Value{angry}, nil, boolean(true), ""),
		},
	}}
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/hidden/out", Mode: ir.ModeTypes, Namespace: "demo::hidden"}
	return &ir.Package{Name: "demo.hidden", Dir: "demo/hidden", Types: []ir.Type{mood, box}, Emits: []*ir.Emit{emit}}
}

// hiddenMain runs demo.hidden's conformance vectors.
const hiddenMain = `#include "hidden.gen.h"
#include <cstdio>
int main() {
    std::printf("failures: %d\n", demo::hidden::conformance::RunHiddenConformance());
    return 0;
}
`

// DECISIONS 543 (D-CPPCONFTABLE): an optional's value type is written from the global namespace, so an enum named ok or v by @cpp(name:) is hidden by no nested member or loop variable.
func TestConformanceTableQualifiesOptionalTypes(t *testing.T) {
	t.Parallel()
	for _, cpp := range []string{"ok", "v"} {
		t.Run(cpp, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFiles(t, dir, generate(t, hiddenPackage(cpp)))
			if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(hiddenMain), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, out := range buildAndRun(t, dir, []string{"hidden.gen.cpp", "hidden_conformance.gen.cpp", "main.cpp"}) {
				if out != "failures: 0\n" {
					t.Errorf("driver output:\n%s", out)
				}
			}
		})
	}
}

// DECISIONS 543: a vector without a value for a non-optional input is malformed IR, not a zero.
func TestConformanceInputWithoutValueIsMalformed(t *testing.T) {
	fn := fnSpec{name: "echo", params: params(tString, "s"), result: tString, body: param(0, tString)}.build()
	fn.Vectors = []*ir.Vector{vec(nil, []value.Value{nil}, str(""), "")}
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/nil/out", Mode: ir.ModeTypes, Namespace: "demo::nil"}
	p := &ir.Package{Name: "demo.nil", Dir: "demo/nil", Fns: []*ir.ExportFn{fn}, Emits: []*ir.Emit{emit}}
	if _, err := cppgen.Generate(p, emit); !errors.Is(err, cppgen.ErrMalformed) {
		t.Errorf("Generate: %v, want ErrMalformed", err)
	}
}

// CONFORMANCE.md §7.2, DECISIONS 543: no vector struct member or table initializer names the standard library but std::size_t.
func TestConformanceTableHoldsFreeConstants(t *testing.T) {
	for _, fx := range fixtures {
		files := generate(t, fx.build())
		for _, f := range files {
			if strings.HasSuffix(f.Path, "_conformance.gen.cpp") {
				checkFreeConstants(t, fx.name+"/"+f.Path, string(f.Content))
			}
		}
	}
}

// checkFreeConstants fails on a line of a vector struct or table naming the standard library.
func checkFreeConstants(t *testing.T, name, text string) {
	t.Helper()
	inside := false
	for i, l := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(l, "struct ") && strings.HasSuffix(l, "Vector {"),
			strings.HasPrefix(l, "constexpr ") && strings.HasSuffix(l, "[] = {"):
			inside = true
		case l == "};":
			inside = false
		case inside && strings.Contains(strings.ReplaceAll(l, "std::size_t", ""), "std::"): // std::size_t is a free constant's type
			t.Errorf("%s:%d: %s", name, i+1, l)
		}
	}
}

// CONFORMANCE.md §7.2, DECISIONS 543: a failure prints the absent optional, the expected String and code from their members.
func TestConformanceReportsTextFailures(t *testing.T) {
	t.Parallel()
	p := constructs()
	noteOr, bonusOr := shopMethod(t, p, "noteOr"), shopMethod(t, p, "bonusOr")
	noteOr.Vectors[0].Want = str("y")
	bonusOr.Vectors[1].Code = codeOverflow
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, p))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(shopConformanceMain), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "demo.shop: Item.bonusOr(bonus=5, d=7) = 5 [], canon says 0 [" + string(codeOverflow) + "]\n" +
		"demo.shop: Item.noteOr(note=none, s=x) = x [], canon says y []\n"
	compilers, include := cxx.Toolchain(t)
	for _, cc := range compilers {
		stdout, stderr := compileAndRun(t, cc, include, dir, "shop.gen.cpp", "shop_conformance.gen.cpp", "main.cpp")
		if stdout != "failures: 2\n" || stderr != want {
			t.Errorf("%s: stdout %q, stderr\n%s\nwant\n%s", cc, stdout, stderr, want)
		}
	}
}

// shopConformanceMain runs demo.shop's conformance vectors alone.
const shopConformanceMain = `#include "shop.gen.h"
#include <cstdio>
int main() {
    std::printf("failures: %d\n", demo::shop::conformance::RunShopConformance());
    return 0;
}
`

// shopMethod is the method name of p's records.
func shopMethod(t *testing.T, p *ir.Package, name string) *ir.ExportFn {
	t.Helper()
	for _, typ := range p.Types {
		rec, ok := typ.(*ir.Record)
		if !ok {
			continue
		}
		if i := slices.IndexFunc(rec.Methods, func(m *ir.ExportFn) bool { return m.Name == name }); i >= 0 {
			return rec.Methods[i]
		}
	}
	t.Fatalf("no method %s", name)
	return nil
}

// compileAndRun builds sources of dir with cc and cxx.Flags and runs the binary: its stdout and stderr.
func compileAndRun(t *testing.T, cc, include, dir string, sources ...string) (stdout, stderr string) {
	t.Helper()
	bin := filepath.Join(dir, exe(filepath.Base(cc)))
	args := append(append([]string(nil), cxx.Flags...), "-I", dir, "-I", include, "-o", bin)
	for _, s := range sources {
		args = append(args, filepath.Join(dir, s))
	}
	if out, err := compile(cc, args, dir); err != nil {
		t.Fatalf("%s: %v\n%s", cc, err, out)
	}
	var out, errs bytes.Buffer
	run := exec.Command(bin)
	run.Stdout, run.Stderr = &out, &errs
	if err := run.Run(); err != nil {
		t.Fatalf("%s: %v", cc, err)
	}
	return textOut(out.String()), textOut(errs.String())
}
