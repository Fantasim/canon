package tsgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"golang.org/x/tools/txtar"
)

// kindsSource interpolates a Bool and a ref into a table, one of them coded (DECISIONS 646).
const kindsSource = `/// A Bool and a ref in templates.
package a

/// A row.
record Row {
  /// Its count.
  n: Int
}

/// The rows.
let rows: table Row = {
  r1 { n: 1 }
  r2 { n: 2 }
}

/// A coded thing.
record Thing {
  /// Its code.
  code: Int @stable
}

/// The things, coded.
let things: stable table Thing = {
  t1 { code: 7 }
  t2 { code: 9 }
}

/// A Bool parameter.
export fn flagText(b: Bool, n: Int) -> String { return "flag={b} n={n}" }

/// A ref into a table, its key.
export fn rowText(x: Int) -> String {
  let r: ref rows = if x == 0 { r1 } else { r2 }
  return "row={r}"
}

/// A ref into a coded table, its key.
export fn thingText(x: Int) -> String {
  let t: ref things = if x == 0 { t1 } else { t2 }
  return "thing={t}"
}

/// A lone Bool part.
export fn loneBool(b: Bool) -> String { return "{b}" }

/// A lone Bool part with a non-finite parameter, so it is not tabulated.
export fn loneBool2(b: Bool, n: Int) -> String { return "{b}" }

/// Two adjacent Bool parts.
export fn twoBools(a: Bool, b: Bool, n: Int) -> String { return "{a}{b}" }

/// A lone ref part, a Bool first, and a ref then a Bool.
export fn loneRef(x: Int) -> String {
  let t: ref things = if x == 0 { t1 } else { t2 }
  return "{t}"
}

/// A Bool then a ref.
export fn mixed(b: Bool, x: Int) -> String {
  let r: ref rows = if x == 0 { r1 } else { r2 }
  return "{b}{r}{not b}"
}

emit ts { out: "@features/a/a.ts"%s }
`

// kindsDriver calls the three fns and compares with the evaluator's text.
const kindsDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { flagText, rowText, thingText, loneBool, loneBool2, twoBools, loneRef, mixed } from "./features/a/a.js";

test("a Bool and a table ref are the evaluator's text", () => {
  assert.equal(flagText(true, 1), "flag=true n=1");
  assert.equal(flagText(false, 2), "flag=false n=2");
  assert.equal(rowText(0), "row=r1");
  assert.equal(rowText(1), "row=r2");
  assert.equal(thingText(0), "thing=t1");
  assert.equal(thingText(1), "thing=t2");
  assert.equal(loneBool(true), "true");
  assert.equal(loneBool(false), "false");
  assert.equal(loneBool2(true, 1), "true");
  assert.equal(loneBool2(false, 1), "false");
  assert.equal(twoBools(true, false, 1), "truefalse");
  assert.equal(twoBools(false, false, 1), "falsefalse");
  assert.equal(loneRef(0), "t1");
  assert.equal(loneRef(1), "t2");
  assert.equal(mixed(true, 0), "truer1false");
  assert.equal(mixed(false, 1), "falser2true");
});
`

// thingCodes declares the coded id of things, which every mode writes (DECISIONS 619): the ref template parts read that id.
const thingCodes = "export const ThingIdCodes: Readonly<Record<ThingId, number>>"

// kindsModes are the emit options the fixture runs under: the default, types and data.
var kindsModes = []string{"", ", mode: types", ", mode: data"}

// CONFORMANCE.md §2.2 (Templates), STDLIB.md §9.1, DECISIONS 646 (D-TPLBOOLREF): a Bool is `true`/`false`, a ref into a table, coded or not, its key and never its code, in the default, types and data emits, a coded one held as its coded id in each (DECISIONS 619); a lone Bool part is a string expression, never the bare boolean; the module type-checks and runs under node.
func TestTemplatesBoolAndTableRef(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	for _, mode := range kindsModes {
		t.Run("mode"+strings.TrimPrefix(mode, ", mode:"), func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			var paths []string
			src := fmt.Sprintf(kindsSource, mode)
			for _, o := range buildWorld(t, []txtar.File{{Name: "a/a.canon", Data: []byte(src)}}).generate(t) {
				if strings.HasSuffix(o.Path, "a.ts") && (strings.Contains(string(o.Content), "return b;") || strings.Contains(string(o.Content), "return a + b;")) {
					t.Errorf("a lone Bool part is not a string expression:\n%s", o.Content[strings.Index(string(o.Content), "export function loneBool"):])
				}
				if strings.HasSuffix(o.Path, "a.ts") && !strings.Contains(string(o.Content), thingCodes) {
					t.Errorf("things is not a coded id here (CODEGEN.md §5.3): no %q", thingCodes)
				}
				paths = append(paths, writeOutputs(t, root, []output{o})...)
			}
			strictCheck(t, tc, paths)
			out := compile(t, tc, root, paths...)
			writeFile(t, filepath.Join(out, "kinds"+testSuffix), []byte(kindsDriver))
			runTests(t, tc, out)
		})
	}
}
