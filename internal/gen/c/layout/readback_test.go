package clayout_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// stringForms are both of CL-16's candidates, each of which must read back until the measurement fixes one.
var stringForms = []clayout.StringForm{clayout.LengthColumn, clayout.LengthPrefix}

// refusedPackages are the example packages C refuses as C++ does: a map keyed by a dependent union (a view only).
var refusedPackages = []string{"resource.adventurequest"}

// CODEGEN.md §8a.11 CT-12 (CL-01-CL-04, CL-15, CL-16): every example value C bakes reads back in both string forms.
func TestLayoutReadBack(t *testing.T) {
	values := 0
	for _, f := range stringForms {
		var refused []string
		for _, p := range exampleIR(t) {
			n, err := readBack(t, p, f)
			if errors.Is(err, clayout.ErrKind) {
				refused = append(refused, p.Name)
			} else if err != nil {
				t.Errorf("%s: %v", p.Name, err)
			}
			values += n
		}
		if !slices.Equal(refused, refusedPackages) {
			t.Errorf("form %d: refused %v, want %v", f, refused, refusedPackages)
		}
	}
	if values == 0 {
		t.Fatal("no example value was laid out")
	}
	t.Logf("%d values read back", values)
}

// readBack lays p out in form f and reads every value back; it returns how many it read.
func readBack(t *testing.T, p *ir.Package, f clayout.StringForm) (int, error) {
	t.Helper()
	lay, err := clayout.Layout(p, f)
	if err != nil {
		return 0, err
	}
	for _, v := range lay.Values {
		if err := sameValue(p, lay, v); err != nil {
			t.Errorf("%s.%s (form %d): %v", p.Name, v.Name, f, err)
		}
	}
	return len(lay.Values), nil
}

// sameValue compares value v read back with its IR value.
func sameValue(p *ir.Package, lay *clayout.Package, v *clayout.Value) error {
	i := slices.IndexFunc(p.Values, func(x *ir.Value) bool { return x.Name == v.Name })
	if i < 0 {
		return fmt.Errorf("no IR value")
	}
	want, err := valueNode(p, p.Values[i])
	if err != nil {
		return fmt.Errorf("reference: %w", err)
	}
	r, err := newReader(p, lay, v)
	if err != nil {
		return err
	}
	got, err := r.value(p.Values[i])
	if err != nil {
		return fmt.Errorf("reader: %w", err)
	}
	if g, w := got.String(), want.String(); g != w {
		return fmt.Errorf("read back differs:\n%s", firstDiff(g, w))
	}
	return nil
}

// firstDiff is the first differing line of two dumps, with its line number.
func firstDiff(got, want string) string {
	g, w := splitLines(got), splitLines(want)
	for i := range max(len(g), len(w)) {
		gl, wl := at(g, i), at(w, i)
		if gl != wl {
			return fmt.Sprintf("line %d: got %q, want %q", i+1, gl, wl)
		}
	}
	return ""
}

func splitLines(s string) []string {
	var out []string
	for len(s) > 0 {
		i := 0
		for i < len(s) && s[i] != '\n' {
			i++
		}
		out = append(out, s[:i])
		s = s[min(i+1, len(s)):]
	}
	return out
}

func at(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "<end>"
}
