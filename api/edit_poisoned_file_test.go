package canon_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// pfRecord is package d up to its let: a record T, whose v is required, w not (dirRecord); pfLoad
// the single-file load reading d/ts.json, pfAt the same at `items`.
const (
	pfLoad = "let ts: table T = load(\"ts.json\")\n"
	pfAt   = "let ts: table T = load(\"ts.json\", at: \"items\")\n"
)

// pfGood is d/ts.json with a value: a, whose w is written, and b; pfBad the same with b's v no Int
// (E7110), which leaves p:ts without a value (R6); pfUnparsed one that does not parse (E7109).
const (
	pfGood     = "{\n  \"a\": {\n    \"v\": 1,\n    \"w\": 4\n  },\n  \"b\": {\n    \"v\": 2\n  }\n}\n"
	pfBad      = "{\n  \"a\": {\n    \"v\": 1,\n    \"w\": 4\n  },\n  \"b\": {\n    \"v\": \"x\"\n  }\n}\n"
	pfUnparsed = "{\n  \"a\": {\n    \"v\": 1\n  },\n  \"b\": {\n    \"v\": \n"
)

// pfLaw is package d whose table a single file reads, ts.json holding content.
func pfLaw(content string) map[string]string {
	return map[string]string{"d/d.canon": dirRecord + pfLoad, "d/ts.json": content}
}

// pfTree is every file of m with its content: what an edit, a refusal and an Undo are compared by.
func pfTree(m *memFS) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]string, len(m.files))
	for _, name := range slices.Sorted(maps.Keys(m.files)) {
		out[name] = string(m.files[name])
	}
	return out
}

// sameTree fails the test unless m holds exactly the files of want.
func sameTree(t *testing.T, why string, m *memFS, want map[string]string) {
	t.Helper()
	got := pfTree(m)
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if got[name] != want[name] {
			t.Errorf("%s: %s is %q, want %q", why, name, got[name], want[name])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[name]; !ok {
			t.Errorf("%s: %s exists (%q), want none", why, name, got[name])
		}
	}
}

// edited is the tree before with the files of change set, lockNone for one removed.
func edited(before, change map[string]string) map[string]string {
	out := maps.Clone(before)
	for _, name := range slices.Sorted(maps.Keys(change)) {
		content := change[name]
		if content == lockNone {
			delete(out, "/law/"+name)
		} else {
			out["/law/"+name] = content
		}
	}
	return out
}

// repairRow is an edit of a table with no value: its law, the files it changes (lockNone for a
// removed one), and its Undo.
type repairRow struct {
	name   string
	law    map[string]string
	op     canon.Op
	allow  bool
	change map[string]string
	undo   []canon.Op
}

// repaired applies r's edit: it applies, writes exactly r.change, returns r.undo, and that Undo
// gives every byte of the tree back (API.md E19, E22, E23).
func repaired(t *testing.T, why string, r repairRow) {
	t.Helper()
	p, m := openEdit(t, r.law)
	before := pfTree(m)
	res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: r.allow, Ops: []canon.Op{r.op}})
	if err != nil || !res.Applied {
		t.Errorf("%s, %s: %s %s: %+v, %v", why, r.name, r.op.Kind, r.op.Path, res, err)
		return
	}
	if !r.allow {
		for _, f := range res.Findings {
			if f.Severity == canon.SeverityError {
				t.Errorf("%s, %s: finding %s %s:%d %s", why, r.name, f.Code, f.File, f.Line, f.Message)
			}
		}
	}
	sameTree(t, why+", "+r.name+": the edit", m, edited(before, r.change))
	if len(res.Undo) == 0 && len(r.undo) == 0 {
		return // an old value held in error has no inverse (E22; DECISIONS 508)
	}
	sameUndo(t, why+", "+r.name, res.Undo, r.undo)
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, AllowErrors: true, Ops: res.Undo}); err != nil {
		t.Errorf("%s, %s: the Undo: %v", why, r.name, err)
	}
	sameTree(t, why+", "+r.name+": after the Undo", m, before)
}

// refusedTree fails the test unless e on a project opened with law is refused with want, writing nothing.
func refusedTree(t *testing.T, why string, law map[string]string, e canon.Edit, want error) {
	t.Helper()
	p, m := openEdit(t, law)
	before := pfTree(m)
	res, err := p.Edit(context.Background(), e)
	if !errors.Is(err, want) || res != nil && res.Applied {
		t.Errorf("%s: %s %s: %+v, %v, want %v", why, e.Ops[0].Kind, e.Ops[0].Path, res, err, want)
	}
	sameTree(t, why+": nothing written", m, before)
}

// pfFile is ts.json with the members a and b given as written.
func pfFile(members ...string) string {
	return "{\n" + strings.Join(members, ",\n") + "\n}\n"
}

// pfA, pfB and pfBX are the members of pfBad; pfC the member an AddEntry of { v: 7 } appends.
const (
	pfA  = "  \"a\": {\n    \"v\": 1,\n    \"w\": 4\n  }"
	pfBX = "  \"b\": {\n    \"v\": \"x\"\n  }"
	pfC  = "  \"c\": {\n    \"v\": 7\n  }"
)

// API.md E19, E22, E23; DECISIONS 562: a table a single-file load reads, with no value, is planned
// from its file's object, one member per entry: each op writes only its member, returns the Undo
// the table with a value returns, and that Undo gives the bytes back.
func TestEditPoisonedFileOps(t *testing.T) {
	law := pfLaw(pfBad)
	a1 := canon.AddEntry("d:ts", canon.Key("a"), canon.Source("{ v: 1, w: 4 }"))
	rows := []repairRow{
		{"Remove a", law, canon.Remove("d:ts.a"), true, map[string]string{"d/ts.json": pfFile(pfBX)}, []canon.Op{a1, canon.Move("d:ts.a", 0)}},
		{"Set a.v", law, canon.Set("d:ts.a.v", canon.Int(5)), true,
			map[string]string{"d/ts.json": pfFile(strings.Replace(pfA, "1", "5", 1), pfBX)}, []canon.Op{canon.Set("d:ts.a.v", canon.Source("1"))}},
		{"Reset a.w", law, canon.Reset("d:ts.a.w"), true,
			map[string]string{"d/ts.json": pfFile("  \"a\": {\n    \"v\": 1\n  }", pfBX)}, []canon.Op{canon.Set("d:ts.a.w", canon.Source("4"))}},
		{"Set a", law, canon.Set("d:ts.a", canon.Obj{"v": canon.Int(9)}), true,
			map[string]string{"d/ts.json": pfFile("  \"a\": {\n    \"v\": 9\n  }", pfBX)}, []canon.Op{canon.Set("d:ts.a", canon.Source("{ v: 1, w: 4 }"))}},
		{"AddEntry c", law, canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), true,
			map[string]string{"d/ts.json": pfFile(pfA, pfBX, pfC)}, []canon.Op{canon.Remove("d:ts.c")}},
		{"Move b 0", law, canon.Move("d:ts.b", 0), true, map[string]string{"d/ts.json": pfFile(pfBX, pfA)}, []canon.Op{canon.Move("d:ts.b", 1)}},
		{"Remove b", law, canon.Remove("d:ts.b"), false, map[string]string{"d/ts.json": pfFile(pfA)}, nil},
		{"Set b.v", law, canon.Set("d:ts.b.v", canon.Int(5)), false,
			map[string]string{"d/ts.json": pfFile(pfA, "  \"b\": {\n    \"v\": 5\n  }")}, nil},
		{"Set b", law, canon.Set("d:ts.b", canon.Obj{"v": canon.Int(3)}), false,
			map[string]string{"d/ts.json": pfFile(pfA, "  \"b\": {\n    \"v\": 3\n  }")}, nil},
	}
	for _, r := range rows {
		repaired(t, "API.md E19", r)
	}
}

// API.md E23; DECISIONS 508, 562: an old value comes back in one form whether its single-file
// table has a value or not.
func TestEditPoisonedFileUndoForm(t *testing.T) {
	for _, op := range []canon.Op{
		canon.Remove("d:ts.a"), canon.Set("d:ts.a.v", canon.Int(5)), canon.Set("d:ts.a", canon.Obj{"v": canon.Int(4)}),
		canon.Reset("d:ts.a.w"), canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), canon.Move("d:ts.b", 0),
	} {
		e := canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}
		want, werr := undoOf(t, pfLaw(pfGood), e)
		got, gerr := undoOf(t, pfLaw(pfBad), e)
		if werr != nil || gerr != nil || got != want {
			t.Errorf("API.md E23, %s %s: poisoned Undo %s (%v), valued %s (%v)", op.Kind, op.Path, got, gerr, want, werr)
		}
	}
}

// API.md E19, E22, E23; DECISIONS 562: under `at:`, the table is the object at that path, and
// nothing outside it is written.
func TestEditPoisonedFileAt(t *testing.T) {
	wrap := func(members ...string) string {
		inner := strings.ReplaceAll(strings.Join(members, ",\n"), "\n", "\n  ")
		return "{\n  \"items\": {\n  " + inner + "\n  },\n  \"n\": 1\n}\n"
	}
	law := map[string]string{"d/d.canon": dirRecord + pfAt, "d/ts.json": wrap(pfA, pfBX)}
	rows := []repairRow{
		{"Remove a", law, canon.Remove("d:ts.a"), true, map[string]string{"d/ts.json": wrap(pfBX)},
			[]canon.Op{canon.AddEntry("d:ts", canon.Key("a"), canon.Source("{ v: 1, w: 4 }")), canon.Move("d:ts.a", 0)}},
		{"AddEntry c", law, canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)}), true,
			map[string]string{"d/ts.json": wrap(pfA, pfBX, pfC)}, []canon.Op{canon.Remove("d:ts.c")}},
		{"Set b.v", law, canon.Set("d:ts.b.v", canon.Int(5)), false,
			map[string]string{"d/ts.json": wrap(pfA, "  \"b\": {\n    \"v\": 5\n  }")}, nil},
	}
	for _, r := range rows {
		repaired(t, "API.md E19", r)
	}
}

// API.md E19, R6; DECISIONS 485 (a pin): a single file that does not parse keeps the root's error.
func TestEditPoisonedFileUnparsed(t *testing.T) {
	for _, op := range []canon.Op{canon.Remove("d:ts.b"), canon.Set("d:ts.a.v", canon.Int(5)), canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)})} {
		refusedTree(t, "API.md E19", pfLaw(pfUnparsed), canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}, canon.ErrNoValue)
	}
}

// API.md E19: an edit the re-check rejects writes nothing.
func TestEditPoisonedFileRejected(t *testing.T) {
	refusedTree(t, "API.md E19", pfLaw(pfBad), canon.Edit{Ops: []canon.Op{canon.Set("d:ts.a.v", canon.Int(5))}}, canon.ErrRejected)
}

// pfPath is package d whose T has a field p its object states at leg.p (WIRE.md 5.5).
const pfPath = "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int\n  /// P.\n  p: Int = 0 @json(path: \"leg.p\")\n}\n\n/// Ts.\n"

// API.md E19, E22, E23; DECISIONS 471, 562: a field whose wire form is no single member of its
// entry's object takes only a Set of its whole entry, whose Undo gives the bytes back; a field Set
// keeps the root's error. The load.dir rows are pins; the single-file ones fail first.
func TestEditPoisonedNonPlainField(t *testing.T) {
	aDir := "{\n  \"v\": 1,\n  \"leg\": {\n    \"p\": 4\n  }\n}\n"
	dir := map[string]string{"d/d.canon": pfPath + "let ts: table T = " + dirCall, "d/ts/a.json": aDir, "d/ts/b.json": dirBroken[1].content}
	aMember := "  \"a\": {\n    \"v\": 1,\n    \"leg\": {\n      \"p\": 4\n    }\n  }"
	file := map[string]string{"d/d.canon": pfPath + pfLoad, "d/ts.json": pfFile(aMember, pfBX)}
	whole := canon.Set("d:ts.a", canon.Obj{"v": canon.Int(5), "p": canon.Int(3)})
	undo := []canon.Op{canon.Set("d:ts.a", canon.Source("{ v: 1, p: 4 }"))}
	repaired(t, "API.md E19", repairRow{"dir whole Set", dir, whole, true,
		map[string]string{"d/ts/a.json": "{\n  \"v\": 5,\n  \"leg\": {\n    \"p\": 3\n  }\n}\n"}, undo})
	repaired(t, "API.md E19", repairRow{"file whole Set", file, whole, true,
		map[string]string{"d/ts.json": pfFile("  \"a\": {\n    \"v\": 5,\n    \"leg\": {\n      \"p\": 3\n    }\n  }", pfBX)}, undo})
	for _, law := range []map[string]string{dir, file} {
		for _, op := range []canon.Op{canon.Set("d:ts.a.p", canon.Int(5)), canon.Reset("d:ts.a.p")} {
			refusedTree(t, "API.md E19", law, canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}, canon.ErrNoValue)
		}
	}
	partial := map[string]string{"d/d.canon": dirRecord + "let ts: table T = load(\"ts.json\", partial: true)\n",
		"d/ts.json": pfFile("  \"a\": {\n    \"v\": 1,\n    \"zz\": 9\n  }", pfBX)}
	refusedTree(t, "API.md E19; DECISIONS 471", partial, canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Set("d:ts.a", canon.Obj{"v": canon.Int(5)})}}, canon.ErrNoValue)
}

// pfStable is package d whose stable table a single file reads, the lock holding a and b.
func pfStable(content string) map[string]string {
	return map[string]string{
		"d/d.canon": dirRecord + "let ts: stable table T = load(\"ts.json\")\n", "d/canon.lock": "# canon.lock v1\ntable  d.ts  a\ntable  d.ts  b\n",
		"d/ts.json": content,
	}
}

// API.md E10, E19, E20; DECISIONS 508, 562: Retire writes `"$retired": true` as the first key of
// the entry's object, replacing a `"$retired": false`; its lock line follows; it has no inverse (E4).
func TestEditPoisonedRetire(t *testing.T) {
	retiredLock := "# canon.lock v1\ntable  d.ts  a\ntable  d.ts  b  retired\n"
	dir := func(b string) map[string]string {
		law := dirLaw(b)
		law["d/d.canon"] = dirRecord + "let ts: stable table T = " + dirCall
		law["d/canon.lock"] = "# canon.lock v1\ntable  d.ts  a\ntable  d.ts  b\n"
		return law
	}
	want := "{\n  \"$retired\": true,\n  \"v\": 1\n}\n"
	for _, b := range []string{"{\n  \"$retired\": false,\n  \"v\": 1\n}\n", "{\n  \"v\": 1,\n  \"$retired\": false\n}\n"} {
		repaired(t, "API.md E10", repairRow{"dir " + b, dir(b), canon.Retire("d:ts.b"), false,
			map[string]string{"d/ts/b.json": want, "d/canon.lock": retiredLock}, nil})
	}
	member := "  \"b\": {\n    \"$retired\": false,\n    \"v\": 1\n  }"
	repaired(t, "API.md E10", repairRow{"file", pfStable(pfFile(pfA, member)), canon.Retire("d:ts.b"), false,
		map[string]string{"d/ts.json": pfFile(pfA, "  \"b\": {\n    \"$retired\": true,\n    \"v\": 1\n  }"), "d/canon.lock": retiredLock}, nil})
	// Under AllowErrors an entry that does not evaluate gets no lock line (E20; DECISIONS 508).
	repaired(t, "API.md E10", repairRow{"file, a valid entry", pfStable(pfBad), canon.Retire("d:ts.a"), true,
		map[string]string{"d/ts.json": pfFile("  \"a\": {\n    \"$retired\": true,\n    \"v\": 1,\n    \"w\": 4\n  }", pfBX)}, nil})
	// A whole Set drops the `"$retired": false`; the old value is held in error, so no inverse (E22).
	repaired(t, "API.md E19, E22", repairRow{"dir whole Set", dir("{\n  \"$retired\": false,\n  \"v\": 1\n}\n"),
		canon.Set("d:ts.b", canon.Obj{"v": canon.Int(3)}), false, map[string]string{"d/ts/b.json": "{\n  \"v\": 3\n}\n"}, nil})
}

// API.md E19, E20, E23: a Set of an entry the lock does not hold yet locks it, an entry its file
// stated before the edit, so the Undo retires nothing (it never undoes a lock fact).
func TestEditPoisonedFileLockFacts(t *testing.T) {
	law := pfStable(pfBad)
	law["d/canon.lock"] = "# canon.lock v1\ntable  d.ts  a\n"
	repaired(t, "API.md E20", repairRow{"Set b.v", law, canon.Set("d:ts.b.v", canon.Int(5)), false, map[string]string{
		"d/ts.json": pfFile(pfA, "  \"b\": {\n    \"v\": 5\n  }"), "d/canon.lock": "# canon.lock v1\ntable  d.ts  a\ntable  d.ts  b\n",
	}, nil})
}

// API.md E19 (pins): a key two files of a walk state keeps the root's error, whose way out is the
// file system; an op on another key applies.
func TestEditPoisonedDuplicateStem(t *testing.T) {
	law := map[string]string{
		"d/d.canon":     dirRecord + "let ts: table T = load.dir(\"ts/**/*.json\")\n",
		"d/ts/x/a.json": dirGood, "d/ts/y/a.json": dirValid, "d/ts/x/b.json": "{\n  \"v\": 3\n}\n",
	}
	for _, op := range []canon.Op{canon.Remove("d:ts.a"), canon.Set("d:ts.a.v", canon.Int(5))} {
		refusedTree(t, "API.md E19", law, canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}, canon.ErrNoValue)
	}
	repaired(t, "API.md E19", repairRow{"Set b.v", law, canon.Set("d:ts.b.v", canon.Int(5)), true,
		map[string]string{"d/ts/x/b.json": "{\n  \"v\": 5\n}\n"}, []canon.Op{canon.Set("d:ts.b.v", canon.Source("3"))}})
}

// pfRoot is package d whose keyed list, no table, a single file reads.
const pfRoot = "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// K.\n  k: String\n  /// V.\n  v: Int\n}\n\n/// Ts.\n"

// API.md E19, E22; DECISIONS 562: a JSON-loaded root with no value that is no table takes a Set
// of the whole root, written into its file at its `at:` path in canonical source layout; the old
// value held in error has no inverse; element ops keep the root's error (pins).
func TestEditPoisonedJSONRoot(t *testing.T) {
	bad := "[\n  {\n    \"k\": \"a\",\n    \"v\": 1\n  },\n  {\n    \"k\": \"b\",\n    \"v\": \"x\"\n  }\n]\n"
	law := map[string]string{"d/d.canon": pfRoot + "let ts: [T] keyed by k = load(\"ts.json\")\n", "d/ts.json": bad}
	set := canon.Set("d:ts", canon.Source("[{ k: \"a\", v: 1 }, { k: \"b\", v: 2 }]"))
	good := "[\n  {\n    \"k\": \"a\",\n    \"v\": 1\n  },\n  {\n    \"k\": \"b\",\n    \"v\": 2\n  }\n]\n"
	repaired(t, "API.md E19", repairRow{"whole root", law, set, false, map[string]string{"d/ts.json": good}, nil})
	at := map[string]string{"d/d.canon": pfRoot + "let ts: [T] keyed by k = load(\"ts.json\", at: \"items\")\n",
		"d/ts.json": "{\n  \"items\": " + strings.ReplaceAll(strings.TrimSuffix(bad, "\n"), "\n", "\n  ") + ",\n  \"n\": 1\n}\n"}
	repaired(t, "API.md E19", repairRow{"whole root at items", at, set, false,
		map[string]string{"d/ts.json": "{\n  \"items\": " + strings.ReplaceAll(strings.TrimSuffix(good, "\n"), "\n", "\n  ") + ",\n  \"n\": 1\n}\n"}, nil})
	for _, op := range []canon.Op{canon.Set("d:ts[b].v", canon.Int(5)), canon.Remove("d:ts[b]")} {
		refusedTree(t, "API.md E19", law, canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}, canon.ErrNoValue)
	}
}

// API.md M9; FORMATTER.md 14.1; DECISIONS 508: a single file whose numbers are not in their
// typed-canonical text is judged so by its fields' declared types whether its table has a value
// or not, every entry's members included.
func TestEditPoisonedFileNumbers(t *testing.T) {
	head := "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int\n  /// F.\n  f: Float = 0.5\n}\n\n/// Ts.\n" + pfLoad
	e := canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Set("d:ts.a.v", canon.Int(3))}}
	for _, b := range []string{"  \"b\": {\n    \"v\": 2\n  }", pfBX} {
		law := map[string]string{"d/d.canon": head, "d/ts.json": pfFile("  \"a\": {\n    \"v\": 1\n  }", "  \"c\": {\n    \"v\": 1,\n    \"f\": 1.0\n  }", b)}
		refusedTree(t, "API.md M9, b "+b, law, e, canon.ErrNotCanonical)
	}
}

// API.md E19, E22, E23; DECISIONS 508, 562: a JSON-loaded root with no value whose old value a
// Source literal carries (a key two elements state, E3102, holds nothing in error) takes a whole
// Set whose Undo sets it back, byte for byte.
func TestEditPoisonedJSONRootCarried(t *testing.T) {
	two := "[\n  {\n    \"k\": \"a\",\n    \"v\": 1\n  },\n  {\n    \"k\": \"a\",\n    \"v\": 2\n  }\n]\n"
	law := map[string]string{"d/d.canon": pfRoot + "let ts: [T] keyed by k = load(\"ts.json\")\n", "d/ts.json": two}
	repaired(t, "API.md E23", repairRow{"whole root", law, canon.Set("d:ts", canon.Source("[{ k: \"a\", v: 1 }]")), false,
		map[string]string{"d/ts.json": "[\n  {\n    \"k\": \"a\",\n    \"v\": 1\n  }\n]\n"},
		[]canon.Op{canon.Set("d:ts", canon.Source("[{ k: \"a\", v: 1 }, { k: \"a\", v: 2 }]"))}})
}

// API.md M9; DECISIONS 508, 562: a whole Set of a JSON-loaded root with no value judges the
// numbers of its file by the root's type, as the valued path: a Float written 1.0 is refused.
func TestEditPoisonedJSONRootNumbers(t *testing.T) {
	rec := "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// K.\n  k: String\n  /// V.\n  v: Int\n  /// F.\n  f: Float = 0.5\n}\n\n/// Ts.\n"
	for _, v := range []string{"2", "\"x\""} {
		file := "{\n  \"items\": [\n    {\n      \"k\": \"a\",\n      \"v\": 1,\n      \"f\": 1.0\n    },\n    {\n      \"k\": \"b\",\n      \"v\": " + v + "\n    }\n  ]\n}\n"
		law := map[string]string{"d/d.canon": rec + "let ts: [T] keyed by k = load(\"ts.json\", at: \"items\")\n", "d/ts.json": file}
		e := canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Set("d:ts", canon.Source("[{ k: \"a\", v: 1 }]"))}}
		refusedTree(t, "API.md M9, v "+v, law, e, canon.ErrNotCanonical)
	}
}

// API.md E10, E19; DECISIONS 562: in a single file too, a whole Set of an entry drops its
// `"$retired": false`, with no inverse (held in error); a `$retired` neither true nor false is
// repaired by hand: Retire and a whole Set keep the root's error.
func TestEditPoisonedRetiredMember(t *testing.T) {
	member := func(mark string) string { return "  \"b\": {\n    \"$retired\": " + mark + ",\n    \"v\": 1\n  }" }
	repaired(t, "API.md E19", repairRow{"whole Set", pfStable(pfFile(pfA, member("false"))), canon.Set("d:ts.b", canon.Obj{"v": canon.Int(3)}), false,
		map[string]string{"d/ts.json": pfFile(pfA, "  \"b\": {\n    \"v\": 3\n  }")}, nil})
	for _, law := range []map[string]string{pfStable(pfFile(pfA, member("null"))), duStable(dirLaw)("{\n  \"$retired\": 0,\n  \"v\": 1\n}\n")} {
		for _, op := range []canon.Op{canon.Retire("d:ts.b"), canon.Set("d:ts.b", canon.Obj{"v": canon.Int(3)})} {
			refusedTree(t, "API.md E10", law, canon.Edit{AllowErrors: true, Ops: []canon.Op{op}}, canon.ErrNoValue)
		}
	}
}
