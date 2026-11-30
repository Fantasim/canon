package ir

import (
	"slices"
	"testing"
)

// TestFixedLocalTables is CODEGEN.md §7.9 (TIDY fixed locals): every local the tables list is a name a #define can hold (no runtime-header identifier, no reserved name, which E8011 refuses first, so listing one would judge nothing), and every family is a prefix and its first number as strconv writes it.
func TestFixedLocalTables(t *testing.T) {
	names, families := CppFixedListed()
	for _, n := range append(names, families...) {
		if defineProblem(n) != nil {
			t.Errorf("%s: no #define can hold it, the define's own finding refuses it first", n)
		}
	}
	for _, first := range families {
		if f := familyNamed(first); f.prefix == first || !numbered(first, f.prefix) {
			t.Errorf("%s: no prefix and number", first)
		}
	}
	for _, prefix := range []string{cppSlotPrefix, cppKeptPrefix, cppBlockPrefix} {
		if prefix == "" {
			t.Error("a prefix section of text/cpp_fixed_locals.txt is missing or empty")
		}
	}
	used := slices.Concat(cppPrefixSections(), []string{CppMatchPattern})
	for _, h := range cppInputHelpers {
		used = append(used, h.names...)
	}
	for _, c := range cppFixedConstructs {
		if _, ok := cppFixedSections()[c.section]; !ok {
			t.Errorf("%s: no such section of text/cpp_fixed_locals.txt", c.section)
		}
		used = append(used, c.section)
	}
	for sec := range cppFixedSections() { //canon:unordered each section alone
		if !slices.Contains(used, sec) {
			t.Errorf("[%s]: a section no construct, helper or prefix reads", sec)
		}
	}
}

// TestFixedLocalsByConstruct is CODEGEN.md §7.9 (TIDY fixed locals): each construct's locals are declared exactly by an emit whose code writes the construct.
func TestFixedLocalsByConstruct(t *testing.T) {
	shape := &Variant{Pkg: "p", Name: "Shape", Cases: []*Case{{Name: "dot"}}}
	record := &Record{Pkg: "p", Name: "R"}
	cases := []struct {
		name, local string
		mode        Mode
		types       []Type
		want        bool
	}{
		{"a types variant's decoder", "tag", ModeTypes, []Type{shape}, true},
		{"a types variant's kind helpers", "mid", ModeTypes, []Type{shape}, true},
		{"a types emit has no loader", "values", ModeTypes, []Type{shape}, false},
		{"no dependent type", "disc", ModeTypes, []Type{shape}, false},
		{"a baked variant is not decoded", "tag", ModeBaked, []Type{shape}, false},
		{"a baked variant's kind helpers", "mid", ModeBaked, []Type{shape}, true},
		{"a record has no tag", "tag", ModeTypes, []Type{record}, false},
		{"a record has no enum helper", "mid", ModeTypes, []Type{record}, false},
		{"a record's decoder", "x1", ModeTypes, []Type{record}, true},
		{"a decoder writes no x0", "x0", ModeTypes, []Type{record}, false},
	}
	for _, c := range cases {
		pl := PlanCppNames(&Package{Name: "p", Types: c.types}, &Emit{Target: TargetCpp, Mode: c.mode, Namespace: "p"})
		if got := CppLocalDeclared(pl, c.local); got != c.want {
			t.Errorf("%s: %s declared %v, want %v", c.name, c.local, got, c.want)
		}
	}
}

// TestStdNamesRefused is CODEGEN.md §7.9 (TIDY fixed locals): every standard-library name ir lists is E8011 `reserved` as a define, and no runtime-header identifier, which the runtime list already refuses.
func TestStdNamesRefused(t *testing.T) {
	for name := range cppStdNames() { //canon:unordered each name alone
		if defineProblem(name) == nil || cppRuntimeNames()[name] {
			t.Errorf("%s: refused %v, a runtime identifier %v", name, defineProblem(name) != nil, cppRuntimeNames()[name])
		}
	}
}

// TestMemberLocalSpells is CODEGEN.md §7.9 (TIDY fixed locals): a member local is its prefix and member, a baked block's the prefix, its depth and `_` before the member.
func TestMemberLocalSpells(t *testing.T) {
	plain := memberLocal{prefix: cppSlotPrefix, member: "stat_"}
	block := memberLocal{prefix: cppBlockPrefix, member: "items_", numbered: true}
	cases := []struct {
		l    memberLocal
		name string
		want bool
	}{
		{plain, "e_stat_", true}, {plain, "stat_", false}, {plain, "e_stats_", false},
		{block, "b3_items_", true}, {block, "b12_items_", true}, {block, "b_items_", false}, {block, "b03_items_", false}, {block, "bx_items_", false},
	}
	for _, c := range cases {
		if got := c.l.spells(c.name); got != c.want {
			t.Errorf("%+v spells %s: %v, want %v", c.l, c.name, got, c.want)
		}
	}
}
