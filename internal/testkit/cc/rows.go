package cc

import (
	"slices"
	"strings"
	"testing"
)

// ReaderRows are Rows and CODEGEN.md §8a.12 CBR-13's freestanding armv7m and riscv32, made from the Cortex-M4 row.
func ReaderRows(t *testing.T) []Row {
	t.Helper()
	rows := Rows(t)
	i := slices.IndexFunc(rows, func(r Row) bool { return r.Name == cortexM4Row })
	if i < 0 {
		t.Fatal(noRowMsg + cortexM4Row)
	}
	m4 := rows[i]
	for _, target := range []string{targetArmv7m, targetRiscv32} {
		row := m4
		row.Name = freestandingName + strings.TrimPrefix(target, targetFlag)
		row.Flags = append([]string{target}, slices.DeleteFunc(slices.Clone(m4.Flags), func(f string) bool {
			return strings.HasPrefix(f, targetFlag) || f == cortexM4
		})...)
		rows = append(rows, row)
	}
	return rows
}

// GivesFloat reports that a generated header declares a function that returns a double or a float, which no row without
// floating-point registers can compile (DECISIONS 750 (5)).
func GivesFloat(header []byte) bool { return reFloatByValue.Match(header) }
