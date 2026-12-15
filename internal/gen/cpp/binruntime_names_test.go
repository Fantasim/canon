package cppgen_test

import (
	"path/filepath"
	"testing"
)

// runtimeWordsSrc is a package whose enum, written as defines with no prefix, takes names a binary runtime's helpers could take.
const runtimeWordsSrc = `/// Words a header might use.
package w

/// Plain words.
enum Word @cpp(defines: "") {
  /// A word.
  Short
  /// A word.
  Leaf
  /// A word.
  Notes
  /// A word.
  Note
  /// A word.
  Deep
  /// A word.
  Zigzag
  /// A word.
  FiniteF64
  /// A word.
  FiniteF32
  /// A word.
  CheckedInt
  /// A word.
  CheckedStr
  /// A word.
  CheckedUvarint
  /// A word.
  kInlineNotes
  /// A word.
  kShortBytes
  /// A word.
  CANON_BIN_HOT
  /// A word.
  CANON_BIN_COLD
  /// A word.
  undef
}

emit cpp { out: "@out/cpp/w", namespace: "w", mode: types }
`

// CODEGEN.md §7.9 (E8011 reserved): the binary runtime's own helpers take no name a user's define plausibly takes, so an enum of such words written as defines builds clean.
func TestBinRuntimeNamesLeaveDefinesFree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "project.canon"), []byte(stProject))
	writeBytes(t, filepath.Join(dir, "w", "w.canon"), []byte(runtimeWordsSrc))
	brAnalyze(t, dir)
}
