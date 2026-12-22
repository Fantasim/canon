package cgen

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
)

// classPlan is the C name plan of the package declaring a class: a case's by its variant's.
func (d *driver) classPlan(class any) *ir.CNamePlan {
	if t, ok := class.(ir.Type); ok {
		return d.g.plan(t)
	}
	c, ok := class.(*ir.Case)
	if !ok {
		return d.g.pl
	}
	pkgs := []*ir.Package{d.g.p}
	for _, ref := range d.g.p.Imports {
		if ref.Package != nil {
			pkgs = append(pkgs, ref.Package)
		}
	}
	for _, pk := range pkgs {
		for _, t := range pk.Types {
			if v, ok := t.(*ir.Variant); ok && slices.Contains(v.Cases, c) {
				return d.g.planOf(pk.Name)
			}
		}
	}
	return d.g.pl
}

func (d *driver) enumName(e *ir.Enum) string        { return d.g.plan(e).EnumName(e) }
func (d *driver) kindName(v *ir.Variant) string     { return d.g.plan(v).KindName(v) }
func (d *driver) branchName(x *ir.Dependent) string { return d.g.plan(x).BranchName(x) }
func (d *driver) viewName(class any) string         { return d.classPlan(class).ViewName(class) }

func (d *driver) enumerator(e *ir.Enum, m *ir.EnumMember) string { return d.g.plan(e).Enumerator(e, m) }

func (d *driver) kindMember(v *ir.Variant, c *ir.Case) string { return d.g.plan(v).KindMember(v, c) }

// viewGetter is an optional member's view reader, by the class's owner's plan.
func (d *driver) viewGetter(class any, f *ir.Field) string {
	return d.classPlan(class).ViewGetter(class, f)
}

// viewResultGetter is an optional stored result's view reader, by the class's owner's plan.
func (d *driver) viewResultGetter(class any, fn *ir.ExportFn) string {
	return d.classPlan(class).ViewResultGetter(class, fn)
}
