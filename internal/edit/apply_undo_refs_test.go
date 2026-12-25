package edit_test

import (
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/wire"
)

// undoRefsSrc is records whose defaults read through a ref: a field's, a list's, a map's key's, a record field's and a literal's.
const undoRefsSrc = `package d

record Sub { f: Int = 0 }

record Plain {
  a: Int = 0
  b: Int = 0
  c: Sub = Sub { f: 1 }
}

record Use {
  q: ref subs = one
  u: Int = q.f
  x: Int = 0
}

record Sum {
  l: [ref subs] = [one]
  s: Int = l.map(.f).sum()
  x: Int = 0
}

record Keys {
  m: {ref subs: Int} = { one: 1 }
  s: Int = m.keys().map(.f).sum()
  x: Int = 0
}

record Own {
  m: {k in subs: Int} = { one: 1 }
  s: Int = m.keys().map(.f).sum()
  x: Int = 0
}

record Opt {
  q: ref subs? = one
  u: Int = q?.f ?? 0
  x: Int = 0
}

record Hold {
  v: Use = {}
  y: Int = v.u
  x: Int = 0
}

record Lit {
  u: Int = (Use {}).u
  x: Int = 0
}

record Of(r: ref subs) { n: Int = r.f }

type Fn(r: ref subs) = Of(r)

record Fun {
  q: ref subs = one
  o: Fn(q) = {}
  u: Int = o.n
}

variant Case {
  some { q: ref subs = one, u: Int = q.f, x: Int = 0 }
  bare
}

record All {
  us: [Use] = []
  um: {String: Use} = {}
  ud: {k in subs: Use} = {}
  uo: Use?
  c: Case = bare
}

let subs: table Sub = {
  one {}
  two { f: 2 }
}

let plain: Plain = { a: 1 }

let use: Use = { u: 1 }

let to: Use = { q: two, u: 0 }

let sum: Sum = { s: 1 }

let keys: Keys = { s: 1 }

let own: Own = { s: 1 }

let opt: Opt = { u: 1 }

let hold: Hold = { y: 1 }

let inner: Hold = { v: { u: 1 } }

let lit: Lit = { u: 1 }

let fun: Fun = { u: 1 }

let all: All = {
  us: [{ u: 1 }, {}]
  um: { "a": { u: 1 } }
  ud: { one: { u: 1 } }
  uo: { u: 1 }
  c: some { u: 1 }
}

let uses: table Use = {
  a { u: 1 }
}

let js: Use = load("js.json")
`

func undoRefsFS() mapFS {
	fsys := srcFS(undoRefsSrc)()
	fsys["law/d/js.json"] = file("{ \"u\": 1 }\n")
	return fsys
}

// API.md E6, E22: a request of several operations, one writing what a default reads through a ref, one a record of such a default
// that holds the value the other gives it: the Undo gives every value back, and so does the Undo of that, in either order.
func TestUndoDefaultThroughRef(t *testing.T) {
	t.Parallel()
	one, x := setAt("subs.one", src("{ f: 1 }")), src("{ x: 1 }")
	remove := func(path string) edit.Operation { return edit.Operation{Kind: edit.OpRemove, Path: path} }
	for _, c := range []struct {
		name string
		by   edit.Operation // what the default reads
		op   edit.Operation
	}{
		{"a field", one, setAt("use", x)},
		{"a field of the entry", setAt("subs.one.f", edit.Int(1)), setAt("use", x)},
		{"another entry", resetAt("subs.two.f"), setAt("to", src("{ q: two, x: 1 }"))},
		{"a list's refs", one, setAt("sum", x)},
		{"a map's keys", one, setAt("keys", x)},
		{"a dependent map's keys", one, setAt("own", x)},
		{"an optional", one, setAt("opt", x)},
		{"a default of a record inside", one, setAt("hold", x)},
		{"a record inside", one, setAt("inner", x)},
		{"a record inside, reset", one, resetAt("inner.v")},
		{"a literal's field", one, setAt("lit", x)},
		{"a type function's record", one, setAt("fun.u", edit.Int(5))},
		{"a list's item removed", one, remove("all.us[0]")},
		{"a list's item set", one, setAt("all.us[0]", x)},
		{"a map's value", one, setAt(`all.um["a"]`, x)},
		{"a dependent map's value", one, remove("all.ud[one]")},
		{"an optional's value", one, setAt("all.uo", edit.None{})},
		{"a case", one, setAt("all.c", src("bare"))},
		{"a table entry", one, setAt("uses.a", x)},
		{"a table entry removed", one, remove("uses.a")},
		{"a JSON file", one, setAt("js", x)},
	} {
		for _, ops := range [][]edit.Operation{{c.by, c.op}, {c.op, c.by}} {
			undoIn(t, undoSpec{name: c.name, fsys: undoRefsFS(), view: inNone, ops: ops, views: [][]string{nil}})
		}
	}
}

// NFR-01, API.md E22: only a request of several operations, one of them writing in a record with a default that reads through a
// ref, runs its Undo in memory for it.
func TestUndoThroughRefVerifiedOnlyWhenNeeded(t *testing.T) {
	t.Parallel()
	one, b := setAt("subs.one", src("{ f: 1 }")), setAt("plain.b", edit.Int(1))
	for _, c := range []struct {
		name string
		ops  []edit.Operation
		dry  bool
	}{
		{"one Set of a record with one", ops1(setAt("use", src("{ x: 1 }"))), false},
		{"one Set of the entry", ops1(one), false},
		{"several, none in a record with one", []edit.Operation{one, b}, false},
		{"several, one in a record with one", []edit.Operation{b, setAt("use.x", edit.Int(1))}, true},
	} {
		if dry := undoneInMemory(t, c.name, undoRefsFS(), c.ops); dry != c.dry {
			t.Errorf("%s: Undo run in memory %v, want %v", c.name, dry, c.dry)
		}
	}
}

// undoneInMemory reports ops applied to fsys running their Undo in memory: a state analyzed a second time.
func undoneInMemory(t *testing.T, name string, fsys mapFS, ops []edit.Operation) bool {
	t.Helper()
	s := open(t, fsys, nil, "", "d")
	seen := map[*build.Analysis]int{}
	s.env.Host = func(a *build.Analysis) wire.Host {
		seen[a]++
		return hostOf(a)
	}
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops}); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	dry := false
	for _, n := range seen { //canon:unordered an any-of test
		dry = dry || n > 1
	}
	return dry
}
