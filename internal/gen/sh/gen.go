package shgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Generate is the bash and env generator (ir.Generator): e's one file, every line from ir.PlanShellNames (SHELL.md SH-05-SH-12, SH-19-SH-24); p is narrowed by ir.CopyOf.
func Generate(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	paths, err := Paths(p, e)
	if err != nil {
		return nil, err
	}
	pl := ir.PlanShellNames(p, e)
	if problems := pl.Problems(); len(problems) > 0 {
		return nil, fmt.Errorf(fmtNamed, ErrNames, problems[0].Name)
	}
	w := &writer{env: e.Target == ir.TargetEnv}
	w.header(p.Dir)
	for _, d := range pl.Decls {
		if err := w.decl(d); err != nil {
			return nil, err
		}
	}
	return []ir.File{{Path: paths[0], Content: []byte(w.b.String())}}, nil
}

// Paths is the file Generate writes for e, without writing it (DECISIONS 355): e's file in its directory.
func Paths(p *ir.Package, e *ir.Emit) ([]string, error) {
	if p == nil || e == nil || e.Target != ir.TargetBash && e.Target != ir.TargetEnv || e.FileName == "" {
		return nil, ErrEmit
	}
	return []string{e.FileName}, nil
}

// writer is one file's text, and whether it is an env file's.
type writer struct {
	env bool
	b   strings.Builder
}

// header is SH-05's lines: the marker naming the package directory dir, then a bash file's ShellCheck directive.
func (w *writer) header(dir string) {
	w.b.WriteString(markerOpen + dir + markerClose)
	if !w.env {
		w.b.WriteString(shellcheckLine)
	}
}

// line is one assignment.
func (w *writer) line(name, text string) {
	w.b.WriteString(name + assign + text + lineEnd)
}

// unset is SH-10's none: a bash file unsets the name, an env file writes no line.
func (w *writer) unset(name string) {
	if !w.env {
		w.b.WriteString(unsetWord + name + lineEnd)
	}
}
