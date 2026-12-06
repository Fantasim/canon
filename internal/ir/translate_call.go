package ir

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// builtinSpec is a built-in function or conversion of the portable subset: its IR function, its arity (the least when
// variadic) and the kinds of all its arguments, of one kind, or of each position (pow's Float and Int, its arity their
// count); realRow: arguments all Float choose a build-time row, E9001 `realExponent` (DECISIONS 532 (D-POWINT)).
type builtinSpec struct {
	fn       Builtin
	arity    int
	variadic bool
	kinds    map[types.Kind]bool
	pos      []map[types.Kind]bool
	realRow  bool
}

// argFits reports a kind the spec takes at argument position i.
func (spec builtinSpec) argFits(i int, k types.Kind) bool {
	if spec.pos != nil {
		return i < len(spec.pos) && spec.pos[i][k]
	}
	return spec.kinds[k]
}

// arityOf is the spec's arity: its positions' count when it has them.
func (spec builtinSpec) arityOf() int {
	if spec.pos != nil {
		return len(spec.pos)
	}
	return spec.arity
}

// call is a precomputed method of self (a read), a key test (keyTest, DECISIONS 531 (D-KEYREAD)), an export fn of the package, a built-in, `Float(x)`, `Float32(x)` or `Int(f)` (CONFORMANCE.md §2.2); any other call is refused.
func (t *translator) call(e syntax.Expr) PExpr {
	x := e.(*syntax.CallExpr)
	c := t.s.info.Calls[x]
	if c == nil {
		t.broken = true
		return nil
	}
	if n, isRead := t.rootRead(x, ctxValue); isRead {
		return n
	}
	if n, isKey := t.keyTest(x); isKey {
		return n
	}
	if n, isList := t.listMethod(x, c); isList {
		return n
	}
	if t.variantCall(x, c) {
		return nil
	}
	_, byName := x.Fun.(*syntax.IdentExpr)
	switch {
	case c.Kind == check.CalleeFn:
		return t.callFn(x, c.Obj)
	case c.Kind == check.CalleeBuiltin && byName:
		return t.builtin(x, portableBuiltins[c.Builtin])
	case c.Kind == check.CalleeConvert && byName:
		spec := portableConversions[c.Builtin]
		if n, isWidth := t.widthConversion(x, spec); isWidth {
			return n
		}
		return t.builtin(x, spec)
	}
	operands, at := argValues(x), diag.E9001.AtConstruct
	if sel, ok := x.Fun.(*syntax.SelectorExpr); ok {
		operands, at = append([]syntax.Expr{sel.X}, operands...), t.receiverRefusal(sel, c)
	}
	t.refuseScanAs(x, at, operands...)
	return nil
}

// receiverRefusal is the E9001 variant of a refused call on sel's receiver: `keyMethod` for a method of an element read by key (`items[k].sellPrice()`), whose way out is the entry's record as a parameter, else `construct` (DECISIONS 645).
func (t *translator) receiverRefusal(sel *syntax.SelectorExpr, c *check.Callee) e9001At {
	if c.Kind == check.CalleeMethod && sel.X != nil {
		if _, _, keyed := t.keyChainOf(sel.X); keyed {
			return diag.E9001.AtKeyMethod
		}
	}
	return diag.E9001.AtConstruct
}

// callFn calls a translated or lookup export fn of the package, arguments in parameter order; CONFORMANCE.md §2.2 lists no precomputed package fn, and a lookup whose result is optional or composite holds no value of the subset (meta/decisions/log-2026-09-24.md "gen/go translated fns").
func (t *translator) callFn(x *syntax.CallExpr, obj check.Object) PExpr {
	site := t.s.fnByObj[obj]
	if site == nil || site.pkg != t.site.pkg || site.recv != nil || site.fn.Kind == FnPrecomputed || !inOrder(x, site.decl) ||
		site.fn.Kind == FnLookup && !resultKinds[site.fn.Result.Kind] {
		t.refuseScan(x, argValues(x)...)
		return nil
	}
	if res, _ := unwrapOptional(site.sig.Result); structuredRecord(res) != nil { // a call's record is neither a literal nor a copy, so nothing returns it (CONFORMANCE.md §2.6; DECISIONS 527, 590)
		t.refuseScanAs(x, diag.E9001.AtRecord, argValues(x)...)
		return nil
	}
	args := t.argsAs(x, site.fn.Params)
	if args == nil {
		return nil
	}
	n := &CallFn{T: t.typ(x), Fn: site.fn, Args: args}
	if t.inside == 0 {
		t.callAt[n] = t.file.Span(x) // where a call leading back to the fn reports (refuseRecursion)
	}
	return n
}

// sameElem reports two list types whose elements have one generated type, Go's rt.List[T] and C++'s std::vector<T>: the same kind, width, signedness and enum; a range refinement of the element, or a count of the list, changes none, the callee checking them on entry (CONFORMANCE.md §2.2, §2.3).
func sameElem(arg, param TypeRef) bool {
	a, p := arg.Elem, param.Elem
	return arg.Kind == types.List && a != nil && p != nil &&
		a.Kind == p.Kind && a.Bits == p.Bits && a.Signed == p.Signed && a.Named == p.Named
}

// inOrder reports arguments given for every parameter, in parameter order: the translation
// evaluates them in that order, as the evaluator evaluates them in written order.
func inOrder(x *syntax.CallExpr, d *syntax.FnDecl) bool {
	if len(x.Args) != len(d.Params) {
		return false
	}
	for i, a := range x.Args {
		if a.Name != nil && (d.Params[i].Name == nil || a.Name.Name != d.Params[i].Name.Name) {
			return false
		}
	}
	return true
}

// args translates a call's arguments; nil when one is missing.
func (t *translator) args(x *syntax.CallExpr) []PExpr {
	return t.argsAs(x, nil)
}

// argsAs translates a call's arguments, a `none` taking its parameter's type; nil when one is missing.
func (t *translator) argsAs(x *syntax.CallExpr, params []*Param) []PExpr {
	out := make([]PExpr, len(x.Args))
	for i, a := range x.Args {
		if i < len(params) {
			out[i] = t.exprAs(a.Value, params[i].Type)
		} else {
			out[i] = t.expr(a.Value)
		}
	}
	if !present(out...) {
		return nil
	}
	return out
}

// builtin calls the built-in or conversion spec describes, positional arguments of its kinds (CONFORMANCE.md §3); a zero spec is refused.
func (t *translator) builtin(x *syntax.CallExpr, spec builtinSpec) PExpr {
	if !t.builtinFits(x, spec) {
		at := diag.E9001.AtConstruct
		switch {
		case t.listOperand(argValues(x)...): // `min(xs)`: a loop's (DECISIONS 526 (D-LISTPARAM))
			at = diag.E9001.AtList
		case spec.realRow && t.allFloat(x): // pow(x, 2.0): the build-time row (DECISIONS 532 (D-POWINT))
			at = diag.E9001.AtRealExponent
		}
		t.refuseScanAs(x, at, argValues(x)...)
		return nil
	}
	args := t.args(x)
	if args == nil {
		return nil
	}
	return &Call{T: t.computed(t.typ(x)), Fn: spec.fn, Args: args}
}

// builtinFits reports positional arguments of the spec's arity and kinds, all of one kind unless the spec gives each position its own.
func (t *translator) builtinFits(x *syntax.CallExpr, spec builtinSpec) bool {
	n, arity := len(x.Args), spec.arityOf()
	if spec.kinds == nil && spec.pos == nil || n < arity || (!spec.variadic && n != arity) {
		return false
	}
	var first types.Kind
	for i, a := range x.Args {
		k := t.kind(a.Value)
		if a.Name != nil || !spec.argFits(i, k) || (spec.pos == nil && i > 0 && k != first) {
			return false
		}
		first = k
	}
	return true
}

// allFloat reports a call whose arguments are all floats, pow's Float row by any naming of its arguments.
func (t *translator) allFloat(x *syntax.CallExpr) bool {
	for _, a := range x.Args {
		if t.kind(a.Value) != types.Float {
			return false
		}
	}
	return len(x.Args) > 0
}

// argValues are a call's argument expressions, in written order.
func argValues(x *syntax.CallExpr) []syntax.Expr {
	out := make([]syntax.Expr, len(x.Args))
	for i, a := range x.Args {
		out[i] = a.Value
	}
	return out
}
