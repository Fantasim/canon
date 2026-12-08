package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// TestTSDataModeNames is CODEGEN.md §8.1, ADR-0028 §8 (IR-TSBIN, TS-BINREAD): a data-mode TS plan reserves open<V> and <v>AllocPerByte of each emitted value, and not decode<V> or parse<V>; a baked or types plan reserves neither of the first two.
func TestTSDataModeNames(t *testing.T) {
	cases := []struct {
		mode    string
		reserve bool
	}{{"data", true}, {"types", false}, {"baked", false}}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte("/// A.\npackage a\n\n/// A record.\nrecord Skills {\n  /// Level.\n  level: Int\n}\n\n/// The skills.\nlet skills: Skills = { level: 1 }\n\nemit ts { out: \"@features/a/a.ts\", mode: "+c.mode+" }\nemit json { out: \"out/\" }\nemit bin { out: \"out/\" }\n"))
			w.calls = w.fixtureCalls
			for _, p := range w.build(t) {
				checkTSReaderNames(t, p, c.reserve)
			}
		})
	}
}

// checkTSReaderNames reports each ts emit of p whose module scope holds open<V> or <v>AllocPerByte of skills against want; and not decode<V> or parse<V> in data mode, which writes no JSON decoder (ADR-0028 §8 Tests, D-TSBINREAD).
func checkTSReaderNames(t *testing.T, p *ir.Package, want bool) {
	t.Helper()
	names := map[string]bool{"openSkills": want, "skillsAllocPerByte": want}
	if want {
		names["decodeSkills"], names["parseSkills"] = false, false
	}
	checkTSNames(t, p, names)
}

// checkTSNames reports each name of want that a ts emit of p's module scope holds or lacks against it.
func checkTSNames(t *testing.T, p *ir.Package, want map[string]bool) {
	t.Helper()
	for _, e := range p.Emits {
		if e.Target != ir.TargetTS {
			continue
		}
		module := ir.TSModuleNames(p, e)
		for name, held := range want { //canon:unordered each name checked alone
			if module[name] != held {
				t.Errorf("%s reserved = %v, want %v", name, module[name], held)
			}
		}
	}
}

// TestTSDataModeEffectiveNames is CODEGEN.md §3.3, §8.1, ADR-0028 §8 D1: open<V> and <v>AllocPerByte are built on the value's effective TS name, so @ts(name: "pots") reserves openPots and potsAllocPerByte, not openSkills.
func TestTSDataModeEffectiveNames(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte("/// A.\npackage a\n\n/// A record.\nrecord Skills {\n  /// Level.\n  level: Int\n}\n\n/// The skills.\n@ts(name: \"pots\")\nlet skills: Skills = { level: 1 }\n\nemit ts { out: \"@features/a/a.ts\", mode: data }\nemit json { out: \"out/\" }\nemit bin { out: \"out/\" }\n"))
	w.calls = w.fixtureCalls
	want := map[string]bool{"openPots": true, "potsAllocPerByte": true, "openSkills": false, "skillsAllocPerByte": false}
	for _, p := range w.build(t) {
		checkTSNames(t, p, want)
	}
}
