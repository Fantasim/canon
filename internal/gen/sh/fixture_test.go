package shgen_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	shgen "github.com/fantasim/canonlang/internal/gen/sh"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/shell"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// ftype is one type as the values carry it (types) and as the plan reads it (ir).
type ftype struct {
	t  types.Type
	ir ir.TypeRef
}

var (
	tString   = ftype{types.StringType, ir.TypeRef{Kind: types.String}}
	tInt      = ftype{types.IntType, ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}}
	tBool     = ftype{types.BoolType, ir.TypeRef{Kind: types.Bool}}
	tDuration = ftype{types.DurationType, ir.TypeRef{Kind: types.Duration}}
	tFloat    = ftype{types.FloatType, ir.TypeRef{Kind: types.Float, Bits: 64}}
	tFloat32  = ftype{types.Float32Type, ir.TypeRef{Kind: types.Float, Bits: 32}}
)

func optOf(e ftype) ftype {
	return ftype{&types.OptionalType{Elem: e.t}, ir.TypeRef{Kind: types.Optional, Elem: &e.ir}}
}

func listOf(e ftype) ftype {
	return ftype{&types.ListType{Elem: e.t}, ir.TypeRef{Kind: types.List, Elem: &e.ir}}
}

func mapOf(k, e ftype) ftype {
	return ftype{&types.MapType{Key: k.t, Value: e.t}, ir.TypeRef{Kind: types.Map, Key: &k.ir, Elem: &e.ir}}
}

// keyedListOf is `[R] keyed by key`.
func keyedListOf(r recDef, key string) ftype {
	i := slices.IndexFunc(r.t.Fields, func(f *types.Field) bool { return f.Name == key })
	elem := r.typ()
	return ftype{&types.ListType{Elem: r.t, KeyedBy: r.t.Fields[i]},
		ir.TypeRef{Kind: types.List, Elem: &elem.ir, KeyedBy: &ir.KeyField{Name: key, WirePath: []string{key}}}}
}

func tableOf(r recDef) ftype {
	elem := r.typ()
	return ftype{&types.TableType{Elem: r.t}, ir.TypeRef{Kind: types.Table, Elem: &elem.ir}}
}

// refType is `ref` to a collection.
func refType(coll string) ftype {
	c := &types.Collection{Kind: types.CollLet, Pkg: fixturePkg, Name: coll}
	return ftype{&types.RefType{Target: c}, ir.TypeRef{Kind: types.Ref}}
}

// enumDef is an enum; members are "name" or "name=wire".
type enumDef struct {
	t  *types.EnumType
	ir *ir.Enum
}

func newEnum(name string, members ...string) enumDef {
	d := enumDef{t: &types.EnumType{Pkg: fixturePkg, Name: name}, ir: &ir.Enum{Pkg: fixturePkg, Name: name}}
	for i, m := range members {
		n, w, ok := strings.Cut(m, "=")
		if !ok {
			w = n
		}
		d.t.Members = append(d.t.Members, &types.Member{Name: n, Wire: w, Index: i})
		d.ir.Members = append(d.ir.Members, &ir.EnumMember{Name: n, Wire: w, Index: i})
	}
	return d
}

func (d enumDef) typ() ftype { return ftype{d.t, ir.TypeRef{Kind: types.Enum, Named: d.ir}} }

func (d enumDef) m(name string) *value.Member {
	i := slices.IndexFunc(d.t.Members, func(m *types.Member) bool { return m.Name == name })
	return &value.Member{Enum: d.t, Index: i}
}

// fdef is a field; wire is its wire name (its name when empty); input marks an input field.
type fdef struct {
	name, wire string
	typ        ftype
	input      bool
}

func fld(name string, t ftype) fdef { return fdef{name: name, typ: t} }

func (f fdef) at(wire string) fdef { f.wire = wire; return f }

func (f fdef) in() fdef { f.input = true; return f }

// recDef is a record type.
type recDef struct {
	t  *types.RecordType
	ir *ir.Record
}

func newRecord(name string, fields ...fdef) recDef {
	d := recDef{t: &types.RecordType{Pkg: fixturePkg, Name: name}, ir: &ir.Record{Pkg: fixturePkg, Name: name}}
	for i, f := range fields {
		if f.wire == "" {
			f.wire = f.name
		}
		var in *types.Input
		if f.input {
			in = &types.Input{Env: f.name}
		}
		d.t.Fields = append(d.t.Fields, &types.Field{Name: f.name, Index: i, Type: f.typ.t, Wire: f.wire, WirePath: []string{f.wire}, Input: in})
		d.ir.Fields = append(d.ir.Fields, &ir.Field{Name: f.name, WirePath: []string{f.wire}, Wire: f.wire, Type: f.typ.ir, Input: in,
			Optional: f.typ.ir.Kind == types.Optional})
	}
	return d
}

func (d recDef) typ() ftype { return ftype{d.t, ir.TypeRef{Kind: types.Record, Named: d.ir}} }

func (d recDef) rec(fields ...value.Value) *value.Record {
	return &value.Record{T: d.t, Fields: fields, Set: make([]bool, len(fields))}
}

// entry is a table entry or keyed-list element of key, retired or not.
func (d recDef) entry(key value.Key, retired bool, fields ...value.Value) *value.Record {
	r := d.rec(fields...)
	r.Ident = &value.Identity{Coll: &types.Collection{Kind: types.CollLet, Pkg: fixturePkg, Elem: d.t}, Key: key, Retired: retired}
	return r
}

func str(s string) *value.Str { return &value.Str{V: s, T: types.StringType} }

func num(i int64) *value.Int { return &value.Int{V: i, T: types.IntType} }

func boolean(b bool) *value.Bool { return &value.Bool{V: b} }

func dur(ms int64) *value.Dur { return &value.Dur{Ms: ms} }

func flt(x float64, t ftype) *value.Float { return &value.Float{V: x, T: t.t} }

func none() *value.None { return &value.None{T: types.NoneType} }

func ref(key string) *value.Ref { return &value.Ref{Key: value.Key{S: key}} }

func refInt(key int64) *value.Ref { return &value.Ref{Key: value.Key{I: key, IsInt: true}} }

func skey(s string) value.Key { return value.Key{S: s} }

func list(t ftype, elems ...value.Value) *value.List { return &value.List{T: t.t, Elems: elems} }

// mapv is a map of t; kv alternates keys and values, in insertion order.
func mapv(t ftype, kv ...value.Value) *value.Map {
	m := &value.Map{T: t.t}
	for i := 0; i+1 < len(kv); i += 2 {
		m.Keys, m.Vals = append(m.Keys, kv[i]), append(m.Vals, kv[i+1])
	}
	return m
}

func table(t ftype, entries ...*value.Record) *value.Table {
	return &value.Table{T: t.t, Entries: entries}
}

func let(name string, t ftype, v value.Value) *ir.Value {
	return &ir.Value{Name: name, Type: t.ir, V: v}
}

func constant(name string, t ftype, v value.Value) *ir.Const {
	return &ir.Const{Name: name, Type: t.ir, V: v}
}

// fixturePkg is the package of the fixtures that are not SHELL.md §12's samples.
const fixturePkg = "a"

// pkg is a package at dir holding consts and lets.
func pkg(dir string, consts []*ir.Const, lets ...*ir.Value) *ir.Package {
	return &ir.Package{Name: strings.ReplaceAll(dir, "/", "."), Dir: dir, Consts: consts, Values: lets}
}

// emit is a bash or env emit writing file in the package's directory, with prefix.
func emit(p *ir.Package, target ir.Target, file, prefix string) *ir.Emit {
	e := &ir.Emit{Target: target, Out: file, Dir: p.Dir, FileName: file, Prefix: prefix}
	p.Emits = append(p.Emits, e)
	return e
}

// generate is the one file Generate writes for e, checked to be at e's file name.
func generate(t *testing.T, p *ir.Package, e *ir.Emit) string {
	t.Helper()
	files, err := shgen.Generate(p, e)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != e.FileName {
		t.Fatalf("files %+v, want one at %s", files, e.FileName)
	}
	return string(files[0].Content)
}

// sourced writes content to a file and sources it in tool (env -i, set -eu, twice in a function).
func sourced(t *testing.T, tool shell.Tool, content string) shell.Result {
	t.Helper()
	file := filepath.Join(t.TempDir(), "config.sh")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return shell.Source(t, tool, file)
}

// readEnv reads an env file with the reference reader of rule B and with node's util.parseEnv, holds the two equal, and returns what they read.
func readEnv(t *testing.T, content string) map[string]string {
	t.Helper()
	entries, err := shell.ReadEnv([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	read := map[string]string{}
	for _, e := range entries {
		read[e.Name] = e.Value
	}
	if node := shell.ParseEnv(t, shell.Find(t).Node, []byte(content)); len(node) != 1 || !maps.Equal(node[0], read) {
		t.Errorf("util.parseEnv read %v, ReadEnv %v", node, read)
	}
	return read
}

func scalar(v string) shell.Var { return shell.Var{Kind: shell.KindScalar, Value: v} }

// array is an array of kind; kv alternates subscripts and values (an associative array's in key byte order).
func array(kind shell.Kind, kv ...string) shell.Var {
	v := shell.Var{Kind: kind}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Elems = append(v.Elems, shell.Elem{Key: kv[i], Value: kv[i+1]})
	}
	return v
}

// lines joins its arguments, each ended by a line break.
func lines(ls ...string) string { return strings.Join(ls, "\n") + "\n" }
