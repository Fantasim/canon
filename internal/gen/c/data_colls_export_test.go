package cgen

import (
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// again prints x a second time by print and checks that it reads as first did, which printed from mark a on.
func again(print, what string) string {
	return fmt.Sprintf("    { const size_t b = printed();\n%s    repeats(a, b, %q); }\n", print, "!"+what)
}

// elemType is the C type of a value a cursor gives.
func (d *dataDriver) elemType(t *ir.TypeRef) string { return d.memberType(t) }

// sequence is the function printing the collection of type t at the position met from its handle: through its cursor where it has one, each other accessor then giving the same (CODEGEN.md §8a.6 CS-14, §8a.12 CBS-06).
func (d *dataDriver) sequence(t *ir.TypeRef) string {
	name, q, mask := "seq_"+d.pos, d.pos, d.mask
	if d.shows[name] {
		return name
	}
	d.shows[name] = true
	d.mask = false
	word := func(w string) string { return d.g.pl.Accessor(q, w) }
	isMap := t.Kind == types.Map || t.Kind == types.DepMap
	e := bare(t.Elem)
	cursor := t.Elem.Kind != types.Optional && !d.nothing(e)
	var b strings.Builder
	fmt.Fprintf(&b, "static void %s(const %s *v, %s l) {\n    uint32_t i;\n    size_t a = 0u;\n    (void)a;\n", name, d.typ, handleType(t))
	if cursor {
		fmt.Fprintf(&b, "    canon_cursor cur;\n    %s x;\n    memset(&x, 0x5a, sizeof x);\n    memset(&cur, 0x5a, sizeof cur);\n    %s(v, l, &cur);\n", d.elemType(e), word(cruntime.CBegin))
	}
	if isMap {
		fmt.Fprintf(&b, "    %[1]s k;\n    memset(&k, 0x5a, sizeof k);\n", d.memberType(t.Key))
	}
	open := map[types.Kind]string{types.Map: "M[", types.DepMap: "M[", types.Table: "T["}[t.Kind]
	if open == "" {
		open = "["
	}
	if mask {
		open = "B"
	}
	next := fmt.Sprintf("        if (!%s(v, &cur, &x)) fail(\"!Next\");\n", word(cruntime.CNext))
	if isMap {
		next = fmt.Sprintf("        if (!%s(v, &cur, &k, &x)) fail(\"!Next\");\n", word(cruntime.CNext))
	}
	if !cursor {
		next = ""
	}
	fmt.Fprintf(&b, "    put(%q);\n    for (i = 0u; i < %s(v, l); i++) {\n%s", open, word(cruntime.CLen), next)
	b.WriteString(d.keyOfPair(q, t, cursor))
	b.WriteString("        a = printed();\n" + d.element(q, t, cursor))
	b.WriteString(d.keyed(q, t))
	end := " "
	if mask {
		end = ","
	}
	fmt.Fprintf(&b, "        put(%q);\n    }\n", end)
	if cursor {
		fmt.Fprintf(&b, "    memset(&x, 0x5a, sizeof x);\n%s", strings.Replace(strings.Replace(next, "!", "", 1), "!Next", "!Next past", 1))
	}
	if !mask {
		b.WriteString("    put(\"]\");\n")
	}
	b.WriteString(d.missed(q, t))
	d.pos = q
	d.fns.WriteString(b.String() + "}\n")
	return name
}

// keyOfPair prints a pair's key before =, a table entry's before its retired mark and :, and checks the key's own accessor, and Find of it.
func (d *dataDriver) keyOfPair(q string, t *ir.TypeRef, cursor bool) string {
	word := func(w string) string { return d.g.pl.Accessor(q, w) }
	find := func(key string) string {
		return fmt.Sprintf("        { uint32_t at = 77u; if (!%s(v, l, %s, &at) || at != i) fail(\"!Find\"); }\n", word(cruntime.CFind), key)
	}
	switch t.Kind {
	case types.Table:
		return fmt.Sprintf("        { const canon_str key = %s(v, l, i); put_s(key); if (%s(v, l, i)) put(\"!\"); put(\":\");\n%s        }\n", word(cruntime.CKey), word(cruntime.CRetired), find("key"))
	case types.Map, types.DepMap:
		if !cursor {
			return fmt.Sprintf("        k = %s(v, l, i);\n", word(cruntime.CKeyAt)) + d.member(t.Key, "k") + "        put(\"=\");\n" + find("k")
		}
		return "        a = printed();\n" + d.member(t.Key, "k") + again(fmt.Sprintf("        k = %s(v, l, i);\n", word(cruntime.CKeyAt))+d.member(t.Key, "k"), "KeyAt") + "        put(\"=\");\n" + find("k")
	}
	return ""
}

// element prints value i of a collection: the cursor's x, then what its accessor by index gives, the same; or that alone for a collection without a cursor.
func (d *dataDriver) element(q string, t *ir.TypeRef, cursor bool) string {
	e := bare(t.Elem)
	outer := d.pos
	defer func() { d.pos = outer }()
	if containedKinds[e.Kind] && classOf(e) == nil {
		d.pos = d.g.pl.ElemPosition(q)
	}
	if e.Kind == types.TypeApp {
		return d.branches(q, t)
	}
	at, read := cruntime.CAt, cruntime.CReadAt
	if t.Kind == types.Map || t.Kind == types.DepMap {
		at, read = cruntime.CValueAt, cruntime.CReadValueAt
	}
	out := classOf(e) != nil
	if out {
		at = read
	}
	fn := d.g.pl.Accessor(q, at)
	if d.nothing(e) {
		if t.Elem.Kind != types.Optional {
			return d.member(e, "")
		}
		return fmt.Sprintf("        if (%s(v, l, i)) { put(\"?\");\n%s        } else { put(\"~\"); }\n", fn, d.member(e, ""))
	}
	y := d.fresh("y")
	decl := fmt.Sprintf("        { %[1]s %[2]s; memset(&%[2]s, 0x5a, sizeof %[2]s);\n", d.elemType(e), y)
	print := d.member(e, y)
	first := d.member(e, "x")
	switch {
	case t.Elem.Kind == types.Optional:
		return decl + fmt.Sprintf("        if (%s(v, l, i, &%s)) { put(\"?\");\n%s        } else { put(\"~\");\n%s        } }\n", fn, y, print, d.zero(e, y))
	case out:
		print = fmt.Sprintf("        %s(v, l, i, &%s);\n", fn, y) + print
	default:
		print = fmt.Sprintf("        %s = %s(v, l, i);\n", y, fn) + print
	}
	if out || containedKinds[e.Kind] { // a value that nests without bound is read twice down to a few levels alone, once below
		return "        nesting++;\n" + first + "        if (nesting < 5) {\n" + decl + again(print, at) + "        } }\n        nesting--;\n"
	}
	return first + decl + again(print, at) + d.definedAt(q, t, y) + "        }\n"
}

// definedAt checks the AtValue of a list of a define's keys: the define's value at the key.
func (d *dataDriver) definedAt(q string, t *ir.TypeRef, key string) string {
	if t.Kind != types.List || ir.DefineTarget(*t) == nil || strings.HasSuffix(q, "_"+cruntime.CElem) {
		return ""
	}
	return d.defined(t.Elem, key, fmt.Sprintf("%s(v, l, i)", d.g.pl.Accessor(q, cruntime.CAtValue)), falseText)
}

// branches prints a dependent element, which no list holds as an optional one (E8019): the cursor's, whose arm At<Branch> gives and no other.
func (d *dataDriver) branches(q string, t *ir.TypeRef) string {
	dep, pl := t.Elem.Named.(*ir.Dependent), d.classPlan(t.Elem.Named)
	var b strings.Builder
	b.WriteString(d.arms(t.Elem, "x"))
	for i, br := range dep.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		y := d.fresh("y")
		fmt.Fprintf(&b, "        { %[1]s %[2]s; bool got; memset(&%[2]s, 0x5a, sizeof %[2]s); got = %[3]s(v, l, i, &%[2]s);\n        if (got != ((int)x.branch == %[4]d)) fail(\"!AtBranch\");\n",
			d.memberType(&br.Type), y, d.g.pl.AtBranch(q, br), i)
		fmt.Fprintf(&b, "        if (got) { a = printed();\n%s%s        forget(a); } else {\n%s        } }\n",
			d.leaf(&br.Type, "x.as."+pl.ViewBranchMember(br)), again(d.leaf(&br.Type, y), "AtBranch value"), d.zero(&br.Type, y))
	}
	return b.String()
}

// keyed checks that a keyed list's Find gives element i at its own key.
func (d *dataDriver) keyed(q string, t *ir.TypeRef) string {
	if t.KeyedBy == nil {
		return ""
	}
	key := "x." + d.classPlan(t.Elem.Named).ViewMember(keyField(t))
	return fmt.Sprintf("        { uint32_t at = 77u; if (!%s(v, l, %s, &at) || at != i) fail(\"!Find\"); }\n", d.g.pl.Accessor(q, cruntime.CFind), key)
}

// missed checks Find with keys the collection may not hold: false and the count for one it does not, and the place of an equal key for one it does.
func (d *dataDriver) missed(q string, t *ir.TypeRef) string {
	var key *ir.TypeRef
	switch {
	case t.Kind == types.Table:
		key = &ir.TypeRef{Kind: types.String}
	case t.KeyedBy != nil:
		key = &keyField(t).Type
	case t.Kind == types.Map || t.Kind == types.DepMap:
		key = t.Key
	default:
		return ""
	}
	find, n := d.g.pl.Accessor(q, cruntime.CFind), d.g.pl.Accessor(q, cruntime.CLen)
	typ := d.memberType(key)
	if typ == strType {
		return fmt.Sprintf("    i = 77u;\n    if (%s(v, l, %s, &i) || i != %s(v, l)) fail(\"!Find a miss\");\n", find, absentText, n)
	}
	return fmt.Sprintf("    if (nesting < 5) { int c; for (c = -2; c < 300; c += c < 12 ? 1 : 41) { i = 77u; if (%s(v, l, (%s)c, &i) ? i >= %s(v, l) : i != %s(v, l)) fail(\"!Find a miss\"); } }\n", find, typ, n, n)
}

// cellsOf prints finite method fn's cells from their handle x: its domains, then each cell read by its parameters (CS-20).
func (d *dataDriver) cellsOf(fn *ir.ExportFn, x string) string {
	at, e := d.pos, bare(&fn.Result)
	q := d.g.pl.CellPosition(at, fn)
	defer func() { d.pos = at }()
	d.pos = q
	var b strings.Builder
	b.WriteString(putCellsOpen)
	orders := make([][]int, len(fn.Domains))
	for k, dom := range fn.Domains {
		orders[k] = domainOrder(fn.Params[k], dom)
		b.WriteString(d.domainText(fn.Params[k], dom, orders[k]))
	}
	name := d.g.pl.CellFn(at, fn)
	if classOf(e) != nil {
		name = d.g.pl.ReadCellFn(at, fn)
	}
	for _, combo := range permuted(combos(fn.Domains), orders) {
		args := x + d.paramArgs(fn, combo)
		b.WriteString(d.cell(fn, name, args) + "    put(\" \");\n")
	}
	return b.String() + "    put(\"]\");\n"
}

// cell prints one cell, a stored result without its ?.
func (d *dataDriver) cell(fn *ir.ExportFn, name, args string) string {
	e, optional := bare(&fn.Result), fn.Result.Kind == types.Optional
	switch {
	case d.nothing(e) && optional:
		return fmt.Sprintf("    if (%s(v, %s)) {\n%s    } else { put(\"~\"); }\n", name, args, d.member(e, ""))
	case d.nothing(e):
		return d.member(e, "")
	}
	y := d.fresh("y")
	decl := fmt.Sprintf("    { %[1]s %[2]s; memset(&%[2]s, 0x5a, sizeof %[2]s);\n", d.memberType(e), y)
	switch {
	case optional:
		return decl + fmt.Sprintf("    if (%s(v, %s, &%s)) {\n%s    } else { put(\"~\");\n%s    } }\n", name, args, y, d.member(e, y), d.zero(e, y))
	case classOf(e) != nil:
		return decl + fmt.Sprintf("    %s(v, %s, &%s);\n%s    }\n", name, args, y, d.member(e, y))
	}
	return decl + fmt.Sprintf("    %s = %s(v, %s);\n%s    }\n", y, name, args, d.member(e, y))
}
