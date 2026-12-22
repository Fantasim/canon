//go:build linux

package cmem

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// cmemTarget is one of CM-01's two compile rows.
type cmemTarget struct {
	name string
	row  cc.Row
}

// cmemTargets are the hosted gcc x86-64 row and the freestanding clang Cortex-M4 row.
func cmemTargets(t *testing.T) []cmemTarget {
	t.Helper()
	rows := cc.Rows(t)
	var out []cmemTarget
	for i, name := range cmemTargetNames {
		at := slices.IndexFunc(rows, func(r cc.Row) bool { return r.Name == cmemRowNames[i] })
		if at < 0 {
			t.Fatalf("no compile row %q", cmemRowNames[i])
		}
		out = append(out, cmemTarget{name, rows[at]})
	}
	return out
}

// object compiles the data object with flags and keeps it under a name of its own.
func (c cmemTarget) object(t *testing.T, dir, tag string, flags ...string) string {
	t.Helper()
	obj := cc.Object(t, dir, c.row, cmemDataSource, flags...)
	kept := filepath.Join(dir, tag+cmemObjectSuffix)
	if err := os.Rename(obj, kept); err != nil {
		t.Fatal(err)
	}
	return kept
}

// rodata is the data object's .rodata* bytes (CM-01).
func rodata(t *testing.T, obj string) uint64 {
	t.Helper()
	var n uint64
	for name, size := range cc.Size(t, obj) { //canon:unordered a sum
		if name == rodataSection || strings.HasPrefix(name, rodataSection+sectionSep) {
			n += size
		}
	}
	return n
}

// zeros is CM-04 on one object: no .data, .bss or .init_array byte, and no relocation against its data.
func zeros(t *testing.T, obj, target string) {
	t.Helper()
	sizes := cc.Size(t, obj)
	if bad := cc.DataSections(sizes); len(bad) > 0 {
		t.Errorf("CM-04 %s: mutable or initialised sections %v", target, bad)
	}
	bad := cc.Relocs(t, obj)
	if out := tool(t, cc.Find(t).Readelf, readelfRelocs, obj); regexp.MustCompile(rodataRelocPattern).MatchString(out) {
		bad = append(bad, rodataSection)
	}
	if len(bad) > 0 {
		t.Errorf("CM-04 %s: relocations against data %v", target, bad)
	}
	t.Logf("CM-04 %s: data sections %v, relocation sections %v", target, cc.DataSections(sizes), bad)
}

// tool runs name with args and returns what it printed.
func tool(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := (&exec.Cmd{Path: name, Args: slices.Concat([]string{name}, args)}).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// runDriver is CM-04's PIE and allocation checks and CM-06's CPU: the driver linked with the data object, its Read pass in CPU ns, the least of cpuRuns runs.
func runDriver(t *testing.T, dir string, s int) float64 {
	t.Helper()
	host := cmemTargets(t)[0]
	// A PIE's object: under -fPIC the pool is reached through a GOT entry, a relocation of the code, not of the data.
	obj := host.object(t, dir, "pie", optSize, pieFlag)
	pie := func(name string, args ...string) (string, int) {
		out := filepath.Join(dir, name)
		tool(t, host.row.Compiler, slices.Concat([]string{driverOpt, pieFlag, linkPie, fmt.Sprintf(outFmt, out), filepath.Join(dir, cmemDriver)}, args)...)
		m := regexp.MustCompile(relaDynPattern).FindStringSubmatch(tool(t, cc.Find(t).Readelf, readelfRelocs, out))
		n := 0
		if m != nil {
			n, _ = strconv.Atoi(m[1])
		}
		return out, n
	}
	linked, with := pie("linked", "-I", dir, obj)
	_, alone := pie("alone", "-DBENCH_ALONE")
	t.Logf("CM-04 .rela.dyn: %d linked with the data object, %d alone", with, alone)
	if with != alone {
		t.Errorf("CM-04: the data object adds %d .rela.dyn entries", with-alone)
	}
	out, err := cc.NoAlloc(t, dir, host.row, cmemDriver, cmemDataSource)
	if err != nil {
		t.Errorf("CM-04 allocations: %v", err)
	}
	t.Logf("CM-04 reading every row with aborting allocators: %s", strings.TrimSpace(out))
	best := cpuLine{}
	for i := range cpuRuns {
		var got cpuLine
		line := tool(t, linked, strconv.Itoa(max(cpuPasses/s, 1)))
		if _, err := fmt.Sscan(line, &got.rows, &got.read, &got.get, &got.scan); err != nil {
			t.Fatalf("driver: %v: %q", err, line)
		}
		if i == 0 {
			best = got
		}
		best = cpuLine{got.rows, min(best.read, got.read), min(best.get, got.get), min(best.scan, got.scan)}
	}
	t.Logf(cmemCPUFmt, s, best.rows, best.read, best.read/float64(best.rows), best.get, best.scan)
	return best.read
}

// cpuLine is what the driver prints: the rows, a Read pass, a getter and a three-field scan per row, in CPU ns.
type cpuLine struct {
	rows            int
	read, get, scan float64
}

// codeSizes is CM-05 (1×, header: stable): the mean size of the record's getters and the size of its Read, on x86-64 (gcc -O2) and Cortex-M4 (clang -Os), each against its bound (DECISIONS 766 (2)).
func codeSizes(t *testing.T, p *ir.Package, e *ir.Emit) {
	t.Helper()
	stable := *e
	stable.CHeader = ir.CHeaderStable
	files, err := cgen.Generate(p, &stable)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Content, cmemFilePerm); err != nil {
			t.Fatal(err)
		}
	}
	for i, target := range cmemTargets(t) {
		sum, n, read := symbolSizes(t, target.object(t, dir, "stable", codeFlags[i]))
		if n == 0 || read == 0 {
			t.Fatalf("CM-05 %s: %d getters, Read %d bytes", target.name, n, read)
		}
		t.Logf(cmemCodeFmt, target.name, codeFlags[i], n, sum, float64(sum)/float64(n), read)
		check(t, "CM-05 getter mean "+target.name, float64(sum)/float64(n), getterBounds[i])
		check(t, "CM-05 Read "+target.name, float64(read), readBounds[i])
	}
}

// symbolSizes are the bytes and count of the record's getters in the object, and the bytes of its Read.
func symbolSizes(t *testing.T, obj string) (sum, n, read uint64) {
	t.Helper()
	symbol, isRead, isGetter := regexp.MustCompile(symbolPattern), regexp.MustCompile(readPattern), regexp.MustCompile(getterPattern)
	for line := range strings.SplitSeq(tool(t, cc.Find(t).NM, nmSizes, nmDefined, obj), "\n") {
		m := symbol.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		size, err := strconv.ParseUint(m[symbolSize], hexBase, wordBits)
		if err != nil {
			t.Fatal(err)
		}
		switch name := m[symbolName]; {
		case isRead.MatchString(name):
			read += size
		case isGetter.MatchString(name):
			sum, n = sum+size, n+1
		}
	}
	return sum, n, read
}
