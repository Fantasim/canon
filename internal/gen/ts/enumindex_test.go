package tsgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	enumIndexDir     = "testdata/enumindex"
	enumIndexDriver  = "enumindex.test.js"
	enumIndexEmit    = "transpile.cjs"
	enumIndexSource  = "a/a.canon"
	enumIndexModule  = "features/a/a"
	enumIndexMembers = 40000
	compilerLib      = "lib/typescript.js"
	moduleManifest   = "package.json"
	esModule         = "{\"type\":\"module\"}\n"
	jsSuffix         = ".js"
	decodeRuntime    = "runtime/decode.ts.txt"
	linearFind       = "members.find("
	enumIndexHead    = "/// Enum lookups at scale.\npackage a\n\n/// Many members.\nenum Big { "
	enumIndexCoded   = " }\n\n/// Many codes.\nenum Coded @codes(UInt16) @json(codes) { "
	enumIndexOdd     = " }\n\n/// Members named like Object.prototype's.\nenum Odd @codes(UInt8) @json(codes) { zero = 0, constructor = 1, toString = 2, __proto__ = 3 }\n\n"
	enumIndexTail    = "/// What the driver decodes.\nrecord Lookups {\n  /// A count by member.\n" +
		"  counts: {Big: Int} = {}\n  /// Members by code.\n  coded: [Coded] = []\n  /// Prototype-named members by code.\n  odd: [Odd] = []\n}\n\n" +
		"emit ts { out: \"@features/a/a.ts\", mode: types }\n"
)

// enumIndexText is a types-mode package with two enums of enumIndexMembers members, `m<i>` and `c<i>` coded i+1, the small coded enum Odd with a zero code and prototype-named members, and a record decoding a map keyed by the first and a list of each of the others.
func enumIndexText() []byte {
	var b strings.Builder
	b.WriteString(enumIndexHead)
	for i := range enumIndexMembers {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "m%d", i)
	}
	b.WriteString(enumIndexCoded)
	for i := range enumIndexMembers {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "c%d = %d", i, i+1)
	}
	b.WriteString(enumIndexOdd)
	b.WriteString(enumIndexTail)
	return []byte(b.String())
}

// transpile writes src, the generated module, as an ES module under out, with the 5.0 floor's transpileModule: tsc's checker takes minutes on two 40,000-member unions, and TestCasesTypecheck checks the runtime's text.
func transpile(t *testing.T, tc tsc.Toolchain, src []byte, out string) {
	t.Helper()
	in := filepath.Join(t.TempDir(), filepath.Base(enumIndexModule)+tsSuffix)
	writeFile(t, in, src)
	js := filepath.Join(out, filepath.FromSlash(enumIndexModule)+jsSuffix)
	writeFile(t, js, nil)
	script := fixture.FileInput(t, filepath.Join(enumIndexDir, enumIndexEmit))
	lib := filepath.Join(filepath.Dir(filepath.Dir(tc.Compilers[0].Script)), filepath.FromSlash(compilerLib))
	if res, err := run(tc, []string{script, lib, in, js}, ""); err != nil {
		t.Fatalf("transpile: %v\n%s", err, res)
	}
	writeFile(t, filepath.Join(out, moduleManifest), []byte(esModule))
}

// CODEGEN.md §8.1, DECISIONS 631: a TypeScript decoder finds an enum member, and a member by its code, in constant time. (a) The decoder runtime searches no members list. (b) Under node, a map of 40,000 keys over a 40,000-member enum, and a list of 40,000 codes of a 40,000-member coded enum, each decode in under 2 s; an unknown member or code is refused with `unknown value <wire>` as before (CODEGEN.md §5.13).
func TestTSDecodeEnumIndexed(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(decodeRuntime)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), linearFind) {
		t.Errorf("%s holds %q: a lookup searches the members list", decodeRuntime, linearFind)
	}
	tc := tsc.Find(t)
	w := buildWorld(t, []txtar.File{{Name: enumIndexSource, Data: enumIndexText()}})
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the package does not build: %v", all)
	}
	outs := w.generate(t)
	if len(outs) != 1 || outs[0].Path != enumIndexModule+tsSuffix {
		t.Fatalf("generated %d files, want %s%s alone", len(outs), enumIndexModule, tsSuffix)
	}
	out := t.TempDir()
	transpile(t, tc, outs[0].Content, out)
	body, err := os.ReadFile(filepath.Join(enumIndexDir, enumIndexDriver))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, enumIndexDriver), body)
	runTests(t, tc, out)
}
