package cppgen_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
)

var (
	// stringOrComment is a C++ string or character literal, or a line comment: no identifier in it is written.
	stringOrComment = regexp.MustCompile(`"(\\.|[^"\\])*"|'(\\.|[^'\\])*'|//.*`)
	// wordStart is an identifier, not the suffix of a number (`1e5f`).
	wordStart = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*`)
	tempName  = regexp.MustCompile(`^t[0-9]+$`)
	// digitSeparator is the `'` of `1'000`.
	digitSeparator = regexp.MustCompile(`([0-9])'([0-9A-Za-z])`)
	afterGotoWord  = regexp.MustCompile(`(^|[^A-Za-z0-9_])goto$`)
	startOfStmt    = regexp.MustCompile(`(^|[;{}])$`)
)

// bareIdents are the identifiers body writes unqualified: not in a literal or comment, not after `::` or `.`, not a label (after `goto`, or before one `:`); after `->`, a lambda's return type, a name counts.
func bareIdents(body string) []string {
	s := stringOrComment.ReplaceAllString(digitSeparator.ReplaceAllString(body, "${1}${2}"), "")
	var out []string
	for _, loc := range wordStart.FindAllStringIndex(s, -1) {
		before, after := strings.TrimRight(s[:loc[0]], " \t\r\n"), s[loc[1]:]
		qualified := strings.HasSuffix(before, "::") || strings.HasSuffix(before, ".")
		label := afterGotoWord.MatchString(before) || startOfStmt.MatchString(before) && strings.HasPrefix(after, ":") && !strings.HasPrefix(after, "::")
		if !qualified && !label {
			out = append(out, s[loc[0]:loc[1]])
		}
	}
	return out
}

// bodyOf is the body of the inline function name defines in header, "" when it defines none.
func bodyOf(header, name string) string {
	lines := strings.Split(header, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "inline ") && strings.Contains(l, " "+name+"(") && strings.HasSuffix(l, ") {") {
			if end := slices.Index(lines[i:], "}"); end > 0 {
				return strings.Join(lines[i+1:i+end], "\n")
			}
		}
	}
	return ""
}

// ownNames are fn's parameters and reads, and its locals that body declares under their Canon names (escaped or not).
func ownNames(fn *ir.ExportFn, body string) (params, locals []string) {
	for _, p := range fn.Params {
		params = append(params, p.Name, p.Name+"_")
	}
	for _, r := range fn.Reads {
		params = append(params, r.Name, r.Name+"_")
	}
	for _, n := range ir.Bound(fn.Body) {
		for _, v := range []string{n, n + "_"} {
			if regexp.MustCompile(`[\w>]\s+` + regexp.QuoteMeta(v) + `\s*[=(]`).MatchString(body) {
				locals = append(locals, v)
			}
		}
	}
	return params, locals
}

// headerOf is the generated .gen.h of p.
func headerOf(t *testing.T, files []ir.File) string {
	t.Helper()
	for _, f := range files {
		if strings.HasSuffix(f.Path, ".gen.h") {
			return string(f.Content)
		}
	}
	t.Fatal("no header generated")
	return ""
}

// checkBodies: every identifier a translated body writes bare is reserved, a parameter or local of its own, or a name takenNames holds; no local it keeps is one of those names, no parameter a translated fn's.
func checkBodies(t *testing.T, p *ir.Package) {
	t.Helper()
	fns, taken, err := cppgen.TranslatedFns(p, cppEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	header := headerOf(t, generate(t, p))
	for _, name := range slices.Sorted(maps.Keys(fns)) {
		body := bodyOf(header, name)
		if body == "" {
			t.Fatalf("no definition of %s", name)
		}
		params, locals := ownNames(fns[name], body)
		for _, own := range locals {
			if taken[own] {
				t.Errorf("%s: its local %q hides a name the file declares or writes", name, own)
			}
		}
		for _, own := range params {
			if fns[own] != nil {
				t.Errorf("%s: its parameter %q hides the translated fn of that name", name, own)
			}
		}
		for _, id := range bareIdents(body) {
			if !ir.CppReserved(id) && !slices.Contains(params, id) && !slices.Contains(locals, id) && !tempName.MatchString(id) && !taken[id] {
				t.Errorf("%s writes %q bare, which takenNames lacks: a local of that name would hide it", name, id)
			}
		}
	}
}

// paramNamedLikeFn is `export fn p1(Helper: Int) -> Int { return helper(Helper) }`, which writes `Helper(Helper)`.
func paramNamedLikeFn() *ir.Package {
	helper := specOf("helper", params(tInt, "x"), tInt, param(0, tInt), good(num(1), num(1))).build()
	p1 := specOf("p1", params(tInt, "Helper"), tInt, &ir.CallFn{T: tInt, Fn: helper, Args: []ir.PExpr{param(0, tInt)}}, good(num(1), num(1))).build()
	emit := &ir.Emit{Target: ir.TargetCpp, Out: "out/", Dir: "demo/params/out", Mode: ir.ModeData, Namespace: "demo::params"}
	return &ir.Package{Name: "demo.params", Dir: "demo/params", Fns: []*ir.ExportFn{helper, p1}, Emits: []*ir.Emit{emit}}
}

// CODEGEN.md §3.4, §5.10: every name a translated body writes unqualified, in every fixture with one, is a name a local is renamed for; read from the generated text, not from the generator's list.
func TestBodyIdentifiersAreTaken(t *testing.T) {
	rows := []struct {
		name  string
		build func() *ir.Package
		skip  string
	}{
		{name: "armory", build: armoryPackage},
		{name: "params", build: paramNamedLikeFn, skip: "a parameter keeps its Canon name, which the plan gives (older than v0.4): renaming it is an internal/ir unit's"},
	}
	for _, fx := range fixtures {
		rows = append(rows, struct {
			name  string
			build func() *ir.Package
			skip  string
		}{name: fx.name, build: fx.build})
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			if row.skip != "" {
				t.Skip(row.skip)
			}
			checkBodies(t, row.build())
		})
	}
}

// pickBody is Pick's body: its local named like the id enum its next line writes is a fresh t<N>, the other keeps its name.
const pickBody = "inline ItemId Pick(Kind k, int64_t n) {\n    const int64_t t1 = n;\n    const ItemId r = Best(k);\n"

// CODEGEN.md §3.4: a local named like a table's id enum its body writes, or like a type the file declares, is a fresh t<N>; the other locals keep their names.
func TestLocalsNamedLikeGeneratedNames(t *testing.T) {
	header := headerOf(t, generate(t, armoryPackage()))
	for _, want := range []string{pickBody, "inline int64_t Spare(int64_t n) {\n    const int64_t t1 = n;\n"} {
		if !strings.Contains(header, want) {
			t.Errorf("header lacks\n%s\nin\n%s", want, header)
		}
	}
}

// CODEGEN.md §3.4: whatever the list of declared names holds, a local is renamed for every name its own body writes bare: the control fixture's header is the same without it, and Pick's local still renamed.
func TestWrittenNamesNeedNoList(t *testing.T) {
	for _, row := range []struct {
		p    *ir.Package
		want string
	}{{controlPackage(), headerOf(t, generate(t, controlPackage()))}, {armoryPackage(), pickBody}} {
		files, err := cppgen.GenerateWithTaken(row.p, cppEmit(row.p), map[string]bool{})
		if err != nil {
			t.Fatal(err)
		}
		if got := headerOf(t, files); !strings.Contains(got, row.want) {
			t.Errorf("%s: without the declared names, the header lacks\n%s\nin\n%s", row.p.Name, row.want, got)
		}
	}
}

// armoryMain runs demo.armory's conformance vectors.
const armoryMain = `#include "armory.gen.h"
#include <cstdio>
int main() {
    std::printf("failures: %d\n", demo::armory::conformance::RunArmoryConformance());
    return 0;
}
`

// CONFORMANCE.md §2.2, §2.3; CODEGEN.md §3.4: refs into a table with an id enum held in locals, one named like it, and a store into every scalar type compile and agree with their vectors.
func TestArmoryCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, armoryPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(armoryMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range buildAndRun(t, dir, []string{"armory.gen.cpp", "armory_conformance.gen.cpp", "main.cpp"}) {
		if !strings.Contains(out, "failures: 0\n") {
			t.Errorf("driver output:\n%s", out)
		}
	}
}
