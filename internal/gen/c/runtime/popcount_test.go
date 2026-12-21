package cruntime

import (
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The instruction the builtin population count expands to on x86-64 with -mpopcnt.
const popcntInsn = "popcnt"

// CODEGEN.md §8a.8 CS-32 (DECISIONS 739): CANON_C_PORTABLE_BITS selects the portable population count even where __POPCNT__ would pick the builtin. At -O0, where neither compiler rewrites the portable count into popcnt as both do from -O1 (CS-32's "turn into popcnt"), use.c built with -mpopcnt holds popcnt without the switch and none with it.
func TestPortablePopcount(t *testing.T) {
	t.Parallel()
	if runtime.GOARCH != amd64 {
		t.Skip("-mpopcnt and popcnt are x86-64's")
	}
	for _, compiler := range []string{gccName, clangName} {
		for _, c := range []struct {
			name  string
			flags []string
		}{{"builtin", nil}, {portableName, []string{portableFlag}}} {
			t.Run(compiler+nameSep+c.name, func(t *testing.T) {
				t.Parallel()
				dir := scratch(t, Header, useSource)
				args := append(append([]string{std99, optO0, popcntFlag, compileOnly, outFlag, objectFile}, cStrict()...), c.flags...)
				mustCC(t, dir, tool(t, compiler), append(args, useSource)...)
				dump := strings.Fields(output(t, dir, objdumpName, disassemble, noRawInsn, objectFile))
				if has, want := slices.Contains(dump, popcntInsn), c.flags == nil; has != want {
					t.Errorf("%s -mpopcnt, %s: popcnt in the object %v, want %v", compiler, c.name, has, want)
				}
			})
		}
	}
}
