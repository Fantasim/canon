package dep_test

import (
	"testing"

	"example.com/data/bincases"
	dep "example.com/data/go/dep"
)

// CODEGEN.md §5.6: an untagged dependent value decoded from the discriminant an earlier field
// of the same record already holds (ArgField, no further path).
func TestDependentDecode(t *testing.T) {
	things, err := dep.LoadThings("testdata/good/things.cbin")
	if err != nil {
		t.Fatal(err)
	}
	a, ok := things.Find("a")
	if !ok {
		t.Fatal("a not found")
	}
	if v, is := a.P().AsOne(); !is || v != 42 {
		t.Errorf("a.P().AsOne() = %d, %v, want 42, true", v, is)
	}
	if _, is := a.P().AsTwo(); is {
		t.Error("a.P().AsTwo() should be false: a's branch is one")
	}
	if a.P().Branch() != dep.PBranchOne {
		t.Errorf("a.P().Branch() = %v, want PBranchOne", a.P().Branch())
	}

	b, ok := things.Find("b")
	if !ok {
		t.Fatal("b not found")
	}
	if v, is := b.P().AsTwo(); !is || v != "hi" {
		t.Errorf("b.P().AsTwo() = %q, %v, want \"hi\", true", v, is)
	}
	if _, is := b.P().AsOne(); is {
		t.Error("b.P().AsOne() should be false: b's branch is two")
	}
}

// CODEGEN.md §5.6, BINARY.md §4.11, §6.3 (D10): a tag the record's discriminant does not select is `armMismatch`, a discriminant selecting a Never arm is `arm`: binwire's verdicts, the files built by a test.
func TestDependentUnknownCase(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"things": func(path string) error { _, err := dep.LoadThings(path); return err },
	})
}
