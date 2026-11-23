package ir_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// CODEGEN.md §3.4, §5.10 (DECISIONS 531 (D-KEYREAD)): a baked go emit reserves each key-read helper against the pure functions' locals too, so a parameter or a body local spelled like one is escaped once, keyAt_rates_bonus_, as a local meeting a package fn is; a data emit, holding no key read, escapes nothing.
func TestKeyHelperEscapesGoLocals(t *testing.T) {
	const src = "package a\n\n/// A rate.\nrecord Rate {\n  /// Its bonus.\n  bonus: Int\n}\n\n/// The rates.\nlet rates: table Rate = {\n  basic { bonus: 1 }\n}\n\n" +
		"/// Shadowing.\nexport fn shadow(keyAt_rates_bonus: String, n: Int) -> Int {\n  let keyHas_rates = n\n  return rates[keyAt_rates_bonus].bonus + keyHas_rates\n}\n\n" +
		"/// Tested.\nexport fn has(k: String) -> Bool { return rates.hasKey(k) }\n\nemit go { out: \"@features/a\", package: \"a\" }\n"
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(src))
	w.calls = w.fixtureCalls
	pkgs := w.build(t)
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Fatalf("findings:\n%s", out)
	}
	p, fn := pkgs[0], pkgs[0].Fns[0]
	for _, c := range []struct {
		mode       ir.Mode
		param, let string
	}{
		{ir.ModeBaked, "keyAt_rates_bonus_", "keyHas_rates_"},
		{ir.ModeData, "keyAt_rates_bonus", "keyHas_rates"},
	} {
		e := *p.Emits[0]
		e.Mode = c.mode
		pure := ir.PlanGoNames(p, &e).Pure(fn)
		if got := pure.Locals["keyAt_rates_bonus"]; got != c.param {
			t.Errorf("mode %d: parameter is %q, want %q", c.mode, got, c.param)
		}
		if got := pure.Locals["keyHas_rates"]; got != c.let {
			t.Errorf("mode %d: let is %q, want %q", c.mode, got, c.let)
		}
	}
}
