package edit_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// binProject has a record Binned written by an `emit bin` alone (no `emit json`, no load, no code
// emit, no `@text` fn), and a record Kept no output writes.
var binProject = mapFS{
	"law/project.canon": file("project acme {\n  canon: \"0.2\"\n}\n"),
	"law/a/a.canon": file(`package a

/// A row an emit bin writes.
record Binned {
  /// How many.
  count: Int
}

/// A row nothing writes.
record Kept {
  /// A count.
  n: Int = 0
}

/// The rows.
let binned: [Binned] = [{ count: 1 }]

let kept: [Kept] = []

emit bin { out: "out", values: [binned] }
`),
}

// API.md L5 (DECISIONS 611): Snapshot.OutputReach, which canon lint's W0004 reads, holds the records an
// `emit bin` alone writes, its origin the bin emit; a record no output writes stays out.
func TestOutputReachEmitBin(t *testing.T) {
	s := open(t, binProject, nil, "", "a")
	output := s.snap.OutputReach()
	if got, ok := output.From(recordNamed(t, s, "Binned")); !ok || got != (edit.Origin{Pkg: "a", Name: "bin"}) {
		t.Errorf("API.md L5: Binned reached %v from %+v, want the bin emit of a", ok, got)
	}
	if output.Has(recordNamed(t, s, "Kept")) {
		t.Error("API.md L5: Kept, which no output writes, is in OutputReach")
	}
}

// API.md E34 (DECISIONS 611): a field of a record an `emit bin` alone reaches keeps its old wire name on a
// rename, since the wire name is in the binary file's $schema.
func TestRenameKeepsWireUnderEmitBin(t *testing.T) {
	s := open(t, binProject, nil, "", "a")
	op := edit.Operation{Kind: edit.OpRenameName, Path: "a:Binned.count", Name: "total"}
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
	if err != nil {
		t.Fatal(err)
	}
	ws := edit.Writes(plan, "a/a.canon")
	if len(ws) != 1 {
		t.Fatalf("API.md E34: writes %+v", ws)
	}
	if after := string(ws[0].After); !strings.Contains(after, "  total: Int @json(\"count\")\n") {
		t.Errorf("API.md E34: the renamed field lost its wire name count:\n%s", after)
	}
}
