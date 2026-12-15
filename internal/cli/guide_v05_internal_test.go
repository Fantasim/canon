package cli

import (
	"strings"
	"testing"
)

// v05Marks are, per topic, texts ADR-0028 §15.4 puts in the guide, each absent from the 0.4 guide.
var v05Marks = []struct{ rule, topic, mark string }{
	{"D-FNRESULT (§11.1)", "emit", "The class barely shows in the\ngenerated API: every package-level function returns its declared types; C++ loses `constexpr` and\nreturns `std::string`"},
	{"D-TPLBOOLREF (§11.6)", "emit", "enums, `Bool`, table refs, `Float`"},
	{"D-GOEVALCODE (§11.7)", "emit", "interface{ CanonEvalCode() string }"},
	{"STDLIB.md §2.5 (§11.5)", "logic", "no logical right shift (mask after shifting: STDLIB.md §2.5)"},
	{"§13.8", "cli", "peaked at 3.15 to 3.21 GB: run it without a 3 GB limit"},
	{"D-BINEMIT (§4.1)", "changes", "`data` mode reads only the binary file"},
	{"§14.1", "changes", "Source edits 0.5 requires"},
	{"ERRORS.md copyOptions", "errors", "`copyOptions`"},
	{"ERRORS.md readName", "errors", "`readName`"},
	{"D-FNRESULT (§11.1)", "changes", "returns its declared result types whatever its class"},
	{"D-CODEDFP (§5)", "changes", "`canon-fp v2`"},
	{"D-GOLAYOUT, D-OPTSTORE", "changes", "`present_bits`"},
	{"D-BINEMIT (§4.1)", "wire", "`canon decode <file.cbin>`"},
	{"D-BINEMIT (§4.1)", "port", "`canon guide binary`"},
	{"ERRORS.md binary reader row", "errors", "a binary data file a reader or `canon decode` refuses"},
	{"ERRORS.md binary limits row", "errors", "a value past a limit of the binary encoding"},
	{"ERRORS.md zeroSize", "errors", "`zeroSize`"},
	{"ERRORS.md codes", "errors", "`codes`: a record has two"},
	{"ERRORS.md openTable", "errors", "`openTable`"},
	{"ERRORS.md binFile", "errors", "`binFile`"},
	{"ERRORS.md definesTable", "errors", "`definesTable`"},
	{"ERRORS.md two emits", "errors", "two emits that a package may not have"},
	{"ERRORS.md unknown target", "errors", "an unknown emit target"},
	{"ERRORS.md binaryData", "errors", "`binaryData`"},
	{"ERRORS.md notWritten", "errors", "`notWritten`"},
	{"ERRORS.md keyMethod", "errors", "`keyMethod`"},
	{"658", "port", "`renameOnly`"},
	{"D-CODEDTABLE (§5)", "index", "coded tables"},
}

// v05Gone are texts of the 0.4 guide that 0.5 made false.
var v05Gone = []struct{ topic, text string }{
	{"emit", "a package-level translated function returns `int64`, milliseconds and the key"},
	{"emit", "Go is the other way round"},
	{"logic", "no bitwise operators, no logical right shift |"},
}

// ADR-0028 §15.4: GUIDE's passages hold, and the passages they replace are gone.
func TestGuideV05Passages(t *testing.T) {
	texts := guideTexts(t)
	for _, m := range v05Marks {
		if !strings.Contains(texts[m.topic], m.mark) {
			t.Errorf("%s: %s: no mention of %q", m.rule, m.topic, m.mark)
		}
	}
	for _, g := range v05Gone {
		if strings.Contains(texts[g.topic], g.text) {
			t.Errorf("%s: still says %q", g.topic, g.text)
		}
	}
}
