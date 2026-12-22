package gogen_test

import (
	"strings"
	"testing"
)

const pureNamesSrc = "testdata/purenames/src"

// CODEGEN.md §3.4, §5.10, DECISIONS 524 (D-STRUCTPARAM): a split pure named like what the conformance test binds around its call (`v`, `vectors`, `t`, `testing`, `got`, `code`) is escaped, so the module builds, vets and runs every vector.
func TestPureNamesRun(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, pureNamesSrc)
	src := string(files["go/a/a.gen.go"])
	for _, pure := range []string{"v_", "t_", "vectors_", "testing_", "got_", "code_", "sum"} {
		if !strings.Contains(src, "func "+pure+"(") {
			t.Errorf("a.gen.go lacks the pure function %s", pure)
		}
	}
	files["go.mod"] = []byte("module example.com/purenames\n\ngo " + goVersion(t) + "\n")
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
