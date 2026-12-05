package ir_test

import (
	"os"
	"path/filepath"
	"testing"
)

const (
	addressesCppSrc = "probe.cpp.txt"
	addressesReload = "reload"
	// The checks the probe holds, pinned here so that deleting one from its source fails the test.
	addressesCppChecks = 29
)

// TestStableAddressesCpp is DECISIONS 401 and CODEGEN.md §5.9 (Addresses) compiled and run in C++: in baked data `Find("open")` is `&At(0)`, a resolved getter and a resolved element give the address `Find` gives on their target, and a repeated accessor gives the same address; a types-mode holder's `Find(1)` is `&At(0)`, and after `Holder m = std::move(*h)` (and a moved KeyedList or FlatMap) the old addresses are the new ones, while a copy has rows of its own; in a data loader a row pointer held across `Store::Reload` still reads its old value in the snapshot held. Built with every compiler, with exceptions and without.
func TestStableAddressesCpp(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, addressesProject)
	addressesCopy(t, addressesCppSrc, filepath.Join(dir, cppRunProbe))
	if err := os.MkdirAll(filepath.Join(dir, cppRunCases, addressesReload), e2eDirMode); err != nil {
		t.Fatal(err)
	}
	want := addressesWant(t, addressesCppSrc, addressesCppChecks)
	outs := cppRunOutputs(t, dir, nil)
	if len(outs) == 0 {
		t.Fatal("no build ran")
	}
	for _, got := range outs {
		if got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}
