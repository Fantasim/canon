package edit_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/value"
)

// memberLiteralSrc holds unions of an enum with a literal that is a member's own text, in a JSON source (v) and in Canon (c);
// Wired's member has another string in JSON.
const memberLiteralSrc = `/// D.
package d

/// Rarity.
enum Rarity { common, rare }

/// Wired.
enum Wired { common = "c", rare }

/// Kd.
enum Kd { x, y }

/// P.
type P(k: Kd) = match k {
  x => Rarity | "common"
  y => Rarity
}

/// Q.
record Q {
  /// Kd.
  kd: Kd = x
  /// B.
  b: Rarity | "common"
  /// O.
  o: (Rarity | "common")?
  /// L.
  l: [Rarity | "common"] = []
  /// M.
  m: {String: Rarity | "common"} = {}
  /// K.
  k: {Rarity | "common": Int} = {}
  /// D.
  d: Rarity | "common" = common
  /// W.
  w: Wired | "common"
  /// P.
  p: P(kd)
}

/// V.
let v: Q = load("v.json")

/// C.
let c: Q = {
  b: rare
  o: rare
  l: [rare]
  m: { "a": rare }
  k: { rare: 1 }
  w: rare
  p: rare
}
`

const memberLiteralJSON = "{\n  \"b\": \"rare\",\n  \"o\": \"rare\",\n  \"l\": [\n    \"rare\"\n  ],\n  \"m\": {\n    \"a\": \"rare\"\n  },\n" +
	"  \"k\": {\n    \"rare\": 1\n  },\n  \"d\": \"rare\",\n  \"w\": \"rare\",\n  \"p\": \"rare\"\n}\n"

func memberLiteralFS() mapFS {
	return mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(memberLiteralSrc), "law/d/v.json": file(memberLiteralJSON)}
}

// DECISIONS 790, TYPES.md 13.2, API.md V1, E11: in a JSON source an enum member is its string, read back as the literal of its
// union that has the same text, so writing one is refused: a ValueError, ErrNameClash for a Rename.
func TestJSONMemberBesideLiteral(t *testing.T) {
	t.Parallel()
	fs, member, word := memberLiteralFS(), edit.Member("common"), edit.Source("common")
	for _, c := range []struct {
		name string
		op   edit.Operation
		want string
	}{
		{"Set", setAt("v.b", member), "value"},
		{"Set, a Source", setAt("v.b", word), "value"},
		{"Set, a qualified Source", setAt("v.b", edit.Source("Rarity.common")), "value"},
		{"Set an optional", setAt("v.o", member), "value"},
		{"Set an element", setAt("v.l[0]", member), "value"},
		{"Set a list", setAt("v.l", edit.List{edit.Str("common"), member}), "value"},
		{"Set a map's value", setAt("v.m[\"a\"]", member), "value"},
		{"Set a map, a key", setAt("v.k", edit.Source("{ common: 1 }")), "value"},
		{"Set a computed type", setAt("v.p", member), "value"},
		{"Set whole", setAt("v", edit.Source("{ b: common, w: rare, p: rare }")), "value"},
		{"Add", edit.Operation{Kind: edit.OpAdd, Path: "v.l", Value: member}, "value"},
		{"Insert", edit.Operation{Kind: edit.OpInsert, Path: "v.l", Value: member}, "value"},
		{"AddEntry, a value", addKeyAt("v.m", edit.Str("n"), member), "value"},
		{"AddEntry, a key", addKeyAt("v.k", member, edit.Int(2)), "value"},
		{"Rename a map entry", renameAt("v.k[rare]", member), besideAt(t, fs, "d/v.json", "\"k\": {\n    ", "common")},
	} {
		besideRefused(t, c.name, open(t, fs, nil, "", "d"), []edit.Operation{c.op}, c.want)
	}
}

// memberLiteralCase is an operation that applies, the line it writes, and the value then at path, the literal's text quoted.
type memberLiteralCase struct {
	name       string
	op         edit.Operation
	line       string
	path, want string
}

// DECISIONS 790, API.md E22, M1, M7: what a JSON source reads back as given applies: the literal, another member, a member whose
// string is no literal, a member the field has by default, left out; the Undo gives every value back.
func TestJSONMemberBesideLiteralKept(t *testing.T) {
	t.Parallel()
	member := edit.Member("common")
	memberLiteralRuns(t, "law/d/v.json", []memberLiteralCase{
		{"the literal", setAt("v.b", edit.Str("common")), "\"b\": \"common\"", "v.b", "\"common\""},
		{"another member", setAt("v.d", edit.Member("rare")), "\"d\": \"rare\"", "v.d", "rare"},
		{"a member of another string", setAt("v.w", member), "\"w\": \"c\"", "v.w", "common"},
		{"the default", setAt("v.d", member), "", "v.d", "common"},
		{"the literal, a map's key", addKeyAt("v.k", edit.Str("common"), edit.Int(2)), "\"common\": 2", "v.k", "{rare: 1, \"common\": 2}"},
		{"the literal, over a default", setAt("v.d", edit.Str("common")), "\"d\": \"common\"", "v.d", "\"common\""},
	})
}

// DECISIONS 790, TYPES.md 4.1, API.md M7, E22: in Canon a member is a word and the literal a string, so neither ever becomes the
// other, in a value, a list, a map, a key and a computed type; the Undo gives every value back.
func TestCanonMemberBesideLiteral(t *testing.T) {
	t.Parallel()
	member, lit := edit.Member("common"), edit.Str("common")
	memberLiteralRuns(t, "law/d/d.canon", []memberLiteralCase{
		{"the member", setAt("c.b", member), "  b: common\n", "c.b", "common"},
		{"the literal", setAt("c.b", lit), "  b: \"common\"\n", "c.b", "\"common\""},
		{"an optional's member", setAt("c.o", member), "  o: common\n", "c.o", "common"},
		{"both in a list", setAt("c.l", edit.List{lit, member}), "l: [\"common\", common]", "c.l", "[\"common\", common]"},
		{"a map's value", setAt("c.m[\"a\"]", member), "{ \"a\": common }", "c.m", "{\"a\": common}"},
		{"a member's key", addKeyAt("c.k", member, edit.Int(2)), "common: 2", "c.k", "{rare: 1, common: 2}"},
		{"a literal's key", addKeyAt("c.k", lit, edit.Int(2)), "\"common\": 2", "c.k", "{rare: 1, \"common\": 2}"},
		{"a key renamed to the member", renameAt("c.k[rare]", member), "k: { common: 1 }", "c.k", "{common: 1}"},
		{"a key renamed to the literal", renameAt("c.k[rare]", lit), "k: { \"common\": 1 }", "c.k", "{\"common\": 1}"},
		{"a computed type's member", setAt("c.p", member), "  p: common\n", "c.p", "common"},
		{"a computed type's literal", setAt("c.p", lit), "  p: \"common\"\n", "c.p", "\"common\""},
	})
}

// memberLiteralRuns applies each case's operation, then its Undo, reading both states afresh.
func memberLiteralRuns(t *testing.T, name string, cases []memberLiteralCase) {
	t.Helper()
	for _, c := range cases {
		fs := memberLiteralFS()
		_, after, ok := applyIn(t, c.name, fs, undoView{}, []edit.Operation{c.op})
		if !ok {
			continue
		}
		if !strings.Contains(fileText(after, name), c.line) {
			t.Errorf("DECISIONS 790, %s: %s is\n%s\nwant the text %s", c.name, name, fileText(after, name), c.line)
		}
		if got := memberLiteralValue(t, after, c.path); got != c.want {
			t.Errorf("DECISIONS 790, %s: %s reads %s, want %s", c.name, c.path, got, c.want)
		}
		undoIn(t, undoSpec{name: c.name, fsys: fs, ops: []edit.Operation{c.op}, views: [][]string{nil}, files: []string{name}})
	}
}

// memberLiteralValue is the value at path in fs, read afresh.
func memberLiteralValue(t *testing.T, fs mapFS, path string) string {
	t.Helper()
	p, err := edit.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := edit.Resolve(open(t, fs, nil, "", "d").snap, p)
	if err != nil || res.Target == nil {
		return "no value"
	}
	if s, isStr := res.Target.(*value.Str); isStr {
		return s.Quoted() // its Canon text is the bare one
	}
	return res.Target.CanonText()
}
