package world_test

import (
	"testing"

	"example.com/data/bincases"
	p "example.com/data/game/world/out/go"
)

// CODEGEN.md §2.8, §5.15, BINARY.md §6.3: each case's file is opened with LoadZones and its error is binwire's verdict, "ok" for none.
func TestRangeForeignReaders(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"zones": func(path string) error { _, err := p.LoadZones(path); return err },
	})
}
