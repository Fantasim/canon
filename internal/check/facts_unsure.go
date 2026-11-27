package check

import (
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// unsureState is the checker's record of unsure facts (DECISIONS 516, 555).
type unsureState struct {
	unsure     map[syntax.Node]types.Type // reads an unsure fact narrowed, with their T?
	someCase   map[syntax.Node]anyCase    // reads of a path of some case of a variant
	someFields map[syntax.Node]bool       // field reads of some case: stable path segments
	conds      int                        // the tags given to unsure facts so far
}

// newUnsureState is the record before any condition is checked.
func newUnsureState() unsureState {
	return unsureState{
		unsure:     map[syntax.Node]types.Type{},
		someCase:   map[syntax.Node]anyCase{},
		someFields: map[syntax.Node]bool{},
	}
}

// pattern is the paths an operand in error could read as (DECISIONS 516): one part unknown.
type pattern struct {
	root   int    // the fixed root's id; anyRoot when the root is in error
	prefix string // the key of the fixed part; "" when the root is in error
	tail   string // the segments after the part in error, joined by dots
	below  int    // a root in error reads as a root declared before: an id below it
	kills  []int  // roots assigned since (a root in error only)
}

// hidden reports an operand in error: what it would have proved is unknown (TYPES.md §1).
func (c *checker) hidden(e syntax.Expr) bool {
	t := c.info.Types[e]
	return t != nil && c.inError(t)
}

// unsureRead reports a read no presence finding stands on: an unsure fact narrowed it (DECISIONS 516).
func (c *checker) unsureRead(e syntax.Expr) bool {
	return c.unsure[inner(e)] != nil
}

// inferredInit is the env after local o: a declared type is never unsure (DECISIONS 516).
func (c *checker) inferredInit(env *env, o *object, typ syntax.Type, value syntax.Expr) *env {
	if typ != nil {
		return env
	}
	return c.unsureInit(env, o, value)
}

// unsureInit is the env after local o, which keeps the T? of the unsure read value initialising it,
// under an unsure fact that o is present (DECISIONS 516), and of some case of V as value is (555).
func (c *checker) unsureInit(env *env, o *object, value syntax.Expr) *env {
	some := c.someCase[inner(value)]
	if !c.unsureRead(value) && some.v == nil {
		return env
	}
	c.conds++
	return env.withFacts(facts{strconv.Itoa(o.id): {root: o.id, some: some, unsure: true, cond: c.conds, side: true}})
}

// anyCase is a path of some case of variant v (DECISIONS 555): a case some reading may prove it is,
// among set, or among all of v's cases when set is nil; v is nil when the path holds no such fact.
type anyCase struct {
	v   *types.VariantType
	set []*types.CaseType
}

// join is the cases a or b allows (a ∪ of facts): every case when either allows every case.
func (a anyCase) join(b anyCase) anyCase {
	switch {
	case a.v == nil:
		return b
	case b.v == nil || a.v != b.v:
		return a
	case a.set == nil || b.set == nil:
		return anyCase{v: a.v}
	}
	return a.filter(func(ct *types.CaseType) bool { return a.allows(ct) || b.allows(ct) })
}

// meet is the cases a and b both allow (a ∩ of facts); none when they share none.
func (a anyCase) meet(b anyCase) anyCase {
	switch {
	case a.v == nil || b.v == nil || a.v != b.v:
		return anyCase{}
	case a.set == nil:
		return b
	case b.set == nil:
		return a
	}
	return a.filter(func(ct *types.CaseType) bool { return a.allows(ct) && b.allows(ct) })
}

// filter is the cases of a's variant keep holds for, in declaration order; none when none does.
func (a anyCase) filter(keep func(*types.CaseType) bool) anyCase {
	var set []*types.CaseType
	for _, ct := range a.v.Cases {
		if keep(ct) {
			set = append(set, ct)
		}
	}
	if len(set) == 0 {
		return anyCase{}
	}
	return anyCase{v: a.v, set: set}
}

// allows reports a case of a's variant a allows.
func (a anyCase) allows(ct *types.CaseType) bool {
	return a.v != nil && ct.Variant == a.v && (a.set == nil || slices.Contains(a.set, ct))
}

// cases are the cases a allows.
func (a anyCase) cases() []*types.CaseType {
	if a.set != nil {
		return a.set
	}
	return a.v.Cases
}

// someOf is the variant a path of type t may be of some case of: t, an optional unwrapped, when it is
// a variant; nil otherwise, so `is` on a non-variant gives no such fact (DECISIONS 555).
func someOf(t types.Type) *types.VariantType {
	if t == nil {
		return nil
	}
	v, _ := optElem(t).Base().(*types.VariantType)
	return v
}

// someCases are the cases the read x of the variant recv may be of under some reading (DECISIONS
// 555); nil when x is of no some case of it.
func (c *checker) someCases(x syntax.Expr, recv types.Type) []*types.CaseType {
	v, ok := recv.Base().(*types.VariantType)
	if !ok || x == nil || c.someCase[inner(x)].v != v {
		return nil
	}
	return c.someCase[inner(x)].cases()
}

// someCaseField is field s of x, of some case of the variant recv: typed as every case declaring it
// agrees, else the error type; false when no case declares it (DECISIONS 555).
func (c *checker) someCaseField(env *env, s *syntax.SelectorExpr, recv types.Type) (types.Type, bool) {
	delete(c.someFields, s)
	var typ types.Type
	var objs []*object
	for _, ct := range c.someCases(s.X, recv) {
		c.completeCaseType(ct)
		sel, ft := c.fieldMember(ct.Fields, s.Name.Name)
		switch {
		case sel == nil:
			continue
		case typ == nil:
			typ = ft
		case !types.Identical(typ, ft):
			typ = types.ErrorType
		}
		o, _ := sel.Obj.(*object)
		objs = append(objs, o)
	}
	if typ == nil {
		return nil, false
	}
	c.someFields[s] = true
	c.someCaseUse(env, s, objs)
	return typ, true
}

// someCaseUse reports what every reading of the field read reports (DECISIONS 516, 555): E3313 when
// each declaring case marks it input, else W3301 when each deprecates it.
func (c *checker) someCaseUse(env *env, s *syntax.SelectorExpr, objs []*object) {
	switch {
	case everyField(objs, inputField):
		c.memberUse(env, s, objs[0])
	case everyField(objs, deprecatedField):
		c.deprecatedUse(env, s.Name, objs[0])
	}
}

// everyField reports fields each of which holds.
func everyField(objs []*object, holds func(*object) bool) bool {
	for _, o := range objs {
		if o == nil || o.kind != ObjField || !holds(o) {
			return false
		}
	}
	return len(objs) > 0
}

func inputField(o *object) bool { return o.field.Input != nil }

func deprecatedField(o *object) bool { return o.field.Deprecated != nil }

// someCaseMethod calls method s of x, of some case of the variant recv: as the one case declaring
// it, else the error type with its arguments alone; false when no case declares it (DECISIONS 555).
func (c *checker) someCaseMethod(env *env, x *syntax.CallExpr, s *syntax.SelectorExpr, recv types.Type) (types.Type, bool) {
	cases := c.someCases(s.X, recv)
	if len(cases) == 0 {
		return nil, false
	}
	c.completeVariant(cases[0].Variant)
	var found []*object
	for _, ct := range cases {
		if cb := c.caseBodies[ct]; cb != nil && cb.methods[s.Name.Name] != nil {
			found = append(found, cb.methods[s.Name.Name])
		}
	}
	switch len(found) {
	case 0:
		return nil, false
	case 1:
		return c.callUser(env, x, found[0]), true
	}
	c.argsAlone(env, x)
	return types.ErrorType, true
}

// someCaseFits reports the read e, of some case of a variant, where a case type it allows is expected
// (an optional unwrapped): no E3002 (DECISIONS 555).
func (c *checker) someCaseFits(e syntax.Expr, want types.Type) bool {
	ct, ok := optElem(want).Base().(*types.CaseType)
	return ok && c.someCase[inner(e)].allows(ct)
}

// patternFacts are the unsure facts of a path in error: the paths it could read as (DECISIONS 516).
func (c *checker) patternFacts(env *env, p syntax.Expr) facts {
	var segs []string
	for e := inner(p); ; {
		switch x := e.(type) {
		case *syntax.IdentExpr:
			if key, root, ok := c.pathKey(env, x); ok { // a root of a type in error: its own path only
				return facts{strings.Join(append([]string{key}, segs...), dot): {root: root, unsure: true}}
			}
			pat := &pattern{root: anyRoot, tail: joinSegs(segs), below: c.nextID + 1}
			return facts{pat.key(): {root: anyRoot, unsure: true, pat: pat}}
		case *syntax.SelectorExpr:
			if x.X == nil {
				return nil
			}
			if !c.hidden(x.X) {
				return c.segmentFacts(env, x.X, segs)
			}
			segs, e = append([]string{x.Name.Name}, segs...), inner(x.X)
		default:
			return nil
		}
	}
}

// segmentFacts are those of a path whose segment after the stable prefix x is in error.
func (c *checker) segmentFacts(env *env, x syntax.Expr, segs []string) facts {
	key, root, ok := c.pathKey(env, x)
	if !ok {
		return nil
	}
	pat := &pattern{root: root, prefix: key, tail: joinSegs(segs)}
	return facts{pat.key(): {root: root, unsure: true, pat: pat}}
}

// joinSegs joins path segments with dots.
func joinSegs(segs []string) string {
	return strings.Join(segs, dot)
}

// key is the pattern's key in a fact set; tagged facts add their condition and side.
func (p *pattern) key() string {
	return patternMark + strconv.Itoa(p.root) + p.prefix + patternTail + p.tail
}

// matches reports that the path key, of root id root, is one the pattern could read as.
func (p *pattern) matches(key string, root int) bool {
	if p.root == anyRoot {
		_, rest, _ := strings.Cut(key, dot)
		return root < p.below && !slices.Contains(p.kills, root) && rest == p.tail
	}
	rest, ok := strings.CutPrefix(key, p.prefix+dot)
	if !ok {
		return false
	}
	_, rest, _ = strings.Cut(rest, dot)
	return rest == p.tail
}

// killed is the pattern once root is assigned.
func (p *pattern) killed(root int) *pattern {
	q := *p
	q.kills = append(slices.Clone(p.kills), root)
	return &q
}

// tagged gives a's unsure facts the condition and side they came from (DECISIONS 516).
func (a facts) tagged(cond int, side bool) facts {
	if len(a) == 0 {
		return a
	}
	out := make(facts, len(a))
	for k, v := range a { //canon:unordered builds a map
		if v.unsure {
			v.cond, v.side = cond, side
			if v.pat != nil {
				k = v.pat.key() + strconv.Itoa(cond) + strconv.FormatBool(side)
			}
		}
		out[k] = v
	}
	return out
}

// unsured is a with every path unsure: present on one side of a test whose other operand is in error.
func (a facts) unsured() facts {
	out := make(facts, len(a))
	for k, v := range a { //canon:unordered builds a map
		v.unsure, v.kase = true, nil
		out[k] = v
	}
	return out
}

// lookup is the fact of a path: its own, else the first pattern that covers it.
func (a facts) lookup(key string, root int) (fact, bool) {
	if f, ok := a[key]; ok {
		return f, true
	}
	return a.cover(key, root, fact{})
}

// cover is the pattern fact of a covering the path, none that both sides with avoid's condition
// would add; the earliest condition first, so the choice does not depend on map order.
func (a facts) cover(key string, root int, avoid fact) (fact, bool) {
	var best fact
	found := false
	for _, f := range a { //canon:unordered keeps the least by condition and side
		if f.pat == nil || !f.pat.matches(key, root) || f.opposes(avoid) {
			continue
		}
		if !found || f.cond < best.cond || f.cond == best.cond && !f.side {
			best, found = f, true
		}
	}
	return best, found
}

// opposes reports two unsure facts from the two sides of one condition: they never hold together.
func (v fact) opposes(w fact) bool {
	return v.unsure && w.unsure && v.cond != 0 && v.cond == w.cond && v.side != w.side
}
