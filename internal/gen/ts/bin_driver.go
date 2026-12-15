package tsgen

import (
	_ "embed"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Generated text of the driver, read from text/.
var (
	//go:embed text/bin_driver.txt
	binDriverFrame string
	//go:embed text/bin_driver_decl.txt
	binDriverDecl string
	//go:embed text/bin_driver_enum.txt
	binDriverEnum string
)

// driver is one run of DriverSource: the dump of each type its values hold, written once per class and named, and each enum's members as a table (ADR-0028 §9.6 Decision 1).
type driver struct {
	g      *gen
	named  map[any]string
	decls  []string
	enumOf map[*ir.Enum]string
	enums  []string
}

// DriverSource is the test-only driver of the binary readers of data-mode ts emit e of package p, p as e's copy sees it (ir.CopyOf): a program that reads `<value> <path>` lines on stdin, opens each file with open<V> from its bytes, and prints `== <path>`, then `OK` and the verdict dump of ADR-0028 §9.2 (CONFORMANCE.md §9.2) or `ERR <text>`; `walk` as its first argument reads every row and prints nothing, `alloc` prints each file's status and `alloc <bytes>`, what reading it allocated in arrays, buffers and typed arrays built by length, and on stderr `heap <bytes>` after the first file, its warm-up, which must be accepted (ADR-0028 §9.5, §9.6 Decision 1).
func DriverSource(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	if err := checkEmit(p, e); err != nil {
		return nil, err
	}
	if e.Mode != ir.ModeData {
		return nil, fmt.Errorf("%w: "+unsupportedDriver, errUnsupported, e.FileName)
	}
	g := newGen(p, e)
	d := &driver{g: g, named: map[any]string{}, enumOf: map[*ir.Enum]string{}}
	entries := make([]string, len(g.emitted))
	for i, v := range g.emitted {
		entries[i] = d.value(v)
	}
	if g.err != nil {
		return nil, g.err
	}
	stem := strings.TrimSuffix(e.FileName, path.Ext(e.FileName))
	src := fmt.Sprintf(binDriverFrame, stem, strings.Join(d.enums, ""), strings.Join(d.decls, ""), strings.Join(entries, listEnd))
	return []ir.File{{Path: stem + driverSuffix, Content: []byte(src)}}, nil
}

// value is the driver's entry of data-mode value v: its opener, the file's kind and the dump of its rows (ADR-0028 §9.2).
func (d *driver) value(v *ir.Value) string {
	defer d.g.enter(v.Name)()
	t := v.Type
	if int(t.Kind) >= len(driverValues) || driverValues[t.Kind] == nil || t.Kind == types.List && t.KeyedBy == nil {
		d.g.failf(ErrMalformed, malformedDataValue, v.Name)
		return emptyString
	}
	open := binOpenPrefix + ir.UpperCamel(ir.TSEffective(v.TS, v.Name))
	return indent + quote(v.Name) + keyValueSep + driverValues[t.Kind](d, v, open)
}

// dump is the TypeScript expression of the function that dumps a value of type t.
func (d *driver) dump(t ir.TypeRef) string {
	if int(t.Kind) >= len(driverKinds) || driverKinds[t.Kind] == nil {
		d.g.failf(errUnsupported, unsupportedKind, kindText(t.Kind), d.g.at)
		return tsUndefined
	}
	return driverKinds[t.Kind](d, t)
}

// declare is the name of the dump of the class key, declared with the text its build gives; the name is taken first, so a class that holds itself names itself.
func (d *driver) declare(key any, build func() string) string {
	if n, ok := d.named[key]; ok {
		return n
	}
	n := localPrefix + strconv.Itoa(len(d.named))
	d.named[key] = n
	d.decls = append(d.decls, fmt.Sprintf(binDriverDecl, n, build()))
	return n
}

// enumTable is the name of the table of e's members' wires, in ordinal order, which a dump takes an enum's position in.
func (d *driver) enumTable(e *ir.Enum) string {
	if n, ok := d.enumOf[e]; ok {
		return n
	}
	n := rawPrefix + strconv.Itoa(len(d.enumOf))
	d.enumOf[e] = n
	wires := make([]string, len(e.Members))
	for i, m := range e.Members {
		wires[i] = quote(m.Wire)
	}
	d.enums = append(d.enums, fmt.Sprintf(binDriverEnum, n, joinArgs(wires)))
	return n
}

// pair is the entry `[name, dump]` of a variant's case or a dependent type's arm.
func (d *driver) pair(name, dump string) string {
	return lbracket + quote(name) + listSep + dump + rbracket
}

// slotDump is a field's or stored fn's property name and the dump of its value.
type slotDump struct{ name, dump string }

// class is the dump of a record's or case's fields and stored fns, in the order its reader reads them (BINARY.md §4.5, ADR-0028 §9.2).
func (d *driver) class(fields []*ir.Field, fns []*ir.ExportFn) string {
	var written, stored []slotDump
	for _, f := range fields {
		if f.Input == nil {
			written = append(written, d.field(f))
		}
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			stored = append(stored, d.stored(fn))
		}
	}
	return recordSource(written, stored)
}

// field is a written field's entry: none for an optional Never field (CODEGEN.md §4.4), an `enc=bits` list as its mask, else its value.
func (d *driver) field(f *ir.Field) slotDump {
	if f.Optional && f.Type.Kind == types.Never {
		return slotDump{fieldProp(f), driverTexts[types.Never]}
	}
	item := d.dump(f.Type)
	if enc, ok := driverEncs[f.Enc]; ok {
		item = fmt.Sprintf(enc, d.enumTable(d.listEnum(f.Type)))
	}
	return slotDump{fieldProp(f), item}
}

// listEnum is the enum a list of enum members holds.
func (d *driver) listEnum(t ir.TypeRef) *ir.Enum {
	e, ok := d.g.elem(t).Named.(*ir.Enum)
	if !ok {
		d.g.failf(ErrMalformed, malformedDecl, d.g.at)
		return &ir.Enum{}
	}
	return e
}

// stored is a stored fn's entry: its result, its outer `?` removed, or a lookup (BINARY.md §4.12).
func (d *driver) stored(fn *ir.ExportFn) slotDump {
	base := fn.Result
	if base.Kind == types.Optional && base.Elem != nil {
		base = *base.Elem
	}
	if len(fn.Params) == 0 {
		return slotDump{fnProp(fn), d.dump(base)}
	}
	doms := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		doms[i] = d.domain(fn, i, p.Type)
	}
	return slotDump{fnProp(fn), fmt.Sprintf(driverTexts[types.Func], joinArgs(doms), d.dump(base))}
}

// domain is lookup parameter i's domain, as the file writes it (BINARY.md §4.12): an enum's or a Bool's count, a ref's keys in the file's order.
func (d *driver) domain(fn *ir.ExportFn, i int, t ir.TypeRef) string {
	kind := t.Kind
	if kind == types.Bool {
		kind = types.Enum
	}
	if int(kind) >= len(domainKeys) || domainKeys[kind] == nil {
		d.g.failf(ErrMalformed, unsupportedFinite, d.g.at)
		return tsUndefined
	}
	return fmt.Sprintf(driverDomains[kind], domainKeys[kind](d, fn, i, t))
}

// keyDump is the dump of a key held as type t: a ref's by its key's kind, else its value's.
func (d *driver) keyDump(t ir.TypeRef) string {
	if t.Kind == types.Ref {
		return d.refKey(t)
	}
	return d.dump(t)
}

// refKey is the dump of a ref's key at its chain's leaf: a coded table's entry key a String, else the key's kind (BINARY.md §4.9).
func (d *driver) refKey(t ir.TypeRef) string {
	leaf := ir.RefLeaf(t)
	switch {
	case leaf.Coded != nil:
		return driverTexts[types.String]
	case leaf.Key == nil:
		d.g.failf(ErrMalformed, malformedNoKey, d.g.at)
		return tsUndefined
	}
	return d.dump(*leaf.Key)
}

// codeEntry is a coded table's finder and code field, `[finder, field]`, else undefined (CODEGEN.md §5.9).
func (d *driver) codeEntry(v *ir.Value) string {
	f := codeField(v)
	if f == nil {
		return tsUndefined
	}
	return lbracket + quote(ir.TSFinderName(f)) + listSep + quote(fieldProp(f)) + rbracket
}

// recordValue is a record value's entry: one row, no keys.
func recordValue(d *driver, v *ir.Value, open string) string {
	return fmt.Sprintf(driverValueTexts[types.Record], open, binwire.KindValue, d.dump(v.Type))
}

// tableValue is a table's entry: its rows' records, their ids the keys.
func tableValue(d *driver, v *ir.Value, open string) string {
	return fmt.Sprintf(driverValueTexts[types.Table], open, binwire.KindTable, d.dump(d.g.elem(v.Type)), driverTexts[types.String], idProp, d.codeEntry(v))
}

// keyedValue is a keyed list's entry: its records, their key field's value the keys.
func keyedValue(d *driver, v *ir.Value, open string) string {
	f := d.g.keyField(v.Type, d.g.recordOf(d.g.elem(v.Type).Named))
	return fmt.Sprintf(driverValueTexts[types.List], open, binwire.KindKeyed, d.dump(d.g.elem(v.Type)), d.keyDump(f.Type), quote(fieldProp(f)))
}
