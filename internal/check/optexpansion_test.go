package check_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// optHead declares the enum the type functions of the pins below take, and PO, a body that is optional.
const optHead = "local enum Ko { a, b }\n\nlocal type PO(k: Ko) = Int?\n\n"

// TYPES.md §2, §11.4, §13.1: no E3401 on a required application, or on an optional of a non-optional expansion.
func TestOptionalExpansionPins(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"§11.4 required PO(o)", optHead + "local record R {\n  o: Ko?\n  w: PO(o)\n}\n\nlocal let r: R = { o: a, w: none }\n"},
		{"§11.4 P(o)? over Int", "local enum Ko { a, b }\n\nlocal type P(k: Ko) = Int\n\n" +
			"local record R {\n  o: Ko?\n  w: P(o)?\n}\n\nlocal let r: R = {}\n"},
		{"§13.1 required P2(o) over PO", optHead + "local type P2(k: Ko) = PO(k)\n\n" +
			"local record R {\n  o: Ko?\n  w: P2(o)\n}\n\nlocal let r: R = { o: a, w: 1 }\n"},
		{"§11.4 required M(o) over an optional arm", "local enum Ko { a, b }\n\nlocal type M(k: Ko) = match k {\n  a => Int?\n  b => String\n}\n\n" +
			"local record R {\n  o: Ko?\n  w: M(o)\n  v: M(o)\n}\n\nlocal let r: R = { o: a, w: none, v: 1 }\n"},
		{"§11.4 M(o)? with no optional arm", "local enum Ko { a, b }\n\nlocal type M(k: Ko) = match k {\n  a => Int\n  b => String\n}\n\n" +
			"local record R {\n  o: Ko?\n  w: M(o)?\n}\n\nlocal let r: R = {}\n"},
	} {
		if out := checkBuilt(t, "package a\n\n"+tc.src).out; !strings.HasPrefix(out, noFindings) {
			t.Errorf("%s: want no finding, got:\n%s", tc.name, out)
		}
	}
}

// TYPES.md §1, §2, §11.4: an optional of an expansion holding an error has only that error's finding.
func TestOptionalExpansionInError(t *testing.T) {
	runCascades(t, []cascadeCase{
		{"§1 PN(o)? over Nope?", "local enum Ko { a, b }\n\nlocal type PN(k: Ko) = Nope?\n\n" +
			"local record R {\n  o: Ko?\n  w: PN(o)?\n}\n", diag.E2102.Def()},
	})
}

// optReads reads a record's w as an optional, through `??` and through `!`.
const optReads = "local let r: R = {}\n\nlocal let y: Int? = r.w\n\nlocal let z: Int = r.w ?? 0\n\nlocal let f: Int = r.w!\n"

// optMatch declares M, a match one of whose arms is optional.
const optMatch = "local type M(k: Ko) = match k {\n  a => Int?\n  b => Int\n}\n\n"

// TYPES.md §1, §11.4: an application's E3401 position recovers as an error: an omitted w, its reads and an outer `?` add nothing.
func TestOptionalExpansionRecovers(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"§11.4 PO(o)? read", optHead + "local record R {\n  o: Ko?\n  w: PO(o)?\n}\n\n" + optReads},
		{"§11.4 M(o)? read", optHead + optMatch + "local record R {\n  o: Ko?\n  w: M(o)?\n}\n\n" + optReads},
		{"§1 PO(o)??", optHead + "local record R {\n  o: Ko?\n  w: PO(o)??\n}\n\n" + optReads},
		{"§1 M(o)??", optHead + optMatch + "local record R {\n  o: Ko?\n  w: M(o)??\n}\n\n" + optReads},
		{"§1 judged at the end of step 2", "local enum Ko { a, b }\n\nlocal type F(k: Ko) = match k {\n  a => Box(k)?\n  b => Int\n}\n\n" +
			"local record Box(p: Ko) {\n  w: F(p)?\n}\n\nlocal record H {\n  o: Ko\n  b: Box(o)\n}\n\n" +
			"local let h: H = { o: a, b: {} }\n\nlocal let y: Int? = h.b.w\n\nlocal let z: Int = h.b.w ?? 0\n"},
	} {
		out := checkBuilt(t, "package a\n\n"+tc.src).out
		if !only(out, diag.E3401.Def()) || strings.Count(out, "error[") != 1 {
			t.Errorf("%s: want one %s and nothing else, got:\n%s", tc.name, diag.E3401.Def().Code, out)
		}
	}
}
