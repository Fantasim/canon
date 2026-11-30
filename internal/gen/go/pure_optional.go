package gogen

import (
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// optVal is the Go text of a value, and for an optional scalar the text of its presence beside it (CONFORMANCE.md §2.3: an optional is `(x T, xOk bool)`).
type optVal struct{ v, ok string }

// texts are the arguments v stands for: the value, then its presence when it has one.
func (o optVal) texts() []string {
	if o.ok == "" {
		return []string{o.v}
	}
	return []string{o.v, o.ok}
}

// val is x as the pair it is when an optional scalar, else its one expression.
func (t *tr) val(x ir.PExpr, b *lines) optVal {
	if pairOptional(x.Type()) {
		return t.optional(x, b)
	}
	return optVal{v: t.expr(x, b)}
}

// optional is the pair of an expression typed optional scalar; statements it needs go to b (DECISIONS 525 (D-OPTPARAM)).
func (t *tr) optional(n ir.PExpr, b *lines) optVal {
	switch x := n.(type) {
	case *ir.NoneLit:
		return optVal{t.g.zeroPure(*x.T.Elem), falseText()}
	case *ir.Wrap:
		return optVal{t.expr(x.X, b), trueLit}
	case *ir.ReadRef:
		return t.optionalRead(x)
	case *ir.ParamRef:
		return t.optionalParam(x)
	case *ir.LocalRef:
		return t.optionalLocal(x)
	case *ir.If:
		return t.ifExpr(x, b)
	case *ir.Match:
		return t.matchExpr(x, b)
	case *ir.Coalesce:
		return t.coalesce(x, b)
	case *ir.CallFn:
		return t.callOptional(x, b)
	case *ir.KeyRead:
		return t.keyGetCall(x, b)
	case *ir.Let:
		t.bindLet(x, b)
		return t.optional(x.Body, b)
	}
	t.g.failf(ErrMalformed, optionalFormat, n, t.g.at)
	return optVal{nilLit, falseText()}
}

// optionalRead is an optional read of self or of a structured parameter: its value and presence locals.
func (t *tr) optionalRead(x *ir.ReadRef) optVal {
	if x.Index < 0 || x.Index >= len(t.p.fn.Reads) || !t.p.fn.Reads[x.Index].Optional {
		t.g.failf(ErrMalformed, optReadFormat, x.Index, t.g.at)
		return optVal{nilLit, falseText()}
	}
	return optVal{t.p.plan.Locals[t.p.fn.Reads[x.Index].Name], t.p.plan.OKs[x.Index]}
}

// optionalParam is an optional scalar parameter: its value and presence.
func (t *tr) optionalParam(x *ir.ParamRef) optVal {
	if x.Index < 0 || x.Index >= len(t.p.fn.Params) || !pairOptional(t.p.fn.Params[x.Index].Type) {
		t.g.failf(ErrMalformed, paramFormat, x.Index, t.g.at)
		return optVal{nilLit, falseText()}
	}
	return optVal{t.p.plan.Locals[t.p.fn.Params[x.Index].Name], t.p.plan.ParamOKs[x.Index]}
}

// optionalLocal is an optional let or var, which is two locals; both are read.
func (t *tr) optionalLocal(x *ir.LocalRef) optVal {
	l := t.optionalBinding(x)
	if l == nil {
		return optVal{nilLit, falseText()}
	}
	l.used, l.okUsed = true, true
	return optVal{l.local, l.okLocal}
}

// localPresence is the presence of an optional let or var alone: its value stays unread, so its scope's close discards it (DECISIONS 320).
func (t *tr) localPresence(x *ir.LocalRef) string {
	l := t.optionalBinding(x)
	if l == nil {
		return falseText()
	}
	l.okUsed = true
	return l.okLocal
}

// optionalBinding is the let or var of an optional scalar x reads, nil after reporting malformed IR when none is.
func (t *tr) optionalBinding(x *ir.LocalRef) *binding {
	l := t.binding(x.Name)
	if l == nil || l.okLocal == "" {
		t.g.failf(ErrMalformed, noOptionalFormat, x.Name, t.g.at)
		return nil
	}
	return l
}

// newVar declares the local an if or a match assigns in each branch, with its presence local for an optional scalar.
func (t *tr) newVar(typ ir.TypeRef, b *lines) optVal {
	v := t.p.temp(t.g, tempLocal)
	b.add(varFormat, v, t.g.pureType(typ))
	if !pairOptional(typ) {
		return optVal{v: v}
	}
	ok := t.p.temp(t.g, tempLocal)
	b.add(varFormat, ok, goBool)
	return optVal{v, ok}
}

// copyVar declares the local of a `??`, holding left and, for an optional scalar, its presence.
func (t *tr) copyVar(typ ir.TypeRef, left optVal, b *lines) optVal {
	v := t.p.temp(t.g, tempLocal)
	b.add(defineFormat, v, left.v)
	if !pairOptional(typ) {
		return optVal{v: v}
	}
	ok := t.p.temp(t.g, tempLocal)
	b.add(defineFormat, ok, left.ok)
	return optVal{v, ok}
}

// assignVal sets dst to x inside a branch.
func (t *tr) assignVal(dst optVal, x ir.PExpr, b *lines) {
	src := t.val(x, b)
	if dst.ok == "" {
		b.add(assignLineFormat, dst.v, src.v)
		return
	}
	b.add(assignPairFormat, dst.v, dst.ok, src.v, src.ok)
}

// presence is the presence of the optional scalar n alone, its value never read (DECISIONS 320): a call's value is bound to `_`, a let's or var's is discarded when its scope closes, and the local an if, a match or a `??` assigns is discarded here.
func (t *tr) presence(n ir.PExpr, b *lines) string {
	switch x := n.(type) {
	case *ir.CallFn:
		ok := t.p.temp(t.g, tempLocal)
		b.add(definePairFormat, blank, ok, t.callFn(x, b))
		return ok
	case *ir.Let:
		t.bindLet(x, b)
		return t.presence(x.Body, b)
	case *ir.LocalRef:
		return t.localPresence(x)
	case *ir.If, *ir.Match, *ir.Coalesce:
		v := t.optional(n, b)
		b.add(discardFormat, v.v)
		return v.ok
	}
	return t.optional(n, b).ok
}

// isNone is `x == none`: the presence of a pair negated, a pointer compared with nil.
func (t *tr) isNone(x *ir.IsNone, b *lines) string {
	if pairOptional(x.X.Type()) {
		return not + t.presence(x.X, b)
	}
	return lparen + t.expr(x.X, b) + nilEqual + rparen
}

// unwrap is the value of an optional narrowed present.
func (t *tr) unwrap(x *ir.Unwrap, b *lines) string {
	if pairOptional(x.X.Type()) {
		return t.optional(x.X, b).v
	}
	return t.expr(x.X, b)
}

// bindLet declares the name of a Let in expression position, ahead of its body (CONFORMANCE.md §2.3).
func (t *tr) bindLet(x *ir.Let, b *lines) {
	t.let(x.Name, x.Value, nil, b)
}

// callOptional is a call of a translated fn returning an optional scalar: its two results bound to locals.
func (t *tr) callOptional(x *ir.CallFn, b *lines) optVal {
	call := t.callFn(x, b)
	v, ok := t.p.temp(t.g, tempLocal), t.p.temp(t.g, tempLocal)
	b.add(definePairFormat, v, ok, call)
	return optVal{v, ok}
}

// flatOperands is operands for call arguments: an optional scalar is its value then its presence, in order, and an earlier operand that can fail is bound when a later one needs statements (CONFORMANCE.md §1, §2.3).
func (t *tr) flatOperands(xs []ir.PExpr, b *lines) []string {
	vals := make([]optVal, len(xs))
	for i, x := range xs {
		var sub lines
		vals[i] = t.val(x, &sub)
		if len(sub.l) == 0 {
			continue
		}
		for j := range i {
			if !inert(vals[j].v) {
				vals[j].v = t.bind(xs[j], vals[j].v, b)
			}
		}
		b.put(sub.l...)
	}
	var out []string
	for _, v := range vals {
		out = append(out, v.texts()...)
	}
	return out
}

// ret returns x: an optional scalar as its two results, the present one checked as a result is (CONFORMANCE.md §2.2, §2.3).
func (t *tr) ret(x ir.PExpr, b *lines) {
	res := t.p.fn.Result
	v := t.val(x, b)
	if !pairOptional(res) {
		b.add(returnLineFormat, t.g.exitChecks(res, t.p.fn.ResultRange, v.v))
		return
	}
	if t.g.exitChecks(*res.Elem, t.p.fn.ResultRange, v.v) == v.v || v.ok == falseText() {
		b.add(returnLineFormat, strings.Join(v.texts(), listSep))
		return
	}
	r := t.p.temp(t.g, tempLocal)
	b.add(varInitFormat, r, t.g.pureType(*res.Elem), v.v)
	t.checkPresent(r, v.ok, t.g.exitChecks(*res.Elem, t.p.fn.ResultRange, r), b)
	b.add(returnLineFormat, r+listSep+v.ok)
}

// zeroPure is the zero of a pure type, which an absent optional's value holds.
func (g *gen) zeroPure(t ir.TypeRef) string {
	if t.Kind == types.Variant {
		return g.pureType(t) + emptyBraces
	}
	return g.zeroOf(t)
}

// letOptional binds an optional scalar to two locals, its value and its presence; a written type checks the value only when present (EVALUATION.md §4.3).
func (t *tr) letOptional(name, local string, value ir.PExpr, check *ir.TypeRef, b *lines) {
	v := t.optional(value, b)
	ok := t.p.plan.LocalOKs[name]
	b.add(varFormat, local, t.g.pureType(value.Type()))
	b.add(varFormat, ok, goBool)
	b.add(assignPairFormat, local, ok, v.v, v.ok)
	if check != nil {
		elem := *check
		if elem.Kind == types.Optional && elem.Elem != nil {
			elem = *elem.Elem
		}
		t.checkPresent(local, ok, t.g.storeChecks(elem, local), b)
	}
	sc := t.scopes[len(t.scopes)-1]
	sc.lets = append(sc.lets, &binding{canon: name, local: local, okLocal: ok, at: len(b.l)})
}

// checkPresent stores checked back in local when the value is present, nothing when it is none or no check applies.
func (t *tr) checkPresent(local, ok, checked string, b *lines) {
	switch {
	case checked == local, ok == falseText():
		return
	case ok == trueLit:
		b.add(assignLineFormat, local, checked)
		return
	}
	b.add(ifOpenFormat, ok)
	b.add(assignLineFormat, local, checked)
	b.add(closeBrace)
}

// assignOptional stores an optional scalar into its var's two locals, checked at the var's type when present. The var's
// own value, a self-assignment whose store checks (CODEGEN.md §5.10 (GEN-TAUTOLOGY)), is not stored back, which vet
// refuses: it is only checked, unconditionally when it is the var narrowed present, whose presence is then already true.
func (t *tr) assignOptional(s *ir.AssignStmt, target *binding, b *lines) {
	v := t.optional(s.Value, b)
	ok := target.okLocal
	switch {
	case v.v != target.local:
		b.add(assignPairFormat, target.local, target.okLocal, v.v, v.ok)
	case v.ok == trueLit:
		ok = trueLit
	case v.ok != target.okLocal:
		b.add(assignLineFormat, target.okLocal, v.ok)
	}
	t.checkPresent(target.local, ok, t.g.storeChecks(*s.T.Elem, target.local), b)
}

// falseText is the Go text of false, the presence of an absent optional.
func falseText() string { return strconv.FormatBool(false) }
