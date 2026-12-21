package cppgen

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	runtimeText     = cppruntime.Header
	runtimeJSONText = cppruntime.JSON
	runtimeBinText  = cppruntime.Bin
)

// gen is one run of the generator over a package and one of its cpp emits.
type gen struct {
	p            *ir.Package
	emit         *ir.Emit
	pl           *ir.CppNamePlan // the names ir plans (CODEGEN.md §3.3–§3.5)
	err          error
	at           string // the Canon item being written, for messages
	last         string // the last segment of the package: the file stem
	values       []*ir.Value
	entries      map[*ir.Record]bool      // records that are entries of an emitted table
	loaders      map[*ir.Record]*ir.Value // a record's static Open and Load read this value, its only non-@reload one
	boxed        map[*ir.Field]bool       // optional fields held through a std::unique_ptr
	imported     map[string]bool          // the headers of the imported packages the code uses
	pairsFriends map[*ir.Record][]string  // the classes decoding a record from pairs: slots
	macros       map[string]bool          // the defines a file can meet (macroSet)
	holders      map[any][]*ir.Value      // per class, the emitted values holding it
	slots        map[any][]resolved       // per class, the refs resolved at load
	walking      class                    // the class whose Resolve is being written (its map keys are checked)
	walkSnap     bool                     // that Resolve finds entries in the snapshot, else its holder
	classes      []class                  // records, cases, variants, dependent types, topologically sorted (§2.7)
	inputs       []inputField             // input fields, declaration order (§5.12)
	inputNames   ir.CppInputs             // LoadInputs, the slots' namespace and flag, the helpers (§7.7)
	top          *scope
	pkgFns       []*ir.ExportFn          // package-level translated fns
	methods      []*method               // translated methods, declaration order
	bk           *bakedIndex             // a baked emit's entries and precomputed results (CODEGEN.md §5.9)
	pool         *bulk                   // while Build is written, the arrays its long literals are read from (DECISIONS 392)
	included     map[string]bool         // the imported headers the header includes, once written
	strs         strForm                 // how strLit writes a string: for a std::string, a std::string_view, an array
	dst          string                  // what a decoder fills a member through: out., or "" in a reader's locals (CODEGEN.md §2.8)
	view         string                  // the package whose class layout storage describes; "" for this one (§5.14)
	qualify      bool                    // this package's names written from the global namespace, as detail::<P>Make does (§5.14)
	rowFriends   map[*ir.Record][]string // per row of another package's record, the classes whose decoders fill it (§5.9)
	h, c         writer
	wireTables   map[string]bool // branch tables keyed by the wire, their ref key being an opened enum (CODEGEN.md §5.6)
	afterNS      writer          // what follows the header's namespace: std::hash of an opened enum (CODEGEN.md §5.2)

	partLines   int      // the body budget a function is cut at: ir.PartLines, a smaller one in tests (CODEGEN.md §2.11)
	partDecls   []string // the Decode<N> parts the cut decoders declare, which the access struct opens with
	cutDecoders string   // the cut decoders' definitions, written after the access struct

	taken map[string]bool // takenNames, once built
	// defaultFriends are, per class of this package, the classes whose types-mode decoders build a default writing its members (DECISIONS 386).
	defaultFriends map[any][]string
	aligns         map[any]int  // per class, its alignment, once computed (CODEGEN.md §7.2)
	blanks         map[any]bool // per class, whether writers build it without opt_t()'s defaults (blankClass), once computed

	bin         *binClass          // the class whose data reader is being written (ADR-0028 §6.6)
	cState      writer             // the data readers' detail::<T>ReadState, written before them
	binStates   map[string]bool    // the ones written
	binHeads    bool               // a data reader looks a ref's key up in a head: the access struct keeps head slots
	binHas      bool               // the key lookup helper is called
	binDistinct bool               // the repeated-key helper is called
	binDefine   bool               // the define lookup helper is called
	binSites    map[binSiteKey]int // the field sites whose refs a reader keeps the rows of for its resolver, numbered (ADR-0028 §6.8)
}

// method is a translated method with the class that owns it and that class's fields.
type method struct {
	fn     *ir.ExportFn
	class  class
	fields []*ir.Field
}

// Generate is the C++ generator (ir.Generator): every file of CODEGEN.md §2.3 for one cpp emit; p is narrowed by ir.CopyOf.
func Generate(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	return generate(p, e, ir.PartLines)
}

// generate is Generate with the line budget a function body is cut at (CODEGEN.md §2.11).
func generate(p *ir.Package, e *ir.Emit, partLines int) ([]ir.File, error) {
	if p == nil || e == nil || e.Target != ir.TargetCpp {
		return nil, ErrTarget
	}
	if e.Mode == ir.ModeNone || e.Mode == ir.ModeEmbedded {
		// stage E refuses both first: embedded is E8019 `unbuilt` (DECISIONS 320), none is check's E8009.
		return nil, fmt.Errorf("%w: mode %s of %s", ErrMalformed, modeText(e.Mode), e.Out)
	}
	if e.Mode == ir.ModeDefines {
		return definesOnly(p, e)
	}
	if e.Namespace == "" || p.Dir == "" || p.Name == "" {
		return nil, fmt.Errorf("%w: cpp emit %s without a namespace or a package directory", ErrMalformed, e.Out)
	}
	g := newGen(p, e)
	g.partLines = partLines
	g.plan()
	if g.err != nil {
		return nil, g.err
	}
	files := g.files()
	if g.err != nil {
		return nil, g.err
	}
	return files, nil
}

// definesOnly is the whole output of a defines emit: the defines header alone, nothing planned, no namespace (CODEGEN.md §2.2, §7.9, DECISIONS 569 (D-CPPDEFINESONLY)).
func definesOnly(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	if p.Dir == "" || p.Name == "" {
		return nil, fmt.Errorf("%w: cpp emit %s without a package directory", ErrMalformed, e.Out)
	}
	g := newGen(p, e)
	defines := g.definesFile()
	if g.err != nil {
		return nil, g.err
	}
	if defines == nil { // check's definesEmpty refuses a package without a define first
		return nil, fmt.Errorf("%w: defines emit %s of a package with no define", ErrMalformed, e.Out)
	}
	return []ir.File{{Path: g.last + cppruntime.DefinesSuffix, Content: defines}}, nil
}

func newGen(p *ir.Package, e *ir.Emit) *gen {
	segs := strings.Split(p.Name, qnameSep)
	last := segs[len(segs)-1]
	return &gen{
		p: p, emit: e, at: p.Name, last: last,
		entries: map[*ir.Record]bool{}, loaders: map[*ir.Record]*ir.Value{}, imported: map[string]bool{},
		pairsFriends: map[*ir.Record][]string{}, holders: map[any][]*ir.Value{}, slots: map[any][]resolved{},
		rowFriends: map[*ir.Record][]string{}, wireTables: map[string]bool{}, top: newScope(e.Namespace), dst: outPrefix,
		defaultFriends: map[any][]string{}, aligns: map[any]int{}, blanks: map[any]bool{},
	}
}

// fail keeps the first error: generation goes on, so every function stays linear.
func (g *gen) fail(err error) {
	if g.err == nil && err != nil {
		g.err = err
	}
}

// refuseKind is a kind gen/cpp has no form for at this position: stage E refuses every one first (E8019 for an optional element, a case, a record, optional, ref or dependent constant, a dependent map in a data or types emit; E8012 for Never, a Range, a function, a pair and a define record; a variant's kind is written, CODEGEN.md §5.1), so meeting one is malformed IR (DECISIONS 320).
func (g *gen) refuseKind(k types.Kind, where string) {
	g.malformed(kindText(k), where)
}

// declare adds a name of the emit's namespace.
func (g *gen) declare(name, origin string) {
	g.fail(g.top.add(name, origin))
}

// enter makes origin the item being written until the returned func restores the previous one.
func (g *gen) enter(origin string) (leave func()) {
	prev := g.at
	g.at = origin
	return func() { g.at = prev }
}

// plan refuses what this generator cannot emit, then indexes values, classes and fns.
func (g *gen) plan() {
	g.validate()
	if g.err != nil {
		return
	}
	g.pl = ir.PlanCppNames(g.p, g.emit)
	if probs := g.pl.Problems(); len(probs) > 0 {
		g.fail(fmt.Errorf("%w: %s (%s)", ErrMalformed, namePlanProblem, probs[0].Origin))
		return
	}
	if !g.types() {
		g.selectValues()
	}
	g.indexFns()
	g.boxes()
	if g.baked() {
		g.indexBaked()
	} else {
		g.pairsParents()
	}
	g.nestedRows()
	g.defaultWriters()
	g.holdersOf()
	g.sortClasses()
	g.collectInputs()
	g.typesRefusals()
	g.declareNames()
}

// baked reports a baked emit: values built into the program, nothing decoded (CODEGEN.md §2.2, §5.9).
func (g *gen) baked() bool { return g.emit.Mode == ir.ModeBaked }

// types reports a types-mode emit: read-only types and their public decoders, no value (CODEGEN.md §2.2, §5.13).
func (g *gen) types() bool { return g.emit.Mode == ir.ModeTypes }

// files writes every output of the emit (CODEGEN.md §2.3).
func (g *gen) files() []ir.File {
	header := g.header()
	g.included = maps.Clone(g.imported)
	source := g.source()
	out := []ir.File{{Path: runtimeFile, Content: []byte(runtimeText)}}
	if g.types() {
		out = append(out, ir.File{Path: runtimeJSONFile, Content: []byte(runtimeJSONText)})
	}
	if g.data() {
		out = append(out, ir.File{Path: binRuntimeFile, Content: []byte(runtimeBinText)})
	}
	out = append(out, ir.File{Path: g.last + cppruntime.HeaderSuffix, Content: header}, ir.File{Path: g.last + genSourceSuffix, Content: source})
	if g.translated() {
		out = append(out, ir.File{Path: g.last + conformanceSuffix, Content: g.conformance()})
	}
	if defines := g.definesFile(); defines != nil {
		out = append(out, ir.File{Path: g.last + cppruntime.DefinesSuffix, Content: defines})
	}
	return out
}

// translated reports a function with conformance vectors: the package then has a conformance file.
func (g *gen) translated() bool { return len(g.vectored())+len(g.vectoredMethods()) > 0 }

// vectored are the package-level fns with conformance vectors, in declaration order: the translated ones, and the baked lookups over an integer, whose entry checks and index are generated code (CONFORMANCE.md §6; DECISIONS 530 (D-INTLOOKUP)). A fn is tested exactly when internal/conform gave it vectors: none to a lookup whose result has no §7.2 form or that takes a ref, nor to a fn reading c[k] of an empty enum or calling one, which is written all the same (DECISIONS 594).
func (g *gen) vectored() []*ir.ExportFn {
	var out []*ir.ExportFn
	for _, fn := range g.p.Fns {
		if len(fn.Vectors) > 0 && (fn.Kind == ir.FnTranslated || fn.Kind == ir.FnLookup && g.baked()) {
			out = append(out, fn)
		}
	}
	return out
}

// vectoredMethods are the translated methods with conformance vectors, in declaration order (DECISIONS 594).
func (g *gen) vectoredMethods() []*method {
	var out []*method
	for _, m := range g.methods {
		if len(m.fn.Vectors) > 0 {
			out = append(out, m)
		}
	}
	return out
}

// header is <last>.gen.h in §2.7's order after `#pragma once` (log-2026-09-24, Header guard).
func (g *gen) header() []byte {
	g.h, g.afterNS = writer{}, writer{}
	sections := []func(){
		g.constants, g.schemaConstants, g.enums, g.enumConstants, g.forwards,
		g.detailDecls, g.classDecls, g.makeStructDef, g.optCtors, g.containers, g.binSizes, g.accessors, g.freeLoaderDecls, g.lateHooks, g.deferredDefs, g.textDeclarations,
		g.packageFns, g.snapshot, g.inputsDecl,
		g.conformanceDecl,
	}
	for _, s := range sections {
		s()
	}
	var out writer
	out.printf(markerFormat, g.p.Dir)
	out.line(pragmaOnce)
	out.blank()
	includes(&out, g.h.String()+g.afterNS.String(), headerGroups(g))
	g.namespaceBody(&out, g.emit.Namespace, g.h.String(), g.afterNS.String())
	return out.bytes()
}

// headerGroups are <nlohmann/json_fwd.hpp> when a types-mode header declares a decoder, then the runtime (CODEGEN.md §7.1).
func headerGroups(g *gen) [][]string {
	last := append([]string{includeRuntime}, g.importIncludes()...)
	if len(g.classes) == 0 || !g.types() {
		return [][]string{last}
	}
	return [][]string{{includeJSONFwd}, last}
}

// source is <last>.gen.cpp: the helpers decoders call, decoders, the access struct, out-of-line members, then the runtime inputs (§2.7, §7.7).
func (g *gen) source() []byte {
	g.c = writer{}
	switch {
	case g.baked():
		g.defineTables()
		g.branchTables()
		g.bakedAccess()
	case g.data():
		g.binAccess()
	default:
		g.defineTables()
		g.branchTables()
		g.readerDecls()
		g.detailDefinitions()
	}
	body := g.c.String()
	g.c = writer{}
	g.c.line(detailOpen)
	g.c.blank()
	g.c.write(body)
	g.c.line(detailClose)
	g.c.blank()
	g.outOfLine()
	g.loadInputs()
	var out writer
	out.printf(markerFormat, g.p.Dir)
	out.linef(0, includeQuotedFormat, g.last+cppruntime.HeaderSuffix)
	out.blank()
	var last []string // the runtime of a mode that reads data, then the imports the code names and the header did not include
	switch {
	case g.types():
		last = append(last, includeRuntimeJSON)
	case g.data():
		last = append(last, includeRuntimeBin)
	}
	last = append(last, g.sourceIncludes()...)
	var groups [][]string
	if len(last) > 0 {
		groups = [][]string{last}
	}
	includes(&out, g.c.String(), groups)
	g.namespaceBody(&out, g.emit.Namespace, g.c.String(), "")
	return out.bytes()
}

// selectValues is the emit's values in declaration order; data mode takes tables, keyed lists and records (E8015), baked mode any value.
func (g *gen) selectValues() {
	for _, v := range g.p.Values {
		if g.emit.Values != nil && !slices.Contains(g.emit.Values, v.Name) {
			continue
		}
		leave := g.enter(v.Name)
		switch {
		case v.Type.Kind == types.Table:
			if rec, ok := v.Type.Elem.Named.(*ir.Record); ok {
				g.entries[rec] = true
			}
		case v.Type.Kind == types.List && v.Type.KeyedBy != nil:
		case g.baked():
		case v.Type.Kind == types.Record:
			g.recordLoader(v)
		default:
			g.malformed(dataValueKind, v.Name) // E8015
		}
		g.values = append(g.values, v)
		leave()
	}
}

// recordLoader gives a record value's type its static Open and Load when it is the only non-@reload value of an own record; any other non-@reload record value has the free Open<V> and Load<V> (CODEGEN.md §5.9; log-2026-12-15 "CPP-VALUELABEL").
func (g *gen) recordLoader(v *ir.Value) {
	rec, ok := v.Type.Named.(*ir.Record)
	if !ok {
		g.fail(fmt.Errorf("%w: record value %s without its record", ErrMalformed, v.Name))
		return
	}
	if !v.Reload && rec.Pkg == g.p.Name && g.pl.FreeLoader(v) == "" {
		g.loaders[rec] = v
	}
}

func modeText(m ir.Mode) string {
	if int(m) < len(modeNames) {
		return modeNames[m]
	}
	return fmt.Sprint(m)
}

// detailDefinitions writes the decoders that are not cut, the text helpers, the readers and the access struct, then the cut decoders, which call parts the access struct declares (CODEGEN.md §2.7, §2.11).
func (g *gen) detailDefinitions() {
	g.decoders()
	g.textHelpers()
	g.readers()
	g.accessStruct()
	g.c.write(g.cutDecoders)
}
