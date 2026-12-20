package cppgen_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// defineSitesSrc is package def in data mode with a ref into its load.defines table codes at each position a data value holds one (binwire's testdata/defines, BIN-HELDDEFINES, less what a C++ data emit refuses: a package function, a dependent map, a list arm (E8017), a value of no record type).
var defineSitesSrc = map[string]string{
	"def/codes.h": "#define C_ONE 1\n#define C_TWO 2\n",
	"def/def.canon": `/// Define refs at each position.
package def

local let codes = load.defines("codes.h", prefix: "C_")

/// A discriminant.
enum Kind { code, num }

/// A define ref arm.
type Arm(k: Kind) = match k {
  code => ref codes
  num => Int
}

/// A define ref field.
record Field {
  /// The code.
  c: ref codes
}

/// An optional define ref field.
record OptField {
  /// The code.
  c: ref codes?
}

/// A list field of define refs.
record ListField {
  /// The codes.
  cs: [ref codes]
}

/// An optional list field of define refs.
record OptListField {
  /// The codes.
  cs: [ref codes]?
}

/// A variant whose case holds a define ref field.
variant Pick {
  /// One.
  one {
    /// The code.
    c: ref codes
  }
  /// None.
  none_
}

/// A record holding a Pick.
record CaseField {
  /// The pick.
  p: Pick
}

/// A dependent field whose arm is a define ref.
record ArmField {
  /// The discriminant.
  k: Kind
  /// The arm.
  v: Arm(k)
}

/// Optional define ref elements.
record OptElems {
  /// The codes.
  cs: [ref codes?]
}

/// A nested list of define refs.
record Nested {
  /// The codes.
  cs: [[ref codes]]
}

/// A map whose values are define refs.
record MapValues {
  /// The codes.
  m: {String: ref codes}
}

/// A literal union over a define ref.
record Union {
  /// The code.
  u: ref codes | "none"
}

/// A field.
let field: Field = { c: C_ONE }
/// An optional field.
let optField: OptField = { c: C_ONE }
/// A list field.
let listField: ListField = { cs: [C_TWO, C_ONE] }
/// An optional list field.
let optListField: OptListField = { cs: [C_ONE] }
/// A case field.
let caseField: CaseField = { p: one { c: C_ONE } }
/// An arm.
let armField: ArmField = { k: code, v: C_ONE }
/// Optional elements.
let optElems: OptElems = { cs: [C_ONE] }
/// A nested list.
let nested: Nested = { cs: [[C_ONE]] }
/// Map values.
let mapValues: MapValues = { m: { "a": C_ONE } }
/// A union.
let union: Union = { u: C_ONE }

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/dd/def", namespace: "dd::def", mode: data }
`,
}

// defineSitesLooked are the values whose define ref stands where binwire looks it up, a field's own, a list field's elements, a dependent arm's (binwire's definesLooked); defineSitesKeys those where it is a key only (binwire's definesKeys).
var (
	defineSitesLooked = []string{"field", "optField", "listField", "optListField", "caseField", "armField"}
	defineSitesKeys   = []string{"optElems", "nested", "mapValues", "union"}
)

// defineSitesDriver opens each `<value> <path>` pair of its arguments from bytes through its record's Open and prints its verdict as bindiff.Parse reads it.
const defineSitesDriver = `#include "dd/def/def.gen.h"
#include <cstdio>
#include <memory>
#include <string>
#include <vector>

namespace {
template <class T>
void Show(const char* path, const std::shared_ptr<const T>& p, const std::string& e) {
    std::printf("== %s\n%s%s\n", path, p ? "OK" : "ERR ", p ? "" : e.c_str());
}
}  // namespace

int main(int argc, char** argv) {
    namespace d = dd::def;
    for (int i = 1; i + 1 < argc; i += 2) {
        std::vector<unsigned char> b;
        std::FILE* f = nullptr;
#ifdef _MSC_VER
        if (fopen_s(&f, argv[i + 1], "rb") != 0) f = nullptr;
#else
        f = std::fopen(argv[i + 1], "rb");
#endif
        if (f != nullptr) {
            unsigned char block[4096];
            for (std::size_t n; (n = std::fread(block, 1, sizeof block, f)) > 0;) b.insert(b.end(), block, block + n);
            std::fclose(f);
        }
        const std::string v = argv[i];
        const char* p = argv[i + 1];
        std::string e;
        if (v == "field") Show(p, d::Field::Open(b.data(), b.size(), e), e);
        else if (v == "optField") Show(p, d::OptField::Open(b.data(), b.size(), e), e);
        else if (v == "listField") Show(p, d::ListField::Open(b.data(), b.size(), e), e);
        else if (v == "optListField") Show(p, d::OptListField::Open(b.data(), b.size(), e), e);
        else if (v == "caseField") Show(p, d::CaseField::Open(b.data(), b.size(), e), e);
        else if (v == "armField") Show(p, d::ArmField::Open(b.data(), b.size(), e), e);
        else if (v == "optElems") Show(p, d::OptElems::Open(b.data(), b.size(), e), e);
        else if (v == "nested") Show(p, d::Nested::Open(b.data(), b.size(), e), e);
        else if (v == "mapValues") Show(p, d::MapValues::Open(b.data(), b.size(), e), e);
        else Show(p, d::Union::Open(b.data(), b.size(), e), e);
    }
    return 0;
}
`

// defineOne and defineUnknown are C_ONE as a file writes it and a define name of the same length codes.h lacks, so a file rekeyed to it keeps its framing (BINARY.md §4.4).
var defineOne, defineUnknown = []byte("\x05C_ONE"), []byte("\x05C_ONX")

// BINARY.md §6.3 "A ref" (BIN-24), CODEGEN.md §5.8, §5.6: the C++ data reader looks a ref into a load.defines table up exactly where binwire.Verdict does, with bindiff.HeldOf's held set: a file naming a define codes.h lacks is refused `unknownValue` at a field's own ref, a list field's elements and a dependent arm's, binwire's text byte for byte, and read at an optional element, a nested list, a map value and a literal union, where the ref is a key only; each good file is accepted. In every compiler.
func TestBinReadDefineSites(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, defineSitesSrc)
	var files []brFile
	var want []bindiff.Result
	var names []string
	for _, name := range append(slices.Clone(defineSitesLooked), defineSitesKeys...) {
		p, v := b.value(t, "def", name)
		good := b.bins[name]
		if bytes.Count(good, defineOne) != 1 {
			t.Fatalf("%s: C_ONE is not once in its file", name)
		}
		bad := bindiff.Reseal(bytes.Replace(good, defineOne, defineUnknown, 1))
		held := bindiff.HeldOf(b.pkgs, p, cppEmit(p))
		for _, f := range [][]byte{good, bad} {
			files, want, names = append(files, brFile{name, f}), append(want, brWant(t, p, v, f, held)), append(names, name)
		}
		looked := slices.Contains(defineSitesLooked, name)
		if r := want[len(want)-1]; r.OK == looked || !want[len(want)-2].OK {
			t.Fatalf("%s: binwire.Verdict accepts the good file %v and the unknown define %v, want %v", name, want[len(want)-2].OK, r.OK, !looked)
		}
	}
	brCompare(t, brRun(t, b, defineSitesDriver, nil, files), want, names)
	if !strings.Contains(want[1].Err, "C_ONX") {
		t.Errorf("the refusal %q does not name the key", want[1].Err)
	}
}
