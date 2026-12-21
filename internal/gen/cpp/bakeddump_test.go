package cppgen_test

import (
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
)

const (
	// bkHead starts the line naming the value whose dump follows (ADR-0030 §7.1 CT-01; CONFORMANCE.md §9.2's `== <path>`).
	bkHead = "== "
	// bkLines are the lines a driver prints per value: its name, then its dump.
	bkLines = 2
	// bkEmit is the baked cpp emit bkVectors gives each package of binwire's vectors, by its directory.
	bkEmit = "emit cpp { out: \"@out/cpp/%[1]s\", namespace: \"bk::%[1]s\", mode: baked }\n"
	// bkVecTable and bkVecSub are vec's table field and its value, which a baked emit refuses (E8019: a table field is held in a keyed list).
	bkVecTable = "  sub: table Cell = {}\n"
	bkVecSub   = ", sub: { a { n: 1 }, b { n: -1, sq: 1 } }"
	// bkContext is how many bytes around a first difference a failure shows.
	bkContext = 80
	// bkSource is a C++ translation unit's extension.
	bkSource = ".cpp"
	// bkBaked is the mode brTree gives the fixtures' emits written baked: theirs.
	bkBaked = "baked"
)

// bkNoReference are the values whose binwire.DumpValue is "", for which the C++ baked dump is C's reference (ADR-0030 §0, J11), each with the reason: none.
var bkNoReference = map[string]string{}

// bkFixture is a project beside examples/ whose baked packages a driver also dumps: its sources and the edit made to each (brTree).
type bkFixture struct {
	src  string
	edit func(name string, s []byte) []byte
}

// bkFixtures reach what no example's baked package does: unions over each base, a nested table with a retired entry, maps keyed by an integer and by a ref (forms); coded refs, ref lists, stored fns and a lookup, every scalar width, optionals, bits and variants (binwire's vectors); a list of a record that writes no byte, which emit bin refuses for its zero size (E8151) and DumpValue still dumps (zero).
var bkFixtures = []bkFixture{
	{"testdata/bindriver/src", bkKeep},
	{"../../binwire/testdata/vectors", bkVectors},
	{"testdata/bakeddump/src", bkKeep},
}

// bkKeep leaves a source as it is.
func bkKeep(_ string, s []byte) []byte { return s }

// bkVectors makes binwire's vectors baked emits of C++: each package gets one, and vec's Misc loses its table field.
func bkVectors(name string, s []byte) []byte {
	switch {
	case name == project.FileName:
		return []byte(stProject)
	case path.Ext(name) != ".canon":
		return s
	}
	text := strings.Replace(strings.Replace(string(s), bkVecTable, "", 1), bkVecSub, "", 1)
	return []byte(text + fmt.Sprintf(bkEmit, path.Dir(name)))
}

// bkCase is a package with a baked cpp emit, and that emit.
type bkCase struct {
	p *ir.Package
	e *ir.Emit
}

// bkCases are every package of examples/ and of bkFixtures with a baked cpp emit, each with it.
func bkCases(t *testing.T) []bkCase {
	t.Helper()
	pkgs := slices.Clone(bkExamplePackages(t))
	for _, fx := range bkFixtures {
		pkgs = append(pkgs, brBuildWarn(t, fx.src, bkBaked, fx.edit, true).pkgs...)
	}
	var out []bkCase
	for _, p := range pkgs {
		for _, e := range p.Emits {
			if e.Target == ir.TargetCpp && e.Mode == ir.ModeBaked {
				out = append(out, bkCase{p, e})
			}
		}
	}
	return out
}

// ADR-0030 §7.1 CT-01, §7.2 TestCppBakedDump (J11), CONFORMANCE.md §9.2: BakedDriverSource's driver, built with each compiler and exception mode, prints every value of every package of examples/ and bkFixtures with a baked cpp emit through the public API, equal to binwire.DumpValue wherever that is not "", the same in every build.
func TestCppBakedDump(t *testing.T) {
	t.Parallel()
	cases := bkCases(t)
	if len(cases) == 0 {
		t.Fatal("no package has a baked cpp emit")
	}
	var mu sync.Mutex
	var empty []string
	t.Run("packages", func(t *testing.T) {
		for _, c := range cases {
			t.Run(c.p.Name, func(t *testing.T) {
				t.Parallel()
				labels := bkCompare(t, c, bkRun(t, c))
				mu.Lock()
				empty = append(empty, labels...)
				mu.Unlock()
			})
		}
	})
	if want := slices.Sorted(maps.Keys(bkNoReference)); !slices.Equal(slices.Sorted(slices.Values(empty)), want) {
		t.Errorf("DumpValue is \"\" for %q, want %q", empty, want)
	}
}

// bkRun writes c's generated C++ and its baked driver in a new directory and returns what each compiler and exception mode's build prints.
func bkRun(t *testing.T, c bkCase) []string {
	t.Helper()
	files, err := cppgen.Generate(c.p, c.e)
	if err != nil {
		t.Fatal(err)
	}
	drv, err := cppgen.BakedDriverSource(c.p, c.e)
	if err != nil || len(drv) != 1 {
		t.Fatalf("BakedDriverSource wrote %d files: %v", len(drv), err)
	}
	dir := t.TempDir()
	var sources []string
	for _, f := range append(files, drv...) {
		writeBytes(t, filepath.Join(dir, filepath.FromSlash(f.Path)), f.Content)
		if path.Ext(f.Path) == bkSource {
			sources = append(sources, f.Path)
		}
	}
	return buildAndRun(t, dir, sources)
}

// bkBlock is one value a driver printed: its name and its dump.
type bkBlock struct {
	label, dump string
}

// bkCompare checks that every build printed the first's output, and that output against binwire.DumpValue of each value c selects, in declaration order; it returns the values whose DumpValue is "".
func bkCompare(t *testing.T, c bkCase, outs []string) (empty []string) {
	t.Helper()
	if len(outs) == 0 {
		t.Fatal("no build ran")
	}
	for i, out := range outs {
		if out != outs[0] {
			t.Errorf("build %d differs from build 0: %s", i, bkDiff(out, outs[0]))
		}
	}
	got := bkBlocks(t, outs[0])
	labels, wants := bkWants(t, c)
	if len(got) != len(labels) {
		t.Fatalf("%d values printed, want %d (%q)", len(got), len(labels), labels)
	}
	for i, label := range labels {
		switch g := got[i]; {
		case g.label != label:
			t.Errorf("value %d is %s, want %s", i, g.label, label)
		case wants[i] == "":
			empty = append(empty, label)
		case g.dump != wants[i]:
			t.Errorf("%s: C++ and DumpValue differ: %s", label, bkDiff(g.dump, wants[i]))
		}
	}
	return empty
}

// bkWants are the names and binwire.DumpValue's dumps of the values c's emit selects, in declaration order.
func bkWants(t *testing.T, c bkCase) (labels, dumps []string) {
	t.Helper()
	methods, failed := ir.DataMethods(c.p)
	for _, v := range c.p.Values {
		if c.e.Values == nil || slices.Contains(c.e.Values, v.Name) {
			labels = append(labels, c.p.Name+"."+v.Name)
			dumps = append(dumps, binwire.DumpValue(c.p, &v.Type, v.V, methods))
		}
	}
	if err := failed(); err != nil {
		t.Fatal(err)
	}
	return labels, dumps
}

// bkBlocks parses a driver's output: for each value, its name line and its dump line.
func bkBlocks(t *testing.T, out string) []bkBlock {
	t.Helper()
	if out == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines)%bkLines != 0 {
		t.Fatalf("%d lines, not a name and a dump per value:\n%s", len(lines), clip(out))
	}
	var blocks []bkBlock
	for i := 0; i < len(lines); i += bkLines {
		label, ok := strings.CutPrefix(lines[i], bkHead)
		if !ok {
			t.Fatalf("line %d is %q, no value's name", i, lines[i])
		}
		blocks = append(blocks, bkBlock{label, lines[i+1]})
	}
	return blocks
}

// bkDiff shows where got first differs from want, with the bytes around it.
func bkDiff(got, want string) string {
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}
	from := max(i-bkContext, 0)
	return fmt.Sprintf("at byte %d of %d and %d:\n got  ...%s\n want ...%s", i, len(got), len(want), got[from:min(i+bkContext, len(got))], want[from:min(i+bkContext, len(want))])
}
