package cppgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// tr translates one body of the portable subset, one helper per operation (CONFORMANCE.md §2).
type tr struct {
	g       *gen
	fn      *ir.ExportFn
	temps   int
	used    map[string]bool     // parameter and local names a temporary must not take
	probing bool                // the first pass of translateBody: every local is a temporary
	written map[string]bool     // the names the body writes bare, found by the first pass: no local or temporary takes one
	unread  map[ir.Stmt]bool    // the lets and vars nothing reads, marked read (CODEGEN.md §5.10)
	lets    map[*ir.Let]bool    // the Lets whose name nothing reads, marked read as well (DECISIONS 653)
	frames  []*frame            // the function, then each loop being written, innermost last
	sig     string              // the local holding the error count at the start, "" while no loop was written
	labels  int                 // the loops labelled so far
	scopes  []map[string]string // per block, the C++ name of each local declared in it
}

// translateBody translates fn's body twice: first with every local a temporary, to read the names the body writes bare, then with each local under its Canon name unless the first pass wrote it, the file declares it or its initializer reads it (CODEGEN.md §3.4).
func (g *gen) translateBody(fn *ir.ExportFn) (*tr, block) {
	unread, lets := ir.Unread(fn.Body), ir.UnreadLets(fn.Body)
	probe := g.translator(fn, unread, lets)
	probe.probing = true
	var first, b block
	probe.stmts(fn.Body, &first)
	t := g.translator(fn, unread, lets)
	t.written = probe.writtenBare(first.lines)
	t.stmts(fn.Body, &b)
	return t, b
}

// translator is a fresh translator of fn: its parameters, reads and Canon locals are names no temporary takes.
func (g *gen) translator(fn *ir.ExportFn, unread map[ir.Stmt]bool, lets map[*ir.Let]bool) *tr {
	t := &tr{g: g, fn: fn, used: map[string]bool{}, unread: unread, lets: lets, frames: []*frame{{}}}
	for _, r := range fn.Reads {
		t.used[t.g.fnParam(r.Name)] = true
	}
	for _, p := range fn.Params {
		t.used[t.g.fnParam(p.Name)] = true
	}
	for _, n := range ir.Bound(fn.Body) {
		t.used[verbatim(n)] = true
	}
	return t
}

// writtenBare are the names lines write bare but the function's parameters and reads.
func (t *tr) writtenBare(lines []string) map[string]bool {
	out := bareNames(lines)
	for _, r := range t.fn.Reads {
		delete(out, t.g.fnParam(r.Name))
	}
	for _, p := range t.fn.Params {
		delete(out, t.g.fnParam(p.Name))
	}
	return out
}

// block is the statement list an expression is being translated into.
type block struct {
	lines []string
}

func (b *block) add(format string, args ...any) {
	b.lines = append(b.lines, fmt.Sprintf(format, args...))
}

// raw adds a line that holds no format verb.
func (b *block) raw(line string) { b.lines = append(b.lines, line) }

// temp is a fresh temporary, t1, t2, …, skipping the body's own names; the first pass's are no identifiers, so its text holds only names the body writes.
func (t *tr) temp() string {
	for {
		t.temps++
		if t.probing {
			return fmt.Sprintf(probeTempFormat, t.temps)
		}
		name := ir.CppTemp(t.temps)
		if !t.used[name] && !t.g.takenNames()[name] && !t.written[name] {
			return name
		}
	}
}

// local declares a const local: a String owns its bytes and is built explicitly from a view.
func (t *tr) local(b *block, ty ir.TypeRef, name, v string) {
	switch ty.Kind {
	case types.String:
		b.add(stringLocalFormat, name, v)
		return
	case types.List:
		b.add(constLocalFormat, t.g.listOf(ty)+addressOf, name, v) // a list is read where it stands, never copied
		return
	default:
	}
	b.add(constLocalFormat, t.localType(ty), name, v)
}

// variable declares a mutable local, a String owning its bytes.
func (t *tr) variable(b *block, ty ir.TypeRef, name, v string) {
	switch ty.Kind {
	case types.String:
		b.add(stringVarFormat, name, v)
		return
	case types.List:
		b.add(varLocalFormat, t.g.listOf(ty), name, v)
		return
	default:
	}
	b.add(varLocalFormat, t.localType(ty), name, v)
}

// ownsString reports an expression whose C++ form is already a std::string.
func ownsString(n ir.PExpr) bool {
	switch n.(type) {
	case *ir.Template, *ir.If, *ir.Coalesce, *ir.LocalRef, *ir.CallFn, *ir.Match, *ir.KeyRead:
		return true
	default:
		return false
	}
}

// operands binds operands that can signal to temporaries when two can (CONFORMANCE.md §2.3).
func (t *tr) operands(xs []ir.PExpr, b *block) []string {
	n := 0
	for _, x := range xs {
		if signals(x) {
			n++
		}
	}
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = t.expr(x, b)
		if n > 1 && signals(x) {
			tmp := t.temp()
			t.local(b, x.Type(), tmp, unparen(out[i]))
			out[i] = tmp
		}
	}
	return out
}

// sub translates a branch evaluated only when taken; its statements go in a lambda.
func (t *tr) sub(x ir.PExpr) string {
	var inner block
	code := t.expr(x, &inner)
	if len(inner.lines) == 0 {
		return code
	}
	code = t.owned(x.Type(), x, code)
	return fmt.Sprintf(lambdaFormat, t.localType(x.Type()), strings.Join(inner.lines, space), unparen(code))
}

// expr is the C++ expression of n; statements it needs first go to b.
func (t *tr) expr(n ir.PExpr, b *block) string {
	switch x := n.(type) {
	case *ir.Lit:
		return t.g.literal(x.T, x.V)
	case *ir.ParamRef:
		return t.param(x.Index)
	case *ir.ReadRef:
		return t.read(x.Index)
	case *ir.LocalRef:
		return t.refName(x.Name)
	case *ir.Unary:
		return t.unary(x, b)
	case *ir.Binary:
		return t.binary(x, b)
	case *ir.Call:
		return t.call(x, b)
	case *ir.CallFn:
		return t.callFn(x, b)
	case *ir.If:
		return t.ifExpr(x, b)
	case *ir.Template:
		return t.template(x, b)
	case *ir.IsCase:
		return t.isCase(x, b)
	case *ir.Coalesce:
		return t.coalesce(x, b)
	case *ir.Convert:
		return t.convert(x, b)
	case *ir.Match:
		return t.matchExpr(x, b)
	default:
		return t.structuredExpr(n, b)
	}
}

// structuredExpr is an expression of the optionals, lists and records a translated body holds (CONFORMANCE.md §2.2, §2.6; DECISIONS 524-527).
func (t *tr) structuredExpr(n ir.PExpr, b *block) string {
	switch x := n.(type) {
	case *ir.NoneLit:
		return fmt.Sprintf(optionalFormat, t.localType(t.elemOf(x.T))) + callSuffix
	case *ir.Wrap:
		t.g.sameWidth(x.T, x.X)
		return fmt.Sprintf(helperFormat, fmt.Sprintf(optionalFormat, t.localType(t.elemOf(x.T))), unparen(t.expr(x.X, b)))
	case *ir.Unwrap:
		return fmt.Sprintf(derefFormat, t.operand(x.X, b))
	case *ir.IsNone:
		return fmt.Sprintf(notFormat, fmt.Sprintf(hasValueFormat, t.operand(x.X, b)))
	case *ir.Let:
		return t.letExpr(x, b)
	case *ir.Index:
		return t.index(x, b)
	case *ir.Len:
		return fmt.Sprintf(sizeFormat, t.operand(x.X, b))
	case *ir.RecordLit:
		return t.recordLit(x, b)
	case *ir.KeyRead:
		return t.keyRead(x, b)
	default:
		// a Block stands only as a body, and nothing else outside these switches.
		t.g.malformed(fmt.Sprintf(exprFormat, n), t.g.at)
		return cppInvalid
	}
}

func (t *tr) param(i int) string {
	if i < 0 || i >= len(t.fn.Params) {
		t.g.fail(fmt.Errorf("%w: parameter %d of %s", ErrMalformed, i, t.g.at))
		return cppInvalid
	}
	return t.g.fnParam(t.fn.Params[i].Name)
}

func (t *tr) read(i int) string {
	if i < 0 || i >= len(t.fn.Reads) {
		t.g.fail(fmt.Errorf("%w: read %d of %s", ErrMalformed, i, t.g.at))
		return cppInvalid
	}
	return t.g.fnParam(t.fn.Reads[i].Name)
}

func (t *tr) unary(x *ir.Unary, b *block) string {
	v := t.expr(x.X, b)
	switch {
	case x.Op == ir.OpNot:
		return fmt.Sprintf(notFormat, v)
	case x.Op == ir.OpNeg && f32(x.T):
		return narrowed(fmt.Sprintf(helperFormat, negFloat, unparen(v)))
	case x.Op == ir.OpNeg && x.T.Kind == types.Float:
		return fmt.Sprintf(helperFormat, negFloat, unparen(v))
	case x.Op == ir.OpNeg:
		return fmt.Sprintf(helperFormat, negInt, unparen(v))
	default:
		t.g.fail(fmt.Errorf("%w: unary operator %d in %s", ErrMalformed, x.Op, t.g.at))
		return cppInvalid
	}
}

// binary is a checked helper or a native comparison; `and`, `or` short-circuit (CONFORMANCE.md §3), the presence test of an optional Bool joined to its value as `(x && *x)` and `(!x || *x)` (CODEGEN.md §5.10; DECISIONS 653).
func (t *tr) binary(x *ir.Binary, b *block) string {
	if v, joined := ir.JoinedPresence(x); joined {
		return t.presenceJoin(x.Op, v, b)
	}
	if x.Op == ir.OpAnd || x.Op == ir.OpOr {
		left := t.expr(x.X, b)
		if c, refused := misjudged(x.Op, x.X, x.Y); refused {
			return fmt.Sprintf(nativeFormat, left, opText[x.Op], t.braced(c, b))
		}
		return fmt.Sprintf(nativeFormat, left, opText[x.Op], t.sub(x.Y))
	}
	ops := t.operands([]ir.PExpr{x.X, x.Y}, b)
	if !arithmetic(x.Op) {
		return fmt.Sprintf(nativeFormat, ops[0], opText[x.Op], ops[1])
	}
	t.g.sameWidth(x.T, x.X, x.Y)
	helper, ok := arithHelper(x)
	if !ok {
		t.g.fail(fmt.Errorf(floatOpFormat, errFloatNode, x.Op, t.g.at))
		return cppInvalid
	}
	return fmt.Sprintf(helper2Format, helper, unparen(ops[0]), unparen(ops[1]))
}

// presenceJoin is the presence test of the optional Bool v joined by op to its value, read only when present: `(v && *v)`, `(!v || *v)`.
func (t *tr) presenceJoin(op ir.Op, v ir.PExpr, b *block) string {
	opt := t.operand(v, b)
	tested := opt
	if op == ir.OpOr {
		tested = unparen(fmt.Sprintf(notFormat, opt))
	}
	return fmt.Sprintf(nativeFormat, tested, opText[op], derefStar+opt)
}

// call is a built-in of the portable subset; the variadic ones (nestedBuiltin: min, max, bitAnd, bitOr, bitXor) nest left to right.
func (t *tr) call(x *ir.Call, b *block) string {
	args := t.operands(x.Args, b)
	for i := range args {
		args[i] = unparen(args[i])
	}
	suffix := intSuffix
	if len(x.Args) > 0 && x.Args[0].Type().Kind == types.Float {
		suffix = floatSuffix
	}
	if x.Fn != ir.BuiltinFloat32 {
		t.g.sameWidth(x.T, x.Args...) // abs, min, max, clamp: the result's width (Float, Int, floor, ceil and round give no float)
	}
	name, ok := builtinHelper[x.Fn]
	switch {
	case x.Fn == ir.BuiltinFloat32 && len(args) == 1:
		return float32Of(x.Args[0], args[0])
	case !ok || len(args) == 0:
		t.g.fail(fmt.Errorf("%w: built-in %d in %s", ErrMalformed, x.Fn, t.g.at))
		return cppInvalid
	case isNested(x.Fn):
		if nestedBuiltin[x.Fn] {
			name += suffix
		}
		acc := args[0]
		for _, a := range args[1:] {
			acc = fmt.Sprintf(helper2Format, name, acc, a)
		}
		return atWidth(x.T, acc)
	case x.Fn == ir.BuiltinAbs || x.Fn == ir.BuiltinClamp:
		name += suffix
	}
	return atWidth(x.T, fmt.Sprintf(helperFormat, name, strings.Join(args, listSep)))
}

// isNested reports a variadic built-in that nests left to right: min, max, bitAnd, bitOr, bitXor.
func isNested(fn ir.Builtin) bool {
	_, ok := nestedBuiltin[fn]
	return ok
}

// atWidth is a built-in's binary64 result v at its type t: a Float32's abs, min, max and clamp are exact in binary64 and narrowed back (CONFORMANCE.md §3); a sqrt of a Float32 is its binary64 root rounded once to binary32, which equals the binary32 square root (STDLIB.md §2.2 sqrt row).
func atWidth(t ir.TypeRef, v string) string {
	if f32(t) {
		return narrowed(v)
	}
	return v
}

// callFn calls a package-level translated fn (a split one's pure function), or a baked lookup converted to the pure type; a method call is not emitted yet.
func (t *tr) callFn(x *ir.CallFn, b *block) string {
	stored := x.Fn != nil && x.Fn.Kind == ir.FnLookup && t.g.baked() && slices.Contains(t.g.p.Fns, x.Fn)
	if !stored && (x.Fn == nil || x.Fn.Kind != ir.FnTranslated || !slices.Contains(t.g.pkgFns, x.Fn)) {
		// ir's CallFn holds package fns only, and a stored one is E8013 in data mode: unreachable.
		t.g.malformed(methodCalls, t.g.at)
		return cppInvalid
	}
	for i, a := range x.Args {
		if i < len(x.Fn.Params) {
			t.g.sameWidth(x.Fn.Params[i].Type, a)
		}
	}
	args := t.operands(x.Args, b)
	for i := range args {
		args[i] = unparen(args[i])
	}
	call := fmt.Sprintf(helperFormat, t.g.calleeName(x.Fn), strings.Join(args, listSep))
	if !stored {
		return call
	}
	return t.g.storedPure(x.Fn, call)
}

// storedPure is a call of a baked lookup at the pure type of its scalar or ref result, as a translated body reads it: a String built, a Duration's count, a resolved ref's key (CONFORMANCE.md §2.2, §7.2).
func (g *gen) storedPure(fn *ir.ExportFn, call string) string {
	switch {
	case !g.pl.Constexpr(fn):
		return g.storedKey(fn.Result, call)
	case fn.Result.Kind == types.String || fn.Result.Kind == types.LitUnion:
		return fmt.Sprintf(stringOfFormat, call)
	case fn.Result.Kind == types.Duration:
		return call + countCall
	}
	return call
}

// ifExpr is a conditional; a String branch is a std::string, so no view outlives its string, and an optional String one owns its bytes too.
func (t *tr) ifExpr(x *ir.If, b *block) string {
	t.g.sameWidth(x.T, x.Then, x.Else)
	c := t.expr(x.Cond, b)
	a, e := t.sub(x.Then), t.sub(x.Else)
	switch x.T.Kind {
	case types.String:
		a, e = fmt.Sprintf(stringOfFormat, unparen(a)), fmt.Sprintf(stringOfFormat, unparen(e))
	case types.Optional:
		a, e = t.owned(x.T, x.Then, a), t.owned(x.T, x.Else, e)
	default:
	}
	return fmt.Sprintf(ternaryFormat, c, a, e)
}

// coalesce is `x ?? y`: y is evaluated only when x is none, x once (DECISIONS 525 (D-OPTPARAM)); an Optional read changing width converts the present value only, in the branch taken (DECISIONS 534).
func (t *tr) coalesce(x *ir.Coalesce, b *block) string {
	if r, conv := ir.PresentRead(x.X); r != nil && conv != nil {
		return t.coalesceRead(x, r, conv)
	}
	if x.X == nil || x.Y == nil || !t.optionalValue(x.X) || x.T.Kind != types.Optional && x.Y.Type().Kind == types.Optional {
		t.g.fail(fmt.Errorf("%w: ?? on something else than an optional, or with an optional fallback of a value never none, in %s", ErrMalformed, t.g.at))
		return cppInvalid
	}
	t.g.sameWidth(x.T, x.X, x.Y)
	v := t.operand(x.X, b)
	some, y := fmt.Sprintf(derefFormat, v), t.sub(x.Y)
	switch x.T.Kind {
	case types.Optional:
		some, y = t.owned(x.T, x.X, v), t.owned(x.T, x.Y, y)
	case types.String:
		some, y = fmt.Sprintf(stringOfFormat, unparen(some)), fmt.Sprintf(stringOfFormat, unparen(y))
	default:
	}
	return fmt.Sprintf(ternaryFormat, v, some, y)
}

// optionalValue reports an optional value: of an optional type, or an Optional read, whose ReadRef held the read's own type before IR-BODY (IMPLEMENTATION-PLAN §4.5).
func (t *tr) optionalValue(n ir.PExpr) bool {
	r, isRead := n.(*ir.ReadRef)
	return n.Type().Kind == types.Optional || isRead && r.Index >= 0 && r.Index < len(t.fn.Reads) && t.fn.Reads[r.Index].Optional
}

// coalesceRead is `x ?? y` on an Optional read whose present value a Convert widens or rounds (IR invariant 2, DECISIONS 534).
func (t *tr) coalesceRead(x *ir.Coalesce, r *ir.ReadRef, conv *ir.Convert) string {
	if r.Index < 0 || r.Index >= len(t.fn.Reads) || !t.fn.Reads[r.Index].Optional {
		t.g.fail(fmt.Errorf("%w: ?? on something else than an optional read in %s", ErrMalformed, t.g.at))
		return cppInvalid
	}
	v, y := t.read(r.Index), t.sub(x.Y)
	if conv.T.Kind != types.Float || t.fn.Reads[r.Index].Type.Kind != types.Float {
		t.g.fail(fmt.Errorf(floatNodeFormat, errFloatNode, conv, t.g.at))
		return cppInvalid
	}
	some := widthChange(conv, fmt.Sprintf(derefFormat, v))
	t.g.sameWidth(x.T, x.Y, presentValue(t.fn.Reads[r.Index], conv))
	return fmt.Sprintf(ternaryFormat, v, some, y)
}

// template concatenates text and interpolations: strings, integers, enums by Canon name, Floats, Float32s and Durations in their canonical text, each with its format spec (CONFORMANCE.md §2.2, §3).
func (t *tr) template(x *ir.Template, b *block) string {
	var xs []ir.PExpr
	for _, p := range x.Parts {
		if p.X != nil {
			xs = append(xs, p.X)
		}
	}
	vals := t.operands(xs, b)
	var terms []string
	k := 0
	for _, p := range x.Parts {
		if p.Text != "" {
			terms = append(terms, stringLit(p.Text))
		}
		if p.X != nil {
			terms = append(terms, t.g.stringOf(p, unparen(vals[k])))
			k++
		}
	}
	switch {
	case len(terms) == 0:
		return fmt.Sprintf(stringOfFormat, "")
	case strings.HasPrefix(terms[0], quoteMark):
		terms[0] = fmt.Sprintf(stringOfFormat, terms[0])
	}
	return fmt.Sprintf(parenFormat, strings.Join(terms, concat))
}

// isCase compares the kind the pure function receives with the case (CONFORMANCE.md §2.2).
func (t *tr) isCase(x *ir.IsCase, b *block) string {
	v := t.expr(x.X, b)
	variant, ok := x.X.Type().Named.(*ir.Variant)
	if !ok || x.Case < 0 || x.Case >= len(variant.Cases) {
		t.g.fail(fmt.Errorf("%w: is on a non-variant in %s", ErrMalformed, t.g.at))
		return cppInvalid
	}
	return fmt.Sprintf(nativeFormat, v, opText[ir.OpEq], t.g.kindMember(variant, x.Case))
}
