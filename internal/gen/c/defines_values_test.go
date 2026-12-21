package cgen_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// CODEGEN.md CS-13, CS-14, CS-15, CS-20, DECISIONS 747 (3), 750 (6): Get<F>Value, AtValue, Get<F>As<B>Value and Read's
// <f>Value and <arm>Value equal the IR's define table at the key, at the root and below, in both header modes; a
// [ref D?] list and a map hold keys only.
func TestDefineValues(t *testing.T) {
	var p *ir.Package
	for _, b := range bakedPackages(t) {
		if b.Name == "defs" {
			p = b
		}
	}
	if p == nil {
		t.Fatal("no baked fixture defs")
	}
	want := defineLines(t, p)
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		t.Run(strings.TrimPrefix(headerNames[header], "/"), func(t *testing.T) {
			e := *cEmit(p)
			e.CHeader = header
			files, err := cgen.Generate(p, &e)
			if err != nil {
				t.Fatal(err)
			}
			for _, keysOnly := range []string{"defs_Slots_Maybe_AtValue", "defs_Slots_Named_AtValue", "defs_Slots_Named_ValueAtValue"} {
				if strings.Contains(fileOf(t, files, ".gen.h"), keysOnly) {
					t.Errorf("the header declares %s: a [ref D?] list or a map holds keys only (CS-20)", keysOnly)
				}
			}
			dir := writeFiles(t, files, map[string]string{"values.c": driver(t, "define_values.c", "defs.gen.h")})
			for _, row := range hostedC99(t) {
				if got := run(t, dir, row, "values.c", "defs.gen.c"); got != want {
					t.Errorf("%s:\n%s\nwant:\n%s", row.Name, got, want)
				}
			}
		})
	}
}

// defineLines are what define_values.c prints, from the IR: each Slot row twice (getters, views), then the pick twice.
func defineLines(t *testing.T, p *ir.Package) string {
	t.Helper()
	d := ir.DefinesOf(p, &ir.RefTarget{Pkg: p.Name, Value: "codes"})
	if d == nil {
		t.Fatal("no define table codes")
	}
	pair := func(v value.Value) string {
		r, ok := v.(*value.Ref)
		i, found := slices.BinarySearch(d.Names, r.Key.S)
		if !ok || !found {
			t.Fatalf("%v is no define ref", v)
		}
		return fmt.Sprintf("%s=%d", r.Key.S, d.Values[i])
	}
	var b strings.Builder
	row := func(r *value.Record) {
		line := pair(r.Fields[0]) + " "
		if _, none := r.Fields[1].(*value.None); none {
			line += "-=0 "
		} else {
			line += pair(r.Fields[1]) + " "
		}
		line += "["
		for _, e := range r.Fields[2].(*value.List).Elems {
			line += pair(e) + ","
		}
		line += "] <"
		for _, e := range r.Fields[7].(*value.List).Elems {
			if n, ok := e.(*value.Int); ok {
				line += fmt.Sprintf("#%d,", n.V)
			} else {
				line += pair(e) + ","
			}
		}
		line += "> "
		if n, ok := r.Fields[6].(*value.Int); ok {
			line += fmt.Sprintf("#%d", n.V)
		} else {
			line += pair(r.Fields[6])
		}
		b.WriteString(line + "\n" + line + "\n")
	}
	for _, v := range p.Values {
		switch v.Name {
		case "slots":
			for _, e := range v.V.(*value.List).Elems {
				row(e.(*value.Record))
			}
		case "outer":
			outer := v.V.(*value.Record)
			for _, e := range outer.Fields[0].(*value.List).Elems {
				row(e.(*value.Record))
			}
			pick := outer.Fields[1].(*value.Record)
			b.WriteString(pair(pick.Fields[0]) + "\n" + pair(pick.Fields[0]) + "\n")
		}
	}
	return b.String()
}
