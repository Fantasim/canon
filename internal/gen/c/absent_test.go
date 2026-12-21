package cgen_test

import (
	"strings"
	"testing"
)

// DECISIONS 751 (2), CODEGEN.md §8a.6 CS-21, CS-22: Read writes an absent optional variant or dependent member as its kind or branch 0 and every member of that arm zero, over a view full of garbage.
func TestAbsentViewsZero(t *testing.T) {
	for _, name := range []string{"basic", "dep"} {
		files := generate(t, subject{bakedOf(t, name), cEmit(bakedOf(t, name))})
		dir := writeFiles(t, files, map[string]string{"absent.c": driver(t, "absent_"+name+".c", name+".gen.h")})
		for _, row := range hostedC99(t) {
			if got := run(t, dir, row, "absent.c", name+".gen.c"); strings.TrimSpace(got) != "ok" {
				t.Errorf("%s %s: %s", name, row.Name, got)
			}
		}
	}
}
