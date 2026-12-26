package eval_test

import (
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

// lostFindings is what a build of let, whose fields are of type typ, under the layer's lines reports, and rs as built.
func lostFindings(t *testing.T, typ, let, lines string) (string, string) {
	t.Helper()
	src := strings.ReplaceAll(lostSrc, "TYPE", typ) + let + "\n"
	a := &txtar.Archive{Files: []txtar.File{
		{Name: "a/a.canon", Data: []byte(src)},
		{Name: "a/dev.canon", Data: []byte("package a\nlayer dev\n\namend rs {\n" + lines + "}\n")},
		{Name: "m.json", Data: []byte("{\"m\": 3}\n")},
		{Name: "l.json", Data: []byte("[{\"m\": 3}]\n")},
	}}
	p := fromArchive(t, a)
	bag := diag.NewBag(p.fs, "a")
	b := runBuildWith(t, p, eval.Options{Layers: []string{"dev"}}, loaderOf(t, p, a, bag))
	if n := len(bag.Findings()); n != 0 {
		t.Errorf("%s: the loads reported %+v", lines, bag.Findings())
	}
	return b.findings(t), b.dump()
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
		{"after a line that applies", "Ap(q, z) = {}", "Pl = {}", "[R] = [{}]", "  [0].f: { m: 3 }\n  [1].f: { m: 3 }\n"},
	} {
		got, dump := lostFindings(t, c.applied, c.let, c.lines)
		want, _ := lostFindings(t, c.plain, c.let, c.lines)
		if got != want || strings.Count(got, string(diag.E1905.Def().Code)) != 1 || !strings.Contains(dump, "a.rs poisoned") {
			t.Errorf("EVALUATION.md §9.3, %s: reports\n%s\nwant, as a plain record,\n%s\nand rs poisoned: %s", c.name, got, want, dump)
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
