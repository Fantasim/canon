package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// goData is data mode's layout (CODEGEN.md §5.8, §5.9, §5.11): per class (a *Record, *Variant or *Case of the package), the emitted values holding it by value and whether a loader decodes it whole; a ref's slot resolves only inside its holder's own value or the snapshot.
type goData struct {
	pl      *GoNamePlan
	holders map[any][]*Value
	decoded map[any]bool
}

// indexClasses maps each own field and export method to its record or case, and each record, variant, case with fields and dependent type to its Go type.
func (pl *GoNamePlan) indexClasses() {
	pl.classOf, pl.goNameOf, pl.originOf = map[any]any{}, map[any]string{}, map[any]string{}
	own := func(class any, origin, goName string, fields []*Field, fns []*ExportFn) {
		pl.goNameOf[class], pl.originOf[class] = goName, origin
		for _, f := range fields {
			pl.classOf[f] = class
		}
		for _, fn := range fns {
			pl.classOf[fn] = class
		}
	}
	for _, t := range pl.p.Types {
		switch x := t.(type) {
		case *Record:
			own(x, x.QName(), pl.TypeName(x), x.Fields, x.Methods)
		case *Variant:
			pl.goNameOf[x], pl.originOf[x] = pl.TypeName(x), x.QName()
			for _, c := range x.Cases {
				own(c, x.QName()+qnameSep+c.Name, pl.CaseName(x, c), c.Fields, c.Methods)
			}
		case *Dependent:
			pl.goNameOf[x], pl.originOf[x] = pl.TypeName(x), x.QName()
		}
	}
}

// newGoData finds, from each emitted value's rows or record, the classes it holds and the classes its loader decodes (a pairs record is read slot by slot, not decoded whole).
func newGoData(pl *GoNamePlan) *goData {
	d := &goData{pl: pl, holders: map[any][]*Value{}, decoded: map[any]bool{}}
	for _, v := range pl.emitted {
		if key := GoRootClass(v); key != nil {
			d.hold(key, v, map[any]bool{})
			d.decode(key)
		}
	}
	return d
}

// newGoTypesData decodes every record, variant and case of the package and the dependent types they hold, for its public decoders (CODEGEN.md §5.13); no value holds a class, so no ref resolves.
func newGoTypesData(pl *GoNamePlan) *goData {
	d := &goData{pl: pl, holders: map[any][]*Value{}, decoded: map[any]bool{}}
	for _, class := range packageClasses(pl.p) {
		d.decode(class)
	}
	return d
}

// GoRootClass is the record of a value's rows (a table or keyed list) or of the value itself.
func GoRootClass(v *Value) any {
	t := v.Type
	if t.Kind != types.Record && t.Elem != nil {
		t = *t.Elem
	}
	if t.Kind == types.Record && t.Named != nil {
		return t.Named
	}
	return nil
}

func (d *goData) hold(key any, v *Value, seen map[any]bool) {
	if seen[key] {
		return
	}
	seen[key] = true
	d.holders[key] = append(d.holders[key], v)
	for _, to := range goHeldBy(key, true) {
		d.hold(to, v, seen)
	}
}

func (d *goData) decode(key any) {
	if d.decoded[key] {
		return
	}
	d.decoded[key] = true
	for _, dep := range heldDependents(key) {
		d.decoded[dep] = true
	}
	for _, to := range goHeldBy(key, false) {
		d.decode(to)
	}
}

// goHeldBy are the classes a class holds by value: a variant its cases with fields, a record or case those of its fields (pairs fields when pairs is set) and of its stored fns' results.
func goHeldBy(key any, pairs bool) []any {
	if v, ok := key.(*Variant); ok {
		return casesWithFields(v)
	}
	fields, fns := classBody(key)
	var out []any
	for _, f := range fields {
		if pairs || f.Pairs == nil {
			out = goClassesOf(f.Type, out)
		}
	}
	for _, fn := range fns {
		if fn.Kind != FnTranslated {
			out = goClassesOf(fn.Result, out)
		}
	}
	return out
}

// goClassesOf adds the record or variant t is, or its element's, through lists, optionals and map values.
func goClassesOf(t TypeRef, out []any) []any {
	if (t.Kind == types.Record || t.Kind == types.Variant) && t.Named != nil {
		return append(out, t.Named)
	}
	if t.Elem != nil {
		return goClassesOf(*t.Elem, out)
	}
	return out
}

// layout lays a ref slot out as data mode stores it: its key always, its entry when it resolves, ok when optional (CODEGEN.md §5.8); nothing in baked mode (d nil).
func (d *goData) layout(s *GoSlot, class any) {
	if d == nil || s.Ref == nil {
		return
	}
	s.Resolved = d.resolvesTo(s.Ref, class) != nil
	s.Main, s.Key, s.OK = s.Resolved, true, s.Optional
}

// resolvesTo is the value a ref of class resolves into: an emitted container every holder of the class resolves it to, the holder being that container or both being @reload; nil else, the ref then a key only (CODEGEN.md §5.8, §5.11; log-2026-09-24 "ir name plans + support plan").
func (d *goData) resolvesTo(r *RefTarget, class any) *Value {
	if r.Coll != types.CollLet || r.Local || r.Pkg != d.pl.p.Name || d.pl.byValue[r.Value] == nil {
		return nil
	}
	target := d.pl.byValue[r.Value]
	if !IsContainer(target) || !allResolve(d.holders[class], target) {
		return nil
	}
	return target
}

// allResolve reports holders, at least one, each resolving a ref into target: target itself, or @reload as target is (CODEGEN.md §5.8, §5.11).
func allResolve(holders []*Value, target *Value) bool {
	return len(holders) > 0 && !slices.ContainsFunc(holders, func(w *Value) bool { return w != target && (!w.Reload || !target.Reload) })
}

// needsWalk reports a class holding a resolved ref, itself or through a class it holds: a loader then resolves it after reading (CODEGEN.md §5.8).
func (d *goData) needsWalk(key any) bool { return d.reaches(key, goWalkedFns, map[any]bool{}) }

// reaches reports a class holding, itself or through a class it holds, a resolved ref in a field or a result of one of kinds, or a map a loader checks the keys of.
func (d *goData) reaches(key any, kinds []FnKind, seen map[any]bool) bool {
	if seen[key] || d.holders[key] == nil {
		return false
	}
	seen[key] = true
	if d.resolvesOwn(key, kinds) {
		return true
	}
	for _, to := range goHeldBy(key, true) {
		if d.reaches(to, kinds, seen) {
			return true
		}
	}
	return false
}

// resolvesOwn reports a record or case whose own field or method of one of kinds holds a resolved ref, or a map with ref keys the loader checks.
func (d *goData) resolvesOwn(key any, kinds []FnKind) bool {
	if d.checksKeys(key) {
		return true
	}
	fields, fns := classBody(key)
	for _, f := range fields {
		if (!f.Optional || f.Type.Kind != types.Never) && d.pl.Slot(f).Resolved {
			return true
		}
	}
	for _, fn := range fns {
		if slices.Contains(kinds, fn.Kind) && d.pl.MethodSlot(fn).Resolved {
			return true
		}
	}
	return false
}

// Decoded reports a record, variant or case a data-mode loader decodes whole, or a dependent type one of them holds: it gets decode<T> (CODEGEN.md §5.6, §6.1).
func (pl *GoNamePlan) Decoded(class any) bool { return pl.data != nil && pl.data.decoded[class] }

// NeedsWalk reports a decoded class whose refs, or its held classes' refs, a data-mode reader resolves as it reads them (CODEGEN.md §5.8).
func (pl *GoNamePlan) NeedsWalk(class any) bool { return pl.Decoded(class) && pl.Walks(class) }

// Walks is NeedsWalk for any class a data-mode value holds, a pairs-held one included.
func (pl *GoNamePlan) Walks(class any) bool { return pl.data != nil && pl.data.needsWalk(class) }

// TakesRows reports a class whose data reader takes the one container holding it, which is opened alone, for its rows: it, or a class it holds, resolves a ref into them, in a lookup's cell too (CODEGEN.md §5.8).
func (pl *GoNamePlan) TakesRows(class any) bool {
	holders := pl.Holders(class)
	return len(holders) == 1 && opensAlone(holders[0]) && IsContainer(holders[0]) && pl.data.reaches(class, goResolvedFns, map[any]bool{})
}

// Holders are the emitted values holding a class by value, in declaration order (data mode).
func (pl *GoNamePlan) Holders(class any) []*Value {
	if pl.data == nil {
		return nil
	}
	return pl.data.holders[class]
}

// GoRefCheck is how a data reader checks a ref against its target's key column (GoNamePlan.RefCheck).
type GoRefCheck int

// RefCheck is how a data reader of class checks ref r, and r's target (BINARY.md §6.3; CODEGEN.md §5.8, §5.11; DECISIONS 788): a ref into an emitted container of this package, the one it names itself, through no `let` path, is looked up, when the target is @reload, in the snapshot, whatever place it stands in, always when every value holding class is @reload, only while a snapshot is read when one opened alone holds it too (GoRefMaybeSnapshot); else in the file being read when the target holds class, always when it holds it alone, only while its own file is read when several values do (GoRefHolderFile); any other ref is not looked up.
func (pl *GoNamePlan) RefCheck(r *RefTarget, class any) (GoRefCheck, *Value) {
	if pl.data == nil || r == nil || r.Coll != types.CollLet || r.Local || len(r.Path) > 0 || r.Pkg != pl.p.Name {
		return GoRefUnchecked, nil
	}
	target, holders := pl.byValue[r.Value], pl.data.holders[class]
	switch {
	case target == nil || !IsContainer(target):
		return GoRefUnchecked, nil
	case target.Reload && !slices.ContainsFunc(holders, reloads):
		return GoRefUnchecked, nil
	case target.Reload && slices.ContainsFunc(holders, opensAlone):
		return GoRefMaybeSnapshot, target
	case target.Reload:
		return GoRefSnapshot, target
	case !slices.Contains(holders, target):
		return GoRefUnchecked, nil
	case len(holders) == 1:
		return GoRefOwnFile, target
	}
	return GoRefHolderFile, target
}

// reloads reports a value a snapshot holds, opensAlone one that its public Open reads (CODEGEN.md §5.9, §5.11).
func reloads(v *Value) bool { return v.Reload }

func opensAlone(v *Value) bool { return !v.Reload }

// TakesSnapshot reports a class whose data reader takes the snapshot: a @reload value holds it, and a ref it reads, or one a class it holds reads, wherever it stands, is looked up in the snapshot (RefCheck; CODEGEN.md §5.8, §5.11, DECISIONS 788). A class a value opened alone holds too is given none while that value's file is read.
func (pl *GoNamePlan) TakesSnapshot(class any) bool {
	return pl.data != nil && slices.ContainsFunc(pl.data.holders[class], reloads) && pl.reachesCheck(class, map[any]bool{}, GoRefSnapshot, GoRefMaybeSnapshot)
}

// TakesHolder reports a class whose data reader takes the name of the value whose file it reads: several values hold it, and a ref it reads, or one a class it holds reads, is looked up only while its target's file is read (GoRefHolderFile; BINARY.md §6.3).
func (pl *GoNamePlan) TakesHolder(class any) bool {
	return pl.data != nil && len(pl.data.holders[class]) > 1 && pl.reachesCheck(class, map[any]bool{}, GoRefHolderFile)
}

// reachesCheck reports a ref that class, or a class it holds, reads and checks in one of ways: in a field, a stored result or a lookup's cells, at any level of a list or an optional, as a map's key or value, in a union or in an arm.
func (pl *GoNamePlan) reachesCheck(class any, seen map[any]bool, ways ...GoRefCheck) bool {
	if seen[class] {
		return false
	}
	seen[class] = true
	found := false
	for _, t := range classRefs(class) {
		walkReadType(t, map[*Dependent]bool{}, func(t TypeRef) {
			if c, _ := pl.RefCheck(t.Ref, class); t.Kind == types.Ref && slices.Contains(ways, c) {
				found = true
			}
		})
	}
	return found || slices.ContainsFunc(goHeldBy(class, true), func(to any) bool { return pl.reachesCheck(to, seen, ways...) })
}

// walkReadType visits t and the types a reader reads inline with it: its elements, keys and a dependent type's branches, never a record's fields.
func walkReadType(t TypeRef, seen map[*Dependent]bool, visit func(TypeRef)) {
	walkTypeRef(t, func(t TypeRef) {
		visit(t)
		if d, ok := t.Named.(*Dependent); ok && t.Kind == types.TypeApp && !seen[d] {
			seen[d] = true
			for _, b := range d.Branches {
				walkReadType(b.Type, seen, visit)
			}
		}
	})
}

// HoldsFile reports a @reload container whose file the snapshot keeps until every value is read: a value of the snapshot may look a key up in it (TakesSnapshot; ADR-0028 D9).
func (pl *GoNamePlan) HoldsFile(v *Value) bool {
	if pl.data == nil || !v.Reload || !IsContainer(v) {
		return false
	}
	return slices.ContainsFunc(pl.emitted, func(w *Value) bool {
		root := GoRootClass(w)
		return w.Reload && root != nil && pl.TakesSnapshot(root)
	})
}
