package binwire

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// shared is what Limits keeps of the nodes it walked: the verdicts it passed, the types whose values read no scope, and the tuples a scope's slices are interned as.
type shared struct {
	passed map[sharedKey]passed
	free   map[*ir.TypeRef]bool
	tuples map[tupleStep]int
}

func newShared() *shared {
	return &shared{passed: map[sharedKey]passed{}, free: map[*ir.TypeRef]bool{}, tuples: map[tupleStep]int{}}
}

// sharedKey is what a node's verdict in Limits depends on but its level: the node by identity, its type, and, unless
// the type reads none of it (scopeFree), the scope a type argument reads (member.go), each slice by its elements.
type sharedKey struct {
	v  value.Value
	t  *ir.TypeRef
	sc scopeKey
}

// scopeKey is a scope: its records by identity, each slice as the tuple of its elements.
type scopeKey struct {
	rec, home           *value.Record
	params, keys, binds int
}

// tupleStep is one element of an interned tuple: the tuple before it and the element.
type tupleStep struct {
	prev int
	elem any
}

// bindKey is one binding of a scope, the arguments of a dependent type, by identity: its first source and length.
type bindKey struct {
	at *(*ir.Source)
	n  int
}

// passed is a node judged within the limits: below is the deepest level it entered less its own, entered false when
// it entered none.
type passed struct {
	below   int
	entered bool
}

// memoized reports a node a value can hold at several places: a list, a map, a table or a record.
func memoized(v value.Value) bool {
	switch v.(type) {
	case *value.List, *value.Map, *value.Table, *value.Record:
		return true
	}
	return false
}

// keyOf is the key of v, a value of t, where it stands.
func (e *encoder) keyOf(t *ir.TypeRef, v value.Value) sharedKey {
	if e.scopeFree(t) {
		return sharedKey{v: v, t: t}
	}
	sc := e.sc
	return sharedKey{v: v, t: t, sc: scopeKey{
		rec: sc.rec, home: sc.home, params: tupleOf(e.shared, sc.params, valueElem),
		keys: tupleOf(e.shared, sc.keys, valueElem), binds: tupleOf(e.shared, sc.binds, bindElem),
	}}
}

func valueElem(v value.Value) any { return v }

func bindElem(b []*ir.Source) any { return bindKey{at: first(b), n: len(b)} }

// tupleOf is the id of the tuple of s's elements, each by key: 0 for none, the same id for the same elements.
func tupleOf[T any](sh *shared, s []T, key func(T) any) int {
	id := 0
	for _, x := range s {
		step := tupleStep{prev: id, elem: key(x)}
		next, ok := sh.tuples[step]
		if !ok {
			next = len(sh.tuples) + 1
			sh.tuples[step] = next
		}
		id = next
	}
	return id
}

// scopeFree reports that a value of t reads nothing of the scope it stands in, once per type: t has no argument and no
// argument reading none, is no dependent type, and so is its element and key type. A record's, variant's or case's body
// reads a scope of its own, which its arguments alone take from the one it stands in (record.go).
func (e *encoder) scopeFree(t *ir.TypeRef) bool {
	if t == nil {
		return true
	}
	free, ok := e.shared.free[t]
	if !ok {
		free = len(t.Args) == 0 && len(t.NoneArgs) == 0 && t.Kind != types.TypeApp && e.scopeFree(t.Elem) && e.scopeFree(t.Key)
		e.shared.free[t] = free
	}
	return free
}

// first is the address of s's first element, nil for an empty s.
func first[T any](s []T) *T {
	if len(s) == 0 {
		return nil
	}
	return &s[0]
}

// once writes v, a value of t, unless a visit with its key passed and its deepest level, at this one's, is within MaxDepth (BINARY.md §7): every other verdict is the key's, so Limits passes the limit Encode meets first, where it meets it.
func (e *encoder) once(t *ir.TypeRef, v value.Value) error {
	sh := e.shared
	var k sharedKey
	keyed := len(sh.passed) > 0
	if keyed {
		k = e.keyOf(t, v)
		if p, ok := sh.passed[k]; ok && (!p.entered || e.level+p.below <= MaxDepth) {
			if p.entered {
				e.deepest = max(e.deepest, e.level+p.below)
			}
			return nil
		}
	}
	outer, start := e.deepest, e.steps
	e.deepest = noLevel
	err := e.write(t, v)
	if err == nil && e.steps-start >= memoSteps {
		if !keyed {
			k = e.keyOf(t, v)
		}
		sh.passed[k] = passed{below: e.deepest - e.level, entered: e.deepest != noLevel}
	}
	e.deepest = max(outer, e.deepest)
	return err
}
