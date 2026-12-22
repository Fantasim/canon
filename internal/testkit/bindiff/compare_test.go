package bindiff_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// ADR-0028 §9.6 Decision 2: "compare full texts, offsets included": the same dump or the same refusal text agrees; a refusal of the same variant at another offset, another dump, or an acceptance against a refusal does not.
func TestAgreeFullText(t *testing.T) {
	pad := func(at int64) bindiff.Result { return bindiff.Result{Err: diag.E8154.TextPadding("v.cbin", at)} }
	cases := []struct {
		name      string
		got, want bindiff.Result
		agree     bool
	}{
		{"the same dump", bindiff.Result{OK: true, Dump: "R1\n"}, bindiff.Result{OK: true, Dump: "R1\n"}, true},
		{"another dump", bindiff.Result{OK: true, Dump: "R1\n"}, bindiff.Result{OK: true, Dump: "R2\n"}, false},
		{"the same refusal", pad(46), pad(46), true},
		{"the same variant elsewhere", pad(46), pad(47), false},
		{"accepted against refused", bindiff.Result{OK: true}, pad(46), false},
		{"an address check", bindiff.Result{Err: "addr 0"}, bindiff.Result{OK: true}, false},
	}
	for _, c := range cases {
		if got := bindiff.Agree(c.got, c.want); got != c.agree {
			t.Errorf("%s: Agree = %v", c.name, got)
		}
	}
}

// ADR-0028 §9.6 Decision 2: Compare pairs results file by file, reports each disagreement with both texts, and refuses lists of other files (ErrUnpaired).
func TestCompare(t *testing.T) {
	s := sampleNamed(t, "vec.scalars")
	bad := slices.Clone(s.file)
	bad[15] = 1
	bindiff.Reseal(bad)
	var want []bindiff.Result
	for i, f := range [][]byte{s.file, bad} {
		r, err := bindiff.Reference(s.p, s.v, f, binwire.Strict, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Path = []string{"good", "bad"}[i]
		want = append(want, r)
	}
	got := []bindiff.Result{want[0], {Path: "bad", Err: diag.E8154.TextReserved("scalars.cbin", 14)}}
	d, err := bindiff.Compare(got, want)
	if err != nil || len(d) != 1 || d[0].Path != "bad" || d[0].Want != "ERR "+diag.E8154.TextReserved("scalars.cbin", 15)+"\n" {
		t.Errorf("Compare: %+v, %v", d, err)
	}
	if _, err := bindiff.Compare(got[:1], want); !errors.Is(err, bindiff.ErrUnpaired) {
		t.Errorf("one result for two files: %v", err)
	}
	if _, err := bindiff.Compare([]bindiff.Result{want[0]}, []bindiff.Result{{OK: true, Dump: want[0].Dump}}); !errors.Is(err, bindiff.ErrUnpaired) {
		t.Errorf("a reference result with no path: %v", err)
	}
	if _, err := bindiff.Compare([]bindiff.Result{want[1], want[0]}, want); !errors.Is(err, bindiff.ErrUnpaired) {
		t.Errorf("results of other files: %v", err)
	}
}

// ADR-0028 §9.6 Decision 3: Coverage counts first failures and lists, in ERRORS.md's order, the variants no file gives, but those excepted.
func TestCoverageMissing(t *testing.T) {
	var all []string
	for _, v := range diag.E8154.Def().Variants {
		all = append(all, v.Name)
	}
	c := bindiff.Coverage{}
	c.Add("")
	for _, v := range all[2:] {
		c.Add(v)
	}
	if got := c.Missing(); !slices.Equal(got, all[:2]) {
		t.Errorf("Missing() = %v, want %v", got, all[:2])
	}
	if got := c.Missing(all[0]); !slices.Equal(got, all[1:2]) {
		t.Errorf("Missing(%s) = %v", all[0], got)
	}
}

// plantedOf is a reader that accepts every file the reference refuses first with variant.
func plantedOf(s sample, variant string) bindiff.Reading {
	return func(c bindiff.Case) bindiff.Result {
		if variantIn(s, c) == variant {
			return bindiff.Result{OK: true}
		}
		return referenceOf(s)(c)
	}
}

// referenceOf is binwire.Verdict's reading of a sample's cases, in each case's mode.
func referenceOf(s sample) bindiff.Reading {
	return func(c bindiff.Case) bindiff.Result {
		r, _ := bindiff.Reference(s.p, s.v, c.File, c.Mode, c.Held)
		return r
	}
}

// variantIn is the reference's first refusal of a case, in its mode.
func variantIn(s sample, c bindiff.Case) string {
	_, err := binwire.Verdict(s.p, s.v, c.File, binwire.Reader{Label: s.v.Name + ".cbin", Mode: c.Mode, Held: c.Held})
	var r *binwire.RefusalError
	if errors.As(err, &r) {
		return r.Variant
	}
	return ""
}

// ADR-0028 §9.6 Decision 4: Unexposed, TestPlantedCheck's harness (binwire's tests run it with RemoveCheck), names no variant for a reader that refuses nothing its variant's first failures refuse, and every variant for a reader that removes nothing; scratch, which only a C reader meets (ADR-0031 §6.1), is not asked of either.
func TestUnexposed(t *testing.T) {
	var variants []string
	for _, v := range diag.E8154.Def().Variants {
		if !slices.Contains([]string{"noValue", "attachLength", "fetchLength", "scratch"}, v.Name) {
			variants = append(variants, v.Name)
		}
	}
	all := hostileOf(t)
	unexposed := slices.Clone(variants)
	for _, s := range samples(t) {
		ref := referenceOf(s)
		left := bindiff.Unexposed(all[s.name], unexposed, ref, func(v string) bindiff.Reading { return plantedOf(s, v) })
		unexposed = left
		if none := bindiff.Unexposed(all[s.name], variants, ref, func(string) bindiff.Reading { return ref }); !slices.Equal(none, variants) {
			t.Fatalf("%s: a reader that removes no check exposes %d variants", s.name, len(variants)-len(none))
		}
	}
	if len(unexposed) > 0 {
		t.Errorf("no file exposes a reader without %v", unexposed)
	}
}

// ADR-0028 §9.6 Decision 1: the expected side writes a refusal's text as one line, a backslash, a line feed and a carriage return as \\, \n and \r, so a refusal naming a key with them is an `ERR` line a driver prints; one place, Reference.
func TestReferenceEscapesTheRefusalText(t *testing.T) {
	s := sampleNamed(t, "vec.statuses")
	file := slices.Clone(s.file)
	at := bytes.LastIndex(file, []byte("closed"))
	copy(file[at:], "c\n\\\rd")
	file = bindiff.Reseal(file)
	_, err := binwire.Verdict(s.p, s.v, file, binwire.Reader{Label: "statuses.cbin", Mode: binwire.TypeScript})
	var r *binwire.RefusalError
	if !errors.As(err, &r) {
		t.Fatalf("the mutant is accepted: %v", err)
	}
	raw := r.Text("statuses.cbin")
	got, err := bindiff.Reference(s.p, s.v, file, binwire.TypeScript, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(raw, `\`, `\\`), "\n", `\n`), "\r", `\r`)
	if !strings.ContainsAny(raw, "\n\r") || got.Err != want || strings.ContainsAny(got.Err, "\n\r") {
		t.Errorf("refused %q, Reference gives %q, want %q", raw, got.Err, want)
	}
}
