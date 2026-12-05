package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// elemOf is an optional type's element, or malformed IR for any other type.
func (t *tr) elemOf(ty ir.TypeRef) ir.TypeRef {
	if ty.Kind != types.Optional || ty.Elem == nil {
		t.g.fail(fmt.Errorf("%w: an optional node of type %s in %s", ErrMalformed, kindText(ty.Kind), t.g.at))
		return ir.TypeRef{Kind: types.Error}
	}
	return *ty.Elem
}

// isLeaf reports a parameter, a local or a read: naming it evaluates nothing, so it is tested then read in place.
func isLeaf(n ir.PExpr) bool {
	switch n.(type) {
	case *ir.ParamRef, *ir.LocalRef, *ir.ReadRef:
		return true
	default:
		return false
	}
}

// operand is n's C++ text where it is tested then read: a leaf in place, anything else evaluated once into a const local first (CONFORMANCE.md §2.3).
func (t *tr) operand(n ir.PExpr, b *block) string {
	if n == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return cppInvalid
	}
	v := t.expr(n, b)
	if isLeaf(n) {
		return v
	}
	tmp := t.temp()
	t.local(b, n.Type(), tmp, unparen(v))
	return tmp
}

// viewOptional reports an optional String value held as a std::optional<std::string_view>: a parameter or a read, which own no bytes.
func viewOptional(n ir.PExpr) bool {
	switch x := n.(type) {
	case *ir.ParamRef, *ir.ReadRef:
		return true
	case *ir.Let:
		return viewOptional(x.Body)
	default:
		return false
	}
}

// owned is v, the text of n, as a value of the optional type ty a local, a result or a join holds: an optional String owns its bytes, as a String local does (CODEGEN.md §5.10).
func (t *tr) owned(ty ir.TypeRef, n ir.PExpr, v string) string {
	if ty.Kind != types.Optional || ty.Elem == nil || ty.Elem.Kind != types.String || !viewOptional(n) {
		return v
	}
	return fmt.Sprintf(helperFormat, t.localType(ty), unparen(v))
}

// letExpr is a Let in expression position: its value bound once to a const local, first, marked read when nothing reads it, then its body (IR §4.5 Let; DECISIONS 525, 653).
func (t *tr) letExpr(x *ir.Let, b *block) string {
	if x.Value == nil || x.Body == nil {
		t.g.malformed(stmtNilText, t.g.at)
		return cppInvalid
	}
	v := unparen(t.expr(x.Value, b))
	t.scopes = append(t.scopes, map[string]string{})
	name := t.declName(x.Name, x.Value)
	t.local(b, x.Value.Type(), name, t.owned(x.Value.Type(), x.Value, v))
	t.markLet(x, name, b)
	out := t.expr(x.Body, b)
	t.scopes = t.scopes[:len(t.scopes)-1]
	return out
}

// store is v, the text of n, stored at type ty with ty's checks (CONFORMANCE.md §2.2, §2.6): an optional's present value only, through a const local when n is no leaf.
func (t *tr) store(ty ir.TypeRef, bound *types.Bound, n ir.PExpr, v string, b *block) string {
	if ty.Kind != types.Optional || ty.Elem == nil {
		return t.g.exitChecks(ty, bound, v)
	}
	elem := *ty.Elem
	if bound == nil {
		bound = elem.Range
	}
	probe := t.g.exitChecks(elem, bound, derefStar)
	if probe == derefStar {
		return t.owned(ty, n, v)
	}
	if !isLeaf(n) {
		tmp := t.temp()
		t.local(b, ty, tmp, unparen(v))
		v = tmp
	}
	checked := fmt.Sprintf(helperFormat, t.localType(ty), t.g.exitChecks(elem, bound, derefStar+v))
	return fmt.Sprintf(ternaryFormat, v, checked, fmt.Sprintf(helperFormat, t.localType(ty), v))
}
