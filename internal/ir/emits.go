package ir

import (
	"path"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// emitSite is an emit with its declaration and the spans findings point at.
type emitSite struct {
	e        *Emit
	decl     *syntax.EmitDecl
	file     *syntax.File
	outSpan  source.Span     // the out entry this copy writes, or the out option
	outs     []check.OutText // the out entries, a root name's expansion included, one per copy (CODEGEN.md §2.1)
	index    int             // which entry of outs this site writes: 0 for the first
	display  string          // the output as a display path (WIRE.md §2.3)
	unmapped bool            // a go emit whose resolved directory is under no go_module root (E8007)
	named    bool            // a go emit that writes its package, so none is defaulted from out
	refused  bool            // a go emit whose package check refused (E8009, or E1132 for an interpolation), written, defaulted, or none for want of an out (decisions 213, 215)
	modeSpan source.Span     // the mode option's value, or none without one
	badHead  bool            // a c emit whose header check refused (E8009 `cHeader`, `kind`): it reads inline, and E8004 `copyOptions` compares it with no other emit
}

func (es *emitSite) span() source.Span { return es.file.Span(es.decl.Target) }

// emits reads every emit of u, in file path order then source order, and resolves its output (CODEGEN.md §2.1, §2.8, decision 108): several emits of one code target each give their copies; an emit check's E8002 refuses (check.Info.RefusedEmits) is left out of stage E (DECISIONS 612).
func (s *stage) emits(u *unit) {
	bag := u.bag
	if !u.selected || bag == nil {
		bag = diag.NewBag(nil, u.cp.Path)
	}
	for _, f := range sourceFiles(u.cp) {
		for _, d := range f.Decls {
			if ed, ok := d.(*syntax.EmitDecl); ok && ed.Target != nil && ed.Options != nil && !s.info.RefusedEmits[ed] {
				s.emit(u, f, ed, bag)
			}
		}
	}
}

// emit reads one emit of u, unless its target is unknown (E8003). A go emit whose package check refused, written, defaulted or missing with its out (E8009), is marked refused: its importers do not refuse the import name again (decisions 213, 215).
func (s *stage) emit(u *unit, f *syntax.File, ed *syntax.EmitDecl, bag *diag.Bag) {
	t, known := wordIndex[Target](targetWords[:], ed.Target.Name)
	if !known {
		return
	}
	base := &emitSite{e: &Emit{Target: t}, decl: ed, file: f}
	s.readOptions(u, base)
	sites := copies(base)
	for _, es := range sites {
		s.resolveOut(u, es, s.layout, bag)
	}
	sharedGoPackage(sites)
	for _, es := range sites {
		es.refused = t == TargetGo && !goPackageName(es.e.GoPackage)
		u.emits = append(u.emits, es)
		u.p.Emits = append(u.p.Emits, es.e)
	}
}

// copies is one site per entry of base's out, in list order, each with its own Emit; base itself for one out or none (CODEGEN.md §2.1).
func copies(base *emitSite) []*emitSite {
	if len(base.outs) == 1 {
		base.e.Out, base.outSpan = base.outs[0].Text, base.file.Span(base.outs[0].At)
	}
	if len(base.outs) < severalCopies {
		return []*emitSite{base}
	}
	sites := make([]*emitSite, len(base.outs))
	for i, o := range base.outs {
		e := *base.e
		e.Out, e.Values, e.Open, e.NoHook = o.Text, slices.Clone(base.e.Values), slices.Clone(base.e.Open), slices.Clone(base.e.NoHook)
		site := *base
		site.e, site.outSpan, site.index = &e, base.file.Span(o.At), i
		sites[i] = &site
	}
	return sites
}

// sharedGoPackage refuses the defaulted package of go copies ending in different names, check's E8009 `outPackage` (DECISIONS 213, 269).
func sharedGoPackage(sites []*emitSite) {
	first := sites[0]
	if first.e.Target != TargetGo || first.named {
		return
	}
	name := ""
	for _, es := range sites {
		switch {
		case es.e.Dir == "":
		case name == "":
			name = es.e.GoPackage
		case es.e.GoPackage != name:
			for _, c := range sites {
				c.e.GoPackage = ""
			}
			return
		}
	}
}

// modeRefused reports a code emit whose mode check refused (E8009) or stage E refuses as not built yet (unbuiltMode): its out, directory and package still count in every rule that does not depend on the mode, and no mode-dependent rule judges it (decision 213).
func modeRefused(e *Emit) bool {
	return isCode(e.Target) && (e.Mode == ModeNone || unbuiltMode(e))
}

// unbuiltMode reports a mode its target's generator does not write yet (DECISIONS 320, 721): go, cpp and c embedded (CODEGEN.md §2.1, §2.2).
func unbuiltMode(e *Emit) bool {
	return int(e.Target) < len(unbuiltAlt) && unbuiltAlt[e.Target][e.Mode] != ModeNone
}

// readOptions types the options check validated (E8003, E8009), each at its first occurrence (DECISIONS 584, 660 (D-OPTTWICEEACH)): out, mode (ModeNone when check refused it, `defines` on a go, ts or c emit included: DECISIONS 213, 429, 569 (D-CPPDEFINESONLY)), values (naming consts too for bash and env, SHELL.md SH-04), package, namespace, open (a code emit's: go, cpp, ts; E8003 elsewhere), prefix (bash and env, SH-03; c, readCOptions) and header (c); an absent `values` and an explicit `values: []` both read as nil, so selectedNames expands either to every public value (decision 127).
func (s *stage) readOptions(u *unit, es *emitSite) {
	e := es.e
	if isCode(e.Target) {
		e.Mode = ModeBaked
	}
	opt := func(name string) syntax.Expr { return check.EmitOption(es.decl, name) }
	if x := opt(check.OptOut); x != nil {
		es.outSpan, es.outs = es.file.Span(x), check.OutTexts(s.in.Project, u.cp.Path, es.decl.Target.Name, x)
	}
	if x := opt(check.OptMode); x != nil {
		e.Mode, es.modeSpan = targetMode(e.Target, modeOption(x)), es.file.Span(x)
	}
	if x := opt(check.OptValues); x != nil {
		e.Values = valueNames(x)
	}
	if x := opt(check.OptOpen); x != nil {
		e.Open = valueNames(x)
	}
	if x := opt(check.OptPackage); x != nil {
		e.GoPackage, es.named = constString(x), true
	}
	if x := opt(check.OptNamespace); x != nil {
		e.Namespace = constString(x)
	}
	if x := opt(check.OptPrefix); x != nil && e.Target != TargetC {
		e.Prefix = constString(x)
	}
	if e.Target == TargetCpp && e.Namespace == "" {
		e.Namespace = strings.ReplaceAll(u.cp.Path, qnameSep, cppScope)
	}
	if e.Target == TargetC {
		es.badHead = readCOptions(e, opt(check.OptPrefix), opt(check.OptCHeader), u.cp.Path)
	}
}

// readCOptions types a c emit's prefix, written or the package path with . → _ ("" for a written one check cannot read, E1132), and header, inline unless it writes stable (CODEGEN.md §3.3 CN-01, §8a.3 CS-05; DECISIONS 734); true for a header check refused (E8009), which reads inline.
func readCOptions(e *Emit, prefix, header syntax.Expr, pkg string) bool {
	e.CPrefix = check.DefaultCPrefix(pkg)
	if prefix != nil {
		e.CPrefix = constString(prefix)
	}
	if header == nil {
		return false
	}
	id, isWord := header.(*syntax.IdentExpr)
	if !isWord {
		return true
	}
	h, known := wordIndex[CHeader](cHeaderWords[:], id.Name)
	e.CHeader = h
	return !known
}

// modeOption is the mode a `mode:` option's value names, ModeNone for a value that is no mode word (check's E8009).
func modeOption(x syntax.Expr) Mode {
	if id, isWord := x.(*syntax.IdentExpr); isWord {
		m, _ := wordIndex[Mode](modeWords[:], id.Name)
		return m
	}
	return ModeNone
}

// targetMode is mode m as an emit of target t reads it: `defines` is a mode of the cpp target only, so on another target it is the refused ModeNone, as any word check refused (E8009 `mode`; CODEGEN.md §2.1, DECISIONS 569 (D-CPPDEFINESONLY)); bash and env have no mode, a `mode` option there being E8003 (SHELL.md SH-01).
func targetMode(t Target, m Mode) Mode {
	if m == ModeDefines && t != TargetCpp || isShell(t) {
		return ModeNone
	}
	return m
}

// constString is a string literal's text, or "" for an interpolation (E1132, E1119) or another kind.
func constString(x syntax.Node) string {
	switch v := x.(type) {
	case *syntax.RawStringLit:
		return v.Value
	case *syntax.StringLit:
		var b strings.Builder
		for _, p := range v.Parts {
			if p.Interp != nil {
				return ""
			}
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return ""
}

// valueNames is an explicit `values` list's names, nil for an empty list too (decision 127).
func valueNames(x syntax.Expr) []string {
	list, ok := x.(*syntax.ListLit)
	if !ok {
		return nil
	}
	var out []string
	for _, el := range list.Elems {
		if id, isName := el.(*syntax.IdentExpr); isName {
			out = append(out, id.Name)
		}
	}
	return out
}

// goPackageName reports a name check accepts as a Go package: an identifier that is no Go keyword (CODEGEN.md §2.1, E8009).
func goPackageName(name string) bool {
	return identPattern.MatchString(name) && !check.IsGoKeyword(name)
}

// fileDir is the directory an unrooted path written in f starts at (WIRE.md §2.2).
func fileDir(f *syntax.File) string {
	if f.Src == nil {
		return ""
	}
	if d := path.Dir(f.Src.Path); d != curDir {
		return d
	}
	return ""
}

// resolveOut places the output through the declared roots, an unrooted out from the directory of the file holding the emit (WIRE.md §2.2): a ts, view, bash or env emit, and a json emit in file mode, name a file in Dir (decision 127, SHELL.md SH-02); a go emit gets its import path (E8007) and, unless it writes one, its package (goDefault).
func (s *stage) resolveOut(u *unit, es *emitSite, layout *project.Layout, bag *diag.Bag) {
	e := es.e
	if e.Out == "" || layout == nil {
		return
	}
	e.From = fileDir(es.file) // WIRE.md §2.2: an unrooted out starts at its own file's directory
	p, ok := layout.Resolve(e.Out, e.From, es.outSpan, bag)
	if !ok {
		return
	}
	es.display = p.Display
	file := e.Target == TargetTS || e.Target == TargetView || isShell(e.Target) || e.Target == TargetJSON && check.JSONFile(e.Out)
	if file {
		e.Dir, e.FileName = path.Dir(p.Abs), path.Base(p.Abs)
		return
	}
	e.Dir = p.Abs
	if e.Target != TargetGo {
		return
	}
	if !es.named {
		goDefault(es, p.Abs, layout.Dir)
	}
	imp, mapped := s.goImport(e.Dir)
	es.unmapped = !mapped
	if !mapped && u.selected {
		u.report(diag.E8007.At(es.outSpan, p.Display))
	}
	e.GoImport = imp
}

// goDefault is a go emit's package when it writes none: the last element of its directory as declared, none for the project directory itself; emit validates it as check does (CODEGEN.md §2.1, decisions 213, 215).
func goDefault(es *emitSite, dir, projectDir string) {
	if dir != projectDir {
		es.e.GoPackage = path.Base(dir)
	}
}

// goImport is the import path of Go directory dir: the module of the mapped root that is dir or its closest ancestor, joined with the rest of dir (CODEGEN.md §2.8).
func (s *stage) goImport(dir string) (string, bool) {
	best, bestLen, found := "", -1, false
	for _, m := range s.in.Project.GoModules {
		root, ok := s.in.Project.Root(m.Root)
		if !ok {
			continue
		}
		rootDir := path.Clean(root.Path)
		rel, under := check.Within(dir, rootDir)
		if !under || len(rootDir) <= bestLen {
			continue
		}
		best, bestLen, found = m.Module, len(rootDir), true
		if rel != "" {
			best = m.Module + pathSep + rel
		}
	}
	return best, found
}
