package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/branch_optional.txt
	branchOptionalText string
	//go:embed text/dependent_get.txt
	dependentGetText string
	//go:embed text/dependent_next.txt
	dependentNextText string
)

// dependentField writes a dependent field's getters at pl (CS-13): Get<F>Branch, each branch's Get<F>As<Branch>, then Get<F>, the field's view.
func (w *walker) dependentField(pl place, f *ir.Field, fields []*ir.Field) error {
	d, ok := f.Type.Named.(*ir.Dependent)
	if !ok {
		return fmt.Errorf(fmtWrap, errMalformed, f.Name)
	}
	s := pl.to(f.Name)
	if err := w.branchGetter(pl, f, fields, d, s); err != nil {
		return err
	}
	for _, br := range d.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		a := &accessor{name: w.g.pl.Getter(pl.name, f, ir.BranchAs(br)), params: pl.params(w.vb.container)}
		if err := w.slot(a, &br.Type, true, slotAt{s.to(br.Name), pl.idx(), ""}); err != nil {
			return err
		}
		w.vb.add(a)
		if w.find(s.to(br.Name), clayout.RoleDefine) != nil { // a define-ref branch's Get<F>As<Branch>Value (CS-13)
			value := &accessor{name: w.g.pl.Getter(pl.name, f, ir.BranchAs(br)+cruntime.CValue), params: pl.params(w.vb.container)}
			if err := w.defineGetter(value, slotAt{s.to(br.Name), pl.idx(), ""}, true); err != nil {
				return err
			}
		}
	}
	return w.dependentView(pl, f, d)
}

// branch is a dependent value's branch at s, row idx (CL-03, CS-13): its branch column's cell, or its discriminant's member in the same row mapped through the type's match.
func (w *walker) branch(a *accessor, pl place, t *ir.TypeRef, fields []*ir.Field, s site) (cellRead, error) {
	idx := pl.idx()
	if col := w.find(s, clayout.RoleBranch); col != nil {
		return w.cell(a, col, idx)
	}
	d, _ := t.Named.(*ir.Dependent)
	route := ir.DiscFields(fields, *t)
	if len(route) == 0 || d == nil {
		return cellRead{}, fmt.Errorf(fmtColumn, errMalformed, s.path, clayout.RoleBranch)
	}
	at, disc := pl.site, &ir.TypeRef{}
	for _, f := range route {
		at, disc = at.to(f.Name), bare(&f.Type)
	}
	col, err := w.column(at, clayout.RoleValue)
	if err != nil {
		return cellRead{}, err
	}
	m, err := w.cell(a, col, idx)
	if err != nil {
		return cellRead{}, err
	}
	return cellRead{vals: []string{byMember(d, w.foreignCodes(disc), m.vals[0])}}, nil
}

// foreignCodes is the @codes enum of another package t is, whose column holds a member's code (DECISIONS 754 (3)); nil for any other type.
func (w *walker) foreignCodes(t *ir.TypeRef) *ir.Enum {
	if e, ok := t.Named.(*ir.Enum); ok && t.Kind == types.Enum && e.Codes != nil && e.Pkg != w.g.p.Name {
		return e
	}
	return nil
}

// byMember maps a discriminant's cell m to its branch (CS-13): the type's match, a fixed chain of tests of the member's position, or of its code when codes is not nil.
func byMember(d *ir.Dependent, codes *ir.Enum, m string) string {
	if len(d.ByMember) == 0 {
		return zeroValue
	}
	m, member := paren(m), countText
	if codes != nil {
		bits, signed := width(*codes.Codes), codes.Codes.Signed
		m, member = fmt.Sprintf(castFormat, intType(bits, signed), m), func(at int) string { return intMacro(bits, signed, codes.Members[at].Code) }
	}
	last := len(d.ByMember) - 1
	text := fmt.Sprintf(uintMacroFormat, d.ByMember[last])
	for i := range last {
		at := last - 1 - i
		text = fmt.Sprintf(memberTestFormat, m, member(at), d.ByMember[at], text)
	}
	return text
}

// branchGetter writes Get<F>Branch: the branch; an optional field's through a bool, false when absent (CS-13).
func (w *walker) branchGetter(pl place, f *ir.Field, fields []*ir.Field, d *ir.Dependent, s site) error {
	ret := w.g.plan(d).BranchName(d)
	a := &accessor{ret: ret, name: w.g.pl.Getter(pl.name, f, cruntime.CBranch), params: pl.params(w.vb.container)}
	b, err := w.branch(a, pl, &f.Type, fields, s)
	if err != nil {
		return err
	}
	value := fmt.Sprintf(castFormat, ret, paren(b.vals[0]))
	switch {
	case !f.Optional:
		a.body.write(returned(value))
	case w.find(s, clayout.RoleBranch) != nil:
		w.finish(a, got{ret: ret, expr: value, present: b.present, zero: []string{fmt.Sprintf(zeroOutFormat, cruntime.CParamOut, fmt.Sprintf(castFormat, ret, zeroText))}}, true)
		a.ret, a.params = boolType, fmt.Sprintf(outParam, a.params, ret)
	default:
		cases, err := w.armCases(a, d, s, pl.idx())
		if err != nil {
			return err
		}
		a.ret, a.params = boolType, fmt.Sprintf(outParam, a.params, ret)
		a.body.write(fmt.Sprintf(branchOptionalText, b.vals[0], cases, ret))
	}
	w.vb.add(a)
	return nil
}

// armCases are the cases of a computed optional branch: each branch present when its arm's cell is (CL-03); a Never branch never.
func (w *walker) armCases(a *accessor, d *ir.Dependent, s site, idx string) (string, error) {
	var b strings.Builder
	for i, br := range d.Branches {
		present := falseText
		if br.Type.Kind != types.Never {
			col := w.find(s.to(br.Name), clayout.RoleValue)
			if col == nil {
				return "", fmt.Errorf(fmtColumn, errMalformed, s.to(br.Name).path, clayout.RoleValue)
			}
			cr, err := w.cell(a, col, idx)
			if err != nil {
				return "", err
			}
			if present = cr.present; present == "" {
				present = trueText
			}
		}
		fmt.Fprintf(&b, armCaseFormat, i, present, w.g.plan(d).BranchName(d), i)
	}
	return b.String(), nil
}

// dependentView writes Get<F>, the field's dependent view (CS-13, CS-20): its branch and the arm that holds, defined in .gen.c, where C initialises the view.
func (w *walker) dependentView(pl place, f *ir.Field, d *ir.Dependent) error {
	view := w.g.plan(d).ViewName(d)
	a := &accessor{ret: view, name: w.g.pl.Getter(pl.name, f, ""), params: pl.params(w.vb.container), outOfLine: true}
	args, branch := pl.args(), w.g.pl.Getter(pl.name, f, cruntime.CBranch)
	arms := w.arms(d, func(br *ir.Branch) string { return w.g.pl.Getter(pl.name, f, ir.BranchAs(br)) }, args) +
		w.armValues(d, pl.to(f.Name), func(br *ir.Branch) string { return w.g.pl.Getter(pl.name, f, ir.BranchAs(br)+cruntime.CValue) }, args)
	zero, err := w.zeroArms(d, cruntime.CParamOut+arrow)
	if err != nil {
		return err
	}
	if f.Optional {
		a.ret, a.params = boolType, fmt.Sprintf(outParam, a.params, view)
		a.body.write(fmt.Sprintf(dependentGetText, zero, branch, args, arms))
	} else {
		a.body.line(1, declFormat, view, cruntime.CLocalEl)
		a.body.write(strings.ReplaceAll(zero, cruntime.CParamOut+arrow, cruntime.CLocalEl+dot))
		a.body.line(1, branchSetFormat, cruntime.CLocalEl, cruntime.CMemberBranch, branch, args)
		a.body.write(strings.ReplaceAll(arms, cruntime.CParamOut+arrow, cruntime.CLocalEl+dot))
		a.body.write(returned(cruntime.CLocalEl))
	}
	w.vb.add(a)
	return nil
}

// zeroArms are the lines writing the dependent view at target zero member by member, as Read writes an absent one
// (CS-21, CS-34: an aggregate store may become a call to memset; DECISIONS 751 (2)).
func (w *walker) zeroArms(d *ir.Dependent, target string) (string, error) {
	a := &accessor{}
	err := w.zeroDependent(a, 1, target, d)
	return a.body.String(), err
}

// arms are the lines writing out->as's arm that holds, through each branch's reader at args.
func (w *walker) arms(d *ir.Dependent, reader func(*ir.Branch) string, args string) string {
	var b strings.Builder
	for i, br := range d.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		fmt.Fprintf(&b, armReadFormat, cruntime.CParamOut, cruntime.CMemberBranch, i, reader(br), args, cruntime.CMemberAs, w.g.pl.ViewBranchMember(br))
	}
	return b.String()
}

// armValues are the lines writing out-><arm>Value of the define-ref arm that holds, through its value reader at args: the
// arms whose define value a column beside the key holds (CS-13, CS-20; DECISIONS 747 (3), 750 (6)).
func (w *walker) armValues(d *ir.Dependent, s site, reader func(*ir.Branch) string, args string) string {
	var b strings.Builder
	for i, br := range d.Branches {
		if w.find(s.to(br.Name), clayout.RoleDefine) != nil {
			fmt.Fprintf(&b, armValueFormat, cruntime.CParamOut, cruntime.CMemberBranch, i, reader(br), args, w.g.pl.ViewBranchValueMember(br))
		}
	}
	return b.String()
}

// nextArmValues are Next's lines setting out-><arm>Value of the define-ref arm that holds, from the column beside its key
// at the cursor's element (DECISIONS 752 (3)).
func (w *walker) nextArmValues(a *accessor, c *coll, d *ir.Dependent) (string, error) {
	var b strings.Builder
	row := fmt.Sprintf(elemRowFormat, c.param, cursorIndex)
	for i, br := range d.Branches {
		s := c.elem.to(br.Name)
		if w.find(s, clayout.RoleDefine) == nil {
			continue
		}
		v, err := w.defineValue(a, s, row)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, armValueSetFormat, cruntime.CParamOut, cruntime.CMemberBranch, i, w.g.pl.ViewBranchValueMember(br), v.expr)
	}
	return b.String(), nil
}

// listBranch writes a list of dependent values' Get<F>Branch (CS-13, N16): from the row's discriminant, or else from its first element's branch column, 0 for an empty list.
func (w *walker) listBranch(pl place, f *ir.Field, fields []*ir.Field) error {
	elem := bare(&f.Type).Elem
	d, ok := elem.Named.(*ir.Dependent)
	if !ok {
		return fmt.Errorf(fmtWrap, errMalformed, f.Name)
	}
	ret := w.g.plan(d).BranchName(d)
	a := &accessor{ret: ret, name: w.g.pl.Getter(pl.name, f, cruntime.CBranch), params: pl.params(w.vb.container)}
	s := pl.to(f.Name)
	if len(ir.DiscFields(fields, *elem)) > 0 {
		b, err := w.branch(a, pl, elem, fields, site{seg: -1})
		if err != nil {
			return err
		}
		a.body.write(returned(fmt.Sprintf(castFormat, ret, paren(b.vals[0]))))
		w.vb.add(a)
		return nil
	}
	at, n, err := w.span(a, s, pl.idx())
	if err != nil {
		return err
	}
	ends, err := w.column(s, clayout.RoleEnds)
	if err != nil {
		return err
	}
	b, err := w.cell(a, w.find(site{seg: ends.Segment}, clayout.RoleBranch), at)
	if err != nil {
		return err
	}
	a.body.write(returned(fmt.Sprintf(firstBranchFormat, n, ret, ret, paren(b.vals[0]))))
	w.vb.add(a)
	return nil
}

// atBranches writes a list of dependent values' At<Branch> per branch that is not Never: the element's arm, false when another branch holds (CS-14).
func (w *walker) atBranches(c *coll, e *ir.TypeRef) error {
	d, ok := e.Named.(*ir.Dependent)
	if !ok {
		return fmt.Errorf(fmtWrap, errMalformed, c.q)
	}
	for _, br := range d.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		a := &accessor{name: w.g.pl.AtBranch(c.q, br), params: c.index(w.vb.container)}
		a.body.text(1, c.check())
		if err := w.slot(a, &br.Type, true, slotAt{c.elem.to(br.Name), c.row(), ""}); err != nil {
			return err
		}
		w.vb.add(a)
	}
	return nil
}

// dependentNext is a list of dependent values' Next: each element's view, its branch from its branch column (CS-14), defined in .gen.c.
func (w *walker) dependentNext(a *accessor, c *coll, e *ir.TypeRef) error {
	d, ok := e.Named.(*ir.Dependent)
	if !ok {
		return fmt.Errorf(fmtWrap, errMalformed, c.q)
	}
	view := w.g.plan(d).ViewName(d)
	a.outOfLine, a.params = true, fmt.Sprintf(nextParams, w.vb.container, view)
	col, err := w.column(c.elem, clayout.RoleBranch)
	if err != nil {
		return err
	}
	b, err := w.cell(a, col, fmt.Sprintf(elemRowFormat, c.param, cursorIndex))
	if err != nil {
		return err
	}
	arms := w.arms(d, func(br *ir.Branch) string { return w.g.pl.AtBranch(c.q, br) }, fmt.Sprintf(atCursorArgs, c.param))
	values, err := w.nextArmValues(a, c, d)
	if err != nil {
		return err
	}
	arms += values
	zero, err := w.zeroArms(d, cruntime.CParamOut+arrow)
	if err != nil {
		return err
	}
	a.body.write(fmt.Sprintf(dependentNextText, c.handle, c.param, zero, w.g.plan(d).BranchName(d), b.vals[0], arms))
	w.vb.add(a)
	return nil
}
