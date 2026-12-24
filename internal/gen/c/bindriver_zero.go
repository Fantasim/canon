package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// What a dump checks of a value that is not there, and of a define's value (CODEGEN.md §8a.6 CS-20, §8a.12 CBR-04).
var (
	//go:embed text/bindriver/zero_fn.txt
	bdZeroFnText string
	//go:embed text/bindriver/zero_call.txt
	bdZeroCallText string
	//go:embed text/bindriver/zero_kind.txt
	bdZeroKindText string
	//go:embed text/bindriver/zero_branch.txt
	bdZeroBranchText string
	//go:embed text/bindriver/zero_handle.txt
	bdZeroHandleText string
	//go:embed text/bindriver/zero_rec.txt
	bdZeroRecText string
	//go:embed text/bindriver/zero_text.txt
	bdZeroTextText string
	//go:embed text/bindriver/zero_number.txt
	bdZeroNumberText string
	//go:embed text/bindriver/zero_has.txt
	bdZeroHasText string
	//go:embed text/bindriver/defines.txt
	bdDefinesText string
	//go:embed text/bindriver/defines_fn.txt
	bdDefinesFnText string
	//go:embed text/bindriver/defines_check.txt
	bdDefinesCheckText string
)

// absent checks the member x of an absent value, a canon_rec's of no place.
func (d *binDriver) absent(s binSlot, x string) string {
	if !s.rec {
		return d.zero(s.t, x)
	}
	return fmt.Sprintf(bdZeroRecText, x)
}

// zero checks an absent value x: zero member by member, an absent string of length 0 with an address, a variant's kind 0 and its first case, a dependent value's first arm (CS-20).
func (d *binDriver) zero(t *ir.TypeRef, x string) string {
	pl := d.classPlan(t.Named)
	switch {
	case d.holdsNothing(t):
		return ""
	case t.Kind == types.Record:
		return fmt.Sprintf(bdZeroCallText, d.zeroed(t.Named.(*ir.Record)), x)
	case t.Kind == types.Variant:
		v := t.Named.(*ir.Variant)
		first := v.Cases[0]
		d.cases[first] = v.QName() + qnameSep + first.Name
		return fmt.Sprintf(bdZeroKindText, x) + d.zeroClass(binClass{of: first, prefix: x + caseMemberSep + pl.ViewCaseMember(first) + dot, fields: first.Fields, fns: first.Methods})
	case t.Kind == types.TypeApp:
		return d.zeroArms(t.Named.(*ir.Dependent), x)
	case containedKinds[t.Kind]:
		return fmt.Sprintf(bdZeroHandleText, x)
	case d.leafType(t) == strType:
		return fmt.Sprintf(bdZeroTextText, x)
	}
	return fmt.Sprintf(bdZeroNumberText, x, d.leafType(t))
}

// zeroArms checks an absent dependent value x: its first arm, then the define value of each.
func (d *binDriver) zeroArms(dep *ir.Dependent, x string) string {
	pl, first := d.classPlan(dep), dep.Branches[0]
	var out strings.Builder
	out.WriteString(fmt.Sprintf(bdZeroBranchText, x) + d.zero(&first.Type, x+caseMemberSep+pl.ViewBranchMember(first)))
	for _, br := range dep.Branches {
		out.WriteString(d.zeroDefine(&br.Type, x+dot+pl.ViewBranchValueMember(br)))
	}
	return out.String()
}

// zeroed is the function checking that a view of rec is an absent value's, written once.
func (d *binDriver) zeroed(rec *ir.Record) string {
	name := bdZeroPrefix + d.viewName(rec)
	if !d.done[name] {
		d.done[name] = true
		body := d.zeroClass(binClass{of: rec, prefix: viewPointer, fields: rec.Fields, fns: rec.Methods})
		fmt.Fprintf(&d.statics, bdZeroFnText, name, d.viewName(rec), body)
	}
	return name
}

// zeroDefine checks that the define value beside an absent define ref is 0 (CBR-04), "" for another type.
func (d *binDriver) zeroDefine(t *ir.TypeRef, value string) string {
	if !ir.DefinesRef(*t) {
		return ""
	}
	return fmt.Sprintf(bdZeroNumberText, value, durationType)
}

// zeroClass checks every member of a class's view that is zero.
func (d *binDriver) zeroClass(c binClass) string {
	pl, bits := d.classPlan(c.of), 0
	var b strings.Builder
	for _, f := range c.fields {
		if f.Input != nil || f.Type.Kind == types.Never {
			continue
		}
		if f.Optional {
			bits++
		}
		b.WriteString(d.absent(binSlot{t: &f.Type, rec: d.cut(c.of, f)}, c.prefix+pl.ViewMember(f)) + d.zeroDefine(&f.Type, c.prefix+pl.ViewValueMember(f)))
	}
	for _, fn := range c.fns {
		result := bare(&fn.Result)
		if fn.Kind == ir.FnTranslated || result.Kind == types.Never {
			continue
		}
		if len(fn.Params) > 0 {
			result = cellsType(fn)
		} else if fn.Result.Kind == types.Optional {
			bits++
		}
		b.WriteString(d.zero(result, c.prefix+pl.ViewResultMember(fn)))
	}
	for i := range (bits + bitsPerByte - 1) / bitsPerByte {
		fmt.Fprintf(&b, bdZeroHasText, c.prefix, i)
	}
	return b.String()
}

// defined checks the define value beside key when t is a define ref: the define table's at the key, or 0 where none holds and none is held (CBR-04); "" for another type.
func (d *binDriver) defined(t *ir.TypeRef, key, value, none string) string {
	if t.Kind != types.Ref {
		return ""
	}
	def := ir.DefinesOf(d.g.p, ir.DefineTarget(*t))
	if def == nil {
		return ""
	}
	name := bdDefinesPrefix + strings.ReplaceAll(def.Pkg, qnameSep, underscore) + underscore + def.Value
	if !d.done[bdDefinesPrefix] {
		d.done[bdDefinesPrefix] = true
		d.statics.WriteString(bdDefinesText)
	}
	if !d.done[name] {
		d.done[name] = true
		fmt.Fprintf(&d.statics, bdDefinesFnText, name, defineRows(def))
	}
	return fmt.Sprintf(bdDefinesCheckText, none, value, name, key)
}

// defineRows are def's names and values as the driver's table of them holds them, by name.
func defineRows(def *ir.DefineTable) string {
	order := make([]int, len(def.Names))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(def.Names[a], def.Names[b]) })
	var b strings.Builder
	for _, i := range order {
		fmt.Fprintf(&b, bdDefineRowFormat, quoted(def.Names[i]), intMacro(bits64, true, def.Values[i]))
	}
	return b.String()
}
