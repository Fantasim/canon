package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// TestLoopLabel: the n-th labelled loop of a function is loop<n>, counting from 1, in every target (CODEGEN.md §5.10).
func TestLoopLabel(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{{1, "loop1"}, {2, "loop2"}, {10, "loop10"}}
	for _, tc := range tests {
		if got := ir.LoopLabel(tc.n); got != tc.want {
			t.Errorf("LoopLabel(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}
