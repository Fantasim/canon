package cgen_test

import (
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	tInt32  = ir.TypeRef{Kind: types.Int, Bits: 32, Signed: true}
	tInt64  = ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	tStr    = ir.TypeRef{Kind: types.String}
	tNever  = ir.TypeRef{Kind: types.Never}
	tOptInt = ir.TypeRef{Kind: types.Optional, Elem: &tInt64}
	tOptNvr = ir.TypeRef{Kind: types.Optional, Elem: &tNever}
)

// handRecord is a record of package hand with fields and stored methods.
func handRecord(name string, fields []*ir.Field, fns ...*ir.ExportFn) *ir.Record {
	return &ir.Record{Pkg: "hand", Name: name, Fields: fields, Methods: fns}
}

func fieldOf(name string, t ir.TypeRef, optional bool) *ir.Field {
	return &ir.Field{Name: name, Type: t, Optional: optional, Wire: name, WirePath: []string{name}}
}

func recordType(r *ir.Record) ir.TypeRef { return ir.TypeRef{Kind: types.Record, Named: r} }

func stored(name string, result ir.TypeRef) *ir.ExportFn {
	return &ir.ExportFn{Name: name, Kind: ir.FnPrecomputed, Result: result}
}

// handHeader is the header a hand package's emit c writes in mode.
func handHeader(t *testing.T, mode ir.Mode, records ...ir.Type) string {
	t.Helper()
	files, err := cgen.Generate(&ir.Package{Name: "hand", Dir: "hand", Types: records}, handEmit(mode))
	if err != nil {
		t.Fatal(err)
	}
	return fileOf(t, files, ".gen.h")
}

// CODEGEN.md §8a.6 CS-20: a nested view's alignment is that of the members its view holds, so a 4-byte view of a record with a Never? field, or with a 4-byte stored result, follows a 4-byte field declared before it.
func TestNestedViewAlignment(t *testing.T) {
	n := handRecord("N", []*ir.Field{fieldOf("a", tInt32, false), fieldOf("b", tNever, true)})
	w := handRecord("W", []*ir.Field{fieldOf("a", tInt32, false)}, stored("same", tInt32))
	hn := handRecord("HN", []*ir.Field{fieldOf("s", tInt32, false), fieldOf("n", recordType(n), false)})
	hw := handRecord("HW", []*ir.Field{fieldOf("s", tInt32, false), fieldOf("w", recordType(w), false)})
	h := handHeader(t, ir.ModeTypes, n, w, hn, hw)
	wantLines(t, h, "typedef struct hand_NView {", "    int32_t a;", "} hand_NView;",
		"typedef struct hand_WView {", "    int32_t a;", "    int32_t same;", "} hand_WView;",
		"typedef struct hand_HNView {", "    int32_t s;", "    hand_NView n;", "} hand_HNView;",
		"typedef struct hand_HWView {", "    int32_t s;", "    hand_WView w;", "} hand_HWView;")
}

// DECISIONS 747 (7), CODEGEN.md §8a.6 CS-21: in a baked emit an optional stored result's member takes _ and the next has_ bit after the optional fields, read by its View_Get<Fn>; a Never? result writes nothing.
func TestOptionalStoredResult(t *testing.T) {
	r := handRecord("T", []*ir.Field{fieldOf("n", tInt64, false), fieldOf("note", tStr, true)}, stored("maybe", tOptInt), stored("gone", tOptNvr))
	h := handHeader(t, ir.ModeBaked, r)
	wantLines(t, h, "typedef struct hand_TView {", "    int64_t n;", "    canon_str note_;", "    int64_t maybe_;", "    uint8_t has_[1];", "} hand_TView;",
		"static inline bool hand_TView_GetNote(const hand_TView *view, canon_str *out) {", "    return (view->has_[0] & 1u) != 0u;",
		"static inline bool hand_TView_GetMaybe(const hand_TView *view, int64_t *out) {", "    *out = view->maybe_;", "    return (view->has_[0] & 2u) != 0u;")
	if contains(h, "gone") {
		t.Error("a Never? result wrote a member or a reader")
	}
}

// DECISIONS 748 (3), log-2026-12-21: an optional field of an empty record has no member and no reader and keeps its has_ bit, so the next optional member reads bit 1.
func TestOptionalEmptyRecordKeepsBit(t *testing.T) {
	empty := handRecord("Empty", nil)
	h := handHeader(t, ir.ModeTypes, empty, handRecord("H", []*ir.Field{fieldOf("a", tInt64, false), fieldOf("e", recordType(empty), true), fieldOf("b", tStr, true)}))
	wantLines(t, h, "typedef struct hand_HView {", "    int64_t a;", "    canon_str b_;", "    uint8_t has_[1];", "} hand_HView;",
		"static inline bool hand_HView_GetB(const hand_HView *view, canon_str *out) {", "    return (view->has_[0] & 2u) != 0u;")
	for _, absent := range []string{"hand_EmptyView", "hand_HView_GetE", " e_;"} {
		if contains(h, absent) {
			t.Errorf("the header holds %q", absent)
		}
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
