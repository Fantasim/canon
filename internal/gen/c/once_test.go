package cgen_test

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// defined finds an array's definition in a .gen.c: static or not, its element type, its name and its elements.
var defined = regexp.MustCompile(`(?m)^(static )?const ([a-z0-9_ ]+) (\w+)\[\d+\] = \{\n([^}]*)\};`)

// arrayOwner cuts an array's name down to its block's (CN-03).
var arrayOwner = regexp.MustCompile(`_\d+_L[0-9a-f]{16}$`)

// repeats are the arrays of src that DECISIONS 766 (4) has written once: equal in element type and elements to an earlier
// one of their block, or static as the earlier one is.
func repeats(src string) []string {
	type array struct {
		static bool
		name   string
	}
	var out []string
	seen := map[string][]array{}
	for _, m := range defined.FindAllStringSubmatch(src, -1) {
		a, data := array{m[1] != "", m[3]}, m[2]+"\n"+m[4]
		for _, b := range seen[data] {
			if a.static && b.static || arrayOwner.ReplaceAllString(a.name, "") == arrayOwner.ReplaceAllString(b.name, "") {
				out = append(out, a.name+" repeats "+b.name)
				break
			}
		}
		seen[data] = append(seen[data], a)
	}
	return out
}

// DECISIONS 766 (4): in every fixture's and example's .gen.c, under both header modes, no two arrays of one block and no two static arrays are equal in element type and bytes.
func TestEqualArraysOnce(t *testing.T) {
	for _, s := range subjects(t) {
		for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
			e := *s.e
			e.CHeader = header
			for _, r := range repeats(fileOf(t, generate(t, subject{s.p, &e}), ".gen.c")) {
				t.Errorf("%s%s: %s", s.p.Name, headerNames[header], r)
			}
		}
	}
}

// oneEnum is a hand-built enum whose members' names are their wires, the second member retired.
func oneEnum(name string, members ...string) *ir.Enum {
	e := &ir.Enum{Pkg: "hand", Name: name}
	for i, m := range members {
		e.Members = append(e.Members, &ir.EnumMember{Name: m, Wire: m, Index: i, Retired: i == 1})
	}
	return e
}

// DECISIONS 757, 766 (4): two enums' equal retired bitmaps are one array of .gen.c, the second's helpers reading the first's; an enum's header block, its stamp included, is the one it has alone in its package.
func TestSharedArraysKeepStamps(t *testing.T) {
	a, b := oneEnum("Alpha", "aa", "bbbb", "cc"), oneEnum("Beta", "dddd", "e", "ffffff")
	both := handPackage(a)
	both.Types = append(both.Types, b)
	files := generate(t, subject{both, handEmit(ir.ModeTypes)})
	src, header := fileOf(t, files, ".gen.c"), fileOf(t, files, ".gen.h")
	bitmaps := 0
	for _, m := range defined.FindAllStringSubmatch(src, -1) {
		if m[2] != "uint64_t" {
			continue
		}
		bitmaps++
		if n := strings.Count(src, m[3]); n < 1+2*2 { // its definition, then IsRetired and LiveMember of each enum
			t.Errorf("%s is read %d times", m[3], n-1)
		}
	}
	if bitmaps != 1 {
		t.Errorf("%d bitmaps, want 1:\n%s", bitmaps, src)
	}
	for _, e := range []*ir.Enum{a, b} {
		alone, err := cgen.DeclaredBlocks(handPackage(e), handEmit(ir.ModeTypes))
		if err != nil {
			t.Fatal(err)
		}
		if len(alone) != 1 || !strings.Contains(header, alone[0]) {
			t.Errorf("%s's block is not the one it has alone:\n%v\nin:\n%s", e.Name, alone, header)
		}
	}
}

// poolOf is the pool a .gen.c defines.
func poolOf(t *testing.T, src string) string {
	t.Helper()
	for _, m := range defined.FindAllStringSubmatch(src, -1) {
		if !strings.HasSuffix(m[3], "_pool") {
			continue
		}
		var out []byte
		for _, x := range strings.FieldsFunc(m[4], func(r rune) bool { return strings.ContainsRune(", \n", r) }) {
			n, err := strconv.ParseUint(x, 0, 8)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, byte(n))
		}
		return string(out)
	}
	t.Fatal("no pool")
	return ""
}

// strList is a hand-built list of strings and its type.
func strList(ss ...string) (ir.TypeRef, *value.List) {
	l := &value.List{T: &types.ListType{Elem: types.StringType}}
	for _, s := range ss {
		l.Elems = append(l.Elems, &value.Str{V: s})
	}
	return ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.String}}, l
}

// DECISIONS 757, 766 (3), CODEGEN.md §8a.2 CL-15: the pool of an emit c { values: [kept] } holds the type blocks' strings, then those of kept and of the constants, and none of a value it does not select; no values: selects them all.
func TestSelectedPool(t *testing.T) {
	list, kept := strList("kept words", "kept")
	_, dropped := strList("a dropped string", "words")
	_, constant := strList("constant")
	p := handPackage(oneEnum("Alpha", "aa", "bbbb"), &ir.Const{Name: "WORDS", Type: list, V: constant})
	p.Values = []*ir.Value{{Name: "kept", Type: list, V: kept}, {Name: "dropped", Type: list, V: dropped, Order: 1}}
	for _, c := range []struct {
		values []string
		want   string
	}{
		{nil, "aabbbba dropped stringconstantkeptkept words"},
		{[]string{"kept"}, "aabbbbconstantkeptkept words"},
		{[]string{}, "aabbbbconstant"},
	} {
		e := handEmit(ir.ModeBaked)
		e.Values = c.values
		if got := poolOf(t, fileOf(t, generate(t, subject{p, e}), ".gen.c")); got != c.want {
			t.Errorf("values %v: pool %q, want %q", c.values, got, c.want)
		}
	}
}

// CODEGEN.md §8a.3 CS-04 rules 1 and 2, DECISIONS 757, 766 (3): every baked fixture's type blocks are the same bytes whichever one value its emit selects.
func TestSelectionKeepsTypeBlocks(t *testing.T) {
	for _, p := range bakedPackages(t) {
		blocks, err := cgen.DeclaredBlocks(p, cEmit(p))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range p.Values {
			e := *cEmit(p)
			e.Values = []string{v.Name}
			header := fileOf(t, generate(t, subject{p, &e}), ".gen.h")
			if i := slices.IndexFunc(blocks, func(b string) bool { return !strings.Contains(header, b) }); i >= 0 {
				t.Errorf("%s values: [%s]: a type block moved:\n%s", p.Name, v.Name, blocks[i])
			}
		}
	}
}

// CODEGEN.md §8a.11 CT-01, DECISIONS 766 (3): under an emit selecting every other value, each selected value of every baked fixture, read through C in both header modes, is DumpValue's.
func TestSelectedValuesRead(t *testing.T) {
	for _, p := range bakedPackages(t) {
		m, _ := ir.DataMethods(p)
		names, want := []string{}, "" // no name selects none: a nil selection is every value
		for i, v := range p.Values {
			if i%2 == 1 {
				names = append(names, v.Name)
				want += "== " + p.Name + "." + v.Name + "\n" + binwire.DumpValue(p, &v.Type, v.V, m) + "\n"
			}
		}
		for _, header := range bothHeaders {
			t.Run(p.Name+headerNames[header], func(t *testing.T) {
				t.Parallel()
				e := *cEmit(p)
				e.CHeader, e.Values = header, names
				files := generate(t, subject{p, &e})
				drv, err := cgen.DriverSource(p, &e)
				if err != nil {
					t.Fatal(err)
				}
				dir := writeFiles(t, append(files, drv...), nil)
				for _, row := range hostedC99(t) {
					if got := run(t, dir, row, drv[0].Path, lastOf(p)+".gen.c"); got != want {
						t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, want)
					}
				}
			})
		}
	}
}
