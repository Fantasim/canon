package ir

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// none is `none`, untyped until its place types it (exprAs): a NoneLit left untyped breaks the fn (DECISIONS 525 (D-OPTPARAM)).
func (t *translator) none(e syntax.Expr) PExpr {
	return &NoneLit{T: TypeRef{Kind: types.None}}
}

// exprAs is e at the type its place gives it: a `none` there takes want, an optional type; a list of another element is refused (listInto).
func (t *translator) exprAs(e syntax.Expr, want TypeRef) PExpr {
	if t.listInto(e, want) {
		return nil
	}
	n := t.expr(e)
	if nl, isNone := n.(*NoneLit); isNone && nl.T.Kind == types.None {
		return &NoneLit{T: want}
	}
	return n
}

// untypedNone reports a `none` no place typed, which no target can write.
func untypedNone(body PExpr) bool {
	found := false
	Inspect(body, func(n PExpr) bool {
		if nl, isNone := n.(*NoneLit); isNone && nl.T.Kind == types.None {
			found = true
		}
		return !found
	})
	return found
}

// narrowed is ref, a parameter or a local of the optional type declared, unwrapped where the checker narrowed e present (TYPES.md §6.6; DECISIONS 525 (D-OPTPARAM)).
func (t *translator) narrowed(e syntax.Expr, declared types.Type, ref PExpr) PExpr {
	if !optionalType(declared) || optionalType(t.s.info.Types[e]) {
		return ref
	}
	return &Unwrap{T: t.typ(e), X: ref}
}

// noneCompare is `x == none` or `x != none`, none on either side (CONFORMANCE.md §2.2): an optional record path's presence read, else IsNone of the optional value; false when neither side is `none`.
func (t *translator) noneCompare(x *syntax.BinaryExpr) (PExpr, bool) {
	op, isCompare := binaryOps[x.Op]
	if !isCompare || op != OpEq && op != OpNe {
		return nil, false
	}
	other := syntax.Unparen(x.X)
	if _, isNone := other.(*syntax.NoneLit); isNone {
		other = syntax.Unparen(x.Y)
	} else if _, isNone := syntax.Unparen(x.Y).(*syntax.NoneLit); !isNone {
		return nil, false
	}
	present, n := t.presenceOf(other)
	if n == nil {
		return nil, true
	}
	if present != (op == OpEq) {
		return n, true
	}
	if l, isLit := n.(*Lit); isLit {
		return &Lit{T: l.T, V: &value.Bool{V: false}}, true
	}
	return &Unary{T: t.s.ref(types.BoolType), Op: OpNot, X: n}, true
}

// presenceOf is a Bool node of x's presence (present true) or of its absence: an optional record path's presence read, a value the checker knows present folded when a path or a leaf (it evaluates nothing, so it reads nothing), else IsNone of the optional value; nil when refused. Any other value never none is E9001 (W3401): folding it would drop its own errors, and evaluating it for them alone is an expression statement (CONFORMANCE.md §2.2; DECISIONS 590).
func (t *translator) presenceOf(x syntax.Expr) (bool, PExpr) {
	ty := t.s.info.Types[x]
	if ty == nil {
		t.broken = true
		return true, nil
	}
	inner, optional := unwrapOptional(ty)
	if inner.Base().Kind() == types.Record {
		return true, t.presenceRead(x, optional)
	}
	m := t.mark()
	v := t.expr(x)
	switch {
	case v == nil:
		return true, nil
	case optional:
		return false, t.isNone(v)
	case leaf(v):
		t.dropReads(m)
		return true, &Lit{T: t.s.ref(types.BoolType), V: &value.Bool{V: true}}
	}
	t.refuse(x)
	return true, nil
}

// leaf reports a node that evaluates nothing: a parameter, a local, a read, or one unwrapped.
func leaf(n PExpr) bool {
	switch x := n.(type) {
	case *ParamRef, *LocalRef, *ReadRef:
		return true
	case *Unwrap:
		return leaf(x.X)
	}
	return false
}

// presenceRead is the Bool presence read of an optional record path of self or of a structured parameter (DECISIONS 525 (D-OPTPARAM)), true where the checker narrowed it present; any other record value is E9001 `record`.
func (t *translator) presenceRead(x syntax.Expr, optional bool) PExpr {
	rp, isPath := t.pathOf(x)
	if !isPath {
		t.refuseRecord(x)
		return nil
	}
	pr := t.fieldRead(x, rp)
	switch {
	case pr == nil:
		return nil
	case !optional || !pr.read.Optional:
		return &Lit{T: t.s.ref(types.BoolType), V: &value.Bool{V: true}}
	}
	return t.presenceRef(pr, x)
}

// presenceRef registers pr's presence read and refers to it.
func (t *translator) presenceRef(pr *pendingRead, at syntax.Expr) PExpr {
	p := &pendingRead{read: &Read{Path: pr.read.Path, Param: pr.read.Param, Presence: true}, key: pr.key, elem: types.BoolType, shown: pr.shown}
	return t.readRef(t.register(p, at))
}

// coalesce is `x ?? y` on any optional x, y evaluated only when x is none (DECISIONS 525 (D-OPTPARAM)): `none ?? y` is y, and a left the checker knows present (W3401) is that left at the `??`'s type (presentLeft, 657), so no target meets a `??` it refuses (TypeScript TS2871, TS2869); y is still translated, each finding in it reported, and reads nothing. A left whose present value changes float width is widthCoalesce's, but a read (optionalOperand). A left `c.get(k)` or `c.find(k)` with its steps is the key read it closes (keyGet, 531 (D-KEYREAD)).
func (t *translator) coalesce(x *syntax.BinaryExpr) PExpr {
	left, ty := syntax.Unparen(x.X), t.typ(x)
	if _, isNone := left.(*syntax.NoneLit); isNone {
		return t.fallback(x, ty)
	}
	if !optionalType(t.s.info.Types[left]) {
		t.folded(func() { t.fallback(x, ty) })
		return t.presentLeft(left, ty)
	}
	l, width := t.coalesceLeft(left)
	y := t.fallback(x, ty)
	switch {
	case !present(l, y):
		return nil
	case width != nil:
		return t.widthCoalesce(l, y, width, ty)
	}
	return &Coalesce{T: ty, X: l, Y: y}
}

// presentLeft is the value of `x ?? y` whose left the checker knows present (W3401): that left at the type ty the `??` gives. A `??` typed the element (TYPES.md §6.5: y never none) is the left itself, the place's optional wrapping the whole outside (fallback); a `??` that is itself optional (y none or optional, DECISIONS 657) is the left wrapped once into ty, so what binds or returns it holds the optional the checker typed.
func (t *translator) presentLeft(left syntax.Expr, ty TypeRef) PExpr {
	n := t.withoutWrap(left)
	if n == nil || ty.Kind != types.Optional {
		return n
	}
	return &Wrap{T: ty, X: n}
}

// fallback is the right side of `??` at the type ty the `??` gives. The checker checks it against the type the whole is expected as (TYPES.md §5.1), an optional one included; where the `??` is typed that optional's element (§7: its right side is never none), the wrap is the whole's own conversion, applied once outside the Coalesce (IMPLEMENTATION-PLAN §4.5; DECISIONS 320, 525 (D-OPTPARAM)), and is not applied here.
func (t *translator) fallback(x *syntax.BinaryExpr, ty TypeRef) PExpr {
	conv := t.s.info.Conv[syntax.Unparen(x.Y)]
	if optionalType(t.s.info.Types[x]) || conv == nil || conv.Kind != check.ConvWrap {
		return t.exprAs(x.Y, ty)
	}
	return t.withoutWrap(x.Y)
}

// withoutWrap is an operand of `??` at the type `??` gives, a left the checker knows present or the fallback of a `??` typed its element: its conversion to the optional it is checked against is not applied, a width conversion inside it is.
func (t *translator) withoutWrap(e syntax.Expr) PExpr {
	n := t.exprWith(e, false)
	conv := t.s.info.Conv[syntax.Unparen(e)]
	if n == nil || conv == nil {
		return n
	}
	if conv.Kind == check.ConvWrap {
		if conv = conv.Inner; conv == nil {
			return n
		}
	}
	if out, ok := t.applyConv(n, conv); ok {
		return out
	}
	t.refuse(e)
	return nil
}

// optionalOperand is the left of `??`, an optional value of its own type, without the checker's conversion of its present value, and that conversion when it changes the float's width (TYPES.md §6.2, DECISIONS 534), else nil; any other conversion is refused. A read changing width keeps F32-IR's form, a Convert of its ReadRef at the read's own type (log-2026-11-15, 10:06).
func (t *translator) optionalOperand(left syntax.Expr) (PExpr, *check.Conversion) {
	return t.leftConv(left, t.exprWith(left, false))
}

// coalesceLeft is the left of `??`: the key read it closes (keyGet), else optionalOperand's, each with its width conversion.
func (t *translator) coalesceLeft(left syntax.Expr) (PExpr, *check.Conversion) {
	if n, isKey := t.keyGet(left); isKey {
		return t.leftConv(left, n)
	}
	return t.optionalOperand(left)
}

// leftConv is n, the left of `??` translated without the checker's conversion of its present value, and that conversion when it changes the float's width, else nil; any other conversion is refused (optionalOperand).
func (t *translator) leftConv(left syntax.Expr, n PExpr) (PExpr, *check.Conversion) {
	conv := t.s.info.Conv[left]
	switch {
	case n == nil || conv == nil:
		return n, nil
	case conv.Kind != check.ConvPresent || !isWidthConv(conv.Inner):
		t.refuse(left)
		return nil, nil
	}
	if read, isRead := n.(*ReadRef); isRead {
		read.T = presentValue(read).Type()
		return &Convert{T: t.s.ref(widthOf(conv.Inner.To)), X: read}, nil
	}
	return n, conv.Inner
}
