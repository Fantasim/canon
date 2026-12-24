package cgen

import (
	_ "embed"
	"fmt"
	"math"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// A probe's name line and a captured handle (CT-14).
var (
	//go:embed text/driver/capture.txt
	captureFormat string
	//go:embed text/driver/probe_name_line.txt
	probeNameLineFormat string
)

// A probe's case in the driver's switch, and the statics a captured handle is kept in (CT-14).
var (
	//go:embed text/driver_probe_case.txt
	probeCaseText string
	//go:embed text/driver_capture.txt
	captureStaticsText string
)

// probe is one of CT-14's death tests: its name, the C condition under which the dump reached it (a handle it
// captured), and the statements that must trap.
type probe struct {
	name, reached, code string
}

// probe adds a probe of kind, the dump always reaches, of accessor at.
func (d *driver) probe(kind, at, code string) {
	d.probes = append(d.probes, probe{name: kind + space + at, reached: oneText, code: code})
}

// probeTexts are the probes' names, one C string per line, and their cases.
func (d *driver) probeTexts() (string, string) {
	d.fnProbes()
	var names, cases strings.Builder
	for i, p := range d.probes {
		fmt.Fprintf(&names, probeNameLineFormat, quote(p.name, true))
		fmt.Fprintf(&cases, probeCaseText, i, p.reached, p.code)
	}
	return names.String(), cases.String()
}

// probeable reports a collection whose elements an At, or a map's KeyAt, gives without an out parameter (CS-14).
func probeable(t *ir.TypeRef) bool {
	switch {
	case t.Kind == types.Map || t.Kind == types.DepMap:
		return true
	case t.Elem == nil || t.Elem.Kind == types.Optional || t.Elem.Kind == types.TypeApp:
		return false
	}
	return t.Kind == types.List || t.Kind == types.Table
}

// indexWord is the accessor a probe reads a collection's element with: At, or a map's KeyAt.
func indexWord(t *ir.TypeRef) string {
	if t.Kind == types.Map || t.Kind == types.DepMap {
		return cruntime.CKeyAt
	}
	return cruntime.CAt
}

// readWord is the accessor that reads a collection's record or variant element into its view: ReadAt, or a map's ReadValueAt (CS-14).
func readWord(t *ir.TypeRef) string {
	if t.Kind == types.Map || t.Kind == types.DepMap {
		return cruntime.CReadValueAt
	}
	return cruntime.CReadAt
}

// capture keeps the first handle l the dump meets at position q, which the probe of its At past Len reads (CS-14, CT-14).
func (d *driver) capture(q string, t *ir.TypeRef, l string) string {
	if !probeable(t) {
		return ""
	}
	c := d.fresh(captureVar)
	fmt.Fprintf(&d.statics, captureStaticsText, d.container, c, handleType(t))
	at := d.g.pl.Accessor(q, indexWord(t))
	count := d.g.pl.Accessor(q, cruntime.CLen)
	d.probes = append(d.probes, probe{name: probePast + space + at, reached: c + captureHeld, code: fmt.Sprintf(captureTrapFormat, at, c, count)})
	if e := classOf(t.Elem); e != nil && e != d.rootClass && !d.viewless(e) {
		read := d.g.pl.Accessor(q, readWord(t))
		code := fmt.Sprintf(readAtTrapFormat, read, c, count, d.viewName(e))
		d.probes = append(d.probes, probe{name: probeReadAt + space + read, reached: c + captureHeld, code: code})
	}
	return fmt.Sprintf(captureFormat, c, l)
}

// captureCells keeps the first handle l the dump meets of finite method fn's cells, which the probe of cells, their reader, moves past the last row (CS-11, CT-14).
func (d *driver) captureCells(cells string, fn *ir.ExportFn, l string) string {
	name := probeCells + space + cells
	empty := func(dom []value.Value) bool { return len(dom) == 0 }
	if fn.Result.Kind == types.Optional || slices.ContainsFunc(fn.Domains, empty) || slices.ContainsFunc(d.probes, func(p probe) bool { return p.name == name }) {
		return ""
	}
	c := d.fresh(captureVar)
	fmt.Fprintf(&d.statics, captureStaticsText, d.container, c, listType)
	d.probes = append(d.probes, probe{name: name, reached: c + captureHeld, code: fmt.Sprintf(cellsTrapFormat, cells, c, d.paramArgs(fn, make([]int, len(fn.Params))))})
	return fmt.Sprintf(captureFormat, c, l)
}

// valueProbes are value it's probes (CT-14): At past Len of a collection value, Get of an id no entry holds and of one past its codes' type (DECISIONS 781 (1)), ReadRec
// past each recursive segment.
func (d *driver) valueProbes(it driverItem) {
	t := &it.v.Type
	at := func(word string) string { return d.g.pl.Accessor(it.root, word) }
	acquire := func(code string) string { return fmt.Sprintf(probeAcquireFormat, it.container, it.acquire, code) }
	if bt := bare(t); containedKinds[bt.Kind] && classOf(bt) == nil && probeable(bt) {
		past := fmt.Sprintf(callFormat, at(cruntime.CLen), selfName)
		d.probe(probePast, at(indexWord(bt)), acquire(fmt.Sprintf(voidCallFormat, at(indexWord(bt)), joinArgs(selfName, past))))
	}
	if outside, ok := d.idOutside(it.v); ok && t.Kind == types.Table {
		d.probe(probeGet, at(cruntime.CGet), acquire(fmt.Sprintf(voidCallFormat, at(cruntime.CGet), joinArgs(selfName, outside))))
	}
	if past, ok := d.idPast(it.v); ok {
		d.probe(probeGetPast, at(cruntime.CGet), acquire(fmt.Sprintf(voidCallFormat, at(cruntime.CGet), joinArgs(selfName, past))))
	}
	i := slices.IndexFunc(d.g.lay.Values, func(lv *clayout.Value) bool { return lv.Name == it.v.Name })
	if i < 0 {
		return
	}
	d.nestedRowProbes(it, d.g.lay.Values[i], acquire)
	for _, seg := range d.g.lay.Values[i].Segments {
		c := d.classNamed(seg.Class)
		if c == nil || d.viewless(c) {
			continue
		}
		pos := it.root
		if c != classOf(bare(t)) {
			pos = d.g.pl.SegmentPosition(it.root, t, c)
		}
		readRec := d.g.pl.Accessor(pos, cruntime.CReadRec)
		d.probe(probeReadRec, readRec, acquire(fmt.Sprintf(readRecTrapFormat, d.viewName(c), readRec, seg.Rows)))
	}
}

// nestedRowProbes are Key and GetId of a recursive table's first nested row, which no entry is (DECISIONS 760, 763 (3)).
func (d *driver) nestedRowProbes(it driverItem, lv *clayout.Value, acquire func(string) string) {
	t := &it.v.Type
	if t.Kind != types.Table || t.Elem == nil || len(lv.Segments) == 0 || lv.Segments[0].Rows <= lv.Len {
		return
	}
	if c := classOf(t.Elem); c == nil || !d.recursive[c.QName()] {
		return
	}
	row := d.g.pl.Row(it.root)
	for _, w := range []struct{ kind, word string }{{probeKey, cruntime.CKey}, {probeGetID, cruntime.CGetID}} {
		at := d.g.pl.Accessor(it.root, w.word)
		d.probe(w.kind, at, acquire(fmt.Sprintf(nestedRowTrapFormat, row, lv.Len, at)))
	}
}

// idOutside is an id value no entry of table v holds, as C writes it: the count of an id of positions, a code no entry
// has of a coded id (CS-09); false for a value with no id.
func (d *driver) idOutside(v *ir.Value) (string, bool) {
	if v.Type.Kind != types.Table || v.Type.Elem == nil {
		return "", false
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		return "", false
	}
	return d.outside(d.g.pl.IDName(rec), v) // a table of another package's record is keyed by this package's id (CS-16)
}

// idPast is a value past the codes' type of coded table v's id whose low bits are an entry's code (codeSet.past); false for any other value.
func (d *driver) idPast(v *ir.Value) (string, bool) {
	if v.Type.Kind != types.Table || v.Type.Coded == nil || v.Type.Elem == nil {
		return "", false
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		return "", false
	}
	return idCodes(v.Type.Coded).past(d.g.pl.IDName(rec))
}

// idCodes are a coded table's codes and their type (CS-09).
func idCodes(set *ir.IDSet) *codeSet {
	return &codeSet{codes: set.Codes, bits: width(ir.TypeRef{Bits: set.Bits}), signed: set.Signed}
}

// outside is a value of id type typ no entry of table v holds (CS-09).
func (d *driver) outside(typ string, v *ir.Value) (string, bool) {
	set := v.Type.Coded
	if set == nil {
		return fmt.Sprintf(castNumberFormat, typ, len(v.IDs)), true
	}
	codes := absentCodes(idCodes(set))
	if len(codes) == 0 {
		return "", false
	}
	return fmt.Sprintf(castFormat, typ, intMacro(width(ir.TypeRef{Bits: set.Bits}), set.Signed, codes[0])), true
}

// classNamed is the record or variant of qualified name qname, in the package or an import; nil for "" or none.
func (d *driver) classNamed(qname string) ir.Type {
	if qname == "" {
		return nil
	}
	pkgs := []*ir.Package{d.g.p}
	for _, ref := range d.g.p.Imports {
		if ref.Package != nil {
			pkgs = append(pkgs, ref.Package)
		}
	}
	for _, p := range pkgs {
		if i := slices.IndexFunc(p.Types, func(t ir.Type) bool { return t.QName() == qname }); i >= 0 {
			return p.Types[i]
		}
	}
	return nil
}

// viewless reports a record with no view, hence no Read, ReadAt, ReadRec or cursor (DECISIONS 780 (1), (2)).
func (d *driver) viewless(c ir.Type) bool {
	r, ok := c.(*ir.Record)
	return ok && d.g.pl.Viewless(r)
}

// fnProbes are the package lookups' probes (CS-25, CS-26, CT-14): a parameter no member holds, one past its codes' type (DECISIONS 781 (1)), and an integer outside its range with no canon_eval.
func (d *driver) fnProbes() {
	for _, fn := range d.g.p.Fns {
		if fn.Kind != ir.FnLookup || fn.Table == nil || slices.ContainsFunc(fn.Domains, func(dom []value.Value) bool { return len(dom) == 0 }) {
			continue
		}
		name := d.g.pl.FnName(fn)
		ev := ""
		if slices.ContainsFunc(fn.Params, func(p *ir.Param) bool { return p.Type.Kind == types.Int }) {
			ev = evArg
		}
		d.paramProbe(probeParam, fn, ev, d.paramOutside)
		d.paramProbe(probeParamPast, fn, ev, func(p *ir.Param, _ []value.Value) (string, bool) {
			return codesOf(&p.Type).past(d.leafType(&p.Type))
		})
		if k := slices.IndexFunc(fn.Params, func(p *ir.Param) bool { return p.Type.Kind == types.Int }); k >= 0 {
			d.probe(probeEval, name, d.lookupCall(fn, k, d.intOutside(fn.Domains[k]), nullText))
		}
	}
}

// paramProbe adds a probe of kind of lookup fn: a call whose first parameter that has a value of over, which no member holds, is given it.
func (d *driver) paramProbe(kind string, fn *ir.ExportFn, ev string, over func(*ir.Param, []value.Value) (string, bool)) {
	for k, p := range fn.Params {
		if x, ok := over(p, fn.Domains[k]); ok {
			d.probe(kind, d.g.pl.FnName(fn), d.lookupCall(fn, k, x, ev))
			return
		}
	}
}

// paramOutside is a value of a lookup parameter's type no member of its domain holds: an enum's or an id's; a Bool's
// and an Int's are none (the Int's fault is fnProbes' other probe).
func (d *driver) paramOutside(p *ir.Param, dom []value.Value) (string, bool) {
	en, isEnum := p.Type.Named.(*ir.Enum)
	switch {
	case p.Type.Kind == types.Enum && isEnum && en.Codes == nil:
		return fmt.Sprintf(castNumberFormat, d.enumName(en), len(en.Members)), true
	case p.Type.Kind == types.Enum && isEnum:
		s := enumCodes(en)
		if codes := absentCodes(s); len(codes) > 0 {
			return fmt.Sprintf(castFormat, d.enumName(en), intMacro(s.bits, s.signed, codes[0])), true
		}
	case p.Type.Kind == types.Ref:
		r := ir.RefLeaf(p.Type).Ref
		rec, ok := r.Elem.(*ir.Record)
		if v := d.refTable(r); ok && v != nil && len(dom) > 0 {
			return d.outside(d.g.planOf(r.Pkg).IDName(rec), v)
		}
	}
	return "", false
}

// codesOf are the codes of a @codes enum or a coded ref, nil for a type without (CS-08, CS-09).
func codesOf(t *ir.TypeRef) *codeSet {
	if en, ok := t.Named.(*ir.Enum); ok && t.Kind == types.Enum && en.Codes != nil {
		return enumCodes(en)
	}
	if leaf := ir.RefLeaf(*t); t.Kind == types.Ref && leaf.Coded != nil {
		return idCodes(leaf.Coded)
	}
	return nil
}

// enumCodes are a @codes enum's codes and their type (CS-08).
func enumCodes(en *ir.Enum) *codeSet {
	s := &codeSet{bits: width(*en.Codes), signed: en.Codes.Signed}
	for _, m := range en.Members {
		s.codes = append(s.codes, m.Code)
	}
	return s
}

// refTable is the table a ref names, in the package or a baked or coded import (CS-15).
func (d *driver) refTable(r *ir.RefTarget) *ir.Value {
	if r.Pkg != d.g.p.Name {
		return d.g.foreignTable(r)
	}
	i := slices.IndexFunc(d.g.p.Values, func(v *ir.Value) bool { return v.Name == r.Value && v.Type.Kind == types.Table })
	if i < 0 {
		return nil
	}
	return d.g.p.Values[i]
}

// intOutside is an integer past a parameter's domain: one past its greatest, or one below its least at MaxInt64.
func (d *driver) intOutside(dom []value.Value) string {
	lo, _ := dom[0].(*value.Int)
	hi, _ := dom[len(dom)-1].(*value.Int)
	if lo == nil || hi == nil {
		d.malformed(nullText)
		return zeroText
	}
	if hi.V < math.MaxInt64 {
		return intMacro(bits64, true, hi.V+1)
	}
	return intMacro(bits64, true, lo.V-1)
}

// lookupCall calls lookup fn with parameter k as over and the others at their domains' first values, ev first when it
// takes a canon_eval (CS-25, CS-26).
func (d *driver) lookupCall(fn *ir.ExportFn, k int, over, ev string) string {
	var args []string
	if ev != "" {
		args = append(args, ev)
	}
	for j, p := range fn.Params {
		if j == k {
			args = append(args, over)
			continue
		}
		args = append(args, d.paramValue(p, 0, fn.Domains[j]))
	}
	call, decl := strings.Join(args, argSep), ""
	if ev == evArg {
		decl = evalDecl
	}
	if fn.Result.Kind != types.Optional {
		return decl + fmt.Sprintf(voidCallFormat, d.g.pl.FnName(fn), call)
	}
	typ := d.g.pl.Row(d.g.pl.ResultPosition(fn))
	if ir.FnResult(fn) == nil {
		typ = d.leafType(bare(&fn.Result))
	}
	return decl + fmt.Sprintf(optLookupFormat, typ, d.g.pl.FnName(fn), joinArgs(call, optOut))
}
