package shgen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/shell"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// refsByEnum is `enum Color { red = "crimson", blue }`, `record Item { kind: Color; label: String }`, `let items: [Item] keyed by kind`, a ref into items, a map keyed by such refs and a list keyed by a ref field.
func refsByEnum() *ir.Package {
	color := newEnum("Color", "red=crimson", "blue")
	item := newRecord("Item", fld("kind", color.typ()), fld("label", tString))
	items := keyedListOf(item, "kind")
	coll := &types.Collection{Kind: types.CollLet, Pkg: fixturePkg, Name: "items", Elem: item.t, KeyedBy: item.t.Fields[0]}
	toItem := ftype{&types.RefType{Target: coll}, ir.TypeRef{Kind: types.Ref}}
	refTo := func(member string) *value.Ref { return &value.Ref{T: toItem.t, Key: value.Key{S: member}} }
	note := newRecord("Note", fld("item", toItem), fld("text", tString))
	notes := keyedListOf(note, "item")
	counts := mapOf(toItem, tInt)
	return pkg("a", nil,
		let("items", items, list(items, item.entry(skey("red"), false, color.m("red"), str("R")),
			item.entry(skey("blue"), false, color.m("blue"), str("B")))),
		let("fav", toItem, refTo("red")),
		let("counts", counts, mapv(counts, refTo("red"), num(3))),
		let("notes", notes, list(notes, note.entry(skey("red"), false, refTo("red"), str("n")))))
}

// SH-09, SH-11, DECISIONS 456: a ref, a ref map key and a list keyed by a ref field are written as the key chain's leaf wire text (the member's wire value, crimson), as the list's own _KEYS writes it, never the member's name.
func TestRefKeyChainWireText(t *testing.T) {
	p := refsByEnum()
	got := generate(t, p, emit(p, ir.TargetBash, "a.sh", ""))
	want := lines(bashHeader, lintHeader,
		"unset ITEMS_KEYS", "declare -ga ITEMS_KEYS=()", "ITEMS_KEYS[0]='crimson'", "ITEMS_KEYS[1]='blue'",
		"unset ITEMS_KIND", "declare -gA ITEMS_KIND=()", "ITEMS_KIND['crimson']='crimson'", "ITEMS_KIND['blue']='blue'",
		"unset ITEMS_LABEL", "declare -gA ITEMS_LABEL=()", "ITEMS_LABEL['crimson']='R'", "ITEMS_LABEL['blue']='B'",
		"FAV='crimson'",
		"unset COUNTS_KEYS", "declare -ga COUNTS_KEYS=()", "COUNTS_KEYS[0]='crimson'",
		"unset COUNTS", "declare -gA COUNTS=()", "COUNTS['crimson']=3",
		"unset NOTES_KEYS", "declare -ga NOTES_KEYS=()", "NOTES_KEYS[0]='crimson'",
		"unset NOTES_ITEM", "declare -gA NOTES_ITEM=()", "NOTES_ITEM['crimson']='crimson'",
		"unset NOTES_TEXT", "declare -gA NOTES_TEXT=()", "NOTES_TEXT['crimson']='n'")
	if got != want {
		t.Errorf("a.sh:\n%s\nwant:\n%s", got, want)
	}
	res := sourced(t, shell.Find(t).Bash, got)
	keys := res.Vars["ITEMS_KEYS"]
	if len(keys.Elems) == 0 || res.Vars["FAV"].Value != keys.Elems[0].Value {
		t.Errorf("FAV = %q, ITEMS_KEYS = %+v: a ref names its entry as _KEYS does", res.Vars["FAV"].Value, keys.Elems)
	}
	if c := res.Vars["COUNTS_KEYS"]; len(c.Elems) != 1 || c.Elems[0].Value != keys.Elems[0].Value {
		t.Errorf("COUNTS_KEYS = %+v, want ITEMS_KEYS[0]", c.Elems)
	}
}
