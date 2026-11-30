package ir

import (
	"math"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// selfEvident is n as what it decides where its operands, folded first, decide it, else n (CODEGEN.md §5.10 (GEN-TAUTOLOGY)).
func (t *translator) selfEvident(n *Binary) PExpr {
	switch {
	case comparison(n.Op):
		if n.X.Type().Kind != types.Float && t.same(n.X, n.Y) {
			return boolLit(n.T, selfCompared[n.Op])
		}
	case logical(n.Op):
		return t.foldChain(n)
	}
	return n
}

// logical reports `and` and `or`.
func logical(op Op) bool { return op == OpAnd || op == OpOr }

// boolLit is the Bool literal v of type ty.
func boolLit(ty TypeRef, v bool) *Lit { return &Lit{T: ty, V: &value.Bool{V: v}} }

// boolValue is n's value when n is a Bool literal.
func boolValue(n PExpr) (v, ok bool) {
	l, isLit := n.(*Lit)
	if !isLit {
		return false, false
	}
	b, isBool := l.V.(*value.Bool)
	return isBool && b.V, isBool
}

// plainRead reports a plain read: a parameter, a local or a loop variable, an optional narrowed to its value, or a field of one of these read without an optional step or a call; a precomputed method read of self or of a structured parameter is one too, its stored value a parameter of the pure function (CONFORMANCE.md §2.3).
func (t *translator) plainRead(n PExpr) bool {
	if u, narrowed := n.(*Unwrap); narrowed {
		return t.readNode(u.X)
	}
	return n.Type().Kind != types.Optional && t.readNode(n)
}

// readNode reports a parameter, a local, or a read of a field or of a precomputed method (not of a root or a presence).
func (t *translator) readNode(n PExpr) bool {
	switch x := n.(type) {
	case *ParamRef, *LocalRef:
		return true
	case *ReadRef:
		pr := t.readOf(x)
		return pr != nil && len(pr.read.Path) > 0 && !pr.read.Presence
	}
	return false
}

// readOf is the read ref refers to, nil when none.
func (t *translator) readOf(ref *ReadRef) *pendingRead { return t.refReads[ref] }

// selfRead reports a read of self or of a structured parameter: a field, a precomputed method, a root, a presence, each a parameter of the pure function.
func (t *translator) selfRead(n PExpr) bool {
	r, isRead := n.(*ReadRef)
	return isRead && t.readOf(r) != nil
}

// testedRead reports what a fault-free presence or variant test reads: a plain read, a parameter, a local, or a read of self or of a structured parameter.
func (t *translator) testedRead(n PExpr) bool {
	switch n.(type) {
	case *ParamRef, *LocalRef:
		return true
	}
	return t.selfRead(n) || t.plainRead(n)
}

// sameRead reports two plain reads of the same parameter, local or path, narrowed alike.
func (t *translator) sameRead(a, b PExpr) bool {
	return t.plainRead(a) && t.plainRead(b) && t.sameNode(a, b)
}

// sameNode reports the same read node: one parameter, one local or one read, under the same narrowing.
func (t *translator) sameNode(a, b PExpr) bool {
	switch x := a.(type) {
	case *Unwrap:
		y, ok := b.(*Unwrap)
		return ok && t.sameNode(x.X, y.X)
	case *ParamRef:
		y, ok := b.(*ParamRef)
		return ok && x.Index == y.Index
	case *LocalRef:
		y, ok := b.(*LocalRef)
		return ok && x.Name == y.Name
	case *ReadRef:
		y, ok := b.(*ReadRef)
		return ok && t.readOf(x) == t.readOf(y)
	}
	return false
}

// faultFree reports a fault-free expression: a plain read, a literal, a member, a comparison, `not`, `and`, `or` or `if` of fault-free ones, a presence test of a local or a parameter, an exact widening of a fault-free one.
func (t *translator) faultFree(n PExpr) bool {
	switch x := n.(type) {
	case *Lit:
		return true
	case *Unary:
		return x.Op == OpNot && t.faultFree(x.X)
	case *Binary:
		return (comparison(x.Op) || logical(x.Op)) && t.faultFree(x.X) && t.faultFree(x.Y)
	case *If:
		return t.faultFree(x.Cond) && t.faultFree(x.Then) && t.faultFree(x.Else)
	case *IsNone:
		return t.testedRead(x.X)
	case *IsCase:
		return t.testedRead(x.X)
	case *Convert:
		return widens(x) && t.faultFree(x.X)
	}
	return t.plainRead(n) || t.presence(n)
}

// presence reports a presence read of an optional record path, `s != none`.
func (t *translator) presence(n PExpr) bool {
	r, isRead := n.(*ReadRef)
	if !isRead {
		return false
	}
	pr := t.readOf(r)
	return pr != nil && pr.read.Presence
}

// widens reports a Float32 widened to a Float, exactly.
func widens(n *Convert) bool { return !binary32(n.T) && binary32(n.X.Type()) }

// same reports two fault-free expressions equal, a comparison also in its mirrored form (`x != 1`, `1 != x`).
func (t *translator) same(a, b PExpr) bool {
	switch x := a.(type) {
	case *Lit:
		y, ok := b.(*Lit)
		return ok && sameLit(x.V, y.V)
	case *Unary:
		y, ok := b.(*Unary)
		return ok && x.Op == OpNot && y.Op == OpNot && t.same(x.X, y.X)
	case *Binary:
		y, ok := b.(*Binary)
		return ok && t.sameBinary(x, y)
	}
	return t.sameRead(a, b) || t.sameShape(a, b)
}

// sameShape reports two fault-free if expressions, presence or variant tests, presence reads or widenings alike.
func (t *translator) sameShape(a, b PExpr) bool {
	switch x := a.(type) {
	case *If:
		y, ok := b.(*If)
		return ok && t.faultFree(x) && t.same(x.Cond, y.Cond) && t.same(x.Then, y.Then) && t.same(x.Else, y.Else)
	case *IsNone:
		y, ok := b.(*IsNone)
		return ok && t.testedRead(x.X) && t.sameNode(x.X, y.X)
	case *IsCase:
		y, ok := b.(*IsCase)
		return ok && x.Case == y.Case && t.testedRead(x.X) && t.sameNode(x.X, y.X)
	case *ReadRef:
		y, ok := b.(*ReadRef)
		return ok && t.presence(x) && t.readOf(x) == t.readOf(y)
	case *Convert:
		y, ok := b.(*Convert)
		return ok && widens(x) && widens(y) && t.same(x.X, y.X)
	}
	return false
}

// sameBinary reports two fault-free comparisons, `and`s or `or`s alike, a comparison also mirrored.
func (t *translator) sameBinary(x, y *Binary) bool {
	if !comparison(x.Op) && !logical(x.Op) {
		return false
	}
	if x.Op == y.Op && t.same(x.X, y.X) && t.same(x.Y, y.Y) {
		return true
	}
	return comparison(x.Op) && mirrored[x.Op] == y.Op && t.same(x.X, y.Y) && t.same(x.Y, y.X)
}

// sameLit reports two literals or members of one value, a float's bits included (0.0 and -0.0 are two literals).
func sameLit(a, b value.Value) bool {
	if !sameKind(a, b) || !value.Equal(a, b) {
		return false
	}
	fa, isFloat := a.(*value.Float)
	return !isFloat || math.Float64bits(fa.V) == math.Float64bits(b.(*value.Float).V)
}

// sameKind reports two scalar values value.Equal compares within one type: the same kind of value, and members of one enum.
func sameKind(a, b value.Value) bool {
	switch x := a.(type) {
	case *value.Bool:
		_, ok := b.(*value.Bool)
		return ok
	case *value.Int:
		_, ok := b.(*value.Int)
		return ok
	case *value.Float:
		_, ok := b.(*value.Float)
		return ok
	case *value.Str:
		_, ok := b.(*value.Str)
		return ok
	case *value.Dur:
		_, ok := b.(*value.Dur)
		return ok
	case *value.Member:
		y, ok := b.(*value.Member)
		return ok && x.Enum == y.Enum
	}
	return false
}
