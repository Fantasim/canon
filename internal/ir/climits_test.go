package ir_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// cLimitsRow is a package and the refusal text its findings must hold or lack.
type cLimitsRow struct {
	name, src, text string
	refused         bool
}

// cLongConst is a package holding a String constant of text, with the emit line emit.
func cLongConst(text, emit string) string {
	return "package a\n\n/// A long text.\nconst TEXT = " + strconv.Quote(text) + "\n\n" + emit + "\n"
}

// xs is n bytes of x.
func xs(n int) string { return strings.Repeat("x", n) }

// cDependentLookup is a lookup returning a dependent map, with the emit line emit.
func cDependentLookup(emit string) string {
	return "package a\n\n/// A kind.\nenum Kind {\n  /// A.\n  a\n  /// B.\n  b\n}\n\n/// A status.\nrecord S {\n  /// Its kind.\n  kind: Kind\n}\n\n" +
		"/// The statuses.\nlet statuses: table S = {\n  open { kind: a }\n}\n\n/// A value by status.\ntype P(s: S) = match s.kind {\n  a => Int\n  b => String\n}\n\n" +
		"/// The values of a kind.\nexport fn values(k: Kind) -> {s in statuses: P(s)} {\n  return { open: 1 }\n}\n\n" + emit + "\n"
}

const (
	cLongText = "a String constant over 4,095 bytes"
	cEmitC    = "emit c { out: \"@features/a/c\" }"
	cEmitCTy  = "emit c { out: \"@features/a/c\", mode: types }"
)

// cAnyE8019 is the header of any E8019 finding.
var cAnyE8019 = "error[" + string(diag.E8019.Def().Code) + "]"

var cLimitsRows = []cLimitsRow{
	{name: "CLongString: 4,096 bytes is refused", src: cLongConst(xs(4096), cEmitC), text: cLongText, refused: true},
	{name: "CLongString: exactly 4,095 bytes is accepted", src: cLongConst(xs(4095), cEmitC), text: cLongText},
	{name: "CLongString: types mode refuses 4,096 bytes", src: cLongConst(xs(4096), cEmitCTy), text: cLongText, refused: true},
	{name: "CLongString: 2,048 two-byte letters are 4,096 bytes, refused", src: cLongConst(strings.Repeat("é", 2048), cEmitC), text: cLongText, refused: true},
	{name: "CLongString: 2,047 two-byte letters and an x are 4,095 bytes, accepted", src: cLongConst(strings.Repeat("é", 2047)+"x", cEmitC), text: cLongText},
	{name: "CLongString: a go-only package takes a longer constant", src: cLongConst(xs(5000), "emit go { out: \"@features/a/go\" }"), text: cLongText},
	{name: "CLongString: a cpp-only package takes a longer constant", src: cLongConst(xs(5000), "emit cpp { out: \"@features/a/cpp\" }"), text: cLongText},
	{name: "a lookup with a dependent-map result under emit c is refused by no emit rule", src: cDependentLookup(cEmitC), text: cAnyE8019},
}

// DECISIONS 749, CODEGEN.md §8a.9: a c emit, in any mode, refuses a String constant over 4,095 bytes (CLongString), counted in UTF-8 bytes; another target's emit does not; a lookup whose result holds a dependent type, which E3803 allows only inside a dependent map, has its handle (747 (4)) and is refused by nothing.
func TestCLimits(t *testing.T) {
	for _, row := range cLimitsRows {
		t.Run(row.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte(row.src))
			w.build(t)
			if got := strings.Contains(w.findings(t), row.text); got != row.refused {
				t.Errorf("refused %v, want %v", got, row.refused)
			}
		})
	}
}
