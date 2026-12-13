package tsgen

import (
	_ "embed"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Generated text of two or more lines, read from text/.
var (
	//go:embed text/test_format.txt
	testFormat string
	//go:embed text/test_columns_format.txt
	testColumnsFormat string
	//go:embed text/import_pure_format.txt
	importPureFormat string
)

//go:embed text/canon_catch.ts.txt
var canonCatchText string

// conformance is <last>.conformance.test.ts: one test per translated fn in declaration order, each a table of vectors and a loop calling the pure function (CONFORMANCE.md §7); "" without a translated fn.
func (g *gen) conformance() string {
	if len(g.pures) == 0 {
		return ""
	}
	names := map[string]bool{canonEvalErrorName: true}
	imported := map[string]bool{canonEvalErrorName: true}
	for _, p := range g.pures {
		names[testName(p.pure)] = true
		imported[importText(p.pure)] = true
	}
	var tests []string
	for _, p := range g.pures {
		tests = append(tests, g.conformanceTest(p, names))
	}
	var b strings.Builder
	fmt.Fprintf(&b, markerFormat, g.p.Dir)
	fmt.Fprintf(&b, conformanceDocFormat, g.p.Name)
	b.WriteString(importNodeTest + newline + importNodeAssert + newline)
	fmt.Fprintf(&b, importPureFormat, strings.Join(slices.Sorted(maps.Keys(imported)), listSep), "./"+strings.TrimSuffix(g.e.FileName, path.Ext(g.e.FileName))+jsExt)
	b.WriteString(newline + canonCatchText)
	for _, t := range tests {
		b.WriteString(newline + t)
	}
	return b.String()
}

// testName is the name a conformance file calls the pure function by: its own, unless the file declares it (a loop's local, a column, `test`, `assert`, `canonCatch`), when it is imported under a `$`-suffixed alias (CODEGEN.md §3.4).
func testName(pure string) string {
	if slices.Contains(reservedLoop, pure) || wantColumn.MatchString(pure) {
		return pure + escapeMark
	}
	return pure
}

// importText is the import specifier of a pure function: `name`, or `name as alias` when the file calls it by another.
func importText(pure string) string {
	if alias := testName(pure); alias != pure {
		return fmt.Sprintf(importAliasFormat, pure, alias)
	}
	return pure
}

// conformanceTest is one fn's test (CONFORMANCE.md §7.2); taken are the names the loop variables must not shadow.
func (g *gen) conformanceTest(p *pureFn, taken map[string]bool) string {
	defer g.enter(p.site.label)()
	cols := g.resultColumns(p)
	locals := loopNames(p.inputs, taken, cols)
	types := g.tupleTypes(p, cols)
	rows := make([]string, len(p.site.fn.Vectors))
	for i, v := range p.site.fn.Vectors {
		rows[i] = indent + indent + g.vectorRow(p, v, cols)
	}
	shown := make([]string, len(locals))
	for i, in := range p.inputs {
		shown[i] = shownText(in, locals[i])
	}
	label := p.site.label
	call := fmt.Sprintf(callFormat, testName(p.pure), strings.Join(locals, listSep))
	args := strings.Join(shown, listSep)
	if cols != nil {
		names := append(slices.Clone(locals), columnNames(cols)...)
		return fmt.Sprintf(testColumnsFormat, label, strings.Join(types, listSep), strings.Join(rows, newline),
			strings.Join(append(names, vectorCode), listSep), call, fmt.Sprintf(messageFormat, label, args), g.columnChecks(p, cols, label, args))
	}
	return fmt.Sprintf(testFormat, label, strings.Join(types, listSep), strings.Join(rows, newline),
		strings.Join(append(locals, vectorWant, vectorCode), listSep), call, fmt.Sprintf(messageFormat, label, args), fmt.Sprintf(failureFormat, label, args))
}

// shownText is `name=${local}` in a failure message, a list `[e1, e2]` (CONFORMANCE.md §7.2).
func shownText(in input, local string) string {
	if in.t.Kind == types.List {
		return in.canon + "=" + fmt.Sprintf(listShownFormat, local)
	}
	return fmt.Sprintf(shownFormat, in.canon, local)
}

// loopNames are the loop variables of a test: the inputs' names, `$`-suffixed while they would shadow another name of the file or one of the expected-value columns (CODEGEN.md §3.4).
func loopNames(inputs []input, taken map[string]bool, cols []ir.ResultColumn) []string {
	used := maps.Clone(taken)
	for _, k := range reservedLoop {
		used[k] = true
	}
	for _, c := range cols {
		used[c.Name] = true
	}
	out := make([]string, len(inputs))
	for i, in := range inputs {
		name := in.name
		for used[name] {
			name += escapeMark
		}
		used[name], out[i] = true, name
	}
	return out
}

// tupleTypes are the element types of a vector: the inputs, the expected value or each expected-value column, the expected code; a primitive is spelled out, anything else is read off the function's own signature.
func (g *gen) tupleTypes(p *pureFn, cols []ir.ResultColumn) []string {
	out := make([]string, 0, len(p.inputs)+len(cols)+vectorTail)
	for i, in := range p.inputs {
		if prim, ok := primitive(in.t, in.optional, in.big); ok {
			out = append(out, prim)
			continue
		}
		out = append(out, fmt.Sprintf(paramTypeFormat, p.pure, i))
	}
	switch {
	case cols != nil:
		for _, c := range cols {
			out = append(out, g.columnType(p, c))
		}
	default:
		if prim, ok := primitive(p.site.fn.Result, false, p.site.fn.BigInt); ok {
			out = append(out, prim)
		} else {
			out = append(out, fmt.Sprintf(returnTypeFormat, p.pure))
		}
	}
	return append(out, tsString)
}

// primitive is the TypeScript type of a number, bigint (an integer or a Duration held as one, big), boolean or string input.
func primitive(t ir.TypeRef, optional, big bool) (string, bool) {
	s, ok := scalarTypes[t.Kind]
	switch {
	case big && (t.Kind == types.Int || t.Kind == types.Duration):
		s, ok = tsBigint, true
	case t.Kind == types.Int:
		s, ok = tsNumber, true
	}
	if ok && optional {
		s = fmt.Sprintf(nullableFormat, s)
	}
	return s, ok
}

// vectorRow is `[inputs..., want, code]`, or the expected-value columns for want: the TS expectation of the vector (CONFORMANCE.md §4); its inputs are the reads of self and of the structured parameters, then the arguments a structured parameter does not hold (DECISIONS 528 (D-STRUCTVEC)).
func (g *gen) vectorRow(p *pureFn, v *ir.Vector, cols []ir.ResultColumn) string {
	vals := slices.Clone(v.Recv)
	for _, a := range v.Args {
		if a != nil {
			vals = append(vals, a)
		}
	}
	if len(vals) != len(p.inputs) {
		g.failf(ErrMalformed, malformedVector, g.at)
		return tsUndefined
	}
	cells := make([]string, 0, len(vals)+len(cols)+vectorTail)
	for i, in := range p.inputs {
		cells = append(cells, g.vectorLit(in.t, vals[i], in.big))
	}
	if cols != nil {
		cells = append(cells, g.columnCells(p.site.fn, cols, v)...)
	} else {
		big := p.site.fn.BigInt
		want := g.placeholder(p.site.fn.Result, big)
		if v.TSCode == "" {
			want = g.vectorLit(p.site.fn.Result, v.TSWant, big)
		}
		cells = append(cells, want)
	}
	return lbracket + strings.Join(append(cells, quote(string(v.TSCode))), listSep) + rbracket + comma
}

// vectorLit is a vector value (CONFORMANCE.md §4, §5, §7.2): an integer outside the safe range as its nearest double, or held as a bigint (big) its exact bigint literal (`-9223372036854775808n`), a float in ECMAScript form, a variant read as its kind, a list as an array, an absent optional as null.
func (g *gen) vectorLit(t ir.TypeRef, v value.Value, big bool) string {
	switch x := v.(type) {
	case *value.Int:
		return g.intLit(x.V, big)
	case *value.Dur:
		return g.intLit(x.Ms, big)
	case *value.CaseKind:
		return quote(g.caseWire(t.Named, x.Index))
	case *value.Record:
		if c, ok := ir.CaseOf(x); ok && t.Kind == types.Variant {
			return quote(g.caseWire(t.Named, c.Index))
		}
	case *value.None:
		return tsNull
	case *value.List:
		return g.vectorList(t, x, big)
	case nil:
	default:
		return g.lit(t, v, false)
	}
	g.failf(ErrMalformed, malformedVectorValue, v, kindText(t.Kind), g.at)
	return tsUndefined
}

// vectorList is `[e1, e2]`, each element a vector value of the list's element type.
func (g *gen) vectorList(t ir.TypeRef, l *value.List, big bool) string {
	if t.Kind != types.List {
		g.failf(ErrMalformed, malformedVectorValue, l, kindText(t.Kind), g.at)
		return tsUndefined
	}
	elem := g.elem(t)
	out := make([]string, len(l.Elems))
	for i, e := range l.Elems {
		out[i] = g.vectorLit(elem, e, big)
	}
	return lbracket + strings.Join(out, listSep) + rbracket
}

// placeholder is the value a row holds when an error code is expected: false, "", 0, 0n for a bigint (big) or undefined.
func (g *gen) placeholder(t ir.TypeRef, big bool) string {
	switch t.Kind {
	case types.Bool:
		return strconv.FormatBool(false)
	case types.String, types.LitUnion:
		return emptyString
	case types.Int, types.Duration:
		return g.intLit(0, big)
	case types.Float:
		return zeroLit
	default:
		return tsUndefined
	}
}
