package cppgen

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binUsesDefine notes a ref into a load.defines table, whose value a reader looks up (CODEGEN.md §5.8).
func (g *gen) binUsesDefine() { g.binDefine = true }

// binUsesHas notes a ref looked up in a head's key column: the access struct keeps its readers' head slots.
func (g *gen) binUsesHas() { g.binHeads, g.binHas = true, true }

// binUsesDistinct notes a reader judging repeated keys.
func (g *gen) binUsesDistinct() { g.binDistinct = true }

// binHelpers writes the helpers the readers call, each once.
func (g *gen) binHelpers() {
	if !g.binHas && !g.binDistinct && !g.binDefine {
		return
	}
	g.c.line(anonOpen)
	if g.binHas {
		g.c.write(binHasKeyText)
	}
	if g.binDistinct {
		g.c.write(binKeysHelperText)
	}
	if g.binDefine {
		g.c.write(binDefineHelperText)
	}
	g.c.line(anonClose)
	g.c.blank()
}

// data reports a data-mode emit: values read from their binary data files (CODEGEN.md §2.2, §5.9).
func (g *gen) data() bool { return g.emit.Mode == ir.ModeData }

// binFile is the binary data file a data reader reads v from: <value>.cbin (BINARY.md §5.1, WIRE.md §8.6).
func binFile(v *ir.Value) string { return v.Name + types.BinaryDataExt }
