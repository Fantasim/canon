package ir

import (
	"slices"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/types"
)

// data reports a data emit, whose values gen/c reads from their binary data files (CODEGEN.md §2.2, §8a.12).
func (pl *CNamePlan) data() bool { return pl.e.Mode == ModeData }

// writes reports a value whose names the emit writes: one it selects, any in baked mode, a table, keyed list or record in data mode, another being E8015's alone (CODEGEN.md §2.2, DECISIONS 213); a types emit writes none.
func (pl *CNamePlan) writes(v *Value) bool {
	holds := pl.e.Mode == ModeBaked || pl.data() && dataContainer(v.Type)
	return holds && (pl.e.Values == nil || slices.Contains(pl.e.Values, v.Name))
}

// Snapshot is a data emit's snapshot of its @reload values, pfx_Snapshot, whose own words are Open and ScratchSize (Helper; CODEGEN.md §5.11, DECISIONS 772).
func (pl *CNamePlan) Snapshot() string { return pl.name(cruntime.CSnapshot) }

// SnapshotBytes is the struct of the files a snapshot opens, pfx_SnapshotBytes (§5.11).
func (pl *CNamePlan) SnapshotBytes() string { return pl.name(cruntime.CSnapshotBytes) }

// SnapshotGetter is @reload value v's container in a snapshot, pfx_Snapshot_<V>, V as its container's (§5.11).
func (pl *CNamePlan) SnapshotGetter(v *Value) string {
	return pl.Helper(pl.Snapshot(), UpperCamel(v.Name))
}

// SnapshotMember is the member of pfx_SnapshotBytes holding v's file, its Canon name escaped as CN-06 escapes a view member; SnapshotLen the one holding its length, <v>_len (§5.11).
func (pl *CNamePlan) SnapshotMember(v *Value) string { return CParamName(v.Name) }

// SnapshotLen is SnapshotMember's length member.
func (pl *CNamePlan) SnapshotLen(v *Value) string {
	return pl.SnapshotMember(v) + cruntime.CMemberLen
}

// SnapshotValues are the @reload values a data emit writes, in declaration order: its snapshot's, which no open of their own reads (CODEGEN.md §5.11, §8a.12 CBR-14); none in another mode.
func (pl *CNamePlan) SnapshotValues() []*Value {
	if !pl.data() {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(pl.values), func(v *Value) bool { return !v.Reload })
}

// declareSnapshot declares a data emit's snapshot, its bytes struct, its open and, where one of its values takes a scratch, its scratch size (§5.11): the package's own names, held before any item's so that a clash is at the item's, and built on no name @c(name:) changes; then the bytes struct's members in their scope.
func (pl *CNamePlan) declareSnapshot() {
	held := pl.SnapshotValues()
	if len(held) == 0 {
		return
	}
	names := []string{pl.Snapshot(), pl.SnapshotBytes(), pl.Helper(pl.Snapshot(), cruntime.COpen)}
	if slices.ContainsFunc(held, pl.TakesScratch) {
		names = append(names, pl.Helper(pl.Snapshot(), cruntime.CScratchSize))
	}
	for _, name := range names {
		pl.put(pl.p.Name, nil, nil, foreignNote{derived: true}, func() string { return name })
	}
	sc := pl.scope(pl.SnapshotBytes())
	for _, v := range held {
		for _, name := range []string{pl.SnapshotMember(v), pl.SnapshotLen(v)} {
			pl.bytesMember(sc, name, v)
		}
	}
}

// bytesMember judges a member of pfx_SnapshotBytes for value v: one of the _X or __ shape is E8011 cReserved, as a view's (DECISIONS 742); two equal ones are E8005 derived, no @c(name:) renaming them (§5.11).
func (pl *CNamePlan) bytesMember(sc *nameScope, name string, v *Value) {
	origin := pl.p.Name + qnameSep + v.Name
	if cMemberShape.MatchString(name) {
		pl.problems = append(pl.problems, GoNameProblem{Kind: GoNotIdentifier, Scope: sc.what, Name: name, Origin: origin, Item: v, Reserved: true})
		return
	}
	pl.noteDeclared(sc, name, foreignNote{derived: true}, func() { pl.hold(sc, name, origin, v) })
}

// open declares how a data emit's program gets the value's container (CODEGEN.md §8a.12 CBR-01, CBR-08): its open, with its scratch size where it takes a scratch, or, an @reload value opening with its snapshot alone (CBR-14), its getter there.
func (w *cValueWalk) open() {
	if w.v.Reload {
		w.own(w.pl.SnapshotGetter(w.v))
		return
	}
	w.own(w.pl.Accessor(w.r.root, cruntime.COpen))
	if w.pl.TakesScratch(w.v) {
		w.own(w.pl.Accessor(w.r.root, cruntime.CScratchSize))
	}
}

// baked declares a name only a baked emit writes: a field getter, a row type or a Read below the root position, a row handle of an element (CODEGEN.md §8a.6 CS-23, DECISIONS 770).
func (w *cValueWalk) baked(name, origin string, item any) {
	if !w.pl.data() {
		w.put(name, origin, item)
	}
}

// TakesScratch reports a value whose data reader takes a scratch of its caller, and so has a ScratchSize (CODEGEN.md §8a.12 CBR-08, DECISIONS 771): one whose rows reach a recursive class, whose levels it holds, or a collection whose repeated keys are found by sorting their positions in it (sortsKeys); the value's own key column is judged without memory (CBR-15).
func (pl *CNamePlan) TakesScratch(v *Value) bool {
	c := rowClass(&v.Type)
	return c != nil && pl.classScratch(c, map[any]bool{})
}

// classScratch is TakesScratch for the instances of class c, whatever package declares it, each class once.
func (pl *CNamePlan) classScratch(c any, seen map[any]bool) bool {
	if seen[c] {
		return false
	}
	seen[c] = true
	fields, fns := classBody(c)
	return pl.cycles.Recursive(c) ||
		slices.ContainsFunc(fields, func(f *Field) bool { return viewHolds(f) && holdsSorted(f.Type) }) ||
		slices.ContainsFunc(fns, func(fn *ExportFn) bool { return fn.Kind != FnTranslated && holdsSorted(fn.Result) }) ||
		slices.ContainsFunc(ClassDeps(c), func(d any) bool { return pl.classScratch(d, seen) })
}

// holdsSorted reports a type holding, itself or at any depth short of a class, a collection sortsKeys accepts.
func holdsSorted(t TypeRef) bool {
	sorted := false
	walkTypeRef(t, func(x TypeRef) { sorted = sorted || sortsKeys(x) })
	return sorted
}

// sortsKeys reports a collection inside a row whose repeated keys a data reader sorts in the scratch (CBR-08): a table field, whose keys are Strings, or a map or keyed list by its key's type; a keyed list whose key field the IR lacks is taken as one.
func sortsKeys(t TypeRef) bool {
	switch {
	case t.Kind == types.Table:
		return true
	case isMapKind(t.Kind):
		return t.Key == nil || sortedKey(*t.Key)
	case t.Kind != types.List || t.KeyedBy == nil || t.Elem == nil:
		return false
	}
	rec, _ := t.Elem.Named.(*Record)
	if rec == nil {
		return true
	}
	i := slices.IndexFunc(rec.Fields, func(f *Field) bool { return f.Name == t.KeyedBy.Name })
	return i < 0 || sortedKey(rec.Fields[i].Type)
}

// sortedKey reports a key type whose repeats are sorted: every one but a Bool and an enum of at most cStackKeyMembers members, whose set is a bitset on the stack (CBR-08); a ref's is its chain's leaf's, a coded table's code or a table's String key among them (BINARY.md §4.9).
func sortedKey(t TypeRef) bool {
	if t.Kind == types.Ref {
		leaf := RefLeaf(t)
		if leaf.Coded != nil || leaf.Key == nil {
			return true
		}
		t = *leaf.Key
	}
	if e, ok := t.Named.(*Enum); ok && t.Kind == types.Enum {
		return len(e.Members) > cStackKeyMembers
	}
	return t.Kind != types.Bool
}
