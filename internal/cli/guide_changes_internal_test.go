package cli

import (
	"strings"
	"testing"
)

// changesTopic is the topic E1001 `retired` names (ERRORS.md E1001; DECISIONS 568 (D-LANG02)).
const changesTopic = "changes"

// changesMarks are, per change of meaning of language 0.2 that DECISIONS 568 (D-LANG02) lists, a text
// its section must hold: the edit, then 534, 536, 535, 557, 573, 589, 572 and the values of pow.
var changesMarks = []struct{ change, mark string }{
	{"568 (D-LANG02)", `canon: "0.2"`},
	{"534 (D-F32ARITH)", "binary32"},
	{"536 (D-F32FIX)", "1.0000001"},
	{"535 (D-F32BOUND)", "0.05000000074505806"},
	{"557 (D-LITKEY)", "keyed list"},
	{"573", "fn(Float) -> Float32"},
	{"589", "Int8(..=-129)"},
	{"572", "min(1.0 / 3.0, 2.0)"},
	{"568 (pow)", "correctly rounded"},
}

// ERRORS.md E1001 `retired` sends the reader to `canon guide changes`, which lists every change.
func TestGuideChangesListsEveryChange(t *testing.T) {
	text, ok := guideTexts(t)[changesTopic]
	if !ok {
		t.Fatalf("no %q topic", changesTopic)
	}
	for _, m := range changesMarks {
		if !strings.Contains(text, m.mark) {
			t.Errorf("%s: %s: no mention of %q", changesTopic, m.change, m.mark)
		}
	}
}
