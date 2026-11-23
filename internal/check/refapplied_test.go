package check_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// refAppliedBase holds collections behind applied records (`sub: Sub(k)`, `mid: Mid(k)`) and type
// functions that are no `match` (`sa: SA(k)`, `pb: PA(k)`, `m: M(k)`), and the shapes a let path may
// not cross: optional fields and lets, lists, keyed lists and maps, dependent fields, ref fields.
const refAppliedBase = `package a

local enum K { x, y }

local record T {
  id: String
}

local record N {
  n: Int
}

local record Bag {
  subs: [T] keyed by id
}

local record Sub(k: K) {
  kind: K = k
  subs: [T] keyed by id
  nums: [N] keyed by n
  tab: table N
  bag: Bag
}

local record Mid(k: K) {
  sub: Sub(k)
}

local record Small(k: K) {
  kind: K = k
  subs: [T] keyed by id
}

local type SA(k: K) = Small(k)

local type PA(k: K) = Bag

local type M(k: K) = [T] keyed by id

local type Picked(k: K) = match k {
  x => Bag
  y => Bag
}

local record E {
  id: String
  subs: [T] keyed by id
}

local let es: [E] keyed by id = [{ id: "e", subs: [{ id: "a" }] }]

local record Holder {
  k: K
  sub: Sub(k)
  mid: Mid(k)
  osub: Sub(k)?
  list: [Sub(k)] = []
  kl: [Sub(k)] keyed by kind = []
  byName: {String: Sub(k)} = {}
  dep: Picked(k)
  r: ref es
  sa: SA(k)
  osa: SA(k)?
  pb: PA(k)
  m: M(k)
  om: M(k)?
}

local let h: Holder = {
  k: x
  sub: {
    subs: [{ id: "a" }, { id: "b" }]
    nums: [{ n: 1 }, { n: 2 }]
    tab: { e { n: 5 } }
    bag: { subs: [{ id: "c" }] }
  }
  mid: { sub: { subs: [{ id: "d" }], nums: [], tab: {}, bag: { subs: [] } } }
  dep: { subs: [] }
  r: e
  sa: { subs: [{ id: "s" }] }
  pb: { subs: [{ id: "p" }] }
  m: [{ id: "q" }]
}

local let nh: Holder? = none
`

// refTarget is the collection the declared type of let name, a `ref`, targets; nil when it is no ref.
func refTarget(t *testing.T, prog *check.Program, files []*syntax.File, name string) *types.Collection {
	t.Helper()
	r, ok := declNamed(t, prog, files, declAt{path: builtFile, name: name, n: 1}).Type().(*types.RefType)
	if !ok {
		return nil
	}
	return r.Target
}

// keysTarget is the collection the inferred type of let name, a `[ref c]` that keys() returns, targets.
func keysTarget(t *testing.T, prog *check.Program, files []*syntax.File, name string) *types.Collection {
	t.Helper()
	l, ok := prog.Info.Types[letValue(t, files[0], name)].(*types.ListType)
	if !ok {
		return nil
	}
	r, ok := l.Elem.(*types.RefType)
	if !ok {
		return nil
	}
	return r.Target
}

// DECISIONS 567 (D-REFAPPLIED), 481, 277, 278; TYPES.md §10.2: a `ref` names a let path through required applied record fields as a key read does: keys()'s collection, with the last field's element and key field.
func TestRefThroughAppliedRecordNamesTheLetPath(t *testing.T) {
	for _, tc := range []struct {
		name, path, key, elem, keyField, keyType string
	}{
		{"one applied step, String key", "h.sub.subs", "a", "T", "id", "String"},
		{"one applied step, Int key", "h.sub.nums", "2", "N", "n", "Int"},
		{"one applied step, table", "h.sub.tab", "e", "N", "", ""},
		{"nested applied steps", "h.mid.sub.subs", "d", "T", "id", "String"},
		{"an applied step then a plain one", "h.sub.bag.subs", "c", "T", "id", "String"},
		{"a type function standing for an applied record (§11.4)", "h.sa.subs", "s", "T", "id", "String"},
		{"a type function standing for a plain record (§11.4)", "h.pb.subs", "p", "T", "id", "String"},
		{"a type function standing for a keyed list, last (§11.4)", "h.m", "q", "T", "id", "String"},
	} {
		src := refAppliedBase + "\nlocal let probe: ref " + tc.path + " = " + tc.key +
			"\n\nlocal let ks = " + tc.path + ".keys()\n\nlocal let written: [ref " + tc.path + "] = ks\n"
		prog, files, out := checkSet(t, [][2]string{{builtFile, src}})
		if !strings.HasPrefix(out, noFindings) {
			t.Errorf("%s: findings:\n%s", tc.name, out)
			continue
		}
		got := refTarget(t, prog, files, "probe")
		if got == nil || got.Kind != types.CollLet || got.String() != "a."+tc.path {
			t.Errorf("%s: ref %s targets %v, want the let path a.%s", tc.name, tc.path, got, tc.path)
			continue
		}
		if keys := keysTarget(t, prog, files, "ks"); keys != got {
			t.Errorf("%s: %s.keys() targets %v, not the collection ref %s names", tc.name, tc.path, keys, tc.path)
		}
		if got.Elem.String() != "a."+tc.elem {
			t.Errorf("%s: element %v, want a.%s", tc.name, got.Elem, tc.elem)
		}
		switch {
		case tc.keyField == "" && got.KeyedBy != nil:
			t.Errorf("%s: a table keyed by field %s", tc.name, got.KeyedBy.Name)
		case tc.keyField != "" && (got.KeyedBy == nil || got.KeyedBy.Name != tc.keyField || got.KeyedBy.Type.String() != tc.keyType):
			t.Errorf("%s: keyed by %+v, want %s: %s", tc.name, got.KeyedBy, tc.keyField, tc.keyType)
		}
	}
}

// DECISIONS 567 (D-REFAPPLIED), 481; TYPES.md §9.4, §10.2, §11.4: through an applied record or a type function's expansion, an optional step, an element, a dependent or ref field, an optional let or a non-collection stays E3504; an unknown field is E3003.
func TestRefThroughAppliedRecordStillRefused(t *testing.T) {
	notColl, unknownField := diag.E3504.Def().Code, diag.E3003.Def().Code
	for _, tc := range []struct {
		name, path string
		code       diag.Code
	}{
		{"an optional applied field", "h.osub.subs", notColl},
		{"a list of applied records", "h.list.subs", notColl},
		{"a keyed-list element", "h.kl.x.subs", notColl},
		{"a map value", "h.byName.a.subs", notColl},
		{"a dependent field (§11.4)", "h.dep.subs", notColl},
		{"a ref field (481)", "h.r.subs", notColl},
		{"an optional let", "nh.sub.subs", notColl},
		{"the applied record itself", "h.sub", notColl},
		{"a scalar field of it", "h.sub.kind", notColl},
		{"an unknown field of it", "h.sub.nope", unknownField},
		{"an optional type function's record (§11.4)", "h.osa.subs", notColl},
		{"an optional type function's keyed list (§11.4)", "h.om", notColl},
		{"a type function's record itself (§11.4)", "h.sa", notColl},
		{"an element of a type function's keyed list (§11.4)", "h.m.q.id", notColl},
	} {
		src := refAppliedBase + "\nlocal fn f(r: ref " + tc.path + ") -> Bool {\n  return true\n}\n"
		_, _, out := checkSet(t, [][2]string{{builtFile, src}})
		if codes := renderedErrorCodes(out); !slices.Equal(codes, []diag.Code{tc.code}) {
			t.Errorf("%s: ref %s gives %v, want [%s]:\n%s", tc.name, tc.path, codes, tc.code, out)
		}
	}
}

// DECISIONS 567 (D-REFAPPLIED); TYPES.md §3.5, §10.2: an unknown field through an applied record names the applied type, in a ref as in an expression.
func TestUnknownFieldThroughAppliedRecordNamesIt(t *testing.T) {
	message := func(src string) string {
		_, _, out := checkSet(t, [][2]string{{builtFile, refAppliedBase + src}})
		_, after, _ := strings.Cut(out, "\n")
		line, _, _ := strings.Cut(after, "\n")
		return line
	}
	inRef := message("\nlocal fn f(r: ref h.sub.nope) -> Bool {\n  return true\n}\n")
	inExpr := message("\nlocal fn f() -> Bool {\n  return h.sub.nope\n}\n")
	if !strings.Contains(inRef, "a.Sub(k)") || inRef != inExpr {
		t.Errorf("ref h.sub.nope says %q, h.sub.nope says %q: want the same, naming a.Sub(k)", inRef, inExpr)
	}
}

// refAppliedBuilt is a public holder whose applied field and type-function field hold keyed lists,
// and keys() of one written in a public let (DECISIONS 305); each case appends a let reading them.
const refAppliedBuilt = `package a

/// A kind.
enum K { x, y }

/// A thing.
record T {
  /// Its key.
  id: String
}

/// A bag.
record Bag {
  /// Its things.
  subs: [T] keyed by id
}

/// A sub, applied.
record Sub(k: K) {
  /// Its kind.
  kind: K = k
  /// Its things.
  subs: [T] keyed by id
  /// Another bag.
  bag: Bag
}

/// Things, keyed, for a kind.
type M(k: K) = [T] keyed by id

/// A holder.
record Holder {
  /// The kind.
  k: K
  /// The sub.
  sub: Sub(k)
  /// More things.
  m: M(k)
}

/// The holder.
let h: Holder = { k: x, sub: { subs: [{ id: "a" }, { id: "b" }], bag: { subs: [{ id: "c" }] } }, m: [{ id: "q" }] }

/// Every key.
let ks: [ref h.sub.subs] = h.sub.subs.keys()

/// The case's let.
`

// DECISIONS 567 (D-REFAPPLIED), 305; TYPES.md §10.2, §10.3, §11.4, §11.5: a ref or a dependent map's domain through an applied field or a type function's expansion resolves against that instance's collection: a missing key is E3501, another collection's entry E3503.
func TestRefThroughAppliedRecordOnBuild(t *testing.T) {
	missing := []diag.Code{diag.E3501.Def().Code}
	for _, tc := range []struct {
		name, decl string
		want       []diag.Code
	}{
		{"a key it holds", "let probe: ref h.sub.subs = b", nil},
		{"its own entry", "let probe: ref h.sub.subs = h.sub.subs.a", nil},
		{"a key of keys()", "let probe: ref h.sub.subs = ks[1]", nil},
		{"a missing key", "let probe: ref h.sub.subs = zz", missing},
		{"another collection's entry", "let probe: ref h.sub.subs = h.sub.bag.subs.c", []diag.Code{diag.E3503.Def().Code}},
		{"a domain's keys it holds", "let weights: {t in h.sub.subs: Int} = { a: 1, b: 2 }", nil},
		{"a domain's missing key", "let weights: {t in h.sub.subs: Int} = { a: 1, zz: 2 }", missing},
		{"a type function's keyed list, keys() written", "let mk: [ref h.m] = h.m.keys()", nil},
		{"a type function's keyed list, a key it holds", "let probe: ref h.m = q", nil},
		{"a type function's keyed list, a missing key", "let probe: ref h.m = zz", missing},
	} {
		res := buildOne(t, refAppliedBuilt+tc.decl+"\n")
		if got := errorCodes(res.List); !slices.Equal(got, tc.want) {
			t.Errorf("%s: a build reports %v, want %v", tc.name, got, tc.want)
		}
	}
}

// DECISIONS 567 (D-REFAPPLIED); TYPES.md §3.5, §10.2: an unknown field in a ref path through a plain alias names the step's static view, the alias `HB`, as an expression read does.
func TestUnknownFieldThroughPlainAliasNamesTheAlias(t *testing.T) {
	const decls = "package a\n\nlocal record T {\n  id: String\n}\n\nlocal record Bag {\n  subs: [T] keyed by id\n}\n\nlocal type HB = Bag\n\nlocal let x: HB = { subs: [] }\n"
	for _, tc := range []struct{ name, use string }{
		{"in a ref", "local fn f(r: ref x.nope) -> Bool {\n  return true\n}\n"},
		{"in an expression", "local fn f() -> Bool {\n  return x.nope\n}\n"},
	} {
		_, _, out := checkSet(t, [][2]string{{builtFile, decls + "\n" + tc.use}})
		if codes := renderedErrorCodes(out); !slices.Equal(codes, []diag.Code{diag.E3003.Def().Code}) || !strings.Contains(out, "a.HB") {
			t.Errorf("%s: gives %v, want %s naming a.HB:\n%s", tc.name, codes, diag.E3003.Def().Code, out)
		}
	}
}
