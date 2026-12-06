package ir

import (
	"cmp"
	"slices"
	"strings"
)

// CppDefine is one line of a package's defines header, a member's, a constant's or a coded table entry's (CODEGEN.md §7.9): Const is nil for a member's, whose Enum and Member name it; an entry's names its let (table) and the entry (entry).
type CppDefine struct {
	Name   string
	Enum   *Enum
	Member *EnumMember
	Const  *Const
	order  int
	table  *Value
	entry  string
}

// CppDefineLines are the enums' and constants' lines of p's defines, the lines gen/cpp writes: defineLines but a coded table's, which are judged and named (CppDefineNames) like the others (CODEGEN.md §7.9, DECISIONS 619).
func CppDefineLines(p *Package) []CppDefine {
	return slices.DeleteFunc(defineLines(p), func(d CppDefine) bool { return d.table != nil })
}

// defineLines are p's defines in declaration order, the members of an enum in theirs, a coded table's entries by code ascending, retired ones included (CODEGEN.md §2.7, §7.9, DECISIONS 389, 390, 619).
func defineLines(p *Package) []CppDefine {
	var out []CppDefine
	for _, t := range p.Types {
		e, ok := t.(*Enum)
		if !ok || !e.HasCppDefines {
			continue
		}
		for _, m := range e.Members {
			out = append(out, CppDefine{Name: defineName(e.CppDefines, m.Name), Enum: e, Member: m, order: e.Order})
		}
	}
	for _, c := range p.Consts {
		if c.HasCppDefines {
			out = append(out, CppDefine{Name: defineName(c.CppDefines, c.Name), Const: c, order: c.Order})
		}
	}
	for _, v := range p.Values {
		if set := v.Type.Coded; set != nil && set.defines.present {
			out = append(out, tableDefines(set, v)...)
		}
	}
	slices.SortStableFunc(out, func(a, b CppDefine) int { return a.order - b.order })
	return out
}

// tableDefines are the defines of coded table v, whose IDSet set is: one per entry key as written, retired ones included, the key when it starts with the prefix, else prefix + key (the names the project scan reads, DECISIONS 681), ordered by the codes ascending, since entry order moves with entry files (CODEGEN.md §2.10, §7.9; DECISIONS 619); a key the value lacks sorts last, by key.
func tableDefines(set *IDSet, v *Value) []CppDefine {
	codeOf := make(map[string]int64, len(set.Keys))
	for i, k := range set.Keys {
		codeOf[k] = set.Codes[i]
	}
	keys := slices.Clone(set.defines.keys)
	slices.SortStableFunc(keys, func(a, b string) int { return compareCodes(codeOf, a, b) })
	out := make([]CppDefine, 0, len(keys))
	for _, k := range keys {
		out = append(out, CppDefine{Name: defineName(set.defines.prefix, k), order: set.defines.order, table: v, entry: set.Table + qnameSep + k})
	}
	return out
}

// compareCodes orders keys a and b by their codes in codeOf, a key without one after every coded key, then by key.
func compareCodes(codeOf map[string]int64, a, b string) int {
	ca, okA := codeOf[a]
	cb, okB := codeOf[b]
	switch {
	case okA && okB:
		return cmp.Compare(ca, cb)
	case okA != okB:
		return cmp.Compare(BoolIndex(okB), BoolIndex(okA)) // the coded one first
	}
	return cmp.Compare(a, b)
}

// CppDefineNames are the macros p's defines header writes, coded tables' included, sorted and distinct (DECISIONS 391, 619).
func CppDefineNames(p *Package) []string {
	var out []string
	for _, d := range defineLines(p) {
		out = append(out, d.Name)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// CppGuardNames are the macros a file of p's cpp emit can meet: p's own defines and those of the packages it reads, sorted and distinct (CODEGEN.md §7.9, DECISIONS 391, 403); gen/cpp guards exactly these, and the foreign-define rule excepts them.
func CppGuardNames(p *Package) []string {
	out := CppDefineNames(p)
	for _, ref := range p.Imports {
		out = append(out, ref.CppDefines...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// defineName is a name's macro: the name when it starts with the prefix, else prefix + name (CODEGEN.md §7.9).
func defineName(prefix, name string) string {
	if strings.HasPrefix(name, prefix) {
		return name
	}
	return prefix + name
}

// origin is the Canon item the line defines, as findings name it.
func (d CppDefine) origin() string {
	if d.Const != nil {
		return d.Const.Name
	}
	if d.entry != "" {
		return d.entry
	}
	return d.Enum.QName() + qnameSep + d.Member.Name
}

// decl is the declaration the line belongs to: its enum, its constant or its table.
func (d CppDefine) decl() any {
	switch {
	case d.Const != nil:
		return d.Const
	case d.table != nil:
		return d.table
	}
	return d.Enum
}
