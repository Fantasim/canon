package catalog

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	cHeaderPath = "../../gen/c/runtime/canon_c.h.txt"
	cHeaderName = "c/runtime/canon_c.h.txt"
	cWidthText  = "value does not fit its sized integer type"
	cRangeText  = "value outside its refinement range"
)

func readCHeader(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(cHeaderPath)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ERRORS.md §1.6, §2.1: the scan reads exactly the two canon_c_signal pairs of canon_c.h.
func TestCheckRuntimeReadsCSignalCalls(t *testing.T) {
	text := readCHeader(t)
	var got []RuntimeText
	for _, line := range strings.Split(text, lineBreak) {
		for _, loc := range reRuntimeCallStart.FindAllStringIndex(line, allMatches) {
			m := reRuntimeCall.FindStringSubmatch(line[loc[0]:])
			if m == nil {
				t.Fatalf("unparsed call: %s", line)
			}
			got = append(got, RuntimeText{Code: m[runtimeCodeGroup], Text: m[runtimeTextGroup]})
		}
	}
	want := []RuntimeText{{Code: "E3201", Text: cWidthText}, {Code: "E3204", Text: cRangeText}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %v, want %v", got, want)
	}
	if err := parseSpec(t).CheckRuntime(fstest.MapFS{cHeaderName: &fstest.MapFile{Data: []byte(text)}}); err != nil {
		t.Error(err)
	}
}

// ERRORS.md §2.1: a canon_c.h pair that §1.6 does not list fails the check.
func TestCheckRuntimeRefusesCSignalPairs(t *testing.T) {
	text := readCHeader(t)
	tests := map[string]string{
		"unlisted text": strings.Replace(text, cRangeText, "value is somewhere else", 1),
		"unlisted code": strings.Replace(text, "\"E3204\"", "\"E3299\"", 1),
		"not a literal": strings.Replace(text, "\""+cWidthText+"\"", "msg", 1),
	}
	for _, name := range slices.Sorted(maps.Keys(tests)) {
		planted := tests[name]
		t.Run(name, func(t *testing.T) {
			if planted == text {
				t.Fatal("the planted copy equals the header")
			}
			fsys := fstest.MapFS{cHeaderName: &fstest.MapFile{Data: []byte(planted)}}
			if err := parseSpec(t).CheckRuntime(fsys); !errors.Is(err, errRuntime) {
				t.Errorf("got %v, want %v", err, errRuntime)
			}
		})
	}
}
