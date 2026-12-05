package ir

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
)

// GoPure is a translated fn's Go names (CODEGEN.md §3.3, §5.10; CONFORMANCE.md §2.3, §7): its public method or function, its pure function (the public one at package level, unless PublicApart splits them: a structured parameter, or a sized integer, Duration or optional of either as the result), its conformance test, the local of each read, parameter, `let`, `var` and loop variable by Canon name, the ok local of each read, then of each parameter ("" when not an optional scalar), and of each optional `let` or `var` by Canon name, and the vector struct's field of each read then parameter ("" for a structured parameter, which has no column) with the ok field of each read, then of each parameter.
type GoPure struct {
	Public, Pure, Test string
	Locals             map[string]string
	OKs, ParamOKs      []string
	LocalOKs           map[string]string
	Fields, FieldOKs   []string
	ParamFieldOKs      []string
	Wants, WantOKs     []string // the vector struct's field of each ResultColumns column, and the ok field of an optional scalar field's column ("" else)
	TestLocal          string   // the test's *testing.T
	fn                 *ExportFn
	origin             string
	test               derivation // the test's name, built on the struct's (decision 213)
}

// Pure is a translated fn's names, nil for another fn or one the emit does not write.
func (pl *GoNamePlan) Pure(fn *ExportFn) *GoPure { return pl.pures[fn] }

// declarePure names a translated fn of the struct st (zero at package level): its pure function lowerCamel(st) + the public name and its test, both built on st's name (decision 213), then its locals and vector fields, each escaped once (CODEGEN.md §3.4; log-2026-09-24 "gen/go translated fns"). A package fn PublicApart splits (a structured parameter; a sized integer, Duration or optional of either as the result) has a public function apart from its pure goLowerFirst(public), escaped like a local (CODEGEN.md §5.10, DECISIONS 524 (D-STRUCTPARAM), 644 (D-FNRESULT)).
func (pl *GoNamePlan) declarePure(top *nameScope, origin string, fn *ExportFn, st goStruct) {
	public := goExported(fn.Go, fn.Name)
	split := st.goName() == "" && PublicApart(fn)
	pure := derivation{st.self, func() string {
		if owner := st.goName(); owner != "" {
			return goLowerFirst(owner) + public
		}
		if split {
			return pl.splitPure(public)
		}
		return public
	}}
	test := derivation{st.self, func() string { return goTestPrefix + st.goName() + public + goConformanceSuffix }}
	p := &GoPure{Public: public, Pure: pure.build(), Test: test.build(), Locals: map[string]string{}, LocalOKs: map[string]string{}, fn: fn, origin: origin, test: test}
	if split {
		pl.declare(top, public, origin, fn)
	}
	pl.declareFrom(top, origin, fn, pure)
	pl.pures[fn] = p
	pl.declareLocals(p)
	pl.declareVectorFields(p)
}

// splitPure is a package fn's pure function goLowerFirst(public), with `_` when Go, an import or the conformance test around its call reserves it (`select_`, `v_`, CODEGEN.md §3.4, §5.10).
func (pl *GoNamePlan) splitPure(public string) string {
	pure := goLowerFirst(public)
	if _, imported := pl.imports[pure]; imported || goReserved(pure) || slices.Contains(goTestBinds, pure) {
		return pure + underscore
	}
	return pure
}

// declareLocals names the pure function's locals: each read, parameter and bound name once, then the ok local of each optional read, each optional scalar parameter (`x T, xOk bool`) and each optional `let` or `var` (DECISIONS 525 (D-OPTPARAM): an optional local is two locals in Go).
func (pl *GoNamePlan) declareLocals(p *GoPure) {
	fn := p.fn
	sc := pl.scope(p.origin + goParamsSuffix)
	names := make([]string, 0, len(fn.Reads)+len(fn.Params))
	for _, r := range fn.Reads {
		names = append(names, r.Name)
	}
	for _, prm := range fn.Params {
		names = append(names, prm.Name)
	}
	for _, n := range append(names, Bound(fn.Body)...) {
		if _, done := p.Locals[n]; !done {
			p.Locals[n] = pl.pureLocal(sc, p, n)
		}
	}
	ok := func(optional bool, name string) string {
		if !optional {
			return ""
		}
		return pl.pureLocalOf(sc, p, p.Locals[name]+goOKSuffix, name)
	}
	for _, r := range fn.Reads {
		p.OKs = append(p.OKs, ok(r.Optional, r.Name))
	}
	for _, prm := range fn.Params {
		p.ParamOKs = append(p.ParamOKs, ok(optionalScalar(prm.Type), prm.Name))
	}
	for _, n := range optionalBound(fn.Body) {
		if _, done := p.LocalOKs[n]; !done {
			p.LocalOKs[n] = ok(true, n)
		}
	}
}

// optionalScalar reports `T?` of a scalar T, passed as a value and its presence (CONFORMANCE.md §2.3); an optional record is structured.
func optionalScalar(t TypeRef) bool { return t.Kind == types.Optional && !Structured(t) }

// optionalBound are the names a body's `let`s and `var`s bind to an optional value, in order, each once.
func optionalBound(body PExpr) []string {
	var out []string
	add := func(name string, t TypeRef) {
		if t.Kind == types.Optional && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	walkAll(nodes(body), func(n PExpr) bool {
		if l, isLet := n.(*Let); isLet && l.Value != nil {
			add(l.Name, l.Value.Type()) // T is the body's type
		}
		return true
	}, func(st Stmt) {
		switch x := st.(type) {
		case *LetStmt:
			if x.Value != nil {
				add(x.Name, x.Value.Type())
			}
		case *VarStmt:
			add(x.Name, x.T)
		}
	})
	return out
}

// goLowerFirst is a Go type name with its first word lower-cased: Potion, potion (CODEGEN.md §5.10).
func goLowerFirst(goName string) string {
	ws := words(goName)
	if len(ws) == 0 {
		return goName
	}
	return strings.ToLower(ws[0]) + strings.Join(ws[1:], "")
}

// pureLocal is a Canon name as a local of the pure function, escaped once when reserved there: a keyword, a predeclared identifier, a standard package (unconditionally, log-2026-09-24), an imported Canon package, `self`, a package-level name the body may use, or the pure function itself (CODEGEN.md §3.4); an escaped name reserved too is E8005 like an escaped import (decision 182). No @go(name:) renames a parameter, a read or a body local, so two that meet are E8005 `derived` (DECISIONS 305, 442).
func (pl *GoNamePlan) pureLocal(sc *nameScope, p *GoPure, name string) string {
	return pl.pureLocalOf(sc, p, name, name)
}

// pureLocalOf is pureLocal for a name built on the Canon name of another local, an optional's presence local `xOk` on `x`: the E8005 it meets names that declaration, so a parameter spelled `xOk` is a pair of two names, never one name twice.
func (pl *GoNamePlan) pureLocalOf(sc *nameScope, p *GoPure, name, canon string) string {
	local := name
	if pl.pureReserved(p, name) {
		local = name + underscore
		if pl.pureReserved(p, local) {
			pl.problems = append(pl.problems, GoNameProblem{Kind: GoCollision, Scope: sc.what, Name: local, First: local, Origin: p.origin + qnameSep + canon, Item: p.fn})
		}
	}
	pl.noteDeclared(sc, local, foreignNote{derived: true}, func() { pl.declare(sc, local, p.origin+qnameSep+canon, p.fn) })
	return local
}

func (pl *GoNamePlan) pureReserved(p *GoPure, name string) bool {
	_, imported := pl.imports[name]
	return goReserved(name) || imported || name == p.Pure || pl.packageNames()[name]
}

// packageNames are the package-level names a translated body or method may name unqualified: types, enum and kind members, table ids, package fns, and a baked emit's key-read helpers (DECISIONS 531 (D-KEYREAD)).
func (pl *GoNamePlan) packageNames() map[string]bool {
	if pl.pkgNames != nil {
		return pl.pkgNames
	}
	pl.pkgNames = map[string]bool{}
	for _, t := range pl.p.Types {
		pl.pkgNames[pl.TypeName(t)] = true
		pl.memberNames(t)
	}
	for _, v := range pl.p.Values {
		if rec := tableRecord(v); rec != nil {
			for _, id := range v.IDs {
				pl.pkgNames[pl.IDMemberName(rec, id)] = true
			}
		}
	}
	for _, fn := range pl.p.Fns {
		pl.pkgNames[goExported(fn.Go, fn.Name)] = true
	}
	for _, k := range pl.keyHelperReads() {
		pl.pkgNames[KeyHelperName(k)] = true
	}
	return pl.pkgNames
}

// memberNames adds an enum's member constants, a variant's kind members.
func (pl *GoNamePlan) memberNames(t Type) {
	switch x := t.(type) {
	case *Enum:
		for _, m := range x.Members {
			pl.pkgNames[pl.MemberName(x, m)] = true
		}
	case *Variant:
		for _, c := range x.Cases {
			pl.pkgNames[pl.KindMemberName(x, c)] = true
		}
	}
}

// okField is the vector field of a presence local, "" when there is none, declared for the Canon name it belongs to.
func okField(field func(canon, local string) string, canon, local string) string {
	if local == "" {
		return ""
	}
	return field(canon, local)
}

// declareVectorFields names the test's vector struct fields: each input's local, with `_` when it is want or code, the template's own fields (CONFORMANCE.md §7.2), and the test's *testing.T, escaped once against the imported Canon packages.
func (pl *GoNamePlan) declareVectorFields(p *GoPure) {
	sc, fn := pl.scope(p.Test+" vectors"), p.fn
	own := vectorOwn(fn, goOKSuffix)
	for _, n := range own {
		pl.declare(sc, n, p.Test, fn)
	}
	for _, c := range ResultColumns(fn) {
		ok := ""
		if c.Optional {
			ok = c.Name + goOKSuffix
		}
		p.Wants, p.WantOKs = append(p.Wants, c.Name), append(p.WantOKs, ok)
	}
	field := func(canon, local string) string {
		if slices.Contains(own, local) {
			local += underscore
		}
		pl.declare(sc, local, p.origin+qnameSep+canon, fn)
		return local
	}
	for _, r := range fn.Reads {
		p.Fields = append(p.Fields, field(r.Name, p.Locals[r.Name]))
	}
	for _, prm := range fn.Params {
		col := ""
		if !Structured(prm.Type) { // its reads are its columns (CONFORMANCE.md §7.2)
			col = field(prm.Name, p.Locals[prm.Name])
		}
		p.Fields = append(p.Fields, col)
	}
	// the presence columns follow, reads then parameters, as declareLocals declares the presence locals, so a pair meeting in both scopes is one finding (decision 203)
	for i, r := range fn.Reads {
		p.FieldOKs = append(p.FieldOKs, okField(field, r.Name, p.OKs[i]))
	}
	for i, prm := range fn.Params {
		p.ParamFieldOKs = append(p.ParamFieldOKs, okField(field, prm.Name, p.ParamOKs[i]))
	}
	local, ok := pl.local(goTestingLocal)
	if !ok {
		pl.problems = append(pl.problems, GoNameProblem{Kind: GoCollision, Scope: p.Test, Name: local, First: pl.imports[local], Origin: p.origin, Item: fn})
	}
	p.TestLocal = local
}

// declareConformance declares the conformance file's package-level names, the tests in declaration order, canonCatch and canonShow (CONFORMANCE.md §7), and the packages it imports, a scope of that file (CODEGEN.md §2.8).
func (pl *GoNamePlan) declareConformance(top *nameScope) {
	fns := slices.SortedStableFunc(maps.Keys(pl.pures), byOrder)
	if len(fns) == 0 {
		return
	}
	show := false
	for _, fn := range fns {
		pl.declareFrom(top, pl.pures[fn].origin, fn, pl.pures[fn].test)
		show = show || showsOptionalInput(fn)
	}
	pl.declare(top, "canonCatch", pl.p.Name, nil)
	if show {
		pl.declare(top, "canonShow", pl.p.Name, nil)
	}
	pl.declareConformanceImports(fns, show)
}

// byOrder sorts export fns by their declaration rank (CONFORMANCE.md §7.2).
func byOrder(a, b *ExportFn) int { return cmp.Compare(a.Order, b.Order) }

// declareConformanceImports declares what the conformance file imports: rt and testing, fmt for canonShow, math for an int64 limit or a float (CONFORMANCE.md §5, §7.2), and each Canon package an input's, the result's or a result column's enum or key belongs to.
func (pl *GoNamePlan) declareConformanceImports(fns []*ExportFn, show bool) {
	u := &goImportUse{own: pl.p.Name, std: map[string]bool{GoRT: true, goTesting: true, goFmt: show}, pkgs: map[string]bool{}}
	for _, fn := range fns {
		u.std[goMath] = u.std[goMath] || slices.ContainsFunc(fn.Params, conformanceMath)
		for _, r := range fn.Reads {
			u.pkgRef(&r.Type)
		}
		for _, prm := range fn.Params {
			if !Structured(prm.Type) { // a structured parameter is its reads (CONFORMANCE.md §7.2)
				u.pkgRef(&prm.Type)
			}
		}
		u.pkgRef(&fn.Result)
		for _, c := range ResultColumns(fn) { // what each expected-value column writes (DECISIONS 527 (D-RECRESULT))
			u.pkgRef(&c.Type)
			u.std[goMath] = u.std[goMath] || c.Type.Kind == types.Float
		}
	}
	pl.declareUsed(pl.scope("conformance imports"), u)
}

// conformanceMath reports a parameter whose candidates include an int64 limit or -0.0, which the test writes through math (CONFORMANCE.md §6.2): an Int or a Float, or an optional or a list of one, whose candidates hold T's.
func conformanceMath(p *Param) bool {
	t := p.Type
	if (t.Kind == types.Optional || t.Kind == types.List) && t.Elem != nil {
		t = *t.Elem
	}
	return t.Kind == types.Float || t.Kind == types.Int && t.Bits == goInt64Bits && t.Signed
}

// showsOptionalInput reports a translated fn the conformance file shows an optional input of: an optional read, or an optional scalar parameter (CONFORMANCE.md §7.2; DECISIONS 525 (D-OPTPARAM)).
func showsOptionalInput(fn *ExportFn) bool {
	return slices.ContainsFunc(fn.Reads, func(r *Read) bool { return r.Optional }) ||
		slices.ContainsFunc(fn.Params, func(p *Param) bool { return optionalScalar(p.Type) })
}
