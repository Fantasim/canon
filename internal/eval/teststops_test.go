package eval_test

import (
	"context"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/verify"
)

// poisonedSrc stops a test at a poisoned read outside every expect, before its call.
const poisonedSrc = potionSrc + `
local let zero: Int = 0

local record Item {
  n: Int
}

local let items: table Item = { a { n: 1 / zero } }
local let pick: ref items = a

test "reads a poisoned value" {
  let n = pick.n
  expect p.healFor(n) == 1
}

test "calls after" {
  expect p.healFor(2) == 2
}
`

// taintedSrc stops a test at a hard error taint silences: it read an invalid ref first.
const taintedSrc = potionSrc + `
/// A status.
record Status {
  /// Its label.
  label: String
}

/// The statuses.
let statuses: stable table Status = {
  open { label: "Open" }
}

/// A status no table holds.
let bad: ref Status = "draft"

test "a silenced hard error" {
  let s = bad.label
  expect p.healFor(6) == 6
}
`

// keptSrc's first test builds a literal whose judging, after its last statement, reads a poisoned table.
const keptSrc = potionSrc + `
local let zero: Int = 0

local enum K { num, txt }

local record Node {
  k: K
  d: Int
}

local let nodes: table Node = { a { k: txt, d: 1 / zero }, b { k: num, d: 0 } }

local type P(e: Node) = match e.k {
  num => Int
  txt => String
}

local record W {
  n: ref nodes
  v: P(n)
}

test "judged after its last statement" {
  let w: W = { n: a, v: 4 }
}

test "calls after" {
  expect p.healFor(7) == 7
}
`

// heavyKeptSrc's first test builds a literal whose judging, after its last statement, forces a table that costs thousands of steps.
const heavyKeptSrc = potionSrc + `
local enum K { num, txt }

local record Node {
  k: K
  d: Int
}

local let nodes: table Node = { a { k: txt, d: 0 }, b { k: num, d: [n * n for n in 0..1000].len() } }

local type P(e: Node) = match e.k {
  num => Int
  txt => String
}

local record W {
  n: ref nodes
  v: P(n)
}

test "judged after its last statement" {
  let w: W = { n: b, v: 4 }
}

test "calls after" {
  expect p.healFor(7) == 7
}
`

// judgingBudget runs out while heavyKeptSrc's literal is judged: a sweep put that window at about 76 to 4,100 steps.
const judgingBudget = 2_000

// literalSubjects is subjects that also verifies the kept literals a test built, as build does (TYPES.md §11.5).
type literalSubjects struct {
	subjects
}

func (s literalSubjects) BuildLiteral(ctx context.Context, lit eval.KeptLiteral, capture *diag.Bag) bool {
	res, err := verify.New(s.b.ev, s.b.checked, map[string]*diag.Bag{s.pkg: capture}, nil).CheckLiteral(ctx, eval.Root{Pkg: s.pkg}, lit.Value, lit.Type)
	return err == nil && !res.Poisoned
}

// CONFORMANCE.md §6.1 (E9008 stopped), EVALUATION.md §10.4: a poisoned read (§7.2) and a taint-silenced hard error (§7.3) outside every expect stop the test; a poisoned read judging the kept literals after the last statement stops nothing; E4401 there stops it (§12.2).
func TestRecordTestsStops(t *testing.T) {
	for _, c := range []struct {
		name, src string
		budget    int64
		want      []int64
		stopped   []string
	}{
		{"poisoned", poisonedSrc, 0, []int64{200, 9000, -5, 2}, []string{"reads a poisoned value"}},
		{"tainted", taintedSrc, 0, []int64{200, 9000, -5}, []string{"a silenced hard error"}},
		{"kept", keptSrc, 0, []int64{200, 9000, -5, 7}, nil},
		// EVALUATION.md §10.4, §12.2: E4401 while the kept literals are judged stops the test, which is named, not the next
		{"kept, budget", heavyKeptSrc, judgingBudget, []int64{200, 9000, -5}, []string{"judged after its last statement", "calls after"}},
	} {
		b := buildFiles(t, eval.Options{}, "potion/potion.canon", c.src)
		ev, sub, bags := freshTests(b, eval.Options{Budget: c.budget})
		heal := fnObj(t, b, potionPkg, "Potion", "healFor")
		rec, err := ev.RecordTests(context.Background(), potionPkg, []check.Object{heal}, literalSubjects{sub.(subjects)})
		if got := argsOf(rec.Calls); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: arguments %v, %v; want %v", c.name, got, err, c.want)
		}
		if !slices.Equal(rec.Stopped, c.stopped) {
			t.Errorf("%s: stopped %q, want %q", c.name, rec.Stopped, c.stopped)
		}
		if c.name != "tainted" { // the host verifies bad into bags: its E3501 is the value's, not the test's
			assertEmpty(t, bags)
		}
	}
}

// EVALUATION.md §7.3, §10.4 (CONFORMANCE.md §6.1 (E9008 stopped)): taint silences the hard error that cuts its test; a poisoned read judging the kept literals stops the test without cutting it.
func TestStopOutcomes(t *testing.T) {
	for _, c := range []struct {
		src, test     string
		cut, reported bool
		poisoned      string
	}{
		{taintedSrc, "a silenced hard error", true, false, ""},
		{keptSrc, "judged after its last statement", false, false, "nodes"},
		{poisonedSrc, "reads a poisoned value", true, false, "items"},
	} {
		b := buildFiles(t, eval.Options{}, "potion/potion.canon", c.src)
		ev, sub, _ := freshTests(b, eval.Options{})
		ev.BeginVerification(context.Background())
		res := ev.Test(context.Background(), namedTest(t, b, c.test), literalSubjects{sub.(subjects)})
		if !res.Stopped || res.Cut != c.cut || len(res.Errors) > 0 != c.reported || res.Poisoned != c.poisoned {
			t.Errorf("%s: stopped %t, cut %t, errors %v, poisoned %q; want stopped, cut %t, reported %t, poisoned %q",
				c.test, res.Stopped, res.Cut, res.Errors, res.Poisoned, c.cut, c.reported, c.poisoned)
		}
	}
}

// namedTest is the test of potionPkg named name.
func namedTest(t *testing.T, b *build, name string) *syntax.TestDecl {
	t.Helper()
	for _, d := range b.decls(potionPkg) {
		if td, ok := d.(*syntax.TestDecl); ok && eval.TestName(td) == name {
			return td
		}
	}
	t.Fatalf("no test %q", name)
	return nil
}
