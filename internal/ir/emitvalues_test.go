package ir_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// WIRE.md §8.1, §8.6: an emit writes its listed values in listed order, else every public value in declaration order; a name that is no value, a name twice and a value declared twice are refused.
func TestEmitValues(t *testing.T) {
	p := &ir.Package{Name: "demo", Values: []*ir.Value{{Name: "a"}, {Name: "b"}}}
	cases := []struct {
		name string
		p    *ir.Package
		list []string
		want []string
		err  error
	}{
		{"every value", p, nil, []string{"a", "b"}, nil},
		{"listed order", p, []string{"b", "a"}, []string{"b", "a"}, nil},
		{"unknown", p, []string{"c"}, nil, ir.ErrEmitValues},
		{"twice", p, []string{"a", "a"}, nil, ir.ErrEmitValues},
		{"declared twice", &ir.Package{Values: []*ir.Value{{Name: "a"}, {Name: "a"}}}, nil, nil, ir.ErrEmitValues},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			values, err := ir.EmitValues(c.p, &ir.Emit{Values: c.list})
			var got []string
			for _, v := range values {
				got = append(got, v.Name)
			}
			if !errors.Is(err, c.err) || !slices.Equal(got, c.want) {
				t.Errorf("got %v, %v; want %v, %v", got, err, c.want, c.err)
			}
		})
	}
}
