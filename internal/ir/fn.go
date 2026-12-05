package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// FnKind is how an export fn is emitted (SPEC §9.4).
type FnKind uint8

// ExportFn is an export fn, in Record.Methods, Case.Methods or Package.Fns: a method keeps Instances, a package fn Value or Table, a translated one Body onwards; File is its source file in Package.Dir (CODEGEN.md §2.5 T3), Order its rank among the package's export fns in declaration order (CONFORMANCE.md §7.2).
type ExportFn struct {
	Name, Doc   string
	File        string
	Order       int
	Kind        FnKind
	Params      []*Param
	Result      TypeRef
	ResultRange *types.Bound
	Instances   []*Instance // one per receiver, in traversal order (EVL-02)
	Value       value.Value
	Table       *LookupTable
	Domains     [][]value.Value // a lookup's parameter domains in CODEGEN.md §5.10 order, whatever receivers exist (a ref's: its table's entries; an integer's: its values ascending); nil when one is not finite or the cells pass types.MaxLookupCells; an integer's entry nil when its own count does, in a table of no cell (log-2026-10-06 "U5 review FAIL" 2; DECISIONS 530, 593)
	Body        PExpr
	Reads       []*Read
	Vectors     []*Vector
	Err         error // ErrInternal: a translated fn stage E could not translate, or a stored fn whose results met their receiver past DECISIONS 284, with no error reported
	BigInt      bool  // @ts(bigint) on the fn: TypeScript holds its own integer and Duration positions as bigints, whatever its kind (CODEGEN.md §4.1; DECISIONS 540 (D-TSBIGFN), 581)
	Go, Cpp, TS NameOptions
}

// Param is a parameter; Range is its range refinement, checked on entry of a translation.
type Param struct {
	Name  string
	Type  TypeRef
	Range *types.Bound
}

// Instance is a method's precomputed result for one receiver.
type Instance struct {
	Recv   *value.Record
	Result value.Value
	Table  *LookupTable
}

// LookupTable is a dense result table in domain order, the first parameter varying slowest.
type LookupTable struct {
	Domains [][]value.Value
	Cells   []value.Value
}

// Read is a path a translated fn reads of self or of a structured parameter (fields, cases, or one precomputed method), Name its Path joined with `_` (CONFORMANCE.md §2.3; DECISIONS 524 (D-STRUCTPARAM)); Type excludes the `?` Optional keeps. Param is the 1-based position of the structured parameter it is rooted at, so a Read built with no Param reads self; Root decodes it. A Presence read is the Bool presence of an optional record path, its Path that record's (DECISIONS 525 (D-OPTPARAM)).
type Read struct {
	Name     string
	Path     []string
	Type     TypeRef
	Optional bool
	Param    int
	Presence bool
}

// Root is the index in Params of the structured parameter r is rooted at, and true; false for a read of self.
func (r *Read) Root() (param int, ok bool) { return r.Param - 1, r.Param > 0 }

// Vector is a conformance vector (CNF-01): a result or an error code, and TypeScript's.
type Vector struct {
	Recv   []value.Value
	Args   []value.Value
	Want   value.Value
	Code   diag.Code
	TSWant value.Value
	TSCode diag.Code
}

// Structured reports a structured parameter's type, read through its paths: a record, an optional record or a variant (CONFORMANCE.md §2.1, §2.3; DECISIONS 524 (D-STRUCTPARAM)).
func Structured(t TypeRef) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		return t.Elem.Kind == types.Record
	}
	return t.Kind == types.Record || t.Kind == types.Variant
}

// HasStructured reports a fn with a structured parameter, whose public function is apart from its pure one (CODEGEN.md §5.10); PublicApart adds a package fn's result.
func HasStructured(fn *ExportFn) bool {
	return slices.ContainsFunc(fn.Params, func(p *Param) bool { return Structured(p.Type) })
}

// PublicApart reports that a translated package-level fn, the only kind the Go and C++ plans ask it of, has a public function apart from its pure one: it takes a structured parameter, or its result, unwrapped from an optional, is a sized integer or a Duration, which the public function returns as a getter of its type does (CODEGEN.md §5.10; DECISIONS 524 (D-STRUCTPARAM), 644 (D-FNRESULT)).
func PublicApart(fn *ExportFn) bool {
	t := fn.Result
	if t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	sized := t.Kind == types.Int && (t.Bits != types.IntType.Bits || !t.Signed)
	return HasStructured(fn) || sized || t.Kind == types.Duration
}
