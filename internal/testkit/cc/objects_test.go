package cc_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	pureC      = "int canon_f(int v);\nint canon_f(int v) { return v + 1; }\n"
	writtenC   = "int canon_x = 1;\nint canon_set(int v);\nint canon_set(int v) { canon_x = v; return canon_x; }\n"
	pointerC   = "extern const char *const canon_p;\nconst char *const canon_p = \"x\";\n"
	tableC     = "extern const int canon_t[2];\nconst int canon_t[2] = {1, 2};\n"
	strlenC    = "#include <string.h>\nsize_t canon_len(const char *s);\nsize_t canon_len(const char *s) { return strlen(s); }\n"
	abortC     = "#include <stdlib.h>\nvoid canon_trap(void);\nvoid canon_trap(void) { abort(); }\n"
	externC    = "extern int canon_ext(void);\nint canon_call(void);\nint canon_call(void) { return canon_ext(); }\n"
	externName = "canon_ext"
	switchC    = "extern int canon_f0(void);\nextern int canon_f1(void);\nextern int canon_f2(void);\nextern int canon_f3(void);\nextern int canon_f4(void);\nextern int canon_f5(void);\nint canon_sw(int v);\nint canon_sw(int v) {\n\tswitch (v) {\n\tcase 0: return canon_f0();\n\tcase 1: return canon_f1();\n\tcase 2: return canon_f2();\n\tcase 3: return canon_f3();\n\tcase 4: return canon_f4();\n\tcase 5: return canon_f5();\n\tdefault: return 0;\n\t}\n}\n"
	tentativeC = "int canon_tentative;\nint canon_read(void);\nint canon_read(void) { return canon_tentative; }\n"
	picFlag    = "-fPIC"
	strlenName = "strlen"
)

// built compiles src on row at -O2 and returns the object.
func built(t *testing.T, row cc.Row, text string, extra ...string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, srcName, text)
	return cc.Object(t, dir, row, srcName, append([]string{optO2}, extra...)...)
}

// hostedRows are the reference rows that link a hosted C library.
func hostedRows(t *testing.T) []cc.Row {
	t.Helper()
	var hosted []cc.Row
	for _, r := range cc.Rows(t) {
		if r.Hosted {
			hosted = append(hosted, r)
		}
	}
	return hosted
}

// ADR-0030 §7.4 (DECISIONS 728): Size reads size -A, and a written global is .data bytes while a pure function has none.
func TestSize(t *testing.T) {
	for _, row := range hostedRows(t) {
		t.Run(row.Name, func(t *testing.T) {
			pure := cc.Size(t, built(t, row, pureC))
			if _, ok := pure[".text"]; !ok || len(cc.DataSections(pure)) != 0 {
				t.Errorf("pure function: sections %v, data %v", pure, cc.DataSections(pure))
			}
			if got := cc.DataSections(cc.Size(t, built(t, row, tentativeC))); !slices.Equal(got, []string{".bss"}) {
				t.Errorf("tentative definition: data sections %v, want [.bss]", got)
			}
			written := cc.DataSections(cc.Size(t, built(t, row, writtenC)))
			if !slices.Equal(written, []string{".data"}) {
				t.Errorf("written global: data sections %v, want [.data]", written)
			}
		})
	}
}

// ADR-0030 §7.4 (DECISIONS 728): a pointer in const data is a relocation against data under -fPIC; a table of integers is not.
func TestRelocs(t *testing.T) {
	for _, row := range hostedRows(t) {
		t.Run(row.Name, func(t *testing.T) {
			if got := cc.Relocs(t, built(t, row, tableC, picFlag)); len(got) != 0 {
				t.Errorf("integer table: relocations %v", got)
			}
			if got := cc.Relocs(t, built(t, row, switchC, picFlag)); len(got) != 0 {
				t.Errorf("jump table: relocations %v (DECISIONS 740: .rodata does not count)", got)
			}
			if got := cc.Relocs(t, built(t, row, pointerC, picFlag)); len(got) == 0 {
				t.Error("pointer in const data: no relocation found")
			}
		})
	}
}

// CODEGEN.md §8a.8 CS-34 (CT-09): a call to strlen is outside the hosted rows' {abort}; abort alone is inside.
func TestUndefinedSymbols(t *testing.T) {
	for _, row := range hostedRows(t) {
		t.Run(row.Name, func(t *testing.T) {
			if !slices.Equal(row.Allowed(), []string{cc.TrapSymbol}) {
				t.Errorf("Allowed() = %v", row.Allowed())
			}
			got := cc.UndefinedSymbols(t, built(t, row, strlenC))
			if bad := row.Unexpected(got); !slices.Equal(bad, []string{strlenName}) {
				t.Errorf("strlen: unexpected %v of %v", bad, got)
			}
			got = cc.UndefinedSymbols(t, built(t, row, abortC))
			if bad := row.Unexpected(got); len(bad) != 0 || !slices.Equal(got, []string{cc.TrapSymbol}) {
				t.Errorf("abort: symbols %v, unexpected %v", got, bad)
			}
		})
	}
	for _, row := range cc.Rows(t) {
		if row.Hosted {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			if len(row.Allowed()) != 0 {
				t.Errorf("freestanding row allows %v", row.Allowed())
			}
			if got := cc.UndefinedSymbols(t, built(t, row, pureC)); len(got) != 0 {
				t.Errorf("pure function: undefined %v", got)
			}
			if got := cc.UndefinedSymbols(t, built(t, row, externC)); !slices.Equal(row.Unexpected(got), []string{externName}) {
				t.Errorf("external call: undefined %v", got)
			}
		})
	}
}
