package tsgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// declare binds a local of the innermost scope and returns its TypeScript name: the name itself, or `$<N>name` when an input, an enclosing local or a module-level name already holds it. A block-scoped name is in its temporal dead zone from the top of its block, so a declaration that shadowed would hide the outer name from the statements before it and from its own initializer; Canon's scoping reads the outer one there (a `$` and a digit start no Canon name and no pure function's, DECISIONS 520 (D-CTLMATCH)).
func (t *tr) declare(name string) string {
	emitted := t.g.bind(name)
	if t.holds(emitted) {
		t.temps++
		emitted = fmt.Sprintf(tempFormat, t.temps, emitted)
	}
	last := len(t.scopes) - 1
	t.scopes[last] = append(t.scopes[last], binding{canon: name, emitted: emitted})
	return emitted
}

// declareLet is declare for a let, which keeps its value's bound, taken where the value is written (CONFORMANCE.md §4, Bit functions rule 4).
func (t *tr) declareLet(name string, value ir.PExpr) string {
	b := t.exprBound(value)
	emitted := t.declare(name)
	sc := t.scopes[len(t.scopes)-1]
	sc[len(sc)-1].bound = b
	return emitted
}

// holdNumbers marks the local declared last as holding numbers where the fn holds bigints, when number is set.
func (t *tr) holdNumbers(number bool) {
	sc := t.scopes[len(t.scopes)-1]
	sc[len(sc)-1].number = number
}

// holds reports a TypeScript name an input, a local of an enclosing scope or the module already takes.
func (t *tr) holds(emitted string) bool {
	for _, in := range t.inputs {
		if in.name == emitted {
			return true
		}
	}
	for _, sc := range t.scopes {
		if slices.ContainsFunc(sc, func(b binding) bool { return b.emitted == emitted }) {
			return true
		}
	}
	return t.g.moduleTaken(emitted)
}

// moduleTaken reports a module-level name a local would hide from the body: one the module has declared so far (every helper included) or imports, a global the bodies write (Math, String, Number, BigInt), or one declared later that a body reads: a package fn, an enum's private index (the name plan reserves it; it is written on first use). Another package's enum index is recognised by its form, `<alias>_<E>Index`, a superset of the plan's reservation, since which foreign enums a later body orders is not known yet.
func (g *gen) moduleTaken(name string) bool {
	if _, declared := g.names[name]; declared || g.aliases[name] || name == mathObject || name == stringFn || name == numberFn || name == bigintFn {
		return true
	}
	if slices.ContainsFunc(g.p.Fns, func(fn *ir.ExportFn) bool { return fnName(fn) == name }) {
		return true
	}
	if slices.ContainsFunc(g.p.Types, func(ty ir.Type) bool { return isEnum(ty) && typeName(ty)+indexSuffix == name }) {
		return true
	}
	return g.foreignIndexForm(name)
}

// isEnum reports an enum type.
func isEnum(t ir.Type) bool {
	_, ok := t.(*ir.Enum)
	return ok
}

// foreignIndexForm reports a name of the form `<alias>_<E>Index`, alias a package the file may import (ir.TSForeignEnumIndexName).
func (g *gen) foreignIndexForm(name string) bool {
	if !strings.HasSuffix(name, indexSuffix) {
		return false
	}
	for i := range len(name) {
		if name[i] == underscore[0] && g.aliases[name[:i]] {
			return true
		}
	}
	return false
}

// localName is the TypeScript name of the local name reads: the innermost binding's.
func (t *tr) localName(name string) string {
	if b, ok := t.lookup(name); ok {
		return b.emitted
	}
	return t.g.bind(name)
}

// lookup is the innermost binding of the local name; false when no enclosing scope binds it.
func (t *tr) lookup(name string) (binding, bool) {
	for _, sc := range slices.Backward(t.scopes) {
		for _, b := range slices.Backward(sc) {
			if b.canon == name {
				return b, true
			}
		}
	}
	return binding{}, false
}
