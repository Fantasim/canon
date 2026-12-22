package cgen_test

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/memo"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

const (
	lookupsDir      = "testdata/lookups"
	lookupsExpected = "testdata/lookups/expected"
	lookupsOwner    = "lz"
	lookupsPkg      = "lk"
)

var lookupsIR memo.Memo[[]*ir.Package]

// lookupsPackages are testdata/lookups's packages: lz, the owner of the types lk names, and lk.
func lookupsPackages(t *testing.T) []*ir.Package {
	t.Helper()
	return lookupsIR.Get(t, "the lookups fixture's IR", func() []*ir.Package {
		return analyzed(t, lookupsDir, map[string]string{"out": t.TempDir()}, true)
	})
}

// lookupsOutputs are the files each package of testdata/lookups writes, by package, lk's under header; lz's under its
// own emit, whose type blocks lk's header names.
func lookupsOutputs(t *testing.T, header ir.CHeader) map[string][]ir.File {
	t.Helper()
	out := map[string][]ir.File{}
	for _, p := range lookupsPackages(t) {
		e := *cEmit(p)
		if p.Name == lookupsPkg {
			e.CHeader = header
		}
		out[p.Name] = generate(t, subject{p, &e})
	}
	return out
}

// fault is an integer lookup called with arguments its entry checks refuse: its arguments, and what the driver prints
// (the lower bound's cell, the first code, whether a text is kept, the signal count).
type fault struct {
	name, args, want string
}

// faultsOf are fn's fault probes, each integer past its range and sized type, then all at once (CS-26; CONFORMANCE.md §2.3).
func faultsOf(t *testing.T, p *ir.Package, fn *ir.ExportFn, m wire.Methods) []*fault {
	t.Helper()
	var ints []int
	for k, prm := range fn.Params {
		if prm.Type.Kind == types.Int {
			ints = append(ints, k)
		}
	}
	if len(ints) == 0 || fn.Table == nil || len(fn.Table.Cells) == 0 {
		return nil
	}
	last := make([]int, len(fn.Params))
	for k, dom := range fn.Domains {
		last[k] = len(dom) - 1
	}
	var out []*fault
	for _, k := range ints {
		dom := fn.Domains[k]
		lo, hi := dom[0].(*value.Int).V, dom[len(dom)-1].(*value.Int).V
		wlo, whi, _ := types.Basic{K: types.Int, Bits: fn.Params[k].Type.Bits, Signed: fn.Params[k].Type.Signed}.Limits()
		var probes []int64
		if lo > math.MinInt64 {
			probes = append(probes, lo-1)
		}
		if hi < math.MaxInt64 {
			probes = append(probes, hi+1)
		}
		if wlo > math.MinInt64 {
			probes = append(probes, wlo-1)
		}
		if whi < math.MaxInt64 {
			probes = append(probes, whi+1)
		}
		for _, x := range slices.Compact(probes) {
			code := diag.E3204.Def().Code
			if x < wlo || x > whi {
				code = diag.E3201.Def().Code
			}
			at := slices.Clone(last)
			at[k] = 0
			out = append(out, &fault{
				name: fmt.Sprintf("%s=%d", fn.Params[k].Name, x),
				args: faultArgs(fn, last, map[int]int64{k: x}),
				want: cellDump(t, p, fn, m, at) + " " + string(code) + " t 1;",
			})
		}
	}
	all, at := map[int]int64{}, slices.Clone(last)
	for _, k := range ints {
		all[k] = fn.Domains[k][len(fn.Domains[k])-1].(*value.Int).V + 1
		at[k] = 0
	}
	first := diag.E3204.Def().Code
	if wlo, whi, _ := (types.Basic{K: types.Int, Bits: fn.Params[ints[0]].Type.Bits, Signed: fn.Params[ints[0]].Type.Signed}).Limits(); all[ints[0]] < wlo || all[ints[0]] > whi {
		first = diag.E3201.Def().Code
	}
	return append(out, &fault{name: "all", args: faultArgs(fn, last, all), want: fmt.Sprintf("%s %s t %d;", cellDump(t, p, fn, m, at), first, len(ints))})
}

// faultArgs marks each parameter's domain position, or the integer an index of over names, for the driver to spell.
func faultArgs(fn *ir.ExportFn, at []int, over map[int]int64) string {
	var parts []string
	for k := range fn.Params {
		if x, ok := over[k]; ok {
			parts = append(parts, fmt.Sprintf("=%d", x))
			continue
		}
		parts = append(parts, fmt.Sprintf("#%d", at[k]))
	}
	return strings.Join(parts, ",")
}

// cellDump is DumpValue of fn's cell at the domain positions at, the first parameter slowest (CODEGEN.md §5.10).
func cellDump(t *testing.T, p *ir.Package, fn *ir.ExportFn, m wire.Methods, at []int) string {
	t.Helper()
	i := 0
	for k, dom := range fn.Domains {
		i = i*len(dom) + at[k]
	}
	dump := binwire.DumpValue(p, &fn.Result, fn.Table.Cells[i], m)
	if dump == "" {
		t.Fatalf("%s: no dump of cell %d", fn.Name, i)
	}
	return dump
}

// intParams reports a lookup taking canon_eval: an integer parameter (CS-26).
func intParams(fn *ir.ExportFn) bool {
	return slices.ContainsFunc(fn.Params, func(p *ir.Param) bool { return p.Type.Kind == types.Int })
}

// lookupArgs are a call's arguments at the domain positions combo: ev first when the lookup takes it (CS-26).
func (d *dumper) lookupArgs(fn *ir.ExportFn, combo []int, over map[int]int64) string {
	var args []string
	if intParams(fn) {
		args = append(args, "&ev")
	}
	for k, p := range fn.Params {
		if x, ok := over[k]; ok {
			args = append(args, cInt(x))
			continue
		}
		args = append(args, d.paramValue(p, combo[k], fn.Domains[k]))
	}
	return strings.Join(args, ", ")
}

// lookup prints a lookup's cells in domain order through the function, each as DumpValue prints a list's element; a
// structured result's through its container's accessors (CS-25; DECISIONS 747 (4)).
func (d *dumper) lookup(v dumpedValue) string {
	fn := v.fn
	var b strings.Builder
	b.WriteString("    {\n")
	if ir.FnResult(fn) != nil {
		fmt.Fprintf(&b, "    const %s *v = %s(); (void)v;\n", v.container, v.acquire)
	}
	if intParams(fn) {
		b.WriteString("    canon_eval ev = {NULL, NULL, 0};\n")
	}
	b.WriteString("    put(\"[\");\n")
	ctype, show := d.typed(&fn.Result, v.root)
	for _, combo := range combos(fn.Domains) {
		args := d.lookupArgs(fn, combo, nil)
		if fn.Result.Kind == types.Optional {
			x := d.fresh("o")
			fmt.Fprintf(&b, "    { %s %s; if (%s(%s, &%s)) { put(\"?\");\n%s    } else put(\"~\"); }\n", ctype, x, d.pl.FnName(fn), args, x, show(x))
		} else {
			b.WriteString(show(fmt.Sprintf("%s(%s)", d.pl.FnName(fn), args)))
		}
		b.WriteString("    put(\" \");\n")
	}
	b.WriteString("    put(\"]\");\n")
	if intParams(fn) {
		b.WriteString("    if (ev.signals != 0u || ev.code != NULL) put(\"!ev\");\n")
	}
	b.WriteString("    }\n")
	return b.String()
}

// cInt is an Int as C writes it, the smallest as an expression (CODEGEN.md §8a.4 CS-08).
func cInt(n int64) string {
	if n == math.MinInt64 {
		return fmt.Sprintf("(-INT64_C(%d) - 1)", int64(math.MaxInt64))
	}
	return fmt.Sprintf("INT64_C(%d)", n)
}

// faultArg parses one of faultArgs's marks.
var faultArg = regexp.MustCompile(`^([#=])(-?\d+)$`)

// faultCall prints a fault probe: the cell read, the first code, whether a text is kept, the signal count (CS-26).
func (d *dumper) faultCall(fn *ir.ExportFn, f *fault) string {
	combo, over := make([]int, len(fn.Params)), map[int]int64{}
	for k, a := range strings.Split(f.args, ",") {
		m := faultArg.FindStringSubmatch(a)
		var n int64
		_, _ = fmt.Sscan(m[2], &n)
		if m[1] == "=" {
			over[k] = n
		} else {
			combo[k] = int(n)
		}
	}
	_, show := d.typed(&fn.Result, "")
	return "    { canon_eval ev = {NULL, NULL, 0};\n" + show(fmt.Sprintf("%s(%s)", d.pl.FnName(fn), d.lookupArgs(fn, combo, over))) +
		"    put(\" \"); put(ev.code != NULL ? ev.code : \"-\"); put(ev.text != NULL ? \" t \" : \" - \"); put_i((long long)ev.signals); put(\";\"); }\n"
}

// lookupsRead compiles a driver dumping lk's constants, values and fns, generated under header, with lk's and lz's
// .gen.c, and compares its output with DumpValue's of the IR's cells, values and the evaluator's results.
func lookupsRead(t *testing.T, header ir.CHeader) {
	t.Helper()
	p := packageNamed(t, lookupsPackages(t), lookupsPkg)
	e := *cEmit(p)
	e.CHeader = header
	outputs := lookupsOutputs(t, header)
	values, want := dumped(t, p, &e)
	src := newDumper(p, &e, layoutOf(t, p)).source(lookupsPkg+"/"+lookupsPkg+".gen.h", values)
	dir := writeTree(t, outputs, map[string]string{"dump.c": src})
	for _, row := range hostedC99(t) {
		if got := run(t, dir, row, "dump.c", lookupsPkg+"/"+lookupsPkg+".gen.c", lookupsOwner+"/"+lookupsOwner+".gen.c"); got != want {
			t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, want)
		}
	}
}

// CODEGEN.md §8a.11 CT-05, §8a.7 CS-24-CS-26, §8a.4 CS-08, §8a.5 CS-11, DECISIONS 747 (4), 756 (3): every lookup cell, precomputed result, constant and finite method of testdata/lookups read in C is the IR's, and integer faults give the first code, the signal count and the lower bound's cell, in both header modes.
func TestCLookups(t *testing.T) {
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		t.Run(headerNames[header], func(t *testing.T) { lookupsRead(t, header) })
	}
}

// CODEGEN.md §8a.10, §2.7, §8a.7: testdata/lookups's outputs equal their goldens, written by -update.
func TestLookupsGolden(t *testing.T) {
	outputs := lookupsOutputs(t, ir.CHeaderInline)
	for _, name := range []string{lookupsOwner, lookupsPkg} {
		dir := filepath.Join(lookupsExpected, name)
		if *update {
			rewrite(t, dir, outputs[name])
			continue
		}
		for _, f := range outputs[name] {
			golden, err := os.ReadFile(filepath.Join(dir, f.Path))
			if err != nil {
				t.Fatalf("%v (run with -update)", err)
			}
			if string(f.Content) != string(golden) {
				t.Errorf("%s/%s differs from its golden (run with -update and read the diff)", name, f.Path)
			}
		}
	}
}

// CODEGEN.md §8a.11 CT-07, §8a.8 CS-30: lk's and lz's headers, lookups included, compile as C++ in both header modes.
func TestLookupsCompileCxx(t *testing.T) {
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		outputs := lookupsOutputs(t, header)
		uses := map[string]string{}
		for _, name := range []string{lookupsOwner, lookupsPkg} {
			uses[name+"_use.cpp"] = driver(t, "header_use.cpp", name+"/"+name+".gen.h")
		}
		dir := writeTree(t, outputs, uses)
		for _, row := range cc.CXXRows(t) {
			for _, use := range slices.Sorted(maps.Keys(uses)) {
				cc.Object(t, dir, row, use)
			}
		}
	}
}

// The stamp objects lz's type blocks declare, which lk's accessors without a container read (CS-04 rule 4).
var (
	lzToneStamp     = regexp.MustCompile(`lz_d_Tone_L[0-9a-f]{16}`)
	lzMonsterStamp  = regexp.MustCompile(`lz_d_MonsterId_L[0-9a-f]{16}`)
	lzElementStamp  = regexp.MustCompile(`lz_d_Element_L[0-9a-f]{16}`)
	lzBadgeStamp    = regexp.MustCompile(`lz_d_BadgeId_L[0-9a-f]{16}`)
	lookupsConsumer = `#include "lk/lk.gen.h"
int main(void) {
    int s = 0;
    s += (int)lk_Hunt(lz_Tone_green);
    s += (int)lk_Favourite();
    s += (int)lk_TONES_At(0u);
    s += (int)lk_Heat(lz_Element_WIND);
    s += (int)lk_Medal();
    return s == 0;
}
`
)

// CODEGEN.md §8a.3 CS-04 rule 4, §8a.7 CS-24, CS-25, §8a.4 CS-08: a -O2 consumer of lk's container-less accessors of lz's types references their stamp objects.
func TestLookupStampReads(t *testing.T) {
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		t.Run(headerNames[header], func(t *testing.T) {
			outputs := lookupsOutputs(t, header)
			h := fileOf(t, outputs[lookupsOwner], ".gen.h")
			dir := writeTree(t, outputs, map[string]string{"consumer.c": lookupsConsumer})
			for _, row := range hostedC99(t) {
				undefined := cc.UndefinedSymbols(t, cc.Object(t, dir, row, "consumer.c", "-O2"))
				for _, re := range []*regexp.Regexp{lzToneStamp, lzMonsterStamp, lzElementStamp, lzBadgeStamp} {
					if want := re.FindString(h); want == "" || !slices.Contains(undefined, want) {
						t.Errorf("%s: the -O2 consumer does not reference %q: %v", row.Name, want, undefined)
					}
				}
			}
		})
	}
}

// trapProbes are calls CS-25 and CS-26 trap on: a @codes enum argument no member holds, a ref no entry holds, an integer
// lookup's failed check with a NULL canon_eval.
var trapProbes = map[string]string{
	"code":  "(void)lk_Grade(lk_Rarity_common, (lk_Flag)3);",
	"enum":  "(void)lk_Grade((lk_Rarity)7, lk_Flag_sharp);",
	"ref":   "(void)lk_CostOf((lk_ItemId)9);",
	"null":  "(void)lk_Square(NULL, INT64_C(9));",
	"lzcod": "(void)lk_Heat((lz_Element)3);",
}

// CODEGEN.md §8a.9, §8a.7 CS-25, CS-26: a lookup traps on a non-member argument and on a failed check with a NULL canon_eval; a passing one reads nothing through it.
func TestLookupTraps(t *testing.T) {
	outputs := lookupsOutputs(t, ir.CHeaderInline)
	sources := map[string]string{"pass.c": "#include \"lk/lk.gen.h\"\nint main(void) { return lk_Square(NULL, INT64_C(2)) == 4 ? 0 : 1; }\n"}
	for _, name := range slices.Sorted(maps.Keys(trapProbes)) {
		sources[name+".c"] = fmt.Sprintf("#include \"lk/lk.gen.h\"\nint main(void) {\n    %s\n    return 0;\n}\n", trapProbes[name])
	}
	dir := writeTree(t, outputs, sources)
	row := hostedC99(t)[0]
	lib := []string{cc.Object(t, dir, row, lookupsPkg+"/"+lookupsPkg+".gen.c", "-O2"), cc.Object(t, dir, row, lookupsOwner+"/"+lookupsOwner+".gen.c", "-O2")}
	build := func(name string) string {
		prog := filepath.Join(dir, name)
		if out, err := exec.Command(row.Compiler, append([]string{cc.Object(t, dir, row, name+".c", "-O2"), "-o", prog}, lib...)...).CombinedOutput(); err != nil {
			t.Fatalf("link %s: %v\n%s", name, err, out)
		}
		return prog
	}
	if err := exec.Command(build("pass")).Run(); err != nil {
		t.Errorf("an argument that passes with a NULL canon_eval: %v", err)
	}
	for _, name := range slices.Sorted(maps.Keys(trapProbes)) {
		err := exec.Command(build(name)).Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || !exit.Sys().(syscall.WaitStatus).Signaled() || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGABRT {
			t.Errorf("%s: %s ends %v, want SIGABRT", name, trapProbes[name], err)
		}
	}
}

// CODEGEN.md §8a.11 CT-09, §8a.8 CS-34, DECISIONS 728, 755 (2): lk's and lz's objects hold no data, relocation or allocation, and only CS-34's symbols and redeclared stamps.
func TestLookupsNoAlloc(t *testing.T) {
	for _, name := range []string{lookupsOwner, lookupsPkg} {
		for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
			t.Run(name+headerNames[header], func(t *testing.T) {
				p := packageNamed(t, lookupsPackages(t), name)
				e := *cEmit(p)
				e.CHeader = header
				outputs := lookupsOutputs(t, header)
				files, err := cgen.Generate(p, &e)
				if err != nil {
					t.Fatal(err)
				}
				outputs[name] = files
				values, want := dumped(t, p, &e)
				src := newDumper(p, &e, layoutOf(t, p)).source(name+"/"+name+".gen.h", values)
				dir := writeTree(t, outputs, map[string]string{"dump.c": src})
				var others []string
				if name != lookupsOwner {
					others = []string{lookupsOwner + "/" + lookupsOwner + ".gen.c"}
				}
				noAllocChecks(t, noAllocCase{p, outputs[name], dir, name + "/" + name + ".gen.c", others, want})
			})
		}
	}
}

// CODEGEN.md §8a.11 CT-16, DECISIONS 750 (1): lk's out-of-line accessors hold no loop and call only checked getters, static helpers and the trap.
func TestLookupsGetterObjects(t *testing.T) {
	outputs := lookupsOutputs(t, ir.CHeaderStable)
	getterObjectChecks(t, outputs[lookupsPkg], writeTree(t, outputs, nil), lookupsPkg+"/"+lookupsPkg+".gen.c")
}

// DECISIONS 759 (4), CODEGEN.md §8a.2.4 CL-14, CL-17: another package's @codes enum or coded table's id maps to its position through lk's own copy of its codes in a CL-17 form, never a chain of comparisons growing with the table.
func TestForeignCodeOrdinals(t *testing.T) {
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		files := lookupsOutputs(t, header)[lookupsPkg]
		text := fileOf(t, files, ".gen.h") + fileOf(t, files, ".gen.c")
		if m := codeChain.FindString(text); m != "" {
			t.Errorf("%s: a chain of comparisons %q", headerNames[header], m)
		}
		for _, re := range []*regexp.Regexp{tagOrdinal, elementOrdinal, badgeOrdinal} {
			if !re.MatchString(text) {
				t.Errorf("%s: no own code-to-position %s", headerNames[header], re)
			}
		}
	}
}

// A comparison chain over another package's members, and lk's own code-to-position of lz's codes (DECISIONS 759 (4)).
var (
	codeChain      = regexp.MustCompile(`== lz_\w+ \?`)
	tagOrdinal     = regexp.MustCompile(`lk_d_lz_d_TagIdOrdinalOfCode_L[0-9a-f]{16}\(\(uint16_t\)t\)`)
	elementOrdinal = regexp.MustCompile(`lk_d_lz_d_ElementOrdinalOfCode_L[0-9a-f]{16}\(\(uint8_t\)el\)`)
	badgeOrdinal   = regexp.MustCompile(`lk_d_lz_d_BadgeIdOrdinalOfCode_L[0-9a-f]{16}\(\(uint16_t\)b\)`)
)

// CODEGEN.md §8a.7 CS-25, CS-26, §8a.4 CS-08: lookups' and constants' signatures; a constant-form lookup is defined in .gen.c behind its stamped wrapper.
func TestLookupSignatures(t *testing.T) {
	p := packageNamed(t, lookupsPackages(t), lookupsPkg)
	files, err := cgen.Generate(p, cEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	h := fileOf(t, files, ".gen.h")
	wantLines(t, h,
		"static inline int64_t lk_Square(canon_eval *ev, int64_t n) {",
		"static inline int32_t lk_Mix(canon_eval *ev, int64_t a, int64_t b) {",
		"static inline lk_PairOfResultRow lk_PairOf(lk_Rarity rank) {",
		"static inline bool lk_MaybePair(bool b, lk_MaybePairResultRow *out) {",
		"static inline canon_list lk_TagsOf(lk_Rarity rank) {",
		"static inline canon_map lk_BagOf(bool b) {",
	)
	for _, re := range []string{
		`int64_t lk_d_Seven_L[0-9a-f]{16}\(bool b\);`, `canon_str lk_d_Motto_L[0-9a-f]{16}\(void\);`,
		`static inline uint32_t lk_PRIMES_Len\(void\) \{ return lk_d_PRIMES_Len_L[0-9a-f]{16}\(\); \}`,
		`static inline bool lk_AGES_Find\(canon_str key, uint32_t \*out\) \{ return lk_d_AGES_Find_L[0-9a-f]{16}\(key, out\); \}`,
	} {
		if !regexp.MustCompile(re).MatchString(h) {
			t.Errorf("the header holds no %s", re)
		}
	}
}
