package edit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// API.md 7.2's `format` row, N5, W5 (DECISIONS 562): an AddEntry into a load.dir whose `at:` path
// holds an index other than [0] (v0.4's NB1) is NotEditable `format`, writing nothing, and gives
// no Detail: W5 names no way out for it, and its file parses.
func TestAddEntryAtIndexFormatDetail(t *testing.T) {
	law := mapFS{
		"law/project.canon": file(projectCanon),
		"law/d/d.canon":     file("package d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int = 0\n}\n\n/// Ts.\nlet ts: table T = load.dir(\"ts/*.json\", at: \"t[1]\")\n"),
		"law/d/ts/a.json":   file("{\n  \"t\": [\n    {\n      \"v\": 0\n    },\n    {\n      \"v\": 1\n    }\n  ]\n}\n"),
	}
	s := open(t, law, nil, "", "d")
	op := edit.Operation{Kind: edit.OpAddEntry, Path: "ts", Key: edit.Key("c"), Value: edit.Source("{ v: 7 }")}
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
	var ne *edit.NotEditableError
	if !errors.As(err, &ne) || ne.Reason != edit.ReasonFormat || ne.Detail != "" || ne.File != "" {
		t.Errorf("AddEntry under at: \"t[1]\": %v, want NotEditable format with no Detail and no File", err)
	}
}
