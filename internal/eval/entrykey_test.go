package eval_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/value"
)

// entryKeyDecls is what the elements of TestEntryKeyParity are typed by.
const entryKeyDecls = `
enum Tone { calm, loud }

enum Grade { low, high }

type Aim(t: Tone) = match t {
  calm => Int
  loud => String
}

type Named(t: Tone) = match t {
  calm => Grade
  loud => ref nodes
}

record Node {
  code: String
  w: Int = 7
}

record Sub(t: Tone) {
  loudly: Bool = t == loud
}

record Deep(t: Tone) {
  aim: Aim(t)
  n: Int = 0
}

record Slot {
  s: String
}

record ByText {
  id: String where it != "no"
  label: String = id
  n: Int = 0
}

record ByTone {
  tone: Tone
  loudly: Bool = tone == loud
  n: Int = 0
}

record ByInt {
  id: Int(1..)
  twice: Int = id * 2
}

record Refused {
  id: Int where it != 0
  share: Int = 100 / id
}

record ByRef {
  to: ref nodes
  w: Int = to.w
  same: ref nodes = to
}

record Chain {
  id: String
  label: String = id
  title: String = "The {label}"
  whole: [String] = [id, label, title]
}

record Aimed {
  tone: Tone
  aim: Aim(tone)
  named: Named(tone)?
  aims: [Aim(tone)] = []
}

record Applied {
  tone: Tone
  sub: Sub(tone) = {}
}

record Held {
  tone: Tone
  deep: Deep(tone)
  all: [Deep(tone)] = []
}

record Last {
  n: Int = 1
  m: Int = n + 1
  id: String
}

record Own {
  id: String = "unnamed"
  label: String = id
}

record Checked {
  id: String
  label: String = id
  check label != "bad" else "label {label} of {id}"
}

record Reads {
  id: String where xs.len() < 10
  n: Int = 0
}

record ReadsLet {
  id: String where size < 10
  n: Int = 0
}

record ReadsFn {
  id: String where few()
  n: Int = 0
}

let size: Int = xs.len()

fn few() -> Bool {
  return xs.len() < 10
}

record Slots {
  slots: [Slot] keyed by s = [{ s: "a" }, { s: "b" }]
  pick: ref Slot
  also: ref Slot = pick
}

let nodes: [Node] keyed by code = [{ code: "one", w: 3 }, { code: "two" }]
`

// entryKeyCase is an element of record rec: its key field, the key as an `entry` names it and as a
// literal writes it, the other fields, and the line of an active layer on the element, if any.
type entryKeyCase struct{ name, rec, field, word, lit, body, line string }

var entryKeyCases = []entryKeyCase{
	{"a default reading a String key", "ByText", "id", "axe", `"axe"`, "", ""},
	{"a written field beside it", "ByText", "id", "axe", `"axe"`, "n: 4", ""},
	{"the default given", "ByText", "id", "axe", `"axe"`, `label: "x"`, ""},
	{"a key its where refuses", "ByText", "id", "no", `"no"`, "", ""},
	{"an enum key", "ByTone", "tone", "loud", "loud", "", ""},
	{"an integer key", "ByInt", "id", "21", "21", "", ""},
	{"an integer key out of its range", "ByInt", "id", "0", "0", "", ""},
	{"a default failing on a refused key", "Refused", "id", "0", "0", "", ""},
	{"a ref key", "ByRef", "to", "one", "one", "", ""},
	{"a default reading a default", "Chain", "id", "axe", `"axe"`, "", ""},
	{"a default reading a written field", "Chain", "id", "axe", `"axe"`, `label: "x"`, ""},
	{"a dependent field, an Int", "Aimed", "tone", "calm", "calm", "aim: 3, named: high, aims: [1, 2]", ""},
	{"a dependent field, a String", "Aimed", "tone", "loud", "loud", `aim: "x", named: two`, ""},
	{"a dependent field of another arm", "Aimed", "tone", "loud", "loud", "aim: 3", ""},
	{"an applied record", "Applied", "tone", "loud", "loud", "", ""},
	{"a written applied record", "Held", "tone", "loud", "loud", `deep: { aim: "x", n: 1 }, all: [{ aim: "y" }]`, ""},
	{"a written applied record of another arm", "Held", "tone", "loud", "loud", "deep: { aim: 3 }", ""},
	{"the key declared last", "Last", "id", "axe", `"axe"`, "", ""},
	{"a key with its own default", "Own", "id", "axe", `"axe"`, "", ""},
	{"a check reading both", "Checked", "id", "bad", `"bad"`, "", ""},
	{"a key into the element's own list", "Slots", "pick", "b", "b", "", ""},
	{"a key whose where reads the list", "Reads", "id", "ab", `"ab"`, "n: 1", ""},
	{"a key whose where reads it through a let", "ReadsLet", "id", "ab", `"ab"`, "n: 1", ""},
	{"a key whose where reads it through a function", "ReadsFn", "id", "ab", `"ab"`, "n: 1", ""},
	{"a layer on another field", "ByText", "id", "axe", `"axe"`, "", "[axe].n: 4"},
	{"a layer on a field read beside the key", "Chain", "id", "axe", `"axe"`, "", `[axe].label: "y"`},
	{"a layer replacing the element", "Chain", "id", "axe", `"axe"`, `label: "x"`, `[axe]: { id: "axe" }`},
}

// entryKeyProgram is a program whose list xs holds the element of case i of entryKeyCases, inline
// or declared by an `entry` file, and the case's layer.
func entryKeyProgram(t *testing.T, i int, declared bool) *program {
	t.Helper()
	c := entryKeyCases[i]
	inline, entry := "{ "+strings.Trim(c.field+": "+c.lit+", "+c.body, ", ")+" }", ""
	if declared {
		inline, entry = "", "\nentry xs."+c.word+" { "+c.body+" }\n"
	}
	layer := "package a\nlayer dev\n"
	if c.line != "" {
		layer += "\namend xs {\n  " + c.line + "\n}\n"
	}
	list := "\nlet xs: [" + c.rec + "] keyed by " + c.field + " = [" + inline + "]\n"
	return parseFiles(t, []string{"a/a.canon", "a/dev.canon", "a/x.canon"},
		[][]byte{[]byte("package a\n" + entryKeyDecls + list), []byte(layer), []byte("package a\n" + entry)})
}

// TYPES.md 9.3, EVALUATION.md 2.2: a keyed list's `entry` holds what the element written inline
// holds: its key has its value first, so defaults, dependent types and checks read it.
func TestEntryKeyParity(t *testing.T) {
	opt := eval.Options{Layers: []string{"dev"}}
	for i, c := range entryKeyCases {
		t.Run(c.name, func(t *testing.T) {
			var got [2]string
			for j, declared := range []bool{false, true} {
				b := runBuild(t, entryKeyProgram(t, i, declared), opt)
				got[j] = elementText(b.values[eval.Root{Pkg: "a", Name: "xs"}]) + "\n" + errorsOf(b)
			}
			if got[1] != got[0] {
				t.Errorf("as an entry:\n%s\ninline:\n%s", got[1], got[0])
			}
			twice(t, c.name, checkOnce(t, entryKeyProgram(t, i, true), opt)) // a replayed entry too (IMPLEMENTATION-PLAN 7.6)
		})
	}
}

// EVALUATION.md 2.1, 4.3, TYPES.md 11.1 (DECISIONS 768): the one error of an entry whose key or
// field its type refuses, or whose key's where reads the list, and its place.
func TestEntryKeyRefused(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"a default failing on a refused key", "error[" + string(diag.E3206.Def().Code) + "]  a/x.canon:3:10\n  xs[0].id: 0 fails where it != 0\n"},
		{"a written applied record of another arm", "error[" + string(diag.E3802.Def().Code) + "]  a/x.canon:3:30\n  xs[loud].deep.aim: "},
		{"a key whose where reads the list", "  xs[ab].id: cycle between values: xs -> xs\n"},
		{"a key whose where reads it through a let", "  xs[ab].id: cycle between values: size -> xs -> size\n"},
		{"a key whose where reads it through a function", "  xs[ab].id: cycle between values: xs -> xs\n"},
	} {
		i := slices.IndexFunc(entryKeyCases, func(k entryKeyCase) bool { return k.name == c.name })
		out := runBuild(t, entryKeyProgram(t, i, true), eval.Options{}).findings(t)
		if !strings.Contains(out, c.want) || !strings.Contains(out, "\n1 error, ") {
			t.Errorf("%s: findings:\n%s\nwant only the error:\n%s", c.name, out, c.want)
		}
	}
}

// errorsOf are the messages of the errors of package a, their places left out.
func errorsOf(b *build) string {
	var out []string
	for _, f := range b.bags["a"].Findings() {
		if f.Code[0] == 'E' || f.Code[0] == 'C' {
			out = append(out, string(f.Code)+" "+f.Message)
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

// elementText is v with what CanonText leaves out: each record's Set bits and identity, each
// scalar's type, each field's kind of provenance.
func elementText(v value.Value) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case *value.List:
		var out []string
		for _, e := range x.Elems {
			out = append(out, elementText(e))
		}
		return "[" + strings.Join(out, ", ") + "]"
	case *value.Record:
		id := "-"
		if x.Ident != nil {
			id = x.Ident.Key.Text()
		}
		out := []string{fmt.Sprintf("%s#%s%v", x.T, id, x.Set)}
		for _, f := range x.Fields {
			out = append(out, elementText(f))
		}
		return "{" + strings.Join(out, ", ") + "}"
	case *value.Ref:
		return fmt.Sprintf("%s->%s owned %t %v", x.T, x.Key.Text(), x.Owner != nil, x.Prov().Kind)
	}
	return fmt.Sprintf("%T %s: %s %v", v, v.CanonText(), v.Type(), v.Prov().Kind)
}
