package gogen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// fnView is the shape of text/translated.txt's package function.
type fnView struct {
	Doc, Name, Params, Result, Pre, Call string
}

// pairOptional reports an optional scalar, which Go holds as a value and its presence (CODEGEN.md §5.10; DECISIONS 525 (D-OPTPARAM)); an optional record is its pointer, nil for none.
func pairOptional(t ir.TypeRef) bool {
	return t.Kind == types.Optional && t.Elem != nil && t.Elem.Kind != types.Record
}

// structured reports parameter i, which the pure function never takes: its reads are its paths (CONFORMANCE.md §2.3; ir.GoPure.Fields holds no column for it).
func (p *pure) structured(i int) bool { return p.plan.Fields[len(p.fn.Reads)+i] == "" }

// publicParams are the public function's parameters and the arguments it passes the pure one after the reads: a structured parameter is taken whole and passes nothing, an optional scalar is `x T, xOk bool`, any other converts with toPure (CONFORMANCE.md §2.3; CODEGEN.md §5.10).
func (g *gen) publicParams(p *pure) (params, args []string) {
	for i, prm := range p.fn.Params {
		local := p.plan.Locals[prm.Name]
		switch {
		case pairOptional(prm.Type):
			ok := p.plan.ParamOKs[i]
			params = append(params, local+space+g.goType(*prm.Type.Elem), ok+space+goBool)
			args = append(args, g.toPure(*prm.Type.Elem, local), ok)
		case p.structured(i):
			params = append(params, local+space+g.goType(prm.Type))
		default:
			params = append(params, local+space+g.goType(prm.Type))
			args = append(args, g.toPure(prm.Type, local))
		}
	}
	return params, args
}

// publicResult is what the public function returns: an optional scalar is `(T, bool)`, anything else its getter type (CODEGEN.md §5.10).
func (g *gen) publicResult(t ir.TypeRef) string {
	if pairOptional(t) {
		return fmt.Sprintf(pairResultFormat, g.goType(*t.Elem))
	}
	return g.goType(t)
}

// pureResult is what the pure function returns, publicResult at the pure types.
func (g *gen) pureResult(t ir.TypeRef) string {
	if pairOptional(t) {
		return fmt.Sprintf(pairResultFormat, g.pureType(*t.Elem))
	}
	return g.pureType(t)
}

// publicCall is the statements before the public function's return, and what it returns: the pure call converted back, an optional scalar's two results each in turn (CODEGEN.md §5.10).
func (g *gen) publicCall(p *pure, call string) (pre, ret string) {
	t := p.fn.Result
	if !pairOptional(t) {
		return "", g.fromPure(t, call)
	}
	if g.fromPure(*t.Elem, call) == call {
		return "", call
	}
	v, ok := p.temp(g, tempLocal), p.temp(g, tempLocal)
	return fmt.Sprintf(definePairFormat, v, ok, call), g.fromPure(*t.Elem, v) + listSep + ok
}

// publicFn writes a package function's public function apart from its pure one (CODEGEN.md §5.10): with a structured parameter it reads the paths through the getters and converts the others (DECISIONS 524 (D-STRUCTPARAM)); without one, split for its result alone, it takes the pure parameters and passes them as they are, only the result converting (DECISIONS 644 (D-FNRESULT)).
func (g *gen) publicFn(p *pure) {
	pre, args := g.readArgs(nil, p)
	params, rest := g.pureParams(p), p.pureArgs()
	if ir.HasStructured(p.fn) { // only then a getter type: goType records the import it names (time for a Duration)
		params, rest = g.publicParams(p)
	}
	tail, call := g.publicCall(p, p.plan.Pure+lparen+strings.Join(append(args, rest...), listSep)+rparen)
	g.exec(fnTemplate, fnView{
		Doc: docFor(p.plan.Public, p.fn.Doc), Name: p.plan.Public, Params: strings.Join(params, listSep),
		Result: g.publicResult(p.fn.Result), Pre: pre + tail, Call: call,
	})
}

// pureParams are the pure function's parameters: each read, then the declared parameters but a structured one, an optional scalar with its presence (CONFORMANCE.md §2.3).
func (g *gen) pureParams(p *pure) []string {
	params := make([]string, 0, len(p.fn.Reads)+len(p.fn.Params))
	for i, r := range p.fn.Reads {
		params = append(params, p.plan.Locals[r.Name]+space+g.pureType(r.Type))
		if p.plan.OKs[i] != "" {
			params = append(params, p.plan.OKs[i]+space+goBool)
		}
	}
	for i, prm := range p.fn.Params {
		local := p.plan.Locals[prm.Name]
		switch {
		case p.structured(i):
		case pairOptional(prm.Type):
			params = append(params, local+space+g.pureType(*prm.Type.Elem), p.plan.ParamOKs[i]+space+goBool)
		default:
			params = append(params, local+space+g.pureType(prm.Type))
		}
	}
	return params
}

// pureArgs are the pure function's declared parameters as its own locals, an optional scalar with its presence: what a public function taking the pure types passes on unconverted (DECISIONS 644 (D-FNRESULT)).
func (p *pure) pureArgs() []string {
	args := make([]string, 0, len(p.fn.Params))
	for i, prm := range p.fn.Params {
		args = append(args, p.plan.Locals[prm.Name])
		if pairOptional(prm.Type) {
			args = append(args, p.plan.ParamOKs[i])
		}
	}
	return args
}

// paramEntry is parameter i's entry checks in order (CONFORMANCE.md §2.3): a list element by element then its count, an optional scalar's own only when present, the others' as before.
func (g *gen) paramEntry(p *pure, i int) string {
	prm := p.fn.Params[i]
	local := p.plan.Locals[prm.Name]
	switch {
	case p.structured(i):
		return ""
	case prm.Type.Kind == types.List:
		return g.listEntry(p, prm, local)
	case pairOptional(prm.Type):
		return g.optionalEntry(prm, local, p.plan.ParamOKs[i])
	}
	return g.assignChecks(local, g.entryChecks(prm, local))
}

// assignChecks is each check stored back in local, one per line.
func (g *gen) assignChecks(local string, checks []string) string {
	var sb strings.Builder
	for _, c := range checks {
		fmt.Fprintf(&sb, assignLineFormat, local, c)
	}
	return sb.String()
}

// optionalEntry checks the present value of an optional scalar parameter, nothing when it is none (CONFORMANCE.md §2.3).
func (g *gen) optionalEntry(prm *ir.Param, local, ok string) string {
	elem := *prm.Type.Elem
	bound := prm.Range
	if bound == nil {
		bound = elem.Range
	}
	checks := g.assignChecks(local, g.entryChecks(&ir.Param{Name: prm.Name, Type: elem, Range: bound}, local))
	if checks == "" {
		return ""
	}
	return fmt.Sprintf(ifOpenFormat, ok) + checks + closeBrace
}

// listEntry checks a list parameter: every element finite, each element's range, then the element count's range (CONFORMANCE.md §2.3; DECISIONS 526 (D-LISTPARAM)); a sized element type holds its width already.
func (g *gen) listEntry(p *pure, prm *ir.Param, local string) string {
	elem, e := *prm.Type.Elem, p.temp(g, tempElem)
	var sb strings.Builder
	finite := ""
	if f32(elem) {
		finite = g.rtCall(checkF32Arg, e)
	} else if elem.Kind == types.Float {
		finite = g.rtCall(checkFloatArg, e)
	}
	for _, check := range []string{finite, g.elemChecks(elem, e)} {
		if check != "" {
			fmt.Fprintf(&sb, rangeOpenFormat, e, local+allCall)
			fmt.Fprintf(&sb, discardFormat, check)
			sb.WriteString(closeBrace)
		}
	}
	bound := prm.Range
	if bound == nil {
		bound = prm.Type.Range
	}
	if count := g.rangeCheck(ir.TypeRef{Kind: types.Int}, bound, fmt.Sprintf(lenFormat, local)); count != "" {
		fmt.Fprintf(&sb, discardFormat, count)
	}
	return sb.String()
}

// elemChecks are an element's width then range checks: Go's uint64 holds what Canon's UInt64 does not, so its width is checked (E3201) before the range; any narrower element type already guarantees its width (CONFORMANCE.md §2.3).
func (g *gen) elemChecks(elem ir.TypeRef, e string) string {
	v := g.toPure(elem, e)
	if elem.Kind == types.Int && !elem.Signed && elem.Bits == int64Bits {
		return g.exitChecks(elem, elem.Range, v)
	}
	return g.rangeCheck(elem, elem.Range, v)
}
