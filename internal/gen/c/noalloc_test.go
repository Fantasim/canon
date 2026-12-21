package cgen_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/types"
)

// CODEGEN.md §8a.11 CT-09, §8a.2 CL-13: no .data, .bss, data relocation or allocation, each array its own section; CS-34's undefined symbols on every row.
func TestBakedNoAlloc(t *testing.T) {
	for _, p := range bakedPackages(t) {
		for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
			t.Run(p.Name+headerNames[header], func(t *testing.T) {
				t.Parallel()
				e := *cEmit(p)
				e.CHeader = header
				files := generate(t, subject{p, &e})
				last := p.Name[strings.LastIndex(p.Name, ".")+1:]
				values, want := dumped(t, p, &e)
				lay := layoutOf(t, p)
				dir := writeFiles(t, files, map[string]string{"dump.c": newDumper(p, &e, lay).source(last+".gen.h", values)})
				noAllocChecks(t, noAllocCase{p, files, dir, last + ".gen.c", nil, want})
			})
		}
	}
}

// noAllocCase is a package p, its output files written in dir, its .gen.c src there, the other objects its driver dump.c
// links (the packages it imports), and the dump the driver must print.
type noAllocCase struct {
	p        *ir.Package
	files    []ir.File
	dir, src string
	others   []string
	want     string
}

// noAllocChecks are CT-09's checks of c's object: CS-34's undefined symbols, the stamp objects of other packages its
// header redeclares aside; no data section; one section per array; no data relocation; no allocation.
func noAllocChecks(t *testing.T, c noAllocCase) {
	t.Helper()
	p, files, dir, src, others, want := c.p, c.files, c.dir, c.src, c.others, c.want
	rows, hosted := cc.Rows(t), hostedC99(t)[0]
	stamps := map[string]bool{}
	for _, m := range redeclared.FindAllStringSubmatch(fileOf(t, files, ".gen.h"), -1) {
		stamps[m[1]] = true // another package's stamp object, which the object reads (CS-04 rule 4; DECISIONS 754 (3))
	}
	for _, row := range rows {
		if row.Optional && slices.Contains(row.Flags, generalRegsOnly) && holdsFloat(p) {
			t.Logf("%s: no double exists under %s, so a Float getter cannot compile there (reported gap)", row.Name, generalRegsOnly)
			continue
		}
		for _, opt := range []string{"-O2", "-Os"} {
			syms := cc.UndefinedSymbols(t, cc.Object(t, dir, row, src, opt))
			if bad := slices.DeleteFunc(row.Unexpected(syms), func(s string) bool { return stamps[s] }); len(bad) > 0 {
				t.Errorf("%s %s: undefined %v", row.Name, opt, bad)
			}
		}
	}
	obj := cc.Object(t, dir, hosted, src, "-O2", "-fPIC", "-fdata-sections")
	sizes := cc.Size(t, obj)
	if data := cc.DataSections(sizes); len(data) > 0 {
		t.Errorf("data sections %v", data)
	}
	for _, name := range arrayNames(fileOf(t, files, ".gen.c")) {
		if _, ok := sizes[rodataPrefix+name]; !ok {
			t.Errorf("array %s shares a section (CL-13)", name)
		}
	}
	if relocs := cc.Relocs(t, obj); len(relocs) > 0 {
		t.Errorf("relocations into data %v", relocs)
	}
	got, err := cc.NoAlloc(t, dir, hosted, append([]string{"dump.c", src}, others...)...)
	if err != nil || got != want {
		t.Errorf("the driver with aborting allocators: %v\n%s\nwant:\n%s", err, got, want)
	}
}

const (
	generalRegsOnly = "-mgeneral-regs-only"
	rodataPrefix    = ".rodata."
)

// arrayDef is a data array's definition in a .gen.c (CL-13).
var arrayDef = regexp.MustCompile(`(?m)^const [a-z0-9_ ]+ (\w+)\[\d*\] =`)

// arrayNames are the data arrays a .gen.c defines.
func arrayNames(src string) []string {
	var out []string
	for _, m := range arrayDef.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	return out
}

// holdsFloat reports a package declaring a Float (binary64) field, stored result, value or package fn result, whose
// getter returns a double.
func holdsFloat(p *ir.Package) bool {
	for _, t := range p.Types {
		if slices.ContainsFunc(bodies(t), floatBody) {
			return true
		}
	}
	return slices.ContainsFunc(p.Values, func(v *ir.Value) bool { return holdsF64(&v.Type) }) ||
		slices.ContainsFunc(p.Fns, func(fn *ir.ExportFn) bool { return holdsF64(&fn.Result) })
}

// body is a record's or case's fields and stored fns.
type body struct {
	fields []*ir.Field
	fns    []*ir.ExportFn
}

// bodies are a type's record body or its cases'.
func bodies(t ir.Type) []body {
	switch x := t.(type) {
	case *ir.Record:
		return []body{{x.Fields, x.Methods}}
	case *ir.Variant:
		var out []body
		for _, c := range x.Cases {
			out = append(out, body{c.Fields, c.Methods})
		}
		return out
	}
	return nil
}

// floatBody reports a body holding a binary64 Float.
func floatBody(b body) bool {
	return slices.ContainsFunc(b.fields, func(f *ir.Field) bool { return holdsF64(&f.Type) }) ||
		slices.ContainsFunc(b.fns, func(fn *ir.ExportFn) bool { return holdsF64(&fn.Result) })
}

// holdsF64 reports a Float of 64 bits in t, its elements or its keys.
func holdsF64(t *ir.TypeRef) bool {
	return t != nil && (t.Kind == types.Float && t.Bits != 32 || holdsF64(t.Elem) || holdsF64(t.Key))
}
