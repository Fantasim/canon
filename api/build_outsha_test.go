package canon_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// API.md B1b, DECISIONS 614: a build selecting TargetBin succeeds. Until BUILD-BINOWN gives build a
// bin generator it writes nothing: this test then moves to assert the .cbin outputs.
func TestBuildTargetBin(t *testing.T) {
	fsys := newMemFS(map[string][]byte{"/law/project.canon": []byte(buildTestProject), "/law/a/a.canon": tierPackage("a")})
	p := openTierProject(t, fsys)
	res, err := p.Build(context.Background(), canon.BuildOptions{Targets: []canon.Target{canon.TargetBin}})
	if err != nil {
		t.Fatalf("Build(TargetBin): %v", err)
	}
	if len(res.Outputs) != 0 {
		t.Errorf("Build(TargetBin) outputs = %v, want none before BUILD-BINOWN", res.Outputs)
	}
	if canon.TargetBin != "bin" {
		t.Errorf("TargetBin = %q, want bin", canon.TargetBin)
	}
}

// API.md §14, DECISIONS 614: Version().Binary is the binary data format version.
func TestVersionBinary(t *testing.T) {
	if got := canon.Version().Binary; got != "canon-bin/1" {
		t.Errorf("Version().Binary = %q, want canon-bin/1", got)
	}
}

// API.md §13.1 Output.SHA256, DECISIONS 614: the hex SHA-256 of the bytes written.
func TestOutputSHA256(t *testing.T) {
	fsys := newMemFS(map[string][]byte{"/law/project.canon": []byte(buildTestProject), "/law/a/a.canon": tierPackage("a")})
	p := openTierProject(t, fsys)
	res, err := p.Build(context.Background(), canon.BuildOptions{Targets: []canon.Target{canon.TargetJSON}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outputs) == 0 {
		t.Fatal("no outputs")
	}
	for _, o := range res.Outputs {
		sum := sha256.Sum256(fsys.files["/law/out"+strings.TrimPrefix(o.Path, "@out")])
		if want := hex.EncodeToString(sum[:]); o.SHA256 != want {
			t.Errorf("%s: SHA256 = %q, want %q", o.Path, o.SHA256, want)
		}
	}
}
