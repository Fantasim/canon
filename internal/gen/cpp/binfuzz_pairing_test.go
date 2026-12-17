package cppgen_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// binFuzzHostileHead is the dotted head of every hostile file's name: the acceptance package's path (GOLDEN-BINVERDICT's layout is flat, `<package path>.<value>.<variant>.<operator>.cbin`).
const binFuzzHostileHead = 2

// ADR-0028 section 9.7 (FUZZ-BIN-READER), owed 147: the hostile files of examples/features/binary/hostile, in the flat layout GOLDEN-BINVERDICT writes (package path, value, variant, mutation), are each read as the one value of the fuzzed package their third dotted segment names, and the files of the packages the fuzz project leaves out (staledep, fns) as every value. It fails when the pairing reads a file as a value its name does not give, or as none.
func TestBinFuzzHostilePairing(t *testing.T) {
	t.Parallel()
	values := binFuzzValues(t)
	dir := filepath.Join(binFuzzExample, binFuzzHostile)
	files, err := filepath.Glob(filepath.Join(dir, "*"+binExt))
	if err != nil || len(files) == 0 {
		t.Fatalf("%d hostile files under %s: %v", len(files), dir, err)
	}
	named := map[string]int{}
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			t.Fatal(err)
		}
		segments := strings.Split(rel, ".")
		got := binFuzzNamed(values, filepath.ToSlash(rel))
		want := values
		if slices.Contains(values, segments[binFuzzHostileHead]) {
			want = []string{segments[binFuzzHostileHead]}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s is read as %v, want %v", rel, got, want)
		}
		named[strings.Join(got, ",")]++
	}
	if len(named) < 2 {
		t.Errorf("the hostile set pairs with %v: no file is read as one value", named)
	}
}
