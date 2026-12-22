package cgen_test

import (
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// readCheck fills the position's view with Read and compares it with the getters at args (CS-20-CS-22).
func (d *dumper) readCheck(pos string, c ir.Type, args string) string {
	return fmt.Sprintf("    { %s w; %s(%s, &w);\n%s    }\n", d.ViewName(c), d.pl.Accessor(pos, cruntime.CRead), args, d.classChecks(pos, args, "w", c))
}

// checked is a record or case whose view members a check compares: the class, its name in the class graph (a case's
// is its variant's and its own), its fields and stored results.
type checked struct {
	of     any
	qname  string
	fields []*ir.Field
	fns    []*ir.ExportFn
}

// nested is a nested view member and the getter giving its row: its position q, getter, the getter's arguments.
type nested struct {
	q, get, args, member string
	opt                  bool
}

// classChecks compare view of a record or variant at pos with its getters at args: a record's members; a variant's
// kind and the members of the case that holds.
func (d *dumper) classChecks(pos, args, view string, c ir.Type) string {
	switch x := c.(type) {
	case *ir.Record:
		return d.memberChecks(pos, args, view, checked{x, x.QName(), x.Fields, x.Methods})
	case *ir.Variant:
		var b strings.Builder
		fmt.Fprintf(&b, "    if (%s.kind != %s(%s)) put(\"!Rkind\");\n", view, d.pl.Accessor(pos, cruntime.CGetKind), args)
		for _, cs := range x.Cases {
			if len(cs.Fields) == 0 {
				continue
			}
			q, r := d.pl.CasePosition(pos, cs), d.fresh("k")
			fmt.Fprintf(&b, "    { %s %s; if (%s(%s, &%s)) {\n", d.pl.Row(q), r, d.pl.CaseAs(pos, cs), args, r)
			b.WriteString(d.memberChecks(q, "v, "+r, view+".as."+d.pl.ViewCaseMember(cs), checked{cs, x.QName() + "." + cs.Name, cs.Fields, cs.Methods}))
			b.WriteString("    } }\n")
		}
		return b.String()
	}
	return ""
}

// memberChecks compare a record's or case's view members with its getters (CS-20-CS-22): each field's, then each
// stored result's.
func (d *dumper) memberChecks(pos, args, view string, c checked) string {
	var b strings.Builder
	for _, f := range c.fields {
		t := bare(&f.Type)
		if f.Input != nil || t.Kind == types.Never || f.Enc == types.EncBits {
			continue
		}
		b.WriteString(d.memberCheck(pos, args, view, c, f))
	}
	for _, fn := range c.fns {
		b.WriteString(d.resultCheck(pos, args, view, c, fn))
	}
	return b.String()
}

// memberCheck compares one field's member: a value, a Float bit for bit; an optional one's presence and value through
// the view's Get<F>; a cut's row; a dependent value's branch; a nested record's or variant's members with the getters
// at the row its getter gives, the row its Read received.
func (d *dumper) memberCheck(pos, args, view string, k checked, f *ir.Field) string {
	t := bare(&f.Type)
	get, member := d.pl.Getter(pos, f, ""), view+"."+d.pl.ViewMember(f)
	c := classOf(t)
	cut := c != nil && d.recursive[c.QName()] && d.cutOf(k.qname, f)
	switch {
	case t.Kind == types.TypeApp && !f.Optional:
		return fmt.Sprintf("    if (%s.branch != %s(%s)) put(\"!R%s\");\n", member, d.pl.Getter(pos, f, cruntime.CBranch), args, f.Name)
	case t.Kind == types.TypeApp:
		return d.optionalDependent(pos, args, view, k, f)
	case cut && f.Optional:
		return d.optionalCut(get, args, view, k, f)
	case cut && c == d.rootClass:
		return fmt.Sprintf("    if (%s.at_ != %s(%s).at_) put(\"!R%s\");\n", member, get, args, f.Name)
	case cut:
		return fmt.Sprintf("    if (%s.at_ != %s(%s).i_) put(\"!R%s\");\n", member, get, args, f.Name)
	case c != nil:
		return d.nestedCheck(nested{d.pl.FieldPosition(pos, f), get, args, member, f.Optional}, c)
	}
	typ, _ := d.typed(t, d.pl.FieldPosition(pos, f))
	if !f.Optional {
		return fmt.Sprintf("    { %s x = %s(%s); if (!(%s)) put(\"!R%s\"); }\n", typ, get, args, eqText(typ, member, "x"), f.Name)
	}
	return fmt.Sprintf("    { %s x, y; bool a = %s(%s, &x), c = %s(&%s, &y); if (a != c || (a && !(%s))) put(\"!R%s\"); }\n",
		typ, get, args, d.ViewGetter(k.of, f), view, eqText(typ, "x", "y"), f.Name)
}

// optionalDependent compares an optional dependent member through the view's Get<F> with the field's Get<F>Branch:
// the same presence and, when present, the same branch.
func (d *dumper) optionalDependent(pos, args, view string, k checked, f *ir.Field) string {
	dep := f.Type.Named.(*ir.Dependent)
	return fmt.Sprintf("    { %s x; %s y; bool a = %s(%s, &x), c = %s(&%s, &y); if (a != c || (a && x != y.branch)) put(\"!R%s\"); }\n",
		d.BranchName(dep), d.ViewName(dep), d.pl.Getter(pos, f, cruntime.CBranch), args, d.ViewGetter(k.of, f), view, f.Name)
}

// optionalCut compares an optional cut through the view's Get<F> with the field's getter: the same presence and, when
// present, the same row (CS-17).
func (d *dumper) optionalCut(get, args, view string, k checked, f *ir.Field) string {
	c := classOf(bare(&f.Type))
	typ, row := d.pl.Row(d.pl.SegmentPosition(d.root, &d.value.Type, c)), "i_"
	if c == d.rootClass {
		typ, row = "canon_rec", "at_"
	}
	return fmt.Sprintf("    { %s x; canon_rec y; bool a = %s(%s, &x), c = %s(&%s, &y); if (a != c || (a && x.%s != y.at_)) put(\"!R%s\"); }\n",
		typ, get, args, d.ViewGetter(k.of, f), view, row, f.Name)
}

// nestedCheck compares a nested view member with the getters at the row its getter gives (CS-12, CS-17, CS-21): a
// recursive class's row in its segment, another's at its own position; an optional one when present.
func (d *dumper) nestedCheck(n nested, c ir.Type) string {
	q := n.q
	if d.recursive[c.QName()] {
		q = d.pl.SegmentPosition(d.root, &d.value.Type, c)
	}
	r := d.fresh("n")
	if !n.opt {
		return fmt.Sprintf("    { %s %s = %s(%s);\n%s    }\n", d.pl.Row(q), r, n.get, n.args, d.classChecks(q, "v, "+r, n.member, c))
	}
	return fmt.Sprintf("    { %s %s; if (%s(%s, &%s)) {\n%s    } }\n", d.pl.Row(q), r, n.get, n.args, r, d.classChecks(q, "v, "+r, n.member, c))
}

// resultCheck compares a stored result's member with its getter, as a field's; a finite method's cells have no getter
// of the whole and are left out.
func (d *dumper) resultCheck(pos, args, view string, k checked, fn *ir.ExportFn) string {
	t := bare(&fn.Result)
	if fn.Kind == ir.FnTranslated || len(fn.Params) > 0 || t.Kind == types.Never {
		return ""
	}
	opt := fn.Result.Kind == types.Optional
	get, member, q := d.pl.Stored(pos, fn), view+"."+d.pl.ViewResultMember(fn), d.pl.StoredPosition(pos, fn)
	if c := classOf(t); c != nil {
		return d.nestedCheck(nested{q, get, args, member, opt}, c)
	}
	typ, _ := d.typed(t, q)
	if !opt {
		return fmt.Sprintf("    { %s x = %s(%s); if (!(%s)) put(\"!R%s\"); }\n", typ, get, args, eqText(typ, member, "x"), fn.Name)
	}
	return fmt.Sprintf("    { %s x, y; bool a = %s(%s, &x), c = %s(&%s, &y); if (a != c || (a && !(%s))) put(\"!R%s\"); }\n",
		typ, get, args, d.ViewResultGetter(k.of, fn), view, eqText(typ, "x", "y"), fn.Name)
}

// cutOf reports a field of class qname on a cycle of the class graph: its class's component holds the field's class (CL-02).
func (d *dumper) cutOf(qname string, f *ir.Field) bool {
	return slices.Contains(d.cuts[qname], f.Name)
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
		out = d.ViewName(c)
	case e.Kind == types.TypeApp:
		out = d.ViewName(e.Named)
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
	if classOf(e) == nil && e.Kind != types.TypeApp && !slices.Contains(contained, e.Kind) {
		cmp = fmt.Sprintf(" if (!(%s)) put(\"!NextValue\");", eqText(out, x, fmt.Sprintf("%s(v, %s, %s)", at(cruntime.CAt), l, n)))
	}
	return fmt.Sprintf("    { canon_cursor %s; %s %s; uint32_t %s = 0u; %s(v, %s, &%s); while (%s(v, &%s, &%s)) {%s %s++; } if (%s != %s(v, %s)) put(\"!Next\"); }\n",
		cur, out, x, n, at(cruntime.CBegin), l, cur, at(cruntime.CNext), cur, x, cmp, n, n, at(cruntime.CLen), l)
}

// eqText compares two values of C type typ, a float or double bit for bit.
func eqText(typ, a, b string) string {
	switch typ {
	case "canon_str":
		return fmt.Sprintf("canon_str_eq(%s, %s)", a, b)
	case "canon_list", "canon_map":
		return fmt.Sprintf("%s.at_ == (%s).at_ && %s.n_ == (%s).n_", a, b, a, b)
	case "float", "double":
		return fmt.Sprintf("same_%s(%s, %s)", typ, a, b)
	}
	return fmt.Sprintf("%s == %s", a, b)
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
	join := func(rest string) string {
		if args == "" {
			return rest
		}
		return args + ", " + rest
	}
	return fmt.Sprintf("    { uint32_t f; if (!%s(%s) || f != %s) put(\"!Find\"); }\n", d.pl.Accessor(q, cruntime.CFind), join(fmt.Sprintf("%s(%s), &f", d.pl.Accessor(q, cruntime.CKeyAt), join(i))), i)
}
