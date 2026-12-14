package ir

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// nameFamily is a numbered family of names the C++ generator writes: prefix and a decimal number from first on, declared for origin; item and note are those of the family's unnumbered name when it has one (a constant's k<NAME>Elems: renamed by @cpp(name:) on the constant).
type nameFamily struct {
	prefix, origin string
	first          int
	item           any
	note           foreignNote
}

// families are the numbered families pl's generator can write, whatever the data's size (CODEGEN.md §3.5, §7.9, DECISIONS 566): Build<N> and kBulk<N> of a baked emit, Decode<N> where a class is decoded, k<NAME>Elems<N> of each constant whose type NestedArrays takes, n<N>, the loop indices of those constants' initializer lambdas (IR-DEFINETEMPS) and of a baked Build's nested arrays, t<N>, the temporaries of a translated body in a header (R1 of CPP-OWED), then the numbered locals of the code it writes outside a translated body (localFamilies).
func (pl *CppNamePlan) families() []nameFamily {
	var out []nameFamily
	switch {
	case pl.baked():
		out = append(out, nameFamily{prefix: cppBuild, origin: pl.p.Name}, nameFamily{prefix: cppBulkPrefix, origin: pl.p.Name})
	case !pl.data() && len(pl.classes()) > 0:
		out = append(out, nameFamily{prefix: CppDecode, origin: pl.p.Name})
	}
	nested := false
	for _, c := range pl.p.Consts {
		if pl.NestedArrays(c.Type) {
			nested = true
			out = append(out, nameFamily{prefix: pl.ElemsName(c, 0), origin: pl.p.Name + qnameSep + c.Name, first: 1, item: c, note: foreignNote{renamed: true}})
		}
	}
	if nested || pl.baked() {
		out = append(out, nameFamily{prefix: cppNestedIndex, origin: pl.p.Name}) // loop indices in a lambda body or in Build, whatever the data's size
	}
	if pl.writesBodies() {
		out = append(out, nameFamily{prefix: cppTempPrefix, origin: pl.p.Name, first: 1})
	}
	return append(append(out, pl.readFamilies()...), pl.localFamilies()...)
}

// writesBodies reports an emit that writes a translated body into a header: a translated package fn or method, whose temporaries are t1, t2, … (CODEGEN.md §5.10).
func (pl *CppNamePlan) writesBodies() bool {
	return len(pl.methods()) > 0 || slices.ContainsFunc(pl.p.Fns, func(fn *ExportFn) bool { return fn.Kind == FnTranslated })
}

// CppNestedIndex is the loop index n<depth> of a nested array's lambda or of Build (CODEGEN.md §7.9, DECISIONS 566).
func CppNestedIndex(depth int) string { return cppNestedIndex + strconv.Itoa(depth) }

// CppTemp is the temporary t<n> of a translated body (CODEGEN.md §5.10, §7.9).
func CppTemp(n int) string { return cppTempPrefix + strconv.Itoa(n) }

// familyDeclared are the project's #define names that spell a name of one of pl's numbered families, in family then name order: the generator may write any of them, so each is a fixed name pl declares (DECISIONS 566).
func (s *stage) familyDeclared(pl *CppNamePlan) []declaredName {
	defs := s.projectDefines()
	if len(defs) == 0 {
		return nil
	}
	names := s.sortedDefines()
	var out []declaredName
	for _, f := range pl.families() {
		for _, name := range prefixed(names, f.prefix) {
			if numbered(name, f.prefix) && !belowFirst(name, f) {
				out = append(out, declaredName{name: name, origin: f.origin, item: f.item, note: f.note})
			}
		}
	}
	return out
}

// fixedDeclared are the project's #define names that spell a local or a parameter pl's generator fixes outside a translated body, in name order: foreignFixed names pl declares (CODEGEN.md §7.9 (TIDY fixed locals)).
func (s *stage) fixedDeclared(pl *CppNamePlan) []declaredName {
	defs := s.projectDefines()
	if len(defs) == 0 {
		return nil
	}
	var out []declaredName
	for _, name := range pl.fixedLocals() {
		if _, written := defs[name]; written {
			out = append(out, declaredName{name: name, origin: pl.p.Name})
		}
	}
	return out
}

// sortedDefines are the project's define names in order, sorted once.
func (s *stage) sortedDefines() []string {
	if s.projNames == nil {
		s.projNames = slices.Sorted(maps.Keys(s.projectDefines()))
	}
	return s.projNames
}

// prefixed are the names that start with prefix: the contiguous run of the byte-sorted names from prefix's lower bound, a sub-slice of names (DECISIONS 566).
func prefixed(names []string, prefix string) []string {
	lo, _ := slices.BinarySearch(names, prefix)
	hi := lo
	for hi < len(names) && strings.HasPrefix(names[hi], prefix) {
		hi++
	}
	return names[lo:hi]
}

// belowFirst reports a name of f whose number is under f's first: a part or array the generator never writes.
func belowFirst(name string, f nameFamily) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(name, f.prefix))
	return err != nil || n < f.first
}
