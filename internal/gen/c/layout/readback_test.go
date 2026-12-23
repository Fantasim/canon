package clayout_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// refusedPackages are the example packages C refuses as C++ does: a map keyed by a dependent union (a view only).
var refusedPackages = []string{"resource.adventurequest"}

// CODEGEN.md §8a.11 CT-12 (CL-01-CL-04, CL-15, CL-16): every example value C bakes reads back, node for node.
func TestLayoutReadBack(t *testing.T) {
	values := 0
	var refused []string
	for _, p := range exampleIR(t) {
		n, err := readBack(t, p)
		if errors.Is(err, clayout.ErrKind) {
			refused = append(refused, p.Name)
		} else if err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
		values += n
	}
	if !slices.Equal(refused, refusedPackages) {
		t.Errorf("refused %v, want %v", refused, refusedPackages)
	}
	if values == 0 {
		t.Fatal("no example value was laid out")
	}
	t.Logf("%d values read back", values)
}

// DECISIONS 780 (4), CODEGEN.md §8a.2 CL-02: a Never? field takes no column, wherever the record that holds it stands, and every value beside it reads back.
func TestLayoutNoColumn(t *testing.T) {
	const field = "gone"
	for _, p := range fixtureIR(t, viewlessDir) {
		if n, err := readBack(t, p); err != nil || n == 0 {
			t.Fatalf("%s: %d values read back: %v", p.Name, n, err)
		}
		lay, err := clayout.Layout(p)
		if err != nil {
			t.Fatal(err)
		}
		if at := fieldColumn(lay, field); at != "" {
			t.Errorf("%s: column %s of a Never? field", p.Name, at)
		}
	}
}

// fieldColumn is the value and the path of the first column of a field named field, "" for none.
func fieldColumn(lay *clayout.Package, field string) string {
	for _, v := range lay.Values {
		for _, s := range v.Segments {
			if i := slices.IndexFunc(s.Columns, func(c *clayout.Column) bool { return strings.HasSuffix(c.Path, field) }); i >= 0 {
				return v.Name + " " + s.Columns[i].Path
			}
		}
	}
	return ""
}

// readBack lays p out and reads every value back; it returns how many it read.
func readBack(t *testing.T, p *ir.Package) (int, error) {
	t.Helper()
	lay, err := clayout.Layout(p)
	if err != nil {
		return 0, err
	}
	for _, v := range lay.Values {
		if err := sameValue(p, lay, v); err != nil {
			t.Errorf("%s.%s: %v", p.Name, v.Name, err)
		}
	}
	for _, v := range lay.Fns {
		if err := sameAs(p, lay, v, fnValue(fnOf(p, v))); err != nil {
			t.Errorf("%s.%s(): %v", p.Name, v.Name, err)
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
	return sameAs(p, lay, v, p.Values[i])
}

// sameAs compares value v read back with the IR value iv.
func sameAs(p *ir.Package, lay *clayout.Package, v *clayout.Value, iv *ir.Value) error {
	want, err := valueNode(p, iv)
	if err != nil {
		return fmt.Errorf("reference: %w", err)
	}
	r, err := newReader(p.Name, lay, v)
	if err != nil {
		return err
	}
	got, err := r.value(iv)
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
		gl, wl := lineAt(g, i), lineAt(w, i)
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

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "<end>"
}
