package golden

import (
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
)

// The reference reads a dependent type by its branch, and @json(pairs:) by its slots (TYPES.md §11, WIRE.md §5.9, §5.14).
const (
	neverFmt     = "WIRE.md §5.9: %s: JSON %v where a Never branch holds only none"
	noArmFmt     = "TYPES.md §11.2: %s: no arm for %q"
	noScopeFmt   = "TYPES.md §11.1: %s: no argument source in scope"
	noTargetFmt  = "TYPES.md §10: %s: the ref's target is no let whose emit json golden is listed in MANIFEST"
	noEntryFmt   = "TYPES.md §10: %s: no entry %q in the ref's target"
	slotToken    = "{i}"
	notScalarMsg = "TYPES.md §11.2: the scrutinee %s is no enum or Bool"
)

// typed is a value with the type it was declared at.
type typed struct {
	v *rv
	t types.Type
}

// scope is what a dependent type reads its arguments from: a record being read (its earlier fields, its parameters) or a dependent map's key.
type scope struct {
	parent *scope
	rec    *types.RecordType
	fields []*rv // the record's fields read so far, by position
	params map[*types.Param]typed
	binder string // a dependent map's binder
	bound  typed  // its key
}

// push makes sc the innermost scope; the function it returns restores the one before.
func (d *decoder) push(sc *scope) func() {
	sc.parent = d.sc
	d.sc = sc
	return func() { d.sc = sc.parent }
}

// bindParams are the values an applied record's arguments give its parameters, read where the record is applied (DECISIONS 220).
func (d *decoder) bindParams(t types.Type) map[*types.Param]typed {
	d.t.Helper()
	a, ok := t.(*types.AppliedRecord)
	if !ok {
		return nil
	}
	out := map[*types.Param]typed{}
	for i, p := range a.Rec.Params {
		out[p] = d.arg(a.Args[i])
	}
	return out
}

// arg reads a type argument: a path from a parameter, an earlier field or a dependent map's key (TYPES.md §11.1).
func (d *decoder) arg(a *types.Arg) typed {
	d.t.Helper()
	var base typed
	path := a.Path
	switch a.Source {
	case types.ArgParam:
		base = d.scoped(func(sc *scope) (typed, bool) { v, ok := sc.params[a.Param]; return v, ok })
	case types.ArgField:
		f := a.Path[0]
		path = a.Path[1:]
		base = d.scoped(func(sc *scope) (typed, bool) {
			ok := sc.rec != nil && f.Index < len(sc.rec.Fields) && sc.rec.Fields[f.Index] == f
			if !ok {
				return typed{}, false
			}
			return typed{sc.fields[f.Index], f.Type}, true
		})
	default:
		base = d.scoped(func(sc *scope) (typed, bool) { return sc.bound, sc.binder == a.Binder && sc.binder != "" })
	}
	return d.walk(base, path)
}

// scoped is the first value the scopes, innermost first, hold by find; none found fails the test.
func (d *decoder) scoped(find func(*scope) (typed, bool)) typed {
	d.t.Helper()
	for sc := d.sc; sc != nil; sc = sc.parent {
		if v, ok := find(sc); ok {
			return v
		}
	}
	d.t.Fatalf(noScopeFmt, "argument")
	return typed{}
}

// walk reads the fields of path from b, through a ref to its entry and past an optional; a none on the way is none.
func (d *decoder) walk(b typed, path []*types.Field) typed {
	d.t.Helper()
	for _, f := range path {
		b = d.deref(b)
		if b.v.kind == rvNone {
			return b
		}
		b = typed{b.v.elems[f.Index], f.Type}
	}
	return b
}

// deref is b read as a record: a ref is its target's entry, an optional its element.
func (d *decoder) deref(b typed) typed {
	d.t.Helper()
	t := b.t.Base()
	if o, ok := t.(*types.OptionalType); ok {
		t = o.Elem.Base()
	}
	r, ok := t.(*types.RefType)
	if !ok || b.v.kind == rvNone {
		return typed{b.v, t}
	}
	c := r.Target
	if c.Kind != types.CollLet || d.lets == nil {
		d.t.Fatalf(noTargetFmt, c.Name)
	}
	coll, _ := d.lets(c.Pkg, c.Name)
	i := slices.Index(coll.keys, b.v.text)
	if i < 0 {
		d.t.Fatalf(noEntryFmt, c.Name, b.v.text)
	}
	return typed{coll.elems[i], c.Elem}
}

// memberIndex is the index of the member of an enum scrutinee, or of a Bool (0 false, 1 true), that text names.
func (d *decoder) memberIndex(t types.Type, text string) int {
	d.t.Helper()
	switch tt := t.Base().(type) {
	case *types.EnumType:
		if i := slices.IndexFunc(tt.Members, func(m *types.Member) bool { return m.Wire == text }); i >= 0 {
			return tt.Members[i].Index
		}
	case types.Basic:
		if text == textTrue {
			return 1
		}
		return 0
	}
	d.t.Fatalf(notScalarMsg, t)
	return 0
}

// branch is the type a type function computes for its arguments: nil for Never, as an optional argument that reads none makes it (DECISIONS 307).
func (d *decoder) branch(fn *types.TypeFunc, params map[*types.Param]typed) types.Type {
	d.t.Helper()
	for _, p := range params {
		if p.v.kind == rvNone {
			return nil
		}
	}
	if fn.Body != nil {
		return fn.Body
	}
	s := d.walk(params[fn.Scrutinee.Param], fn.Scrutinee.Path)
	if s.v.kind == rvNone {
		return nil
	}
	arm := fn.Arm(d.memberIndex(fn.Scrutinee.Type, s.v.text))
	if arm == nil {
		d.t.Fatalf(noArmFmt, fn.Name, s.v.text)
	}
	if arm.Result.Kind() == types.Never {
		return nil
	}
	return arm.Result
}

// typeApp reads a dependent value as the branch its arguments select, with no tag (WIRE.md §5.9); a Never branch holds none.
func (d *decoder) typeApp(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	ta := t.(*types.TypeAppType)
	params := map[*types.Param]typed{}
	for i, p := range ta.Fn.Params {
		params[p] = d.arg(ta.Args[i])
	}
	defer d.push(&scope{params: params})()
	branch := d.branch(ta.Fn, params)
	if branch == nil {
		if n.kind != jNull {
			d.t.Fatalf(neverFmt, t, n.kind)
		}
		return noneValue
	}
	return d.value(branch, n, c)
}

// depMap reads {e in c: T(e)}: an object keyed by the ref keys, each value read with the binder bound to its key (WIRE.md §5.8).
func (d *decoder) depMap(t types.Type, n *jnode, c wireCtx) *rv {
	d.t.Helper()
	d.expect(t, n, jObject)
	dm := t.(*types.DepMapType)
	rt := &types.RefType{Target: dm.Coll}
	out := &rv{kind: rvColl, keyed: true}
	for i, k := range n.keys {
		key := d.keyText(rt, k)
		out.keys = append(out.keys, key)
		func() {
			defer d.push(&scope{binder: dm.Binder, bound: typed{scalarOf(key), rt}})()
			out.elems = append(out.elems, d.value(dm.Value, n.items[i], c))
		}()
	}
	return out
}

// pairs reads a @json(pairs:) field: slot i is the keys k(i) and v(i) of the parent object, the list the filled slots from slot 0 (WIRE.md §5.14).
func (d *decoder) pairs(f *types.Field, obj *jnode) *rv {
	d.t.Helper()
	rec := recordOf(f.Type.Base().(*types.ListType).Elem.Base())
	out := &rv{kind: rvColl}
	for i := range f.Pairs.Slots {
		k := obj.get(strings.Replace(f.Pairs.Keys[0], slotToken, strconv.Itoa(i), 1))
		v := obj.get(strings.Replace(f.Pairs.Keys[1], slotToken, strconv.Itoa(i), 1))
		if k == nil && v == nil {
			break
		}
		out.elems = append(out.elems, &rv{kind: rvRecord, elems: []*rv{d.fieldAt(rec.Fields[0], k), d.fieldAt(rec.Fields[1], v)}})
	}
	return out
}
