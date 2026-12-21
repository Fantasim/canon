package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/conformance_open.txt
	conformanceOpenText string
	//go:embed text/run_open.txt
	runOpenText string
	//go:embed text/run_close.txt
	runCloseText string
)

// vectorSet is one translated function's table of vectors and how the loop calls it.
type vectorSet struct {
	fn         *ir.ExportFn
	label      string // <T>.<fn> or <fn>, as failures name it
	call       string // the pure function
	owner      string // the class whose method it is, "" for a package fn
	structName string
	arrayName  string
	inputs     []input   // the reads, then the parameters that are not structured
	want       input     // the expected result
	cols       []wantCol // a record or optional result's expected columns (ir.ResultColumns), nil for any other result
}

// input is one input of a vector, or its expected result: its Canon name, its C++ field, its type; a list's pool of elements.
type input struct {
	name, field string
	t           ir.TypeRef
	optional    bool
	pool        string
}

// conformance is <last>_conformance.gen.cpp (CONFORMANCE.md §7, CPP-06, decision 192).
func (g *gen) conformance() []byte {
	sets := g.vectorSets()
	var body writer
	body.write(conformanceOpenText)
	g.showHelpers(&body, sets)
	for _, s := range sets {
		g.vectorTable(&body, s)
	}
	body.printf(runOpenText, g.pl.RunConformanceName())
	g.floatCanary(&body)
	for _, s := range sets {
		g.vectorLoop(&body, s)
	}
	body.write(runCloseText)
	var w writer
	w.printf(markerFormat, g.p.Dir)
	w.printf(conformanceHeaderFormat, g.p.Name)
	w.linef(0, includeQuotedFormat, g.last+cppruntime.HeaderSuffix)
	w.blank()
	includes(&w, body.String(), nil)
	g.namespaceBody(&w, g.emit.Namespace+scopeSep+conformanceNS, body.String(), "")
	return w.bytes()
}

// floatCanary is the run's first check after its handler: a fault of the floating-point environment is one failure (CONFORMANCE.md §5, §7.2).
func (g *gen) floatCanary(w *writer) {
	w.linef(1, floatCanaryFmt)
	w.linef(depthTwo, canaryPrintFmt, quote(fmt.Sprintf(canaryMsgFmt, g.p.Name)))
	w.linef(depthTwo, failuresIncrement)
	w.linef(1, closeBrace)
}

// vectorSets are the translated methods with vectors in declaration order, then the package-level fns with vectors, each called by its qualified name, ::<namespace>::<Name>.
func (g *gen) vectorSets() []vectorSet {
	sc := newScope(conformanceNS)
	for _, n := range []string{codeGlobal, captureFunc, showFunc} {
		g.fail(sc.add(n, conformanceNS))
	}
	var out []vectorSet
	for _, m := range g.vectoredMethods() {
		owner := g.className(m.class)
		label := m.class.canonName() + qnameSep + m.fn.Name
		out = append(out, g.vectorSet(sc, m.fn, label, owner, g.own()+detailPrefix+g.pl.PureName(owner, m.fn)))
	}
	for _, fn := range g.vectored() {
		call := g.own() + g.pl.FnName(fn) // qualified: no vector, result or local of the loop hides it
		if pure := g.pl.SplitPureName(fn); pure != "" {
			call = g.own() + detailPrefix + pure // the conformance test calls the pure function (CODEGEN.md §5.10)
		}
		out = append(out, g.vectorSet(sc, fn, fn.Name, "", call))
	}
	return out
}

func (g *gen) vectorSet(sc *scope, fn *ir.ExportFn, label, owner, call string) vectorSet {
	vec := g.pl.Vector(owner, fn)
	s := vectorSet{fn: fn, label: label, call: call, owner: owner, structName: vec.Struct, arrayName: vec.Table}
	for _, n := range []string{s.structName, s.arrayName} {
		g.fail(sc.add(n, label))
	}
	own := []string{codeField}
	for _, c := range ir.ResultColumns(fn) {
		own = append(own, c.Name)
	}
	for _, r := range fn.Reads {
		s.inputs = append(s.inputs, g.newInput(s, own, r.Name, r.Type, r.Optional))
	}
	for _, p := range fn.Params {
		switch {
		case ir.Structured(p.Type):
		case p.Type.Kind == types.Optional && p.Type.Elem != nil:
			s.inputs = append(s.inputs, g.newInput(s, own, p.Name, *p.Type.Elem, true))
		default:
			s.inputs = append(s.inputs, g.newInput(s, own, p.Name, p.Type, false))
		}
	}
	s.want = input{name: wantField, field: wantField, t: fn.Result}
	s.cols = g.resultColumns(fn)
	fields := newScope(s.structName)
	for _, in := range append(slices.Clip(s.inputs), s.wants()...) {
		g.fail(fields.add(in.field, label))
	}
	g.fail(fields.add(codeField, label))
	return s
}

// newInput is an input column: its field escaped with `_` when it takes an expected column's name or the code's (CONFORMANCE.md §7.2), a list's pool named by the plan.
func (g *gen) newInput(s vectorSet, own []string, name string, t ir.TypeRef, optional bool) input {
	in := input{name: name, field: g.fnParam(name), t: t, optional: optional}
	if slices.Contains(own, name) {
		in.field = name + underscore
	}
	if t.Kind == types.List {
		in.pool = g.pl.Pool(s.owner, s.fn, in.field)
	}
	return in
}

// wants are the vector's expected members: the result, or its columns.
func (s vectorSet) wants() []input {
	if s.cols == nil {
		return []input{s.want}
	}
	out := make([]input, len(s.cols))
	for i, c := range s.cols {
		out[i] = c.input
	}
	return out
}

// vectorTable is one function's vector struct, its members free constants, its list pools, and its constexpr array (DECISIONS 543).
func (g *gen) vectorTable(w *writer, s vectorSet) {
	leave := g.enter(s.label)
	defer leave()
	pools := map[string]*pool{}
	var rows []string
	for _, v := range s.fn.Vectors {
		rows = append(rows, strings.Join(g.vectorCells(s, v, pools), listSep))
	}
	w.printf(structOpenFormat, s.structName)
	for _, in := range append(slices.Clip(s.inputs), s.wants()...) {
		w.linef(1, fieldDeclFormat, g.vectorMember(in), in.field)
	}
	w.linef(1, codeFieldLine)
	w.line(closeClass)
	w.blank()
	for _, in := range s.inputs {
		if in.pool != "" {
			g.writePool(w, in, pools[in.pool])
		}
	}
	w.printf(arrayOpenFormat, s.structName, s.arrayName)
	for _, r := range rows {
		w.linef(1, vectorRowFormat, r)
	}
	w.line(closeClass)
	w.blank()
}

// vectorCells are one vector's initializers: the inputs (the receiver's and structured parameters' reads, then the other arguments), the result, the code.
func (g *gen) vectorCells(s vectorSet, v *ir.Vector, pools map[string]*pool) []string {
	values := slices.Clone(v.Recv)
	for i, a := range v.Args {
		if i >= len(s.fn.Params) || !ir.Structured(s.fn.Params[i].Type) {
			values = append(values, a)
		}
	}
	if len(values) != len(s.inputs) {
		g.fail(fmt.Errorf("%w: a vector of %s does not match its signature", ErrMalformed, g.at))
		return []string{cppInvalid}
	}
	var cells []string
	for i, x := range values {
		in := s.inputs[i]
		switch {
		case x == nil && !in.optional:
			g.fail(fmt.Errorf("%w: a vector of %s without a value for %s", ErrMalformed, g.at, in.name))
			return []string{cppInvalid}
		case in.pool != "":
			cells = append(cells, g.poolCell(in, x, pools))
		default:
			cells = append(cells, g.cell(in, x))
		}
	}
	return append(append(cells, g.wantCells(s, v)...), quote(string(v.Code)))
}

// wantCells are a vector's expected members: placeholders under an expected code.
func (g *gen) wantCells(s vectorSet, v *ir.Vector) []string {
	want := v.Want
	if v.Code != "" {
		want = nil
	}
	if s.cols == nil {
		return []string{g.cell(s.want, want)}
	}
	return g.columnCells(s.cols, want)
}

// vectorLoop runs one table, the call building each view and optional: the code, then the value, floats bitwise (CONFORMANCE.md §5, §7.2).
func (g *gen) vectorLoop(w *writer, s vectorSet) {
	leave := g.enter(s.label)
	defer leave()
	args := make([]string, len(s.inputs))
	for i, in := range s.inputs {
		args[i] = g.argument(in)
	}
	w.linef(1, loopOpenFormat, s.structName, s.arrayName)
	w.linef(depthTwo, resetCodeLine)
	got := fmt.Sprintf(helperFormat, s.call, strings.Join(args, listSep))
	if s.fn.Kind == ir.FnLookup {
		got = g.lookupGot(s.fn, got)
	}
	w.linef(depthTwo, gotFormat, g.pureResult(s.fn.Result), got)
	if s.cols != nil {
		g.columnChecks(w, s)
		w.linef(1, closeBrace)
		return
	}
	differs := fmt.Sprintf(differsFormat, gotVar, g.argument(s.want))
	if s.fn.Result.Kind == types.Float {
		differs = fmt.Sprintf(memcmpFormat, gotVar, vectorPrefix+wantField, gotVar)
	}
	w.linef(depthTwo, failTestFormat, differs)
	w.lineAt(depthThree, g.failurePrint(s))
	w.linef(depthThree, failuresIncrement)
	w.linef(depthTwo, closeBrace)
	w.linef(1, closeBrace)
}

// failurePrint is `<package>: <T>.<fn>(<name>=<value>, …) = <got> [<code>], canon says <want> [<code>]`.
func (g *gen) failurePrint(s vectorSet) string {
	var names, args []string
	for _, in := range s.inputs {
		spec, arg := g.printInput(in)
		names = append(names, in.name+equals+spec)
		args = append(args, arg)
	}
	gotSpec, gotArg := g.printArg(s.fn.Result, gotVar)
	wantSpec, wantArg := g.printInput(s.want)
	format := fmt.Sprintf(failureTextFormat, g.p.Name, s.label, strings.Join(names, listSep), gotSpec, wantSpec)
	args = append(args, gotArg, codeArgs(codeGlobal), wantArg, vectorPrefix+codeField)
	return wrapCall(append([]string{stderrArg, quote(format)}, args...))
}

// wrapCall is the fprintf call, its arguments packed into lines of at most callColumns
// columns, aligned under the first one; the format string stands on its own line.
func wrapCall(args []string) string {
	indent := strings.Repeat(space, depthThree*len(indentUnit)+len(fprintfOpen))
	head, rest := args[:formatArgs], args[formatArgs:]
	lines := []string{fprintfOpen + head[0] + comma, indent + head[1] + comma}
	cur := ""
	for i, a := range rest {
		if i == len(rest)-1 {
			a += callClose
		} else {
			a += comma
		}
		switch {
		case cur == "":
			cur = indent + a
		case len(cur)+len(space)+len(a) > callColumns:
			lines, cur = append(lines, cur), indent+a
		default:
			cur += space + a
		}
	}
	return strings.Join(append(lines, cur), newline)
}

// printArg is the printf conversion and argument of a value v of type t.
func (g *gen) printArg(t ir.TypeRef, v string) (spec, arg string) {
	switch t.Kind {
	case types.Int, types.Duration:
		return specInt, fmt.Sprintf(longLongFormat, v)
	case types.Float:
		return specFloat, fmt.Sprintf(doubleFormat, v)
	case types.Bool:
		return specString, fmt.Sprintf(boolTextFormat, v)
	case types.Enum, types.Variant:
		return specView, codeArgs(fmt.Sprintf(helperFormat, ir.CppToName, v))
	case types.Ref:
		if _, id := g.idEnum(t); id {
			return specView, codeArgs(fmt.Sprintf(helperFormat, ir.CppToWire, v))
		}
		if t.Key != nil {
			return g.printArg(*t.Key, v)
		}
	default:
	}
	return specView, codeArgs(v)
}

// codeArgs are the `%.*s` arguments of a string or string_view.
func codeArgs(v string) string { return fmt.Sprintf(viewArgsFormat, v, v) }

// lookupGot is a lookup's public result read at the pure type a translated fn of its result type returns, which its vectors compare as that fn's (CONFORMANCE.md §7.2; DECISIONS 530 (D-INTLOOKUP)): a scalar, a ref (its key, CONFORMANCE.md §6.4) or a record as a translated body reads it, an optional through its presence; internal/conform gives no other result vectors (DECISIONS 594).
func (g *gen) lookupGot(fn *ir.ExportFn, call string) string {
	t, optional := resultType(fn.Result)
	if !optional {
		return g.storedPure(fn, call)
	}
	v := fmt.Sprintf(derefFormat, slotElem)
	switch t.Kind {
	case types.String:
		v = fmt.Sprintf(stringOfFormat, unparen(v))
	case types.Duration:
		v += countCall
	case types.Ref:
		v = g.refKeyOf(t, v)
	default:
	}
	present := fmt.Sprintf(stepFormat, slotElem, call) + space + fmt.Sprintf(noneReturnFormat, slotElem)
	return fmt.Sprintf(lambdaFormat, g.pureResult(fn.Result), present, v)
}

// refKeyOf is the key of the entry v a resolved ref result reaches, as a translated fn returns a ref: a table entry's id, a keyed-list element's key; v itself for a ref held as its key (CONFORMANCE.md §2.1, §6.4).
func (g *gen) refKeyOf(t ir.TypeRef, v string) string {
	if target := g.bakedTarget(t); target != nil && target.Type.Kind == types.Table {
		return v + memberAccess + idGetter + callSuffix
	}
	return g.storedKey(t, v)
}
