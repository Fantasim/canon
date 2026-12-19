package shgen_test

import (
	"errors"
	"slices"
	"testing"

	shgen "github.com/fantasim/canonlang/internal/gen/sh"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// Paths is the file Generate writes, without writing it (DECISIONS 355): e's file name in its directory.
func TestPaths(t *testing.T) {
	for _, target := range []ir.Target{ir.TargetBash, ir.TargetEnv} {
		p := resourcestudio()
		e := emit(p, target, "out.file", "")
		paths, err := shgen.Paths(p, e)
		if err != nil || !slices.Equal(paths, []string{"out.file"}) {
			t.Errorf("target %d: %v %v", target, paths, err)
		}
	}
}

// A nil package or emit, another target, or an emit with no file is no emit of this generator.
func TestNotAShellEmit(t *testing.T) {
	p := resourcestudio()
	rows := []struct {
		name string
		p    *ir.Package
		e    *ir.Emit
	}{
		{"nil package", nil, &ir.Emit{Target: ir.TargetBash, FileName: "a.sh"}},
		{"nil emit", p, nil},
		{"json", p, &ir.Emit{Target: ir.TargetJSON, FileName: "a.json"}},
		{"no file", p, &ir.Emit{Target: ir.TargetBash}},
	}
	for _, r := range rows {
		if _, err := shgen.Generate(r.p, r.e); !errors.Is(err, shgen.ErrEmit) {
			t.Errorf("%s: Generate %v, want ErrEmit", r.name, err)
		}
		if _, err := shgen.Paths(r.p, r.e); !errors.Is(err, shgen.ErrEmit) {
			t.Errorf("%s: Paths %v, want ErrEmit", r.name, err)
		}
	}
}

// SH-15-SH-17: a plan with a problem stage E reports (here PATH, reserved in bash) is never written.
func TestPlanProblemRefused(t *testing.T) {
	p := pkg("a", nil, let("path", tString, str("/x")))
	if _, err := shgen.Generate(p, emit(p, ir.TargetBash, "a.sh", "")); !errors.Is(err, shgen.ErrNames) {
		t.Fatalf("err %v, want ErrNames", err)
	}
}

// SH-13: a value no shell form holds (here a Range where the plan has an Int scalar) is a refusal stage E should have made.
func TestNoFormRefused(t *testing.T) {
	p := pkg("a", nil, let("n", tInt, &value.Range{Start: 1}))
	if _, err := shgen.Generate(p, emit(p, ir.TargetBash, "a.sh", "")); !errors.Is(err, shgen.ErrForm) {
		t.Fatalf("err %v, want ErrForm", err)
	}
}

// SH-23-SH-25: a string stage E refuses is a defect when it reaches the generator: rule B's classes under env, U+0000 in both, an empty key in bash.
func TestStringRefused(t *testing.T) {
	m := mapOf(tString, tString)
	rows := []struct {
		name   string
		target ir.Target
		v      *ir.Value
	}{
		{"env: $ anywhere (envChar)", ir.TargetEnv, let("s", tString, str("a$b"))},
		{"env: # anywhere (envChar)", ir.TargetEnv, let("s", tString, str("a#b"))},
		{"env: a quote (envChar)", ir.TargetEnv, let("s", tString, str("it's"))},
		{"env: a tab inside (envChar)", ir.TargetEnv, let("s", tString, str("a\tb"))},
		{"env: a line break (envChar)", ir.TargetEnv, let("s", tString, str("a\nb"))},
		{"env: U+0085, a C1 control (envChar)", ir.TargetEnv, let("s", tString, str("a\xc2\x85b"))},
		{"env: a space at the start (envEnd)", ir.TargetEnv, let("s", tString, str(" a"))},
		{"env: U+3000 at the end (envEnd)", ir.TargetEnv, let("s", tString, str("a\xe3\x80\x80"))},
		{"env: U+FEFF at the end (envEnd)", ir.TargetEnv, let("s", tString, str("a\xef\xbb\xbf"))},
		{"env: a line past 65,535 bytes (envLine)", ir.TargetEnv, let("s", tString, str(longText(65534)))},
		{"env: U+0000 (nul)", ir.TargetEnv, let("s", tString, str("a\x00"))},
		{"bash: U+0000 in a value (nul)", ir.TargetBash, let("s", tString, str("a\x00"))},
		{"bash: U+0000 in a key (nul)", ir.TargetBash, let("m", m, mapv(m, str("\x00"), str("v")))},
		{"bash: an empty key (emptyKey)", ir.TargetBash, let("m", m, mapv(m, str(""), str("v")))},
	}
	for _, r := range rows {
		p := pkg("a", nil, r.v)
		if _, err := shgen.Generate(p, emit(p, r.target, "a.file", "")); !errors.Is(err, shgen.ErrString) {
			t.Errorf("%s: err %v, want ErrString", r.name, err)
		}
	}
}

// SH-23, SH-24: interior white space other than a tab is written; a line of exactly 65,535 bytes is written.
func TestEnvWritten(t *testing.T) {
	p := pkg("a", nil, let("s", tString, str(longText(65533))), let("t", tString, str("a b\xe3\x80\x80c")))
	got := generate(t, p, emit(p, ir.TargetEnv, "a.env", ""))
	if want := lines(bashHeader, "S="+longText(65533), "T=a b\xe3\x80\x80c"); got != want {
		t.Fatalf("a %d-byte file, want %d", len(got), len(want))
	}
	if read := readEnv(t, got); len(read) != 2 || read["S"] != longText(65533) || read["T"] != "a b\xe3\x80\x80c" {
		t.Errorf("read back %d names, other bytes", len(read))
	}
}

// longText is n bytes of x.
func longText(n int) string { return string(slices.Repeat([]byte("x"), n)) }
