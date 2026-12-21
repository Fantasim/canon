package cgen_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// CODEGEN.md §8a.4 CS-07, CS-08, §3.4 CN-07: each constant macro of the consts fixture, compiled at C99 by gcc and clang and run, reads back its Canon value: an integer or a Duration's milliseconds, a float bit for bit, a Bool, a string's bytes with its embedded NUL, its length being sizeof(pfx_NAME) - 1.
func TestConstantsReadBack(t *testing.T) {
	p := fixturePackage(t, "consts")
	e := cEmit(p)
	pl := ir.PlanCNames(p, e)
	var calls, want strings.Builder
	for _, c := range p.Consts {
		name := pl.ConstName(c)
		switch v := c.V.(type) {
		case *value.Int:
			fmt.Fprintf(&calls, "    i64(%q, %s);\n", c.Name, name)
			fmt.Fprintf(&want, "%s %d\n", c.Name, v.V)
		case *value.Dur:
			fmt.Fprintf(&calls, "    i64(%q, %s);\n", c.Name, name)
			fmt.Fprintf(&want, "%s %d\n", c.Name, v.Ms)
		case *value.Float:
			fmt.Fprintf(&calls, "    f64(%q, %s);\n", c.Name, name)
			fmt.Fprintf(&want, "%s %016x\n", c.Name, math.Float64bits(v.V))
		case *value.Bool:
			fmt.Fprintf(&calls, "    flag(%q, %s);\n", c.Name, name)
			fmt.Fprintf(&want, "%s %d\n", c.Name, map[bool]int{false: 0, true: 1}[v.V])
		case *value.Str:
			fmt.Fprintf(&calls, "    str(%q, %s, sizeof(%s) - 1);\n", c.Name, name, name)
			fmt.Fprintf(&want, "%s %d%s\n", c.Name, len(v.V), hexBytes(v.V))
		}
	}
	files := generate(t, subject{p, e})
	dir := writeFiles(t, files, map[string]string{"consts_main.c": driver(t, "consts_main.c", "consts.gen.h", calls.String())})
	for _, row := range hostedC99(t) {
		if got := run(t, dir, row, "consts_main.c"); got != want.String() {
			t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, want.String())
		}
	}
}

func hexBytes(s string) string {
	var b strings.Builder
	for i := range len(s) {
		fmt.Fprintf(&b, " %02x", s[i])
	}
	return b.String()
}

// CODEGEN.md §8a.4 CS-08: an enum and a variant kind constant are their enumerators.
func TestEnumConstantsAreEnumerators(t *testing.T) {
	p := fixturePackage(t, "consts")
	e := cEmit(p)
	pl := ir.PlanCNames(p, e)
	header := fileOf(t, generate(t, subject{p, e}), ".gen.h")
	for _, c := range p.Consts {
		var want string
		switch v := c.V.(type) {
		case *value.Member:
			en := c.Type.Named.(*ir.Enum)
			want = pl.Enumerator(en, en.Members[v.Index])
		case *value.CaseKind:
			va := c.Type.Named.(*ir.Variant)
			want = pl.KindMember(va, va.Cases[v.Index])
		default:
			continue
		}
		if line := "#define " + pl.ConstName(c) + " " + want + "\n"; !strings.Contains(header, line) {
			t.Errorf("no line %q", line)
		}
	}
	if c := p.Consts[0]; c.Type.Kind != types.Int {
		t.Fatalf("the fixture's first constant is %v", c.Type.Kind)
	}
}
