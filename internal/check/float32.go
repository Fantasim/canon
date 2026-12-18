package check

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// isFloat32 reports a type whose base is Float32 (TYPES.md §2).
func isFloat32(t types.Type) bool {
	return t != nil && t.Base() == types.Type(types.Float32Type)
}

// floatWidth is the float type of t's width: Float32 for a Float32, Float for any other.
func floatWidth(t types.Type) types.Type {
	if isFloat32(t) {
		return types.Float32Type
	}
	return types.FloatType
}

// arithWidth is an operator's result at its operands' width: Float32 for two Float32s (TYPES.md §7.1).
func arithWidth(result, a, b types.Type) types.Type {
	if result == types.Type(types.FloatType) && isFloat32(a) && isFloat32(b) {
		return types.Float32Type
	}
	return result
}

// isFloatLiteral reports a float literal, parenthesized or negated or not (TYPES.md §5.3).
func isFloatLiteral(e syntax.Expr) bool {
	_, ok := valueOf(e).(*syntax.FloatLit)
	return ok
}

// isNumLiteral reports an integer or a float literal token, parenthesized or not.
func isNumLiteral(e syntax.Expr) bool { return isIntLiteral(e) || isFloatLiteral(e) }

// floatLitType is a float literal's type against want: Float32 when want unwraps to one (TYPES.md §5.3).
func floatLitType(want types.Type) types.Type {
	return floatWidth(unwrap(want))
}

// widthConv is a float's conversion to want's width, nil when none is needed (TYPES.md §6.2).
func widthConv(s, want types.Type) *Conversion {
	sb, wb := s.Base(), want.Base()
	switch {
	case sb.Kind() != types.Float || wb.Kind() != types.Float || isFloat32(sb) == isFloat32(wb):
		return nil
	case isFloat32(wb):
		return &Conversion{Kind: ConvFloatRound, From: s, To: want}
	}
	return &Conversion{Kind: ConvFloatWiden, From: s, To: want}
}

// identicalConv is the width conversion two identical types may need, inside a composite too; false for function types whose widths differ (TYPES.md §6.2, DECISIONS 573).
func (c *checker) identicalConv(s, sb, want, wb types.Type) (*Conversion, bool) {
	switch w := wb.(type) {
	case *types.OptionalType:
		return c.convertOptional(s, sb, want, w)
	case *types.ListType, *types.MapType, *types.PairType:
		return c.convertComposite(s, sb, want, wb)
	case *types.FuncType:
		return nil, widthsAgree(sb, wb)
	}
	return widthConv(s, want), true
}

// adoptLiteral retypes a float literal joined at Float32 as a Float32 literal, never a rounding conversion (TYPES.md §6.4).
func (c *checker) adoptLiteral(e syntax.Expr, s, want types.Type) types.Type {
	if !isFloatLiteral(e) || s != types.Type(types.FloatType) || !isFloat32(unwrap(want)) {
		return s
	}
	for x := e; x != nil; x = literalOperand(x) {
		c.info.Types[x] = types.Float32Type
	}
	return types.Float32Type
}

// literalOperand is the operand of a parenthesis or a negation around a literal, nil at the literal.
func literalOperand(x syntax.Expr) syntax.Expr {
	switch y := x.(type) {
	case *syntax.ParenExpr:
		return y.X
	case *syntax.UnaryExpr:
		return y.X
	}
	return nil
}

// float32Of is a float literal's exact value rounded once to binary32, an infinity on overflow (TYPES.md §5.3).
func float32Of(l *syntax.FloatLit) float64 {
	f, _ := strconv.ParseFloat(l.Coef.String()+expMark+strconv.FormatInt(l.Exp, decimalBase), types.Float32Type.Bits)
	if l.Neg {
		return -f
	}
	return f
}

// floatOverflow is the static E3202 of a numeric literal that rounds to an infinity at the float width b (TYPES.md §5.3, §6.2).
func (c *checker) floatOverflow(env *env, at, lit syntax.Expr, b types.Basic) {
	f, text, ok := literalFloat(lit, b.Bits)
	if l, isFloat := lit.(*syntax.FloatLit); isFloat && math.IsInf(floatOf(l), 0) { // no canonical text: as written (DECISIONS 585)
		text = env.writtenFloat(at, l)
	}
	switch {
	case b.K != types.Float || !ok || !math.IsInf(f, 0):
	case b == types.Float32Type:
		c.report(env, c.related(env, at, diag.E3202.AtFloat32(env.span(at), rawValue(text))))
	default:
		c.report(env, c.related(env, at, diag.E3202.AtNonFinite(env.span(at), rawValue(text))))
	}
}

// floatLit is a float literal's type against want; synthesized outside a join and a negation, it is a Float and E3202 past binary64 here, the one place it is judged (TYPES.md §5.3).
func (c *checker) floatLit(env *env, e *syntax.FloatLit, want types.Type) types.Type {
	if want == nil && !env.joining() && syntax.Expr(e) != env.negand {
		c.floatOverflow(env, e, e, types.FloatType)
	}
	return floatLitType(want)
}

// literalFloat is a numeric literal's exact value rounded once to a float of bits, an infinity on overflow, and its text; false for any other literal (TYPES.md §5.3).
func literalFloat(lit syntax.Expr, bits int) (float64, string, bool) {
	switch l := lit.(type) {
	case *syntax.IntLit:
		f, _ := strconv.ParseFloat(l.Value.String(), bits)
		return f, l.Value.String(), true
	case *syntax.FloatLit:
		f, wide := float32Of(l), floatOf(l)
		if bits == bits64 {
			f = wide
		}
		return f, types.FloatText(wide, bits64), true
	}
	return 0, "", false
}

// writtenFloat is a float literal past binary64 for a message: its token as written, the sign its value's (DECISIONS 460, 585).
func (env *env) writtenFloat(at syntax.Expr, l *syntax.FloatLit) string {
	tok := at
	for x := literalOperand(tok); x != nil; x = literalOperand(tok) {
		tok = x
	}
	body := strings.TrimPrefix(env.written(tok), hyphen)
	if l.Neg {
		return hyphen + body
	}
	return body
}

// measureAt is measure against a refinement of base, a Float32 literal read at binary32 (TYPES.md §7.4).
func measureAt(lit syntax.Expr, base types.Type) (types.Limit, string, bool) {
	v, text, ok := measure(lit, base.Base().Kind())
	if !ok || !isFloat32(base) {
		return v, text, ok
	}
	switch l := lit.(type) {
	case *syntax.FloatLit:
		f := float32Of(l)
		return types.Limit{F: f}, types.FloatText(f, types.Float32Type.Bits), !math.IsInf(f, 0)
	case *syntax.IntLit:
		f, _, _ := literalFloat(l, types.Float32Type.Bits)
		return types.Limit{F: f}, text, !math.IsInf(f, 0)
	}
	return v, text, ok
}

// convertedArg types a conversion's argument: a literal given to Float32 is checked against it (STDLIB.md §2.1).
func (c *checker) convertedArg(env *env, name string, arg syntax.Expr) types.Type {
	if name == typeFloat32 && (isFloatLiteral(arg) || c.contextOperation(env, arg)) {
		return c.expr(env, arg, types.Float32Type)
	}
	return c.synth(env, arg)
}

// widenArg records the exact widening of a Float32 argument of `Int(x)` or `Float(x)` (STDLIB.md §2.1).
func (c *checker) widenArg(name string, arg syntax.Expr, at, param types.Type) {
	if name == typeFloat32 || at.Kind() == types.Error {
		return
	}
	if conv := widthConv(at, param); conv != nil {
		c.info.Conv[inner(arg)] = conv
	}
}

// numArgs are the arguments of one numeric parameter: those typing themselves, the count, the literals.
type numArgs struct {
	own     []int
	n       int
	lits    []syntax.Expr
	floats  bool
	first   int  // the first argument that is no integer literal or lambda, which bound the parameter before DECISIONS 572
	foreign bool // an argument that is neither a literal, one typing itself nor a load: the arguments then bind in their order
}

// bindNumeric binds each numeric parameter to its arguments' join, or the literals' type; it returns those it checked, true if they bind in order (STDLIB.md §1.1).
func (c *checker) bindNumeric(env *env, bc *builtinCall, r row, m []int) ([]bool, bool) {
	done := make([]bool, len(bc.x.Args))
	ordered := false
	for _, v := range numericParams(r.sig) {
		a := c.numArgsOf(env, bc, r, m, v)
		switch {
		case a.foreign:
			ordered = true
		case len(a.own) > 0:
			c.joinArgs(env, bc, v, a, done)
		case a.n > 0 && len(a.lits) == a.n:
			bc.b.bind(v, literalsType(v, a.floats))
		}
	}
	return done, ordered
}

// numArgsOf sorts the arguments of the parameter v.
func (c *checker) numArgsOf(env *env, bc *builtinCall, r row, m []int, v *tvar) numArgs {
	a := numArgs{first: -1}
	for i, arg := range bc.x.Args {
		if r.sig.params[m[i]].t != types.Type(v) {
			continue
		}
		a.n++
		if a.first < 0 && !isIntLiteral(arg.Value) && !isLambda(arg.Value) {
			a.first = i
		}
		lit, float := literalResults(arg.Value)
		switch {
		case lit:
			a.lits = append(a.lits, arg.Value)
			a.floats = a.floats || float
		case c.ownTyped(env, arg.Value):
			a.own = append(a.own, i)
		default:
			_, isLoad := inner(arg.Value).(*syntax.LoadExpr)
			a.foreign = a.foreign || !isLoad
		}
	}
	return a
}

// literalResults reports an argument whose every result is a numeric literal or arithmetic of literals, through ifs, matches and `??`, and one a float (DECISIONS 572).
func literalResults(e syntax.Expr) (lit, float bool) {
	leaves := resultLeaves(e)
	for _, l := range leaves {
		if !isLiteralArith(l) {
			return false, false
		}
		float = float || holdsFloatLiteral(l)
	}
	return len(leaves) > 0, float
}

// resultLeaves are e's results, through ifs, matches and `??` at any depth; e itself for any other expression.
func resultLeaves(e syntax.Expr) []syntax.Expr {
	var kids []syntax.Expr
	switch x := inner(e).(type) {
	case *syntax.IfExpr:
		kids = ifResults(x)
	case *syntax.MatchExpr:
		for _, a := range x.Arms {
			kids = append(kids, a.Body)
		}
	case *syntax.BinaryExpr:
		if x.Op != syntax.TokCoalesce {
			return []syntax.Expr{e}
		}
		kids = []syntax.Expr{x.X, x.Y}
	default:
		return []syntax.Expr{e}
	}
	var out []syntax.Expr
	for _, k := range kids {
		out = append(out, resultLeaves(k)...)
	}
	return out
}

// holdsFloatLiteral reports a float literal in e.
func holdsFloatLiteral(e syntax.Expr) bool {
	found := false
	syntax.Inspect(e, func(n syntax.Node) bool {
		_, isFloat := n.(*syntax.FloatLit)
		found = found || isFloat
		return !found
	})
	return found
}

// ifResults are the results of an if expression's branches.
func ifResults(x *syntax.IfExpr) []syntax.Expr {
	var out []syntax.Expr
	for ; x != nil; x = x.ElseIf {
		for _, b := range []*syntax.ExprBody{x.Then, x.Else} {
			if b != nil {
				out = append(out, b.X)
			}
		}
	}
	return out
}

// numericParams are the Num, NumD and Flt parameters of a signature, each once.
func numericParams(s bsig) []*tvar {
	var out []*tvar
	for _, p := range s.params {
		v, ok := p.t.(*tvar)
		if ok && (v.cons == consNum || v.cons == consNumD || v.cons == consFlt) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// literalsType is the type literals alone bind: Float when one is a float literal or the parameter is Flt, else Int.
func literalsType(v *tvar, floats bool) types.Type {
	if floats || v.cons == consFlt {
		return types.FloatType
	}
	return types.IntType
}

// ownTyped reports an argument typed by itself: no lambda, load, collection or context-dependent operand (DECISIONS 572).
func (c *checker) ownTyped(env *env, e syntax.Expr) bool {
	switch inner(e).(type) {
	case *syntax.LoadExpr, *syntax.ListLit, *syntax.ListComp,
		*syntax.BraceLit, *syntax.TypedLit, *syntax.LambdaExpr, *syntax.ShorthandLambda:
		return false
	}
	return !c.contextDependent(env, e)
}

// joinArgs synthesizes the arguments own of v, binds v to their join (else the first's) and checks each against it.
func (c *checker) joinArgs(env *env, bc *builtinCall, v *tvar, a numArgs, done []bool) {
	own := a.own
	ts, j, clean := c.ownTypes(env, bc, own, v, c.leadingLiteral(bc, v, a))
	for _, i := range own {
		done[i] = true
	}
	if failsNumeric(ts, v) || !c.joinable(ts) {
		c.bindFirst(env, bc, v, a, ownChecked{ts: ts, clean: clean})
		return
	}
	if j == nil {
		bc.b.poison(v)
		return
	}
	j = pastWidth(j, leafIntsOf(a.lits)) // a literal argument past the width binds Int (DECISIONS 704)
	if v.cons == consFlt && j.Base().Kind() == types.Int {
		j = types.FloatType // an Int argument is then E3311, naming Float(n) (TYPES.md §5.3)
	}
	bc.b.bind(v, j)
	bc.b.src[v] = bc.x.Args[own[0]].Value
	want := bc.b.subst(v)
	for k, i := range own {
		if ts[k].Kind() != types.Error {
			c.accept(env, bc.x.Args[i].Value, ts[k], want)
		}
	}
}

// ownTypes types the arguments own and joins them: the others first, synthesized, then each if, match or `??` against that join
// (DECISIONS 572); those stay untyped (nil) when the others already break v's constraint.
func (c *checker) ownTypes(env *env, bc *builtinCall, own []int, v *tvar, lead types.Type) ([]types.Type, types.Type, []bool) {
	ts, clean := make([]types.Type, len(own)), make([]bool, len(own))
	var j types.Type
	poisoned := false
	for _, branching := range []bool{false, true} {
		if branching && (failsNumeric(ts, v) || !c.joinable(ts)) {
			break
		}
		for k, i := range own {
			if e := bc.x.Args[i].Value; isBranching(inner(e)) == branching {
				before := c.reported
				j = pastWidth(j, leafIntsOf([]syntax.Expr{e})) // a branching argument's literal past the width: Int (DECISIONS 704)
				ts[k] = c.ownType(env, e, against(orLead(j, lead), poisoned))
				clean[k] = c.reported == before
				poisoned = poisoned || ts[k].Kind() == types.Error
				j = c.joinArg(j, ts[k])
			}
		}
	}
	return ts, j, clean
}

// against is the join a branching argument is checked against: the error type once an earlier one failed alone, so its error is not reported twice.
func against(j types.Type, poisoned bool) types.Type {
	if j == nil && poisoned {
		return types.ErrorType
	}
	return j
}

// ownType types one argument: an if, a match or a `??` beside a join j is checked against it in the operand mode and settled, so its
// context-typed results take j and its literals their float siblings' width, j's when they have none (DECISIONS 572).
func (c *checker) ownType(env *env, e syntax.Expr, j types.Type) types.Type {
	switch {
	case j == nil || !isBranching(inner(e)):
		return c.synth(env, e)
	case j.Kind() == types.Error:
		return c.expr(env, e, j)
	}
	in := env.with()
	in.mode |= modeOperand
	c.beginOperand()
	defer c.endOperand()
	if t := c.expr(in, e, j); t.Kind() == types.Error {
		return t
	}
	return c.settleOperand(e, j)
}

// joinArg is j ⊔ t, j when they have no join (accept then reports t), t's base (no refinements, §6.4) when j is none; an argument in error joins nothing.
func (c *checker) joinArg(j, t types.Type) types.Type {
	switch {
	case t.Kind() == types.Error:
		return j
	case j == nil:
		return t.Base()
	}
	if u, ok := types.Join(c.unbroken(j), c.unbroken(t)); ok {
		return u
	}
	return j
}

// widthsAgree reports two types whose floats have the same widths, in every component, one `?` looked through on either side (DECISIONS 573).
func widthsAgree(a, b types.Type) bool {
	a, b = optBase(a), optBase(b)
	switch x := a.(type) {
	case types.Basic:
		y, ok := b.(types.Basic)
		return !ok || x.K != types.Float || y.K != types.Float || x.Bits == y.Bits
	case *types.FuncType:
		y, ok := b.(*types.FuncType)
		return !ok || slices.EqualFunc(x.Params, y.Params, widthsAgree) && widthsAgree(x.Result, y.Result)
	}
	ea, eb := components(a), components(b)
	return len(ea) != len(eb) || slices.EqualFunc(ea, eb, widthsAgree)
}

// optBase is t's base, through one `?`.
func optBase(t types.Type) types.Type {
	if o, ok := t.Base().(*types.OptionalType); ok {
		return o.Elem.Base()
	}
	return t.Base()
}

// components are the types a list, a map or a pair holds.
func components(t types.Type) []types.Type {
	switch x := t.(type) {
	case *types.ListType:
		return []types.Type{x.Elem}
	case *types.MapType:
		return []types.Type{x.Key, x.Value}
	case *types.PairType:
		return []types.Type{x.A, x.B}
	}
	return nil
}
