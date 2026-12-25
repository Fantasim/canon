package cc_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// CODEGEN.md §8a.12 CBR-10 (ADR-0031 §5.4): each pattern finds each of its samples and no pattern finds a fine text.
func TestByteOrderPatterns(t *testing.T) {
	t.Parallel()
	for _, p := range cc.ByteOrderPatterns {
		for _, s := range p.Samples {
			if !slices.ContainsFunc(cc.ByteOrderFaults(s), func(f string) bool { return strings.HasPrefix(f, p.Name+": ") }) {
				t.Errorf("%s does not find %q", p.Name, s)
			}
		}
		for _, s := range p.Fine {
			if found := cc.ByteOrderFaults(s); len(found) != 0 {
				t.Errorf("the fine text of %s is found: %q: %v", p.Name, s, found)
			}
		}
	}
}

// ADR-0031 §5.4: the list by name, by hand, so that a pattern dropped fails.
func TestByteOrderPatternNames(t *testing.T) {
	t.Parallel()
	var names []string
	for _, p := range cc.ByteOrderPatterns {
		names = append(names, p.Name)
		if len(p.Samples) == 0 {
			t.Errorf("%s has no sample", p.Name)
		}
	}
	want := []string{
		"memory copy", "memory fill or compare", "cast to a wider pointer", "union of bytes and a wider type",
		"union other than a view's", "host byte-order macro", "endian name", "string.h", "canon_c.h's little-endian load",
	}
	if !slices.Equal(names, want) || len(cc.WideReads) != len([]string{"builtin", "dereferenced", "assigned"}) {
		t.Errorf("patterns %q, %d wide reads", names, len(cc.WideReads))
	}
}

// CODEGEN.md §8a.12 CBR-11: the C and POSIX allocators by name, by hand, so that a name dropped fails.
func TestAllocators(t *testing.T) {
	t.Parallel()
	want := []string{
		"aligned_alloc", "asprintf", "brk", "calloc", "fmemopen", "fopen", "free", "getcwd", "getdelim", "getline", "malloc",
		"memalign", "mmap", "mremap", "open_memstream", "posix_memalign", "pvalloc", "realloc", "reallocarray", "realpath",
		"sbrk", "strdup", "strndup", "valloc", "vasprintf", "wcsdup",
	}
	got := slices.Sorted(slices.Values(cc.Allocators))
	if !slices.Equal(got, want) {
		t.Errorf("Allocators are %q", got)
	}
}
