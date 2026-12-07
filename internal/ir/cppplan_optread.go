package ir

import (
	"slices"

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

// declareDataContainer declares a data container's Open and order_, and a coded table's rowOf_, its index from an id's position to its row (CODEGEN.md §5.9; ADR-0028 §6.4): fixed names.
func (pl *CppNamePlan) declareDataContainer(sc *nameScope, v *Value, origin string) {
	if pl.e.Mode != ModeData {
		return
	}
	for _, n := range cppDataContainer {
		pl.declare(sc, n, origin, v)
	}
	if v.Type.Coded != nil {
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
	origin, name := pl.classOrigin(c), build()
	pl.renamed(sc, name, func() {
		pl.declareInner(sc, name, origin, c)
	})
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

// ReadStateName is detail::<T>ReadState of class.
func (pl *CppNamePlan) ReadStateName(class any) string { return pl.className(class) + CppReadState }

// MinRowName is detail::k<T>MinRow of class.
func (pl *CppNamePlan) MinRowName(class any) string {
	return cppConstPrefix + pl.className(class) + CppMinRow
}

// AllocPerByteName is detail::k<V>AllocPerByte of value v.
func (pl *CppNamePlan) AllocPerByteName(v *Value) string {
	return cppConstPrefix + UpperCamel(v.Name) + CppAllocPerByte
}

// declareDataAccess declares, in a data emit, the access struct's Open<V> of each value and Read<T> of each class (CODEGEN.md §7.6).
func (pl *CppNamePlan) declareDataAccess(sc *nameScope) {
	if pl.e.Mode != ModeData {
		return
	}
	for _, v := range pl.values {
		pl.declareDerived(sc, pl.OpenName(v), v)
	}
	for _, c := range pl.classes() {
		pl.declareBuilt(sc, c, func() string { return pl.ReadName(c) })
	}
}

// declareDataDetail declares, in a data emit, detail's <T>ReadState and k<T>MinRow of each class and k<V>AllocPerByte of each value (CODEGEN.md §7.6).
func (pl *CppNamePlan) declareDataDetail(sc *nameScope) {
	if pl.e.Mode != ModeData {
		return
	}
	for _, c := range pl.classes() {
		pl.declareBuilt(sc, c, func() string { return pl.ReadStateName(c) })
		pl.declareBuilt(sc, c, func() string { return pl.MinRowName(c) })
	}
	for _, v := range pl.values {
		name := pl.AllocPerByteName(v)
		pl.noteDeclared(sc, name, foreignNote{derived: true}, func() { pl.declareInner(sc, name, pl.valueOrigin(v), v) })
	}
}

// readFamilies are the numbered parts Read<T><N> of each class's reader in a data emit, judged by their pattern whatever the class's width (CODEGEN.md §7.9).
func (pl *CppNamePlan) readFamilies() []nameFamily {
	if pl.e.Mode != ModeData {
		return nil
	}
	var out []nameFamily
	for _, c := range pl.classes() {
		if pl.refused(c) || pl.refusedVariant(c) {
			continue
		}
		out = append(out, nameFamily{prefix: pl.ReadName(c), origin: pl.classOrigin(c), item: c, note: foreignNote{renamed: true}})
	}
	return out
}
