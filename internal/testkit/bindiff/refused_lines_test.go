package bindiff_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// ADR-0031 §5.2: the lines of a snapshot a driver refuses are each the good one with one fault, and name on stderr the path, the value or the word it is at.
func TestRefusedLines(t *testing.T) {
	want := []bindiff.RefusedLine{
		{Name: "the file of a value missing", Line: "a 1 c=3\n", Err: ": unread\n"},
		{Name: "a file that is not there", Line: "a 1 b=2b c=3\n", Err: "2b: unread\n"},
		{Name: "a file of no value of it", Line: "a 1 b=2 c=3 bb=2\n", Err: "bb: other\n"},
		{Name: "another's file twice", Line: "a 1 b=2 c=3 b=2\n", Err: "b: other\n"},
		{Name: "its own file twice", Line: "a 1 b=2 c=3 a=1\n", Err: "a: other\n"},
		{Name: "a file of no name", Line: "a 1 b=2 c=3 2\n", Err: "2: no path\n"},
	}
	if got := (bindiff.Request{Value: "a", Path: "1", With: "b=2 c=3"}).RefusedLines("unread", "other", "no path"); !slices.Equal(got, want) {
		t.Errorf("%+v\nwant\n%+v", got, want)
	}
	if got := (bindiff.Request{Value: "a", Path: "1", With: "b=2"}).RefusedLines("unread", "other", "no path"); got[0].Line != "a 1\n" || got[1].Line != "a 1 b=2b\n" {
		t.Errorf("of two values: %+v", got)
	}
}
