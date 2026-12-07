package binwire

import (
	"reflect"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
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
func DecodeSized(file []byte, n int64, v *ir.Value, fns []*ir.ExportFn) (*Doc, error) {
	return decode(reading{file: file, n: n, v: v, fns: fns})
}

// AllocFactor is Decode's S for a file of v (BINARY.md §7).
func AllocFactor(v *ir.Value) int { return allocFactor(v) }

// allocFactor is binwire's S of BINARY.md §7: the most nodes a value at any position holds per byte, in bytes, with slack.
func allocFactor(v *ir.Value) int {
	w := &weigher{met: map[any]bool{}, done: map[any]int{}}
	return w.worst(&v.Type)*int(reflect.TypeFor[Node]().Size())*4 + 4096
}

// weigher walks a type's positions, counting the nodes of each value at its smallest encoding.
type weigher struct {
	met  map[any]bool
	done map[any]int
	most int
}

// worst is the largest node count of a value at any position reachable from t (rows, elements, keys, arms...).
func (w *weigher) worst(t *ir.TypeRef) int {
	w.most = max(w.most, w.nodes(t))
	return w.most
}

// nodes is the node count of a value of t at its smallest encoding, recording every position below it.
func (w *weigher) nodes(t *ir.TypeRef) int {
	if t == nil {
		return 1
	}
	switch t.Kind {
	case types.Optional, types.LitUnion:
		w.worst(t.Elem)
		return 1 + 1
	case types.List, types.Table:
		w.worst(t.Elem)
		return 1
	case types.Map, types.DepMap:
		w.worst(t.Key)
		w.worst(t.Elem)
		return 1
	case types.TypeApp:
		return 1 + 1 + w.arms(t)
	case types.Record, types.Variant, types.Case:
		return 1 + 1 + w.classes(t)
	}
	return 1
}

// arms is the most nodes of a dependent type's arms.
func (w *weigher) arms(t *ir.TypeRef) int {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return 1
	}
	most := 1
	for _, b := range d.Branches {
		most = max(most, w.worst(&b.Type))
	}
	return most
}

// classes is the most nodes of a record's or one of a variant's cases' fields and stored fns; a class met again
// counts one (its fields are counted where it is first met).
func (w *weigher) classes(t *ir.TypeRef) int {
	switch n := t.Named.(type) {
	case *ir.Record:
		return w.class(n, n.Fields, n.Methods)
	case *ir.Variant:
		most := 1
		for _, c := range n.Cases {
			most = max(most, w.class(c, c.Fields, c.Methods))
		}
		return most
	}
	if t.Case != nil {
		return w.class(t.Case, t.Case.Fields, t.Case.Methods)
	}
	return 1
}

func (w *weigher) class(key any, fields []*ir.Field, fns []*ir.ExportFn) int {
	if n, ok := w.done[key]; ok {
		return n
	}
	if w.met[key] {
		return 1
	}
	w.met[key] = true
	n := 0
	for _, f := range fields {
		switch {
		case f.Input != nil:
		case f.Optional || f.Type.Kind == types.Bool:
			n++
			w.worst(&f.Type)
		default:
			n += w.nodes(&f.Type)
		}
	}
	for _, fn := range storedFns(fns) {
		n += 1 + len(fn.Params) + 1
		w.worst(&fn.Result)
	}
	delete(w.met, key)
	w.done[key] = n
	return n
}
