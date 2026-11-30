package edit_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// methodSrc is package d whose items an @files template places by the method %[1]s, which returns
// %[2]s with the body %[3]s; seaside's tag is long, ab's two letters.
const methodSrc = `package d

/// An item.
record Item {
  /// Its tag.
  tag: String = "seaside"

  /// Its folder.
  fn %[1]s(self) -> %[2]s {
    return %[3]s
  }
}

/// Items, each in its own file.
@files("items/{%[1]s}/{id}.canon")
let items: table Item = {}
`

// methodLaw is methodSrc with one entry file, under a project whose evaluation budget is budget,
// none for 0.
func methodLaw(m, result, body string, budget int) mapFS {
	project := projectCanon
	if budget > 0 {
		project = fmt.Sprintf("project acme {\n  canon: \"0.2\"\n  budget: %d\n}\n", budget)
	}
	return mapFS{
		"law/project.canon":         file(project),
		"law/d/d.canon":             file(fmt.Sprintf(methodSrc, m, result, body)),
		"law/d/items/sea/one.canon": file("package d\n\n/// One.\nentry items.one {}\n"),
	}
}

// requiredLaw is methodLaw("group", "String", "tag", 0) whose tag has no default, one entry stating it.
func requiredLaw() mapFS {
	law := methodLaw("group", "String", "tag", 0)
	law["law/d/d.canon"] = file(strings.Replace(string(law["law/d/d.canon"].Data), `tag: String = "seaside"`, "tag: String", 1))
	law["law/d/items/sea/one.canon"] = file("package d\n\n/// One.\nentry items.one { tag: \"sea\" }\n")
	return law
}

// methodStub is the tests' host whose @files method runs as run says.
type methodStub struct {
	evalHost
	run func(ctx context.Context) (value.Value, string, error)
}

func (h methodStub) Method(ctx context.Context, _ check.Object, _ *value.Record) (value.Value, string, error) {
	return h.run(ctx)
}

// noMethods is a host without the capability to run a method.
type noMethods struct{ wire.Host }

// addTwo is an AddEntry into methodSrc's items, whose path runs the template's method.
var addTwo = edit.Operation{Kind: edit.OpAddEntry, Path: "d:items", Key: edit.Key("two"), Value: edit.Obj{"tag": edit.Str("ab")}}

// API.md N2, X2 (DECISIONS 570): a failed run is ErrBadValue `budget`, its first code (a value too), "" for a
// poisoned read or a field left out with no default, or a refused value named; an evaluator fault, a method it
// refuses to run or a host without the capability is ErrInternal; nothing is written.
func TestFilesMethodFailures(t *testing.T) {
	str, soft := &value.Str{V: "x"}, string(diag.E3204.Def().Code)
	stub := func(v value.Value, code string, err error) func(*build.Analysis) wire.Host {
		return func(a *build.Analysis) wire.Host {
			return methodStub{newEvalHost(a), func(context.Context) (value.Value, string, error) { return v, code, err }}
		}
	}
	cases := []struct {
		name   string
		law    mapFS
		host   func(*build.Analysis) wire.Host
		got    string // "": the AddEntry leaves the tag out
		detail string
		inner  bool // ErrInternal
	}{
		{"budget", methodLaw("heavy", "Int", "[i * i for i in 0..1000].len()", 200), build.EditHost, "heavy()", "budget", false},
		{"slice", methodLaw("group", "String", "tag[0..3]", 0), build.EditHost, "group()", string(diag.E4002.Def().Code), false},
		{"a value and a finding", methodLaw("group", "String", "tag", 0), stub(str, soft, nil), "group()", soft, false},
		{"a value held in error", methodLaw("group", "String", "tag", 0), stub(nil, "", eval.ErrMethodFailed), "group()", "", false},
		{"a path's text", methodLaw("cut", "String", `tag[0..1] + "/"`, 0), build.EditHost, `cut() = "a/"`, "template value not usable in a path", false},
		{"a field left out with no default", requiredLaw(), build.EditHost, "", "", false},
		{"internal", methodLaw("group", "String", "tag", 0), stub(nil, "", eval.ErrMethodInternal), "", "", true},
		{"not runnable", methodLaw("group", "String", "tag", 0), stub(nil, "", eval.ErrNotRunnable), "", "", true},
		{"no capability", methodLaw("group", "String", "tag", 0), func(a *build.Analysis) wire.Host { return noMethods{newEvalHost(a)} }, "", "", true},
	}
	for _, c := range cases {
		s := open(t, c.law, nil, "", "d")
		s.env.Host = c.host
		op, got := addTwo, c.got
		if got == "" && !c.inner {
			op.Value, got = edit.Obj{}, "group()" // the required tag left out
		}
		plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
		var ve *edit.ValueError
		switch {
		case plan != nil:
			t.Errorf("%s: planned, want refused, nothing written", c.name)
		case c.inner && (!errors.Is(err, edit.ErrInternal) || errors.Is(err, edit.ErrBadValue)):
			t.Errorf("%s: %v, want ErrInternal (API.md X2)", c.name, err)
		case !c.inner && (!errors.As(err, &ve) || ve.Got != got || ve.Detail != c.detail):
			t.Errorf("%s: %v, want ErrBadValue got %s, Detail %q", c.name, err, got, c.detail)
		}
	}
}

// API.md N2 (DECISIONS 570): a run cancelled returns the context's error, not ErrBadValue nor
// ErrInternal; a broken method is never run: ErrBadValue `broken`, reachable with AllowErrors.
func TestFilesMethodCancelledOrBroken(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := open(t, methodLaw("group", "String", "tag", 0), nil, "", "d")
	s.env.Host = func(a *build.Analysis) wire.Host {
		return methodStub{newEvalHost(a), func(ctx context.Context) (value.Value, string, error) { cancel(); return nil, "", ctx.Err() }}
	}
	plan, err := edit.Apply(ctx, s.env, s.snap, edit.Request{Ops: []edit.Operation{addTwo}})
	if !errors.Is(err, context.Canceled) || errors.Is(err, edit.ErrInternal) || errors.Is(err, edit.ErrBadValue) || plan != nil {
		t.Errorf("cancelled: %v, want context.Canceled alone", err)
	}
	ran := false
	b := open(t, methodLaw("group", "String", "1", 0), nil, "", "d")
	b.env.Host = func(a *build.Analysis) wire.Host {
		return methodStub{newEvalHost(a), func(context.Context) (value.Value, string, error) { ran = true; return nil, "", nil }}
	}
	plan, err = edit.Apply(context.Background(), b.env, b.snap, edit.Request{Ops: []edit.Operation{addTwo}, AllowErrors: true})
	var ve *edit.ValueError
	if !errors.As(err, &ve) || ve.Got != "group()" || ve.Detail != "broken" || ran || plan != nil {
		t.Errorf("broken: %v (ran %v), want ErrBadValue got group(), Detail broken, never run", err, ran)
	}
}

// jobNoneSrc is package d whose items an @files template places by the optional field job.
const jobNoneSrc = `package d

/// A job.
enum Job {
  /// A knight.
  KNIGHT
}

/// What a quest counts.
enum Goal { kill, collect }

/// What a quest aims at, by goal.
type Target(g: Goal) = match g {
  kill => String(1..)
  collect => Int(1..)
}

/// An item.
record Item {
  /// The job it is for, none for every job.
  job: Job?
  /// What it counts.
  goal: Goal = kill
  /// What it aims at.
  target: Target(goal)?
}

/// Items, each in its own file.
@files("items/{job}/{id}.canon")
let items: table Item = {}
`

// jobNoneLaw is jobNoneSrc with a placed entry, an entry without a job, and one without a job held in error
// (E3802: its target is no Int).
var jobNoneLaw = mapFS{
	"law/project.canon":            file(projectCanon),
	"law/d/d.canon":                file(jobNoneSrc),
	"law/d/items/KNIGHT/one.canon": file("package d\n\n/// One.\nentry items.one { job: KNIGHT }\n"),
	"law/d/items/any/two.canon":    file("package d\n\n/// Two.\nentry items.two {}\n"),
	"law/d/items/any/bad.canon":    file("package d\n\n/// Bad.\nentry items.bad { goal: collect, target: \"wolf\" }\n"),
}

// API.md N2, W5, E22 (DECISIONS 570): a Remove its template cannot place (a none field, a failed run) is `order`
// with the way out, nothing written, AllowErrors or not; one held in error removes; a placed one undoes.
func TestFilesRemoveRefused(t *testing.T) {
	remove := func(path string) []edit.Operation { return []edit.Operation{{Kind: edit.OpRemove, Path: path}} }
	for _, c := range []struct {
		name string
		law  mapFS
		path string
	}{
		{"a none field", jobNoneLaw, "d:items.two"},
		{"a method's failed run", methodLaw("group", "String", "tag[0..9]", 0), "d:items.one"},
	} {
		for _, allow := range []bool{false, true} {
			s := open(t, c.law, nil, "", "d")
			plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: remove(c.path), AllowErrors: allow})
			var ne *edit.NotEditableError
			if !errors.As(err, &ne) || ne.Reason != edit.ReasonOrder || ne.Detail != edit.WayFix || plan != nil {
				t.Errorf("%s, AllowErrors %v: %v, want order %q, nothing written", c.name, allow, err, edit.WayFix)
			}
		}
	}
	if _, after, ok := applyIn(t, "held in error", jobNoneLaw, undoView{}, remove("d:items.bad")); ok && after["law/d/items/any/bad.canon"] != nil {
		t.Errorf("held in error: bad.canon is not deleted")
	}
	undoIn(t, undoSpec{name: "placed", fsys: jobNoneLaw, ops: remove("d:items.one"), views: [][]string{nil}})
}

// API.md W5, N2 (DECISIONS 570): following the way out makes the same Remove pass, and its Undo apply:
// the none field set; a sound method, with AllowErrors too; a broken method is refused (the api test
// follows one through its fix).
func TestFilesRemoveFollowed(t *testing.T) {
	set := edit.Operation{Kind: edit.OpSet, Path: "d:items.two.job", Value: edit.Member("KNIGHT")}
	_, setLaw, ok := applyIn(t, "set the field", jobNoneLaw, undoView{}, []edit.Operation{set})
	if !ok {
		return
	}
	for _, c := range []struct {
		name  string
		law   mapFS
		path  string
		allow bool
	}{
		{"the field set", setLaw, "d:items.two", false},
		{"a sound method", methodLaw("group", "String", "tag[0..3]", 0), "d:items.one", false},
		{"a sound method, with AllowErrors", methodLaw("group", "String", "tag[0..3]", 0), "d:items.one", true},
	} {
		ops := []edit.Operation{{Kind: edit.OpRemove, Path: c.path}}
		s := open(t, c.law, nil, "", "d")
		plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops, AllowErrors: c.allow})
		if err != nil {
			t.Errorf("%s: %v, want the Remove applied", c.name, err)
			continue
		}
		after := open(t, written(c.law, plan), nil, "", "d")
		if _, err := edit.Apply(context.Background(), after.env, after.snap, edit.Request{Ops: plan.Undo, AllowErrors: c.allow}); err != nil {
			t.Errorf("%s: Undo %+v: %v", c.name, plan.Undo, err)
		}
	}
	broken := methodLaw("group", "String", "1", 0)
	s := open(t, broken, nil, "", "d")
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{{Kind: edit.OpRemove, Path: "d:items.one"}}, AllowErrors: true})
	var ne *edit.NotEditableError
	if !errors.As(err, &ne) || ne.Detail != edit.WayFix {
		t.Errorf("a broken method, AllowErrors: %v, want order %q", err, edit.WayFix)
	}
}

// draftCase is a law, its layers and packages, and an operation whose Undo, built as an edit's, Apply
// refuses (with AllowErrors when allow).
type draftCase struct {
	name   string
	law    mapFS
	layers []string
	pkgs   []string
	op     edit.Operation
	allow  bool
}

// typedRemoveFS is typedFilesFS with an entry of e whose recreated file could not name its type (480).
func typedRemoveFS() mapFS {
	fs := typedFilesFS()
	fs["law/e/q/one.canon"] = file("package e\n\nimport d\n\n/// One.\nentry et.one { k: b, t: d.RB { x: 1 } }\n")
	return fs
}

// dirNoneLaw is a load.dir whose @files template reads an optional field, one element without it.
var dirNoneLaw = mapFS{
	"law/project.canon": file(projectCanon),
	"law/d/d.canon": file("package d\n\n/// G.\nrecord G {\n  /// Group.\n  g: String?\n}\n\n" +
		"/// Gs.\n@files(\"gs/{g}/{id}.json\")\nlet gs: table G = load.dir(\"gs/**/*.json\")\n"),
	"law/d/gs/x/a.json": file("{}\n"),
}

// API.md V13 (DECISIONS 466, 474, 480, 570): a Draft has no Undo, so no Undo refusal meets it: N2's placement,
// 480's typed file, a load.dir template's (591), the replay under a layer (466); the same edit is still refused.
func TestDraftNotRefusedForUndo(t *testing.T) {
	cases := []draftCase{
		{"a none field", jobNoneLaw, nil, []string{"d"}, edit.Operation{Kind: edit.OpRemove, Path: "d:items.two"}, false},
		{"a method's failed run", methodLaw("group", "String", "tag[0..9]", 0), nil, []string{"d"}, edit.Operation{Kind: edit.OpRemove, Path: "d:items.one"}, false},
		{"a typed literal's file", typedRemoveFS(), nil, []string{"d", "e"}, edit.Operation{Kind: edit.OpRemove, Path: "e:et.one"}, false},
		{"a load.dir template", dirNoneLaw, nil, []string{"d"}, edit.Operation{Kind: edit.OpRemove, Path: "d:gs.a"}, false},
		{"the replay under a layer", caseLineFS(), caseLineRefusals[0].layers, []string{"d"}, caseLineRefusals[0].op, true},
	}
	for _, c := range cases {
		s := open(t, c.law, c.layers, "", c.pkgs...)
		ops := []edit.Operation{c.op}
		if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops, AllowErrors: c.allow}); err == nil {
			t.Errorf("%s: an edit applies, want its Undo refused", c.name)
		}
		for _, allow := range []bool{false, c.allow} {
			plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops, AllowErrors: allow, Draft: true})
			if err != nil || plan == nil || plan.Undo != nil {
				t.Errorf("%s, AllowErrors %v: a Draft gives %v, want planned with no Undo", c.name, allow, err)
			}
		}
	}
}

// verifiedSrc is package d whose items a method of their job places, with a dependent field.
const verifiedSrc = `package d

/// A job.
enum Job {
  /// A knight.
  KNIGHT
}

/// A kind.
enum K { p, q }

/// A value of a kind.
type Pick(k: K) = match k {
  p => Int
  q => String
}

/// An item.
record Item {
  /// The job it is for, none for every job.
  job: Job?
  /// Its kind.
  k: K = p
  /// A value of its kind.
  v: Pick(k)?

  /// The folder of its job.
  fn folder(self) -> String {
    return match job {
      none => "Common"
      KNIGHT => "Knight"
    }
  }
}

/// Items, each in its own file.
@files("items/{folder}/{id}.canon")
let items: table Item = {}
`

// verifiedLaw is verifiedSrc with an entry at its template path and one filed by hand elsewhere.
func verifiedLaw() mapFS {
	return mapFS{
		"law/project.canon":              file(projectCanon),
		"law/d/d.canon":                  file(verifiedSrc),
		"law/d/items/Knight/one.canon":   file("package d\n\n/// One.\nentry items.one { job: KNIGHT, v: 1 }\n"),
		"law/d/items/Misfiled/two.canon": file("package d\n\n/// Two, filed by hand.\nentry items.two { job: KNIGHT }\n"),
	}
}

// API.md N1, N2, N6, E22 (DECISIONS 570): AddEntry places an item by its method, with a job and without (its
// default); the Undo gives every file back byte for byte, the directory it created removed.
func TestFilesMethodAddUndone(t *testing.T) {
	ops := []edit.Operation{
		{Kind: edit.OpAddEntry, Path: "d:items", Key: edit.Key("three"), Value: edit.Obj{"job": edit.Member("KNIGHT")}},
		{Kind: edit.OpAddEntry, Path: "d:items", Key: edit.Key("four"), Value: edit.Obj{}},
	}
	if _, f1, ok := applyIn(t, "added", verifiedLaw(), undoView{}, ops); ok && (f1["law/d/items/Knight/three.canon"] == nil || f1["law/d/items/Common/four.canon"] == nil) {
		t.Errorf("added: %v, want items/Knight/three.canon and items/Common/four.canon", slices.Sorted(maps.Keys(f1)))
	}
	undoOnceFiles(t, "added", verifiedLaw(), ops)
}

// API.md E22, E23, N2 (DECISIONS 273, 570): an Undo the edit verifies (several operations, one on a
// dependent field) recreates an entry removed off its template path at the path the method gives,
// which verification accepts; the Undo restores every value.
func TestFilesMethodUndoVerified(t *testing.T) {
	law := verifiedLaw()
	ops := []edit.Operation{
		{Kind: edit.OpSet, Path: "d:items.one.v", Value: edit.Int(5)},
		{Kind: edit.OpRemove, Path: "d:items.two"},
	}
	p1, f1, ok := applyIn(t, "verified", law, undoView{}, ops)
	if !ok {
		return
	}
	_, f2, ok := applyIn(t, "verified, Undo", f1, undoView{}, p1.Undo)
	if !ok {
		return
	}
	sameIn(t, "verified, Undo", law, f2, nil)
	if f2["law/d/items/Knight/two.canon"] == nil {
		t.Errorf("verified, Undo: two is not recreated at items/Knight/two.canon: %v", slices.Sorted(maps.Keys(f2)))
	}
}
