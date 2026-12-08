package binwire_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
)

// definesDir holds refs into a load.defines table at each position a value holds one.
const definesDir = "testdata/defines"

// definesLooked are the values of definesDir whose define ref stands where a define value getter reads it: a field's own, a list field's elements, a dependent arm's wherever the dependent stands (CODEGEN.md §5.8, §5.6).
var definesLooked = []string{"field", "optField", "listField", "optListField", "caseField", "armField", "armsField", "armMap"}

// definesKeys are the values of definesDir whose define refs are keys only: the carrier's stored package function, optional list elements, a nested list, map values and keys, a literal union, a value's own (CODEGEN.md §5.8).
var definesKeys = []string{"carrier", "optElems", "nested", "mapValues", "mapKey", "union", "top", "topList"}

// BINARY.md §6.3 "A ref" (BIN-24), CODEGEN.md §5.8 (owed 112): a ref into a load.defines table a held set names is looked up where a Go or C++ loader reads the define's value, a field's own, a list field's elements and a dependent arm's: a held key is read, a key the held table lacks is `unknownValue` naming it; anywhere else it is a key and is read whatever the held table holds.
func TestHeldDefines(t *testing.T) {
	p := definesPackage(t)
	full := binwire.Held{"def.codes": {"C_ONE": true, "C_TWO": true}}
	lacks := binwire.Held{"def.codes": {"C_TWO": true}}
	seen := 0
	for _, v := range p.Values {
		looked := slices.Contains(definesLooked, v.Name)
		if !looked && !slices.Contains(definesKeys, v.Name) {
			continue
		}
		seen++
		file, err := binwire.Encode(inputOf(t, p, v))
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		if _, err := throughVerdict(file, p, v, full); err != nil {
			t.Errorf("%s, its key held: %v", v.Name, err)
		}
		_, err = throughVerdict(file, p, v, lacks)
		var r *binwire.RefusalError
		switch {
		case looked && (!errors.As(err, &r) || r.Variant != "unknownValue" || !strings.Contains(r.Error(), "unknown value C_ONE")):
			t.Errorf("%s, its key not held: %v, want unknownValue C_ONE", v.Name, err)
		case !looked && err != nil:
			t.Errorf("%s, a key only: %v, want the file read", v.Name, err)
		}
	}
	if want := len(definesLooked) + len(definesKeys); seen != want {
		t.Errorf("%d values judged, want %d", seen, want)
	}
}

// definesPackage is the package def of definesDir.
func definesPackage(t *testing.T) *ir.Package {
	t.Helper()
	pkgs := analyze(t, definesDir, nil)
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "def" })
	if i < 0 {
		t.Fatal("no package def")
	}
	return pkgs[i]
}
