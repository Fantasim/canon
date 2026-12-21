package cruntime

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The copies a guard test places beside canon_c.h, and the translation units that include them.
const (
	sameDir    = "copy"
	otherDir   = "other"
	sameUnit   = "guard_same.c"
	afterUnit  = "guard_other.c"
	beforeUnit = "guard_first.c"
)

// reGuardError is the text of canon_c.h's first #error, the one its guard raises (CS-33).
var reGuardError = regexp.MustCompile(`#error "([^"]*)"`)

// CODEGEN.md §8a.8 CS-33 (DECISIONS 436, 727): two copies of one canon_c.h meet in one translation unit; a copy of another stamp, included after it or before it, stops the compile with the guard's #error.
func TestStampGuard(t *testing.T) {
	t.Parallel()
	other := strings.ReplaceAll(Header, Stamp, otherStamp(Stamp))
	guardText := reGuardError.FindStringSubmatch(Header)[1]
	for _, compiler := range []string{gccName, clangName} {
		t.Run(compiler, func(t *testing.T) {
			t.Parallel()
			path := tool(t, compiler)
			dir := scratch(t, Header, sameUnit, afterUnit, beforeUnit)
			writeFile(t, filepath.Join(dir, sameDir, headerFile), Header)
			writeFile(t, filepath.Join(dir, otherDir, headerFile), other)
			mustCC(t, dir, path, append(cStrict(), std99, syntaxOnly, sameUnit)...)
			for _, unit := range []string{afterUnit, beforeUnit} {
				out, err := cc(dir, path, append(cStrict(), std99, syntaxOnly, unit)...)
				if err == nil || !strings.Contains(out, guardText) {
					t.Errorf("%s: %s compiled (%v) without the guard's error:\n%s", compiler, unit, err, out)
				}
			}
		})
	}
}

// otherStamp is a stamp that differs from stamp in every digit.
func otherStamp(stamp string) string {
	return strings.Map(func(r rune) rune {
		return rune(hexDigits[(strings.IndexRune(hexDigits, r)+1)%len(hexDigits)])
	}, stamp)
}
