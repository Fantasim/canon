package cgen_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// noText is the define that leaves a reader's texts out (CBR-13).
const noText = "-DCANON_BIN_NO_TEXT"

// rowNamed is the reference row name.
func rowNamed(t *testing.T, name string) cc.Row {
	t.Helper()
	rows := cc.Rows(t)
	i := slices.IndexFunc(rows, func(r cc.Row) bool { return r.Name == name })
	if i < 0 {
		t.Fatalf("no row %s", name)
	}
	return rows[i]
}

// readerRows are CS-34's rows and the two CBR-13 adds for the reader: freestanding armv7m and riscv32.
func readerRows(t *testing.T) []cc.Row {
	t.Helper()
	rows, m4 := cc.Rows(t), rowNamed(t, "freestanding clang cortex-m4")
	for _, target := range []string{"armv7m-none-eabi", "riscv32-unknown-elf"} {
		row := m4
		row.Name = "freestanding clang " + target
		row.Flags = slices.DeleteFunc(slices.Clone(row.Flags), func(f string) bool { return strings.HasPrefix(f, "--target=") || strings.HasPrefix(f, "-mcpu=") })
		row.Flags = append([]string{"--target=" + target}, row.Flags...)
		rows = append(rows, row)
	}
	return rows
}

// dataTree writes the fixture project's C, as its emits place it, and the named sources, into a new directory.
func dataTree(t *testing.T, sources map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	writeInto(t, dir, dataProject(t).c)
	more := map[string][]byte{}
	for name, text := range sources { //canon:unordered copied into a map
		more[name] = []byte(text)
	}
	writeInto(t, dir, more)
	return dir
}

var runtimeSymbol = regexp.MustCompile("^canon_bin_[a-z0-9_]+_" + cruntime.BinStamp + "$")

// sitesOf are the sites the refusals of each fixture's readers name, by package.
func sitesOf(t *testing.T, b *dataBuild) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, x := range namedRefusals(t, b) {
		if name, _, _ := strings.Cut(x.value, "."); x.Site != "" {
			out[name] = append(out[name], x.Site)
		}
	}
	return out
}

// CODEGEN.md §8a.12 CBR-13, CBR-11, §8a.8 CS-34, §8a.11 CT-07 (ADR-0031 §9.2 TestCBinSymbols): each data fixture's .gen.c compiles warning-free on every reference row, freestanding armv7m and riscv32 included, with its texts at -O2 and without them at -Os, holds a refusal's text only with them, and leaves nothing undefined but abort on a hosted row, canon_c_bin's stamped names, and the helpers and stamp objects of the packages it names: no string function, no allocator, no division helper.
func TestCBinSymbols(t *testing.T) {
	t.Parallel()
	dir, sites := dataTree(t, nil), sitesOf(t, dataProject(t))
	for i, row := range readerRows(t) {
		for _, name := range dataNames {
			for j, flags := range [][]string{{"-O2"}, {"-Os", noText}} {
				t.Run(row.Name+" "+name+strings.Join(flags, ""), func(t *testing.T) {
					t.Parallel()
					src := fmt.Sprintf("%s/%d_%d.c", name, i, j)
					writeInto(t, dir, map[string][]byte{src: []byte("#include \"" + name + ".gen.c\"\n")})
					obj := cc.Object(t, dir, row, src, flags...)
					bad := slices.DeleteFunc(row.Unexpected(cc.UndefinedSymbols(t, obj)), func(s string) bool {
						return runtimeSymbol.MatchString(s) || strings.HasPrefix(s, "own_") || strings.HasPrefix(s, "far_")
					})
					if len(bad) > 0 {
						t.Errorf("%s leaves %v undefined", row.Name, bad)
					}
					file, err := os.ReadFile(obj)
					if err != nil {
						t.Fatal(err)
					}
					for _, site := range sites[name] {
						if held := bytes.Contains(file, []byte(site)); held != (j == 0) {
							t.Errorf("%s: %q is in the object: %v", row.Name, site, held)
						}
					}
					if row.Hosted && j == 0 {
						t.Logf("%s %s: %v", row.Name, name, cc.Size(t, obj))
					}
				})
			}
		}
	}
}

// CODEGEN.md §8a.12 CBR-13 (DECISIONS 773), CT-09's object rule (ADR-0031 §9.2): a data fixture's .gen.o, built position-independent by gcc and clang, has no .data, no .bss and no relocated read-only data.
func TestCBinNoRelocation(t *testing.T) {
	t.Parallel()
	for _, row := range cc.Rows(t) {
		if !row.Hosted || row.Optional {
			continue
		}
		dir := dataTree(t, nil)
		for _, name := range dataNames {
			t.Run(row.Name+" "+name, func(t *testing.T) {
				t.Parallel()
				obj := cc.Object(t, dir, row, name+"/"+name+".gen.c", "-O2", "-fPIC")
				if data, relocs := cc.DataSections(cc.Size(t, obj)), cc.Relocs(t, obj); len(data)+len(relocs) > 0 {
					t.Errorf("data sections %v, relocated data %v", data, relocs)
				}
			})
		}
	}
}

// CODEGEN.md §9, §8a.11 CT-07: a data fixture's .gen.c compiles warning-free at every C standard of §9 by gcc and clang, and its header as C++17 and C++20.
func TestCBinReadStandards(t *testing.T) {
	t.Parallel()
	uses := map[string]string{}
	for _, name := range dataNames {
		uses[name+"_use.cpp"] = driver(t, "header_use.cpp", name+"/"+name+".gen.h")
	}
	for i, row := range slices.Concat(cc.StandardRows(t), cc.CXXRows(t)) {
		dir := dataTree(t, uses)
		for _, name := range dataNames {
			src := filepath.Join(name, name+".gen.c")
			if strings.Contains(row.Name, "++") {
				src = name + "_use.cpp"
			}
			t.Run(fmt.Sprint(i, " ", row.Name, " ", name), func(t *testing.T) {
				t.Parallel()
				cc.Object(t, dir, row, src, "-O2")
			})
		}
	}
}
