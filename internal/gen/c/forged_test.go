package cgen_test

import "testing"

// DECISIONS 751 (1), CODEGEN.md §8a.9 over CS-14: a collection's Find on a handle forged past its segment is a miss.
func TestFindForgedHandle(t *testing.T) {
	files := generate(t, subject{bakedOf(t, "basic"), cEmit(bakedOf(t, "basic"))})
	dir := writeFiles(t, files, map[string]string{"forged.c": driver(t, "forged_find.c", "basic.gen.h")})
	for _, row := range hostedC99(t) {
		if got := run(t, dir, row, "forged.c", "basic.gen.c"); got != "ok\n" {
			t.Errorf("%s: %s", row.Name, got)
		}
	}
}
