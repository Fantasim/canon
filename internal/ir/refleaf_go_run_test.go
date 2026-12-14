package ir_test

import "testing"

const goRunNestedUnions = "testdata/e2e/gorun/nested_ref_unions.txtar"

// TestGoNestedRefUnionsRun is DECISIONS 387, 456 and CODEGEN.md §5.8, §5.9 built and run: a go data reader reads a union over a ref into a keyed list keyed by a ref into a keyed list keyed by an enum as the enum's ordinal, as it does one level down (TestGoRefUnionsRun), and refuses a member the list lacks (`noEntry`, BINARY.md §6.3).
func TestGoNestedRefUnionsRun(t *testing.T) {
	t.Parallel()
	goRunBinCheck(t, goRunNestedUnions, []string{goBinNoEntry})
}

const goRunNestedRefs = "testdata/e2e/gorun/nested_refs.txtar"

// goNestedRefEdits are nl's holder with one position set to the ordinal of Tone.first, which cs lacks: a field, a list's element, a map's key, a union's base and a list's union's, the byte after its selector.
var goNestedRefEdits = []goBinEdit{
	{name: "one", label: "h.f", to: "\x00"}, {name: "many", label: "h.fs[0]", to: "\x00"}, {name: "key", label: "h.fm{key}", to: "\x00"},
	{name: "union", label: "h.fu", off: 1, to: "\x00"}, {name: "unions", label: "h.fus[1]", off: 1, to: "\x00"},
}

// TestGoNestedRefsRun is DECISIONS 456 and CODEGEN.md §5.6, §5.8 built and run: a go emit holds a ref over a chain of refs ending in an enum at that enum, baked, data (with and without @reload) and types: its key read off the entries, its types decoder's branch table keyed by the enum, its data reader's refusals naming the key that ends the chain.
func TestGoNestedRefsRun(t *testing.T) {
	t.Parallel()
	goRunBinMet(t, goRunCheck(t, goRunNestedRefs, func(dir string) {
		for _, e := range goNestedRefEdits {
			goBinWrite(t, dir, e.name, goBinEdited(t, dir, "nl.h", e))
		}
	}), nil)
}
