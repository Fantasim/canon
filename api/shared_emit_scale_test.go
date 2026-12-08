package canon_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

// sharedEmitFloor is the least time a growth bound is measured from, so a timer's noise at the smallest depth is not a failure.
const sharedEmitFloor = 5 * time.Millisecond

// sharedEmitDepths are the depths the emit scale case builds, smallest first: at the largest a walk
// that meets the shared list again takes 2^14 times what it takes at the smallest.
var sharedEmitDepths = []int{12, 19, 26}

// sharedEmitTargets are the emits the scale case runs, one project each: json, ts, go data with its json and bin files, go baked, cpp.
var sharedEmitTargets = []struct {
	name, emit string
	fns        bool // the record holds a stored method returning the shared list, and a @text fn returns it
}{
	{"json", `emit json { out: "out/p.json" }`, false},
	{"ts", `emit ts { out: "out/p.ts" }`, false},
	{"go-data", "emit json { out: \"out/data/\" }\nemit bin { out: \"out/data/\" }\n" + `emit go { out: "@goout/", package: "p", mode: data }`, false},
	{"go-baked", `emit go { out: "@goout/", package: "p", mode: baked }`, false},
	{"cpp", `emit cpp { out: "out/cpp/", namespace: "p" }`, false},
	{"json-fns", "emit json { out: \"out/p.json\" }\nemit text { out: \"out/text/\" }", true},
	{"ts-method", `emit ts { out: "out/p.ts" }`, true},
}

// sharedEmitProject maps the root a go emit writes under, and the go module of that root.
const sharedEmitProject = "project acme {\n  canon: \"0.2\"\n  go_module {\n    goout: \"example.com/acme/out\"\n  }\n  roots {\n    goout: \"out/go\"\n  }\n}\n"

// openEmit opens src as package p of a project with the root a go emit writes under.
func openEmit(t testing.TB, src string) *canon.Project {
	t.Helper()
	p, err := canon.Open("/law", project(map[string]string{"project.canon": sharedEmitProject, srcMain: src}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

// sharedEmitSrc is package p with the emit: a public record top holding a chain of lists each holding the level below twice over an Int.
func sharedEmitSrc(emit string, depth int, fns bool) string {
	var src strings.Builder
	src.WriteString("/// P.\npackage p\n\n" + emit + "\n\nlocal let w0: [Int] = [1]\n")
	typ := "[Int]"
	for i := 1; i <= depth; i++ {
		typ = "[" + typ + "]"
		fmt.Fprintf(&src, "local let w%d: %s = [w%d, w%d]\n", i, typ, i-1, i-1)
	}
	method, text := "", ""
	if fns {
		method = fmt.Sprintf("\n  /// All.\n  export fn all(self) -> %s { return self.items }\n", typ)
		if strings.Contains(emit, "emit text") {
			text = sharedTextFn(typ, depth)
		}
	}
	fmt.Fprintf(&src, "\n/// Box.\nrecord Box {\n  /// Items.\n  items: %s\n%s}\n%s\n/// Top.\nlet top: Box = { items: w%d }\n", typ, method, text, depth)
	return src.String()
}

// sharedTextFn is a @text fn building the shared chain itself, as a result that is no let's value is not stage B's to verify.
func sharedTextFn(typ string, depth int) string {
	var src strings.Builder
	fmt.Fprintf(&src, "\n/// Shared.\n@text(\"w.json\")\nexport fn shared() -> %s {\n  let x0: [Int] = [1]\n", typ)
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&src, "  let x%d = [x%d, x%d]\n", i, i-1, i-1)
	}
	fmt.Fprintf(&src, "  return x%d\n}\n", depth)
	return src.String()
}

// sharedEmitCheck checks src and is the time it took, refusing an error finding.
func sharedEmitCheck(t testing.TB, src string) time.Duration {
	t.Helper()
	p := openEmit(t, src)
	start := time.Now()
	res, err := p.Check(context.Background(), "p")
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings {
		if f.Severity == "error" {
			t.Fatalf("%s %s %s", f.Code, f.Path, f.Message)
		}
	}
	return took
}

// sharedEmitFastest is the least of sharedVerifyTries checks' times of src.
func sharedEmitFastest(t *testing.T, src string) time.Duration {
	best := sharedEmitCheck(t, src)
	for range sharedVerifyTries - 1 {
		best = min(best, sharedEmitCheck(t, src))
	}
	return best
}

// ADR-0027 §17.3; DECISIONS 507, 509, 511, 513: stage E walks a shared list once, so a package with an emit checks in linear time.
func TestSharedEmitScale(t *testing.T) {
	for _, tg := range sharedEmitTargets {
		t.Run(tg.name, func(t *testing.T) {
			small := sharedEmitFastest(t, sharedEmitSrc(tg.emit, sharedEmitDepths[0], tg.fns))
			for _, d := range sharedEmitDepths[1:] {
				if took := sharedEmitFastest(t, sharedEmitSrc(tg.emit, d, tg.fns)); took > sharedVerifyGrowth*max(small, sharedEmitFloor) {
					t.Errorf("depth %d: %v, depth %d: %v, more than %dx", sharedEmitDepths[0], small, d, took, sharedVerifyGrowth)
				}
			}
		})
	}
}

// sharedEmitFindings checks src and is its findings of code, each as `line:col` and the last word of its message, the field E8101 names, in order.
func sharedEmitFindings(t testing.TB, src string, code diag.Code) []string {
	t.Helper()
	p := openEmit(t, src)
	res, err := p.Check(context.Background(), "p")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range res.Findings {
		if f.Code == string(code) {
			out = append(out, fmt.Sprintf("%d:%d %s", f.Line, f.Col, f.Message[strings.LastIndex(f.Message, " ")+1:]))
		}
	}
	return out
}

// sharedUnsafeSrc is package p with a ts emit and a public list holding a list of an unsafe Int twice.
const sharedUnsafeSrc = "/// P.\npackage p\n\nemit ts { out: \"out/p.ts\" }\n\nlocal let big: [Int] = [9007199254740993]\n\n/// Top.\nlet top: [[Int]] = [big, big]\n"

// ADR-0027 §17.3; DECISIONS 279: an unsafe Int inside a shared list in a ts emit is E8101 once, at the value's span, naming the value.
func TestSharedEmitUnsafeIntOnce(t *testing.T) {
	got := sharedEmitFindings(t, sharedUnsafeSrc, diag.E8101.Def().Code)
	if want := []string{"9:5 top"}; !slices.Equal(got, want) {
		t.Errorf("unsafe Int findings:\n%q\nwant\n%q", got, want)
	}
}

// sharedSiteSrc is package p with a ts emit: one list of an unsafe Int held by the `items` field of two public values, and by a @ts(bigint) field before a plain one.
const sharedSiteSrc = `/// P.
package p

emit ts { out: "out/p.ts" }

/// Holder.
record Holder {
  /// Items.
  items: [Int]
}

/// Both.
record Both {
  /// B.
  b: [Int] @ts(bigint)
  /// P.
  p: [Int]
}

local let big: [Int] = [9007199254740993]

/// X.
let hx: Holder = { items: big }

/// Y.
let hy: Holder = { items: big }

/// Z.
let z: Both = { b: big, p: big }
`

// ADR-0027 §17.3; DECISIONS 279 (the key of safeInts.walked: container, site and span): a list met again at another span or at another site reports again, the same one at a @ts(bigint) site reports nothing: one E8101 per value span, none at the bigint field.
func TestSharedEmitUnsafeIntSites(t *testing.T) {
	got := sharedEmitFindings(t, sharedSiteSrc, diag.E8101.Def().Code)
	want := []string{"23:5 items", "26:5 items", "29:5 p"}
	if !slices.Equal(got, want) {
		t.Errorf("unsafe Int findings:\n%q\nwant\n%q", got, want)
	}
}

// sharedTypeSrc is package p with a baked go emit: one map held by a field of a plain type and then by a field of a dependent type.
const sharedTypeSrc = `/// P.
package p

emit go { out: "@goout/", package: "p" }

/// K.
enum K { one, two }

/// P.
type P(k: K) = match k { one => Int, two => Int }

/// H.
record H {
  /// K.
  k: K
  /// Plain.
  plain: {String: Int}
  /// Dep.
  dep: {String: P(k)}
}

local let m: {String: Int} = { "a": 1 }

/// Full.
let full: H = { k: one, plain: m, dep: m }
`

// ADR-0027 §17.3; DECISIONS 350: a map held by a field of a plain type and by a field of a dependent type is E8019 once, at the value. The evaluator copies a value into a dependent field, so the memo's type key is pinned in internal/ir (TestLiteralHoldsMemoIsPerTypePosition), not here.
func TestSharedEmitDependentTypePositions(t *testing.T) {
	got := sharedEmitFindings(t, sharedTypeSrc, diag.E8019.Def().Code)
	if want := []string{"25:5 discriminant"}; !slices.Equal(got, want) {
		t.Errorf("dependent value findings:\n%q\nwant\n%q", got, want)
	}
}
