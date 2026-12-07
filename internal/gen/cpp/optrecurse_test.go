package cppgen_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	// osRecurseDir holds the recursion fixtures, each with one driver per mode, <mode>.cpp.
	osRecurseDir = "testdata/optstore"
	// osJSONRoot is where a fixture's emit json writes; a data driver reads those files from the directory its argument names.
	osJSONRoot = "@out/json/n/"
	osJSONDir  = "json"
	// osRecurseWant is what every driver prints when every check holds.
	osRecurseWant = "%s 1 own 1\n"
)

// osAllModes are the modes a fixture whose shape allows them all is built in.
var osAllModes = []string{"baked", "data", "types"}

// osRecursion are the recursion fixtures, the modes their shapes allow, and the first word their drivers print.
var osRecursion = []struct {
	dir, first string
	modes      []string
}{
	{"self", "root", osAllModes},
	{"table", "rows", osAllModes},
	{"coded", "rows", osAllModes},
	{"held", "held", osAllModes},
	{"nested", "nested", []string{"baked", "data"}}, // a types emit refuses its lookup (E8014)
	{"stored", "stored", []string{"baked"}},         // only a baked emit holds package functions (E8013)
}

// osOutputs are a fixture's C++ files in mode, by their path under the cpp root, and its JSON data files, by name.
func osOutputs(t *testing.T, src, mode string) (cpp, data map[string][]byte) {
	t.Helper()
	all, err := fixtureOutputs(src, mode)
	if err != nil {
		t.Fatal(err)
	}
	cpp, data = map[string][]byte{}, map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(all)) {
		if rel, ok := strings.CutPrefix(p, stRoot); ok {
			cpp[rel] = all[p]
		} else if name, ok := strings.CutPrefix(p, osJSONRoot); ok {
			data[name] = all[p]
		}
	}
	return cpp, data
}

// CODEGEN.md §5.14, §7.2 (DECISIONS 623): only a class's default constructor runs opt_t()'s record and variant defaults; the hooks, Build and its rows, the loaders and the decoders construct through the private detail::<P>NoDefaults constructor, and so does a class holding such a class by value, for that member. So a default holding its own type (N's kids; B's, through A; V's first case's, through V) does not re-enter itself, and a default holding a ref into the table being built (Item's link, in a plain and a coded table; Sub's, in a row's member and its lookup's cells, and in the package's stored results) does not read that table while it is built, in every mode the shape allows; every program exits 0, the values hold their defaults, and a class default-constructed by user code holds its defaults but, in data mode, one reaching a ref into a loaded table, which starts absent.
func TestOptStoreDefaultsDoNotRecurse(t *testing.T) {
	for _, c := range osRecursion {
		for _, mode := range c.modes {
			t.Run(c.dir+"/"+mode, func(t *testing.T) {
				t.Parallel()
				cpp, data := osOutputs(t, filepath.Join(osRecurseDir, c.dir), mode)
				driver, err := os.ReadFile(filepath.Join(osRecurseDir, c.dir, mode+".cpp"))
				if err != nil {
					t.Fatal(err)
				}
				dir, sources := stLayout(t, cpp, string(driver))
				for _, name := range slices.Sorted(maps.Keys(data)) {
					b, full := data[name], filepath.Join(dir, osJSONDir, name)
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, b, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				osRunAll(t, build{dir: dir, sources: sources}, []string{filepath.Join(dir, osJSONDir)}, fmt.Sprintf(osRecurseWant, c.first))
			})
		}
	}
}

// osRunAll builds b with every compiler of the toolchain and runs it with args, each run printing want.
func osRunAll(t *testing.T, b build, args []string, want string) {
	t.Helper()
	compilers, include := cxx.Toolchain(t)
	outs, errs := make([]string, len(compilers)), make([]error, len(compilers))
	var wg sync.WaitGroup
	for i, cc := range compilers {
		one := b
		one.cc, one.include, one.bin = cc, include, filepath.Join(b.dir, exe(filepath.Base(cc)))
		wg.Go(func() { outs[i], errs[i] = buildOne(one, args) })
	}
	wg.Wait()
	for i, err := range errs {
		switch {
		case err != nil:
			t.Errorf("%s: %v", filepath.Base(compilers[i]), err)
		case outs[i] != want:
			t.Errorf("%s: %q, want %q", filepath.Base(compilers[i]), outs[i], want)
		}
	}
}

// osNothingDeleted are the fixtures and modes whose only record defaults reach a ref into a table loaded at run time, which start absent in a data emit (CODEGEN.md §5.14): no class there has a NoDefaults constructor.
var osNothingDeleted = map[string]bool{"table/data": true, "coded/data": true, "nested/data": true}

// osNoDefaultsCtor finds a class's NoDefaults constructor in a header, its class named.
var osNoDefaultsCtor = regexp.MustCompile(`(?m)^    explicit (\w+)\(detail::\w+NoDefaults\)`)

// osDeleted is a header with the default constructor of every class having a NoDefaults one deleted, and how many it deleted.
func osDeleted(h string) (string, int) {
	n := 0
	for _, m := range osNoDefaultsCtor.FindAllStringSubmatch(h, -1) {
		line := "\n    " + m[1] + "() = default;\n"
		n += strings.Count(h, line)
		h = strings.ReplaceAll(h, line, "\n    "+m[1]+"() = delete;\n")
	}
	return h, n
}

// CODEGEN.md §5.14, §7.2 (DECISIONS 623), by construction: with the default constructor of every class that has a NoDefaults one deleted, every generated .gen.cpp of every optional-storage fixture still compiles in every mode its shape allows, so no generated writer, loader or decoder builds such a class, or a class holding one, through it; a data emit whose record defaults all reach a loaded table's ref has no such class.
func TestOptStoreWritersSkipDefaults(t *testing.T) {
	cases := []struct{ src, mode string }{{osSrc, "baked"}, {osSrc, "data"}}
	for _, c := range osRecursion {
		for _, mode := range c.modes {
			cases = append(cases, struct{ src, mode string }{filepath.Join(osRecurseDir, c.dir), mode})
		}
	}
	for _, c := range cases {
		name := filepath.Base(c.src) + "/" + c.mode
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cpp, _ := osOutputs(t, c.src, c.mode)
			deleted := 0
			for _, p := range slices.Sorted(maps.Keys(cpp)) {
				if strings.HasSuffix(p, ".gen.h") {
					h, n := osDeleted(string(cpp[p]))
					cpp[p], deleted = []byte(h), deleted+n
				}
			}
			switch {
			case osNothingDeleted[name] && deleted > 0:
				t.Fatalf("%d classes have a NoDefaults constructor, want none: their defaults start absent", deleted)
			case !osNothingDeleted[name] && deleted == 0:
				t.Fatal("no class has a NoDefaults constructor: the check proves nothing")
			}
			dir, _ := stLayout(t, cpp, "")
			compilers, include := cxx.Toolchain(t)
			for _, p := range slices.Sorted(maps.Keys(cpp)) {
				if !strings.HasSuffix(p, ".gen.cpp") {
					continue
				}
				args := append(slices.Clone(cxx.Flags), "-fsyntax-only", "-I", include, "-I", filepath.Join(dir, filepath.Dir(p)), filepath.Join(dir, p))
				if out, err := compile(compilers[0], args, dir); err != nil {
					t.Errorf("%s: %v\n%s", p, err, out)
				}
			}
		})
	}
}
