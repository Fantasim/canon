package cgen_test

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/memo"
	"github.com/fantasim/canonlang/internal/types"
)

// driverDirs are the fixtures whose baked emits c a driver reads: §8a.10's sample and the other baked fixtures, a foreign owner and importers, a chain, copies under two roots, the lookups, the declared edges.
var driverDirs = []string{bakedDir, foreignDir, "testdata/chain", "testdata/copies", lookupsDir, declaredDir, keysDir, "testdata/optrec", "testdata/trees", viewlessDir}

// viewlessDir holds records without a view, collections of optional elements, Never? fields and coded keys (DECISIONS 780, 781).
const viewlessDir = "testdata/viewless"

// keysDir holds the keys whose absent ones a miss probe must find (DECISIONS 763 (1)).
const keysDir = "testdata/keys"

// drivenCase is one baked emit c of a fixture: every emit c of the fixture, generated through its CopyOf view as the
// build does (owed 35), and the index of the one driven.
type drivenCase struct {
	outs []copyOut
	at   int
}

var drivenIR memo.Memo[[]drivenCase]

// drivenCases are the baked emits c of driverDirs, in their order.
func drivenCases(t *testing.T) []drivenCase {
	t.Helper()
	return drivenIR.Get(t, "the driven fixtures' outputs", func() []drivenCase {
		var out []drivenCase
		for _, dir := range driverDirs {
			outs := copyOuts(t, dir)
			for i, o := range outs {
				if o.e.Mode == ir.ModeBaked {
					out = append(out, drivenCase{outs, i})
				}
			}
		}
		return out
	})
}

// name is the case's subtest name: its output's directory.
func (c drivenCase) name() string { return c.outs[c.at].rel }

// driverTree writes c's fixture outputs, the driven one generated under header beside its driver, in a new directory,
// and returns it and the sources the driver links: the driver, its package's .gen.c, the others' of its root.
func driverTree(t *testing.T, c drivenCase, header ir.CHeader) (string, []string) {
	t.Helper()
	o := c.outs[c.at]
	e := *o.e
	e.CHeader = header
	files, err := cgen.Generate(o.view, &e)
	if err != nil {
		t.Fatal(err)
	}
	drv, err := cgen.DriverSource(o.view, &e)
	if err != nil || len(drv) != 1 {
		t.Fatalf("DriverSource wrote %d files: %v", len(drv), err)
	}
	again, err := cgen.DriverSource(o.view, &e)
	if err != nil || drv[0].Path != again[0].Path || string(drv[0].Content) != string(again[0].Content) {
		t.Errorf("DriverSource differs between two runs: %v", err)
	}
	dir := t.TempDir()
	srcs := []string{path.Join(o.rel, drv[0].Path), path.Join(o.rel, lastOf(o.p)+".gen.c")}
	for i, x := range c.outs {
		fs := x.files
		if i == c.at {
			fs = append(slices.Clone(files), drv...)
		} else if path.Dir(x.rel) == path.Dir(o.rel) {
			srcs = append(srcs, path.Join(x.rel, lastOf(x.p)+".gen.c"))
		}
		writeOut(t, filepath.Join(dir, x.rel), fs, nil)
	}
	return dir, srcs
}

// lastOf is the last segment of a package's path, its files' stem.
func lastOf(p *ir.Package) string { return p.Name[strings.LastIndex(p.Name, ".")+1:] }

// buildDriver compiles srcs in dir on row and links them, returning the program's path.
func buildDriver(t *testing.T, dir string, row cc.Row, srcs []string) string {
	t.Helper()
	var objs []string
	for _, src := range srcs {
		objs = append(objs, cc.Object(t, dir, row, src, "-O2"))
	}
	prog := filepath.Join(dir, strings.TrimSuffix(srcs[0], ".c")+"_"+strconv.Itoa(len(row.Name)))
	if out, err := cxx.Compile(exec.Command(row.Compiler, append(objs, "-o", prog)...)); err != nil {
		t.Fatalf("%s: link %s: %v\n%s", row.Name, srcs[0], err, out)
	}
	return prog
}

// runProgram runs prog with args and returns what it printed on stdout and how it ended.
func runProgram(prog string, args ...string) (string, error) {
	out, err := exec.Command(prog, args...).Output()
	return string(out), err
}

// driverWant is what o's driver prints: per value its emit selects, in declaration order, its name line and binwire.DumpValue's dump (CONFORMANCE.md §9.2; owed 35).
func driverWant(t *testing.T, o copyOut) string {
	t.Helper()
	m, failed := ir.DataMethods(o.view)
	var b strings.Builder
	for _, v := range o.view.Values {
		if o.e.Values != nil && !slices.Contains(o.e.Values, v.Name) {
			continue
		}
		dump := binwire.DumpValue(o.view, &v.Type, v.V, m)
		if dump == "" {
			t.Errorf("%s.%s: DumpValue is \"\", and gen/c's fixtures have no C++ baked emit to serve as the oracle (owed 36)", o.p.Name, v.Name)
		}
		b.WriteString("== " + o.p.Name + "." + v.Name + "\n" + dump + "\n")
	}
	if err := failed(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// sameLines reports the first line where got and want differ.
func sameLines(t *testing.T, what, got, want string) {
	t.Helper()
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(g), len(w)) {
		gl, wl := "<none>", "<none>"
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			t.Errorf("%s: line %d is\n%s\nwant\n%s", what, i+1, gl, wl)
			return
		}
	}
}

var bothHeaders = []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable}

// CODEGEN.md §8a.11 CT-02, CONFORMANCE.md §9.2 (owed 35): every fixture's baked driver, by gcc and clang at C99 in both header modes, prints per selected value in declaration order its name line and DumpValue's dump; DriverSource is deterministic.
func TestCValues(t *testing.T) {
	cases := drivenCases(t)
	if len(cases) < len(driverDirs) {
		t.Fatalf("%d baked emits c in %d fixtures", len(cases), len(driverDirs))
	}
	for _, c := range cases {
		want := driverWant(t, c.outs[c.at])
		for _, header := range bothHeaders {
			t.Run(c.name()+headerNames[header], func(t *testing.T) {
				t.Parallel()
				dir, srcs := driverTree(t, c, header)
				for _, row := range hostedC99(t) {
					got, err := runProgram(buildDriver(t, dir, row, srcs))
					if err != nil {
						t.Errorf("%s: %v\n%s", row.Name, err, got)
					}
					sameLines(t, row.Name, got, want)
				}
			})
		}
	}
}

// drivenCase named rel among the fixtures' baked emits.
func drivenNamed(t *testing.T, rel string) drivenCase {
	t.Helper()
	for _, c := range drivenCases(t) {
		if c.name() == rel {
			return c
		}
	}
	t.Fatalf("no baked emit c at %s", rel)
	return drivenCase{}
}

// mutation is one edit of a generated file the driver must catch: the first occurrence of from after the first of at
// ("" for the file's start), in the .gen.c or else the .gen.h, becomes to, and the driver stops with mark.
type mutation struct {
	from, to, mark, at string
}

// mutated checks that c's driver, with m applied to its package's files, stops by abort() after printing m's mark.
func mutated(t *testing.T, c drivenCase, header ir.CHeader, m mutation) {
	t.Helper()
	dir, srcs := driverTree(t, c, header)
	o := c.outs[c.at]
	done := false
	for _, suffix := range []string{".gen.c", ".gen.h"} {
		file := filepath.Join(dir, o.rel, lastOf(o.p)+suffix)
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		s := string(text)
		start := strings.Index(s, m.at)
		if done || start < 0 || !strings.Contains(s[start:], m.from) {
			continue
		}
		done = true
		s = s[:start] + strings.Replace(s[start:], m.from, m.to, 1)
		if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !done {
		t.Fatalf("no %q in %s's output", m.from, o.p.Name)
	}
	for _, row := range hostedC99(t) {
		out, err := runProgram(buildDriver(t, dir, row, srcs))
		if !aborted(err) || !strings.Contains(out, m.mark) {
			t.Errorf("%s%s: %q -> %q: %v, want abort() after %s\n%s", row.Name, headerNames[header], m.from, m.to, err, m.mark, out)
		}
	}
}

// mutatedAll is mutated for every m of ms in both header modes, in parallel.
func mutatedAll(t *testing.T, c drivenCase, ms []mutation) {
	t.Helper()
	each.Row(t, ms, func(m mutation) string { return m.mark }, func(t *testing.T, _ int, m mutation) {
		for _, header := range bothHeaders {
			mutated(t, c, header, m)
		}
	})
}

// aborted reports a process ended by SIGABRT, as abort() and a hosted CANON_C_TRAP() end it, and by no other signal.
func aborted(err error) bool {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return false
	}
	ws, ok := ee.Sys().(syscall.WaitStatus)
	return ok && ws.Signaled() && ws.Signal() == syscall.SIGABRT
}

// CODEGEN.md §8a.11 CT-03, §8a.6 CS-20-CS-22 (owed 43): a Read that writes one member wrong, or a view Get<F> that reports the wrong presence, stops the driver with the member's mark and abort(), in both header modes.
func TestCViewsEqualGetters(t *testing.T) {
	t.Parallel()
	mutatedAll(t, drivenNamed(t, "out/c/shop"), []mutation{
		{"    out->weight = (int64_t)(", "    out->weight = 1 + (int64_t)(", "!Rweight", ""},
		{"return (view->has_[0] & 1u) != 0u;", "return (view->has_[0] & 1u) == 0u;", "!Rdiscount", ""},
		{"return (view->has_[0] & 1u) != 0u;", "return (view->has_[0] & 1u) == 0u;", "!Rroot", "shop_ShelfView_GetRoot("},
		{"out->target.as.common = (int64_t)(", "out->target.as.common = 1 + (int64_t)(", "!Rtarget.common", ""},
		{"        out->flags = e;", "        e.n_ += 1u;\n        out->flags = e;", "!Rflags", ""},
	})
	mutatedAll(t, drivenNamed(t, "out/c/defs"), []mutation{
		{"    out->cValue = (int64_t)(", "    out->cValue = 1 + (int64_t)(", "!RcValue", ""},
		{"        out->a.codeValue = (int64_t)(", "        out->a.codeValue = 1 + (int64_t)(", "!Ra.codeValue", ""},
		{"(void)defs_Slots_Seq_AtNum(v, l, cur->i_, &out->as.num);", "(void)defs_Slots_Seq_AtNum(v, l, cur->i_, &out->as.num); out->as.num++;", "!RSlots_Seq.num", ""},
	})
}

// CODEGEN.md §8a.11 CT-13, §8a.4 CS-08, CS-09, §8a.5 CS-10, CS-14, §8a.9: each driver checks every enum's Member and FromWire miss and a table's Find miss (TestCValues runs them); a FromWire or Find miss writing a wrong *out stops it.
func TestCMisses(t *testing.T) {
	t.Parallel()
	for _, c := range drivenCases(t) {
		o := c.outs[c.at]
		drv, err := cgen.DriverSource(o.view, o.e)
		if err != nil {
			t.Fatal(err)
		}
		src, pl := string(drv[0].Content), ir.PlanCNames(o.view, o.e)
		for _, ty := range o.view.Types {
			if en, ok := ty.(*ir.Enum); ok && (len(en.Members) > 0 && !strings.Contains(src, "fail(\"!"+pl.EnumName(en)+"_Member\")") ||
				!strings.Contains(src, "fail(\"!"+pl.EnumName(en)+"_FromWire\")")) {
				t.Errorf("%s: no Member or FromWire check of %s", c.name(), en.Name)
			}
		}
		if slices.ContainsFunc(o.view.Values, func(v *ir.Value) bool { return v.Type.Kind == types.Table }) && !strings.Contains(src, "!Miss ") {
			t.Errorf("%s: no Find miss", c.name())
		}
	}
	mutatedAll(t, drivenNamed(t, "out/c/shop"), []mutation{
		{"*out = (shop_Rarity)0;\n    return false;", "*out = (shop_Rarity)1;\n    return false;", "!shop_Rarity_FromWire", ""},
		{"    out->i_ = 0u;\n    return false;", "    out->i_ = 1u;\n    return false;", "!Miss Items", ""},
	})
	mutatedAll(t, drivenNamed(t, "out/c/keys"), []mutation{
		{"    *out = m.n_;\n    return false;\n}", "    *out = 0u;\n    return false;\n}", "!Miss Rows_BySide", "keys_Rows_BySide_Find("},
		{"    *out = m.n_;\n    return false;\n}", "    *out = 0u;\n    return false;\n}", "!Miss Rows_Bytes", "keys_Rows_Bytes_Find("},
		{"    out->i_ = 0u;\n    return false;", "    out->i_ = 1u;\n    return false;", "!Miss Ends", "keys_Ends_Find("},
	})
}

// probeKinds are the probes CT-14 names, as the driver lists them.
var probeKinds = []string{"past", "readat", "get", "getpast", "key", "getid", "readrec", "cells", "member", "livemember", "towire", "towirepast", "param", "parampast", "eval"}

// CODEGEN.md §8a.11 CT-14, §8a.9: each probe a fixture's driver lists ends its own process by CANON_C_TRAP() (SIGABRT hosted) having printed nothing, in both header modes, and every kind of probeKinds is met; DECISIONS 781 (1): an id or an enum value past its codes' type, whose low bits are a member's code, traps as any other no member holds.
func TestCTraps(t *testing.T) {
	hostedC99(t) // skips the whole test on a host the harness does not serve (DECISIONS 741), where no case would meet a probe
	var mu sync.Mutex
	met := map[string]int{}
	t.Run("cases", func(t *testing.T) {
		for _, c := range drivenCases(t) {
			for _, header := range bothHeaders {
				t.Run(c.name()+headerNames[header], func(t *testing.T) {
					t.Parallel()
					kinds := trapsOf(t, c, header)
					mu.Lock()
					for _, k := range kinds {
						met[k]++
					}
					mu.Unlock()
				})
			}
		}
	})
	for _, k := range probeKinds {
		if met[k] == 0 {
			t.Errorf("no probe of kind %s (met: %v)", k, slices.Sorted(maps.Keys(met)))
		}
	}
}

// trapsOf runs each probe c's driver lists, one process each, on every hosted C99 row, and returns their kinds.
func trapsOf(t *testing.T, c drivenCase, header ir.CHeader) []string {
	t.Helper()
	dir, srcs := driverTree(t, c, header)
	var kinds []string
	for _, row := range hostedC99(t) {
		prog := buildDriver(t, dir, row, srcs)
		list, err := runProgram(prog, "traps")
		if err != nil {
			t.Fatalf("%s: traps: %v\n%s", row.Name, err, list)
		}
		for _, line := range strings.Split(strings.TrimSuffix(list, "\n"), "\n") {
			if line == "" {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) != 3 || !slices.Contains(probeKinds, fields[1]) {
				t.Fatalf("%s: a probe line %q", row.Name, line)
			}
			kinds = append(kinds, fields[1])
			if out, err := runProgram(prog, fields[0]); !aborted(err) || out != "" {
				t.Errorf("%s: probe %s did not trap: %v\n%s", row.Name, line, err, out)
			}
		}
	}
	return kinds
}

// CODEGEN.md §8a.11 CT-09, DECISIONS 728: each fixture's driver, linked with allocators that abort and writing through write(2) from a static buffer, runs to its end and prints DumpValue's dump.
func TestCDriverNoAlloc(t *testing.T) {
	for _, c := range drivenCases(t) {
		t.Run(c.name(), func(t *testing.T) {
			t.Parallel()
			dir, srcs := driverTree(t, c, ir.CHeaderInline)
			got, err := cc.NoAlloc(t, dir, hostedC99(t)[0], srcs...)
			if err != nil {
				t.Fatalf("%v\n%s", err, got)
			}
			sameLines(t, "no-alloc", got, driverWant(t, c.outs[c.at]))
		})
	}
}

// CODEGEN.md §8a.11 CT-02: DriverSource writes a driver of a baked emit c only.
func TestDriverSourceRefuses(t *testing.T) {
	c := drivenNamed(t, "out/c/shop")
	o := c.outs[c.at]
	types := *o.e
	types.Mode = ir.ModeTypes
	for _, e := range []*ir.Emit{nil, &types, {Target: ir.TargetCpp, Mode: ir.ModeBaked}} {
		if _, err := cgen.DriverSource(o.view, e); !errors.Is(err, cgen.ErrEmit) {
			t.Errorf("%v: %v, want ErrEmit", e, err)
		}
	}
	if _, err := cgen.DriverSource(nil, o.e); !errors.Is(err, cgen.ErrEmit) {
		t.Errorf("nil package: %v, want ErrEmit", err)
	}
}
