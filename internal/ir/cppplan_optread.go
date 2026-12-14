package ir

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
)

// optSlot is an optional a class stores in opt_t: its Canon name, its origin and the item it was declared for.
type optSlot struct {
	canon, origin string
	item          any
}

// optionalSlots are the optionals class c stores in opt_t, in declaration order, fields then stored results (CODEGEN.md §7.2; ADR-0028 §6.4): an optional held through std::unique_ptr, a lookup's cells, a `Never?` field and an input keep today's storage.
func (pl *CppNamePlan) optionalSlots(c any, origin string) []optSlot {
	fields, fns := classBody(c)
	var out []optSlot
	for _, f := range fields {
		if f.Optional && f.Type.Kind != types.Never && f.Input == nil && !pl.boxed[f] {
			out = append(out, optSlot{f.Name, origin + qnameSep + f.Name, f})
		}
	}
	for _, fn := range fns {
		if _, optional := goUnwrap(fn.Result); optional && fn.Kind == FnPrecomputed {
			out = append(out, optSlot{fn.Name, origin + qnameSep + fn.Name, fn})
		}
	}
	return out
}

// declareOptional declares, for a class that stores an optional, opt and opt_t among its members, then opt_t's presence and each optional's storage <f>_, get_<f> and set_<f>, built on the Canon name of the field or stored fn (E8005 foreignDerived; CODEGEN.md §7.2, §7.9): the class itself holds no <f>_ of such an optional (slotNames).
func (pl *CppNamePlan) declareOptional(sc *nameScope, c any, origin string) {
	slots := pl.optionalSlots(c, origin)
	if len(slots) == 0 {
		return
	}
	for _, n := range cppOptMembers {
		pl.declare(sc, n, origin, c)
	}
	opt := pl.scope(pl.className(c) + cppScope + CppOptClass)
	pl.declare(opt, CppPresenceMember, origin, c)
	for _, s := range slots {
		pl.declareOwn(opt, pl.Member(s.canon), s.origin, s.item)
		pl.declareOwn(opt, CppGetPrefix+s.canon, s.origin, s.item)
		pl.declareOwn(opt, CppSetPrefix+s.canon, s.origin, s.item)
	}
}

// NoDefaultsName is detail::<P>NoDefaults of package pkg, P the UpperCamel of its last segment: the tag of the private constructor every writer builds a class with, which skips opt_t()'s defaults (CODEGEN.md §5.14, §7.2); per package, as <P>Make is, so two packages of one namespace never define it twice.
func (pl *CppNamePlan) NoDefaultsName(pkg string) string { return cppPkgUpper(pkg) + cppNoDefaults }

// declareNoDefaults declares detail::<P>NoDefaults and its New when a class of the package has an optional whose default holds a record or a variant, which opt_t() stores (CODEGEN.md §7.2).
func (pl *CppNamePlan) declareNoDefaults(detail *nameScope) {
	for _, c := range ownClasses(pl.p) {
		for _, s := range pl.optionalSlots(c, "") {
			if f, ok := s.item.(*Field); ok && HoldsRecordValue(f.Default) {
				name := pl.NoDefaultsName(pl.p.Name)
				pl.localInner(detail, name, pl.p.Name, nil, meetsNever)
				pl.declare(pl.scope(name), CppNoDefaultsNew, pl.p.Name, nil)
				return
			}
		}
	}
}

// ownClasses are the package's records and variant cases, in declaration order.
func ownClasses(p *Package) []any {
	var out []any
	for _, t := range p.Types {
		switch x := t.(type) {
		case *Record:
			out = append(out, x)
		case *Variant:
			for _, c := range x.Cases {
				out = append(out, c)
			}
		}
	}
	return out
}

// storesOptional reports item, a field or stored fn of class c, as an optional c's opt_t stores (optionalSlots).
func (pl *CppNamePlan) storesOptional(c, item any) bool {
	return slices.ContainsFunc(pl.optionalSlots(c, ""), func(s optSlot) bool { return s.item == item })
}

// declareDataContainer declares a data container's order_, its Open unless @reload, and a coded table's Get and rowOf_, its index from an id's position to its row (CODEGEN.md §5.9; ADR-0028 §6.4): fixed names.
func (pl *CppNamePlan) declareDataContainer(sc *nameScope, v *Value, origin string) {
	if pl.e.Mode != ModeData {
		return
	}
	pl.declare(sc, CppOrderMember, origin, v)
	if !v.Reload { // the snapshot's loader opens a @reload value
		pl.declare(sc, CppOpen, origin, v)
	}
	if v.Type.Coded != nil {
		pl.declare(sc, GoGet, origin, v)
		pl.declare(sc, CppRowOfMember, origin, v)
	}
}

// OpenName is the access struct's Open<V>, and the free one of a value of another package's record (CODEGEN.md §7.6, §5.9).
func (pl *CppNamePlan) OpenName(v *Value) string { return CppOpen + UpperCamel(v.Name) }

// ReadName is the access struct's Read<T> of a class this package reads, built on the class's C++ name (ADR-0028 §6.6).
func (pl *CppNamePlan) ReadName(class any) string { return cppReadPrefix + pl.className(class) }

// declareBuilt declares in sc the name build makes on class c's C++ name, a renamed one (E8005 foreignDefine), none for a class whose own name is E8011 (DECISIONS 213: that finding is the class's); it hides a namespace name of the same spelling inside its struct or namespace, so that is a collision (declareInner).
func (pl *CppNamePlan) declareBuilt(sc *nameScope, c any, build func() string) {
	if pl.refused(c) || pl.refusedVariant(c) {
		return
	}
	origin, name := pl.binOrigin(c), build()
	pl.renamed(sc, name, func() {
		pl.declareInner(sc, name, origin, c)
	})
}

// binOrigin is a class a data emit reads, as messages name it, this package's or another's.
func (pl *CppNamePlan) binOrigin(c any) string {
	if pl.foreignClass(c) {
		return pl.foreign.classOrigin(c)
	}
	return pl.classOrigin(c)
}

// refusedVariant reports a case class whose name is built on a variant that is refused.
func (pl *CppNamePlan) refusedVariant(c any) bool {
	cs, ok := c.(*Case)
	if !ok {
		return false
	}
	from := pl.classFrom(cs)
	return from != nil && pl.refused(from)
}

// binClassName is T in the names a data emit builds on class: its C++ name, behind its package's segments as its reader's for another package's (ReaderName without Read_), so that two classes named alike never give one name.
func (pl *CppNamePlan) binClassName(class any) string {
	if pl.foreignClass(class) {
		return strings.TrimPrefix(pl.ReaderName(class), cppReadPrefix+underscore)
	}
	return pl.className(class)
}

// foreignClass reports a class of another package the emit reads, or one of its cases.
func (pl *CppNamePlan) foreignClass(class any) bool {
	if c, ok := class.(*Case); ok {
		v := pl.foreign.VariantOf(c)
		return v != nil && v.Pkg != pl.p.Name
	}
	t, ok := class.(Type)
	return ok && PkgOf(t) != pl.p.Name
}

// ReadStateName is detail::<T>ReadState of class.
func (pl *CppNamePlan) ReadStateName(class any) string { return pl.binClassName(class) + CppReadState }

// MinRowName is detail::k<T>MinRow of class.
func (pl *CppNamePlan) MinRowName(class any) string {
	return cppConstPrefix + pl.binClassName(class) + CppMinRow
}

// AllocPerByteName is detail::k<V>AllocPerByte of value v.
func (pl *CppNamePlan) AllocPerByteName(v *Value) string {
	return cppConstPrefix + UpperCamel(v.Name) + CppAllocPerByte
}

// declareDataAccess declares, in a data emit, the access struct's Open<V> of each value and Read<T> of each class it reads (CODEGEN.md §7.2, §7.6).
func (pl *CppNamePlan) declareDataAccess(sc *nameScope) {
	if pl.e.Mode != ModeData {
		return
	}
	for _, v := range pl.values {
		pl.declareDerived(sc, pl.OpenName(v), v)
	}
	for _, c := range pl.readOwn() {
		pl.declareBuilt(sc, c, func() string { return pl.ReadName(c) })
	}
}

// declareDataDetail declares, in a data emit, detail's <T>ReadState of each record and case read, with its members, whatever its reader keeps in one (its width decides whether it is cut), k<T>MinRow of each row's record, k<V>AllocPerByte of each value and the helpers the readers call (CODEGEN.md §7.6).
func (pl *CppNamePlan) declareDataDetail(sc *nameScope) {
	if !pl.data() {
		return
	}
	for _, c := range pl.binClasses() {
		if fields, fns := classBody(c); len(fields)+len(fns) == 0 || pl.refused(c) || pl.refusedVariant(c) {
			continue
		}
		pl.declareBuilt(sc, c, func() string { return pl.ReadStateName(c) })
		state := pl.scope(pl.ReadStateName(c))
		for _, n := range cppReadState {
			pl.declare(state, n, pl.binOrigin(c), nil)
		}
	}
	for _, rec := range pl.RowRecords() {
		pl.declareBuilt(sc, rec, func() string { return pl.MinRowName(rec) })
	}
	pl.declareBinHelpers(sc)
	for _, v := range pl.values {
		name := pl.AllocPerByteName(v)
		pl.noteDeclared(sc, name, foreignNote{derived: true}, func() { pl.declareInner(sc, name, pl.valueOrigin(v), v) })
	}
}

// readFamilies are the numbered parts Read<T><N> of the reader of each class a data emit reads, judged by their pattern whatever the class's width (CODEGEN.md §7.2, §7.9).
func (pl *CppNamePlan) readFamilies() []nameFamily {
	if pl.e.Mode != ModeData {
		return nil
	}
	var out []nameFamily
	for _, c := range pl.readOwn() {
		if pl.refused(c) || pl.refusedVariant(c) {
			continue
		}
		out = append(out, nameFamily{prefix: pl.ReadName(c), origin: pl.classOrigin(c), item: c, note: foreignNote{renamed: true}})
	}
	return out
}
