package ir_test

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// cbinZZ is the key every rekeyed position names, which no entry has; cbinExt a binary data file's extension (BINARY.md §5.1).
const (
	cbinZZ  = "zz"
	cbinExt = ".cbin"
)

// cbinStep is one step of a cbinEdit's path after its field: `[i]`, `.k` or `<k>`.
var cbinStep = regexp.MustCompile(`^(?:\[(\d+)\]|\.([^.\[<]+)|<([^>]*)>)`)

// cbinFieldName is a cbinEdit path's field.
var cbinFieldName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)

// cbinEdit is one data file a probe reads: the build's value with the key at path set to zz, `[i]` a list element, `.k` a map's value under key k, `<k>` a map's key k, after a field of the value's record (or of its table's entry `entry`).
type cbinEdit struct {
	name  string
	entry int
	path  string
}

// cbinRekey is a cbinEdit setting its position to key, an enum's by its member's name; zz when it is empty.
type cbinRekey struct {
	cbinEdit
	key string
}

// cbinKeyer writes a value with one key replaced by key.
type cbinKeyer struct {
	t   *testing.T
	key string
}

// cppRunValue is the stage-E IR of the project at dir, the one cppRunBuild built: package pkg and its value name.
func cppRunValue(t *testing.T, dir, pkg, name string) (*ir.Package, *ir.Value) {
	t.Helper()
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	an, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range an.IR() {
		for _, v := range q.Values {
			if q.Name == pkg && v.Name == name {
				return q, v
			}
		}
	}
	t.Fatalf("no value %s.%s", pkg, name)
	return nil, nil
}

// cppRunRekeyed is value v of package p with e's position naming its key, and binwire.Verdict's refusal of it read under the label e.name in strict mode, "" when it accepts the file (BINARY.md §6.3, §6.5: the oracle of every C++ refusal).
func cppRunRekeyed(t *testing.T, p *ir.Package, v *ir.Value, e cbinEdit) (file []byte, refusal string) {
	t.Helper()
	file = cbinFile(t, p, v, cbinRekey{cbinEdit: e})
	if r := cbinRefusal(t, p, v, file, nil); r != nil {
		return file, r.Text(e.name)
	}
	return file, ""
}

// cbinFile is value v of package p with each edit applied, encoded by binwire.Encode with its stored results (ir.DataMethods).
func cbinFile(t *testing.T, p *ir.Package, v *ir.Value, edits ...cbinRekey) []byte {
	t.Helper()
	vv := *v
	for _, e := range edits {
		vv.V = cbinRoot(t, vv.V, e)
	}
	methods, done := ir.DataMethods(p)
	if err := done(); err != nil {
		t.Fatal(err)
	}
	file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: &vv, Methods: methods})
	if err != nil {
		t.Fatalf("%s: encode: %v", v.Name, err)
	}
	return file
}

// cbinRefusal is binwire.Verdict's refusal of file, read as v of package p in strict mode by a reader holding held, nil when it accepts it.
func cbinRefusal(t *testing.T, p *ir.Package, v *ir.Value, file []byte, held binwire.Held) *binwire.RefusalError {
	t.Helper()
	_, err := binwire.Verdict(p, v, file, binwire.Reader{Label: v.Name, Mode: binwire.Strict, Held: held})
	var r *binwire.RefusalError
	if err != nil && !errors.As(err, &r) {
		t.Fatalf("%s: verdict: %v", v.Name, err)
	}
	return r
}

// cbinRead is a file, read as value v of package p under label.
type cbinRead struct {
	p     *ir.Package
	v     *ir.Value
	file  []byte
	label string
}

// cbinNoEntry is the refusal of f by a C++ reader that resolves refs into lists, each by its name with the wire keys it holds: `noEntry`, which the Go and C++ readers give where binwire accepts the key (DECISIONS 688; BINARY.md §6; CODEGEN.md §5.9), at the byte, the site and the key binwire.Verdict names for a reader holding those keys; "ok" when it refuses nothing.
func cbinNoEntry(t *testing.T, f cbinRead, lists binwire.Held) string {
	t.Helper()
	r := cbinRefusal(t, f.p, f.v, f.file, lists)
	if r == nil {
		return "ok"
	}
	if r.Variant != "unknownValue" {
		t.Fatalf("%s: binwire.Verdict gives %s", f.label, r.Text(f.label))
	}
	out := *r
	out.Variant = "noEntry"
	return "error " + out.Text(f.label)
}

// cbinRoot is root, a record or a table, with e's position rekeyed, a copy along the path: the build's value is left as it is.
func cbinRoot(t *testing.T, root value.Value, e cbinRekey) value.Value {
	t.Helper()
	k := cbinKeyer{t: t, key: e.key}
	if k.key == "" {
		k.key = cbinZZ
	}
	field := cbinFieldName.FindString(e.path)
	steps := e.path[len(field):]
	tbl, ok := root.(*value.Table)
	if !ok {
		return k.field(root, field, steps)
	}
	out := *tbl
	out.Entries = append([]*value.Record(nil), tbl.Entries...)
	r, ok := k.field(tbl.Entries[e.entry], field, steps).(*value.Record)
	if !ok {
		t.Fatalf("%s: entry %d is no record", e.name, e.entry)
	}
	out.Entries[e.entry] = r
	return &out
}

// field is record rec with field name's value rekeyed at steps.
func (k cbinKeyer) field(rec value.Value, name, steps string) value.Value {
	k.t.Helper()
	r, ok := rec.(*value.Record)
	if !ok {
		k.t.Fatalf("%s: not a record", name)
	}
	rt, ok := r.T.(*types.RecordType)
	if !ok {
		k.t.Fatalf("%s: not a record", name)
	}
	out := *r
	out.Fields = append([]value.Value(nil), r.Fields...)
	for i, f := range rt.Fields {
		if f.Name == name {
			out.Fields[i] = k.at(r.Fields[i], steps)
			return &out
		}
	}
	k.t.Fatalf("no field %s", name)
	return nil
}

// at is v with the key its first step names rekeyed, through the steps after it; no step left is the ref itself.
func (k cbinKeyer) at(v value.Value, steps string) value.Value {
	k.t.Helper()
	if steps == "" {
		return &value.Ref{T: &types.RefType{}, Key: value.Key{S: k.key}}
	}
	m := cbinStep.FindStringSubmatch(steps)
	if m == nil {
		k.t.Fatalf("bad step in %s", steps)
	}
	rest := steps[len(m[0]):]
	if m[1] == "" {
		return k.inMap(v, m[2]+m[3], m[3] != "" || m[0] == "<>", rest)
	}
	l, ok := v.(*value.List)
	n, err := strconv.Atoi(m[1])
	if !ok || err != nil || n >= len(l.Elems) {
		k.t.Fatalf("step %s: no such element", m[0])
	}
	out := *l
	out.Elems = append([]value.Value(nil), l.Elems...)
	out.Elems[n] = k.at(l.Elems[n], rest)
	return &out
}

// inMap is map v with the value under key name, or the key name itself (isKey), rekeyed through rest.
func (k cbinKeyer) inMap(v value.Value, name string, isKey bool, rest string) value.Value {
	k.t.Helper()
	m, ok := v.(*value.Map)
	if !ok {
		k.t.Fatalf("key %s: not a map", name)
	}
	out := &value.Map{T: m.T, Keys: append([]value.Value(nil), m.Keys...), Vals: append([]value.Value(nil), m.Vals...), P: m.P}
	for i, key := range m.Keys {
		if cbinKeyText(k.t, key) != name {
			continue
		}
		if isKey {
			out.Keys[i] = k.at(key, rest)
		} else {
			out.Vals[i] = k.at(m.Vals[i], rest)
		}
		return out
	}
	k.t.Fatalf("key %s: no such key", name)
	return nil
}

// cbinKeyText is a map key's text: a ref's key, a String's text, else its wire key.
func cbinKeyText(t *testing.T, k value.Value) string {
	t.Helper()
	switch k := k.(type) {
	case *value.Ref:
		return k.Key.Text()
	case *value.Str:
		return k.V
	}
	s, err := wire.KeyText(k)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
