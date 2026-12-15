package build_test

import (
	"fmt"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

// rtSharedSource is a package whose `data` emit of target (cpp) writes into the directory @out/, beside its emit bin.
func rtSharedSource(pkg, target string) string {
	return fmt.Sprintf("/// %[1]s.\npackage %[1]s\n\n/// A row.\nrecord Row {\n  /// Its n.\n  n: Int\n}\n\n/// The rows.\nlet rows%[1]s: table Row = {\n  one { n: 1 }\n}\n\nemit %[2]s { out: \"@out/\", mode: data }\nemit bin { out: \"@out/\" }\n", pkg, target)
}

// CODEGEN.md §2.3, §6.3, §7.5a, WIRE.md §8.1 (E8152): the binary runtime file of two data emits into one directory is one shared file, as rt/rt.go and canon_runtime.h are.
func TestBinaryRuntimeShared(t *testing.T) {
	for _, target := range []string{"cpp"} {
		fsys := mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(rtSharedSource("a", target)), "p/b/b.canon": file(rtSharedSource("b", target))}
		res := buildTree(t, fsys, build.BuildOptions{})
		for _, f := range res.List {
			if f.Code == diag.E8152.Def().Code {
				t.Errorf("%s: %s %s", target, f.Code, f.Message)
			}
		}
	}
}
