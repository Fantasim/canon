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
	imports   map[string]*ir.PackageRef
	self      string
}

func newDumper(p *ir.Package, e *ir.Emit, lay *clayout.Package) *dumper {
	d := &dumper{p: p, pl: ir.PlanCNames(p, e), recursive: map[string]bool{}, done: map[string]bool{}, imports: map[string]*ir.PackageRef{}}
	for _, ref := range p.Imports {
		d.imports[ref.Name] = ref
		if ref.Package == nil {
			continue
		}
		if owner, err := clayout.Layout(ref.Package); err == nil { // an import's recursive classes are its own (CL-02)
			lay = &clayout.Package{Classes: append(slices.Clone(lay.Classes), owner.Classes...)}
		}
	}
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
		d.value, d.container, d.root, d.rootClass, d.self = v.v, v.container, v.root, nil, "v"
		if v.bare {
			d.self = ""
		}
		if c := classOf(&v.v.Type); c != nil && d.recursive[c.QName()] {
			d.rootClass = c
		}
		fmt.Fprintf(&body, "    put(\"== %s.%s\\n\");\n", d.p.Name, v.v.Name)
		body.WriteString(d.root0(v))
		body.WriteString("    put(\"\\n\");\n")
	}
	return fmt.Sprintf(driverText, header, d.fns.String(), body.String())
}

// dumpedValue is a value the driver prints: its IR value, container and acquisition, root position; a list or map
// constant's accessors take no container (bare); a lookup's cells, or one of its faults, are read through fn (CS-25, CS-26).
type dumpedValue struct {
	v                        *ir.Value
	container, acquire, root string
	bare                     bool
	fn                       *ir.ExportFn
	fault                    *fault
}

// arg is the arguments of a call on the value: the container, then rest; rest alone for a constant (CS-08).
func (d *dumper) arg(rest string) string {
	switch {
	case d.self == "":
		return rest
	case rest == "":
		return d.self
	}
	return d.self + ", " + rest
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
	switch {
	case v.fault != nil:
		return d.faultCall(v.fn, v.fault)
	case v.fn != nil:
		return d.lookup(v)
	case v.bare:
		return "    {\n" + d.rootColl(v.root, &v.v.Type) + "    }\n"
	}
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
		fmt.Fprintf(&b, "    %s k = %s(%s);\n    switch (k) {\n", d.KindName(x), d.pl.Accessor(pos, cruntime.CGetKind), args)
		for i, cs := range x.Cases {
			fmt.Fprintf(&b, "    case %s: put(\"<%d>\");", d.KindMember(x, cs), i)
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
		fmt.Fprintf(&b, "    { %s %s; if (!%s(%s, &%s)) put(\"~\"); else switch (%s) {\n", d.BranchName(dep), br, d.pl.Getter(pos, f, cruntime.CBranch), args, br, br)
	} else {
		fmt.Fprintf(&b, "    { %s %s = %s(%s); switch (%s) {\n", d.BranchName(dep), br, d.pl.Getter(pos, f, cruntime.CBranch), args, br)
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

// storedFn prints a stored result, or a finite method's lookup F[domains; cells].
func (d *dumper) storedFn(pos, args string, fn *ir.ExportFn) string {
	name := d.pl.Stored(pos, fn)
	if len(fn.Params) == 0 {
		return d.slot(&fn.Result, fn.Result.Kind == types.Optional, name, args, d.pl.StoredPosition(pos, fn), nil, "")
	}
	var b strings.Builder
	b.WriteString("    put(\"F[\");\n")
	orders := make([][]int, len(fn.Domains))
	for k, dom := range fn.Domains {
		orders[k] = domainOrder(fn.Params[k], dom)
		if fn.Params[k].Type.Kind != types.Ref {
			fmt.Fprintf(&b, "    put(\"%d;\");\n", len(dom))
			continue
		}
		for _, i := range orders[k] { // a ref's domain is its keys in increasing key order (BINARY.md §4.12)
			fmt.Fprintf(&b, "    put_s(canon_str_of(%q)); put(\",\");\n", dom[i].(*value.Ref).Key.Text())
		}
		b.WriteString("    put(\";\");\n")
	}
	for _, combo := range permuted(combos(fn.Domains), orders) {
		call := args
		for k, p := range fn.Params {
			call += ", " + d.paramValue(p, combo[k], fn.Domains[k])
		}
		b.WriteString(d.slot(&fn.Result, fn.Result.Kind == types.Optional, name, call, d.pl.CellPosition(pos, fn), nil, ""))
		b.WriteString("    put(\" \");\n")
	}
	b.WriteString("    put(\"]\");\n")
	return b.String()
}

// domainOrder is the order the dump writes a domain in: a ref's by increasing key (BINARY.md §4.12).
func domainOrder(p *ir.Param, dom []value.Value) []int {
	out := make([]int, len(dom))
	for i := range out {
		out[i] = i
	}
	if p.Type.Kind == types.Ref {
		slices.SortFunc(out, func(a, b int) int {
			return strings.Compare(dom[a].(*value.Ref).Key.Text(), dom[b].(*value.Ref).Key.Text())
		})
	}
	return out
}

// permuted are combos with each parameter's ordinal taken through its order, the first parameter slowest.
func permuted(cs [][]int, orders [][]int) [][]int {
	out := make([][]int, len(cs))
	for i, c := range cs {
		out[i] = make([]int, len(c))
		for k, x := range c {
			out[i][k] = orders[k][x]
		}
	}
	return out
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

// paramValue is the k-th value of a parameter's domain as C writes it (CODEGEN.md §5.10).
func (d *dumper) paramValue(p *ir.Param, k int, dom []value.Value) string {
	switch p.Type.Kind {
	case types.Bool:
		return map[bool]string{false: "false", true: "true"}[k == 1]
	case types.Int:
		return cInt(dom[k].(*value.Int).V)
	case types.Ref:
		r := ir.RefLeaf(p.Type).Ref
		return d.planOf(r.Pkg).IDMember(d.tableOf(r).Type.Elem.Named.(*ir.Record), dom[k].(*value.Ref).Key.Text())
	}
	en := p.Type.Named.(*ir.Enum)
	return d.Enumerator(en, en.Members[k])
}

// rootColl prints a value's own rows: a list's elements, a table's entries, a map's pairs.
func (d *dumper) rootColl(root string, t *ir.TypeRef) string {
	at := func(word string) string { return d.pl.Accessor(root, word) }
	i := d.fresh("i")
	var b strings.Builder
	fmt.Fprintf(&b, "    { uint32_t %s;\n", i)
	switch t.Kind {
	case types.Map, types.DepMap:
		fmt.Fprintf(&b, "    put(\"M[\"); for (%s = 0u; %s < %s(%s); %s++) {\n", i, i, at(cruntime.CLen), d.arg(""), i)
		_, showKey := d.typed(t.Key, "")
		b.WriteString(showKey(fmt.Sprintf("%s(%s)", at(cruntime.CKeyAt), d.arg(i))))
		b.WriteString("    put(\"=\");\n")
		b.WriteString(d.elem(root, t.Elem, at(cruntime.CValueAt), d.arg(i)))
	case types.Table:
		r := d.fresh("r")
		fmt.Fprintf(&b, "    put(\"T[\"); for (%s = 0u; %s < %s(v); %s++) { %s %s = %s(v, %s);\n", i, i, at(cruntime.CLen), i, d.pl.Row(root), r, at(cruntime.CAt), i)
		b.WriteString(d.leaf(&ir.TypeRef{Kind: types.String}, fmt.Sprintf("%s(v, %s)", at(cruntime.CKey), r), 1))
		fmt.Fprintf(&b, "    if (%s(v, %s)) put(\"!\");\n    put(\":\");\n", at(cruntime.CRetired), r)
		fmt.Fprintf(&b, "    %s(v, %s);\n", d.classFn(root, d.pl.Row(root), t.Elem.Named), r)
		b.WriteString(d.tableChecks(root, t, r))
	default:
		fmt.Fprintf(&b, "    put(\"[\"); for (%s = 0u; %s < %s(%s); %s++) {\n", i, i, at(cruntime.CLen), d.arg(""), i)
		b.WriteString(d.elem(root, t.Elem, at(cruntime.CAt), d.arg(i)))
		if t.KeyedBy != nil {
			b.WriteString(d.keyedCheck(root, t, fmt.Sprintf("%s(v, %s)", at(cruntime.CAt), i), "", ""))
		}
	}
	if t.Kind == types.Map || t.Kind == types.DepMap {
		b.WriteString(d.mapCheck(root, t, d.arg(""), i, ""))
	}
	b.WriteString("    put(\" \"); }\n    put(\"]\"); }\n")
	if t.Kind == types.Map && t.Key.Kind == types.String {
		fmt.Fprintf(&b, "    { uint32_t f; if (%s(%s) || f != %s(%s)) put(\"!Miss\"); }\n", at(cruntime.CFind), d.arg("canon_str_of(\"\\001no such key\"), &f"), at(cruntime.CLen), d.arg(""))
	}
	return b.String()
}

// recView prints a canon_rec h of class c, the value's own class or another recursive class, through ReadRec and its
// view (DECISIONS 750 (4)).
func (d *dumper) recView(c ir.Type, h string) string {
	pos := d.root
	if c != d.rootClass {
		pos = d.pl.SegmentPosition(d.root, &d.value.Type, c)
	}
	return fmt.Sprintf("    { %s y; %s(v, %s, &y); %s(v, &y); }\n", d.ViewName(c), d.pl.Accessor(pos, cruntime.CReadRec), h, d.viewFn(c))
}

// viewFn is the function printing a view of record c: its values, optional ones through the view's Get<F>, its cuts
// through recView; any other member prints a marker the comparison fails on.
func (d *dumper) viewFn(c ir.Type) string {
	view := d.ViewName(c)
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
	cut := d.cutOf(r.QName(), f) && classOf(t) != nil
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
	return fmt.Sprintf("    { %s x; if (%s(w, &x)) {\n%s    } else put(\"~\"); }\n", ctype, d.ViewGetter(r, f), show("x"))
}
