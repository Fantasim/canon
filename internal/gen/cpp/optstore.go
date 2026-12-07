package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The text of a class's opt_t and of one optional's accessor pair (CODEGEN.md §7.2, §7.3; DECISIONS 623).
var (
	//go:embed text/opt_class.txt
	optClassText string
	//go:embed text/opt_member.txt
	optMemberText string
)

// optMember is an optional a class stores in opt_t: its Canon name, storage, getter type, initialiser and alignment, whether it starts present and is read by value.
type optMember struct {
	canon, storage, getter, init string
	align                        int
	present, byValue             bool
	t                            ir.TypeRef
	ctor                         value.Value // a default holding a record or variant, which opt_t's constructor stores (optCtors)
	blank                        string      // the storage built without its own opt_t() defaults, a blankClass's (blankExpr), else ""
}

// optField reports a field opt_t stores: an optional not held through std::unique_ptr, stored, and not a `Never?` (CODEGEN.md §7.2; ir's optionalSlots).
func (g *gen) optField(f *ir.Field) bool {
	return f.Optional && f.Type.Kind != types.Never && f.Input == nil && !g.boxed[f]
}

// optFn reports a stored fn opt_t stores: a precomputed one with an optional result; a lookup's cells keep their storage.
func optFn(fn *ir.ExportFn) bool {
	_, optional := resultType(fn.Result)
	return optional && fn.Kind == ir.FnPrecomputed
}

// optMembers are the optionals class c stores in opt_t, fields then stored results, in declaration order.
func (g *gen) optMembers(c class) []optMember {
	fields, fns := c.shape()
	var out []optMember
	for _, f := range fields {
		if g.optField(f) {
			out = append(out, g.newOptMember(f.Name, f.Type, f.Default))
		}
	}
	for _, fn := range fns {
		if optFn(fn) {
			t, _ := resultType(fn.Result)
			out = append(out, g.newOptMember(fn.Name, t, nil))
		}
	}
	return out
}

// newOptMember is the opt_t member of optional canon of type t: initialised as a member of t is; a default that is not none makes it start present, written by its initialiser, or by opt_t's constructor when it holds a record or a variant (CODEGEN.md §5.4, §7.2).
func (g *gen) newOptMember(canon string, t ir.TypeRef, def value.Value) optMember {
	m := optMember{canon: canon, init: g.memberInit(t, false), align: g.alignOf(t), byValue: g.byValue(t), t: t, present: present(def)}
	g.fromGlobal(func() {
		m.storage, m.getter = g.storage(t), g.getterType(t, true)
		m.blank = g.blankExpr(m.storage, t.Named)
		m.init = g.blankInit(m.storage, t.Named, m.init)
		switch {
		case !m.present:
		case !ir.HoldsRecordValue(def):
			m.init = fmt.Sprintf(initValueFormat, g.defaultLit(t, def))
		case g.hookless(t, def): // starts absent: a data emit has no hook for it and no loaded table to resolve its ref into (CODEGEN.md §5.14)
			m.present = false
		default:
			m.ctor = def
		}
	})
	return m
}

// fromGlobal runs write with this package's names written from the global namespace, so no member, parameter or local of the code around (opt_t's presence, a setter's v, a decoder's v and out) hides a type named the same (DECISIONS 543).
func (g *gen) fromGlobal(write func()) {
	prev := g.qualify
	g.qualify = true
	defer func() { g.qualify = prev }()
	write()
}

// globalStorage is g.storage of t written from the global namespace, as optional when optional is.
func (g *gen) globalStorage(t ir.TypeRef, optional bool) string {
	var out string
	g.fromGlobal(func() { out = g.memberType(t, optional) })
	return out
}

// optClass writes, at the head of a class's private members, its opt_t holding ms: each optional's get_ and set_, then its members ordered by alignment, presence last among one-byte ones; it returns the member opt (CODEGEN.md §7.2).
func (g *gen) optClass(sc *scope, ms []optMember) member {
	opt := newScope(ir.CppOptClass)
	var accessors, members strings.Builder
	stored := make([]member, 0, len(ms)+1)
	for i, m := range ms {
		name := g.pl.Member(m.canon)
		get, set := ir.CppGetPrefix+m.canon, ir.CppSetPrefix+m.canon
		for _, n := range []string{get, set, name} {
			g.fail(opt.add(n, m.canon))
		}
		has, none := m.getParts(name)
		val, cleared := m.setParts()
		mask := fmt.Sprintf(bitMaskFormat, 1<<(i%bitsPerByte))
		fmt.Fprintf(&accessors, optMemberText, m.getter, get, ir.CppPresenceMember, i/bitsPerByte, mask, has, none, set, m.storage, name, val, cleared)
		stored = append(stored, member{fmt.Sprintf(memberFormat, m.storage, name, m.init), m.align})
	}
	g.fail(opt.add(ir.CppPresenceMember, ir.CppOptClass))
	stored = append(stored, member{fmt.Sprintf(presenceFormat, ir.CppPresenceMember, presenceBytes(len(ms)), presenceInit(ms)), 1})
	for _, m := range storageOrder(stored) {
		members.WriteString(m.decl + newline)
	}
	g.fail(sc.add(ir.CppOptClass, ir.CppOptClass))
	g.fail(sc.add(ir.CppOptMember, ir.CppOptClass))
	ctor := ""
	if ctorDefaults(ms) {
		ctor = fmt.Sprintf(declFormatLine, ir.CppOptClass+callSuffix) + newline + fmt.Sprintf(noDefaultsOptFormat, ir.CppOptClass, g.noDefaultsTag()) + newline
	}
	g.h.textf(1, optClassText, ir.CppOptClass, indented(accessors.String(), 1), indented(members.String(), 1), indented(ctor, 1))
	return member{fmt.Sprintf(memberFormat, ir.CppOptClass, ir.CppOptMember, ""), optAlign(ms)}
}

// getParts are what get_ returns of member name, present and absent: a std::optional copy and std::nullopt for a value read by value, else its address and nullptr (CODEGEN.md §7.2, §7.3).
func (m optMember) getParts(name string) (has, none string) {
	if m.byValue {
		return fmt.Sprintf(helperFormat, fmt.Sprintf(optionalFormat, m.storage), name), cppNullopt
	}
	return addressOf + name, cppNullptr
}

// setParts are what set_ stores, present and absent: *v and T{} for a value read by value, else the moved *v and T(), a blankClass built without its opt_t() defaults.
func (m optMember) setParts() (val, cleared string) {
	switch {
	case m.byValue:
		return optValue, fmt.Sprintf(valueInitFormat, m.storage)
	case m.blank != "":
		return optMoved, m.blank
	}
	return optMoved, fmt.Sprintf(ctorInitFormat, m.storage)
}

// presenceBytes is ⌈n/8⌉, the bytes of n presence bits.
func presenceBytes(n int) int { return (n + bitsPerByte - 1) / bitsPerByte }

// presenceInit is presence's initialiser: the bits of the optionals an initialiser makes start present, up to the last byte holding one; opt_t's constructor sets the others' through their setters (CODEGEN.md §7.2).
func presenceInit(ms []optMember) string {
	bytes := make([]int, presenceBytes(len(ms)))
	last := -1
	for i, m := range ms {
		if m.present && m.ctor == nil {
			bytes[i/bitsPerByte] |= 1 << (i % bitsPerByte)
			last = i / bitsPerByte
		}
	}
	texts := make([]string, last+1)
	for i := range texts {
		texts[i] = fmt.Sprintf(bitMaskFormat, bytes[i])
	}
	return strings.Join(texts, listSep)
}

// optSet is the only writer of an optional in opt_t: <target>.opt.set_<f>(<value>), value a std::optional<T> expression, std::nullopt for none (CODEGEN.md §7.2); target "" is the class itself.
func (g *gen) optSet(target, field, value string) string {
	return optPath(target) + ir.CppSetPrefix + field + fmt.Sprintf(parenFormat, value)
}

// optGet reads an optional in opt_t as the class getter returns it: <target>.opt.get_<f>().
func optGet(target, field string) string {
	return optPath(target) + ir.CppGetPrefix + field + callSuffix
}

// optPath is target's opt member followed by the member access.
func optPath(target string) string {
	if target == "" {
		return ir.CppOptMember + memberAccess
	}
	return target + memberAccess + ir.CppOptMember + memberAccess
}

// optStmt is optSet as a statement.
func (g *gen) optStmt(target, field, value string) string {
	return fmt.Sprintf(declFormatLine, g.optSet(target, field, value))
}

// optSlot is how Build stores an optional of a class: the object, the optional's Canon name, and whether it starts present.
type optSlot struct {
	target, canon string
	present       bool
	named         any // the class the optional holds, which a block builds without its opt_t() defaults (blankInit)
}

// optOf is the optSlot of field f of the class lhs names, nil for a field opt_t does not store.
func (g *gen) optOf(lhs string, f *ir.Field) *optSlot {
	if !g.optField(f) {
		return nil
	}
	m := g.newOptMember(f.Name, f.Type, f.Default)
	return &optSlot{target: lhs, canon: f.Name, present: m.present, named: f.Type.Named}
}

// fillOpt stores v through s's setter (CODEGEN.md §7.2): none as std::nullopt when the optional starts present and nothing else when it does not, a literal as the argument, any other value built in a block's local, then moved.
func (g *gen) fillOpt(a at, s optSlot, t ir.TypeRef, v value.Value) {
	switch {
	case absent(v) && s.present:
		a.line(lineFormat, g.optStmt(s.target, s.canon, cppNullopt))
	case absent(v):
	case g.literalType(t):
		a.line(lineFormat, g.optStmt(s.target, s.canon, g.literalOf(t, v)))
	default:
		g.optBlock(a, s, g.globalStorage(t, false), func(in at, local string) { g.fillValue(in, local, t, false, v) })
	}
}

// optBlock writes, in a block, a local of storage filled by fill, then moves it into s's setter.
func (g *gen) optBlock(a at, s optSlot, storage string, fill func(in at, local string)) {
	local := rowVar(a.depth + 1)
	a.line(openBrace)
	a.in().line(localFormat, storage, local, g.blankInit(storage, s.named, ""))
	fill(a.in(), local)
	a.in().line(lineFormat, g.optStmt(s.target, s.canon, fmt.Sprintf(moveFormat, local)))
	a.line(closeBrace)
}

// optRead is where a decoder writing through recv reads optional canon, of type t: when recv is an object (`out.`) and opt_t stores it, a std::optional local named as its member, declared at depth, and the statement storing it once read; else recv's member, a reader's local included, and "" (CODEGEN.md §7.2).
func (g *gen) optRead(depth int, recv, canon string, t ir.TypeRef, stores bool) (dst, store string) {
	m := g.pl.Member(canon)
	target, object := strings.CutSuffix(recv, memberAccess)
	if !object || !stores {
		return recv + m, ""
	}
	g.c.linef(depth, localFormat, g.globalStorage(t, true), m, "")
	return m, g.optStmt(target, canon, fmt.Sprintf(moveFormat, m))
}

// storeRead writes optRead's store, if any.
func (g *gen) storeRead(depth int, store string) {
	if store != "" {
		g.c.lineAt(depth, store)
	}
}

// walkRead is what Resolve walks of member m of x, a field or stored fn canon of type t: the member, or, from opt_t, the getter's pointer made writable, since Resolve sets refs inside the value it reaches, or its copy for a value read by value, which holds none (CODEGEN.md §5.8, §7.2); the const_cast is defined, as resolve_rows.txt's: Resolve takes x as T&, an object its loader built non-const and publishes as const once resolved, so the member reached is no const object (C++17 [dcl.type.cv]/4), and Resolve writes only refs inside a present value, never the value or its presence bit, an absent one reading nullptr, which walkValue's `if` skips.
func (g *gen) walkRead(canon, m string, t ir.TypeRef, stores bool) string {
	read := memberRead(xPrefix, canon, m, stores)
	if !stores || g.byValue(t) {
		return read
	}
	return fmt.Sprintf(constPtrCastFormat, g.globalStorage(t, false), read)
}

// memberRead is what code reading member m of field or stored fn canon of the object prefix names writes: the member, or its opt_t getter.
func memberRead(prefix, canon, m string, stores bool) string {
	if !stores {
		return prefix + m
	}
	return optGet(strings.TrimSuffix(prefix, memberAccess), canon)
}
