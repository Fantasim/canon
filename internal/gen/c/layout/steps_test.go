package clayout_test

import (
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// loads are the read steps that load from memory, each one level deeper than what it reads at; OpPair and
// OpEnds load two independent elements at one level.
var loads = map[clayout.Op]bool{
	clayout.OpBit: true, clayout.OpRank: true, clayout.OpWindow: true, clayout.OpWord: true,
	clayout.OpDict: true, clayout.OpPair: true, clayout.OpEnds: true,
}

// depthOf is a read's deepest chain of dependent loads, its population counts and its searches (CL-14):
// the row and the argument are at depth 0, a rank at the depth of the bitmap word it counts, a code at the
// depth of the load that read it.
func depthOf(steps []clayout.Step) (int, int, int) {
	at := map[clayout.At]int{clayout.AtRow: 0, clayout.AtArg: 0}
	deepest, popcounts, searches := 0, 0, 0
	bitDepth := 0
	for _, s := range steps {
		d := at[s.At]
		if loads[s.Op] {
			d++
		}
		switch s.Op {
		case clayout.OpBit:
			bitDepth = d
		case clayout.OpCount:
			popcounts++
		case clayout.OpRank:
			popcounts++
			at[clayout.AtRank] = max(d, bitDepth)
		case clayout.OpSearch:
			searches++
		default:
			at[clayout.AtCode] = max(at[clayout.AtCode], d)
		}
		deepest = max(deepest, d)
	}
	return deepest, popcounts, searches
}

// CODEGEN.md §8a.2 CL-14 (CT-11): each read ≤ 3 dependent loads, ≤ 1 popcount, no search but CL-17's.
func TestFormsConstantTime(t *testing.T) {
	seen := map[[3]uint8]bool{}
	exceptions := 0
	for _, r := range clayout.Reads() {
		k := [3]uint8{uint8(r.Form), uint8(r.Coding), uint8(r.Elem)}
		if seen[k] {
			t.Errorf("%v/%v/%d twice", r.Form, r.Coding, r.Elem)
		}
		seen[k] = true
		depth, popcounts, searches := depthOf(r.Steps)
		search := r.Form == clayout.FormSearch && r.Elem == clayout.ElemPosition
		if search {
			exceptions++
		}
		if depth > 3 || popcounts > 1 || (searches > 0) != search || len(r.Steps) == 0 {
			t.Errorf("%v/%v/%d: %d dependent loads, %d population counts, %d searches", r.Form, r.Coding, r.Elem, depth, popcounts, searches)
		}
	}
	if exceptions != 1 {
		t.Errorf("%d search forms, want exactly the code-to-position's", exceptions)
	}
	if steps, ok := clayout.Steps(clayout.FormBitmapRank, clayout.CodingDict, clayout.ElemCode); !ok || mustDepth(steps) != 3 {
		t.Errorf("bitmap+rank+present through a dictionary: %v, want three dependent loads", steps)
	}
	composedReads(t)
	for _, r := range clayout.Reads() {
		if err := shapeOf(r); err != "" {
			t.Errorf("%v/%v/%d: %s", r.Form, r.Coding, r.Elem, err)
		}
	}
}

// literalForms are the forms whose getter returns a literal: no code is stored.
var literalForms = map[clayout.Form]bool{clayout.FormConstant: true, clayout.FormBitmapConstant: true, clayout.FormEmpty: true}

// shapeOf is what is wrong with a read's steps, "" for nothing: literals, bases, sentinels, ends and the
// direct code-to-position's index each where their forms say.
func shapeOf(r clayout.Read) string {
	literal := slices.ContainsFunc(r.Steps, func(s clayout.Step) bool { return s.Op == clayout.OpLiteral })
	adds := slices.ContainsFunc(r.Steps, func(s clayout.Step) bool { return s.Op == clayout.OpAdd })
	tests := slices.ContainsFunc(r.Steps, func(s clayout.Step) bool { return s.Op == clayout.OpSentinel })
	ends := r.Form == clayout.FormEmpty || r.Form == clayout.FormEnds || r.Form == clayout.FormSparseEnds
	based := r.Coding == clayout.CodingIdentity || r.Coding == clayout.CodingLengths ||
		r.Coding == clayout.CodingFOR && r.Elem != clayout.ElemPosition && r.Elem != clayout.ElemEnds
	switch {
	case literal != literalForms[r.Form]:
		return "a literal outside a literal form, or a literal form storing a code"
	case based && !literal && !adds:
		return "no base added"
	case tests != (r.Form == clayout.FormSentinel):
		return "a sentinel tested outside the sentinel form, or a sentinel form testing none"
	case ends != (r.Elem == clayout.ElemEnds):
		return "an ends form for no list, or a list in no ends form"
	case r.Form == clayout.FormDirect && arrayRead(r.Steps) != clayout.ArrayIndex:
		return "a direct code-to-position reading no index array"
	}
	return ""
}

// arrayRead is the array the first load of steps reads.
func arrayRead(steps []clayout.Step) clayout.ArrayKind {
	i := slices.IndexFunc(steps, func(s clayout.Step) bool { return loads[s.Op] })
	if i < 0 {
		return clayout.ArrayCodes
	}
	return steps[i].Of
}

func mustDepth(steps []clayout.Step) int {
	d, _, _ := depthOf(steps)
	return d
}

// composedReads checks the reads composed of two (DECISIONS 737): a mask's Len, one population count of
// its code; a ref into a coded table, its position then the target's code table; and the arrays named.
func composedReads(t *testing.T) {
	t.Helper()
	for _, c := range []struct {
		form   clayout.Form
		coding clayout.Coding
		elem   clayout.Elem
		op     clayout.Op
		depth  int
	}{
		{clayout.FormDense, clayout.CodingDict, clayout.ElemMask, clayout.OpCount, 2},
		{clayout.FormBitmapRank, clayout.CodingFOR, clayout.ElemCodedRef, clayout.OpWindow, 3},
		{clayout.FormConstant, clayout.CodingFOR, clayout.ElemCodedRef, clayout.OpWindow, 1},
	} {
		steps, ok := clayout.Steps(c.form, c.coding, c.elem)
		has := slices.ContainsFunc(steps, func(s clayout.Step) bool { return s.Op == c.op && s.At == clayout.AtCode })
		if !ok || !has || mustDepth(steps) != c.depth {
			t.Errorf("%v/%v/%d: %v, want a %d read at the code, %d loads deep", c.form, c.coding, c.elem, steps, c.op, c.depth)
		}
	}
	ref, _ := clayout.Steps(clayout.FormDense, clayout.CodingFOR, clayout.ElemCodedRef)
	if !slices.ContainsFunc(ref, func(s clayout.Step) bool { return s.Of == clayout.ArrayCodeTable && s.At == clayout.AtCode }) {
		t.Errorf("a coded ref's read names no code table: %v", ref)
	}
	if s, _ := clayout.Steps(clayout.FormDense, clayout.CodingRaw, clayout.ElemFloat32); arrayRead(s) != clayout.ArrayFloat32 {
		t.Errorf("a binary32 raw read: %v", s)
	}
	if s, _ := clayout.Steps(clayout.FormDense, clayout.CodingRaw, clayout.ElemFloat); arrayRead(s) != clayout.ArrayFloat64 {
		t.Errorf("a binary64 raw read: %v", s)
	}
	s, _ := clayout.Steps(clayout.FormConstant, clayout.CodingLengths, clayout.ElemString)
	if len(s) != 2 || s[0] != (clayout.Step{Op: clayout.OpLiteral, Of: clayout.ArrayCodes}) || s[1] != (clayout.Step{Op: clayout.OpLiteral, Of: clayout.ArrayLengths}) {
		t.Errorf("a constant string: %v, want its offset and its length literals", s)
	}
}
