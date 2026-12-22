package ir_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const (
	addressesCppSrc = "probe.cpp.txt"
	addressesReload = "reload"
	// addressesItems is da's binary data file, the build's, and addressesItems9 the same value with a's qty 9, which the probe reloads second (binwire's, never edited by hand: ADR-0028 §6).
	addressesItems, addressesItems9 = "da/out/items.cbin", "da/out/items9.cbin"
	addressesQty1, addressesQty9    = `{ name: "a", qty: 1 }`, `{ name: "a", qty: 9 }`
	// The checks the probe holds, pinned here so that deleting one from its source fails the test.
	addressesCppChecks = 29
)

// TestStableAddressesCpp is DECISIONS 401 and CODEGEN.md §5.9 (Addresses) compiled and run in C++: in baked data `Find("open")` is `&At(0)`, a resolved getter and a resolved element give the address `Find` gives on their target, and a repeated accessor gives the same address; a types-mode holder's `Find(1)` is `&At(0)`, and after `Holder m = std::move(*h)` (and a moved KeyedList or FlatMap) the old addresses are the new ones, while a copy has rows of its own; in a data loader a row pointer held across `Store::Reload` still reads its old value in the snapshot held. Built with every compiler, with exceptions and without.
func TestStableAddressesCpp(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, addressesProject)
	addressesCopy(t, addressesCppSrc, filepath.Join(dir, cppRunProbe))
	if err := os.MkdirAll(filepath.Join(dir, cppRunCases, addressesReload), e2eDirMode); err != nil {
		t.Fatal(err)
	}
	addressesSecond(t, dir)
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

// addressesSecond writes, beside the build's items.cbin, items9.cbin: the project built again with a's qty 9, so the probe's second Reload reads a file canon wrote (CODEGEN.md §5.11).
func addressesSecond(t *testing.T, dir string) {
	t.Helper()
	src, err := os.ReadFile(addressesProject)
	if err != nil {
		t.Fatal(err)
	}
	alt := bytes.Replace(src, []byte(addressesQty1), []byte(addressesQty9), 1)
	if bytes.Equal(alt, src) {
		t.Fatalf("%s holds no %s", addressesProject, addressesQty1)
	}
	path := filepath.Join(t.TempDir(), filepath.Base(addressesProject))
	if err := os.WriteFile(path, alt, e2eFileMode); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(cppRunBuild(t, path), filepath.FromSlash(addressesItems)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(addressesItems9)), b, e2eFileMode); err != nil {
		t.Fatal(err)
	}
}
