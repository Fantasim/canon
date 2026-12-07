package canon_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// API.md B1b, DECISIONS 613, 614: a build selecting TargetBin writes the value's .cbin, reported with the SHA-256 of
// the bytes written.
func TestBuildTargetBin(t *testing.T) {
	pkg := append(tierPackage("a"), []byte("emit bin { out: \"@out/a/\" }\n")...)
	fsys := newMemFS(map[string][]byte{"/law/project.canon": []byte(buildTestProject), "/law/a/a.canon": pkg})
	p := openTierProject(t, fsys)
	res, err := p.Build(context.Background(), canon.BuildOptions{Targets: []canon.Target{canon.TargetBin}})
	if err != nil {
		t.Fatalf("Build(TargetBin): %v", err)
	}
	if len(res.Check.Findings) != 0 {
		t.Errorf("findings = %v, want none", res.Check.Findings)
	}
	if len(res.Outputs) != 1 || res.Outputs[0].Target != canon.TargetBin || !strings.HasSuffix(res.Outputs[0].Path, ".cbin") {
		t.Fatalf("Build(TargetBin) outputs = %v, want one .cbin", res.Outputs)
	}
	var written []string
	for _, name := range slices.Sorted(maps.Keys(fsys.files)) {
		if strings.HasPrefix(name, "/law/out/a/") {
			written = append(written, name)
		}
	}
	if len(written) != 1 || !strings.HasSuffix(written[0], ".cbin") {
		t.Fatalf("Build(TargetBin) wrote %v, want one .cbin", written)
	}
	sum := sha256.Sum256(fsys.files[written[0]])
	if got, want := res.Outputs[0].SHA256, hex.EncodeToString(sum[:]); got != want {
		t.Errorf("SHA256 = %s, want %s (the bytes written)", got, want)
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
