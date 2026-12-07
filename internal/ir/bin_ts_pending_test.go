package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// TestTSDataModeNames is CODEGEN.md §8.1, ADR-0028 §8 (IR-TSBIN): a data-mode TS plan reserves open<V> and <v>AllocPerByte of each emitted value, a baked or types plan does not.
func TestTSDataModeNames(t *testing.T) {
	cases := []struct {
		mode    string
		reserve bool
	}{{"data", true}, {"types", false}, {"baked", false}}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte("/// A.\npackage a\n\n/// A record.\nrecord Skills {\n  /// Level.\n  level: Int\n}\n\n/// The skills.\nlet skills: Skills = { level: 1 }\n\nemit ts { out: \"@features/a/a.ts\", mode: "+c.mode+" }\nemit json { out: \"out/\" }\n"))
			w.calls = w.fixtureCalls
			for _, p := range w.build(t) {
				checkTSReaderNames(t, p, c.mode, c.reserve)
			}
		})
	}
}

// checkTSReaderNames reports each ts emit of p whose module scope holds open<V> or <v>AllocPerByte against want.
func checkTSReaderNames(t *testing.T, p *ir.Package, mode string, want bool) {
	t.Helper()
	for _, e := range p.Emits {
		if e.Target != ir.TargetTS {
			continue
		}
		module := ir.TSModuleNames(p, e)
		for _, name := range []string{"openSkills", "skillsAllocPerByte"} {
			if module[name] != want {
				t.Errorf("%s mode: %s reserved = %v, want %v", mode, name, module[name], want)
			}
		}
	}
}
