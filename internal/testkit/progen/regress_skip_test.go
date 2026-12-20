package progen_test

import "testing"

// TestReplaySkipVerdict: a skip verdict skips, no verdict is none (IMPLEMENTATION-PLAN §7.8).
func TestReplaySkipVerdict(t *testing.T) {
	line := func(kind string) []byte { return []byte(childMark + kind + "\t" + kind + "\twhy\nPASS\n") }
	skipped := false
	t.Run("skip", func(t *testing.T) {
		defer func() { skipped = t.Skipped() }()
		settleReplay(t, "a.txtar", line(kindSkip), nil)
		t.Error("a skip verdict must end the subtest")
	})
	if !skipped {
		t.Error("a skip verdict did not skip")
	}
	if v := settleReplay(t, "a.txtar", line(kindCrash), nil); v.Kind != kindCrash {
		t.Errorf("a crash verdict read as %q", v.Kind)
	}
	if v, ok := readVerdict([]byte("PASS\n")); ok {
		t.Errorf("a bare PASS is no verdict, read %+v", v)
	}
}

// TestCompilerNameExe: a compiler's .exe suffix does not hide it (IMPLEMENTATION-PLAN §7.8).
func TestCompilerNameExe(t *testing.T) {
	for cc, want := range map[string]string{"/usr/bin/g++": gxx, "/usr/bin/g++.exe": gxx, "/opt/clang++.exe": clangxx} {
		if got := compilerName(cc); got != want {
			t.Errorf("compilerName(%q) = %q, want %q", cc, got, want)
		}
	}
}
