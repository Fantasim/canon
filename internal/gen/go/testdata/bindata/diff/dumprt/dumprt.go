// Package dumprt writes the verdict dump (CONFORMANCE.md §9.2) of what a generated reader returns,
// through its public getters alone, for the differential of internal/gen/go (ADR-0028 §7 D16, D18):
// a schema the test writes from the IR names each getter, and reflection calls it.
package dumprt

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Type is how a value is dumped: its form, and its element, key, class or enum by name.
type Type struct {
	Form      string
	Name      string
	Elem, Key *Type
	Literals  []string
	Arms      []Arm
}

// Arm is a dependent type's branch, or a variant's case: its accessor and its value's type, nil for a case with no field.
type Arm struct {
	As   string
	Type *Type
}

// Slot is a field or a stored result: its getter, the getter of the entries a resolved ref's keys name, its type, whether it is optional, and a lookup's domains.
type Slot struct {
	Get, Entry string
	Type       *Type
	Opt        bool
	Params     []*Type
}

// Class is a record's or case's fields, then its stored results.
type Class struct{ Fields, Fns []Slot }

// Value is a value's kind and row type; Record is the getter of a foreign table row's record, Key a keyed list's key, Coded a coded table's getters by id and by code.
type Value struct {
	Kind, Record string
	Row          *Type
	Key          *Slot
	Coded        *Coded
}

// Coded names a coded table's Get, its FindBy<F> of its code field, and the record's getter of that field (CODEGEN.md §5.9).
type Coded struct{ Get, FindBy, Code string }

// Schema is what a driver dumps.
type Schema struct {
	Classes map[string]Class
	Values  map[string]Value
}

// Driver answers `<value> <path>` lines: its openers by value, the members of each enum and id by name.
type Driver struct {
	Schema  Schema
	Open    map[string]func([]byte) (any, error)
	Members map[string][]any
	PerByte map[string]int
}

// Run reads the schema at path, then the requests on stdin, and prints each verdict as bindiff.Parse reads it; a value named with a leading `#` is only measured: the bytes Open allocated, its AllocPerByte and its refusal's length (BINARY.md §7).
func (d *Driver) Run(path string) {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &d.Schema)
	}
	if err != nil {
		panic(err)
	}
	in, out := bufio.NewScanner(os.Stdin), bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for in.Scan() {
		name, file, _ := strings.Cut(in.Text(), " ")
		b, err := os.ReadFile(file)
		if err != nil {
			panic(err)
		}
		if name, ok := strings.CutPrefix(name, "#"); ok {
			fmt.Fprintf(out, "== %s\nOK\n%s\n", file, d.measure(name, b))
			continue
		}
		v, err := d.Open[name](b)
		clear(b) // a container keeps no byte of what it was opened over (CODEGEN.md §5.9)
		if err != nil {
			fmt.Fprintf(out, "== %s\nERR %s\n", file, errLine.Replace(err.Error())) // a key may hold a line break
			continue
		}
		fmt.Fprintf(out, "== %s\nOK\n%s", file, d.value(d.Schema.Values[name], reflect.ValueOf(v)))
	}
}

// measure is the bytes opening b as the value name allocates, the value's AllocPerByte, and its refusal's length, 0 when it is accepted: the least of three opens, since the collector's own work counts too.
func (d *Driver) measure(name string, b []byte) string {
	least, text := uint64(math.MaxUint64), 0
	for range 3 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		v, err := d.Open[name](b)
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(v)
		least = min(least, after.TotalAlloc-before.TotalAlloc)
		if err != nil {
			text = len(err.Error())
		}
	}
	return fmt.Sprint(least, d.PerByte[name], text)
}

func call(v reflect.Value, name string, args ...reflect.Value) []reflect.Value {
	m := v.MethodByName(name)
	if !m.IsValid() {
		panic(fmt.Sprintf("%s has no method %s", v.Type(), name))
	}
	return m.Call(args)
}

// value is a container's rows, keys and retired marks, or a record value's one line.
func (d *Driver) value(s Value, v reflect.Value) string {
	if s.Kind == "record" {
		return d.dump(s.Row, v) + "\n"
	}
	var rows, keys, marks strings.Builder
	for i := range int(call(v, "Len")[0].Int()) {
		row := call(v, "At", reflect.ValueOf(i))[0]
		rec := row
		if s.Record != "" {
			getters(row)
			rec = call(row, s.Record)[0]
		}
		rows.WriteString(d.dump(s.Row, rec) + "\n")
		if s.Kind == "table" {
			keys.WriteString(str(text(call(row, "ID")[0])) + "\n")
			marks.WriteByte("01"[bit(call(row, "Retired")[0].Bool())])
			d.found(v, reflect.ValueOf(text(call(row, "ID")[0])), row)
			if s.Coded != nil {
				coded(*s.Coded, v, row, rec)
			}
			continue
		}
		key := call(rec, s.Key.Get)[0]
		keys.WriteString(strings.TrimPrefix(d.dump(s.Key.Type, key), "@") + "\n")
		d.found(v, key, row)
	}
	out := rows.String() + "K:\n" + keys.String()
	if s.Kind == "table" {
		out += "R:" + marks.String() + "\n"
	}
	return out
}

// found requires Find(key) to return row's address (DECISIONS 401).
func (d *Driver) found(v, key, row reflect.Value) {
	if got := call(v, "Find", key); !got[1].Bool() || got[0].Pointer() != row.Pointer() {
		panic(fmt.Sprintf("Find(%v) is not the row At returns", key))
	}
}

// coded requires Get of a coded table row's id, and FindBy<F> of its code, to return its address (CODEGEN.md §5.9, DECISIONS 401): the container's index from each id's position to its row, built at open.
func coded(c Coded, v, row, rec reflect.Value) {
	id := call(row, "ID")[0]
	if got := call(v, c.Get, id)[0]; got.Pointer() != row.Pointer() {
		panic(fmt.Sprintf("%s(%v) is not the row At returns", c.Get, id))
	}
	code := call(rec, c.Code)[0]
	if got := call(v, c.FindBy, code); !got[1].Bool() || got[0].Pointer() != row.Pointer() {
		panic(fmt.Sprintf("%s(%v) is not the row At returns", c.FindBy, code))
	}
}

func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

// text is an id as its key.
func text(v reflect.Value) string {
	if v.Kind() == reflect.String {
		return v.String()
	}
	return call(v, "String")[0].String()
}

func str(s string) string { return "s" + hex.EncodeToString([]byte(s)) }

// scalar are the forms dumped from a value alone.
var scalar = map[string]func(v reflect.Value) string{
	"bool": func(v reflect.Value) string { return string("FT"[bit(v.Bool())]) },
	"int": func(v reflect.Value) string {
		if v.CanUint() {
			return fmt.Sprint(v.Uint())
		}
		return fmt.Sprint(v.Int())
	},
	"dur":   func(v reflect.Value) string { return fmt.Sprint(time.Duration(v.Int()).Milliseconds()) + "ms" },
	"f64":   func(v reflect.Value) string { return fmt.Sprintf("f%016x", math.Float64bits(v.Float())) },
	"f32":   func(v reflect.Value) string { return fmt.Sprintf("f%08x", math.Float32bits(float32(v.Float()))) },
	"str":   func(v reflect.Value) string { return str(v.String()) },
	"id":    func(v reflect.Value) string { return "@" + str(text(v)) },
	"coded": func(v reflect.Value) string { return "@" + str(text(v)) },
}

// composite are the forms dumped from their type.
var composite map[string]func(d *Driver, t *Type, v reflect.Value) string

func init() {
	composite = map[string]func(d *Driver, t *Type, v reflect.Value) string{
		"enum": func(d *Driver, t *Type, v reflect.Value) string {
			return fmt.Sprintf("#%d", slices.IndexFunc(d.Members[t.Name], func(m any) bool { return m == v.Interface() }))
		},
		"ref":    func(d *Driver, t *Type, v reflect.Value) string { return "@" + d.dump(t.Key, v) },
		"record": (*Driver).record, "variant": (*Driver).variant, "dep": (*Driver).dependent,
		"opt": (*Driver).optional, "list": (*Driver).list, "bits": (*Driver).bits,
		"table": (*Driver).table, "map": (*Driver).mapping, "union": (*Driver).union,
	}
}

func (d *Driver) dump(t *Type, v reflect.Value) string {
	if f := scalar[t.Form]; f != nil {
		return f(v)
	}
	f := composite[t.Form]
	if f == nil {
		panic("no form " + t.Form)
	}
	return f(d, t, v)
}

func (d *Driver) record(t *Type, v reflect.Value) string {
	c, ok := d.Schema.Classes[t.Name]
	if !ok {
		panic("no class " + t.Name)
	}
	getters(v)
	var b strings.Builder
	b.WriteByte('{')
	for _, f := range c.Fields {
		b.WriteString(d.slot(f, v) + " ")
	}
	if len(c.Fns) > 0 {
		b.WriteByte('|')
	}
	for _, f := range c.Fns {
		b.WriteString(d.stored(f, v) + " ")
	}
	return b.String() + "}"
}

// slot is a field or stored result read by its getter, none when absent.
func (d *Driver) slot(s Slot, v reflect.Value, args ...reflect.Value) string {
	out := call(v, s.Get, args...)
	none := s.Opt && (len(out) > 1 && !out[1].Bool() || len(out) == 1 && out[0].IsNil())
	if s.Entry != "" && v.MethodByName(s.Entry).IsValid() { // a ref no getter resolves has its key alone
		resolved(s, v, none, args)
	}
	if none {
		return "~"
	}
	return d.dump(s.Type, out[0])
}

// resolved calls the getter of a ref's entries, or of a list of them, and requires each to be there: a reader refuses a key that resolves to no entry.
func resolved(s Slot, v reflect.Value, none bool, args []reflect.Value) {
	x := call(v, s.Entry, args...)[0]
	if x.Kind() == reflect.Pointer {
		if x.IsNil() != none {
			panic(fmt.Sprintf("%s resolves to no entry", s.Entry))
		}
		return
	}
	for i := range int(call(x, "Len")[0].Int()) {
		if call(x, "At", reflect.ValueOf(i))[0].IsNil() {
			panic(fmt.Sprintf("%s[%d] resolves to no entry", s.Entry, i))
		}
	}
}

// getters calls every public getter of v that takes no argument: none may panic on a file its reader accepts (CODEGEN.md §5.9).
func getters(v reflect.Value) {
	for i := range v.NumMethod() {
		if v.Type().Method(i).Type.NumIn() == 1 {
			v.Method(i).Call(nil)
		}
	}
}

// stored is a stored result, or a lookup: its domains, then each cell in the file's order.
func (d *Driver) stored(s Slot, v reflect.Value) string {
	if len(s.Params) == 0 {
		return d.slot(s, v)
	}
	var b strings.Builder
	b.WriteString("F[")
	doms := make([][]reflect.Value, len(s.Params))
	for i, p := range s.Params {
		var head string
		doms[i], head = d.domain(p)
		b.WriteString(head + ";")
	}
	cells(doms, nil, func(args []reflect.Value) { b.WriteString(d.slot(s, v, args...) + " ") })
	return b.String() + "]"
}

// domain is a parameter's arguments in the file's order, a ref's by key or code, and its dump.
func (d *Driver) domain(p *Type) ([]reflect.Value, string) {
	if p.Form == "bool" {
		return []reflect.Value{reflect.ValueOf(false), reflect.ValueOf(true)}, "2"
	}
	var out []reflect.Value
	for _, m := range d.Members[p.Name] {
		out = append(out, reflect.ValueOf(m))
	}
	if p.Form == "enum" {
		return out, fmt.Sprint(len(out))
	}
	slices.SortStableFunc(out, func(a, b reflect.Value) int {
		if p.Form == "coded" {
			return int(number(call(a, "Code")[0]) - number(call(b, "Code")[0]))
		}
		return strings.Compare(text(a), text(b))
	})
	head := ""
	for _, v := range out {
		head += strings.TrimPrefix(d.dump(p, v), "@") + ","
	}
	return out, head
}

func number(v reflect.Value) int64 {
	if v.CanUint() {
		return int64(v.Uint())
	}
	return v.Int()
}

// cells calls f with each combination, the first domain slowest.
func cells(doms [][]reflect.Value, args []reflect.Value, f func([]reflect.Value)) {
	if len(doms) == 0 {
		f(args)
		return
	}
	for _, v := range doms[0] {
		cells(doms[1:], append(slices.Clone(args), v), f)
	}
}

func (d *Driver) variant(t *Type, v reflect.Value) string {
	k := int(call(call(v, "Kind")[0], "Position")[0].Int())
	head := fmt.Sprintf("<%d>", k)
	if t.Arms[k].Type == nil {
		return head + "{}"
	}
	return head + d.dump(t.Arms[k].Type, call(v, t.Arms[k].As)[0])
}

func (d *Driver) dependent(t *Type, v reflect.Value) string {
	k := int(call(call(v, "Branch")[0], "Position")[0].Int())
	out := call(v, t.Arms[k].As)
	if !out[1].Bool() {
		panic(t.Arms[k].As + " is absent in its own branch")
	}
	return fmt.Sprintf("D%d", k) + d.dump(t.Arms[k].Type, out[0])
}

// optional is an optional element: a pointer to its value, or the pointer a class is held by.
func (d *Driver) optional(t *Type, v reflect.Value) string {
	if v.IsNil() {
		return "~"
	}
	switch t.Elem.Form {
	case "record", "variant", "dep":
		return "?" + d.dump(t.Elem, v)
	}
	return "?" + d.dump(t.Elem, v.Elem())
}

func (d *Driver) list(t *Type, v reflect.Value) string {
	var b strings.Builder
	b.WriteByte('[')
	for i := range int(call(v, "Len")[0].Int()) {
		b.WriteString(d.dump(t.Elem, call(v, "At", reflect.ValueOf(i))[0]) + " ")
	}
	return b.String() + "]"
}

func (d *Driver) bits(t *Type, v reflect.Value) string {
	var b strings.Builder
	b.WriteByte('B')
	for i := range int(call(v, "Len")[0].Int()) {
		b.WriteString(d.dump(t.Elem, call(v, "At", reflect.ValueOf(i))[0]) + ",")
	}
	return b.String()
}

// table is a nested table's rows; Name is the getter of a foreign row's record.
func (d *Driver) table(t *Type, v reflect.Value) string {
	var b strings.Builder
	b.WriteString("T[")
	for i := range int(call(v, "Len")[0].Int()) {
		row := call(v, "At", reflect.ValueOf(i))[0]
		b.WriteString(str(text(call(row, "ID")[0])))
		if call(row, "Retired")[0].Bool() {
			b.WriteByte('!')
		}
		rec := row
		if t.Name != "" && row.MethodByName(t.Name).IsValid() { // a table inside its record's own package holds the record
			getters(row)
			rec = call(row, t.Name)[0]
		}
		b.WriteString(":" + d.dump(t.Elem, rec) + " ")
	}
	return b.String() + "]"
}

func (d *Driver) mapping(t *Type, v reflect.Value) string {
	var b strings.Builder
	b.WriteString("M[")
	for k, x := range call(v, "All")[0].Seq2() {
		b.WriteString(d.dump(t.Key, k) + "=" + d.dump(t.Elem, x) + " ")
	}
	return b.String() + "]"
}

// union is a literal's selector, or the base whose wire the string is.
func (d *Driver) union(t *Type, v reflect.Value) string {
	s := v.String()
	if i := slices.Index(t.Literals, s); i >= 0 {
		return fmt.Sprintf("L%d", i+1)
	}
	switch t.Elem.Form {
	case "str":
		return "U" + str(s)
	case "ref", "id", "coded":
		return "U@" + str(s)
	}
	for _, m := range d.Members[t.Elem.Name] {
		if call(reflect.ValueOf(m), "Wire")[0].String() == s {
			return "U" + d.dump(t.Elem, reflect.ValueOf(m))
		}
	}
	panic("a union holds " + s)
}

// errLine writes a refusal's text as one line, as bindiff's expected side does: the backslash first, then LF and CR.
var errLine = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`)
