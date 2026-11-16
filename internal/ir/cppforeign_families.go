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

// families are the numbered families pl's generator can write, whatever the data's size (CODEGEN.md §3.5, §7.9, DECISIONS 566): Build<N> and kBulk<N> of a baked emit, Decode<N> where a class is decoded, and k<NAME>Elems<N> of each constant whose type NestedArrays takes.
func (pl *CppNamePlan) families() []nameFamily {
	var out []nameFamily
	switch {
	case pl.baked():
		out = append(out, nameFamily{prefix: cppBuild, origin: pl.p.Name}, nameFamily{prefix: cppBulkPrefix, origin: pl.p.Name})
	case len(pl.classes()) > 0:
		out = append(out, nameFamily{prefix: CppDecode, origin: pl.p.Name})
	}
	for _, c := range pl.p.Consts {
		if pl.NestedArrays(c.Type) {
			out = append(out, nameFamily{prefix: pl.ElemsName(c, 0), origin: pl.p.Name + qnameSep + c.Name, first: 1, item: c, note: foreignNote{renamed: true}})
		}
	}
	return out
}

// familyDeclared are the project's #define names that spell a name of one of pl's numbered families, in family then name order: the generator may write any of them, so each is a fixed name pl declares (DECISIONS 566).
func (s *stage) familyDeclared(pl *CppNamePlan) []declaredName {
	defs := s.projectDefines()
	if len(defs) == 0 {
		return nil
	}
	names := s.sortedDefines()
	var out []declaredName
	for _, f := range pl.families() {
		for _, name := range names {
			if numbered(name, f.prefix) && !belowFirst(name, f) {
				out = append(out, declaredName{name: name, origin: f.origin, item: f.item, note: f.note})
			}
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

// belowFirst reports a name of f whose number is under f's first: a part or array the generator never writes.
func belowFirst(name string, f nameFamily) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(name, f.prefix))
	return err != nil || n < f.first
}
