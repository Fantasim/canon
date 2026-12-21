package cgen

import (
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// DeclaredBlocks are p's type blocks as an importer writes and hashes them (DECISIONS 756 (1), 757), their stamps
// written: what p's own header must hold, byte for byte.
func DeclaredBlocks(p *ir.Package, e *ir.Emit) ([]string, error) {
	g := &gen{p: p, e: e, pl: ir.PlanCNames(p, e), arrays: map[string]*cArray{}, foreign: map[string]*foreignPkg{}, includes: map[string]bool{}}
	f, err := g.typeBlocksOf(p, e)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(f.types))
	for _, t := range f.types {
		text := t.text
		for _, s := range f.stamps {
			text = strings.ReplaceAll(text, s.zero, s.real)
		}
		out = append(out, text)
	}
	return out, nil
}
