package tsgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// driverKind is the dump of a value of one kind (ADR-0028 §9.2): the TypeScript expression of its function.
type driverKind func(*driver, ir.TypeRef) string

// driverKinds dump a value of each kind (DECISIONS 26): nil has no binary form in a data-mode file.
var driverKinds [types.Error + 1]driverKind

func init() {
	driverKinds = [types.Error + 1]driverKind{
		types.Bool: driverPlain, types.Int: driverPlain, types.Float: driverFloat, types.String: driverPlain,
		types.Duration: driverPlain, types.Enum: driverEnum, types.Record: driverRecord,
		types.Variant: driverVariant, types.Case: driverCase, types.Optional: driverOne, types.List: driverOne,
		types.Table: driverOne, types.Map: driverMap, types.DepMap: driverMap, types.Ref: driverRef,
		types.LitUnion: driverUnion, types.TypeApp: driverDependent,
	}
}

// driverTexts are the dump of each kind (ADR-0028 §9.2), a function of the generated driver's frame (text/bin_driver.txt); a Func is a lookup, a Record's text writes a case's fields too; Never is an optional Never field's, which the reader gives no property and the dump writes none (CODEGEN.md §4.4).
var driverTexts = [types.Error + 1]string{
	types.Bool: "dBool", types.Int: "dInt", types.Float: "dFloat(%d)", types.String: "dStr", types.Duration: "dDur",
	types.Enum: "dEnum(%s)", types.Variant: "dVariant([%s])",
	types.Optional: "dOpt(%s)", types.List: "dList(%s)", types.Table: "dTable(%s)", types.Map: "dMap(%s, %s)",
	types.Ref: "dRef(%s)", types.LitUnion: "dUnion([%s], %s)", types.TypeApp: "dDep([%s])", types.Func: "dLookup([%s], %s)",
	types.Never: `(x, o) => { if (x !== undefined) throw new DriverFault("a value of a Never? field"); o.t("~"); }`,
}

// driverInline are the dumps of a plain value written as the Out call itself in a record's straight-line dump, by the dump's text: the function it would otherwise call does nothing else.
var driverInline = map[string]string{
	driverTexts[types.Bool]: "o.bool(%s)", driverTexts[types.Int]: "o.num(%s)", driverTexts[types.Duration]: "o.dur(%s)", driverTexts[types.String]: "o.str(%s)",
	fmt.Sprintf(driverTexts[types.Float], float64Bits): "o.flt(64, %s)", fmt.Sprintf(driverTexts[types.Float], float32Bits): "o.flt(32, %s)",
}

// driverValueTexts are the entry of each kind of data-mode value: its opener, the kind of its file, its rows' dump, then its keys' dump and where they are read (BINARY.md §5.1).
var driverValueTexts = [types.Error + 1]string{
	types.Record: "{ open: m.%s, kind: %d, row: %s }",
	types.Table:  "{ open: m.%s, kind: %d, row: %s, key: %s, keyOf: (r) => r.%s, code: %s }",
	types.List:   "{ open: m.%s, kind: %d, row: %s, key: %s, keyOf: (r) => r[%s] }",
}

// driverValues write the entry of each kind of data-mode value, given its opener's name.
var driverValues = [types.Error + 1]func(*driver, *ir.Value, string) string{
	types.Record: recordValue, types.Table: tableValue, types.List: keyedValue,
}

// driverEncs are the dump of a field written in another encoding than its type's own (BINARY.md §4.2): a list of enum members as its mask.
var driverEncs = map[types.Enc]string{types.EncBits: "dBits(%s)"}

// driverDomains are the dump of a lookup parameter's domain: its count, or its keys (BINARY.md §4.12).
var driverDomains = [types.Error + 1]string{types.Enum: "dCount(%s)", types.Ref: "dKeys(%s)"}

// domainKeys are the keys of a parameter's domain of each kind, in the order the file writes them, as a TypeScript list.
var domainKeys = [types.Error + 1]func(*driver, *ir.ExportFn, int, ir.TypeRef) string{
	types.Enum: enumDomain, types.Ref: refDomain,
}

// driverPlain is a kind that is one function by itself.
func driverPlain(_ *driver, t ir.TypeRef) string { return driverTexts[t.Kind] }

// driverFloat is a Float or Float32, by its width in bits.
func driverFloat(_ *driver, t ir.TypeRef) string {
	if t.Bits == float32Bits {
		return fmt.Sprintf(driverTexts[types.Float], float32Bits)
	}
	return fmt.Sprintf(driverTexts[types.Float], float64Bits)
}

// driverEnum is an enum's position in its members.
func driverEnum(d *driver, t ir.TypeRef) string {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		d.g.failf(ErrMalformed, malformedDecl, d.g.at)
		return tsUndefined
	}
	return fmt.Sprintf(driverTexts[types.Enum], d.enumTable(e))
}

// driverOne is an optional, a list or a table inside a value: its element's dump in the kind's own.
func driverOne(d *driver, t ir.TypeRef) string {
	return fmt.Sprintf(driverTexts[t.Kind], d.dump(d.g.elem(t)))
}

// driverMap is a map or dependent map: its keys', then its values' dump.
func driverMap(d *driver, t ir.TypeRef) string {
	if t.Key == nil {
		d.g.failf(ErrMalformed, malformedNoKey, d.g.at)
		return tsUndefined
	}
	return fmt.Sprintf(driverTexts[types.Map], d.dump(*t.Key), d.dump(d.g.elem(t)))
}

// driverRef is a ref's key.
func driverRef(d *driver, t ir.TypeRef) string {
	return fmt.Sprintf(driverTexts[types.Ref], d.refKey(t))
}

// driverUnion is a literal union: the literal the value is, or its base's dump.
func driverUnion(d *driver, t ir.TypeRef) string {
	lits := make([]string, len(t.Literals))
	for i, l := range t.Literals {
		lits[i] = quote(l)
	}
	return fmt.Sprintf(driverTexts[types.LitUnion], joinArgs(lits), d.dump(d.g.elem(t)))
}

// driverRecord is a record's fields and stored fns.
func driverRecord(d *driver, t ir.TypeRef) string {
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		d.g.failf(ErrMalformed, malformedDecl, d.g.at)
		return tsUndefined
	}
	return d.declare(rec, func() string { return d.class(rec.Fields, rec.Methods) })
}

// driverCase is a case type's fields, without the case's ordinal.
func driverCase(d *driver, t ir.TypeRef) string {
	if t.Case == nil {
		d.g.failf(ErrMalformed, malformedDecl, d.g.at)
		return tsUndefined
	}
	return d.declare(t.Case, func() string { return d.class(t.Case.Fields, t.Case.Methods) })
}

// driverVariant is a variant's case's ordinal, then its fields.
func driverVariant(d *driver, t ir.TypeRef) string {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		d.g.failf(ErrMalformed, malformedDecl, d.g.at)
		return tsUndefined
	}
	return d.declare(v, func() string {
		arms := make([]string, len(v.Cases))
		for i, c := range v.Cases {
			arms[i] = d.pair(c.Wire, d.declare(c, func() string { return d.class(c.Fields, c.Methods) }))
		}
		return fmt.Sprintf(driverTexts[types.Variant], joinArgs(arms))
	})
}

// driverDependent is a dependent value: its arm's index among the arms that are not Never, then the arm's value.
func driverDependent(d *driver, t ir.TypeRef) string {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		d.g.failf(ErrMalformed, malformedDecl, d.g.at)
		return tsUndefined
	}
	return d.declare(dep, func() string {
		arms := make([]string, len(dep.Branches))
		for i, b := range dep.Branches {
			arms[i] = d.pair(b.Name, d.dump(b.Type))
		}
		return fmt.Sprintf(driverTexts[types.TypeApp], joinArgs(arms))
	})
}

// enumDomain is the members of an enum parameter, or false and true for a Bool's.
func enumDomain(d *driver, _ *ir.ExportFn, _ int, t ir.TypeRef) string {
	e, ok := t.Named.(*ir.Enum)
	if t.Kind == types.Bool {
		return boolKeyList
	}
	if !ok {
		d.g.failf(ErrMalformed, malformedDecl, d.g.at)
		return tsUndefined
	}
	return d.enumTable(e)
}

// refDomain is the keys of a ref parameter's domain, in the entries' order, which keys the reader's object (CODEGEN.md §8.3), then in the file's (BINARY.md §4.12).
func refDomain(d *driver, fn *ir.ExportFn, i int, t ir.TypeRef) string {
	if i >= len(fn.Domains) {
		d.g.failf(ErrMalformed, unsupportedFinite, d.g.at)
		return tsUndefined
	}
	entry := refDomainKeys(fn.Domains[i])
	file := refFileOrder(ir.RefLeaf(t), entry)
	return lbracket + joinArgs(quoteAll(entry)) + rbracket + listSep + lbracket + joinArgs(quoteAll(file)) + rbracket
}
