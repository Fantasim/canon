package ir

import (
	"math"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// translated marks what gen/go writes for a translated fn (CODEGEN.md §5.10; CONFORMANCE.md §2.3, §3): rt for the entry and exit checks (a Float32 result rounds nothing: a Convert rounds the value returned, DECISIONS 534 (D-F32ARITH)), the Duration conversions of a public method or of a split package fn's public function and every checked operation, time for the Duration it converts (a method's parameters and result, a structured fn's parameters, a PublicApart fn's result; DECISIONS 524 (D-STRUCTPARAM), 644 (D-FNRESULT)), rt for a Duration read of a method or of a structured fn, which its public function converts by rt.DurationToMs, strconv for an integer in a template, math for a -0.0, and the package of each enum and key it names.
func (u *goImportUse) translated(fn *ExportFn, method bool) {
	for _, p := range fn.Params {
		u.pureSig(p.Type, method || HasStructured(fn))
		bound := u.bound(p.Range) // first: it marks math for a -0.0 bound whatever rt already is
		u.std[GoRT] = u.std[GoRT] || p.Type.Kind == types.Float || checksWidth(p.Type) || bound
	}
	u.pureSig(fn.Result, method || PublicApart(fn))
	bound := u.bound(fn.ResultRange)
	u.std[GoRT] = u.std[GoRT] || checksWidth(fn.Result) || bound
	for _, r := range fn.Reads {
		u.pkgRef(&r.Type)
		u.std[GoRT] = u.std[GoRT] || (method || HasStructured(fn)) && r.Type.Kind == types.Duration
	}
	u.pexpr(fn.Body)
}

// pureSig marks a parameter or result: its enum's or key's package; a Duration, or an optional one, that a public function converts is a time.Duration it converts through rt.
func (u *goImportUse) pureSig(t TypeRef, converts bool) {
	u.pkgRef(&t)
	if elem, _ := goUnwrap(t); converts && elem.Kind == types.Duration {
		u.mark(goTime, GoRT)
	}
}

// checksWidth reports a sized integer or a Duration, whose range Go's rt.CheckIntWidth checks and whose split package fn's result C++ and Go convert back (PublicApart).
func checksWidth(t TypeRef) bool {
	return t.Kind == types.Duration || t.Kind == types.Int && (t.Bits != goInt64Bits || !t.Signed)
}

// bound reports a range refinement, which rt checks; a -0.0 bound is written through math.
func (u *goImportUse) bound(b *types.Bound) bool {
	if b == nil || !b.HasLo && !b.HasHi {
		return false
	}
	u.std[goMath] = u.std[goMath] || b.HasLo && negZero(b.Lo.F) || b.HasHi && negZero(b.Hi.F)
	return true
}

func negZero(f float64) bool { return f == 0 && math.Signbit(f) }

// pkgRef marks the package of another package's named type or table a type names.
func (u *goImportUse) pkgRef(t *TypeRef) {
	if t == nil {
		return
	}
	u.markPkg(t)
	u.pkgRef(t.Elem)
	u.pkgRef(t.Key)
}

// pexpr marks what each node of a translated body writes.
func (u *goImportUse) pexpr(n PExpr) {
	Inspect(n, func(x PExpr) bool {
		u.node(x)
		return true
	})
}

// node marks what one node writes: a -0.0 or another package's enum or key, a checked operation's rt helper, an integer interpolation's strconv.
func (u *goImportUse) node(n PExpr) {
	switch x := n.(type) {
	case *Lit:
		u.pkgRef(&x.T)
		f, isFloat := x.V.(*value.Float)
		u.std[goMath] = u.std[goMath] || isFloat && negZero(f.V)
	case *Unary:
		u.std[GoRT] = u.std[GoRT] || x.Op == OpNeg
	case *Convert:
		u.std[GoRT] = u.std[GoRT] || rounds(x)
	case *Binary:
		u.std[GoRT] = u.std[GoRT] || goCheckedOps[x.Op]
	case *Call:
		u.std[GoRT] = u.std[GoRT] || !nativeCall(x)
	case *CallFn:
		u.std[GoRT] = u.std[GoRT] || x.Fn != nil && x.Fn.Kind == FnLookup && x.Fn.Result.Kind == types.Duration
		u.pkgRef(&x.T)
	case *Template:
		for _, p := range x.Parts {
			u.part(p)
		}
	case *Match:
		u.match(x.X, x.Arms)
	case *Block:
		for _, s := range x.Stmts {
			u.stmt(s)
		}
	default:
		u.structNode(n)
	}
}

// part marks what an interpolation writes (CONFORMANCE.md §3, template): strconv for an integer in plain decimal and a Bool (DECISIONS 646 (D-TPLBOOLREF)), rt for a float, a Duration and every spec that is not a plain integer's.
func (u *goImportUse) part(p TemplatePart) {
	if p.X == nil {
		return
	}
	s, kind := p.Spec, p.X.Type().Kind
	text := s != nil && (s.Hex || s.Decimals >= 0)
	u.std[goStrconv] = u.std[goStrconv] || kind == types.Int && !text || kind == types.Bool
	u.std[GoRT] = u.std[GoRT] || kind == types.Float || kind == types.Duration || text ||
		s != nil && (s.Plus || s.Comma || s.Width > 0)
}

// structNode marks what a node of structured values writes (DECISIONS 525-527): rt.Index for an index (E4002), rt.KeyNotFound and the result's package for a key read (531), a none's or a built record's package, and the store checks of each field a record literal writes (CONFORMANCE.md §2.6; a copy checks nothing).
func (u *goImportUse) structNode(n PExpr) {
	switch x := n.(type) {
	case *Index:
		u.std[GoRT] = true
	case *KeyRead: // rt.KeyNotFound when no element has the key (DECISIONS 531 (D-KEYREAD))
		u.std[GoRT] = u.std[GoRT] || x.Form == KeyIndex
		u.pkgRef(&x.T)
	case *NoneLit:
		u.pkgRef(&x.T)
	case *RecordLit:
		u.pkgRef(&x.T)
		rec, isRec := x.T.Named.(*Record)
		if x.Copy || !isRec {
			return
		}
		for _, f := range x.Fields {
			if f.Index >= 0 && f.Index < len(rec.Fields) {
				u.storeChecks(&rec.Fields[f.Index].Type)
			}
		}
	}
}

// stmt marks what a statement writes besides its expressions: a written type's or an assignment's store checks, a match's labels and default.
func (u *goImportUse) stmt(s Stmt) {
	switch x := s.(type) {
	case *LetStmt:
		u.storeChecks(x.Check)
	case *VarStmt:
		u.storeChecks(x.Check)
	case *AssignStmt:
		u.storeChecks(&x.T)
	case *MatchStmt:
		u.match(x.X, x.Arms)
	}
}

// storeChecks marks the checks storing into t writes, as a result's exit (CONFORMANCE.md §2.2, §2.3): rt for a sized type, a Duration or a range refinement, math for a -0.0 bound; a Float32 store rounds nothing, the stored value being a Float32 already (a Convert rounds it, DECISIONS 534 (D-F32ARITH)).
func (u *goImportUse) storeChecks(t *TypeRef) {
	if t == nil {
		return
	}
	if t.Kind == types.Optional && t.Elem != nil {
		t = t.Elem // an optional's value is checked when present
	}
	bound := u.bound(t.Range)
	u.std[GoRT] = u.std[GoRT] || bound || checksWidth(*t)
}

// match marks a switch: the package of the enum or variant its labels name, and rt for the default a match without `_` signals E8304 from (CODEGEN.md §5.10).
func (u *goImportUse) match(x PExpr, arms []*MatchArm) {
	if x != nil {
		t := x.Type()
		u.pkgRef(&t)
	}
	u.std[GoRT] = u.std[GoRT] || !HasDefault(arms)
}

// nativeCall reports a built-in gen/go writes as Go's own: min and max of integers, Float32 of an integer (float32(i), CONFORMANCE.md §3).
func nativeCall(x *Call) bool {
	if len(x.Args) == 0 {
		return false
	}
	k := x.Args[0].Type().Kind
	return (x.Fn == BuiltinMin || x.Fn == BuiltinMax) && k != types.Float || x.Fn == BuiltinFloat32 && k == types.Int
}

// rounds reports a Convert to Float32, rt.ToFloat32's (E3202); a widening is float64(x).
func rounds(x *Convert) bool { return binary32(x.T) }
