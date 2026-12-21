package ir_test

import (
	"strconv"
	"strings"
	"testing"
)

// cLimitsRow is a package and the refusal text its findings must hold or lack.
type cLimitsRow struct {
	name, src, text string
	refused         bool
}

// cLongConst is a package holding a String constant of n bytes, with the emit lines emit.
func cLongConst(n int, emit string) string {
	return "package a\n\n/// A long text.\nconst TEXT = " + strconv.Quote(strings.Repeat("x", n)) + "\n\n" + emit + "\n"
}

// cDependentLookup is a lookup returning a dependent map, with the emit line emit.
func cDependentLookup(emit string) string {
	return "package a\n\n/// A kind.\nenum Kind {\n  /// A.\n  a\n  /// B.\n  b\n}\n\n/// A status.\nrecord S {\n  /// Its kind.\n  kind: Kind\n}\n\n" +
		"/// The statuses.\nlet statuses: table S = {\n  open { kind: a }\n}\n\n/// A value by status.\ntype P(s: S) = match s.kind {\n  a => Int\n  b => String\n}\n\n" +
		"/// The values of a kind.\nexport fn values(k: Kind) -> {s in statuses: P(s)} {\n  return { open: 1 }\n}\n\n" + emit + "\n"
}

const (
	cLongText = "a String constant over 4,095 bytes"
	cDepText  = "a lookup whose result type holds a dependent type"
	cEmitC    = "emit c { out: \"@features/a/c\" }"
)

var cLimitsRows = []cLimitsRow{
	{name: "CLongString: 4,096 bytes is refused", src: cLongConst(4096, cEmitC), text: cLongText, refused: true},
	{name: "CLongString: exactly 4,095 bytes is accepted", src: cLongConst(4095, cEmitC), text: cLongText},
	{name: "CLongString: a go-only package takes a longer constant", src: cLongConst(5000, "emit go { out: \"@features/a/go\" }"), text: cLongText},
	{name: "CLongString: a cpp-only package takes a longer constant", src: cLongConst(5000, "emit cpp { out: \"@features/a/cpp\" }"), text: cLongText},
	{name: "CDependentResult: a c emit refuses the lookup", src: cDependentLookup(cEmitC), text: cDepText, refused: true},
	{name: "CDependentResult: a cpp emit does not refuse it as CDependentResult", src: cDependentLookup("emit cpp { out: \"@features/a/cpp\" }"), text: cDepText},
}

// DECISIONS 749, CODEGEN.md §8a.9: a c emit refuses a String constant over 4,095 bytes (CLongString) and a lookup whose result holds a dependent type (CDependentResult); another target's emit does neither.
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
