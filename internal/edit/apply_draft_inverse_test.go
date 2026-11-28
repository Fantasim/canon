package edit_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// inverseRefused is an op Apply refuses for an inverse it cannot write, on a law, and the error.
type inverseRefused struct {
	name string
	law  mapFS
	op   edit.Operation
	want error
}

// inverseRows runs each row in package d: the edit is refused with its error, with AllowErrors or
// without; its Draft, which builds no Undo, is planned and writes a change.
func inverseRows(t *testing.T, rows []inverseRefused) {
	t.Helper()
	for _, c := range rows {
		for _, allow := range []bool{false, true} {
			s := open(t, c.law, nil, "", "d")
			plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{c.op}, AllowErrors: allow})
			if !errors.Is(err, c.want) || plan != nil {
				t.Errorf("%s, AllowErrors %v: %v, want %v, nothing planned", c.name, allow, err, c.want)
			}
		}
		draftPlanned(t, c.law, c.op)
	}
}

// calcSrc has a table with no value (bad's m is no Int) whose entry calc states n by an expression,
// and a root with no value whose initializer is no literal.
const calcSrc = `package d

/// An item.
record Item {
  /// N.
  n: Int = 0
  /// M.
  m: Int = 0
}

/// Items.
let items: table Item = {
  /// Calc.
  calc { n: 1 + 2 }
  /// Bad.
  bad { m: "x" }
}

/// A total.
let total: Int = 1 + "a"
`

var calcLaw = mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(calcSrc)}

// API.md E19, E22, V13 (DECISIONS 474 clarified, 508): on a root with no value, a Set or Reset written
// from source whose inverse would carry back an old text that is no literal keeps the root's ErrNoValue
// as an edit; as a Draft, which carries nothing back, it is planned.
func TestDraftStaticSetCarries(t *testing.T) {
	inverseRows(t, []inverseRefused{
		{"Set of the field", calcLaw, edit.Operation{Kind: edit.OpSet, Path: "d:items.calc.n", Value: edit.Int(3)}, edit.ErrNoValue},
		{"Reset of the field", calcLaw, edit.Operation{Kind: edit.OpReset, Path: "d:items.calc.n"}, edit.ErrNoValue},
		{"Set of the entry", calcLaw, edit.Operation{Kind: edit.OpSet, Path: "d:items.calc", Value: edit.Source(`{ n: 4 }`)}, edit.ErrNoValue},
		{"Set of a root no table", calcLaw, edit.Operation{Kind: edit.OpSet, Path: "d:total", Value: edit.Int(3)}, edit.ErrNoValue},
	})
}

// filesCaseSrc is a load.dir with @files whose template reads a field of one case of a variant.
const filesCaseSrc = `package d

/// A shape.
variant Shape {
  /// A circle.
  circle {
    /// R.
    r: Int = 1
  }
  /// A square.
  square {
    /// Side.
    side: Int = 1
  }
}

/// A placed item.
record Placed {
  /// Shape.
  sh: Shape = circle {}
}

/// Placed items, filed by their circle's r.
@files("ps/{sh.r}/{id}.json")
let ps: table Placed = load.dir("ps/*/*.json")
`

// filesCaseLaw has ps holding a square, which the template cannot place, and a circle.
var filesCaseLaw = mapFS{
	"law/project.canon": file(projectCanon),
	"law/d/d.canon":     file(filesCaseSrc),
	"law/d/ps/1/c.json": file("{\n  \"sh\": {\n    \"kind\": \"square\",\n    \"side\": 2\n  }\n}\n"),
	"law/d/ps/1/e.json": file("{}\n"),
}

// API.md N2, W5, E22, V13 (DECISIONS 570, 591): a load.dir Remove whose @files template reads a field the
// element's case lacks is `order` with the way out, never internal, AllowErrors or not; Editable, judging a
// path, gives none (the value decides); its Draft is planned.
func TestDirTemplateCaseRemove(t *testing.T) {
	op := wayOp(edit.OpRemove, "d:ps.c")
	if got := askWay(t, filesCaseLaw, nil, "", op); got.editReason != edit.ReasonNone || got.applyReason != edit.ReasonOrder || got.applyWay != edit.WayFix {
		t.Errorf("Editable %d %q, Apply %d %q; want editable, Apply order %q", got.editReason, got.editWay, got.applyReason, got.applyWay, edit.WayFix)
	}
	if way := allowedWay(t, filesCaseLaw, nil, "", op); way != edit.WayFix {
		t.Errorf("Apply with AllowErrors: way %q, want %q", way, edit.WayFix)
	}
	draftPlanned(t, filesCaseLaw, op)
}

// API.md V13, N4, W5, W10 (DECISIONS 474 clarified, 583, 591): while a layer is active, a base edit's path
// is judged on the session too; a Draft of a Remove refused for its Undo alone is planned there as well.
func TestDraftDirRemoveLayersActive(t *testing.T) {
	law := maps.Clone(placeLaw)
	law["law/d/q.canon"] = file("package d\n\n/// A Q.\nrecord Q {\n  /// N.\n  n: Int = 0\n}\n\n/// A q.\nlet q: Q = {}\n")
	law["law/d/x.layer.canon"] = file("package d\nlayer x\n\namend q {\n  n: 2\n}\n")
	op := wayOp(edit.OpRemove, "d:ts.a")
	s := open(t, law, []string{"x"}, "", "d")
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
	refusedAs(t, "an edit", err, edit.ReasonOrder, "")
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, Draft: true})
	if err != nil || plan == nil || plan.Undo != nil || len(plan.Changes) == 0 {
		t.Errorf("as a Draft: %v, want planned with no Undo", err)
	}
}

// API.md E22, M7, V13 (DECISIONS 171, 466, 474 clarified): an edit whose inverse, bound for Canon text,
// would print a literal as another branch, its own or a cascade's, is refused with that ValueError; its
// Draft, which prints no inverse, is planned.
func TestDraftUnreadInverse(t *testing.T) {
	inverseRows(t, []inverseRefused{
		{"a list and a map, whole root", typedUndoFS(), setAt("s2", edit.Obj{"k": edit.Member("a")}), edit.ErrBadValue},
		{"a first-branch case written qualified", typedUndoFS(), setAt("va", edit.Obj{}), edit.ErrBadValue},
		{"a case, by the driver's cascade", typedUndoFS(), setAt("vb.k", edit.Member("a")), edit.ErrBadValue},
	})
}

// API.md N2, V13 (DECISIONS 570): an AddEntry whose @files template reads a field the new element's case
// lacks is ErrBadValue, a ValueError naming the template's segment, never an internal error; so is its Draft.
func TestTemplateCaseAddEntry(t *testing.T) {
	op := edit.Operation{Kind: edit.OpAddEntry, Path: "d:ps", Key: edit.Key("f"), Value: edit.Source(`{ sh: square { side: 3 } }`)}
	for _, draft := range []bool{false, true} {
		s := open(t, filesCaseLaw, nil, "", "d")
		_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, Draft: draft})
		var ve *edit.ValueError
		if !errors.Is(err, edit.ErrBadValue) || !errors.As(err, &ve) || ve.Got != "{sh.r}" || ve.Detail != edit.DetailCaseLacks {
			t.Errorf("Draft %v: %v, want ErrBadValue, a ValueError naming {sh.r}, Detail %q", draft, err, edit.DetailCaseLacks)
		}
	}
}

// slotResetSrc has a record whose s's type its k computes, held by hs with s a let of the second branch.
const slotResetSrc = `package d

/// A key.
enum K { a, b }

/// What s holds, by k.
type Slot(k: K) = match k {
  a => [Int]
  b => [String]
}

/// A slot.
record S {
  /// K.
  k: K = a
  /// S.
  s: Slot(k) = []
}

/// A holder.
record HS {
  /// Inner.
  inner: S = {}
}

/// Strings.
let strs: [String] = ["x"]

/// The holder.
let hs: HS = { inner: { k: b, s: strs } }
`

// API.md W11, V1, V13 (DECISIONS 171, 474): a Reset inside an active edit layer's line writes the base value,
// here a list Canon text reads as another branch than its record computes: its own write is a ValueError, for
// an edit and a Draft alike, nothing written.
func TestDraftLayerResetUnread(t *testing.T) {
	law := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(slotResetSrc),
		"law/d/ly.layer.canon": file("package d\nlayer ly\n\namend hs {\n  inner: { k: b, s: [] }\n}\n")}
	op := edit.Operation{Kind: edit.OpReset, Path: "d:hs.inner.s"}
	for _, draft := range []bool{false, true} {
		s := open(t, law, []string{"ly"}, "ly", "d")
		plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, Draft: draft})
		var ve *edit.ValueError
		if !errors.As(err, &ve) || ve.Got != `["x"]` || plan != nil {
			t.Errorf("Draft %v: %v, want the ValueError of [\"x\"], nothing planned", draft, err)
		}
	}
}
