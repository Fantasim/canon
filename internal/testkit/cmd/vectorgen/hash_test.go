package main

import (
	"flag"
	"os"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/benchkit"
)

// hashN and hashRecv are the golden hash's fixed generation input (seed defaultSeed).
const (
	hashN    = "300"
	hashRecv = "7"
)

// hashPath is the pinned sha256 of the written tree; go test -update rewrites it.
const hashPath = "testdata/hash.sha256"

var update = flag.Bool("update", false, "rewrite "+hashPath+" instead of comparing it")

// ADR-0027 §13.4(b): the sha256 of the -n 300 -recv 7 tree pins the probe; -update rewrites it.
func TestGoldenHash(t *testing.T) {
	got, err := benchkit.TreeHash(writeTo(t, "-n", hashN, "-recv", hashRecv))
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(hashPath, []byte(got+"\n"), filePerm); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(hashPath)
	if err != nil {
		t.Fatalf("%v (run -update after a deliberate change)", err)
	}
	if string(want) != got+"\n" {
		t.Errorf("hash of -n %s -recv %s changed:\n got  %s\n want %s(run -update if intentional)", hashN, hashRecv, got, want)
	}
}
