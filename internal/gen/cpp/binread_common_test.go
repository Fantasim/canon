package cppgen_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	// shapeLeaves are the values of one group of shapeKinds a reader judges with EnterLeaveLeaf: Int8, UInt32?, Float32, String, Duration, Tone, Float? and the [Int]'s element; the Bool takes bits only and the [Int] enters a level.
	shapeLeaves = 8
	shapeEnter  = "c.Enter()"
	shapeLeaf   = "c.EnterLeaveLeaf()"
)

// shapeTemp is a std::optional local a reader would build an optional field's value in before its setter.
var shapeTemp = regexp.MustCompile(`std::optional<[^>]+> ov\d+;`)

// BINARY.md §7, CODEGEN.md §7.2, §7.6: a value entering no level (a scalar, an enum, an optional of one) is judged by Cursor::EnterLeaveLeaf, only a list enters, and an optional field is read into its storage type for its setter, absent ones through the setter too.
func TestBinReadCommonCase(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "project.canon"), []byte(stProject))
	writeBytes(t, filepath.Join(dir, "i", "i.canon"), []byte(shapeSource()))
	b := brAnalyze(t, dir)
	var reader string
	for name, content := range b.cpp { //canon:unordered one file matches
		if strings.HasSuffix(name, ".gen.cpp") {
			reader = string(content)
		}
	}
	if got := strings.Count(reader, shapeEnter); got != shapeGroups+1 {
		t.Errorf("%d values enter a level, want %d (the lists, and each row in Open<V>)", got, shapeGroups+1)
	}
	if got := strings.Count(reader, shapeLeaf); got != shapeLeaves*shapeGroups {
		t.Errorf("%d values are judged by EnterLeaveLeaf, want %d", got, shapeLeaves*shapeGroups)
	}
	if m := shapeTemp.FindString(reader); m != "" {
		t.Errorf("an optional field is read into a std::optional local: %s", m)
	}
	if !strings.Contains(reader, "set_f0n1(std::nullopt)") {
		t.Error("an absent optional is not stored through its setter")
	}
}
