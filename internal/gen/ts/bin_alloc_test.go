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

/// A record of no field, written in no byte.
record E {}

/// A chain whose list holds optional empty records.
record Node { next: Node?
 l: [E?] }

/// The chain.
let tree: Node = { next: none, l: [] }

/// A record holding a lookup alone.
record L {
  /// Both flags.
  export fn f(self, a: Bool, b: Bool) -> Bool { return a and b }
}

/// The lookup.
let look: L = {}

/// A record holding a map.
record M { m: {String: Bool} }

/// The map.
let byName: M = { m: {} }

/// Rows of no byte.
let tags: table E = { x {} }

/// A discriminant.
enum K { a, b }

/// An empty record or an Int.
type P(k: K) = match k {
  a => E
  b => Int
}

/// A dependent field whose arm can be empty.
record D { k: K
 p: P(k) }

/// The dependent value.
let dep: D = { k: a, p: {} }

/// A record whose stored result is empty.
record S {
  /// A count.
  n: Int
  /// An empty record.
  export fn e(self) -> E { return {} }
}

/// The stored result.
let held: S = { n: 1 }

emit ts { out: "@features/a/a.ts", mode: data }
emit json { out: "@features/a/data/" }
emit bin { out: "@features/a/data/" }
`

// ceilDiv is a / b rounded up.
func ceilDiv(a, b int) int { return (a + b - 1) / b }

// D-BINRESOURCE, adjudication C1 (BINARY.md §7, CODEGEN.md §8.3, ADR-0028 §8 D4): <v>AllocPerByte is S, the most bytes the heap model charges an element per byte the format writes it in, a bit an eighth: a row of 16 optional fields in its 2-byte bit area; a record of three [Bool] lists in their three counts, above a Bool element's bit; a record of two [R?] lists in their two counts, above an absent element's bit and an R's 2 bytes; the later values are derived by hand from the model (a slot 8 B, an object 24 B plus a slot per property, a CanonMap 192 B plus 3 slots per entry), never from the generator's formula.
func TestTSAllocPerByte(t *testing.T) {
	slot, object, array, bit := tsgen.TSSlotBytes, tsgen.TSObjectBytes, tsgen.TSArrayBytes, 8*tsgen.TSSlotBytes
	want := map[string]int{
		"wide":  max(bit, ceilDiv(slot+object+(16+tsgen.TSRowProps)*slot, 2)),
		"flags": max(bit, ceilDiv(slot+object+3*slot+3*array, 3)),
		"opts":  max(bit, ceilDiv(slot+object+2*slot+2*array, 2), ceilDiv(slot+object+2*slot, 2)),
		// a present E {} in [E?]: its slot and an empty object, 8 + 24 = 32 B, in its one presence bit.
		"tree": 256,
		// a record holding only f(a: Bool, b: Bool) -> Bool: its slot 8, its object 24 + 8, the lookup's outer object 24 + 2 × 8 and two inner ones 2 × (24 + 2 × 8), 160 B in one byte (four Bool cells in one bit set).
		"look": 160,
		// a record holding a {String: Bool}: its slot 8, its object 24 + 8, an empty CanonMap 192, 232 B in the map's count byte. tsMapBytes = 192: `node --expose-gc` (v24.18.0) creating 50,000 frozen `class CanonMap extends Map` of 0 to 4 entries in a preallocated array, `process.memoryUsage().heapUsed` after two gc() calls less before, over 50,000, gives 184.4 B (the object and its initial 4-entry table), rounded up to a multiple of 8.
		"byName": 232,
		// a table of E {}: a row's slot 8 and its object 24 + 2 × 8 (id, retired), 48 B in its 4-byte rowEnd.
		"tags": 12,
		// D { k: K, p: P(k) } whose arm a is E {}: the arm's slot 8, its `{ branch, value }` 24 + 2 × 8 and E's object 24, 72 B in its one tag byte.
		"dep": 72,
		// S { n: Int } with a stored e(self) -> E: S's slot 8, its object 24 + 2 × 8 and e's object 24, 72 B in n's one byte.
		"held": 72,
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
