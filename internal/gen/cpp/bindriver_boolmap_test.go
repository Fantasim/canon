package cppgen_test

import "testing"

// bdBools holds Bools a reader stages in a std::vector<bool>: map values, optional map values, a list (BINARY.md §4.7, §4.8).
var bdBools = bdProject{name: "bb", sources: map[string]string{"bb/bb.canon": bdBoolsSrc}, pkg: "bb", values: []string{"r"}}

// bdBoolsSrc is the data package of bdBools.
const bdBoolsSrc = `/// Bools behind a vector.
package bb

/// Bools in a map, a list and a map's key.
record R {
  /// Bool values.
  mb: {String: Bool}
  /// Optional Bool values.
  mo: {String: Bool?}
  /// A list of Bools.
  lb: [Bool]
}

/// An R.
let r: R = { mb: { "a": true, "b": false }, mo: { "c": true, "d": none, "e": false }, lb: [true, false, true] }

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/bb", namespace: "bb::bb", mode: data }
`

// BINARY.md §4.7, §4.8, §6.3, CODEGEN.md §7.6: a reader of Bool map values and a Bool list builds on every compiler with -Werror (clang++ refused a moved std::vector<bool> element, -Wpessimizing-move) and gives binwire.Verdict's verdicts.
func TestBinDriverBoolVectors(t *testing.T) {
	t.Parallel()
	b := bdProjectOf(t, bdBools)
	bins, dir := bdBinaries(t, bdBools, nil)
	files := bdFiles(t, b, bdBools.pkg, bdBools.values, 0)
	accepted, _ := bdCompare(t, bdRun(t, bins, dir, files), files)
	if accepted != len(bdBools.values) {
		t.Errorf("%d files accepted, want the %d good ones alone", accepted, len(bdBools.values))
	}
}
