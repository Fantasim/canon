package binwire_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

const (
	examplesDir = "../../examples"
	fixturesDir = "_fixtures"
)

// fixtureRoots are the roots the examples read, each redirected to its fixture (examples/_fixtures/README.md).
var fixtureRoots = []string{"resource", "client"}

// exampleIR is stage E over every package of a copy of examples/ (fixture.Project), its read roots on their fixtures and every other root on an
// empty directory: nothing is written.
func exampleIR(t *testing.T) []*ir.Package {
	t.Helper()
	dir := fixture.Project(t, examplesDir)
	data, err := os.ReadFile(filepath.Join(dir, project.FileName))
	if err != nil {
		t.Fatal(err)
	}
	set := &source.FileSet{}
	src, err := set.Add(project.FileName, "/"+project.FileName, data)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := project.Load(src, diag.NewBag(set, ""))
	if err != nil {
		t.Fatal(err)
	}
	roots, empty := map[string]string{}, t.TempDir()
	for _, r := range proj.Roots {
		if slices.Contains(fixtureRoots, r.Name) {
			roots[r.Name] = filepath.Join(dir, fixturesDir, r.Name)
			continue
		}
		roots[r.Name] = filepath.Join(empty, r.Name)
		if err = os.MkdirAll(roots[r.Name], 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return analyze(t, dir, roots)
}

// exampleValue is one value of examples/ with its package.
type exampleValue struct {
	p *ir.Package
	v *ir.Value
}

// exampleValues are the values of examples/ that have a schema identifier, every one a data file can hold.
func exampleValues(t *testing.T) []exampleValue {
	t.Helper()
	var out []exampleValue
	for _, p := range exampleIR(t) {
		for _, v := range p.Values {
			if v.Schema != "" && v.V != nil {
				out = append(out, exampleValue{p, v})
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("no example value has a schema identifier")
	}
	return out
}

// BINARY.md §2 (BIN-01), §4.7 and §4.13 (BIN-08, BIN-14): every value of examples/ encodes, or is refused only as a type with no binary form (ErrNoForm), never as an internal error; the refusals are listed.
func TestExamplesEncode(t *testing.T) {
	var refused []string
	for _, ev := range exampleValues(t) {
		_, err := binwire.Encode(inputOf(t, ev.p, ev.v))
		switch {
		case err == nil:
		case errors.Is(err, binwire.ErrNoForm):
			refused = append(refused, ev.p.Name+"."+ev.v.Name)
		default:
			t.Errorf("%s.%s: %v", ev.p.Name, ev.v.Name, err)
		}
	}
	t.Logf("refused with ErrNoForm: %s", strings.Join(refused, ", "))
}
