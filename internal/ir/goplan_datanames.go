package ir

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
)

// GoSnapshot are the names of a data-mode package's snapshot and store (CODEGEN.md §3.3, §5.11): <P>Snapshot, Load<P>Snapshot, <P>Store and its variable Store.
type GoSnapshot struct {
	Type, Load, Store, Var string
}

// SchemaName is the schema constant of an emitted value, UpperCamel(v) + Schema (CODEGEN.md §3.3, T2).
func (pl *GoNamePlan) SchemaName(v *Value) string { return pl.ContainerName(v) + goSchemaSuffix }

// LoaderName is data mode's Load<V>, or the value's whole @go(name:) override (CODEGEN.md §3.3, §3.5).
func (pl *GoNamePlan) LoaderName(v *Value) string {
	if v.Go.Name != "" {
		return v.Go.Name
	}
	return goLoadPrefix + pl.ContainerName(v)
}

// DecodeFunc is a decoded class's decode<T> (CODEGEN.md §6.1); class is an own *Record, *Variant, *Case or *Dependent.
func (pl *GoNamePlan) DecodeFunc(class any) string { return goDecodePrefix + pl.goNameOf[class] }

// OpenName is data mode's public Open<V>, the reader of a value's bytes (CODEGEN.md §5.9, §6.1; ADR-0028 D2): built on the Canon name, which @go(name:) does not change.
func (pl *GoNamePlan) OpenName(v *Value) string { return goOpenPrefix + pl.ContainerName(v) }

// OpenFunc is the private opener of a value's bytes, open<V> (ADR-0028 D2): Open<V>, Load<V> and the snapshot call it.
func (pl *GoNamePlan) OpenFunc(v *Value) string {
	return goLowerFirst(goOpenPrefix) + pl.ContainerName(v)
}

// ExpectVar is the head a value's data reader expects, binExpect<V>, held once so that no open allocates it (ADR-0028 §7; BINARY.md §7).
func (pl *GoNamePlan) ExpectVar(v *Value) string { return goExpectPrefix + pl.ContainerName(v) }

// AllocName is the exported bound of what reading a value allocates per byte of file, <V>AllocPerByte (CODEGEN.md §3.3, BINARY.md §7).
func (pl *GoNamePlan) AllocName(v *Value) string { return pl.ContainerName(v) + goAllocSuffix }

// BinFunc is a read class's binary reader bin<T>, T a case's case type (CODEGEN.md §6.1); class is an own *Record, *Variant or *Case.
func (pl *GoNamePlan) BinFunc(class any) string { return goBinPrefix + pl.goNameOf[class] }

// MinRowName is the constant binMinRow<T>, the fewest bytes a row of the container's record T encodes in (ADR-0028 D5); a record of another package takes the foreign-class form binMinRow_<gopkg>_<T>, as bin_<gopkg>_<T> does.
func (pl *GoNamePlan) MinRowName(rec *Record) string {
	if rec.Pkg != pl.p.Name {
		if name := pl.foreignReader(goMinRowPrefix, rec); name != "" {
			return name
		}
	}
	return goMinRowPrefix + pl.TypeName(rec)
}

// Snapshot are the snapshot's names, P the UpperCamel of the package's last segment (CODEGEN.md §3.3).
func (pl *GoNamePlan) Snapshot() GoSnapshot {
	segs := strings.Split(pl.p.Name, qnameSep)
	upper := goUpperCamel(segs[len(segs)-1])
	return GoSnapshot{Type: upper + goSnapshotSuffix, Load: goLoadPrefix + upper + goSnapshotSuffix, Store: upper + goStoreSuffix, Var: goStoreSuffix}
}

// DataLocal is a fixed local of data mode's loaders, escaped once when an imported Canon package is named so (CODEGEN.md §3.4, decision 182); the plan reports the escaped name that is an import too.
func (pl *GoNamePlan) DataLocal(name string) string {
	local, _ := pl.local(name)
	return local
}

// declareSchemas declares each emitted value's schema constant (CODEGEN.md §3.3, T2).
func (pl *GoNamePlan) declareSchemas(top *nameScope) {
	for _, v := range pl.emitted {
		pl.declareOwn(top, pl.SchemaName(v), pl.valueOrigin(v), v)
	}
}

// declareDataContainers declares data mode's table and keyed-list classes: rows, the key order (a coded table's Get and rowOf instead), a snapshot's held file, a table's FindBy indexes as members, the methods (CODEGEN.md §5.3, §5.9; log-2026-09-24 "gen/go data mode"; ADR-0028 D8, D9).
func (pl *GoNamePlan) declareDataContainers(top *nameScope) {
	for _, v := range pl.emitted {
		rec := tableRecord(v)
		if !IsContainer(v) || v.Type.Kind == types.Table && rec == nil {
			continue
		}
		name := pl.ContainerName(v)
		pl.declareOwn(top, name, pl.valueOrigin(v), v)
		sc := pl.scope(name)
		for _, m := range goContainerMembers {
			pl.declare(sc, m, pl.valueOrigin(v), v)
		}
		if pl.HoldsFile(v) {
			pl.declare(sc, GoFileStore, pl.valueOrigin(v), v)
		}
		if v.Type.Kind == types.Table && v.Type.Coded != nil {
			pl.declare(sc, GoGet, pl.valueOrigin(v), v)
			pl.declare(sc, GoRowOfStore, pl.valueOrigin(v), v)
		} else {
			pl.declare(sc, GoOrderStore, pl.valueOrigin(v), v)
		}
		if rec == nil {
			continue
		}
		pl.declareFinders(sc, sc, v, rec)
	}
}

// declareLoaders declares Load<V> of each emitted value that is not @reload (CODEGEN.md §5.9).
func (pl *GoNamePlan) declareLoaders(top *nameScope) {
	for _, v := range pl.emitted {
		if GoRootClass(v) != nil && !v.Reload {
			pl.declare(top, pl.LoaderName(v), pl.valueOrigin(v), v)
		}
	}
}

// declareSnapshot declares the snapshot (a member and a getter per @reload value), its loader, the store (current, Current, Reload) and its variable (CODEGEN.md §5.11, T4–T6, T9).
func (pl *GoNamePlan) declareSnapshot(top *nameScope) {
	var reload []*Value
	for _, v := range pl.emitted {
		if v.Reload && GoRootClass(v) != nil {
			reload = append(reload, v)
		}
	}
	if len(reload) == 0 {
		return
	}
	names := pl.Snapshot()
	pl.declare(top, names.Type, pl.p.Name, nil)
	snap := pl.scope(names.Type)
	for _, v := range reload {
		pl.declare(snap, pl.ContainerName(v), pl.valueOrigin(v), v)
	}
	for _, v := range reload {
		pl.declare(snap, pl.ValueStore(v), pl.valueOrigin(v), v)
	}
	pl.declare(top, names.Load, pl.p.Name, nil)
	pl.declare(top, names.Store, pl.p.Name, nil)
	store := pl.scope(names.Store)
	for _, n := range goStoreMembers {
		pl.declare(store, n, names.Store, nil)
	}
	pl.declare(top, names.Var, pl.p.Name, nil)
}

// declareDecoders declares types mode's public decoders, the shared JSON helpers, jsonRowID with a table, then decode<T> of each decoded class in declaration order (CODEGEN.md §5.13, §6.1; log-2026-09-24 "Loader parity"); a data emit reads binary files and declares none of them, nor a branch table (ADR-0028 §7, D10, D15).
func (pl *GoNamePlan) declareDecoders(top *nameScope) {
	if len(pl.data.decoded) == 0 && len(pl.TextDecoders()) == 0 {
		return
	}
	pl.declarePublicDecoders(top)
	for _, h := range goJSONHelpers {
		pl.declare(top, h, pl.p.Name, nil)
	}
	if pl.emitsTable() {
		pl.declare(top, goJSONRowID, pl.p.Name, nil)
	}
	if pl.HasNestedTables() {
		pl.declare(top, goJSONTable, pl.p.Name, nil)
	}
	if pl.HasMaps() {
		pl.declare(top, goJSONMap, pl.p.Name, nil)
		pl.declare(top, goJSONKeyPath, pl.p.Name, nil)
	}
	for _, class := range pl.classes() {
		if pl.Decoded(class) {
			pl.declare(top, pl.DecodeFunc(class), pl.originOf[class], class)
		}
	}
	pl.declareDependentDecoders(top)
	pl.declareBranchTables(top)
}

// PublicDecoder is a record's or variant's types-mode decoder, Decode<T> (CODEGEN.md §5.13).
func (pl *GoNamePlan) PublicDecoder(t Type) string { return goPublicDecode + pl.TypeName(t) }

// declarePublicDecoders declares, in types mode, Decode<T> of each record and variant in declaration order, Decode<Fn>File of each decoded @text fn (DECISIONS 340), then the helper they call, and jsonDuration when a decoder reads a source-wire Duration (CODEGEN.md §5.13).
func (pl *GoNamePlan) declarePublicDecoders(top *nameScope) {
	if pl.e.Mode != ModeTypes {
		return
	}
	for _, t := range pl.p.Types {
		switch t.(type) {
		case *Record, *Variant:
			pl.declareFrom(top, t.QName(), t, derivation{t, func() string { return pl.PublicDecoder(t) }})
		}
	}
	pl.declareTextDecoders(top)
	pl.declare(top, goJSONDocument, pl.p.Name, nil)
	if pl.ReadsDurations() {
		pl.declare(top, goJSONDuration, pl.p.Name, nil)
	}
}

// classes are the package's records, and each variant followed by its cases with fields, in declaration order.
func (pl *GoNamePlan) classes() []any { return packageClasses(pl.p) }

func (pl *GoNamePlan) emitsTable() bool {
	for _, v := range pl.emitted {
		if v.Type.Kind == types.Table {
			return true
		}
	}
	return false
}

// classBody is a record's or case's fields and export fns.
func classBody(class any) ([]*Field, []*ExportFn) {
	switch x := class.(type) {
	case *Record:
		return x.Fields, x.Methods
	case *Case:
		return x.Fields, x.Methods
	}
	return nil, nil
}

// declareDataLocals declares the fixed locals of types mode's decoders or data mode's binary readers, each escaped once (CODEGEN.md §3.4, decision 182): an escaped name that is an import too is E8005.
func (pl *GoNamePlan) declareDataLocals() {
	sc := pl.scope("locals")
	names := goDataLocals
	if pl.e.Mode == ModeData {
		names = goBinLocals
	}
	for _, n := range names {
		pl.declareFixedLocal(sc, n)
	}
}

// declareFixedLocal declares a fixed local of generated code, escaped once when an imported Canon package is named so (CODEGEN.md §3.4, decision 182): an escaped name that is an import too is E8005.
func (pl *GoNamePlan) declareFixedLocal(sc *nameScope, name string) {
	local, ok := pl.local(name)
	if !ok {
		pl.problems = append(pl.problems, GoNameProblem{Kind: GoCollision, Scope: sc.what, Name: local, First: pl.imports[local], Origin: pl.p.Name})
	}
	pl.declare(sc, local, pl.p.Name, nil)
}

// declareBinNames declares, in data mode, what the binary readers add (ADR-0028 §7): <V>AllocPerByte per value, open<V> and binExpect<V>, Open<V> of each value that is not @reload, bin<T> per read class, binMinRow<T> per container row class, then the foreign readers and members (CODEGEN.md §6.1).
func (pl *GoNamePlan) declareBinNames(top *nameScope) {
	if pl.e.Mode != ModeData {
		return
	}
	for _, v := range pl.emitted {
		origin := pl.valueOrigin(v)
		pl.declareOwn(top, pl.AllocName(v), origin, v)
		if GoRootClass(v) == nil {
			continue
		}
		pl.declareOwn(top, pl.OpenFunc(v), origin, v)
		pl.declareOwn(top, pl.ExpectVar(v), origin, v)
		if !v.Reload {
			pl.declareOwn(top, pl.OpenName(v), origin, v)
		}
	}
	for _, class := range pl.binRead() {
		pl.declare(top, pl.BinFunc(class), pl.originOf[class], class)
	}
	pl.declareMinRows(top)
	pl.declareBinForeign(top)
}

// declareMinRows declares binMinRow<T> of the record of each emitted table and keyed list, once per record.
func (pl *GoNamePlan) declareMinRows(top *nameScope) {
	seen := map[*Record]bool{}
	for _, v := range pl.emitted {
		rec, _ := GoRootClass(v).(*Record)
		if rec == nil || !IsContainer(v) || seen[rec] {
			continue
		}
		seen[rec] = true
		pl.declare(top, pl.MinRowName(rec), pl.valueOrigin(v), v)
	}
}

// binRead are the package's classes the binary reader reads with a function of their own, in declaration order: every class an emitted value holds by value, a @json(pairs:) one included (ADR-0028 D-GOBINREAD; the JSON loader's decoded set leaves pairs records out). A dependent value has none: it is read where it stands, since its refusals name that site (BINARY.md §6.5).
func (pl *GoNamePlan) binRead() []any {
	if pl.data == nil {
		return nil
	}
	return slices.DeleteFunc(pl.classes(), func(class any) bool { return len(pl.data.holders[class]) == 0 })
}

// BinRead reports a class the binary reader reads: it gets bin<T> (binRead).
func (pl *GoNamePlan) BinRead(class any) bool { return slices.Contains(pl.binRead(), class) }
