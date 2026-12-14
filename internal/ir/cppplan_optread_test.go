package ir_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

const (
	optReadDefines = "package a\n\n/// Words; the defines keep the names.\nenum Word @cpp(defines: \"\") {\n  /// Spelled like a plan name.\n  %s\n}\n\nemit cpp { out: \"@features/a\", namespace: \"a\", mode: types }\n"
	optReadThing   = "package b\n\n/// A thing.\nrecord Thing {\n%s  /// Its key.\n  a: Int%s\n}\n\n/// The things.\n%s\n\nemit cpp { out: \"@features/b\", namespace: \"b\", mode: %s }\nemit json { out: \"out/\" }\nemit bin { out: \"out/\" }\n"
	optReadList    = "let things: [Thing] keyed by a = [{ a: 1 }]"
	optReadTable   = "let things: table Thing = {\n  one { a: 1 }\n}"
	optReadCoded   = "let things: stable table Thing = {\n  one { a: 1 }\n}"
	optReadStable  = " @stable" // Thing.a is the code: things is a coded table
	optReadListRow = `[{ "a": 1 }]`
	optReadTabRow  = `{ "one": { "a": 1 } }`
	optReadNote    = "  /// Its note.\n  note: String?\n"
	optReadClean   = "0 errors"
	optReadDetail  = "detail"
)

// optReadE8005 is the code the findings of a row hold.
var optReadE8005 = "[" + string(diag.E8005.Def().Code) + "]"

// optReadRow is a define of a package b does not read (or a getter override) against b's record Thing in a mode: want is the text the findings hold.
type optReadRow struct {
	name, define, optional, override, mode, want string
	table, coded                                 bool
}

// optReadRows are CODEGEN.md §7.2 and §7.9's names of a class's optional storage and of a data emit's readers (ADR-0028 §6.4, §6.6; DECISIONS 566): reserved only in a class that stores an optional, the readers' only in a data emit.
var optReadRows = []optReadRow{
	{"opt is a plan name of a class that stores an optional", "opt", optReadNote, "", "baked", optReadE8005, false, false},
	{"opt_t too", "opt_t", optReadNote, "", "types", optReadE8005, false, false},
	{"presence too", ir.CppPresenceMember, optReadNote, "", "baked", optReadE8005, false, false},
	{"get_<f> is built on the field's Canon name", ir.CppGetPrefix + "note", optReadNote, "", "baked", optReadE8005, false, false},
	{"set_<f> too", ir.CppSetPrefix + "note", optReadNote, "", "baked", optReadE8005, false, false},
	{"a class with no optional declares none of them (opt)", "opt", "", "", "baked", optReadClean, false, false},
	{"a class with no optional declares none of them (get_<f>)", "get_a", "", "", "baked", optReadClean, false, false},
	{"a getter named opt of a class without an optional is accepted", "zzfree", "", ` @cpp(name: "opt")`, "baked", optReadClean, false, false},
	{"a class holding only a boxed optional gets no opt", ir.CppOptMember, "  /// Next.\n  next: Thing?\n", "", "baked", optReadClean, false, false},
	{"a class holding only a Never? field gets no opt", ir.CppOptMember, "  /// Gone.\n  gone: Never?\n", "", "baked", optReadClean, false, false},
	{"a class holding only a lookup fn gets no opt", ir.CppOptMember, "  /// Pick.\n  export fn pick(self, b: Bool) -> Int? { return if b { a } else { none } }\n", "", "baked", optReadClean, false, false},
	{"a precomputed optional result is stored in opt_t", ir.CppOptMember, "  /// Half.\n  export fn half(self) -> Int? { return a }\n", "", "baked", optReadE8005, false, false},
	{"<T>ReadState is no name of a baked emit", "Thing" + ir.CppReadState, "", "", "baked", optReadClean, false, false},
	{"<T>ReadState is no name of a types emit", "Thing" + ir.CppReadState, "", "", "types", optReadClean, false, false},
	{"k<T>MinRow is no name of a baked emit", "kThing" + ir.CppMinRow, "", "", "baked", optReadClean, false, false},
	{"Open<V> is a plan name of a data emit", "OpenThings", "", "", "data", optReadE8005, false, false},
	{"Open<V> is no name of a baked emit", "OpenThings", "", "", "baked", optReadClean, false, false},
	{"Read<T> is a plan name of a data emit", "ReadThing", "", "", "data", optReadE8005, false, false},
	{"Read<T><N> is judged by its pattern in a data emit", "ReadThing7", "", "", "data", optReadE8005, false, false},
	{"Read<T> is no name of a types emit", "ReadThing", "", "", "types", optReadClean, false, false},
	{"<T>ReadState is a plan name of a data emit", "Thing" + ir.CppReadState, "", "", "data", optReadE8005, false, false},
	{"k<T>MinRow is a plan name of a data emit", "kThing" + ir.CppMinRow, "", "", "data", optReadE8005, false, false},
	{"k<V>AllocPerByte is a plan name of a data emit", "kThings" + ir.CppAllocPerByte, "", "", "data", optReadE8005, false, false},
	{"k<V>AllocPerByte is no name of a baked emit", "kThings" + ir.CppAllocPerByte, "", "", "baked", optReadClean, false, false},
	{"order_ is a plan name of a data container", "order_", "", "", "data", optReadE8005, false, false},
	{"rowOf_ is a plan name of a data coded table", ir.CppRowOfMember, "", optReadStable, "data", optReadE8005, true, true},
	{"rowOf_ is no name of a data table without a code (DECISIONS 619)", ir.CppRowOfMember, "", "", "data", optReadClean, true, false},
	{"rowOf_ is no name of a data keyed list", ir.CppRowOfMember, "", "", "data", optReadClean, false, false},
	{"order_ is no name of a baked container", "order_", "", "", "baked", optReadClean, false, false},
}

// TestOptionalAndReaderNames is E8005 for the names of CODEGEN.md §7.2's optional storage and §7.6's readers, judged by §7.9's foreign-define rule where the class or the emit declares them.
func TestOptionalAndReaderNames(t *testing.T) {
	for _, r := range optReadRows {
		t.Run(r.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte(strings.Replace(optReadDefines, "%s", r.define, 1)))
			value, rows := optReadList, optReadListRow
			if r.table {
				value, rows = optReadTable, optReadTabRow
			}
			if r.coded {
				value = optReadCoded
			}
			thing := optReadThing
			for _, part := range []string{r.optional, r.override, value, r.mode} {
				thing = strings.Replace(thing, "%s", part, 1)
			}
			w.add(t, "b/b.canon", []byte(thing))
			w.add(t, "b.things.json", []byte(rows))
			w.build(t)
			if out := w.findings(t); !strings.Contains(out, r.want) {
				t.Errorf("findings lack %q:\n%s", r.want, out)
			}
		})
	}
}

// optReadUnwritten is want less each <T>ReadState, and each of its members, gen/cpp does not write: the plan reserves one for every record and case a data emit reads, whose reader keeps a state for a bit area, for judgements, or once it is cut, which its width decides (CODEGEN.md §2.11, §7.6, §7.9). Every other name of the readers is compared whole.
func optReadUnwritten(want, generated map[string]map[string]bool) map[string]map[string]bool {
	out := maps.Clone(want)
	for scope, names := range want { //canon:unordered each scope alone
		var drop []string
		for n := range names { //canon:unordered a set
			state := strings.HasSuffix(scope, ir.CppReadState) || scope == optReadDetail && strings.HasSuffix(n, ir.CppReadState)
			if state && !generated[scope][n] {
				drop = append(drop, n)
			}
		}
		out[scope] = withoutNames(names, drop)
	}
	return out
}
