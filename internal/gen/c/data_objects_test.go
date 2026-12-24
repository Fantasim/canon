package cgen_test

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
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

// offsetTable is what a reader naming a function of the runtime by its address leaves the linker to define.
const offsetTable = "_GLOBAL_OFFSET_TABLE_"

// The names a fixture's reader leaves undefined: the runtime's, and those of the packages it names; and an accessor giving a Float, which no row without its registers compiles (DECISIONS 750 (5)).
var (
	runtimeSymbol = regexp.MustCompile("^canon_bin_[a-z0-9_]+_" + cruntime.BinStamp + "$")
	owned         = regexp.MustCompile("^(own|far|single|trees)_")
	givesFloat    = regexp.MustCompile(`(?m)^(static inline )?(double|float) \w+\(`)
)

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

// CODEGEN.md §8a.12 CBR-13, CBR-11, §8a.8 CS-34, §8a.11 CT-07 (ADR-0031 §9.2 TestCBinSymbols): each fixture's .gen.c compiles warning-free on every reference row, with its texts at -O2 and without at -Os, holds a refusal's text only with them, and leaves undefined only abort on a hosted row, the runtime's stamped names, and the helpers and stamps of the packages it names.
func TestCBinSymbols(t *testing.T) {
	t.Parallel()
	dir, sites := dataTree(t, nil), sitesOf(t, dataProject(t))
	for i, row := range readerRows(t) {
		for _, name := range dataNames {
			if slices.Contains(row.Flags, generalRegsOnly) && givesFloat.Match(dataProject(t).c[name+"/"+name+".gen.h"]) {
				t.Logf("%s: %s gives a Float by value", row.Name, name)
				continue
			}
			for j, flags := range [][]string{{"-O2"}, {"-Os", noText}} {
				t.Run(row.Name+" "+name+strings.Join(flags, ""), func(t *testing.T) {
					t.Parallel()
					src := fmt.Sprintf("%s/%d_%d.c", name, i, j)
					writeInto(t, dir, map[string][]byte{src: []byte("#include \"" + name + ".gen.c\"\n")})
					obj := cc.Object(t, dir, row, src, flags...)
					bad := slices.DeleteFunc(row.Unexpected(cc.UndefinedSymbols(t, obj)), func(s string) bool {
						return s == offsetTable || runtimeSymbol.MatchString(s) || owned.MatchString(s)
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

// CODEGEN.md §8a.12 CBR-13: no compiler makes a reader's stores of zero in a row a call of a string function: those of a dependent value of many define arms, there or absent, on every reference row at -O2 and at -Os; and on each hosted one, the rows whose compiler may, those of the same fill cut in parts, those of an absent record of hundreds of fields and those of the notes a recursive record's level starts with.
func TestCBinNoStringCall(t *testing.T) {
	t.Parallel()
	const (
		armLines = 100 // fewer than the value's
		cutArms  = "cut/" + armsName
	)
	b, dir := bigProject(t), t.TempDir()
	writeInto(t, dir, b.c)
	files, err := cgen.GenerateCut(b.pkg(t, armsName), cEmit(b.pkg(t, armsName)), armLines)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		writeInto(t, dir, map[string][]byte{"cut/" + f.Path: f.Content})
		if f.Path == armsName+".gen.c" && !bytes.Contains(f.Content, []byte("fill_arms_Row_2(")) {
			t.Error("the fill of arms is in one part")
		}
	}
	for _, row := range readerRows(t) {
		sources := []string{armsName + "/" + armsName}
		if row.Hosted {
			sources = append(sources, cutArms, wideName+"/"+wideName, knotName+"/"+knotName)
		}
		for _, src := range sources {
			for _, opt := range []string{"-O2", "-Os"} {
				t.Run(row.Name+" "+src+opt, func(t *testing.T) {
					t.Parallel()
					unit := src + strings.ReplaceAll(row.Name, " ", "_") + opt + ".c"
					writeInto(t, dir, map[string][]byte{unit: []byte("#include \"" + path.Base(src) + ".gen.c\"\n")})
					left := row.Unexpected(cc.UndefinedSymbols(t, cc.Object(t, dir, row, unit, opt)))
					if left = slices.DeleteFunc(left, runtimeSymbol.MatchString); len(left) > 0 {
						t.Errorf("%s leaves %v undefined", src, left)
					}
				})
			}
		}
	}
}

// staticNames are packages whose readers' static names something else holds: nm's a define of its own and the constants of nm.d, whose enum it names; pq's a define of mid, whose enum it names, and the constants of pq.d, which only mid names.
var staticNames = map[string][]byte{
	"project.canon": []byte(fmt.Sprintf(oneProject, "names")),
	"nm/d/d.canon":  []byte(staticConstants("nm.d") + "/// A tide.\nenum Tide { low, high }\n\nemit c { out: \"@out/c/nm_d\", mode: baked }\n"),
	"nm/nm.canon":   []byte(emitting("nm", "import nm.d\n\nenum Word @cpp(defines: \"nm_d_\") { refusals, words }\n\nrecord Leaf {\n  t: d.Tide\n  s: String(..=5)\n}\n\nrecord Row {\n  leaf: Leaf?\n}\n\nlet row: Row = {}\n")),
	"pq/d/d.canon":  []byte(staticConstants("pq.d") + "/// A tide.\nenum Tide { low, high }\n\nemit c { out: \"@out/c/pq_d\", mode: baked }\n"),
	"mid/mid.canon": []byte("/// D.\npackage mid\n\nimport pq.d\n\n/// A side.\nenum Side @cpp(defines: \"pq_d_\") { refusals, words }\n\n/// A record.\nrecord Link {\n  /// A tide.\n  t: d.Tide\n}\n\nemit c { out: \"@out/c/mid\", mode: types }\n"),
	"pq/pq.canon":   []byte(emitting("pq", "import mid\n\nrecord Leaf {\n  side: mid.Side\n  s: String(..=5)\n}\n\nrecord Row {\n  leaf: Leaf?\n}\n\nlet row: Row = {}\n")),
}

// staticConstants is the package name with a constant of each word a reader's static names use.
func staticConstants(name string) string {
	return "/// D.\npackage " + name + "\n\n/// One.\n@c(name: \"plain\")\nconst ONE = 3\n\n/// Another.\n@c(name: \"text\")\nconst TWO = 3\n\n"
}

// CODEGEN.md §3.5 CN-08 (DECISIONS 781 (6)): a reader's static names are none its own package's plan holds, a define among them, and none that of a package whose header its .gen.c includes, an import's or one that import's includes: each source compiles after those defines without a warning, and the constants keep their values.
func TestCBinStaticNames(t *testing.T) {
	t.Parallel()
	src, dir := t.TempDir(), t.TempDir()
	writeInto(t, src, staticNames)
	writeInto(t, dir, built(t, src).c)
	for _, row := range readerRows(t) {
		if !row.Hosted {
			continue
		}
		for name, defines := range map[string]string{"nm": "nm", "pq": "../mid/mid"} { //canon:unordered parallel subtests
			t.Run(row.Name+" "+name, func(t *testing.T) {
				t.Parallel()
				unit := name + "/" + strings.ReplaceAll(row.Name, " ", "_") + ".c"
				writeInto(t, dir, map[string][]byte{unit: fmt.Appendf(nil, "#include \"%[2]s.defines.gen.h\"\n#include \"%[1]s.gen.c\"\nstruct kept { char plain[%[1]s_d_plain == 3 ? 1 : -1], text[%[1]s_d_text == 3 ? 1 : -1]; };\n", name, defines)})
				cc.Object(t, dir, row, unit, "-O2")
			})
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

// staticNamed finds the functions and the objects a .gen.c defines for itself alone.
var staticNamed = regexp.MustCompile(`(?m)^static [^;\n(\[=]*?\b(\w+)(?:\(|\[| =)`)

// CODEGEN.md §9 (its warnings are errors, an unused static function one of them): a data reader holds no static function and no object that nothing else of it names, in the goldens, in the shared program's fixtures and in those too long for a golden.
func TestCBinNoneUnused(t *testing.T) {
	t.Parallel()
	small, big := dataProject(t), bigProject(t)
	texts := map[string][]byte{}
	for _, name := range append(slices.Clone(readNames), probesName) {
		texts[name] = small.c[name+"/"+name+".gen.c"]
	}
	for _, name := range append(slices.Clone(bigNames), armsName, knotName, listsName) {
		texts[name] = big.c[name+"/"+name+".gen.c"]
	}
	for _, name := range slices.Sorted(maps.Keys(texts)) {
		met := map[string]int{}
		for _, word := range cName.FindAllString(string(texts[name]), -1) {
			met[word]++
		}
		found := staticNamed.FindAllSubmatch(texts[name], -1)
		if len(found) == 0 {
			t.Errorf("%s: no static function found", name)
		}
		for _, m := range found {
			if met[string(m[1])] == 1 {
				t.Errorf("%s: nothing names %s", name, m[1])
			}
		}
	}
}

// CODEGEN.md §9, §8a.11 CT-07: a data fixture's .gen.c compiles warning-free at every C standard of §9 by gcc and clang, and its header as C++17 and C++20.
func TestCBinReadStandards(t *testing.T) {
	t.Parallel()
	uses := map[string]string{}
	for _, name := range hostileNames {
		uses[name+"_use.cpp"] = driver(t, "header_use.cpp", name+"/"+name+".gen.h")
	}
	for i, row := range slices.Concat(cc.StandardRows(t), cc.CXXRows(t)) {
		dir := dataTree(t, uses)
		for _, name := range hostileNames {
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
