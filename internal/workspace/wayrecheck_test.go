package workspace_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/workspace"
)

// The way-out law: a's table tb, which b reads at one and the inactive layer qq amends at two, and a's
// enum Color, whose red pick holds; c's table ms, whose entries need hp, which the inactive layer hm
// amends; the inactive edit layer zz in a and in c, empty.
const (
	wrSrcA = "package a\n\n/// A row.\nrecord T {\n  /// Value.\n  v: Int\n}\n\n/// The rows.\nlet tb: table T = {\n  one { v: 1 }\n  three { v: 3 }\n  two { v: 2 }\n}\n\n" +
		"/// A colour.\nenum Color @codes(UInt8) {\n  red = 1\n  green = 2\n}\n\n/// The pick.\nlet pick: Color = red\n"
	wrSrcB = "package b\n\nimport a\n\n/// One's value.\nlet w: Int = a.tb.one.v\n"
	wrSrcC = "package c\n\n/// A monster.\nrecord M {\n  /// Hit points.\n  hp: Int\n}\n\n/// The monsters.\nlet ms: table M = {\n  wolf { hp: 1 }\n}\n"
)

// wrNoLayer is the way out W5 gives a `layer` refusal: the same op made without the edit layer.
const wrNoLayer = "make the edit without an edit layer"

// wrLaw is the way-out law's files.
func wrLaw() map[string]string {
	return map[string]string{
		"/law/project.canon": lawProject, "/law/a/a.canon": wrSrcA, "/law/b/b.canon": wrSrcB, "/law/c/c.canon": wrSrcC,
		"/law/a/zz.layer.canon": "package a\nlayer zz\n", "/law/c/zz.layer.canon": "package c\nlayer zz\n",
		"/law/a/qq.layer.canon": "package a\nlayer qq\n\namend tb {\n  two.v: 5\n}\n",
		"/law/c/hm.layer.canon": "package c\nlayer hm\n\namend ms {\n  wolf.hp: 5\n}\n",
	}
}

// wrRow is an edit under the inactive zz whose last op is refused `layer`: whether it gets the no-layer way
// out with AllowErrors off (strict) and on (allow), the refusal a withheld one meets when followed, and
// undoOnly for a refusal that is its Undo's alone, which a Draft never meets (DECISIONS 273, 474).
type wrRow struct {
	name          string
	ops           []edit.Operation
	strict, allow bool
	strictErr     error
	allowErr      error
	undoOnly      bool
}

func wrRemove(path string) edit.Operation { return edit.Operation{Kind: edit.OpRemove, Path: path} }

func wrSet(path string, v int64) edit.Operation {
	return edit.Operation{Kind: edit.OpSet, Path: path, Value: edit.Int(v)}
}

// wrBat adds to ms an entry without its required hp: ms then has no value.
var wrBat = edit.Operation{Kind: edit.OpAddEntry, Path: "c:ms", Key: edit.Key("bat"), Value: edit.Obj{}}

var wrRows = []wrRow{
	{"a Remove no one reads", []edit.Operation{wrRemove("a:tb.three")}, true, true, nil, nil, false},
	{"a Remove of what b reads", []edit.Operation{wrRemove("a:tb.one")}, false, true, workspace.ErrRejected, nil, false},
	{"a Remove of what qq amends", []edit.Operation{wrRemove("a:tb.two")}, false, true, workspace.ErrRejected, nil, false},
	{"an AddEntry leaving ms without a value, which hm amends", []edit.Operation{wrBat}, false, false, workspace.ErrRejected, edit.ErrNoValue, true},
	{"after zz amends one, a Remove no one reads", []edit.Operation{wrSet("a:tb.one.v", 7), wrRemove("a:tb.three")}, true, true, nil, nil, false},
	{"after zz amends three, its Remove", []edit.Operation{wrSet("a:tb.three.v", 7), wrRemove("a:tb.three")}, false, true, workspace.ErrRejected, nil, false},
	{"a Retire of a member no value holds", []edit.Operation{wrRetire("a:Color.green")}, true, true, nil, nil, false},
	{"a Retire of the member pick holds", []edit.Operation{wrRetire("a:Color.red")}, false, true, workspace.ErrRejected, nil, false},
}

func wrRetire(path string) edit.Operation { return edit.Operation{Kind: edit.OpRetire, Path: path} }

// wrEdit makes ops on a new project of the way-out law under edit layer, with AllowErrors allow.
func wrEdit(t *testing.T, ops []edit.Operation, layer string, allow bool) error {
	t.Helper()
	p := open(t, newMemFS(wrLaw()))
	req := workspace.EditRequest{Changes: workspace.Changes{Host: build.EditHost, EditLayer: layer, Ops: ops}, AllowErrors: allow}
	_, err := p.Edit(context.Background(), req)
	return err
}

// wrFollow makes row's ops as W5's way out says: those before the last under zz, then the last without
// an edit layer, on the files they left; the error of the first refused.
func wrFollow(t *testing.T, ops []edit.Operation, allow bool) error {
	t.Helper()
	fsys := newMemFS(wrLaw())
	p := open(t, fsys)
	last := len(ops) - 1
	steps := []workspace.Changes{{Host: build.EditHost, EditLayer: "zz", Ops: ops[:last]}, {Host: build.EditHost, Ops: ops[last:]}}
	for _, c := range steps {
		if len(c.Ops) == 0 {
			continue
		}
		if _, err := p.Edit(context.Background(), workspace.EditRequest{Changes: c, AllowErrors: allow}); err != nil {
			return err
		}
	}
	return nil
}

// API.md W5, E18, E19, E22 (DECISIONS 474, 591): a `layer` refusal gives the no-layer way out exactly when the
// op, made without the edit layer from the state reached, passes the re-check (importers, inactive layers)
// and with AllowErrors the Undo check: followed, a way out applies; one withheld meets the trial's refusal.
func TestWayOutNoLayerRechecked(t *testing.T) {
	for _, c := range wrRows {
		for _, allow := range []bool{false, true} {
			want, wantErr := c.strict, c.strictErr
			if allow {
				want, wantErr = c.allow, c.allowErr
			}
			name := fmt.Sprintf("%s, AllowErrors %v", c.name, allow)
			err := wrEdit(t, c.ops, "zz", allow)
			var oe *edit.OpError
			var ne *edit.NotEditableError
			if !errors.As(err, &oe) || !errors.As(err, &ne) || oe.Index != len(c.ops)-1 || ne.Reason != edit.ReasonLayer {
				t.Errorf("API.md W5, %s: %v, want refused layer at op %d", name, err, len(c.ops)-1)
				continue
			}
			if got := ne.Detail == wrNoLayer; got != want {
				t.Errorf("API.md W5, DECISIONS 591, %s: way out %q, want the no-layer one %v", name, ne.Detail, want)
			}
			followed := wrFollow(t, c.ops, allow)
			switch {
			case want && followed != nil:
				t.Errorf("API.md W5, %s: the way out followed: %v, want it applied", name, followed)
			case !want && !errors.Is(followed, wantErr):
				t.Errorf("API.md E19, E22, %s: the op made without the edit layer: %v, want %v", name, followed, wantErr)
			}
		}
	}
}

// API.md V13, W5 (DECISIONS 474, 591): a Draft under zz, which has no AllowErrors, gives the no-layer way
// out exactly as the same ops made as an edit without AllowErrors do: the same trial, a dry run either way.
func TestWayOutNoLayerDraft(t *testing.T) {
	for _, c := range wrRows {
		p := open(t, newMemFS(wrLaw()))
		s := read(t, p)
		_, err := workspace.Draft(context.Background(), s, analyze(t, s), workspace.Changes{Host: build.EditHost, EditLayer: "zz", Ops: c.ops})
		if c.undoOnly {
			if err != nil {
				t.Errorf("API.md V13, DECISIONS 474, %s: the Draft: %v, want it drafted: its refusal is its Undo's", c.name, err)
			}
			continue
		}
		var oe *edit.OpError
		var ne *edit.NotEditableError
		if !errors.As(err, &oe) || !errors.As(err, &ne) || oe.Index != len(c.ops)-1 || ne.Reason != edit.ReasonLayer {
			t.Errorf("API.md V13, W5, %s: the Draft: %v, want refused layer at op %d", c.name, err, len(c.ops)-1)
			continue
		}
		if got := ne.Detail == wrNoLayer; got != c.strict {
			t.Errorf("API.md V13, W5, %s: the Draft's way out %q, want the no-layer one %v, as the edit's", c.name, ne.Detail, c.strict)
		}
	}
}
