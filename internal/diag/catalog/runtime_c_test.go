package catalog

import (
	"errors"
	"fmt"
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

// cSignals is how many canon_c_signal calls of canon_c.h the scan reads.
const cSignals = 2

// ERRORS.md §1.6, §2.1: CheckRuntime reads exactly the two canon_c_signal pairs of canon_c.h: a catalogue listing neither refuses both, one listing them accepts the header.
func TestCheckRuntimeReadsCSignalCalls(t *testing.T) {
	fsys := fstest.MapFS{cHeaderName: &fstest.MapFile{Data: []byte(readCHeader(t))}}
	err := (&Catalog{}).CheckRuntime(fsys)
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) || len(joined.Unwrap()) == 0 {
		t.Fatalf("err = %v, want the refused pairs", err)
	}
	got := err.Error()
	for _, pair := range []string{fmt.Sprintf("(E3201, %q)", cWidthText), fmt.Sprintf("(E3204, %q)", cRangeText)} {
		if !strings.Contains(got, pair) {
			t.Errorf("%s was not read:\n%s", pair, got)
		}
	}
	if n := strings.Count(got, "is not a pair"); n != cSignals {
		t.Errorf("%d calls read, want %d:\n%s", n, cSignals, got)
	}
	if err := parseSpec(t).CheckRuntime(fsys); err != nil {
		t.Error(err)
	}
}

// ERRORS.md §2.1: a canon_c_signal call is read whatever its first argument is: an address, a member, a null constant.
func TestCheckRuntimeReadsAnyFirstArgument(t *testing.T) {
	for _, arg := range []string{"&ev", "ctx->ev", "0"} {
		text := fmt.Sprintf("canon_c_signal(%s, \"E3299\", \"x\");\n", arg)
		err := parseSpec(t).CheckRuntime(fstest.MapFS{cHeaderName: &fstest.MapFile{Data: []byte(text)}})
		if err == nil || !strings.Contains(err.Error(), "E3299") {
			t.Errorf("%s: err = %v, want the unlisted pair refused", arg, err)
		}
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
