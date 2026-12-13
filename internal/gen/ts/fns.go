package tsgen

import (
	"cmp"
	_ "embed"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Generated text of two or more lines, read from text/.
var (
	//go:embed text/getter_format.txt
	getterFormat string
	//go:embed text/function_format.txt
	functionFormat string
	//go:embed text/lookup_body_format.txt
	lookupBodyFormat string
	//go:embed text/private_const_format.txt
	privateConstFormat string
)

// fnSite is an export fn with what owns it: a record or case for a method, nothing for a package fn.
type fnSite struct {
	fn    *ir.ExportFn
	rec   *ir.Record // a record's method
	cs    *ir.Case   // a case's method
	label string     // <T>.<fn>, or <fn> at package level: the Canon name failures print
}

// fnSites are the fns written as functions, in declaration order (ExportFn.Order, CONFORMANCE.md §7.2): translated methods and the package fns; a record's other methods are properties.
func (g *gen) fnSites() []fnSite {
	var out []fnSite
	for _, t := range g.p.Types {
		switch x := t.(type) {
		case *ir.Record:
			out = g.methodSites(out, x.Name, x.Methods, func(s *fnSite) { s.rec = x })
		case *ir.Variant:
			for _, c := range x.Cases {
				out = g.methodSites(out, x.Name+dot+c.Name, c.Methods, func(s *fnSite) { s.cs = c })
			}
		}
	}
	for _, fn := range g.p.Fns {
		out = append(out, fnSite{fn: fn, label: fn.Name})
	}
	slices.SortStableFunc(out, func(a, b fnSite) int { return cmp.Compare(a.fn.Order, b.fn.Order) })
	return out
}

// methodSites adds the translated methods of one owner.
func (g *gen) methodSites(out []fnSite, owner string, fns []*ir.ExportFn, set func(*fnSite)) []fnSite {
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			continue
		}
		s := fnSite{fn: fn, label: owner + dot + fn.Name}
		set(&s)
		out = append(out, s)
	}
	return out
}

// fns writes the export fns: a package-level precomputed fn returns its value, a lookup indexes a dense table, a translated fn is a pure function and its public form (CODEGEN.md §5.10).
func (g *gen) fns() {
	for _, s := range g.fnSites() {
		g.fn(s)
	}
}

func (g *gen) fn(s fnSite) {
	defer g.enter(s.label)()
	switch s.fn.Kind {
	case ir.FnTranslated:
		g.translated(s)
	case ir.FnLookup:
		g.lookup(s)
	default:
		g.precomputed(s.fn)
	}
}

// fnName is a package-level fn's name: ir.TSLowerCamel(fn), or its override (CODEGEN.md §3.3).
func fnName(fn *ir.ExportFn) string { return escape(ir.TSEffective(fn.TS, ir.TSLowerCamel(fn.Name))) }

// precomputed is `export function foo(): T { return value; }`; a composite value is built once, in a private constant, frozen (a map is already read-only).
func (g *gen) precomputed(fn *ir.ExportFn) {
	name := g.declare(fnName(fn), fn.Name)
	if fn.Value == nil {
		g.failf(ErrMalformed, malformedNoValue, fn.Name, g.at)
		return
	}
	typ, text := g.posType(fn.Result, fn.BigInt), g.posLit(fn.Result, fn.Value, fn.BigInt)
	doc := docComment("", fn.Doc)
	switch fn.Result.Kind {
	case types.Record, types.Variant, types.Case, types.List, types.Table:
		table := g.declare(ir.TSUpperSnake(fn.Name), fn.Name)
		g.add(fmt.Sprintf(frozenConstFormat, table, typ, g.helper(canonFreezeName), text))
		g.add(doc + fmt.Sprintf(getterFormat, name, typ, table))
	case types.Map, types.DepMap:
		table := g.declare(ir.TSUpperSnake(fn.Name), fn.Name)
		g.add(fmt.Sprintf(privateConstFormat, table, typ, text))
		g.add(doc + fmt.Sprintf(getterFormat, name, typ, table))
	default:
		g.add(doc + fmt.Sprintf(getterFormat, name, typ, text))
	}
}

// lookup is a function over a dense table of every answer, indexed by the parameters' ordinals, the first varying slowest: an integer parameter is checked on entry, E8303, E3201, E3204 in that order and parameter by parameter, then read at x − lo (CODEGEN.md §5.10, DECISIONS 530 (D-INTLOOKUP)).
func (g *gen) lookup(s fnSite) {
	fn := s.fn
	name := g.declare(fnName(fn), fn.Name)
	tab := fn.Table
	if tab == nil || len(tab.Domains) != len(fn.Params) {
		g.failf(ErrMalformed, malformedNoTable, fn.Name, g.at)
		return
	}
	table := g.declare(ir.TSUpperSnake(fn.Name), fn.Name)
	typ := g.posType(fn.Result, fn.BigInt)
	cells := make([]string, len(tab.Cells))
	for i, c := range tab.Cells {
		cells[i] = g.posLit(fn.Result, c, fn.BigInt)
	}
	g.add(fmt.Sprintf(arrayConstFormat, table, typ, g.cellsFrozen(typ, cells, tab, fn.Result)))
	params := make([]string, len(fn.Params))
	index := make([]string, len(fn.Params))
	var body strings.Builder
	for i, p := range fn.Params {
		pn := g.bind(p.Name)
		params[i] = pn + keyValueSep + g.argType(p.Type, fn.BigInt)
		body.WriteString(g.entryChecks(input{canon: p.Name, name: pn, t: p.Type, big: fn.BigInt, param: p}))
		index[i] = g.indexTerm(p.Type, pn, tab.Domains[i], tab.Domains[i+1:], fn.BigInt)
	}
	fmt.Fprintf(&body, lookupBodyFormat, table, strings.Join(index, plusSep))
	g.add(docComment("", fn.Doc) + fmt.Sprintf(functionFormat, name, strings.Join(params, listSep), typ, body.String()))
	if len(fn.Vectors) > 0 {
		g.pures = append(g.pures, &pureFn{site: s, public: name, pure: name, inputs: g.inputsOf(s)})
	}
}

// cellsFrozen is the cells deep-frozen; a composite result goes through canonList, a cell at a time (DECISIONS 370).
func (g *gen) cellsFrozen(typ string, cells []string, tab *ir.LookupTable, result ir.TypeRef) string {
	layout := func(items []string) string {
		if len(items) == 0 {
			return blockArray(items)
		}
		return lbracket + newline + g.cellLines(items, tab, result) + newline + rbracket
	}
	return g.frozenArray(typ, cells, typedElem(result), layout)
}

// cellLines lays the cells out: one per line when a cell is a composite value, else a line for each run of the innermost parameter, split in chunks of cellsPerLine.
func (g *gen) cellLines(cells []string, tab *ir.LookupTable, result ir.TypeRef) string {
	run := 1
	if n := len(tab.Domains); n > 0 && scalarResult(result) {
		run = min(max(len(tab.Domains[n-1]), 1), cellsPerLine)
	}
	var lines []string
	for start := 0; start < len(cells); start += run {
		lines = append(lines, indent+strings.Join(cells[start:min(start+run, len(cells))], listSep)+comma)
	}
	return strings.Join(lines, newline)
}

// indexTerm is a parameter's ordinal times the number of cells it strides over: Bool as `(x ? 1 : 0)`, an enum or a table's ids through a private index, an integer as x − lo, `Number(x − lo)` for a bigint (CODEGEN.md §5.10; ADR-0027 §11.1).
func (g *gen) indexTerm(t ir.TypeRef, param string, own []value.Value, later [][]value.Value, big bool) string {
	stride := int64(1)
	for _, d := range later {
		stride = satMul(stride, int64(len(d)))
	}
	term := g.ordinal(t, param, own, big)
	if stride == 1 {
		return term
	}
	return fmt.Sprintf(strideFormat, term, stride)
}

// satMul is a × b, saturating at the largest int64 (a table past it has no cell to read).
func satMul(a, b int64) int64 {
	if a != 0 && b > math.MaxInt64/a {
		return math.MaxInt64
	}
	return a * b
}

// ordinal is the position of a parameter value in its domain; own is its domain, an integer's ascending from its lower bound, a bigint one made a number once its range is checked.
func (g *gen) ordinal(t ir.TypeRef, param string, own []value.Value, big bool) string {
	switch {
	case t.Kind == types.Bool:
		return fmt.Sprintf(boolOrdinalFormat, param)
	case t.Kind == types.Int && big:
		return fmt.Sprintf(toNumberFormat, g.intOrdinal(param, own, big))
	case t.Kind == types.Int:
		return g.intOrdinal(param, own, big)
	case t.Kind == types.Enum:
		return fmt.Sprintf(indexOfFormat, g.indexConst(t.Named), param)
	case t.Kind == types.Ref && ir.IsTableRef(t.Ref) && t.Ref.Elem != nil:
		return fmt.Sprintf(indexOfFormat, g.idIndexConst(t.Ref), param)
	}
	g.failf(ErrMalformed, malformedDomainType, g.at)
	return param
}

// intOrdinal is an integer parameter's x − lo, x itself when lo is 0 or the domain is unknown.
func (g *gen) intOrdinal(param string, own []value.Value, big bool) string {
	if len(own) == 0 {
		return param
	}
	if lo := as[value.Int](g, own[0]).V; lo != 0 {
		return g.offset(param, lo, big)
	}
	return param
}

// offset is x − lo, written x + |lo| for a negative lower bound whose negation fits; its literal a bigint with big.
func (g *gen) offset(param string, lo int64, big bool) string {
	if lo < 0 && lo != math.MinInt64 {
		return fmt.Sprintf(offsetUpFormat, param, g.intLit(-lo, big))
	}
	return fmt.Sprintf(offsetFormat, param, g.intLit(lo, big))
}

// indexConst is the private index of an enum: this file's own, or the one it builds from the owner's Members (CODEGEN.md §5.2, DECISIONS 402).
func (g *gen) indexConst(e ir.Type) string {
	if en, ok := e.(*ir.Enum); ok && en.Pkg != g.p.Name {
		return g.foreignEnumIndex(en)
	}
	return g.ownIDIndex(typeName(e))
}

// idIndexConst is the private index of a table's ids: this file's own, or the one it builds from the owner's Members.
func (g *gen) idIndexConst(r *ir.RefTarget) string {
	if r.Pkg != g.p.Name {
		return g.foreignIDIndex(r)
	}
	return g.ownIDIndex(idName(r.Elem))
}

// scalarResult reports a result that fits many to a line: a scalar, an enum, a ref, or an optional of one.
func scalarResult(t ir.TypeRef) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		return scalarResult(*t.Elem)
	}
	switch t.Kind {
	case types.List, types.Map, types.DepMap, types.Table, types.Record, types.Variant, types.Case:
		return false
	default:
		return true
	}
}

// argType is the type of a lookup function's parameter: a Bool is boolean, an integer a number or with big a bigint, an enum or a ref its own type.
func (g *gen) argType(t ir.TypeRef, big bool) string {
	if t.Kind == types.Bool {
		return tsBoolean
	}
	if t.Kind == types.Int {
		return g.posType(t, big)
	}
	return g.keyType(t, false)
}
