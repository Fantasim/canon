package cgen_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// typeEdit is one CT-17 edit of a package's IR: it changes the first declaration it applies to and reports the type
// refs whose holders must move, nil when the package has nothing to edit.
type typeEdit struct {
	name string
	edit func(p *ir.Package) func(*ir.TypeRef) bool
}

var typeEdits = []typeEdit{
	{"an enum member renamed", func(p *ir.Package) func(*ir.TypeRef) bool {
		return onEnum(p, false, 1, func(e *ir.Enum) { e.Members[0].Name += "Renamed" })
	}},
	{"two enum members reordered", func(p *ir.Package) func(*ir.TypeRef) bool {
		return onEnum(p, false, 2, func(e *ir.Enum) {
			e.Members[0], e.Members[1] = e.Members[1], e.Members[0]
			e.Members[0].Index, e.Members[1].Index = 0, 1
		})
	}},
	{"an enum member added", func(p *ir.Package) func(*ir.TypeRef) bool {
		return onEnum(p, false, 0, func(e *ir.Enum) {
			e.Members = append(e.Members, &ir.EnumMember{Name: "added", Wire: "added", Index: len(e.Members), Code: maxCode(e) + 1})
		})
	}},
	{"a @codes code changed", func(p *ir.Package) func(*ir.TypeRef) bool {
		return onEnum(p, true, 1, func(e *ir.Enum) { e.Members[len(e.Members)-1].Code = maxCode(e) + 1 })
	}},
	{"two cases reordered", func(p *ir.Package) func(*ir.TypeRef) bool {
		return onVariant(p, func(v *ir.Variant) { v.Cases[0], v.Cases[1] = v.Cases[1], v.Cases[0] })
	}},
	{"a case renamed", func(p *ir.Package) func(*ir.TypeRef) bool {
		return onVariant(p, func(v *ir.Variant) { v.Cases[0].C.Name = "renamed" })
	}},
	{"a branch renamed", func(p *ir.Package) func(*ir.TypeRef) bool {
		for _, ty := range p.Types {
			if d, ok := ty.(*ir.Dependent); ok && len(d.Branches) > 0 && valueNames(p, d) {
				d.Branches[0].Name += "Renamed"
				return named(d.QName())
			}
		}
		return nil
	}},
	{"two table entries reordered", reorderEntries},
}

// CODEGEN.md §8a.11 CT-17, §8a.3 CS-04 rule 2: over every baked fixture, each edit of a type or of a table's entries moves the stamp of every value that names it.
func TestValueStampsMove(t *testing.T) {
	t.Parallel()
	applied := make([][]string, len(bakedNames))
	each.Row(t, bakedNames, func(name string) string { return name }, func(t *testing.T, i int, name string) {
		before := valueStamps(t, freshBaked(t, bakedDir, name))
		for _, e := range typeEdits {
			p := freshBaked(t, bakedDir, name)
			if holds := e.edit(p); holds != nil {
				applied[i] = append(applied[i], e.name)
				checkMoved(t, name+": "+e.name, p, holds, before)
			}
		}
		dir, record := withAddedMember(t, name)
		p := freshBaked(t, dir, name)
		checkMoved(t, name+": a view member added", p, named(p.Name+"."+record), before)
	})
	for _, e := range typeEdits {
		if !slices.Contains(slices.Concat(applied...), e.name) {
			t.Errorf("no fixture has a declaration for %s", e.name)
		}
	}
}

// checkMoved reports a value of p holding a type ref holds accepts whose stamp did not move from before.
func checkMoved(t *testing.T, what string, p *ir.Package, holds func(*ir.TypeRef) bool, before map[string]string) {
	t.Helper()
	after, moved := valueStamps(t, p), 0
	for _, v := range p.Values {
		if !reaches(&v.Type, holds, map[ir.Type]bool{}) {
			continue
		}
		moved++
		if after[v.Name] == before[v.Name] {
			t.Errorf("%s: %s's stamp %s did not move", what, v.Name, after[v.Name])
		}
	}
	if moved == 0 {
		t.Errorf("%s: no value names the edited declaration", what)
	}
}

// freshBaked is baked fixture name analyzed anew from dir, so a test may edit its IR.
func freshBaked(t *testing.T, dir, name string) *ir.Package {
	t.Helper()
	for _, p := range analyzed(t, dir, map[string]string{"out": t.TempDir()}, true) {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no baked fixture %s", name)
	return nil
}

// valueStamps are each value's stamp: its stamp object's, or a scalar's stamped definition's (CS-04).
func valueStamps(t *testing.T, p *ir.Package) map[string]string {
	t.Helper()
	e := cEmit(p)
	pl := ir.PlanCNames(p, e)
	h := fileOf(t, genWith(t, p, ir.CHeaderInline), ".gen.h")
	out := map[string]string{}
	for _, v := range p.Values {
		name := strings.TrimPrefix(pl.Container(v), e.CPrefix+"_")
		if !strings.Contains(h, "extern const "+pl.Container(v)+" ") {
			name = strings.TrimPrefix(pl.Acquire(v), e.CPrefix+"_")
		}
		if m := regexp.MustCompile(`\b` + e.CPrefix + "_d_" + name + `_L([0-9a-f]{16})\b`).FindStringSubmatch(h); m != nil {
			out[v.Name] = m[1]
		}
	}
	return out
}

// onEnum applies edit to p's first enum a value names with at least least members, a @codes one when codes, and names it.
func onEnum(p *ir.Package, codes bool, least int, edit func(*ir.Enum)) func(*ir.TypeRef) bool {
	for _, ty := range p.Types {
		if e, ok := ty.(*ir.Enum); ok && len(e.Members) >= least && (!codes || e.Codes != nil) && valueNames(p, e) {
			edit(e)
			return named(e.QName())
		}
	}
	return nil
}

// onVariant applies edit to p's first variant a value names of two cases or more, and names it.
func onVariant(p *ir.Package, edit func(*ir.Variant)) func(*ir.TypeRef) bool {
	for _, ty := range p.Types {
		if v, ok := ty.(*ir.Variant); ok && len(v.Cases) > 1 && valueNames(p, v) {
			edit(v)
			return named(v.QName())
		}
	}
	return nil
}

// reorderEntries swaps the first two entries of p's first table of two or more, naming the table and every ref into it.
func reorderEntries(p *ir.Package) func(*ir.TypeRef) bool {
	for _, v := range p.Values {
		tab, ok := v.V.(*value.Table)
		if !ok || len(tab.Entries) < 2 || len(v.IDs) < 2 {
			continue
		}
		tab.Entries[0], tab.Entries[1] = tab.Entries[1], tab.Entries[0]
		v.IDs[0], v.IDs[1] = v.IDs[1], v.IDs[0]
		if c := v.Type.Coded; c != nil {
			c.Keys[0], c.Keys[1] = c.Keys[1], c.Keys[0]
			c.Codes[0], c.Codes[1] = c.Codes[1], c.Codes[0]
			c.Retired[0], c.Retired[1] = c.Retired[1], c.Retired[0]
			c.Index = ir.CodeIndexOf(c.Codes)
		}
		self := &v.Type
		return func(r *ir.TypeRef) bool {
			return r == self || r.Ref != nil && r.Ref.Pkg == p.Name && r.Ref.Value == v.Name
		}
	}
	return nil
}

// valueNames reports a value of p naming type ty.
func valueNames(p *ir.Package, ty ir.Type) bool {
	return slices.ContainsFunc(p.Values, func(v *ir.Value) bool { return reaches(&v.Type, named(ty.QName()), map[ir.Type]bool{}) })
}

func maxCode(e *ir.Enum) int64 {
	var hi int64
	for _, m := range e.Members {
		hi = max(hi, m.Code)
	}
	return hi
}

// named accepts a type ref to the type of qualified name q.
func named(q string) func(*ir.TypeRef) bool {
	return func(r *ir.TypeRef) bool { return r.Named != nil && r.Named.QName() == q }
}

// reaches reports a type ref holds accepts in t, its elements, keys and the bodies of the types it names; a literal
// union holds its values' wire strings (CL-04), naming no type.
func reaches(t *ir.TypeRef, holds func(*ir.TypeRef) bool, seen map[ir.Type]bool) bool {
	if t == nil || t.Kind == types.LitUnion {
		return false
	}
	if holds(t) {
		return true
	}
	if t.Named != nil && !seen[t.Named] {
		seen[t.Named] = true
		if slices.ContainsFunc(bodyRefs(t.Named), func(r *ir.TypeRef) bool { return reaches(r, holds, seen) }) {
			return true
		}
	}
	return reaches(t.Elem, holds, seen) || reaches(t.Key, holds, seen)
}

// bodyRefs are the type refs of a named type's fields, stored results and branches.
func bodyRefs(ty ir.Type) []*ir.TypeRef {
	var out []*ir.TypeRef
	for _, b := range bodies(ty) {
		for _, f := range b.fields {
			out = append(out, &f.Type)
		}
		for _, fn := range b.fns {
			out = append(out, &fn.Result)
		}
	}
	if d, ok := ty.(*ir.Dependent); ok {
		for _, br := range d.Branches {
			out = append(out, &br.Type)
		}
	}
	return out
}

// withAddedMember is a copy of the baked fixtures whose package name's first record gains an optional field, and that record's name.
func withAddedMember(t *testing.T, name string) (string, string) {
	t.Helper()
	var record string
	dir := editedCopy(t, name, func(src string) string {
		m := firstRecord.FindStringSubmatchIndex(src)
		if m == nil {
			t.Fatalf("%s declares no record", name)
		}
		record = src[m[2]:m[3]]
		return src[:m[1]] + "  /// Added.\n  added: Int?\n" + src[m[1]:]
	})
	return dir, record
}

// editedCopy is a copy of the baked fixtures with package name's source rewritten by edit.
func editedCopy(t *testing.T, name string, edit func(string) string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(bakedDir)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name, name+".canon")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(edit(string(src))), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

var firstRecord = regexp.MustCompile(`(?m)^record (\w+) \{\n`)

// CODEGEN.md §8a.11 CT-10, DECISIONS 751 (5): an edit that moves the pool offsets of values read inline, every offset column keeping its width, leaves the inline header byte-identical.
func TestInlineHeaderSurvivesPoolMoves(t *testing.T) {
	dir := editedCopy(t, "basic", func(src string) string { return strings.Replace(src, `"sloe": 19`, `"sloes": 19`, 1) })
	old := genWith(t, freshBaked(t, bakedDir, "basic"), ir.CHeaderInline)
	edited := genWith(t, freshBaked(t, dir, "basic"), ir.CHeaderInline)
	if fileOf(t, old, ".gen.h") != fileOf(t, edited, ".gen.h") {
		t.Error("the inline header changed under an edit that only moves pool offsets")
	}
	// items' slugs are its keys, in the declared prefix since DECISIONS 757, which a value's edit never moves
	for _, arr := range []string{"basic_d_Dict_2_L", "basic_d_Index_0_L"} {
		if arrayText(fileOf(t, old, ".gen.c"), arr) == arrayText(fileOf(t, edited, ".gen.c"), arr) {
			t.Errorf("%s: the edit moved no offset of a value read inline", arr)
		}
	}
}

// arrayText is the definition of the data array whose name starts with prefix in a .gen.c.
func arrayText(src, prefix string) string {
	at := strings.Index(src, "\nconst unsigned char "+prefix)
	if at < 0 {
		return ""
	}
	return src[at : at+strings.Index(src[at:], "};")]
}
