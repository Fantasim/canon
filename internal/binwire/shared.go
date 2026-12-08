package binwire

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// sharedKey is what a node's verdict in Limits depends on but its level: the node by identity, its type, and, unless
// the type reads none of it (scopeFree), the scope a type argument reads (member.go), its slices by identity, as each
// scope's slices are its own and never written.
type sharedKey struct {
	v  value.Value
	t  *ir.TypeRef
	sc scopeKey
}

// scopeKey is a scope by identity: its records, and each slice as its first element and its length.
type scopeKey struct {
	rec, home              *value.Record
	params, keys           *value.Value
	binds                  *[]*ir.Source
	nParams, nKeys, nBinds int
}

// passed is a node judged within the limits: below is its deepest judged level less its own, judged false when it judged
// no level (a zero-size value).
type passed struct {
	below  int
	judged bool
}

// sharedKeyOf is the key of v, a value of t, when v is a node a value can hold at several places: a list, a map, a
// table or a record.
func (e *encoder) sharedKeyOf(t *ir.TypeRef, v value.Value) (sharedKey, bool) {
	switch v.(type) {
	case *value.List, *value.Map, *value.Table, *value.Record:
	default:
		return sharedKey{}, false
	}
	if e.scopeFree(t) {
		return sharedKey{v: v, t: t}, true
	}
	sc := e.sc
	return sharedKey{v: v, t: t, sc: scopeKey{
		rec: sc.rec, home: sc.home, params: first(sc.params), keys: first(sc.keys),
		binds: first(sc.binds), nParams: len(sc.params), nKeys: len(sc.keys), nBinds: len(sc.binds),
	}}, true
}

// scopeFree reports that a value of t reads nothing of the scope it stands in, once per type: t has no argument and no
// argument reading none, is no dependent type, and so is its element and key type. A record's, variant's or case's body
// reads a scope of its own, which its arguments alone take from the one it stands in (record.go).
func (e *encoder) scopeFree(t *ir.TypeRef) bool {
	if t == nil {
		return true
	}
	free, ok := e.free[t]
	if !ok {
		free = len(t.Args) == 0 && len(t.NoneArgs) == 0 && t.Kind != types.TypeApp && e.scopeFree(t.Elem) && e.scopeFree(t.Key)
		e.free[t] = free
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

// once writes v, a value of t, unless a visit with key k passed and its deepest level, at this one's, is within MaxDepth (BINARY.md §7): every other verdict is k's, so Limits passes the limit Encode meets first, where it meets it.
func (e *encoder) once(k sharedKey, t *ir.TypeRef, v value.Value) error {
	if p, ok := e.passed[k]; ok && (!p.judged || e.level+p.below <= MaxDepth) {
		if p.judged {
			e.deepest = max(e.deepest, e.level+p.below)
		}
		return nil
	}
	outer := e.deepest
	e.deepest = noLevel
	err := e.write(t, v)
	if err == nil {
		e.passed[k] = passed{below: e.deepest - e.level, judged: e.deepest != noLevel}
	}
	e.deepest = max(outer, e.deepest)
	return err
}
