package cgen_test

import (
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// leafType is a leaf getter's C type (CS-07, CS-15).
func (d *dumper) leafType(t *ir.TypeRef) string {
	switch t.Kind {
	case types.Bool:
		return "bool"
	case types.Int:
		if t.Bits == 0 {
			return "int64_t"
		}
		return fmt.Sprintf("%sint%d_t", map[bool]string{false: "u", true: ""}[t.Signed], t.Bits)
	case types.Duration:
		return "int64_t"
	case types.Float:
		if t.Bits == 32 {
			return "float"
		}
		return "double"
	case types.Enum:
		return d.pl.EnumName(t.Named.(*ir.Enum))
	case types.VariantKind:
		return d.pl.KindName(t.Named.(*ir.Variant))
	case types.Ref:
		if id := d.refID(t); id != "" {
			return id
		}
		if k := d.refKey(t); k != nil {
			return d.leafType(k)
		}
	}
	return "canon_str"
}

// refID is the id enum a ref returns, "" for a ref held by its key (CS-15).
func (d *dumper) refID(t *ir.TypeRef) string {
	r := ir.RefLeaf(*t).Ref
	i := slices.IndexFunc(d.p.Values, func(v *ir.Value) bool {
		return r != nil && r.Coll == types.CollLet && len(r.Path) == 0 && v.Name == r.Value
	})
	if i < 0 || d.p.Values[i].Type.Kind != types.Table {
		return ""
	}
	return d.pl.IDName(d.p.Values[i].Type.Elem.Named.(*ir.Record))
}

// refKey is a keyed list's key field type, nil for a string key.
func (d *dumper) refKey(t *ir.TypeRef) *ir.TypeRef {
	r := ir.RefLeaf(*t).Ref
	i := slices.IndexFunc(d.p.Values, func(v *ir.Value) bool { return r != nil && v.Name == r.Value })
	if i < 0 || d.p.Values[i].Type.KeyedBy == nil {
		return nil
	}
	rec := d.p.Values[i].Type.Elem.Named.(*ir.Record)
	for _, f := range rec.Fields {
		if f.Name == d.p.Values[i].Type.KeyedBy.Name {
			return &f.Type
		}
	}
	return nil
}

// leaf prints a leaf expression x of type t in the dump's form.
func (d *dumper) leaf(t *ir.TypeRef, x string, _ int) string {
	switch t.Kind {
	case types.Bool:
		return fmt.Sprintf("    put((%s) ? \"T\" : \"F\");\n", x)
	case types.Int:
		return fmt.Sprintf("    put_i((long long)(%s));\n", x)
	case types.Duration:
		return fmt.Sprintf("    put_i((long long)(%s)); put(\"ms\");\n", x)
	case types.Float:
		if t.Bits == 32 {
			return fmt.Sprintf("    put_f32(%s);\n", x)
		}
		return fmt.Sprintf("    put_f64(%s);\n", x)
	case types.String:
		return fmt.Sprintf("    put_s(%s);\n", x)
	case types.Enum:
		return "    put(\"#\");\n" + d.position(t.Named.(*ir.Enum), x)
	case types.Ref:
		return "    put(\"@\");\n" + d.refKeyText(t, x)
	case types.LitUnion:
		return d.union(t, x)
	}
	return fmt.Sprintf("    put(\"?leaf%d\");\n", t.Kind)
}

// position prints an enum value's declaration position.
func (d *dumper) position(en *ir.Enum, x string) string {
	if en.Codes != nil {
		return fmt.Sprintf("    put_i((long long)%s(%s));\n", d.pl.Helper(d.pl.EnumName(en), cruntime.CToPosition), x)
	}
	return fmt.Sprintf("    put_i((long long)(%s));\n", x)
}

// refKeyText prints a ref's key: an id's wire key, else its key in its key type.
func (d *dumper) refKeyText(t *ir.TypeRef, x string) string {
	if id := d.refID(t); id != "" {
		return fmt.Sprintf("    put_s(%s(%s));\n", d.pl.Helper(id, cruntime.CToWire), x)
	}
	if k := d.refKey(t); k != nil {
		return d.leaf(k, x, 1)
	}
	return d.leaf(&ir.TypeRef{Kind: types.String}, x, 1)
}

// union prints a literal union's pool string: L and its literal's number, else U and its base read from the wire string.
func (d *dumper) union(t *ir.TypeRef, x string) string {
	s := d.fresh("u")
	var b strings.Builder
	fmt.Fprintf(&b, "    { canon_str %s = %s;\n", s, x)
	for i, lit := range t.Literals {
		fmt.Fprintf(&b, "    if (canon_str_eq(%s, canon_str_of(%q))) put(\"L%d\"); else\n", s, lit, i+1)
	}
	b.WriteString("    { put(\"U\");\n")
	base := t.Elem
	switch {
	case base.Kind == types.Enum:
		en := base.Named.(*ir.Enum)
		m := d.fresh("m")
		fmt.Fprintf(&b, "    { %s %s; (void)%s(%s, &%s); put(\"#\");\n%s    }\n", d.pl.EnumName(en), m, d.pl.Helper(d.pl.EnumName(en), cruntime.CFromWire), s, m, d.position(en, m))
	case base.Kind == types.Ref:
		b.WriteString("    put(\"@\");\n")
		if k := d.refKey(base); k != nil && k.Kind == types.Enum {
			en := k.Named.(*ir.Enum)
			m := d.fresh("m")
			fmt.Fprintf(&b, "    { %s %s; (void)%s(%s, &%s); put(\"#\");\n%s    }\n", d.pl.EnumName(en), m, d.pl.Helper(d.pl.EnumName(en), cruntime.CFromWire), s, m, d.position(en, m))
		} else {
			fmt.Fprintf(&b, "    put_s(%s);\n", s)
		}
	default:
		fmt.Fprintf(&b, "    put_s(%s);\n", s)
	}
	b.WriteString("    } }\n")
	return b.String()
}

// bits prints an enc=bits field: B and each member it holds, in code order (CONFORMANCE.md §9.2).
func (d *dumper) bits(q, getter, args string, t *ir.TypeRef, opt bool) string {
	en := t.Elem.Named.(*ir.Enum)
	order := make([]int, len(en.Members))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return codeKey(en, a) - codeKey(en, b) })
	l, i := d.fresh("l"), d.fresh("i")
	var b strings.Builder
	if opt {
		fmt.Fprintf(&b, "    { canon_list %s; if (!%s(%s, &%s)) put(\"~\"); else {\n", l, getter, args, l)
	} else {
		fmt.Fprintf(&b, "    { canon_list %s = %s(%s); {\n", l, getter, args)
	}
	b.WriteString("    put(\"B\");\n")
	for _, m := range order {
		fmt.Fprintf(&b, "    { uint32_t %s; for (%s = 0u; %s < %s(v, %s); %s++) if (%s(v, %s, %s) == %s) { put(\"#%d,\"); break; } }\n",
			i, i, i, d.pl.Accessor(q, cruntime.CLen), l, i, d.pl.Accessor(q, cruntime.CAt), l, i, d.pl.Enumerator(en, en.Members[m]), m)
	}
	b.WriteString("    } }\n")
	return b.String()
}

// codeKey orders members by their code as an unsigned integer of the code width, as WIRE.md §5.3 writes them.
func codeKey(en *ir.Enum, m int) int {
	c := uint64(en.Members[m].Code)
	if b := en.Codes.Bits; b > 0 && b < 64 {
		c &= 1<<b - 1
	}
	return int(c)
}

const driverText = `#include <stdio.h>
#include <string.h>
#include "%s"

static inline void put(const char *s) { fputs(s, stdout); }
static inline void put_i(long long x) { printf("%%lld", x); }
static inline void put_s(canon_str s) {
    size_t i;
    put("s");
    for (i = 0; i < s.len; i++) printf("%%02x", (unsigned)(unsigned char)s.ptr[i]);
}
static inline void put_f64(double x) {
    uint64_t b;
    if (x == 0) x = 0;
    memcpy(&b, &x, sizeof b);
    printf("f%%016llx", (unsigned long long)b);
}
static inline void put_f32(float x) {
    uint32_t b;
    if (x == 0) x = 0;
    memcpy(&b, &x, sizeof b);
    printf("f%%08lx", (unsigned long)b);
}
static inline int same_float(float a, float b) { return memcmp(&a, &b, sizeof a) == 0; }
static inline int same_double(double a, double b) { return memcmp(&a, &b, sizeof a) == 0; }

%s
int main(void) {
    (void)&put_f32;
    (void)&put_f64;
    (void)&same_float;
    (void)&same_double;
    setvbuf(stdout, NULL, _IONBF, 0);
%s    return 0;
}
`
