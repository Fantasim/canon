package ppc

import "github.com/fantasim/canonlang/internal/testkit/ppc/config"

// A Variant is a way the reader is compiled: its name, and the flags of its optimisation level and its checksum table.
type Variant struct {
	Name  string
	Flags []string
}

// Variants are -O2 with the large and with the small checksum table; under config.AllEnv, -O0 and -Os with both too.
func Variants() []Variant {
	levels := []string{optimised}
	if config.All() {
		levels = []string{optimised, unoptimised, sized}
	}
	var out []Variant
	for _, level := range levels {
		out = append(out, Variant{level, []string{level}}, Variant{level + " " + smallName, []string{level, SmallTable}})
	}
	return out
}
