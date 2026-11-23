package conform_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// counted is the reference evaluator recording every call it evaluates.
type counted struct {
	*reference
	evaluated []conform.Call
}

func (e *counted) Evaluate(ctx context.Context, c conform.Call, m conform.Mode) conform.Outcome {
	e.evaluated = append(e.evaluated, c)
	return e.reference.Evaluate(ctx, c, m)
}

// inDomain reports a call whose every integer argument lies in lo..=hi.
func inDomain(c conform.Call, lo, hi int64) bool {
	for _, a := range c.Args {
		if n, ok := a.(*value.Int); ok && (n.V < lo || n.V > hi) {
			return false
		}
	}
	return true
}

// coded is lines as text prints vectors, RANGE, TSINT and NOKEY standing for E3204, E8303 and E4002.
func coded(lines ...string) string {
	r := strings.NewReplacer("RANGE", string(codeRange), "TSINT", string(codeTS), "NOKEY", string(diag.E4002.Def().Code))
	return r.Replace("\n  " + strings.Join(lines, "\n  "))
}

// filledWith fills w's vectors through e and fails on an error or on any finding.
func filledWith(t *testing.T, w *world, e conform.Evaluator) {
	t.Helper()
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags); err != nil {
		t.Fatal(err)
	}
	if out := w.findings(t); !strings.HasPrefix(out, "0 errors, 0 warnings") {
		t.Fatalf("findings:\n%s", out)
	}
}

const bonusSrc = `/// A.
package a

/// A bonus per level.
export fn bonus(n: Int(0..=20)) -> Int { return n * 3 }

/// The offset into a window astride TypeScript's safe range.
export fn astride(n: Int(9007199254740988..=9007199254740995)) -> Int { return n - 9007199254740988 }

emit cpp { out: "@features/a" }
emit ts { out: "@features/a/a.ts" }
`

// CONFORMANCE.md §6 (DECISIONS 530 (D-INTLOOKUP)): a bounded-integer lookup's vectors, its test call's first: in its domain the stage-E cell, never evaluated (TypeScript: E8303 past the safe range), outside it the entry check's code.
func TestIntLookupVectors(t *testing.T) {
	w := newWorld(t, "a/a.canon", bonusSrc)
	_, obj := w.fn(t, "a", "", "bonus")
	e := &counted{reference: &reference{w: w, calls: []conform.Call{{Fn: obj, Args: []value.Value{integer(7)}}}}}
	filledWith(t, w, e)
	fn, _ := w.fn(t, "a", "", "bonus")
	want := coded(
		"| 7 -> 21 [] / 21 []",
		"| -9223372036854775808 -> - [RANGE] / - [TSINT]",
		"| -1 -> - [RANGE] / - [RANGE]",
		"| 0 -> 0 [] / 0 []",
		"| 1 -> 3 [] / 3 []",
		"| 19 -> 57 [] / 57 []",
		"| 20 -> 60 [] / 60 []",
		"| 21 -> - [RANGE] / - [RANGE]",
		"| 9223372036854775807 -> - [RANGE] / - [TSINT]",
	)
	if got := text(fn.Vectors); got != want {
		t.Errorf("bonus's vectors%s\nwant%s", got, want)
	}
	for _, c := range e.evaluated {
		if c.Fn == obj && inDomain(c, 0, 20) {
			t.Errorf("an in-domain vector was evaluated, not read from the table: %s", c.Args[0].CanonText())
		}
	}
	astride, _ := w.fn(t, "a", "", "astride")
	want = coded(
		"| -9223372036854775808 -> - [RANGE] / - [TSINT]", "| -1 -> - [RANGE] / - [RANGE]", "| 0 -> - [RANGE] / - [RANGE]",
		"| 1 -> - [RANGE] / - [RANGE]", "| 9007199254740987 -> - [RANGE] / - [RANGE]", "| 9007199254740988 -> 0 [] / 0 []",
		"| 9007199254740989 -> 1 [] / 1 []", "| 9007199254740994 -> 6 [] / - [TSINT]", "| 9007199254740995 -> 7 [] / - [TSINT]",
		"| 9007199254740996 -> - [RANGE] / - [TSINT]", "| 9223372036854775807 -> - [RANGE] / - [TSINT]",
	)
	if got := text(astride.Vectors); got != want {
		t.Errorf("astride's vectors%s\nwant%s", got, want)
	}
}

const scaledSrc = `/// A.
package a

/// A tier.
enum Tier { low, mid, high }

/// 100 per tier, 10 per level, 1 when boosted.
export fn scaled(t: Tier, n: Int(1..=3), b: Bool) -> Int {
  let base = match t {
    low => 0
    mid => 100
    high => 200
  }
  if b {
    return base + n * 10 + 1
  }
  return base + n * 10
}

emit cpp { out: "@features/a" }
`

// CONFORMANCE.md §6.3, CODEGEN.md §5.10 (DECISIONS 530): an enum × integer × Bool lookup's full product, each in-domain vector the cell at its row-major index (the integer at x − lo).
func TestIntLookupIndex(t *testing.T) {
	w := newWorld(t, "a/a.canon", scaledSrc)
	e := &counted{reference: &reference{w: w}}
	filledWith(t, w, e)
	fn, _ := w.fn(t, "a", "", "scaled")
	ints := []int64{intMin, -1, 0, 1, 2, 3, 4, intMax}
	if len(fn.Vectors) != 3*len(ints)*2 {
		t.Fatalf("scaled: %d vectors, want 48:%s", len(fn.Vectors), text(fn.Vectors))
	}
	for i, v := range fn.Vectors {
		tier, n, boosted := i/(2*len(ints)), ints[i/2%len(ints)], i%2
		m, isMember := v.Args[0].(*value.Member)
		if !isMember || m.Index != tier || intOf(v.Args[1]) != n || v.Args[2].CanonText() != strconv.FormatBool(boosted == 1) {
			t.Fatalf("scaled vector %d:%s, want tier %d, n %d", i+1, text(fn.Vectors[i:i+1]), tier, n)
		}
		switch {
		case n < 1 || n > 3:
			if v.Code != codeRange || v.Want != nil {
				t.Errorf("scaled vector %d:%s, want %s", i+1, text(fn.Vectors[i:i+1]), codeRange)
			}
		case v.Code != "" || intOf(v.Want) != int64(100*tier)+10*n+int64(boosted):
			t.Errorf("scaled vector %d:%s, want %d", i+1, text(fn.Vectors[i:i+1]), int64(100*tier)+10*n+int64(boosted))
		}
	}
	for _, c := range e.evaluated {
		if inDomain(c, 1, 3) {
			t.Errorf("an in-domain vector was evaluated: %v", c.Args)
		}
	}
}

// farSrc's far spans 8,192 values far from 0, its widened a whole UInt8.
const (
	farSrc = `/// A.
package a

/// The offset into a far window.
export fn far(n: Int(4611686018427387904..=4611686018427396095)) -> Int { return n - 4611686018427387904 }

/// A byte as an Int.
export fn widened(n: UInt8) -> Int { return n }

emit cpp { out: "@features/a" }
`
	farLo = 4611686018427387904
	farHi = farLo + types.MaxLookupCells - 1
)

// CONFORMANCE.md §6.2 (DECISIONS 530, 542): a far window's lookup takes its candidates, never its domain; a UInt8's are all in its type range, so all cells.
func TestIntLookupWideWindow(t *testing.T) {
	w := newWorld(t, "a/a.canon", farSrc)
	filledWith(t, w, &reference{w: w})
	far, _ := w.fn(t, "a", "", "far")
	want := coded(
		"| -9223372036854775808 -> - [RANGE] / - []", "| -1 -> - [RANGE] / - []", "| 0 -> - [RANGE] / - []",
		"| 1 -> - [RANGE] / - []", "| 4611686018427387903 -> - [RANGE] / - []", "| 4611686018427387904 -> 0 [] / - []",
		"| 4611686018427387905 -> 1 [] / - []", "| 4611686018427396094 -> 8190 [] / - []",
		"| 4611686018427396095 -> 8191 [] / - []", "| 4611686018427396096 -> - [RANGE] / - []",
		"| 9223372036854775807 -> - [RANGE] / - []",
	)
	if got := text(far.Vectors); got != want {
		t.Fatalf("far's vectors%s\nwant%s", got, want)
	}
	if lo, hi := intOf(far.Vectors[5].Args[0]), intOf(far.Vectors[8].Args[0]); lo != farLo || hi != farHi {
		t.Errorf("far's domain ends %d, %d, want %d, %d", lo, hi, int64(farLo), int64(farHi))
	}
	widened, _ := w.fn(t, "a", "", "widened")
	if got, want := text(widened.Vectors), coded("| 0 -> 0 [] / - []", "| 1 -> 1 [] / - []", "| 255 -> 255 [] / - []"); got != want {
		t.Errorf("widened's vectors%s\nwant%s", got, want)
	}
}

const emptySrc = `/// A.
package a

/// No member.
enum Nothing {}

/// A rank, of no member.
export fn byMember(e: Nothing, step: Int32) -> Int { return 0 }

emit cpp { out: "@features/a" }
`

// CODEGEN.md §5.10 (DECISIONS 530, 593): a pin: a lookup of no cell (an empty enum × Int32) has no vector, finding or evaluation.
func TestZeroCellLookupNoVector(t *testing.T) {
	w := newWorld(t, "a/a.canon", emptySrc)
	e := &counted{reference: &reference{w: w}}
	filledWith(t, w, e)
	fn, _ := w.fn(t, "a", "", "byMember")
	if fn.Vectors != nil || len(e.evaluated) != 0 {
		t.Errorf("byMember: %d vectors, %d evaluations, want none", len(fn.Vectors), len(e.evaluated))
	}
}

// CONFORMANCE.md §6.3 (DECISIONS 542 (D-VECCAP)): a lookup's generated vectors stop at 4,096, its test vector kept beyond them.
func TestIntLookupVectorCap(t *testing.T) {
	members := make([]string, types.MaxLookupCells/2)
	for i := range members {
		members[i] = "m" + strconv.Itoa(i)
	}
	src := "/// A.\npackage a\n\n/// Many.\nenum Big { " + strings.Join(members, ", ") + " }\n\n" +
		"/// A level.\nexport fn pick(e: Big, n: Int(0..=1)) -> Int { return n }\n\nemit cpp { out: \"@features/a\" }\n"
	w := newWorld(t, "a/a.canon", src)
	fn, obj := w.fn(t, "a", "", "pick")
	big, ok := obj.Type().(*types.FuncType).Params[0].Base().(*types.EnumType)
	if !ok {
		t.Fatal("pick's first parameter is no enum")
	}
	ref := &reference{w: w, calls: []conform.Call{{Fn: obj, Args: []value.Value{&value.Member{Enum: big, Index: len(members) - 1}, integer(1)}}}}
	filledWith(t, w, ref)
	if len(fn.Vectors) != 1+4096 {
		t.Fatalf("pick: %d vectors, want its test vector then 4096", len(fn.Vectors))
	}
	if got, want := text(fn.Vectors[:2]), coded("| "+members[len(members)-1]+" 1 -> 1 [] / - []", "| m0 -9223372036854775808 -> - [RANGE] / - []"); got != want {
		t.Errorf("pick's first vectors%s\nwant%s", got, want)
	}
}
