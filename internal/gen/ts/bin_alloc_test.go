package tsgen_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
)

const allocSource = `/// Allocation bounds.
package a

/// Sixteen optional fields.
record R16 { a: Int?
 b: Int?
 c: Int?
 d: Int?
 e: Int?
 f: Int?
 g: Int?
 h: Int?
 i: Int?
 j: Int?
 k: Int?
 l: Int?
 m: Int?
 n: Int?
 o: Int?
 p: Int? }

/// Rows of R16.
let wide: table R16 = { x {} }

/// Three Bool lists.
record Flags { a: [Bool]
 b: [Bool]
 c: [Bool] }

/// The flags.
let flags: Flags = { a: [], b: [], c: [] }

/// A record.
record R { n: Int
 s: String }

/// Two lists of optional records.
record Opts { xs: [R?]
 ys: [R?] }

/// The optional records.
let opts: Opts = { xs: [], ys: [] }

emit ts { out: "@features/a/a.ts", mode: data }
emit json { out: "@features/a/data/" }
emit bin { out: "@features/a/data/" }
`

// ceilDiv is a / b rounded up.
func ceilDiv(a, b int) int { return (a + b - 1) / b }

// D-BINRESOURCE, adjudication C1 (BINARY.md §7, CODEGEN.md §8.3): <v>AllocPerByte is S, the most bytes the heap model charges an element per byte the format writes it in, a bit an eighth: a row of 16 optional fields in its 2-byte bit area; a record of three [Bool] lists in their three counts, above a Bool element's bit; a record of two [R?] lists in their two counts, above an absent element's bit and an R's 2 bytes.
func TestTSAllocPerByte(t *testing.T) {
	slot, object, array, bit := tsgen.TSSlotBytes, tsgen.TSObjectBytes, tsgen.TSArrayBytes, 8*tsgen.TSSlotBytes
	want := map[string]int{
		"wide":  max(bit, ceilDiv(slot+object+(16+tsgen.TSRowProps)*slot, 2)),
		"flags": max(bit, ceilDiv(slot+object+3*slot+3*array, 3)),
		"opts":  max(bit, ceilDiv(slot+object+2*slot+2*array, 2), ceilDiv(slot+object+2*slot, 2)),
	}
	src := string(buildWorld(t, []txtar.File{{Name: "a/a.canon", Data: []byte(allocSource)}}).generate(t)[0].Content)
	for name, s := range want { //canon:unordered each value checked alone
		m := regexp.MustCompile(`export const ` + name + `AllocPerByte = (\d+);`).FindStringSubmatch(src)
		if m == nil || m[1] != strconv.Itoa(s) {
			t.Errorf("%sAllocPerByte: %v, want %d", name, m, s)
		}
	}
	if !strings.Contains(src, "export function openWide(") {
		t.Fatal("no opener")
	}
}

// DECISIONS 433, CODEGEN.md §8.1, §8.3: every top-level constant a binary reader adds is a literal, or one call under its own /*#__PURE__*/ (so a bundler drops it when nothing reads it); a top-level let has no initialiser; every new WeakMap carries the mark.
func TestBinaryTreeShaking(t *testing.T) {
	units := tsgen.BinaryUnits()
	constant := regexp.MustCompile(`(?m)^(?:export )?const (\w+)(?:: [^=]+)? = (.*);$`)
	letDecl := regexp.MustCompile(`(?m)^let (\w+)(.*)$`)
	pure := regexp.MustCompile(`^/\*#__PURE__\*/ (new )?[A-Za-z.]+(<.*>)?\((/\*#__PURE__\*/ )?[^;]*\)$`)
	literal := regexp.MustCompile(`^(-?\d+|"[^"]*")$`)
	seen := 0
	for _, f := range append(generatedFiles(t), exampleFiles(t)...) {
		for _, m := range constant.FindAllStringSubmatch(string(f.Content), -1) {
			if _, isUnit := units[m[1]]; !isUnit && !strings.HasSuffix(m[1], "AllocPerByte") {
				continue
			}
			seen++
			if !pure.MatchString(m[2]) && !literal.MatchString(m[2]) {
				t.Errorf("%s: %s = %s is neither a literal nor one pure call", f.Path, m[1], m[2])
			}
		}
		for _, m := range letDecl.FindAllStringSubmatch(string(f.Content), -1) {
			if _, isUnit := units[m[1]]; isUnit && strings.Contains(m[2], "=") {
				t.Errorf("%s: let %s%s has an initialiser", f.Path, m[1], m[2])
			}
		}
		for _, line := range strings.Split(string(f.Content), "\n") {
			if strings.Contains(line, "new WeakMap") && !strings.Contains(line, "/*#__PURE__*/ new WeakMap") {
				t.Errorf("%s: %s", f.Path, line)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no binary reader's constant")
	}
}
