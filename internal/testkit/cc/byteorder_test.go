package cc_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// generated is the file name the samples are judged under.
const generated = "x.gen.c"

// CODEGEN.md §8a.12 CBR-10 (ADR-0031 §5.4): each pattern finds each of its samples and no pattern finds a fine text.
func TestByteOrderPatterns(t *testing.T) {
	t.Parallel()
	for _, p := range cc.ByteOrderPatterns {
		for _, s := range p.Samples {
			if !slices.ContainsFunc(cc.ByteOrderFaults(generated, s), func(f string) bool { return strings.HasPrefix(f, p.Name+": ") }) {
				t.Errorf("%s does not find %q", p.Name, s)
			}
		}
		for _, s := range p.Fine {
			if found := cc.ByteOrderFaults(generated, s); len(found) != 0 {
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
		"memory copy", "memory fill or compare", "cast to a pointer of no byte type", "address taken as bytes", "union holding bytes",
		"union other than a view's", "host byte-order macro", "endian name", "string.h", "canon_c.h's little-endian load",
	}
	if !slices.Equal(names, want) || len(cc.WideReads) != len([]string{"builtin", "dereferenced", "assigned"}) {
		t.Errorf("patterns %q, %d wide reads", names, len(cc.WideReads))
	}
}

// ADR-0031 §5.4
func TestByteOrderByFile(t *testing.T) {
	t.Parallel()
	view := "union {\n    int64_t count;\n} as;"
	bits := "from = (const unsigned char *)&u;"
	for _, c := range []struct {
		file, text string
		found      bool
	}{
		{"a/x.gen.h", view, false},
		{"a/canon_c_bin.h", view, true},
		{"canon_c_bin.c", view, true},
		{"a/canon_c_bin.h", bits, false},
		{"canon_c_bin.c", bits, true},
		{"x.gen.c", bits, true},
		{"canon_c_bin.h", "t = (unsigned char *)&v;", true},
	} {
		if found := cc.ByteOrderFaults(c.file, c.text); (len(found) != 0) != c.found {
			t.Errorf("%s: %q: %v", c.file, c.text, found)
		}
	}
}

// CODEGEN.md §8a.12 CBR-13, §8a.8 CS-34: the reader's rows by name, by hand, so that a row dropped fails.
func TestReaderRows(t *testing.T) {
	t.Parallel()
	var names []string
	for _, r := range cc.ReaderRows(t) {
		if !strings.Contains(r.Name, "aarch64") { // optional (DECISIONS 740): present where the host can build them
			names = append(names, r.Name)
		}
	}
	want := []string{
		"hosted gcc x86-64", "hosted clang x86-64", "freestanding clang x86-64", "freestanding clang i386",
		"freestanding clang powerpc", "freestanding clang cortex-m4", "freestanding gcc x86-64",
		"freestanding clang armv7m-none-eabi", "freestanding clang riscv32-unknown-elf",
	}
	if !slices.Equal(names, want) {
		t.Errorf("reader rows %q", names)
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
