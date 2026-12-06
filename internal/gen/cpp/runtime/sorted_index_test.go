package cppruntime

import (
	"strings"
	"testing"
)

// sortedIndexMain is TestSortedIndexFirstRow's driver.
const sortedIndexMain = "sorted_index_main.cpp"

// TestSortedIndexFirstRow proves CODEGEN.md §5.9 (adjudication R32) on every compiler row: SortedIndex keeps equal keys in position order, so FindSorted over 1,000 keys, half of them one repeated value, gives that value's first position.
func TestSortedIndexFirstRow(t *testing.T) {
	for _, compiler := range compilers(t) {
		t.Run(name(compiler), func(t *testing.T) {
			dir := scratch(t, Header, sortedIndexMain)
			exe := build(t, dir, compiler, sortedIndexMain, append([]string{std17, optFlag}, strict...)...)
			if got := strings.TrimSpace(execute(t, exe, "")); got != "0" {
				t.Errorf("FindSorted gives position %s of the repeated key, want its first, 0", got)
			}
		})
	}
}
