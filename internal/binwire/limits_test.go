package binwire_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/types"
)

// BINARY.md §7 (BIN-25), §9 (BIN-27): every vector and example value is within the limits Limits judges, and Marker reads each vector's identifier back from its file.
func TestLimitsAndMarker(t *testing.T) {
	pkgs := analyze(t, vectorsDir, nil)
	for _, vc := range vectors {
		p, v := valueIn(t, pkgs, vc.pkg, vc.name)
		if err := binwire.Limits(p, v); err != nil {
			t.Errorf("Limits(%s.%s): %v", vc.pkg, vc.name, err)
		}
		b, err := os.ReadFile(filepath.Join(vectorsDir, vc.pkg+"."+vc.name+types.BinaryDataExt))
		if id, ok := binwire.Marker(b); err != nil || !ok || id != v.Schema {
			t.Errorf("Marker(%s.%s) = %q %v (%v), want %q", vc.pkg, vc.name, id, ok, err, v.Schema)
		}
	}
	for _, ev := range exampleValues(t) {
		if err := binwire.Limits(ev.p, ev.v); err != nil {
			t.Errorf("Limits(%s.%s): %v", ev.p.Name, ev.v.Name, err)
		}
	}
	p, v := valueIn(t, pkgs, "vec", "scalars")
	long := *v
	long.Schema = "vec." + strings.Repeat("S", binwire.MaxSchemaBytes+1-len("vec.@a1874cf7")) + "@a1874cf7"
	var le *binwire.LimitError
	if err := binwire.Limits(p, &long); !errors.As(err, &le) || le.What != binwire.LimitSchema {
		t.Errorf("Limits of a %d-byte identifier: %v", len(long.Schema), err)
	}
}

// ERRORS.md E8155: a LimitError names its variant.
func TestLimitErrorText(t *testing.T) {
	for _, c := range []struct {
		what binwire.Limit
		name string
	}{{binwire.LimitFile, "fileSize"}, {binwire.LimitCount, "count"}, {binwire.LimitDepth, "depth"}, {binwire.LimitSchema, "schema"}} {
		err := &binwire.LimitError{What: c.what, N: 2, Max: 1, Path: "v.f"}
		if !strings.Contains(err.Error(), c.name) || !strings.Contains(err.Error(), "v.f") {
			t.Errorf("%v: %q names no %s", c.what, err.Error(), c.name)
		}
	}
}
