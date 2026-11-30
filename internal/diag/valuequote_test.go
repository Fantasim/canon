package diag_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// TestValueArgQuotesStrings proves ERRORS.md §1.3 (Value: strings quoted) with STDLIB.md §9.4's escapes.
func TestValueArgQuotesStrings(t *testing.T) {
	str := func(s string) *value.Str { return &value.Str{V: s, T: types.StringType} }
	list := &value.List{Elems: []value.Value{str("a"), str("b")}}
	m := &value.Map{Keys: []value.Value{str("k")}, Vals: []value.Value{&value.Int{V: 2}}}
	cases := []struct {
		name string
		v    diag.ValueArg
		want string
	}{
		{"a string", str("sword"), `amend path p: key "sword" does not exist`},
		{"a list of strings", list, `amend path p: key ["a", "b"] does not exist`},
		{"a map with string keys", m, `amend path p: key {"k": 2} does not exist`},
		{"an int unchanged", &value.Int{V: 7}, `amend path p: key 7 does not exist`},
		{"escapes as source writes them", str("a\"b\\c\nd"), `amend path p: key "a\"b\\c\nd" does not exist`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bag := diag.NewBag(diag.MemFiles{}, "x")
			diag.E1905.AtKey(source.Span{}, "p", c.v).Report(bag)
			if got := bag.Findings()[0].Message; got != c.want {
				t.Errorf("message %q, want %q", got, c.want)
			}
		})
	}
}
