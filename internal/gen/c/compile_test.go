package cgen_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// CODEGEN.md §8a.11 CT-07, §9, §8a.8 CS-30, CS-34: every types-mode output compiles warning-free (-Werror) on every reference row (hosted, freestanding, Cortex-M4, big-endian powerpc), also with CANON_C_PORTABLE_BITS, at C99, C11, C17 and C23, and its header as C++17 and C++20 from a C++ file; the defines header compiles as C on every standard row (DECISIONS 733).
func TestTypesOutputCompiles(t *testing.T) {
	rows, standard, cxx := cc.Rows(t), cc.StandardRows(t), cc.CXXRows(t)
	for _, s := range subjects(t) {
		t.Run(s.p.Name, func(t *testing.T) {
			t.Parallel()
			files := generate(t, s)
			last := s.p.Name[strings.LastIndex(s.p.Name, ".")+1:]
			sources := map[string]string{"use.cpp": driver(t, "header_use.cpp", last+".gen.h")}
			defines := strings.HasSuffix(files[len(files)-1].Path, ".defines.gen.h")
			if defines {
				sources["defines_use.c"] = driver(t, "defines_use.c", files[len(files)-1].Path)
			}
			dir := writeFiles(t, files, sources)
			for _, row := range slices.Concat(rows, standard) {
				if row.Optional && slices.Contains(row.Flags, generalRegsOnly) && holdsFloat(s.p) {
					t.Logf("%s: no double exists under %s, so a Float getter cannot compile there (reported gap)", row.Name, generalRegsOnly)
					continue
				}
				for _, flags := range [][]string{{"-O2"}, {"-Os"}, {"-O2", "-DCANON_C_PORTABLE_BITS"}} {
					cc.Object(t, dir, row, last+".gen.c", flags...)
				}
				if defines {
					cc.Object(t, dir, row, "defines_use.c")
				}
			}
			for _, row := range cxx {
				cc.Object(t, dir, row, "use.cpp")
			}
		})
	}
}
