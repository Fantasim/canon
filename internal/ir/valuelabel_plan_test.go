package ir_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// CODEGEN.md §3.3, §5.9 (log-2026-12-15 "CPP-VALUELABEL", option A): a data-mode plan gives each of two values of one own record class the free Open<V> and Load<V> in the namespace and the class no static Open or Load; a class one value has keeps its static pair and its value no free reader; and FreeLoader names a loader only for a value the emit reads, so wthird, a third value of W that the emit's `values` leaves out, has none.
func TestCppSharedRecordReaders(t *testing.T) {
	p := worldOf(t, "testdata/cppplan/valuelabel.txtar")["vl"]
	e := emitOf(p, ir.TargetCpp)
	pl := ir.PlanCppNames(p, e)
	names := ir.CppScopeNames(pl)
	cases := []struct {
		scope, name string
		want        bool
	}{
		{e.Namespace, "OpenWnone", true}, {e.Namespace, "LoadWnone", true},
		{e.Namespace, "OpenWdefault", true}, {e.Namespace, "LoadWdefault", true},
		{"W", ir.CppOpen, false}, {"W", ir.CppLoad, false},
		{"S", ir.CppOpen, true}, {"S", ir.CppLoad, true},
		{e.Namespace, "OpenSolo", false}, {e.Namespace, "LoadSolo", false},
		{e.Namespace, "OpenWthird", false}, {e.Namespace, "LoadWthird", false},
	}
	for _, c := range cases {
		if names[c.scope][c.name] != c.want {
			t.Errorf("%s in scope %s: planned %v, want %v", c.name, c.scope, !c.want, c.want)
		}
	}
	free := map[string]bool{"wnone": true, "wdefault": true, "wthird": false, "solo": false}
	for name, has := range free { //canon:unordered each value alone
		i := slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == name })
		if i < 0 {
			t.Fatalf("no value %s in the fixture", name)
		}
		want := ""
		if has {
			want = ir.CppLoad + ir.UpperCamel(name)
		}
		if got := pl.FreeLoader(p.Values[i]); got != want {
			t.Errorf("FreeLoader(%s) = %q, want %q", name, got, want)
		}
	}
}
