package cgen

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The data driver's texts (TestCBinReadHostile): one package's program part, one value's open.
var (
	//go:embed testdata/drivers/data_package.c.txt
	dataPackageText string
	//go:embed testdata/drivers/data_open.c.txt
	dataOpenText string
	//go:embed testdata/drivers/data_scratch.c.txt
	dataScratchText string
)

// dataDriver writes one package's part of the data driver: each value opened, its rows read into views, their verdict dump printed from the views alone, and every accessor checked against them (CODEGEN.md §8a.12 CBR-04).
type dataDriver struct {
	*driver
	shows, zeros, holds map[string]bool
	mask                bool
	typ, pos            string // the container of the value being read, and the position of what is printed, a list written as a mask when mask says so (data_colls_export_test.go)
	v                   *ir.Value
	cycles              *ir.ClassCycles
	cases               map[any]string // each case met by its qualified name
}

// newDataDriver is the driver part of p's data emit e: its plan and layout as Generate reads them.
func newDataDriver(p *ir.Package, e *ir.Emit) (*dataDriver, error) {
	g := newGen(p, e, map[string]*foreignPkg{})
	lay, err := layoutOf(p, e)
	if err != nil {
		return nil, err
	}
	g.lay = lay
	return &dataDriver{driver: &driver{g: g, cuts: map[string][]string{}, recursive: map[string]bool{}, done: map[string]bool{}}, shows: map[string]bool{}, zeros: map[string]bool{}, holds: map[string]bool{}, cycles: ir.NewClassCycles(), cases: map[any]string{}}, nil
}

// GenerateCut is Generate, a data emit's bodies cut into parts past lines lines.
func GenerateCut(p *ir.Package, e *ir.Emit, lines int) ([]ir.File, error) {
	return generate(p, e, lines)
}

// DataDriverSource is package p's part of the data driver.
func DataDriverSource(p *ir.Package, e *ir.Emit) (string, error) {
	d, err := newDataDriver(p, e)
	if err != nil {
		return "", err
	}
	var values, calls strings.Builder
	for _, v := range p.Values {
		if e.Values != nil && !slices.Contains(e.Values, v.Name) {
			continue
		}
		if v.Reload {
			values.WriteString(d.reloaded(v))
			continue
		}
		values.WriteString(d.open(v))
		fmt.Fprintf(&calls, "    if (strcmp(value, %q) == 0) { read_%s(label, bytes, len); return true; }\n", v.Name, v.Name)
	}
	head := ""
	if text, call := d.snapshot(); text != "" {
		head = fmt.Sprintf(togetherFormat, d.g.pl.Snapshot())
		values.WriteString(text)
		calls.WriteString(call)
	}
	if d.g.err != nil {
		return "", d.g.err
	}
	return fmt.Sprintf(dataPackageText, lastSegment(p.Name), head+d.fns.String()+values.String(), calls.String()), nil
}

// DataRefusal is one refusal a data emit's own functions name: E8154's variant, the site and the bound or type its text gives, "" for one it gives none of.
type DataRefusal struct{ Variant, Site, What string }

// DataRefusals are the refusals the readers of p's data emit e name, by value.
func DataRefusals(p *ir.Package, e *ir.Emit) (map[string][]DataRefusal, error) {
	out := map[string][]DataRefusal{}
	for _, v := range p.Values {
		d, err := newDataDriver(p, e)
		if err != nil {
			return nil, err
		}
		r := newReader(d.g)
		if err := r.value(v); err != nil {
			return nil, err
		}
		for _, x := range r.refusals {
			out[v.Name] = append(out[v.Name], DataRefusal{Variant: r.variant(x.code).Name, Site: x.site, What: x.what})
		}
	}
	return out, nil
}

// DataFrames is the stack the generator allots the functions checking each class a value of p's data emit e holds, by the class's qualified name (CBR-07).
func DataFrames(p *ir.Package, e *ir.Emit) (map[string]int, error) {
	out := map[string]int{}
	for _, v := range p.Values {
		d, err := newDataDriver(p, e)
		if err != nil {
			return nil, err
		}
		r := newReader(d.g)
		if err := r.value(v); err != nil {
			return nil, err
		}
		maps.Copy(out, r.frames)
	}
	return out, nil
}

// reading is what a refusal leaves of value v's container c, and the statements printing its rows, keys and retired marks.
func (d *dataDriver) reading(v *ir.Value) (left, body string) {
	pl := d.g.pl
	root := pl.RootPosition(v)
	d.typ, d.pos, d.v = pl.Container(v), root, v
	dv := &dataValue{r: &reader{g: d.g}, v: v, root: root}
	t := &v.Type
	if ir.IsContainer(v) {
		t = v.Type.Elem
	}
	dv.rec = t.Named.(*ir.Record)
	dv.keyColumn()
	for _, m := range dv.context() {
		left += fmt.Sprintf("        if (c.%s != 0u) fail(\"!left %s\");\n", m.name, m.name)
	}
	body = d.readValue(v, dv.rec)
	if ir.IsContainer(v) {
		left += fmt.Sprintf("        if (%s(v) != 0u) fail(\"!left Len\");\n", pl.Accessor(root, cruntime.CLen)) + d.miss(v, dv, "        ")
		body = d.rows(v, dv)
	}
	return left, body
}

// open is the function opening value v: what a refusal leaves, else its rows, keys and retired marks.
func (d *dataDriver) open(v *ir.Value) string {
	left, body := d.reading(v)
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(pl.RootPosition(v), w) }
	open := fmt.Sprintf("%s(&c, bytes, len, &err)", word(cruntime.COpen))
	if pl.TakesScratch(v) {
		open = fmt.Sprintf("opened_%s(&c, bytes, len, &err)", v.Name)
		fmt.Fprintf(&d.fns, dataScratchText, v.Name, pl.Container(v), word(cruntime.COpen), word(cruntime.CScratchSize), d.levelBytes(v)*binwire.MaxDepth)
	}
	return fmt.Sprintf(dataOpenText, v.Name, pl.Container(v), open, left, body)
}

// absentText is a text no row of the fixtures holds.
const absentText = "canon_str_of(\"\\001 none\")"

// miss checks that Find, and FindBy<F> of each @stable String field, give false and the handle 0 for a text no row has.
func (d *dataDriver) miss(v *ir.Value, dv *dataValue, pad string) string {
	if !dv.table() {
		return ""
	}
	pl := d.g.pl
	finds := []string{pl.Accessor(dv.root, cruntime.CFind)}
	for _, f := range dv.rec.Fields {
		if f.Stable && !f.Optional && f.Type.Kind == types.String {
			finds = append(finds, pl.FindByName(v, f))
		}
	}
	out := ""
	for _, fn := range finds {
		out += fmt.Sprintf(pad+"{ %s r; r.i_ = 77u; if (%s(v, %s, &r) || r.i_ != 0u) fail(\"!miss\"); }\n", pl.Row(dv.root), fn, absentText)
	}
	return out
}

// readValue prints a record value: its view, one line.
func (d *dataDriver) readValue(v *ir.Value, rec *ir.Record) string {
	if d.viewless(rec) {
		return d.members(rec, "", rec.Fields, rec.Methods, "") + "    put(\"\\n\");\n"
	}
	return fmt.Sprintf("    { %s x; memset(&x, 0x5a, sizeof x); %s(v, &x); %s(v, &x); put(\"\\n\"); }\n", d.viewName(rec), d.g.pl.Accessor(d.g.pl.RootPosition(v), cruntime.CRead), d.show(rec))
}

// rows prints a container's rows, keys and retired marks, and checks each accessor against the view.
func (d *dataDriver) rows(v *ir.Value, dv *dataValue) string {
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(dv.root, w) }
	var b strings.Builder
	loop := fmt.Sprintf("    for (i = 0u; i < %s(v); i++) {\n        const %s row = %s(v, i);\n        (void)row;\n", word(cruntime.CLen), pl.Row(dv.root), word(cruntime.CAt))
	read, empty := "", d.viewless(dv.rec)
	if !empty {
		read = fmt.Sprintf("        %s x;\n        memset(&x, 0x5a, sizeof x);\n        %s(v, row, &x);\n", d.viewName(dv.rec), word(cruntime.CRead))
	}
	b.WriteString("    uint32_t i;\n" + loop + read)
	if empty {
		b.WriteString(d.members(dv.rec, "", dv.rec.Fields, dv.rec.Methods, ""))
	} else {
		fmt.Fprintf(&b, "        %s(v, &x);\n", d.show(dv.rec))
	}
	b.WriteString("        put(\"\\n\");\n    }\n    put(\"K:\\n\");\n" + loop)
	if dv.table() {
		b.WriteString(d.tableKeys(v, dv, read))
	} else {
		member := "x." + d.classPlan(dv.rec).ViewMember(dv.field)
		key := d.leaf(&dv.field.Type, member)
		if dv.field.Type.Kind == types.Ref { // a key prints as its table's
			key = d.refKeyText(&dv.field.Type, member)
		}
		b.WriteString(read + key + "        put(\"\\n\");\n" + d.found(word(cruntime.CFind), pl.Row(dv.root), member, true))
	}
	b.WriteString("    }\n" + d.miss(v, dv, "    "))
	if dv.table() {
		fmt.Fprintf(&b, "    put(\"R:\");\n%s        put(%s(v, row) ? \"1\" : \"0\");\n    }\n    put(\"\\n\");\n", loop, word(cruntime.CRetired))
	}
	return b.String()
}

// found checks that search fn finds key at row i, or, the first of equal ones, no later.
func (d *dataDriver) found(fn, row, key string, only bool) string {
	differs := "r.i_ > i"
	if only {
		differs = "r.i_ != i"
	}
	return fmt.Sprintf("        { %s r; r.i_ = 77u; if (!%s(v, %s, &r) || %s) fail(\"!%s\"); }\n", row, fn, key, differs, fn)
}

// tableKeys prints a table's key at row i and checks Find, and on a coded one GetId, Get and FindBy<F> of its code; every other @stable field is found no later than its row.
func (d *dataDriver) tableKeys(v *ir.Value, dv *dataValue, read string) string {
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(dv.root, w) }
	var b strings.Builder
	fmt.Fprintf(&b, "        const canon_str key = %s(v, row);\n        put_s(key);\n        put(\"\\n\");\n", word(cruntime.CKey))
	b.WriteString(d.found(word(cruntime.CFind), pl.Row(dv.root), "key", true))
	if dv.column.set != nil {
		id := word(cruntime.CGetID) + "(v, row)"
		fmt.Fprintf(&b, "        if (%s(v, %s).i_ != i) fail(\"!Get\");\n", word(cruntime.CGet), id)
		fmt.Fprintf(&b, "        if (!same_text(%s(%s), key)) fail(\"!GetId\");\n", dv.column.helper(cruntime.CToWire), id)
	}
	code := -1
	if i, ok := ir.CodeField(v); ok {
		code = i
	}
	for i, f := range dv.rec.Fields {
		if f.Stable && !f.Optional {
			b.WriteString("        {\n" + read + d.found(pl.FindByName(v, f), pl.Row(dv.root), "x."+d.classPlan(dv.rec).ViewMember(f), i == code) + "        }\n")
		}
	}
	return b.String()
}

// show is the function printing a view of class c, written once.
func (d *dataDriver) show(c ir.Type) string {
	outer := d.pos
	defer func() { d.pos = outer }()
	if d.recursive(c) {
		d.pos = d.segment(c)
	}
	name := "show_" + d.pos + "_" + d.viewName(c)
	if d.shows[name] {
		return name
	}
	d.shows[name] = true
	body, typ, at := "    (void)v;\n", d.typ, d.pos
	if d.recursive(c) {
		fmt.Fprintf(&d.fns, "static void %s(const %s *v, const %s *w);\n", name, typ, d.viewName(c))
	}
	switch x := c.(type) {
	case *ir.Record:
		body += d.members(x, "w->", x.Fields, x.Methods, "w")
	case *ir.Variant:
		var b strings.Builder
		b.WriteString("    switch ((int)w->kind) {\n")
		for i, cs := range x.Cases {
			fmt.Fprintf(&b, "    case %d: put(\"<%d>\");\n", i, i)
			member := "w->as." + d.classPlan(x).ViewCaseMember(cs)
			d.pos, d.cases[cs] = d.g.pl.CasePosition(at, cs), x.QName()+"."+cs.Name
			b.WriteString(d.members(cs, member+".", cs.Fields, cs.Methods, "&"+member) + "    break;\n")
		}
		body += b.String() + "    default: fail(\"!kind\");\n    }\n"
	}
	fmt.Fprintf(&d.fns, "static void %s(const %s *v, const %s *w) {\n%s}\n", name, typ, d.viewName(c), body)
	return name
}

// members prints a record's or a case's fields, then | and its stored results, each optional one through its has_ bit, its Get<F> agreeing and an absent one's member zero (CS-20-CS-22).
func (d *dataDriver) members(class any, prefix string, fields []*ir.Field, fns []*ir.ExportFn, arg string) string {
	pl, p := d.classPlan(class), d.pos
	defer func() { d.pos = p }()
	bit := 0
	var b strings.Builder
	b.WriteString("    put(\"{\");\n")
	one := func(s slot, opt bool, member, get string) {
		switch {
		case s.t.Kind == types.Never:
			b.WriteString("    put(\"~\");\n")
		case opt:
			b.WriteString(d.optional(s, prefix, prefix+member, get+"("+arg, bit))
			bit++
		default:
			b.WriteString(d.held(s, prefix+member))
		}
		b.WriteString("    put(\" \");\n")
	}
	for _, f := range fields {
		if f.Input == nil {
			d.pos, d.mask = d.g.pl.FieldPosition(p, f), f.Enc == types.EncBits
			one(slot{&f.Type, d.cut(class, f)}, f.Optional, pl.ViewMember(f), pl.ViewGetter(class, f))
			b.WriteString(d.defined(&f.Type, prefix+pl.ViewMember(f), prefix+pl.ViewValueMember(f), fmt.Sprintf("%s.len == 0u", prefix+pl.ViewMember(f))))
		}
	}
	bar := "    put(\"|\");\n"
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		b.WriteString(bar)
		bar, d.mask = "", false
		if len(fn.Params) > 0 {
			d.pos = p
			b.WriteString(d.cellsOf(fn, prefix+pl.ViewResultMember(fn)) + "    put(\" \");\n")
			continue
		}
		d.pos = d.g.pl.StoredPosition(p, fn)
		one(slot{t: bare(&fn.Result)}, fn.Result.Kind == types.Optional, pl.ViewResultMember(fn), pl.ViewResultGetter(class, fn))
	}
	return b.String() + "    put(\"}\");\n"
}

// defined checks the define value beside key when t is a define ref: the define table's at the key, or 0 when none holds (CBR-04).
func (d *dataDriver) defined(t *ir.TypeRef, key, value, none string) string {
	def := ir.DefinesOf(d.g.p, ir.DefineTarget(*t))
	if t.Kind != types.Ref || def == nil {
		return ""
	}
	name := "holds_" + strings.ReplaceAll(def.Pkg, ".", "_") + "_" + def.Value
	if !d.holds[name] {
		d.holds[name] = true
		fmt.Fprintf(&d.fns, "static bool %s(canon_str key, int64_t x) {\n", name)
		for i, n := range def.Names {
			fmt.Fprintf(&d.fns, "    if (same_text(key, canon_str_of(%q))) return x == INT64_C(%d);\n", n, def.Values[i])
		}
		d.fns.WriteString("    return false;\n}\n")
	}
	return fmt.Sprintf("    if ((%s) ? %s != 0 : !%s(%s, %s)) fail(\"!define value\");\n", none, value, name, key, value)
}

// arms prints a dependent value, and checks each arm's define value.
func (d *dataDriver) arms(t *ir.TypeRef, x string) string {
	out, pl := d.viewArms(t, x), d.classPlan(t.Named)
	for i, br := range t.Named.(*ir.Dependent).Branches {
		out += d.defined(&br.Type, x+".as."+pl.ViewBranchMember(br), x+"."+pl.ViewBranchValueMember(br), fmt.Sprintf("(int)%s.branch != %d", x, i))
	}
	return out
}

// optional prints member x, bit its place in has_: what Get<F> gives, or ~ and its zero.
func (d *dataDriver) optional(s slot, prefix, x, get string, bit int) string {
	t := s.t
	has := fmt.Sprintf("(%shas_[%d] & %du) != 0u", prefix, bit/8, 1<<(bit%8))
	if d.nothing(t) { // no member, a Get<F> without its out: its bit alone (DECISIONS 780 (1))
		return fmt.Sprintf("    if (%s) != (%s)) fail(\"!Get\");\n    if (%s) {\n%s    } else {\n        put(\"~\");\n    }\n", get, has, has, d.member(t, ""))
	}
	typ := d.memberType(t)
	if s.rec {
		typ = recType
	}
	y := d.fresh("y")
	return fmt.Sprintf("    { %s %s; if (%s, &%s) != (%s)) fail(\"!Get\"); if (%s) {\n%s%s    } else {\n        put(\"~\");\n%s    } }\n",
		typ, y, get, y, has, has, d.held(s, x), "", d.absent(s, y)+d.absent(s, x))
}

// nothing reports a record that holds nothing, which has no view.
func (d *dataDriver) nothing(t *ir.TypeRef) bool {
	rec, ok := t.Named.(*ir.Record)
	return ok && t.Kind == types.Record && d.viewless(rec)
}

// memberType is a member's C type.
func (d *dataDriver) memberType(t *ir.TypeRef) string {
	if t.Kind == types.Record || t.Kind == types.Variant || t.Kind == types.TypeApp {
		return d.viewName(t.Named)
	}
	if fixed, ok := fixedCTypes[t.Kind]; ok {
		return fixed.typ
	}
	return d.leafType(t)
}

// member prints a present value x of type t.
func (d *dataDriver) member(t *ir.TypeRef, x string) string {
	switch {
	case d.nothing(t):
		rec := t.Named.(*ir.Record)
		return d.members(rec, "", rec.Fields, rec.Methods, "")
	case t.Kind == types.Record || t.Kind == types.Variant:
		return fmt.Sprintf("    %s(v, &%s);\n", d.show(t.Named), x)
	case t.Kind == types.TypeApp:
		return d.arms(t, x)
	case containedKinds[t.Kind]:
		return fmt.Sprintf("    %s(v, %s);\n", d.sequence(t), x)
	}
	return d.leaf(t, x) + d.across(t, x)
}

// zero checks the member x of an absent value: zero member by member, an absent string of length 0 with an address, a variant's kind 0 and its first case, a dependent value's first arm (CS-20).
func (d *dataDriver) zero(t *ir.TypeRef, x string) string {
	pl := d.classPlan(t.Named)
	switch {
	case d.nothing(t):
		return ""
	case t.Kind == types.Record:
		return fmt.Sprintf("    %s(&%s);\n", d.zeroed(t.Named.(*ir.Record)), x)
	case t.Kind == types.Variant:
		v := t.Named.(*ir.Variant)
		first := v.Cases[0]
		d.cases[first] = v.QName() + "." + first.Name
		return fmt.Sprintf("    if ((int)%s.kind != 0) fail(\"!zero kind\");\n", x) + d.zeroClass(first, x+".as."+pl.ViewCaseMember(first)+".", first.Fields, first.Methods)
	case t.Kind == types.TypeApp:
		dep := t.Named.(*ir.Dependent)
		first := dep.Branches[0]
		out := fmt.Sprintf("    if ((int)%s.branch != 0) fail(\"!zero branch\");\n", x) + d.zero(&first.Type, x+".as."+pl.ViewBranchMember(first))
		for _, br := range dep.Branches {
			out += zeroDefine(&br.Type, x+"."+pl.ViewBranchValueMember(br))
		}
		return out
	case containedKinds[t.Kind]:
		return fmt.Sprintf("    if (%[1]s.at_ != 0u || %[1]s.n_ != 0u) fail(\"!zero %[1]s\");\n", x)
	}
	if d.leafType(t) == strType {
		return fmt.Sprintf("    if (%s.len != 0u || %s.ptr == NULL) fail(\"!zero %s\");\n", x, x, x)
	}
	return fmt.Sprintf("    if (%s != (%s)0) fail(\"!zero %s\");\n", x, d.leafType(t), x)
}

// zeroed is the function checking that a view of rec is an absent value's, written once.
func (d *dataDriver) zeroed(rec *ir.Record) string {
	name := "zeroed_" + d.viewName(rec)
	if !d.zeros[name] {
		d.zeros[name] = true
		body := d.zeroClass(rec, "w->", rec.Fields, rec.Methods)
		fmt.Fprintf(&d.fns, "static void %s(const %s *w) {\n%s}\n", name, d.viewName(rec), body)
	}
	return name
}

// zeroDefine checks that the define value beside an absent define ref is 0 (CBR-04), "" for another type.
func zeroDefine(t *ir.TypeRef, value string) string {
	if !ir.DefinesRef(*t) {
		return ""
	}
	return fmt.Sprintf("    if (%[1]s != 0) fail(\"!zero %[1]s\");\n", value)
}

// zeroClass checks every member of a record's or a case's view that is zero, prefix what a member's name follows.
func (d *dataDriver) zeroClass(class any, prefix string, fields []*ir.Field, fns []*ir.ExportFn) string {
	pl := d.classPlan(class)
	var b strings.Builder
	bits := 0
	for _, f := range fields {
		if f.Input != nil || f.Type.Kind == types.Never {
			continue
		}
		if f.Optional {
			bits++
		}
		b.WriteString(d.absent(slot{&f.Type, d.cut(class, f)}, prefix+pl.ViewMember(f)) + zeroDefine(&f.Type, prefix+pl.ViewValueMember(f)))
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated && bare(&fn.Result).Kind != types.Never {
			if fn.Result.Kind == types.Optional && len(fn.Params) == 0 {
				bits++
			}
			result := bare(&fn.Result)
			if len(fn.Params) > 0 {
				result = cellsType(fn)
			}
			b.WriteString(d.zero(result, prefix+pl.ViewResultMember(fn)))
		}
	}
	for i := range (bits + 7) / 8 {
		fmt.Fprintf(&b, "    if (%shas_[%d] != 0u) fail(\"!zero has\");\n", prefix, i)
	}
	return b.String()
}
