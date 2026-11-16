package ir

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/value"
)

const (
	writtenTries  = 3
	writtenGrowth = 16
	writtenFloor  = 5 * time.Millisecond
	writtenSmall  = 12
	writtenLarge  = 26
)

// writtenChain is w_depth, each w_i holding w_(i-1) twice, over leaf.
func writtenChain(depth int, leaf *value.List) *value.List {
	w := leaf
	for range depth {
		w = &value.List{Elems: []value.Value{w, w}}
	}
	return w
}

// fastestWritten is the least of writtenTries times of written over a chain of depth empty lists.
func fastestWritten(depth int) time.Duration {
	chain := writtenChain(depth, &value.List{})
	best := time.Duration(math.MaxInt64)
	for range writtenTries {
		start := time.Now()
		if written(chain) {
			return 0
		}
		best = min(best, time.Since(start))
	}
	return best
}

// ADR-0027 §17.3, DECISIONS 507: `written` walks a shared list once, so a chain of empty lists takes linear time.
func TestWrittenSharedChainScale(t *testing.T) {
	small := fastestWritten(writtenSmall)
	if large := fastestWritten(writtenLarge); large > writtenGrowth*max(small, writtenFloor) {
		t.Errorf("depth %d: %v, depth %d: %v, more than %dx", writtenSmall, small, writtenLarge, large, writtenGrowth)
	}
}

// plainWritten is the reference: written without a memo.
func plainWritten(v value.Value) bool {
	switch x := v.(type) {
	case nil, *value.None:
		return false
	case *value.List:
		return slices.ContainsFunc(x.Elems, plainWritten)
	}
	return true
}

// ADR-0027 §17.3, DECISIONS 507: the memoised `written` answers as the plain recursion does, with a written leaf first, in the middle, last or nowhere, under shared lists.
func TestWrittenMatchesPlain(t *testing.T) {
	empty, present := &value.List{}, &value.Int{V: 1}
	cases := []struct {
		name  string
		build func() value.Value
	}{
		{"first", func() value.Value { return &value.List{Elems: []value.Value{present, empty, empty}} }},
		{"middle", func() value.Value { return &value.List{Elems: []value.Value{empty, present, empty}} }},
		{"last", func() value.Value {
			shared := &value.List{Elems: []value.Value{empty, &value.None{}}}
			return &value.List{Elems: []value.Value{shared, shared, &value.List{Elems: []value.Value{shared, present}}}}
		}},
		{"none", func() value.Value { return writtenChain(4, empty) }},
		{"shared leaf", func() value.Value { return writtenChain(4, &value.List{Elems: []value.Value{present}}) }},
		{"nil element", func() value.Value { return &value.List{Elems: []value.Value{nil, empty}} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := c.build()
			if got, want := written(v), plainWritten(v); got != want {
				t.Errorf("written = %v, plain = %v", got, want)
			}
		})
	}
}

// ADR-0027 §17.3, DECISIONS 507: one set serves every field of a literal, so a list found written stays written when met again.
func TestWrittenSetKeepsPositives(t *testing.T) {
	inner := &value.List{Elems: []value.Value{&value.Int{V: 1}}}
	s := writtenSet{}
	if !s.written(&value.List{Elems: []value.Value{inner}}) || !s.written(inner) {
		t.Error("a list found written was remembered as holding nothing written")
	}
}
