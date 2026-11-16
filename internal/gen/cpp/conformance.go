package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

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
	structName string
	arrayName  string
	inputs     []input // receiver paths, then parameters
	want       input   // the expected result
}

// input is one input of a vector, or its expected result: its Canon name, its C++ field, its type.
type input struct {
	name, field string
	t           ir.TypeRef
	optional    bool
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
	for _, s := range sets {
		g.vectorLoop(&body, s)
	}
	body.write(runCloseText)
	var w writer
	w.printf(markerFormat, g.p.Dir)
	w.printf(conformanceHeaderFormat, g.p.Name)
	w.linef(0, includeQuotedFormat, g.last+genHeaderSuffix)
	w.blank()
	includes(&w, body.String(), nil)
	g.namespaceBody(&w, g.emit.Namespace+scopeSep+conformanceNS, body.String(), "")
	return w.bytes()
}

// vectorSets are the translated methods in declaration order, then the package-level fns.
func (g *gen) vectorSets() []vectorSet {
	sc := newScope(conformanceNS)
	for _, n := range []string{codeGlobal, captureFunc, showFunc} {
		g.fail(sc.add(n, conformanceNS))
	}
	var out []vectorSet
	for _, m := range g.methods {
		owner := g.className(m.class)
		label := m.class.canonName() + qnameSep + m.fn.Name
		out = append(out, g.vectorSet(sc, m.fn, label, owner, detailPrefix+g.pl.PureName(owner, m.fn)))
	}
	for _, fn := range g.pkgFns {
		out = append(out, g.vectorSet(sc, fn, fn.Name, "", g.pl.FnName(fn)))
	}
	return out
}

func (g *gen) vectorSet(sc *scope, fn *ir.ExportFn, label, owner, call string) vectorSet {
	vec := g.pl.Vector(owner, fn)
	s := vectorSet{fn: fn, label: label, call: call, structName: vec.Struct, arrayName: vec.Table}
	for _, n := range []string{s.structName, s.arrayName} {
		g.fail(sc.add(n, label))
	}
	for _, r := range fn.Reads {
		s.inputs = append(s.inputs, input{name: r.Name, field: vectorField(r.Name), t: r.Type, optional: r.Optional})
	}
	for _, p := range fn.Params {
		s.inputs = append(s.inputs, input{name: p.Name, field: vectorField(p.Name), t: p.Type})
	}
	s.want = input{name: wantField, field: wantField, t: fn.Result}
	fields := newScope(s.structName)
	for _, in := range append(slices.Clip(s.inputs), s.want, input{field: codeField}) {
		g.fail(fields.add(in.field, label))
	}
	if len(fn.Vectors) == 0 {
		g.fail(fmt.Errorf("%w: translated fn %s without vectors", ErrMalformed, label))
	}
	return s
}

// vectorField is an input's field: escaped, and `_` added to the struct's own `want` and `code`.
func vectorField(name string) string {
	if name == wantField || name == codeField {
		return name + underscore
	}
	return verbatim(name)
}

// vectorTable is one function's vector struct, its members free constants, and its constexpr array (DECISIONS 543).
func (g *gen) vectorTable(w *writer, s vectorSet) {
	leave := g.enter(s.label)
	defer leave()
	w.printf(structOpenFormat, s.structName)
	for _, in := range append(slices.Clip(s.inputs), s.want) {
		w.linef(1, fieldDeclFormat, g.vectorMember(in), in.field)
	}
	w.linef(1, codeFieldLine)
	w.line(closeClass)
	w.blank()
	w.printf(arrayOpenFormat, s.structName, s.arrayName)
	for _, v := range s.fn.Vectors {
		w.linef(1, vectorRowFormat, strings.Join(g.vectorCells(s, v), listSep))
	}
	w.line(closeClass)
	w.blank()
}

// vectorCells are one vector's initializers: the inputs, the result, the code.
func (g *gen) vectorCells(s vectorSet, v *ir.Vector) []string {
	if len(v.Recv)+len(v.Args) != len(s.inputs) {
		g.fail(fmt.Errorf("%w: a vector of %s does not match its signature", ErrMalformed, g.at))
		return []string{cppInvalid}
	}
	var cells []string
	for i, x := range slices.Concat(v.Recv, v.Args) {
		if x == nil && !s.inputs[i].optional {
			g.fail(fmt.Errorf("%w: a vector of %s without a value for %s", ErrMalformed, g.at, s.inputs[i].name))
			return []string{cppInvalid}
		}
		cells = append(cells, g.cell(s.inputs[i], x))
	}
	want := g.cell(s.want, nil)
	if v.Code == "" {
		want = g.cell(s.want, v.Want)
	}
	return append(cells, want, quote(string(v.Code)))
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
	w.linef(depthTwo, gotFormat, g.pureResult(s.fn.Result), s.call, strings.Join(args, listSep))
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
