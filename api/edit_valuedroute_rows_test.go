package canon_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// vrFix is DECISIONS 570's way out of a Remove whose Undo the let's @files template could not place.
const vrFix = "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path"

// vrWant is a NotEditable refusal: its reason and its way out.
type vrWant struct {
	reason canon.Reason
	way    string
}

// vrRefused fails the test unless op on law, with AllowErrors and without, is NotEditable as want,
// naming the op and its path, and writes nothing.
func vrRefused(t *testing.T, why string, law map[string]string, op canon.Op, want vrWant) {
	t.Helper()
	for _, allow := range []bool{false, true} {
		p, m := openEdit(t, law)
		before := pfTree(m)
		res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: allow, Ops: []canon.Op{op}})
		ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable)
		if !ok || ne.Reason != want.reason || ne.Detail != want.way || ne.Path != op.Path || res != nil && res.Applied {
			t.Errorf("%s: %s %s, AllowErrors %v: %+v, %v; want NotEditable %s %q", why, op.Kind, op.Path, allow, res, err, want.reason, want.way)
		}
		sameTree(t, why+": nothing written", m, before)
	}
}

// vrHeldKey fails the test unless the Remove of path on law, with AllowErrors and without, applies,
// leaving the files of want (nil for a file removed), and its Undo holds no inverse: a key E7114
// refuses holds its entry in no table, so its old value is held in error (API.md E22; DECISIONS 508, 591).
func vrHeldKey(t *testing.T, why string, law map[string]string, path string, want map[string]*string) {
	t.Helper()
	for _, allow := range []bool{false, true} {
		p, m := openEdit(t, law)
		after := pfTree(m)
		for _, name := range slices.Sorted(maps.Keys(want)) {
			if delete(after, "/law/"+name); want[name] != nil {
				after["/law/"+name] = *want[name]
			}
		}
		res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: allow, Ops: []canon.Op{canon.Remove(path)}})
		if err != nil || !res.Applied || len(res.Undo) != 0 {
			t.Errorf("%s: Remove %s, AllowErrors %v: %+v, %v; want it applied, no inverse", why, path, allow, res, err)
		}
		sameTree(t, why+": the Remove", m, after)
	}
}

// vrKeyed is package d whose keyed list of K the let line reads, its files given.
func vrKeyed(let string, files map[string]string) map[string]string {
	return drSrc(drKRec+let+"\n", files)
}

// vrKFile is the file of K keyed k, v given.
func vrKFile(k, v string) string { return "{\n  \"k\": " + vrQuote(k) + ",\n  \"v\": " + v + "\n}\n" }

// API.md E22, E23, 6.2, N4, W5; DECISIONS 508, 591: a table key the load refuses (a member, a stem)
// holds its entry in no table: its Remove deletes it, its Undo leaving the inverse out; such a key's
// AddEntry is ErrBadValue with its way out; a keyed list's key no path holds is N4's `order`, @files.
func TestEditValuedNonWordKey(t *testing.T) {
	aOnly := "{\n  \"a\": {\n    \"v\": 1\n  }\n}\n"
	for _, key := range []string{"a/b", "é", "a b", "12"} {
		file := drSrc(dirRecord+"let ts: table T = load(\"fl.json\")\n", map[string]string{"d/fl.json": "{\n  \"a\": {\n    \"v\": 1\n  },\n  " + vrQuote(key) + ": {\n    \"v\": 2\n  }\n}\n"})
		vrHeldKey(t, "DECISIONS 591, a single file, key "+key, file, "d:ts["+vrQuote(key)+"]", map[string]*string{"d/fl.json": &aOnly})
	}
	for _, stem := range []string{"é", "a b", "12"} {
		dir := drLaw("let ts: table T = load.dir(\"ts/*.json\")", map[string]string{"d/ts/a.json": dirValid, "d/ts/" + stem + ".json": dirValid})
		vrHeldKey(t, "DECISIONS 591, a load.dir, stem "+stem, dir, "d:ts["+vrQuote(stem)+"]", map[string]*string{"d/ts/" + stem + ".json": nil})
	}
	valued := drLaw("let ts: table T = load.dir(\"ts/*.json\")", map[string]string{"d/ts/a.json": dirValid})
	for _, key := range []string{"é", "a b"} {
		p, m := openEdit(t, valued)
		before := pfTree(m)
		_, err := p.Edit(context.Background(), canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.AddEntry("d:ts", canon.Key(key), canon.Obj{"v": canon.Int(7)})}})
		if ve, ok := isErr[*canon.ValueError](err, canon.ErrBadValue); !ok || ve.Detail != "a table key is a name: choose one" {
			t.Errorf("API.md 6.2, AddEntry %q: %v; want ErrBadValue, a table key is a name: choose one", key, err)
		}
		sameTree(t, "API.md 6.2: nothing written", m, before)
	}
	for _, key := range []string{"a/b", ".a", "", `a\b`} {
		law := vrKeyed("let ks: [K] keyed by k = load.dir(\"ks/*.json\")", map[string]string{"d/ks/a.json": vrKFile("a", "1"), "d/ks/p9.json": vrKFile(key, "9")})
		vrRefused(t, "API.md N4, keyed by "+vrQuote(key), law, canon.Remove("d:ks["+vrQuote(key)+"]"), vrWant{canon.ReasonOrder, drWay})
	}
	followed := vrKeyed("@files(\"ks/p{v}.json\")\nlet ks: [K] keyed by k = load.dir(\"ks/*.json\")", map[string]string{"d/ks/p1.json": vrKFile("a", "1"), "d/ks/p9.json": vrKFile("a/b", "9")})
	drRoundTrip(t, "API.md W5, the way out followed", followed, canon.Remove(`d:ks["a/b"]`), false)
}

// API.md 7.2, N4, N11 (defect b): a glob whose last segment's extension is no `.json` matches no file
// an edit writes, so an AddEntry or an Add into it is NotEditable `format`, as each of its elements
// is, never ErrInternal; a template naming such a file too.
func TestEditDirUpperExt(t *testing.T) {
	table := drLaw("let ts: table T = load.dir(\"ts/*.JSON\")", map[string]string{"d/ts/a.JSON": dirValid})
	vrRefused(t, "API.md 7.2, a table", table, canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), vrWant{canon.ReasonFormat, ""})
	add := canon.Add("d:ks", canon.Obj{"k": canon.Str("c"), "v": canon.Int(7)})
	for _, ann := range []string{"", "@files(\"ks/{id}.JSON\")\n"} {
		keyed := vrKeyed(ann+"let ks: [K] keyed by k = load.dir(\"ks/*.JSON\")", map[string]string{"d/ks/a.JSON": vrKFile("a", "1")})
		vrRefused(t, "API.md 7.2, a keyed list "+ann, keyed, add, vrWant{canon.ReasonFormat, ""})
	}
}

// API.md N4, E22, E23 (defect c): a glob with no extension places a new element at <key>.json, which
// it matches: a Remove, an AddEntry and an Add apply and their Undo gives every byte back.
func TestEditDirNoExt(t *testing.T) {
	table := drLaw("let ts: table T = load.dir(\"ts/*\")", map[string]string{"d/ts/a.json": dirValid, "d/ts/b.json": dirGood})
	drRoundTrip(t, "API.md N4, a table's Remove", table, canon.Remove("d:ts.a"), false)
	drRoundTrip(t, "API.md N4, a table's AddEntry", table, canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), false)
	p, m := openEdit(t, table)
	if _, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)})}}); err != nil || pfTree(m)["/law/d/ts/c.json"] == "" {
		t.Errorf("API.md N4: AddEntry c: %v, want d/ts/c.json written", err)
	}
	keyed := vrKeyed("let ks: [K] keyed by k = load.dir(\"ks/*\")", map[string]string{"d/ks/a.json": vrKFile("a", "1")})
	drRoundTrip(t, "API.md N4, a keyed list's Remove", keyed, canon.Remove("d:ks[a]"), false)
	drRoundTrip(t, "API.md N4, a keyed list's Add", keyed, canon.Add("d:ks", canon.Obj{"k": canon.Str("c"), "v": canon.Int(7)}), false)
}

// vrPathOrderWay is DECISIONS 591's Detail of a Remove whose Undo would re-add its element at another
// place in its files' path order: there is no way out through the API, and why.
const vrPathOrderWay = "none through the API: a load.dir orders its elements by their files' paths, and the Undo would re-add this one at another place"

// API.md N4, E22, E23; DECISIONS 591: a keyed element whose file its key does not name, re-added at
// another place (WIRE.md 6.5 order), is `order` with vrPathOrderWay, with @files or not; re-added where it keeps its place,
// the Remove applies and its Undo re-creates the file there, the value and order back (E22, a pin).
func TestEditDirStemsDiffer(t *testing.T) {
	moved := map[string]string{"d/ks/p.json": vrKFile("z", "1"), "d/ks/q.json": vrKFile("a", "2")}
	kept := map[string]string{"d/ks/p.json": vrKFile("a", "1"), "d/ks/q.json": vrKFile("z", "2")}
	for _, ann := range []string{"", "@files(\"ks/{id}.json\")\n"} {
		let := ann + "let ks: [K] keyed by k = load.dir(\"ks/*.json\")"
		for _, path := range []string{"d:ks[z]", "d:ks[a]"} {
			vrRefused(t, "API.md E22, "+ann+path, vrKeyed(let, moved), canon.Remove(path), vrWant{canon.ReasonOrder, vrPathOrderWay})
		}
		p, m := openEdit(t, vrKeyed(let, kept))
		before := vrValue(p, "d:ks")
		res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Remove("d:ks[a]")}})
		if err != nil {
			t.Fatalf("API.md E22, %s: Remove d:ks[a]: %v", ann, err)
		}
		if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil || vrValue(p, "d:ks") != before || pfTree(m)["/law/d/ks/a.json"] != vrKFile("a", "1") {
			t.Errorf("API.md E22, %s: the Undo %v: %v; value %s, was %s", ann, res.Undo, err, vrValue(p, "d:ks"), before)
		}
	}
}

// vrGlobWay, vrStemWay, vrRenameWay and vrOneFileWay are DECISIONS 591's ways out: of a template placing
// a new file outside the glob; of a table template whose file is not named by `{id}`; of a Rename to a
// key whose file the glob misses; of a new element N1 would file beside a single-file load.
const (
	vrGlobWay    = "make the template's paths match the glob"
	vrStemWay    = "name the file {id}.json in the template"
	vrRenameWay  = "choose a key whose file the glob reads, or widen the glob"
	vrOneFileWay = "remove @files from the let: a single-file load holds every element in its one file"
)

// vrTableAt is package d whose table of T a load.dir of glob reads, placed by the template tpl, its
// files given.
func vrTableAt(tpl, glob string, files map[string]string) map[string]string {
	return drLaw("@files(\""+tpl+"\")\nlet ts: table T = load.dir(\""+glob+"\")", files)
}

// API.md N1, N2, N4, E11, E23; DECISIONS 583, 591: a new file the load would not read is `order`, for
// the op and a Remove whose Undo would add it, with a value and without; its way out, where one alone
// works, followed, makes the same op pass. A table's file is named by its key (WIRE.md 6.5).
func TestEditFilesOutside(t *testing.T) {
	entry := canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)})
	a := map[string]string{"d/ts/a.json": dirValid}
	vrRefused(t, "API.md N4, a table key whose file the glob misses", vrTableAt("ts/{id}.json", "ts/[ab]*.json", a), entry, vrWant{canon.ReasonOrder, ""})
	vrRefused(t, "WIRE.md 6.5, a table template not naming the file {id}.json", vrTableAt("ts/p{id}.json", "ts/*.json", a), entry, vrWant{canon.ReasonOrder, vrStemWay})
	drRoundTrip(t, "DECISIONS 591, the stem way followed", vrTableAt("ts/{id}.json", "ts/*.json", a), entry, false)
	pa := map[string]string{"d/ts/pa.json": dirValid}
	vrRefused(t, "API.md E23, a Remove re-added at a stem not its key", vrTableAt("ts/p{id}.json", "ts/*.json", pa), canon.Remove("d:ts.pa"), vrWant{canon.ReasonOrder, vrStemWay})
	drRoundTrip(t, "DECISIONS 591, the stem way followed, Remove", vrTableAt("ts/{id}.json", "ts/*.json", pa), canon.Remove("d:ts.pa"), false)
	vrRefused(t, "API.md N2, a table template outside the glob", vrTableAt("other/{id}.json", "ts/*.json", a), entry, vrWant{canon.ReasonOrder, vrGlobWay})
	keyedLaw := func(tpl string) map[string]string {
		return vrKeyed("@files(\""+tpl+"\")\nlet ks: [K] keyed by k = load.dir(\"ks/[ab]*.json\")", map[string]string{"d/ks/a.json": vrKFile("a", "1")})
	}
	add := canon.Add("d:ks", canon.Obj{"k": canon.Str("c"), "v": canon.Int(7)})
	vrRefused(t, "API.md N2, a keyed list's template outside the glob", keyedLaw("ks/{id}.json"), add, vrWant{canon.ReasonOrder, vrGlobWay})
	drRoundTrip(t, "DECISIONS 591, the glob way followed", keyedLaw("ks/a{id}.json"), add, false)
	vrRefused(t, "API.md E11, a keyed element renamed outside the glob", keyedLaw("ks/{id}.json"), canon.Rename("d:ks[a]", canon.Key("c")), vrWant{canon.ReasonOrder, vrRenameWay})
	plainSet := drLaw("let ts: table T = load.dir(\"ts/[ab]*.json\")", a)
	vrRefused(t, "API.md E11, a table entry renamed outside the glob", plainSet, canon.Rename("d:ts.a", canon.Key("c")), vrWant{canon.ReasonOrder, vrRenameWay})
	single := drLaw("@files(\"ts/{id}.json\")\nlet ts: table T = load(\"fl.json\")", map[string]string{"d/fl.json": "{\n  \"a\": {\n    \"v\": 1\n  }\n}\n"})
	vrRefused(t, "API.md N1, a single file", single, entry, vrWant{canon.ReasonOrder, vrOneFileWay})
	vrRefused(t, "API.md N1, a single file's Remove", single, canon.Remove("d:ts.a"), vrWant{canon.ReasonOrder, vrOneFileWay})
	poisoned := maps.Clone(single)
	poisoned["d/fl.json"] = pfBad
	vrRefused(t, "API.md N1, a single file with no value", poisoned, entry, vrWant{canon.ReasonOrder, vrOneFileWay})
	vrRefused(t, "API.md N1, a single file with no value, Remove", poisoned, canon.Remove("d:ts.a"), vrWant{canon.ReasonOrder, vrOneFileWay})
}

// vrKinded is package d whose table of T, kind an optional String, a `ts/**/*.json` walk reads, placed
// by the template `ts/{kind}/{id}.json`: a without a kind in ts/a.json, b of kind x.
func vrKinded() map[string]string {
	src := "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// Kind.\n  kind: String?\n  /// V.\n  v: Int\n}\n\n/// Ts.\n" +
		"@files(\"ts/{kind}/{id}.json\")\nlet ts: table T = load.dir(\"ts/**/*.json\")\n"
	return drSrc(src, map[string]string{"d/ts/a.json": "{\n  \"v\": 1\n}\n", "d/ts/x/b.json": "{\n  \"kind\": \"x\",\n  \"v\": 2\n}\n"})
}

// API.md N2, W5; DECISIONS 570 (defect f): a Remove whose Undo the template could not place (its kind
// none) is `order` with 570's way out, AllowErrors or not; followed, the kind set, the same Remove
// applies and its Undo gives the value back.
func TestEditFilesNone(t *testing.T) {
	vrRefused(t, "DECISIONS 570", vrKinded(), canon.Remove("d:ts.a"), vrWant{canon.ReasonOrder, vrFix})
	p, _ := openEdit(t, vrKinded())
	set, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Set("d:ts.a.kind", canon.Str("x"))}})
	if err != nil {
		t.Fatalf("DECISIONS 570: Set d:ts.a.kind: %v", err)
	}
	before := vrValue(p, "d:ts")
	res, err := p.Edit(context.Background(), canon.Edit{Base: set.Revision, Ops: []canon.Op{canon.Remove("d:ts.a")}})
	if err != nil {
		t.Fatalf("DECISIONS 570, the way out followed: Remove d:ts.a: %v", err)
	}
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil || vrValue(p, "d:ts") != before {
		t.Errorf("API.md E22: the Undo %v: %v; value %s, was %s", res.Undo, err, vrValue(p, "d:ts"), before)
	}
}
