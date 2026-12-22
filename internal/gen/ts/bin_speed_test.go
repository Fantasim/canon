package tsgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	binSpeedJS     = "binspeed.test.js"
	binSpeedFile   = "p/p.canon"
	binSpeedPkg    = "p"
	binSpeedModule = "./p/features/p/p.js"
	binSpeedName   = "names"
	binSpeedCase   = "speed"
	// binSpeedAscii is the longest ASCII string the fast paths of the reader build without its decoder, one past it, and the lengths between 0 and it.
	binSpeedAscii = 33
	// binSpeedWide is how many repeats of a two-byte letter a string takes, up to 20 (40 bytes).
	binSpeedWide = 20
	// binSpeedReplacement is what a lone surrogate encodes as.
	binSpeedReplacement = "\uFFFD"
)

// binSpeedSource is the project of binspeed: a keyed list whose keys and strings are ASCII of every length up to 33 bytes, then non-ASCII.
const binSpeedSource = `/// A project whose keys and strings take every path of the reader.
package p

/// A keyed element.
record Name {
  id: String
  s: String
}

/// Names.
let names: [Name] keyed by id = [%s]

emit ts { out: "@features/p/p.ts", mode: data }
emit bin { out: "@features/p/data/" }
`

// binSpeedStrings are the keys and strings of the project, each id with its string: ASCII of lengths 0 to binSpeedAscii, runs of "é" of every length, and ids of one, two, three and four UTF-8 bytes.
func binSpeedStrings() (ids, strs []string) {
	add := func(id, s string) {
		ids, strs = append(ids, id), append(strs, s)
	}
	for n := 0; n <= binSpeedAscii; n++ {
		add(fmt.Sprintf("a%02d%s", n, strings.Repeat("x", n)), strings.Repeat("y", n))
	}
	for n := 1; n <= binSpeedWide; n++ {
		add("w"+strings.Repeat("é", n), strings.Repeat("é", n))
	}
	for _, id := range []string{"a", "ab", "abc", "é", "日本語", "😀", "�", "abé"} {
		add("k"+id, id)
	}
	add("�", "")
	return ids, strs
}

// TestBinarySpeedPaths is CODEGEN.md §8.3 (Bytes) over the reader's fast paths (ADR-0028 §10.4, D-BINBENCH; binspeed.test.js): every row of a keyed list whose keys and strings are ASCII of 0 to 33 bytes or non-ASCII is found by its key and holds its string, a key a stored key is a prefix of or extends is not found, and a key that is not well formed UTF-16 (a lone surrogate) is found as the TextEncoder's U+FFFD, the bytes the file holds.
func TestBinarySpeedPaths(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	ids, strs := binSpeedStrings()
	items := make([]string, len(ids))
	for i := range ids {
		items[i] = fmt.Sprintf("{ id: %q, s: %q }", ids[i], strs[i])
	}
	w := buildWorld(t, []txtar.File{{Name: binSpeedFile, Data: []byte(fmt.Sprintf(binSpeedSource, strings.Join(items, ", ")))}})
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the speed project does not build: %v", all)
	}
	p := binPackage(w.pkgs, binSpeedPkg)
	files := binFiles(t, w, p)
	cases := &binCases{}
	cases.add(t, binCase{Name: binSpeedName, Module: binSpeedModule, Open: binOpenPrefix + ir.UpperCamel(binSpeedName)}, binRead{p: p, v: binValueOf(p, binSpeedName), file: files[binSpeedName]})
	cases.cases = append(cases.cases, binCase{Name: binSpeedCase, Keys: ids, Path: strs})
	cases.modules = writeOutputs(t, filepath.Join(src, binSpeedPkg), w.generate(t))
	binRun(t, tc, src, cases, binSpeedJS)
}

const (
	binSpeedEnumFile = "q/q.canon"
	binSpeedEnumSrc  = `/// A project with an enum field.
package q

/// A kind.
enum Kind { a, b, c }

/// A row.
record Row {
  kind: Kind
  note: String
}

/// Rows.
let rows: table Row = {
  r1 { kind: a, note: "x" }
}

emit ts { out: "@features/q/q.ts", mode: data }
emit bin { out: "@features/q/data/" }
`
	// binSpeedScan is the linear search the driver once made of an enum's members for each field it read (12,000 members in the bench's table).
	binSpeedScan = "members.indexOf"
	// binSpeedGetter is the read of a field in a record's straight-line dump, by a literal key.
	binSpeedGetter = `f = x["kind"];`
)

// TestBinDriverSpeedText is ADR-0028 §10.4 (D-BINBENCH B2): the driver finds an enum member's ordinal in a map built once per members array, never by a scan of the members, and a record is dumped by one function that reads each field by a literal key, so that every site stays one shape.
func TestBinDriverSpeedText(t *testing.T) {
	w := buildWorld(t, []txtar.File{{Name: binSpeedEnumFile, Data: []byte(binSpeedEnumSrc)}})
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the project does not build: %v", all)
	}
	p := binPackage(w.pkgs, "q")
	for _, e := range p.Emits {
		if e.Target != ir.TargetTS || e.Mode != ir.ModeData {
			continue
		}
		text := string(driverOut(t, ir.CopyOf(w.proj, p, e), e))
		if strings.Contains(text, binSpeedScan) {
			t.Errorf("the driver scans an enum's members for an ordinal: %q", binSpeedScan)
		}
		if !strings.Contains(text, binSpeedGetter) {
			t.Errorf("the dump of field kind does not read it as %q", binSpeedGetter)
		}
	}
}

// TestHoistedNamesMeetNoPureName is CODEGEN.md §3.3, §3.4 (owed 169): a data-mode and a types-mode package whose fns are named read0, bits0 and union1, and whose methods @ts(name:) renames read0, build and type-check, since the constants the generator makes (`$$bits0`, `$$read0`, `$$union1`) never take the `$` and a public name of a pure fn.
func TestHoistedNamesMeetNoPureName(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	w := rangeWorld(t, "hoisted_names")
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the project does not build: %v", all)
	}
	root := t.TempDir()
	paths := writeOutputs(t, root, w.generate(t))
	strictCheck(t, tc, paths)
	compile(t, tc, root, paths...)
}

// TestRefinedToEverythingWritesNoCheck is CODEGEN.md §5.15, §8.3 (FUZZ-OWED): a list, a map and a String refined by `(0..)` admit every count and length, so the reader writes no check and no offset for it, and the data module type-checks under noUnusedLocals (TS6133 otherwise).
func TestRefinedToEverythingWritesNoCheck(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	w := rangeWorld(t, "refine_admits_all")
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the project does not build: %v", all)
	}
	root := t.TempDir()
	paths := writeOutputs(t, root, w.generate(t))
	strictCheck(t, tc, paths)
	compile(t, tc, root, paths...)
}
