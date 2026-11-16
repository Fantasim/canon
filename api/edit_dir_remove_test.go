package canon_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

// drWay is W5's way out of a Remove whose Undo N4 could not place, and of an AddEntry it could not
// place: what makes the same op pass; drLoadWay the way out at a load, its data or a literal.
const (
	drWay     = "give the let a @files template, so a re-added entry has a path"
	drLoadWay = "edit the data file directly, or replace the load(…) with a literal"
)

// drKRec is package d up to its let: a record K, keyed by k where a list is keyed.
const drKRec = "/// D.\npackage d\n\n/// K.\nrecord K {\n  /// Id.\n  k: String\n  /// V.\n  v: Int\n}\n\n/// Ts.\n"

// drKFile is the file of K keyed k, v 1.
func drKFile(k string) string { return "{\n  \"k\": \"" + k + "\",\n  \"v\": 1\n}\n" }

// drSrc is package d of source src, its data files given.
func drSrc(src string, files map[string]string) map[string]string {
	law := map[string]string{"d/d.canon": src}
	maps.Copy(law, files)
	return law
}

// drNested is package d whose record let r holds sub, a table of T stated by init.
func drNested(init string, files map[string]string) map[string]string {
	return drSrc(dirRecord+"/// R.\nrecord R {\n  /// Sub.\n  sub: table T\n}\n\n/// R.\nlet r: R = { sub: "+init+" }\n", files)
}

// drFiles is a and b's entry files under ts: x/a.json and y/b.json, b given.
func drFiles(b string) map[string]string {
	return map[string]string{"d/ts/x/a.json": duWide + "\n", "d/ts/y/b.json": b}
}

// drLaw is package d whose table of T the let line reads, its entry files given.
func drLaw(let string, files map[string]string) map[string]string {
	return drSrc(dirRecord+let+"\n", files)
}

// drGlob is drLaw of a table load.dir reads by `ts/**/*.json`, with ann before its let ("" for none).
func drGlob(ann string) func(string) map[string]string {
	return func(b string) map[string]string {
		return drLaw(ann+"let ts: table T = load.dir(\"ts/**/*.json\")", drFiles(b))
	}
}

// drTwoDirs is drGlob's twin read by `ts/*/*.json`: two wildcard directories.
func drTwoDirs(b string) map[string]string {
	return drLaw("let ts: table T = load.dir(\"ts/*/*.json\")", drFiles(b))
}

// drShapes are NB2's twins TestEditPoisonedParity compares (DECISIONS 562): b's text with a value
// and without.
func drShapes(bad, good string) []twin {
	return []twin{
		{name: "dir **", law: drGlob(""), bad: bad, good: good},
		{name: "dir */*", law: drTwoDirs, bad: bad, good: good},
		{name: "dir **, @files", law: drGlob("@files(\"ts/{id}.json\")\n"), bad: bad, good: good},
	}
}

// drKeyed is package d whose keyed list of K a `ts/**/*.json` walk reads: a and b's files.
func drKeyed() map[string]string {
	return drSrc(drKRec+"let ts: [K] keyed by k = load.dir(\"ts/**/*.json\")\n", map[string]string{"d/ts/x/a.json": drKFile("a"), "d/ts/y/b.json": drKFile("b")})
}

// unplacedRefused is refusedWay of a Remove of path with W5's @files way out.
func unplacedRefused(t *testing.T, why string, law map[string]string, path string, allow bool) {
	t.Helper()
	refusedWay(t, why, law, drRefusal{canon.Remove(path), drWay, allow})
}

// drRefusal is an op made with allow as AllowErrors, and the way out its `order` refusal gives.
type drRefusal struct {
	op    canon.Op
	way   string
	allow bool
}

// refusedWay fails the test unless r's op on law is NotEditable `order` naming the op and its path,
// with r's way out, and writes nothing.
func refusedWay(t *testing.T, why string, law map[string]string, r drRefusal) {
	t.Helper()
	p, m := openEdit(t, law)
	before := pfTree(m)
	res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: r.allow, Ops: []canon.Op{r.op}})
	ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable)
	if !ok || ne.Reason != canon.ReasonOrder || ne.Detail != r.way || ne.Op != 0 || ne.Path != r.op.Path || res != nil && res.Applied {
		t.Errorf("%s: %s %s, AllowErrors %v: %+v, %v; want NotEditable order %q", why, r.op.Kind, r.op.Path, r.allow, res, err, r.way)
	}
	sameTree(t, why+": nothing written", m, before)
}

// API.md N4, E23, W5; DECISIONS 466, 562: a Remove of a load.dir element its Undo could not place
// again (no @files, a glob whose file directory is not determined) is refused first, `order` with
// its way out, AllowErrors or not: a table's entry, a keyed list's, and one of a table with no value.
func TestEditDirRemoveUnplaced(t *testing.T) {
	good := "{\n  \"v\": 2\n}\n"
	flat := drLaw("let ts: table T = load.dir(\"ts/**/*.json\")", map[string]string{"d/ts/a.json": duWide + "\n", "d/ts/b.json": good})
	twoDirs := drLaw("let ts: table T = load.dir(\"ts/*/*.json\")", drFiles(good))
	for _, c := range []struct {
		name string
		law  map[string]string
		path string
	}{
		{"`**` before the file name", drGlob("")(good), "d:ts.a"},
		{"`**`, the files flat", flat, "d:ts.a"},
		{"several wildcard directories", twoDirs, "d:ts.a"},
		{"a keyed list's element", drKeyed(), "d:ts[a]"},
	} {
		for _, allow := range []bool{false, true} {
			unplacedRefused(t, "API.md N4, "+c.name, c.law, c.path, allow)
		}
	}
	// E19, E23: a table with no value (b's v no Int, E7110) refuses its good entry's Remove alike,
	// up front, so without AllowErrors no re-check meets it either.
	for _, allow := range []bool{false, true} {
		unplacedRefused(t, "API.md N4, a table with no value", drGlob("")(dirBroken[1].content), "d:ts.a", allow)
	}
}

// API.md E22, N6; DECISIONS 508, 562 (a pin): an old value held in error (E7109, E7110) has no
// inverse, so the Remove of a broken entry of such a table still applies, with an empty Undo,
// deleting its file alone. Judging the placement in removeDir whatever addBack carried fails it.
func TestEditDirRemoveBroken(t *testing.T) {
	for _, b := range []struct{ name, content string }{dirBroken[0], dirBroken[1]} {
		repaired(t, "API.md E22", repairRow{"Remove of a " + b.name + " b", drGlob("")(b.content), canon.Remove("d:ts.b"), true,
			map[string]string{"d/ts/y/b.json": lockNone}, nil})
	}
}

// drRoundTrip applies op to law: it applies and changes the tree, its Undo gives every byte back
// (E22), and the same op made again gives the edit's tree again.
func drRoundTrip(t *testing.T, why string, law map[string]string, op canon.Op, allow bool) {
	t.Helper()
	p, m := openEdit(t, law)
	before := pfTree(m)
	res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: allow, Ops: []canon.Op{op}})
	if err != nil || !res.Applied || len(res.Undo) == 0 {
		t.Errorf("%s: %s %s: %+v, %v; want it applied with an Undo", why, op.Kind, op.Path, res, err)
		return
	}
	after := pfTree(m)
	if maps.Equal(after, before) {
		t.Errorf("%s: %s %s changed no file", why, op.Kind, op.Path)
	}
	undo, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, AllowErrors: allow, Ops: res.Undo})
	if err != nil {
		t.Errorf("%s: the Undo %v: %v", why, res.Undo, err)
		return
	}
	sameTree(t, why+": after the Undo", m, before)
	if _, err := p.Edit(context.Background(), canon.Edit{Base: undo.Revision, AllowErrors: allow, Ops: []canon.Op{op}}); err != nil {
		t.Errorf("%s: made again: %v", why, err)
	}
	sameTree(t, why+": made again", m, after)
}

// API.md W5, N2, N4, E22, E23 (DECISIONS 305, 562): the way out followed, a @files template placing
// each entry where it lies, the same Remove applies on the table with a value and on one without,
// and its Undo re-adds the file byte for byte.
func TestEditDirRemoveFollowed(t *testing.T) {
	files := map[string]string{"d/ts/a.json": duWide + "\n", "d/ts/b.json": "{\n  \"v\": 2\n}\n"}
	refused := drLaw("let ts: table T = load.dir(\"ts/**/*.json\")", files)
	unplacedRefused(t, "API.md W5, before the way out", refused, "d:ts.a", false)
	followed := drLaw("@files(\"ts/{id}.json\")\nlet ts: table T = load.dir(\"ts/**/*.json\")", files)
	drRoundTrip(t, "API.md W5, the way out followed", followed, canon.Remove("d:ts.a"), false)
	poisoned := maps.Clone(followed)
	poisoned["d/ts/b.json"] = duBad
	drRoundTrip(t, "API.md W5, the way out followed, a table with no value", poisoned, canon.Remove("d:ts.a"), true)
	// A template reading a field places the entry in its own directory, as the walk found it.
	const kinded = "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// Kind.\n  kind: String\n  /// V.\n  v: Int\n}\n\n/// Ts.\n"
	deep := map[string]string{
		"d/d.canon":     kinded + "@files(\"ts/{kind}/{id}.json\")\nlet ts: table T = load.dir(\"ts/**/*.json\")\n",
		"d/ts/x/a.json": "{\n  \"kind\": \"x\",\n  \"v\": 1\n}\n", "d/ts/y/b.json": "{\n  \"kind\": \"y\",\n  \"v\": 2\n}\n",
	}
	drRoundTrip(t, "API.md N2, a template reading a field", deep, canon.Remove("d:ts.a"), false)
}

// API.md N4, E23 (pins): a glob whose file directory is determined places the re-added entry, so
// its Remove applies and its Undo round-trips; the Remove of a stable table's entry is E4's first.
func TestEditDirRemovePlaced(t *testing.T) {
	law := drLaw("let ts: table T = load.dir(\"ts/*.json\")", map[string]string{"d/ts/a.json": duWide + "\n", "d/ts/b.json": "{\n  \"v\": 2\n}\n"})
	drRoundTrip(t, "API.md N4, one wildcard segment", law, canon.Remove("d:ts.a"), false)
	refusedTree(t, "API.md E4", duStable(drGlob(""))("{\n  \"v\": 2\n}\n"), canon.Edit{Ops: []canon.Op{canon.Remove("d:ts.a")}}, canon.ErrStableKey)
}

// drNoFileLaws are the laws whose elements N1 gives no file: an unkeyed list of K and of Int a
// load.dir reads, a table a load.dir reads in a record let and in a list's element.
type drNoFileLaws struct{ unkeyed, ints, nested, inList map[string]string }

// drNoFile is drNoFileLaws, each element file valid.
func drNoFile() drNoFileLaws {
	two := map[string]string{"d/ts/a.json": duWide + "\n", "d/ts/b.json": dirValid}
	return drNoFileLaws{
		unkeyed: drSrc(drKRec+"let ts: [K] = load.dir(\"ts/*.json\")\n", map[string]string{"d/ts/a.json": drKFile("a"), "d/ts/b.json": drKFile("b")}),
		ints:    drSrc(dirRecord+"let ts: [Int] = load.dir(\"ts/*.json\")\n", map[string]string{"d/ts/a.json": "1\n", "d/ts/b.json": "2\n"}),
		nested:  drNested("load.dir(\"ts/*.json\")", two),
		inList:  drSrc(dirRecord+"/// R.\nrecord R {\n  /// Sub.\n  sub: table T\n}\n\n/// Rs.\nlet rs: [R] = [{ sub: load.dir(\"ts/*.json\") }]\n", two),
	}
}

// API.md N1, E23, W5; DECISIONS 466, 562: a Remove whose Undo would add back an element N1 gives no
// file (of a list no key names a file of, or of a load.dir below the root) is refused first, `order`
// with the load's way out, AllowErrors or not; so is that Add or AddEntry itself.
func TestEditDirRemoveNoFile(t *testing.T) {
	laws := drNoFile()
	unkeyed, nested := laws.unkeyed, laws.nested
	for _, c := range []struct {
		name string
		law  map[string]string
		op   canon.Op
	}{
		{"an unkeyed list's element", unkeyed, canon.Remove("d:ts[0]")},
		{"an Int list's element", laws.ints, canon.Remove("d:ts[1]")},
		{"a nested load.dir's entry", nested, canon.Remove("d:r.sub.a")},
		{"a load.dir's entry in a list's element", laws.inList, canon.Remove("d:rs[0].sub.a")},
		{"an Add to an unkeyed list", unkeyed, canon.Add("d:ts", canon.Obj{"k": canon.Str("c"), "v": canon.Int(3)})},
		{"an AddEntry to a nested load.dir", nested, canon.AddEntry("d:r.sub", canon.Key("c"), canon.Obj{"v": canon.Int(3)})},
	} {
		for _, allow := range []bool{false, true} {
			refusedWay(t, "API.md N1, "+c.name, c.law, drRefusal{c.op, drLoadWay, allow})
		}
	}
}

// API.md W5, E22 (DECISIONS 305, 562): the way out followed, a literal of its value in place of the
// load, the same Remove applies and its Undo gives every byte back.
func TestEditDirRemoveNoFileFollowed(t *testing.T) {
	unkeyed := drSrc(drKRec+"let ts: [K] = [{ k: \"a\", v: 1 }, { k: \"b\", v: 1 }]\n", nil)
	drRoundTrip(t, "API.md W5, an unkeyed list's literal", unkeyed, canon.Remove("d:ts[0]"), false)
	nested := drNested("{ a { v: 1, w: 4 }, b { v: 2 } }", nil)
	drRoundTrip(t, "API.md W5, a nested table's literal", nested, canon.Remove("d:r.sub.a"), false)
	// The Add and AddEntry the same way out serves (pins).
	drRoundTrip(t, "API.md W5, Add to an unkeyed list's literal", unkeyed, canon.Add("d:ts", canon.Obj{"k": canon.Str("c"), "v": canon.Int(3)}), false)
	drRoundTrip(t, "API.md W5, AddEntry to a nested table's literal", nested, canon.AddEntry("d:r.sub", canon.Key("c"), canon.Obj{"v": canon.Int(3)}), false)
}

// API.md E19 (pins): a broken element leaves a list or a record let no value, and E19 repairs from
// files only a root table: the Remove of the broken element, or of a good one, keeps the root's error.
func TestEditDirRemoveNoFileBroken(t *testing.T) {
	laws := drNoFile()
	unkeyed, nested := laws.unkeyed, laws.nested
	unkeyed["d/ts/b.json"] = "{\n  \"k\": \"b\",\n  \"v\": \"x\"\n}\n"
	nested["d/ts/b.json"] = dirBroken[1].content
	for _, c := range []struct {
		law  map[string]string
		path string
	}{{unkeyed, "d:ts[1]"}, {unkeyed, "d:ts[0]"}, {nested, "d:r.sub.b"}, {nested, "d:r.sub.a"}} {
		refusedTree(t, "API.md E19", c.law, canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Remove(c.path)}}, canon.ErrNoValue)
	}
}

// API.md N4, W5; DECISIONS 305, 562: an Add or AddEntry N4 cannot place (a glob naming no directory,
// no @files) is `order` with the @files way out, on a table with a value and on one without;
// followed, the AddEntry applies and its Undo round-trips.
func TestEditDirAddUnplaced(t *testing.T) {
	add := canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)})
	for _, allow := range []bool{false, true} {
		refusedWay(t, "API.md N4, `**`", drGlob("")(dirValid), drRefusal{add, drWay, allow})
		refusedWay(t, "API.md N4, several wildcard directories", drTwoDirs(dirValid), drRefusal{add, drWay, allow})
		refusedWay(t, "API.md N4, a keyed list", drKeyed(), drRefusal{canon.Add("d:ts", canon.Obj{"k": canon.Str("c"), "v": canon.Int(3)}), drWay, allow})
	}
	refusedWay(t, "API.md N4, a table with no value", drGlob("")(dirBroken[1].content), drRefusal{add, drWay, true})
	drRoundTrip(t, "API.md W5, the way out followed", drGlob("@files(\"ts/{id}.json\")\n")(dirValid), add, false)
}

// API.md E19, W2 (pins): an entry declared beside a load.dir is `E3103` (the let must be initialized
// with a literal), so the table has no value even with every file and the entry valid, and every
// Remove keeps the root's error, the glob placing a re-added entry or not.
func TestEditDirEntryBeside(t *testing.T) {
	for _, glob := range []string{"ts/**/*.json", "ts/*.json"} {
		law := drLaw("let ts: table T = load.dir(\""+glob+"\")", map[string]string{"d/ts/a.json": duWide + "\n", "d/x.canon": "/// X.\npackage d\n\n/// X.\nentry ts.x { v: 3 }\n"})
		p, _ := openEdit(t, law)
		res, err := p.Check(context.Background())
		literal := string(diag.E3103.Def().Code)
		if err != nil || !slices.ContainsFunc(res.Findings, func(f canon.Finding) bool { return f.Code == literal }) {
			t.Errorf("API.md W2, %s: check %v, %v; want %s", glob, res, err, literal)
		}
		for _, path := range []string{"d:ts.x", "d:ts.a"} {
			refusedTree(t, "API.md E19, "+glob, law, canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Remove(path)}}, canon.ErrNoValue)
		}
	}
}

// drMatchLaw is package d whose table and keyed list load.dir reads by `[ab]*.json` in ts and ks, ann
// before the list's let ("" for none), b given.
func drMatchLaw(ann, b string) map[string]string {
	src := dirRecord + "let ts: table T = load.dir(\"ts/[ab]*.json\")\n\n/// K.\nrecord K {\n  /// Id.\n  k: String\n  /// V.\n  v: Int\n}\n\n/// Ks.\n" +
		ann + "let ks: [K] keyed by k = load.dir(\"ks/[ab]*.json\")\n"
	return drSrc(src, map[string]string{"d/ts/a.json": duWide + "\n", "d/ts/b.json": b, "d/ks/a.json": drKFile("a")})
}

// API.md N4, W5; DECISIONS 305, 562: a key the glob's last segment cannot match is `order`. A table's
// key is its file's stem, so no template places it: no way out, with a value and without (`?` too).
// A keyed list's key is a field: @files places it, and followed, the Add applies and round-trips.
func TestEditDirAddUnmatched(t *testing.T) {
	entry := canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)})
	elem := canon.Add("d:ks", canon.Obj{"k": canon.Str("c"), "v": canon.Int(3)})
	for _, allow := range []bool{false, true} {
		refusedWay(t, "API.md N4, a table", drMatchLaw("", dirValid), drRefusal{entry, "", allow})
		refusedWay(t, "API.md N4, a keyed list", drMatchLaw("", dirValid), drRefusal{elem, drWay, allow})
	}
	refusedWay(t, "API.md N4, a table with no value", drMatchLaw("", dirBroken[1].content), drRefusal{entry, "", true})
	one := drLaw("let ts: table T = load.dir(\"ts/?.json\")", map[string]string{"d/ts/a.json": duWide + "\n"})
	refusedWay(t, "API.md N4, `?`", one, drRefusal{canon.AddEntry("d:ts", canon.Key("zz"), canon.Obj{"v": canon.Int(7)}), "", false})
	drRoundTrip(t, "API.md W5, the way out followed", drMatchLaw("@files(\"ks/a{k}.json\")\n", dirValid), elem, false)
}

// API.md E4, E20 (DECISIONS 466): an id the request itself locks is E4's first, before a Remove's
// `order`, on a stable table with a value and on one without.
func TestEditDirRemoveLockedByRequest(t *testing.T) {
	law := drSrc(dirRecord+"let ts: stable table T = load.dir(\"ts/**/*.json\")\n",
		map[string]string{"d/ts/x/a.json": duWide + "\n", "d/ts/y/b.json": dirValid, "d/canon.lock": "# canon.lock v1\ntable  d.ts  a\n"})
	ops := []canon.Op{canon.Set("d:ts.b.v", canon.Int(9)), canon.Remove("d:ts.b")}
	for _, allow := range []bool{false, true} {
		refusedTree(t, "API.md E4", law, canon.Edit{AllowErrors: allow, Ops: ops}, canon.ErrStableKey)
	}
	poisoned := maps.Clone(law)
	poisoned["d/ts/z/c.json"] = dirBroken[1].content
	refusedTree(t, "API.md E4, a table with no value", poisoned, canon.Edit{AllowErrors: true, Ops: ops}, canon.ErrStableKey)
}

// API.md N2, N4, E22 (a pin): a keyed list a `**` walk reads, given @files, places a new element, and
// the Add's Undo round-trips.
func TestEditDirKeyedAddFollowed(t *testing.T) {
	law := drSrc(drKRec+"@files(\"ts/{id}.json\")\nlet ts: [K] keyed by k = load.dir(\"ts/**/*.json\")\n", map[string]string{"d/ts/a.json": drKFile("a")})
	drRoundTrip(t, "API.md N2", law, canon.Add("d:ts", canon.Obj{"k": canon.Str("c"), "v": canon.Int(3)}), false)
}
