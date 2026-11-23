package cppgen

import (
	"regexp"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
)

// WrittenGuard is the error gen/cpp gives a hook of another package's class its owner does not write.
func WrittenGuard(h ir.CppHook) error {
	g := &gen{}
	g.written(h)
	return g.err
}

// DocBlockText is the block form of a doc text at depth 0, as gen/cpp writes it.
func DocBlockText(text string) string {
	g := &gen{}
	g.docBlock(0, text)
	return g.h.String()
}

// PatternData is re's kPattern table as the numbers gen/cpp writes, for the matcher's differential test.
func PatternData(re *regexp.Regexp) ([]int, error) {
	a, err := ir.CompilePattern(re)
	if err != nil {
		return nil, err
	}
	return slices.Concat(patternRows(a)...), nil
}

// GenerateWithPartLines is Generate with a function body budget of partLines lines instead of ir.PartLines, to cut small fixtures (CODEGEN.md §2.11).
func GenerateWithPartLines(p *ir.Package, e *ir.Emit, partLines int) ([]ir.File, error) {
	return generate(p, e, partLines)
}

// TranslatedFns are the C++ names of p's translated fns and methods under emit e, each with its fn, and the names a local of one is renamed for whatever its body writes (takenNames, CODEGEN.md §3.4).
func TranslatedFns(p *ir.Package, e *ir.Emit) (map[string]*ir.ExportFn, map[string]bool, error) {
	g := newGen(p, e)
	g.plan()
	if g.err != nil {
		return nil, nil, g.err
	}
	fns := map[string]*ir.ExportFn{}
	for _, fn := range g.pkgFns {
		fns[g.pl.FnName(fn)] = fn
	}
	for _, m := range g.methods {
		fns[g.pl.PureName(g.className(m.class), m.fn)] = m.fn
	}
	return fns, g.takenNames(), nil
}

// GenerateWithTaken is Generate with taken in place of takenNames: what a body writes bare must protect itself.
func GenerateWithTaken(p *ir.Package, e *ir.Emit, taken map[string]bool) ([]ir.File, error) {
	g := newGen(p, e)
	g.partLines = ir.PartLines
	g.taken = taken
	g.plan()
	if g.err != nil {
		return nil, g.err
	}
	files := g.files()
	return files, g.err
}
