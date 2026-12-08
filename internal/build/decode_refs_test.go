package build_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
)

const (
	refsB = "/// B.\npackage b\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = { ENTRIES }\n"
	refsC = "/// C.\npackage c\n\nimport b\n\n/// A box.\nrecord Box {\n  /// The ref.\n  s: ref b.specs\n}\n"
	refsA = `/// A.
package a

import b
import c

/// A kind.
enum Kind { spec, nothing }

/// The arm.
type Arm(k: Kind) = match k {
  spec => ref b.specs
  nothing => Never
}

/// A holder.
record Holder(k: Kind) {
  /// The arm.
  v: Arm(k)
}

/// A dependent field.
record Ev {
  /// K.
  k: Kind
  /// V.
  v: Arm(k)
}

/// A holder field.
record Ev2 {
  /// K.
  k: Kind
  /// H.
  h: Holder(k)
}

/// A variant.
variant Pick {
  /// One.
  one {
    /// The ref.
    s: ref b.specs
  }
  /// None.
  none_
}

/// An entry keyed by a ref.
record Kf {
  /// K.
  k: ref b.specs
  /// N.
  n: Int
}

/// Holds a keyed list.
record Hold {
  /// The items.
  items: [Kf] keyed by k
}

/// A carrier.
let carrier: Int = 1

/// A stored fn.
export fn pickSpec() -> ref b.specs { return KEY }

/// Dep.
let dep: Ev = { k: spec, v: KEY }
/// Holder.
let hold: Ev2 = { k: spec, h: { v: KEY } }
/// Variant.
let pick: Pick = one { s: KEY }
/// Map key.
let mapKey: {ref b.specs: Int} = { KEY: 1 }
/// Map value.
let mapVal: {String: ref b.specs} = { "k": KEY }
/// Optional.
let opt: ref b.specs? = KEY
/// Keyed list.
let keyed: [Kf] keyed by k = [{ k: KEY, n: 1 }]
/// Keyed field.
let keyedField: Hold = { items: [{ k: KEY, n: 1 }] }
/// Box.
let box: c.Box = { s: KEY }
/// List.
let lst: [ref b.specs] = [KEY]
/// Union.
let un: ref b.specs | "none" = KEY

emit bin { out: "@out/", values: [carrier, dep, hold, pick, mapKey, mapVal, opt, keyed, keyedField, box, lst, un] }
`
)

// refsTree is the project of the three packages, table `specs` holding entries and every value of `a` naming key.
func refsTree(entries, key string) mapFS {
	return mapFS{
		decodeProject: file(outProject),
		"p/b/b.canon": file(strings.Replace(refsB, "ENTRIES", entries, 1)),
		"p/c/c.canon": file(refsC),
		decodePkg:     file(strings.ReplaceAll(refsA, "KEY", key)),
	}
}

// ADR-0028 §4 BUILD-DECODE, BINARY.md §6.3, §6.5: every position a ref can sit at is walked for the tables it names, so a file built with key x and decoded against a `b.specs` holding only y is `unknownValue` at each, the package functions' results too, whether the selection is every package or `a`.
func TestDecodeHeldEveryRefPosition(t *testing.T) {
	built := refsTree("x { w: 1 }\n  y { w: 2 }", "x")
	builtDecode(t, built)
	narrow := refsTree("y { w: 2 }", "y")
	for _, name := range []string{"carrier", "dep", "hold", "pick", "mapKey", "mapVal", "opt", "keyed", "keyedField", "box", "lst", "un"} {
		narrow["p/out/"+name+".cbin"] = built["p/out/"+name+".cbin"]
	}
	p := openDecode(t, narrow)
	for _, sel := range [][]string{nil, {"a"}} {
		for _, name := range []string{"carrier", "dep", "hold", "pick", "mapKey", "mapVal", "opt", "keyed", "keyedField", "box", "lst", "un"} {
			res, err := p.Decode(context.Background(), "out/"+name+".cbin", sel)
			if err != nil {
				t.Fatalf("%s %v: %v", name, sel, err)
			}
			got := onlyE8154(t, res)
			if res.Value != name || res.Package != "a" || got.Package != "a" || !strings.Contains(got.Message, "unknown value x") {
				t.Errorf("%s, selection %v: finding %+v, result %+v", name, sel, got, res)
			}
		}
	}
}

const (
	loadB = "/// B.\npackage b\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = "
	loadA = "/// A.\npackage a\n\nimport b\n\n/// A use.\nrecord Use {\n  /// The ref.\n  spec: ref b.specs\n}\n\n/// The uses.\nlet uses: [Use] = []\n\nemit bin { out: \"@out/\", values: [uses] }\n"
)

// ADR-0028 §4 BUILD-DECODE, orchestrator round 3: an evaluation set aside that the compiler cannot make (a load.dir file that is not json, in a package that is loaded and not selected) is the *LoadError of Analysis.ViewErr, never dropped, when a table of that package is held.
func TestDecodeViewErr(t *testing.T) {
	fsys := mapFS{decodeProject: file(outProject), "p/b/b.canon": file(loadB + "{ x { w: 1 } }\n"), decodePkg: file(loadA)}
	builtDecode(t, fsys)
	loaded := mapFS{decodeProject: file(outProject), "p/b/b.canon": file(loadB + "load.dir(\"@out/specs/*\")\n"), decodePkg: file(loadA),
		"p/out/specs/x.json": file("{\"w\": 1}\n"), "p/out/specs/y.csv": file("w\n2\n"), "p/out/uses.cbin": fsys["p/out/uses.cbin"]}
	res, err := openDecode(t, loaded).Decode(context.Background(), "out/uses.cbin", []string{"a"})
	var le *build.LoadError
	if !errors.As(err, &le) || !errors.Is(err, build.ErrLoad) || res != nil {
		t.Errorf("a held table that cannot be loaded: %v, %v", res, err)
	}
}

// definesA is package a with refs into its load.defines table `codes` at positions a define value getter reads (`use`, `ev`) and at positions where they are keys only (the carrier's stored function, `keys`, `mapKey`, `top`), each naming KEY.
const definesA = `/// A.
package a

local let codes = load.defines("codes.h", prefix: "C_")

/// A kind.
enum Kind { code, num }

/// The arm.
type Arm(k: Kind) = match k {
  code => ref codes
  num => Int
}

/// Define value getters.
record Use {
  /// The code.
  c: ref codes
  /// The codes.
  cs: [ref codes]
}

/// A dependent field.
record Ev {
  /// K.
  k: Kind
  /// V.
  v: Arm(k)
}

/// Keys only.
record Keys {
  /// Map values.
  m: {String: ref codes}
  /// A union.
  u: ref codes | "none"
}

/// A carrier.
let carrier: Int = 1

/// A stored fn.
export fn pickCode() -> ref codes { return KEY }

/// Use.
let use: Use = { c: KEY, cs: [KEY] }
/// Ev.
let ev: Ev = { k: code, v: KEY }
/// Keys.
let keys: Keys = { m: { "a": KEY }, u: KEY }
/// Map key.
let mapKey: {ref codes: Int} = { KEY: 1 }
/// Top.
let top: ref codes = KEY

emit bin { out: "@out/", values: [carrier, use, ev, keys, mapKey, top] }
`

// definesTree is the project of package a, its header defining header and every ref of a naming key.
func definesTree(header, key string) mapFS {
	return mapFS{decodeProject: file(outProject), decodePkg: file(strings.ReplaceAll(definesA, "KEY", key)), "p/a/codes.h": file(header)}
}

// BINARY.md §6.3 "A ref", CODEGEN.md §5.8 (owed 112): canon decode holds the load.defines tables the value's refs name, so a file built with define C_X and decoded against a header that lacks it is `unknownValue` where a Go or C++ loader reads the define's value (a field's own, a list field's elements, a dependent arm's), and is read where a define ref is a key only (a stored function's result, a map value or key, a literal union, a value's own).
func TestDecodeHeldDefines(t *testing.T) {
	built := definesTree("#define C_X 1\n#define C_Y 2\n", "C_X")
	builtDecode(t, built)
	narrow := definesTree("#define C_Y 2\n", "C_Y")
	looked := map[string]bool{"use": true, "ev": true}
	for _, name := range []string{"carrier", "use", "ev", "keys", "mapKey", "top"} {
		narrow["p/out/"+name+".cbin"] = built["p/out/"+name+".cbin"]
		res, err := openDecode(t, narrow).Decode(context.Background(), "out/"+name+".cbin", nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !looked[name] {
			if len(res.Check.List) != 0 || res.Document == nil || res.Value != name {
				t.Errorf("%s, a key only: findings %v, result %+v", name, res.Check.List, res)
			}
			continue
		}
		got := onlyE8154(t, res)
		if res.Value != name || got.Package != "a" || !strings.Contains(got.Message, "unknown value C_X") || res.Document != nil {
			t.Errorf("%s: finding %+v, result %+v", name, got, res)
		}
	}
}
