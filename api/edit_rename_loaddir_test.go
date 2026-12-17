package canon_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// loadDirNodes is package d: nodes a load.dir reads, each naming its parent, whose size divides by
// zero once a node's parent is named top; the root and a leaf under it.
var loadDirNodes = map[string]string{
	"d/d.canon": "/// D.\npackage d\n\n/// A node.\nrecord Node {\n  /// The node above it.\n  parent: ref nodes\n" +
		"  /// A size, which a parent named top leaves with no value.\n  size: Int = 12 / (\"{parent}\".len() - 3)\n}\n\n" +
		"/// The nodes.\nlet nodes: table Node = load.dir(\"nodes/*.json\")\n",
	"d/nodes/root.json": "{\n  \"parent\": \"root\"\n}\n",
	"d/nodes/leaf.json": "{\n  \"parent\": \"root\"\n}\n",
}

// API.md E19, E21, E22; DECISIONS 697: through Project.Edit, an AllowErrors Rename that would leave a
// load.dir root with no value writes nothing, ErrNoValue: its Undo, a Rename on that root, keeps the
// root's error. The same Rename that leaves the root a value is written.
func TestEditRenamePoisonsLoadDir(t *testing.T) {
	rename := canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Rename("d:nodes.root", canon.Key("top"))}}
	p, m := openEdit(t, loadDirNodes)
	before := pfTree(m)
	res, err := p.Edit(context.Background(), rename)
	if !errors.Is(err, canon.ErrNoValue) || res != nil && res.Applied {
		t.Errorf("DECISIONS 697: %+v, %v, want ErrNoValue", res, err)
	}
	sameTree(t, "DECISIONS 697: nothing written", m, before)
	valued := map[string]string{"d/d.canon": strings.Replace(loadDirNodes["d/d.canon"], " - 3)", " + 3)", 1)}
	q, _ := openEdit(t, loadDirNodes, valued)
	if res, err := q.Edit(context.Background(), rename); err != nil || !res.Applied {
		t.Errorf("API.md E11: the Rename leaving a value: %+v, %v", res, err)
	}
}
