package cgen_test

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// planOf is the C name plan of package pkg as the dumped package names its types: its own, or an import's emit c's.
func (d *dumper) planOf(pkg string) *ir.CNamePlan {
	ref := d.imports[pkg]
	if pkg == d.p.Name || ref == nil || ref.Package == nil {
		return d.pl
	}
	j := slices.IndexFunc(ref.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC })
	if j < 0 {
		return d.pl
	}
	return ir.PlanCNames(ref.Package, ref.Emits[j])
}

// classPkg is the package declaring a class, a case's by its variant's.
func (d *dumper) classPkg(class any) string {
	if t, ok := class.(ir.Type); ok {
		return ir.PkgOf(t)
	}
	c, ok := class.(*ir.Case)
	if !ok {
		return d.p.Name
	}
	for _, pk := range append([]*ir.Package{d.p}, d.importPackages()...) {
		for _, t := range pk.Types {
			if v, ok := t.(*ir.Variant); ok && slices.Contains(v.Cases, c) {
				return pk.Name
			}
		}
	}
	return d.p.Name
}

// importPackages are the imports' IRs.
func (d *dumper) importPackages() []*ir.Package {
	var out []*ir.Package
	for _, ref := range d.p.Imports {
		if ref.Package != nil {
			out = append(out, ref.Package)
		}
	}
	return out
}

// values are the values of the package a ref into pkg names.
func (d *dumper) values(pkg string) []*ir.Value {
	if ref := d.imports[pkg]; pkg != d.p.Name && ref != nil && ref.Package != nil {
		return ref.Package.Values
	}
	return d.p.Values
}

func (d *dumper) EnumName(e *ir.Enum) string        { return d.planOf(e.Pkg).EnumName(e) }
func (d *dumper) KindName(v *ir.Variant) string     { return d.planOf(v.Pkg).KindName(v) }
func (d *dumper) BranchName(x *ir.Dependent) string { return d.planOf(x.Pkg).BranchName(x) }
func (d *dumper) IDName(r *ir.Record) string        { return d.planOf(r.Pkg).IDName(r) }
func (d *dumper) ViewName(class any) string         { return d.planOf(d.classPkg(class)).ViewName(class) }
func (d *dumper) Enumerator(e *ir.Enum, m *ir.EnumMember) string {
	return d.planOf(e.Pkg).Enumerator(e, m)
}
func (d *dumper) KindMember(v *ir.Variant, c *ir.Case) string {
	return d.planOf(v.Pkg).KindMember(v, c)
}

// tableOf is the table let a ref names, in its own package or an import's, nil for another target.
func (d *dumper) tableOf(r *ir.RefTarget) *ir.Value {
	if r == nil || r.Coll != types.CollLet || len(r.Path) != 0 {
		return nil
	}
	vals := d.values(r.Pkg)
	i := slices.IndexFunc(vals, func(v *ir.Value) bool { return v.Name == r.Value })
	if i < 0 || vals[i].Type.Kind != types.Table || r.Pkg != d.p.Name && vals[i].Type.Coded == nil && !d.bakedImport(r.Pkg) {
		return nil
	}
	return vals[i]
}

// bakedImport reports an import whose emit c is baked, whose tables' ids are enums (CS-15).
func (d *dumper) bakedImport(pkg string) bool {
	ref := d.imports[pkg]
	return ref != nil && slices.ContainsFunc(ref.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC && e.Mode == ir.ModeBaked })
}

// ViewGetter is an optional member's view reader, by the class's owner's plan.
func (d *dumper) ViewGetter(class any, f *ir.Field) string {
	return d.planOf(d.classPkg(class)).ViewGetter(class, f)
}

// ViewResultGetter is an optional stored result's view reader, by the class's owner's plan.
func (d *dumper) ViewResultGetter(class any, fn *ir.ExportFn) string {
	return d.planOf(d.classPkg(class)).ViewResultGetter(class, fn)
}
