package eval_test

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
)

// lostSrc declares records whose argument their field's instance gives, and their plain twins, which take none.
const lostSrc = `/// A.
package a

/// Kd.
enum Kd { x, y }

/// Ap.
record Ap(q: Kd, w: Bool) {
  /// M.
  m: Int = 0
  /// K.
  k: Kd = q
  /// S.
  s: Bool = w and q == x
}

/// No.
record No(q: Kd, w: Bool) {
  /// M.
  m: Int = 0
  /// Sub.
  sub: Ap(q, w) = {}
}

/// Pl.
record Pl {
  /// M.
  m: Int = 0
  /// Sub.
  sub: Int = 1
}

/// Ho gives its inner the arguments, He takes none.
record Ho {
  /// Q.
  q: Kd = y
  /// Z.
  z: Bool = true
  /// Inner.
  inner: Ap(q, z) = {}
  /// More.
  more: {String: Ap(q, z)} = {}
  /// Fns.
  fns: {String: Fn(q, z)} = {}
}

/// He.
record He {
  /// Q.
  q: Kd = y
  /// Z.
  z: Bool = true
  /// Inner.
  inner: Pl = {}
  /// More.
  more: {String: Pl} = {}
  /// Fns.
  fns: {String: Pl} = {}
}

/// Fn.
type Fn(k: Kd, w: Bool) = match k {
  x => Ap(k, w)
  y => Ap(k, w)
}

/// R.
record R {
  /// T.
  t: String = "t"
  /// Q.
  q: Kd = y
  /// Z.
  z: Bool = true
  /// F.
  f: TYPE
}

/// Va.
variant Va {
  /// With.
  with {
    /// Q.
    q: Kd = y
    /// Z.
    z: Bool = true
    /// F.
    f: TYPE
  }
  /// Without.
  without {}
}

/// O.
record O {
  /// T.
  t: String = "t"
  /// O.
  o: R?
}

/// Rs.
let rs: `

// lostFindings is what a build of let, whose fields are of type typ, under the layer's lines reports, and rs as built; its loads
// report nothing.
func lostFindings(t *testing.T, typ, let, lines string) (string, string) {
	t.Helper()
	found, dump, loads := lostBuild(t, typ, let, lines)
	if loads != "" {
		t.Errorf("%s: the loads reported %s", lines, loads)
	}
	return found, dump
}

// lostBuild is lostFindings' build, with what its loads report, a finding a line.
func lostBuild(t *testing.T, typ, let, lines string) (found, dump, loads string) {
	t.Helper()
	src := strings.ReplaceAll(lostSrc, "TYPE", typ) + let + "\n"
	a := &txtar.Archive{Files: []txtar.File{
		{Name: "a/a.canon", Data: []byte(src)},
		{Name: "a/dev.canon", Data: []byte("package a\nlayer dev\n\namend rs {\n" + lines + "}\n")},
		{Name: "m.json", Data: []byte("{\"m\": 3}\n")},
		{Name: "l.json", Data: []byte("[{\"m\": 3}]\n")},
		{Name: "bad.json", Data: []byte("{\"m\": \"x\"}\n")},
	}}
	p := fromArchive(t, a)
	bag := diag.NewBag(p.fs, "a")
	b := runBuildWith(t, p, eval.Options{Layers: []string{"dev"}}, loaderOf(t, p, a, bag))
	for _, f := range bag.Findings() {
		loads += fmt.Sprintf("%s %s %s\n", f.Code, f.Path, f.Message)
	}
	return b.findings(t), b.dump(), loads
}

// EVALUATION.md 9.3 step 2, TYPES.md 11.1: an amend path that reaches no value is E1905 whatever the type its value would
// have: a record applied to arguments, which no instance gives there, reports what its plain twin does, at the same place.
func TestAmendLostAppliedRecord(t *testing.T) {
	t.Parallel()
	const none = "O = {}"
	for _, c := range []struct{ name, applied, plain, let, lines string }{
		{"an index past the end", "Ap(q, z) = {}", "Pl = {}", "[R] = []", "  [1].f: { m: 3 }\n"},
		{"an index past the end, position", "Ap(q, z) = {}", "Pl = {}", "[R] = [{}]", "  [#1].f: { m: 3 }\n"},
		{"a missing map key", "Ap(q, z) = {}", "Pl = {}", "{String: R} = {}", "  [\"b\"].f: { m: 3 }\n"},
		{"a missing table key", "Ap(q, z) = {}", "Pl = {}", "table R = {}", "  b.f: { m: 3 }\n"},
		{"through none", "Ap(q, z) = {}", "Pl = {}", none, "  o.f: { m: 3 }\n"},
		{"a case without the field", "Ap(q, z) = {}", "Pl = {}", "Va = without {}", "  f: { m: 3 }\n"},
		{"a nested application", "No(q, z) = {}", "Pl = {}", "[R] = []", "  [1].f: { m: 3 }\n"},
		{"a nested application through none", "No(q, z) = {}", "Pl = {}", none, "  o.f: { m: 3 }\n"},
		{"a type function's record", "Fn(q, z) = {}", "Pl = {}", "[R] = []", "  [1].f: { m: 3 }\n"},
		{"a type function's record through none", "Fn(q, z) = {}", "Pl = {}", none, "  o.f: { m: 3 }\n"},
		{"a list of them", "[Ap(q, z)] = []", "[Pl] = []", "[R] = []", "  [1].f: [{ m: 3 }]\n"},
		{"a list's own index", "[Ap(q, z)] = []", "[Pl] = []", "[R] = [{}]", "  [0].f[2]: { m: 3 }\n"},
		{"a map of them", "{String: Ap(q, z)} = {}", "{String: Pl} = {}", "[R] = []", "  [1].f: { \"a\": { m: 3 } }\n"},
		{"a load", "Ap(q, z) = {}", "Pl = {}", "[R] = []", "  [1].f: load(\"m.json\")\n"},
		{"a load through none", "Ap(q, z) = {}", "Pl = {}", none, "  o.f: load(\"m.json\")\n"},
		{"a load of a list", "[Ap(q, z)] = []", "[Pl] = []", "[R] = []", "  [1].f: load(\"l.json\")\n"},
		{"a load of a type function's record", "Fn(q, z) = {}", "Pl = {}", "[R] = []", "  [1].f: load(\"m.json\")\n"},
		{"a load of a type function's record in one", "Ho = {}", "He = {}", "[R] = []", "  [1].f: { fns: { \"a\": load(\"m.json\") } }\n"},
		{"a load where the value gives the arguments", "Ho = {}", "He = {}", "[R] = []", "  [1].f: { inner: load(\"m.json\"), more: { \"a\": load(\"m.json\") } }\n"},
		{"after a line that applies", "Ap(q, z) = {}", "Pl = {}", "[R] = [{}]", "  [0].f: { m: 3 }\n  [1].f: { m: 3 }\n"},
	} {
		got, dump := lostFindings(t, c.applied, c.let, c.lines)
		want, _ := lostFindings(t, c.plain, c.let, c.lines)
		if got != want || strings.Count(got, string(diag.E1905.Def().Code)) != 1 || !strings.Contains(dump, "a.rs poisoned") {
			t.Errorf("EVALUATION.md §9.3, %s: reports\n%s\nwant, as a plain record,\n%s\nand rs poisoned: %s", c.name, got, want, dump)
		}
	}
}

// EVALUATION.md 9.3 step 2, DECISIONS 799: a load in the value of a path that reaches nothing is read where the value itself gives
// the arguments of its type, and its own findings reported, as beside a plain record: what stops it is an argument that is not there.
func TestAmendLostLoadJudged(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, line string
		want       diag.Code
	}{
		{"a value of another type", "  [1].f: { inner: load(\"bad.json\") }\n", diag.E7110.Def().Code},
		{"a missing file", "  [1].f: { inner: load(\"none.json\") }\n", diag.E7004.Def().Code},
		{"a map's value", "  [1].f: { more: { \"a\": load(\"bad.json\") } }\n", diag.E7110.Def().Code},
	} {
		got, _, loads := lostBuild(t, "Ho = {}", "[R] = [{}]", c.line)
		want, _, plain := lostBuild(t, "He = {}", "[R] = [{}]", c.line)
		if got != want || loads != plain || !strings.Contains(got+loads, string(c.want)) {
			t.Errorf("EVALUATION.md §9.3, %s: reports\n%s%s\nwant, as beside a plain record,\n%s%s\nwith %s", c.name, got, loads, want, plain, c.want)
		}
	}
}

// EVALUATION.md 9.3 step 2: the value of a path that reaches nothing is still evaluated, so its own error is the one
// reported, as a plain record's; a path that reaches its place reads the instance's arguments there.
func TestAmendValueStillEvaluated(t *testing.T) {
	t.Parallel()
	const let, lines = "[R] = []", "  [1].f: { m: [1, 2][5] }\n"
	got, _ := lostFindings(t, "Ap(q, z) = {}", let, lines)
	want, _ := lostFindings(t, "Pl = {}", let, lines)
	if got != want || !strings.Contains(got, string(diag.E4002.Def().Code)) {
		t.Errorf("the value's own error: reports\n%s\nwant, as a plain record,\n%s", got, want)
	}
	for _, c := range []struct{ typ, let, line, want string }{
		{"Ap(q, z) = {}", "[R] = [{}]", "  [0].f: { m: 3 }\n", "f: Ap{m: 3, k: y, s: false}"},
		{"{String: Ap(q, z)} = {}", "[R] = [{ q: x }]", "  [0].f[\"n\"]: { m: 3 }\n", "f: {\"n\": Ap{m: 3, k: x, s: true}}"},
		{"Ap(q, z) = {}", "[R] = [{ q: x }]", "  [0].f: load(\"m.json\")\n", "f: Ap{m: 3, k: x, s: true}"},
	} {
		found, dump := lostFindings(t, c.typ, c.let, c.line)
		if !strings.Contains(dump, c.want) {
			t.Errorf("%s: the build gives\n%s%s\nwant %s", c.line, dump, found, c.want)
		}
	}
}
