package gogen_test

import (
	"strings"
	"testing"
)

const (
	noVecSrc = "testdata/novec/src"
	noVecMod = "example.com/novec"
)

// DECISIONS 594, 531 (D-KEYREAD), CONFORMANCE.md §6: a translated fn is written whenever it has a body, and tested exactly when it has vectors: nothingAt (c[k] into values of an empty enum) and its caller callsNothing get none from internal/conform, so they are written with no test, and twice keeps its test (before, the build stopped at "without conformance vectors"); the module is gofmt- and vet-clean and its conformance test passes under -race.
func TestNoVectorsWrittenUntested(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, noVecSrc)
	src, conf := string(files["go/n/n.gen.go"]), string(files["go/n/n_conformance_test.go"])
	for _, want := range []string{"func NothingAt(s string) Nothing", "func CallsNothing(s string) Nothing", "func Twice(n int64) int64"} {
		if !strings.Contains(src, want) {
			t.Errorf("n.gen.go lacks %q", want)
		}
	}
	if !strings.Contains(conf, "Twice") || strings.Contains(conf, "NothingAt") || strings.Contains(conf, "CallsNothing") {
		t.Errorf("the conformance file is not twice's alone:\n%s", conf)
	}
	files["go.mod"] = []byte("module " + noVecMod + "\n\ngo " + goVersion(t) + "\n")
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
