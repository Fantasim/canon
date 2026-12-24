package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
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

// gen is one emit's generation: the package, its emit c, its C name plan, its layout, the header's body and the .gen.c's;
// the imports whose types it names, the headers it includes for them, and the first error naming one met (CS-16).
type gen struct {
	p        *ir.Package
	e        *ir.Emit
	pl       *ir.CNamePlan
	lay      *clayout.Package
	h        writer
	c        source
	arrays   map[string]*cArray
	types    []typeText
	stamps   []stampPair
	foreign  map[string]*foreignPkg
	includes map[string]bool
	ordinals map[string]string
	// partOver is the most lines a data emit's generated body holds (CODEGEN.md §2.11), codeReads how its reader reads each coded table's codes in order (codeInOrder).
	partOver  int
	codeReads map[*ir.Record]string
	// statics are the static names a data emit's source took, held those it may not (data_names.go).
	statics []string
	held    map[string]bool
	err     error
}

// newGen is the generation of p's emit e with every map it writes made, foreign the imports read so far: the one place a gen is made.
func newGen(p *ir.Package, e *ir.Emit, foreign map[string]*foreignPkg) *gen {
	return &gen{
		p: p, e: e, pl: ir.PlanCNames(p, e), foreign: foreign, partOver: ir.PartLines,
		arrays: map[string]*cArray{}, includes: map[string]bool{}, ordinals: map[string]string{}, codeReads: map[*ir.Record]string{}, held: map[string]bool{},
	}
}

// Generate is the C generator (ir.Generator): for p's emit c, canon_c.h (in data mode with canon_c_bin.h and canon_c_bin.c, §8a.12 CBR-12), <last>.gen.h with the type-level blocks after the headers of the imports whose types it names, <last>.gen.c, and C++'s defines header when a declaration has @cpp(defines:) (CODEGEN.md §8a.1 CS-01, §8a.4, §8a.5 CS-16, §2.7, §2.8; DECISIONS 733).
func Generate(p *ir.Package, e *ir.Emit) ([]ir.File, error) { return generate(p, e, ir.PartLines) }

// generate is Generate, a data emit's bodies cut into parts past partOver lines, written again while its source takes a static name another plan holds (data_names.go).
func generate(p *ir.Package, e *ir.Emit, partOver int) ([]ir.File, error) {
	if p == nil || e == nil || e.Target != ir.TargetC || p.Dir == "" || p.Name == "" {
		return nil, ErrEmit
	}
	if e.Mode != ir.ModeTypes && e.Mode != ir.ModeBaked && e.Mode != ir.ModeData {
		return nil, fmt.Errorf(fmtWrap, ErrEmit, e.Out)
	}
	for held := map[string]bool{}; ; {
		g := newGen(p, e, map[string]*foreignPkg{})
		g.partOver, g.held = partOver, held
		files, err := g.files()
		if err != nil {
			return nil, err
		}
		met := g.met()
		if len(met) == 0 {
			return files, nil
		}
		for _, name := range met {
			held[name] = true
		}
	}
}

// files are the emit's files: the runtime's, the header, the source, and the defines header when it has one.
func (g *gen) files() ([]ir.File, error) {
	p, e := g.p, g.e
	if problems := g.pl.Problems(); len(problems) > 0 {
		return nil, fmt.Errorf(fmtWrap, ErrNames, problems[0].Name)
	}
	lay, err := layoutOf(p, e)
	if err != nil {
		return nil, err
	}
	g.lay = lay
	err = g.sections()
	if g.err != nil { // the first cause, met before the error it may lead to
		return nil, g.err
	}
	if err != nil {
		return nil, err
	}
	last := lastSegment(p.Name)
	files, includes := g.runtimeFiles()
	files = append(files,
		ir.File{Path: last + cppruntime.HeaderSuffix, Content: fmt.Appendf(nil, headerText, p.Dir, g.pl.Guard(), runtimeFile, g.h.String(), includes+g.includeLines())},
		ir.File{Path: last + sourceSuffix, Content: fmt.Appendf(nil, sourceText, p.Dir, last+cppruntime.HeaderSuffix, g.c.String())},
	)
	defines, err := definesFile(p)
	if err != nil || defines == nil {
		return files, err
	}
	return append(files, ir.File{Path: last + cppruntime.DefinesSuffix, Content: defines}), nil
}

// runtimeFiles are the runtime's files the emit writes, and the lines of its header including those past canon_c.h: a data emit's binary reader (CODEGEN.md §8a.12 CBR-12).
func (g *gen) runtimeFiles() (files []ir.File, includes string) {
	files = []ir.File{{Path: runtimeFile, Content: []byte(cruntime.Header)}}
	if g.e.Mode != ir.ModeData {
		return files, ""
	}
	files = append(files, ir.File{Path: binHeaderFile, Content: []byte(cruntime.BinHeader)}, ir.File{Path: binSourceFile, Content: []byte(cruntime.BinSource)})
	return files, fmt.Sprintf(includeLineFormat, binHeaderFile)
}

// sections write the header in CODEGEN.md §2.7's C order, and .gen.c beside it: constants, the pool (CL-15), enums, kind and branch enums, ids, views, bound constants, each value's block.
func (g *gen) sections() error {
	if err := g.constants(); err != nil {
		return err
	}
	g.h.line(0, externArrayFormat, byteType, g.pl.Pool())
	g.h.blank()
	g.c.blank()
	g.c.array(&cArray{a: &clayout.Array{Bytes: g.lay.Pool.Bytes}, name: g.pl.Pool(), extern: true})
	if err := g.typeBlocks(); err != nil {
		return err
	}
	if err := g.bounds(); err != nil {
		return err
	}
	if err := g.constValues(); err != nil {
		return err
	}
	return g.values()
}

// typeBlocks write the type blocks (CS-04 rule 1): enums, kind and branch enums, ids, views.
func (g *gen) typeBlocks() error {
	if err := g.enums(); err != nil {
		return err
	}
	if err := g.kindEnums(); err != nil {
		return err
	}
	g.branchEnums()
	if err := g.ids(); err != nil {
		return err
	}
	return g.views()
}

// layoutOf is the package's C layout (CODEGEN.md §8a.2): a baked emit's of the values it selects, its pool holding no other's strings (DECISIONS 766 (3)); a types emit's of its types alone, its values unread (§4.8), so its pool holds the strings its helpers read and a coded table's id block comes from the table's declaration (CL-15, CL-18).
func layoutOf(p *ir.Package, e *ir.Emit) (*clayout.Package, error) {
	if e.Mode == ir.ModeBaked {
		return clayout.LayoutSelected(p, e.Values)
	}
	view := *p
	view.Fns, view.Values = nil, make([]*ir.Value, len(p.Values))
	for i, v := range p.Values {
		unread := *v
		unread.V = nil
		view.Values[i] = &unread
	}
	return clayout.Layout(&view)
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

// textf writes a formatted template, each of its lines that is not empty at depth indents.
func (w *writer) textf(depth int, format string, args ...any) {
	w.write(indented(fmt.Sprintf(format, args...), depth))
}

// lines writes text, a template of no argument, each of its lines that is not empty at depth indents.
func (w *writer) lines(depth int, text string) { w.write(indented(text, depth)) }

// indented is text with each of its lines that is not empty depth indents further in.
func indented(text string, depth int) string {
	lines := strings.SplitAfter(text, newline)
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			lines[i] = strings.Repeat(indent, depth) + l
		}
	}
	return strings.Join(lines, "")
}

// blank ends a block with an empty line.
func (w *writer) blank() { w.b.WriteString(newline) }

func (w *writer) String() string { return w.b.String() }
