package cgen_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// codesDir holds an enum of each code type in each form of a code-to-position, and two coded tables.
const codesDir = "testdata/codes"

// codeChecks are the codes_main driver's arguments: every code, then a block checking each enum of codes and coded id of o's package.
func codeChecks(o copyOut) (every, checks string) {
	pl := ir.PlanCNames(o.view, o.e)
	add := func(typ string, codes []int64) {
		var list strings.Builder
		for _, c := range codes {
			fmt.Fprintf(&list, ", INT64_C(%d)", c)
		}
		every += list.String()
		checks += fmt.Sprintf("    {\n        static const int64_t codes[] = {%s};\n        CHECK_ALL(%s);\n    }\n", list.String()[len(", "):], typ)
	}
	for _, ty := range o.view.Types {
		e, ok := ty.(*ir.Enum)
		if !ok {
			continue
		}
		var codes []int64
		for _, m := range e.Members {
			codes = append(codes, m.Code)
		}
		add(pl.EnumName(e), codes)
	}
	for _, v := range o.view.Values {
		add(pl.IDName(v.Type.Elem.Named.(*ir.Record)), v.Type.Coded.Codes)
	}
	return every, checks
}

// codeProgram links codes_main, given o's codes, with o's sources by row, a C++ row's by the C compiler c, and returns what it prints.
func codeProgram(t *testing.T, o copyOut, row, c cc.Row, flags []string) string {
	t.Helper()
	main := "main.c"
	if strings.Contains(row.Name, "++") {
		main = "main.cpp"
	} else {
		c = row
	}
	every, checks := codeChecks(o)
	dir := writeFiles(t, o.files, map[string]string{main: driver(t, "codes_main.c", "codes.gen.h", every, checks)})
	objs := []string{cc.Object(t, dir, row, main, flags...)}
	for _, f := range o.files {
		if strings.HasSuffix(f.Path, ".c") {
			objs = append(objs, cc.Object(t, dir, c, f.Path, flags...))
		}
	}
	prog := filepath.Join(dir, "codes")
	if out, err := exec.Command(row.Compiler, append(objs, "-o", prog)...).CombinedOutput(); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
	out, err := runProgram(prog)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	return out
}

// DECISIONS 781 (1), CODEGEN.md §8a.2 CL-17, §8a.4 CS-08, CS-09: a value a program passes an enum of codes or a coded id is judged as it was passed: ToPosition gives the position of the member whose code it is and the count for any other, INT_MIN, INT_MAX, UINT_MAX and values equal to a code modulo a power of two among them; for each code type to 32 bits and one wider, in each form, of a baked and of a data emit, by gcc and clang, called from C and from C++, and with -fshort-enums.
func TestCCodePositions(t *testing.T) {
	t.Parallel()
	outs, c := copyOuts(t, codesDir), hostedC99(t)
	for i, mode := range []ir.Mode{ir.ModeBaked, ir.ModeData} {
		o := outs[i]
		if o.e.Mode != mode {
			t.Fatalf("emit %d has mode %v, want %v", i, o.e.Mode, mode)
		}
		for _, row := range append(slices.Clone(c), cc.CXXRows(t)...) {
			for _, flags := range [][]string{{"-O2"}, {"-Os", "-fshort-enums"}} {
				t.Run(fmt.Sprint(row.Name, flags, " mode ", mode), func(t *testing.T) {
					t.Parallel()
					if out := codeProgram(t, o, row, c[0], flags); out != "0 bad\n" {
						t.Error(out)
					}
				})
			}
		}
	}
}
