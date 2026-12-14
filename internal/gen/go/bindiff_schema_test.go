package gogen_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The forms testdata/bindata/diff/dumprt dumps that are not a kind's own.
const (
	formID     = "id"
	formCoded  = "coded"
	formRef    = "ref"
	formRecord = "record"
	formTable  = "table"
	formBits   = "bits"
	idsOfTable = "ids of "
)

// dumpType, dumpArm, dumpSlot, dumpClass, dumpValue, dumpCoded and dumpSchema are dumprt's schema, as the JSON it reads.
type (
	dumpType struct {
		Form, Name string
		Elem, Key  *dumpType
		Literals   []string
		Arms       []dumpArm
	}
	dumpArm struct {
		As   string
		Type *dumpType
	}
	dumpSlot struct {
		Get, Entry string
		Type       *dumpType
		Opt        bool
		Params     []*dumpType
	}
	dumpClass struct{ Fields, Fns []dumpSlot }
	dumpValue struct {
		Kind, Record string
		Row          *dumpType
		Key          *dumpSlot
		Coded        *dumpCoded
	}
	dumpCoded  struct{ Get, FindBy, Code string }
	dumpSchema struct {
		Classes map[string]dumpClass
		Values  map[string]dumpValue
	}
)

// dumper builds the schema of a data emit from its IR and Go name plan, and the Go expressions of the enums and ids the dump names.
type dumper struct {
	t       *testing.T
	p       *ir.Package
	e       *ir.Emit
	pl      *ir.GoNamePlan
	schema  dumpSchema
	members map[string]string
}

func newDumper(t *testing.T, p *ir.Package, e *ir.Emit) *dumper {
	t.Helper()
	d := &dumper{t: t, p: p, e: e, pl: ir.PlanGoNames(p, e), members: map[string]string{}}
	d.schema = dumpSchema{Classes: map[string]dumpClass{}, Values: map[string]dumpValue{}}
	for _, v := range d.pl.Emitted() {
		d.value(v)
	}
	return d
}

// goEmitOf is the go emit of package name, as p sees it; nil for none.
func (d *dumper) goEmitOf(name string) *ir.Emit {
	if name == d.p.Name {
		return d.e
	}
	for _, imp := range d.p.Imports {
		for _, e := range imp.Emits {
			if imp.Name == name && e.Target == ir.TargetGo {
				return e
			}
		}
	}
	return nil
}

// membersOf notes, under key, the Go expression of every member of the enum or id type named name of package pkg.
func (d *dumper) membersOf(key, pkg, name string) string {
	if e := d.goEmitOf(pkg); e != nil {
		d.members[key] = "collect(" + e.GoPackage + "." + d.pl.MembersName(name) + "())"
	}
	return key
}

func (d *dumper) value(v *ir.Value) {
	rec, ok := ir.GoRootClass(v).(*ir.Record)
	if !ok {
		d.t.Fatalf("%s holds no record", v.Name)
	}
	out := dumpValue{Kind: formRecord, Row: d.record(rec)}
	switch {
	case v.Type.Kind == types.Table:
		out.Kind = formTable
		if rec.Pkg != d.p.Name {
			out.Record = "Record"
		}
		if at, ok := ir.CodeField(v); ok && v.Type.Coded != nil {
			out.Coded = &dumpCoded{Get: ir.GoGet, FindBy: d.pl.FindByName(rec.Fields[at]), Code: d.field(rec.Fields[at]).Get}
		}
	case ir.IsContainer(v):
		out.Kind = "keyed"
		for _, f := range rec.Fields {
			if slices.Equal(f.WirePath, v.Type.KeyedBy.WirePath) {
				key := d.field(f)
				out.Key = &key
			}
		}
	}
	d.schema.Values[v.Name] = out
}

// record is rec's type, its class noted.
func (d *dumper) record(rec *ir.Record) *dumpType {
	return d.class(rec.QName(), rec.Fields, rec.Methods)
}

func (d *dumper) class(name string, fields []*ir.Field, fns []*ir.ExportFn) *dumpType {
	t := &dumpType{Form: formRecord, Name: name}
	if _, seen := d.schema.Classes[name]; seen {
		return t
	}
	d.schema.Classes[name] = dumpClass{}
	var c dumpClass
	for _, f := range fields {
		if f.Input == nil {
			c.Fields = append(c.Fields, d.field(f))
		}
	}
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		s := d.slotOf(d.pl.MethodSlot(fn))
		for i, p := range fn.Params {
			s.Params = append(s.Params, d.typ(p.Type))
			if p.Type.Kind == types.Ref && i < len(fn.Domains) {
				d.idsOf(s.Params[i].Name, p.Type, fn.Domains[i])
			}
		}
		c.Fns = append(c.Fns, s)
	}
	d.schema.Classes[name] = c
	return t
}

// idsOf notes, under key, the Go expression of the ids of a table's entries dom, a lookup's domain, in entry order.
func (d *dumper) idsOf(key string, t ir.TypeRef, dom []value.Value) {
	leaf := ir.RefLeaf(t)
	expr := "ids(" + d.goEmitOf(leaf.Ref.Pkg).GoPackage + "." + d.pl.ParseName(d.pl.IDTypeName(leaf.Ref.Elem))
	for _, v := range dom {
		expr += fmt.Sprintf(", %q", v.(*value.Ref).Key.Text())
	}
	d.members[key] = expr + ")"
}

func (d *dumper) field(f *ir.Field) dumpSlot {
	s := d.slotOf(d.pl.Slot(f))
	if f.Enc == types.EncBits {
		s.Type.Form = formBits
	}
	return s
}

// slotOf is a slot read by its getter, a ref's by its key's.
func (d *dumper) slotOf(s ir.GoSlot) dumpSlot {
	out := dumpSlot{Get: s.Getter, Type: d.typ(s.T), Opt: s.Optional}
	if s.Ref != nil {
		out.Get, out.Entry = s.KeyGetter, s.Getter
	}
	return out
}

// dumpForms are the forms whose dump is their kind's alone.
var dumpForms = map[types.Kind]string{types.Bool: "bool", types.Int: "int", types.String: "str", types.Duration: "dur"}

// dumpTypes are the types of the other kinds (DECISIONS 26).
var dumpTypes map[types.Kind]func(*dumper, ir.TypeRef) *dumpType

func init() {
	dumpTypes = map[types.Kind]func(*dumper, ir.TypeRef) *dumpType{
		types.Enum: (*dumper).enum, types.Ref: (*dumper).ref, types.TypeApp: (*dumper).dependent, types.Variant: (*dumper).variant,
		types.Float:    func(_ *dumper, t ir.TypeRef) *dumpType { return &dumpType{Form: fmt.Sprintf("f%d", t.Bits)} },
		types.Record:   func(d *dumper, t ir.TypeRef) *dumpType { return d.record(t.Named.(*ir.Record)) },
		types.Optional: func(d *dumper, t ir.TypeRef) *dumpType { return &dumpType{Form: "opt", Elem: d.typ(*t.Elem)} },
		types.List:     func(d *dumper, t ir.TypeRef) *dumpType { return &dumpType{Form: "list", Elem: d.typ(*t.Elem)} },
		types.Map: func(d *dumper, t ir.TypeRef) *dumpType {
			return &dumpType{Form: "map", Key: d.typ(*t.Key), Elem: d.typ(*t.Elem)}
		},
		types.LitUnion: func(d *dumper, t ir.TypeRef) *dumpType {
			return &dumpType{Form: "union", Elem: d.typ(*t.Elem), Literals: t.Literals}
		},
		types.Table: func(d *dumper, t ir.TypeRef) *dumpType {
			out := &dumpType{Form: formTable, Elem: d.typ(*t.Elem)}
			if t.Elem.Named.(*ir.Record).Pkg != d.p.Name {
				out.Name = "Record"
			}
			return out
		},
	}
}

func (d *dumper) typ(t ir.TypeRef) *dumpType {
	if form, ok := dumpForms[t.Kind]; ok {
		return &dumpType{Form: form}
	}
	f := dumpTypes[t.Kind]
	if f == nil {
		d.t.Fatalf("no dump of kind %v", t.Kind)
	}
	return f(d, t)
}

func (d *dumper) enum(t ir.TypeRef) *dumpType {
	e := t.Named.(*ir.Enum)
	return &dumpType{Form: "enum", Name: d.membersOf(e.QName(), e.Pkg, d.pl.TypeName(e))}
}

// ref is a ref at its chain's leaf: a code, a table's key, or another key.
func (d *dumper) ref(t ir.TypeRef) *dumpType {
	leaf := ir.RefLeaf(t)
	if !ir.IsTableRef(leaf.Ref) {
		return &dumpType{Form: formRef, Key: d.typ(*leaf.Key)}
	}
	out := &dumpType{Form: formID}
	if leaf.Coded != nil {
		out.Form = formCoded
	}
	out.Name = idsOfTable + leaf.Ref.Elem.QName()
	if leaf.Coded != nil && d.members[out.Name] == "" {
		d.membersOf(out.Name, leaf.Ref.Pkg, d.pl.IDTypeName(leaf.Ref.Elem))
	}
	return out
}

func (d *dumper) dependent(t ir.TypeRef) *dumpType {
	dep := t.Named.(*ir.Dependent)
	out := &dumpType{Form: "dep"}
	for i, b := range dep.Branches {
		out.Arms = append(out.Arms, dumpArm{As: d.pl.Dependent(dep).Branches[i].As, Type: d.typ(b.Type)})
	}
	return out
}

func (d *dumper) variant(t ir.TypeRef) *dumpType {
	v := t.Named.(*ir.Variant)
	out := &dumpType{Form: "variant"}
	for _, c := range v.Cases {
		arm := dumpArm{As: d.pl.AsName(c)}
		if len(c.Fields) > 0 {
			arm.Type = d.class(v.QName()+"."+c.Name, c.Fields, c.Methods)
		}
		out.Arms = append(out.Arms, arm)
	}
	return out
}

// importNames are the packages p imports.
func importNames(p *ir.Package) []string {
	out := make([]string, len(p.Imports))
	for i, imp := range p.Imports {
		out[i] = imp.Name
	}
	return out
}

// dumpDriver is the driver's source: its imports, its openers and its members.
const dumpDriver = `package main

import (
	"iter"
	"os"

	"` + dataModule + `/dumprt"
%s)

func collect[T any](xs iter.Seq[T]) []any {
	var out []any
	for x := range xs {
		out = append(out, x)
	}
	return out
}

func ids[T any](parse func(string) (T, bool), keys ...string) []any {
	var out []any
	for _, k := range keys {
		id, _ := parse(k)
		out = append(out, id)
	}
	return out
}

func main() {
	d := &dumprt.Driver{Open: map[string]func([]byte) (any, error){}, Members: map[string][]any{}, PerByte: map[string]int{}}
%s	_, _ = collect[int], ids[int]
	d.Run(os.Args[1])
}
`

// source is the driver: the openers of the values that are not @reload, and the members the dump names.
func (d *dumper) source() string {
	used := map[string]bool{d.e.GoImport: true}
	var body strings.Builder
	for _, v := range d.pl.Emitted() {
		if !v.Reload {
			fmt.Fprintf(&body, "\td.Open[%q] = func(b []byte) (any, error) { return %s.%s(b) }\n", v.Name, d.e.GoPackage, d.pl.OpenName(v))
			fmt.Fprintf(&body, "\td.PerByte[%q] = %s.%s\n", v.Name, d.e.GoPackage, d.pl.AllocName(v))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(d.members)) {
		fmt.Fprintf(&body, "\td.Members[%q] = %s\n", name, d.members[name])
		for _, imp := range d.p.Imports {
			if e := d.goEmitOf(imp.Name); e != nil && strings.Contains(d.members[name], "("+e.GoPackage+".") {
				used[e.GoImport] = true
			}
		}
	}
	var imports strings.Builder
	for _, path := range slices.Sorted(maps.Keys(used)) {
		fmt.Fprintf(&imports, "\t%q\n", path)
	}
	return fmt.Sprintf(dumpDriver, imports.String(), body.String())
}
