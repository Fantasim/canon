package ir

import (
	"maps"
	"slices"
	"strings"
)

// CppFixedListed are the names text/cpp_fixed_locals.txt lists for the constructs and the §7.7 helpers, the numbered families by their first name (CODEGEN.md §7.9 (TIDY fixed locals)).
func CppFixedListed() (names, families []string) {
	sections := slices.Collect(maps.Keys(cppFixedSections()))
	slices.Sort(sections)
	for _, sec := range sections {
		if slices.Contains(cppPrefixSections(), sec) {
			continue
		}
		for _, n := range cppFixedSections()[sec] {
			if familyFirst(n) {
				families = append(families, strings.TrimSuffix(n, "+"))
			} else {
				names = append(names, n)
			}
		}
	}
	return names, families
}

// cppPrefixSections are the sections holding a member local's prefix, not a name.
func cppPrefixSections() []string {
	var out []string
	for sec, names := range cppFixedSections() { //canon:unordered a set
		if len(names) == 1 && slices.Contains([]string{cppSlotPrefix, cppKeptPrefix, cppBlockPrefix}, names[0]) {
			out = append(out, sec)
		}
	}
	return out
}

// CppFixedLocal reports a name the tables list, alone or in a numbered family, whatever the emit.
func CppFixedLocal(name string) bool {
	names, families := CppFixedListed()
	return slices.Contains(names, name) || slices.ContainsFunc(families, func(first string) bool { return inFamily(name, familyNamed(first)) })
}

// CppLocalDeclared reports name among the fixed locals of pl, or in one of its local families.
func CppLocalDeclared(pl *CppNamePlan, name string) bool {
	return slices.Contains(pl.fixedLocals(), name) || slices.ContainsFunc(pl.localFamilies(), func(f nameFamily) bool { return inFamily(name, f) })
}

func inFamily(name string, f nameFamily) bool {
	return numbered(name, f.prefix) && !belowFirst(name, f)
}

// CppDefineRefused reports a define name E8011 refuses (CODEGEN.md §7.9).
func CppDefineRefused(name string) bool { return defineProblem(name) != nil }

// CppStdNames are the standard-library names generated code writes that a define cannot take, sorted.
func CppStdNames() []string { return slices.Sorted(maps.Keys(cppStdNames())) }

// CppMemberLocal reports a local pl's generator builds on a member and spells name (memberLocals).
func CppMemberLocal(pl *CppNamePlan, name string) bool {
	return slices.ContainsFunc(pl.memberLocals(), func(l memberLocal) bool { return l.spells(name) })
}
