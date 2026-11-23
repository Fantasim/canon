package check_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// TYPES.md §5.3: an integer literal past 64 bits where a float is expected is that float, rounded once to its width; every check of accept/big_int_literals.txtar holds once built, and the evaluator meets no literal it cannot read.
func TestBigIntegerLiteralIsAFloat(t *testing.T) {
	cases, err := golden.Load("testdata/accept/big_int_literals.txtar")
	if err != nil || len(cases) != 1 {
		t.Fatalf("%d cases, %v", len(cases), err)
	}
	if res := buildOne(t, string(cases[0].Archive.Files[0].Data)); len(res.List) != 0 {
		t.Errorf("findings %v, want none", codesOf(res.List))
	}
}

// edgeLiterals are numeric literals no Int or no binary64 holds, written bare, negated, parenthesised and negated twice and thrice, and two past Float32 only.
var edgeLiterals = []string{
	"99999999999999999999", "-99999999999999999999", "(99999999999999999999)", "-(99999999999999999999)", "-(-99999999999999999999)",
	"-(-(99999999999999999999))", "-(-(-(99999999999999999999)))",
	"1e400", "-1e400", "(1e400)", "-(1e400)", "-(-1e400)", "-(-(1e400))", "-(-(-(1e400)))",
	"10000000000000000000000000000000000000000", "1e39",
}

// literalPositions are the places a literal stands, %s the literal: lets of every expected type, collections and joins with each
// width, branches, `??` on both sides, maps, interpolations, arguments of user and built-in functions, operands and a translated body.
var literalPositions = []string{
	"local let z = %s", "local let z: Float = %s", "local let z: Float32 = %s", "local let z: Int = %s", "local let z: Float? = %s",
	"local let z: Float(..1e19) = %s", "local let z = [%s]", "local let z = [f, %s]", "local let z = [r.a, %s]", "local let z = [%s, r.a]",
	"local let z = if c { %s } else { f }", "local let z = if c { r.a } else { %s }", "local let z = if c { %s } else { 1 }",
	`local let z = if c { %s } else { "s" }`, "local let z = match c { true => %s, false => f }", "local let z = %s ?? 1",
	"local let z = %s ?? 1.0", "local let z = o ?? %s", `local let z = { "a": %s }`, `local let z = { "a": f, "b": %s }`,
	`local let z = "{%s}"`, "local let z = take(%s)", "local let z = min(f, %s)", "local let z = min(r.a, %s)",
	"local let z = String(%s)", "local let z = Float(%s)", "local let z = Float32(%s)", "local let z = f + %s",
	"local let z = r.a * %s", "local let z = f == %s", "local let z = xs == [%s, f]", "local let z = pow(f, %s)",
	"local let z = pow(%s, n)", "local let z = shiftLeft(1, %s)", "local fn g(x: Float) -> Float {\n  return x + %s\n}",
}

// moreThanOne lists the cases allowed two range findings for one literal, by position and literal: none today.
var moreThanOne = map[[2]string]bool{}

const literalPreamble = `package a

local record R {
  a: Float32
}

local let r: R = { a: 0.5 }

local let f: Float = 1.5

local let n: Int = 3

local let c: Bool = true

local let o: Float? = 2.5

local let xs: [Float] = [f]

local fn take(x: Float) -> Float { return x }

`

// TYPES.md §5.3, §7.2: every edge literal in every position builds with no internal error and at most one E3201 or E3202, the one site that judges it (DECISIONS 460, 582).
func TestEveryLiteralInEveryPosition(t *testing.T) {
	ranged := []diag.Code{diag.E3201.Def().Code, diag.E3202.Def().Code}
	for _, pos := range literalPositions {
		for _, lit := range edgeLiterals {
			t.Run(fmt.Sprintf("%s/%s", pos, lit), func(t *testing.T) {
				res := buildOne(t, literalPreamble+fmt.Sprintf(pos, lit)+"\n")
				got := slices.DeleteFunc(codesOf(res.List), func(c diag.Code) bool { return !slices.Contains(ranged, c) })
				if len(got) > 1 && !moreThanOne[[2]string{pos, lit}] {
					t.Errorf("%d range findings %v, want at most one", len(got), got)
				}
			})
		}
	}
}
