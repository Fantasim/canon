package tsgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const lookupsCase = "lookups"

// lookupsFiles are the generated module and conformance file of the fixture, the directory written and every path.
func lookupsFiles(t *testing.T) lookupFiles {
	t.Helper()
	f := lookupFiles{root: t.TempDir()}
	f.paths = writeOutputs(t, f.root, rangeWorld(t, lookupsCase).generate(t))
	for _, p := range f.paths {
		switch {
		case strings.HasSuffix(filepath.ToSlash(p), conformanceSuffix):
			f.conformance = readFile(t, p)
		case strings.HasSuffix(filepath.ToSlash(p), moduleSuffix):
			f.module = readFile(t, p)
		}
	}
	return f
}

// lookupFiles are the generated files of a fixture: its module and conformance text, the directory written and every path.
type lookupFiles struct {
	module, conformance, root string
	paths                     []string
}

// lookupRow is a row a conformance file holds, by function and the rule that proves it.
type lookupRow struct{ rule, fn, row string }

// lookupLines are lines the generated module holds, by the rule that writes them.
var lookupLines = []structuredLine{
	{"DECISIONS 530 (D-INTLOOKUP): an integer parameter is checked representable, then its range, before the cell", "  upgrade = canonInt(upgrade);\n  upgrade = canonCheckRange(upgrade, 0, 20);\n  return UPGRADE_BONUS[upgrade];"},
	{"DECISIONS 530: a sized type is checked between the two, a byte alone", "  b = canonInt(b);\n  b = canonCheckWidth(b, 0, 255);\n  return EVEN_BYTE[b];"},
	{"DECISIONS 530: safe integer, width, range in that order", "  n = canonInt(n);\n  n = canonCheckWidth(n, -128, 127);\n  n = canonCheckRange(n, -5, 5);"},
	{"DECISIONS 530: the index is x − lo, a negative lower bound added, scaled by what the later parameters stride over", "return SHIFTED[(n + 3) * 2 + ToneIndex[t]];"},
	{"DECISIONS 531 (D-KEYREAD): an index read is a missing key through canonKeyNotFound, a table found by its id type", "function keyAt_rates_bonus($k: string): number {\n  const $e = rates.find($k as RateId);\n  if ($e === null) canonKeyNotFound();\n  return $e.bonus;\n}"},
	{"DECISIONS 531: a keyed list is found by its key, a map by get", "function keyAt_bonusOf($k: string): number {\n  const $e = bonusOf.get($k);\n  if ($e === undefined) canonKeyNotFound();\n  return $e;\n}"},
	{"DECISIONS 531: a get through an optional step is null when a step is absent", "return $e === null ? null : $e.note?.weight ?? null;"},
	{"DECISIONS 531: a helper's parameter and local start with `$`, so a value named k or e is read through them", "function keyAt_k($k: string): number {\n  const $e = k.get($k);\n  if ($e === undefined) canonKeyNotFound();\n  return $e;\n}"},
	{"DECISIONS 531: the same for a table named e", "function keyAt_e_n($k: string): number {\n  const $e = e.find($k as RowId);"},
	{"DECISIONS 531: `in` and contains on a map of optional values is has, true for a none value, never a null test of get", "function keyHas_opts($k: string): boolean {\n  return opts.has($k);\n}"},
	{"DECISIONS 530: a lookup at the bottom of Int64 is written, its index valid", "  return BOTTOM[(n - -9223372036854776000)];"},
	{"DECISIONS 593: a zero-cell lookup is an empty table whatever its integer dimensions", "const NONE_5: ReadonlyArray<number> = /*#__PURE__*/ canonFreeze<ReadonlyArray<number>>([]);"},
	{"DECISIONS 593: its stride never wraps negative", "NothingIndex[e] * 9223372036854775807 + a * 4098048384032001"},
	{"DECISIONS 531: hasKey is a presence test, `in` on a map is has", "function keyHas_bonusOf($k: string): boolean {\n  return bonusOf.has($k);\n}"},
	{"DECISIONS 531: one helper per distinct read, two reads share it", "return canonAdd(keyAt_rates_bonus(k), keyAt_rates_bonus(j));"},
}

// lookupRows are rows the conformance file holds, by function: a lookup's vectors are its cells, an out-of-domain argument its entry check's code, an unsafe one the safe-integer code (CONFORMANCE.md §6, §4).
var lookupRows = []lookupRow{
	{"CONFORMANCE.md §7.2: a ref result is compared as its key", "rateOf", `[1, "rare", ""]`},
	{"CONFORMANCE.md §7.2: an optional ref result is its presence, then its key", "maybeRate", `[1, true, "rare", ""]`},
	{"CONFORMANCE.md §7.2: a record's ref field is its key", "pickOf", `[1, "rare", 1, ""]`},
	{"DECISIONS 530: an in-domain argument expects its cell", "upgradeBonus", `[4, 5, ""]`},
	{"DECISIONS 530: past the range is its code", "upgradeBonus", `[21, 0, "@RANGE@"]`},
	{"DECISIONS 530: an unsafe integer is refused in TypeScript", "upgradeBonus", `[9223372036854776000, 0, "@SAFE@"]`},
	{"DECISIONS 530: a sized type's range inside its width", "sized", `[-128, false, "@RANGE@"]`},
	{"DECISIONS 530: a negative lower bound, the first parameter slowest", "shifted", `[-3, "loud", -28, ""]`},
	{"DECISIONS 530: a record result is compared field by field", "scaleOf", `[1, 1, 1.5, ""]`},
	{"DECISIONS 531: a missing key is its code", "bonus", `["", 0, "@KEY@"]`},
	{"DECISIONS 531: a present key reads its element", "bonus", `["rare", 5, ""]`},
}

// DECISIONS 530 (D-INTLOOKUP), 531 (D-KEYREAD), CODEGEN.md §5.10: the fixture's generated code holds each form, and its vectors hold the cells, the entry codes and the missing key.
func TestLookupsGenerated(t *testing.T) {
	out := lookupsFiles(t)
	notFound := fmt.Sprintf("function canonKeyNotFound(): never { canonFail(%q, ", string(diag.E4002.Def().Code))
	if !strings.Contains(out.module, notFound) {
		t.Errorf("CONFORMANCE.md §3: the missing-key helper is not the runtime's text")
	}
	for _, c := range lookupLines {
		if !strings.Contains(out.module, c.line) {
			t.Errorf("%s: no %q", c.rule, c.line)
		}
	}
	codes := strings.NewReplacer("@SAFE@", string(diag.E8303.Def().Code), "@RANGE@", string(diag.E3204.Def().Code), "@KEY@", string(diag.E4002.Def().Code))
	for _, r := range lookupRows {
		if !strings.Contains(vectorsOf(out.conformance, r.fn), codes.Replace(r.row)) {
			t.Errorf("%s: %s has no vector %s", r.rule, r.fn, r.row)
		}
	}
}

// lookupsDriver calls the public lookups as a host does; %[1]s is the safe-integer code, %[2]s the width code, %[3]s the range code, %[4]s the missing-key code.
const lookupsDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { CanonEvalError, bottom, hasOpt, bonus, evenByte, expAt, mapped, plan, shifted, sized, toneOf, upgradeBonus } from "./features/a/a.js";

const code = (c) => (e) => e instanceof CanonEvalError && e.code === c;

test("an integer argument is checked safe, then sized, then ranged", () => {
  assert.throws(() => upgradeBonus(2 ** 53), code("%[1]s"));
  assert.throws(() => upgradeBonus(1.5), code("%[1]s"));
  assert.throws(() => upgradeBonus(21), code("%[3]s"));
  assert.throws(() => upgradeBonus(-1), code("%[3]s"));
  assert.throws(() => evenByte(256), code("%[2]s"));
  assert.throws(() => sized(200), code("%[2]s"));
  assert.throws(() => sized(6), code("%[3]s"));
  assert.throws(() => shifted(4, "soft"), code("%[3]s"));
  assert.throws(() => plan("zz", 21), code("%[3]s"));
});
test("an in-domain argument reads its cell at x - lo", () => {
  assert.equal(upgradeBonus(0), 0);
  assert.equal(upgradeBonus(20), 36);
  assert.equal(shifted(-3, "soft"), -29);
  assert.equal(shifted(3, "loud"), 32);
  assert.equal(sized(-5), false);
  assert.equal(sized(5), true);
  assert.equal(evenByte(255), false);
  assert.equal(toneOf(2), "loud");
  assert.equal(plan("zz", 4), 5);
  assert.equal(plan("b", 4), 2);
});
test("a key read of a missing key is its code", () => {
  assert.throws(() => bonus("nope"), code("%[4]s"));
  assert.throws(() => mapped("nope"), code("%[4]s"));
  assert.throws(() => expAt(3), code("%[4]s"));
  assert.equal(bonus("basic"), 1);
  assert.equal(expAt(2), 10);
});
`

// DECISIONS 530, 531, CONFORMANCE.md §2.4, §4, §7.2: the fixture type-checks under both compilers, strict, with no unused local (the key helpers are all called), and its conformance file and a host's calls run under node.
func TestLookupsRun(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	files := lookupsFiles(t)
	strictCheck(t, tc, files.paths)
	out := compile(t, tc, files.root, files.paths...)
	driver := fmt.Sprintf(lookupsDriver, diag.E8303.Def().Code, diag.E3201.Def().Code, diag.E3204.Def().Code, diag.E4002.Def().Code)
	writeFile(t, filepath.Join(out, "lookups"+testSuffix), []byte(driver))
	runTests(t, tc, out)
}

// DECISIONS 530, CODEGEN.md §5.10, CONFORMANCE.md §7.2: a lookup returning another package's record, and one returning a record of this package holding refs into another package, are written with the refs as keys, type-check under both compilers, strict, and pass their conformance file under node.
func TestLookupsForeignRefsRun(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	root := t.TempDir()
	paths := writeOutputs(t, root, rangeWorld(t, "lookups_foreign").generate(t))
	var module, conformance string
	for _, p := range paths {
		switch {
		case strings.HasSuffix(filepath.ToSlash(p), conformanceSuffix):
			conformance = readFile(t, p)
		case strings.HasSuffix(filepath.ToSlash(p), moduleSuffix):
			module = readFile(t, p)
		}
	}
	for _, want := range []string{`$r({ r: "two", o: "two", l: 2 })`, `$r({ fr: "two", fo: "two", fl: 2 })`, "export function holdOf(n: number): other.Hold {", "export function farOf(n: number): Far {"} {
		if !strings.Contains(module, want) {
			t.Errorf("CODEGEN.md §5.10: no %q", want)
		}
	}
	for _, want := range []string{`[1, "two", "two", 2, ""]`, `assert.ok(Object.is(got!.fo, want2)`} {
		if !strings.Contains(conformance, want) {
			t.Errorf("CONFORMANCE.md §7.2: no %q", want)
		}
	}
	strictCheck(t, tc, paths)
	runTests(t, tc, compile(t, tc, root, paths...))
}

// CODEGEN.md §3.3, §7.2: a lookup, and a translated package fn, renamed with @ts(name:) to a name the conformance file declares (or imports) is still called by that name: both modules type-check under both compilers and each conformance file passes under node.
func TestRenamedFnsRun(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	for _, name := range []string{"lookups_renamed", "translated_renamed"} {
		root := t.TempDir()
		paths := writeOutputs(t, root, rangeWorld(t, name).generate(t))
		strictCheck(t, tc, paths)
		runTests(t, tc, compile(t, tc, root, paths...))
	}
}
