package progen_test

import (
	"errors"
	"flag"
	"os/exec"
	"strings"
	"testing"
)

var flagGate = flag.String("progen.gate", "", "make TestGateChild's gate skip or fatal (TestReplayGate's child)")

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

// TestReplaySkipNeedsCleanExit: a skip verdict of a child that then failed is not honoured (§7.8).
func TestReplaySkipNeedsCleanExit(t *testing.T) {
	out := []byte(childMark + kindSkip + "\t" + kindSkip + "\twhy\n")
	if v, ok := honoured(out, nil); !ok || v.Kind != kindSkip {
		t.Errorf("a clean skip was not honoured: %+v", v)
	}
	if v, ok := honoured(out, errors.New("exit status 1")); ok {
		t.Errorf("a skip of a failed child was honoured: %+v", v)
	}
}

// TestReplayGate: a skipping gate gives a skip verdict with its message, a fataling one fails (DECISIONS 718).
func TestReplayGate(t *testing.T) {
	run := func(mode string) (string, error) {
		cmd, cancel := childCommand(t, verboseFlag, "-test.run=^TestGateChild$", "-progen.gate="+mode)
		defer cancel()
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(gateFlagSkip)
	if err != nil {
		t.Fatalf("a skipping gate failed the child: %v\n%s", err, out)
	}
	v, ok := readVerdict([]byte(out))
	if !ok || v.Kind != kindSkip {
		t.Fatalf("no skip verdict: %q", out)
	}
	if got := gateLog([]byte(out)); !strings.Contains(got, gateMessage) {
		t.Errorf("the gate's message is lost: %q in %q", got, out)
	}
	out, err = run(gateFlagFatal)
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("a fataling gate must fail the child: %v\n%s", err, out)
	}
	if _, ok := readVerdict([]byte(out)); ok {
		t.Errorf("a fataling gate printed a verdict: %q", out)
	}
}

// TestGateChild is the child side of TestReplayGate.
func TestGateChild(t *testing.T) {
	if *flagGate == "" {
		t.Skip("run by TestReplayGate only")
	}
	printVerdict(replayFormulasOrSkip(t, nil, func(t *testing.T) []ftarget {
		if *flagGate == gateFlagFatal {
			t.Fatal(gateMessage)
		}
		t.Skip(gateMessage)
		return nil
	}))
}

// TestCompilerNameExe: a compiler's .exe suffix does not hide it (IMPLEMENTATION-PLAN §7.8).
func TestCompilerNameExe(t *testing.T) {
	for cc, want := range map[string]string{"/usr/bin/g++": gxx, "/usr/bin/g++.exe": gxx, "/opt/clang++.exe": clangxx} {
		if got := compilerName(cc); got != want {
			t.Errorf("compilerName(%q) = %q, want %q", cc, got, want)
		}
	}
}
