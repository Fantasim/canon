package canon_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// vrKeys are the key classes the sweep tries (API.md 6.1, N2, N4): a word, keys that are no word
// (a space, a letter past ASCII, digits, a backslash, a control character), the empty key and
// path-like keys.
var vrKeys = []string{"e", "a b", "é", "12", `a\b`, "a\x01b", "", "a/b", ".a"}

// vrRoot is a root shape of the sweep: a table, or a keyed list, that a load.dir of glob reads, or a
// single file when glob is ""; each element's file lies in dir, named by its stem and ext; files is
// the @files template its "files" variant takes.
type vrRoot struct {
	name, glob, dir, ext, files string
	keyed                       bool
}

// vrTables and vrLists are the roots: every glob shape N4 places by or not (`*`, `x/*`, `**`, a
// set, `?`, no extension, an upper-case extension), and a single-file table.
var (
	vrTables = []vrRoot{
		{"*.json", "*.json", "d/", ".json", "{id}.json", false},
		{"ts/*.json", "ts/*.json", "d/ts/", ".json", "ts/{id}.json", false},
		{"ts/**/*.json", "ts/**/*.json", "d/ts/x/", ".json", "ts/x/{id}.json", false},
		{"ts/[ab]*.json", "ts/[ab]*.json", "d/ts/", ".json", "ts/{id}.json", false},
		{"ts/?.json", "ts/?.json", "d/ts/", ".json", "ts/{id}.json", false},
		{"ts/*", "ts/*", "d/ts/", ".json", "ts/{id}.json", false},
		{"ts/*.JSON", "ts/*.JSON", "d/ts/", ".JSON", "ts/{id}.JSON", false},
		{"fl.json", "", "d/", ".json", "ts/{id}.json", false},
	}
	vrLists = []vrRoot{
		{"ks *.json", "*.json", "d/", ".json", "{id}.json", true},
		{"ks/*.json", "ks/*.json", "d/ks/", ".json", "ks/{id}.json", true},
		{"ks/**/*.json", "ks/**/*.json", "d/ks/x/", ".json", "ks/x/{id}.json", true},
		{"ks/[ab]*.json", "ks/[ab]*.json", "d/ks/", ".json", "ks/{id}.json", true},
		{"ks/?.json", "ks/?.json", "d/ks/", ".json", "ks/{id}.json", true},
		{"ks/*", "ks/*", "d/ks/", ".json", "ks/{id}.json", true},
		{"ks/*.JSON", "ks/*.JSON", "d/ks/", ".JSON", "ks/{id}.JSON", true},
	}
)

// vrElem is an element of a sweep root: the stem of its file, its key and its v.
type vrElem struct {
	stem, key string
	v         int
}

// vrVariant is how a sweep root is declared: plain, with @files, with no value (b's v no Int),
// stable (the lock holding a, b and a word probe), or a keyed list whose file stems differ from its
// keys (p.json holding z, q.json holding a), without @files or with.
type vrVariant string

const (
	vrPlain      vrVariant = "plain"
	vrFiles      vrVariant = "@files"
	vrPoisoned   vrVariant = "no value"
	vrStable     vrVariant = "stable"
	vrStems      vrVariant = "stems differ"
	vrStemsFiles vrVariant = "stems differ, @files"
)

// vrNotPortable are the characters of a key that Windows reads as more than a file name's: a
// backslash is a directory separator there, and the rest it forbids in a name (the sweep's files
// are named alike on every OS, so a row proves the same on each).
const vrNotPortable = `\<>:"|?*`

// vrStem is the stem a key's file takes: the key when a file can be named so on every host, else p9.
func vrStem(key string) string {
	if key == "" || strings.ContainsAny(key, "/"+vrNotPortable) || strings.HasPrefix(key, ".") {
		return "p9"
	}
	return key
}

// vrReads reports r's load reading the element keyed key as its own: a single file's member, or a file
// its glob matches, named `.json`, whose stem is the key (WIRE.md 6.5).
func vrReads(r vrRoot, key string) bool {
	match, err := path.Match(path.Base(r.glob), vrStem(key)+r.ext)
	return r.glob == "" || err == nil && match && vrStem(key) == key && r.ext == ".json"
}

// vrQuote is s as a JSON string.
func vrQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// vrBody is the object of an element in its file, or as a single file's member value, indented by pad.
func vrBody(r vrRoot, e vrElem, bad bool, pad string) string {
	v := fmt.Sprint(e.v)
	if bad {
		v = `"x"`
	}
	if r.keyed {
		return "{\n" + pad + "  \"k\": " + vrQuote(e.key) + ",\n" + pad + "  \"v\": " + v + "\n" + pad + "}"
	}
	return "{\n" + pad + "  \"v\": " + v + "\n" + pad + "}"
}

// vrLaw is package d whose root r, declared as variant, holds elems: a, b, then the probed ones.
func vrLaw(r vrRoot, variant vrVariant, elems []vrElem) map[string]string {
	head, let := dirRecord, "let ts: table T = "
	if r.keyed {
		head, let = drKRec, "let ks: [K] keyed by k = "
	}
	switch variant {
	case vrFiles, vrStemsFiles:
		let = "@files(\"" + r.files + "\")\n" + let
	case vrStable:
		let = strings.Replace(let, "table", "stable table", 1)
	}
	law := map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n}\n"}
	if variant == vrStable {
		law["d/canon.lock"] = vrLock(elems)
	}
	if r.glob == "" {
		law["d/d.canon"] = head + let + "load(\"fl.json\")\n"
		var members []string
		for _, e := range elems {
			members = append(members, "  "+vrQuote(e.key)+": "+vrBody(r, e, variant == vrPoisoned && e.key == "b", "  "))
		}
		law["d/fl.json"] = "{\n" + strings.Join(members, ",\n") + "\n}\n"
		return law
	}
	law["d/d.canon"] = head + let + "load.dir(\"" + r.glob + "\")\n"
	for _, e := range elems {
		law[r.dir+e.stem+r.ext] = vrBody(r, e, variant == vrPoisoned && e.key == "b", "") + "\n"
	}
	return law
}

// vrLock is a stable table's canon.lock holding every element of elems whose key is a word.
func vrLock(elems []vrElem) string {
	lock := "# canon.lock v1\n"
	for _, e := range elems {
		if isWordKey(e.key) {
			lock += "table  d.ts  " + e.key + "\n"
		}
	}
	return lock
}

// vrPath is the path of the element keyed key in r's root (API.md 6.1, P8, P9).
func vrPath(r vrRoot, key string) string {
	switch {
	case r.keyed && isWordKey(key):
		return "d:ks[" + key + "]"
	case r.keyed:
		return "d:ks[" + vrQuote(key) + "]"
	case isWordKey(key):
		return "d:ts." + key
	}
	return "d:ts[" + vrQuote(key) + "]"
}

// isWordKey reports key a word of API.md 6.1: an ASCII letter, then letters, digits or `_`.
func isWordKey(key string) bool {
	if key == "" || key == "_" || !strings.Contains("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_", key[:1]) {
		return false
	}
	return strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") == ""
}

// vrRow is one edit of the sweep: its name, its law and its op, the session's layers and edit layer
// (API.md 2.1), none for most, whether it is made without AllowErrors and must apply, and for the
// Remove of an entry whose key the load refuses, the law it leaves with an Undo holding no inverse.
type vrRow struct {
	name      string
	law       map[string]string
	op        canon.Op
	layers    []string
	editLayer string
	strict    bool
	applies   bool
	held      map[string]string
}

// vrRows are r's rows under variant: each op on its first element (Remove, a Set inside, a Rename to
// a word) and on an element of each key class, and each op naming a new key of each class (AddEntry
// or Add, a Rename of the first element to it).
func vrRows(r vrRoot, variant vrVariant) []vrRow {
	base := []vrElem{{"a", "a", 1}, {"b", "b", 2}}
	if variant == vrStems || variant == vrStemsFiles {
		base = []vrElem{{"p", "z", 1}, {"q", "a", 2}}
	}
	root, first := "d:ts", vrPath(r, base[0].key)
	if r.keyed {
		root = "d:ks"
	}
	name := fmt.Sprintf("%s, %s: ", r.name, variant)
	plain := vrLaw(r, variant, base)
	rows := vrOn(name+"first element", plain, first)
	for _, k := range vrKeys {
		law := vrLaw(r, variant, append(base[:2:2], vrElem{vrStem(k), k, 3}))
		name := fmt.Sprintf("%s, %s, key %q: ", r.name, variant, k)
		on := vrOn(name+"its element", law, vrPath(r, k))
		if !r.keyed && !isWordKey(k) && vrReads(r, k) {
			on[0].held = vrLaw(r, variant, base) // E7114 refuses its key or stem (DECISIONS 508, 591)
		}
		rows = append(rows, on...)
		add := canon.AddEntry(root, canon.Key(k), canon.Obj{"v": canon.Int(7)})
		if r.keyed {
			add = canon.Add(root, canon.Obj{"k": canon.Str(k), "v": canon.Int(7)})
		}
		rows = append(rows, vrRow{name: name + "add", law: plain, op: add}, vrRow{name: name + "rename the first to it", law: plain, op: canon.Rename(first, canon.Key(k))})
	}
	return rows
}

// vrOn are the rows of the ops on the element at path in law: a Remove, a Set inside, a Rename to c.
func vrOn(name string, law map[string]string, path string) []vrRow {
	return []vrRow{
		{name: name + ", remove", law: law, op: canon.Remove(path)}, {name: name + ", set v", law: law, op: canon.Set(path+".v", canon.Int(5))},
		{name: name + ", rename to c", law: law, op: canon.Rename(path, canon.Key("c"))},
	}
}

// vrValue is what root reads on p: its JSON, or its error.
func vrValue(p *canon.Project, root string) string {
	v, err := p.Value(context.Background(), root)
	if err != nil {
		return "error: " + err.Error()
	}
	return string(v.JSON())
}

// vrStart is what a sweep row starts from: its project's files and its root's value.
type vrStart struct {
	files map[string]string
	value string
}

// vrOutcome makes row's op, with AllowErrors unless strict, and names its verdict; its problem is "" when
// it is refused with nothing written or its Undo gives back every byte and the value, order included,
// else what went wrong. No row may end in ErrInternal.
func vrOutcome(t *testing.T, row vrRow) (verdict, problem string) {
	opts := project(row.law)
	opts.Layers, opts.EditLayer = row.layers, row.editLayer
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	m, _ := opts.FS.(*memFS)
	start := vrStart{pfTree(m), vrValue(p, vrRootOf(row.op.Path))}
	res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: !row.strict, Ops: []canon.Op{row.op}})
	switch {
	case errors.Is(err, canon.ErrInternal):
		return "internal error", err.Error()
	case err != nil && row.held != nil:
		return vrRefusal(err), "refused (" + err.Error() + "), want it applied: its old value is held in error"
	case err != nil:
		return vrRefusal(err), vrSame(m, start.files, "refused ("+err.Error()+") but")
	case !res.Applied:
		return "not applied", "not applied, no error"
	}
	if row.held != nil {
		return "applied, held in error", vrHeld(m, row.held, res)
	}
	return "applied", vrUndone(p, m, row, res, start)
}

// vrHeld is "" when the Remove of an entry whose key the load refuses left the files of held, and an Undo
// with no inverse, its old value held in error (API.md E22; DECISIONS 508, 591); else what differs.
func vrHeld(m *memFS, held map[string]string, res *canon.EditResult) string {
	if len(res.Undo) != 0 {
		undo, _ := json.Marshal(res.Undo)
		return "the Undo of a value held in error is " + string(undo) + ", want none"
	}
	want := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(held)) {
		want["/law/"+name] = held[name]
	}
	return vrSame(m, want, "after the Remove of an entry held in error")
}

// vrRefusal names a refusal: a NotEditable's reason and way out, else its sentinel.
func vrRefusal(err error) string {
	if ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable); ok {
		return fmt.Sprintf("NotEditable %s %q", ne.Reason, ne.Detail)
	}
	if i := slices.IndexFunc(duRefusals, func(r error) bool { return errors.Is(err, r) }); i >= 0 {
		return "refused: " + duRefusals[i].Error()
	}
	return "error"
}

// vrUndone applies res's Undo: "" when it applies and gives back start, byte for byte, and the
// root's value, order included; else what went wrong.
func vrUndone(p *canon.Project, m *memFS, row vrRow, res *canon.EditResult, start vrStart) string {
	undo, _ := json.Marshal(res.Undo)
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, AllowErrors: true, Ops: res.Undo}); err != nil {
		return "dead Undo " + string(undo) + ": " + err.Error()
	}
	if lock, ok := start.files[vrLockFile]; ok {
		if retired := len(res.Undo) == 1 && res.Undo[0].Kind == canon.OpRetire; row.op.Kind == canon.OpAddEntry {
			return map[bool]string{true: "", false: "the Undo of an AddEntry into a stable table is " + string(undo) + ", want a Retire"}[retired]
		}
		if got := pfTree(m)[vrLockFile]; !strings.HasPrefix(got, lock) {
			return "after the Undo canon.lock is " + got + ", was " + lock
		}
		start.files[vrLockFile] = pfTree(m)[vrLockFile]
	}
	if got := vrSame(m, start.files, "after the Undo"); got != "" {
		return got
	}
	if after := vrValue(p, vrRootOf(row.op.Path)); after != start.value {
		return "after the Undo the value is " + after + ", was " + start.value
	}
	return ""
}

// vrRootOf is the root of path.
func vrRootOf(path string) string {
	return strings.SplitN(strings.SplitN(path, ".", 2)[0], "[", 2)[0]
}

// vrLockFile is the sweep's canon.lock, whose facts an Undo never undoes (API.md E20, E23): an
// AddEntry into a stable table is undone by a Retire, and an id an op or its Undo locks stays.
const vrLockFile = "/law/d/canon.lock"

// vrSame is "" when m holds the files of want, byte for byte; else what differs, after why.
func vrSame(m *memFS, want map[string]string, why string) string {
	got := pfTree(m)
	if maps.Equal(got, want) {
		return ""
	}
	var diff strings.Builder
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if got[name] != want[name] {
			fmt.Fprintf(&diff, " %s %q, was %q;", name, got[name], want[name])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[name]; !ok {
			fmt.Fprintf(&diff, " %s %q new;", name, got[name])
		}
	}
	return why + " the files differ:" + diff.String()
}

// API.md E22, N4; WIRE.md 6.5: a key Windows reads as a path or forbids in a name (a backslash, `<>:"|?*`)
// has no file of its own stem on any host, so the sweep gives its element the stem p9 everywhere.
func TestVrStemPortable(t *testing.T) {
	for _, tt := range []struct{ key, want string }{
		{"e", "e"}, {`a\b`, "p9"}, {"a:b", "p9"}, {"a?b", "p9"}, {"a/b", "p9"}, {"", "p9"}, {".a", "p9"}, {"a b", "a b"},
	} {
		if got := vrStem(tt.key); got != tt.want {
			t.Errorf("vrStem(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

// API.md E22, E23, N4, W5; DECISIONS 466, 474, 583: each edit of a load's root, every glob, variant and
// key class, is refused writing nothing, or its Undo applies and gives back every byte and the value,
// order included; none ends in ErrInternal.
func TestEditValuedRouteSweep(t *testing.T) {
	t.Parallel()
	var rows []vrRow
	for _, r := range vrTables {
		for _, v := range []vrVariant{vrPlain, vrFiles, vrPoisoned, vrStable} {
			rows = append(rows, vrRows(r, v)...)
		}
	}
	for _, r := range vrLists {
		for _, v := range []vrVariant{vrPlain, vrFiles, vrStems, vrStemsFiles} {
			rows = append(rows, vrRows(r, v)...)
		}
	}
	found := make([]vrFound, len(rows))
	each.Row(t, rows, func(row vrRow) string { return row.name }, func(t *testing.T, i int, row vrRow) {
		verdict, problem := vrOutcome(t, row)
		if problem != "" {
			t.Errorf("API.md E22, %s %s: %s", row.name, row.op.Path, problem)
		}
		found[i] = vrFound{verdict, problem != ""}
	})
	vrTally(t, found)
}

// vrFound is a row's verdict, and whether it has a problem.
type vrFound struct {
	verdict string
	failed  bool
}

// vrTally logs how many rows found holds, how many failed, and each verdict's count.
func vrTally(t *testing.T, found []vrFound) {
	t.Helper()
	failed, verdicts := 0, map[string]int{}
	for _, f := range found {
		verdicts[f.verdict]++
		if f.failed {
			failed++
		}
	}
	t.Logf("%d rows, %d failed", len(found), failed)
	for _, v := range slices.Sorted(maps.Keys(verdicts)) {
		t.Logf("%5d %s", verdicts[v], v)
	}
}
