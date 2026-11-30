package ir

import (
	"math"
	"path"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// IsTableRef reports a ref into a public table value: its key is that table's id type; never one through a let path, whose collection has no id type and is held by its key (CODEGEN.md §5.3, §5.8, TYPES.md §10.2).
func IsTableRef(r *RefTarget) bool {
	return r != nil && r.Coll == types.CollLet && !r.Local && !r.Keyed && len(r.Path) == 0
}

// SoleIf is the one if statement an else block holds, nil otherwise.
func SoleIf(x *Block) *IfStmt {
	if x == nil || len(x.Stmts) != 1 {
		return nil
	}
	s, _ := x.Stmts[0].(*IfStmt)
	return s
}

// RangeSubject is the type whose refinement is checked and the literals that pass it: a literal union's base and its literals, else t itself.
func RangeSubject(t TypeRef) (literals []string, base TypeRef) {
	if t.Kind == types.LitUnion && t.Elem != nil {
		return t.Literals, *t.Elem
	}
	return nil, t
}

// CaseOf is the case a variant value is.
func CaseOf(r *value.Record) (*types.CaseType, bool) {
	if r.T == nil {
		return nil, false
	}
	c, ok := r.T.Base().(*types.CaseType)
	return c, ok
}

// BoolIndex is a Bool's place in a domain: false, then true (CODEGEN.md §5.6, §5.10).
func BoolIndex(b bool) int {
	if b {
		return 1
	}
	return 0
}

// FieldNamed is the field called name among fields, nil when none (a nil field matches none).
func FieldNamed(fields []*Field, name string) *Field {
	for _, f := range fields {
		if f != nil && f.Name == name {
			return f
		}
	}
	return nil
}

// MethodNamed is the precomputed fn called name among fns, nil when none (CONFORMANCE.md §2.2).
func MethodNamed(fns []*ExportFn, name string) *ExportFn {
	for _, fn := range fns {
		if fn.Name == name && fn.Kind == FnPrecomputed {
			return fn
		}
	}
	return nil
}

// Identity is the indexes 0..n-1.
func Identity(n int) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	return idx
}

// RelPath is the `/` path from directory from to directory to, both project-relative; ir refuses a pair that would climb above the project first (E8025, CODEGEN.md §2.8).
func RelPath(from, to string) string {
	f, t := strings.Split(path.Clean(from), pathSep), strings.Split(path.Clean(to), pathSep)
	i := 0
	for i < len(f) && i < len(t) && f[i] == t[i] {
		i++
	}
	var parts []string
	for range f[i:] {
		parts = append(parts, parentDir)
	}
	return path.Join(append(parts, t[i:]...)...)
}

// PresentRead splits a `??` left side into the optional read and the width change over its present value, if any (IR invariant 2, DECISIONS 534).
func PresentRead(x PExpr) (read *ReadRef, conv *Convert) {
	if c, ok := x.(*Convert); ok {
		conv, x = c, c.X
	}
	read, _ = x.(*ReadRef)
	return read, conv
}

// NextBelow is the largest float of the width (binary32 or binary64) under f, a finite value of that width (the caller checks it before any narrowing): the largest value an exclusive bound admits (DECISIONS 535).
func NextBelow(f float64, binary32 bool) float64 {
	if binary32 {
		return float64(math.Nextafter32(float32(f), float32(math.Inf(-1))))
	}
	return math.Nextafter(f, math.Inf(-1))
}

// PresentType is an optional type's element, the type itself otherwise: an optional is stored and passed at its element's width (DECISIONS 534).
func PresentType(t TypeRef) TypeRef {
	if t.Kind == types.Optional && t.Elem != nil {
		return *t.Elem
	}
	return t
}

// Inverse is the permutation undoing order: at[order[i]] is i.
func Inverse(order []int) []int {
	at := make([]int, len(order))
	for pos, d := range order {
		at[d] = pos
	}
	return at
}
