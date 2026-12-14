package ir

import (
	"maps"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
)

// CppNamePlan is every C++ name gen/cpp declares for a package and its cpp emit in data or types mode, per scope (CODEGEN.md §3.3–§3.5, §5, §7.2, §7.7): the namespace, detail, conformance, the input namespace, each class and enum; stage E reports E8005 and E8011 from its problems (decision 37), and across the packages emitted into one namespace; gen/cpp writes its names from the lookups.
type CppNamePlan struct {
	fns     map[string]bool // fnNames, once built
	p       *Package
	e       *Emit
	values  []*Value
	holders map[any][]*Value // per class (a *Record, *Variant or *Case), the emitted values holding it
	namer
	ns      *nameScope     // the namespace's own names that other packages' headers share (§3.5)
	nsItems map[string]any // the item each namespace name was declared for
	shared  []cppShared
	nested  []*Record       // the records a table field of the package holds (CODEGEN.md §4.2)
	foreign *ForeignUse     // the other packages' classes the emit builds (CODEGEN.md §2.8)
	rows    []ForeignRow    // the other packages' records its tables hold (§5.9)
	tables  []NamedBranches // the build-time branch tables its decoders read, once found (BranchTables)
	tabled  bool
	boxed   map[*Field]bool // the optional fields held through std::unique_ptr, which keep their storage (CODEGEN.md §7.2)
	reads   map[any]bool    // the classes a data emit reads, each with a Read<T> (cppReads)
}

// cppShared is a name a header declares in the emit's namespace, or in its detail or conformance namespace, a name its sources declare in an anonymous namespace there, or a segment of the namespace itself, with what declared it.
type cppShared struct {
	scope, name, origin string
	item                any
	meets               cppMeet     // the same kind of another package's meets it legally
	note                foreignNote // how E8005 names it when two packages meet in it: derived, and under which owner (noteDeclared)
}

// cppMeet is how a shared name meets another package's same name (CODEGEN.md §3.5).
type cppMeet uint8

// PlanCppNames is the name plan of p's cpp emit e, with every problem found; a types-mode emit writes no value (CODEGEN.md §2.2).
func PlanCppNames(p *Package, e *Emit) *CppNamePlan {
	pl := &CppNamePlan{p: p, e: e, holders: map[any][]*Value{}, nsItems: map[string]any{}, namer: newNamer(p.Name, cppValidIdent)}
	pl.macros = cppMacros
	for _, v := range p.Values {
		if e.Mode != ModeTypes && (e.Values == nil || slices.Contains(e.Values, v.Name)) {
			pl.values = append(pl.values, v)
		}
	}
	pl.nested, pl.boxed = nestedRows(p), newClassGraph(p).boxed
	pl.foreign, pl.rows, pl.reads = ForeignUses(p, e), ForeignRows(p, e), cppReads(p, e)
	pl.holdersOf()
	pl.declareAll()
	pl.shareSegments()
	return pl
}

// Problems are the plan's problems, in generation order.
func (pl *CppNamePlan) Problems() []GoNameProblem { return pl.problems }

// UpperCamel is C++'s and TypeScript's UpperCamel(x) (CODEGEN.md §3.2): Cap of every word.
func UpperCamel(name string) string {
	var b strings.Builder
	for _, w := range words(name) {
		b.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
	}
	return b.String()
}

// cppVerbatim is a name as Canon spells it, with `_` when C++ reserves it (CODEGEN.md §3.4).
func cppVerbatim(name string) string {
	if CppReserved(name) {
		return name + underscore
	}
	return name
}

// cppParamName is a parameter or read of a translated fn or lookup as C++ spells it: verbatim, with `_` added when generated code writes the name bare beside it, an integer type, `size_t` or a helper (CODEGEN.md §3.4). gen/cpp spells a parameter, a read and a vector field so; a `@cpp(name:)` renames none of them.
func cppParamName(name string) string {
	out := cppVerbatim(name)
	if cppWrittenIdents[name] && out == name {
		out += underscore
	}
	return out
}

// CppWrittenIdents are the identifiers generated C++ writes unqualified beside the plan's names, sorted: the names a parameter, a read, a local and a constant are escaped against (CODEGEN.md §3.4).
func CppWrittenIdents() []string { return slices.Sorted(maps.Keys(cppWrittenIdents)) }

func cppOverride(n NameOptions, derived string) string {
	if n.Name != "" {
		return n.Name
	}
	return derived
}

// TypeName is a record's, enum's, variant's or dependent type's C++ name: its Canon name, or its @cpp(name:) (CODEGEN.md §3.3, §3.5); "" for another Type.
func (pl *CppNamePlan) TypeName(t Type) string {
	switch x := t.(type) {
	case *Record:
		return cppOverride(pl.typeOverride(NameOptions{Name: x.Cpp.Name}), x.Name)
	case *Enum:
		return cppOverride(pl.typeOverride(x.Cpp), x.Name)
	case *Variant:
		return cppOverride(pl.typeOverride(x.Cpp), x.Name)
	case *Dependent:
		return cppOverride(pl.typeOverride(x.Cpp), x.Name)
	}
	return ""
}

// CaseName is a case's class, T + UpperCamel(c), or its @cpp(name:) (CODEGEN.md §3.3).
func (pl *CppNamePlan) CaseName(v *Variant, c *Case) string {
	return cppOverride(pl.typeOverride(NameOptions{Name: c.Cpp.Name}), pl.TypeName(v)+UpperCamel(c.Name))
}

// AsName is a case's accessor, As + UpperCamel(c) or As + its @cpp(name:) (CODEGEN.md §3.5).
func (pl *CppNamePlan) AsName(c *Case) string {
	return cppAsPrefix + cppOverride(NameOptions{Name: c.Cpp.Name}, UpperCamel(c.Name))
}

// KindName is a variant's kind enum, TKind (CODEGEN.md §5.5).
func (pl *CppNamePlan) KindName(v *Variant) string { return pl.TypeName(v) + GoKind }

// Enumerator is an enum member, verbatim or its @cpp(name:) (CODEGEN.md §3.3).
func (pl *CppNamePlan) Enumerator(m *EnumMember) string {
	return cppOverride(m.Cpp, cppVerbatim(m.Name))
}

// KindMember is a case's kind-enum member, verbatim or its @cpp(name:) (CODEGEN.md §3.5).
func (pl *CppNamePlan) KindMember(c *Case) string {
	return cppOverride(NameOptions{Name: c.Cpp.Name}, cppVerbatim(c.Name))
}

// ConstName is a constant, verbatim or its @cpp(name:) (CODEGEN.md §3.3).
func (pl *CppNamePlan) ConstName(c *Const) string {
	return cppOverride(c.Cpp, cppParamName(c.Name))
}

// valueOrigin is value v as messages name it, qualified by the package.
func (pl *CppNamePlan) valueOrigin(v *Value) string { return pl.p.Name + qnameSep + v.Name }

// ContainerName is a table's or keyed list's class, UpperCamel(v) (CODEGEN.md §5.9).
func (pl *CppNamePlan) ContainerName(v *Value) string { return UpperCamel(v.Name) }

// SchemaName is a value's schema constant, k + UpperCamel(v) + Schema (CODEGEN.md §3.3).
func (pl *CppNamePlan) SchemaName(v *Value) string {
	return cppConstPrefix + UpperCamel(v.Name) + goSchemaSuffix
}

// FieldGetter is a field's getter, Get + UpperCamel(f) or its @cpp(name:), then Key or Keys for a ref (CODEGEN.md §3.3, §5.8); the resolved getter is the name without them.
func (pl *CppNamePlan) FieldGetter(f *Field) (getter, resolved string) {
	resolved = cppOverride(NameOptions{Name: f.Cpp.Name}, GoGet+UpperCamel(f.Name))
	return resolved + cppKeySuffix(f.Type), resolved
}

// FnName is a method's or package fn's name, UpperCamel(fn) or its @cpp(name:) (CODEGEN.md §3.3).
func (pl *CppNamePlan) FnName(fn *ExportFn) string {
	return cppOverride(fn.Cpp, UpperCamel(fn.Name))
}

// Member is the storage `f_` of a field, stored fn or snapshot value (CODEGEN.md §7.2), from its Canon name.
func (pl *CppNamePlan) Member(canon string) string { return canon + underscore }

// PureName is a translated method's pure function in detail, <Class>_<fn> (CODEGEN.md §3.3).
func (pl *CppNamePlan) PureName(class string, fn *ExportFn) string {
	return class + underscore + fn.Name
}

// SplitPureName is the pure function in detail of a package-level translated fn PublicApart splits (a structured parameter; a sized integer, Duration or optional of either as the result), its Canon name verbatim (CODEGEN.md §3.4, §5.10; DECISIONS 524 (D-STRUCTPARAM), 644 (D-FNRESULT)); "" for any other fn, whose public function is its pure one.
func (pl *CppNamePlan) SplitPureName(fn *ExportFn) string {
	if fn.Kind != FnTranslated || !PublicApart(fn) {
		return ""
	}
	return cppVerbatim(fn.Name)
}

// Upper is P, the UpperCamel of the package's last segment, which the snapshot, store, access struct and conformance entry point are named after (CODEGEN.md §3.3).
func (pl *CppNamePlan) Upper() string {
	segs := strings.Split(pl.p.Name, qnameSep)
	return UpperCamel(segs[len(segs)-1])
}

// cppKeySuffix is Key for a ref, Keys for a list of refs, "" else (CODEGEN.md §3.3).
func cppKeySuffix(t TypeRef) string {
	switch {
	case t.Kind == types.Ref:
		return cppKey
	case t.Kind == types.List && t.Elem != nil && t.Elem.Kind == types.Ref:
		return cppKeys
	}
	return ""
}

// holdersOf lists, per class, the emitted values holding it by value: through fields, lists, maps, optionals and stored results (gen/cpp's rule).
func (pl *CppNamePlan) holdersOf() {
	for _, v := range pl.values {
		root := v.Type
		if root.Kind != types.Record && root.Elem != nil {
			root = *root.Elem
		}
		if root.Named != nil {
			pl.hold(root.Named, v, map[any]bool{})
		}
	}
}

func (pl *CppNamePlan) hold(key any, v *Value, seen map[any]bool) {
	if seen[key] || !pl.ownClass(key) {
		return
	}
	seen[key] = true
	pl.holders[key] = append(pl.holders[key], v)
	for _, to := range cppHeld(key) {
		pl.hold(to, v, seen)
	}
}

// ownClass reports a record, variant or case with fields of this package.
func (pl *CppNamePlan) ownClass(key any) bool {
	switch k := key.(type) {
	case *Record:
		return k.Pkg == pl.p.Name
	case *Variant:
		return k.Pkg == pl.p.Name
	case *Case:
		return len(k.Fields) > 0
	}
	return false
}

// cppHeld are the classes a class holds by value: a variant its cases with fields, a record or case the records and variants of its fields and stored results.
func cppHeld(key any) []any {
	if v, ok := key.(*Variant); ok {
		return casesWithFields(v)
	}
	fields, fns := classBody(key)
	var out []any
	for _, f := range fields {
		out = cppClassesOf(f.Type, out)
	}
	for _, fn := range fns {
		if fn.Kind != FnTranslated {
			out = cppClassesOf(fn.Result, out)
		}
	}
	return out
}

func cppClassesOf(t TypeRef, out []any) []any {
	if (t.Kind == types.Record || t.Kind == types.Variant) && t.Named != nil {
		return append(out, t.Named)
	}
	if t.Elem != nil && (t.Kind == types.List || t.Kind == types.Map || t.Kind == types.DepMap || t.Kind == types.Optional || t.Kind == types.Table) {
		return cppClassesOf(*t.Elem, out)
	}
	return out
}

// Resolves reports a ref of class that gets a resolved getter: in a baked emit, one into a container the emit selects; else every holder of the class resolves it into its target container, the holder being that container or both being @reload; else it is a key only (CODEGEN.md §5.8, §5.11; log-2026-09-24 "ir name plans + support plan").
func (pl *CppNamePlan) Resolves(t TypeRef, class any) bool {
	if t.Kind == types.List && t.Elem != nil {
		t = *t.Elem
	}
	r := t.Ref
	if t.Kind != types.Ref || r == nil || r.Coll != types.CollLet || r.Local || r.Value == "" || r.Pkg != pl.p.Name {
		return false
	}
	if pl.baked() {
		return pl.resolvesBaked(r)
	}
	i := slices.IndexFunc(pl.values, func(v *Value) bool { return v.Name == r.Value })
	if i < 0 || pl.values[i].Type.Kind == types.Record {
		return false
	}
	return allResolve(pl.holders[class], pl.values[i])
}
