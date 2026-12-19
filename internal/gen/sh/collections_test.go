package shgen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/shell"
	"github.com/fantasim/canonlang/internal/value"
)

// collections is one let per collection of SH-11 but the table (flow, TestSampleFlowTable): maps keyed by String, Int and an enum, in insertion order; a keyed list with a none leaf; a sparse list; empty ones.
func collections() *ir.Package {
	color := newEnum("Color", "red=crimson", "blue")
	item := newRecord("Item", fld("id", tInt), fld("label", tString), fld("note", optOf(tString)))
	items := keyedListOf(item, "id")
	scores, byLevel, byColor := mapOf(tString, tInt), mapOf(tInt, tString), mapOf(color.typ(), tBool)
	opts, empty, nothing := listOf(optOf(tInt)), listOf(tString), mapOf(tString, tString)
	return pkg("a", nil,
		let("scores", scores, mapv(scores, str("b"), num(2), str("a"), num(1), str("it's"), num(3))),
		let("byLevel", byLevel, mapv(byLevel, num(10), str("x"))),
		let("byColor", byColor, mapv(byColor, color.m("blue"), boolean(false), color.m("red"), boolean(true))),
		let("items", items, list(items, item.entry(value.Key{I: 7, IsInt: true}, false, num(7), str("Sword"), none()),
			item.entry(value.Key{I: 9, IsInt: true}, false, num(9), str("Bow"), str("long")))),
		let("opts", opts, list(opts, num(1), none(), num(3))),
		let("empty", empty, list(empty)),
		let("nothing", nothing, mapv(nothing)))
}

// SH-07, SH-10, SH-11, SH-19, SH-20: _KEYS then one array per leaf; keys quoted as strings (an Int key, an enum's wire value); a none leaf or element left out, _LEN still counting it; empty collections declared empty.
func TestCollections(t *testing.T) {
	p := collections()
	got := generate(t, p, emit(p, ir.TargetBash, "a.sh", ""))
	want := lines(bashHeader, lintHeader,
		"unset SCORES_KEYS", "declare -ga SCORES_KEYS=()", "SCORES_KEYS[0]='b'", "SCORES_KEYS[1]='a'", "SCORES_KEYS[2]='it'\\''s'",
		"unset SCORES", "declare -gA SCORES=()", "SCORES['b']=2", "SCORES['a']=1", "SCORES['it'\\''s']=3",
		"unset BY_LEVEL_KEYS", "declare -ga BY_LEVEL_KEYS=()", "BY_LEVEL_KEYS[0]='10'",
		"unset BY_LEVEL", "declare -gA BY_LEVEL=()", "BY_LEVEL['10']='x'",
		"unset BY_COLOR_KEYS", "declare -ga BY_COLOR_KEYS=()", "BY_COLOR_KEYS[0]='blue'", "BY_COLOR_KEYS[1]='crimson'",
		"unset BY_COLOR", "declare -gA BY_COLOR=()", "BY_COLOR['blue']=false", "BY_COLOR['crimson']=true",
		"unset ITEMS_KEYS", "declare -ga ITEMS_KEYS=()", "ITEMS_KEYS[0]='7'", "ITEMS_KEYS[1]='9'",
		"unset ITEMS_ID", "declare -gA ITEMS_ID=()", "ITEMS_ID['7']=7", "ITEMS_ID['9']=9",
		"unset ITEMS_LABEL", "declare -gA ITEMS_LABEL=()", "ITEMS_LABEL['7']='Sword'", "ITEMS_LABEL['9']='Bow'",
		"unset ITEMS_NOTE", "declare -gA ITEMS_NOTE=()", "ITEMS_NOTE['9']='long'",
		"OPTS_LEN=3", "unset OPTS", "declare -ga OPTS=()", "OPTS[0]=1", "OPTS[2]=3",
		"EMPTY_LEN=0", "unset EMPTY", "declare -ga EMPTY=()",
		"unset NOTHING_KEYS", "declare -ga NOTHING_KEYS=()", "unset NOTHING", "declare -gA NOTHING=()")
	if got != want {
		t.Fatalf("a.sh:\n%s\nwant:\n%s", got, want)
	}
	assertVars(t, sourced(t, shell.Find(t).Bash, got), map[string]shell.Var{
		"SCORES_KEYS":   array(shell.KindIndexed, "0", "b", "1", "a", "2", "it's"),
		"SCORES":        array(shell.KindAssoc, "a", "1", "b", "2", "it's", "3"),
		"BY_LEVEL_KEYS": array(shell.KindIndexed, "0", "10"), "BY_LEVEL": array(shell.KindAssoc, "10", "x"),
		"BY_COLOR_KEYS": array(shell.KindIndexed, "0", "blue", "1", "crimson"),
		"BY_COLOR":      array(shell.KindAssoc, "blue", "false", "crimson", "true"),
		"ITEMS_KEYS":    array(shell.KindIndexed, "0", "7", "1", "9"),
		"ITEMS_ID":      array(shell.KindAssoc, "7", "7", "9", "9"),
		"ITEMS_LABEL":   array(shell.KindAssoc, "7", "Sword", "9", "Bow"),
		"ITEMS_NOTE":    array(shell.KindAssoc, "9", "long"),
		"OPTS_LEN":      scalar("3"), "OPTS": array(shell.KindIndexed, "0", "1", "2", "3"),
		"EMPTY_LEN": scalar("0"), "EMPTY": array(shell.KindIndexed),
		"NOTHING_KEYS": array(shell.KindIndexed), "NOTHING": array(shell.KindAssoc),
	})
}

// SH-12, SH-20: a table with no retired entry still declares _RETIRED, empty; a table of records nests a record leaf at N_A_B (SH-11).
func TestTableNoRetired(t *testing.T) {
	style := newRecord("Style", fld("bold", tBool))
	row := newRecord("Row", fld("label", tString), fld("style", style.typ()))
	tt := tableOf(row)
	p := pkg("a", nil, let("rows", tt, table(tt, row.entry(skey("x"), false, str("X"), style.rec(boolean(true))))))
	got := generate(t, p, emit(p, ir.TargetBash, "a.sh", ""))
	want := lines(bashHeader, lintHeader, "unset ROWS_KEYS", "declare -ga ROWS_KEYS=()", "ROWS_KEYS[0]='x'",
		"unset ROWS_LABEL", "declare -gA ROWS_LABEL=()", "ROWS_LABEL['x']='X'",
		"unset ROWS_STYLE_BOLD", "declare -gA ROWS_STYLE_BOLD=()", "ROWS_STYLE_BOLD['x']=true",
		"unset ROWS_RETIRED", "declare -gA ROWS_RETIRED=()")
	if got != want {
		t.Fatalf("a.sh:\n%s\nwant:\n%s", got, want)
	}
	assertVars(t, sourced(t, shell.Find(t).Bash, got), map[string]shell.Var{
		"ROWS_KEYS": array(shell.KindIndexed, "0", "x"), "ROWS_LABEL": array(shell.KindAssoc, "x", "X"),
		"ROWS_STYLE_BOLD": array(shell.KindAssoc, "x", "true"), "ROWS_RETIRED": array(shell.KindAssoc),
	})
}
