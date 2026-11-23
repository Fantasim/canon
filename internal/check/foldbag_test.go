package check_test

import (
	"context"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	foldBagOwner = "package a\n\nimport b\n\nlocal record U {\n  x: Int = b.C.a\n}\n\nlocal let u: U = {}\n"
	foldBagOther = "package b\n\nrecord T {\n  a: Int = 5\n  b: Int where it > 3 = 2\n}\n\nconst C = T {}\n"
)

// DECISIONS 454, TYPES.md §1: a fold whose finding lands in another package's bag still breaks its owner: the failing `where` is the one E3206, and a value of the broken record is its W4001.
func TestFoldFindingInAnotherBagBreaksItsOwner(t *testing.T) {
	fsys := shopFS{
		shopDir + "/" + projectFile: {Data: []byte(shopProject)},
		shopDir + "/b/b.canon":      {Data: []byte(foldBagOther)},
		shopDir + "/" + builtFile:   {Data: []byte(foldBagOwner)},
	}
	p, err := build.Open(fsys, "/"+shopDir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Check(context.Background(), []string{builtPackage})
	if err != nil {
		t.Fatal(err)
	}
	want := sortedCodes([]diag.Code{diag.E3206.Def().Code, diag.W4001.Def().Code})
	if got := sortedCodes(codesOf(res.List)); !slices.Equal(got, want) {
		t.Errorf("a build reports %v, want exactly %v", got, want)
	}
}
