package cgen_test

import (
	"fmt"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// dumper writes a C program printing a baked package's values through its getters in DumpValue's format (CT-01).
type dumper struct {
	cuts      map[string][]string
	p         *ir.Package
	pl        *ir.CNamePlan
	recursive map[string]bool
	fns       strings.Builder
	done      map[string]bool
	value     *ir.Value
	container string
	root      string
	rootClass ir.Type
	n         int
}

func newDumper(p *ir.Package, e *ir.Emit, lay *clayout.Package) *dumper {
	d := &dumper{p: p, pl: ir.PlanCNames(p, e), recursive: map[string]bool{}, done: map[string]bool{}}
	d.cuts = map[string][]string{}
	for _, c := range lay.Classes {
		d.recursive[c.Name] = true
		d.cuts[c.Name] = c.Cuts
	}
	return d
}

// source is the driver: a function per position, then main printing each value.
func (d *dumper) source(header string, values []dumpedValue) string {
	var body strings.Builder
	for _, v := range values {
		d.value, d.container, d.root, d.rootClass = v.v, v.container, v.root, nil
		if c := classOf(&v.v.Type); c != nil && d.recursive[c.QName()] {
			d.rootClass = c
		}
		fmt.Fprintf(&body, "    put(\"== %s.%s\\n\");\n", d.p.Name, v.v.Name)
		body.WriteString(d.root0(v))
		body.WriteString("    put(\"\\n\");\n")
	}
	return fmt.Sprintf(driverText, header, d.fns.String(), body.String())
}

// dumpedValue is a value the driver prints: its IR value, container and acquisition, root position.
type dumpedValue struct {
	v                        *ir.Value
	container, acquire, root string
}

func (d *dumper) fresh(s string) string { d.n++; return fmt.Sprintf("%s%d", s, d.n) }

func classOf(t *ir.TypeRef) ir.Type {
	if t.Kind == types.Record || t.Kind == types.Variant {
		return t.Named
	}
	return nil
}

func bare(t *ir.TypeRef) *ir.TypeRef {
	if t.Kind == types.Optional && t.Elem != nil {
		return t.Elem
	}
	return t
}

var contained = []types.Kind{types.Record, types.Variant, types.List, types.Map, types.DepMap, types.Table}

// root0 prints value v from its acquisition: a scalar's getter, a record's or variant's one instance, a collection.
func (d *dumper) root0(v dumpedValue) string {
	t := &v.v.Type
	if t.Kind == types.Optional {
		return fmt.Sprintf("    { %s x; if (%s(&x)) { put(\"?\");\n%s    } else put(\"~\"); }\n", d.leafType(t.Elem), v.acquire, d.leaf(t.Elem, "x", 1))
	}
	if !slices.Contains(contained, t.Kind) {
		return d.leaf(t, v.acquire+"()", 1)
	}
	acq := fmt.Sprintf("    { const %s *v = %s();\n", v.container, v.acquire)
	if c := classOf(t); c != nil {
		return acq + fmt.Sprintf("    %s(v); }\n", d.classFn(v.root, "", c))
	}
	return acq + d.rootColl(v.root, t) + "    }\n"
}

// classFn is the function printing an instance of class c at position pos, its row of type row ("" for none).
func (d *dumper) classFn(pos, row string, c ir.Type) string {
	name := "d_" + pos
	if d.done[name] {
		return name
	}
	d.done[name] = true
	params, args := fmt.Sprintf("const %s *v", d.container), "v"
	if row != "" {
		params, args = params+", "+row+" row", "v, row"
	}
	var b strings.Builder
	fmt.Fprintf(&d.fns, "static void %s(%s);\n", name, params)
	switch x := c.(type) {
	case *ir.Record:
		b.WriteString(d.record(pos, args, x.Fields, x.Methods, 1))
	case *ir.Variant:
		fmt.Fprintf(&b, "    %s k = %s(%s);\n    switch (k) {\n", d.pl.KindName(x), d.pl.Accessor(pos, cruntime.CGetKind), args)
		for i, cs := range x.Cases {
			fmt.Fprintf(&b, "    case %s: put(\"<%d>\");", d.pl.KindMember(x, cs), i)
			if len(cs.Fields) == 0 {
				b.WriteString(" put(\"{}\"); break;\n")
				continue
			}
			q := d.pl.CasePosition(pos, cs)
			fmt.Fprintf(&b, " { %s r; (void)%s(%s, &r);\n", d.pl.Row(q), d.pl.CaseAs(pos, cs), args)
			b.WriteString(d.record(q, "v, r", cs.Fields, cs.Methods, 2))
			b.WriteString("    } break;\n")
		}
		b.WriteString("    default: put(\"?kind\"); }\n")
	}
	b.WriteString(d.readCheck(pos, c, args))
	fmt.Fprintf(&d.fns, "static void %s(%s) {\n%s}\n", name, params, b.String())
	return name
}

// readCheck fills the position's view with Read and compares each member with its getter (CS-20-CS-22): a value, an
// optional one's presence and value through the view's Get<F>, a handle, a cut's row, a dependent value's branch, a
// variant's kind.
func (d *dumper) readCheck(pos string, c ir.Type, args string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "    { %s w; %s(%s, &w);\n", d.pl.ViewName(c), d.pl.Accessor(pos, cruntime.CRead), args)
	switch x := c.(type) {
	case *ir.Record:
		b.WriteString(d.memberChecks(pos, args, "w.", x, x.Fields))
	case *ir.Variant:
		fmt.Fprintf(&b, "    if (w.kind != %s(%s)) put(\"!Rkind\");\n", d.pl.Accessor(pos, cruntime.CGetKind), args)
	}
	b.WriteString("    }\n")
	return b.String()
}

// memberChecks compare a record's view members with its field getters.
func (d *dumper) memberChecks(pos, args, w string, class any, fields []*ir.Field) string {
	var b strings.Builder
	for _, f := range fields {
		t := bare(&f.Type)
		if f.Input != nil || t.Kind == types.Never || f.Enc == types.EncBits {
			continue
		}
		get, member := d.pl.Getter(pos, f, ""), w+d.pl.ViewMember(f)
		cut := classOf(t) != nil && d.recursive[t.Named.QName()] && d.cutOf(class, f)
		switch {
		case t.Kind == types.TypeApp && !f.Optional:
			fmt.Fprintf(&b, "    if (%s.branch != %s(%s)) put(\"!R%s\");\n", member, d.pl.Getter(pos, f, cruntime.CBranch), args, f.Name)
		case t.Kind == types.TypeApp:
		case cut && !f.Optional && t.Named == d.rootClass:
			fmt.Fprintf(&b, "    if (%s.at_ != %s(%s).at_) put(\"!R%s\");\n", member, get, args, f.Name)
		case cut && !f.Optional:
			fmt.Fprintf(&b, "    if (%s.at_ != %s(%s).i_) put(\"!R%s\");\n", member, get, args, f.Name)
		case classOf(t) != nil:
		case !f.Optional:
			typ, _ := d.typed(t, d.pl.FieldPosition(pos, f))
			if t.Kind != types.Float {
				fmt.Fprintf(&b, "    if (!(%s)) put(\"!R%s\");\n", eqText(typ, member, fmt.Sprintf("%s(%s)", get, args)), f.Name)
			}
		default:
			typ, _ := d.typed(t, d.pl.FieldPosition(pos, f))
			fmt.Fprintf(&b, "    { %s x, y; bool a = %s(%s, &x), c = %s(&w, &y); if (a != c || (a && !(%s))) put(\"!R%s\"); }\n",
				typ, get, args, d.pl.ViewGetter(class, f), eqText(typ, "x", "y"), f.Name)
		}
	}
	return b.String()
}

// cutOf reports a field on a cycle of the class graph: its class's component holds the field's class (CL-02).
func (d *dumper) cutOf(class any, f *ir.Field) bool {
	for _, c := range d.cuts[d.qname(class)] {
		if c == f.Name {
			return true
		}
	}
	return false
}

func (d *dumper) qname(class any) string {
	if t, ok := class.(ir.Type); ok {
		return t.QName()
	}
	return ""
}

// record prints a record's or case's fields, then | and its stored results.
func (d *dumper) record(pos, args string, fields []*ir.Field, fns []*ir.ExportFn, depth int) string {
	var b strings.Builder
	b.WriteString("    put(\"{\");\n")
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		b.WriteString(d.field(pos, args, f))
		b.WriteString("    put(\" \");\n")
	}
	first := true
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		if first {
			b.WriteString("    put(\"|\");\n")
			first = false
		}
		b.WriteString(d.storedFn(pos, args, fn))
		b.WriteString("    put(\" \");\n")
	}
	b.WriteString("    put(\"}\");\n")
	return b.String()
}

// field prints one field through its getter: an optional one's none as ~ and its value without ?.
func (d *dumper) field(pos, args string, f *ir.Field) string {
	getter := d.pl.Getter(pos, f, "")
	t := bare(&f.Type)
	if t.Kind == types.Never {
		return "    put(\"~\");\n"
	}
	if t.Kind == types.TypeApp {
		return d.dependent(pos, args, f)
	}
	q := d.pl.FieldPosition(pos, f)
	if f.Enc == types.EncBits {
		return d.bits(q, getter, args, t, f.Optional)
	}
	return d.slot(t, f.Optional, getter, args, q, d.pl.Stored, "")
}

// slot prints the value a getter of type t returns (through its out parameter when opt).
func (d *dumper) slot(t *ir.TypeRef, opt bool, getter, args, q string, _ func(string, *ir.ExportFn) string, _ string) string {
	ctype, show := d.typed(t, q)
	if !opt {
		return show(fmt.Sprintf("%s(%s)", getter, args))
	}
	x := d.fresh("o")
	return fmt.Sprintf("    { %s %s; if (%s(%s, &%s)) {\n%s    } else put(\"~\"); }\n", ctype, x, getter, args, x, show(x))
}

// typed is a value's C type at position q and the statements printing an expression of it.
func (d *dumper) typed(t *ir.TypeRef, q string) (string, func(string) string) {
	t = bare(t)
	c := classOf(t)
	switch {
	case c != nil && c == d.rootClass:
		return "canon_rec", func(x string) string { return d.recView(c, x) }
	case c != nil && d.recursive[c.QName()]:
		s := d.pl.SegmentPosition(d.root, &d.value.Type, c)
		return d.pl.Row(s), func(x string) string { return fmt.Sprintf("    %s(v, %s);\n", d.classFn(s, d.pl.Row(s), c), x) }
	case c != nil:
		return d.pl.Row(q), func(x string) string { return fmt.Sprintf("    %s(v, %s);\n", d.classFn(q, d.pl.Row(q), c), x) }
	case t.Kind == types.Map || t.Kind == types.DepMap:
		return "canon_map", func(x string) string { return d.coll(q, t, x) }
	case slices.Contains(contained, t.Kind):
		return "canon_list", func(x string) string { return d.coll(q, t, x) }
	}
	return d.leafType(t), func(x string) string { return d.leaf(t, x, 1) }
}

// coll prints a collection handle h at position q.
func (d *dumper) coll(q string, t *ir.TypeRef, h string) string {
	l, i := d.fresh("l"), d.fresh("i")
	at := func(word string) string { return d.pl.Accessor(q, word) }
	var b strings.Builder
	fmt.Fprintf(&b, "    { %s %s = %s; uint32_t %s;\n", d.handleType(t), l, h, i)
	switch t.Kind {
	case types.Map, types.DepMap:
		fmt.Fprintf(&b, "    put(\"M[\"); for (%s = 0u; %s < %s(v, %s); %s++) {\n", i, i, at(cruntime.CLen), l, i)
		_, showKey := d.typed(t.Key, "")
		b.WriteString(showKey(fmt.Sprintf("%s(v, %s, %s)", at(cruntime.CKeyAt), l, i)))
		b.WriteString("    put(\"=\");\n")
		b.WriteString(d.elem(q, t.Elem, at(cruntime.CValueAt), fmt.Sprintf("v, %s, %s", l, i)))
		b.WriteString(d.mapCheck(q, t, "v, "+l, i, ""))
	case types.Table:
		fmt.Fprintf(&b, "    put(\"T[\"); for (%s = 0u; %s < %s(v, %s); %s++) {\n", i, i, at(cruntime.CLen), l, i)
		b.WriteString(d.leaf(&ir.TypeRef{Kind: types.String}, fmt.Sprintf("%s(v, %s, %s)", at(cruntime.CKey), l, i), 1))
		fmt.Fprintf(&b, "    if (%s(v, %s, %s)) put(\"!\");\n    put(\":\");\n", at(cruntime.CRetired), l, i)
		b.WriteString(d.elem(q, t.Elem, at(cruntime.CAt), fmt.Sprintf("v, %s, %s", l, i)))
		fmt.Fprintf(&b, "    { uint32_t f; if (!%s(v, %s, %s(v, %s, %s), &f) || f != %s) put(\"!Find\"); }\n", at(cruntime.CFind), l, at(cruntime.CKey), l, i, i)
	default:
		fmt.Fprintf(&b, "    put(\"[\"); for (%s = 0u; %s < %s(v, %s); %s++) {\n", i, i, at(cruntime.CLen), l, i)
		b.WriteString(d.elem(q, t.Elem, at(cruntime.CAt), fmt.Sprintf("v, %s, %s", l, i)))
		if t.KeyedBy != nil {
			b.WriteString(d.keyedCheck(q, t, fmt.Sprintf("%s(v, %s, %s)", at(cruntime.CAt), l, i), l, i))
		}
	}
	b.WriteString("    put(\" \"); }\n    put(\"]\");\n")
	b.WriteString(d.cursorCheck(q, t, l))
	b.WriteString("    }\n")
	return b.String()
}

// cursorCheck walks the collection with Begin and Next: as many steps as Len, a scalar element equal to At's (CS-14).
func (d *dumper) cursorCheck(q string, t *ir.TypeRef, l string) string {
	e := t.Elem
	if e.Kind == types.Optional {
		return ""
	}
	at := func(word string) string { return d.pl.Accessor(q, word) }
	var out string
	switch c := classOf(e); {
	case c != nil:
		out = d.pl.ViewName(c)
	case e.Kind == types.TypeApp:
		out = d.pl.ViewName(e.Named)
	default:
		out, _ = d.typed(e, d.pl.ElemPosition(q))
	}
	n, cur, x := d.fresh("n"), d.fresh("c"), d.fresh("x")
	if t.Kind == types.Map || t.Kind == types.DepMap {
		k, _ := d.typed(t.Key, "")
		return fmt.Sprintf("    { canon_cursor %s; %s %s; %s y; uint32_t %s = 0u; %s(v, %s, &%s); while (%s(v, &%s, &y, &%s)) %s++; if (%s != %s(v, %s)) put(\"!Next\"); }\n",
			cur, out, x, k, n, at(cruntime.CBegin), l, cur, at(cruntime.CNext), cur, x, n, n, at(cruntime.CLen), l)
	}
	cmp := ""
	if classOf(e) == nil && e.Kind != types.TypeApp && !slices.Contains(contained, e.Kind) && e.Kind != types.Float {
		cmp = fmt.Sprintf(" if (!(%s)) put(\"!NextValue\");", eqText(out, x, fmt.Sprintf("%s(v, %s, %s)", at(cruntime.CAt), l, n)))
	}
	return fmt.Sprintf("    { canon_cursor %s; %s %s; uint32_t %s = 0u; %s(v, %s, &%s); while (%s(v, &%s, &%s)) {%s %s++; } if (%s != %s(v, %s)) put(\"!Next\"); }\n",
		cur, out, x, n, at(cruntime.CBegin), l, cur, at(cruntime.CNext), cur, x, cmp, n, n, at(cruntime.CLen), l)
}

// eqText compares two values of C type typ.
func eqText(typ, a, b string) string {
	if typ == "canon_str" {
		return fmt.Sprintf("canon_str_eq(%s, %s)", a, b)
	}
	if typ == "canon_list" || typ == "canon_map" {
		return fmt.Sprintf("%s.at_ == (%s).at_ && %s.n_ == (%s).n_", a, b, a, b)
	}
	return fmt.Sprintf("%s == %s", a, b)
}

func (d *dumper) handleType(t *ir.TypeRef) string {
	if t.Kind == types.Map || t.Kind == types.DepMap {
		return "canon_map"
	}
	return "canon_list"
}

// elem prints an element (or a map's value) of type e through its accessor at args: an optional one as ~ or ?value, a dependent one as D and its arm through At<Branch>.
func (d *dumper) elem(q string, e *ir.TypeRef, accessor, args string) string {
	if e.Kind == types.TypeApp {
		return d.depElem(q, e, args)
	}
	pos := q
	if classOf(bare(e)) == nil && slices.Contains(contained, bare(e).Kind) {
		pos = d.pl.ElemPosition(q)
	}
	ctype, show := d.typed(e, pos)
	if e.Kind != types.Optional {
		return show(fmt.Sprintf("%s(%s)", accessor, args))
	}
	x := d.fresh("o")
	return fmt.Sprintf("    { %s %s; if (%s(%s, &%s)) { put(\"?\");\n%s    } else put(\"~\"); }\n", ctype, x, accessor, args, x, show(x))
}

// depElem prints a dependent element: the arm whose At<Branch> holds.
func (d *dumper) depElem(q string, e *ir.TypeRef, args string) string {
	dep := e.Named.(*ir.Dependent)
	var b strings.Builder
	b.WriteString("    {\n")
	for i, br := range dep.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		x := d.fresh("a")
		ctype, show := d.typed(&br.Type, "")
		fmt.Fprintf(&b, "    { %s %s; if (%s(%s, &%s)) { put(\"D%d\");\n%s    } }\n", ctype, x, d.pl.AtBranch(q, br), args, x, i, show(x))
	}
	b.WriteString("    }\n")
	return b.String()
}

// dependent prints a dependent field: D, its branch and the arm's value, ~ when absent.
func (d *dumper) dependent(pos, args string, f *ir.Field) string {
	dep := f.Type.Named.(*ir.Dependent)
	var b strings.Builder
	br := d.fresh("b")
	if f.Optional {
		fmt.Fprintf(&b, "    { %s %s; if (!%s(%s, &%s)) put(\"~\"); else switch (%s) {\n", d.pl.BranchName(dep), br, d.pl.Getter(pos, f, cruntime.CBranch), args, br, br)
	} else {
		fmt.Fprintf(&b, "    { %s %s = %s(%s); switch (%s) {\n", d.pl.BranchName(dep), br, d.pl.Getter(pos, f, cruntime.CBranch), args, br)
	}
	for i, arm := range dep.Branches {
		if arm.Type.Kind == types.Never {
			continue
		}
		x := d.fresh("a")
		ctype, show := d.typed(&arm.Type, "")
		fmt.Fprintf(&b, "    case %d: { %s %s; if (!%s(%s, &%s)) put(\"?arm\");\n    put(\"D%d\");\n%s    } break;\n", i, ctype, x, d.pl.Getter(pos, f, ir.BranchAs(arm)), args, x, i, show(x))
	}
	b.WriteString("    default: put(\"?branch\"); } }\n")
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

// storedFn prints a stored result, or a finite method's lookup F[domains; cells].
func (d *dumper) storedFn(pos, args string, fn *ir.ExportFn) string {
	name := d.pl.Stored(pos, fn)
	if len(fn.Params) == 0 {
		return d.slot(&fn.Result, fn.Result.Kind == types.Optional, name, args, d.pl.StoredPosition(pos, fn), nil, "")
	}
	var b strings.Builder
	b.WriteString("    put(\"F[\");\n")
	for _, dom := range fn.Domains {
		fmt.Fprintf(&b, "    put(\"%d;\");\n", len(dom))
	}
	for _, combo := range combos(fn.Domains) {
		call := args
		for k, p := range fn.Params {
			call += ", " + d.paramValue(p, combo[k])
		}
		b.WriteString(d.slot(&fn.Result, fn.Result.Kind == types.Optional, name, call, d.pl.CellPosition(pos, fn), nil, ""))
		b.WriteString("    put(\" \");\n")
	}
	b.WriteString("    put(\"]\");\n")
	return b.String()
}

// combos are the cells' parameter ordinals in domain order, the first parameter slowest (CODEGEN.md §5.10).
func combos(doms [][]value.Value) [][]int {
	out := [][]int{{}}
	for _, dom := range doms {
		var next [][]int
		for _, c := range out {
			for k := range dom {
				next = append(next, append(slices.Clone(c), k))
			}
		}
		out = next
	}
	return out
}

func (d *dumper) paramValue(p *ir.Param, k int) string {
	if p.Type.Kind == types.Bool {
		return map[bool]string{false: "false", true: "true"}[k == 1]
	}
	en := p.Type.Named.(*ir.Enum)
	return d.pl.Enumerator(en, en.Members[k])
}

// rootColl prints a value's own rows: a list's elements, a table's entries, a map's pairs.
func (d *dumper) rootColl(root string, t *ir.TypeRef) string {
	at := func(word string) string { return d.pl.Accessor(root, word) }
	i := d.fresh("i")
	var b strings.Builder
	fmt.Fprintf(&b, "    { uint32_t %s;\n", i)
	switch t.Kind {
	case types.Map, types.DepMap:
		fmt.Fprintf(&b, "    put(\"M[\"); for (%s = 0u; %s < %s(v); %s++) {\n", i, i, at(cruntime.CLen), i)
		_, showKey := d.typed(t.Key, "")
		b.WriteString(showKey(fmt.Sprintf("%s(v, %s)", at(cruntime.CKeyAt), i)))
		b.WriteString("    put(\"=\");\n")
		b.WriteString(d.elem(root, t.Elem, at(cruntime.CValueAt), "v, "+i))
	case types.Table:
		r := d.fresh("r")
		fmt.Fprintf(&b, "    put(\"T[\"); for (%s = 0u; %s < %s(v); %s++) { %s %s = %s(v, %s);\n", i, i, at(cruntime.CLen), i, d.pl.Row(root), r, at(cruntime.CAt), i)
		b.WriteString(d.leaf(&ir.TypeRef{Kind: types.String}, fmt.Sprintf("%s(v, %s)", at(cruntime.CKey), r), 1))
		fmt.Fprintf(&b, "    if (%s(v, %s)) put(\"!\");\n    put(\":\");\n", at(cruntime.CRetired), r)
		fmt.Fprintf(&b, "    %s(v, %s);\n", d.classFn(root, d.pl.Row(root), t.Elem.Named), r)
		b.WriteString(d.tableChecks(root, t, r))
	default:
		fmt.Fprintf(&b, "    put(\"[\"); for (%s = 0u; %s < %s(v); %s++) {\n", i, i, at(cruntime.CLen), i)
		b.WriteString(d.elem(root, t.Elem, at(cruntime.CAt), "v, "+i))
		if t.KeyedBy != nil {
			b.WriteString(d.keyedCheck(root, t, fmt.Sprintf("%s(v, %s)", at(cruntime.CAt), i), "", ""))
		}
	}
	if t.Kind == types.Map || t.Kind == types.DepMap {
		b.WriteString(d.mapCheck(root, t, "v", i, fmt.Sprintf("%s(v)", at(cruntime.CLen))))
	}
	b.WriteString("    put(\" \"); }\n    put(\"]\"); }\n")
	if t.Kind == types.Map && t.Key.Kind == types.String {
		fmt.Fprintf(&b, "    { uint32_t f; if (%s(v, canon_str_of(\"\\001no such key\"), &f) || f != %s(v)) put(\"!Miss\"); }\n", at(cruntime.CFind), at(cruntime.CLen))
	}
	return b.String()
}

// tableChecks are a table entry's lookups (CS-10): Find of its key, Get of its id, FindBy<F> of each @stable field, each giving its row back, and a miss after the last entry.
func (d *dumper) tableChecks(root string, t *ir.TypeRef, r string) string {
	at := func(word string) string { return d.pl.Accessor(root, word) }
	row := d.pl.Row(root)
	var b strings.Builder
	fmt.Fprintf(&b, "    { %s f; if (!%s(v, %s(v, %s), &f) || f.i_ != %s.i_) put(\"!Find\"); }\n", row, at(cruntime.CFind), at(cruntime.CKey), r, r)
	fmt.Fprintf(&b, "    if (%s(v, %s(v, %s)).i_ != %s.i_) put(\"!Get\");\n", at(cruntime.CGet), at(cruntime.CGetID), r, r)
	fmt.Fprintf(&b, "    { %s f; if (%s(v, canon_str_of(\"\\001no such key\"), &f) || f.i_ != 0u) put(\"!Miss\"); }\n", row, at(cruntime.CFind))
	rec := t.Elem.Named.(*ir.Record)
	code, coded := ir.CodeField(d.value)
	for k, f := range rec.Fields {
		if !f.Stable || f.Optional || coded && k == code {
			continue
		}
		fmt.Fprintf(&b, "    { %s f; if (!%s(v, %s(v, %s), &f) || f.i_ != %s.i_) put(\"!FindBy\"); }\n", row, d.pl.FindByName(d.value, f), d.pl.Getter(root, f, ""), r, r)
	}
	return b.String()
}

// keyedCheck is a keyed list element's Find by its key field (CS-10, CS-14): at the root, its row back; in a row, its index.
func (d *dumper) keyedCheck(q string, t *ir.TypeRef, elemRow, handle, i string) string {
	rec := t.Elem.Named.(*ir.Record)
	var key *ir.Field
	for _, f := range rec.Fields {
		if f.Name == t.KeyedBy.Name {
			key = f
		}
	}
	pos := q
	if d.recursive[rec.QName()] {
		pos = d.pl.SegmentPosition(d.root, &d.value.Type, rec)
	}
	getKey := fmt.Sprintf("%s(v, %s)", d.pl.Getter(pos, key, ""), elemRow)
	if handle == "" {
		return fmt.Sprintf("    { %s f; if (!%s(v, %s, &f) || f.i_ != (%s).i_) put(\"!Find\"); }\n", d.pl.Row(q), d.pl.Accessor(q, cruntime.CFind), getKey, elemRow)
	}
	return fmt.Sprintf("    { uint32_t f; if (!%s(v, %s, %s, &f) || f != %s) put(\"!Find\"); }\n", d.pl.Accessor(q, cruntime.CFind), handle, getKey, i)
}

// mapCheck is a map pair's Find of its key: its index back (CS-14).
func (d *dumper) mapCheck(q string, t *ir.TypeRef, args, i, _ string) string {
	return fmt.Sprintf("    { uint32_t f; if (!%s(%s, %s(%s, %s), &f) || f != %s) put(\"!Find\"); }\n", d.pl.Accessor(q, cruntime.CFind), args, d.pl.Accessor(q, cruntime.CKeyAt), args, i, i)
}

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

%s
int main(void) {
    (void)&put_f32;
    (void)&put_f64;
    setvbuf(stdout, NULL, _IONBF, 0);
%s    return 0;
}
`

// recView prints a canon_rec h of class c, the value's own class or another recursive class, through ReadRec and its
// view (DECISIONS 750 (4)).
func (d *dumper) recView(c ir.Type, h string) string {
	pos := d.root
	if c != d.rootClass {
		pos = d.pl.SegmentPosition(d.root, &d.value.Type, c)
	}
	return fmt.Sprintf("    { %s y; %s(v, %s, &y); %s(v, &y); }\n", d.pl.ViewName(c), d.pl.Accessor(pos, cruntime.CReadRec), h, d.viewFn(c))
}

// viewFn is the function printing a view of record c: its values, optional ones through the view's Get<F>, its cuts
// through recView; any other member prints a marker the comparison fails on.
func (d *dumper) viewFn(c ir.Type) string {
	view := d.pl.ViewName(c)
	name := "dv_" + view
	if d.done[name] {
		return name
	}
	d.done[name] = true
	fmt.Fprintf(&d.fns, "static void %s(const %s *v, const %s *w);\n", name, d.container, view)
	var b strings.Builder
	r, ok := c.(*ir.Record)
	if !ok || slices.ContainsFunc(r.Methods, func(fn *ir.ExportFn) bool { return fn.Kind != ir.FnTranslated }) {
		b.WriteString("    put(\"?view\");\n")
	} else {
		b.WriteString("    put(\"{\");\n")
		for _, f := range r.Fields {
			b.WriteString(d.viewMember(r, f))
			b.WriteString("    put(\" \");\n")
		}
		b.WriteString("    put(\"}\");\n")
	}
	fmt.Fprintf(&d.fns, "static void %s(const %s *v, const %s *w) {\n    (void)v;\n%s}\n", name, d.container, view, b.String())
	return name
}

// viewMember prints one member of a view.
func (d *dumper) viewMember(r *ir.Record, f *ir.Field) string {
	t := bare(&f.Type)
	member := "w->" + d.pl.ViewMember(f)
	cut := d.cutOf(r, f) && classOf(t) != nil
	var ctype string
	var show func(string) string
	switch {
	case cut:
		ctype, show = "canon_rec", func(x string) string { return d.recView(t.Named, x) }
	case slices.Contains(contained, t.Kind) || t.Kind == types.TypeApp:
		return "    put(\"?view\");\n"
	default:
		ctype, show = d.leafType(t), func(x string) string { return d.leaf(t, x, 1) }
	}
	if !f.Optional {
		return show(member)
	}
	return fmt.Sprintf("    { %s x; if (%s(w, &x)) {\n%s    } else put(\"~\"); }\n", ctype, d.pl.ViewGetter(r, f), show("x"))
}
