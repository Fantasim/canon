package binwire

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// MemberScope is what a type argument reads where a dependent value stands: the holding record, the enclosing
// application's arguments, the enclosing dependent map's key and how many such keys are in scope.
type MemberScope struct {
	Holder *value.Record
	Params []value.Value
	Key    value.Value
	Keys   int
}

// MemberIn is the discriminant member Encode writes for v, the dependent value of type t, in scope sc.
func MemberIn(pkg *ir.Package, sc MemberScope, t *ir.TypeRef, v value.Value) (int, error) {
	e := newEncoder("", pkg, nil)
	e.sc = scope{rec: sc.Holder, params: sc.Params, key: sc.Key, keys: sc.Keys}
	d, ok := t.Named.(*ir.Dependent)
	if !ok || d.DiscParam < 0 || d.DiscParam >= len(t.Args) {
		return 0, ErrInternal
	}
	args, err := e.args(t.Args)
	if err != nil {
		return 0, err
	}
	m, _, err := e.member(d, args, v)
	return int(m), err
}
