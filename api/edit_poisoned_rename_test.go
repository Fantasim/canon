package canon_test

import (
	"context"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// nodesSrc is package d of owed 34: nodes naming their parent, filed in their parent's folder,
// whose size divides by zero once a node's parent is named top.
const nodesSrc = "/// D.\npackage d\n\n/// A node of the tree.\nrecord Node {\n  /// The node above it; the root names itself.\n  parent: ref nodes\n" +
	"  /// A size, which a parent named top leaves with no value.\n  size: Int = 12 / (\"{parent}\".len() - 3)\n}\n\n" +
	"/// The nodes.\n@files(\"entries/{parent}/{id}.canon\")\nlet nodes: table Node = {}\n"

// nodesLaw is nodesSrc with the root and a leaf, each in the folder of its parent.
var nodesLaw = map[string]string{
	"d/d.canon":                 nodesSrc,
	"d/entries/root/root.canon": "package d\n\nentry nodes.root { parent: root }\n",
	"d/entries/root/leaf.canon": "package d\n\nentry nodes.leaf { parent: root }\n",
}

// poisonedRename is an edit of a project opened with law, the files it changes, its one Rename undo, and
// whether that Undo is applied with AllowErrors.
type poisonedRename struct {
	why    string
	law    map[string]string
	e      canon.Edit
	change map[string]string
	undo   canon.Op
	allow  bool
}

// renamedBack applies c's edit: it applies, writes exactly c.change, returns c.undo, and that Undo
// gives every byte of the tree back (API.md E19, E22, E23; DECISIONS 697).
func renamedBack(t *testing.T, c poisonedRename) {
	t.Helper()
	p, m := openEdit(t, c.law)
	before := pfTree(m)
	res, err := p.Edit(context.Background(), c.e)
	if err != nil || !res.Applied {
		t.Errorf("%s: %+v, %v", c.why, res, err)
		return
	}
	sameTree(t, c.why+": the edit", m, edited(before, c.change))
	if len(res.Undo) != 1 || !sameOp(res.Undo[0], c.undo) {
		t.Errorf("%s: Undo %+v, want %s %s", c.why, res.Undo, c.undo.Kind, c.undo.Path)
		return
	}
	if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, AllowErrors: c.allow, Ops: res.Undo}); err != nil {
		t.Errorf("%s: the Undo: %v", c.why, err)
	}
	sameTree(t, c.why+": after the Undo", m, before)
}

// API.md E19, E21, E22, L7; DECISIONS 697: through Project.Edit, an AllowErrors Rename leaving its root
// with no value is written, its file keeping its name, as its Undo renames back from the root's items;
// that Undo, without AllowErrors, gives every byte back.
func TestEditPoisonedRenameUndo(t *testing.T) {
	e := canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Rename("d:nodes.root", canon.Key("top"))}}
	change := map[string]string{
		"d/entries/root/root.canon": "package d\n\nentry nodes.top { parent: top }\n",
		"d/entries/root/leaf.canon": "package d\n\nentry nodes.leaf { parent: top }\n",
	}
	renamedBack(t, poisonedRename{"DECISIONS 697", nodesLaw, e, change, canon.Rename("d:nodes.top", canon.Key("root")), false})
}

// API.md E11, E19, E20, E23; DECISIONS 562, 697: on a .canon literal table, a single-file JSON table
// and a stable table with no value, a Rename of an entry is written from source, adding no lock
// line, and its Undo renames it back.
func TestEditPoisonedRename(t *testing.T) {
	literal := strings.Replace(canonBroken, "  b {", "  c {", 1)
	renamedBack(t, poisonedRename{"API.md E19, literal", map[string]string{"d/d.canon": canonBroken},
		canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Rename("d:ts.b", canon.Key("c"))}},
		map[string]string{"d/d.canon": literal}, canon.Rename("d:ts.c", canon.Key("b")), true})
	renamedBack(t, poisonedRename{"API.md E19, single file", pfLaw(pfBad),
		canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Rename("d:ts.a", canon.Key("c"))}},
		map[string]string{"d/ts.json": strings.Replace(pfBad, "\"a\"", "\"c\"", 1)}, canon.Rename("d:ts.c", canon.Key("a")), true})
	src := strings.Replace(poisonedSrc, "  wolf { hp: 1 }\n", "  wolf { hp: 1 }\n  bat {}\n", 1)
	renamedBack(t, poisonedRename{"API.md E20, stable", map[string]string{"p/p.canon": src, "p/canon.lock": poisonedLock},
		canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Rename("p:ms.bat", canon.Key("owl"))}},
		map[string]string{"p/p.canon": strings.Replace(src, "bat {}", "owl {}", 1)}, canon.Rename("p:ms.owl", canon.Key("bat")), true})
}
