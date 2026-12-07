package ir

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/fantasim/canonlang/internal/types"
)

//go:embed text/cpp_fixed_locals.txt
var cppFixedText string

// cppFixedSections are text/cpp_fixed_locals.txt's names by section, built once: the locals and parameters gen/cpp names outside a translated body, a name ending in `+` the first of a numbered family (CODEGEN.md §7.9 (TIDY fixed locals)).
var cppFixedSections = sync.OnceValue(func() map[string][]string { return parseSections(cppFixedText) })

// parseSections reads a file of `[section]` headers each followed by names, one per line, the names before any header under std; blank and comment lines are skipped.
func parseSections(text string) map[string][]string {
	out, section := map[string][]string{}, macroStdSection
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, macroComment):
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			section = strings.TrimSuffix(strings.TrimPrefix(line, "["), "]")
			out[section] = nil
		default:
			out[section] = append(out[section], line)
		}
	}
	return out
}

// cppFixedConstructs are the code gen/cpp writes outside a translated body, each with the emits whose code writes it and its section of text/cpp_fixed_locals.txt, where its gen/cpp source is cited.
var cppFixedConstructs = []struct {
	writes  func(*CppNamePlan) bool
	section string
}{
	{(*CppNamePlan).searchesEnums, "enum search"},
	{func(pl *CppNamePlan) bool { return pl.JSONHooksOrigin() != "" || pl.codedJSONHooks() }, "json hooks"},
	{(*CppNamePlan).decodes, "decoder"},
	{func(pl *CppNamePlan) bool { return pl.decodesClass(variantClass) }, "variant decoder"},
	{func(pl *CppNamePlan) bool { return pl.decodesClass(dependentClass) }, "dependent decoder"},
	{(*CppNamePlan).decodesEntryID, "entry id"},
	{func(pl *CppNamePlan) bool { return len(pl.BranchTables()) > 0 }, "branch lookup"},
	{(*CppNamePlan).loadsRows, "data loader"},
	{(*CppNamePlan).loadsCodedRows, "coded rows"},
	{(*CppNamePlan).reloads, "snapshot"},
	{(*CppNamePlan).resolves, "resolve"},
	{(*CppNamePlan).checksForeignKeys, "reader check"},
	{(*CppNamePlan).checksCells, "lookup cells"},
	{(*CppNamePlan).buildsEntries, "entry hook"},
	{func(pl *CppNamePlan) bool { return pl.baked() && len(hookSites(pl.p)) > 0 }, "make hook"},
	{func(pl *CppNamePlan) bool { return pl.baked() && len(pl.values) > 0 }, "baked rows"},
	{(*CppNamePlan).getsLookups, "lookup getter"},
	{(*CppNamePlan).buildsDefaults, "built default"},
	{func(pl *CppNamePlan) bool { return len(inputRecords(pl.p)) > 0 }, "runtime inputs"},
	{(*CppNamePlan).runsConformance, "conformance runner"},
	{(*CppNamePlan).writesBodies, "translated body"},
}

// The prefixes gen/cpp builds a member local with: a pairs slot's, a kept default's, a baked block's, which a block depth follows.
var cppSlotPrefix, cppKeptPrefix, cppBlockPrefix = fixedPrefix("slot prefix"), fixedPrefix("kept prefix"), fixedPrefix("block prefix")

// fixedPrefix is the one name of a section, "" for a section the file lacks (TestFixedLocalTables fails on it).
func fixedPrefix(section string) string {
	if names := cppFixedSections()[section]; len(names) > 0 {
		return names[0]
	}
	return ""
}

// writtenSections are the sections of the constructs pl's code writes, then those of the §7.7 helpers its loader calls, by their names.
func (pl *CppNamePlan) writtenSections() [][]string {
	var out [][]string
	for _, c := range cppFixedConstructs {
		if c.writes(pl) {
			out = append(out, cppFixedSections()[c.section])
		}
	}
	if len(inputRecords(pl.p)) == 0 {
		return out
	}
	for _, h := range pl.Inputs().Helpers {
		out = append(out, cppFixedSections()[h])
	}
	return out
}

// fixedLocals are the locals and parameters pl's generator fixes in the code it writes outside a translated body, sorted: foreignFixed names, declared by an emit whose code writes them (CODEGEN.md §7.9 (TIDY fixed locals)).
func (pl *CppNamePlan) fixedLocals() []string {
	var out []string
	for _, names := range pl.writtenSections() {
		out = append(out, slices.DeleteFunc(slices.Clone(names), familyFirst)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// familyFirst reports a section's name that starts a numbered family.
func familyFirst(name string) bool { return strings.HasSuffix(name, "+") }

// localFamilies are the numbered families of locals pl's generator writes outside a translated body, by prefix from the least first number (CODEGEN.md §7.9 (TIDY fixed locals), DECISIONS 566).
func (pl *CppNamePlan) localFamilies() []nameFamily {
	var out []nameFamily
	for _, names := range pl.writtenSections() {
		for _, name := range slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !familyFirst(n) }) {
			f := familyNamed(strings.TrimSuffix(name, "+"))
			f.origin = pl.p.Name
			i := slices.IndexFunc(out, func(o nameFamily) bool { return o.prefix == f.prefix })
			if i < 0 {
				out = append(out, f)
				continue
			}
			out[i].first = min(out[i].first, f.first)
		}
	}
	return out
}

// familyNamed is the numbered family whose first name is name: x1 names x1, x2, ….
func familyNamed(name string) nameFamily {
	prefix := strings.TrimRightFunc(name, unicode.IsDigit)
	first, _ := strconv.Atoi(name[len(prefix):]) // the tables' own names: TestFixedLocalTables proves each numbered
	return nameFamily{prefix: prefix, first: first}
}

// decodes reports an emit writing a JSON decoder: of a class, a dependent type, or a reader of another package's class.
func (pl *CppNamePlan) decodes() bool {
	return !pl.baked() && (len(pl.classes()) > 0 || len(pl.foreign.Read) > 0 || pl.decodesClass(dependentClass))
}

// decodesClass reports an emit decoding a type of this package, or reading one of another, that is accepts.
func (pl *CppNamePlan) decodesClass(is func(any) bool) bool {
	if pl.baked() {
		return false
	}
	return slices.ContainsFunc(pl.p.Types, func(t Type) bool { return is(t) }) || slices.ContainsFunc(pl.foreign.Read, is)
}

// variantClass reports a variant, dependentClass a dependent type.
func variantClass(c any) bool {
	_, ok := c.(*Variant)
	return ok
}

func dependentClass(c any) bool {
	_, ok := c.(*Dependent)
	return ok
}

// decodesType reports a type a decoder of the emit reads that is accepts: a field's, a stored fn's result, a dependent arm's, or what they hold.
func (pl *CppNamePlan) decodesType(is func(TypeRef) bool) bool {
	if !pl.decodes() {
		return false
	}
	found := false
	visit := func(t TypeRef) { found = found || is(t) }
	for _, t := range pl.decodedTypes() {
		walkTypeRef(t, visit)
	}
	return found
}

// decodedTypes are the types of the emit's decoded classes and dependent types, this package's and those its readers read.
func (pl *CppNamePlan) decodedTypes() []TypeRef {
	var out []TypeRef
	classes := append(pl.classes(), readClasses(pl.foreign)...)
	for _, t := range append(slices.Clone(pl.p.Types), typesOf(pl.foreign.Read)...) {
		if d, ok := t.(*Dependent); ok {
			for _, b := range d.Branches {
				out = append(out, b.Type)
			}
		}
	}
	for _, c := range classes {
		fields, fns := classBody(c)
		for _, f := range fields {
			out = append(out, f.Type)
		}
		for _, fn := range fns {
			out = append(out, fn.Result)
		}
	}
	return out
}

// typesOf are the classes of read that are types.
func typesOf(read []any) []Type {
	var out []Type
	for _, c := range read {
		if t, ok := c.(Type); ok {
			out = append(out, t)
		}
	}
	return out
}

// decodesEntryID reports a decoder reading a ref held as another package's table id enum.
func (pl *CppNamePlan) decodesEntryID() bool {
	return pl.decodesType(func(t TypeRef) bool { return pl.IDTable(t) != nil })
}

// loadsCodedRows reports a data loader reading a coded table's rows, each $id through the coded id (CODEGEN.md §5.3, DECISIONS 619).
func (pl *CppNamePlan) loadsCodedRows() bool {
	return pl.e.Mode == ModeData && slices.ContainsFunc(pl.values, func(v *Value) bool { return v.Type.Coded != nil })
}

// loadsRows reports a data loader reading a table's or a keyed list's rows.
func (pl *CppNamePlan) loadsRows() bool {
	return pl.e.Mode == ModeData && slices.ContainsFunc(pl.values, IsContainer)
}

// checksForeignKeys reports a data reader checking a key into another package's container.
func (pl *CppNamePlan) checksForeignKeys() bool {
	return pl.e.Mode == ModeData && len(pl.foreign.Read) > 0
}

// checksCells reports a Resolve or a data reader checking the keys a lookup's cells hold: a lookup fn of a decoded class whose result holds a ref.
func (pl *CppNamePlan) checksCells() bool {
	if !pl.resolves() && !pl.checksForeignKeys() {
		return false
	}
	return slices.ContainsFunc(append(pl.classes(), readClasses(pl.foreign)...), func(c any) bool {
		_, fns := classBody(c)
		return slices.ContainsFunc(fns, func(fn *ExportFn) bool {
			held := false
			walkTypeRef(fn.Result, func(t TypeRef) { held = held || t.Kind == types.Ref })
			return fn.Kind == FnLookup && held
		})
	})
}

// searchesEnums reports an emit writing a lower-bound search: an enum's or a variant's kind enum's helpers or a coded id's <Rec>IdFromWire, in every mode, or, baked, a public table's <Rec>IdFromWire, selected or not (idenums.go), or a selected container's Find.
func (pl *CppNamePlan) searchesEnums() bool {
	if slices.ContainsFunc(pl.p.Types, func(t Type) bool { return isVariant(t) || isEnum(t) }) {
		return true
	}
	table := func(v *Value) bool { return tableRecord(v) != nil }
	return len(codedValues(pl.p)) > 0 || pl.baked() && (slices.ContainsFunc(pl.values, IsContainer) || slices.ContainsFunc(pl.p.Values, table))
}

// isEnum reports an enum.
func isEnum(t Type) bool {
	_, ok := t.(*Enum)
	return ok
}

// resolves reports an emit writing Resolve: a class resolving a ref at load (declareAccess).
func (pl *CppNamePlan) resolves() bool {
	return !pl.baked() && slices.ContainsFunc(pl.classes(), func(c any) bool { return pl.walks(c, map[any]bool{}) })
}

// buildsEntries reports an emit writing an entry or a row hook.
func (pl *CppNamePlan) buildsEntries() bool {
	return len(pl.rows) > 0 || slices.ContainsFunc(pl.p.Types, func(t Type) bool {
		rec, ok := t.(*Record)
		return ok && pl.entry(rec)
	})
}

// getsLookups reports an emit writing a lookup's getter: a lookup fn of the package or of one of its classes.
func (pl *CppNamePlan) getsLookups() bool {
	lookup := func(fn *ExportFn) bool { return fn.Kind == FnLookup }
	return slices.ContainsFunc(pl.p.Fns, lookup) || slices.ContainsFunc(pl.classes(), func(c any) bool {
		_, fns := classBody(c)
		return slices.ContainsFunc(fns, lookup)
	})
}

// buildsDefaults reports a types-mode emit whose decoder, of a class of this package or a reader of another's, builds a default holding a record once, through the baked filler's statements (CODEGEN.md §5.13; DECISIONS 386).
func (pl *CppNamePlan) buildsDefaults() bool {
	return len(pl.keptFields()) > 0
}

// runsConformance reports an emit that may write a conformance file: a translated fn or method, or a baked lookup, whatever the vectors (CONFORMANCE.md §7).
func (pl *CppNamePlan) runsConformance() bool {
	return pl.writesBodies() || pl.baked() && slices.ContainsFunc(pl.p.Fns, func(fn *ExportFn) bool { return fn.Kind == FnLookup })
}
