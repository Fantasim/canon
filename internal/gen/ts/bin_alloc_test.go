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

/// A float.
record F { x: Float }

/// The float.
let fl: F = { x: 1.5 }

/// A string.
record T { s: String }

/// The string.
let txt: T = { s: "" }

/// A bigint.
record W { w: Int @ts(bigint) }

/// The bigint.
let bigs: W = { w: 1 }

/// Seven flags, one bit each.
enum Flag @codes(UInt8) { a = 1, b = 2, c = 4, d = 8, e = 16, f = 32, g = 64 }

/// A bits list.
record BL { fs: [Flag] where it.isUnique() = [] @json(bits) }

/// The bits list.
let masks: BL = { fs: [] }

emit ts { out: "@features/a/a.ts", mode: data }
emit json { out: "@features/a/data/" }
emit bin { out: "@features/a/data/" }
`

// D-BINRESOURCE, adjudication C1 (BINARY.md §7, CODEGEN.md §8.3, ADR-0028 §8 D4): <v>AllocPerByte is S, the most bytes the heap model charges an element per byte the format writes it in, a bit an eighth, each value derived by hand from the model's V8 bounds (bin_heap_test.go: a slot 8; a literal of k properties 64 + 8k up to 127; a fromEntries object 64 + 16k; an array 56 plus a slot each; a CanonMap 192 plus 56 per entry; a HeapNumber 16, a BigInt 24, a String 24 plus 2 per UTF-8 byte; a bits list up to 7 members in its mask's first byte), never from the generator's formula.
func TestTSAllocPerByte(t *testing.T) {
	want := map[string]int{
		// a row of 16 optional fields: its slot 8 and a literal of 18 properties 64 + 18 × 8 = 208, 216 B in its 2-byte bit area.
		"wide": 108,
		// a record of three [Bool]: its slot 8, a literal of 3 properties 88, three empty arrays 3 × 56, 264 B in their three counts.
		"flags": 88,
		// a record of two [R?]: its slot 8, a literal of 2 properties 80, two empty arrays 2 × 56, 200 B in their two counts.
		"opts": 100,
		// a present E {} in [E?]: its slot 8 and an empty literal 64, in its one presence bit.
		"tree": 576,
		// a record holding only f(a: Bool, b: Bool) -> Bool: its slot 8, a literal of 1 property 72, the lookup's outer fromEntries object of 2 keys 64 + 2 × 16 and two inner ones 2 × 96, 368 B in one byte (four Bool cells in one bit set).
		"look": 368,
		// a record holding a {String: Bool}: its slot 8, a literal of 1 property 72, an empty CanonMap 192, 272 B in the map's count byte.
		"byName": 272,
		// a table of E {}: a row's slot 8, its slot in `all` 8, a literal of 2 properties (id, retired) 80, 96 B in its 4-byte rowEnd.
		"tags": 24,
		// D { k: K, p: P(k) } whose arm a is E {}: the arm's slot 8, its `{ branch, value }` literal 80 and E's empty literal 64, 152 B in its one tag byte.
		"dep": 152,
		// S { n: Int } with a stored e(self) -> E: S's slot 8, a literal of 2 properties 80 and e's empty literal 64, 152 B in n's one byte.
		"held": 152,
		// F { x: Float }: its slot 8, a literal of 1 property 72 and the float's HeapNumber 16, 96 B in its 8 bytes.
		"fl": 12,
		// T { s: String }: its slot 8, a literal of 1 property 72 and the string's 24 (a header 16 and its rounding; 2 B per further UTF-8 byte), 104 B in its length byte.
		"txt": 104,
		// W { w: Int @ts(bigint) }: its slot 8, a literal of 1 property 72 and a BigInt 24, 104 B in its one varint byte.
		"bigs": 104,
		// BL { fs: [Flag] @json(bits) } of seven coded members: its slot 8, a literal of 1 property 72 and an array of all seven members 56 + 7 × 8, 192 B in the mask's one byte (seven members fit its 7 bits).
		"masks": 192,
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
	t.Parallel()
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
