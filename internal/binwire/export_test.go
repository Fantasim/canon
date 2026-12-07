package binwire

import (
	"reflect"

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

// Reencode is Encode of the value doc rebuilds, each dependent tag taken from doc (BINARY.md §8).
func Reencode(doc *Doc) ([]byte, error) {
	b, err := doc.rebuild()
	if err != nil {
		return nil, err
	}
	v := *doc.v
	v.V = b.root
	pkg := &ir.Package{Name: doc.v.Name, Fns: doc.fns}
	if len(doc.fns) > 0 {
		pkg.FnsValue = doc.v.Name
	}
	e := newEncoder(v.Name, pkg, methodsOf(b.dollars))
	e.tags = b.tags
	return e.file(&v, doc.fns, b.fns)
}

// DecodeSized is Decode of file claimed n bytes long, so that no slice of n bytes is made.
func DecodeSized(file []byte, n int64, p *ir.Package, v *ir.Value) (*Doc, error) {
	return decode(reading{file: file, n: n, p: p, v: v})
}

// AllocFactor is Decode's S (BINARY.md §7; ADR-0028 §9.5): 8 times the largest in-memory size of an element the format writes in one bit, or the largest of one written in one byte, whichever is larger; every element binwire decodes is a Node, so S is 8 Nodes.
func AllocFactor() int { return bitsPerByte * int(reflect.TypeFor[Node]().Size()) }
