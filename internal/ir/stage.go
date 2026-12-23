package ir

import (
	"context"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Host is what stage E asks of the evaluator (EVALUATION.md §2.3); `build` implements it with eval, which is not in ir's own Consumes column (IMPLEMENTATION-PLAN §3). A false result follows a finding the evaluator or the verifier already reported.
type Host interface {
	// Value is the evaluated, verified top-level const or let name of pkg.
	Value(ctx context.Context, pkg, name string) (value.Value, bool)
	// Call evaluates export fn fn on recv (nil for a package fn) and args, in stage E.
	Call(ctx context.Context, fn check.Object, recv value.Value, args []value.Value) (value.Value, bool)
}

// Input is what stage E reads: the checked program, the project's declared roots and go_module (never a --root override, decision 108), the selected packages (nil: every package of Program), the bags, the host, the folder of constant field defaults, and every package the project scans (nil: Program's), whose defines the foreign-define rule reads (CODEGEN.md §7.9).
type Input struct {
	Program  *check.Program
	Project  *project.Project
	Selected []string
	Bags     check.Bags
	Host     Host
	Fold     check.Folder
	Units    []*project.Unit
}

// Build runs stage E (EVALUATION.md §1 phase 7): it precomputes export fn results, builds the IR of every selected package that declares an emit, and reports every emit rule (CODEGEN.md §12 but E8001, WIRE.md §8.1 but E8152, CONFORMANCE.md §2) to the bags, writing nothing; it also reports E1118 (DECISIONS 550) for every selected package, with no emit too.
func Build(ctx context.Context, in Input) []*Package {
	s := newStage(ctx, in)
	for _, u := range s.order {
		s.emits(u)
	}
	s.cData = slices.ContainsFunc(s.order, cDataEmit)
	out, whole := s.assembleAll()
	s.precompute()
	s.checkPositions()
	s.lookupDomains()
	s.branchTables()
	s.noHooks()
	for _, u := range s.order {
		if u.selected {
			s.checkTargetAnnotations(u) // whatever the emits (GRAMMAR.md §8.3, DECISIONS 550)
		}
		switch {
		case u.selected && len(u.emits) > 0:
			s.finish(u)
			s.validate(u)
			s.checkMethodCycles(u)
		case u.whole:
			s.finish(u) // its IR, never its findings (DECISIONS 752 (5))
		}
	}
	s.crossPackage()
	s.fillEntries(whole)
	return out
}

// assembleAll assembles every selected package that declares an emit, out, and every package a selected package with a c emit imports, transitively, selected or not, so an importer's PackageRef.Package is whole whatever the selection: whole is every package assembled (DECISIONS 752 (5)).
func (s *stage) assembleAll() (out, whole []*Package) {
	needed := s.importedClosure(func(u *unit) bool { return u.selected && len(emitsFor(u, TargetC)) > 0 })
	for _, u := range s.order {
		built := u.selected && len(u.emits) > 0
		if !built && !needed[u.p.Name] {
			continue
		}
		u.whole, u.extra = true, !built
		s.assemble(u)
		s.orderFns(u)
		whole = append(whole, u.p)
		if built {
			out = append(out, u.p)
		}
	}
	return out, whole
}

// stage is one run of stage E. named maps a declaration (*types.RecordType, EnumType, VariantType or TypeFunc) to its IR type, shared by every package
// that reaches it; decls, fieldSites, fnObjs and nodeSites locate the IR nodes findings point at; fnByObj is fnObjs reversed.
type stage struct {
	ctx             context.Context
	in              Input
	info            *check.Info
	layout          *project.Layout
	named           map[any]Type
	units           map[string]*unit
	order           []*unit
	decls           map[Type]declSite
	fnObjs          map[*ExportFn]*fnSite
	fnByObj         map[check.Object]*fnSite
	nodeSites       map[any]declSite // enum members, cases, parameters, constants and values
	domainsOf       map[*ExportFn]*fnDomains
	fieldSites      map[*Field]*fieldSite
	depFns          map[*Dependent]*types.TypeFunc
	branchTypes     map[*Branch]types.Type
	members         map[*Variant][]source.Span // a variant's export fns written outside its cases (TYPES.md §12.1)
	variantFns      map[*syntax.FnDecl]bool    // every fn written in a variant body outside its cases
	cyclic          map[*ExportFn]bool         // cyclicFn's verdicts (DECISIONS 284)
	cycleReported   map[cycleReport]bool
	owners          map[ownerKey]func(Type, *Case) bool // each owner's Written of its hooks, per copy (hookWritten)
	lets            map[value.Value]bool                // the composites of every let, collected once (letComposites)
	targets         map[defineKey][]*value.Record       // the entries of each let a dependent field's ref path reads, by key (branchTables)
	defineNames     map[string][]string                 // per package, the macros its defines header writes (cppDefinesOf)
	projDefines     map[string]defineSource             // the project's defines by macro name, scanned once (projectDefines)
	projCopiesByPkg map[string][]*Emit                  // the cpp copies of each package among their sources, as declared (projectDefines, DECISIONS 569 (D-CPPDEFINESONLY), 612)
	projNames       []string                            // their names sorted, once (sortedDefines)
	fieldOwners     map[*RefTarget]string               // a let-path ref's field-declaring record, qualified: what E8004 names for its FieldPkg (reachImports)
	idSets          map[string]*IDSet                   // each coded table's one IDSet by qualified let, nil for a let that is none (codedSet)
	binders         []string                            // the binders of the dependent maps the type being converted lies in, innermost last (keyDepth)
	cData           bool                                // a package the run reads has a c data emit, whose containers' member names are in every c emit's scope (CN-08; DECISIONS 781 (2))
	expansions      []expansion
}

// unit is one checked package on its way to IR; firstUse is the first type of each imported
// package its IR names, reach that of each package only its code emits reach, for E8004.
type unit struct {
	cp           *check.Package
	p            *Package
	bag          *diag.Bag
	selected     bool
	emits        []*emitSite
	values       []*valueSite
	fns          []*fnSite
	consts       []*constSite
	firstUse     map[string]string
	reach        map[string]string
	goReach      map[string]string // the packages only its go emits' let-path keys reach, the field's package whose id type they hold (CODEGEN.md §4.2, §5.8), for E8004 on a go emit only
	textOnly     map[string]bool   // the packages only a @text result of its types-mode code emits reaches (textImports), never a use E8004 or E8007 judges
	cppNames     []cppHolder       // the names its cpp emits' headers declare in namespaces other packages share, each with its emit
	variantCalls []source.Span     // translated calls of a variant-level export fn (E8019 VariantMethod)

	copyRefused map[*syntax.EmitDecl]bool // the emits E8004 copyOptions refuses, which no other per-emit rule judges (DECISIONS 680)
	cNames      []cHolder
	whole       bool // assembled: selected with an emit, or imported by a selected package's c emit (DECISIONS 752 (5))
	extra       bool // whole but not selected with an emit: only its tables forced, never validated or precomputed (DECISIONS 752 (5))
}

// constSite is a public const with its IR and declaration.
type constSite struct {
	c    *Const
	obj  check.Object
	decl *syntax.ConstDecl
}

func (c *constSite) span() source.Span { return c.obj.File().Span(c.decl.Name) }

// declSite locates a declaration for findings.
type declSite struct {
	file *syntax.File
	node syntax.Node
}

func (d declSite) span() source.Span {
	if d.file == nil {
		return source.Span{}
	}
	return d.file.Span(d.node)
}

// fieldSite is a field's declaration and checked type.
type fieldSite struct {
	declSite
	tf *types.Field
}

// valueSite is a public let with its IR value and declaration.
type valueSite struct {
	v    *Value
	obj  check.Object
	decl *syntax.LetDecl
	t    types.Type
}

func newStage(ctx context.Context, in Input) *stage {
	s := &stage{
		ctx: ctx, in: in, info: in.Program.Info, named: map[any]Type{}, units: map[string]*unit{},
		decls: map[Type]declSite{}, fnObjs: map[*ExportFn]*fnSite{}, fnByObj: map[check.Object]*fnSite{}, nodeSites: map[any]declSite{},
		domainsOf: map[*ExportFn]*fnDomains{}, fieldSites: map[*Field]*fieldSite{}, depFns: map[*Dependent]*types.TypeFunc{},
		branchTypes: map[*Branch]types.Type{}, members: map[*Variant][]source.Span{},
		variantFns: map[*syntax.FnDecl]bool{}, cyclic: map[*ExportFn]bool{}, cycleReported: map[cycleReport]bool{},
		owners: map[ownerKey]func(Type, *Case) bool{}, targets: map[defineKey][]*value.Record{}, defineNames: map[string][]string{},
		fieldOwners: map[*RefTarget]string{}, idSets: map[string]*IDSet{},
	}
	// nil overrides (decision 108) never name an undeclared root, so NewLayout's ok is always true.
	s.layout, _ = project.NewLayout(in.Project, curDir, nil, nil)
	for _, cp := range in.Program.Packages {
		u := &unit{cp: cp, bag: in.Bags[cp.Path], selected: in.Selected == nil || slices.Contains(in.Selected, cp.Path)}
		u.p = &Package{Name: cp.Path, Dir: packageDir(cp), Doc: packageDoc(cp)}
		s.units[cp.Path] = u
		s.order = append(s.order, u)
	}
	return s
}

// report adds a finding to u's bag; a package without a bag (not loaded by build) takes none.
func (u *unit) report(b *diag.Builder) {
	if u.bag != nil {
		b.Report(u.bag)
	}
}

// sourceFiles yields the source files of cp, in path order (layer and translation files excluded).
func sourceFiles(cp *check.Package) []*syntax.File { return sourceOnly(cp.Files) }

// sourceOnly keeps the source files of files, in order.
func sourceOnly(files []*syntax.File) []*syntax.File {
	var out []*syntax.File
	for _, f := range files {
		if f.FileKind == syntax.FileSource {
			out = append(out, f)
		}
	}
	return out
}
