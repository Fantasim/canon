package canon_test

import (
	"context"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// API.md M9, E21; DECISIONS 485, 697: a Rename on a root with no value whose file does not parse is a
// *SyntaxError with the parser's findings, as any edit that must write such a file; nothing is written.
func TestEditPoisonedRenameBrokenFile(t *testing.T) {
	p, m := openEdit(t, map[string]string{"d/d.canon": "/// D.\npackage d\n\n/// A mob.\nrecord Mob {\n  /// Its life.\n  hp: Int\n}\n\n" +
		"/// The mobs.\nlet ms: table Mob = {\n  bat {}\n}\n\n/// Broken.\nlet bad: Int =\n"})
	before := pfTree(m)
	res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: true, Ops: []canon.Op{canon.Rename("d:ms.bat", canon.Key("owl"))}})
	se, ok := isErr[*canon.SyntaxError](err, canon.ErrSyntax)
	if !ok || res != nil || len(se.Findings) == 0 || se.Findings[0].File != "d/d.canon" {
		t.Errorf("API.md M9: %+v, %v, want a *SyntaxError of d/d.canon", res, err)
	}
	sameTree(t, "API.md M9: nothing written", m, before)
}
