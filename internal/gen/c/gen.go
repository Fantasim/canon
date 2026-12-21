package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

var (
	//go:embed text/header.txt
	headerText string
	//go:embed text/source.txt
	sourceText string
)

// gen is one emit's generation: the package, its emit c, its C name plan, and the header's body.
type gen struct {
	p  *ir.Package
	e  *ir.Emit
	pl *ir.CNamePlan
	h  writer
}

// Generate is the C generator (ir.Generator): for p's emit c in types or baked mode, canon_c.h, <last>.gen.h with the type-level blocks (constants, enums, kind and branch enums, ids, bound constants), <last>.gen.c, and C++'s defines header when a declaration has @cpp(defines:) (CODEGEN.md §8a.1 CS-01, §8a.4, §2.7; DECISIONS 733).
func Generate(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	if p == nil || e == nil || e.Target != ir.TargetC || p.Dir == "" || p.Name == "" {
		return nil, ErrEmit
	}
	if e.Mode != ir.ModeTypes && e.Mode != ir.ModeBaked { // stage E refuses data and embedded first: E8019 unbuilt
		return nil, fmt.Errorf(fmtWrap, ErrEmit, e.Out)
	}
	g := &gen{p: p, e: e, pl: ir.PlanCNames(p, e)}
	if problems := g.pl.Problems(); len(problems) > 0 {
		return nil, fmt.Errorf(fmtWrap, ErrNames, problems[0].Name)
	}
	if err := g.constants(); err != nil {
		return nil, err
	}
	g.enums()
	g.kindEnums()
	g.branchEnums()
	for _, section := range []func() error{g.ids, g.bounds} {
		if err := section(); err != nil {
			return nil, err
		}
	}
	last := lastSegment(p.Name)
	files := []ir.File{
		{Path: runtimeFile, Content: []byte(cruntime.Header)},
		{Path: last + cppruntime.HeaderSuffix, Content: fmt.Appendf(nil, headerText, p.Dir, g.pl.Guard(), runtimeFile, g.h.String())},
		{Path: last + sourceSuffix, Content: fmt.Appendf(nil, sourceText, p.Dir, last+cppruntime.HeaderSuffix)},
	}
	defines, err := definesFile(p)
	if err != nil || defines == nil {
		return files, err
	}
	return append(files, ir.File{Path: last + cppruntime.DefinesSuffix, Content: defines}), nil
}

// writer is a file's text, line by line.
type writer struct{ b strings.Builder }

// line writes one formatted line at depth indents.
func (w *writer) line(depth int, format string, args ...any) {
	w.b.WriteString(strings.Repeat(indent, depth))
	fmt.Fprintf(&w.b, format, args...)
	w.b.WriteString(newline)
}

// text writes one line as it is, at depth indents.
func (w *writer) text(depth int, s string) {
	w.b.WriteString(strings.Repeat(indent, depth) + s + newline)
}

// write writes s as it is: a template carries its own line breaks.
func (w *writer) write(s string) { w.b.WriteString(s) }

// blank ends a block with an empty line.
func (w *writer) blank() { w.b.WriteString(newline) }

func (w *writer) String() string { return w.b.String() }
