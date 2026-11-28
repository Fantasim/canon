package canon_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// fmWay is DECISIONS 570's way out of a Remove whose Undo the let's @files template could not place.
const fmWay = "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path"

// fmSrc is package d whose items a method of their job and one of their tag place; %s is the body of
// group, the tag's folder.
const fmSrc = `package d

/// A job.
enum Job {
  /// A knight.
  KNIGHT
}

/// An item.
record Item {
  /// The job it is for, none for every job.
  job: Job?
  /// Its tag.
  tag: String = "seaside"

  /// The folder of its job.
  fn jobFolder(self) -> String {
    return match job {
      none => "Common"
      KNIGHT => "Knight"
    }
  }

  /// The folder of its tag.
  fn group(self) -> String {
    return %s
  }
}

/// Items, each in its own file.
@files("items/{jobFolder}/{group}/{id}.canon")
let items: table Item = {}

/// Jobs, each in its own file by its job.
@files("jobs/{job}/{id}.canon")
let jobs: table Item = {}
`

// fmLaw is fmSrc with group's body: an item at its template path, one filed by hand elsewhere, and a
// job entry without a job.
func fmLaw(group string) map[string]string {
	return map[string]string{
		"project.canon":                editLaw["project.canon"],
		"d/d.canon":                    strings.Replace(fmSrc, "%s", group, 1),
		"d/items/Knight/sea/one.canon": "package d\n\n/// One.\nentry items.one { job: KNIGHT }\n",
		"d/items/Misfiled/two.canon":   "package d\n\n/// Two, filed by hand.\nentry items.two { job: KNIGHT }\n",
		"d/jobs/any/nojob.canon":       "package d\n\n/// No job, filed by hand.\nentry jobs.nojob {}\n",
	}
}

// fmOpen opens law with layers active, and its file system.
func fmOpen(t *testing.T, law map[string]string, layers ...string) (*canon.Project, *memFS) {
	t.Helper()
	opts := project(law)
	opts.Layers = layers
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p, opts.FS.(*memFS)
}

// API.md N1, N2, E22 (DECISIONS 570): AddEntry places items by their methods, with a job and without; the
// Undo gives the base back byte for byte; a Remove's Undo recreates the entry at its template path, and
// the project checks clean.
func TestFilesMethodUndo(t *testing.T) {
	ctx := context.Background()
	p, m := fmOpen(t, fmLaw("tag[0..3]"))
	base := pfTree(m)
	res, err := p.Edit(ctx, canon.Edit{Ops: []canon.Op{
		canon.AddEntry("d:items", canon.Key("three"), canon.Obj{"job": canon.Member("KNIGHT"), "tag": canon.Str("riverbank")}),
		canon.AddEntry("d:items", canon.Key("four"), canon.Obj{}),
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"/law/d/items/Knight/riv/three.canon", "/law/d/items/Common/sea/four.canon"} {
		if _, ok := pfTree(m)[f]; !ok {
			t.Errorf("AddEntry: no %s", f)
		}
	}
	if _, err := p.Edit(ctx, canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if got := pfTree(m); len(got) != len(base) {
		t.Errorf("Undo: %d files, want %d", len(got), len(base))
	}
	sameTree(t, "the AddEntry's Undo", m, base)
	res, err = p.Edit(ctx, canon.Edit{Ops: []canon.Op{canon.Remove("d:items.two")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Edit(ctx, canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
		t.Fatalf("Remove's Undo: %v", err)
	}
	if _, ok := pfTree(m)["/law/d/items/Knight/sea/two.canon"]; !ok {
		t.Errorf("the Remove's Undo does not recreate two at items/Knight/sea/two.canon")
	}
	if c, err := p.Check(ctx); err != nil || c.HasErrors() {
		t.Errorf("Check after the Undo: %v, %+v", err, c)
	}
}

// fmSession is an open project and its file system.
type fmSession struct {
	p *canon.Project
	m *memFS
}

// fmRefused fails the test unless op on s is NotEditable `order` with the way out, nothing written.
func fmRefused(t *testing.T, why string, s fmSession, op canon.Op, allow bool) {
	t.Helper()
	p, m := s.p, s.m
	before := pfTree(m)
	res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{op}, AllowErrors: allow})
	ne, ok := isErr[*canon.NotEditableError](err, canon.ErrNotEditable)
	if !ok || ne.Reason != canon.ReasonOrder || ne.Detail != fmWay || res != nil && res.Applied {
		t.Errorf("%s: %v, want order %q", why, err, fmWay)
	}
	sameTree(t, why+": nothing written", m, before)
}

// API.md W5, N2 (DECISIONS 570): the way out followed makes the same Remove pass, and its Undo apply: the
// none field set; a method that fails whatever the fields hold fixed; with AllowErrors, a broken method's
// declaration fixed.
func TestFilesRemoveFollowed(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, group, path string
		allow             bool
		follow            canon.Op
	}{
		{"the field set", "tag[0..3]", "d:jobs.nojob", false, canon.Set("d:jobs.nojob.job", canon.Member("KNIGHT"))},
		{"the failing method fixed", "tag[0..99]", "d:items.one", false, canon.Op{}},
		{"the broken method fixed", "1", "d:items.one", true, canon.Op{}},
	} {
		p, m := fmOpen(t, fmLaw(c.group))
		fmRefused(t, c.name+", before", fmSession{p, m}, canon.Remove(c.path), c.allow)
		if c.follow.Path != "" {
			if _, err := p.Edit(ctx, canon.Edit{Ops: []canon.Op{c.follow}}); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		} else {
			if err := m.WriteFile("/law/d/d.canon", []byte(fmLaw("tag[0..3]")["d/d.canon"])); err != nil {
				t.Fatal(err)
			}
		}
		res, err := p.Edit(ctx, canon.Edit{Ops: []canon.Op{canon.Remove(c.path)}, AllowErrors: c.allow})
		if err != nil {
			t.Errorf("%s: %v, want the Remove applied", c.name, err)
			continue
		}
		if _, err := p.Edit(ctx, canon.Edit{Base: res.Revision, Ops: res.Undo, AllowErrors: c.allow}); err != nil {
			t.Errorf("%s: Undo %v: %v", c.name, res.Undo, err)
		}
	}
}

// fmAsk is a Draft's op, the path it is evaluated at, and whether its edit is made with AllowErrors.
type fmAsk struct {
	path  string
	op    canon.Op
	allow bool
}

// fmDraft fails the test unless the Draft a.op, evaluated at a.path on s, is refused at no op (a value the
// draft leaves uncomputed is not a refusal), while the same op as an edit still is, nothing written.
func fmDraft(t *testing.T, why string, s fmSession, a fmAsk) {
	t.Helper()
	p, m, path, op, allow := s.p, s.m, a.path, a.op, a.allow
	before := pfTree(m)
	_, err := p.Evaluate(context.Background(), canon.EvalRequest{Path: path, Draft: []canon.Op{op}})
	if pe, uncomputed := isErr[*canon.PathError](err, canon.ErrNoValue); err != nil && (!uncomputed || pe.Op != -1) {
		t.Errorf("%s: the Draft is refused: %v", why, err)
	}
	if res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{op}, AllowErrors: allow}); err == nil || res != nil && res.Applied {
		t.Errorf("%s: the edit applies, want it refused for its Undo", why)
	}
	sameTree(t, why+": nothing written", m, before)
}

// API.md V13 (DECISIONS 474, 570): a Draft Remove of the entry without a job is not refused.
func TestFilesRemoveDraft(t *testing.T) {
	p, m := fmOpen(t, fmLaw("tag[0..3]"))
	fmDraft(t, "a none field", fmSession{p, m}, fmAsk{"d:jobs", canon.Remove("d:jobs.nojob"), false})
}

// API.md V13, N5 (DECISIONS 474, 480): a Draft Remove of an entry whose recreated file could name no type
// of another package is not refused; the edit still is.
func TestDraftTypedRemoveNotRefused(t *testing.T) {
	p, m := fmOpen(t, map[string]string{
		"project.canon": editLaw["project.canon"],
		"d/d.canon": "package d\n\n/// A kind.\nenum K { a, b }\n\n/// A.\nrecord RA {\n  /// X.\n  x: Int = 0\n}\n\n" +
			"/// B.\nrecord RB {\n  /// X.\n  x: Int = 5\n}\n\n/// What a kind holds.\ntype Pick(k: K) = match k {\n  a => RA\n  b => RB\n}\n\n" +
			"/// A dependent field.\nrecord OT {\n  /// Its kind.\n  k: K = a\n  /// What it holds.\n  t: Pick(k) = {}\n}\n",
		"e/e.canon":     "package e\n\nimport d\n\n/// Filed.\n@files(\"q/{id}.canon\")\nlet et: table d.OT = {}\n",
		"e/q/one.canon": "package e\n\nimport d\n\n/// One.\nentry et.one { k: b, t: d.RB { x: 1 } }\n",
	})
	fmDraft(t, "a typed literal's file", fmSession{p, m}, fmAsk{"e:et", canon.Remove("e:et.one"), false})
}

// API.md V13, E22 (DECISIONS 466, 474): with a layer active, a Draft whose Undo the replay would refuse
// (the layer's line left in error) is not refused; the edit, with AllowErrors, still is.
func TestDraftLayerReplayNotRefused(t *testing.T) {
	c := caseLineCases[0]
	p, m := caseLineOpen(t, c.layer)
	fmDraft(t, c.name, fmSession{p, m}, fmAsk{"d:bb", c.op, true})
}

// API.md V13, N4 (DECISIONS 474, 583, 591): a Draft Remove of a load.dir element whose Undo N4 could not
// place (no @files, `**` in the glob) is not refused; the edit still is.
func TestDraftDirRemoveNotRefused(t *testing.T) {
	p, m := fmOpen(t, map[string]string{
		"project.canon": editLaw["project.canon"],
		"d/d.canon":     "package d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int = 0\n}\n\n/// Ts.\nlet ts: table T = load.dir(\"ts/**/*.json\")\n",
		"d/ts/x/a.json": "{\n  \"v\": 1\n}\n",
		"d/ts/x/b.json": "{\n  \"v\": 2\n}\n",
	})
	fmDraft(t, "NB2's shape", fmSession{p, m}, fmAsk{"d:ts", canon.Remove("d:ts.a"), false})
}

// API.md N2 (DECISIONS 570): a cancelled context returns context.Canceled; with AllowErrors, a broken
// method gives ErrBadValue whose Detail is `broken`, nothing written.
func TestFilesMethodFailures(t *testing.T) {
	p, _ := fmOpen(t, fmLaw("tag[0..3]"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	add := canon.AddEntry("d:items", canon.Key("three"), canon.Obj{})
	if _, err := p.Edit(ctx, canon.Edit{Ops: []canon.Op{add}}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v, want context.Canceled", err)
	}
	b, bm := fmOpen(t, fmLaw("1"))
	before := pfTree(bm)
	_, err := b.Edit(context.Background(), canon.Edit{Ops: []canon.Op{add}, AllowErrors: true})
	if ve, ok := isErr[*canon.ValueError](err, canon.ErrBadValue); !ok || ve.Got != "group()" || ve.Detail != "broken" {
		t.Errorf("broken: %v, want ErrBadValue got group(), Detail broken", err)
	}
	sameTree(t, "broken: nothing written", bm, before)
}
