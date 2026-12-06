package binwire

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// MemberOf is the discriminant member Encode writes for v, the dependent value of type t held by record holder.
func MemberOf(pkg *ir.Package, holder *value.Record, t *ir.TypeRef, v value.Value) (int, error) {
	e := newEncoder("", pkg, nil)
	e.sc = scope{rec: holder}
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
