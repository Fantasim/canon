package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// data reports a data emit, whose values gen/cpp reads from their binary data files: it writes no JSON decoder (CODEGEN.md §2.2, §5.9).
func (pl *CppNamePlan) data() bool { return pl.e.Mode == ModeData }

// binHelper is an unnamed-namespace function template or function the data readers call, each once, with the readers that call it (gen/cpp's binHelpers).
type binHelper struct {
	calls func(*CppNamePlan) bool
	names []string
}

// declareBinHelpers declares, in detail, the helpers of the data readers the .gen.cpp writes in an unnamed namespace, local to it (CODEGEN.md §7.6, §7.9).
func (pl *CppNamePlan) declareBinHelpers(detail *nameScope) {
	for _, h := range cppBinHelpers {
		if !pl.data() || !h.calls(pl) {
			continue
		}
		for _, n := range h.names {
			pl.localInner(detail, n, pl.p.Name, nil, meetsLocal)
		}
	}
}

// declareBinHeads declares, in the access struct, the head slots a data reader looks a ref's key up in, and the guard that clears them (CODEGEN.md §5.9).
func (pl *CppNamePlan) declareBinHeads(access *nameScope) {
	if !pl.looksUpHeads() {
		return
	}
	for _, n := range cppHeadMembers {
		pl.declare(access, n, pl.p.Name, nil)
	}
}

// binClasses are the records and cases a data emit reads, each once, this package's, then other packages' (readClasses, where a case follows its variant's cases): none in another mode.
func (pl *CppNamePlan) binClasses() []any {
	if !pl.data() {
		return nil
	}
	var out []any
	for _, c := range append(pl.classes(), readClasses(pl.foreign)...) {
		if !variantClass(c) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// readsBin reports a data emit that reads a class.
func (pl *CppNamePlan) readsBin() bool { return len(pl.binClasses()) > 0 }

// readsBinType reports a value a data reader reads of a type that is accepts: a field's (an input is not read), a stored fn's result, or one it holds, a dependent value's arms included, a ref's key left out.
func (pl *CppNamePlan) readsBinType(is func(TypeRef) bool) bool {
	return slices.ContainsFunc(pl.binClasses(), func(c any) bool {
		fields, fns := classBody(c)
		return slices.ContainsFunc(fields, func(f *Field) bool { return f.Input == nil && holdsBin(f.Type, is, nil) }) ||
			slices.ContainsFunc(fns, func(fn *ExportFn) bool { return fn.Kind != FnTranslated && holdsBin(fn.Result, is, nil) })
	})
}

// holdsBin reports t, or a value it holds as a file writes it, of a type that is accepts; in are the dependent types t stands in, each walked once.
func holdsBin(t TypeRef, is func(TypeRef) bool, in []*Dependent) bool {
	if is(t) {
		return true
	}
	if d, ok := t.Named.(*Dependent); ok && t.Kind == types.TypeApp && !slices.Contains(in, d) {
		in = append(slices.Clone(in), d)
		return slices.ContainsFunc(d.Branches, func(b *Branch) bool { return holdsBin(b.Type, is, in) })
	}
	return t.Elem != nil && holdsBin(*t.Elem, is, in) || t.Kind != types.Ref && t.Key != nil && holdsBin(*t.Key, is, in)
}

// looksUpHeads reports a data reader looking a ref's key up in a head it holds: a ref into a table or keyed list the emit reads (BINARY.md §6.3).
func (pl *CppNamePlan) looksUpHeads() bool {
	return pl.readsBinType(pl.headRef)
}

// headRef reports a ref into a table or keyed list the emit reads.
func (pl *CppNamePlan) headRef(t TypeRef) bool {
	return t.Kind == types.Ref && t.Ref != nil && t.Ref.Pkg == pl.p.Name &&
		slices.ContainsFunc(pl.values, func(v *Value) bool { return v.Name == t.Ref.Value && IsContainer(v) })
}

// keepsWires reports a data reader judging the repeats of keys on their wire texts: a map or a keyed list inside a value keyed by a ref into a list the emit reads, its chain ending in another package's closed id, whose member a file's key may lack (BINARY.md §6.3).
func (pl *CppNamePlan) keepsWires() bool {
	return pl.readsBinType(func(t TypeRef) bool {
		key := t.Key
		if t.Kind == types.List && t.KeyedBy != nil && t.Elem != nil {
			key = keyFieldType(t)
		} else if !isMapKind(t.Kind) {
			return false
		}
		return key != nil && pl.headRef(*key) && RefLeaf(*key).Coded == nil && pl.IDTable(RefLeaf(*key)) != nil
	})
}

// keyFieldType is the type of keyed list t's key field, nil when its element has none.
func keyFieldType(t TypeRef) *TypeRef {
	rec, ok := t.Elem.Named.(*Record)
	if !ok {
		return nil
	}
	i := slices.IndexFunc(rec.Fields, func(f *Field) bool { return f.Name == t.KeyedBy.Name })
	if i < 0 {
		return nil
	}
	return &rec.Fields[i].Type
}

// judgesRepeats reports a data reader judging repeated keys: a keyed list, a map or a nested table inside a value (BINARY.md §6.3).
func (pl *CppNamePlan) judgesRepeats() bool { return pl.readsBinType(keyedBin) }

// keyedBin reports a collection whose keys a file writes inside a value.
func keyedBin(t TypeRef) bool {
	return t.Kind == types.List && t.KeyedBy != nil || t.Kind == types.Map || t.Kind == types.DepMap || t.Kind == types.Table
}

// looksUpDefines reports a data reader looking a define's value up: a ref into a load.defines table that is a field's own, a list field's elements or a dependent arm (CODEGEN.md §5.8, §5.6).
func (pl *CppNamePlan) looksUpDefines() bool {
	return slices.ContainsFunc(pl.binClasses(), func(c any) bool {
		fields, _ := classBody(c)
		return slices.ContainsFunc(fields, func(f *Field) bool { return f.Input == nil && DefineTarget(f.Type) != nil })
	}) || pl.readsDependent(func(d *Dependent) bool {
		return slices.ContainsFunc(d.Branches, func(b *Branch) bool { return DefineTarget(b.Type) != nil })
	})
}

// readsDependent reports a data reader reading a value of a dependent type that is accepts.
func (pl *CppNamePlan) readsDependent(is func(*Dependent) bool) bool {
	return pl.readsBinType(func(t TypeRef) bool {
		d, ok := t.Named.(*Dependent)
		return ok && t.Kind == types.TypeApp && is(d)
	})
}

// readsBinBits reports a data reader reading a Bool or optional element as a bit set (BINARY.md §4.4, §4.7).
func (pl *CppNamePlan) readsBinBits() bool {
	return pl.readsBinType(func(t TypeRef) bool {
		return (t.Kind == types.List || isMapKind(t.Kind)) && t.Elem != nil && (t.Elem.Kind == types.Bool || t.Elem.Kind == types.Optional)
	})
}

// isMapKind reports a map or a dependent map, whose values a file writes as list elements.
func isMapKind(k types.Kind) bool { return k == types.Map || k == types.DepMap }

// readsBinMask reports a data reader reading an `enc=bits` list (BINARY.md §4.2).
func (pl *CppNamePlan) readsBinMask() bool {
	return slices.ContainsFunc(pl.binClasses(), func(c any) bool {
		fields, _ := classBody(c)
		return slices.ContainsFunc(fields, func(f *Field) bool { return f.Input == nil && f.Enc == types.EncBits })
	})
}

// readsBinCells reports a data reader reading a lookup's cells; readsBinDomains one whose domain is a table's ids, which the file writes (BINARY.md §4.12).
func (pl *CppNamePlan) readsBinCells() bool {
	return pl.readsLookup(func(*ExportFn) bool { return true })
}

func (pl *CppNamePlan) readsBinDomains() bool {
	return pl.readsLookup(func(fn *ExportFn) bool {
		return slices.ContainsFunc(fn.Params, func(p *Param) bool { return p.Type.Kind == types.Ref })
	})
}

// readsLookup reports a data reader reading the cells of a lookup that is accepts.
func (pl *CppNamePlan) readsLookup(is func(*ExportFn) bool) bool {
	return slices.ContainsFunc(pl.binClasses(), func(c any) bool {
		_, fns := classBody(c)
		return slices.ContainsFunc(fns, func(fn *ExportFn) bool { return fn.Kind == FnLookup && is(fn) })
	})
}

// readsBinKind is the construct of a data reader reading a value of one of kinds.
func readsBinKind(kinds ...types.Kind) func(*CppNamePlan) bool {
	return func(pl *CppNamePlan) bool {
		return pl.readsBinType(func(t TypeRef) bool { return slices.Contains(kinds, t.Kind) })
	}
}

// readsBinVariant reports a data reader of a variant, this package's or another's.
func (pl *CppNamePlan) readsBinVariant() bool {
	return pl.data() && (slices.ContainsFunc(pl.p.Types, func(t Type) bool { return variantClass(t) }) || slices.ContainsFunc(pl.foreign.Read, variantClass))
}

// readsBinID reports a data reader reading a ref's key as a closed id: its wire text, then its member (BINARY.md §6.3); readsBinCode one reading a coded id's code.
func (pl *CppNamePlan) readsBinID() bool {
	return pl.readsBinType(func(t TypeRef) bool { return pl.IDTable(RefLeaf(t)) != nil && RefLeaf(t).Coded == nil })
}

func (pl *CppNamePlan) readsBinCode() bool {
	return pl.readsBinType(func(t TypeRef) bool { return t.Kind == types.Ref && RefLeaf(t).Coded != nil })
}

// loadsFiles reports a data emit that writes a value's Load: one of a value that is not @reload (CODEGEN.md §5.9).
func (pl *CppNamePlan) loadsFiles() bool {
	return pl.data() && slices.ContainsFunc(pl.values, func(v *Value) bool { return !v.Reload })
}

// RowRecords are the records the rows of the emit's containers hold, each once, in value order.
func (pl *CppNamePlan) RowRecords() []*Record {
	var out []*Record
	for _, v := range pl.values {
		if rec := containerRecord(v); rec != nil && IsContainer(v) && !slices.Contains(out, rec) {
			out = append(out, rec)
		}
	}
	return out
}
