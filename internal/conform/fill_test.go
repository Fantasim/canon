package conform_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// wrapped is the reference evaluator with each outcome passed through edit, and the modes asked.
type wrapped struct {
	*reference
	edit  func(c conform.Call, o conform.Outcome) conform.Outcome
	modes []conform.Mode
}

func (e *wrapped) Evaluate(ctx context.Context, c conform.Call, m conform.Mode) conform.Outcome {
	e.modes = append(e.modes, m)
	o := e.reference.Evaluate(ctx, c, m)
	if e.edit != nil {
		o = e.edit(c, o)
	}
	return o
}

// argIs reports a call whose only argument is the integer n.
func argIs(c conform.Call, n int64) bool {
	v, ok := c.Args[0].(*value.Int)
	return ok && len(c.Args) == 1 && v.V == n
}

// CONFORMANCE.md §6.5: a 1 000 000-step cap per vector; a cut one (arg 1, vector 7) is E9009, the fn gets none.
func TestStepCap(t *testing.T) {
	w, ref := pipeline(t)
	_, healObj := w.fn(t, "pipeline", "Potion", "healFor")
	e := &wrapped{reference: ref, edit: func(c conform.Call, o conform.Outcome) conform.Outcome {
		if c.Fn == healObj && argIs(c, 1) {
			return conform.Outcome{Exceeded: conform.StepLimit}
		}
		return o
	}}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags); err != nil {
		t.Fatal(err)
	}
	for _, m := range e.modes {
		if m.Steps != 1_000_000 {
			t.Fatalf("a vector ran with a cap of %d steps", m.Steps)
		}
	}
	heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
	damage, _ := w.fn(t, "pipeline", "Potion", "damageAt")
	out := w.findings(t)
	if heal.Vectors != nil || len(damage.Vectors) != 13 || strings.Count(out, "error[") != 1 ||
		!strings.Contains(out, "["+string(diag.E9009.Def().Code)+"]") || !strings.Contains(out, "vector 7 of Potion.healFor") {
		t.Errorf("healFor %d vectors, damageAt %d, findings:\n%s", len(heal.Vectors), len(damage.Vectors), out)
	}
}

// CONFORMANCE.md §4: TS expectations only for a package with a ts emit, whose test file alone reads them.
func TestTSModeOnlyForTS(t *testing.T) {
	w, ref := pipelineOf(t, strings.Replace(potion, `emit ts { out: "@features/pipeline/potion.ts" }`, "", 1))
	heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
	e := &wrapped{reference: ref}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags); err != nil {
		t.Fatal(err)
	}
	for _, m := range e.modes {
		if m.TS {
			t.Fatal("TS mode asked without a ts emit")
		}
	}
	if len(heal.Vectors) != 11 || heal.Vectors[3].TSCode != "" || heal.Vectors[3].TSWant != nil {
		t.Errorf("healFor without TS: %s", text(heal.Vectors))
	}
}

// CONFORMANCE.md §6.4: the test vectors in call order, then each distinct receiver's, first seen first.
func TestReceiversInOrder(t *testing.T) {
	src := strings.Replace(potion, `let q: Potion = { name: "large", heal: 500 }`, `let q: Potion = { name: "large", heal: 20 }`, 1)
	w := newWorld(t, "pipeline/potion.canon", src)
	heal, obj := w.fn(t, "pipeline", "Potion", "healFor")
	heal.Reads = []*ir.Read{{Name: "heal", Path: []string{"heal"}}}
	p, q := w.value(t, "pipeline", "p"), w.value(t, "pipeline", "q")
	ref := &reference{w: w, calls: []conform.Call{
		{Fn: obj, Recv: p, Args: []value.Value{integer(200)}},
		{Fn: obj, Recv: q, Args: []value.Value{integer(5)}},
		{Fn: obj, Recv: p, Args: []value.Value{integer(200)}},
	}}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
		t.Fatal(err)
	}
	var heals []int64
	for _, v := range heal.Vectors {
		heals = append(heals, intOf(v.Recv[0]))
	}
	want := []int64{500, 20}
	for range 9 {
		want = append(want, 500)
	}
	for range 9 {
		want = append(want, 20)
	}
	if !slices.Equal(heals, want) {
		t.Fatalf("receivers %v, want %v", heals, want)
	}
	if intOf(heal.Vectors[1].Args[0]) != 5 || intOf(heal.Vectors[1].Want) != 5 || intOf(heal.Vectors[19].Want) != 20 {
		t.Errorf("vectors:%s", text(heal.Vectors))
	}
}

// CONFORMANCE.md §6.2: a package fn needs no test; its type and refinement give its candidates. Its range is open, so it is translated (SPEC §9.4: a bounded one is a lookup, DECISIONS 530 (D-INTLOOKUP)).
func TestPackageFn(t *testing.T) {
	w := newWorld(t, "a/a.canon", "/// A.\npackage a\n\n/// Half.\nexport fn half(n: Int(0..)) -> Int { return n / 2 }\n\nemit cpp { out: \"@features/a\" }\n")
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, &reference{w: w}, w.bags); err != nil {
		t.Fatal(err)
	}
	half, _ := w.fn(t, "a", "", "half")
	want := []row{
		{0, intMin, 0, 0, codeRange, ""}, {0, -1, 0, 0, codeRange, ""}, {0, 0, 0, 0, "", ""}, {0, 1, 0, 0, "", ""},
		{0, intMax, intMax / 2, 0, "", ""},
	}
	if len(half.Vectors) != len(want) {
		t.Fatalf("half: %s", text(half.Vectors))
	}
	for i, r := range want {
		v := half.Vectors[i]
		if len(v.Recv) != 0 || intOf(v.Args[0]) != r.arg || v.Code != r.code || r.code == "" && intOf(v.Want) != r.want {
			t.Errorf("half vector %d:%s", i+1, text(half.Vectors[i:i+1]))
		}
	}
}

// CONFORMANCE.md §7.1 (meta/decisions/log-2026-09-24.md): a json-only or view-only package gets no vector, E9008 or E9009.
func TestNoCodeEmit(t *testing.T) {
	cases := []struct {
		name, emit string
		target     ir.Target
	}{
		{"view only", `emit view { out: "@features/pipeline/potion.view.json" }`, ir.TargetView},
		{"json only", `emit json { out: "@features/pipeline/potion.json", values: [] }`, ir.TargetJSON},
	}
	for _, c := range cases {
		src := strings.Replace(strings.Replace(potion, `emit cpp { out: "@features/pipeline" }`, "", 1),
			`emit ts { out: "@features/pipeline/potion.ts" }`, c.emit, 1)
		w := newWorld(t, "pipeline/potion.canon", src)
		if len(w.pkgs) != 1 || len(w.pkgs[0].Emits) != 1 || w.pkgs[0].Emits[0].Target != c.target {
			t.Fatalf("%s: the package has another emit: %d packages", c.name, len(w.pkgs))
		}
		e := &wrapped{reference: &reference{w: w}}
		if err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags); err != nil {
			t.Fatal(err)
		}
		heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
		if out := w.findings(t); strings.Contains(out, "["+string(diag.E9008.Def().Code)+"]") || len(e.modes) != 0 || heal.Vectors != nil {
			t.Errorf("%s: %d evaluations, %d vectors, findings:\n%s", c.name, len(e.modes), len(heal.Vectors), out)
		}
	}
}

// boostedWorld is the potion world with a precomputed potency, written as body, and a translated
// boosted that reads it: potency() + bonus. It emits go, not cpp: gen/cpp reads no method of self (E8019 SelfReadNotAPath).
func boostedWorld(t *testing.T, body string) (*world, *reference) {
	t.Helper()
	src := strings.Replace(potion, `emit cpp { out: "@features/pipeline" }`, `emit go { out: "@features/pipeline" }`, 1)
	src = strings.Replace(src, "  /// The damage", "  /// A heal-derived potency.\n  export fn potency(self) -> Int { return "+body+" }\n\n  /// Potency plus a bonus.\n  export fn boosted(self, bonus: Int(0..=10)) -> Int { return potency() + bonus }\n\n  /// The damage", 1)
	w, ref := pipelineOf(t, src)
	boosted, _ := w.fn(t, "pipeline", "Potion", "boosted")
	if potency, _ := w.fn(t, "pipeline", "Potion", "potency"); potency.Kind != ir.FnPrecomputed || boosted.Kind != ir.FnTranslated {
		t.Fatalf("potency is kind %d, boosted %d", potency.Kind, boosted.Kind)
	}
	boosted.Reads = []*ir.Read{{Name: "potency", Path: []string{"potency"}}}
	return w, ref
}

// CONFORMANCE.md §2.2 (meta/decisions/log-2026-09-24.md): a precomputed method of self is read like a field.
func TestPrecomputedSelfMethod(t *testing.T) {
	w, ref := boostedWorld(t, "heal * 2")
	boosted, obj := w.fn(t, "pipeline", "Potion", "boosted")
	ref.calls = append(ref.calls, conform.Call{Fn: obj, Recv: w.value(t, "pipeline", "p"), Args: []value.Value{integer(3)}})
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
		t.Fatal(err)
	}
	checkBoosted(t, boosted, 1000)
}

// checkBoosted checks that boosted has vectors, each on the receiver whose potency is potency.
func checkBoosted(t *testing.T, boosted *ir.ExportFn, potency int64) {
	t.Helper()
	if len(boosted.Vectors) == 0 {
		t.Fatal("boosted has no vectors")
	}
	for i, v := range boosted.Vectors {
		arg := intOf(v.Args[0])
		if len(v.Recv) != 1 || intOf(v.Recv[0]) != potency || v.Code == "" && intOf(v.Want) != potency+arg {
			t.Errorf("boosted vector %d:%s", i+1, text(boosted.Vectors[i:i+1]))
		}
	}
}

// meta/decisions/log-2026-09-24.md, conform N1: a test call whose receiver fails the precomputed method (E4102) gives no vector, no finding, no error, and still counts against E9008.
func TestFailedSelfMethodSkipsCall(t *testing.T) {
	cases := []struct {
		name     string
		withGood bool
	}{
		{"beside a good call", true},
		{"the only call", false},
	}
	for _, c := range cases {
		w, ref := boostedWorld(t, "100_000 / heal")
		boosted, obj := w.fn(t, "pipeline", "Potion", "boosted")
		p := w.value(t, "pipeline", "p").(*value.Record)
		broken := &value.Record{T: p.T, Fields: slices.Clone(p.Fields)}
		broken.Fields[1] = integer(0)
		ref.calls = append(ref.calls, conform.Call{Fn: obj, Recv: broken, Args: []value.Value{integer(4)}})
		if c.withGood {
			ref.calls = append(ref.calls, conform.Call{Fn: obj, Recv: p, Args: []value.Value{integer(3)}})
		}
		if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if out := w.findings(t); strings.Contains(out, "error[") {
			t.Errorf("%s: findings:\n%s", c.name, out)
		}
		if !c.withGood {
			if boosted.Vectors != nil {
				t.Errorf("%s: vectors:%s", c.name, text(boosted.Vectors))
			}
			continue
		}
		checkBoosted(t, boosted, 200)
		if intOf(boosted.Vectors[0].Args[0]) != 3 {
			t.Errorf("%s: the first test vector is not the good call:%s", c.name, text(boosted.Vectors))
		}
	}
}

// cancelOn is the reference evaluator that cancels the run during its n-th evaluation, which
// stops with the outcome stop, as an evaluation the context ends does.
type cancelOn struct {
	*reference
	cancel context.CancelFunc
	n      int
	stop   conform.Outcome
}

func (e *cancelOn) Evaluate(ctx context.Context, c conform.Call, m conform.Mode) conform.Outcome {
	if e.n--; e.n == 0 {
		e.cancel()
		return e.stop
	}
	return e.reference.Evaluate(ctx, c, m)
}

// An evaluation the context ends is the context's error, never ErrNoOutcome nor an E9009.
func TestCanceledDuringEvaluation(t *testing.T) {
	for _, stop := range []conform.Outcome{{}, {Exceeded: conform.StepLimit}, {Exceeded: conform.DepthLimit}} {
		w, ref := pipeline(t)
		ctx, cancel := context.WithCancel(context.Background())
		err := conform.Fill(ctx, w.prog, w.pkgs, &cancelOn{reference: ref, cancel: cancel, n: 2, stop: stop}, w.bags)
		cancel()
		if out := w.findings(t); !errors.Is(err, context.Canceled) || strings.Contains(out, "error[") {
			t.Errorf("stopped by %d: %v, findings:\n%s", stop.Exceeded, err, out)
		}
	}
}

// Fill's Go errors: a package without a bag, the internal errors of DECISIONS 204, an IR fn with
// no declaration, a canceled context.
func TestFillErrors(t *testing.T) {
	cases := []struct {
		name string
		want error
		run  func(t *testing.T, w *world, ref *reference) error
	}{
		{"no bag", conform.ErrNoBag, func(_ *testing.T, w *world, ref *reference) error {
			return conform.Fill(context.Background(), w.prog, w.pkgs, ref, check.Bags{})
		}},
		// DECISIONS 204: a vector stopped by a poisoned read cannot happen in a build that emits.
		{"no outcome", conform.ErrNoOutcome, func(_ *testing.T, w *world, ref *reference) error {
			e := &wrapped{reference: ref, edit: func(conform.Call, conform.Outcome) conform.Outcome { return conform.Outcome{} }}
			return conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags)
		}},
		{"no declaration", conform.ErrNoDecl, func(_ *testing.T, w *world, ref *reference) error {
			w.pkgs[0].Fns = append(w.pkgs[0].Fns, &ir.ExportFn{Name: "ghost", Kind: ir.FnTranslated})
			return conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags)
		}},
		// DECISIONS 204: ir refuses at stage E a read with no candidate rule, here a translated method of self.
		{"IR invariant: a read with no candidate rule", conform.ErrUnsupported, func(t *testing.T, w *world, ref *reference) error {
			heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
			heal.Reads = []*ir.Read{{Name: "damageAt", Path: []string{"damageAt"}}}
			return conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags)
		}},
		{"canceled", context.Canceled, func(_ *testing.T, w *world, ref *reference) error {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return conform.Fill(ctx, w.prog, w.pkgs, ref, w.bags)
		}},
	}
	for _, c := range cases {
		w, ref := pipeline(t)
		if err := c.run(t, w, ref); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// refusedSrc is a translated-kind fn the translator refuses before and after v0.4 (a `while` over its parameter), and a method of it that no test calls.
const refusedSrc = `/// Refused.
package refused

/// Sums below n.
export fn below(n: Int) -> Int {
  var i = 0
  while i < n {
    i += 1
  }
  return i
}

/// A record.
record Box {
  /// Its size.
  size: Int

  /// Counts up to n.
  export fn upTo(self, n: Int) -> Int {
    var i = 0
    while i < n {
      i += 1
    }
    return i
  }
}

emit cpp { out: "@features/refused" }
`

// CONFORMANCE.md §6.5 (DECISIONS 523 (D-CTLREC)): a fn the translator refuses (Body none) gets no vector: it is never evaluated (the edit hook would force StepLimit) and adds no E9009.
func TestRefusedFnsHaveNoVectors(t *testing.T) {
	w := newWorld(t, "refused/refused.canon", refusedSrc)
	fn, obj := w.fn(t, "refused", "", "below")
	if fn.Body != nil {
		t.Fatal("the translator admitted below: the test needs a refused fn")
	}
	e := &wrapped{reference: &reference{w: w}, edit: func(c conform.Call, o conform.Outcome) conform.Outcome {
		if c.Fn == obj {
			return conform.Outcome{Exceeded: conform.StepLimit}
		}
		return o
	}}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags); err != nil {
		t.Fatal(err)
	}
	out, e9001 := w.findings(t), "["+string(diag.E9001.Def().Code)+"]"
	if fn.Vectors != nil || len(e.modes) != 0 || strings.Count(out, "error[") != strings.Count(out, e9001) || !strings.Contains(out, e9001) {
		t.Errorf("%d vectors, %d evaluations, findings:\n%s", len(fn.Vectors), len(e.modes), out)
	}
}

// reachSrc has callers of refused fns: twiceEven of a recursive cycle, once of a fn whose loop passes the work cap, Box.even (no test calls it) of the cycle; plain refuses nothing.
const reachSrc = `/// Reach.
package reach

/// Whether n is even.
export fn isEven(n: Int) -> Bool { return if n == 0 { true } else { isOdd(n - 1) } }

/// Whether n is odd.
export fn isOdd(n: Int) -> Bool { return if n == 0 { false } else { isEven(n - 1) } }

/// Whether twice n is even.
export fn twiceEven(n: Int) -> Bool { return isEven(n * 2) }

/// Sums below n.
export fn below(n: Int) -> Int {
  var t = 0
  for i in 0..n {
    t += i
  }
  return t
}

/// Calls below once.
export fn once(n: Int) -> Int { return below(n) + 1 }

/// Plus one.
export fn plain(n: Int) -> Int { return n + 1 }

/// A box.
record Box {
  /// Its size.
  size: Int

  /// Whether its size plus n is even.
  export fn even(self, n: Int) -> Bool { return isEven(size + n) }
}

emit cpp { out: "@features/reach" }
`

// CONFORMANCE.md §6.5 (DECISIONS 523 (D-CTLREC), 579, 571): a fn that reaches a refused translated fn, directly or through translated calls, gets no vector and no E9008; it is never evaluated (the edit hook would force StepLimit), so no E9009.
func TestCallersOfRefusedHaveNoVectors(t *testing.T) {
	w := newWorld(t, "reach/reach.canon", reachSrc)
	twice, twiceObj := w.fn(t, "reach", "", "twiceEven")
	once, onceObj := w.fn(t, "reach", "", "once")
	even, evenObj := w.fn(t, "reach", "Box", "even")
	plain, _ := w.fn(t, "reach", "", "plain")
	if twice.Body == nil || once.Body == nil || even.Body == nil {
		t.Fatal("the translator refused a caller: the test needs translated callers of refused fns")
	}
	e := &wrapped{reference: &reference{w: w}, edit: func(c conform.Call, o conform.Outcome) conform.Outcome {
		if c.Fn == twiceObj || c.Fn == onceObj || c.Fn == evenObj {
			return conform.Outcome{Exceeded: conform.StepLimit}
		}
		return o
	}}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags); err != nil {
		t.Fatal(err)
	}
	out := w.findings(t)
	if twice.Vectors != nil || once.Vectors != nil || even.Vectors != nil || plain.Vectors == nil ||
		strings.Contains(out, "["+string(diag.E9009.Def().Code)+"]") || strings.Contains(out, "["+string(diag.E9008.Def().Code)+"]") {
		t.Errorf("vectors twiceEven %d, once %d, Box.even %d, plain %d; findings:\n%s", len(twice.Vectors), len(once.Vectors), len(even.Vectors), len(plain.Vectors), out)
	}
}

// DOCTRINE §5: two runs give the same vectors in the same order.
func TestDeterministic(t *testing.T) {
	var runs []string
	for range 2 {
		w, ref := pipeline(t)
		if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
			t.Fatal(err)
		}
		heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
		damage, _ := w.fn(t, "pipeline", "Potion", "damageAt")
		runs = append(runs, text(heal.Vectors)+text(damage.Vectors))
	}
	if runs[0] != runs[1] {
		t.Errorf("two runs differ:%s\n---%s", runs[0], runs[1])
	}
}

// brokenTest is the name of brokenSrc's test.
const brokenTest = "calls healFor"

// brokenSrc is a potion whose translated healFor only the test named calls, with its body.
const brokenSrc = `/// P.
package pipeline

/// A healing potion.
record Potion {
  /// Hit points restored.
  heal: Int

  /// What a player missing missingHp gets back.
  export fn healFor(self, missingHp: Int) -> Int { return min(heal, max(missingHp, 0)) }
}

/// A level that does not check.
let level: Int = "high"

test "calls healFor" {
  let p: Potion = { heal: 500 }
  BODY
}

emit cpp { out: "@features/pipeline" }
`

// meta/decisions/log-2026-09-24.md, CONFORMANCE.md §6.1 (E9008 stopped): broken tests silence E9008; one stopped while running names it.
func TestBrokenTestNoE9008(t *testing.T) {
	e9008 := "[" + string(diag.E9008.Def().Code) + "]"
	stopped := diag.E9008.AtStopped(source.Span{}, "Potion.healFor", quoted(brokenTest), "pipeline")
	for _, c := range []struct {
		name, body string
		want       bool // E9008 reported, `stopped`
	}{
		{"its own error", "expect p.healFor(nowhere) == 0", false},
		{"names a broken let", "expect p.healFor(level) == 0", false},
		{"stops at run time", "let z = 1 / (p.heal - 500)\n  expect p.healFor(z) == 0", true},
	} {
		w := newWorld(t, "pipeline/potion.canon", strings.Replace(brokenSrc, "BODY", c.body, 1))
		if err := conform.Fill(context.Background(), w.prog, w.pkgs, running{&reference{w: w}}, w.bags); err != nil {
			t.Fatal(err)
		}
		out := w.findings(t)
		if strings.Contains(out, e9008) != c.want {
			t.Errorf("%s: %s reported %t, want %t:\n%s", c.name, e9008, !c.want, c.want, out)
		}
		if got := receiverE9008(w); c.want && (len(got) != 1 || got[0] != message(w, stopped)) {
			t.Errorf("%s: %q, want the stopped variant", c.name, got)
		}
	}
}

// quoted is a String value's text, as a test's name is printed.
type quoted string

func (q quoted) CanonText() string { return types.QuoteString(string(q)) }

// meta/decisions/log-2026-09-24.md, build wiring review: a vector with no outcome is skipped once an error is reported, else ErrNoOutcome.
func TestPoisonedVector(t *testing.T) {
	w, ref := pipeline(t)
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, ref, w.bags); err != nil {
		t.Fatal(err)
	}
	heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
	all := len(heal.Vectors)
	for _, reported := range []bool{false, true} {
		w, ref := pipeline(t)
		_, healObj := w.fn(t, "pipeline", "Potion", "healFor")
		if reported {
			diag.E9008.AtReceiver(source.Span{}, "Potion", "other", "pipeline").Report(w.bags["pipeline"])
		}
		e := &wrapped{reference: ref, edit: func(c conform.Call, o conform.Outcome) conform.Outcome {
			if c.Fn == healObj && argIs(c, 1) {
				return conform.Outcome{} // it read a poisoned value
			}
			return o
		}}
		err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags)
		heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
		switch {
		case !reported && !errors.Is(err, conform.ErrNoOutcome):
			t.Errorf("no error reported: %v, want ErrNoOutcome", err)
		case reported && (err != nil || len(heal.Vectors) != all-1):
			t.Errorf("an error reported: %v, %d vectors, want %d", err, len(heal.Vectors), all-1)
		}
	}
}

// CONFORMANCE.md §6.1, §6.5 and DECISIONS 571: a refused method that no test calls reports its E9001 and no E9008, which would be a cascade.
func TestRefusedMethodNoE9008(t *testing.T) {
	w := newWorld(t, "refused/refused.canon", refusedSrc)
	m, _ := w.fn(t, "refused", "Box", "upTo")
	if m.Body != nil {
		t.Fatal("the translator admitted upTo: the test needs a refused method")
	}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, &reference{w: w}, w.bags); err != nil {
		t.Fatal(err)
	}
	out := w.findings(t)
	if !strings.Contains(out, "["+string(diag.E9001.Def().Code)+"]") || strings.Contains(out, "["+string(diag.E9008.Def().Code)+"]") || m.Vectors != nil {
		t.Errorf("%d vectors, findings:\n%s", len(m.Vectors), out)
	}
}

// CONFORMANCE.md §6.5: the depth boundary of testdata/findings/E9009_1.txtar: a lookup nesting one frame less passes the vector, so a shift of the frame count either way fails a test.
func TestDepthBoundary(t *testing.T) {
	for _, c := range []struct {
		depth int
		want  bool // E9009 reported
	}{{9997, false}, {9998, true}} {
		src := strings.Replace(depthSrc, "DEPTH", strconv.Itoa(c.depth), 1)
		w := newWorld(t, "a/a.canon", src)
		if err := conform.Fill(context.Background(), w.prog, w.pkgs, &reference{w: w}, w.bags); err != nil {
			t.Fatal(err)
		}
		if out := w.findings(t); strings.Contains(out, "["+string(diag.E9009.Def().Code)+"]") != c.want || strings.Contains(out, "["+string(diag.E4402.Def().Code)+"]") {
			t.Errorf("down(%d): depth finding want %t, findings:\n%s", c.depth, c.want, out)
		}
	}
}

// depthSrc is E9009_1's source: a lookup that nests DEPTH frames below its own, called by a translated fn.
const depthSrc = `/// A.
package a

/// Descends n frames.
fn down(n: Int) -> Int { return if n == 0 { 0 } else { down(n - 1) } }

/// A lookup whose evaluation nests to the limit.
export fn deep(b: Bool) -> Int { return down(DEPTH) }

/// Calls it at run time of the vector.
export fn caller(n: Int) -> Int { return deep(true) + n }

emit cpp { out: "@features/a" }
`
