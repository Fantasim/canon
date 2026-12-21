package cgen_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// calls is a driver's body and the lines it must print.
type calls struct{ body, want strings.Builder }

func (c *calls) str(what, call, want string) {
	fmt.Fprintf(&c.body, "    str(%q, %s);\n", what, call)
	fmt.Fprintf(&c.want, "%s %s\n", what, want)
}

func (c *calls) num(what, call string, want int64) {
	fmt.Fprintf(&c.body, "    num(%q, (long long)(%s));\n", what, call)
	fmt.Fprintf(&c.want, "%s %d\n", what, want)
}

// out calls a helper writing *out and prints its result and *out.
func (c *calls) out(what, typ, call string, hit bool, want int64) {
	fmt.Fprintf(&c.body, "    {\n        %s x;\n        num(%q, (long long)%s);\n        num(%q, (long long)x);\n    }\n", typ, what, fmt.Sprintf(call, "&x"), what+" out")
	fmt.Fprintf(&c.want, "%s %d\n%s %d\n", what, map[bool]int{false: 0, true: 1}[hit], what+" out", want)
}

const missWire = "canon_str_of(\"no such wire\")"

// enumCalls are the helper calls of each enum: ToName, ToWire, FromWire hit and miss, IsRetired, Member, and under @codes ToPosition and FromCode hit and miss, LiveMember for every live member (CS-08, CL-17).
func enumCalls(pl *ir.CNamePlan, e *ir.Enum, c *calls) {
	name := pl.EnumName(e)
	h := func(w string) string { return pl.Helper(name, w) }
	var live []int64
	for i, m := range e.Members {
		v, at := int64(i), fmt.Sprintf("%s %d", e.Name, i)
		if e.Codes != nil {
			v = m.Code
		}
		en := pl.Enumerator(e, m)
		c.str("ToName "+at, h(cruntime.CToName)+"("+en+")", m.Name)
		c.str("ToWire "+at, h(cruntime.CToWire)+"("+en+")", m.Wire)
		c.out("FromWire "+at, name, h(cruntime.CFromWire)+"(canon_str_of("+strconv.Quote(m.Wire)+"), %s)", true, v)
		c.num("IsRetired "+at, h(cruntime.CIsRetired)+"("+en+")", map[bool]int64{false: 0, true: 1}[m.Retired])
		c.num("Member "+at, fmt.Sprintf("%s(%du)", h(cruntime.CMember), i), v)
		if e.Codes != nil {
			c.num("ToPosition "+at, h(cruntime.CToPosition)+"("+en+")", int64(i))
			c.out("FromCode "+at, name, fmt.Sprintf("%s((%s)%d, %%s)", h(cruntime.CFromCode), intType(e.Codes), m.Code), true, v)
		}
		if !m.Retired {
			live = append(live, v)
		}
	}
	c.out("FromWire miss "+e.Name, name, h(cruntime.CFromWire)+"("+missWire+", %s)", false, 0)
	if e.Codes != nil {
		c.out("FromCode miss "+e.Name, name, fmt.Sprintf("%s((%s)%d, %%s)", h(cruntime.CFromCode), intType(e.Codes), absentCode(e)), false, 0)
	}
	for j, v := range live {
		if len(live) < len(e.Members) {
			c.num(fmt.Sprintf("LiveMember %s %d", e.Name, j), fmt.Sprintf("%s(%du)", h(cruntime.CLiveMember), j), v)
		}
	}
}

// absentCode is a code no member of e holds: the smallest from 0.
func absentCode(e *ir.Enum) int64 {
	for c := int64(0); ; c++ {
		if !slices.ContainsFunc(e.Members, func(m *ir.EnumMember) bool { return m.Code == c }) {
			return c
		}
	}
}

func intType(t *ir.TypeRef) string {
	bits, u := t.Bits, "u"
	if bits == 0 {
		bits = 64
	}
	if t.Signed {
		u = ""
	}
	return fmt.Sprintf("%sint%d_t", u, bits)
}

// kindCalls are a variant kind's ToName, ToWire and FromWire (CS-08).
func kindCalls(pl *ir.CNamePlan, v *ir.Variant, c *calls) {
	name := pl.KindName(v)
	for i, cs := range v.Cases {
		at, en := fmt.Sprintf("%s %d", name, i), pl.KindMember(v, cs)
		c.str("ToName "+at, pl.Helper(name, cruntime.CToName)+"("+en+")", cs.Name)
		c.str("ToWire "+at, pl.Helper(name, cruntime.CToWire)+"("+en+")", cs.Wire)
		c.out("FromWire "+at, name, pl.Helper(name, cruntime.CFromWire)+"(canon_str_of("+strconv.Quote(cs.Wire)+"), %s)", true, int64(i))
	}
	c.out("FromWire miss "+name, name, pl.Helper(name, cruntime.CFromWire)+"("+missWire+", %s)", false, 0)
}

// idCalls are a coded id's ToWire, FromWire, IsRetired, ToPosition and FromCode, hits and misses (CS-09, CL-17, CL-18).
func idCalls(pl *ir.CNamePlan, v *ir.Value, c *calls) {
	rec := v.Type.Elem.Named.(*ir.Record)
	set, name := v.Type.Coded, pl.IDName(rec)
	h := func(w string) string { return pl.Helper(name, w) }
	ct := intType(&ir.TypeRef{Bits: set.Bits, Signed: set.Signed})
	most := int64(0)
	for i, key := range set.Keys {
		at, en := fmt.Sprintf("%s %d", name, i), pl.IDMember(rec, key)
		c.str("ToWire "+at, h(cruntime.CToWire)+"("+en+")", key)
		c.out("FromWire "+at, name, h(cruntime.CFromWire)+"(canon_str_of("+strconv.Quote(key)+"), %s)", true, set.Codes[i])
		c.num("IsRetired "+at, h(cruntime.CIsRetired)+"("+en+")", map[bool]int64{false: 0, true: 1}[set.Retired[i]])
		c.num("ToPosition "+at, h(cruntime.CToPosition)+"("+en+")", int64(i))
		c.out("FromCode "+at, name, fmt.Sprintf("%s((%s)%d, %%s)", h(cruntime.CFromCode), ct, set.Codes[i]), true, set.Codes[i])
		most = max(most, set.Codes[i])
	}
	c.out("FromWire miss "+name, name, h(cruntime.CFromWire)+"("+missWire+", %s)", false, 0)
	c.out("FromCode miss "+name, name, fmt.Sprintf("%s((%s)%d, %%s)", h(cruntime.CFromCode), ct, most+1), false, 0)
}

// CODEGEN.md §8a.4 CS-08, CS-09, §8a.2 CL-15-CL-18, §8a.9, §8a.11 CT-13: every helper of every enum, kind and coded id of the fixtures, compiled at C99 by gcc and clang and run, reads what the IR holds: names and wires byte for byte from the pool, FromWire and FromCode hits and misses (false and *out zero), retired bits, Member, LiveMember and ToPosition in declaration order.
func TestHelpersRead(t *testing.T) {
	for _, name := range []string{"enums", "ids", "consts", "defines"} {
		t.Run(name, func(t *testing.T) {
			p := fixturePackage(t, name)
			e := cEmit(p)
			pl, c := ir.PlanCNames(p, e), &calls{}
			for _, ty := range p.Types {
				switch x := ty.(type) {
				case *ir.Enum:
					enumCalls(pl, x, c)
				case *ir.Variant:
					kindCalls(pl, x, c)
				}
			}
			for _, v := range p.Values {
				if v.Type.Kind == types.Table && v.Type.Coded != nil {
					idCalls(pl, v, c)
				}
			}
			files := generate(t, subject{p, e})
			dir := writeFiles(t, files, map[string]string{"helpers_main.c": driver(t, "helpers_main.c", name+".gen.h", c.body.String())})
			for _, row := range hostedC99(t) {
				if got := run(t, dir, row, "helpers_main.c", name+".gen.c"); got != c.want.String() {
					t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, c.want.String())
				}
			}
		})
	}
}
