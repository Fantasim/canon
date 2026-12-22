package tsgen_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	controlDriver = "testdata/control/control.test.js"
	controlRuns   = "control-cases.json"
	controlModule = "features/a/a.js"
	controlFile   = "control"
	maxSafe       = 9007199254740991
	typeTone      = "a.Tone"
	fnPrefix      = "a."
)

// extraFlags are the strict flags of CODEGEN.md §9 beyond tsc.Args': a path that falls out of a fn, a case that falls through.
var extraFlags = []string{"--noImplicitReturns", "--noFallthroughCasesInSwitch"}

// controlRun is one call of the generated module: Want is the result, or Code and Message the CanonEvalError (message with its code, as the class makes it).
type controlRun struct {
	Module  string `json:"module"`
	Name    string `json:"name"`
	Fn      string `json:"fn"`
	Args    []any  `json:"args"`
	Want    any    `json:"want"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ok is a call that returns want.
func ok(name, fn string, want any, args ...any) controlRun {
	return controlRun{Module: controlModule, Name: name, Fn: fn, Args: args, Want: want}
}

// fails is a call that throws the CanonEvalError of a registry code.
func fails(name, fn string, code diag.Code, args ...any) controlRun {
	return controlRun{Module: controlModule, Name: name, Fn: fn, Args: args, Code: string(code)}
}

// noMemberRun is a call that signals the no-member failure, with the code and message ir.NoMemberFailure renders for fn on a value of typ no arm names (CODEGEN.md §5.10).
func noMemberRun(name, fn string, args ...any) controlRun {
	code, msg := ir.NoMemberFailure(typeTone, fnPrefix+fn)
	return controlRun{Module: controlModule, Name: name, Fn: fn, Args: args, Code: code, Message: code + ": " + msg}
}

// controlCases are calls whose results the evaluator's rules fix (EVALUATION.md §4, CONFORMANCE.md §2.5; each value is worked out in the case's name).
func controlCases() []controlRun {
	return []controlRun{
		ok("loud: the break in the arm leaves the loop (a switch-only break gives 372)", "score", 22, "loud", 20, 1),
		ok("soft: continue skips i == 3", "score", 188, "soft", 20, 1),
		ok("mid: no iteration reads n", "score", -6, "mid", 4, -1),
		ok("no iteration, so the last match falls to `_`", "score", 2, "nine", 0, 1),
		noMemberRun("a statement match without `_` signals the no-member failure", "score", "nine", 1, 1),
		noMemberRun("an expression match without `_` signals the no-member failure", "pick", "nine", 1),
		ok("an expression match", "pick", 21, "loud", 1),
		ok("`_` takes a value no arm names", "fallback", 3, "nine", 1),
		ok("`_` takes the other members", "fallback", 3, "mid", 1),
		ok("a let shadows a let and a parameter", "inner", 23, 5, 1),
		ok("and is not met when its block is not", "inner", 1, 1, 7),
		ok("arms that return", "graded", 6, "mid", 3),
		noMemberRun("arms that return, no `_`", "graded", "nine", 3),
		ok("nested match expressions", "nested", 13, "soft", "mid", 10),
		noMemberRun("the inner match has no `_`", "nested", "soft", "nine", 0),
		ok("the outer `_` takes it", "nested", 5, "nine", "soft", 0),
		ok("a Bool match with one arm", "shared", -6, -3),
		ok("nested loops: break, continue and a blank binder", "grid", 40, 10, 0),
		ok("an inclusive loop", "grid", 5, 3, 0),
		ok("for n in 0..n, then a bound held when the var changes", "shadow", 6, 3, 0),
		ok("an empty range, then a range from lo to hi", "ranges", 23, 2, 5, 0),
		ok("a reversed range does not run", "ranges", 0, 5, 2, 0),
		ok("two labelled loops, the break leaves the loop", "labels", 802, "soft", 4, 0),
		ok("the inner break leaves the inner loop, the outer break the outer", "labels", 28, "loud", 4, 0),
		ok("the counter is exact at the largest safe integer", "edge", maxSafe, maxSafe, 0),
		ok("the counter is exact one below it", "edge", maxSafe, maxSafe-1, 0),
		fails("lo is evaluated first", "ordered", diag.E4102.Def().Code, 0, 200, 0),
		fails("then hi", "ordered", diag.E3201.Def().Code, 1, 200, 0),
		ok("lo and hi called once", "ordered", 40, 1, 50, 0),
		ok("an untyped var keeps its initializer's range", "narrowed", 10, 5, 5),
		fails("and checks every store", "narrowed", diag.E3204.Def().Code, 5, 100),
		fails("a typed let checks its width", "typed", diag.E3201.Def().Code, 127),
		ok("a typed let that fits", "typed", 6, 5),
		ok("typed vars", "stored", 4, 1.5, 3),
		fails("a typed var checks its range on the declaration", "stored", diag.E3204.Def().Code, 1.5, 10),
		fails("and on a compound store", "stored", diag.E3204.Def().Code, 1.5, 9),
		fails("a Float32 var rounds on the declaration", "stored", diag.E3202.Def().Code, 1e39, 3),
		fails("a binary32 product that overflows is not finite, not a store's rounding (DECISIONS 534)", "stored", diag.E4104.Def().Code, 3e38, 3),
		ok("compound assignment on a Float", "compound", 0.5, 1.0, 2),
		fails("a Float store that overflows", "compound", diag.E4104.Def().Code, 1.7e308, 1),
		ok("an unread let", "spare", 5, 5),
		ok("a local named like the fn its initializer calls", "named", 10, 3, 2),
	}
}

// strictCheck type-checks files with every compiler under tsc.Args and extraFlags.
func strictCheck(t *testing.T, tc tsc.Toolchain, paths []string) {
	t.Helper()
	for _, c := range tc.Compilers {
		args := append(append([]string{c.Script, "--noEmit"}, tsc.Args(tc.Typings, paths...)...), extraFlags...)
		if out, err := run(tc, args, ""); err != nil {
			t.Errorf("%s: %v\n%s", c.Name, err, out)
		}
	}
}

// DECISIONS 520 (D-CTLMATCH), 521 (D-CTLVAR), 522 (D-CTLFOR); CONFORMANCE.md §2.2, §2.5, CODEGEN.md §5.10: the control fixture type-checks under both compilers with every strict flag, and its calls give the values and the codes the evaluator gives.
func TestControlRuns(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	paths := writeOutputs(t, src, rangeWorld(t, controlFile).generate(t))
	strictCheck(t, tc, paths)
	out := compile(t, tc, src, paths...)
	body, err := os.ReadFile(controlDriver)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, filepath.Base(controlDriver)), body)
	raw, err := json.Marshal(controlCases())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, controlRuns), raw)
	runTests(t, tc, out)
}

// ERRORS.md E8304: the message names the translated function as `<package>.<Owner>.<fn>` for a method and `<package>.<fn>` for a package fn, and the type as the enum's qualified name or `Kind(<variant>)`.
func TestNoMemberNamesTheFn(t *testing.T) {
	out := rangeWorld(t, controlFile).generate(t)
	var src string
	for _, f := range out {
		if strings.HasSuffix(f.Path, "/a.ts") {
			src = string(f.Content)
		}
	}
	for _, c := range []struct{ typ, fn string }{{"Kind(a.Loot)", "a.Chest.bonus"}, {typeTone, "a.score"}} {
		_, msg := ir.NoMemberFailure(c.typ, c.fn)
		if !strings.Contains(src, msg) {
			t.Errorf("no default message for %s in %s", c.typ, c.fn)
		}
	}
}
