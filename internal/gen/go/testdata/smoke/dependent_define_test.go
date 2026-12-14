package dep_test

import (
	"testing"

	"example.com/data/bincases"
	dep "example.com/data/go/dep"
)

// CODEGEN.md §5.6, §5.8, DECISIONS 298: a define branch's key and value, looked up as it is read.
func TestDependentDefineDecode(t *testing.T) {
	things, err := dep.LoadThings("testdata/good/things.cbin")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := things.Find("b")
	if k, is := b.P().AsTwo(); !is || k != "MI_B" {
		t.Errorf("b.P().AsTwo() = %q, %v", k, is)
	}
	if v, is := b.P().AsTwoValue(); !is || v != 9 {
		t.Errorf("b.P().AsTwoValue() = %d, %v, want 9, true", v, is)
	}
	a, _ := things.Find("a")
	if _, is := a.P().AsTwoValue(); is {
		t.Error("a.P().AsTwoValue() should be false: a's branch is one")
	}
}

// CODEGEN.md §5.8, BINARY.md §6.3: a define the program's table lacks is `unknownValue`, binwire's verdict.
func TestDependentDefineMissing(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"things": func(path string) error { _, err := dep.LoadThings(path); return err },
	})
}
