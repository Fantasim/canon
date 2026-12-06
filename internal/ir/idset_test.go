package ir_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// spanCodes are n codes: 0 to n-2 in order, then last, so the span is last + 1 over n members.
func spanCodes(n int, last int64) []int64 {
	out := make([]int64, 0, n)
	for i := range n - 1 {
		out = append(out, int64(i))
	}
	return append(out, last)
}

// TestCodeIndexOf proves CODEGEN.md §5.2's "From a code to a position" (DECISIONS 620; ADR-0028 §5.5, §5.12): offset when each code is the first plus its position, in table order; else direct when the span, max − min + 1, is at most 8 × the member count and at most 2^20; else search; computed in uint64, so the whole Int range neither overflows nor wraps; no member is offset at 0.
func TestCodeIndexOf(t *testing.T) {
	directMembers := ir.CodeDirectMaxSlots / ir.CodeDirectSlotsPerMember // 8n = 2^20 exactly
	tests := []struct {
		name  string
		codes []int64
		want  ir.CodeIndex
	}{
		{"offset from 6000", []int64{6000, 6001, 6002}, ir.CodeIndex{Kind: ir.CodeOffset, First: 6000}},
		{"offset of negative codes", []int64{-2, -1, 0}, ir.CodeIndex{Kind: ir.CodeOffset, First: -2}},
		{"a single member is offset", []int64{42}, ir.CodeIndex{Kind: ir.CodeOffset, First: 42}},
		{"no member is offset at 0", nil, ir.CodeIndex{Kind: ir.CodeOffset}},
		{"span 8N is direct", []int64{0, 10, 20, 31}, ir.CodeIndex{Kind: ir.CodeDirect, First: 0, Span: 32}},
		{"span 8N+1 is search", []int64{0, 10, 20, 32}, ir.CodeIndex{Kind: ir.CodeSearch, First: 0}},
		{"direct counts from the smallest code", []int64{-5, 3, -1}, ir.CodeIndex{Kind: ir.CodeDirect, First: -5, Span: 9}},
		{"span 2^20 is direct", spanCodes(directMembers, ir.CodeDirectMaxSlots-1), ir.CodeIndex{Kind: ir.CodeDirect, First: 0, Span: ir.CodeDirectMaxSlots}},
		{"span 2^20+1 is search, though under 8N", spanCodes(directMembers+1, ir.CodeDirectMaxSlots), ir.CodeIndex{Kind: ir.CodeSearch, First: 0}},
		{"MinInt64 and MaxInt64 do not overflow", []int64{math.MinInt64, math.MaxInt64}, ir.CodeIndex{Kind: ir.CodeSearch, First: math.MinInt64}},
		{"MaxInt64 then MinInt64 do not wrap into offset", []int64{math.MaxInt64, math.MinInt64}, ir.CodeIndex{Kind: ir.CodeSearch, First: math.MinInt64}},
		{"offset up to MaxInt64", []int64{math.MaxInt64 - 1, math.MaxInt64}, ir.CodeIndex{Kind: ir.CodeOffset, First: math.MaxInt64 - 1}},
		{"offset from MinInt64", []int64{math.MinInt64, math.MinInt64 + 1}, ir.CodeIndex{Kind: ir.CodeOffset, First: math.MinInt64}},
		{"consecutive codes out of position order are direct, never offset", []int64{2, 1, 3}, ir.CodeIndex{Kind: ir.CodeDirect, First: 1, Span: 3}},
		{"sparse codes out of position order are search, never offset", []int64{100, 1}, ir.CodeIndex{Kind: ir.CodeSearch, First: 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ir.CodeIndexOf(tc.codes); got != tc.want {
				t.Errorf("CodeIndexOf = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// ExampleCodeIndexOf shows the three strategies: codes 5, 6, 7 are offset from 5; 1, 3, 8 fill a direct table of 8 slots; 1 and 100 are searched.
func ExampleCodeIndexOf() {
	fmt.Println(ir.CodeIndexOf([]int64{5, 6, 7}), ir.CodeIndexOf([]int64{1, 3, 8}), ir.CodeIndexOf([]int64{1, 100}))
	// Output: {0 5 0} {1 1 8} {2 1 0}
}
